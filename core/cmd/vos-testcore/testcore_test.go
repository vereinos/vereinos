package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"image/png"
	"io"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"vereinos.org/vereinos/sdk/vosconform"
)

const (
	testSecret = "c2VjcmV0LW9mLXRoZS1tb2R1bGUtZm9yLXRlc3RzLW9ubHk"
	moduleHost = "imkerei-test2345.localhost:8399"
	moduleURL  = "http://" + moduleHost
	wantCSP    = "default-src 'self'; script-src 'self' http://localhost:8399; connect-src 'self' http://localhost:8399; frame-ancestors 'none'"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// fakeModule stands in for the module container: it counts its requests
// and answers /vos/health only with a call token.
type fakeModule struct {
	srv   *httptest.Server
	calls atomic.Int32
}

func newFakeModule(t *testing.T) *fakeModule {
	t.Helper()
	f := &fakeModule{}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if r.URL.Path == "/vos/health" {
			tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || header(t, tok)["typ"] != "vos-call+jwt" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			_, _ = w.Write([]byte(`{"status":"ok"}`))
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte("<!doctype html><title>Imkerei</title>"))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func newCore(t *testing.T, mod *fakeModule, selftest string) *TestCore {
	t.Helper()
	return newCoreWith(t, mod, selftest, nil)
}

// newCoreWith is newCore with partial, the rights of Kai.
func newCoreWith(t *testing.T, mod *fakeModule, selftest string, partial []string) *TestCore {
	t.Helper()
	return newCoreMixed(t, mod, selftest, partial, nil)
}

// newCoreMixed is newCoreWith with mixed, the rights of Lea.
func newCoreMixed(t *testing.T, mod *fakeModule, selftest string, partial, mixed []string) *TestCore {
	t.Helper()
	return newCoreFrom(t, mod, selftest, func(c *Config) { c.PartialRights, c.MixedRights = partial, mixed })
}

// newCoreFrom is newCore with the config changed by edit.
func newCoreFrom(t *testing.T, mod *fakeModule, selftest string, edit func(*Config)) *TestCore {
	t.Helper()
	dir := t.TempDir()
	js := filepath.Join(dir, "topbar.v1.js")
	nav := filepath.Join(dir, "nav.v1.js")
	if err := os.WriteFile(js, []byte("/* bar */"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(nav, []byte("/* nav */"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := Config{
		ManifestPath: filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"),
		Secret:       testSecret, TopbarJS: js, NavJS: nav,
		Rights:   []string{"imkerei.staende.lesen", "imkerei.staende.schreiben"},
		Upstream: mod.srv.URL, SelftestUpstream: selftest, Logger: quiet,
	}
	edit(&cfg)
	tc, err := New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(tc.Close)
	return tc
}

// do sends one request to the handler of the test core.
func do(t *testing.T, h http.Handler, method, target string, body io.Reader, edit func(*http.Request)) *http.Response {
	t.Helper()
	r := httptest.NewRequest(method, target, body)
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result()
}

func header(t *testing.T, tok string) map[string]any {
	t.Helper()
	h, _, _ := strings.Cut(tok, ".")
	data, err := base64.RawURLEncoding.DecodeString(h)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestCheckAddr(t *testing.T) {
	for _, tc := range []struct {
		addr string
		ok   bool
	}{
		{"127.0.0.1:8399", true},
		{"0.0.0.0:8399", false},
		{":8399", false},
		{"localhost:8399", false},
		{"[::1]:8399", false},
		{"192.168.1.20:8399", false},
		{"127.0.0.1:8400", false},
		{"127.0.0.2:8399", false},
		{"127.0.0.1", false},
	} {
		t.Run(tc.addr, func(t *testing.T) {
			if err := checkAddr(tc.addr); (err == nil) != tc.ok {
				t.Fatalf("checkAddr(%q) = %v, want ok=%v", tc.addr, err, tc.ok)
			}
		})
	}
}

func TestRunRefusesOtherAddresses(t *testing.T) {
	for _, addr := range []string{"0.0.0.0:8399", ":8399", "[::]:8399"} {
		t.Run(addr, func(t *testing.T) {
			err := run(quiet, []string{"-addr", addr, "-manifest", "x", "-secret-file", "x", "-rights", "x"})
			if err == nil || !strings.Contains(err.Error(), "refused") {
				t.Fatalf("run with %s: %v, want refused", addr, err)
			}
		})
	}
}

func TestNewChecksRights(t *testing.T) {
	for _, tc := range []struct {
		name, module string
		rights       []string
		ok           bool
	}{
		{"right outside provides.rights", "imkerei", []string{"core.admin"}, false},
		{"no rights, module with provides.rights", "imkerei", nil, false},
		{"right of the module", "imkerei", []string{"imkerei.staende.lesen"}, true},
		{"no rights, module without provides.rights", "chat", nil, true},
		{"a right, module without provides.rights", "chat", []string{"imkerei.staende.lesen"}, false},
		{"partial right of the module", "finanzen", []string{"finanzen.lesen", "+finanzen.teilkasse"}, true},
		{"partial right outside provides.rights", "finanzen", []string{"finanzen.lesen", "+imkerei.staende.lesen"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := newFakeModule(t)
			// A right with + is one of Kai (-partial-rights).
			var rights, partial []string
			for _, r := range tc.rights {
				if p, ok := strings.CutPrefix(r, "+"); ok {
					partial = append(partial, p)
				} else {
					rights = append(rights, r)
				}
			}
			core, err := New(Config{ManifestPath: filepath.Join("..", "..", "..", "modules", tc.module, "module.json"),
				Secret: testSecret, Rights: rights, PartialRights: partial, Upstream: mod.srv.URL, Logger: quiet})
			if (err == nil) != tc.ok {
				t.Fatalf("New: %v, want ok=%v", err, tc.ok)
			}
			if core != nil {
				core.Close()
			}
		})
	}
}

// An empty -rights stops run for the imkerei at New; for the chat New
// accepts the same empty list (run itself would then listen on 8399).
func TestRunEmptyRights(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := func(id string) string { return filepath.Join("..", "..", "..", "modules", id, "module.json") }
	err := run(quiet, []string{"-manifest", manifest("imkerei"), "-secret-file", secret, "-rights", ""})
	if err == nil || !strings.Contains(err.Error(), "at least one right") {
		t.Fatalf("imkerei without rights: %v, want refused", err)
	}
	if _, err := New(Config{ManifestPath: manifest("chat"), Secret: testSecret, Logger: quiet}); err != nil {
		t.Fatalf("chat without rights: %v", err)
	}
}

// The stand-ins for notifications and counters answer 202 with the right
// secret, else 401, and never echo the body.
func TestDiscard(t *testing.T) {
	const marker = "Subject-sub-bernd-Q9z"
	big := strings.Repeat("x", maxDiscard+1024) + marker
	for _, path := range []string{"/api/v1/module/notifications", "/api/v1/module/counters"} {
		for _, tc := range []struct {
			name, user, secret string
			auth               bool
			body               string
			status             int
		}{
			{"right secret", "imkerei", testSecret, true, `{"kind":"message","subjects":["` + marker + `"]}`, 202},
			{"right secret, big body", "imkerei", testSecret, true, big, 202},
			{"wrong secret", "imkerei", "wrong", true, marker, 401},
			{"other client", "chat", testSecret, true, marker, 401},
			{"no secret", "", "", false, marker, 401},
		} {
			t.Run(path+" "+tc.name, func(t *testing.T) {
				core := newCore(t, newFakeModule(t), "")
				resp := do(t, core.Handler(), http.MethodPost, "http://127.0.0.1:8399"+path, strings.NewReader(tc.body), func(r *http.Request) {
					r.Header.Set("Content-Type", "application/json")
					if tc.auth {
						r.SetBasicAuth(tc.user, tc.secret)
					}
				})
				if resp.StatusCode != tc.status {
					t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
				}
				data, _ := io.ReadAll(resp.Body)
				if strings.Contains(string(data), marker) || strings.Contains(string(data), "xxxx") {
					t.Fatalf("answer echoes the body: %q", data)
				}
				if got := core.members.Load(); got != membersPending {
					t.Fatalf("members status %v, want it untouched", got)
				}
			})
		}
	}
	core := newCore(t, newFakeModule(t), "")
	resp := do(t, core.Handler(), http.MethodGet, "http://127.0.0.1:8399/api/v1/module/counters", nil, func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
	if resp.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET counters: status %d, want 405", resp.StatusCode)
	}
}

// authorizeURL is a sign-in request of the module.
func authorizeURL(challenge, nonce, redirect string) string {
	q := url.Values{
		"response_type": {"code"}, "client_id": {"imkerei"}, "redirect_uri": {redirect}, "scope": {"openid"},
		"state": {"st-1"}, "nonce": {nonce}, "code_challenge": {challenge}, "code_challenge_method": {"S256"},
	}
	return "http://localhost:8399/oidc/authorize?" + q.Encode()
}

func codeFrom(t *testing.T, resp *http.Response) string {
	t.Helper()
	if resp.StatusCode != http.StatusFound {
		t.Fatalf("authorize: status %d", resp.StatusCode)
	}
	loc, err := url.Parse(resp.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if loc.Scheme+"://"+loc.Host+loc.Path != moduleURL+"/callback" {
		t.Fatalf("redirect to %s", loc)
	}
	q := loc.Query()
	if q.Get("state") != "st-1" || q.Get("iss") != PublicURL {
		t.Fatalf("redirect without state or iss: %s", loc)
	}
	if q.Get("code") == "" {
		t.Fatalf("no code: %s", loc)
	}
	return q.Get("code")
}

func redeem(t *testing.T, h http.Handler, code, verifier, redirect, secret string) *http.Response {
	t.Helper()
	form := url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirect}, "code_verifier": {verifier}}
	return do(t, h, http.MethodPost, "http://127.0.0.1:8399/oidc/token", strings.NewReader(form.Encode()), func(r *http.Request) {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		r.SetBasicAuth("imkerei", secret)
	})
}

func TestAuthorizeAndToken(t *testing.T) {
	const verifier = "verifier-of-the-test-0123456789-abcdefghijklmn"
	challenge := s256(verifier)
	redirect := moduleURL + "/callback"
	for _, tc := range []struct {
		name                 string
		authRedirect         string
		authChallenge, nonce string
		verifier, tokenRedir string
		secret               string
		wantAuth             int
		wantAuthError        string
		wantToken            int
		wantTokenError       string
	}{
		{name: "valid", authRedirect: redirect, authChallenge: challenge, nonce: "n-1", verifier: verifier, tokenRedir: redirect, secret: testSecret, wantAuth: 302, wantToken: 200},
		{name: "wrong PKCE verifier", authRedirect: redirect, authChallenge: challenge, nonce: "n-1", verifier: verifier + "x", tokenRedir: redirect, secret: testSecret, wantAuth: 302, wantToken: 400, wantTokenError: "invalid_grant"},
		{name: "plain challenge", authRedirect: redirect, authChallenge: "short", nonce: "n-1", wantAuth: 302, wantAuthError: "invalid_request"},
		{name: "foreign redirect_uri", authRedirect: "http://evil.localhost:8399/callback", authChallenge: challenge, nonce: "n-1", wantAuth: 400},
		{name: "redirect_uri of another path", authRedirect: moduleURL + "/other", authChallenge: challenge, nonce: "n-1", wantAuth: 400},
		{name: "token with other redirect_uri", authRedirect: redirect, authChallenge: challenge, nonce: "n-1", verifier: verifier, tokenRedir: moduleURL + "/other", secret: testSecret, wantAuth: 302, wantToken: 400, wantTokenError: "invalid_grant"},
		{name: "wrong secret", authRedirect: redirect, authChallenge: challenge, nonce: "n-1", verifier: verifier, tokenRedir: redirect, secret: "wrong", wantAuth: 302, wantToken: 401, wantTokenError: "invalid_client"},
		{name: "no nonce", authRedirect: redirect, authChallenge: challenge, nonce: "", wantAuth: 302, wantAuthError: "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCore(t, newFakeModule(t), "").Handler()
			resp := do(t, h, http.MethodGet, authorizeURL(tc.authChallenge, tc.nonce, tc.authRedirect), nil, nil)
			if resp.StatusCode != tc.wantAuth {
				t.Fatalf("authorize: status %d, want %d", resp.StatusCode, tc.wantAuth)
			}
			if tc.wantAuth != 302 {
				if loc := resp.Header.Get("Location"); loc != "" {
					t.Fatalf("authorize redirected to %s", loc)
				}
				return
			}
			if tc.wantAuthError != "" {
				loc, _ := url.Parse(resp.Header.Get("Location"))
				if got := loc.Query().Get("error"); got != tc.wantAuthError || loc.Query().Get("code") != "" {
					t.Fatalf("authorize: %s, want error %s", loc, tc.wantAuthError)
				}
				return
			}
			code := codeFrom(t, resp)
			tr := redeem(t, h, code, tc.verifier, tc.tokenRedir, tc.secret)
			body, _ := io.ReadAll(tr.Body)
			if tr.StatusCode != tc.wantToken {
				t.Fatalf("token: status %d (%s), want %d", tr.StatusCode, body, tc.wantToken)
			}
			if tc.wantTokenError != "" && !strings.Contains(string(body), `"`+tc.wantTokenError+`"`) {
				t.Fatalf("token: %s, want %s", body, tc.wantTokenError)
			}
			if tc.wantToken == 200 {
				// A code is good for one redemption only.
				if again := redeem(t, h, code, tc.verifier, tc.tokenRedir, tc.secret); again.StatusCode != 400 {
					t.Fatalf("second redemption: status %d", again.StatusCode)
				}
			}
		})
	}
}

// publicKey reads the single key of a JWKS.
func publicKey(t *testing.T, data []byte) (*ecdsa.PublicKey, string) {
	t.Helper()
	var set struct {
		Keys []struct{ Kty, Crv, X, Y, Kid, Alg string }
	}
	if err := json.Unmarshal(data, &set); err != nil || len(set.Keys) != 1 {
		t.Fatalf("jwks %s: %v", data, err)
	}
	k := set.Keys[0]
	if k.Kty != "EC" || k.Crv != "P-256" || k.Alg != "ES256" {
		t.Fatalf("jwk %+v", k)
	}
	x, _ := base64.RawURLEncoding.DecodeString(k.X)
	y, _ := base64.RawURLEncoding.DecodeString(k.Y)
	raw := append(append([]byte{4}, x...), y...)
	pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), raw)
	if err != nil {
		t.Fatal(err)
	}
	return pub, k.Kid
}

func TestIDTokenVerifiesAgainstJWKS(t *testing.T) {
	const verifier = "another-verifier-of-the-test-0123456789-abcdef"
	h := newCore(t, newFakeModule(t), "").Handler()
	code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-42", moduleURL+"/callback"), nil, nil))
	tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
	var out struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(tr.Body).Decode(&out); err != nil || out.IDToken == "" {
		t.Fatalf("token answer: %v", err)
	}
	keys := do(t, h, http.MethodGet, "http://127.0.0.1:8399/oidc/jwks", nil, nil)
	data, _ := io.ReadAll(keys.Body)
	pub, kid := publicKey(t, data)

	parts := strings.Split(out.IDToken, ".")
	if len(parts) != 3 {
		t.Fatalf("id token has %d parts", len(parts))
	}
	hd := header(t, out.IDToken)
	if hd["alg"] != "ES256" || hd["typ"] != "JWT" || hd["kid"] != kid {
		t.Fatalf("header %v, kid of jwks %s", hd, kid)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if len(sig) != 64 || !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the ID token does not verify against /oidc/jwks")
	}
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var c map[string]any
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]any{"iss": PublicURL, "aud": "imkerei", "nonce": "nonce-42", "sub": anna.Sub, "name": anna.Name} {
		if c[k] != want {
			t.Errorf("claim %s = %v, want %v", k, c[k], want)
		}
	}
	for _, k := range []string{"exp", "iat", "auth_time"} {
		if _, ok := c[k].(float64); !ok {
			t.Errorf("claim %s missing", k)
		}
	}
	rights, _ := json.Marshal(c["vos_rights"])
	if string(rights) != `["imkerei.staende.lesen","imkerei.staende.schreiben"]` {
		t.Errorf("vos_rights = %s", rights)
	}
	if _, ok := c["email"]; ok {
		t.Error("the ID token carries an e-mail address")
	}
}

func TestModuleHost(t *testing.T) {
	for _, tc := range []struct {
		name, path string
		status     int
		reachesMod bool
	}{
		{"surface", "/", 200, true},
		{"app route", "/apiaries/1", 200, true},
		{"health", "/vos/health", 404, false},
		{"export", "/vos/export", 404, false},
		{"erase", "/vos/erase", 404, false},
		{"encoded", "/%76os/health", 404, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mod := newFakeModule(t)
			h := newCore(t, mod, "").Handler()
			resp := do(t, h, http.MethodGet, moduleURL+tc.path, nil, nil)
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			if got := mod.calls.Load() > 0; got != tc.reachesMod {
				t.Fatalf("module reached: %v, want %v", got, tc.reachesMod)
			}
			if tc.status == 200 {
				if got := resp.Header.Get("Content-Security-Policy"); got != wantCSP {
					t.Fatalf("CSP %q, want %q", got, wantCSP)
				}
				// The ceiling allows the tile host and the geocoder of the
				// test core instead of those of the manifest.
				const test = " http://" + TileHost + " http://" + GeocoderHost + ";"
				if csp := resp.Header.Values("Content-Security-Policy"); len(csp) != 2 || !strings.Contains(csp[1], "img-src 'self' data: blob:"+test) ||
					!strings.Contains(csp[1], "connect-src 'self' http://localhost:8399"+test) || strings.Contains(csp[1], "openstreetmap") {
					t.Fatalf("ceiling %q", csp)
				}
				if resp.Header.Get("X-Frame-Options") != "DENY" {
					t.Fatal("no X-Frame-Options of the ingress")
				}
			}
		})
	}
}

func TestDirectory(t *testing.T) {
	for _, tc := range []struct {
		name, user, secret string
		status             int
		after              string
	}{
		{"right secret", "imkerei", testSecret, 200, membersOK},
		{"wrong secret", "imkerei", "wrong", 401, membersRefused},
		{"other client", "chat", testSecret, 401, membersRefused},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := newCore(t, newFakeModule(t), "")
			h := core.Handler()
			resp := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/members", nil, func(r *http.Request) { r.SetBasicAuth(tc.user, tc.secret) })
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			if got := core.members.Load(); got != tc.after {
				t.Fatalf("members status %v, want %s", got, tc.after)
			}
			if tc.status != 200 {
				return
			}
			var body struct{ Members []Person }
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || len(body.Members) != 3 {
				t.Fatalf("members %v, %v", body, err)
			}
			if !slices.IsSortedFunc(body.Members, func(a, b Person) int { return strings.Compare(a.Sub, b.Sub) }) {
				t.Fatal("not sorted by sub")
			}
			etag := resp.Header.Get("ETag")
			again := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/members", nil, func(r *http.Request) {
				r.SetBasicAuth(tc.user, tc.secret)
				r.Header.Set("If-None-Match", etag)
			})
			if again.StatusCode != http.StatusNotModified {
				t.Fatalf("with ETag: status %d", again.StatusCode)
			}
		})
	}
}

func TestRoleDirectory(t *testing.T) {
	const path = "http://127.0.0.1:8399/api/v1/module/roles"
	for _, tc := range []struct {
		name, user, secret string
		status             int
	}{
		{"right secret", "imkerei", testSecret, 200},
		{"wrong secret", "imkerei", "wrong", 401},
		{"other client", "chat", testSecret, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := newCore(t, newFakeModule(t), "")
			h := core.Handler()
			resp := do(t, h, http.MethodGet, path, nil, func(r *http.Request) { r.SetBasicAuth(tc.user, tc.secret) })
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			// The status tells about the member directory only.
			if got := core.members.Load(); got != membersPending {
				t.Fatalf("members status %v, want %s", got, membersPending)
			}
			if tc.status != 200 {
				if resp.Header.Get("WWW-Authenticate") == "" {
					t.Fatal("401 without WWW-Authenticate")
				}
				return
			}
			if cc := resp.Header.Get("Cache-Control"); cc != "private, no-cache" {
				t.Fatalf("Cache-Control %q", cc)
			}
			var body struct{ Roles []Role }
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			want := []Role{{"abteilungskasse", "Abteilungskasse", []string{kai.Sub}}, {"kasse", "Kasse", []string{clara.Sub}}, {"trainer", "Trainer", []string{anna.Sub, bernd.Sub}}}
			if !slices.EqualFunc(body.Roles, want, func(a, b Role) bool {
				return a.ID == b.ID && a.Name == b.Name && slices.Equal(a.Members, b.Members)
			}) {
				t.Fatalf("roles %+v", body.Roles)
			}
			if !slices.IsSortedFunc(body.Roles, func(a, b Role) int { return strings.Compare(a.ID, b.ID) }) {
				t.Fatal("not sorted by id")
			}
			for _, r := range body.Roles {
				if !slices.IsSorted(r.Members) {
					t.Fatalf("holders of %s not sorted", r.ID)
				}
			}
			etag := resp.Header.Get("ETag")
			if !strings.HasPrefix(etag, `"`) {
				t.Fatalf("no strong ETag: %q", etag)
			}
			again := do(t, h, http.MethodGet, path, nil, func(r *http.Request) {
				r.SetBasicAuth(tc.user, tc.secret)
				r.Header.Set("If-None-Match", etag)
			})
			if again.StatusCode != http.StatusNotModified {
				t.Fatalf("with ETag: status %d", again.StatusCode)
			}
		})
	}
}

func TestHelperDirectory(t *testing.T) {
	const path = "http://127.0.0.1:8399/api/v1/module/helpers"
	for _, tc := range []struct {
		name, user, secret string
		status             int
	}{
		{"right secret", "imkerei", testSecret, 200},
		{"wrong secret", "imkerei", "wrong", 401},
		{"other client", "chat", testSecret, 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			core := newCore(t, newFakeModule(t), "")
			h := core.Handler()
			resp := do(t, h, http.MethodGet, path, nil, func(r *http.Request) { r.SetBasicAuth(tc.user, tc.secret) })
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			if got := core.members.Load(); got != membersPending {
				t.Fatalf("members status %v, want %s", got, membersPending)
			}
			if tc.status != 200 {
				if resp.Header.Get("WWW-Authenticate") == "" {
					t.Fatal("401 without WWW-Authenticate")
				}
				return
			}
			body, err := io.ReadAll(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if err := vosconform.ValidateHelpers(body); err != nil {
				t.Fatal(err)
			}
			var d struct{ Helpers []Helper }
			if err := json.Unmarshal(body, &d); err != nil {
				t.Fatal(err)
			}
			want := []Helper{{anna.Sub, bernd.Sub, bernd.Name, false}, {anna.Sub, tom.Sub, tom.Name, true}, {clara.Sub, gina.Sub, gina.Name, true}}
			if !slices.Equal(d.Helpers, want) {
				t.Fatalf("helpers %+v", d.Helpers)
			}
			for _, m := range members {
				if m.Sub == tom.Sub || m.Sub == gina.Sub {
					t.Fatal("a guest in the member directory")
				}
			}
			etag := resp.Header.Get("ETag")
			if !strings.HasPrefix(etag, `"`) || resp.Header.Get("Cache-Control") != "private, no-cache" {
				t.Fatalf("ETag %q, Cache-Control %q", etag, resp.Header.Get("Cache-Control"))
			}
			again := do(t, h, http.MethodGet, path, nil, func(r *http.Request) {
				r.SetBasicAuth(tc.user, tc.secret)
				r.Header.Set("If-None-Match", etag)
			})
			if again.StatusCode != http.StatusNotModified {
				t.Fatalf("with ETag: status %d", again.StatusCode)
			}
		})
	}
}

func TestStatusExitCode(t *testing.T) {
	for _, tc := range []struct {
		st       Status
		optional bool
		want     int
	}{
		{Status{"ok", membersOK}, false, 0},
		{Status{"ok", membersPending}, false, 1},
		{Status{"unreachable", membersOK}, false, 1},
		{Status{"ok", membersRefused}, false, 3},
		{Status{"unreachable", membersRefused}, false, 3},
		{Status{"ok", membersOK}, true, 0},
		{Status{"ok", membersPending}, true, 0},
		{Status{"unreachable", membersPending}, true, 1},
		{Status{"ok", membersRefused}, true, 3},
	} {
		if got := tc.st.exitCode(tc.optional); got != tc.want {
			t.Errorf("%+v optional=%v: %d, want %d", tc.st, tc.optional, got, tc.want)
		}
	}
}

func TestProbeCmdArgs(t *testing.T) {
	for _, args := range [][]string{{"-unknown"}, {"extra"}} {
		var out bytes.Buffer
		if code := probeCmd(&out, args); code != 3 {
			t.Errorf("probe %q: %d, want 3", args, code)
		}
	}
}

func TestStatusCallsHealthWithCallToken(t *testing.T) {
	core := newCore(t, newFakeModule(t), "")
	h := core.Handler()
	resp := do(t, h, http.MethodGet, "http://127.0.0.1:8399"+StatusPath, nil, nil)
	data, _ := io.ReadAll(resp.Body)
	st, err := parseStatus(data)
	if err != nil || st.Module != "ok" || st.Members != membersPending {
		t.Fatalf("status %s: %v", data, err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()
	var out bytes.Buffer
	if code := probe(&out, srv.URL+StatusPath, false); code != 1 {
		t.Fatalf("probe before the directory call: %d (%s)", code, out.String())
	}
	if code := probe(&out, srv.URL+StatusPath, true); code != 0 {
		t.Fatalf("probe -members-optional before the directory call: %d (%s)", code, out.String())
	}
	do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/members", nil, func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
	if code := probe(&out, srv.URL+StatusPath, false); code != 0 {
		t.Fatalf("probe when ready: %d (%s)", code, out.String())
	}
}

func TestTopbar(t *testing.T) {
	for _, tc := range []struct {
		name, origin string
		cors         bool
	}{
		{"module page", moduleURL, true},
		{"other origin", "http://evil.localhost:8399", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newCore(t, newFakeModule(t), "").Handler()
			resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) { r.Header.Set("Origin", tc.origin) })
			if resp.StatusCode != 200 {
				t.Fatalf("status %d", resp.StatusCode)
			}
			got := resp.Header.Get("Access-Control-Allow-Origin")
			if (got == tc.origin) != tc.cors || (tc.cors && resp.Header.Get("Access-Control-Allow-Credentials") != "true") {
				t.Fatalf("CORS %q for %s", got, tc.origin)
			}
			var body struct {
				Account struct{ DisplayName string }
				CoreURL string
				Modules []struct{ ID, URL string }
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatal(err)
			}
			if body.Account.DisplayName != anna.Name || body.CoreURL != PublicURL || len(body.Modules) != 1 || body.Modules[0].URL != moduleURL+"/" {
				t.Fatalf("topbar %+v", body)
			}
		})
	}
	h := newCore(t, newFakeModule(t), "").Handler()
	for _, tc := range []struct{ path, body string }{
		{"/sdk/topbar.v1.js", "/* bar */"},
		{"/sdk/nav.v1.js", "/* nav */"},
	} {
		resp := do(t, h, http.MethodGet, "http://localhost:8399"+tc.path, nil, nil)
		body, _ := io.ReadAll(resp.Body)
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") ||
			resp.Header.Get("Cache-Control") != "no-cache" || string(body) != tc.body {
			t.Fatalf("%s: %d %s %q", tc.path, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
	}
}

func TestSelftestPage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the self-test page is served on a unix socket, as in the container")
	}
	dir, err := os.MkdirTemp("", "vtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	up, stop, err := serveSelftest(filepath.Join(dir, "s.sock"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	h := newCore(t, newFakeModule(t), up).Handler()
	resp := do(t, h, http.MethodGet, "http://selftest-test2345.localhost:8399/", nil, nil)
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != wantCSP {
		t.Fatalf("self-test page: %d, CSP %q", resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
	}
	// The page of the ceiling keeps its loose CSP, and the ingress adds the
	// ceiling after it.
	ceiling := do(t, h, http.MethodGet, "http://selftest-test2345.localhost:8399/obergrenze/", nil, nil)
	if csp := ceiling.Header.Values("Content-Security-Policy"); ceiling.StatusCode != 200 || len(csp) != 2 || csp[0] != ceilingPageCSP ||
		!strings.Contains(csp[1], "connect-src 'self' http://localhost:8399;") || !strings.Contains(csp[1], "; worker-src 'self'; ") {
		t.Fatalf("page of the ceiling: %d, CSP %q", ceiling.StatusCode, csp)
	}
	// The self-test is no module of the project: a request for a worker
	// script gets the script of the core that unregisters the worker.
	sw := do(t, h, http.MethodGet, "http://selftest-test2345.localhost:8399/sw.js", nil, func(r *http.Request) { r.Header.Set("Service-Worker", "script") })
	if b, _ := io.ReadAll(sw.Body); sw.StatusCode != 200 || !strings.Contains(string(b), "self.registration.unregister()") {
		t.Fatalf("worker script of the self-test: %d %q", sw.StatusCode, b)
	}
	// A web worker reaches the self-test and carries its default CSP and
	// the ceiling, which allows workers of its own origin only.
	wk := do(t, h, http.MethodGet, "http://selftest-test2345.localhost:8399/selftest-worker.js", nil, func(r *http.Request) { r.Header.Set("Sec-Fetch-Dest", "worker") })
	if b, _ := io.ReadAll(wk.Body); wk.StatusCode != 200 || !strings.Contains(string(b), "postMessage(report)") {
		t.Fatalf("web worker of the self-test: %d %q", wk.StatusCode, b)
	}
	if csp := wk.Header.Values("Content-Security-Policy"); len(csp) != 2 || csp[0] != wantCSP ||
		!strings.Contains(csp[1], "; worker-src 'self'; ") {
		t.Fatalf("web worker of the self-test: CSP %q", csp)
	}
	for _, want := range []string{"<script>", `src="/selftest.js"`, `<input type="text"`, `class="wide"`, `class="tiny"`, `class="reveal"`} {
		if !strings.Contains(string(body), want) {
			t.Errorf("page lacks %s", want)
		}
	}
	if js := do(t, h, http.MethodGet, "http://selftest-test2345.localhost:8399/selftest.js", nil, nil); js.StatusCode != 200 {
		t.Fatalf("selftest.js: %d", js.StatusCode)
	}
}

func TestNavPage(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the self-test page is served on a unix socket, as in the container")
	}
	dir, err := os.MkdirTemp("", "vtc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	up, stop, err := serveSelftest(filepath.Join(dir, "s.sock"), quiet)
	if err != nil {
		t.Fatal(err)
	}
	defer stop()
	h := newCore(t, newFakeModule(t), up).Handler()
	const host = "http://selftest-test2345.localhost:8399"

	for _, tc := range []struct {
		path, current, title string
	}{
		{"/nav/", "/nav/", "Übersicht"},
		{"/nav/einstellungen", "/nav/einstellungen", "Einstellungen"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			resp := do(t, h, http.MethodGet, host+tc.path, nil, nil)
			raw, _ := io.ReadAll(resp.Body)
			body := string(raw)
			if resp.StatusCode != 200 || resp.Header.Get("Content-Security-Policy") != wantCSP {
				t.Fatalf("%s: %d, CSP %q", tc.path, resp.StatusCode, resp.Header.Get("Content-Security-Policy"))
			}
			for _, want := range []string{
				`src="http://localhost:8399/sdk/topbar.v1.js"`, `src="http://localhost:8399/sdk/nav.v1.js"`, `src="/nav.js"`,
				`<vos-topbar core="http://localhost:8399"`, "viewport-fit=cover", `<h1 id="title">` + tc.title + "</h1>", `id="last"`,
				`<a href="` + tc.current + `" icon="`,
			} {
				if !strings.Contains(body, want) {
					t.Errorf("page lacks %s", want)
				}
			}
			if n := strings.Count(body, "<a href=\"/nav/"); n != 6 {
				t.Errorf("%d menu entries, want 6", n)
			}
			if n := strings.Count(body, `aria-current="page"`); n != 1 || !strings.Contains(body, `<a href="`+tc.current+`" icon="`) {
				t.Errorf("%d current entries", n)
			}
			// No mistakes: no inline script or style for the CSP to block.
			if strings.Count(body, "<script") != strings.Count(body, "<script src=") || strings.Contains(body, "style=") || strings.Contains(body, "<style") {
				t.Error("page has inline script or style")
			}
		})
	}
	if resp := do(t, h, http.MethodGet, host+"/nav/fehlt", nil, nil); resp.StatusCode != 404 {
		t.Errorf("unknown page: %d", resp.StatusCode)
	}
	for _, f := range []struct{ path, typ string }{{"/nav.js", "text/javascript"}, {"/nav.css", "text/css"}} {
		if resp := do(t, h, http.MethodGet, host+f.path, nil, nil); resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), f.typ) {
			t.Errorf("%s: %d %s", f.path, resp.StatusCode, resp.Header.Get("Content-Type"))
		}
	}
	// The page resets margins like Tailwind's Preflight, even the one of the bar.
	css, err := io.ReadAll(do(t, h, http.MethodGet, host+"/nav.css", nil, nil).Body)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"*, ::before, ::after { margin: 0; }", "vos-topbar { margin: 0; }"} {
		if !strings.Contains(string(css), want) {
			t.Errorf("nav.css lacks %s", want)
		}
	}

	// The top bar on the page gets CORS answers, but no tile for the page.
	resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) { r.Header.Set("Origin", host) })
	if resp.StatusCode != 200 || resp.Header.Get("Access-Control-Allow-Origin") != host {
		t.Fatalf("topbar from the page: %d, CORS %q", resp.StatusCode, resp.Header.Get("Access-Control-Allow-Origin"))
	}
	var bar struct{ Modules []struct{ ID string } }
	if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil {
		t.Fatal(err)
	}
	if len(bar.Modules) != 1 || bar.Modules[0].ID != "imkerei" {
		t.Fatalf("app grid %+v", bar.Modules)
	}
}

// TestTiles: the tile host answers every /{z}/{x}/{y}.png with the same
// gray PNG and anything else with 404; the module host stays the module.
func TestTiles(t *testing.T) {
	mod := newFakeModule(t)
	h := newCore(t, mod, "").Handler()
	for _, tc := range []struct {
		name, method, url string
		status            int
	}{
		{"tile", "GET", "http://" + TileHost + "/15/17602/10965.png", 200},
		{"zoom 0", "GET", "http://" + TileHost + "/0/0/0.png", 200},
		{"head", "HEAD", "http://" + TileHost + "/5/1/2.png", 200},
		{"upper case host", "GET", "http://TILES-test2345.localhost:8399/5/1/2.png", 200},
		{"root", "GET", "http://" + TileHost + "/", 404},
		{"no png", "GET", "http://" + TileHost + "/5/1/2.jpg", 404},
		{"letters", "GET", "http://" + TileHost + "/a/1/2.png", 404},
		{"post", "POST", "http://" + TileHost + "/5/1/2.png", 404},
		{"retina", "GET", "http://" + TileHost + "/5/1/2@2x.png", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := do(t, h, tc.method, tc.url, nil, nil)
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			if tc.status != 200 {
				return
			}
			if ct := resp.Header.Get("Content-Type"); ct != "image/png" {
				t.Errorf("Content-Type %q", ct)
			}
			if tc.method == "HEAD" {
				return
			}
			img, err := png.Decode(resp.Body)
			if err != nil {
				t.Fatal(err)
			}
			if b := img.Bounds(); b.Dx() != 256 || b.Dy() != 256 {
				t.Errorf("size %v", b)
			}
			if r, g, b, _ := img.At(10, 10).RGBA(); r != g || g != b || r == 0 || r == 0xffff {
				t.Errorf("not gray: %d %d %d", r, g, b)
			}
		})
	}
	if n := mod.calls.Load(); n != 0 {
		t.Errorf("the module got %d tile requests", n)
	}
	if resp := do(t, h, "GET", moduleURL+"/", nil, nil); resp.StatusCode != 200 || mod.calls.Load() != 1 {
		t.Errorf("module host: %d, %d calls", resp.StatusCode, mod.calls.Load())
	}
}

// TestGeocoder: the geocoder answers GET /search with the same jsonv2
// list for any query, readable by every origin, and anything else with
// 404; the module host stays the module.
func TestGeocoder(t *testing.T) {
	mod := newFakeModule(t)
	h := newCore(t, mod, "").Handler()
	for _, tc := range []struct {
		name, method, url string
		status            int
	}{
		{"search", "GET", "http://" + GeocoderHost + "/search?q=Waldweg&format=jsonv2&limit=5&accept-language=de", 200},
		{"any query", "GET", "http://" + GeocoderHost + "/search?q=x", 200},
		{"upper case host", "GET", "http://GEOCODER-test2345.localhost:8399/search?q=x", 200},
		{"root", "GET", "http://" + GeocoderHost + "/", 404},
		{"reverse", "GET", "http://" + GeocoderHost + "/reverse?lat=1&lon=2", 404},
		{"post", "POST", "http://" + GeocoderHost + "/search", 404},
	} {
		t.Run(tc.name, func(t *testing.T) {
			resp := do(t, h, tc.method, tc.url, nil, nil)
			if resp.StatusCode != tc.status {
				t.Fatalf("status %d, want %d", resp.StatusCode, tc.status)
			}
			if tc.status != 200 {
				return
			}
			if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "*" {
				t.Errorf("Access-Control-Allow-Origin %q", got)
			}
			var hits []struct {
				Lat         string `json:"lat"`
				Lon         string `json:"lon"`
				PlaceRank   int    `json:"place_rank"`
				DisplayName string `json:"display_name"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&hits); err != nil {
				t.Fatal(err)
			}
			if len(hits) != 2 || hits[0].PlaceRank != 26 || hits[0].Lat != "50.8336" || !strings.HasPrefix(hits[0].DisplayName, "Waldweg, ") {
				t.Errorf("hits %+v", hits)
			}
		})
	}
	if n := mod.calls.Load(); n != 0 {
		t.Errorf("the module got %d geocoder requests", n)
	}
}

// The account language of the test person comes from LanguageCookie of
// the browser, only as one of i18n.Codes, into the top bar and the ID token.
func TestLanguageCookie(t *testing.T) {
	const verifier = "language-verifier-of-the-test-0123456789-abcdef"
	h := newCore(t, newFakeModule(t), "").Handler()
	for _, tc := range []struct {
		name, cookie string
		want         any
	}{
		{"en", "en", "en"},
		{"zh-Hans", "zh-Hans", "zh-Hans"},
		{"unknown", "xx", nil},
		{"wrong case", "EN", nil},
		{"markup", "<b>", nil},
		{"without cookie", "", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withCookie := func(r *http.Request) {
				if tc.cookie != "" {
					r.AddCookie(&http.Cookie{Name: LanguageCookie, Value: tc.cookie})
				}
			}
			resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
				r.Header.Set("Origin", moduleURL)
				withCookie(r)
			})
			var bar struct{ Account map[string]any }
			if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("topbar: %d %v", resp.StatusCode, err)
			}
			if got, ok := bar.Account["language"]; got != tc.want || (tc.want == nil && ok) {
				t.Errorf("topbar account.language = %v (present %v), want %v", got, ok, tc.want)
			}

			code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-42", moduleURL+"/callback"), nil, withCookie))
			// The module redeems the code over the back channel, without the cookie.
			tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
			var out struct {
				IDToken string `json:"id_token"`
			}
			if err := json.NewDecoder(tr.Body).Decode(&out); err != nil {
				t.Fatal(err)
			}
			parts := strings.Split(out.IDToken, ".")
			payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var c map[string]any
			if err := json.Unmarshal(payload, &c); err != nil {
				t.Fatal(err)
			}
			if got, ok := c["locale"]; got != tc.want || (tc.want == nil && ok) {
				t.Errorf("id token locale = %v (present %v), want %v", got, ok, tc.want)
			}
		})
	}
	disc := do(t, h, http.MethodGet, "http://localhost:8399/.well-known/openid-configuration", nil, nil)
	if body, _ := io.ReadAll(disc.Body); !strings.Contains(string(body), `"locale"`) || !strings.Contains(string(body), `"vos_guest"`) {
		t.Errorf("discovery does not name locale and vos_guest: %s", body)
	}
}

// The test person comes from PersonCookie of the browser: Anna without it
// or with an unknown value, Tom and Gina as guests with the guest rights
// of the manifest, in the ID token and in the top bar.
func TestPersonCookie(t *testing.T) {
	const verifier = "person-verifier-of-the-test-0123456789-abcdefgh"
	h := newCore(t, newFakeModule(t), "").Handler()
	for _, tc := range []struct {
		name, cookie string
		want         Person
		guest        bool
		rights       string
	}{
		{"without cookie", "", anna, false, `["imkerei.staende.lesen","imkerei.staende.schreiben"]`},
		{"tom", "tom", tom, true, `["imkerei.helfen"]`},
		{"gina", "gina", gina, true, `["imkerei.helfen"]`},
		{"unknown", "bernd", anna, false, `["imkerei.staende.lesen","imkerei.staende.schreiben"]`},
		{"wrong case", "Tom", anna, false, `["imkerei.staende.lesen","imkerei.staende.schreiben"]`},
		{"a subject", tom.Sub, anna, false, `["imkerei.staende.lesen","imkerei.staende.schreiben"]`},
		{"ida", "ida", ida, false, `[]`},
		{"kai without partial rights", "kai", kai, false, `[]`},
		{"lea without mixed rights", "lea", lea, false, `[]`},
		{"ina without auditor rights", "ina", ina, false, `[]`},
		{"ole without co-auditor rights", "ole", ole, false, `[]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			withCookie := func(r *http.Request) {
				if tc.cookie != "" {
					r.AddCookie(&http.Cookie{Name: PersonCookie, Value: tc.cookie})
				}
			}
			code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-42", moduleURL+"/callback"), nil, withCookie))
			// The module redeems the code over the back channel, without the cookie.
			tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
			var out struct {
				IDToken string `json:"id_token"`
			}
			if err := json.NewDecoder(tr.Body).Decode(&out); err != nil || tr.StatusCode != http.StatusOK {
				t.Fatalf("token: %d %v", tr.StatusCode, err)
			}
			payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(out.IDToken, ".")[1])
			var c map[string]any
			if err := json.Unmarshal(payload, &c); err != nil {
				t.Fatal(err)
			}
			if c["sub"] != tc.want.Sub || c["name"] != tc.want.Name {
				t.Errorf("sub %v, name %v, want %+v", c["sub"], c["name"], tc.want)
			}
			if got, ok := c["vos_guest"]; (tc.guest && got != true) || (!tc.guest && ok) {
				t.Errorf("vos_guest = %v (present %v), want %v", got, ok, tc.guest)
			}
			if rights, _ := json.Marshal(c["vos_rights"]); string(rights) != tc.rights {
				t.Errorf("vos_rights = %s, want %s", rights, tc.rights)
			}

			resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
				r.Header.Set("Origin", moduleURL)
				withCookie(r)
			})
			var bar struct {
				Account map[string]any
				Modules []struct{ ID string }
			}
			if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil || resp.StatusCode != http.StatusOK {
				t.Fatalf("topbar: %d %v", resp.StatusCode, err)
			}
			if bar.Account["displayName"] != tc.want.Name {
				t.Errorf("topbar account.displayName = %v, want %s", bar.Account["displayName"], tc.want.Name)
			}
			if got, ok := bar.Account["guest"]; (tc.guest && got != true) || (!tc.guest && ok) {
				t.Errorf("topbar account.guest = %v (present %v), want %v", got, ok, tc.guest)
			}
			// A guest of a host who holds the module sees it, as in the core.
			// Ida holds no right, nor Kai, Lea, Ina or Ole here: the core shows them no module.
			if slices.Contains([]Person{ida, kai, lea, ina, ole}, tc.want) {
				if len(bar.Modules) != 0 {
					t.Errorf("topbar modules of Ida %+v", bar.Modules)
				}
			} else if len(bar.Modules) != 1 || bar.Modules[0].ID != "imkerei" {
				t.Errorf("topbar modules %+v", bar.Modules)
			}
		})
	}
}

// TestBackChannel: departments, register and memberships for the fees,
// behind the client secret, each valid against its contract in shape:
// pseudonyms of 43 characters, every membership of a member of the
// register and of a known fee type.
func TestBackChannel(t *testing.T) {
	core := newCore(t, newFakeModule(t), "")
	h := core.Handler()
	get := func(path, secret string) *http.Response {
		return do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/"+path, nil, func(r *http.Request) { r.SetBasicAuth("imkerei", secret) })
	}
	for _, path := range []string{"departments", "register", "memberships", "club"} {
		if resp := get(path, "wrong"); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s with a wrong secret: %d", path, resp.StatusCode)
		}
	}
	if got := core.members.Load(); got != membersRefused {
		t.Fatalf("status %v after a wrong secret", got)
	}
	var deps struct {
		Departments []Department `json:"departments"`
		FeeTypes    []FeeType    `json:"fee_types"`
	}
	var reg struct {
		Members []RegisterMember `json:"members"`
		Next    *string          `json:"next"`
	}
	var mss struct {
		Memberships []Membership `json:"memberships"`
		Next        *string      `json:"next"`
	}
	for path, v := range map[string]any{"departments": &deps, "register": &reg, "memberships": &mss} {
		resp := get(path, testSecret)
		if resp.StatusCode != http.StatusOK || resp.Header.Get("ETag") == "" {
			t.Fatalf("%s: %d", path, resp.StatusCode)
		}
		if err := json.NewDecoder(resp.Body).Decode(v); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	if got := core.members.Load(); got != membersOK {
		t.Fatalf("status %v", got)
	}
	club := get("club", testSecret)
	body, _ := io.ReadAll(club.Body)
	if club.StatusCode != http.StatusOK || club.Header.Get("ETag") == "" || string(body) != `{"name":"`+ClubName+`"}` {
		t.Fatalf("club: %d %q", club.StatusCode, body)
	}
	if err := vosconform.Validate("vos-club.v1", body); err != nil {
		t.Fatalf("club: %v", err)
	}
	if len(deps.Departments) != 2 || len(deps.FeeTypes) != 3 || len(reg.Members) != 16 || reg.Next != nil || mss.Next != nil {
		t.Fatalf("departments %d, fee types %d, members %d", len(deps.Departments), len(deps.FeeTypes), len(reg.Members))
	}
	known := map[string]bool{}
	for _, m := range reg.Members {
		if len(m.Member) != 43 || strings.ContainsAny(m.Member, "+/=") || m.MemberNumber == nil || (m.Sub != nil) != (*m.MemberNumber == "1001") {
			t.Fatalf("member %+v", m)
		}
		if m.Sub != nil && *m.Sub != ida.Sub {
			t.Fatalf("account of member 1001 %q", *m.Sub)
		}
		known[m.Member] = true
	}
	if !slices.IsSortedFunc(reg.Members, func(a, b RegisterMember) int { return strings.Compare(a.Member, b.Member) }) {
		t.Fatal("register not sorted by member")
	}
	fees := map[string]bool{}
	for _, f := range deps.FeeTypes {
		fees[f.ID] = true
	}
	if len(mss.Memberships) != 20 {
		t.Fatalf("%d memberships", len(mss.Memberships))
	}
	for _, m := range mss.Memberships {
		if !known[m.Member] || m.FeeTypeID == nil || !fees[*m.FeeTypeID] {
			t.Fatalf("membership %+v", m)
		}
	}
}

// Kai (cookie kai) signs in with exactly the rights of -partial-rights,
// sees the module in the bar with them, and holds the role
// "abteilungskasse" in the role directory.
func TestKai(t *testing.T) {
	const verifier = "kai-verifier-of-the-test-0123456789-abcdefghijk"
	core := newCoreWith(t, newFakeModule(t), "", []string{"imkerei.helfen"})
	h := core.Handler()
	withCookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: PersonCookie, Value: "kai"}) }
	code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-kai", moduleURL+"/callback"), nil, withCookie))
	tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
	var out struct {
		IDToken string `json:"id_token"`
	}
	if err := json.NewDecoder(tr.Body).Decode(&out); err != nil || tr.StatusCode != http.StatusOK {
		t.Fatalf("token: %d %v", tr.StatusCode, err)
	}
	payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(out.IDToken, ".")[1])
	var c map[string]any
	if err := json.Unmarshal(payload, &c); err != nil {
		t.Fatal(err)
	}
	if rights, _ := json.Marshal(c["vos_rights"]); c["sub"] != kai.Sub || c["name"] != "Kai Kassierer" || string(rights) != `["imkerei.helfen"]` {
		t.Fatalf("claims %v", c)
	}
	if _, ok := c["vos_guest"]; ok {
		t.Fatal("Kai is no guest")
	}
	resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
		r.Header.Set("Origin", moduleURL)
		withCookie(r)
	})
	var bar struct {
		Account map[string]any
		Modules []struct{ ID string }
	}
	if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil || bar.Account["displayName"] != kai.Name || len(bar.Modules) != 1 {
		t.Fatalf("topbar %v %+v", err, bar)
	}
	dir := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/roles", nil, func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
	var body struct{ Roles []Role }
	if err := json.NewDecoder(dir.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(body.Roles, func(r Role) bool { return r.ID == "abteilungskasse" })
	if i < 0 || body.Roles[i].Name != "Abteilungskasse" || !slices.Equal(body.Roles[i].Members, []string{kai.Sub}) {
		t.Fatalf("roles %+v", body.Roles)
	}
}

// -partial-rights reaches Kai through run; a right outside provides.rights
// stops the start.
func TestRunPartialRights(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join("..", "..", "..", "modules", "finanzen", "module.json")
	err := run(quiet, []string{"-manifest", manifest, "-secret-file", secret, "-rights", "finanzen.lesen", "-partial-rights", "finanzen.teilkasse,core.admin"})
	if err == nil || !strings.Contains(err.Error(), `"core.admin" is not in provides.rights`) {
		t.Fatalf("partial right outside provides.rights: %v, want refused", err)
	}
	if got := splitRights(" finanzen.teilkasse, ,finanzen.lesen"); !slices.Equal(got, []string{"finanzen.teilkasse", "finanzen.lesen"}) {
		t.Fatalf("splitRights %v", got)
	}
}

// Lea (cookie lea) signs in with exactly the rights of -mixed-rights and
// holds "abteilungskasse" beside Kai; Kai keeps his own rights.
func TestLea(t *testing.T) {
	h := newCoreMixed(t, newFakeModule(t), "", []string{"imkerei.helfen"}, []string{"imkerei.staende.lesen", "imkerei.helfen"}).Handler()
	for _, tc := range []struct {
		cookie string
		want   Person
		rights string
	}{
		{"lea", lea, `["imkerei.staende.lesen","imkerei.helfen"]`},
		{"kai", kai, `["imkerei.helfen"]`},
	} {
		const verifier = "lea-verifier-of-the-test-0123456789-abcdefghijk"
		withCookie := func(r *http.Request) { r.AddCookie(&http.Cookie{Name: PersonCookie, Value: tc.cookie}) }
		code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-lea", moduleURL+"/callback"), nil, withCookie))
		tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
		var out struct {
			IDToken string `json:"id_token"`
		}
		if err := json.NewDecoder(tr.Body).Decode(&out); err != nil || tr.StatusCode != http.StatusOK {
			t.Fatalf("token: %d %v", tr.StatusCode, err)
		}
		payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(out.IDToken, ".")[1])
		var c map[string]any
		if err := json.Unmarshal(payload, &c); err != nil {
			t.Fatal(err)
		}
		if rights, _ := json.Marshal(c["vos_rights"]); c["sub"] != tc.want.Sub || c["name"] != tc.want.Name || string(rights) != tc.rights {
			t.Fatalf("%s: claims %v", tc.cookie, c)
		}
		resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
			r.Header.Set("Origin", moduleURL)
			withCookie(r)
		})
		var bar struct {
			Account map[string]any
			Modules []struct{ ID string }
		}
		if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil || bar.Account["displayName"] != tc.want.Name || len(bar.Modules) != 1 {
			t.Fatalf("%s: topbar %v %+v", tc.cookie, err, bar)
		}
	}
	dir := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/roles", nil, func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
	var body struct{ Roles []Role }
	if err := json.NewDecoder(dir.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(body.Roles, func(r Role) bool { return r.ID == "abteilungskasse" })
	if i < 0 || !slices.Equal(body.Roles[i].Members, []string{kai.Sub, lea.Sub}) {
		t.Fatalf("roles %+v", body.Roles)
	}
	if !slices.Equal(roles[0].Members, []string{kai.Sub}) {
		t.Fatalf("the role directory itself changed: %+v", roles[0])
	}
}

// -mixed-rights reaches Lea through run; a right outside provides.rights
// stops the start.
func TestRunMixedRights(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join("..", "..", "..", "modules", "finanzen", "module.json")
	err := run(quiet, []string{"-manifest", manifest, "-secret-file", secret, "-rights", "finanzen.lesen", "-mixed-rights", "finanzen.lesen,core.admin"})
	if err == nil || !strings.Contains(err.Error(), `"core.admin" is not in provides.rights`) {
		t.Fatalf("mixed right outside provides.rights: %v, want refused", err)
	}
}

// Ina (cookie ina), Ole (cookie ole) and Vera (cookie vera) sign in with
// exactly the rights of -auditor-rights, -co-auditor-rights and
// -confirm-rights, in the ID token and in the top
// bar; neither holds a role, is a member or touches Anna's rights.
func TestAuditors(t *testing.T) {
	h := newCoreFrom(t, newFakeModule(t), "", func(c *Config) {
		c.AuditorRights = []string{"imkerei.staende.lesen"}
		c.CoAuditorRights = []string{"imkerei.staende.lesen", "imkerei.helfen"}
		c.ConfirmRights = []string{"imkerei.helfen"}
	}).Handler()
	for _, tc := range []struct {
		cookie string
		want   Person
		rights string
	}{
		{"ina", ina, `["imkerei.staende.lesen"]`},
		{"ole", ole, `["imkerei.staende.lesen","imkerei.helfen"]`},
		{"vera", vera, `["imkerei.helfen"]`},
		{"", anna, `["imkerei.staende.lesen","imkerei.staende.schreiben"]`},
	} {
		t.Run(tc.want.Name, func(t *testing.T) {
			const verifier = "auditor-verifier-of-the-test-0123456789-abcdefg"
			withCookie := func(r *http.Request) {
				if tc.cookie != "" {
					r.AddCookie(&http.Cookie{Name: PersonCookie, Value: tc.cookie})
				}
			}
			code := codeFrom(t, do(t, h, http.MethodGet, authorizeURL(s256(verifier), "nonce-audit", moduleURL+"/callback"), nil, withCookie))
			tr := redeem(t, h, code, verifier, moduleURL+"/callback", testSecret)
			var out struct {
				IDToken string `json:"id_token"`
			}
			if err := json.NewDecoder(tr.Body).Decode(&out); err != nil || tr.StatusCode != http.StatusOK {
				t.Fatalf("token: %d %v", tr.StatusCode, err)
			}
			payload, _ := base64.RawURLEncoding.DecodeString(strings.Split(out.IDToken, ".")[1])
			var c map[string]any
			if err := json.Unmarshal(payload, &c); err != nil {
				t.Fatal(err)
			}
			if rights, _ := json.Marshal(c["vos_rights"]); c["sub"] != tc.want.Sub || c["name"] != tc.want.Name || string(rights) != tc.rights {
				t.Fatalf("claims %v", c)
			}
			if _, ok := c["vos_guest"]; ok {
				t.Fatalf("%s is no guest", tc.want.Name)
			}
			resp := do(t, h, http.MethodGet, "http://localhost:8399/api/v1/topbar", nil, func(r *http.Request) {
				r.Header.Set("Origin", moduleURL)
				withCookie(r)
			})
			var bar struct {
				Account map[string]any
				Modules []struct{ ID string }
			}
			if err := json.NewDecoder(resp.Body).Decode(&bar); err != nil || bar.Account["displayName"] != tc.want.Name || len(bar.Modules) != 1 {
				t.Fatalf("topbar %v %+v", err, bar)
			}
		})
	}
	for _, p := range []Person{ina, ole, vera} {
		if member, _ := (personRights{}).HasMember(context.Background(), p.Sub); member {
			t.Errorf("%s has a member", p.Name)
		}
	}
	dir := do(t, h, http.MethodGet, "http://127.0.0.1:8399/api/v1/module/roles", nil, func(r *http.Request) { r.SetBasicAuth("imkerei", testSecret) })
	var body struct{ Roles []Role }
	if err := json.NewDecoder(dir.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	for _, r := range body.Roles {
		if slices.Contains(r.Members, ina.Sub) || slices.Contains(r.Members, ole.Sub) || slices.Contains(r.Members, vera.Sub) {
			t.Errorf("role %s holds an auditor: %+v", r.ID, r.Members)
		}
	}
}

// -auditor-rights, -co-auditor-rights and -confirm-rights reach Ina, Ole
// and Vera through run; a
// right outside provides.rights stops the start.
func TestRunAuditorRights(t *testing.T) {
	secret := filepath.Join(t.TempDir(), "secret")
	if err := os.WriteFile(secret, []byte(testSecret), 0o600); err != nil {
		t.Fatal(err)
	}
	manifest := filepath.Join("..", "..", "..", "modules", "finanzen", "module.json")
	for _, flag := range []string{"-auditor-rights", "-co-auditor-rights", "-confirm-rights"} {
		err := run(quiet, []string{"-manifest", manifest, "-secret-file", secret, "-rights", "finanzen.lesen", flag, "finanzen.pruefen,core.admin"})
		if err == nil || !strings.Contains(err.Error(), `"core.admin" is not in provides.rights`) {
			t.Errorf("%s with a right outside provides.rights: %v, want refused", flag, err)
		}
	}
}
