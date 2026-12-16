package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/termframe"
	"github.com/vereinos/vereinos/core/internal/terminal"
	"github.com/vereinos/vereinos/core/internal/terminal/terminaltest"
)

// terminalCore is vos-core with a fake supervisor behind a real HTTP
// server whose ReadTimeout and WriteTimeout are 1 second.
type terminalCore struct {
	t     *testing.T
	c     *core
	h     http.Handler
	sup   *terminaltest.Supervisor
	url   string
	admin *browser
}

func newTerminalCore(t *testing.T) *terminalCore {
	t.Helper()
	var logs bytes.Buffer
	c := newTestCore(t, storetest.New(t), &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatal("no setup code")
	}
	sup := terminaltest.NewSupervisor(t)
	c.supervisorSocket = sup.Socket
	c.terminalLimits = terminal.Limits{Check: 100 * time.Millisecond}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(h)
	srv.Config.ReadTimeout = time.Second
	srv.Config.WriteTimeout = time.Second
	srv.Start()
	t.Cleanup(func() {
		stopTerminals(c.terminal)
		srv.Close()
	})
	tc := &terminalCore{t: t, c: c, h: h, sup: sup, url: srv.URL, admin: newBrowser(t, h)}
	tc.admin.setup(m[1])
	return tc
}

// dial opens the terminal with the session of b.
func (tc *terminalCore) dial(b *browser) (*websocket.Conn, *http.Response, error) {
	h := http.Header{"Origin": {config.Defaults().PublicURL}}
	if b.cookie != nil {
		h.Set("Cookie", b.cookie.Name+"="+b.cookie.Value)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(tc.url, "http")+terminal.Path, &websocket.DialOptions{HTTPHeader: h})
	if err == nil {
		tc.t.Cleanup(func() { _ = c.CloseNow() })
	}
	return c, resp, err
}

// coreSock sends a request to core.sock of agent a.
func coreSock(t *testing.T, a *terminaltest.Agent, method, path string, mods ...func(*http.Request)) (int, map[string]any) {
	t.Helper()
	sock := filepath.Join(a.Dir, "core.sock")
	hc := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", sock)
		},
	}}
	req, err := http.NewRequest(method, "http://"+terminal.CoreHost+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range mods {
		m(req)
	}
	resp, err := hc.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, path, err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var out map[string]any
	_ = json.Unmarshal(body, &out)
	return resp.StatusCode, out
}

func bearer(tok string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+tok) }
}

// readEnd reads until the end message and returns its reason.
func readEnd(t *testing.T, c *websocket.Conn) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for {
		typ, p, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if typ == websocket.MessageText {
			var end struct{ Type, Reason string }
			_ = json.Unmarshal(p, &end)
			return end.Reason
		}
	}
}

// The terminal through the real handler, sign-in and roles: the shell
// uses the API with the rights of the account on core.sock, never fresh,
// and nothing else; the token counts nowhere else; the WebSocket outlives
// the time limits of the server.
func TestTerminalWiring(t *testing.T) {
	tc := newTerminalCore(t)
	ws, resp, err := tc.dial(tc.admin)
	if err != nil {
		t.Fatalf("dial: %v %v", err, resp)
	}
	a := tc.sup.Agent(1)
	first, token := a.WaitInit(t)
	if first != termframe.Init || token == "" {
		t.Fatalf("first frame %#x, token empty: %t", first, token == "")
	}

	cookie := func(r *http.Request) { r.Header.Set("Cookie", tc.admin.cookie.Name+"="+tc.admin.cookie.Value) }
	cases := []struct {
		name, method, path string
		mods               []func(*http.Request)
		status             int
		code               string
	}{
		{"members with the rights of the account", "GET", members.Prefix, []func(*http.Request){bearer(token)}, 200, ""},
		{"sign-in status", "GET", auth.Prefix + "/status", []func(*http.Request){bearer(token)}, 200, ""},
		{"never fresh", "DELETE", "/api/v1/ai", []func(*http.Request){bearer(token)}, 403, "reauth_required"},
		{"no logout", "POST", auth.Prefix + "/logout", []func(*http.Request){bearer(token)}, 404, "not_found"},
		{"no OIDC", "GET", "/oidc/authorize", []func(*http.Request){bearer(token)}, 404, "not_found"},
		{"no web UI", "GET", "/", []func(*http.Request){bearer(token)}, 404, "not_found"},
		{"no second terminal", "GET", terminal.Path, []func(*http.Request){bearer(token)}, 404, "not_found"},
		{"wrong host", "GET", members.Prefix, []func(*http.Request){bearer(token), func(r *http.Request) { r.Host = "localhost:8300" }}, 403, "not_for_terminal"},
		{"X-Forwarded-Host", "GET", members.Prefix, []func(*http.Request){bearer(token), func(r *http.Request) { r.Header.Set("X-Forwarded-Host", "localhost:8300") }}, 403, "not_for_terminal"},
		{"module backups", "GET", modules.BackupsPath, []func(*http.Request){bearer(token)}, 200, ""},
		{"module backups with the cookie", "GET", modules.BackupsPath, []func(*http.Request){cookie}, 401, "unauthenticated"},
		{"cookie", "GET", members.Prefix, []func(*http.Request){cookie}, 401, "unauthenticated"},
		{"session token as Bearer", "GET", members.Prefix, []func(*http.Request){bearer(tc.admin.cookie.Value)}, 401, "unauthenticated"},
		{"no token", "GET", members.Prefix, nil, 401, "unauthenticated"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := coreSock(t, a, c.method, c.path, c.mods...)
			if status != c.status || c.code != "" && body["error"] != c.code {
				t.Fatalf("%d %v, want %d %s", status, body, c.status, c.code)
			}
		})
	}
	if _, body := coreSock(t, a, "GET", auth.Prefix+"/status", bearer(token)); body["authenticated"] != true {
		t.Fatalf("status %v", body)
	}
	// The terminal token on the normal listener.
	other := newBrowser(t, tc.h)
	if r := other.do("GET", members.Prefix, nil, bearer(token)); r.status != http.StatusUnauthorized {
		t.Fatalf("token on the normal listener: %d", r.status)
	}

	// Longer than ReadTimeout and WriteTimeout of the server.
	time.Sleep(2500 * time.Millisecond)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := ws.Write(ctx, websocket.MessageBinary, []byte("after the timeouts\n")); err != nil {
		t.Fatal(err)
	}
	typ, p, err := ws.Read(ctx)
	if err != nil || typ != websocket.MessageBinary || string(p) != "after the timeouts\n" {
		t.Fatalf("after the timeouts: %v %q %v", typ, p, err)
	}

	// Signing out ends the terminal; the token is dead afterwards.
	tc.admin.want(tc.admin.do("POST", auth.Prefix+"/logout", struct{}{}), http.StatusOK)
	if reason := readEnd(t, ws); reason != terminal.EndSessionEnded {
		t.Fatalf("reason %q", reason)
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", members.Prefix, nil)
	req.Host = terminal.CoreHost
	bearer(token)(req)
	terminal.CoreSockHandler(tc.h, a.TID).ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("token after the end: %d", rec.Code)
	}
	// terminal.ended comes last, after DELETE.
	var recs []audit.Record
	deadline := time.Now().Add(15 * time.Second)
	for len(recs) < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
		if recs, err = tc.c.audit.List(context.Background(), audit.Filter{ActionPrefix: "terminal."}); err != nil {
			t.Fatal(err)
		}
	}
	if n := tc.sup.Deletes(a.TID); n != 1 {
		t.Fatalf("%d DELETE", n)
	}
	if len(recs) != 2 || recs[1].Action != terminal.ActionStarted || recs[0].Action != terminal.ActionEnded ||
		recs[0].Details["reason"] != terminal.EndSessionEnded || recs[0].Target != recs[1].Target || recs[0].Target.Type != "terminal" {
		t.Fatalf("audit %+v", recs)
	}
}

// Ways a running terminal ends from outside: signing out everywhere,
// locking the account and taking the right away, each within the check
// interval. An account without the right gets 403 forbidden.
func TestTerminalEndsFromOutside(t *testing.T) {
	cases := []struct {
		name   string
		end    func(tc *terminalCore, user *browser, id string)
		reason string
	}{
		{"logout everywhere", func(tc *terminalCore, user *browser, _ string) {
			user.want(user.do("POST", auth.Prefix+"/logout-all", struct{}{}), http.StatusOK)
		}, terminal.EndSessionEnded},
		{"account locked", func(tc *terminalCore, _ *browser, id string) {
			tc.admin.want(tc.admin.do("POST", auth.AccountsPrefix+"/"+id+"/lock", nil), http.StatusOK)
		}, terminal.EndAccountLocked},
		{"role taken away", func(tc *terminalCore, _ *browser, id string) {
			tc.admin.want(tc.admin.do("DELETE", roles.Prefix+"/term/principals/"+id, nil), http.StatusNoContent)
		}, terminal.EndRightRevoked},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tc := newTerminalCore(t)
			user, id, _ := invited(t, tc.h, tc.admin, "Tom")
			if _, resp, err := tc.dial(user); err == nil || resp == nil || resp.StatusCode != http.StatusForbidden {
				t.Fatalf("without the right: %v %v", err, resp)
			}
			tc.admin.want(tc.admin.do("POST", roles.Prefix, map[string]any{"id": "term", "name": "Terminal", "rights": []string{string(access.TerminalUse)}}), http.StatusCreated)
			tc.admin.want(tc.admin.do("PUT", roles.Prefix+"/term/principals/"+id, nil), http.StatusNoContent)
			ws, resp, err := tc.dial(user)
			if err != nil {
				t.Fatalf("dial: %v %v", err, resp)
			}
			a := tc.sup.Agent(1)
			first, token := a.WaitInit(t)
			if first != termframe.Init || token == "" {
				t.Fatalf("first frame %#x, token empty: %t", first, token == "")
			}
			if status, _ := coreSock(t, a, "GET", auth.Prefix+"/status", bearer(token)); status != http.StatusOK {
				t.Fatalf("status %d", status)
			}
			start := time.Now()
			c.end(tc, user, id)
			if reason := readEnd(t, ws); reason != c.reason {
				t.Fatalf("reason %q, want %q", reason, c.reason)
			}
			if d := time.Since(start); d > 5*time.Second {
				t.Fatalf("ended after %v", d)
			}
			rec := httptest.NewRecorder()
			req := httptest.NewRequest("GET", auth.Prefix+"/status", nil)
			req.Host = terminal.CoreHost
			bearer(token)(req)
			terminal.CoreSockHandler(tc.h, a.TID).ServeHTTP(rec, req)
			if strings.Contains(rec.Body.String(), `"authenticated":true`) {
				t.Fatalf("token after the end: %s", rec.Body)
			}
		})
	}
}

// At shutdown the core waits longer than one terminal takes to clean up.
func TestTerminalStopWait(t *testing.T) {
	tc := newTerminalCore(t)
	if got, budget := terminalStopWait(tc.c.terminal), tc.c.terminal.CleanupBudget(); got <= budget {
		t.Fatalf("terminalStopWait %v, cleanup takes up to %v", got, budget)
	}
}

// The check through the real handler: the administrator just set up the
// core with a passkey, so the session is fresh and a start is possible.
func TestTerminalCheckWiring(t *testing.T) {
	tc := newTerminalCore(t)
	r := tc.admin.do("GET", terminal.CheckPath, nil)
	tc.admin.want(r, http.StatusNoContent)
	if tc.sup.Requests() != 0 {
		t.Fatalf("%d calls to the supervisor", tc.sup.Requests())
	}
}
