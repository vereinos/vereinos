package syshealth

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/certs"
	"codeberg.org/oerm/vereinos/core/internal/i18n"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/notify"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

func TestMain(m *testing.M) {
	slog.SetDefault(slog.New(slog.DiscardHandler))
	os.Exit(m.Run())
}

// clock is a time the test moves.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// fakeBackups is a BackupSource whose state the test sets.
type fakeBackups struct {
	mu sync.Mutex
	st BackupState
}

func (f *fakeBackups) BackupState(context.Context) (BackupState, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.st, nil
}

func (f *fakeBackups) set(st BackupState) { f.mu.Lock(); f.st = st; f.mu.Unlock() }

// allRights: every account holds every right and none is a guest.
type allRights struct{}

func (allRights) HasRight(context.Context, string, access.Right) (bool, error) { return true, nil }
func (allRights) Guest(context.Context, string) (bool, error)                  { return false, nil }
func (allRights) GuestHosts(context.Context, string) ([]string, error)         { return nil, nil }

// world is a service on a real store with a notification service, two
// admins, a member with a non-admin account, a data folder and a module.
type world struct {
	t       *testing.T
	st      *store.Store
	clock   *clock
	backups *fakeBackups
	mods    *fakeModules
	disk    Usage
	s       *Service
	logs    *bytes.Buffer
	admins  []string
	other   string
	member  string
}

const (
	dataPath = "/var/lib/vereinos-geheim"
	hostName = "verein-geheim.example"
)

func newWorld(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, st: storetest.New(t), clock: &clock{t: t0}, backups: &fakeBackups{}, mods: &fakeModules{}, logs: &bytes.Buffer{},
		disk: Usage{Total: 100 * gib, Free: 50 * gib, Avail: 50 * gib}}
	w.backups.set(BackupState{Configured: true, LastSuccess: t0.Add(-hour)})
	w.mods.mods = []modules.Status{{ID: "chat", State: "running"}}
	logger := slog.New(slog.NewTextHandler(w.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	ns, err := notify.New(notify.Options{Store: w.st, Rights: allRights{}, Now: w.clock.now, Logger: logger})
	if err != nil {
		t.Fatal(err)
	}
	w.member = "00000000-0000-4000-8000-00000000000a"
	w.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at)
		VALUES (?, 'Erna', 'Muster', '2020-01-01', '2020-01-01T00:00:00Z', '2020-01-01T00:00:00Z')`, w.member)
	for i := 1; i <= 3; i++ {
		id := fmt.Sprintf("00000000-0000-4000-8000-%012d", i)
		var mid any
		if i == 3 {
			mid = w.member
		}
		w.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'A', '2026-01-01T00:00:00Z', ?)`, id, mid)
		if i < 3 {
			w.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-01-01T00:00:00Z')`, id)
			w.admins = append(w.admins, id)
		} else {
			w.other = id
		}
	}
	w.s, err = New(Options{
		Backup: w.backups,
		Certs: func(context.Context) ([]certs.HostStatus, error) {
			return []certs.HostStatus{{Host: hostName, State: "valid", NotAfter: t0.Add(60 * day)}}, nil
		},
		Disks:    []Disk{{Area: "data", Path: dataPath}},
		Statfs:   func(string) (Usage, error) { return w.disk, nil },
		Modules:  w.mods,
		Notifier: ns,
		Now:      w.clock.now,
		Logger:   logger,
	})
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func (w *world) exec(q string, args ...any) {
	w.t.Helper()
	if _, err := w.st.DB().Exec(q, args...); err != nil {
		w.t.Fatalf("%s: %v", q, err)
	}
}

// notes returns the notifications by account.
func (w *world) notes() map[string]int {
	w.t.Helper()
	rows, err := w.st.DB().Query(`SELECT account_id, count(*) FROM notifications GROUP BY account_id`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			w.t.Fatal(err)
		}
		out[id] = n
	}
	return out
}

func (w *world) total() int {
	n := 0
	for _, v := range w.notes() {
		n += v
	}
	return n
}

func find(r Report, id string) Check {
	for _, c := range r.Checks {
		if c.ID == id {
			return c
		}
	}
	return Check{}
}

// Acceptance 3: one notification per admin for a warning; none again in
// the same ISO week, one in the next; warn → error at once; back to ok
// nothing.
func TestNotificationsOncePerWeek(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	if r := w.s.RunOnce(ctx); r.Status != OK || w.total() != 0 {
		t.Fatalf("all fine: status %s, %d notifications", r.Status, w.total())
	}
	w.backups.set(BackupState{Configured: true, LastSuccess: t0.Add(-3 * day)})
	r := w.s.RunOnce(ctx)
	if c := find(r, CheckBackup); r.Status != Warn || c.Level != Warn || c.Code != CodeBackupStale {
		t.Fatalf("stale backup: %+v", r)
	}
	got := w.notes()
	if len(got) != 2 || got[w.admins[0]] != 1 || got[w.admins[1]] != 1 || got[w.other] != 0 {
		t.Fatalf("after the first warning: %v", got)
	}
	// Same ISO week (Wednesday → Sunday evening): nothing new.
	w.clock.add(4*day + 11*hour)
	w.backups.set(BackupState{Configured: true, LastSuccess: w.clock.now().Add(-3 * day)})
	w.s.RunOnce(ctx)
	if n := w.total(); n != 2 {
		t.Fatalf("same week: %d notifications", n)
	}
	// Monday of the next week: again.
	w.clock.add(2 * hour)
	w.backups.set(BackupState{Configured: true, LastSuccess: w.clock.now().Add(-3 * day)})
	w.s.RunOnce(ctx)
	if n := w.total(); n != 4 {
		t.Fatalf("next week: %d notifications", n)
	}
	// warn → error at once.
	w.backups.set(BackupState{Configured: true, LastSuccess: w.clock.now().Add(-3 * day), LastFailure: w.clock.now()})
	w.s.RunOnce(ctx)
	if n := w.total(); n != 6 {
		t.Fatalf("warn to error: %d notifications", n)
	}
	var kind, importance, url string
	if err := w.st.DB().QueryRow(`SELECT kind, importance, coalesce(url, '') FROM notifications ORDER BY seq DESC LIMIT 1`).Scan(&kind, &importance, &url); err != nil {
		t.Fatal(err)
	}
	if kind != "system.backup" || importance != "high" || url != Path {
		t.Fatalf("last notification: %s %s %s", kind, importance, url)
	}
	// Back to ok: nothing.
	w.backups.set(BackupState{Configured: true, LastSuccess: w.clock.now()})
	w.s.RunOnce(ctx)
	if n := w.total(); n != 6 {
		t.Fatalf("back to ok: %d notifications", n)
	}
}

// Refresh (the API) records events but never notifies.
func TestRefreshDoesNotNotify(t *testing.T) {
	w := newWorld(t)
	w.backups.set(BackupState{})
	if r := w.s.Refresh(context.Background()); find(r, CheckBackup).Code != CodeBackupMissing || len(r.Events) != 1 {
		t.Fatalf("refresh: %+v", r)
	}
	if n := w.total(); n != 0 {
		t.Fatalf("%d notifications", n)
	}
}

// Notifications per module carry the module ID in the key; two modules
// down are two notifications per admin.
func TestModuleNotifications(t *testing.T) {
	w := newWorld(t)
	w.mods.mods = []modules.Status{{ID: "chat", State: "exited"}, {ID: "imkerei", State: "dead"}}
	w.s.RunOnce(context.Background())
	if got := w.notes(); got[w.admins[0]] != 2 || got[w.admins[1]] != 2 {
		t.Fatalf("notifications: %v", got)
	}
	var keys []string
	rows, err := w.st.DB().Query(`SELECT key FROM notification_keys ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var k string
		_ = rows.Scan(&k)
		keys = append(keys, k)
	}
	want := []string{"system.modules.chat.error.2026-W47", "system.modules.imkerei.error.2026-W47"}
	if !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
}

// Acceptance 4: titles, texts, events and logs carry no host, path,
// account or member ID.
func TestNothingPersonalLeaks(t *testing.T) {
	w := newWorld(t)
	w.backups.set(BackupState{Configured: true, LastSuccess: t0.Add(-8 * day), LastFailure: t0, FailureCode: "/etc/vereinos/backup-recipients.txt"})
	w.disk = Usage{Total: 100 * gib, Free: 1 * gib, Avail: 1 * gib}
	w.mods.mods = []modules.Status{{ID: "chat", State: "exited"}}
	w.s.opts.Certs = func(context.Context) ([]certs.HostStatus, error) {
		return []certs.HostStatus{{Host: hostName, State: "paused", Reason: "dns_missing"}}, nil
	}
	r := w.s.RunOnce(context.Background())
	w.s.Record(AreaTransport, "structure_conflict")
	if r.Status != Error {
		t.Fatalf("status %s", r.Status)
	}
	var texts strings.Builder
	rows, err := w.st.DB().Query(`SELECT title, coalesce(text, ''), coalesce(url, ''), key FROM notifications JOIN notification_keys USING (source)`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	n := 0
	for rows.Next() {
		var a, b, c, d string
		if err := rows.Scan(&a, &b, &c, &d); err != nil {
			t.Fatal(err)
		}
		texts.WriteString(a + b + c + d)
		n++
	}
	if n == 0 {
		t.Fatal("no notifications")
	}
	ev, _ := json.Marshal(Encode(w.s.Report(context.Background())).Events)
	notes := texts.String()
	for _, secret := range []string{hostName, dataPath, "/etc/vereinos", "verein-geheim", w.admins[0], w.admins[1], w.other, w.member, "Erna", "Muster"} {
		for name, s := range map[string]string{"notifications": notes, "events": string(ev), "logs": w.logs.String()} {
			if strings.Contains(s, secret) {
				t.Errorf("%s contain %q", name, secret)
			}
		}
	}
	for _, want := range []string{"Modul chat", "module chat", "Störung bei Zertifikate"} {
		if !strings.Contains(notes, want) {
			t.Errorf("notifications lack %q: %s", want, notes)
		}
	}
	// The failure code with a path did not pass the positive list.
	if c := find(r, CheckBackup); c.Code != CodeBackupFailed || c.Detail["code"] != "" {
		t.Fatalf("backup check %+v", c)
	}
}

// Since stays while the state stays; a change of level starts it anew
// and records an event; a module that recovers is forgotten.
func TestSinceAndEvents(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	w.s.RunOnce(ctx)
	w.clock.add(15 * time.Minute)
	r := w.s.RunOnce(ctx)
	if c := find(r, CheckBackup); !c.Since.Equal(t0) || len(r.Events) != 0 {
		t.Fatalf("ok twice: %+v, events %v", c, r.Events)
	}
	w.mods.mods = []modules.Status{{ID: "chat", State: "exited"}}
	w.clock.add(15 * time.Minute)
	r = w.s.RunOnce(ctx)
	at := w.clock.now()
	if c := find(r, CheckModules); c.Level != Error || !c.Since.Equal(at) {
		t.Fatalf("module down: %+v", c)
	}
	if len(r.Events) != 1 || r.Events[0] != (Event{At: at, Area: CheckModules, Code: CodeModuleDown}) {
		t.Fatalf("events %+v", r.Events)
	}
	w.clock.add(15 * time.Minute)
	r = w.s.RunOnce(ctx)
	if c := find(r, CheckModules); !c.Since.Equal(at) || len(r.Events) != 1 {
		t.Fatalf("still down: %+v, events %v", c, r.Events)
	}
}

// Acceptance 6: a refusal of a transport lands in the error list with
// time and code; the list keeps at most MaxEvents, newest first.
func TestRecordRing(t *testing.T) {
	w := newWorld(t)
	w.s.Record(AreaTransport, "structure_conflict")
	r := w.s.Report(context.Background())
	if len(r.Events) != 1 || r.Events[0] != (Event{At: t0, Area: AreaTransport, Code: "structure_conflict"}) {
		t.Fatalf("events %+v", r.Events)
	}
	w.s.Record(AreaTransport, "Not A Code")
	w.s.Record("/etc", "structure_invalid")
	for i := range MaxEvents + 20 {
		w.clock.add(time.Second)
		w.s.Record(AreaTransport, fmt.Sprintf("code_%d", i))
	}
	r = w.s.Report(context.Background())
	if len(r.Events) != MaxEvents || r.Events[0].Code != fmt.Sprintf("code_%d", MaxEvents+19) || r.Events[MaxEvents-1].Code != "code_20" {
		t.Fatalf("%d events, first %+v, last %+v", len(r.Events), r.Events[0], r.Events[len(r.Events)-1])
	}
}

// countingBackups counts the runs.
type countingBackups struct {
	mu sync.Mutex
	n  int
}

func (c *countingBackups) BackupState(context.Context) (BackupState, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return BackupState{}, nil
}

func (c *countingBackups) runs() int { c.mu.Lock(); defer c.mu.Unlock(); return c.n }

// headerAuth: X-Test-Right names the right the caller holds, no header
// means no session.
type headerAuth struct{}

func (headerAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	h := r.Header.Get("X-Test-Right")
	switch {
	case h == "":
		return access.Principal{}, access.ErrUnauthenticated
	case h != string(right):
		return access.Principal{}, &access.ForbiddenError{Rights: []access.Right{right}}
	}
	return access.Principal{ID: "a"}, nil
}

// Acceptance 5: 401, 403, the JSON, and refresh=1 at most once a minute.
func TestHandler(t *testing.T) {
	c := &clock{t: t0}
	b := &countingBackups{}
	s, err := New(Options{Backup: b, TLSOff: true, Now: c.now})
	if err != nil {
		t.Fatal(err)
	}
	h, err := NewHandler(s, headerAuth{})
	if err != nil {
		t.Fatal(err)
	}
	get := func(target, right string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, target, nil)
		if right != "" {
			req.Header.Set("X-Test-Right", right)
		}
		h.ServeHTTP(rec, req)
		return rec
	}
	if rec := get(HealthPath, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("without session: %d", rec.Code)
	}
	if rec := get(HealthPath, "core.members.read"); rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), "core.system.read") {
		t.Fatalf("without right: %d %s", rec.Code, rec.Body)
	}
	if b.runs() != 0 {
		t.Fatalf("checked without the right: %d", b.runs())
	}
	rec := get(HealthPath, string(access.SystemRead))
	if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("with right: %d %v", rec.Code, rec.Header())
	}
	var body struct {
		Status    string    `json:"status"`
		CheckedAt time.Time `json:"checked_at"`
		Checks    []struct {
			ID     string            `json:"id"`
			Level  string            `json:"level"`
			Code   string            `json:"code"`
			Since  time.Time         `json:"since"`
			Detail map[string]string `json:"detail"`
		} `json:"checks"`
		Events []struct {
			At   time.Time `json:"at"`
			Area string    `json:"area"`
			Code string    `json:"code"`
		} `json:"events"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, ch := range body.Checks {
		ids = append(ids, ch.ID+":"+ch.Level+":"+ch.Code)
		if ch.Detail == nil || !ch.Since.Equal(t0) {
			t.Errorf("check %+v", ch)
		}
	}
	want := []string{"backup:warn:backup_missing", "tls:ok:tls_off", "disk:unknown:disk_unreadable", "modules:unknown:supervisor_off", "core_update:unknown:update_not_configured"}
	if body.Status != "warn" || !body.CheckedAt.Equal(t0) || !slices.Equal(ids, want) || len(body.Events) != 1 || body.Events[0].Code != CodeBackupMissing {
		t.Fatalf("body %+v", body)
	}
	if b.runs() != 1 {
		t.Fatalf("runs %d", b.runs())
	}
	// Without refresh the last report; with refresh only once a minute.
	get(HealthPath, string(access.SystemRead))
	get(HealthPath+"?refresh=1", string(access.SystemRead))
	c.add(59 * time.Second)
	get(HealthPath+"?refresh=1", string(access.SystemRead))
	if b.runs() != 1 {
		t.Fatalf("within 60 s: %d runs", b.runs())
	}
	c.add(time.Second)
	get(HealthPath+"?refresh=1", string(access.SystemRead))
	if b.runs() != 2 {
		t.Fatalf("after 60 s: %d runs", b.runs())
	}
}

// Acceptance 2: the source from the audit log gives the newest
// backup.create; a fake replaces it without further change.
func TestAuditBackups(t *testing.T) {
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: bytes.Repeat([]byte{0x5a}, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	src := AuditBackups{Log: log}
	ctx := context.Background()
	if got, err := src.BackupState(ctx); err != nil || got != (BackupState{}) {
		t.Fatalf("empty log: %+v, %v", got, err)
	}
	for _, e := range []audit.Entry{
		{Actor: audit.Actor{Type: audit.ActorSystem, ID: "cli"}, Action: ActionBackupCreate, Target: audit.Target{Type: "backup", ID: "core-1.tar.age"}},
		{Actor: audit.Actor{Type: audit.ActorSystem, ID: "cli"}, Action: "backup.restore", Target: audit.Target{Type: "backup", ID: "core-1.tar.age"}},
	} {
		if _, err := log.Append(ctx, e); err != nil {
			t.Fatal(err)
		}
	}
	got, err := src.BackupState(ctx)
	if err != nil || !got.Configured || time.Since(got.LastSuccess) > time.Minute || !got.LastFailure.IsZero() {
		t.Fatalf("after a backup: %+v, %v", got, err)
	}

	for _, tt := range []struct {
		name string
		src  BackupSource
		code string
	}{
		{"audit log", src, CodeOK},
		{"fake of K1", &fakeBackups{st: BackupState{Configured: true, LastSuccess: time.Now().Add(-time.Hour), LastFailure: time.Now(), FailureCode: "disk_full"}}, CodeBackupFailed},
	} {
		s, err := New(Options{Backup: tt.src})
		if err != nil {
			t.Fatal(err)
		}
		if c := find(s.RunOnce(ctx), CheckBackup); c.Code != tt.code {
			t.Errorf("%s: %+v", tt.name, c)
		}
	}
}

func TestKey(t *testing.T) {
	for _, tt := range []struct {
		c    Check
		at   time.Time
		want string
	}{
		{Check{ID: CheckBackup, Level: Warn}, t0, "system.backup.warn.2026-W47"},
		{Check{ID: CheckModules, Level: Error, Detail: map[string]string{"module": "chat"}}, t0, "system.modules.chat.error.2026-W47"},
		// 2027-01-01 belongs to ISO week 53 of 2026.
		{Check{ID: CheckDisk, Level: Error}, time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC), "system.disk.error.2026-W53"},
	} {
		if got := Key(tt.c, tt.at); got != tt.want {
			t.Errorf("Key = %q, want %q", got, tt.want)
		}
	}
}

// Every check and every code that can be warn or error has its texts in
// de and en.
func TestNotificationTexts(t *testing.T) {
	codes := []string{CodeBackupMissing, CodeBackupStale, CodeBackupFailed, CodeTLSPaused, CodeTLSExpiring, CodeDiskLow,
		CodeModuleDown, CodeModuleUpdate, CodeSupervisorDown, CodeUpdateAvailable}
	for _, lang := range notifyLangs {
		var keys []string
		for id := range kinds {
			keys = append(keys, "system.check."+id)
		}
		for _, c := range codes {
			keys = append(keys, "system.notify.text."+c)
		}
		keys = append(keys, "system.notify.title.warn", "system.notify.title.error")
		for _, k := range keys {
			if !i18n.Has(lang, k) {
				t.Errorf("%s: no text %s", lang, k)
			}
		}
	}
}

// ctxModules answers like its fake, but fails once its context has ended,
// as the supervisor client does.
type ctxModules struct{ *fakeModules }

func (c ctxModules) Modules(ctx context.Context) ([]modules.Status, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c.fakeModules.Modules(ctx)
}

// A client that goes away during "check now" does not turn the checks
// into false errors in the report and the error list.
func TestRefreshOutlivesTheClient(t *testing.T) {
	w := newWorld(t)
	w.s.opts.Modules = ctxModules{w.mods}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := w.s.Refresh(ctx)
	if c := find(r, CheckModules); c.Level != OK {
		t.Fatalf("modules %+v", c)
	}
	if len(r.Events) != 0 {
		t.Fatalf("events %+v", r.Events)
	}
}

// The log names only the kind of a failure, never the text of the
// source with its socket path or URL.
func TestLogsCarryNoErrorTexts(t *testing.T) {
	w := newWorld(t)
	w.mods.err = fmt.Errorf("modules: %w", &net.OpError{Op: "dial", Net: "unix", Addr: &net.UnixAddr{Name: "/run/vereinos-geheim/supervisor.sock"}, Err: syscall.ECONNREFUSED})
	w.s.opts.Certs = func(context.Context) ([]certs.HostStatus, error) {
		return nil, fmt.Errorf("certs: read https://%s/geheim: %w", hostName, context.DeadlineExceeded)
	}
	r := w.s.Refresh(context.Background())
	if find(r, CheckModules).Code != CodeSupervisorDown || find(r, CheckTLS).Code != CodeTLSUnreadable {
		t.Fatalf("report %+v", r.Checks)
	}
	logs := w.logs.String()
	for _, secret := range []string{"geheim", "supervisor.sock", hostName} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q: %s", secret, logs)
		}
	}
	for _, want := range []string{"err=unreachable", "err=timeout"} {
		if !strings.Contains(logs, want) {
			t.Errorf("logs lack %q: %s", want, logs)
		}
	}
}

// A statfs that hangs (a mount that does not answer) ends the disk check
// as unknown within the time limit instead of holding every later run.
func TestStatfsHangs(t *testing.T) {
	w := newWorld(t)
	release := make(chan struct{})
	defer close(release)
	w.s.opts.CheckTimeout = 20 * time.Millisecond
	w.s.opts.Statfs = func(string) (Usage, error) { <-release; return Usage{}, nil }
	done := make(chan Report, 1)
	go func() { done <- w.s.Refresh(context.Background()) }()
	select {
	case r := <-done:
		if c := find(r, CheckDisk); c.Level != Unknown || c.Code != CodeDiskUnreadable {
			t.Fatalf("disk %+v", c)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refresh hangs with statfs")
	}
}

func TestStatfsHangsOnlyOneCallPerPath(t *testing.T) {
	w := newWorld(t)
	release := make(chan struct{})
	w.s.opts.CheckTimeout = 20 * time.Millisecond
	var mu sync.Mutex
	calls := map[string]int{}
	w.s.opts.Statfs = func(p string) (Usage, error) {
		mu.Lock()
		calls[p]++
		mu.Unlock()
		<-release
		return Usage{Total: 100 * gib, Free: 50 * gib, Avail: 50 * gib}, nil
	}
	for range 3 {
		r := w.s.RunOnce(context.Background())
		if c := find(r, CheckDisk); c.Level != Unknown || c.Code != CodeDiskUnreadable {
			t.Fatalf("disk %+v", c)
		}
	}
	mu.Lock()
	got := maps.Clone(calls)
	mu.Unlock()
	if len(got) == 0 {
		t.Fatal("statfs never called")
	}
	for p, n := range got {
		if n != 1 {
			t.Errorf("statfs on %q called %d times, want 1", p, n)
		}
	}

	// Once the mount answers, the next run reads the disk again.
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		r := w.s.RunOnce(context.Background())
		if c := find(r, CheckDisk); c.Level == OK {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("disk stays unreadable after the mount answered")
		}
		time.Sleep(5 * time.Millisecond)
	}
}
