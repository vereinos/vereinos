package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const wiredRedirect = "https://imkerei.verein.example/cb"

func imkereiManifest() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "imkerei", Version: "2026.10.0", Name: map[string]string{"en": "Beekeeping"}, Image: "ghcr.io/vereinos/vereinos-imkerei",
		Provides:  manifest.Provides{Rights: []string{"imkerei.staende.lesen", "imkerei.staende.schreiben"}},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// signInModule runs the OIDC flow of the imkerei module for the browser b
// through the real handler and returns the UserInfo claims.
func signInModule(t *testing.T, h http.Handler, b *browser, secret string) map[string]any {
	t.Helper()
	return signInModuleAt(t, h, b, secret, wiredRedirect)
}

// signInModuleAt is signInModule with another redirect URI.
func signInModuleAt(t *testing.T, h http.Handler, b *browser, secret, wiredRedirect string) map[string]any {
	t.Helper()
	claims, _ := signInModuleTokens(t, h, b, secret, wiredRedirect)
	return claims
}

// signInModuleTokens is signInModuleAt that also returns the payload of
// the ID token (not verified; oidc tests do that).
func signInModuleTokens(t *testing.T, h http.Handler, b *browser, secret, wiredRedirect string) (userinfo, idToken map[string]any) {
	t.Helper()
	verifier := strings.Repeat("v", 43)
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type": {"code"}, "client_id": {"imkerei"}, "redirect_uri": {wiredRedirect}, "scope": {"openid"},
		"code_challenge": {base64.RawURLEncoding.EncodeToString(sum[:])}, "code_challenge_method": {"S256"},
	}
	req := httptest.NewRequest("GET", oidc.AuthorizePath+"?"+q.Encode(), nil)
	req.AddCookie(b.cookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	loc, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || !strings.HasPrefix(loc.String(), wiredRedirect+"?") || loc.Query().Get("code") == "" {
		t.Fatalf("authorize: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	form := url.Values{"grant_type": {"authorization_code"}, "code": {loc.Query().Get("code")}, "redirect_uri": {wiredRedirect}, "code_verifier": {verifier}}
	req = httptest.NewRequest("POST", oidc.TokenPath, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.SetBasicAuth("imkerei", secret)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var tr struct {
		AccessToken string `json:"access_token"`
		IDToken     string `json:"id_token"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &tr) != nil {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	parts := strings.Split(tr.IDToken, ".")
	if len(parts) != 3 {
		t.Fatalf("id_token %q", tr.IDToken)
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || json.Unmarshal(payload, &idToken) != nil {
		t.Fatalf("id_token payload: %v %s", err, payload)
	}
	req = httptest.NewRequest("GET", oidc.UserInfoPath, nil)
	req.Header.Set("Authorization", "Bearer "+tr.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &userinfo) != nil {
		t.Fatalf("userinfo: %d %s", rec.Code, rec.Body)
	}
	return userinfo, idToken
}

// With the real auth and roles: the rights of a registered module enter
// the catalog at start, a role can grant them, and the module learns
// exactly the module rights an account holds (admin: all of them).
func TestOIDCWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, imkereiManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	c, h, code := newWiredCore(t, st)
	if !c.roles.Catalog().Has("imkerei.staende.lesen") {
		t.Fatal("the module rights are not in the catalog")
	}

	for _, path := range []string{oidc.DiscoveryPath, oidc.JWKSPath} {
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequest("GET", path, nil))
		if rec.Code != http.StatusOK || rec.Header().Get("Content-Security-Policy") == "" {
			t.Fatalf("GET %s: %d", path, rec.Code)
		}
		if path == oidc.DiscoveryPath && !strings.Contains(rec.Body.String(), `"locale"`) {
			t.Errorf("discovery does not name locale: %s", rec.Body)
		}
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", oidc.AuthorizePath+"?client_id=imkerei&redirect_uri="+url.QueryEscape(wiredRedirect)+"&response_type=code&scope=openid&code_challenge="+strings.Repeat("a", 43)+"&code_challenge_method=S256", nil))
	if loc := rec.Header().Get("Location"); rec.Code != http.StatusFound || !strings.HasPrefix(loc, "/anmelden?weiter=%2Foidc%2Fauthorize%3F") {
		t.Fatalf("authorize without session: %d %q", rec.Code, loc)
	}

	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	klaus, klausID, _ := invited(t, h, admin, "Klaus")
	by := audit.Actor{Type: audit.ActorUser, ID: adminID}
	if _, err := c.roles.CreateRole(ctx, by, "imker", "Imker", []access.Right{"imkerei.staende.lesen", access.MembersRead}); err != nil {
		t.Fatal(err)
	}
	if err := c.roles.AssignAs(ctx, by, klausID, "imker"); err != nil {
		t.Fatal(err)
	}

	// The account language goes to the module as locale; without one the claim is left out.
	if err := c.auth.SetLanguage(ctx, adminID, "en"); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		b      *browser
		name   string
		rights string
		locale any
	}{
		{admin, "Vorstand", "[imkerei.staende.lesen imkerei.staende.schreiben]", "en"},
		{klaus, "Klaus", "[imkerei.staende.lesen]", nil},
	} {
		claims, idt := signInModuleTokens(t, h, tc.b, secret, wiredRedirect)
		if claims["name"] != tc.name || fmt.Sprint(claims["vos_rights"]) != tc.rights {
			t.Fatalf("claims = %v, want name %s and rights %s", claims, tc.name, tc.rights)
		}
		for where, m := range map[string]map[string]any{"userinfo": claims, "id_token": idt} {
			if got, ok := m["locale"]; got != tc.locale || (tc.locale == nil && ok) {
				t.Errorf("%s locale = %v (present %v), want %v", where, got, ok, tc.locale)
			}
		}
		if s, _ := claims["sub"].(string); s == "" || s == adminID || s == klausID {
			t.Fatalf("sub = %v", claims["sub"])
		}
	}
}

// longRightManifest passes manifest.Validate, but its right is longer than
// the roles catalog allows.
func longRightManifest() *manifest.Manifest {
	m := imkereiManifest()
	m.ID = "lang"
	m.Provides.Rights = []string{"lang." + strings.Repeat("x", 130)}
	return m
}

// Stored registrations the catalog cannot take (the reserved ID core from
// before the reservation, a right too long) leave out only their rights,
// with a warning; the core starts with the rights of the other modules.
func TestOIDCBadStoredClientsDoNotStopTheCore(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []*manifest.Manifest{imkereiManifest(), longRightManifest()} {
		if _, err := oidc.SetClient(ctx, st, log, cliActor, m, []string{wiredRedirect}, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := st.DB().Exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES ('core', ?, '["https://imkerei.verein.example/cb"]', zeroblob(32), '2026-10-01T08:00:00Z', '2026-10-01T08:00:00Z')`,
		`{"id":"core","version":"2026.10.0","name":{"en":"x"},"image":"x","permissions":[],"provides":{"rights":["core.members.read","core.members.export"]},"resources":{"memory_mb":64,"cpu":0.5}}`); err != nil {
		t.Fatal(err)
	}
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	cat := c.roles.Catalog()
	if !cat.Has("imkerei.staende.lesen") || cat.Has("core.members.export") || cat.Has(access.Right(longRightManifest().Provides.Rights[0])) {
		t.Fatalf("catalog = %v", cat.Rights())
	}
	for _, want := range []string{"client=core", "client=lang"} {
		if !strings.Contains(logs.String(), want) {
			t.Errorf("no warning with %s:\n%s", want, logs.String())
		}
	}
}
