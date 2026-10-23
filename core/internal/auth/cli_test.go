package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/roles"
)

// flip changes the first character of a token.
func flip(token string) string {
	if token[0] == 'A' {
		return "B" + token[1:]
	}
	return "A" + token[1:]
}

func withBearer(token string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) }
}

// cliCode issues a CLI code with the browser session c.
func (e *env) cliCode(c *http.Cookie) string {
	e.t.Helper()
	r := e.request("POST", "/cli/code", nil, withCookie(c))
	wantStatus(e.t, r, http.StatusCreated, "")
	return r.str("code")
}

// cliLogin redeems code like the CLI does: no Origin, no cookie.
func (e *env) cliLogin(code string) response {
	e.t.Helper()
	return e.request("POST", "/cli/login", map[string]string{"code": code}, func(r *http.Request) { r.Header.Del("Origin") })
}

func TestCLICodeNeedsFreshSession(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	wantStatus(t, e.request("POST", "/cli/code", nil), http.StatusUnauthorized, "unauthenticated")
	e.stale()
	wantStatus(t, e.request("POST", "/cli/code", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
	e.reauth(c)
	r := e.request("POST", "/cli/code", nil, withCookie(c))
	wantStatus(t, r, http.StatusCreated, "")
	if _, ok := hashToken(r.str("code")); !ok {
		t.Fatalf("code %q is not 32 bytes base64url", r.str("code"))
	}
	if want := formatTime(e.clock.now().Add(CLICodeTTL)); r.str("expires_at") != want {
		t.Fatalf("expires_at = %q, want %q", r.str("expires_at"), want)
	}
}

func TestCLILogin(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	code := e.cliCode(c)
	sessions := e.count("sessions")

	r := e.cliLogin(code)
	wantStatus(t, r, http.StatusOK, "")
	if len(r.Result().Cookies()) != 0 {
		t.Fatalf("cli login set cookies: %v", r.Result().Cookies())
	}
	acc, _ := r.body["account"].(map[string]any)
	if acc["id"] != id || acc["display_name"] != "Erika" {
		t.Fatalf("account = %v", acc)
	}
	if want := formatTime(e.clock.now().Add(AbsoluteTimeout)); r.str("expires_at") != want {
		t.Fatalf("expires_at = %q, want %q", r.str("expires_at"), want)
	}
	if e.count("sessions") != sessions+1 {
		t.Fatal("cli login created no session row")
	}
	token := r.str("token")
	st := e.request("GET", "/status", nil, withBearer(token))
	wantStatus(t, st, http.StatusOK, "")
	if st.body["authenticated"] != true {
		t.Fatalf("status with bearer = %v", st.body)
	}

	// Used up.
	wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")

	// Logout with the bearer ends that session only.
	wantStatus(t, e.request("POST", "/logout", nil, withBearer(token), func(r *http.Request) { r.Header.Del("Origin") }), http.StatusOK, "")
	wantStatus(t, e.request("GET", "/sessions", nil, withBearer(token)), http.StatusUnauthorized, "unauthenticated")
	wantStatus(t, e.request("GET", "/sessions", nil, withCookie(c)), http.StatusOK, "")
}

func TestCLILoginInvalid(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()

	for _, code := range []string{"", "nope", strings.Repeat("A", 43)} {
		wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")
	}

	// Expired after CLICodeTTL.
	code := e.cliCode(c)
	e.clock.advance(CLICodeTTL)
	wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")

	// Replaced by a newer code of the same account.
	e.reauth(c)
	old := e.cliCode(c)
	newer := e.cliCode(c)
	wantStatus(t, e.cliLogin(old), http.StatusUnauthorized, "invalid_token")
	wantStatus(t, e.cliLogin(newer), http.StatusOK, "")

	// The account was locked after the code was issued.
	code = e.cliCode(c)
	if _, err := e.st.DB().Exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = ? WHERE id = ?`, formatTime(e.clock.now()), DisabledAdmin, id); err != nil {
		t.Fatal(err)
	}
	r := e.cliLogin(code)
	wantStatus(t, r, http.StatusUnauthorized, "invalid_token")
	if len(r.Result().Cookies()) != 0 {
		t.Fatal("failed cli login set a cookie")
	}
	var reasons []string
	for _, a := range e.actions() {
		if strings.Contains(a, actionLoginFailed) {
			reasons = append(reasons, a)
		}
	}
	if len(reasons) != 6 || !strings.HasSuffix(reasons[5], "reason=account_disabled") || !strings.HasSuffix(reasons[0], "reason=cli_code") {
		t.Fatalf("login_failed entries = %v", reasons)
	}
}

// A code dies with the browser session that issued it: logout, logout
// everywhere and revoking that session make it worthless.
func TestCLICodeEndsWithSession(t *testing.T) {
	e := newEnv(t)
	c1, _ := e.setup()

	code := e.cliCode(c1)
	wantStatus(t, e.request("POST", "/logout", nil, withCookie(c1)), http.StatusOK, "")
	wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")

	c2 := e.login()
	code = e.cliCode(c2)
	wantStatus(t, e.request("POST", "/logout-all", nil, withCookie(c2)), http.StatusOK, "")
	wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")

	c3 := e.login()
	e.clock.advance(time.Second)
	c4 := e.login()
	code = e.cliCode(c3)
	r := e.request("GET", "/sessions", nil, withCookie(c4))
	wantStatus(t, r, http.StatusOK, "")
	var other string
	for _, s := range r.body["sessions"].([]any) {
		if m := s.(map[string]any); m["current"] != true {
			other = m["id"].(string)
		}
	}
	wantStatus(t, e.request("DELETE", "/sessions/"+other, nil, withCookie(c4)), http.StatusOK, "")
	wantStatus(t, e.cliLogin(code), http.StatusUnauthorized, "invalid_token")

	// The surviving session still issues working codes.
	if e.count("sessions") != 1 {
		t.Fatalf("%d sessions, want only c4", e.count("sessions"))
	}
	wantStatus(t, e.cliLogin(e.cliCode(c4)), http.StatusOK, "")

	var failed int
	for _, a := range e.actions() {
		if strings.Contains(a, actionLoginFailed) {
			if !strings.HasSuffix(a, "reason=cli_code") {
				t.Fatalf("login_failed entry = %q", a)
			}
			failed++
		}
	}
	if failed != 3 {
		t.Fatalf("%d login_failed entries, want 3", failed)
	}
}

// The CLI session is fresh exactly as long as the browser session that
// issued the code: here the confirmation is 9 minutes old at redemption.
func TestCLISessionTakesOverFreshness(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	c, id := e.setup()
	e.addAccount(otherAccount, "Max")
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	rs, err := roles.New(e.st, e.log, cat)
	if err != nil {
		t.Fatal(err)
	}
	if err := rs.Assign(ctx, id, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	h, err := roles.NewHandler(rs, roles.NewAuthorizer(e.svc, rs))
	if err != nil {
		t.Fatal(err)
	}
	e.clock.advance(8*time.Minute + 30*time.Second)
	code := e.cliCode(c)
	e.clock.advance(30 * time.Second)
	r := e.cliLogin(code)
	wantStatus(t, r, http.StatusOK, "")
	token := r.str("token")
	assign := func(method string) int {
		t.Helper()
		req := httptest.NewRequest(method, roles.Prefix+"/"+roles.AdminRole+"/principals/"+otherAccount, nil)
		withBearer(token)(req)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code == http.StatusForbidden && !strings.Contains(rec.Body.String(), "reauth_required") {
			t.Fatalf("%s: %s", method, rec.Body)
		}
		return rec.Code
	}
	e.clock.advance(time.Minute - time.Second)
	if got := assign("PUT"); got != http.StatusNoContent {
		t.Fatalf("assign 1 minute after redemption = %d, want 204", got)
	}
	e.clock.advance(time.Minute + time.Second)
	if got := assign("DELETE"); got != http.StatusForbidden {
		t.Fatalf("unassign 2 minutes after redemption = %d, want 403", got)
	}
	// The browser session was not made any fresher either.
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
}

func TestBearer(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	token := e.cliLogin(e.cliCode(c)).str("token")
	if got, err := e.identify(nil, withBearer(token)); err != nil || got != id {
		t.Fatalf("identify with bearer = %q, %v", got, err)
	}
	for name, mod := range map[string]func(*http.Request){
		"invalid token": withBearer(flip(token)),
		"empty":         func(r *http.Request) { r.Header.Set("Authorization", "Bearer ") },
		"other scheme":  func(r *http.Request) { r.Header.Set("Authorization", "Basic "+token) },
		"two headers": func(r *http.Request) {
			r.Header.Add("Authorization", "Bearer "+token)
			r.Header.Add("Authorization", "Bearer "+token)
		},
	} {
		if _, err := e.identify(c, mod); err == nil {
			t.Errorf("%s with a valid cookie: identified", name)
		}
		wantStatus(t, e.request("GET", "/sessions", nil, withCookie(c), mod), http.StatusUnauthorized, "unauthenticated")
	}
	if got, err := e.identify(nil, func(r *http.Request) { r.Header.Set("Authorization", "bearer "+token) }); err != nil || got != id {
		t.Fatalf("scheme is case-insensitive: %q, %v", got, err)
	}
	// A bearer does not get past the origin check.
	foreign := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	if _, err := e.identify(nil, withBearer(token), func(r *http.Request) { r.Method = "POST" }, foreign); err == nil {
		t.Fatal("POST with bearer from a foreign origin identified")
	}
	wantStatus(t, e.request("POST", "/logout", nil, withBearer(token), foreign), http.StatusForbidden, "forbidden_origin")
}

// Neither code nor token reach the audit log or a log.
func TestCLISecretsNotLogged(t *testing.T) {
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	e := newEnv(t)
	c, id := e.setup()
	code := e.cliCode(c)
	r := e.cliLogin(code)
	token := r.str("token")
	e.cliLogin(code) // a failed attempt as well
	_ = e.request("GET", "/status", nil, withBearer(token))

	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	var issued, login bool
	for _, rec := range recs {
		b, _ := json.Marshal(rec)
		if strings.Contains(string(b), code) || strings.Contains(string(b), token) {
			t.Fatalf("audit entry holds a secret: %s", b)
		}
		switch {
		case rec.Action == actionCLICodeIssued && rec.Actor.ID == id && rec.Target.ID == id:
			issued = true
		case rec.Action == actionLogin && rec.Details["via"] == viaCLICode && rec.Actor.ID == id:
			login = true
		}
	}
	if !issued || !login {
		t.Fatalf("issued %v, login %v in %v", issued, login, e.actions())
	}
	for _, s := range []string{logs.String(), e.logs.String()} {
		if strings.Contains(s, code) || strings.Contains(s, token) {
			t.Fatalf("log holds a secret:\n%s", s)
		}
	}
}
