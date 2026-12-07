package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

// testNow is the clock of runMain.
var testNow = time.Date(2026, 10, 23, 12, 0, 0, 0, time.FixedZone("CEST", 2*3600))

// assertRollbackMarker checks rollback.json of module imkerei after a
// succeeded update from 2026.10.0 to newVersion with a snapshot of kind
// ("" without database): mode 0600, versions, digests, times and nothing
// but these fields.
func assertRollbackMarker(t *testing.T, e *updateEnv, kind string) {
	t.Helper()
	path := rollbackMarkerPath(e.dir, "imkerei")
	fi, err := os.Stat(path)
	if err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("rollback.json: %v %v", fi, err)
	}
	data, _ := os.ReadFile(path)
	var fields map[string]any
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	allowed := []string{"id", "from", "to", "from_digest", "to_digest", "database", "backup", "snapshot", "snapshot_sha256", "started_at", "expires_at"}
	for k := range fields {
		if !slices.Contains(allowed, k) {
			t.Fatalf("rollback.json has the field %q", k)
		}
	}
	if bytes.Contains(data, []byte(fakeDump)) || bytes.Contains(data, []byte("password")) {
		t.Fatalf("rollback.json holds data:\n%s", data)
	}
	r, err := readRollbackMarker(e.dir, "imkerei")
	if err != nil || r == nil {
		t.Fatalf("rollback.json %v", err)
	}
	if r.From != "2026.10.0" || r.To != newVersion || r.FromDigest != testDigest || r.ToDigest != otherDigest || r.Snapshot != kind ||
		!r.ExpiresAt.Equal(testNow.Add(rollbackWindow)) || !r.StartedAt.Equal(testNow) {
		t.Fatalf("rollback.json %+v", r)
	}
	if (kind == snapshotVolume) != (r.SnapshotSHA256 != "") {
		t.Fatalf("checksum %q for snapshot %q", r.SnapshotSHA256, kind)
	}
	if kind == snapshotVolume && r.SnapshotSHA256 != fileSHA256(t, snapshotFile(e.dir, "imkerei")) {
		t.Fatal("checksum is not that of the snapshot")
	}
}

// updated is module imkerei (installed) updated to newVersion, with its
// fake database (nil without postgres).
func updated(t *testing.T, installed func(t *testing.T) []byte) (*updateEnv, *fakePG) {
	t.Helper()
	raw := installed(t)
	e := newUpdateEnv(t, raw)
	e.offer(t, withVersion(raw, newVersion), otherDigest)
	var pg *fakePG
	if parseManifest(t, raw).Database == "postgres" {
		pg = newFakePG(e.d)
	}
	if r := e.update(t); r.code != 0 || !strings.Contains(r.stdout, "update imkerei --rollback --yes takes it back to 2026.10.0") {
		t.Fatalf("update: %d %s %s", r.code, r.stdout, r.stderr)
	}
	e.d.seq, e.d.copied, e.d.pulls = nil, nil, nil
	return e, pg
}

// Acceptance 1: a succeeded update keeps snapshot, previous/ and
// rollback.json.
func TestUpdateKeepsWayBack(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		kind      string
	}{
		{"sqlite", imkerei, snapshotVolume},
		{"postgres", imkereiPG, snapshotDatabase},
		{"without database", noDatabase, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e, pg := updated(t, tc.installed)
			assertRollbackMarker(t, e, tc.kind)
			if prev, err := readState(previousDir(e.dir, "imkerei")); err != nil || prev.Version != "2026.10.0" {
				t.Fatalf("previous/ %+v %v", prev, err)
			}
			if exists(snapshotDir(e.dir, "imkerei")) != (tc.kind == snapshotVolume) {
				t.Fatal("snapshot/ not as expected")
			}
			if pg != nil && pg.databases()["imkerei_preupdate"] != "v1" {
				t.Fatalf("databases %v", pg.databases())
			}
		})
	}
}

// setExpiry moves expires_at of rollback.json of imkerei to at.
func setExpiry(t *testing.T, dir string, at time.Time) {
	t.Helper()
	r, err := readRollbackMarker(dir, "imkerei")
	if err != nil || r == nil {
		t.Fatalf("rollback.json %v", err)
	}
	r.ExpiresAt = at.UTC()
	if err := writeRollbackMarker(dir, *r); err != nil {
		t.Fatal(err)
	}
}

// Acceptance 2: once expired, backup create (also --all), the start of
// serve, the next update and remove delete snapshot and rollback.json;
// before, they leave both (remove takes the module, so it is only run
// expired).
func TestWayBackExpires(t *testing.T) {
	type trigger struct {
		name string
		run  func(t *testing.T, e *updateEnv)
	}
	triggers := []trigger{
		{"backup create", func(t *testing.T, e *updateEnv) {
			if r := runMain(t, e.d, "backup", "create", "imkerei", "--dir", e.dir, "--out-dir", privateDir(t), "--recipients", e.recipients); r.code != 0 {
				t.Fatalf("backup: %d %s", r.code, r.stderr)
			}
		}},
		{"backup create --all", func(t *testing.T, e *updateEnv) {
			if r := runMain(t, e.d, "backup", "create", "--all", "--dir", e.dir, "--out-dir", privateDir(t), "--recipients", e.recipients); r.code != 0 {
				t.Fatalf("backup: %d %s", r.code, r.stderr)
			}
		}},
		{"serve", func(t *testing.T, e *updateEnv) {
			env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: func() time.Time { return testNow },
				WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond}
			removeExpiredSnapshots(context.Background(), env, e.dir, slog.New(slog.DiscardHandler))
		}},
		{"update", func(t *testing.T, e *updateEnv) {
			// Nothing newer in the catalog: up to date.
			if r := e.update(t); r.code != 0 || !strings.Contains(r.stdout, "is up to date") {
				t.Fatalf("update: %d %s %s", r.code, r.stdout, r.stderr)
			}
		}},
		{"remove", func(t *testing.T, e *updateEnv) {
			if r := runMain(t, e.d, "remove", "imkerei", "--dir", e.dir, "--ingress-dir", e.ingress); r.code != 0 {
				t.Fatalf("remove: %d %s", r.code, r.stderr)
			}
		}},
	}
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG} {
		db := parseManifest(t, installed(t)).Database
		for _, tr := range triggers {
			for _, expired := range []bool{false, true} {
				if tr.name == "remove" && !expired {
					continue
				}
				name := db + ", " + tr.name + ", before expiry"
				if expired {
					name = db + ", " + tr.name + ", expired"
				}
				t.Run(name, func(t *testing.T) {
					e, pg := updated(t, installed)
					at := testNow.Add(time.Hour)
					if expired {
						at = testNow.Add(-time.Second)
					}
					setExpiry(t, e.dir, at)
					tr.run(t, e)
					kept := !expired
					if exists(rollbackMarkerPath(e.dir, "imkerei")) != kept {
						t.Fatalf("rollback.json kept %v, want %v", !kept, kept)
					}
					if db == "sqlite" && exists(snapshotDir(e.dir, "imkerei")) != kept {
						t.Fatalf("snapshot kept %v, want %v", !kept, kept)
					}
					if pg != nil {
						if _, ok := pg.databases()["imkerei_preupdate"]; ok != kept {
							t.Fatalf("databases %v, want the snapshot %v", pg.databases(), kept)
						}
					}
				})
			}
		}
	}
}

// Acceptance 3: the field rollback of GET /v1/modules and
// GET /v1/modules/{id}/previous.
func TestRollbackStatus(t *testing.T) {
	log := slog.New(slog.DiscardHandler)
	previous := func(e *updateEnv) *httptest.ResponseRecorder {
		h := &jobsHandler{dir: e.dir, env: Env{Now: func() time.Time { return testNow }}, log: log}
		rec := httptest.NewRecorder()
		h.previousManifest(rec, "imkerei")
		return rec
	}
	cases := []struct {
		name  string
		setup func(t *testing.T) *updateEnv
		want  *ModuleRollback
	}{
		{"completed with data", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			&ModuleRollback{Kind: RollbackCompleted, Version: "2026.10.0", WithData: true, Since: "2026-10-23T10:00:00Z", Until: "2026-10-30T10:00:00Z"}},
		{"completed without database", func(t *testing.T) *updateEnv { e, _ := updated(t, noDatabase); return e },
			&ModuleRollback{Kind: RollbackCompleted, Version: "2026.10.0", Since: "2026-10-23T10:00:00Z", Until: "2026-10-30T10:00:00Z"}},
		{"interrupted", func(t *testing.T) *updateEnv {
			raw := imkerei(t)
			e := newUpdateEnv(t, raw)
			interrupt(t, e, raw, filepath.Join(e.out, "imkerei.age"))
			return e
		}, &ModuleRollback{Kind: RollbackInterrupted, Version: "2026.10.0", WithData: true, Since: "2026-10-23T10:00:00Z"}},
		{"none", func(t *testing.T) *updateEnv { return newUpdateEnv(t, imkerei(t)) }, nil},
		{"expired", func(t *testing.T) *updateEnv {
			e, _ := updated(t, imkerei)
			setExpiry(t, e.dir, testNow)
			return e
		}, nil},
		{"previous/ of another version", func(t *testing.T) *updateEnv {
			e, _ := updated(t, imkerei)
			r, _ := readRollbackMarker(e.dir, "imkerei")
			r.From = "2026.9.0"
			if err := writeRollbackMarker(e.dir, *r); err != nil {
				t.Fatal(err)
			}
			return e
		}, nil},
		{"restore pending", func(t *testing.T) *updateEnv {
			raw := imkerei(t)
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: "restarting"}
			loseSnapshot(e.d, e.dir)
			if r := e.update(t); r.code != 1 {
				t.Fatalf("update: %d %s", r.code, r.stderr)
			}
			return e
		}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.setup(t)
			mods, _, err := collect(context.Background(), e.d, e.dir, false, testNow, log)
			if err != nil || len(mods) != 1 {
				t.Fatalf("collect %v %v", mods, err)
			}
			got := mods[0].Rollback
			if tc.want != nil && tc.want.Kind == RollbackInterrupted {
				// interrupt marks the start with the real clock.
				mk, _ := readUpdateMarker(e.dir, "imkerei")
				tc.want.Since = mk.StartedAt.UTC().Format(time.RFC3339)
			}
			if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
				t.Fatalf("rollback %+v, want %+v", got, tc.want)
			}
			body, _ := json.Marshal(mods[0])
			if !bytes.Contains(body, []byte(`"rollback":`)) {
				t.Fatalf("no field rollback: %s", body)
			}
			rec := previous(e)
			if tc.want == nil {
				if rec.Code != http.StatusNotFound || errorOf(t, rec) != CodeNoRollback {
					t.Fatalf("previous: %d %s", rec.Code, rec.Body)
				}
				return
			}
			raw, _ := os.ReadFile(filepath.Join(previousDir(e.dir, "imkerei"), manifestName))
			var res struct{ Manifest json.RawMessage }
			if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &res) != nil || !bytes.Equal(res.Manifest, bytes.TrimSpace(raw)) {
				t.Fatalf("previous: %d %s", rec.Code, rec.Body)
			}
		})
	}
}

// rollbackHandler serves jobs on the state directory of e with a catalog
// at catalog, which a rollback never reads.
func rollbackHandler(e *updateEnv, catalog string) *jobsHandler {
	log := slog.New(slog.DiscardHandler)
	env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: func() time.Time { return testNow },
		WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond, SettleTime: 20 * time.Millisecond}
	return &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, dir: e.dir,
		catalog: catalogSource{dir: catalog}, recipients: e.recipients, env: env, log: log}
}

// runJob posts body to h, expects 202 and waits for the job.
func runJob(t *testing.T, h *jobsHandler, body string) Job {
	t.Helper()
	rec := post(h, body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
	}
	h.runner.wait()
	return h.runner.list()[0]
}

const rollbackBody = `{"action":"rollback","module":"imkerei","version":"2026.10.0"}`

// assertBackAtOld checks that module imkerei runs 2026.10.0 with the
// digest and files of previous/, and that no mark and no snapshot stay.
func assertBackAtOld(t *testing.T, e *updateEnv, pg *fakePG) {
	t.Helper()
	st, err := readState(moduleDir(e.dir, "imkerei"))
	if err != nil || st.Version != "2026.10.0" || st.Digest != testDigest {
		t.Fatalf("state %+v %v", st, err)
	}
	for _, name := range previousFiles {
		a, _ := os.ReadFile(filepath.Join(moduleDir(e.dir, "imkerei"), name))
		b, _ := os.ReadFile(filepath.Join(previousDir(e.dir, "imkerei"), name))
		if !bytes.Equal(a, b) {
			t.Fatalf("%s is not that of previous/", name)
		}
	}
	for _, p := range []string{updateMarkerPath(e.dir, "imkerei"), rollbackMarkerPath(e.dir, "imkerei"), snapshotDir(e.dir, "imkerei")} {
		if exists(p) {
			t.Fatalf("%s stays", p)
		}
	}
	if pg != nil {
		if got := pg.databases(); len(got) != 1 || got["imkerei"] != "v1" || pg.owner("imkerei") != "imkerei" {
			t.Fatalf("databases %v, owner %q", got, pg.owner("imkerei"))
		}
	}
	if !slices.Contains(e.d.seq, "up") {
		t.Fatalf("not started: %q", e.d.seq)
	}
	if rollbackStatus(e.dir, "imkerei", testNow) != nil {
		t.Fatal("a way back is left")
	}
}

// Acceptance 4 and 6: the job rollback of a completed update, without the
// catalog (here none at all: as after the publisher was revoked).
func TestRollbackJobCompleted(t *testing.T) {
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG, noDatabase} {
		db := parseManifest(t, installed(t)).Database
		t.Run(db, func(t *testing.T) {
			e, pg := updated(t, installed)
			snapshot, _ := os.ReadFile(snapshotFile(e.dir, "imkerei"))
			if pg != nil {
				// Written by the new version after the update.
				pg.set("imkerei", "v2")
			}
			h := rollbackHandler(e, filepath.Join(t.TempDir(), "no-catalog"))
			j := runJob(t, h, rollbackBody)
			if j.State != JobSucceeded || j.Action != ActionRollback || j.Module != "imkerei" {
				t.Fatalf("job %+v", j)
			}
			assertBackAtOld(t, e, pg)
			if db == "sqlite" && (len(snapshot) == 0 || !bytes.Equal(e.d.copied, snapshot)) {
				t.Fatalf("volume filled with %d bytes, snapshot %d", len(e.d.copied), len(snapshot))
			}
			if len(e.d.pulls) != 0 {
				t.Fatalf("pulled %q", e.d.pulls)
			}
		})
	}
}

// Acceptance 6: the core cannot choose the version.
func TestRollbackJobRefused(t *testing.T) {
	cases := []struct {
		name   string
		setup  func(t *testing.T) *updateEnv
		body   string
		status int
		code   string
	}{
		{"other version", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei","version":"2026.9.0"}`, http.StatusConflict, CodeRollbackDiffers},
		{"the installed version", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei","version":"2026.11.0"}`, http.StatusConflict, CodeRollbackDiffers},
		{"no way back", func(t *testing.T) *updateEnv { return newUpdateEnv(t, imkerei(t)) },
			rollbackBody, http.StatusConflict, CodeNoRollback},
		{"expired", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); setExpiry(t, e.dir, testNow); return e },
			rollbackBody, http.StatusConflict, CodeNoRollback},
		{"unknown field", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei","version":"2026.10.0","digest":"x"}`, http.StatusBadRequest, "invalid_request"},
		{"manifest hash", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei","version":"2026.10.0","manifest_sha256":"` + strings.Repeat("0", 64) + `"}`, http.StatusBadRequest, "invalid_request"},
		{"without version", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei"}`, http.StatusBadRequest, "invalid_request"},
		{"no calendar version", func(t *testing.T) *updateEnv { e, _ := updated(t, imkerei); return e },
			`{"action":"rollback","module":"imkerei","version":"latest"}`, http.StatusBadRequest, "invalid_request"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.setup(t)
			before := moduleFileContents(t, e.dir)
			rec := post(rollbackHandler(e, e.catalog), tc.body)
			if rec.Code != tc.status || errorOf(t, rec) != tc.code {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
			if !equalContents(before, moduleFileContents(t, e.dir)) || len(e.d.seq) != 0 {
				t.Fatalf("changed: seq %q", e.d.seq)
			}
		})
	}
	// Under the lock: the mark changed after the check.
	e, _ := updated(t, imkerei)
	if err := rollbackJob(context.Background(), rollbackHandler(e, e.catalog).env, slog.New(slog.DiscardHandler), e.dir, "imkerei", "2026.9.0"); jobCode(context.Background(), err) != CodeRollbackDiffers {
		t.Fatalf("under the lock: %v", err)
	}
}

// Acceptance 5: the job rollback of an interrupted update is update
// --rollback, a fallback to restore_pending included.
func TestRollbackJobInterrupted(t *testing.T) {
	t.Run("with snapshot", func(t *testing.T) {
		raw := imkerei(t)
		e := newUpdateEnv(t, raw)
		e.offer(t, withVersion(raw, newVersion), otherDigest)
		e.d.copyTo = func(context.Context, io.Reader) error { return io.ErrUnexpectedEOF }
		e.d.imageStates = map[string]string{newRef: "restarting"}
		if r := e.update(t); r.code != 1 {
			t.Fatalf("update: %d %s", r.code, r.stderr)
		}
		if rb := rollbackStatus(e.dir, "imkerei", testNow); rb == nil || rb.Kind != RollbackInterrupted || rb.Until != "" {
			t.Fatalf("rollback %+v", rb)
		}
		e.d.copyTo, e.d.imageStates, e.d.seq = nil, nil, nil
		j := runJob(t, rollbackHandler(e, e.catalog), rollbackBody)
		if j.State != JobSucceeded {
			t.Fatalf("job %+v", j)
		}
		assertBackAtOld(t, e, nil)
	})
	t.Run("restore pending", func(t *testing.T) {
		raw := imkerei(t)
		e := newUpdateEnv(t, raw)
		interrupt(t, e, raw, filepath.Join(e.out, "imkerei.age"))
		j := runJob(t, rollbackHandler(e, e.catalog), rollbackBody)
		if j.State != JobSucceeded {
			t.Fatalf("job %+v", j)
		}
		mk, err := readUpdateMarker(e.dir, "imkerei")
		if err != nil || mk == nil || !mk.restorePending() {
			t.Fatalf("mark %+v %v", mk, err)
		}
		if rec := post(rollbackHandler(e, e.catalog), rollbackBody); rec.Code != http.StatusConflict || errorOf(t, rec) != CodeNoRollback {
			t.Fatalf("again: %d %s", rec.Code, rec.Body)
		}
	})
}

// Acceptance 7: a rollback cut off after update.json is an interrupted
// update; a second rollback (job or CLI) finishes it.
func TestRollbackKilled(t *testing.T) {
	for _, second := range []string{"job", "cli"} {
		t.Run(second, func(t *testing.T) {
			e, pg := updated(t, imkereiPG)
			pg.set("imkerei", "v2")
			pg.after = func(stmt string) {
				if stmt == `ALTER DATABASE "imkerei" RENAME TO "imkerei_failed"` {
					panic(errKilled)
				}
			}
			if !killedRun(t, e.d, "update", "imkerei", "--rollback", "--yes", "--dir", e.dir) {
				t.Fatal("not killed")
			}
			pg.after = nil
			rb := rollbackStatus(e.dir, "imkerei", testNow)
			if rb == nil || rb.Kind != RollbackInterrupted || rb.Version != "2026.10.0" || exists(rollbackMarkerPath(e.dir, "imkerei")) {
				t.Fatalf("after the kill: %+v", rb)
			}
			e.d.seq = nil
			if second == "job" {
				if j := runJob(t, rollbackHandler(e, e.catalog), rollbackBody); j.State != JobSucceeded {
					t.Fatalf("job %+v", j)
				}
			} else if r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir); r.code != 0 {
				t.Fatalf("rollback: %d %s", r.code, r.stderr)
			}
			assertBackAtOld(t, e, pg)
		})
	}
}

// Acceptance 8: update --rollback of a completed update needs --yes.
func TestRollbackCLICompleted(t *testing.T) {
	e, pg := updated(t, imkereiPG)
	before := moduleFileContents(t, e.dir)
	mark, _ := os.ReadFile(rollbackMarkerPath(e.dir, "imkerei"))
	r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
	if r.code != 2 || !strings.Contains(r.stderr, "everything entered or changed in the module since then is lost") || !strings.Contains(r.stderr, "add --yes") {
		t.Fatalf("without --yes: %d %s", r.code, r.stderr)
	}
	if after, _ := os.ReadFile(rollbackMarkerPath(e.dir, "imkerei")); !bytes.Equal(after, mark) || !equalContents(before, moduleFileContents(t, e.dir)) ||
		len(e.d.seq) != 0 || exists(updateMarkerPath(e.dir, "imkerei")) {
		t.Fatalf("changed: seq %q", e.d.seq)
	}
	pg.set("imkerei", "v2")
	r = runMain(t, e.d, "update", "imkerei", "--rollback", "--yes", "--dir", e.dir)
	if r.code != 0 || !strings.Contains(r.stdout, "rolled back to 2026.10.0 with its data from before the update") {
		t.Fatalf("with --yes: %d %s %s", r.code, r.stdout, r.stderr)
	}
	assertBackAtOld(t, e, pg)
}

// GET /v1/modules/{id}/previous through serve: only that path, only GET.
func TestServePrevious(t *testing.T) {
	e, _ := updated(t, noDatabase)
	s := startServe(t, e.d, e.dir, func() time.Time { return testNow })
	if mods := s.modules(t); len(mods) != 1 || mods[0].Rollback == nil || mods[0].Rollback.Kind != RollbackCompleted {
		t.Fatalf("modules %+v", mods)
	}
	cases := []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, ModulesPath + "/imkerei" + PreviousSuffix, http.StatusOK},
		{http.MethodPost, ModulesPath + "/imkerei" + PreviousSuffix, http.StatusMethodNotAllowed},
		{http.MethodGet, ModulesPath + "/kasse" + PreviousSuffix, http.StatusNotFound},
		{http.MethodGet, ModulesPath + "/imkerei", http.StatusNotFound},
		{http.MethodGet, ModulesPath + "/a/imkerei" + PreviousSuffix, http.StatusNotFound},
		{http.MethodGet, ModulesPath + "/imkerei" + PreviousSuffix + "/", http.StatusNotFound},
	}
	for _, tc := range cases {
		if code, _, body := s.do(t, tc.method, tc.path); code != tc.status {
			t.Errorf("%s %s: %d %s", tc.method, tc.path, code, body)
		}
	}
}
