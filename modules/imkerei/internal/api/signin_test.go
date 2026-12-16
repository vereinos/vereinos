package api_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/webui"
)

func TestLoginRedirect(t *testing.T) {
	e := newEnv(t)
	loc, login := e.startLogin()
	if got := loc.Scheme + "://" + loc.Host + loc.Path; got != issuer+"/oidc/authorize" {
		t.Fatalf("authorize endpoint = %s", got)
	}
	q := loc.Query()
	for k, want := range map[string]string{
		"response_type": "code", "client_id": clientID, "redirect_uri": moduleURL + "/callback",
		"scope": "openid", "code_challenge_method": "S256",
	} {
		if q.Get(k) != want {
			t.Errorf("%s = %q, want %q", k, q.Get(k), want)
		}
	}
	for _, k := range []string{"state", "nonce", "code_challenge"} {
		if len(q.Get(k)) != 43 {
			t.Errorf("%s = %q, want 32 random bytes in base64url", k, q.Get(k))
		}
	}
	if q.Get("state") == q.Get("nonce") {
		t.Error("state and nonce are the same")
	}
	if !login.HttpOnly || !login.Secure || login.SameSite != http.SameSiteLaxMode || login.Path != "/" {
		t.Errorf("sign-in cookie = %+v", login)
	}
	// Each sign-in gets its own state.
	loc2, _ := e.startLogin()
	if loc2.Query().Get("state") == q.Get("state") {
		t.Error("two sign-ins with the same state")
	}
}

func TestSignIn(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	if e.tokenCalls != 1 {
		t.Fatalf("token endpoint called %d times with HTTP Basic", e.tokenCalls)
	}
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteLaxMode || c.Path != "/" || c.MaxAge != 3600 {
		t.Fatalf("session cookie = %+v", c)
	}
	w := e.call(c, "GET", "/api/me", nil)
	mustStatus(t, w, http.StatusOK)
	var me struct {
		Name    string   `json:"name"`
		Rights  []string `json:"rights"`
		CoreURL string   `json:"coreUrl"`
	}
	decodeBody(t, w, &me)
	if me.Name != anna.name || len(me.Rights) != 2 || me.Rights[0] != api.RightRead {
		t.Fatalf("me = %+v", me)
	}
	// The UI loads the top bar from the public address of the core.
	if me.CoreURL != issuer {
		t.Fatalf("coreUrl = %q, want %q", me.CoreURL, issuer)
	}

	// After 60 minutes the session is gone: 401, and the next sign-in
	// goes through without a click.
	e.now = e.now.Add(session.TTL)
	mustStatus(t, e.call(c, "GET", "/api/me", nil), http.StatusUnauthorized)
	c2 := e.signIn(anna)
	mustStatus(t, e.call(c2, "GET", "/api/me", nil), http.StatusOK)
}

func TestSignInFails(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(header, claims map[string]any)
		// state, iss and cookie change the callback instead of the token.
		state  string
		iss    string
		cookie bool
	}{
		{name: "wrong state", state: "forged-state", cookie: true},
		{name: "no sign-in cookie", cookie: false},
		{name: "wrong iss in the answer", iss: "https://evil.example", cookie: true},
		{name: "wrong iss", mutate: func(_, c map[string]any) { c["iss"] = "https://evil.example" }, cookie: true},
		{name: "wrong aud", mutate: func(_, c map[string]any) { c["aud"] = "kasse" }, cookie: true},
		{name: "wrong nonce", mutate: func(_, c map[string]any) { c["nonce"] = "other" }, cookie: true},
		{name: "expired", mutate: func(_, c map[string]any) {
			now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC).Unix()
			c["iat"], c["exp"] = now-600, now-300
		}, cookie: true},
		{name: "alg HS256", mutate: func(h, _ map[string]any) { h["alg"] = "HS256" }, cookie: true},
		{name: "alg none", mutate: func(h, _ map[string]any) { h["alg"] = "none" }, cookie: true},
		{name: "call token typ", mutate: func(h, _ map[string]any) { h["typ"] = "vos-call+jwt" }, cookie: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.mutate = tc.mutate
			loc, login := e.startLogin()
			state := loc.Query().Get("state")
			if tc.state != "" {
				state = tc.state
			}
			iss := issuer
			if tc.iss != "" {
				iss = tc.iss
			}
			if !tc.cookie {
				login = nil
			}
			w := e.callback(login, e.authorize(loc, anna), state, iss)
			if w.Code != http.StatusBadRequest || sessionCookie(w) != nil || e.sessions.Len() != 0 {
				t.Fatalf("status %d, cookie %v, sessions %d", w.Code, sessionCookie(w), e.sessions.Len())
			}
			if !strings.Contains(w.Body.String(), "/login") {
				t.Fatalf("failure page offers no new sign-in: %s", w.Body.String())
			}
		})
	}
}

func TestSignInOnce(t *testing.T) {
	e := newEnv(t)
	loc, login := e.startLogin()
	code := e.authorize(loc, anna)
	w := e.callback(login, code, loc.Query().Get("state"), issuer)
	mustStatus(t, w, http.StatusSeeOther)
	// The same sign-in cannot finish twice.
	w = e.callback(login, code, loc.Query().Get("state"), issuer)
	if w.Code != http.StatusBadRequest || sessionCookie(w) != nil {
		t.Fatalf("second callback: %d", w.Code)
	}
	// An error from the core is shown, without a session.
	loc, login = e.startLogin()
	q := url.Values{"error": {"login_required"}, "state": {loc.Query().Get("state")}}
	r := httptest.NewRequest("GET", "/callback?"+q.Encode(), nil)
	r.AddCookie(login)
	w = e.do(r)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "login_required") {
		t.Fatalf("error answer: %d %s", w.Code, w.Body.String())
	}
}

func TestLogout(t *testing.T) {
	e := newEnv(t)
	c := e.signIn(anna)
	// Another site cannot sign people out.
	r := httptest.NewRequest("POST", "/logout", nil)
	r.AddCookie(c)
	r.Header.Set("Origin", "https://evil.example")
	mustStatus(t, e.do(r), http.StatusForbidden)
	mustStatus(t, e.call(c, "GET", "/api/me", nil), http.StatusOK)

	r = httptest.NewRequest("POST", "/logout", nil)
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	w := e.do(r)
	mustStatus(t, w, http.StatusOK)
	mustStatus(t, e.call(c, "GET", "/api/me", nil), http.StatusUnauthorized)
}

// TestUI: the app routes go to the web UI (built or not), without a
// session, the shell with its CSP (without a build none, the ingress sets
// its default); the server's paths stay its own.
func TestUI(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/", "/apiaries", "/hives/x/edit", "/inspections/x"} {
		w := e.do(httptest.NewRequest("GET", path, nil))
		built := w.Code == http.StatusOK && strings.Contains(w.Header().Get("Content-Type"), "text/html")
		notBuilt := w.Code == http.StatusNotFound && strings.Contains(w.Body.String(), "ui_not_built")
		if !built && !notBuilt {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
		h := w.Header()
		csp := ""
		if built {
			csp = webui.CSP(issuer, "", "")
		}
		if h.Get("Content-Security-Policy") != csp || h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("%s: headers %v", path, h)
		}
	}
	// The API keeps its own answers, never the shell.
	w := e.do(httptest.NewRequest("GET", "/api/me", nil))
	mustStatus(t, w, http.StatusUnauthorized)
	w = e.do(httptest.NewRequest("GET", "/vos/x", nil))
	mustStatus(t, w, http.StatusUnauthorized)
	w = e.do(httptest.NewRequest("GET", "/logout", nil))
	if w.Code != http.StatusNotFound || strings.Contains(w.Body.String(), "root") {
		t.Errorf("GET /logout: %d %s", w.Code, w.Body.String())
	}
	// A fake UI shows that every other path reaches it.
	h := api.New(api.Config{Store: failingStore{t: t}, UI: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ui " + r.URL.Path))
	})})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/apiaries/create", nil))
	if rec.Body.String() != "ui /apiaries/create" {
		t.Errorf("fake UI: %q", rec.Body.String())
	}
}

func TestNotConfigured(t *testing.T) {
	h := api.New(api.Config{Store: failingStore{t: t}, ModuleID: clientID, Version: "x"})
	for _, path := range []string{"/login", "/callback", "/api/me", "/api/apiaries"} {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest("GET", path, nil))
		if w.Code != http.StatusServiceUnavailable || !strings.Contains(w.Body.String(), "sign_in_not_configured") {
			t.Errorf("%s: %d %s", path, w.Code, w.Body.String())
		}
	}
	// /vos/* still answers, here 401 because the module knows no issuer.
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest("GET", "/vos/health", nil))
	if w.Code != http.StatusUnauthorized {
		t.Errorf("/vos/health: %d", w.Code)
	}
}

// TestMeAccount: the value the UI binds its offline queue to is stable per
// sub, differs between two subs and does not carry the sub.
func TestMeAccount(t *testing.T) {
	e := newEnv(t)
	account := func(u user) string {
		t.Helper()
		w := e.call(e.signIn(u), "GET", "/api/me", nil)
		mustStatus(t, w, http.StatusOK)
		var me struct {
			Account string `json:"account"`
		}
		decodeBody(t, w, &me)
		return me.Account
	}
	a1, a2, b := account(anna), account(anna), account(bernd)
	sum := sha256.Sum256([]byte("imkerei-offline\x00" + anna.sub))
	tests := []struct {
		name string
		ok   bool
	}{
		{"stable per sub", a1 == a2},
		{"first 16 bytes of SHA-256, base64url", a1 == base64.RawURLEncoding.EncodeToString(sum[:16])},
		{"22 characters", len(a1) == 22},
		{"differs between subs", a1 != b},
		{"does not contain the sub", !strings.Contains(a1, anna.sub) && !strings.Contains(b, bernd.sub)},
	}
	for _, tt := range tests {
		if !tt.ok {
			t.Errorf("%s: anna %q, again %q, bernd %q", tt.name, a1, a2, b)
		}
	}
}
