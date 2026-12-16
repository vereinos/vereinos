package modules

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// fakeConfirmations stands for terminal.Manager: one terminal "t1" with
// at most one open confirmation.
type fakeConfirmations struct {
	mu        sync.Mutex
	requested []terminal.Action
	tids      []string
	// err, if set, is the answer to every request.
	err error
}

func (f *fakeConfirmations) Request(_ context.Context, tid string, a terminal.Action) (terminal.Confirmation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if tid != "t1" {
		return terminal.Confirmation{}, terminal.ErrNoTerminal
	}
	if f.err != nil {
		return terminal.Confirmation{}, f.err
	}
	if len(f.requested) > 0 {
		return terminal.Confirmation{}, terminal.ErrConfirmationPending
	}
	f.requested = append(f.requested, a)
	f.tids = append(f.tids, tid)
	return terminal.Confirmation{ID: strings.Repeat("ab", 16), Action: a, ExpiresAt: time.Date(2026, 11, 10, 14, 32, 0, 0, time.UTC)}, nil
}

// orderAudit records how many jobs the supervisor had started when each
// entry was written.
type orderAudit struct {
	fakeAudit
	sup     *fakeSup
	started []int
}

func (a *orderAudit) Append(ctx context.Context, e audit.Entry) (int64, error) {
	a.sup.mu.Lock()
	n := len(a.sup.started)
	a.sup.mu.Unlock()
	a.mu.Lock()
	a.started = append(a.started, n)
	a.mu.Unlock()
	return a.fakeAudit.Append(ctx, e)
}

// doVia sends a request as the shell of terminal tid on core.sock.
func doVia(h http.Handler, tid, who, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req = req.WithContext(auth.WithTerminal(req.Context(), tid))
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

var actionRequests = []struct {
	name, path, body string
	want             JobRequest
	target           audit.Target
	requested        string
}{
	{"start", Prefix + "/imkerei/start", "", JobRequest{Action: ActionStart, Module: "imkerei"}, audit.Target{Type: "module", ID: "imkerei"}, ActionStartRequested},
	{"stop", Prefix + "/imkerei/stop", "", JobRequest{Action: ActionStop, Module: "imkerei"}, audit.Target{Type: "module", ID: "imkerei"}, ActionStopRequested},
	{"backup", BackupsPath, `{"module":"imkerei"}`, JobRequest{Action: ActionBackup, Module: "imkerei"}, audit.Target{Type: "module", ID: "imkerei"}, ActionBackupRequested},
	{"backup all", BackupsPath, `{"all":true}`, JobRequest{Action: ActionBackup, All: true}, audit.Target{Type: "modules", ID: "all"}, ActionBackupRequested},
}

// From a browser the actions run like install and remove: with a fresh
// confirmation at once, the request recorded before the supervisor is
// asked.
func TestActionsFromTheBrowser(t *testing.T) {
	for _, tc := range actionRequests {
		t.Run(tc.name, func(t *testing.T) {
			sup := &fakeSup{mods: []Status{{ID: "imkerei"}}}
			a := &orderAudit{sup: sup}
			conf := &fakeConfirmations{}
			h := newTestHandler(t, Options{Supervisor: sup, Audit: a, Confirmations: conf})

			if rec := do(t, h, "viewer", http.MethodPost, tc.path, tc.body); rec.Code != http.StatusForbidden || errorCode(t, rec) != "forbidden" {
				t.Fatalf("without core.modules.manage: %d %s", rec.Code, rec.Body)
			}
			if rec := do(t, h, "stale", http.MethodPost, tc.path, tc.body); rec.Code != http.StatusForbidden || errorCode(t, rec) != "reauth_required" {
				t.Fatalf("not fresh: %d %s", rec.Code, rec.Body)
			}
			rec := do(t, h, "admin", http.MethodPost, tc.path, tc.body)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("fresh: %d %s", rec.Code, rec.Body)
			}
			var res struct{ Job jobJSON }
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Job.Action != tc.want.Action || res.Job.Module != tc.want.Module || res.Job.All != tc.want.All {
				t.Fatalf("job: %s", rec.Body)
			}
			if len(sup.started) != 1 || sup.started[0].Action != tc.want.Action || sup.started[0].Module != tc.want.Module || sup.started[0].All != tc.want.All {
				t.Fatalf("started: %+v", sup.started)
			}
			e := a.all()
			if len(e) != 2 || e[0].Action != tc.requested || e[0].Target != tc.target || e[0].Details["via"] != ViaWeb ||
				e[0].Details["terminal"] != "" || a.started[0] != 0 || e[1].Action != ActionJobStarted || e[1].Target != tc.target {
				t.Fatalf("audit %+v, jobs started at each entry %v", e, a.started)
			}
			if tc.want.Action == ActionBackup && e[0].Details["all"] != map[bool]string{true: "true", false: "false"}[tc.want.All] {
				t.Fatalf("details %v", e[0].Details)
			}
			if len(conf.requested) != 0 {
				t.Fatalf("a browser asked for a confirmation: %+v", conf.requested)
			}

			// Without the request entry nothing runs.
			a.err = errors.New("disk full")
			if rec := do(t, h, "admin", http.MethodPost, tc.path, tc.body); rec.Code != http.StatusInternalServerError {
				t.Fatalf("audit failed: %d %s", rec.Code, rec.Body)
			}
			if len(sup.started) != 1 {
				t.Fatalf("a job started without its entry: %+v", sup.started)
			}
		})
	}
}

// From the shell (core.sock) an action only opens a confirmation, even
// with the session that opened the terminal fresh.
func TestActionsFromTheTerminal(t *testing.T) {
	for _, tc := range actionRequests {
		t.Run(tc.name, func(t *testing.T) {
			sup := &fakeSup{mods: []Status{{ID: "imkerei"}}}
			a := &fakeAudit{}
			conf := &fakeConfirmations{}
			h := newTestHandler(t, Options{Supervisor: sup, Audit: a, Confirmations: conf})

			if rec := doVia(h, "t1", "viewer", http.MethodPost, tc.path, tc.body); rec.Code != http.StatusForbidden {
				t.Fatalf("without core.modules.manage: %d %s", rec.Code, rec.Body)
			}
			for _, who := range []string{"admin", "stale"} {
				conf.requested = nil
				rec := doVia(h, "t1", who, http.MethodPost, tc.path, tc.body)
				if rec.Code != http.StatusAccepted {
					t.Fatalf("%s: %d %s", who, rec.Code, rec.Body)
				}
				var res struct {
					Confirmation map[string]any
				}
				if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
					t.Fatal(err)
				}
				c := res.Confirmation
				if c["id"] != strings.Repeat("ab", 16) || c["action"] != tc.want.Action || c["module"] != tc.want.Module ||
					c["all"] != tc.want.All || c["expires_at"] != "2026-11-10T14:32:00Z" || len(c) != 5 {
					t.Fatalf("confirmation: %s", rec.Body)
				}
				if len(conf.requested) != 1 || !reflect.DeepEqual(conf.requested[0], terminal.Action{Action: tc.want.Action, Module: tc.want.Module, All: tc.want.All}) || conf.tids[len(conf.tids)-1] != "t1" {
					t.Fatalf("requested %+v", conf.requested)
				}
			}
			if rec := doVia(h, "t1", "admin", http.MethodPost, tc.path, tc.body); rec.Code != http.StatusConflict || errorCode(t, rec) != "confirmation_pending" {
				t.Fatalf("second: %d %s", rec.Code, rec.Body)
			}
			if len(sup.started) != 0 || len(a.all()) != 0 {
				t.Fatalf("started %+v, audit %+v", sup.started, a.all())
			}
		})
	}
}

func TestActionsFromTheTerminalRefused(t *testing.T) {
	sup := &fakeSup{mods: []Status{{ID: "imkerei"}}}
	conf := &fakeConfirmations{}
	h := newTestHandler(t, Options{Supervisor: sup, Confirmations: conf})
	for _, tc := range []struct {
		name, tid, path, body string
		status                int
		code                  string
	}{
		{"module not installed", "t1", Prefix + "/kasse/stop", "", http.StatusNotFound, "not_installed"},
		{"backup of a module not installed", "t1", BackupsPath, `{"module":"kasse"}`, http.StatusNotFound, "not_installed"},
		{"another terminal", "t2", Prefix + "/imkerei/stop", "", http.StatusNotFound, "not_found"},
		{"invalid module", "t1", Prefix + "/core/start", "", http.StatusBadRequest, "invalid_module"},
		{"body for stop", "t1", Prefix + "/imkerei/stop", `{"x":1}`, http.StatusBadRequest, "invalid_request"},
		{"backup of a module and all", "t1", BackupsPath, `{"module":"imkerei","all":true}`, http.StatusBadRequest, "invalid_request"},
		{"backup of nothing", "t1", BackupsPath, `{}`, http.StatusBadRequest, "invalid_request"},
		{"backup, all false", "t1", BackupsPath, `{"all":false}`, http.StatusBadRequest, "invalid_request"},
		{"backup with options", "t1", BackupsPath, `{"module":"imkerei","keep_days":3}`, http.StatusBadRequest, "invalid_request"},
		{"backup, invalid module", "t1", BackupsPath, `{"module":"../x"}`, http.StatusBadRequest, "invalid_module"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := doVia(h, tc.tid, "admin", http.MethodPost, tc.path, tc.body)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
		})
	}
	conf.err = terminal.ErrTooSoon
	if rec := doVia(h, "t1", "admin", http.MethodPost, Prefix+"/imkerei/stop", ""); rec.Code != http.StatusTooManyRequests || errorCode(t, rec) != "too_many_requests" {
		t.Fatalf("too soon: %d %s", rec.Code, rec.Body)
	}
	conf.err = nil
	sup.err = ErrUnreachable
	if rec := doVia(h, "t1", "admin", http.MethodPost, Prefix+"/imkerei/stop", ""); rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("supervisor unreachable: %d %s", rec.Code, rec.Body)
	}
	if len(conf.requested) != 0 || len(sup.started) != 0 {
		t.Fatalf("requested %+v, started %+v", conf.requested, sup.started)
	}

	off := newTestHandler(t, Options{Confirmations: conf})
	if rec := doVia(off, "t1", "admin", http.MethodPost, Prefix+"/imkerei/stop", ""); rec.Code != http.StatusServiceUnavailable || errorCode(t, rec) != "supervisor_off" {
		t.Fatalf("supervisor off: %d %s", rec.Code, rec.Body)
	}
}

// What the browser confirmed runs as the confirming account, recorded
// with via terminal and the session of the terminal, never the command
// line.
func TestRunConfirmed(t *testing.T) {
	sup := &fakeSup{}
	a := &fakeAudit{}
	h := newTestHandler(t, Options{Supervisor: sup, Audit: a})
	id, job, status, code := h.RunConfirmed(context.Background(), principal("a"), "0123456789abcdef", terminal.Action{Action: ActionBackup, All: true})
	if code != "" || status != 0 || id == "" {
		t.Fatalf("%d %s", status, code)
	}
	if j, ok := job.(jobJSON); !ok || j.ID != id || j.Action != ActionBackup || !j.All {
		t.Fatalf("job %+v", job)
	}
	e := a.all()
	want := map[string]string{"via": ViaTerminal, "terminal": "0123456789abcdef", "all": "true"}
	if len(e) != 2 || e[0].Action != ActionBackupRequested || e[0].Target != (audit.Target{Type: "modules", ID: "all"}) ||
		e[0].Actor != (audit.Actor{Type: audit.ActorUser, ID: "a"}) || len(e[0].Details) != len(want) {
		t.Fatalf("audit %+v", e)
	}
	for k, v := range want {
		if e[0].Details[k] != v {
			t.Fatalf("details %v", e[0].Details)
		}
	}

	sup.startErr = ErrBusy
	if _, _, status, code := h.RunConfirmed(context.Background(), principal("a"), "0123456789abcdef", terminal.Action{Action: ActionStop, Module: "imkerei"}); status != http.StatusConflict || code != "busy" {
		t.Fatalf("busy: %d %s", status, code)
	}
	sup.startErr = ErrUnreachable
	if _, _, status, code := h.RunConfirmed(context.Background(), principal("a"), "0123456789abcdef", terminal.Action{Action: ActionStop, Module: "imkerei"}); status != http.StatusServiceUnavailable || code != "supervisor_unavailable" {
		t.Fatalf("unreachable: %d %s", status, code)
	}
}

// The end of a backup of every module is recorded for modules/all.
func TestBackupAllEnd(t *testing.T) {
	sup := &fakeSup{}
	a := &fakeAudit{}
	h := newTestHandler(t, Options{Supervisor: sup, Audit: a})
	rec := do(t, h, "admin", http.MethodPost, BackupsPath, `{"all":true}`)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	sup.finish(sup.jobs[0].ID, JobSucceeded, "")
	if rec := do(t, h, "admin", http.MethodGet, JobsPath, ""); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"all":true`) {
		t.Fatalf("jobs: %d %s", rec.Code, rec.Body)
	}
	e := a.all()
	if len(e) != 3 || e[2].Action != ActionJobFinished || e[2].Target != (audit.Target{Type: "modules", ID: "all"}) || e[2].Details["all"] != "true" {
		t.Fatalf("audit %+v", e)
	}
}

func principal(id string) access.Principal { return access.Principal{ID: id, Fresh: true} }
