package supervisor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakePG answers the docker exec calls of the fake for the db of module
// imkerei like PostgreSQL would: it knows which databases exist and a
// label for what each holds ("v1" for the data of the old version), and
// their owners.
type fakePG struct {
	mu     sync.Mutex
	dbs    map[string]string
	owners map[string]string
	// stmts are the statements psql ran, in order.
	stmts []string
	// fail, if set, fails each statement it returns an error for, before
	// it runs; after, if set, runs after each statement that ran.
	fail  func(stmt string) error
	after func(stmt string)
	// dumpErr fails pg_dump.
	dumpErr error
}

func newFakePG(d *fakeDocker) *fakePG {
	p := &fakePG{
		dbs:    map[string]string{"postgres": "", "imkerei": "v1"},
		owners: map[string]string{"postgres": "postgres", "imkerei": "imkerei"},
	}
	d.mu.Lock()
	d.exec = p.exec
	d.mu.Unlock()
	return p
}

var (
	pgSelect = regexp.MustCompile(`^SELECT datname FROM pg_database WHERE datname IN \((.*)\)$`)
	pgDrop   = regexp.MustCompile(`^DROP DATABASE (IF EXISTS )?"(\w+)"( WITH \(FORCE\))?$`)
	pgCreate = regexp.MustCompile(`^CREATE DATABASE "(\w+)"(?: TEMPLATE "(\w+)")? OWNER "(\w+)"$`)
	pgRename = regexp.MustCompile(`^ALTER DATABASE "(\w+)" RENAME TO "(\w+)"$`)
	pgOwner  = regexp.MustCompile(`^ALTER DATABASE "(\w+)" OWNER TO "(\w+)"$`)
)

func (p *fakePG) exec(_ string, stdin io.Reader, stdout io.Writer, args []string) error {
	switch args[0] {
	case "pg_dump":
		p.mu.Lock()
		err := p.dumpErr
		p.mu.Unlock()
		if err != nil {
			return err
		}
		_, err = io.WriteString(stdout, fakeDump)
		return err
	case "pg_restore":
		if _, err := io.Copy(io.Discard, stdin); err != nil {
			return err
		}
		p.mu.Lock()
		defer p.mu.Unlock()
		p.dbs[args[len(args)-1]] = "restored"
		return nil
	case "psql":
		for i := 0; i+1 < len(args); i++ {
			if args[i] != "-c" {
				continue
			}
			// psql -c sends one string; its statements form one transaction.
			if err := p.run(strings.Split(args[i+1], "; "), stdout); err != nil {
				return err
			}
		}
	}
	return nil
}

func (p *fakePG) run(stmts []string, stdout io.Writer) error {
	p.mu.Lock()
	backup, owners := maps.Clone(p.dbs), maps.Clone(p.owners)
	var ran []string
	err := func() error {
		for _, stmt := range stmts {
			if p.fail != nil {
				if err := p.fail(stmt); err != nil {
					return err
				}
			}
			if err := p.apply(stmt, stdout); err != nil {
				return err
			}
			p.stmts = append(p.stmts, stmt)
			ran = append(ran, stmt)
		}
		return nil
	}()
	if err != nil {
		p.dbs, p.owners = backup, owners
	}
	after := p.after
	p.mu.Unlock()
	if err != nil {
		return &ExecError{Err: errors.New("exit status 1"), Stderr: "ERROR: " + err.Error()}
	}
	if after != nil {
		for _, stmt := range ran {
			after(stmt)
		}
	}
	return nil
}

// apply runs stmt; the caller holds the lock.
func (p *fakePG) apply(stmt string, stdout io.Writer) error {
	if m := pgSelect.FindStringSubmatch(stmt); m != nil {
		for _, n := range strings.Split(m[1], ", ") {
			if n = strings.Trim(n, "'"); p.has(n) {
				fmt.Fprintln(stdout, n)
			}
		}
		return nil
	}
	if m := pgDrop.FindStringSubmatch(stmt); m != nil {
		if !p.has(m[2]) && m[1] == "" {
			return fmt.Errorf("database %q does not exist", m[2])
		}
		delete(p.dbs, m[2])
		delete(p.owners, m[2])
		return nil
	}
	if m := pgCreate.FindStringSubmatch(stmt); m != nil {
		if p.has(m[1]) {
			return fmt.Errorf("database %q already exists", m[1])
		}
		content := ""
		if m[2] != "" {
			if !p.has(m[2]) {
				return fmt.Errorf("template database %q does not exist", m[2])
			}
			content = p.dbs[m[2]]
		}
		p.dbs[m[1]], p.owners[m[1]] = content, m[3]
		return nil
	}
	if m := pgRename.FindStringSubmatch(stmt); m != nil {
		if !p.has(m[1]) || p.has(m[2]) {
			return fmt.Errorf("cannot rename %q to %q", m[1], m[2])
		}
		p.dbs[m[2]], p.owners[m[2]] = p.dbs[m[1]], p.owners[m[1]]
		delete(p.dbs, m[1])
		delete(p.owners, m[1])
		return nil
	}
	if m := pgOwner.FindStringSubmatch(stmt); m != nil {
		if !p.has(m[1]) {
			return fmt.Errorf("database %q does not exist", m[1])
		}
		p.owners[m[1]] = m[2]
		return nil
	}
	return nil
}

func (p *fakePG) has(name string) bool { _, ok := p.dbs[name]; return ok }

// databases returns the databases besides postgres with their labels.
func (p *fakePG) databases() map[string]string {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := map[string]string{}
	for k, v := range p.dbs {
		if k != "postgres" {
			out[k] = v
		}
	}
	return out
}

func (p *fakePG) owner(name string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.owners[name]
}

func (p *fakePG) statements() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Clone(p.stmts)
}

// set gives database name the label content, as the module writing into it.
func (p *fakePG) set(name, content string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.dbs[name] = content
}

// loseSnapshot deletes the snapshot/ of module imkerei in dir whenever a
// version starts, so its rollback has none to put back.
func loseSnapshot(d *fakeDocker, dir string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	prev := d.afterUp
	d.afterUp = func() {
		_ = os.RemoveAll(snapshotDir(dir, "imkerei"))
		if prev != nil {
			prev()
		}
	}
}

// errKilled is what the fake panics with to cut a run off like SIGKILL.
var errKilled = errors.New("killed")

// killedRun runs Main and reports whether a hook of the fake killed it.
func killedRun(t *testing.T, d Docker, args ...string) (killed bool) {
	t.Helper()
	defer func() {
		if r := recover(); r != nil {
			if r != errKilled {
				panic(r)
			}
			killed = true
		}
	}()
	runMain(t, d, args...)
	return false
}

func fileSHA256(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// TestUpdateSnapshotTaken checks the order of an update with a database:
// pull, encrypted backup, snapshot, previous/, the mark naming the
// snapshot, compose up; and that a successful update keeps the snapshot
// as its way back.
func TestUpdateSnapshotTaken(t *testing.T) {
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG} {
		raw := installed(t)
		db := parseManifest(t, raw).Database
		t.Run(db, func(t *testing.T) {
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			var pg *fakePG
			if db == "postgres" {
				pg = newFakePG(e.d)
			}
			var steps []string
			e.d.copyFrom = func(_ context.Context, w io.Writer) error {
				steps = append(steps, fmt.Sprintf("backup pulled=%d snapshot=%v previous=%v mark=%v",
					len(e.d.pulls), exists(snapshotDir(e.dir, "imkerei")), exists(previousDir(e.dir, "imkerei")), exists(updateMarkerPath(e.dir, "imkerei"))))
				_, err := w.Write(defaultVolumeTar)
				return err
			}
			e.d.afterUp = func() {
				if len(steps) > 1 {
					return
				}
				// What there is when the new version starts; the lock of the fake is held.
				mk, err := readUpdateMarker(e.dir, "imkerei")
				if err != nil || mk == nil {
					t.Errorf("mark at compose up: %+v %v", mk, err)
					return
				}
				line := fmt.Sprintf("up previous=%v backups=%d snapshot=%s", exists(previousDir(e.dir, "imkerei")), len(ageBackups(t, e.out)), mk.Snapshot)
				if db == "sqlite" {
					fi, err := os.Stat(snapshotFile(e.dir, "imkerei"))
					di, derr := os.Stat(snapshotDir(e.dir, "imkerei"))
					if err != nil || derr != nil || runtime.GOOS != "windows" && (fi.Mode().Perm() != 0o600 || di.Mode().Perm() != 0o700) {
						t.Errorf("snapshot file %v %v, directory %v %v", fi, err, di, derr)
					} else if mk.SnapshotSHA256 != fileSHA256(t, snapshotFile(e.dir, "imkerei")) {
						t.Errorf("checksum in the mark %q is not that of the snapshot", mk.SnapshotSHA256)
					}
				} else {
					stmts := pg.statements()
					create := slices.Index(stmts, `CREATE DATABASE "imkerei_preupdate" TEMPLATE "imkerei" OWNER "postgres"`)
					if create < 0 || slices.Index(stmts, `REVOKE CONNECT ON DATABASE "imkerei_preupdate" FROM PUBLIC`) < create || mk.SnapshotSHA256 != "" {
						t.Errorf("statements before compose up %q, mark %+v", stmts, mk)
					}
					// Not the module's: its role can neither change nor drop it.
					if o := pg.owners["imkerei_preupdate"]; o != "postgres" {
						t.Errorf("owner of the snapshot %q", o)
					}
					// The service stopped for the snapshot, and nothing started it since.
					stop := slices.Index(e.d.seq, "stop imkerei")
					if stop < 0 || slices.Contains(e.d.seq[stop:], "up imkerei") || exists(stopMarkPath(e.dir, "imkerei")) {
						t.Errorf("seq before compose up %q", e.d.seq)
					}
				}
				steps = append(steps, line)
			}
			r := e.update(t)
			if r.code != 0 {
				t.Fatalf("exit %d, %s %s", r.code, r.stdout, r.stderr)
			}
			kind := map[string]string{"sqlite": snapshotVolume, "postgres": snapshotDatabase}[db]
			want := []string{"up previous=true backups=1 snapshot=" + kind}
			if db == "sqlite" {
				want = append([]string{"backup pulled=1 snapshot=false previous=false mark=false"}, want...)
			}
			if !slices.Equal(steps, want) {
				t.Fatalf("steps %q, want %q", steps, want)
			}
			if n := strings.Count(strings.Join(e.d.seq, "\n"), "cp from"); db == "sqlite" && n != 1 {
				t.Fatalf("%d copies of the volume: %q", n, e.d.seq)
			}
			// The snapshot stays as the way back, named by rollback.json.
			if exists(updateMarkerPath(e.dir, "imkerei")) || exists(snapshotDir(e.dir, "imkerei")) != (db == "sqlite") {
				t.Fatal("mark gone or snapshot not kept after the update")
			}
			assertRollbackMarker(t, e, kind)
			if pg != nil {
				if got := pg.databases(); len(got) != 2 || got["imkerei"] != "v1" || got["imkerei_preupdate"] != "v1" {
					t.Fatalf("databases %v", got)
				}
				if dump := slices.IndexFunc(e.d.execs, func(s string) bool { return strings.Contains(s, "pg_dump") }); dump < 0 ||
					slices.IndexFunc(e.d.execs, func(s string) bool { return strings.Contains(s, "TEMPLATE") }) < dump {
					t.Fatalf("the snapshot came before the backup: %q", e.d.execs)
				}
			}
		})
	}
}

// TestUpdateRollbackWithData: a new version that does not start is
// rolled back with the data from before the update, and the old version
// runs again; the log names nothing of the data.
func TestUpdateRollbackWithData(t *testing.T) {
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG} {
		raw := installed(t)
		db := parseManifest(t, raw).Database
		t.Run(db, func(t *testing.T) {
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.volumeTar = dockerVolume
			e.d.imageStates = map[string]string{newRef: "restarting"}
			var pg *fakePG
			if db == "postgres" {
				pg = newFakePG(e.d)
			}
			var snapshot []byte
			ups := 0
			e.d.afterUp = func() {
				if ups++; ups > 1 {
					return
				}
				// The new version writes its data.
				if pg != nil {
					pg.set("imkerei", "v2")
				} else {
					snapshot, _ = os.ReadFile(snapshotFile(e.dir, "imkerei"))
				}
			}
			r := e.update(t)
			if r.code != 1 || !strings.Contains(r.stderr, "update of module imkerei to 2026.11.0 failed") ||
				!strings.Contains(r.stdout, "with its data from before the update; it is running. The changes made by version 2026.11.0 are lost.") {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			assertRolledBack(t, e, db, r.stdout)
			assertEraseAgain(t, r)
			if st, err := readState(moduleDir(e.dir, "imkerei")); err != nil || st.Version != "2026.10.0" {
				t.Fatalf("state %+v %v", st, err)
			}
			if pg != nil {
				if got := pg.databases(); len(got) != 1 || got["imkerei"] != "v1" {
					t.Fatalf("databases %v", got)
				}
				stmts := pg.statements()
				toFailed := slices.Index(stmts, `ALTER DATABASE "imkerei" RENAME TO "imkerei_failed"`)
				back := slices.Index(stmts, `ALTER DATABASE "imkerei_preupdate" RENAME TO "imkerei"`)
				owner := slices.Index(stmts, `ALTER DATABASE "imkerei" OWNER TO "imkerei"`)
				drop := slices.Index(stmts, `DROP DATABASE IF EXISTS "imkerei_failed" WITH (FORCE)`)
				if toFailed < 0 || back < toFailed || owner < back || drop < owner || pg.owner("imkerei") != "imkerei" {
					t.Fatalf("statements %q, owner %q", stmts, pg.owner("imkerei"))
				}
			} else if len(snapshot) == 0 || !bytes.Equal(e.d.copied, snapshot) {
				t.Fatalf("volume filled with %d bytes, snapshot %d", len(e.d.copied), len(snapshot))
			}
			if strings.Contains(r.stdout+r.stderr, personalName) || strings.Contains(r.stdout+r.stderr, fakeDump) {
				t.Fatalf("data in the output:\n%s\n%s", r.stdout, r.stderr)
			}
		})
	}
}

var eraseAgain = regexp.MustCompile(`Everything changed or deleted in the module after (\S+) is missing\. Delete again what was deleted since then \(docs/backup\.md\)\.`)

// assertEraseAgain checks that a rollback with data asks on stdout and in
// the log to do the erasures since the update began again.
func assertEraseAgain(t *testing.T, r result) {
	t.Helper()
	m := eraseAgain.FindStringSubmatch(r.stdout)
	if m == nil {
		t.Fatalf("no request to erase again: %q", r.stdout)
	}
	if _, err := time.Parse(time.RFC3339, m[1]); err != nil {
		t.Fatalf("time %q: %v", m[1], err)
	}
	if !strings.Contains(r.stderr, "erasures done in the module since the update began are undone") || !strings.Contains(r.stderr, "since="+m[1]) {
		t.Fatalf("log %s", r.stderr)
	}
}

// TestUpdateRollbackSnapshotKept: if putting an intact snapshot back
// fails for a passing reason (Docker, db), the rollback ends with an
// error and leaves snapshot and mark for update --rollback, which then
// brings the old version back with its data.
func TestUpdateRollbackSnapshotKept(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		// fail arms the fake to fail once the rollback puts data back.
		fail func(e *updateEnv, pg *fakePG)
	}{
		{"sqlite, docker cp fails", imkerei, func(e *updateEnv, _ *fakePG) {
			e.d.copyTo = func(context.Context, io.Reader) error { return errors.New("docker cp: connection reset") }
		}},
		{"postgres, renaming <name> fails", imkereiPG, func(_ *updateEnv, pg *fakePG) {
			pg.fail = func(stmt string) error {
				if stmt == `ALTER DATABASE "imkerei" RENAME TO "imkerei_failed"` {
					return errors.New("canceling statement due to lock timeout")
				}
				return nil
			}
		}},
		{"postgres, renaming the snapshot fails", imkereiPG, func(_ *updateEnv, pg *fakePG) {
			pg.fail = func(stmt string) error {
				if stmt == `ALTER DATABASE "imkerei_preupdate" RENAME TO "imkerei"` {
					return errors.New("canceling statement due to lock timeout")
				}
				return nil
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			db := parseManifest(t, raw).Database
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: "restarting"}
			pg := newFakePG(e.d)
			ups := 0
			e.d.afterUp = func() {
				if ups++; ups == 1 {
					pg.set("imkerei", "v2")
				}
			}
			tc.fail(e, pg)
			r := e.update(t)
			if r.code != 1 || !strings.Contains(r.stderr, "the snapshot stays and the module stays stopped; run vos-supervisor update imkerei --rollback again") {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			mk, err := readUpdateMarker(e.dir, "imkerei")
			if err != nil || mk == nil || mk.restorePending() || mk.Snapshot == "" {
				t.Fatalf("mark %+v %v", mk, err)
			}
			var snapshot []byte
			if db == "sqlite" {
				if snapshot, err = os.ReadFile(snapshotFile(e.dir, "imkerei")); err != nil || fileSHA256(t, snapshotFile(e.dir, "imkerei")) != mk.SnapshotSHA256 {
					t.Fatalf("snapshot changed: %v", err)
				}
			}
			if db == "postgres" && pg.databases()["imkerei_preupdate"] != "v1" {
				t.Fatalf("databases %v", pg.databases())
			}
			if stop := slices.Index(e.d.seq, "stop"); stop < 0 || slices.Contains(e.d.seq[stop:], "up") {
				t.Fatalf("started after the stop: %q", e.d.seq)
			}

			e.d.copyTo, pg.fail, e.d.imageStates = nil, nil, nil
			e.d.seq, e.d.copied = nil, nil
			r = runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
			if r.code != 0 {
				t.Fatalf("rollback: %d %s %s", r.code, r.stdout, r.stderr)
			}
			assertRolledBack(t, e, db, r.stdout)
			assertEraseAgain(t, r)
			if db == "postgres" {
				if got := pg.databases(); len(got) != 1 || got["imkerei"] != "v1" || pg.owner("imkerei") != "imkerei" {
					t.Fatalf("databases %v, owner %q", got, pg.owner("imkerei"))
				}
			} else if !bytes.Equal(e.d.copied, snapshot) {
				t.Fatalf("volume filled with %d bytes, snapshot %d", len(e.d.copied), len(snapshot))
			}
		})
	}
}

// TestUpdateRollbackSnapshotUnusable: without its snapshot, or with a
// damaged one, the rollback ends as it did before snapshots: the module
// stays stopped until the backup from before the update is restored.
func TestUpdateRollbackSnapshotUnusable(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		// spoil runs when the new version starts.
		spoil func(t *testing.T, e *updateEnv, pg *fakePG)
		want  string
	}{
		{"sqlite, damaged", imkerei, func(t *testing.T, e *updateEnv, _ *fakePG) {
			f, err := os.OpenFile(snapshotFile(e.dir, "imkerei"), os.O_WRONLY|os.O_APPEND, 0)
			if err == nil {
				_, err = f.WriteString("x")
				err = errors.Join(err, f.Close())
			}
			if err != nil {
				t.Error(err)
			}
		}, "is damaged: its checksum differs"},
		{"sqlite, missing", imkerei, func(t *testing.T, e *updateEnv, _ *fakePG) {
			if err := os.Remove(snapshotFile(e.dir, "imkerei")); err != nil {
				t.Error(err)
			}
		}, "the snapshot from before the update is missing"},
		{"postgres, missing", imkereiPG, func(t *testing.T, _ *updateEnv, pg *fakePG) {
			pg.mu.Lock()
			delete(pg.dbs, "imkerei_preupdate")
			pg.mu.Unlock()
		}, "the snapshot from before the update is missing"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			db := parseManifest(t, raw).Database
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: "restarting"}
			pg := newFakePG(e.d)
			ups := 0
			e.d.afterUp = func() {
				if ups++; ups == 1 {
					tc.spoil(t, e, pg)
				}
			}
			r := e.update(t)
			if r.code != 1 || !strings.Contains(r.stdout, "could not be restored (") || !strings.Contains(r.stdout, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			assertRestorePendingAfter(t, e, db, r.stdout)
			if exists(snapshotDir(e.dir, "imkerei")) {
				t.Fatal("the unusable snapshot stays")
			}
			if db == "postgres" {
				if got := pg.databases(); len(got) != 1 {
					t.Fatalf("databases %v", got)
				}
			}
		})
	}
}

// TestUpdateSnapshotFails: if the snapshot cannot be taken, the update
// ends before it changed anything, without a partial copy, and the module
// runs again.
func TestUpdateSnapshotFails(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		setup     func(t *testing.T, e *updateEnv)
		code      int
	}{
		{"sqlite, the copy cannot be moved", imkerei, func(t *testing.T, e *updateEnv) {
			// A directory in the way of snapshot/volume.tar that the
			// supervisor did not make and does not delete.
			if err := ensurePrivateDir(snapshotDir(e.dir, "imkerei")); err != nil {
				t.Fatal(err)
			}
			mkdir(t, snapshotFile(e.dir, "imkerei"))
			if err := os.WriteFile(filepath.Join(snapshotFile(e.dir, "imkerei"), "x"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
		}, 1},
		{"sqlite, snapshot directory not private", imkerei, func(t *testing.T, e *updateEnv) {
			if runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			if err := os.Mkdir(snapshotDir(e.dir, "imkerei"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(snapshotDir(e.dir, "imkerei"), 0o755); err != nil {
				t.Fatal(err)
			}
		}, 2},
		{"postgres, CREATE DATABASE fails", imkereiPG, func(t *testing.T, e *updateEnv) {
			pg := newFakePG(e.d)
			pg.fail = func(stmt string) error {
				if strings.HasPrefix(stmt, "CREATE DATABASE") {
					return errors.New("could not write to file: No space left on device")
				}
				return nil
			}
			t.Cleanup(func() {
				if got := pg.databases(); len(got) != 1 {
					t.Errorf("databases %v", got)
				}
			})
		}, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			e := newUpdateEnv(t, raw)
			before := moduleFileContents(t, e.dir)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			tc.setup(t, e)
			r := e.update(t)
			if r.code != tc.code || !strings.Contains(r.stderr, "the snapshot before the update failed; nothing was changed") {
				t.Fatalf("exit %d, %s", r.code, r.stderr)
			}
			if after := moduleFileContents(t, e.dir); !equalContents(before, after) {
				t.Fatal("files changed")
			}
			for _, p := range []string{previousDir(e.dir, "imkerei"), updateMarkerPath(e.dir, "imkerei"), stopMarkPath(e.dir, "imkerei")} {
				if exists(p) {
					t.Fatalf("%s exists", p)
				}
			}
			if fi, err := os.Lstat(snapshotFile(e.dir, "imkerei")); err == nil && fi.Mode().IsRegular() {
				t.Fatal("snapshot left")
			}
			if left, _ := os.ReadDir(backupTmpDir(e.dir)); len(left) != 0 {
				t.Fatalf("left in backup-tmp: %v", left)
			}
			// Stopped for the snapshot, running again.
			stop := slices.Index(e.d.seq, "stop imkerei")
			if stop < 0 || !slices.Contains(e.d.seq[stop:], "up imkerei") || slices.Contains(e.d.seq, "up") {
				t.Fatalf("seq %q", e.d.seq)
			}
		})
	}
}

// TestUpdateSnapshotKilled cuts an update or its rollback off like
// SIGKILL; update --rollback then brings back the old version with its
// data.
func TestUpdateSnapshotKilled(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		// kill arms the fake to kill the run at the step.
		kill func(e *updateEnv, pg *fakePG)
	}{
		{"postgres, after <name> became <name>_failed", imkereiPG, func(_ *updateEnv, pg *fakePG) {
			pg.after = func(stmt string) {
				if stmt == `ALTER DATABASE "imkerei" RENAME TO "imkerei_failed"` {
					panic(errKilled)
				}
			}
		}},
		{"postgres, after <name>_preupdate became <name>", imkereiPG, func(_ *updateEnv, pg *fakePG) {
			pg.after = func(stmt string) {
				if stmt == `ALTER DATABASE "imkerei_preupdate" RENAME TO "imkerei"` {
					panic(errKilled)
				}
			}
		}},
		{"sqlite, after the volume was removed", imkerei, func(e *updateEnv, _ *fakePG) {
			e.d.afterVolumeRemove = func() { panic(errKilled) }
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: "restarting"}
			pg := newFakePG(e.d)
			var snapshot []byte
			started := false
			e.d.afterUp = func() {
				if !started {
					started = true
					pg.set("imkerei", "v2")
					snapshot, _ = os.ReadFile(snapshotFile(e.dir, "imkerei"))
				}
			}
			tc.kill(e, pg)
			if !killedRun(t, e.d, "update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--out-dir", e.out, "--recipients", e.recipients) {
				t.Fatal("not killed")
			}
			mk, err := readUpdateMarker(e.dir, "imkerei")
			if err != nil || mk == nil || mk.restorePending() {
				t.Fatalf("mark after the kill %+v %v", mk, err)
			}
			pg.after, e.d.afterVolumeRemove, e.d.imageStates = nil, nil, nil
			e.d.seq, e.d.copied = nil, nil
			if r := runMain(t, e.d, "list", "--dir", e.dir); !strings.Contains(r.stdout, "updating") {
				t.Fatalf("list %q", r.stdout)
			}
			r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
			if r.code != 0 || !strings.Contains(r.stdout, "rolled back to 2026.10.0 with its data from before the update; it is running") {
				t.Fatalf("rollback: %d %s %s", r.code, r.stdout, r.stderr)
			}
			if exists(updateMarkerPath(e.dir, "imkerei")) || exists(snapshotDir(e.dir, "imkerei")) {
				t.Fatal("mark or snapshot stays")
			}
			if parseManifest(t, raw).Database == "sqlite" {
				if len(snapshot) == 0 || !bytes.Equal(e.d.copied, snapshot) {
					t.Fatalf("volume filled with %d bytes, snapshot %d", len(e.d.copied), len(snapshot))
				}
			} else if got := pg.databases(); len(got) != 1 || got["imkerei"] != "v1" || pg.owner("imkerei") != "imkerei" {
				t.Fatalf("databases %v, owner %q", got, pg.owner("imkerei"))
			}
			assertEraseAgain(t, r)
			if !slices.Contains(e.d.seq, "up") {
				t.Fatalf("not started: %q", e.d.seq)
			}
		})
	}
}

// TestOrphanSnapshotRemoved: a snapshot without a mark, as an update cut
// off between snapshot and mark leaves it, goes at the start of serve
// (sqlite), with backup create --all, the next update and remove; the
// module that update stopped runs again.
func TestOrphanSnapshotRemoved(t *testing.T) {
	type trigger struct {
		name string
		run  func(t *testing.T, e *updateEnv, pg *fakePG)
	}
	triggers := []trigger{
		{"serve", func(t *testing.T, e *updateEnv, _ *fakePG) {
			log := slog.New(slog.NewTextHandler(io.Discard, nil))
			env := Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond}
			removeExpiredSnapshots(context.Background(), env, e.dir, log)
			restartLeftStopped(context.Background(), env, e.dir, log)
		}},
		{"backup create --all", func(t *testing.T, e *updateEnv, _ *fakePG) {
			if r := runMain(t, e.d, "backup", "create", "--all", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients); r.code != 0 {
				t.Fatalf("backup: %d %s", r.code, r.stderr)
			}
		}},
		{"update", func(t *testing.T, e *updateEnv, pg *fakePG) {
			// One that ends at its backup: the orphan goes before.
			e.d.copyFrom = func(context.Context, io.Writer) error { return errors.New("docker cp: no space left") }
			pg.dumpErr = errors.New("pg_dump: no space left")
			if r := e.update(t); r.code != 1 || !strings.Contains(r.stderr, "the backup before the update failed") {
				t.Fatalf("update: %d %s", r.code, r.stderr)
			}
		}},
		{"remove", func(t *testing.T, e *updateEnv, _ *fakePG) {
			if r := runMain(t, e.d, "remove", "imkerei", "--dir", e.dir, "--ingress-dir", e.ingress); r.code != 0 {
				t.Fatalf("remove: %d %s", r.code, r.stderr)
			}
		}},
	}
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG} {
		raw := installed(t)
		db := parseManifest(t, raw).Database
		for _, tr := range triggers {
			if db == "postgres" && tr.name == "serve" {
				// Waits for the next backup run, when db runs.
				continue
			}
			t.Run(db+", "+tr.name, func(t *testing.T) {
				e := newUpdateEnv(t, raw)
				e.offer(t, withVersion(raw, newVersion), otherDigest)
				pg := newFakePG(e.d)
				// Left by an update killed between snapshot and mark: the
				// module stopped and marked, the snapshot there.
				if db == "sqlite" {
					if err := ensurePrivateDir(snapshotDir(e.dir, "imkerei")); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(snapshotFile(e.dir, "imkerei"), defaultVolumeTar, 0o600); err != nil {
						t.Fatal(err)
					}
				} else {
					pg.set("imkerei_preupdate", "v1")
				}
				if err := ensurePrivateDir(backupTmpDir(e.dir)); err != nil {
					t.Fatal(err)
				}
				if err := markStopped(e.dir, "imkerei", time.Now()); err != nil {
					t.Fatal(err)
				}
				e.d.stopped = map[string]bool{"imkerei": true}
				tr.run(t, e, pg)
				if exists(snapshotDir(e.dir, "imkerei")) {
					t.Fatal("snapshot stays")
				}
				if got := pg.databases(); len(got) != 1 {
					t.Fatalf("databases %v", got)
				}
				if tr.name != "remove" && (!slices.Contains(e.d.seq, "up imkerei") || exists(stopMarkPath(e.dir, "imkerei"))) {
					t.Fatalf("module not started again: %q", e.d.seq)
				}
			})
		}
	}
}

// TestRestoreVolumeNeverStarts: while a rolled back update awaits its
// restore, a restore whose backup of the current data fails starts
// nothing, not even a module started by hand, and leaves no mark of a
// stopped module for serve.
func TestRestoreVolumeNeverStarts(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	e.offer(t, withVersion(imkerei(t), newVersion), otherDigest)
	e.d.imageStates = map[string]string{newRef: "restarting"}
	loseSnapshot(e.d, e.dir)
	if r := e.update(t); r.code != 1 {
		t.Fatalf("update: %d %s", r.code, r.stderr)
	}
	before := ageBackups(t, e.out)[0]
	assertRestorePending(t, e, before)
	e.d.imageStates, e.d.afterUp = nil, nil
	// Started by hand (docker start), outside the supervisor.
	e.d.stopped = nil
	e.d.copyFrom = func(context.Context, io.Writer) error { return errors.New("docker cp: no space left") }
	e.d.seq = nil
	r := runMain(t, e.d, "backup", "restore", before, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", privateDir(t))
	if r.code != 1 || !strings.Contains(r.stderr, "backing up its current data failed") {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
	if slices.Contains(e.d.seq, "up") || slices.Contains(e.d.seq, "up imkerei") || !slices.Contains(e.d.seq, "stop imkerei") {
		t.Fatalf("seq %q", e.d.seq)
	}
	if exists(stopMarkPath(e.dir, "imkerei")) {
		t.Fatal("mark of a stopped module left")
	}
	assertRestorePending(t, e, before)
}

func TestCheckSnapshotNames(t *testing.T) {
	long := strings.Repeat("a", maxDBName-len(preupdateSuffix)+1)
	cases := []struct {
		name string
		ok   bool
	}{
		{"imkerei", true},
		{strings.Repeat("a", maxDBName-len(preupdateSuffix)), true},
		{long, false},
	}
	for _, tc := range cases {
		_, pre, failed, err := checkSnapshotNames("x", tc.name)
		var ue *usageError
		switch {
		case tc.ok && (err != nil || pre != tc.name+"_preupdate" || failed != tc.name+"_failed"):
			t.Fatalf("%s: %q %q %v", tc.name, pre, failed, err)
		case !tc.ok && !errors.As(err, &ue):
			t.Fatalf("%s: %v, want exit 2", tc.name, err)
		}
	}
}

// abandonHint is what a rollback that keeps failing for a passing reason
// names as the way out (sqlite only).
const abandonHint = "if it keeps failing: vos-supervisor update imkerei --rollback --abandon-snapshot --yes (needs the backup identity)"

// stuckRollback leaves module imkerei (sqlite or postgres) with an update
// whose rollback failed for a passing reason: mark and snapshot stay.
func stuckRollback(t *testing.T, installed func(t *testing.T) []byte) *updateEnv {
	t.Helper()
	raw := installed(t)
	e := newUpdateEnv(t, raw)
	e.offer(t, withVersion(raw, newVersion), otherDigest)
	e.d.imageStates = map[string]string{newRef: "restarting"}
	pg := newFakePG(e.d)
	pg.fail = func(stmt string) error {
		if stmt == `ALTER DATABASE "imkerei" RENAME TO "imkerei_failed"` {
			return errors.New("canceling statement due to lock timeout")
		}
		return nil
	}
	e.d.copyTo = func(context.Context, io.Reader) error { return errors.New("docker cp: connection reset") }
	r := e.update(t)
	if r.code != 1 || !strings.Contains(r.stderr, "the snapshot stays and the module stays stopped") {
		t.Fatalf("update: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if got := strings.Contains(r.stderr, abandonHint); got != (parseManifest(t, raw).Database == "sqlite") {
		t.Fatalf("way out named: %v\n%s", got, r.stderr)
	}
	e.d.seq, e.d.copied = nil, nil
	return e
}

// TestUpdateRollbackAbandonSnapshot: a sqlite module whose snapshot does
// not come back for a passing reason gives it up with --rollback
// --abandon-snapshot --yes and then waits for the backup from before the
// update, which brings it back.
func TestUpdateRollbackAbandonSnapshot(t *testing.T) {
	e := stuckRollback(t, imkerei)
	r := runMain(t, e.d, "update", "imkerei", "--rollback", "--abandon-snapshot", "--yes", "--dir", e.dir)
	if r.code != 0 || !strings.Contains(r.stdout, "abandoned with --abandon-snapshot") {
		t.Fatalf("abandon: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if exists(snapshotDir(e.dir, "imkerei")) {
		t.Fatal("the snapshot stays")
	}
	if len(e.d.copied) != 0 {
		t.Fatalf("snapshot put back: %d bytes", len(e.d.copied))
	}
	assertRestorePendingAfter(t, e, "sqlite", r.stdout)
	if !strings.Contains(r.stderr, "module=imkerei snapshot=abandoned") {
		t.Fatalf("log %s", r.stderr)
	}
	if strings.Contains(r.stdout+r.stderr, personalName) || strings.Contains(r.stdout+r.stderr, fakeDump) {
		t.Fatalf("data in the output:\n%s\n%s", r.stdout, r.stderr)
	}

	before := ageBackups(t, e.out)[0]
	e.d.copyTo = nil
	restore := runMain(t, e.d, "backup", "restore", before, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", privateDir(t))
	if restore.code != 0 || !strings.Contains(restore.stdout, "it is running") {
		t.Fatalf("restore: %d %s %s", restore.code, restore.stdout, restore.stderr)
	}
	if exists(updateMarkerPath(e.dir, "imkerei")) {
		t.Fatal("mark stays after the restore")
	}
}

// TestUpdateRollbackAbandonSnapshotRefused: without --yes, without
// --rollback or for a mark it does not fit, --abandon-snapshot ends with
// exit 2 and changes nothing.
func TestUpdateRollbackAbandonSnapshotRefused(t *testing.T) {
	abandon := []string{"update", "imkerei", "--rollback", "--abandon-snapshot", "--yes"}
	cases := []struct {
		name string
		// setup leaves module imkerei in the state to refuse in.
		setup func(t *testing.T) *updateEnv
		args  []string
		want  string
	}{
		{"without --yes", func(t *testing.T) *updateEnv { return stuckRollback(t, imkerei) },
			[]string{"update", "imkerei", "--rollback", "--abandon-snapshot"}, "needs the backup identity. Nothing was changed; add --yes to go ahead"},
		{"without --rollback", func(t *testing.T) *updateEnv { return stuckRollback(t, imkerei) },
			[]string{"update", "imkerei", "--abandon-snapshot", "--yes"}, "only with --rollback"},
		{"--yes alone", func(t *testing.T) *updateEnv { return stuckRollback(t, imkerei) },
			[]string{"update", "imkerei", "--yes"}, "only with --rollback"},
		{"postgres", func(t *testing.T) *updateEnv { return stuckRollback(t, imkereiPG) },
			abandon, "fix the database first; backup restore needs it too"},
		{"without a mark", func(t *testing.T) *updateEnv { return newUpdateEnv(t, imkerei(t)) },
			abandon, "has no interrupted update"},
		{"restore pending", func(t *testing.T) *updateEnv {
			raw := imkerei(t)
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: "restarting"}
			loseSnapshot(e.d, e.dir)
			if r := e.update(t); r.code != 1 {
				t.Fatalf("update: %d %s", r.code, r.stderr)
			}
			e.d.afterUp, e.d.seq = nil, nil
			return e
		}, abandon, "is rolled back already and has no snapshot any more"},
		{"a mark without a snapshot", func(t *testing.T) *updateEnv {
			raw := imkerei(t)
			e := newUpdateEnv(t, raw)
			interrupt(t, e, raw, filepath.Join(e.out, "imkerei.age"))
			return e
		}, abandon, "has no snapshot; run vos-supervisor update imkerei --rollback"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := tc.setup(t)
			mark, _ := os.ReadFile(updateMarkerPath(e.dir, "imkerei"))
			hadSnapshot := exists(snapshotDir(e.dir, "imkerei"))
			r := runMain(t, e.d, append(tc.args, "--dir", e.dir)...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			if after, _ := os.ReadFile(updateMarkerPath(e.dir, "imkerei")); !bytes.Equal(after, mark) {
				t.Fatalf("mark changed:\n%s\n%s", mark, after)
			}
			if exists(snapshotDir(e.dir, "imkerei")) != hadSnapshot || len(e.d.seq) != 0 {
				t.Fatalf("changed: snapshot %v, seq %q", exists(snapshotDir(e.dir, "imkerei")), e.d.seq)
			}
		})
	}
}
