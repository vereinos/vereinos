package vosauth_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
	"github.com/vereinos/vereinos/sdk/vosauth/vosauthtest"
)

const vecDir = "../testdata/vos-call/"

// TestVectors runs every case of sdk/testdata/vos-call against VerifyCall.
func TestVectors(t *testing.T) {
	jwks, err := os.ReadFile(vecDir + "jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	keys, err := vosauth.ParseJWKS(jwks)
	if err != nil {
		t.Fatal(err)
	}
	if len(keys) != 3 {
		t.Fatalf("jwks.json has %d keys, want 3", len(keys))
	}
	raw, err := os.ReadFile(vecDir + "cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		Issuer   string `json:"issuer"`
		ModuleID string `json:"module_id"`
		Cases    []struct {
			Name          string   `json:"name"`
			Method        string   `json:"method"`
			Target        string   `json:"target"`
			Authorization []string `json:"authorization"`
			Now           int64    `json:"now"`
			Valid         bool     `json:"valid"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	if len(file.Cases) < 10 {
		t.Fatalf("only %d cases", len(file.Cases))
	}
	for _, tc := range file.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			r := httptest.NewRequest(tc.Method, tc.Target, nil)
			for _, v := range tc.Authorization {
				r.Header.Add("Authorization", v)
			}
			_, err := vosauth.VerifyCall(r, keys, file.Issuer, file.ModuleID, time.Unix(tc.Now, 0))
			if got := err == nil; got != tc.Valid {
				t.Fatalf("valid = %v, want %v (%v)", got, tc.Valid, err)
			}
			if err != nil && !errors.Is(err, vosauth.ErrInvalidToken) {
				t.Fatalf("error does not wrap ErrInvalidToken: %v", err)
			}
		})
	}
}

func TestReject(t *testing.T) {
	w := httptest.NewRecorder()
	vosauth.Reject(w)
	want := http.Header{
		"Www-Authenticate": {"Bearer"},
		"Cache-Control":    {"no-store"},
		"Content-Type":     {"text/plain; charset=utf-8"},
	}
	if w.Code != http.StatusUnauthorized || w.Body.String() != "unauthorized\n" {
		t.Fatalf("got %d %q", w.Code, w.Body.String())
	}
	for k, v := range want {
		if got := w.Header().Values(k); len(got) != 1 || got[0] != v[0] {
			t.Errorf("%s = %q, want %q", k, got, v)
		}
	}
	if len(w.Header()) != len(want) {
		t.Errorf("headers = %v", w.Header())
	}
}

const (
	issuer = "https://verein.example"
	client = "imkerei"
	nonce  = "n-0123456789"
)

func TestVerifyIDToken(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	k := vosauthtest.NewKey(t, "k1")
	other := vosauthtest.NewKey(t, "k1")
	keys, err := vosauth.ParseJWKS(vosauthtest.JWKS(k))
	if err != nil {
		t.Fatal(err)
	}
	valid := func() map[string]any {
		return vosauthtest.IDClaims(issuer, client, "sub-a", "Anna", nonce, []string{"imkerei.staende.lesen"}, now)
	}
	with := func(key string, v any) map[string]any {
		c := valid()
		if v == nil {
			delete(c, key)
		} else {
			c[key] = v
		}
		return c
	}
	issuedAt := func(iat, exp int64) map[string]any {
		c := valid()
		c["iat"], c["exp"] = iat, exp
		return c
	}
	header := k.IDHeader()
	headerWith := func(key string, v any) map[string]any {
		h := k.IDHeader()
		if v == nil {
			delete(h, key)
		} else {
			h[key] = v
		}
		return h
	}
	cases := []struct {
		name  string
		token string
		ok    bool
	}{
		{"valid", k.Sign(t, header, valid()), true},
		{"valid without typ", k.Sign(t, headerWith("typ", nil), valid()), true},
		{"valid without rights", k.Sign(t, header, with("vos_rights", nil)), true},
		{"call token typ", k.Sign(t, headerWith("typ", "vos-call+jwt"), valid()), false},
		{"empty typ", k.Sign(t, headerWith("typ", ""), valid()), false},
		{"typ not a string", k.Sign(t, headerWith("typ", 1), valid()), false},
		{"alg HS256", k.Sign(t, headerWith("alg", "HS256"), valid()), false},
		{"alg none", k.Sign(t, headerWith("alg", "none"), valid()), false},
		{"crit", k.Sign(t, headerWith("crit", []string{"exp"}), valid()), false},
		{"unknown kid", k.Sign(t, headerWith("kid", "k2"), valid()), false},
		{"other key, same kid", other.Sign(t, header, valid()), false},
		{"wrong iss", k.Sign(t, header, with("iss", "https://evil.example")), false},
		{"wrong aud", k.Sign(t, header, with("aud", "kasse")), false},
		{"aud as list", k.Sign(t, header, with("aud", []string{client})), false},
		{"wrong nonce", k.Sign(t, header, with("nonce", "n-other")), false},
		{"no nonce", k.Sign(t, header, with("nonce", nil)), false},
		{"nonce a prefix", k.Sign(t, header, with("nonce", nonce[:len(nonce)-1])), false},
		{"nonce longer", k.Sign(t, header, with("nonce", nonce+"0")), false},
		{"expired", k.Sign(t, header, issuedAt(now.Unix()-300, now.Unix()-30)), false},
		{"expired within skew", k.Sign(t, header, issuedAt(now.Unix()-300, now.Unix()-29)), true},
		{"exp before iat", k.Sign(t, header, issuedAt(now.Unix(), now.Unix()-1)), false},
		{"issued in the future", k.Sign(t, header, with("iat", now.Unix()+31)), false},
		{"no sub", k.Sign(t, header, with("sub", "")), false},
		{"no name", k.Sign(t, header, with("name", nil)), false},
		{"rights not strings", k.Sign(t, header, with("vos_rights", []int{1})), false},
		{"vos_guest a string", k.Sign(t, header, with("vos_guest", "true")), false},
		{"vos_guest a number", k.Sign(t, header, with("vos_guest", 1)), false},
		{"exp as float", k.Sign(t, header, with("exp", float64(now.Unix())+0.5)), false},
		{"not a JWS", "a.b", false},
		{"empty", "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			id, err := vosauth.VerifyIDToken(context.Background(), tc.token, vosauth.IDTokenCheck{
				Keys: keys, Issuer: issuer, ClientID: client, Nonce: nonce, Now: now,
			})
			if (err == nil) != tc.ok {
				t.Fatalf("err = %v, want ok = %v", err, tc.ok)
			}
			if err == nil && (id.Sub != "sub-a" || id.Name != "Anna") {
				t.Fatalf("identity = %+v", id)
			}
		})
	}
	// locale is optional: taken when well-formed, otherwise "" with the token still valid.
	for _, tc := range []struct {
		name string
		v    any
		want string
	}{
		{"missing", nil, ""},
		{"de", vosauthtest.WithLocale(valid(), "de")["locale"], "de"},
		{"zh-Hans", "zh-Hans", "zh-Hans"},
		{"region", "pt-BR", "pt-BR"},
		{"35 characters", "de-" + strings.Repeat("abcdefgh-", 3) + "abcde", "de-" + strings.Repeat("abcdefgh-", 3) + "abcde"},
		{"36 characters", "de-" + strings.Repeat("abcdefgh-", 3) + "abcdef", ""},
		{"too long", strings.Repeat("a", 100), ""},
		{"upper case language", "DE", ""},
		{"underscore", "de_DE", ""},
		{"subtag too long", "de-abcdefghi", ""},
		{"empty", "", ""},
		{"markup", "<b>de</b>", ""},
		{"not a string", 1, ""},
		{"list", []string{"de"}, ""},
	} {
		t.Run("locale "+tc.name, func(t *testing.T) {
			claims := valid()
			if tc.v != nil {
				claims["locale"] = tc.v
			}
			id, err := vosauth.VerifyIDToken(context.Background(), k.Sign(t, header, claims), vosauth.IDTokenCheck{
				Keys: keys, Issuer: issuer, ClientID: client, Nonce: nonce, Now: now,
			})
			if err != nil || id.Locale != tc.want || id.Sub != "sub-a" {
				t.Fatalf("identity = %+v, err %v, want locale %q", id, err, tc.want)
			}
		})
	}

	if _, ok := vosauthtest.WithLocale(vosauthtest.WithLocale(valid(), "de"), "")["locale"]; ok {
		t.Error(`WithLocale("") left the claim`)
	}

	// vos_guest: only a guest has it; missing, null and false are a member.
	for _, tc := range []struct {
		name   string
		claims map[string]any
		want   bool
	}{
		{"guest", vosauthtest.WithGuest(valid(), true), true},
		{"member", vosauthtest.WithGuest(vosauthtest.WithGuest(valid(), true), false), false},
		{"false", with("vos_guest", false), false},
		{"null", func() map[string]any { c := valid(); c["vos_guest"] = nil; return c }(), false},
	} {
		id, err := vosauth.VerifyIDToken(context.Background(), k.Sign(t, header, tc.claims), vosauth.IDTokenCheck{
			Keys: keys, Issuer: issuer, ClientID: client, Nonce: nonce, Now: now,
		})
		if err != nil || id.Guest != tc.want {
			t.Errorf("vos_guest %s: identity = %+v, err %v; want guest %v", tc.name, id, err, tc.want)
		}
	}

	// A call token is never an ID token, even with the same key and aud.
	call := k.CallToken(t, issuer, client, "GET", "/vos/health", now)
	if _, err := vosauth.VerifyIDToken(context.Background(), call, vosauth.IDTokenCheck{Keys: keys, Issuer: issuer, ClientID: client, Nonce: nonce, Now: now}); err == nil {
		t.Fatal("call token accepted as ID token")
	}
	// And an ID token is no call token.
	r := httptest.NewRequest("GET", "/vos/health", nil)
	r.Header.Set("Authorization", "Bearer "+k.Sign(t, header, valid()))
	if _, err := vosauth.VerifyCall(r, keys, issuer, client, now); err == nil {
		t.Fatal("ID token accepted as call token")
	}
}

func TestCacheRefetch(t *testing.T) {
	k1 := vosauthtest.NewKey(t, "k1")
	k2 := vosauthtest.NewKey(t, "k2")
	var loads atomic.Int32
	var serveK2 atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads.Add(1)
		if serveK2.Load() {
			_, _ = w.Write(vosauthtest.JWKS(k1, k2))
			return
		}
		_, _ = w.Write(vosauthtest.JWKS(k1))
	}))
	defer srv.Close()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	var failures atomic.Int32
	c := vosauth.NewCache(srv.URL, srv.Client(), func() time.Time { return now }, func(error) { failures.Add(1) })
	ctx := context.Background()

	if c.Key(ctx, "k1") == nil || loads.Load() != 1 {
		t.Fatalf("k1 not found after first load (loads %d)", loads.Load())
	}
	if c.Key(ctx, "k1") == nil || loads.Load() != 1 {
		t.Fatal("known kid loaded again")
	}
	serveK2.Store(true)
	// Unknown kid right after a load: no new load within a minute.
	for range 5 {
		if c.Key(ctx, "k2") != nil {
			t.Fatal("k2 known before the refetch interval")
		}
	}
	if loads.Load() != 1 {
		t.Fatalf("loads = %d within the interval, want 1", loads.Load())
	}
	now = now.Add(vosauth.RefetchInterval)
	if c.Key(ctx, "k2") == nil || loads.Load() != 2 {
		t.Fatalf("k2 not loaded after the interval (loads %d)", loads.Load())
	}
	if c.Key(ctx, "nope") != nil || loads.Load() != 2 {
		t.Fatal("unknown kid loaded again right after a load")
	}
	if failures.Load() != 0 {
		t.Fatalf("failures = %d", failures.Load())
	}

	// A failed load also counts for the interval.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads.Add(1)
		http.Error(w, "down", http.StatusServiceUnavailable)
	}))
	defer bad.Close()
	loads.Store(0)
	c = vosauth.NewCache(bad.URL, bad.Client(), func() time.Time { return now }, func(error) { failures.Add(1) })
	for range 3 {
		if c.Key(ctx, "k1") != nil {
			t.Fatal("key from a failed load")
		}
	}
	if loads.Load() != 1 || failures.Load() != 1 {
		t.Fatalf("loads = %d, failures = %d, want 1 and 1", loads.Load(), failures.Load())
	}
}

// TestCacheConcurrent: while a load is under way, known kids are answered
// at once, callers with an unknown kid share the one load, and the first
// caller going away does not cancel it.
func TestCacheConcurrent(t *testing.T) {
	k1 := vosauthtest.NewKey(t, "k1")
	k2 := vosauthtest.NewKey(t, "k2")
	var loads atomic.Int32
	var block atomic.Bool
	started := make(chan struct{}, 1)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		loads.Add(1)
		if block.Load() {
			started <- struct{}{}
			<-release
			_, _ = w.Write(vosauthtest.JWKS(k1, k2))
			return
		}
		_, _ = w.Write(vosauthtest.JWKS(k1))
	}))
	defer srv.Close()
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	c := vosauth.NewCache(srv.URL, srv.Client(), func() time.Time { return now }, func(err error) { t.Errorf("load failed: %v", err) })
	if c.Key(context.Background(), "k1") == nil {
		t.Fatal("k1 not found after first load")
	}
	now = now.Add(vosauth.RefetchInterval)
	block.Store(true)

	within := func(what string, f func()) {
		t.Helper()
		done := make(chan struct{})
		go func() { f(); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s blocks while the JWKS loads", what)
		}
	}

	// The first caller with an unknown kid starts the load and then goes
	// away.
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	results := make(chan bool, 9)
	go func() { results <- c.Key(firstCtx, "k2") != nil }()
	select {
	case <-started:
	case <-time.After(5 * time.Second):
		t.Fatal("load did not start")
	}
	cancelFirst()

	within("a known kid", func() {
		if c.Key(context.Background(), "k1") == nil {
			t.Error("k1 lost during the load")
		}
	})
	within("a caller that gave up", func() {
		gone, cancel := context.WithCancel(context.Background())
		cancel()
		if c.Key(gone, "k2") != nil {
			t.Error("key for a caller that gave up")
		}
	})
	for range 8 {
		go func() { results <- c.Key(context.Background(), "k2") != nil }()
	}
	close(release)
	for range 9 {
		select {
		case ok := <-results:
			if !ok {
				t.Error("k2 not found by a concurrent caller")
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent caller did not return")
		}
	}
	if loads.Load() != 2 {
		t.Fatalf("loads = %d, want 2", loads.Load())
	}
}

// issuerFunc is an IssuerFrom for the tests.
type issuerFunc func(context.Context) (string, error)

func (f issuerFunc) Get(ctx context.Context) (string, error) { return f(ctx) }

func TestCallGuard(t *testing.T) {
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	k := vosauthtest.NewKey(t, "k1")
	keys := vosauth.KeySet{}
	parsed, err := vosauth.ParseJWKS(vosauthtest.JWKS(k))
	if err != nil {
		t.Fatal(err)
	}
	for kid, pub := range parsed {
		keys[kid] = pub
	}
	clock := func() time.Time { return now }
	dynamic := issuerFunc(func(context.Context) (string, error) { return issuer, nil })
	failing := issuerFunc(func(context.Context) (string, error) { return issuer, errors.New("discovery down") })
	other := issuerFunc(func(context.Context) (string, error) { return "https://other.example", nil })
	empty := issuerFunc(func(context.Context) (string, error) { return "", nil })
	discovery := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": issuer})
	}))
	t.Cleanup(discovery.Close)
	var reached bool
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true })
	for _, tc := range []struct {
		name  string
		guard vosauth.CallGuard
		ok    bool
	}{
		{"fixed issuer", vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: client, Now: clock}, true},
		{"dynamic issuer", vosauth.CallGuard{Keys: keys, IssuerFrom: dynamic, ModuleID: client, Now: clock}, true},
		{"issuer from discovery", vosauth.CallGuard{Keys: keys, IssuerFrom: vosauth.NewIssuer(discovery.URL, discovery.Client(), vosauth.IssuerOptions{}), ModuleID: client, Now: clock}, true},
		{"error of Get", vosauth.CallGuard{Keys: keys, IssuerFrom: failing, ModuleID: client, Now: clock}, false},
		{"dynamic issuer of another core", vosauth.CallGuard{Keys: keys, IssuerFrom: other, ModuleID: client, Now: clock}, false},
		{"empty dynamic issuer", vosauth.CallGuard{Keys: keys, IssuerFrom: empty, ModuleID: client, Now: clock}, false},
		{"both issuers", vosauth.CallGuard{Keys: keys, Issuer: issuer, IssuerFrom: dynamic, ModuleID: client, Now: clock}, false},
		{"no issuer", vosauth.CallGuard{Keys: keys, ModuleID: client, Now: clock}, false},
		{"no keys", vosauth.CallGuard{Issuer: issuer, ModuleID: client, Now: clock}, false},
		{"no keys, dynamic issuer", vosauth.CallGuard{IssuerFrom: dynamic, ModuleID: client, Now: clock}, false},
		{"other module", vosauth.CallGuard{Keys: keys, Issuer: issuer, ModuleID: "kasse", Now: clock}, false},
	} {
		for _, refused := range []bool{false, true} {
			name := tc.name
			if refused {
				name += ", with Refused"
			}
			t.Run(name, func(t *testing.T) {
				reached = false
				var seen []string
				if refused {
					tc.guard.Refused = func(r *http.Request) { seen = append(seen, r.URL.Path) }
				}
				r := httptest.NewRequest("GET", "/vos/health", nil)
				r.Header.Set("Authorization", "Bearer "+k.CallToken(t, issuer, client, "GET", "/vos/health", now))
				w := httptest.NewRecorder()
				tc.guard.Wrap(next).ServeHTTP(w, r)
				if reached != tc.ok {
					t.Fatalf("reached = %v, want %v", reached, tc.ok)
				}
				if tc.ok {
					if len(seen) != 0 {
						t.Fatalf("Refused called for a valid call: %v", seen)
					}
					return
				}
				if w.Code != http.StatusUnauthorized || w.Body.String() != vosauth.RejectBody || w.Header().Get("WWW-Authenticate") != "Bearer" {
					t.Fatalf("refusal: %d %q %q", w.Code, w.Header().Get("WWW-Authenticate"), w.Body.String())
				}
				if want := map[bool]int{false: 0, true: 1}[refused]; len(seen) != want || (want == 1 && seen[0] != "/vos/health") {
					t.Fatalf("Refused saw %v, want %d call with the path", seen, want)
				}
			})
		}
	}
}
