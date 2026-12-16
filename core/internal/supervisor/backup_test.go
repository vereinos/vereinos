package supervisor

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// backupEnv is an installed imkerei with database postgres, a private
// backup directory and a key pair made for this test only.
type backupEnv struct {
	dir, out, recipients, identity string
	d                              *fakeDocker
}

func newBackupEnv(t *testing.T, manifest []byte) *backupEnv {
	t.Helper()
	e := &backupEnv{dir: privateDir(t), out: privateDir(t), d: newFake()}
	if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, manifest), "--dir", e.dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	keys := t.TempDir()
	e.recipients = filepath.Join(keys, "recipients.txt")
	identity, _, err := backup.Keygen(e.recipients, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	e.identity = filepath.Join(keys, "identity.txt")
	if err := os.WriteFile(e.identity, []byte(identity), 0o600); err != nil {
		t.Fatal(err)
	}
	return e
}

func (e *backupEnv) create(t *testing.T, args ...string) result {
	t.Helper()
	r := runMain(t, e.d, append([]string{"backup", "create", "imkerei", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients}, args...)...)
	e.assertClean(t)
	return r
}

func (e *backupEnv) restore(t *testing.T, path string, args ...string) result {
	t.Helper()
	r := runMain(t, e.d, append([]string{"backup", "restore", path, "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", e.out}, args...)...)
	e.assertClean(t)
	return r
}

// assertClean checks that no plain dump, no .part file and no lock stayed.
func (e *backupEnv) assertClean(t *testing.T) {
	t.Helper()
	assertNoLock(t, e.dir)
	if left, _ := filepath.Glob(filepath.Join(e.dir, backupTmpName, "*")); len(left) > 0 {
		t.Fatalf("backup-tmp not empty: %v", left)
	}
	if left, _ := filepath.Glob(filepath.Join(e.out, "*.part")); len(left) > 0 {
		t.Fatalf(".part files left: %v", left)
	}
}

func (e *backupEnv) execsWith(prefix string) []string {
	var out []string
	for _, x := range e.d.execs {
		if strings.HasPrefix(x, DBContainer("imkerei")+" "+prefix) {
			out = append(out, x)
		}
	}
	return out
}

func TestBackupCreateAndRestore(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	r := e.create(t)
	if r.code != 0 {
		t.Fatalf("create: %d %s", r.code, r.stderr)
	}
	path := strings.TrimSuffix(r.stdout, "\n")
	if want := filepath.Join(e.out, "vereinos-module-imkerei-20261023T100000Z.tar.age"); path != want {
		t.Fatalf("stdout %q, want %s", r.stdout, want)
	}
	assertRuns(t, e.out, map[string]string{"imkerei": "ok"})
	if got := e.execsWith("pg_dump"); !slices.Equal(got, []string{DBContainer("imkerei") + " pg_dump --format=custom -U postgres -d imkerei"}) {
		t.Fatalf("pg_dump calls: %v", got)
	}
	if strings.Contains(r.stderr, fakeDump) || !strings.Contains(r.stderr, "vereinos-module-imkerei-20261023T100000Z.tar.age") {
		t.Fatalf("log: %s", r.stderr)
	}
	for _, p := range []string{path, path + backup.SumSuffix} {
		data, err := os.ReadFile(p)
		if err != nil || bytes.Contains(data, []byte(fakeDump)) || bytes.Contains(data, []byte("AGE-SECRET-KEY")) {
			t.Fatalf("%s: %v, or plain dump or identity in it", p, err)
		}
	}

	if r := runMain(t, e.d, "backup", "verify", path); r.code != 0 || !strings.Contains(r.stdout, "checksum ok") {
		t.Fatalf("verify: %d %s %s", r.code, r.stdout, r.stderr)
	}
	r = runMain(t, e.d, "backup", "verify", path, "--identity", e.identity)
	if r.code != 0 || !strings.Contains(r.stdout, "backup intact") || !strings.Contains(r.stdout, "module imkerei 2026.10.0") {
		t.Fatalf("verify with identity: %d %s %s", r.code, r.stdout, r.stderr)
	}

	ups := e.d.ups
	e.d.execs, e.d.execEnv = nil, nil
	r = e.restore(t, path, "--yes")
	if r.code != 0 || !strings.Contains(r.stdout, "Module imkerei restored from the backup of 2026-10-23T10:00:00Z") {
		t.Fatalf("restore: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if string(e.d.restored) != fakeDump {
		t.Fatalf("pg_restore got %q", e.d.restored)
	}
	c := DBContainer("imkerei") + " psql -X -q -v ON_ERROR_STOP=1 -U postgres -d postgres -c "
	want := []string{
		c + `DROP DATABASE IF EXISTS "imkerei_restore" -c CREATE DATABASE "imkerei_restore" OWNER "imkerei" -c REVOKE CONNECT ON DATABASE "imkerei_restore" FROM PUBLIC`,
		DBContainer("imkerei") + " pg_restore --single-transaction --exit-on-error --no-password -h 127.0.0.1 -p 5432 -U imkerei -d imkerei_restore",
		c + `DROP DATABASE IF EXISTS "imkerei_old" -c ALTER DATABASE "imkerei" RENAME TO "imkerei_old"; ALTER DATABASE "imkerei_restore" RENAME TO "imkerei"`,
		c + `DROP DATABASE "imkerei_old"`,
	}
	if !slices.Equal(e.d.execs, want) {
		t.Fatalf("execs:\n%s\nwant:\n%s", strings.Join(e.d.execs, "\n"), strings.Join(want, "\n"))
	}
	// pg_restore logs in as the module role; its password travels only in
	// the environment, never in the arguments or the log.
	pw, err := os.ReadFile(filepath.Join(moduleSecretsDir(e.dir, "imkerei"), passwordName))
	if err != nil {
		t.Fatal(err)
	}
	password := strings.TrimSpace(string(pw))
	for i, env := range e.d.execEnv {
		wantEnv := []string(nil)
		if i == 1 {
			wantEnv = []string{"PGPASSWORD=" + password}
		}
		if !slices.Equal(env, wantEnv) {
			t.Fatalf("environment of %q: %q, want %q", e.d.execs[i], env, wantEnv)
		}
	}
	if strings.Contains(strings.Join(e.d.execs, " "), password) || strings.Contains(r.stderr+r.stdout, password) {
		t.Fatal("password in the arguments or the output")
	}
	compose := composePath(e.dir, "imkerei")
	if !slices.Contains(e.d.calls, "stop vos-imkerei "+compose+" imkerei") || e.d.ups != ups+1 {
		t.Fatalf("calls %v, ups %d", e.d.calls, e.d.ups)
	}
}

func TestBackupCreateRefuses(t *testing.T) {
	cases := []struct {
		name     string
		manifest func(*testing.T) []byte
		setup    func(e *backupEnv) []string
		want     int
		stderr   string
		// run is the run marker of imkerei afterwards: "ok", a code or ""
		// for none.
		run string
	}{
		{"module without database", noDatabase, nil, exitUsage, "not supported yet", CodeFailed},
		{"not installed", imkereiPG, func(e *backupEnv) []string {
			return []string{"backup", "create", "other", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients}
		}, exitUsage, "not installed", ""},
		{"database not ready", imkereiPG, func(e *backupEnv) []string { e.d.dbHealth = "starting"; return nil }, exitRuntime, "vos-supervisor start imkerei", CodeFailed},
		{"missing recipients file", imkereiPG, func(e *backupEnv) []string {
			return []string{"backup", "create", "imkerei", "--dir", e.dir, "--out-dir", e.out, "--recipients", filepath.Join(e.out, "none.txt")}
		}, exitUsage, "keygen", CodeNoRecipients},
		{"backup directory 0755", imkereiPG, func(e *backupEnv) []string {
			if err := os.Chmod(e.out, 0o755); err != nil {
				panic(err)
			}
			return nil
		}, exitUsage, "chmod 700", ""},
		{"pg_dump fails", imkereiPG, func(e *backupEnv) []string {
			e.d.exec = func(_ string, _ io.Reader, stdout io.Writer, _ []string) error {
				_, _ = io.WriteString(stdout, "PGDMP partial")
				return &ExecError{Name: "docker exec pg_dump", Err: errors.New("exit status 1"), Stderr: "pg_dump: error: connection failed"}
			}
			return nil
		}, exitRuntime, "connection failed", CodeFailed},
		{"keep-days 0", imkereiPG, func(*backupEnv) []string { return []string{"--keep-days", "0"} }, exitUsage, "--keep-days", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "backup directory 0755" && runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			e := newBackupEnv(t, tc.manifest(t))
			var r result
			var extra []string
			if tc.setup != nil {
				extra = tc.setup(e)
			}
			if len(extra) > 0 && extra[0] == "backup" {
				r = runMain(t, e.d, extra...)
				e.assertClean(t)
			} else {
				r = e.create(t, extra...)
			}
			if r.code != tc.want || !strings.Contains(r.stderr, tc.stderr) || r.stdout != "" {
				t.Fatalf("exit %d, want %d with %q; stdout %q\n%s", r.code, tc.want, tc.stderr, r.stdout, r.stderr)
			}
			if entries, _ := filepath.Glob(filepath.Join(e.out, "vereinos-*")); len(entries) > 0 {
				t.Fatalf("backup written: %v", entries)
			}
			want := map[string]string{}
			if tc.run != "" {
				want["imkerei"] = tc.run
			}
			assertRuns(t, e.out, want)
		})
	}
}

// moduleBackup writes a backup of imkerei in version v with dump as its
// database, straight through package backup.
func moduleBackup(t *testing.T, e *backupEnv, v string, dump []byte, extra ...backup.Entry) string {
	t.Helper()
	rs, err := backup.ReadRecipients(e.recipients)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(p, dump, 0o600); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	res, err := backup.Create(out, rs, backup.Manifest{Kind: backup.ModuleKind("imkerei"), ID: "imkerei", Version: v, CreatedAt: time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)},
		append([]backup.Entry{{Name: dumpEntry, Path: p}}, extra...))
	if err != nil {
		t.Fatal(err)
	}
	return res.Path
}

func TestBackupRestoreVersions(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	newer := moduleBackup(t, e, "2026.11.0", []byte(fakeDump))
	r := e.restore(t, newer, "--yes")
	if r.code != exitUsage || !strings.Contains(r.stderr, "install 2026.11.0 first") {
		t.Fatalf("newer backup: %d %s", r.code, r.stderr)
	}
	if len(e.d.execs) != 0 {
		t.Fatalf("docker exec before the version check: %v", e.d.execs)
	}
	older := moduleBackup(t, e, "2026.9.3", []byte(fakeDump))
	r = e.restore(t, older, "--yes")
	if r.code != 0 || !strings.Contains(r.stderr, "migrates its data forward") {
		t.Fatalf("older backup: %d %s", r.code, r.stderr)
	}
}

func TestBackupRestoreRefuses(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	good := moduleBackup(t, e, "2026.10.0", []byte(fakeDump))
	data, err := os.ReadFile(good)
	if err != nil {
		t.Fatal(err)
	}
	damaged := filepath.Join(t.TempDir(), filepath.Base(good))
	data[len(data)/2] ^= 1
	if err := os.WriteFile(damaged, data, 0o600); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(t.TempDir(), "foreign.txt")
	if _, _, err := backup.Keygen(filepath.Join(t.TempDir(), "r.txt"), time.Now()); err != nil {
		t.Fatal(err)
	}
	fid, _, _ := backup.Keygen(filepath.Join(t.TempDir(), "r2.txt"), time.Now())
	if err := os.WriteFile(foreign, []byte(fid), 0o600); err != nil {
		t.Fatal(err)
	}
	extraFile := filepath.Join(t.TempDir(), "x")
	_ = os.WriteFile(extraFile, []byte("x"), 0o600)
	unexpected := moduleBackup(t, e, "2026.10.0", []byte(fakeDump), backup.Entry{Name: "other", Path: extraFile})

	cases := []struct {
		name  string
		args  []string
		stdin string
		tty   bool
		want  int
	}{
		{"damaged", []string{damaged, "--yes"}, "", false, exitCorrupt},
		{"unexpected entry", []string{unexpected, "--yes"}, "", false, exitCorrupt},
		{"foreign identity", []string{good, "--yes", "--identity", foreign}, "", false, exitUsage},
		{"no identity", []string{good, "--yes", "--identity", ""}, "", false, exitUsage},
		{"identity on stdin without --yes", []string{good, "--identity", "-"}, fid, false, exitUsage},
		{"no terminal to confirm", []string{good}, "", false, exitUsage},
		{"wrong confirmation", []string{good}, "kasse\n", true, exitUsage},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e.d.execs, e.d.calls = nil, nil
			r := runMainWithInput(t, e.d, tc.stdin, tc.tty, append([]string{"backup", "restore", "--dir", e.dir, "--identity", e.identity}, tc.args...)...)
			if r.code != tc.want {
				t.Fatalf("exit %d, want %d\n%s", r.code, tc.want, r.stderr)
			}
			if len(e.d.execs) != 0 || len(e.d.calls) != 0 {
				t.Fatalf("docker touched: %v %v", e.d.execs, e.d.calls)
			}
			e.assertClean(t)
		})
	}

	// The right confirmation on a terminal goes ahead.
	r := runMainWithInput(t, e.d, "imkerei\n", true, "backup", "restore", good, "--dir", e.dir, "--identity", e.identity)
	if r.code != 0 || !strings.Contains(r.stderr, "Type the module ID to confirm") {
		t.Fatalf("confirmed: %d %s", r.code, r.stderr)
	}
	// The identity can come from stdin.
	idData, _ := os.ReadFile(e.identity)
	if r := runMainWithInput(t, e.d, string(idData), false, "backup", "restore", good, "--dir", e.dir, "--identity", "-", "--yes"); r.code != 0 {
		t.Fatalf("identity on stdin: %d %s", r.code, r.stderr)
	}

	// A core backup belongs to vos-core.
	rs, _ := backup.ReadRecipients(e.recipients)
	db := filepath.Join(t.TempDir(), "core.db")
	_ = os.WriteFile(db, []byte("x"), 0o600)
	res, err := backup.Create(t.TempDir(), rs, backup.Manifest{Kind: backup.KindCore, CreatedAt: time.Now()}, []backup.Entry{{Name: "core.db", Path: db}})
	if err != nil {
		t.Fatal(err)
	}
	if r := e.restore(t, res.Path, "--yes"); r.code != exitUsage || !strings.Contains(r.stderr, "vos-core backup restore") {
		t.Fatalf("core backup: %d %s", r.code, r.stderr)
	}
	// A PostgreSQL backup does not fit a sqlite module.
	s := newBackupEnv(t, imkerei(t))
	s.recipients, s.identity = e.recipients, e.identity
	s.d.seq = nil
	if r := s.restore(t, good, "--yes"); r.code != exitUsage || !strings.Contains(r.stderr, "backup of a PostgreSQL database") {
		t.Fatalf("sqlite module: %d %s", r.code, r.stderr)
	}
	if slices.ContainsFunc(s.d.seq, isChange) {
		t.Fatalf("docker changed something: %v", s.d.seq)
	}
	// Not installed: the hint names the version to install.
	n := &backupEnv{dir: privateDir(t), out: privateDir(t), d: newFake(), recipients: e.recipients, identity: e.identity}
	if r := n.restore(t, good, "--yes"); r.code != exitUsage || !strings.Contains(r.stderr, "install version 2026.10.0 first") {
		t.Fatalf("not installed: %d %s", r.code, r.stderr)
	}
}

// A failing pg_restore drops the half restored database, starts the
// module again and leaves the old database as it is.
func TestBackupRestorePGRestoreFails(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	path := moduleBackup(t, e, "2026.10.0", []byte("not a dump"))
	e.d.exec = func(_ string, stdin io.Reader, _ io.Writer, args []string) error {
		if args[0] == "pg_restore" {
			_, _ = io.Copy(io.Discard, stdin)
			return &ExecError{Name: "docker exec pg_restore", Err: errors.New("exit status 1"), Stderr: "pg_restore: error: DETAIL: Key (email)=(erika@example.org)"}
		}
		return nil
	}
	ups := e.d.ups
	r := e.restore(t, path, "--yes")
	if r.code != exitRuntime || !strings.Contains(r.stderr, "database is unchanged") {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if strings.Contains(r.stderr, "erika@example.org") {
		t.Fatalf("pg_restore output reached the log: %s", r.stderr)
	}
	last := e.d.execs[len(e.d.execs)-1]
	if !strings.HasSuffix(last, `-c DROP DATABASE IF EXISTS "imkerei_restore"`) {
		t.Fatalf("last exec %q, want the drop of imkerei_restore", last)
	}
	for _, x := range e.d.execs {
		if strings.Contains(x, "RENAME") {
			t.Fatalf("renamed after a failure: %s", x)
		}
	}
	if e.d.ups != ups+1 {
		t.Fatalf("module not started again: ups %d", e.d.ups)
	}
}

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2026.10.0", "2026.10.0", 0},
		{"2026.10.0", "2026.9.5", 1},
		{"2026.9.5", "2026.10.0", -1},
		{"2027.1.0", "2026.12.9", 1},
		{"2026.10.1", "2026.10.10", -1},
	} {
		if got, err := compareVersions(tc.a, tc.b); err != nil || got != tc.want {
			t.Errorf("compareVersions(%s, %s) = %d %v, want %d", tc.a, tc.b, got, err, tc.want)
		}
	}
	if _, err := compareVersions("2026.10", "2026.10.0"); err == nil {
		t.Error("invalid version accepted")
	}
}

// A run killed in the middle of pg_dump leaves the plain dump behind; the
// next create or restore deletes it right after taking the lock.
func TestBackupRemovesStaleDumps(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	stale := func() {
		t.Helper()
		tmp := backupTmpDir(e.dir)
		if err := os.MkdirAll(tmp, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmp, "dump-x"), []byte(fakeDump), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stale()
	r := e.create(t) // assertClean: backup-tmp is empty
	if r.code != 0 {
		t.Fatalf("create: %d %s", r.code, r.stderr)
	}
	stale()
	if r := e.restore(t, strings.TrimSpace(r.stdout), "--yes"); r.code != 0 {
		t.Fatalf("restore: %d %s", r.code, r.stderr)
	}
}

// Without the password of the module role pg_restore cannot log in as it;
// restore stops before it touches the module.
func TestBackupRestoreNeedsPassword(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	path := moduleBackup(t, e, "2026.10.0", []byte(fakeDump))
	if err := os.Remove(filepath.Join(moduleSecretsDir(e.dir, "imkerei"), passwordName)); err != nil {
		t.Fatal(err)
	}
	e.d.execs, e.d.calls = nil, nil
	r := e.restore(t, path, "--yes")
	if r.code != exitRuntime || !strings.Contains(r.stderr, "database password") {
		t.Fatalf("restore: %d %s", r.code, r.stderr)
	}
	if len(e.d.execs) != 0 || slices.ContainsFunc(e.d.calls, func(c string) bool { return strings.HasPrefix(c, "stop ") }) {
		t.Fatalf("docker touched: %v %v", e.d.execs, e.d.calls)
	}
}
