package login

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/fakecore"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosauth/vosauthtest"
)

const issuer = "https://verein.example"

type env struct {
	t    *testing.T
	core *fakecore.Core
	st   *store.Store
	db   string
	svc  *Service
	srv  *httptest.Server
	mu   sync.Mutex
	now  time.Time
}

func newEnv(t *testing.T, moduleURL string) *env {
	t.Helper()
	e := &env{t: t, now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)}
	e.core = fakecore.New(t, issuer, "chat", "client-secret")
	e.db = filepath.Join(t.TempDir(), store.FileName)
	st, err := store.Open(context.Background(), storetest.Migrated(t, e.db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.st = st
	keys := vosauth.NewCacheWith(e.core.URL()+"/oidc/jwks", e.core.Server.Client(), vosauth.CacheOptions{
		Now: e.clock, RetryAfterError: 5 * time.Second, Timeout: 5 * time.Second,
	})
	e.svc = New(Settings{ModuleURL: moduleURL, Issuer: issuer, ClientID: "chat", ClientSecret: "client-secret", CoreURL: e.core.URL()},
		st, keys, e.core.Server.Client(), e.clock)
	mux := http.NewServeMux()
	e.svc.Register(mux)
	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)
	return e
}

func (e *env) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

func (e *env) advance(d time.Duration) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(d)
}

func (e *env) get(path string, cookies ...*http.Cookie) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	for _, c := range cookies {
		req.AddCookie(c)
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body = io.NopCloser(bytes.NewReader(raw))
	return resp
}

// started is a sign-in after /login: the parameters of the authorize
// request and the binding cookie.
type started struct {
	q       url.Values
	binding *http.Cookie
}

func (e *env) start(path string) started {
	e.t.Helper()
	resp := e.get(path)
	if resp.StatusCode != http.StatusFound {
		e.t.Fatalf("/login: %d", resp.StatusCode)
	}
	u, err := url.Parse(resp.Header.Get("Location"))
	if err != nil || u.Scheme+"://"+u.Host+u.Path != issuer+"/oidc/authorize" {
		e.t.Fatalf("location %v", resp.Header.Get("Location"))
	}
	s := started{q: u.Query()}
	for _, c := range resp.Cookies() {
		if c.Name == e.svc.bindingCookie() {
			s.binding = c
		}
	}
	if s.binding == nil {
		e.t.Fatal("no binding cookie")
	}
	return s
}

// code lets the fake core issue a code for an ID token with claims.
func (e *env) code(s started, claims map[string]any) string {
	return e.core.IssueCode(s.q.Get("code_challenge"), s.q.Get("redirect_uri"), e.core.IDToken(claims))
}

func (e *env) callback(s started, code string, extra ...string) *http.Response {
	q := url.Values{"code": {code}, "state": {s.q.Get("state")}, "iss": {issuer}}
	for i := 0; i+1 < len(extra); i += 2 {
		q.Set(extra[i], extra[i+1])
	}
	return e.get("/callback?"+q.Encode(), s.binding)
}

func sessionOf(resp *http.Response, name string) *http.Cookie {
	for _, c := range resp.Cookies() {
		if c.Name == name {
			return c
		}
	}
	return nil
}

func TestSignIn(t *testing.T) {
	e := newEnv(t, "https://chat-k7m2qx9a.verein.example")
	s := e.start("/login")
	for k, want := range map[string]string{
		"response_type": "code", "client_id": "chat", "scope": "openid", "code_challenge_method": "S256",
		"redirect_uri": "https://chat-k7m2qx9a.verein.example/callback",
	} {
		if got := s.q.Get(k); got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
	if s.q.Get("state") == "" || s.q.Get("nonce") == "" || len(s.q.Get("code_challenge")) != 43 || s.q.Has("prompt") || len(s.q) != 8 {
		t.Fatalf("authorize request %v", s.q)
	}
	if !s.binding.HttpOnly || !s.binding.Secure || s.binding.Name != "__Host-chat_login" {
		t.Fatalf("binding cookie %+v", s.binding)
	}

	resp := e.callback(s, e.code(s, e.core.IDClaims("sub-ada", s.q.Get("nonce"), e.now)))
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/" {
		t.Fatalf("callback: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	c := sessionOf(resp, "__Host-chat_session")
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 3600 || c.Domain != "" {
		t.Fatalf("session cookie %+v", c)
	}
	ex, err := e.st.Export(context.Background(), "sub-ada")
	if err != nil || ex.Account == nil {
		t.Fatalf("account not stored: %+v, %v", ex, err)
	}
	req := httptest.NewRequest("GET", "/", nil)
	req.AddCookie(c)
	if sub, ok := e.svc.Subject(req); !ok || sub != "sub-ada" {
		t.Fatal("no session after sign-in")
	}

	// The database holds the hash of the cookie value, not the value.
	var all []byte
	for _, f := range []string{e.db, e.db + "-wal"} {
		raw, _ := os.ReadFile(f)
		all = append(all, raw...)
	}
	if bytes.Contains(all, []byte(c.Value)) || !bytes.Contains(all, []byte(store.HashToken(c.Value))) {
		t.Fatal("cookie value in clear in the database, or hash missing")
	}

	// The session holds exactly one hour.
	e.advance(SessionTTL - time.Second)
	if sub, ok := e.svc.Subject(req); !ok || sub != "sub-ada" {
		t.Fatal("session ended early")
	}
	e.advance(time.Second)
	if _, ok := e.svc.Subject(req); ok {
		t.Fatal("session valid after one hour")
	}
}

func TestSignInRefused(t *testing.T) {
	e := newEnv(t, "https://chat-k7m2qx9a.verein.example")
	other := vosauthtest.NewKey(t, "k-unknown")
	tests := []struct {
		name string
		// run returns the callback response of a sign-in gone wrong.
		run  func(s started) *http.Response
		code string
	}{
		{"wrong state", func(s started) *http.Response {
			c := e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now))
			return e.callback(s, c, "state", "forged")
		}, "invalid_state"},
		{"reused state", func(s started) *http.Response {
			if r := e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now))); r.StatusCode != http.StatusFound {
				t.Fatalf("first use: %d", r.StatusCode)
			}
			return e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now)))
		}, "invalid_state"},
		{"expired state", func(s started) *http.Response {
			e.advance(StateTTL)
			return e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now)))
		}, "invalid_state"},
		{"other browser", func(s started) *http.Response {
			s.binding = &http.Cookie{Name: s.binding.Name, Value: vosauth.NewSecret()}
			return e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now)))
		}, "invalid_state"},
		{"wrong iss parameter", func(s started) *http.Response {
			return e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now)), "iss", "https://evil.example")
		}, "invalid_issuer"},
		{"error from the core", func(s started) *http.Response {
			return e.callback(s, "", "error", "access_denied")
		}, "access_denied"},
		{"unknown error text", func(s started) *http.Response {
			return e.callback(s, "", "error", "<script>")
		}, "authorization_failed"},
		{"login_required without silent", func(s started) *http.Response {
			return e.callback(s, "", "error", "login_required")
		}, "login_required"},
		{"wrong code", func(s started) *http.Response {
			return e.callback(s, "nope")
		}, "token_exchange_failed"},
		{"wrong iss in token", func(s started) *http.Response {
			c := e.core.IDClaims("s", s.q.Get("nonce"), e.now)
			c["iss"] = "https://evil.example"
			return e.callback(s, e.code(s, c))
		}, "invalid_id_token"},
		{"wrong aud", func(s started) *http.Response {
			c := e.core.IDClaims("s", s.q.Get("nonce"), e.now)
			c["aud"] = "imkerei"
			return e.callback(s, e.code(s, c))
		}, "invalid_id_token"},
		{"aud as list", func(s started) *http.Response {
			c := e.core.IDClaims("s", s.q.Get("nonce"), e.now)
			c["aud"] = []string{"chat"}
			return e.callback(s, e.code(s, c))
		}, "invalid_id_token"},
		{"no name", func(s started) *http.Response {
			c := e.core.IDClaims("s", s.q.Get("nonce"), e.now)
			delete(c, "name")
			return e.callback(s, e.code(s, c))
		}, "invalid_id_token"},
		{"sub with space", func(s started) *http.Response {
			return e.callback(s, e.code(s, e.core.IDClaims("a b", s.q.Get("nonce"), e.now)))
		}, "invalid_id_token"},
		{"wrong nonce", func(s started) *http.Response {
			return e.callback(s, e.code(s, e.core.IDClaims("s", "other-nonce", e.now)))
		}, "invalid_id_token"},
		{"expired token", func(s started) *http.Response {
			return e.callback(s, e.code(s, e.core.IDClaims("s", s.q.Get("nonce"), e.now.Add(-6*time.Minute))))
		}, "invalid_id_token"},
		{"alg HS256", func(s started) *http.Response {
			tok := e.core.Key().Sign(t, map[string]any{"alg": "HS256", "kid": e.core.Key().Kid}, e.core.IDClaims("s", s.q.Get("nonce"), e.now))
			return e.callback(s, e.core.IssueCode(s.q.Get("code_challenge"), s.q.Get("redirect_uri"), tok))
		}, "invalid_id_token"},
		{"unknown kid", func(s started) *http.Response {
			tok := other.Sign(t, map[string]any{"alg": "ES256", "typ": "JWT", "kid": other.Kid}, e.core.IDClaims("s", s.q.Get("nonce"), e.now))
			return e.callback(s, e.core.IssueCode(s.q.Get("code_challenge"), s.q.Get("redirect_uri"), tok))
		}, "invalid_id_token"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			resp := tc.run(e.start("/login"))
			raw, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusBadRequest || string(raw) != `{"error":"`+tc.code+`"}`+"\n" {
				t.Fatalf("got %d %s, want 400 %s", resp.StatusCode, raw, tc.code)
			}
			if sessionOf(resp, e.svc.sessionCookie()) != nil {
				t.Fatal("session cookie set")
			}
		})
	}
	// The unknown kid loaded the JWKS once more; another one within the
	// minute does not.
	before := e.core.JWKSFetches()
	s := e.start("/login")
	tok := other.Sign(t, map[string]any{"alg": "ES256", "typ": "JWT", "kid": other.Kid}, e.core.IDClaims("s", s.q.Get("nonce"), e.now))
	e.callback(s, e.core.IssueCode(s.q.Get("code_challenge"), s.q.Get("redirect_uri"), tok))
	if after := e.core.JWKSFetches(); after != before {
		t.Fatalf("JWKS loaded again within 60 s: %d → %d", before, after)
	}
	if ex, _ := e.st.Export(context.Background(), "s"); ex.Account == nil {
		t.Fatal("the one good sign-in (reused state) left no account")
	}
}

func TestSilentSignIn(t *testing.T) {
	e := newEnv(t, "http://chat-k7m2qx9a.localhost:8300")
	s := e.start("/login?silent=1")
	if s.q.Get("prompt") != "none" || len(s.q) != 9 {
		t.Fatalf("authorize request %v", s.q)
	}
	for k, want := range map[string]string{
		"response_type": "code", "client_id": "chat", "scope": "openid", "code_challenge_method": "S256",
		"redirect_uri": "http://chat-k7m2qx9a.localhost:8300/callback",
	} {
		if got := s.q.Get(k); got != want {
			t.Fatalf("%s = %q, want %q", k, got, want)
		}
	}
	if s.q.Get("state") == "" || s.q.Get("nonce") == "" || len(s.q.Get("code_challenge")) != 43 {
		t.Fatalf("authorize request %v", s.q)
	}
	if s.binding.Name != "chat_login" || s.binding.Secure {
		t.Fatalf("cookie under http: %+v", s.binding)
	}
	resp := e.callback(s, "", "error", "login_required")
	if resp.StatusCode != http.StatusFound || resp.Header.Get("Location") != "/login" {
		t.Fatalf("login_required: %d %s", resp.StatusCode, resp.Header.Get("Location"))
	}
	// Two tabs sign in at once: the second keeps the binding of the first.
	s1 := e.start("/login?silent=1")
	resp = e.get("/login?silent=1", s1.binding)
	var again *http.Cookie
	for _, c := range resp.Cookies() {
		if c.Name == "chat_login" {
			again = c
		}
	}
	if again == nil || again.Value != s1.binding.Value {
		t.Fatal("binding changed for a second tab")
	}
	ok := e.callback(s1, e.code(s1, e.core.IDClaims("sub-tab", s1.q.Get("nonce"), e.now)))
	if c := sessionOf(ok, "chat_session"); ok.StatusCode != http.StatusFound || c == nil || c.Secure {
		t.Fatalf("silent sign-in: %d %+v", ok.StatusCode, c)
	}
}

func (e *env) logout(origin string, cookies ...*http.Cookie) *http.Response {
	e.t.Helper()
	req, _ := http.NewRequest("POST", e.srv.URL+"/logout", nil)
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	resp.Body.Close()
	return resp
}

func TestLogout(t *testing.T) {
	const moduleURL = "https://chat-k7m2qx9a.verein.example"
	e := newEnv(t, moduleURL)
	signIn := func() *http.Cookie {
		s := e.start("/login")
		c := sessionOf(e.callback(s, e.code(s, e.core.IDClaims("sub-ada", s.q.Get("nonce"), e.now))), "__Host-chat_session")
		if c == nil {
			t.Fatal("no session")
		}
		return c
	}
	valid := func(c *http.Cookie) bool {
		req := httptest.NewRequest("GET", "/api/v1/me", nil)
		req.AddCookie(c)
		_, ok := e.svc.Subject(req)
		return ok
	}
	c, other := signIn(), signIn()

	// Another site cannot sign people out.
	for _, origin := range []string{"", "https://evil.example", "https://verein.example", moduleURL + "/"} {
		if r := e.logout(origin, c); r.StatusCode != http.StatusForbidden {
			t.Fatalf("origin %q: %d", origin, r.StatusCode)
		}
	}
	if !valid(c) {
		t.Fatal("session gone after refused logout")
	}

	r := e.logout(moduleURL, c)
	if r.StatusCode != http.StatusNoContent {
		t.Fatalf("logout: %d", r.StatusCode)
	}
	gone := sessionOf(r, "__Host-chat_session")
	if gone == nil || gone.MaxAge >= 0 || gone.Value != "" || gone.Path != "/" || !gone.Secure || !gone.HttpOnly {
		t.Fatalf("cookie after logout: %+v", gone)
	}
	if valid(c) {
		t.Fatal("old cookie still valid")
	}
	if _, err := e.st.SessionSubject(context.Background(), store.HashToken(c.Value), e.now); err != store.ErrNotFound {
		t.Fatalf("session row: %v", err)
	}
	// The other browser stays signed in.
	if !valid(other) {
		t.Fatal("other session ended")
	}
	// Without or with an unknown cookie: 204 as well.
	if r := e.logout(moduleURL); r.StatusCode != http.StatusNoContent {
		t.Fatalf("without cookie: %d", r.StatusCode)
	}
	if r := e.logout(moduleURL, &http.Cookie{Name: "__Host-chat_session", Value: "unknown"}); r.StatusCode != http.StatusNoContent {
		t.Fatalf("unknown cookie: %d", r.StatusCode)
	}
	if r := e.get("/logout"); r.StatusCode != http.StatusNotFound && r.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET /logout: %d", r.StatusCode)
	}
}
