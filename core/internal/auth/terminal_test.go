package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

// terminalEnv is an account with a session and a terminal token for
// terminal "t1".
type terminalEnv struct {
	*env
	cookie  *http.Cookie
	account string
	sess    Session
	token   string
}

func newTerminalEnv(t *testing.T) *terminalEnv {
	t.Helper()
	e := newEnv(t)
	c, id := e.setup()
	req := httptest.NewRequest("GET", "/api/v1/terminal", nil)
	withCookie(c)(req)
	sess, err := e.svc.CurrentSession(req)
	if err != nil {
		t.Fatal(err)
	}
	tok, err := e.svc.IssueTerminalToken(id, sess.ID, "t1", e.clock.now().Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	return &terminalEnv{env: e, cookie: c, account: id, sess: sess, token: tok}
}

// identifyOn calls Identify for GET /api/v1/members, on core.sock of
// terminal tid unless tid is "".
func (e *terminalEnv) identifyOn(tid string, mods ...func(*http.Request)) (access.Principal, error) {
	req := httptest.NewRequest("GET", "/api/v1/members", nil)
	if tid != "" {
		req = req.WithContext(WithTerminal(req.Context(), tid))
	}
	for _, m := range mods {
		m(req)
	}
	return e.svc.Identify(req)
}

func bearer(tok string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

func TestTerminalToken(t *testing.T) {
	cases := []struct {
		name string
		// prepare runs before the request; it may change the env.
		prepare func(e *terminalEnv)
		tid     string
		mods    func(e *terminalEnv) []func(*http.Request)
		ok      bool
	}{
		{"token on its core.sock", nil, "t1", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){bearer(e.token)} }, true},
		{"token on another terminal", nil, "t2", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){bearer(e.token)} }, false},
		{"token on the normal listener", nil, "", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){bearer(e.token)} }, false},
		{"cookie on core.sock", nil, "t1", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){withCookie(e.cookie)} }, false},
		{"cookie and token on core.sock", nil, "t1", func(e *terminalEnv) []func(*http.Request) {
			return []func(*http.Request){withCookie(e.cookie), bearer(e.token)}
		}, true},
		{"session token as Bearer on core.sock", nil, "t1", func(e *terminalEnv) []func(*http.Request) {
			return []func(*http.Request){bearer(e.cookie.Value)}
		}, false},
		{"nothing on core.sock", nil, "t1", func(*terminalEnv) []func(*http.Request) { return nil }, false},
		{"after revoke", func(e *terminalEnv) { e.svc.RevokeTerminalToken("t1") }, "t1", func(e *terminalEnv) []func(*http.Request) {
			return []func(*http.Request){bearer(e.token)}
		}, false},
		{"revoke of another terminal", func(e *terminalEnv) { e.svc.RevokeTerminalToken("t2") }, "t1", func(e *terminalEnv) []func(*http.Request) {
			return []func(*http.Request){bearer(e.token)}
		}, true},
		{"after expiry", func(e *terminalEnv) { e.clock.advance(time.Hour) }, "t1", func(e *terminalEnv) []func(*http.Request) {
			return []func(*http.Request){bearer(e.token)}
		}, false},
		{"after logout", func(e *terminalEnv) {
			wantStatus(e.t, e.request("POST", "/logout", nil, withCookie(e.cookie)), http.StatusOK, "")
		}, "t1", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){bearer(e.token)} }, false},
		{"after a new token for the terminal", func(e *terminalEnv) {
			if _, err := e.svc.IssueTerminalToken(e.account, e.sess.ID, "t1", e.clock.now().Add(time.Hour)); err != nil {
				e.t.Fatal(err)
			}
		}, "t1", func(e *terminalEnv) []func(*http.Request) { return []func(*http.Request){bearer(e.token)} }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTerminalEnv(t)
			if tc.prepare != nil {
				tc.prepare(e)
			}
			p, err := e.identifyOn(tc.tid, tc.mods(e)...)
			if !tc.ok {
				if !errors.Is(err, access.ErrUnauthenticated) {
					t.Fatalf("err %v, want ErrUnauthenticated", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if p.ID != e.account || p.Fresh {
				t.Fatalf("principal %+v, want %s and not fresh", p, e.account)
			}
		})
	}
}

// A request over the terminal never moves last_seen_at of the session,
// and the session that opened it is fresh while the terminal is not.
func TestTerminalTokenLeavesSession(t *testing.T) {
	e := newTerminalEnv(t)
	seen := func() string {
		var s string
		if err := e.st.DB().QueryRow(`SELECT last_seen_at FROM sessions WHERE id = ?`, e.sess.ID).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	before := seen()
	e.clock.advance(5 * time.Minute)
	p, err := e.identifyOn("t1", bearer(e.token))
	if err != nil || p.Fresh {
		t.Fatalf("terminal: %+v %v", p, err)
	}
	if got := seen(); got != before {
		t.Fatalf("last_seen_at moved from %s to %s", before, got)
	}
	if p, err := e.identifyOn("", withCookie(e.cookie)); err != nil || !p.Fresh {
		t.Fatalf("browser: %+v %v", p, err)
	}
}

func TestCheckSession(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(e *terminalEnv)
		want    error
	}{
		{"active", nil, nil},
		{"logged out", func(e *terminalEnv) {
			wantStatus(e.t, e.request("POST", "/logout", nil, withCookie(e.cookie)), http.StatusOK, "")
		}, ErrSessionEnded},
		{"logged out everywhere", func(e *terminalEnv) {
			if _, err := e.svc.LogoutAll(context.Background(), e.account); err != nil {
				e.t.Fatal(err)
			}
		}, ErrSessionEnded},
		{"expired", func(e *terminalEnv) { e.clock.advance(IdleTimeout) }, ErrSessionEnded},
		{"locked", func(e *terminalEnv) {
			if _, err := e.st.DB().Exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = ? WHERE id = ?`, formatTime(e.clock.now()), DisabledAdmin, e.account); err != nil {
				e.t.Fatal(err)
			}
		}, ErrAccountLocked},
		{"factors removed", func(e *terminalEnv) {
			if _, err := e.st.DB().Exec(`DELETE FROM passkeys WHERE account_id = ?`, e.account); err != nil {
				e.t.Fatal(err)
			}
			if _, err := e.st.DB().Exec(`UPDATE accounts SET factorless_logins = ? WHERE id = ?`, MaxFactorlessLogins+1, e.account); err != nil {
				e.t.Fatal(err)
			}
		}, ErrSessionEnded},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTerminalEnv(t)
			if tc.prepare != nil {
				tc.prepare(e)
			}
			if err := e.svc.CheckSession(context.Background(), e.account, e.sess.ID); !errors.Is(err, tc.want) || (tc.want == nil) != (err == nil) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
		})
	}
	e := newTerminalEnv(t)
	if err := e.svc.CheckSession(context.Background(), "unknown", e.sess.ID); !errors.Is(err, ErrAccountLocked) {
		t.Fatalf("unknown account: %v", err)
	}
}

func TestIssueTerminalTokenNeedsAll(t *testing.T) {
	e := newEnv(t)
	for _, in := range [][3]string{{"", "s", "t"}, {"a", "", "t"}, {"a", "s", ""}} {
		if _, err := e.svc.IssueTerminalToken(in[0], in[1], in[2], time.Now()); err == nil {
			t.Errorf("%v: no error", in)
		}
	}
}
