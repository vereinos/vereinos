package terminal

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/termframe"
	"github.com/vereinos/vereinos/core/internal/terminal/terminaltest"
)

// switchAuthz is an authorizer the test changes between requests: the
// account acc-1 with core.terminal.use, core.modules.manage unless
// noManage, core.transport.apply unless noTransport, fresh unless stale.
type switchAuthz struct {
	mu                           sync.Mutex
	stale, noManage, noTransport bool
}

func (a *switchAuthz) set(stale, noManage bool) {
	a.mu.Lock()
	a.stale, a.noManage = stale, noManage
	a.mu.Unlock()
}

func (a *switchAuthz) Authorize(_ *http.Request, right access.Right) (access.Principal, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	switch {
	case right == access.ModulesManage && a.noManage, right == access.TransportApply && a.noTransport:
		return access.Principal{}, access.ErrForbidden
	case right != access.TerminalUse && right != access.ModulesManage && right != access.TransportApply:
		return access.Principal{}, access.ErrForbidden
	}
	return access.Principal{ID: "acc-1", Fresh: !a.stale}, nil
}

// fakeClock is the clock of the confirmations.
type fakeClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *fakeClock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.at
}

func (c *fakeClock) add(d time.Duration) {
	c.mu.Lock()
	c.at = c.at.Add(d)
	c.mu.Unlock()
}

// runs records what the runner was asked to run.
type runs struct {
	mu      sync.Mutex
	calls   []Action
	session []string
	who     []string
	code    string
	// block, if set, holds every run until it is closed.
	block chan struct{}
	// noJob: a run ends without a job, as a transport of roles only.
	noJob bool
}

func (r *runs) run(_ context.Context, p access.Principal, session string, a Action) (string, any, int, string) {
	if r.block != nil {
		<-r.block
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, a)
	r.session = append(r.session, session)
	r.who = append(r.who, p.ID)
	if r.code != "" {
		return "", nil, http.StatusConflict, r.code
	}
	if r.noJob {
		return "", map[string]bool{"roles_applied": true}, 0, ""
	}
	return "job-1", map[string]string{"id": "job-1"}, 0, ""
}

func (r *runs) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

// confirmEnv is a running terminal whose shell can ask for actions.
type confirmEnv struct {
	*testEnv
	authz *switchAuthz
	clock *fakeClock
	runs  *runs
	ws    *websocket.Conn
	agent *terminaltest.Agent
}

func newConfirmEnv(t *testing.T) *confirmEnv {
	t.Helper()
	ce := &confirmEnv{authz: &switchAuthz{}, clock: &fakeClock{at: time.Date(2026, 11, 10, 14, 30, 0, 0, time.UTC)}, runs: &runs{}}
	ce.testEnv = newTestEnv(t, func(o *Options) {
		o.Authorizer = ce.authz
		o.Now = ce.clock.now
	})
	ce.m.SetRunner(ce.runs.run)
	// The shell reaches the confirmations on core.sock.
	ce.m.SetCoreHandler(ce.m)
	ce.ws = ce.mustDial()
	ce.agent = ce.sup.Agent(1)
	ce.agent.WaitConnected(t)
	return ce
}

var stopImkerei = Action{Action: "stop", Module: "imkerei"}

// request asks for a as the shell would and checks the confirm message.
func (ce *confirmEnv) request(t *testing.T, a Action) Confirmation {
	t.Helper()
	c, err := ce.m.Request(context.Background(), ce.agent.TID, a)
	if err != nil {
		t.Fatal(err)
	}
	msg := readText(t, ce.ws)
	var got struct {
		Type, ID, Action, Module string
		ExpiresAt                string `json:"expires_at"`
		All                      bool
	}
	if err := json.Unmarshal(msg, &got); err != nil || got.Type != "confirm" || got.ID != c.ID || got.Action != a.Action || got.Module != a.Module ||
		got.All != a.All || got.ExpiresAt != c.ExpiresAt.UTC().Format(time.RFC3339) {
		t.Fatalf("confirm message %s for %+v", msg, c)
	}
	return c
}

// readText reads the next text message, skipping output.
func readText(t *testing.T, c *websocket.Conn) []byte {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for {
		typ, p, err := c.Read(ctx)
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		if typ == websocket.MessageText {
			return p
		}
	}
}

// expectClosed reads the confirm_closed message of id with state.
func expectClosed(t *testing.T, c *websocket.Conn, id, state string) {
	t.Helper()
	msg := readText(t, c)
	var got map[string]any
	if err := json.Unmarshal(msg, &got); err != nil || got["type"] != "confirm_closed" || got["id"] != id || got["state"] != state || len(got) != 3 {
		t.Fatalf("message %s, want confirm_closed %s", msg, state)
	}
}

// browser sends method to the confirmation id as the browser.
func (ce *confirmEnv) browser(t *testing.T, method, id, body string, mods ...func(*http.Request)) (int, string) {
	t.Helper()
	req, err := http.NewRequest(method, ce.srv.URL+ConfirmPath+id, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Origin", testOrigin)
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	for _, m := range mods {
		m(req)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, string(out)
}

const stopBody = `{"action":"stop","module":"imkerei","all":false}`

func errorOf(body string) string {
	var e errorJSON
	_ = json.Unmarshal([]byte(body), &e)
	return e.Error
}

func (ce *confirmEnv) state(t *testing.T) *confirmation {
	t.Helper()
	ce.m.mu.Lock()
	defer ce.m.mu.Unlock()
	for _, s := range ce.m.active {
		if s.confirm != nil {
			c := *s.confirm
			return &c
		}
	}
	t.Fatal("no confirmation")
	return nil
}

// Each refusal of the order: none runs the action, the confirmation stays
// open.
func TestConfirmRefusals(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(ce *confirmEnv)
		mod    func(*http.Request)
		body   string
		status int
		code   string
	}{
		{"wrong origin", nil, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, stopBody, http.StatusForbidden, "origin_mismatch"},
		{"cross-site", nil, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }, stopBody, http.StatusForbidden, "origin_mismatch"},
		{"not signed in", func(ce *confirmEnv) { ce.sessions.mu.Lock(); ce.sessions.none = true; ce.sessions.mu.Unlock() }, nil, stopBody, http.StatusUnauthorized, "unauthenticated"},
		{"without core.modules.manage", func(ce *confirmEnv) { ce.authz.set(false, true) }, nil, stopBody, http.StatusForbidden, "forbidden"},
		{"another session of the account", func(ce *confirmEnv) { ce.sessions.mu.Lock(); ce.sessions.id = "sess-2"; ce.sessions.mu.Unlock() }, nil, stopBody, http.StatusNotFound, "not_found"},
		{"not fresh", func(ce *confirmEnv) { ce.authz.set(true, false) }, nil, stopBody, http.StatusForbidden, "reauth_required"},
		{"another module", nil, nil, `{"action":"stop","module":"kasse","all":false}`, http.StatusConflict, "confirmation_mismatch"},
		{"another action", nil, nil, `{"action":"start","module":"imkerei","all":false}`, http.StatusConflict, "confirmation_mismatch"},
		{"all", nil, nil, `{"action":"stop","module":"imkerei","all":true}`, http.StatusConflict, "confirmation_mismatch"},
		{"field missing", nil, nil, `{"action":"stop","module":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"unknown field", nil, nil, `{"action":"stop","module":"imkerei","all":false,"purge":true}`, http.StatusBadRequest, "invalid_request"},
		{"plan of a transport", nil, nil, `{"action":"stop","module":"imkerei","all":false,"plan_id":""}`, http.StatusBadRequest, "invalid_request"},
		{"expired", func(ce *confirmEnv) { ce.clock.add(confirmTTL) }, nil, stopBody, http.StatusGone, "confirmation_expired"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ce := newConfirmEnv(t)
			c := ce.request(t, stopImkerei)
			if tc.setup != nil {
				tc.setup(ce)
			}
			var mods []func(*http.Request)
			if tc.mod != nil {
				mods = append(mods, tc.mod)
			}
			status, body := ce.browser(t, http.MethodPost, c.ID, tc.body, mods...)
			if status != tc.status || errorOf(body) != tc.code {
				t.Fatalf("%d %s, want %d %s", status, body, tc.status, tc.code)
			}
			if ce.runs.count() != 0 {
				t.Fatal("the action ran")
			}
			want := ConfirmPending
			if tc.code == "confirmation_expired" {
				want = ConfirmExpired
				expectClosed(t, ce.ws, c.ID, ConfirmExpired)
			}
			if st := ce.state(t); st.state != want {
				t.Fatalf("state %s, want %s", st.state, want)
			}
		})
	}
}

// The confirmation runs the stored action once, as the confirming
// session, for the session of the terminal.
func TestConfirmRuns(t *testing.T) {
	ce := newConfirmEnv(t)
	c := ce.request(t, stopImkerei)
	if !c.ExpiresAt.Equal(ce.clock.now().Add(2 * time.Minute)) {
		t.Fatalf("expires %v", c.ExpiresAt)
	}
	// A second request while one is open.
	if _, err := ce.m.Request(context.Background(), ce.agent.TID, stopImkerei); !errors.Is(err, ErrConfirmationPending) {
		t.Fatalf("second request: %v", err)
	}
	status, body := ce.browser(t, http.MethodPost, c.ID, stopBody)
	if status != http.StatusAccepted || strings.TrimSpace(body) != `{"job":{"id":"job-1"}}` {
		t.Fatalf("%d %s", status, body)
	}
	expectClosed(t, ce.ws, c.ID, ConfirmConfirmed)
	started := ce.audit.list()[0].Target.ID
	if ce.runs.count() != 1 || !reflect.DeepEqual(ce.runs.calls[0], stopImkerei) || ce.runs.session[0] != started || ce.runs.who[0] != "acc-1" {
		t.Fatalf("runs %+v %v %v, session %s", ce.runs.calls, ce.runs.session, ce.runs.who, started)
	}
	if st := ce.state(t); st.state != ConfirmConfirmed || st.job != "job-1" {
		t.Fatalf("state %+v", st)
	}
	// Once only.
	if status, body := ce.browser(t, http.MethodPost, c.ID, stopBody); status != http.StatusConflict || errorOf(body) != "confirmation_closed" {
		t.Fatalf("again: %d %s", status, body)
	}
	// A closed one is replaced by the next request, but not at once.
	if _, err := ce.m.Request(context.Background(), ce.agent.TID, stopImkerei); !errors.Is(err, ErrTooSoon) {
		t.Fatalf("request right after: %v", err)
	}
	ce.clock.add(confirmGap)
	next := ce.request(t, Action{Action: "backup", All: true})
	if next.ID == c.ID {
		t.Fatal("same ID")
	}
	if strings.Contains(ce.logs.String(), "tok-") {
		t.Fatalf("log holds the token:\n%s", ce.logs.String())
	}
}

// Of two POSTs at once exactly one runs the action.
func TestConfirmTwice(t *testing.T) {
	ce := newConfirmEnv(t)
	c := ce.request(t, stopImkerei)
	type answer struct {
		status int
		body   string
	}
	answers := make(chan answer, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			status, body := ce.browser(t, http.MethodPost, c.ID, stopBody)
			answers <- answer{status, body}
		})
	}
	wg.Wait()
	close(answers)
	var codes []int
	for a := range answers {
		codes = append(codes, a.status)
		if a.status == http.StatusConflict && errorOf(a.body) != "confirmation_closed" {
			t.Fatalf("second: %s", a.body)
		}
	}
	if ce.runs.count() != 1 || !(codes[0] == http.StatusAccepted && codes[1] == http.StatusConflict || codes[1] == http.StatusAccepted && codes[0] == http.StatusConflict) {
		t.Fatalf("runs %d, answers %v", ce.runs.count(), codes)
	}
}

// The browser rejects with DELETE: same checks except the fresh one; a
// POST after it is refused.
func TestConfirmReject(t *testing.T) {
	ce := newConfirmEnv(t)
	c := ce.request(t, stopImkerei)
	ce.authz.set(true, false)
	if status, body := ce.browser(t, http.MethodDelete, c.ID, "", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }); status != http.StatusForbidden {
		t.Fatalf("wrong origin: %d %s", status, body)
	}
	if status, body := ce.browser(t, http.MethodDelete, c.ID, ""); status != http.StatusNoContent {
		t.Fatalf("reject: %d %s", status, body)
	}
	expectClosed(t, ce.ws, c.ID, ConfirmRejected)
	ce.authz.set(false, false)
	if status, body := ce.browser(t, http.MethodPost, c.ID, stopBody); status != http.StatusConflict || errorOf(body) != "confirmation_closed" {
		t.Fatalf("POST after DELETE: %d %s", status, body)
	}
	if ce.runs.count() != 0 {
		t.Fatal("the action ran")
	}
	// A GET from the browser finds nothing.
	if status, _ := ce.browser(t, http.MethodGet, c.ID, ""); status != http.StatusNotFound {
		t.Fatalf("GET from the browser: %d", status)
	}
}

// A refusal of the supervisor fails the confirmation with its code.
func TestConfirmFailed(t *testing.T) {
	ce := newConfirmEnv(t)
	ce.runs.code = "busy"
	c := ce.request(t, stopImkerei)
	if status, body := ce.browser(t, http.MethodPost, c.ID, stopBody); status != http.StatusConflict || errorOf(body) != "busy" {
		t.Fatalf("%d %s", status, body)
	}
	expectClosed(t, ce.ws, c.ID, ConfirmFailed)
	if st := ce.state(t); st.state != ConfirmFailed || st.code != "busy" {
		t.Fatalf("state %+v", st)
	}
}

// When the terminal ends, its confirmation is cancelled and nothing runs.
func TestConfirmEndsWithTheTerminal(t *testing.T) {
	ce := newConfirmEnv(t)
	c := ce.request(t, stopImkerei)
	ce.m.mu.Lock()
	var s *session
	for _, a := range ce.m.active {
		s = a
	}
	conf := s.confirm
	ce.m.mu.Unlock()
	ce.agent.Exit(t, 0)
	ce.ended()
	ce.m.mu.Lock()
	state := conf.state
	ce.m.mu.Unlock()
	if state != ConfirmCancelled {
		t.Fatalf("state %s", state)
	}
	// 409 while the session cleans up, 404 once it is gone.
	if status, _ := ce.browser(t, http.MethodPost, c.ID, stopBody); status != http.StatusNotFound && status != http.StatusConflict {
		t.Fatalf("POST after the end: %d", status)
	}
	if _, err := ce.m.Request(context.Background(), ce.agent.TID, stopImkerei); !errors.Is(err, ErrNoTerminal) {
		t.Fatalf("request after the end: %v", err)
	}
	if ce.runs.count() != 0 {
		t.Fatal("the action ran")
	}
}

// The shell reads and cancels its confirmation on core.sock, only GET and
// DELETE and only of its own terminal.
func TestConfirmFromTheShell(t *testing.T) {
	ce := newConfirmEnv(t)
	c := ce.request(t, stopImkerei)
	shell := ce.shellClient(t)
	status, got := shell(http.MethodGet, c.ID)
	if status != http.StatusOK || got["state"] != ConfirmPending || got["action"] != "stop" || got["module"] != "imkerei" || got["expires_at"] != "2026-11-10T14:32:00Z" {
		t.Fatalf("GET: %d %v", status, got)
	}
	if status, _ := shell(http.MethodPost, c.ID); status != http.StatusNotFound {
		t.Fatalf("POST on core.sock: %d", status)
	}
	if status, _ := shell(http.MethodGet, strings.Repeat("0", 32)); status != http.StatusNotFound {
		t.Fatalf("unknown ID: %d", status)
	}
	// The confirmation of another terminal is not found.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, ConfirmPath+c.ID, nil)
	ce.m.ServeHTTP(rec, req.WithContext(auth.WithTerminal(req.Context(), "fedcba9876543210")))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("another terminal: %d %s", rec.Code, rec.Body)
	}
	if status, got := shell(http.MethodDelete, c.ID); status != http.StatusOK || got["state"] != ConfirmCancelled {
		t.Fatalf("DELETE: %d %v", status, got)
	}
	expectClosed(t, ce.ws, c.ID, ConfirmCancelled)
	if status, _ := ce.browser(t, http.MethodPost, c.ID, stopBody); status != http.StatusConflict {
		t.Fatalf("POST after cancel: %d", status)
	}
	// A closed one stays for GET for a while, then it is gone.
	if status, got := shell(http.MethodGet, c.ID); status != http.StatusOK || got["state"] != ConfirmCancelled {
		t.Fatalf("GET after cancel: %d %v", status, got)
	}
	ce.clock.add(confirmKeep + time.Second)
	if status, _ := shell(http.MethodGet, c.ID); status != http.StatusNotFound {
		t.Fatalf("GET later: %d", status)
	}
}

// shellClient talks to core.sock of the terminal of ce as its shell.
func (ce *confirmEnv) shellClient(t *testing.T) func(method, id string) (int, map[string]any) {
	core := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, "unix", filepath.Join(ce.agent.Dir, coreSocketName))
	}}}
	return func(method, id string) (int, map[string]any) {
		t.Helper()
		req, err := http.NewRequest(method, "http://"+CoreHost+ConfirmPath+id, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Authorization", "Bearer tok-"+ce.agent.TID)
		resp, err := core.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}
}

// While the supervisor starts a confirmed action, the shell sees it as
// confirmed without a job, long after the keep time of a closed one; a
// DELETE changes nothing and a new request waits.
func TestConfirmWhileStarting(t *testing.T) {
	ce := newConfirmEnv(t)
	ce.runs.block = make(chan struct{})
	c := ce.request(t, stopImkerei)
	shell := ce.shellClient(t)
	posted := make(chan int, 1)
	go func() {
		status, _ := ce.browser(t, http.MethodPost, c.ID, stopBody)
		posted <- status
	}()
	// Wait until the confirmation is confirmed and the run blocks.
	for deadline := time.Now().Add(10 * time.Second); ce.state(t).state != ConfirmConfirmed; {
		if time.Now().After(deadline) {
			t.Fatal("not confirmed")
		}
		time.Sleep(time.Millisecond)
	}
	ce.clock.add(confirmKeep + time.Minute)
	if status, got := shell(http.MethodGet, c.ID); status != http.StatusOK || got["state"] != ConfirmConfirmed || got["job"] != nil {
		t.Fatalf("GET while starting: %d %v", status, got)
	}
	if status, got := shell(http.MethodDelete, c.ID); status != http.StatusConflict || got["error"] != "confirmation_closed" {
		t.Fatalf("DELETE while starting: %d %v", status, got)
	}
	if _, err := ce.m.Request(context.Background(), ce.agent.TID, stopImkerei); !errors.Is(err, ErrConfirmationPending) {
		t.Fatalf("request while starting: %v", err)
	}
	close(ce.runs.block)
	if status := <-posted; status != http.StatusAccepted {
		t.Fatalf("POST: %d", status)
	}
	expectClosed(t, ce.ws, c.ID, ConfirmConfirmed)
	if ce.runs.count() != 1 {
		t.Fatalf("runs %d", ce.runs.count())
	}
	if status, got := shell(http.MethodGet, c.ID); status != http.StatusOK || got["state"] != ConfirmConfirmed || got["job"] != "job-1" {
		t.Fatalf("GET after the start: %d %v", status, got)
	}
}

// Output and the messages of the confirmations go to the browser side by
// side (go test -race): every message arrives, in order.
func TestConfirmNextToOutput(t *testing.T) {
	ce := newConfirmEnv(t)
	stop := make(chan struct{})
	var wg sync.WaitGroup
	wg.Go(func() {
		for {
			select {
			case <-stop:
				return
			default:
			}
			ce.agent.Send(t, termframe.Output, []byte(strings.Repeat("x", 512)))
		}
	})
	for range 5 {
		ce.clock.add(confirmGap)
		c := ce.request(t, stopImkerei)
		if status, body := ce.browser(t, http.MethodDelete, c.ID, ""); status != http.StatusNoContent {
			t.Fatalf("%d %s", status, body)
		}
		expectClosed(t, ce.ws, c.ID, ConfirmRejected)
	}
	close(stop)
	wg.Wait()
}

var transportAction = Action{Action: ActionTransport, PlanID: strings.Repeat("ab", 32),
	Steps:  []Step{{Module: "imkerei", From: "2026.10.0", To: "2026.11.0"}, {Module: "kasse", From: "2026.10.1", To: "2026.11.0"}},
	Target: []byte(`{"format":"vereinos-stand/1"}`)}

// A transport shows its steps and plan in the browser, never its target;
// confirming it needs core.transport.apply and exactly its plan.
func TestConfirmTransport(t *testing.T) {
	body := `{"action":"transport","module":"","all":false,"plan_id":"` + transportAction.PlanID + `"}`
	other := `{"action":"transport","module":"","all":false,"plan_id":"` + strings.Repeat("cd", 32) + `"}`
	for _, tc := range []struct {
		name                  string
		noManage, noTransport bool
		body                  string
		status                int
		code                  string
	}{
		{"without core.modules.manage", true, false, body, http.StatusAccepted, ""},
		{"without core.transport.apply", false, true, body, http.StatusForbidden, "forbidden"},
		{"another plan", false, false, other, http.StatusConflict, "confirmation_mismatch"},
		{"without plan", false, false, `{"action":"transport","module":"","all":false}`, http.StatusBadRequest, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ce := newConfirmEnv(t)
			c, err := ce.m.Request(context.Background(), ce.agent.TID, transportAction)
			if err != nil {
				t.Fatal(err)
			}
			msg := readText(t, ce.ws)
			var got map[string]any
			if err := json.Unmarshal(msg, &got); err != nil || got["type"] != "confirm" || got["action"] != ActionTransport || got["plan_id"] != transportAction.PlanID || len(got) != 11 {
				t.Fatalf("message %s", msg)
			}
			if !strings.Contains(string(msg), `"steps":[{"module":"imkerei","from":"2026.10.0","to":"2026.11.0"},{"module":"kasse","from":"2026.10.1","to":"2026.11.0"}],"roles":[],"structure":[]}`) ||
				strings.Contains(string(msg), "vereinos-stand") {
				t.Fatalf("message %s", msg)
			}
			ce.authz.mu.Lock()
			ce.authz.noManage, ce.authz.noTransport = tc.noManage, tc.noTransport
			ce.authz.mu.Unlock()
			status, out := ce.browser(t, http.MethodPost, c.ID, tc.body)
			if status != tc.status || errorOf(out) != tc.code {
				t.Fatalf("%d %s, want %d %s", status, out, tc.status, tc.code)
			}
			if tc.code != "" {
				if ce.runs.count() != 0 {
					t.Fatal("the action ran")
				}
				return
			}
			if ce.runs.count() != 1 || !reflect.DeepEqual(ce.runs.calls[0], transportAction) {
				t.Fatalf("runs %+v", ce.runs.calls)
			}
		})
	}
}

// The role steps of a transport go to the browser with the number of
// holders; a transport without a job is done for the shell once it ran.
func TestConfirmTransportRoles(t *testing.T) {
	ce := newConfirmEnv(t)
	ce.runs.noJob = true
	two := 2
	a := Action{Action: ActionTransport, PlanID: strings.Repeat("ab", 32), Target: []byte(`{}`), Roles: []RoleStep{
		{Kind: "role_create", Role: "kasse", Name: "Kasse", Add: []string{"core.members.read"}},
		{Kind: "role_update", Role: "imker", Name: "", Remove: []string{"imkerei.staende.schreiben"}, Holders: &two},
	}}
	c, err := ce.m.Request(context.Background(), ce.agent.TID, a)
	if err != nil {
		t.Fatal(err)
	}
	msg := string(readText(t, ce.ws))
	want := `"steps":[],"roles":[{"kind":"role_create","role":"kasse","name":"Kasse","add":["core.members.read"],"remove":[]},` +
		`{"kind":"role_update","role":"imker","name":"","add":[],"remove":["imkerei.staende.schreiben"],"holders":2}],"structure":[]}`
	if !strings.HasSuffix(msg, want) {
		t.Fatalf("message %s", msg)
	}
	shell := ce.shellClient(t)
	if _, st := shell(http.MethodGet, c.ID); st["done"] != nil {
		t.Fatalf("pending %v", st)
	}
	body := `{"action":"transport","module":"","all":false,"plan_id":"` + a.PlanID + `"}`
	if status, out := ce.browser(t, http.MethodPost, c.ID, body); status != http.StatusAccepted || !strings.Contains(out, `"roles_applied":true`) {
		t.Fatalf("%d %s", status, out)
	}
	if _, st := shell(http.MethodGet, c.ID); st["state"] != ConfirmConfirmed || st["done"] != true || st["job"] != nil {
		t.Fatalf("state %v", st)
	}
}

// The structure steps of a transport go to the browser with their reach
// and confirm key, never a member; the browser's confirmation reaches the
// runner with the action, and only a transport takes one.
func TestConfirmTransportStructure(t *testing.T) {
	three, zero := 3, 0
	a := Action{Action: ActionTransport, PlanID: strings.Repeat("ab", 32), Target: []byte(`{}`), WithDepartments: true,
		Roles: []RoleStep{{Kind: "role_update", Role: "imker", Add: []string{"core.members.read"}, Reach: &zero, Confirm: "role:imker"}},
		Structure: []StructureStep{
			{Kind: "group_create", Group: "fb", Name: "Fußball", GroupKind: "rule", Rule: []RuleLine{{Department: "fussball", Subtree: true}}},
			{Kind: "role_group_bind", Role: "imker", Group: "fb", Reach: &three, Confirm: "imker@fb", Sensitive: []string{"core.roles.write"}},
		}}
	base := `{"action":"transport","module":"","all":false,"plan_id":"` + a.PlanID + `"`
	for _, tc := range []struct {
		name   string
		body   string
		status int
		code   string
		want   map[string]int
	}{
		{"confirmed", base + `,"confirm_structure":true,"confirm_reach":{"imker@fb":3,"role:imker":0}}`, http.StatusAccepted, "", map[string]int{"imker@fb": 3, "role:imker": 0}},
		{"without confirmation", base + `}`, http.StatusAccepted, "", nil},
		{"confirm_reach not a number", base + `,"confirm_reach":{"imker@fb":"3"}}`, http.StatusBadRequest, "invalid_request", nil},
		{"confirm_structure not a bool", base + `,"confirm_structure":1}`, http.StatusBadRequest, "invalid_request", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ce := newConfirmEnv(t)
			c, err := ce.m.Request(context.Background(), ce.agent.TID, a)
			if err != nil {
				t.Fatal(err)
			}
			msg := string(readText(t, ce.ws))
			want := `"with_departments":true,"steps":[],"roles":[{"kind":"role_update","role":"imker","name":"","add":["core.members.read"],"remove":[],"reach":0,"confirm":"role:imker"}],` +
				`"structure":[{"kind":"group_create","department":"","fee_type":"","group":"fb","parent":"","group_kind":"rule","role":"","name":"Fußball","rule":[{"department":"fussball","subtree":true,"fee_type":""}],"sensitive":[]},` +
				`{"kind":"role_group_bind","department":"","fee_type":"","group":"fb","parent":"","group_kind":"","role":"imker","name":"","rule":null,"reach":3,"confirm":"imker@fb","sensitive":["core.roles.write"]}]}`
			if !strings.HasSuffix(msg, want) {
				t.Fatalf("message %s", msg)
			}
			status, out := ce.browser(t, http.MethodPost, c.ID, tc.body)
			if status != tc.status || errorOf(out) != tc.code {
				t.Fatalf("%d %s, want %d %s", status, out, tc.status, tc.code)
			}
			if tc.code != "" {
				if ce.runs.count() != 0 {
					t.Fatal("the action ran")
				}
				return
			}
			got := ce.runs.calls[0]
			if got.ConfirmStructure != (tc.want != nil) || !reflect.DeepEqual(got.ConfirmReach, tc.want) || got.PlanID != a.PlanID || !got.WithDepartments {
				t.Fatalf("run %+v", got)
			}
		})
	}
	// A confirmation of a module action takes none.
	ce := newConfirmEnv(t)
	c, err := ce.m.Request(context.Background(), ce.agent.TID, Action{Action: "stop", Module: "imkerei"})
	if err != nil {
		t.Fatal(err)
	}
	readText(t, ce.ws)
	if status, out := ce.browser(t, http.MethodPost, c.ID, `{"action":"stop","module":"imkerei","all":false,"confirm_structure":true}`); status != http.StatusBadRequest || errorOf(out) != "invalid_request" {
		t.Fatalf("%d %s", status, out)
	}
}
