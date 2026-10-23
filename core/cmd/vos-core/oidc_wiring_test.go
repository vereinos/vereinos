package main

import (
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

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

const wiredRedirect = "https://imkerei.verein.example/cb"

func imkereiManifest() *manifest.Manifest {
	return &manifest.Manifest{
		ID: "imkerei", Version: "2026.10.0", Name: map[string]string{"en": "Beekeeping"}, Image: "codeberg.org/oerm/vereinos-imkerei",
		Provides:  manifest.Provides{Rights: []string{"imkerei.staende.lesen", "imkerei.staende.schreiben"}},
		Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5},
	}
}

// signInModule runs the OIDC flow of the imkerei module for the browser b
// through the real handler and returns the UserInfo claims.
func signInModule(t *testing.T, h http.Handler, b *browser, secret string) map[string]any {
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
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &tr) != nil {
		t.Fatalf("token: %d %s", rec.Code, rec.Body)
	}
	req = httptest.NewRequest("GET", oidc.UserInfoPath, nil)
	req.Header.Set("Authorization", "Bearer "+tr.AccessToken)
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var claims map[string]any
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &claims) != nil {
		t.Fatalf("userinfo: %d %s", rec.Code, rec.Body)
	}
	return claims
}

// With the real auth and roles: the rights of a registered module enter
// the catalog at start, a role can grant them, and the module learns
// exactly the module rights an account holds (admin: all of them).
func TestOIDCWiring(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{})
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

	for _, tc := range []struct {
		b      *browser
		name   string
		rights string
	}{
		{admin, "Vorstand", "[imkerei.staende.lesen imkerei.staende.schreiben]"},
		{klaus, "Klaus", "[imkerei.staende.lesen]"},
	} {
		claims := signInModule(t, h, tc.b, secret)
		if claims["name"] != tc.name || fmt.Sprint(claims["vos_rights"]) != tc.rights {
			t.Fatalf("claims = %v, want name %s and rights %s", claims, tc.name, tc.rights)
		}
		if s, _ := claims["sub"].(string); s == "" || s == adminID || s == klausID {
			t.Fatalf("sub = %v", claims["sub"])
		}
	}
}
