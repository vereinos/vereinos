package vostoken

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/fakecore"
)

const vecDir = "../../../../sdk/testdata/vos-call"

type vector struct {
	Name          string   `json:"name"`
	Method        string   `json:"method"`
	Target        string   `json:"target"`
	Authorization []string `json:"authorization"`
	Now           int64    `json:"now"`
	Valid         bool     `json:"valid"`
}

// TestCallVectors runs every case of the SDK test vectors.
func TestCallVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join(vecDir, "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Issuer   string   `json:"issuer"`
		ModuleID string   `json:"module_id"`
		Cases    []vector `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	jwks, err := os.ReadFile(filepath.Join(vecDir, "jwks.json"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oidc/jwks" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(jwks)
	}))
	defer srv.Close()
	if len(file.Cases) < 20 {
		t.Fatalf("only %d cases", len(file.Cases))
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			now := time.Unix(tc.Now, 0)
			v := &Verifier{Keys: NewKeys(srv.Client(), srv.URL, file.Issuer, func() time.Time { return now }), ModuleID: file.ModuleID}
			r := httptest.NewRequest(tc.Method, tc.Target, nil)
			for _, a := range tc.Authorization {
				r.Header.Add("Authorization", a)
			}
			err := v.VerifyCall(context.Background(), r, now)
			if (err == nil) != tc.Valid {
				t.Fatalf("valid = %v, want %v (%v)", err == nil, tc.Valid, err)
			}
			if err != nil && !errors.Is(err, ErrInvalid) {
				t.Fatalf("error %v does not wrap ErrInvalid", err)
			}
		})
	}
}

func TestRejectIsTheSDKAnswer(t *testing.T) {
	rec := httptest.NewRecorder()
	Reject(rec)
	if rec.Code != 401 || rec.Body.String() != "unauthorized\n" ||
		rec.Header().Get("WWW-Authenticate") != "Bearer" || rec.Header().Get("Cache-Control") != "no-store" ||
		rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Fatalf("got %d %q %v", rec.Code, rec.Body.String(), rec.Header())
	}
}

func TestIDToken(t *testing.T) {
	base := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	core := fakecore.New(t, "https://verein.example", "chat", "secret")
	k := core.Key()
	other := fakecore.NewKey(t, "k-other")
	sign := func(header map[string]any, mod func(map[string]any)) string {
		c := core.IDClaims("sub-1", "n-1", base)
		if mod != nil {
			mod(c)
		}
		return fakecore.Sign(k, header, c)
	}
	es := map[string]any{"alg": "ES256", "typ": "JWT", "kid": k.Kid}
	tests := []struct {
		name  string
		token string
		now   time.Time
		ok    bool
	}{
		{"valid", sign(es, nil), base, true},
		{"valid without typ", sign(map[string]any{"alg": "ES256", "kid": k.Kid}, nil), base, true},
		{"valid, aud as list", sign(es, func(c map[string]any) { c["aud"] = []string{"chat"} }), base, true},
		{"valid, exp + 29 s", sign(es, nil), base.Add(5*time.Minute + 29*time.Second), true},
		{"expired, exp + 30 s", sign(es, nil), base.Add(5*time.Minute + 30*time.Second), false},
		{"iat in the future", sign(es, nil), base.Add(-31 * time.Second), false},
		{"wrong iss", sign(es, func(c map[string]any) { c["iss"] = "https://evil.example" }), base, false},
		{"wrong aud", sign(es, func(c map[string]any) { c["aud"] = "imkerei" }), base, false},
		{"two audiences", sign(es, func(c map[string]any) { c["aud"] = []string{"chat", "imkerei"} }), base, false},
		{"wrong nonce", sign(es, func(c map[string]any) { c["nonce"] = "n-2" }), base, false},
		{"no nonce", sign(es, func(c map[string]any) { delete(c, "nonce") }), base, false},
		{"no sub", sign(es, func(c map[string]any) { delete(c, "sub") }), base, false},
		{"sub with space", sign(es, func(c map[string]any) { c["sub"] = "a b" }), base, false},
		{"exp as float", sign(es, func(c map[string]any) { c["exp"] = 1.5e9 + 0.5 }), base, false},
		{"alg HS256", sign(map[string]any{"alg": "HS256", "typ": "JWT", "kid": k.Kid}, nil), base, false},
		{"alg none", sign(map[string]any{"alg": "none", "typ": "JWT", "kid": k.Kid}, nil), base, false},
		{"call token typ", sign(map[string]any{"alg": "ES256", "typ": "vos-call+jwt", "kid": k.Kid}, nil), base, false},
		{"crit", sign(map[string]any{"alg": "ES256", "typ": "JWT", "kid": k.Kid, "crit": []string{"x"}}, nil), base, false},
		{"unknown kid", fakecore.Sign(other, map[string]any{"alg": "ES256", "typ": "JWT", "kid": other.Kid}, core.IDClaims("sub-1", "n-1", base)), base, false},
		{"known kid, other key", fakecore.Sign(other, es, core.IDClaims("sub-1", "n-1", base)), base, false},
		{"garbage", "a.b.c", base, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			v := &Verifier{Keys: NewKeys(core.Server.Client(), core.URL(), core.Issuer, func() time.Time { return tc.now }), ModuleID: "chat"}
			sub, err := v.VerifyIDToken(context.Background(), tc.token, "n-1", tc.now)
			if (err == nil) != tc.ok {
				t.Fatalf("ok = %v, want %v (%v)", err == nil, tc.ok, err)
			}
			if tc.ok && sub != "sub-1" {
				t.Fatalf("sub = %q", sub)
			}
		})
	}
}

// TestUnknownKidReload checks that an unknown kid loads the JWKS at most
// once per minute, and that a new key of the core is found after that.
func TestUnknownKidReload(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	core := fakecore.New(t, "https://verein.example", "chat", "secret")
	old := core.Key()
	v := &Verifier{Keys: NewKeys(core.Server.Client(), core.URL(), core.Issuer, func() time.Time { return now }), ModuleID: "chat"}
	ctx := context.Background()

	check := func(token string, want bool) {
		t.Helper()
		_, err := v.VerifyIDToken(ctx, token, "n", now)
		if (err == nil) != want {
			t.Fatalf("ok = %v, want %v (%v)", err == nil, want, err)
		}
	}
	check(core.IDToken(core.IDClaims("s", "n", now)), true)
	if n := core.JWKSFetches(); n != 1 {
		t.Fatalf("fetches = %d, want 1", n)
	}

	rotated := fakecore.NewKey(t, "k-2")
	core.SetKeys(old, rotated)
	newToken := func() string {
		return fakecore.Sign(rotated, map[string]any{"alg": "ES256", "typ": "JWT", "kid": rotated.Kid}, core.IDClaims("s", "n", now))
	}
	for range 3 {
		check(newToken(), false) // within 60 s of the last load
	}
	if n := core.JWKSFetches(); n != 1 {
		t.Fatalf("fetches = %d, want still 1", n)
	}
	now = now.Add(RefreshInterval)
	check(newToken(), true)
	if n := core.JWKSFetches(); n != 2 {
		t.Fatalf("fetches = %d, want 2", n)
	}
	// A kid that stays unknown: one load, then none for a minute.
	stranger := fakecore.NewKey(t, "k-x")
	bad := fakecore.Sign(stranger, map[string]any{"alg": "ES256", "typ": "JWT", "kid": stranger.Kid}, core.IDClaims("s", "n", now))
	now = now.Add(RefreshInterval)
	check(bad, false)
	check(bad, false)
	if n := core.JWKSFetches(); n != 3 {
		t.Fatalf("fetches = %d, want 3", n)
	}
}

func TestIssuerFromDiscovery(t *testing.T) {
	now := time.Now()
	core := fakecore.New(t, "https://verein.example", "chat", "secret")
	keys := NewKeys(core.Server.Client(), core.URL(), "", nil)
	iss, err := keys.Issuer(context.Background())
	if err != nil || iss != "https://verein.example" {
		t.Fatalf("issuer = %q, %v", iss, err)
	}
	v := &Verifier{Keys: keys, ModuleID: "chat"}
	r := httptest.NewRequest("GET", "/vos/health", nil)
	r.Header.Set("Authorization", "Bearer "+core.CallToken("GET", "/vos/health", now))
	if err := v.VerifyCall(context.Background(), r, now); err != nil {
		t.Fatal(err)
	}
	// No core at all: refused, no panic.
	none := &Verifier{Keys: NewKeys(nil, "", "", nil), ModuleID: "chat"}
	if err := none.VerifyCall(context.Background(), r, now); err == nil {
		t.Fatal("verified without a core")
	}
}
