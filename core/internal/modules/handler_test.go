package modules

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

// fakeAuth lets the request through by its header X-Test: "admin" has
// core.system.read and core.modules.manage with a fresh session, "stale"
// both without a fresh session, "viewer" only core.system.read, "manager"
// only core.modules.manage, "transporter" only core.transport.apply,
// "member" none, anything else is not signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	if right != access.SystemRead && right != access.ModulesManage && right != access.TransportApply {
		return access.Principal{}, errors.New("unexpected right " + string(right))
	}
	switch who := r.Header.Get("X-Test"); who {
	case "admin", "stale":
		return access.Principal{ID: "a", Fresh: who == "admin"}, nil
	case "viewer":
		if right == access.SystemRead {
			return access.Principal{ID: "v", Fresh: true}, nil
		}
		return access.Principal{}, access.ErrForbidden
	case "transporter":
		if right == access.TransportApply {
			return access.Principal{ID: "t", Fresh: true}, nil
		}
		return access.Principal{}, access.ErrForbidden
	case "manager":
		if right == access.ModulesManage {
			return access.Principal{ID: "m", Fresh: true}, nil
		}
		return access.Principal{}, access.ErrForbidden
	case "member":
		return access.Principal{}, access.ErrForbidden
	case "broken":
		return access.Principal{}, errors.New("database locked")
	}
	return access.Principal{}, access.ErrUnauthenticated
}

type fakeSup struct {
	mu    sync.Mutex
	mods  []Status
	err   error
	calls int
	// whileSlow runs while ModulesSlow waits for its answer.
	whileSlow func()

	catalog    []CatalogModule
	catalogErr error
	// tooNew are the entries CatalogWithTooNew names as too new.
	tooNew   []TooNewModule
	jobs     []Job
	jobsErr  error
	startErr error
	// started records the job requests.
	started []JobRequest
	// manifests (raw JSON by ID) answer CatalogManifest; nil means
	// imkerei with testManifest. manifestErr fails it.
	manifests   map[string]string
	manifestErr error
	backups     []Backup
	backupsErr  error
	// previous (raw JSON by ID) answers PreviousManifest; without an
	// entry it answers ErrNoRollback. previousErr fails it.
	previous    map[string]string
	previousErr error
}

func (f *fakeSup) PreviousManifest(_ context.Context, id string) (*manifest.Manifest, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.previousErr != nil {
		return nil, nil, f.previousErr
	}
	raw, ok := f.previous[id]
	if !ok {
		return nil, nil, ErrNoRollback
	}
	m, err := manifest.Parse([]byte(raw))
	if err != nil {
		return nil, nil, ErrInvalid
	}
	return m, []byte(raw), nil
}

func (f *fakeSup) Backups(context.Context) ([]Backup, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.backups, f.backupsErr
}

func (f *fakeSup) Modules(context.Context) ([]Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.mods, f.err
}

func (f *fakeSup) ModulesSlow(ctx context.Context) ([]Status, error) {
	if f.whileSlow != nil {
		f.whileSlow()
	}
	return f.Modules(ctx)
}

func (f *fakeSup) Catalog(context.Context) ([]CatalogModule, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return f.catalog, f.catalogErr
}

func (f *fakeSup) CatalogWithTooNew(ctx context.Context) ([]CatalogModule, []TooNewModule, error) {
	mods, err := f.Catalog(ctx)
	f.mu.Lock()
	defer f.mu.Unlock()
	return mods, f.tooNew, err
}

func (f *fakeSup) CatalogManifest(_ context.Context, id string) (*manifest.Manifest, []byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	if f.manifestErr != nil {
		return nil, nil, f.manifestErr
	}
	manifests := f.manifests
	if manifests == nil {
		manifests = map[string]string{"imkerei": testManifest}
	}
	raw, ok := manifests[id]
	if !ok {
		return nil, nil, ErrNotInCatalog
	}
	m, err := manifest.Parse([]byte(raw))
	if err != nil {
		return nil, nil, err
	}
	return m, []byte(raw), nil
}

func (f *fakeSup) StartJob(_ context.Context, in JobRequest) (Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.started = append(f.started, in)
	if f.startErr != nil {
		return Job{}, f.startErr
	}
	j := Job{ID: fmt.Sprintf("%032x", len(f.started)), Action: in.Action, Module: in.Module, All: in.All, Purge: in.Purge, State: JobRunning,
		StartedAt: time.Date(2026, 10, 26, 9, 0, 0, 0, time.UTC)}
	f.jobs = append([]Job{j}, f.jobs...)
	return j, nil
}

func (f *fakeSup) Jobs(context.Context) ([]Job, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	return append([]Job{}, f.jobs...), f.jobsErr
}

// finish marks job id as done with state and code.
func (f *fakeSup) finish(id, state, code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	at := time.Date(2026, 10, 26, 9, 1, 0, 0, time.UTC)
	for i := range f.jobs {
		if f.jobs[i].ID == id {
			f.jobs[i].State, f.jobs[i].Code, f.jobs[i].FinishedAt = state, code, &at
		}
	}
}

// fakeAudit keeps the entries; err fails Append, for every action or only
// for failAction.
type fakeAudit struct {
	mu         sync.Mutex
	entries    []audit.Entry
	err        error
	failAction string
}

func (a *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.err != nil && (a.failAction == "" || a.failAction == e.Action) {
		return 0, a.err
	}
	a.entries = append(a.entries, e)
	return int64(len(a.entries)), nil
}

func (a *fakeAudit) AppendTx(ctx context.Context, _ *sql.Tx, e audit.Entry) (int64, error) {
	return a.Append(ctx, e)
}

func (a *fakeAudit) List(_ context.Context, f audit.Filter) ([]audit.Record, error) {
	out := []audit.Record{}
	for i, e := range a.all() {
		if e.Action == f.Action && e.Target == (audit.Target{Type: f.TargetType, ID: f.TargetID}) {
			out = append(out, audit.Record{Seq: int64(i + 1), Entry: e})
		}
	}
	slices.Reverse(out)
	return out, nil
}

func (a *fakeAudit) all() []audit.Entry {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]audit.Entry{}, a.entries...)
}

func ptr[T any](v T) *T { return &v }

func registered(context.Context) ([]Registered, error) {
	return []Registered{
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei (Kern)", "en": "Beekeeping"}, Version: "2026.10.0"},
		{ID: "termine", Name: map[string]string{"de": "Termine", "en": "Dates"}, Version: "2026.9.1"},
		{ID: "alt"},
	}, nil
}

func newTestHandler(t *testing.T, opts Options) *Handler {
	t.Helper()
	if opts.Registered == nil {
		opts.Registered = registered
	}
	if opts.Audit == nil {
		opts.Audit = &fakeAudit{}
	}
	if opts.Store == nil {
		opts.Store = storetest.New(t)
	}
	logger, _ := newLogger()
	opts.Logger = logger
	h, err := NewHandler(opts, fakeAuth{})
	if err != nil {
		t.Fatal(err)
	}
	return h
}

type listAnswer struct {
	Supervisor string
	BackupKey  string `json:"backup_key"`
	Modules    []map[string]any
}

func get(t *testing.T, h http.Handler, who string) (*httptest.ResponseRecorder, listAnswer) {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, Prefix, nil)
	req.Header.Set("X-Test", who)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out listAnswer
	if rec.Code == http.StatusOK {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatalf("answer: %v: %s", err, rec.Body)
		}
	}
	return rec, out
}

func byID(t *testing.T, a listAnswer, id string) map[string]any {
	t.Helper()
	for _, m := range a.Modules {
		if m["id"] == id {
			return m
		}
	}
	t.Fatalf("module %s missing: %v", id, a.Modules)
	return nil
}

func TestHandlerRights(t *testing.T) {
	sup := &fakeSup{}
	h := newTestHandler(t, Options{Supervisor: sup})
	for _, tc := range []struct {
		who    string
		status int
		code   string
	}{
		{"", http.StatusUnauthorized, `"unauthenticated"`},
		{"member", http.StatusForbidden, `{"error":"forbidden","rights":["core.modules.manage","core.system.read"],"any":true}`},
		{"broken", http.StatusInternalServerError, `"internal"`},
	} {
		rec, _ := get(t, h, tc.who)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.code) || strings.Contains(rec.Body.String(), "imkerei") {
			t.Errorf("%q: %d %s", tc.who, rec.Code, rec.Body)
		}
	}
	if sup.calls != 0 {
		t.Fatalf("supervisor asked %d times without the right", sup.calls)
	}
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodDelete} {
		req := httptest.NewRequest(method, Prefix, nil)
		req.Header.Set("X-Test", "admin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d", method, rec.Code)
		}
	}
	rec, _ := get(t, h, "admin")
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("admin: %d %v", rec.Code, rec.Header())
	}
	// Who manages the modules sees them as well.
	if rec, _ := get(t, h, "manager"); rec.Code != http.StatusOK {
		t.Fatalf("manager: %d %s", rec.Code, rec.Body)
	}
}

func TestHandlerWithoutSupervisor(t *testing.T) {
	h := newTestHandler(t, Options{URLs: func() map[string]string { return map[string]string{"termine": "https://termine-x.verein.example/"} }})
	rec, out := get(t, h, "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorOff || len(out.Modules) != 3 {
		t.Fatalf("%d %+v", rec.Code, out)
	}
	if ids := []any{out.Modules[0]["id"], out.Modules[1]["id"], out.Modules[2]["id"]}; ids[0] != "alt" || ids[1] != "imkerei" || ids[2] != "termine" {
		t.Fatalf("order: %v", ids)
	}
	m := byID(t, out, "termine")
	if m["managed"] != false || m["state"] != StateUnknown || m["sign_in"] != true || m["resources"] != nil || m["installed_at"] != nil ||
		m["version"] != "2026.9.1" || m["url"] != "https://termine-x.verein.example/" || m["disturbed"] != false {
		t.Fatalf("termine: %v", m)
	}
	if a := byID(t, out, "alt"); len(a["name"].(map[string]any)) != 0 || a["version"] != "" || a["url"] != nil {
		t.Fatalf("alt: %v", a)
	}
}

// backup_key tells the state of the recipients file as the core sees it,
// never its path or content.
func TestHandlerBackupKey(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.txt")
	if _, _, err := backup.Keygen(good, time.Now()); err != nil {
		t.Fatal(err)
	}
	locked := filepath.Join(dir, "locked.txt")
	if _, _, err := backup.Keygen(locked, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(locked, 0o200); err != nil {
		t.Fatal(err)
	}
	unreadable := backup.RecipientsUnreadable
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		// root reads every file; Windows knows no mode bits.
		unreadable = backup.RecipientsOK
	}
	for _, tc := range []struct {
		name, path, want string
	}{
		{"ok", good, backup.RecipientsOK},
		{"missing", filepath.Join(dir, "missing.txt"), backup.RecipientsMissing},
		{"unreadable", locked, unreadable},
		{"not configured", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec, out := get(t, newTestHandler(t, Options{BackupRecipients: tc.path}), "admin")
			if rec.Code != http.StatusOK || out.BackupKey != tc.want {
				t.Fatalf("%d backup_key %q, want %q", rec.Code, out.BackupKey, tc.want)
			}
			if strings.Contains(rec.Body.String(), dir) || strings.Contains(rec.Body.String(), "age1") {
				t.Fatalf("answer shows path or key: %s", rec.Body)
			}
		})
	}
}

func TestHandlerSupervisorUnavailable(t *testing.T) {
	sup := &fakeSup{err: ErrTooLarge}
	rec, out := get(t, newTestHandler(t, Options{Supervisor: sup}), "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorUnavailable || len(out.Modules) != 3 || byID(t, out, "imkerei")["managed"] != false {
		t.Fatalf("%d %+v", rec.Code, out)
	}
}

func TestHandlerMerges(t *testing.T) {
	sup := &fakeSup{mods: []Status{
		{ID: "imkerei", Name: map[string]string{"de": "Imkerei", "en": "Beekeeping"}, Version: "2026.10.0", Database: "postgres",
			InstalledAt: time.Date(2026, 10, 23, 12, 0, 0, 0, time.FixedZone("CEST", 2*3600)),
			State:       "running", DBState: "running", DBHealth: "healthy",
			MemoryLimitMB: 640, CPULimit: 1.5, MemoryUsedBytes: ptr(int64(125829120)), CPUPercent: ptr(3.25), Update: UpdateRestorePending},
		{ID: "kasse", Version: "2026.10.2", State: "exited", MemoryLimitMB: 128, CPULimit: 0.25, MemoryUsedBytes: ptr(int64(0)), CPUPercent: ptr(0.0)},
	}}
	disturbed := map[string]bool{"imkerei": true}
	h := newTestHandler(t, Options{
		Supervisor: sup,
		URLs: func() map[string]string {
			return map[string]string{"imkerei": "https://imkerei-k7m2qx9a.verein.example/"}
		},
		Disturbed: func(id string) bool { return disturbed[id] },
	})
	rec, out := get(t, h, "admin")
	if rec.Code != http.StatusOK || out.Supervisor != SupervisorOK || len(out.Modules) != 4 {
		t.Fatalf("%d %+v", rec.Code, out)
	}
	m := byID(t, out, "imkerei")
	name := m["name"].(map[string]any)
	res := m["resources"].(map[string]any)
	if m["managed"] != true || m["sign_in"] != true || m["url"] != "https://imkerei-k7m2qx9a.verein.example/" || m["disturbed"] != true ||
		m["state"] != StateRunning || name["de"] != "Imkerei" || m["installed_at"] != "2026-10-23T10:00:00Z" ||
		res["memory_limit_mb"] != 640.0 || res["cpu_limit"] != 1.5 || res["memory_used_bytes"] != 125829120.0 || res["cpu_percent"] != 3.25 ||
		m["update"] != UpdateRestorePending {
		t.Fatalf("imkerei: %v", m)
	}
	k := byID(t, out, "kasse")
	if k["managed"] != true || k["sign_in"] != false || k["url"] != nil || k["disturbed"] != false || k["state"] != StateStopped || k["version"] != "2026.10.2" || k["update"] != "" {
		t.Fatalf("kasse: %v", k)
	}
	if tm := byID(t, out, "termine"); tm["managed"] != false || tm["state"] != StateUnknown || tm["update"] != "" {
		t.Fatalf("termine: %v", tm)
	}
	if strings.Contains(rec.Body.String(), "digest") || strings.Contains(rec.Body.String(), "db_state") {
		t.Fatalf("answer passes on supervisor details: %s", rec.Body)
	}
}

func TestHandlerRegisteredFails(t *testing.T) {
	h := newTestHandler(t, Options{Registered: func(context.Context) ([]Registered, error) { return nil, errors.New("disk I/O error") }})
	if rec, _ := get(t, h, "admin"); rec.Code != http.StatusInternalServerError || strings.Contains(rec.Body.String(), "disk") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestNewHandlerNeedsDependencies(t *testing.T) {
	if _, err := NewHandler(Options{Registered: registered}, nil); err == nil {
		t.Error("no authorizer accepted")
	}
	if _, err := NewHandler(Options{Audit: &fakeAudit{}}, fakeAuth{}); err == nil {
		t.Error("no registered modules accepted")
	}
	if _, err := NewHandler(Options{Registered: registered}, fakeAuth{}); err == nil {
		t.Error("no audit log accepted")
	}
	if _, err := NewHandler(Options{Registered: registered, Audit: &fakeAudit{}}, fakeAuth{}); err == nil {
		t.Error("no store accepted")
	}
}

// Through the real client: a hanging, oversized or broken supervisor
// gives "unavailable" within the timeout, never an error status.
func TestHandlerWithRealClient(t *testing.T) {
	release := make(chan struct{})
	t.Cleanup(func() { close(release) })
	cases := map[string]http.HandlerFunc{
		"hangs":     func(http.ResponseWriter, *http.Request) { <-release },
		"too large": answer(`{"modules":[` + strings.Repeat(`{"id":"x"},`, MaxAnswer/10) + `{}]}`),
		"invalid":   answer(`{"modules":[{"id":`),
		"panicky":   answer(`{"modules":[null, 1, "x", {"resources":{"cpu_limit":"a"}}]}`),
	}
	for name, sup := range cases {
		t.Run(name, func(t *testing.T) {
			logger, _ := newLogger()
			h := newTestHandler(t, Options{Supervisor: NewClient(fakeSupervisor(t, sup), logger)})
			start := time.Now()
			rec, out := get(t, h, "admin")
			if rec.Code != http.StatusOK || time.Since(start) > Timeout+time.Second {
				t.Fatalf("%d after %s: %s", rec.Code, time.Since(start), rec.Body)
			}
			want := SupervisorUnavailable
			if name == "panicky" {
				want = SupervisorOK // every entry left out, the answer itself is fine
			}
			if out.Supervisor != want || len(out.Modules) != 3 {
				t.Fatalf("%+v", out)
			}
		})
	}
}

func TestNormalize(t *testing.T) {
	for _, tc := range []struct {
		s    Status
		want string
	}{
		{Status{State: "running"}, StateRunning},
		{Status{State: "running", Health: "healthy"}, StateRunning},
		{Status{State: "running", Health: "starting"}, StateStarting},
		{Status{State: "running", Health: "unhealthy"}, StateFailing},
		{Status{State: "created"}, StateStarting},
		{Status{State: "restarting"}, StateFailing},
		{Status{State: "dead"}, StateFailing},
		{Status{State: "exited"}, StateStopped},
		{Status{State: "paused"}, StateStopped},
		{Status{State: "removing"}, StateStopped},
		{Status{State: "not created"}, StateStopped},
		{Status{State: "unknown"}, StateUnknown},
		{Status{State: "something new"}, StateUnknown},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "healthy"}, StateRunning},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "starting"}, StateStarting},
		{Status{Database: "postgres", State: "running", DBState: "running", DBHealth: "unhealthy"}, StateFailing},
		{Status{Database: "postgres", State: "running", DBState: "exited"}, StateFailing},
		{Status{Database: "postgres", State: "running", DBState: "unknown"}, StateUnknown},
		{Status{Database: "postgres", State: "exited", DBState: "exited"}, StateStopped},
		{Status{Database: "postgres", State: "exited", DBState: "running", DBHealth: "healthy"}, StateStopped},
		{Status{Database: "postgres", State: "unknown", DBState: "unknown"}, StateUnknown},
		{Status{Database: "postgres", State: "restarting", DBState: "running", DBHealth: "healthy"}, StateFailing},
		{Status{Database: "postgres", State: "created", DBState: "running", DBHealth: "healthy"}, StateStarting},
	} {
		if got := Normalize(tc.s); got != tc.want {
			t.Errorf("Normalize(%+v) = %s, want %s", tc.s, got, tc.want)
		}
	}
}
