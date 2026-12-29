package erasure

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/modcall"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

var testKey = bytes.Repeat([]byte{0x42}, 32)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	c.t = t
	c.mu.Unlock()
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// subjects makes a subject that is easy to find in logs.
type subjects struct{}

func (subjects) Subject(clientID, accountID string) string {
	return "pairwise-" + clientID + "-" + accountID + "-secret"
}

func (subjects) MemberPseudonym(moduleID, memberID string) string {
	return "pseudonym-" + moduleID + "-" + memberID + "-secret"
}

// noSigner signs nothing; the test modules do not check tokens (the
// wiring test of vos-core does).
type noSigner struct{}

func (noSigner) CallToken(string, string, string, []byte) (string, error) { return "token", nil }

// module is a test module: it answers /vos/erase as told and counts calls.
type module struct {
	id  string
	srv *httptest.Server

	mu       sync.Mutex
	answer   func(w http.ResponseWriter, r *http.Request)
	subjects []string
	targets  []string
}

func (m *module) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.Lock()
	m.subjects = append(m.subjects, r.URL.Query().Get("subject"))
	m.targets = append(m.targets, r.URL.RequestURI())
	answer := m.answer
	m.mu.Unlock()
	if r.Method != http.MethodPost || r.URL.Path != modcall.ErasePath {
		http.NotFound(w, r)
		return
	}
	answer(w, r)
}

func (m *module) set(answer func(w http.ResponseWriter, r *http.Request)) {
	m.mu.Lock()
	m.answer = answer
	m.mu.Unlock()
}

func (m *module) calls() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.subjects)
}

// requestTargets are the raw targets of the calls, oldest first.
func (m *module) requestTargets() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.targets)
}

func erased(id string, retained ...string) func(w http.ResponseWriter, r *http.Request) {
	list := `[]`
	if len(retained) > 0 {
		list = `["` + strings.Join(retained, `","`) + `"]`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		kind := ""
		if k := r.URL.Query().Get("subject_kind"); k != "" {
			kind = `"subject_kind":` + strconv.Quote(k) + `,`
		}
		fmt.Fprintf(w, `{"contract":"vos-erase.v1","module":%q,%s"status":"erased","retained":%s}`, id, kind, list)
	}
}

func status(code int) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(code) }
}

func body(s string) func(w http.ResponseWriter, r *http.Request) {
	return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(s)) }
}

type env struct {
	t     *testing.T
	path  string
	st    *store.Store
	log   *audit.Log
	clock *clock
	logs  *bytes.Buffer
	svc   *Service
	locks *importgate.Locks
	hang  chan struct{}
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, path: filepath.Join(t.TempDir(), "core.db"), clock: &clock{t: time.Date(2026, 11, 4, 9, 0, 0, 0, time.UTC)},
		logs: &bytes.Buffer{}, hang: make(chan struct{})}
	t.Cleanup(func() { close(e.hang) })
	e.open()
	return e
}

// open opens the store at e.path with a new service, like a start of
// the core.
func (e *env) open() {
	e.t.Helper()
	st, err := store.Open(context.Background(), storetest.Migrated(e.t, e.path))
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(func() { _ = st.Close() })
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		e.t.Fatal(err)
	}
	caller := modcall.New(noSigner{}, modcall.Options{ResponseHeaderTimeout: 300 * time.Millisecond, TotalTimeout: 500 * time.Millisecond})
	locks, err := importgate.NewLocks(context.Background(), st, e.clock.now())
	if err != nil {
		e.t.Fatal(err)
	}
	svc, err := New(Options{Store: st, Audit: log, Subjects: subjects{}, Caller: caller, Locks: locks, Now: e.clock.now,
		Logger: slog.New(slog.NewTextHandler(syncWriter{e}, &slog.HandlerOptions{Level: slog.LevelDebug})), Interval: time.Hour})
	if err != nil {
		e.t.Fatal(err)
	}
	e.st, e.log, e.svc, e.locks = st, log, svc, locks
}

var logMu sync.Mutex

type syncWriter struct{ e *env }

func (w syncWriter) Write(p []byte) (int, error) {
	logMu.Lock()
	defer logMu.Unlock()
	return w.e.logs.Write(p)
}

func (e *env) logText() string {
	logMu.Lock()
	defer logMu.Unlock()
	return e.logs.String()
}

// addModule registers a module with a route to a test server.
func (e *env) addModule(id string, answer func(w http.ResponseWriter, r *http.Request)) *module {
	e.t.Helper()
	return e.addModuleWith(id, `{}`, answer)
}

// addModuleWith is addModule with the manifest of the client.
func (e *env) addModuleWith(id, manifest string, answer func(w http.ResponseWriter, r *http.Request)) *module {
	e.t.Helper()
	m := &module{id: id, answer: answer}
	m.srv = httptest.NewServer(m)
	e.t.Cleanup(m.srv.Close)
	e.exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
		VALUES (?, ?, '["https://x.verein.example/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`, id, manifest)
	e.exec(`INSERT INTO module_ingress (module_id, upstream, created_at, updated_at) VALUES (?, ?, '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`, id, m.srv.URL)
	return m
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) enqueue(t Target, reason string) {
	e.t.Helper()
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) error { _, err := e.svc.EnqueueTx(context.Background(), tx, t, reason); return err }); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) runOnce() int {
	e.t.Helper()
	n, err := e.svc.RunOnce(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) count(table string) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// entries returns action and details of the erasure.* entries, oldest
// first, as "action k=v k=v".
func (e *env) entries() []string {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{ActorID: ActorID})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, r := range slices.Backward(recs) {
		if r.Actor.Type != audit.ActorSystem {
			continue
		}
		s := r.Action + " " + r.Target.Type + "/" + r.Target.ID
		for _, k := range slices.Sorted(maps.Keys(r.Details)) {
			s += " " + k + "=" + r.Details[k]
		}
		out = append(out, s)
	}
	return out
}

func (e *env) part(id string) (attempts int, next string, lastErr sql.NullString) {
	e.t.Helper()
	if err := e.st.DB().QueryRow(`SELECT attempts, next_attempt_at, last_error FROM erasure_parts WHERE part = ?`, id).Scan(&attempts, &next, &lastErr); err != nil {
		e.t.Fatal(err)
	}
	return
}

// noSecrets fails if the log or an audit detail holds a subject.
func (e *env) noSecrets() {
	e.t.Helper()
	if strings.Contains(e.logText(), "secret") || strings.Contains(e.logText(), "subject=") {
		e.t.Fatalf("a subject reached the log:\n%s", e.logText())
	}
	for _, s := range e.entries() {
		if strings.Contains(s, "secret") {
			e.t.Fatalf("a subject reached the audit log: %s", s)
		}
	}
}

var account = Target{Type: TargetAccount, ID: "acc-1"}

func TestEraseAtAllModules(t *testing.T) {
	e := newEnv(t)
	chat := e.addModule("chat", erased("chat"))
	imk := e.addModule("imkerei", erased("imkerei", "medicine_record_holds"))
	e.enqueue(account, "admin")
	if n := e.count("erasure_parts"); n != 3 {
		t.Fatalf("%d parts, want core and two modules", n)
	}
	var subject sql.NullString
	if err := e.st.DB().QueryRow(`SELECT subject FROM erasure_parts WHERE part = 'core'`).Scan(&subject); err != nil || subject.Valid {
		t.Fatalf("subject of core = %v (%v)", subject, err)
	}
	if n := e.runOnce(); n != 3 {
		t.Fatalf("RunOnce = %d, want 3", n)
	}
	for _, m := range []*module{chat, imk} {
		if got := m.calls(); len(got) != 1 || got[0] != (subjects{}).Subject(m.id, "acc-1") {
			t.Fatalf("calls of %s = %q", m.id, got)
		}
	}
	if e.count("erasure_parts") != 0 || e.count("erasures") != 0 {
		t.Fatal("the queue is not empty")
	}
	want := []string{
		"erasure.start account/acc-1 modules=2 reason=admin",
		"erasure.part account/acc-1 part=chat result=erased retained=",
		"erasure.part account/acc-1 part=imkerei result=erased retained=medicine_record_holds",
		"erasure.part account/acc-1 part=core result=erased",
		"erasure.done account/acc-1",
	}
	if got := e.entries(); !slices.Equal(got, want) {
		t.Fatalf("entries:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	e.noSecrets()
	if n := e.runOnce(); n != 0 {
		t.Fatalf("second RunOnce = %d", n)
	}
}

func TestMemberHasOnlyCore(t *testing.T) {
	e := newEnv(t)
	chat := e.addModule("chat", erased("chat"))
	e.enqueue(Target{Type: TargetMember, ID: "m-1"}, "retention")
	if n := e.runOnce(); n != 1 || len(chat.calls()) != 0 {
		t.Fatalf("RunOnce = %d, calls %q", n, chat.calls())
	}
	want := []string{"erasure.start member/m-1 modules=0 reason=retention", "erasure.part member/m-1 part=core result=erased", "erasure.done member/m-1"}
	if got := e.entries(); !slices.Equal(got, want) {
		t.Fatalf("entries = %q", got)
	}
}

func TestEnqueueRefusesTarget(t *testing.T) {
	e := newEnv(t)
	for _, tg := range []Target{{}, {Type: "principal", ID: "x"}, {Type: TargetAccount}} {
		err := e.st.Tx(context.Background(), func(tx *sql.Tx) error { _, err := e.svc.EnqueueTx(context.Background(), tx, tg, "admin"); return err })
		if !errors.Is(err, errTarget) {
			t.Fatalf("EnqueueTx(%+v) = %v", tg, err)
		}
	}
	if e.count("erasures") != 0 {
		t.Fatal("a refused target was queued")
	}
}

func TestFailedAttemptsRetry(t *testing.T) {
	big := `{"contract":"vos-erase.v1","module":"bad","status":"erased","retained":[],"x":"` + strings.Repeat("x", modcall.MaxEraseBody) + `"}`
	for _, tc := range []struct {
		name   string
		answer func(e *env) func(w http.ResponseWriter, r *http.Request)
		class  string
	}{
		{"500", func(*env) func(w http.ResponseWriter, r *http.Request) { return status(500) }, ErrStatus5xx},
		{"401", func(*env) func(w http.ResponseWriter, r *http.Request) { return status(401) }, ErrStatus4xx},
		{"204", func(*env) func(w http.ResponseWriter, r *http.Request) { return status(204) }, ErrInvalidResponse},
		{"redirect", func(*env) func(w http.ResponseWriter, r *http.Request) {
			return func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, "/vos/erase", http.StatusFound) }
		}, ErrInvalidResponse},
		{"timeout", func(e *env) func(w http.ResponseWriter, r *http.Request) {
			return func(_ http.ResponseWriter, r *http.Request) {
				select {
				case <-e.hang:
				case <-r.Context().Done():
				}
			}
		}, ErrTimeout},
		{"field too many", func(*env) func(w http.ResponseWriter, r *http.Request) {
			return body(`{"contract":"vos-erase.v1","module":"bad","status":"erased","retained":[],"extra":1}`)
		}, ErrInvalidResponse},
		{"wrong module", func(*env) func(w http.ResponseWriter, r *http.Request) { return erased("chat") }, ErrInvalidResponse},
		{"not JSON", func(*env) func(w http.ResponseWriter, r *http.Request) { return body(`erased`) }, ErrInvalidResponse},
		{"over 64 KiB", func(*env) func(w http.ResponseWriter, r *http.Request) { return body(big) }, ErrInvalidResponse},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			good := e.addModule("chat", erased("chat"))
			bad := e.addModule("bad", tc.answer(e))
			e.enqueue(account, "admin")
			start := e.clock.now()
			if n := e.runOnce(); n != 2 {
				t.Fatalf("RunOnce = %d, want chat and core", n)
			}
			if len(good.calls()) != 1 {
				t.Fatal("the other module was not erased")
			}
			wait := time.Duration(0)
			for attempt := 1; attempt <= 4; attempt++ {
				wait += Backoff(attempt)
				attempts, next, lastErr := e.part("bad")
				if attempts != attempt || next != formatTime(e.clock.now().Add(Backoff(attempt))) || lastErr.String != tc.class {
					t.Fatalf("attempt %d: attempts %d, next %s, error %v; want %s", attempt, attempts, next, lastErr, tc.class)
				}
				// Not due yet: no call.
				calls := len(bad.calls())
				if e.runOnce(); len(bad.calls()) != calls {
					t.Fatal("called before the pause ended")
				}
				e.clock.set(start.Add(wait))
				e.runOnce()
			}
			if got := e.clock.now().Sub(start); got != time.Minute+2*time.Minute+4*time.Minute+8*time.Minute {
				t.Fatalf("pauses add up to %v", got)
			}
			var failed int
			for _, s := range e.entries() {
				if strings.HasPrefix(s, "erasure.part") && strings.Contains(s, "result=failed") {
					failed++
					if want := "erasure.part account/acc-1 error=" + tc.class + " part=bad result=failed"; s != want {
						t.Fatalf("entry %q, want %q", s, want)
					}
				}
				if strings.HasPrefix(s, "erasure.done") {
					t.Fatal("done with a part open")
				}
			}
			if failed != 1 {
				t.Fatalf("%d failed entries, want 1", failed)
			}
			e.noSecrets()

			// Answering again, the part is done.
			bad.set(erased("bad"))
			e.clock.advance(MaxRetry)
			e.runOnce()
			if e.count("erasures") != 0 {
				t.Fatal("not done after the module answered")
			}
		})
	}
}

func TestUnreachableModule(t *testing.T) {
	e := newEnv(t)
	m := e.addModule("chat", erased("chat"))
	m.srv.Close()
	e.enqueue(account, "admin")
	e.runOnce()
	if _, _, lastErr := e.part("chat"); lastErr.String != ErrUnreachable {
		t.Fatalf("error = %v", lastErr)
	}
	e.noSecrets()
}

func TestBackoff(t *testing.T) {
	for _, tc := range []struct {
		attempts int
		want     time.Duration
	}{
		{0, time.Minute}, {1, time.Minute}, {2, 2 * time.Minute}, {3, 4 * time.Minute}, {9, 256 * time.Minute},
		{10, MaxRetry}, {64, MaxRetry}, {1 << 30, MaxRetry},
	} {
		if got := Backoff(tc.attempts); got != tc.want {
			t.Errorf("Backoff(%d) = %v, want %v", tc.attempts, got, tc.want)
		}
	}
}

// After a failure the other parts of that module wait for the next run.
func TestCircuitBreaker(t *testing.T) {
	e := newEnv(t)
	bad := e.addModule("bad", status(503))
	e.enqueue(account, "admin")
	e.enqueue(Target{Type: TargetAccount, ID: "acc-2"}, "admin")
	if n := e.runOnce(); n != 2 || len(bad.calls()) != 1 {
		t.Fatalf("RunOnce = %d, %d calls; want both cores and one call", n, len(bad.calls()))
	}
	var open int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM erasure_parts WHERE part = 'bad' AND attempts = 0`).Scan(&open); err != nil || open != 1 {
		t.Fatalf("untried parts = %d (%v)", open, err)
	}
	// Within the pause no part of the module is due, the untried one
	// neither.
	if e.runOnce(); len(bad.calls()) != 1 {
		t.Fatalf("%d calls within the pause", len(bad.calls()))
	}
	// One part tests the module after each pause, and the pause doubles
	// whichever part failed.
	for i, pause := range []time.Duration{time.Minute, 2 * time.Minute, 4 * time.Minute} {
		e.clock.advance(pause)
		e.runOnce()
		if got := len(bad.calls()); got != i+2 {
			t.Fatalf("after pause %v: %d calls, want %d", pause, got, i+2)
		}
	}
}

// Parts of a broken module in their pause never fill the batch: a
// healthy module queued after more than BatchSize of them is done at
// once.
func TestCircuitBreakerKeepsBatchFree(t *testing.T) {
	e := newEnv(t)
	bad := e.addModule("bad", status(503))
	for i := range BatchSize + 10 {
		e.enqueue(Target{Type: TargetAccount, ID: fmt.Sprintf("acc-%d", i)}, "admin")
	}
	for e.runOnce() > 0 {
	}
	if n := e.count("erasure_parts"); n != BatchSize+10 {
		t.Fatalf("%d parts open, want the parts of bad", n)
	}
	good := e.addModule("good", erased("good"))
	e.enqueue(Target{Type: TargetAccount, ID: "late"}, "admin")
	calls := len(bad.calls())
	if n := e.runOnce(); n != 2 {
		t.Fatalf("RunOnce = %d, want good and core of the late erasure", n)
	}
	if len(good.calls()) != 1 || len(bad.calls()) != calls {
		t.Fatalf("calls: good %d, bad %d more", len(good.calls()), len(bad.calls())-calls)
	}
}

// Once a module part is done, its subject leaves the WAL, even while
// another module still fails.
func TestCheckpointAfterModulePart(t *testing.T) {
	e := newEnv(t)
	e.addModule("bad", status(503))
	e.enqueue(account, "admin")
	e.runOnce()
	e.addModule("chat", erased("chat"))
	e.enqueue(Target{Type: TargetAccount, ID: "acc-2"}, "admin")
	e.exec(`UPDATE erasure_parts SET next_attempt_at = ? WHERE part = 'core'`, formatTime(e.clock.now().Add(time.Hour)))
	if n := e.runOnce(); n != 1 {
		t.Fatalf("RunOnce = %d, want the part of chat", n)
	}
	fi, err := os.Stat(e.path + "-wal")
	if err != nil || fi.Size() != 0 {
		t.Fatalf("WAL after the module part: %v, %v", fi.Size(), err)
	}
}

// Without a route the part of the module waits: no call, no attempt, no
// entry, and after the purge ModulePurged closes it as removed.
func TestRouteGoneWaits(t *testing.T) {
	e := newEnv(t)
	m := e.addModule("chat", erased("chat"))
	e.enqueue(account, "admin")
	e.exec(`DELETE FROM oidc_clients WHERE id = 'chat'`) // the route goes with it
	if e.count("erasure_kept_modules") != 1 {
		t.Fatal("the route that went with the client left no kept module")
	}
	for range 3 {
		e.runOnce()
		e.clock.advance(MaxRetry)
	}
	if len(m.calls()) != 0 || e.count("erasures") != 1 {
		t.Fatalf("calls %q, %d erasures", m.calls(), e.count("erasures"))
	}
	if attempts, _, lastErr := e.part("chat"); attempts != 0 || lastErr.Valid {
		t.Fatalf("waiting part: attempts %d, error %v", attempts, lastErr)
	}
	want := []string{
		"erasure.start account/acc-1 modules=1 reason=admin",
		"erasure.part account/acc-1 part=core result=erased",
	}
	if got := e.entries(); !slices.Equal(got, want) {
		t.Fatalf("entries = %q", got)
	}

	// Installed again, the module gets the call.
	e.addModule("chat", erased("chat")).set(erased("chat"))
	e.runOnce()
	if e.count("erasures") != 0 {
		t.Fatal("not done after the module came back")
	}
}

// A module removed with its data kept gets a part of every later
// erasure, which waits; ModulePurged closes only the parts queued until
// the purge finished.
func TestKeptModule(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", erased("chat"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'chat'`)
	var since string
	if err := e.st.DB().QueryRow(`SELECT since FROM erasure_kept_modules WHERE module_id = 'chat'`).Scan(&since); err != nil {
		t.Fatalf("the trigger did not keep the module: %v", err)
	}
	e.enqueue(account, "admin")
	if n := e.count("erasure_parts"); n != 2 {
		t.Fatalf("%d parts, want core and chat", n)
	}
	e.runOnce()
	if e.count("erasures") != 1 {
		t.Fatal("the part of the kept module did not wait")
	}
	ctx := context.Background()
	if err := e.svc.ModulePurged(ctx, "chat", e.clock.now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e.count("erasures") != 1 {
		t.Fatal("a part queued after the purge was closed")
	}
	if err := e.svc.ModulePurged(ctx, "chat", time.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if e.count("erasures") != 0 || e.count("erasure_kept_modules") != 0 {
		t.Fatalf("%d erasures, %d kept modules after the purge", e.count("erasures"), e.count("erasure_kept_modules"))
	}
	want := []string{
		"erasure.start account/acc-1 modules=1 reason=admin",
		"erasure.part account/acc-1 part=core result=erased",
		"erasure.part account/acc-1 part=chat result=removed",
		"erasure.done account/acc-1",
	}
	if got := e.entries(); !slices.Equal(got, want) {
		t.Fatalf("entries = %q", got)
	}
	e.noSecrets()

	// After the purge an erasure has no part for the module any more.
	e.enqueue(Target{Type: TargetAccount, ID: "acc-2"}, "admin")
	if n := e.count("erasure_parts"); n != 1 {
		t.Fatalf("%d parts, want core only", n)
	}
	if err := e.svc.ModulePurged(ctx, PartCore, time.Now()); !errors.Is(err, errTarget) {
		t.Fatalf("ModulePurged(core) = %v", err)
	}
}

// A purge reported late does not drop a module whose route went away
// again after it.
func TestKeptModuleRemovedAgain(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", erased("chat"))
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'chat'`)
	if err := e.svc.ModulePurged(context.Background(), "chat", time.Now().Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if e.count("erasure_kept_modules") != 1 {
		t.Fatal("a purge that finished before the route went away dropped the module")
	}
}

// A part left open survives a restart and is done by the worker without a
// new trigger.
func TestRestart(t *testing.T) {
	e := newEnv(t)
	m := e.addModule("chat", status(500))
	e.enqueue(account, "admin")
	e.runOnce()
	if e.count("erasure_parts") != 1 {
		t.Fatal("the failed part is not open")
	}
	if err := e.st.Close(); err != nil {
		t.Fatal(err)
	}
	m.set(erased("chat"))
	e.clock.advance(time.Minute)
	e.open()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.svc.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	deadline := time.Now().Add(5 * time.Second)
	for e.count("erasures") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the worker did not finish the part after the restart")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if got := m.calls(); len(got) != 2 {
		t.Fatalf("calls = %d, want 2", len(got))
	}
}

// The worker runs at once after an enqueue, without waiting for the
// interval.
func TestKick(t *testing.T) {
	e := newEnv(t)
	m := e.addModule("chat", erased("chat"))
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.svc.Run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	e.enqueue(account, "admin")
	deadline := time.Now().Add(5 * time.Second)
	for len(m.calls()) == 0 || e.count("erasures") != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the kick did not start a run")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// panicker panics on every call.
type panicker struct{}

func (panicker) Erase(context.Context, string, string, string, string) (*modcall.Response, error) {
	panic("pairwise-secret")
}

func TestPanicIsCaught(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", erased("chat"))
	e.svc.caller = panicker{}
	e.enqueue(account, "admin")
	e.svc.safeRun(context.Background())
	if !strings.Contains(e.logText(), "panicked") {
		t.Fatalf("log:\n%s", e.logText())
	}
	e.noSecrets()
	if e.count("erasure_parts") == 0 {
		t.Fatal("the panic dropped the parts")
	}
}

// Until the reader ends, the part core stays open as checkpoint_busy.
func TestCheckpointBusy(t *testing.T) {
	e := newEnv(t)
	e.enqueue(Target{Type: TargetMember, ID: "m-1"}, "retention")
	ctx := context.Background()
	e.exec(`CREATE TABLE hold (x INTEGER) STRICT; INSERT INTO hold VALUES (1), (2)`)
	rows, err := e.st.DB().QueryContext(ctx, `SELECT x FROM hold`)
	if err != nil || !rows.Next() {
		t.Fatal(err)
	}
	e.exec(`INSERT INTO hold VALUES (3)`)
	if n := e.runOnce(); n != 0 {
		t.Fatalf("RunOnce with a reader = %d", n)
	}
	if attempts, _, lastErr := e.part(PartCore); attempts != 1 || lastErr.String != ErrCheckpointBusy {
		t.Fatalf("core: attempts %d, error %v", attempts, lastErr)
	}
	_ = rows.Close()
	e.clock.advance(time.Minute)
	if n := e.runOnce(); n != 1 {
		t.Fatalf("RunOnce after the reader = %d", n)
	}
	want := []string{
		"erasure.start member/m-1 modules=0 reason=retention",
		"erasure.part member/m-1 error=checkpoint_busy part=core result=failed",
		"erasure.part member/m-1 part=core result=erased",
		"erasure.done member/m-1",
	}
	if got := e.entries(); !slices.Equal(got, want) {
		t.Fatalf("entries = %q", got)
	}
}

func TestStuck(t *testing.T) {
	e := newEnv(t)
	e.addModule("chat", status(500))
	e.addModule("bad", status(500))
	e.addModule("ok", erased("ok"))
	e.enqueue(account, "admin")
	e.enqueue(Target{Type: TargetAccount, ID: "acc-2"}, "admin")
	ctx := context.Background()
	if st, err := e.svc.Stuck(ctx, e.clock.now().Add(2*time.Hour)); err != nil || st.Erasures != 0 {
		t.Fatalf("before a failure: %+v, %v", st, err)
	}
	e.runOnce()
	e.clock.advance(time.Minute)
	e.runOnce()
	if st, err := e.svc.Stuck(ctx, e.clock.now().Add(30*time.Minute)); err != nil || st.Erasures != 0 {
		t.Fatalf("within the hour: %+v, %v", st, err)
	}
	st, err := e.svc.Stuck(ctx, e.clock.now().Add(time.Hour))
	if err != nil || st.Erasures != 2 || !slices.Equal(st.Parts, []string{"bad", "chat"}) || st.Waiting != 0 {
		t.Fatalf("after an hour: %+v, %v", st, err)
	}

	// Removed with its data kept, chat waits instead of failing.
	e.exec(`DELETE FROM module_ingress WHERE module_id = 'chat'`)
	st, err = e.svc.Stuck(ctx, e.clock.now().Add(time.Hour))
	if err != nil || st.Erasures != 2 || !slices.Equal(st.Parts, []string{"bad"}) || st.Waiting != 2 || !slices.Equal(st.WaitingModules, []string{"chat"}) {
		t.Fatalf("with a removed module: %+v, %v", st, err)
	}
}

// Modules removed before the migration come from the last remove request
// in the audit log; only a remove with purge that succeeded after it
// leaves a module out.
func TestMigrationKeepsRemovedModules(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	request := func(purge string) audit.Entry {
		return audit.Entry{Action: "module.remove_requested", Details: map[string]string{"purge": purge}}
	}
	finished := func(action, result, purge string) audit.Entry {
		return audit.Entry{Action: "module.job_finished", Details: map[string]string{"action": action, "result": result, "purge": purge}}
	}
	for _, r := range []struct {
		id string
		e  audit.Entry
	}{
		{"kept", request("false")},
		{"kept", finished("remove", "succeeded", "false")},
		{"purged", request("false")},
		{"purged", request("true")},
		{"purged", finished("remove", "succeeded", "true")},
		{"failed", request("true")},
		{"failed", finished("remove", "failed", "true")},
		{"unreported", request("true")},
		// The purge belongs to an earlier request; the last one kept the data.
		{"earlier", request("true")},
		{"earlier", finished("remove", "succeeded", "true")},
		{"earlier", request("false")},
		{"back", request("false")},
	} {
		r.e.Actor = audit.Actor{Type: audit.ActorUser, ID: "a"}
		r.e.Target = audit.Target{Type: "module", ID: r.id}
		if _, err := e.log.Append(ctx, r.e); err != nil {
			t.Fatal(err)
		}
	}
	e.addModule("back", erased("back"))
	mig, err := os.ReadFile(filepath.Join("..", "store", "migrations", "0028_erasure.sql"))
	if err != nil {
		t.Fatal(err)
	}
	_, seed, ok := strings.Cut(string(mig), "-- Modules removed before this migration")
	if !ok {
		t.Fatal("no seed in the migration")
	}
	e.exec(seed[strings.Index(seed, "INSERT"):])
	var kept []string
	rows, err := e.st.DB().Query(`SELECT module_id FROM erasure_kept_modules ORDER BY module_id`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, id)
	}
	if !slices.Equal(kept, []string{"earlier", "failed", "kept", "unreported"}) {
		t.Fatalf("kept modules = %q", kept)
	}
}

func TestAddRetained(t *testing.T) {
	long := func(n int) []string {
		var ids []string
		for i := range n {
			ids = append(ids, fmt.Sprintf("record_%02d_%s", i, strings.Repeat("x", 50)))
		}
		return ids
	}
	for _, tc := range []struct {
		name string
		ids  []string
		keys []string
		more string
	}{
		{"none", nil, []string{"retained"}, ""},
		{"one", []string{"a"}, []string{"retained"}, ""},
		{"two lines", long(3), []string{"retained", "retained_2"}, ""},
		{"too many", long(20), []string{"retained", "retained_2", "retained_3", "retained_4", "retained_5", "retained_more"}, "10"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			d := map[string]string{"part": "imkerei", "result": "erased"}
			addRetained(d, tc.ids)
			var keys []string
			for k, v := range d {
				if strings.HasPrefix(k, "retained") {
					keys = append(keys, k)
				}
				if len(v) > audit.MaxDetailValue {
					t.Fatalf("%s has %d characters", k, len(v))
				}
			}
			slices.Sort(keys)
			if !slices.Equal(keys, tc.keys) || d["retained_more"] != tc.more {
				t.Fatalf("details = %v", d)
			}
			// The entry is valid.
			e := newEnv(t)
			if _, err := e.log.Append(context.Background(), entry(ActionPart, account, d)); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// While the core saves an import into a module, the module is not asked to
// erase, also after a restart; others are. The part goes out once the save
// ended.
func TestImportSaveHoldsErasure(t *testing.T) {
	e := newEnv(t)
	bees, chat := e.addModule("imkerei", erased("imkerei")), e.addModule("chat", erased("chat"))
	e.lock("imkerei")
	e.enqueue(account, "test")
	e.runOnce()
	if err := e.st.Close(); err != nil {
		t.Fatal(err)
	}
	e.open()
	e.runOnce()
	if len(bees.calls()) != 0 || len(chat.calls()) != 1 {
		t.Fatalf("calls during the save: %d and %d, want 0 and 1", len(bees.calls()), len(chat.calls()))
	}
	if attempts, _, lastErr := e.part("imkerei"); attempts != 0 || lastErr.Valid {
		t.Fatalf("waiting counts as a failure: %d %v", attempts, lastErr)
	}
	// A core started after the lock ran out.
	e.clock.advance(importgate.LockFor)
	if err := e.st.Close(); err != nil {
		t.Fatal(err)
	}
	e.open()
	e.runOnce()
	if len(bees.calls()) != 1 || e.count("erasure_parts") != 0 {
		t.Fatalf("after the save: %d calls, %d parts", len(bees.calls()), e.count("erasure_parts"))
	}
}

// lock is the lock of a save into module.
func (e *env) lock(module string) *importgate.Lock {
	e.t.Helper()
	var k *importgate.Lock
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) (err error) {
		k, err = e.locks.LockTx(context.Background(), tx, module, e.clock.now())
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	return k
}

// eraseTimes answers every erase and keeps when it came.
type eraseTimes struct {
	mu sync.Mutex
	at []time.Time
}

func (c *eraseTimes) Erase(_ context.Context, module, _, _, _ string) (*modcall.Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = append(c.at, time.Now())
	return &modcall.Response{Status: http.StatusOK, Body: []byte(`{"contract":"vos-erase.v1","module":"` + module + `","status":"erased","retained":[]}`)}, nil
}

// After a save without a clear result the erasure goes out at the end of the
// lock, not only with the next run of the worker, and never before, also if
// the clock of the server was set meanwhile. A clear result lets it go at
// once.
func TestErasureAtTheEndOfTheLock(t *testing.T) {
	for _, tc := range []struct {
		name  string
		clock time.Duration
		clear time.Duration // when the save ended clearly; 0 for never
		want  time.Duration
	}{
		{name: "unclear", want: importgate.LockFor},
		{name: "clock a second back", clock: -time.Second, want: importgate.LockFor},
		{name: "clock an hour back", clock: -time.Hour, want: importgate.LockFor},
		{name: "clock an hour ahead", clock: time.Hour, want: importgate.LockFor},
		{name: "clear", clear: 5 * time.Second, want: 5 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.addModule("imkerei", erased("imkerei"))
			synctest.Test(t, func(t *testing.T) {
				caller := &eraseTimes{}
				locks, err := importgate.NewLocks(t.Context(), e.st, e.clock.now())
				if err != nil {
					t.Fatal(err)
				}
				e.locks = locks
				// The interval is far longer than the lock.
				if e.svc, err = New(Options{Store: e.st, Audit: e.log, Subjects: subjects{}, Caller: caller, Locks: locks, Now: e.clock.now, Interval: time.Hour}); err != nil {
					t.Fatal(err)
				}
				ctx, stop := context.WithCancel(t.Context())
				var worker sync.WaitGroup
				worker.Go(func() { e.svc.Run(ctx) })
				start := time.Now()
				k := e.lock("imkerei")
				e.clock.advance(tc.clock)
				e.enqueue(account, "test")
				if tc.clear > 0 {
					time.Sleep(tc.clear)
					locks.Release(k)
				}
				time.Sleep(time.Minute)
				stop()
				worker.Wait()
				if len(caller.at) != 1 || caller.at[0].Sub(start) != tc.want {
					t.Fatalf("erased at %v after %v, want once after %v", caller.at, start, tc.want)
				}
			})
		})
	}
}
