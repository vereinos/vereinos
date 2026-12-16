package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

func TestClientReadsRollback(t *testing.T) {
	since := time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC)
	completed := map[string]any{"kind": "completed", "version": "2026.9.0", "with_data": true, "since": "2026-10-23T10:00:00Z", "until": "2026-10-30T10:00:00Z"}
	with := func(k string, v any) map[string]any {
		m := map[string]any{}
		for key, val := range completed {
			m[key] = val
		}
		m[k] = v
		return m
	}
	cases := []struct {
		name  string
		value any
		want  *Rollback
	}{
		{"missing", nil, nil},
		{"null", json.RawMessage("null"), nil},
		{"completed", completed, &Rollback{Kind: RollbackCompleted, Version: "2026.9.0", WithData: true, Since: since, Until: since.Add(7 * 24 * time.Hour)}},
		{"interrupted", map[string]any{"kind": "interrupted", "version": "2026.9.0", "with_data": false, "since": "2026-10-23T10:00:00Z", "until": ""},
			&Rollback{Kind: RollbackInterrupted, Version: "2026.9.0", Since: since}},
		{"unknown kind", with("kind", "anything"), nil},
		{"no calendar version", with("version", "latest"), nil},
		{"the installed version", with("version", "2026.10.0"), nil},
		{"since no time", with("since", "yesterday"), nil},
		{"until before since", with("until", "2026-10-22T10:00:00Z"), nil},
		{"completed without until", with("until", ""), nil},
		{"interrupted with until", with("kind", "interrupted"), nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			changes := map[string]any{"rollback": tc.value}
			if tc.value == nil {
				changes = nil
			}
			path := fakeSupervisor(t, answer(`{"modules":[`+entry(changes)+`]}`))
			got, err := NewClient(path, nil).Modules(context.Background())
			if err != nil || len(got) != 1 {
				t.Fatalf("the module must stay: %+v, %v", got, err)
			}
			r := got[0].Rollback
			if (r == nil) != (tc.want == nil) || r != nil && (r.Kind != tc.want.Kind || r.Version != tc.want.Version || r.WithData != tc.want.WithData ||
				!r.Since.Equal(tc.want.Since) || !r.Until.Equal(tc.want.Until)) {
				t.Fatalf("rollback %+v, want %+v", r, tc.want)
			}
		})
	}
}

func TestClientPreviousManifest(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		want   error
	}{
		{"ok", http.StatusOK, `{"manifest":` + testManifest + `}`, nil},
		{"no rollback", http.StatusNotFound, `{"error":"no_rollback"}`, ErrNoRollback},
		{"other 404", http.StatusNotFound, `{"error":"not_found"}`, ErrStatus},
		{"invalid manifest", http.StatusOK, `{"manifest":{"id":"imkerei"}}`, ErrInvalid},
		{"other module", http.StatusOK, `{"manifest":` + strings.Replace(testManifest, `"id":"imkerei"`, `"id":"kasse"`, 1) + `}`, ErrInvalid},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := fakeSupervisor(t, func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.Path != "/v1/modules/imkerei/previous" {
					http.Error(w, "unexpected request", http.StatusTeapot)
					return
				}
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			m, raw, err := NewClient(path, nil).PreviousManifest(context.Background(), "imkerei")
			if !errors.Is(err, tc.want) {
				t.Fatalf("err %v, want %v", err, tc.want)
			}
			if tc.want == nil && (m.Version != "2026.10.0" || string(raw) != testManifest) {
				t.Fatalf("manifest %+v, raw %s", m, raw)
			}
		})
	}
}

func TestClientStartsRollback(t *testing.T) {
	for _, tc := range []struct {
		status int
		answer string
		want   error
	}{
		{http.StatusAccepted, `{"job":{"id":"` + strings.Repeat("a", 32) + `","action":"rollback","module":"imkerei","state":"running","code":"","started_at":"2026-10-26T09:00:00Z","finished_at":null}}`, nil},
		{http.StatusConflict, `{"error":"no_rollback"}`, ErrNoRollback},
		{http.StatusConflict, `{"error":"rollback_differs"}`, ErrRollbackDiffers},
		{http.StatusConflict, `{"error":"busy"}`, ErrBusy},
	} {
		var got map[string]any
		path := fakeSupervisor(t, func(w http.ResponseWriter, r *http.Request) {
			_ = json.NewDecoder(r.Body).Decode(&got)
			w.WriteHeader(tc.status)
			_, _ = io.WriteString(w, tc.answer)
		})
		_, err := NewClient(path, nil).StartJob(context.Background(), JobRequest{Action: ActionRollback, Module: "imkerei", Version: "2026.10.0",
			Rollback: &Rollback{Kind: RollbackCompleted}, fromVersion: "2026.11.0"})
		if !errors.Is(err, tc.want) {
			t.Fatalf("%d: err %v, want %v", tc.status, err, tc.want)
		}
		if fmt.Sprint(got) != fmt.Sprint(map[string]any{"action": "rollback", "module": "imkerei", "version": "2026.10.0"}) {
			t.Fatalf("request %v", got)
		}
	}
}

const rollbackPath = Prefix + "/imkerei/rollback"

// replays records the calls of QueueReplays and RunReplays.
type replays struct {
	mu     sync.Mutex
	queued []string
	runs   int
	err    error
}

func (r *replays) queue(_ context.Context, _ *sql.Tx, by audit.Actor, module string, since time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.err != nil {
		return r.err
	}
	r.queued = append(r.queued, by.ID+" "+module+" "+since.UTC().Format(time.RFC3339))
	return nil
}

func (r *replays) run(context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.runs++
	return nil
}

func (r *replays) calls() ([]string, int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.queued), r.runs
}

var rollbackSince = time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC)

// newRollbackEnv is imkerei at 2026.11.0 with the way back to 2026.10.0
// (testManifest), with data if withData.
func newRollbackEnv(t *testing.T, withData bool) (*updateEnv, *replays) {
	t.Helper()
	e := newUpdateEnv(t)
	e.sup.mods = []Status{{ID: "imkerei", Version: "2026.11.0", State: StateRunning, Rollback: &Rollback{Kind: RollbackCompleted, Version: "2026.10.0",
		WithData: withData, Since: rollbackSince, Until: rollbackSince.Add(7 * 24 * time.Hour)}}}
	e.sup.previous = map[string]string{"imkerei": testManifest}
	rp := &replays{}
	e.h = newTestHandler(t, Options{Supervisor: e.sup, Provisioner: e.prov, Audit: e.aud, Store: e.st, Now: e.clock.now,
		QueueReplays: rp.queue, RunReplays: rp.run})
	return e, rp
}

func actionsOf(entries []audit.Entry) []string {
	var out []string
	for _, en := range entries {
		out = append(out, en.Action)
	}
	return out
}

// Acceptance 6 and 9: who may ask, and what the core refuses itself.
func TestRollbackRefused(t *testing.T) {
	cases := []struct {
		name, who, body string
		setup           func(e *updateEnv)
		status          int
		code            string
		requested       bool
	}{
		{"not signed in", "", `{"version":"2026.10.0"}`, nil, http.StatusUnauthorized, "unauthenticated", false},
		{"without core.modules.manage", "viewer", `{"version":"2026.10.0"}`, nil, http.StatusForbidden, "forbidden", false},
		{"without fresh confirmation", "stale", `{"version":"2026.10.0"}`, nil, http.StatusForbidden, "reauth_required", false},
		{"unknown field", "admin", `{"version":"2026.10.0","digest":"sha256:00"}`, nil, http.StatusBadRequest, "invalid_request", false},
		{"no version", "admin", `{}`, nil, http.StatusBadRequest, "invalid_request", false},
		{"no calendar version", "admin", `{"version":"latest"}`, nil, http.StatusBadRequest, "invalid_request", false},
		{"other version", "admin", `{"version":"2026.9.0"}`, nil, http.StatusConflict, "rollback_differs", false},
		{"no way back", "admin", `{"version":"2026.10.0"}`, func(e *updateEnv) { e.sup.mods[0].Rollback = nil }, http.StatusConflict, "no_rollback", false},
		{"not installed", "admin", `{"version":"2026.10.0"}`, func(e *updateEnv) { e.sup.mods = nil }, http.StatusConflict, "not_installed", false},
		{"previous manifest of another version", "admin", `{"version":"2026.10.0"}`, func(e *updateEnv) {
			e.sup.previous["imkerei"] = strings.Replace(testManifest, `"version":"2026.10.0"`, `"version":"2026.9.0"`, 1)
		}, http.StatusServiceUnavailable, "supervisor_unavailable", true},
		{"invalid previous manifest", "admin", `{"version":"2026.10.0"}`, func(e *updateEnv) { e.sup.previous["imkerei"] = `{"id":"imkerei"}` },
			http.StatusServiceUnavailable, "supervisor_unavailable", true},
		{"previous gone meanwhile", "admin", `{"version":"2026.10.0"}`, func(e *updateEnv) { e.sup.previous = nil }, http.StatusConflict, "no_rollback", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, rp := newRollbackEnv(t, true)
			if tc.setup != nil {
				tc.setup(e)
			}
			rec := do(t, e.h, tc.who, http.MethodPost, rollbackPath, tc.body)
			if rec.Code != tc.status || errorCode(t, rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			want := []string(nil)
			if tc.requested {
				want = []string{ActionRollbackRequested}
			}
			if len(e.sup.started) != 0 || len(e.rows(t)) != 0 || !slices.Equal(actionsOf(e.aud.all()), want) {
				t.Fatalf("jobs %+v, rows %+v, audit %v", e.sup.started, e.rows(t), actionsOf(e.aud.all()))
			}
			if q, _ := rp.calls(); len(q) != 0 {
				t.Fatalf("replays %v", q)
			}
		})
	}
}

// Acceptance 9 and 10: the rollback is recorded before the supervisor
// runs it; once it succeeded the old manifest is applied and the
// erasures since the update began are queued and done, once.
func TestRollbackSucceeds(t *testing.T) {
	for _, withData := range []bool{true, false} {
		t.Run(fmt.Sprint("with data ", withData), func(t *testing.T) {
			e, rp := newRollbackEnv(t, withData)
			// An older pending update of the module is replaced.
			if err := e.h.insertUpdate(context.Background(), pendingUpdate{module: "imkerei", version: "2026.11.0", fromVersion: "2026.10.0",
				sha: ManifestSHA256([]byte(updatedManifest)), manifest: []byte(updatedManifest), accountID: "a", createdAt: e.clock.now()}); err != nil {
				t.Fatal(err)
			}
			rec := do(t, e.h, "admin", http.MethodPost, rollbackPath, `{"version":"2026.10.0"}`)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			entries := e.aud.all()
			if got := actionsOf(entries); !slices.Equal(got, []string{ActionRollbackRequested, ActionJobStarted}) {
				t.Fatalf("audit %v", got)
			}
			d := entries[0].Details
			if d["via"] != ViaWeb || d["version"] != "2026.10.0" || d["kind"] != RollbackCompleted || d["with_data"] != fmt.Sprint(withData) ||
				entries[0].Target != (audit.Target{Type: "module", ID: "imkerei"}) {
				t.Fatalf("request entry %+v", entries[0])
			}
			if len(e.sup.started) != 1 || e.sup.started[0].Action != ActionRollback || e.sup.started[0].Version != "2026.10.0" {
				t.Fatalf("jobs %+v", e.sup.started)
			}
			rows := e.rows(t)
			if len(rows) != 1 || rows[0].version != "2026.10.0" || rows[0].fromVersion != "2026.11.0" || rows[0].changes != "" ||
				string(rows[0].manifest) != testManifest || rows[0].sha != ManifestSHA256([]byte(testManifest)) ||
				(rows[0].eraseSince != nil) != withData || withData && !rows[0].eraseSince.Equal(rollbackSince) {
				t.Fatalf("rows %+v", rows)
			}
			e.sup.finish(e.sup.jobs[0].ID, JobSucceeded, "")
			do(t, e.h, "admin", http.MethodGet, JobsPath, "")
			do(t, e.h, "admin", http.MethodGet, JobsPath, "")
			// The older row was settled first: the module ran its version.
			if got := e.updates(); !slices.Equal(got, []string{"imkerei 2026.11.0", "imkerei 2026.10.0"}) || len(e.rows(t)) != 0 {
				t.Fatalf("updates %v, rows %+v", got, e.rows(t))
			}
			e.h.replays.Wait()
			queued, runs := rp.calls()
			want := []string{"a imkerei 2026-11-10T08:00:00Z"}
			if !withData {
				want = nil
			}
			if !slices.Equal(queued, want) || runs != len(want) {
				t.Fatalf("replays %v, runs %d", queued, runs)
			}
			if got := actionsOf(e.aud.all()); got[len(got)-1] != ActionJobFinished {
				t.Fatalf("audit %v", got)
			}
		})
	}
}

// An update row whose job the supervisor knows (it runs, or its end is
// not settled) is never replaced by a rollback: 409 busy, the row stays.
// A row of a job the supervisor no longer knows is replaced.
func TestRollbackPendingUpdate(t *testing.T) {
	const job = "0000000000000000000000000000beef"
	cases := []struct {
		name    string
		jobs    []Job
		jobsErr error
		status  int
	}{
		{"update runs", []Job{{ID: job, Action: ActionUpdate, Module: "imkerei", State: JobRunning}}, nil, http.StatusConflict},
		{"update succeeded, manifest not taken over", []Job{{ID: job, Action: ActionUpdate, Module: "imkerei", State: JobSucceeded}}, nil, http.StatusConflict},
		{"jobs unavailable", nil, ErrStatus, http.StatusConflict},
		{"job unknown", nil, nil, http.StatusAccepted},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, _ := newRollbackEnv(t, true)
			ctx := context.Background()
			// An update to 2026.12.0 the module does not run (yet).
			raw := strings.Replace(updatedManifest, `"version":"2026.11.0"`, `"version":"2026.12.0"`, 1)
			if err := e.h.insertUpdate(ctx, pendingUpdate{module: "imkerei", version: "2026.12.0", fromVersion: "2026.11.0",
				sha: ManifestSHA256([]byte(raw)), manifest: []byte(raw), accountID: "a", createdAt: e.clock.now()}); err != nil {
				t.Fatal(err)
			}
			if err := e.h.setUpdateJob(ctx, "imkerei", job); err != nil {
				t.Fatal(err)
			}
			e.prov.updateErr = errors.New("provisioner down")
			e.sup.jobs, e.sup.jobsErr = tc.jobs, tc.jobsErr
			rec := do(t, e.h, "admin", http.MethodPost, rollbackPath, `{"version":"2026.10.0"}`)
			if rec.Code != tc.status {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			rows := e.rows(t)
			if tc.status == http.StatusConflict {
				if errorCode(t, rec) != "busy" || len(e.sup.started) != 0 || len(rows) != 1 || rows[0].version != "2026.12.0" || rows[0].jobID != job {
					t.Fatalf("jobs %+v, rows %+v", e.sup.started, rows)
				}
				return
			}
			if len(e.sup.started) != 1 || len(rows) != 1 || rows[0].version != "2026.10.0" {
				t.Fatalf("jobs %+v, rows %+v", e.sup.started, rows)
			}
		})
	}
}

// Acceptance 10: a failed rollback applies nothing and queues no erasure.
func TestRollbackFails(t *testing.T) {
	e, rp := newRollbackEnv(t, true)
	if rec := do(t, e.h, "admin", http.MethodPost, rollbackPath, `{"version":"2026.10.0"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.sup.finish(e.sup.jobs[0].ID, JobFailed, "no_rollback")
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if q, runs := rp.calls(); len(q) != 0 || runs != 0 || len(e.updates()) != 0 || len(e.rows(t)) != 0 {
		t.Fatalf("replays %v %d, updates %v, rows %+v", q, runs, e.updates(), e.rows(t))
	}
}

// A failed queueing keeps the row and the manifest for the next settling.
func TestRollbackReplayRetries(t *testing.T) {
	e, rp := newRollbackEnv(t, true)
	if rec := do(t, e.h, "admin", http.MethodPost, rollbackPath, `{"version":"2026.10.0"}`); rec.Code != http.StatusAccepted {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	e.sup.finish(e.sup.jobs[0].ID, JobSucceeded, "")
	rp.mu.Lock()
	rp.err = errors.New("database locked")
	rp.mu.Unlock()
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if len(e.updates()) != 0 || len(e.rows(t)) != 1 || e.rows(t)[0].eraseSince == nil {
		t.Fatalf("updates %v, rows %+v", e.updates(), e.rows(t))
	}
	rp.mu.Lock()
	rp.err = nil
	rp.mu.Unlock()
	do(t, e.h, "admin", http.MethodGet, JobsPath, "")
	if q, _ := rp.calls(); len(q) != 1 || len(e.updates()) != 1 || len(e.rows(t)) != 0 {
		t.Fatalf("replays %v, updates %v, rows %+v", q, e.updates(), e.rows(t))
	}
}

// GET Prefix passes the way back through.
func TestListRollback(t *testing.T) {
	e, _ := newRollbackEnv(t, true)
	rec := do(t, e.h, "viewer", http.MethodGet, Prefix, "")
	var res struct {
		Modules []struct {
			ID       string
			Rollback *rollbackJSON
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	for _, m := range res.Modules {
		if m.ID != "imkerei" {
			if m.Rollback != nil {
				t.Fatalf("%s has a way back", m.ID)
			}
			continue
		}
		want := rollbackJSON{Kind: RollbackCompleted, Version: "2026.10.0", WithData: true, Since: "2026-11-10T08:00:00Z", Until: "2026-11-17T08:00:00Z"}
		if m.Rollback == nil || *m.Rollback != want {
			t.Fatalf("rollback %+v", m.Rollback)
		}
	}
}
