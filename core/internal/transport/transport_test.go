package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/stand"
	"codeberg.org/oerm/vereinos/core/internal/terminal"
)

const jobID = "0123456789abcdef0123456789abcdef"

// fakeAuth lets the request through by its header X-Test: "admin" has
// core.transport.apply with a fresh session, "stale" without one,
// "member" not at all, "broken" fails, anything else is not signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	if right != access.TransportApply {
		return access.Principal{}, errors.New("unexpected right " + string(right))
	}
	switch who := r.Header.Get("X-Test"); who {
	case "admin", "stale":
		return access.Principal{ID: "acc-1", Fresh: who == "admin"}, nil
	case "member":
		return access.Principal{}, access.ErrForbidden
	case "broken":
		return access.Principal{}, errors.New("database locked")
	}
	return access.Principal{}, access.ErrUnauthenticated
}

type fakeSup struct {
	mu       sync.Mutex
	started  []modules.JobRequest
	startErr error
	jobs     []modules.Job
}

func (f *fakeSup) StartJob(_ context.Context, in modules.JobRequest) (modules.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.startErr != nil {
		return modules.Job{}, f.startErr
	}
	f.started = append(f.started, in)
	j := modules.Job{ID: jobID, Action: modules.ActionTransport, State: modules.JobRunning, StartedAt: time.Now()}
	for _, u := range in.Updates {
		j.Steps = append(j.Steps, modules.JobStep{Module: u.Module, To: u.Version, State: modules.StepPending})
	}
	f.jobs = []modules.Job{j}
	return j, nil
}

func (f *fakeSup) Jobs(context.Context) ([]modules.Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]modules.Job{}, f.jobs...), nil
}

// end lets the job end with state and code; steps get their states.
func (f *fakeSup) end(state, code string, steps ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	f.jobs[0].State, f.jobs[0].Code, f.jobs[0].FinishedAt = state, code, &now
	for i := range f.jobs[0].Steps {
		st, c, _ := strings.Cut(steps[i], ":")
		f.jobs[0].Steps[i].State, f.jobs[0].Steps[i].Code = st, c
	}
}

func (f *fakeSup) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.started)
}

type fakeAudit struct {
	mu      sync.Mutex
	entries []audit.Entry
}

func (a *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.entries = append(a.entries, e)
	return int64(len(a.entries)), nil
}

func (a *fakeAudit) all() []audit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]audit.Entry{}, a.entries...)
}

type fakeConfirmations struct {
	mu        sync.Mutex
	requested []terminal.Action
}

func (f *fakeConfirmations) Request(_ context.Context, tid string, a terminal.Action) (terminal.Confirmation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if tid != "t1" {
		return terminal.Confirmation{}, terminal.ErrNoTerminal
	}
	f.requested = append(f.requested, a)
	return terminal.Confirmation{ID: strings.Repeat("ab", 16), Action: a, ExpiresAt: time.Date(2026, 11, 10, 14, 32, 0, 0, time.UTC)}, nil
}

// env is a handler with production as current stand: core 2026.11.1,
// imkerei 2026.10.0 and kasse 2026.10.1.
type env struct {
	h     *Handler
	sup   *fakeSup
	audit *fakeAudit
	conf  *fakeConfirmations

	mu      sync.Mutex
	current stand.Stand
	curErr  error
}

func prod() stand.Stand {
	return stand.Stand{Core: stand.Core{Version: "2026.11.1", Schema: 37}, Config: map[string]string{"log_level": "info"},
		Modules: []stand.Module{{ID: "imkerei", Version: "2026.10.0", Digest: "sha256:" + strings.Repeat("1", 64)}, {ID: "kasse", Version: "2026.10.1"}},
		Roles:   []stand.Role{}}
}

// test is prod with both modules in 2026.11.0 and another log level.
func test() stand.Stand {
	s := prod()
	s.Config = map[string]string{"log_level": "debug"}
	s.Modules = []stand.Module{{ID: "imkerei", Version: "2026.11.0"}, {ID: "kasse", Version: "2026.11.0"}}
	return s
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{sup: &fakeSup{}, audit: &fakeAudit{}, conf: &fakeConfirmations{}, current: prod()}
	ctx, cancel := context.WithCancel(context.Background())
	h, err := NewHandler(Options{Supervisor: e.sup, Audit: e.audit, Confirmations: e.conf, Base: ctx, Poll: 5 * time.Millisecond,
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
		Current: func(context.Context) (stand.Stand, error) {
			e.mu.Lock()
			defer e.mu.Unlock()
			return e.current, e.curErr
		}}, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	e.h = h
	t.Cleanup(func() { cancel(); h.watchers.Wait() })
	return e
}

func (e *env) setCurrent(s stand.Stand) {
	e.mu.Lock()
	e.current = s
	e.mu.Unlock()
}

func (e *env) do(who, path, body string, terminalID ...string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("X-Test", who)
	if len(terminalID) > 0 {
		req = req.WithContext(auth.WithTerminal(req.Context(), terminalID[0]))
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	return rec
}

func errorOf(rec *httptest.ResponseRecorder) string {
	var e errorJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &e)
	return e.Error
}

func applyBody(s stand.Stand, id string) string {
	return `{"stand":` + string(stand.Encode(s)) + `,"plan_id":"` + id + `"}`
}

func planOf(t *testing.T, e *env, target stand.Stand) planJSON {
	t.Helper()
	rec := e.do("admin", PlanPath, string(stand.Encode(target)))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	var p planJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPlan(t *testing.T) {
	e := newEnv(t)
	p := planOf(t, e, test())
	want := []stepJSON{{Kind: "backup"}, {Kind: "module_update", Module: "imkerei", From: "2026.10.0", To: "2026.11.0"},
		{Kind: "module_update", Module: "kasse", From: "2026.10.1", To: "2026.11.0"}, {Kind: "verify"}}
	if !p.Applicable || p.Refusal != "" || !reflect.DeepEqual(p.Steps, want) || len(p.Blockers) != 0 ||
		!reflect.DeepEqual(p.Notes, []noteJSON{{Code: "config", Path: "config.log_level"}}) || !planIDPattern.MatchString(p.PlanID) {
		t.Fatalf("plan %+v", p)
	}
	// The same plan has the same ID; another plan another one.
	if again := planOf(t, e, test()); again.PlanID != p.PlanID {
		t.Fatal("plan ID not stable")
	}
	other := test()
	other.Modules[1].Version = "2026.11.1"
	if planOf(t, e, other).PlanID == p.PlanID {
		t.Fatal("other plan, same ID")
	}
	// The core plans against its own stand: a newer one changes the plan.
	e.setCurrent(test())
	if p := planOf(t, e, test()); p.Applicable || p.Refusal != RefusalNothing || len(p.Steps) != 0 {
		t.Fatalf("plan against the new stand %+v", p)
	}
	if e.sup.count() != 0 || len(e.audit.all()) != 0 {
		t.Fatal("plan changed something")
	}
}

func TestPlanRefused(t *testing.T) {
	e := newEnv(t)
	body := string(stand.Encode(test()))
	for _, tc := range []struct {
		name, who, body string
		status          int
		code            string
		setup           func()
	}{
		{"not signed in", "", body, http.StatusUnauthorized, "unauthenticated", nil},
		{"without right", "member", body, http.StatusForbidden, "forbidden", nil},
		{"authorization fails", "broken", body, http.StatusInternalServerError, "internal", nil},
		{"not a stand", "admin", `{"format":"other"}`, http.StatusBadRequest, "invalid_stand", nil},
		{"too large", "admin", body + strings.Repeat(" ", stand.MaxSize), http.StatusRequestEntityTooLarge, "too_large", nil},
		{"supervisor down", "admin", body, http.StatusServiceUnavailable, "supervisor_unavailable", func() { e.curErr = fmt.Errorf("%w: x", ErrSupervisor) }},
		{"stand fails", "admin", body, http.StatusInternalServerError, "internal", func() { e.curErr = errors.New("db") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.mu.Lock()
			e.curErr = nil
			if tc.setup != nil {
				tc.setup()
			}
			e.mu.Unlock()
			rec := e.do(tc.who, PlanPath, tc.body)
			if rec.Code != tc.status || errorOf(rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
}

func TestApplyRefused(t *testing.T) {
	coreUpdate := test()
	coreUpdate.Core.Version = "2026.11.2"
	install := test()
	install.Modules = append(install.Modules, stand.Module{ID: "chat", Version: "2026.11.0"})
	blocked := test()
	blocked.Modules[0].Version = "2026.9.0"
	nothing := prod()
	var many []stand.Module
	for i := range 33 {
		many = append(many, stand.Module{ID: fmt.Sprintf("m%02d", i), Version: "2026.11.0"})
	}
	tooMany, current := prod(), prod()
	tooMany.Modules = many
	current.Modules = nil
	for _, m := range many {
		current.Modules = append(current.Modules, stand.Module{ID: m.ID, Version: "2026.10.0"})
	}
	id := func(s stand.Stand) string { return Compute(s, prod()).ID }
	for _, tc := range []struct {
		name, who, body string
		current         *stand.Stand
		noSup           bool
		status          int
		code            string
	}{
		{"not signed in", "", applyBody(test(), id(test())), nil, false, http.StatusUnauthorized, "unauthenticated"},
		{"without right", "member", applyBody(test(), id(test())), nil, false, http.StatusForbidden, "forbidden"},
		{"browser without fresh session", "stale", applyBody(test(), id(test())), nil, false, http.StatusForbidden, "reauth_required"},
		{"without supervisor", "admin", applyBody(test(), id(test())), nil, true, http.StatusServiceUnavailable, "supervisor_off"},
		{"another plan", "admin", applyBody(test(), id(nothing)), nil, false, http.StatusConflict, "plan_changed"},
		{"own stand changed", "admin", applyBody(test(), id(test())), &coreUpdate, false, http.StatusConflict, "plan_changed"},
		{"core update", "admin", applyBody(coreUpdate, id(coreUpdate)), nil, false, http.StatusConflict, RefusalCoreUpdate},
		{"module install", "admin", applyBody(install, id(install)), nil, false, http.StatusConflict, RefusalInstall},
		{"blocked", "admin", applyBody(blocked, id(blocked)), nil, false, http.StatusConflict, RefusalBlocked},
		{"nothing to do", "admin", applyBody(nothing, id(nothing)), nil, false, http.StatusConflict, RefusalNothing},
		{"too many updates", "admin", applyBody(tooMany, Compute(tooMany, current).ID), &current, false, http.StatusConflict, "too_many_updates"},
		{"plan ID missing", "admin", `{"stand":` + string(stand.Encode(test())) + `}`, nil, false, http.StatusBadRequest, "invalid_request"},
		{"plan ID upper case", "admin", applyBody(test(), strings.ToUpper(id(test()))), nil, false, http.StatusBadRequest, "invalid_request"},
		{"unknown field", "admin", `{"stand":` + string(stand.Encode(test())) + `,"plan_id":"` + id(test()) + `","force":true}`, nil, false, http.StatusBadRequest, "invalid_request"},
		{"not a stand", "admin", `{"stand":{"format":"x"},"plan_id":"` + id(test()) + `"}`, nil, false, http.StatusBadRequest, "invalid_stand"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			if tc.current != nil {
				e.setCurrent(*tc.current)
			}
			if tc.noSup {
				e.h.opts.Supervisor = nil
			}
			rec := e.do(tc.who, ApplyPath, tc.body)
			if rec.Code != tc.status || errorOf(rec) != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if e.sup.count() != 0 || len(e.audit.all()) != 0 || len(e.conf.requested) != 0 {
				t.Fatalf("started %+v, audit %+v", e.sup.started, e.audit.all())
			}
		})
	}
}

// waitEntries waits until the audit log has n entries.
func waitEntries(t *testing.T, a *fakeAudit, n int) []audit.Entry {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		if e := a.all(); len(e) >= n {
			return e
		}
		if time.Now().After(deadline) {
			t.Fatalf("entries %+v, want %d", a.all(), n)
		}
		time.Sleep(time.Millisecond)
	}
}

// detailPattern is all a detail of these entries may hold: IDs, calendar
// versions, codes, states, numbers and the plan ID.
var detailPattern = regexp.MustCompile(`^[a-z0-9_.,:= →-]*$`)

func assertDetails(t *testing.T, e audit.Entry) {
	t.Helper()
	b, _ := json.Marshal(e.Details)
	if len(b) > detailsBudget || len(e.Details) > maxDetailKeys {
		t.Fatalf("details too large: %s", b)
	}
	for k, v := range e.Details {
		if !detailPattern.MatchString(v) || utf8.RuneCountInString(v) > audit.MaxDetailValue {
			t.Errorf("detail %s=%q", k, v)
		}
	}
}

func TestApplyWeb(t *testing.T) {
	for _, tc := range []struct {
		name     string
		state    string
		code     string
		steps    []string
		after    stand.Stand
		verified string
	}{
		{"succeeded", modules.JobSucceeded, "", []string{"succeeded", "succeeded"}, test(), "true"},
		{"succeeded, not verified", modules.JobSucceeded, "", []string{"succeeded", "succeeded"}, prod(), "false"},
		{"failed", modules.JobFailed, "start_timeout", []string{"failed:start_timeout", "skipped"}, prod(), "false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			p := planOf(t, e, test())
			rec := e.do("admin", ApplyPath, applyBody(test(), p.PlanID))
			if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"job":{"id":"`+jobID+`"`) || !strings.Contains(rec.Body.String(), `"steps":[`) {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			want := []modules.Update{{Module: "imkerei", Version: "2026.11.0"}, {Module: "kasse", Version: "2026.11.0"}}
			if e.sup.count() != 1 || e.sup.started[0].Action != modules.ActionTransport || !reflect.DeepEqual(e.sup.started[0].Updates, want) {
				t.Fatalf("started %+v", e.sup.started)
			}
			entries := waitEntries(t, e.audit, 1)
			a := entries[0]
			if a.Action != ActionApply || a.Actor != (audit.Actor{Type: audit.ActorUser, ID: "acc-1"}) || a.Target != (audit.Target{Type: "transport", ID: p.PlanID}) ||
				a.Details["plan_id"] != p.PlanID || a.Details["via"] != ViaWeb || a.Details["target_core"] != "2026.11.1" || a.Details["updates"] != "2" ||
				a.Details["steps"] != "imkerei 2026.10.0→2026.11.0,kasse 2026.10.1→2026.11.0" {
				t.Fatalf("apply entry %+v", a)
			}
			assertDetails(t, a)

			e.setCurrent(tc.after)
			e.sup.end(tc.state, tc.code, tc.steps...)
			entries = waitEntries(t, e.audit, 2)
			f := entries[1]
			wantSteps := "imkerei=" + tc.steps[0] + ",kasse=" + tc.steps[1]
			if f.Action != ActionFinished || f.Actor != a.Actor || f.Target != a.Target || f.Details["job"] != jobID || f.Details["result"] != tc.state ||
				f.Details["code"] != tc.code || f.Details["verified"] != tc.verified || f.Details["reported_by"] != audit.ActorSystem || f.Details["steps"] != wantSteps {
				t.Fatalf("finished entry %+v", f)
			}
			assertDetails(t, f)
		})
	}
}

func TestApplyBusy(t *testing.T) {
	e := newEnv(t)
	e.sup.startErr = modules.ErrBusy
	p := planOf(t, e, test())
	if rec := e.do("admin", ApplyPath, applyBody(test(), p.PlanID)); rec.Code != http.StatusConflict || errorOf(rec) != "busy" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.sup.startErr = modules.ErrUnreachable
	if rec := e.do("admin", ApplyPath, applyBody(test(), p.PlanID)); rec.Code != http.StatusServiceUnavailable || errorOf(rec) != "supervisor_unavailable" {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

// From the web terminal apply starts nothing but a confirmation; the
// confirmation plans once more.
func TestApplyTerminal(t *testing.T) {
	e := newEnv(t)
	p := planOf(t, e, test())
	// Never fresh, and needs none: the browser confirms.
	rec := e.do("stale", ApplyPath, applyBody(test(), p.PlanID), "t1")
	if rec.Code != http.StatusAccepted || !strings.Contains(rec.Body.String(), `"confirmation":{"id":"`+strings.Repeat("ab", 16)+`"`) ||
		!strings.Contains(rec.Body.String(), `"plan_id":"`+p.PlanID+`"`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if e.sup.count() != 0 || len(e.audit.all()) != 0 || len(e.conf.requested) != 1 {
		t.Fatalf("started %+v, audit %+v", e.sup.started, e.audit.all())
	}
	a := e.conf.requested[0]
	wantSteps := []terminal.Step{{Module: "imkerei", From: "2026.10.0", To: "2026.11.0"}, {Module: "kasse", From: "2026.10.1", To: "2026.11.0"}}
	if a.Action != terminal.ActionTransport || a.PlanID != p.PlanID || a.Module != "" || a.All || !reflect.DeepEqual(a.Steps, wantSteps) {
		t.Fatalf("action %+v", a)
	}
	if rec := e.do("stale", ApplyPath, applyBody(test(), p.PlanID), "t2"); rec.Code != http.StatusNotFound || errorOf(rec) != "not_found" {
		t.Fatalf("other terminal: %d %s", rec.Code, rec.Body)
	}

	// The own stand changes before the confirmation: nothing starts.
	changed := prod()
	changed.Modules[1].Version = "2026.10.2"
	e.setCurrent(changed)
	ctx := context.Background()
	if _, _, status, code := e.h.RunConfirmed(ctx, access.Principal{ID: "acc-1", Fresh: true}, "sess-t", a); status != http.StatusConflict || code != "plan_changed" {
		t.Fatalf("changed: %d %s", status, code)
	}
	if e.sup.count() != 0 || len(e.audit.all()) != 0 {
		t.Fatal("started after a change")
	}

	e.setCurrent(prod())
	id, job, status, code := e.h.RunConfirmed(ctx, access.Principal{ID: "acc-1", Fresh: true}, "sess-t", a)
	if id != jobID || job == nil || status != 0 || code != "" || e.sup.count() != 1 {
		t.Fatalf("confirmed: %s %v %d %s", id, job, status, code)
	}
	entry := waitEntries(t, e.audit, 1)[0]
	if entry.Details["via"] != ViaTerminal || entry.Details["terminal"] != "sess-t" {
		t.Fatalf("entry %+v", entry)
	}
	assertDetails(t, entry)
}

// Many long steps fit into the entry as far as they go; the rest is
// counted, and the entry stays within the limits of the audit log.
func TestSplitDetails(t *testing.T) {
	var items []string
	for i := range 32 {
		items = append(items, fmt.Sprintf("m%02d-%s 2026.10.0→2026.11.0", i, strings.Repeat("x", 28)))
	}
	details := map[string]string{"plan_id": strings.Repeat("a", 64), "via": "terminal", "terminal": strings.Repeat("b", 32), "target_core": "2026.11.1", "updates": "32"}
	split(details, "steps", items)
	assertDetails(t, audit.Entry{Details: details})
	if details["steps_omitted"] == "" || details["steps_2"] == "" {
		t.Fatalf("details %v", details)
	}
	listed := 0
	for k, v := range details {
		if strings.HasPrefix(k, "steps") && k != "steps_omitted" {
			listed += len(strings.Split(v, ","))
		}
	}
	if fmt.Sprint(32-listed) != details["steps_omitted"] {
		t.Fatalf("listed %d, omitted %s", listed, details["steps_omitted"])
	}
	// Few steps: all of them, no count.
	small := map[string]string{}
	split(small, "steps", items[:2])
	if _, ok := small["steps_omitted"]; ok || strings.Count(small["steps"], ",") != 1 {
		t.Fatalf("details %v", small)
	}
}
