package terminal

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/termframe"
	"github.com/vereinos/vereinos/core/internal/terminal/terminaltest"
)

const testOrigin = "https://verein.example"

// fakeSessions stands for auth.Service: one account with one session,
// "sess-1" unless id says otherwise.
type fakeSessions struct {
	mu       sync.Mutex
	none     bool
	id       string
	checkErr error
	// checkDelay is how long CheckSession takes, unless its context ends.
	checkDelay time.Duration
	tokens     map[string]string // tid → token
	revoked    []string
}

func (f *fakeSessions) CurrentSession(*http.Request) (auth.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.none {
		return auth.Session{}, access.ErrUnauthenticated
	}
	if f.id != "" {
		return auth.Session{ID: f.id, AccountID: "acc-1"}, nil
	}
	return auth.Session{ID: "sess-1", AccountID: "acc-1"}, nil
}

func (f *fakeSessions) CheckSession(ctx context.Context, accountID, sessionID string) error {
	f.mu.Lock()
	delay := f.checkDelay
	f.mu.Unlock()
	if delay > 0 {
		select {
		case <-time.After(delay):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if accountID != "acc-1" || sessionID != "sess-1" {
		return auth.ErrSessionEnded
	}
	return f.checkErr
}

func (f *fakeSessions) IssueTerminalToken(accountID, sessionID, tid string, _ time.Time) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.tokens == nil {
		f.tokens = map[string]string{}
	}
	tok := "tok-" + tid
	f.tokens[tid] = tok
	return tok, nil
}

func (f *fakeSessions) RevokeTerminalToken(tid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.revoked = append(f.revoked, tid)
}

func (f *fakeSessions) setCheck(err error) {
	f.mu.Lock()
	f.checkErr = err
	f.mu.Unlock()
}

func (f *fakeSessions) revokedList() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.revoked)
}

type fakeAuthz struct {
	err   error
	fresh bool
}

func (a fakeAuthz) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	if right != access.TerminalUse {
		return access.Principal{}, access.ErrForbidden
	}
	if a.err != nil {
		return access.Principal{}, a.err
	}
	return access.Principal{ID: "acc-1", Fresh: a.fresh}, nil
}

type fakeRights struct{ revoked atomic.Bool }

func (f *fakeRights) HasRight(_ context.Context, id string, right access.Right) (bool, error) {
	return id == "acc-1" && right == access.TerminalUse && !f.revoked.Load(), nil
}

type fakeAudit struct {
	mu       sync.Mutex
	entries  []audit.Entry
	failNext bool
}

func (f *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failNext {
		f.failNext = false
		return 0, errors.New("disk full")
	}
	f.entries = append(f.entries, e)
	return int64(len(f.entries)), nil
}

func (f *fakeAudit) list() []audit.Entry {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.entries)
}

// syncBuffer is a log buffer for several goroutines.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// testEnv is a Manager with fakes behind an HTTP server.
type testEnv struct {
	t        *testing.T
	m        *Manager
	sup      *terminaltest.Supervisor
	sessions *fakeSessions
	rights   *fakeRights
	audit    *fakeAudit
	logs     *syncBuffer
	srv      *httptest.Server
	core     atomic.Int32
}

type envOption func(*Options)

func newTestEnv(t *testing.T, opts ...envOption) *testEnv {
	t.Helper()
	e := &testEnv{t: t, sup: terminaltest.NewSupervisor(t), sessions: &fakeSessions{}, rights: &fakeRights{}, audit: &fakeAudit{}, logs: &syncBuffer{}}
	o := Options{
		Origin: testOrigin, Authorizer: fakeAuthz{fresh: true}, Sessions: e.sessions, Rights: e.rights, Audit: e.audit,
		Supervisor: NewClient(e.sup.Socket), Dir: e.sup.Dir,
		NewServer: func(h http.Handler) *http.Server { return &http.Server{Handler: h, ReadHeaderTimeout: time.Second} },
		Logger:    slog.New(slog.NewTextHandler(e.logs, nil)),
	}
	for _, f := range opts {
		f(&o)
	}
	m, err := NewManager(o)
	if err != nil {
		t.Fatal(err)
	}
	m.SetCoreHandler(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { e.core.Add(1) }))
	e.m = m
	e.srv = httptest.NewServer(m)
	t.Cleanup(func() {
		m.Shutdown()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		if err := m.Wait(ctx); err != nil {
			t.Errorf("sessions did not end: %v", err)
		}
		e.srv.Close()
	})
	return e
}

func withLimits(l Limits) envOption { return func(o *Options) { o.Limits = l } }

// dial opens the WebSocket with the right origin unless mods change the
// headers.
func (e *testEnv) dial(mods ...func(http.Header)) (*websocket.Conn, *http.Response, error) {
	h := http.Header{"Origin": {testOrigin}}
	for _, m := range mods {
		m(h)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return websocket.Dial(ctx, "ws"+strings.TrimPrefix(e.srv.URL, "http")+Path, &websocket.DialOptions{HTTPHeader: h})
}

func (e *testEnv) mustDial() *websocket.Conn {
	e.t.Helper()
	c, resp, err := e.dial()
	if err != nil {
		e.t.Fatalf("dial: %v (%v)", err, resp)
	}
	c.SetReadLimit(1 << 20)
	e.t.Cleanup(func() { _ = c.CloseNow() })
	return c
}

// ended waits for terminal.ended and returns it.
func (e *testEnv) ended() audit.Entry {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		for _, en := range e.audit.list() {
			if en.Action == ActionEnded {
				return en
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("no terminal.ended")
	return audit.Entry{}
}

// readEnd reads messages until the end message and returns its reason
// and the output before it.
func readEnd(t *testing.T, c *websocket.Conn) (string, string) {
	t.Helper()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	for {
		typ, p, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v (output %q)", err, out.String())
		}
		if typ == websocket.MessageBinary {
			out.Write(p)
			continue
		}
		var end struct{ Type, Reason string }
		if err := json.Unmarshal(p, &end); err != nil || end.Type != "end" {
			t.Fatalf("text message %q", p)
		}
		return end.Reason, out.String()
	}
}

// readOutput reads binary messages until want is in the output.
func readOutput(t *testing.T, c *websocket.Conn, want string) {
	t.Helper()
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for !strings.Contains(out.String(), want) {
		typ, p, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v (output %q)", err, out.String())
		}
		if typ != websocket.MessageBinary {
			t.Fatalf("text message %q before %q", p, want)
		}
		out.Write(p)
	}
}

func write(t *testing.T, c *websocket.Conn, typ websocket.MessageType, p string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := c.Write(ctx, typ, []byte(p)); err != nil {
		t.Fatal(err)
	}
}

func wsRequest(mods ...func(*http.Request)) *http.Request {
	r := httptest.NewRequest("GET", Path, nil)
	r.Header.Set("Origin", testOrigin)
	r.Header.Set("Connection", "Upgrade")
	r.Header.Set("Upgrade", "websocket")
	r.Header.Set("Sec-WebSocket-Version", "13")
	r.Header.Set("Sec-WebSocket-Key", "dGhlIHNhbXBsZSBub25jZQ==")
	for _, m := range mods {
		m(r)
	}
	return r
}

// The checks before the upgrade, in their order; none of the early ones
// reaches the supervisor.
func TestServeHTTPChecks(t *testing.T) {
	header := func(k, v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set(k, v) } }
	cases := []struct {
		name   string
		opts   []envOption
		prep   func(e *testEnv)
		mods   []func(*http.Request)
		status int
		code   string
		posts  int
	}{
		{"foreign origin", nil, nil, []func(*http.Request){header("Origin", "https://evil.example")}, 403, "origin_mismatch", 0},
		{"origin with path", nil, nil, []func(*http.Request){header("Origin", testOrigin+"/")}, 403, "origin_mismatch", 0},
		{"no origin", nil, nil, []func(*http.Request){func(r *http.Request) { r.Header.Del("Origin") }}, 403, "origin_mismatch", 0},
		{"two origins", nil, nil, []func(*http.Request){func(r *http.Request) { r.Header.Add("Origin", testOrigin) }}, 403, "origin_mismatch", 0},
		{"cross-site", nil, nil, []func(*http.Request){header("Sec-Fetch-Site", "cross-site")}, 403, "origin_mismatch", 0},
		{"same-site", nil, nil, []func(*http.Request){header("Sec-Fetch-Site", "same-site")}, 403, "origin_mismatch", 0},
		{"no session", nil, func(e *testEnv) { e.sessions.none = true }, nil, 401, "unauthenticated", 0},
		{"no right", []envOption{func(o *Options) { o.Authorizer = fakeAuthz{err: access.ErrForbidden} }}, nil, nil, 403, "forbidden", 0},
		{"not fresh", []envOption{func(o *Options) { o.Authorizer = fakeAuthz{} }}, nil, nil, 403, "reauth_required", 0},
		{"authorization fails", []envOption{func(o *Options) { o.Authorizer = fakeAuthz{err: errors.New("db")} }}, nil, nil, 500, "internal", 0},
		{"no upgrade", nil, nil, []func(*http.Request){func(r *http.Request) { r.Header.Del("Upgrade") }}, 426, "upgrade_required", 0},
		{"HTTP/2", nil, nil, []func(*http.Request){func(r *http.Request) { r.ProtoMajor, r.ProtoMinor = 2, 0 }}, 426, "upgrade_required", 0},
		{"POST", nil, nil, []func(*http.Request){func(r *http.Request) { r.Method = http.MethodPost }}, 405, "method_not_allowed", 0},
		{"other path", nil, nil, []func(*http.Request){func(r *http.Request) { r.URL.Path = Path + "/x" }}, 404, "not_found", 0},
		{"check with POST", nil, nil, []func(*http.Request){func(r *http.Request) { r.URL.Path = CheckPath; r.Method = http.MethodPost }}, 405, "method_not_allowed", 0},
		{"no supervisor", []envOption{func(o *Options) { o.Supervisor = nil }}, nil, nil, 503, "supervisor_off", 0},
		{"terminal limit", nil, func(e *testEnv) { e.sup.FailCreate(409, "terminal_limit") }, nil, 409, "terminal_limit", 1},
		{"terminal unavailable", nil, func(e *testEnv) { e.sup.FailCreate(503, "terminal_unavailable") }, nil, 503, "terminal_unavailable", 1},
		{"start timeout", nil, func(e *testEnv) { e.sup.FailCreate(503, "terminal_start_timeout") }, nil, 503, "terminal_start_timeout", 1},
		{"supervisor error", nil, func(e *testEnv) { e.sup.FailCreate(500, "internal") }, nil, 503, "supervisor_unavailable", 1},
		{"supervisor unreachable", []envOption{func(o *Options) { o.Supervisor = NewClient(filepath.Join(o.Dir, "missing.sock")) }}, nil, nil, 503, "supervisor_unavailable", 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t, tc.opts...)
			if tc.prep != nil {
				tc.prep(e)
			}
			rec := httptest.NewRecorder()
			e.m.ServeHTTP(rec, wsRequest(tc.mods...))
			var body struct{ Error string }
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != tc.status || body.Error != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if got := e.sup.Posts(); got != tc.posts {
				t.Fatalf("%d POST, want %d", got, tc.posts)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Error("no Cache-Control: no-store")
			}
			// A failed start after terminal.started still ends with
			// terminal.ended; before it there is none at all.
			var actions []string
			for _, en := range e.audit.list() {
				actions = append(actions, en.Action+" "+en.Details["reason"])
			}
			want := []string(nil)
			if tc.posts > 0 || tc.code == "supervisor_unavailable" {
				want = []string{ActionStarted + " ", ActionEnded + " " + EndStartFailed}
			}
			if !slices.Equal(actions, want) {
				t.Fatalf("audit %q, want %q", actions, want)
			}
		})
	}
}

// The core never takes over a core.sock it did not create and never
// connects to a pty.sock that is no socket.
func TestStartRefusesSockets(t *testing.T) {
	cases := []struct {
		name    string
		prepare func(t *testing.T, dir string)
		// check runs on the directory after the end.
		check func(t *testing.T, dir string)
	}{
		{"core.sock exists", func(t *testing.T, dir string) {
			if err := os.WriteFile(filepath.Join(dir, "core.sock"), []byte("someone else"), 0o600); err != nil {
				t.Error(err)
			}
		}, func(t *testing.T, dir string) {
			if b, err := os.ReadFile(filepath.Join(dir, "core.sock")); err != nil || string(b) != "someone else" {
				t.Errorf("core.sock of someone else: %q %v", b, err)
			}
		}},
		{"pty.sock is a symlink", func(t *testing.T, dir string) {
			if err := os.Rename(filepath.Join(dir, "pty.sock"), filepath.Join(dir, "real.sock")); err != nil {
				t.Error(err)
			}
			if err := os.Symlink("real.sock", filepath.Join(dir, "pty.sock")); err != nil {
				t.Error(err)
			}
		}, func(t *testing.T, dir string) {
			if _, err := os.Lstat(filepath.Join(dir, "core.sock")); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("core.sock left: %v", err)
			}
		}},
		{"pty.sock is missing", func(t *testing.T, dir string) {
			if err := os.Remove(filepath.Join(dir, "pty.sock")); err != nil {
				t.Error(err)
			}
		}, func(*testing.T, string) {}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			e.sup.KeepDirs = true
			e.sup.BeforeAnswer = func(dir string) { tc.prepare(t, dir) }
			rec := httptest.NewRecorder()
			e.m.ServeHTTP(rec, wsRequest())
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "terminal_unavailable") {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if got := e.ended().Details["reason"]; got != EndStartFailed {
				t.Fatalf("reason %q", got)
			}
			a := e.sup.Agent(1)
			if e.sup.Deletes(a.TID) != 1 || !slices.Equal(e.sessions.revokedList(), []string{a.TID}) {
				t.Fatalf("DELETE %d, revoked %v", e.sup.Deletes(a.TID), e.sessions.revokedList())
			}
			tc.check(t, a.Dir)
		})
	}
}

// Without terminal.started there is no terminal: 500 and no POST.
func TestStartedAuditFails(t *testing.T) {
	e := newTestEnv(t)
	e.audit.mu.Lock()
	e.audit.failNext = true
	e.audit.mu.Unlock()
	_, resp, err := e.dial()
	if err == nil || resp == nil || resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("dial: %v %v", err, resp)
	}
	if e.sup.Posts() != 0 || len(e.audit.list()) != 0 {
		t.Fatalf("%d POST, audit %v", e.sup.Posts(), e.audit.list())
	}
}

// The whole way with the fake supervisor and agent: the init frame comes
// first with the token, input and sizes arrive as frames, output comes
// back, the end message names the reason, DELETE comes exactly once and
// neither audit log nor log holds the input.
func TestSessionEndToEnd(t *testing.T) {
	const marker = "SECRET-MARKER-4711"
	cases := []struct {
		name string
		end  func(t *testing.T, e *testEnv, a *terminaltest.Agent, c *websocket.Conn)
		// reason is the end reason; message whether the client gets the
		// end message.
		reason  string
		message bool
	}{
		{"shell exits", func(t *testing.T, _ *testEnv, a *terminaltest.Agent, _ *websocket.Conn) { a.Exit(t, 0) }, EndExit, true},
		{"pty.sock closes without end frame", func(_ *testing.T, _ *testEnv, a *terminaltest.Agent, _ *websocket.Conn) { a.Close() }, EndClosed, true},
		{"browser closes", func(_ *testing.T, _ *testEnv, _ *terminaltest.Agent, c *websocket.Conn) {
			_ = c.Close(websocket.StatusNormalClosure, "")
		}, EndClientGone, false},
		{"invalid message", func(t *testing.T, _ *testEnv, _ *terminaltest.Agent, c *websocket.Conn) {
			write(t, c, websocket.MessageText, `{"type":"paste"}`)
		}, EndInvalid, true},
		{"shutdown", func(_ *testing.T, e *testEnv, _ *terminaltest.Agent, _ *websocket.Conn) { e.m.Shutdown() }, EndShutdown, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			c := e.mustDial()
			a := e.sup.Agent(1)
			a.WaitConnected(t)
			write(t, c, websocket.MessageBinary, "echo "+marker+"\n")
			readOutput(t, c, marker)
			write(t, c, websocket.MessageText, `{"type":"resize","rows":24,"cols":80}`)
			deadline := time.Now().Add(5 * time.Second)
			for len(a.Sizes()) == 0 && time.Now().Before(deadline) {
				time.Sleep(5 * time.Millisecond)
			}
			typ, tok, err := a.Init()
			if typ != termframe.Init || err != nil || tok != "tok-"+a.TID {
				t.Fatalf("first frame %#x token %q err %v", typ, tok, err)
			}
			if got := a.Input(); got != "echo "+marker+"\n" {
				t.Fatalf("input %q", got)
			}
			if got := a.Sizes(); !slices.Equal(got, [][2]uint16{{24, 80}}) {
				t.Fatalf("sizes %v", got)
			}
			coreSock := filepath.Join(a.Dir, "core.sock")
			if fi, err := os.Stat(coreSock); err != nil || fi.Mode().Perm() != 0o666 {
				t.Fatalf("core.sock: %v %v", fi, err)
			}

			tc.end(t, e, a, c)
			if tc.message {
				reason, _ := readEnd(t, c)
				if reason != tc.reason {
					t.Fatalf("end message %q, want %q", reason, tc.reason)
				}
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				_, _, err := c.Read(ctx)
				cancel()
				if websocket.CloseStatus(err) != websocket.StatusNormalClosure {
					t.Fatalf("after the end: %v, want close 1000", err)
				}
			}
			en := e.ended()
			if en.Details["reason"] != tc.reason {
				t.Fatalf("terminal.ended %v, want %s", en.Details, tc.reason)
			}
			if keys := slices.Sorted(maps.Keys(en.Details)); !slices.Equal(keys, []string{"bytes_in", "bytes_out", "duration_s", "reason"}) {
				t.Fatalf("details %v", keys)
			}
			n := len("echo " + marker + "\n")
			if en.Details["bytes_in"] != strconv.Itoa(n) || en.Details["bytes_out"] != strconv.Itoa(n) {
				t.Fatalf("bytes %v, want %d", en.Details, n)
			}
			entries := e.audit.list()
			if len(entries) != 2 || entries[0].Action != ActionStarted || len(entries[0].Details) != 0 ||
				entries[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-1"}) || entries[0].Target.Type != "terminal" ||
				entries[1].Target != entries[0].Target || entries[1].Actor != entries[0].Actor {
				t.Fatalf("audit %+v", entries)
			}
			if !ValidID(entries[0].Target.ID) {
				t.Fatalf("target %q", entries[0].Target.ID)
			}
			if got := e.sup.AllDeletes(); len(got) != 1 || got[a.TID] != 1 {
				t.Fatalf("DELETE %v, want once for %s", got, a.TID)
			}
			if got := e.sessions.revokedList(); !slices.Equal(got, []string{a.TID}) {
				t.Fatalf("revoked %v", got)
			}
			if _, err := os.Lstat(coreSock); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("core.sock still there: %v", err)
			}
			for _, en := range entries {
				if strings.Contains(fmtEntry(en), marker) {
					t.Fatalf("audit holds the input: %+v", en)
				}
			}
			if strings.Contains(e.logs.String(), marker) || strings.Contains(e.logs.String(), "tok-") {
				t.Fatalf("log holds input or token:\n%s", e.logs.String())
			}
		})
	}
}

func fmtEntry(e audit.Entry) string { b, _ := json.Marshal(e); return string(b) }

// One terminal per account: a second WebSocket gets 409 terminal_open.
func TestSecondTerminal(t *testing.T) {
	e := newTestEnv(t)
	c := e.mustDial()
	e.sup.Agent(1).WaitConnected(t)
	_, resp, err := e.dial()
	if err == nil || resp == nil || resp.StatusCode != http.StatusConflict {
		t.Fatalf("second dial: %v %v", err, resp)
	}
	if e.sup.Posts() != 1 {
		t.Fatalf("%d POST", e.sup.Posts())
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
	e.ended()
	// After the end the account may open one again.
	deadline := time.Now().Add(5 * time.Second)
	for {
		c2, _, err := e.dial()
		if err == nil {
			_ = c2.CloseNow()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("dial after the end: %v", err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// The limits of the core end sessions; checks of session, account and
// right end them with their reason.
func TestSessionLimits(t *testing.T) {
	short := Limits{Idle: time.Hour, MaxDuration: time.Hour, Ping: time.Hour, Pong: time.Hour, Write: 5 * time.Second, Check: time.Hour}
	with := func(f func(*Limits)) Limits { l := short; f(&l); return l }
	cases := []struct {
		name   string
		limits Limits
		prep   func(e *testEnv)
		// silent: the client never reads, so it answers no ping.
		silent bool
		reason string
	}{
		{"idle", with(func(l *Limits) { l.Idle = 300 * time.Millisecond }), nil, false, EndIdle},
		{"maximum duration", with(func(l *Limits) { l.MaxDuration = 300 * time.Millisecond }), nil, false, EndMaxDuration},
		{"no pong", with(func(l *Limits) { l.Ping, l.Pong = 100*time.Millisecond, 200*time.Millisecond }), nil, true, EndClientGone},
		{"signed out", with(func(l *Limits) { l.Check = 50 * time.Millisecond }), func(e *testEnv) { e.sessions.setCheck(auth.ErrSessionEnded) }, false, EndSessionEnded},
		{"account locked", with(func(l *Limits) { l.Check = 50 * time.Millisecond }), func(e *testEnv) { e.sessions.setCheck(auth.ErrAccountLocked) }, false, EndAccountLocked},
		{"right revoked", with(func(l *Limits) { l.Check = 50 * time.Millisecond }), func(e *testEnv) { e.rights.revoked.Store(true) }, false, EndRightRevoked},
		{"check fails", with(func(l *Limits) { l.Check = 50 * time.Millisecond; l.MaxDuration = 600 * time.Millisecond }), func(e *testEnv) {
			e.sessions.setCheck(errors.New("database is locked"))
		}, false, EndMaxDuration},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t, withLimits(tc.limits))
			c := e.mustDial()
			e.sup.Agent(1).WaitConnected(t)
			if tc.prep != nil {
				tc.prep(e)
			}
			if tc.silent {
				if got := e.ended().Details["reason"]; got != tc.reason {
					t.Fatalf("reason %q, want %q", got, tc.reason)
				}
				return
			}
			if reason, _ := readEnd(t, c); reason != tc.reason {
				t.Fatalf("end message %q, want %q", reason, tc.reason)
			}
			if got := e.ended().Details["reason"]; got != tc.reason {
				t.Fatalf("terminal.ended %q, want %q", got, tc.reason)
			}
			if e.sup.Deletes(e.sup.Agent(1).TID) != 1 {
				t.Fatal("no DELETE")
			}
		})
	}
}

func TestLimitsDefaults(t *testing.T) {
	if got := (Limits{}).withDefaults(); got.CheckTimeout != 5*time.Second || got.Check != 15*time.Second {
		t.Fatalf("defaults %+v", got)
	}
	if got := (Limits{Check: 100 * time.Millisecond, CheckTimeout: time.Second}).withDefaults(); got.CheckTimeout != time.Second || got.Check != 100*time.Millisecond {
		t.Fatalf("set values %+v", got)
	}
}

// A check slower than Limits.Check is no failure: its time limit is
// Limits.CheckTimeout, not the interval.
func TestSlowCheckKeepsSession(t *testing.T) {
	e := newTestEnv(t, withLimits(Limits{MaxDuration: time.Second, Check: 100 * time.Millisecond}))
	e.sessions.mu.Lock()
	e.sessions.checkDelay = 300 * time.Millisecond
	e.sessions.mu.Unlock()
	c := e.mustDial()
	e.sup.Agent(1).WaitConnected(t)
	if reason, _ := readEnd(t, c); reason != EndMaxDuration {
		t.Fatalf("end message %q, want %q", reason, EndMaxDuration)
	}
	if logs := e.logs.String(); strings.Contains(logs, "checking the session failed") {
		t.Fatalf("check failed:\n%s", logs)
	}
}

// Input holds off the idle limit, sizes do not.
func TestIdleCountsInputOnly(t *testing.T) {
	e := newTestEnv(t, withLimits(Limits{Idle: 400 * time.Millisecond}))
	c := e.mustDial()
	e.sup.Agent(1).WaitConnected(t)
	for range 4 {
		time.Sleep(200 * time.Millisecond)
		write(t, c, websocket.MessageBinary, "x")
		readOutput(t, c, "x")
	}
	start := time.Now()
	go func() {
		for range 10 {
			time.Sleep(50 * time.Millisecond)
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = c.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","rows":10,"cols":10}`))
			cancel()
		}
	}()
	if reason, _ := readEnd(t, c); reason != EndIdle {
		t.Fatalf("reason %q", reason)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("idle end after %v", d)
	}
}

// Messages the core does not understand end the session with invalid.
func TestInvalidMessages(t *testing.T) {
	cases := []struct {
		name string
		typ  websocket.MessageType
		msg  string
	}{
		{"input over 32 KiB", websocket.MessageBinary, strings.Repeat("a", termframe.MaxPayload+1)},
		{"text that is no JSON", websocket.MessageText, "ls"},
		{"unknown type", websocket.MessageText, `{"type":"input","rows":1,"cols":1}`},
		{"rows 0", websocket.MessageText, `{"type":"resize","rows":0,"cols":80}`},
		{"cols 501", websocket.MessageText, `{"type":"resize","rows":24,"cols":501}`},
		{"extra field", websocket.MessageText, `{"type":"resize","rows":24,"cols":80,"x":1}`},
		{"resize over 128 bytes", websocket.MessageText, `{"type":"resize","rows":24,"cols":80}` + strings.Repeat(" ", 100)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			c := e.mustDial()
			e.sup.Agent(1).WaitConnected(t)
			write(t, c, tc.typ, tc.msg)
			if got := e.ended().Details["reason"]; got != EndInvalid {
				t.Fatalf("reason %q", got)
			}
		})
	}
	// Exactly 32 KiB of input pass.
	e := newTestEnv(t)
	c := e.mustDial()
	a := e.sup.Agent(1)
	a.WaitConnected(t)
	write(t, c, websocket.MessageBinary, strings.Repeat("b", termframe.MaxPayload))
	readOutput(t, c, strings.Repeat("b", termframe.MaxPayload))
}

func TestParseResize(t *testing.T) {
	cases := []struct {
		in         string
		rows, cols uint16
		ok         bool
	}{
		{`{"type":"resize","rows":24,"cols":80}`, 24, 80, true},
		{`{"cols":500,"rows":1,"type":"resize"}`, 1, 500, true},
		{` {"type":"resize","rows":24,"cols":80} `, 24, 80, true},
		{`{"type":"resize","rows":24}`, 0, 0, false},
		{`{"type":"resize","rows":24.5,"cols":80}`, 0, 0, false},
		{`{"type":"resize","rows":"24","cols":80}`, 0, 0, false},
		{`{"type":"resize","rows":-1,"cols":80}`, 0, 0, false},
		{`{"type":"resize","rows":24,"cols":80}{}`, 0, 0, false},
		{`{"type":"Resize","rows":24,"cols":80}`, 0, 0, false},
		{`[]`, 0, 0, false},
	}
	for _, tc := range cases {
		rows, cols, ok := parseResize([]byte(tc.in))
		if ok != tc.ok || rows != tc.rows || cols != tc.cols {
			t.Errorf("%s: %d %d %v", tc.in, rows, cols, ok)
		}
	}
}

// At the start the core removes the terminals the supervisor still runs,
// but none of its own.
func TestRemoveOrphans(t *testing.T) {
	e := newTestEnv(t)
	c := e.mustDial()
	own := e.sup.Agent(1)
	own.WaitConnected(t)
	e.sup.AddOrphan("00000000000000aa")
	e.sup.AddOrphan("00000000000000bb")
	e.m.RemoveOrphans(context.Background())
	got := e.sup.AllDeletes()
	if got["00000000000000aa"] != 1 || got["00000000000000bb"] != 1 || got[own.TID] != 0 {
		t.Fatalf("DELETE %v", got)
	}
	if n := strings.Count(e.logs.String(), "left from before the start"); n != 1 {
		t.Fatalf("%d log lines:\n%s", n, e.logs.String())
	}
	_ = c.CloseNow()
}

// After Shutdown new terminals are refused.
func TestShutdownRefusesNew(t *testing.T) {
	e := newTestEnv(t)
	e.m.Shutdown()
	rec := httptest.NewRecorder()
	e.m.ServeHTTP(rec, wsRequest())
	if rec.Code != http.StatusServiceUnavailable || e.sup.Posts() != 0 {
		t.Fatalf("%d %s, %d POST", rec.Code, rec.Body, e.sup.Posts())
	}
}

func TestCoreSockHandler(t *testing.T) {
	cases := []struct {
		name, method, host, path string
		header                   http.Header
		status                   int
	}{
		{"members", "GET", CoreHost, "/api/v1/members", nil, 200},
		{"change a member", "PATCH", CoreHost, "/api/v1/members/m1", nil, 200},
		{"sign-in status", "GET", CoreHost, "/api/v1/auth/status", nil, 200},
		{"POST status", "POST", CoreHost, "/api/v1/auth/status", nil, 404},
		{"logout", "POST", CoreHost, "/api/v1/auth/logout", nil, 404},
		{"logout everywhere", "POST", CoreHost, "/api/v1/auth/logout-all", nil, 404},
		{"reauth", "POST", CoreHost, "/api/v1/auth/reauth/totp", nil, 404},
		{"CLI sign-in", "POST", CoreHost, "/api/v1/auth/cli/login", nil, 404},
		{"sign-in API root", "GET", CoreHost, "/api/v1/auth", nil, 404},
		{"another terminal", "GET", CoreHost, Path, nil, 404},
		{"state of a confirmation", "GET", CoreHost, ConfirmPath + strings.Repeat("ab", 16), nil, 200},
		{"cancel a confirmation", "DELETE", CoreHost, ConfirmPath + strings.Repeat("ab", 16), nil, 200},
		{"confirm from the shell", "POST", CoreHost, ConfirmPath + strings.Repeat("ab", 16), nil, 404},
		{"change a confirmation", "PUT", CoreHost, ConfirmPath + strings.Repeat("ab", 16), nil, 404},
		{"confirmation, short ID", "GET", CoreHost, ConfirmPath + "abc", nil, 404},
		{"confirmation, upper case", "GET", CoreHost, ConfirmPath + strings.Repeat("AB", 16), nil, 404},
		{"confirmations", "GET", CoreHost, ConfirmPath, nil, 404},
		{"terminal check", "GET", CoreHost, CheckPath, nil, 404},
		{"OIDC", "GET", CoreHost, "/oidc/authorize", nil, 404},
		{"web UI", "GET", CoreHost, "/", nil, 404},
		{"health", "GET", CoreHost, "/vos/health", nil, 404},
		{"dot dot", "GET", CoreHost, "/api/v1/../../oidc/token", nil, 404},
		{"double slash", "GET", CoreHost, "/api/v1//members", nil, 404},
		{"other host", "GET", "localhost:8300", "/api/v1/members", nil, 403},
		{"public host", "GET", "verein.example", "/api/v1/members", nil, 403},
		{"module host", "GET", "imkerei-abc.verein.example", "/api/v1/members", nil, 403},
		{"X-Forwarded-Host", "GET", CoreHost, "/api/v1/members", http.Header{"X-Forwarded-Host": {"verein.example"}}, 403},
		{"X-Forwarded-For", "GET", CoreHost, "/api/v1/members", http.Header{"X-Forwarded-For": {"192.0.2.1"}}, 403},
		{"Forwarded", "GET", CoreHost, "/api/v1/members", http.Header{"Forwarded": {"for=192.0.2.1"}}, 403},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reached bool
			h := CoreSockHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { reached = true }), "0123456789abcdef")
			r := httptest.NewRequest(tc.method, "http://x"+tc.path, nil)
			r.URL.Path = tc.path
			r.Host = tc.host
			for k, v := range tc.header {
				r.Header[k] = v
			}
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, r)
			if rec.Code != tc.status || reached != (tc.status == 200) {
				t.Fatalf("%d (reached %v), want %d: %s", rec.Code, reached, tc.status, rec.Body)
			}
		})
	}
	// An encoded path is refused.
	r := httptest.NewRequest("GET", "http://x/api/v1/members%2Fx", nil)
	r.Host = CoreHost
	rec := httptest.NewRecorder()
	CoreSockHandler(http.NotFoundHandler(), "t").ServeHTTP(rec, r)
	if rec.Code != 404 {
		t.Fatalf("encoded path: %d", rec.Code)
	}
}

func TestNewManagerNeedsAll(t *testing.T) {
	full := Options{Origin: testOrigin, Authorizer: fakeAuthz{}, Sessions: &fakeSessions{}, Rights: &fakeRights{}, Audit: &fakeAudit{}}
	if _, err := NewManager(full); err != nil {
		t.Fatal(err)
	}
	for name, f := range map[string]func(*Options){
		"origin":     func(o *Options) { o.Origin = "" },
		"authorizer": func(o *Options) { o.Authorizer = nil },
		"sessions":   func(o *Options) { o.Sessions = nil },
		"rights":     func(o *Options) { o.Rights = nil },
		"audit":      func(o *Options) { o.Audit = nil },
		"supervisor without dir": func(o *Options) {
			o.Supervisor = NewClient("/nowhere")
			o.NewServer = func(http.Handler) *http.Server { return nil }
		},
		"supervisor without server": func(o *Options) { o.Supervisor = NewClient("/nowhere"); o.Dir = "/tmp" },
	} {
		o := full
		f(&o)
		if _, err := NewManager(o); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}

// GET /api/v1/terminal/check answers in its order without any call to the
// supervisor: session, right, supervisor, open terminal, fresh confirmation.
func TestCheck(t *testing.T) {
	notFresh := func(o *Options) { o.Authorizer = fakeAuthz{} }
	noRight := func(o *Options) { o.Authorizer = fakeAuthz{err: access.ErrForbidden} }
	noSupervisor := func(o *Options) { o.Supervisor = nil }
	open := func(e *testEnv) {
		s, code := e.m.reserve("acc-1")
		if s == nil {
			e.t.Fatal(code)
		}
		e.t.Cleanup(func() { e.m.release(s) })
	}
	cases := []struct {
		name   string
		opts   []envOption
		prep   func(e *testEnv)
		method string
		status int
		code   string
	}{
		{"ready", nil, nil, "GET", 204, ""},
		{"no session", nil, func(e *testEnv) { e.sessions.none = true }, "GET", 401, "unauthenticated"},
		{"no right", []envOption{noRight}, nil, "GET", 403, "forbidden"},
		{"no right tells nothing about the supervisor", []envOption{noRight, noSupervisor}, nil, "GET", 403, "forbidden"},
		{"no supervisor", []envOption{noSupervisor}, nil, "GET", 503, "supervisor_off"},
		{"no supervisor before the confirmation", []envOption{noSupervisor, notFresh}, nil, "GET", 503, "supervisor_off"},
		{"terminal open", nil, open, "GET", 409, "terminal_open"},
		{"terminal open before the confirmation", []envOption{notFresh}, open, "GET", 409, "terminal_open"},
		{"not fresh", []envOption{notFresh}, nil, "GET", 403, "reauth_required"},
		{"shutting down", nil, func(e *testEnv) { e.m.Shutdown() }, "GET", 503, "terminal_unavailable"},
		{"POST", nil, nil, "POST", 405, "method_not_allowed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t, tc.opts...)
			if tc.prep != nil {
				tc.prep(e)
			}
			// Neither Origin nor an upgrade: a plain fetch of the page.
			r := httptest.NewRequest(tc.method, CheckPath, nil)
			rec := httptest.NewRecorder()
			e.m.ServeHTTP(rec, r)
			var body struct{ Error string }
			_ = json.Unmarshal(rec.Body.Bytes(), &body)
			if rec.Code != tc.status || body.Error != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Error("no Cache-Control: no-store")
			}
			if n := e.sup.Requests(); n != 0 {
				t.Fatalf("%d calls to the supervisor", n)
			}
			if n := len(e.audit.list()); n != 0 {
				t.Fatalf("%d audit entries", n)
			}
		})
	}
}

// The first start after an update takes longer than ReadTimeout and
// WriteTimeout of the server: the upgrade still works, and so does the
// error answer of a slow failed start.
func TestStartOutlastsServerTimeouts(t *testing.T) {
	slow := func(t *testing.T) *testEnv {
		e := newTestEnv(t)
		e.sup.CreateDelay = 2 * time.Second
		e.srv.Close()
		e.srv = httptest.NewUnstartedServer(e.m)
		e.srv.Config.ReadTimeout = time.Second
		e.srv.Config.WriteTimeout = time.Second
		e.srv.Start()
		return e
	}
	t.Run("upgrade", func(t *testing.T) {
		e := slow(t)
		c := e.mustDial()
		e.sup.Agent(1).WaitConnected(t)
		write(t, c, websocket.MessageBinary, "still here\n")
		readOutput(t, c, "still here\n")
	})
	t.Run("error answer", func(t *testing.T) {
		e := slow(t)
		e.sup.FailCreate(503, "terminal_unavailable")
		_, resp, err := e.dial()
		if err == nil || resp == nil || resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("dial: %v %v", err, resp)
		}
		var body struct{ Error string }
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil || body.Error != "terminal_unavailable" {
			t.Fatalf("answer %+v %v", body, err)
		}
	})
}

// Once Manager.Wait returns, no goroutine of pump runs any more, whatever
// ended the session.
func TestNoGoroutinesAfterWait(t *testing.T) {
	cases := []struct {
		name string
		end  func(e *testEnv, a *terminaltest.Agent, c *websocket.Conn)
	}{
		{"shell exits", func(_ *testEnv, a *terminaltest.Agent, _ *websocket.Conn) { a.Exit(t, 0) }},
		{"browser closes", func(_ *testEnv, _ *terminaltest.Agent, c *websocket.Conn) { _ = c.CloseNow() }},
		{"shutdown", func(e *testEnv, _ *terminaltest.Agent, _ *websocket.Conn) { e.m.Shutdown() }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newTestEnv(t)
			c := e.mustDial()
			a := e.sup.Agent(1)
			a.WaitConnected(t)
			// The output reaches the browser once pump runs.
			write(t, c, websocket.MessageBinary, "x")
			readOutput(t, c, "x")
			if n := e.m.pumping.Load(); n != 4 {
				t.Fatalf("%d goroutines of pump while it runs, want 4", n)
			}
			tc.end(e, a, c)
			e.ended()
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if err := e.m.Wait(ctx); err != nil {
				t.Fatal(err)
			}
			if n := e.m.pumping.Load(); n != 0 {
				t.Fatalf("%d goroutines of pump after Wait", n)
			}
			// pumping is kept by goPump itself, so it misses a goroutine
			// started some other way; the stacks of all goroutines do not.
			if left := sessionGoroutines(time.Second); left != "" {
				t.Fatalf("goroutines of the session after Wait:\n%s", left)
			}
		})
	}
}

// sessionGoroutines waits up to d for every goroutine with a frame in a
// method of session to end and returns the stacks of those still left.
func sessionGoroutines(d time.Duration) string {
	deadline := time.Now().Add(d)
	for {
		buf := make([]byte, 1<<20)
		buf = buf[:runtime.Stack(buf, true)]
		var left []string
		for g := range strings.SplitSeq(string(buf), "\n\n") {
			if strings.Contains(g, "terminal.(*session).") {
				left = append(left, g)
			}
		}
		if len(left) == 0 || time.Now().After(deadline) {
			return strings.Join(left, "\n\n")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestCleanupBudget(t *testing.T) {
	m, err := NewManager(Options{Origin: testOrigin, Authorizer: fakeAuthz{}, Sessions: &fakeSessions{}, Rights: &fakeRights{},
		Audit: &fakeAudit{}, Limits: Limits{Write: 7 * time.Second}})
	if err != nil {
		t.Fatal(err)
	}
	if got, want := m.CleanupBudget(), deleteBudget+auditTimeout+7*time.Second; got != want {
		t.Fatalf("%v, want %v", got, want)
	}
}
