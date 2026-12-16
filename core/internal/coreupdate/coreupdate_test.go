package coreupdate_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/coreupdate"
	"github.com/vereinos/vereinos/core/internal/coreupdate/coreupdatetest"
	"github.com/vereinos/vereinos/core/internal/sshsig/sshsigtest"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const (
	from = "2026.11.1"
	to   = "2026.11.2"
)

var admin = audit.Actor{Type: audit.ActorUser, ID: "acc-1"}

type fixture struct {
	t    *testing.T
	rel  *coreupdatetest.Releases
	opts coreupdate.Options
	m    *coreupdate.Manager
	st   *store.Store
	now  time.Time
}

func newFixture(t *testing.T, change ...func(*coreupdate.Options)) *fixture {
	t.Helper()
	f := &fixture{t: t, rel: coreupdatetest.NewReleases(t, from, to), st: storetest.New(t), now: time.Date(2026, 11, 12, 10, 0, 0, 0, time.UTC)}
	log, err := audit.New(f.st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	f.opts = f.rel.Options(t)
	f.opts.Store, f.opts.Audit = f.st, log
	f.opts.Now = func() time.Time { return f.now }
	f.opts.BootID = func() string { return "boot-1" }
	for _, c := range change {
		c(&f.opts)
	}
	if f.m, err = coreupdate.New(f.opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(f.m.Close)
	return f
}

func (f *fixture) path(parts ...string) string {
	return filepath.Join(append([]string{f.opts.DataDir, updateproto.RequestDir}, parts...)...)
}

// waitPhase asks for the status until it has phase.
func (f *fixture) waitPhase(phase string) coreupdate.Status {
	f.t.Helper()
	for range 500 {
		st, err := f.m.Status(context.Background())
		if err != nil {
			f.t.Fatal(err)
		}
		if st.Phase == phase {
			return st
		}
		time.Sleep(5 * time.Millisecond)
	}
	f.t.Fatalf("phase %q never came", phase)
	return coreupdate.Status{}
}

func (f *fixture) auditActions() []string {
	f.t.Helper()
	rows, err := f.st.DB().Query(`SELECT action || ' ' || target_type || '/' || target_id || ' ' || details FROM audit_log ORDER BY seq`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		_ = rows.Scan(&s)
		out = append(out, s)
	}
	return out
}

func (f *fixture) rows() int {
	var n int
	if err := f.st.DB().QueryRow(`SELECT count(*) FROM core_updates`).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// A request checks both signatures, records the request, downloads both
// packages and writes request.json; a second one is refused meanwhile.
func TestRequest(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id, err := f.m.Request(ctx, admin, from, to)
	if err != nil || !updateproto.ValidID(id) {
		t.Fatalf("Request = %q, %v", id, err)
	}
	st := f.waitPhase(coreupdate.PhaseRequested)
	if st.Update == nil || st.Update.ID != id || st.Update.From != from || st.Update.To != to || st.Update.Outcome != "" || !st.NoBackupRecipients || !st.Available ||
		st.Source != f.opts.ReleaseURL || st.Source == "" {
		t.Fatalf("status %+v %+v", st, st.Update)
	}
	data, err := os.ReadFile(f.path(updateproto.RequestFile))
	if err != nil {
		t.Fatal(err)
	}
	var req updateproto.Request
	if err := json.Unmarshal(data, &req); err != nil || req != (updateproto.Request{ID: id, From: from, To: to, Arch: coreupdatetest.Arch}) {
		t.Fatalf("request.json %s", data)
	}
	for _, v := range []string{from, to} {
		got, err := os.ReadFile(f.path(v, updateproto.DebName(v, coreupdatetest.Arch)))
		if err != nil || !bytes.Equal(got, coreupdatetest.Deb(v)) {
			t.Fatalf("package %s: %v", v, err)
		}
		for _, name := range []string{updateproto.SumsFile, updateproto.SigFile} {
			if !exists(f.path(v, name)) {
				t.Errorf("%s/%s missing", v, name)
			}
		}
	}
	if fi, err := os.Stat(f.path(updateproto.RequestFile)); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("request.json: %v %v", fi.Mode(), err)
	}
	if got := f.auditActions(); len(got) != 1 || got[0] != `core_update.request core_update/`+id+` {"from":"`+from+`","to":"`+to+`"}` {
		t.Fatalf("audit %q", got)
	}
	if _, err := f.m.Request(ctx, admin, from, to); !errors.Is(err, coreupdate.ErrRunning) {
		t.Fatalf("second request: %v", err)
	}
}

// Every refusal before the request is recorded leaves nothing behind: no
// row, no audit entry, no request.json.
func TestRequestRefused(t *testing.T) {
	foreign, _ := sshsigtest.NewKey(t)
	cases := []struct {
		name   string
		change func(*coreupdate.Options)
		setup  func(*coreupdatetest.Releases)
		from   string
		want   error
	}{
		{"foreign key", nil, func(r *coreupdatetest.Releases) { r.Put(t, to, foreign, updateproto.Namespace) }, from, coreupdate.ErrSignature},
		{"catalog namespace", nil, func(r *coreupdatetest.Releases) { r.Put(t, to, r.Key, "vereinos-catalog") }, from, coreupdate.ErrSignature},
		{"rollback release with a foreign key", nil, func(r *coreupdatetest.Releases) { r.Put(t, from, foreign, updateproto.Namespace) }, from, coreupdate.ErrSignature},
		{"no SHA256SUMS", nil, func(r *coreupdatetest.Releases) { r.Set("/v"+to+"/SHA256SUMS", nil) }, from, coreupdate.ErrReleaseUnavailable},
		{"no rollback release", nil, func(r *coreupdatetest.Releases) { r.Set("/v"+from+"/SHA256SUMS.sig", nil) }, from, coreupdate.ErrReleaseUnavailable},
		{"no package for this architecture", func(o *coreupdate.Options) { o.Arch = "arm64" }, nil, from, coreupdate.ErrReleaseUnavailable},
		{"not newer", nil, nil, to, coreupdate.ErrReleaseUnavailable},
		{"development version", nil, nil, "dev+abc1234", coreupdate.ErrReleaseUnavailable},
		{"no vos-upgrade", func(o *coreupdate.Options) { o.Updater = filepath.Join(o.StateDir, "none") }, nil, from, coreupdate.ErrUpdaterMissing},
		{"another data directory", func(o *coreupdate.Options) { o.PackageDataDir = "/var/lib/vereinos" }, nil, from, coreupdate.ErrUpdaterMissing},
		{"http release_url", func(o *coreupdate.Options) { o.ReleaseURL = strings.Replace(o.ReleaseURL, "https://", "http://", 1) }, nil, from, coreupdate.ErrReleaseUnavailable},
		{"no allowed_signers", func(o *coreupdate.Options) { o.Signers = filepath.Join(o.StateDir, "none") }, nil, from, coreupdate.ErrSignature},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var change []func(*coreupdate.Options)
			if tc.change != nil {
				change = append(change, tc.change)
			}
			f := newFixture(t, change...)
			if tc.setup != nil {
				tc.setup(f.rel)
			}
			if _, err := f.m.Request(context.Background(), admin, tc.from, to); !errors.Is(err, tc.want) {
				t.Fatalf("Request: %v, want %v", err, tc.want)
			}
			if f.rows() != 0 || len(f.auditActions()) != 0 || exists(f.path(updateproto.RequestFile)) || exists(f.path(to)) {
				t.Fatal("the refused request left something behind")
			}
		})
	}
}

// A package that does not match SHA256SUMS or is missing ends the update
// as refused, without request.json.
func TestDownloadFails(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*coreupdatetest.Releases)
		code  string
	}{
		{"changed package", func(r *coreupdatetest.Releases) {
			r.Set("/v"+to+"/"+updateproto.DebName(to, coreupdatetest.Arch), []byte("evil"))
		}, updateproto.CodeChecksumMismatch},
		{"missing package", func(r *coreupdatetest.Releases) {
			r.Set("/v"+from+"/"+updateproto.DebName(from, coreupdatetest.Arch), nil)
		}, coreupdate.CodeReleaseUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			tc.setup(f.rel)
			id, err := f.m.Request(context.Background(), admin, from, to)
			if err != nil {
				t.Fatal(err)
			}
			st := f.waitPhase(coreupdate.PhaseFinished)
			if u := st.Update; u.ID != id || u.Outcome != updateproto.OutcomeRefused || u.Code != tc.code || u.Step != coreupdate.StepDownload {
				t.Fatalf("update %+v", u)
			}
			if exists(f.path(updateproto.RequestFile)) || exists(f.path(to)) || exists(f.path(from)) {
				t.Fatal("files stayed")
			}
			if got := f.auditActions(); len(got) != 2 || !strings.HasPrefix(got[1], "core_update.finished core_update/"+id) {
				t.Fatalf("audit %q", got)
			}
		})
	}
}

func (f *fixture) writeState(name string, v any) {
	f.t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.opts.StateDir, name), data, 0o640); err != nil {
		f.t.Fatal(err)
	}
}

// requested records a request and lets "vos-upgrade" take request.json.
func (f *fixture) requested() string {
	f.t.Helper()
	id, err := f.m.Request(context.Background(), admin, from, to)
	if err != nil {
		f.t.Fatal(err)
	}
	f.waitPhase(coreupdate.PhaseRequested)
	if err := os.Remove(f.path(updateproto.RequestFile)); err != nil {
		f.t.Fatal(err)
	}
	return id
}

// While vos-upgrade runs, state.json tells the step; result.json ends the
// update once, with core_update.finished and its log; Ack confirms it.
func TestRunningAndResult(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.requested()
	f.writeState(updateproto.StateFile, updateproto.State{ID: id, From: from, To: to, Arch: coreupdatetest.Arch, Phase: updateproto.PhaseHealth,
		UpdatedAt: f.now.Format(time.RFC3339), BootID: "boot-1"})
	if st := f.waitPhase(coreupdate.PhaseRunning); st.Step != updateproto.PhaseHealth {
		t.Fatalf("step %q", st.Step)
	}
	if _, err := f.m.Request(ctx, admin, from, to); !errors.Is(err, coreupdate.ErrRunning) {
		t.Fatalf("request while running: %v", err)
	}
	if err := os.MkdirAll(filepath.Join(f.opts.StateDir, updateproto.LogDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.opts.StateDir, updateproto.LogDir, id+".log"), []byte("health: vos-core failed\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	f.writeState(updateproto.ResultFile, updateproto.Result{ID: id, From: from, To: to, Outcome: updateproto.OutcomeRolledBack,
		Code: updateproto.CodeCoreFailed, Step: "health", StartedAt: f.now.Format(time.RFC3339), FinishedAt: f.now.Add(time.Minute).Format(time.RFC3339), Replays: 2})
	if err := os.Remove(filepath.Join(f.opts.StateDir, updateproto.StateFile)); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		st, err := f.m.Status(ctx)
		if err != nil {
			t.Fatal(err)
		}
		u := st.Update
		if st.Phase != coreupdate.PhaseFinished || u.Outcome != updateproto.OutcomeRolledBack || u.Code != updateproto.CodeCoreFailed || u.Replays != 2 ||
			u.FinishedAt != "2026-11-12T10:01:00Z" || st.Log != "health: vos-core failed\n" {
			t.Fatalf("status %+v %+v", st, u)
		}
	}
	got := f.auditActions()
	if len(got) != 2 || got[1] != `core_update.finished core_update/`+id+` {"code":"core_failed","from":"`+from+`","outcome":"rolled_back","replays":"2","step":"health","to":"`+to+`"}` {
		t.Fatalf("audit %q", got)
	}
	if exists(f.path(to)) || exists(f.path(from)) {
		t.Error("the downloads stayed after the end")
	}
	for range 2 {
		if err := f.m.Ack(ctx, admin, id); err != nil {
			t.Fatal(err)
		}
	}
	if st, _ := f.m.Status(ctx); st.Update.AcknowledgedAt != f.now.Format(time.RFC3339) {
		t.Fatalf("acknowledged %q", st.Update.AcknowledgedAt)
	}
	// Only the first confirmation is recorded, with the account and no more than the outcome.
	got = f.auditActions()
	if len(got) != 3 || got[2] != `core_update.ack core_update/`+id+` {"outcome":"rolled_back"}` {
		t.Fatalf("audit after ack %q", got)
	}
	var actor string
	if err := f.st.DB().QueryRow(`SELECT actor_type || '/' || actor_id FROM audit_log WHERE action = ?`, coreupdate.ActionAck).Scan(&actor); err != nil || actor != "user/acc-1" {
		t.Fatalf("actor of the ack %q: %v", actor, err)
	}
	if err := f.m.Ack(ctx, admin, "ffffffffffffffff"); !errors.Is(err, coreupdate.ErrNotFound) {
		t.Fatalf("Ack unknown: %v", err)
	}
	// A new update may start.
	if _, err := f.m.Request(ctx, admin, from, to); err != nil {
		t.Fatalf("request after the end: %v", err)
	}
}

// A result the core has no row for (a rollback to a snapshot without
// it) is added.
func TestIngestUnknown(t *testing.T) {
	f := newFixture(t)
	f.writeState(updateproto.ResultFile, updateproto.Result{ID: "00000000000000aa", From: from, To: to, Outcome: updateproto.OutcomeUpdated,
		Step: "done", StartedAt: "2026-11-12T09:00:00Z", FinishedAt: "2026-11-12T09:05:00Z", Replays: -1})
	if err := f.m.Ingest(context.Background()); err != nil {
		t.Fatal(err)
	}
	st, err := f.m.Status(context.Background())
	if err != nil || st.Phase != coreupdate.PhaseFinished || st.Update.RequestedAt != "2026-11-12T09:00:00Z" || st.Update.Outcome != updateproto.OutcomeUpdated {
		t.Fatalf("status %+v %v", st, err)
	}
	f.writeState(updateproto.ResultFile, map[string]any{"id": "00000000000000ab", "outcome": "pwned", "code": "x", "step": "y", "replays": -1})
	if err := f.m.Ingest(context.Background()); err == nil {
		t.Fatal("an invalid result was taken")
	}
}

// An update whose download or run got lost (the core restarted during the
// download, vos-upgrade stopped before it changed anything, a state of an
// earlier boot) ends as refused, interrupted.
func TestLost(t *testing.T) {
	for _, tc := range []struct {
		name  string
		state *updateproto.State
	}{
		{"no trace", nil},
		{"state of an earlier boot", &updateproto.State{Phase: updateproto.PhaseChecking, BootID: "boot-0"}},
		{"old state", &updateproto.State{Phase: updateproto.PhaseChecking, BootID: "boot-1", UpdatedAt: "2026-11-12T05:00:00Z"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			id := f.requested()
			if tc.state != nil {
				s := *tc.state
				s.ID, s.From, s.To, s.Arch = id, from, to, coreupdatetest.Arch
				f.writeState(updateproto.StateFile, s)
			}
			st, err := f.m.Status(context.Background())
			if err != nil || st.Phase != coreupdate.PhaseFinished || st.Update.Outcome != updateproto.OutcomeRefused || st.Update.Code != updateproto.CodeInterrupted {
				t.Fatalf("status %+v %+v %v", st, st.Update, err)
			}
		})
	}
	// Without its own boot ID (vos-core.service hides /proc/sys) a fresh
	// state of vos-upgrade counts.
	f := newFixture(t, func(o *coreupdate.Options) { o.BootID = func() string { return "" } })
	id := f.requested()
	f.writeState(updateproto.StateFile, updateproto.State{ID: id, From: from, To: to, Arch: coreupdatetest.Arch, Phase: updateproto.PhaseChecking,
		BootID: "boot-1", UpdatedAt: f.now.Format(time.RFC3339)})
	if st, _ := f.m.Status(context.Background()); st.Phase != coreupdate.PhaseRunning {
		t.Fatalf("phase without own boot ID %q", st.Phase)
	}
	// With inflight, vos-upgrade goes back after the restart: still running.
	f = newFixture(t)
	id = f.requested()
	f.writeState(updateproto.StateFile, updateproto.State{ID: id, From: from, To: to, Arch: coreupdatetest.Arch, Phase: updateproto.PhaseHealth, BootID: "boot-0"})
	f.writeState(updateproto.InflightFile, nil)
	if st, _ := f.m.Status(context.Background()); st.Phase != coreupdate.PhaseRunning {
		t.Fatalf("phase %q", st.Phase)
	}
}

func TestWriteStarted(t *testing.T) {
	f := newFixture(t)
	if err := f.m.WriteStarted(to); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(f.path(updateproto.StartedFile))
	var s updateproto.Started
	if err != nil || json.Unmarshal(data, &s) != nil || s.Version != to || s.StartedAt != "2026-11-12T10:00:00Z" {
		t.Fatalf("started.json %s %v", data, err)
	}
}

// before-rollback-* goes after 7 days; other directories stay.
func TestPurgeBeforeRollback(t *testing.T) {
	f := newFixture(t)
	for _, d := range []string{"before-rollback-20261104T095959Z", "before-rollback-20261105T100001Z", "before-rollback-20261101T000000Z-abc", "before-restore-20260101T000000Z", "inbox"} {
		if err := os.MkdirAll(filepath.Join(f.opts.DataDir, d, "x"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	n, err := f.m.PurgeBeforeRollback(context.Background())
	if err != nil || n != 2 {
		t.Fatalf("purged %d, %v", n, err)
	}
	entries, _ := os.ReadDir(f.opts.DataDir)
	var left []string
	for _, e := range entries {
		left = append(left, e.Name())
	}
	if want := []string{"before-restore-20260101T000000Z", "before-rollback-20261105T100001Z", "inbox"}; !slices.Equal(left, want) {
		t.Fatalf("left %q, want %q", left, want)
	}
}

// The copy of core.db an update left goes after 7 days, but never while
// an update runs.
func TestPurgeSnapshot(t *testing.T) {
	cases := []struct {
		name    string
		created string
		running string // a file of a running update
		purged  bool
	}{
		{"older than 7 days", "2026-11-05T09:59:59Z", "", true},
		{"7 days old", "2026-11-05T10:00:00Z", "", false},
		{"younger", "2026-11-12T09:00:00Z", "", false},
		{"no snapshot.json, old folder", "", "", true},
		{"request.json", "2026-11-01T00:00:00Z", "request", false},
		{"state.json", "2026-11-01T00:00:00Z", updateproto.StateFile, false},
		{"inflight", "2026-11-01T00:00:00Z", updateproto.InflightFile, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			dir := filepath.Join(f.opts.DataDir, updateproto.SnapshotDir)
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "core.db"), []byte("SQLite format 3"), 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.created != "" {
				meta, _ := json.Marshal(updateproto.SnapshotInfo{CreatedAt: tc.created})
				if err := os.WriteFile(filepath.Join(dir, updateproto.SnapshotMeta), meta, 0o600); err != nil {
					t.Fatal(err)
				}
			} else {
				old := f.now.Add(-8 * 24 * time.Hour)
				if err := os.Chtimes(dir, old, old); err != nil {
					t.Fatal(err)
				}
			}
			switch tc.running {
			case "":
			case "request":
				if err := os.MkdirAll(f.path(), 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(f.path(updateproto.RequestFile), []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
			default:
				if err := os.MkdirAll(f.opts.StateDir, 0o750); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(f.opts.StateDir, tc.running), []byte("{}"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			purged, err := f.m.PurgeSnapshot(context.Background())
			if err != nil || purged != tc.purged {
				t.Fatalf("purged %v, %v; want %v", purged, err, tc.purged)
			}
			if _, err := os.Stat(dir); (err == nil) == tc.purged {
				t.Fatalf("snapshot exists: %v", err == nil)
			}
		})
	}
	f := newFixture(t)
	if purged, err := f.m.PurgeSnapshot(context.Background()); purged || err != nil {
		t.Fatalf("without a snapshot: %v, %v", purged, err)
	}
}

// The fetcher takes https only, also after a redirect, and no more than
// the limit.
func TestHTTPSFetcher(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/to-http":
			http.Redirect(w, r, "http://example.invalid/x", http.StatusFound)
		case "/redirect":
			http.Redirect(w, r, "/file", http.StatusFound)
		case "/file":
			_, _ = w.Write([]byte("0123456789"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	fetch := coreupdate.HTTPSFetcher(srv.Client())
	ctx := context.Background()
	for _, tc := range []struct {
		url   string
		limit int64
		ok    bool
	}{
		{srv.URL + "/redirect", 10, true},
		{srv.URL + "/file", 9, false},
		{srv.URL + "/to-http", 10, false},
		{srv.URL + "/missing", 10, false},
		{strings.Replace(srv.URL, "https", "http", 1) + "/file", 10, false},
	} {
		var b bytes.Buffer
		sum, err := fetch(ctx, tc.url, &b, tc.limit)
		if tc.ok != (err == nil) || tc.ok && (b.String() != "0123456789" || sum != "84d89877f0d4041efb6bf91a16f0248f2fd573e6af05c19f96bedb9f882f7882") {
			t.Errorf("%s: %q %q %v", tc.url, b.String(), sum, err)
		}
	}
}
