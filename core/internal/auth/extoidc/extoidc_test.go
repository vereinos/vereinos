package extoidc

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/auth/extoidc/extoidctest"
)

var testNow = time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newProvider(t *testing.T, idp *extoidctest.IdP, c *clock) *Provider {
	t.Helper()
	p, err := New(idp.Issuer, idp.ClientID, idp.ClientSecret, Options{HTTPClient: idp.Client(), Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func baseClaims(idp *extoidctest.IdP) map[string]any {
	return map[string]any{"iss": idp.Issuer, "sub": "user-1", "aud": idp.ClientID, "exp": testNow.Add(time.Hour).Unix(), "iat": testNow.Unix(), "nonce": "n-1"}
}

// Acceptance criterion 3: only valid RS256 and ES256 tokens pass.
func TestVerifyIDToken(t *testing.T) {
	idp := extoidctest.New(t)
	with := func(k string, v any) func(map[string]any) { return func(c map[string]any) { c[k] = v } }
	cases := []struct {
		name   string
		alg    string
		kid    string
		change func(map[string]any)
		tamper func(string) string
		ok     bool
	}{
		{name: "valid RS256", alg: "RS256", kid: extoidctest.KidRSA, ok: true},
		{name: "valid ES256", alg: "ES256", kid: extoidctest.KidEC, ok: true},
		{name: "aud as array", alg: "RS256", kid: extoidctest.KidRSA, change: with("aud", []string{idp.ClientID}), ok: true},
		{name: "several aud with azp", alg: "RS256", kid: extoidctest.KidRSA, change: func(c map[string]any) { c["aud"] = []string{idp.ClientID, "other"}; c["azp"] = idp.ClientID }, ok: true},
		{name: "expired within skew", alg: "RS256", kid: extoidctest.KidRSA, change: with("exp", testNow.Add(-time.Minute).Unix()), ok: true},
		{name: "fractional exp", alg: "RS256", kid: extoidctest.KidRSA, change: with("exp", float64(testNow.Add(time.Hour).Unix())+0.5), ok: true},
		{name: "wrong signature", alg: "RS256", kid: extoidctest.KidRSA, tamper: func(s string) string {
			i := strings.LastIndex(s, ".")
			return s[:i+1] + strings.Repeat("A", len(s)-i-1)
		}},
		{name: "payload swapped", alg: "ES256", kid: extoidctest.KidEC, tamper: func(s string) string {
			parts := strings.Split(s, ".")
			c := baseClaims(idp)
			c["sub"] = "admin"
			evil := strings.Split(idp.Sign(c, "ES256", extoidctest.KidEC), ".")
			return parts[0] + "." + evil[1] + "." + parts[2]
		}},
		{name: "alg none", alg: "none", kid: extoidctest.KidRSA},
		{name: "alg none without kid", alg: "none"},
		{name: "alg HS256", alg: "HS256", kid: extoidctest.KidRSA},
		{name: "ES256 header on RSA key", alg: "ES256", kid: extoidctest.KidRSA},
		{name: "wrong iss", alg: "RS256", kid: extoidctest.KidRSA, change: with("iss", "https://evil.example")},
		{name: "wrong aud", alg: "RS256", kid: extoidctest.KidRSA, change: with("aud", "other-client")},
		{name: "several aud without azp", alg: "RS256", kid: extoidctest.KidRSA, change: with("aud", []string{idp.ClientID, "other"})},
		{name: "wrong azp", alg: "RS256", kid: extoidctest.KidRSA, change: with("azp", "other")},
		{name: "wrong nonce", alg: "RS256", kid: extoidctest.KidRSA, change: with("nonce", "n-2")},
		{name: "no nonce", alg: "RS256", kid: extoidctest.KidRSA, change: func(c map[string]any) { delete(c, "nonce") }},
		{name: "expired", alg: "RS256", kid: extoidctest.KidRSA, change: with("exp", testNow.Add(-3*time.Minute).Unix())},
		{name: "no exp", alg: "RS256", kid: extoidctest.KidRSA, change: func(c map[string]any) { delete(c, "exp") }},
		{name: "iat in the future", alg: "RS256", kid: extoidctest.KidRSA, change: with("iat", testNow.Add(3*time.Minute).Unix())},
		{name: "unknown kid", alg: "RS256", kid: "rsa-9"},
		{name: "encryption key", alg: "RS256", kid: "enc-1"},
		{name: "no sub", alg: "RS256", kid: extoidctest.KidRSA, change: with("sub", "")},
		{name: "sub too long", alg: "RS256", kid: extoidctest.KidRSA, change: with("sub", strings.Repeat("x", 256))},
		{name: "not a JWS", alg: "RS256", kid: extoidctest.KidRSA, tamper: func(string) string { return "a.b" }},
		{name: "crit header", alg: "RS256", kid: extoidctest.KidRSA, tamper: func(string) string {
			// {"alg":"RS256","kid":"rsa-1","crit":["x"]}
			return "eyJhbGciOiJSUzI1NiIsImtpZCI6InJzYS0xIiwiY3JpdCI6WyJ4Il19.e30.AA"
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := newProvider(t, idp, &clock{t: testNow})
			c := baseClaims(idp)
			if tc.change != nil {
				tc.change(c)
			}
			tok := idp.Sign(c, tc.alg, tc.kid)
			if tc.tamper != nil {
				tok = tc.tamper(tok)
			}
			sub, err := p.VerifyIDToken(context.Background(), tok, "n-1")
			if tc.ok {
				if err != nil || sub != c["sub"] {
					t.Fatalf("sub %q, err %v; want accepted", sub, err)
				}
				return
			}
			if !errors.Is(err, ErrToken) {
				t.Fatalf("sub %q, err %v; want ErrToken", sub, err)
			}
		})
	}
	t.Run("key the provider does not publish", func(t *testing.T) {
		other, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		published := idp.EC
		idp.EC = other
		tok := idp.Sign(baseClaims(idp), "ES256", extoidctest.KidEC)
		idp.EC = published
		if _, err := newProvider(t, idp, &clock{t: testNow}).VerifyIDToken(context.Background(), tok, "n-1"); !errors.Is(err, ErrToken) {
			t.Fatalf("err = %v", err)
		}
	})
}

// An unknown kid fetches the JWKS again at most once per minute.
func TestUnknownKidRefetchLimited(t *testing.T) {
	idp := extoidctest.New(t)
	c := &clock{t: testNow}
	p := newProvider(t, idp, c)
	ctx := context.Background()
	if _, err := p.VerifyIDToken(ctx, idp.Sign(baseClaims(idp), "RS256", extoidctest.KidRSA), "n-1"); err != nil {
		t.Fatal(err)
	}
	bad := idp.Sign(baseClaims(idp), "RS256", "rsa-9")
	for range 5 {
		if _, err := p.VerifyIDToken(ctx, bad, "n-1"); !errors.Is(err, ErrToken) {
			t.Fatal(err)
		}
	}
	if n := idp.JWKS.Load(); n != 1 {
		t.Fatalf("JWKS fetched %d times within the minute, want 1", n)
	}
	c.advance(time.Minute)
	for range 3 {
		_, _ = p.VerifyIDToken(ctx, bad, "n-1")
	}
	if n := idp.JWKS.Load(); n != 2 {
		t.Fatalf("JWKS fetched %d times after a minute, want 2", n)
	}
	// Known keys need no fetch; discovery stays in memory.
	if _, err := p.VerifyIDToken(ctx, idp.Sign(baseClaims(idp), "ES256", extoidctest.KidEC), "n-1"); err != nil || idp.JWKS.Load() != 2 {
		t.Fatalf("err %v, JWKS fetched %d times", err, idp.JWKS.Load())
	}
	if n := idp.Discovery.Load(); n != 1 {
		t.Fatalf("discovery fetched %d times, want 1", n)
	}
}

func TestRedeem(t *testing.T) {
	const redirect = "https://verein.example/api/v1/auth/external/callback"
	for _, tc := range []struct {
		name    string
		methods []string
		alg     string
	}{
		{"default basic", nil, "RS256"},
		{"basic listed", []string{"client_secret_post", "client_secret_basic"}, "ES256"},
		{"post only", []string{"client_secret_post"}, "RS256"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idp := extoidctest.New(t)
			idp.AuthMethods, idp.Alg = tc.methods, tc.alg
			idp.Now = func() time.Time { return testNow }
			p := newProvider(t, idp, &clock{t: testNow})
			ctx := context.Background()
			verifier, nonce, state := Random(), Random(), Random()
			u, err := p.AuthURL(ctx, redirect, state, nonce, Challenge(verifier))
			if err != nil {
				t.Fatal(err)
			}
			code, gotState := idp.Login(t, u, "sub-42")
			if gotState != state {
				t.Fatalf("state %q", gotState)
			}
			// A wrong verifier fails at the provider (PKCE).
			if _, err := p.Redeem(ctx, code, redirect, Random(), nonce); !errors.Is(err, ErrProvider) {
				t.Fatalf("wrong verifier: %v", err)
			}
			code, _ = idp.Login(t, u, "sub-42")
			sub, err := p.Redeem(ctx, code, redirect, verifier, nonce)
			if err != nil || sub != "sub-42" {
				t.Fatalf("sub %q, err %v", sub, err)
			}
		})
	}
}

func TestDiscoveryRejects(t *testing.T) {
	ctx := context.Background()
	t.Run("issuer mismatch", func(t *testing.T) {
		idp := extoidctest.New(t)
		idp.IssuerOverride = idp.Issuer + "/"
		if _, err := newProvider(t, idp, &clock{t: testNow}).Discover(ctx); !errors.Is(err, ErrProvider) || !strings.Contains(err.Error(), "issuer") {
			t.Fatalf("err = %v", err)
		}
	})
	t.Run("no usable client authentication", func(t *testing.T) {
		idp := extoidctest.New(t)
		idp.AuthMethods = []string{"private_key_jwt"}
		if _, err := newProvider(t, idp, &clock{t: testNow}).Discover(ctx); !errors.Is(err, ErrProvider) {
			t.Fatalf("err = %v", err)
		}
	})
	for _, issuer := range []string{"http://idp.example", "https://idp.example?x=1", "https://user@idp.example", "idp.example", ""} {
		if _, err := New(issuer, "c", "s", Options{}); err == nil {
			t.Errorf("New(%q) accepted", issuer)
		}
	}
}

// Answers are limited: no redirects, at most MaxResponse bytes, only 200.
func TestHTTPLimits(t *testing.T) {
	ctx := context.Background()
	var followed bool
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/redirect" + DiscoveryPath:
			http.Redirect(w, r, "/elsewhere", http.StatusFound)
		case "/elsewhere":
			followed = true
		case "/large" + DiscoveryPath:
			_, _ = w.Write([]byte(`{"issuer":"` + strings.Repeat("x", MaxResponse) + `"}`))
		case "/error" + DiscoveryPath:
			http.Error(w, "nope", http.StatusInternalServerError)
		}
	}))
	defer srv.Close()
	for _, path := range []string{"/redirect", "/large", "/error"} {
		p, err := New(srv.URL+path, "c", "s", Options{HTTPClient: srv.Client()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := p.Discover(ctx); !errors.Is(err, ErrProvider) {
			t.Errorf("%s: err = %v", path, err)
		}
	}
	if followed {
		t.Error("a redirect was followed")
	}
	// The injected client keeps its transport but gets the timeout cap and
	// no redirects.
	c := safeClient(&http.Client{Timeout: time.Hour, CheckRedirect: func(*http.Request, []*http.Request) error { return nil }})
	if c.Timeout != Timeout || c.CheckRedirect(nil, nil) != http.ErrUseLastResponse {
		t.Fatalf("timeout %v", c.Timeout)
	}
	if c := safeClient(nil); c.Timeout != Timeout {
		t.Fatalf("default timeout %v", c.Timeout)
	}
}

func TestChallenge(t *testing.T) {
	// RFC 7636 appendix B.
	if got := Challenge("dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"); got != "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM" {
		t.Fatalf("challenge %s", got)
	}
	if a, b := Random(), Random(); a == b || len(a) != 43 {
		t.Fatalf("random %q %q", a, b)
	}
}
