package supervisor

import (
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

// allEnv is a state directory with the modules of TestBackupCreateAll:
// imkerei and kasse with postgres, archiv with postgres whose db is
// stopped, chor with sqlite (running) and info without a database.
func allEnv(t *testing.T) *backupEnv {
	t.Helper()
	e := newBackupEnv(t, imkereiPG(t))
	for id, raw := range map[string][]byte{
		"kasse":  []byte(strings.ReplaceAll(string(imkereiPG(t)), "imkerei", "kasse")),
		"archiv": []byte(strings.ReplaceAll(string(imkereiPG(t)), "imkerei", "archiv")),
		"chor":   []byte(strings.ReplaceAll(string(imkerei(t)), "imkerei", "chor")),
		"info":   []byte(strings.ReplaceAll(string(noDatabase(t)), "imkerei", "info")),
	} {
		if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, raw), "--dir", e.dir); r.code != 0 {
			t.Fatalf("install %s: %d %s", id, r.code, r.stderr)
		}
	}
	e.d.dbStates = map[string]string{Project("archiv"): "exited"}
	e.d.execs = nil
	return e
}

// oldBackups writes n backups of module id older than the 14 days of the
// rotation into e.out and returns their names.
func oldBackups(t *testing.T, e *backupEnv, id string, n int) []string {
	t.Helper()
	var names []string
	for i := range n {
		name := backup.FileName(backup.ModuleKind(id), time.Date(2026, 9, 1+i, 3, 0, 0, 0, time.UTC))
		if err := os.WriteFile(filepath.Join(e.out, name), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	return names
}

func TestBackupCreateAll(t *testing.T) {
	pgDumpFails := func(id string) func(string, io.Reader, io.Writer, []string) error {
		return func(container string, _ io.Reader, stdout io.Writer, args []string) error {
			if container == DBContainer(id) {
				return &ExecError{Name: "docker exec pg_dump", Err: errors.New("exit status 1"), Stderr: "pg_dump: error: connection failed"}
			}
			_, err := io.WriteString(stdout, "PGDMP "+args[len(args)-1])
			return err
		}
	}
	cases := []struct {
		name  string
		setup func(e *backupEnv) []string
		want  int
		// backedUp are the modules with a new backup, in this order.
		backedUp []string
		stderr   []string
		// runs are the run markers afterwards: "ok" or the code.
		runs map[string]string
	}{
		{"mixed modules", nil, 0, []string{"chor", "imkerei", "kasse"}, []string{
			`msg="db not running, skipped; older backups kept" module=archiv db=exited`,
			`msg="module has no database of its own, skipped" module=info`,
			"vos-supervisor: backed up 3, skipped 2, failed: none",
		}, map[string]string{"chor": "ok", "imkerei": "ok", "kasse": "ok"}},
		{"pg_dump of one module fails", func(e *backupEnv) []string {
			e.d.exec = pgDumpFails("imkerei")
			return nil
		}, exitRuntime, []string{"chor", "kasse"}, []string{
			"module=imkerei", "connection failed",
			"vos-supervisor: backed up 2, skipped 2, failed: imkerei",
		}, map[string]string{"chor": "ok", "imkerei": CodeFailed, "kasse": "ok"}},
		{"db running but not healthy", func(e *backupEnv) []string {
			e.d.dbHealth = "starting"
			return nil
		}, exitRuntime, []string{"chor"}, []string{"vos-supervisor: backed up 1, skipped 2, failed: imkerei, kasse"}, map[string]string{"chor": "ok", "imkerei": CodeFailed, "kasse": CodeFailed}},
		{"module locked", func(e *backupEnv) []string {
			// The lock of the state directory belongs to another run.
			if err := os.WriteFile(lockPath(e.dir), []byte("1\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = os.Remove(lockPath(e.dir)) })
			return nil
		}, exitRuntime, nil, []string{"another vos-supervisor run is active", "backed up 0, skipped 1, failed: archiv, chor, imkerei, kasse"},
			map[string]string{"archiv": CodeLocked, "chor": CodeLocked, "imkerei": CodeLocked, "kasse": CodeLocked}},
		{"missing recipients file", func(e *backupEnv) []string {
			return []string{"--recipients", filepath.Join(e.out, "none.txt")}
		}, exitUsage, nil, []string{"keygen"}, nil},
		{"backup directory 0755", func(e *backupEnv) []string {
			if err := os.Chmod(e.out, 0o755); err != nil {
				t.Fatal(err)
			}
			return nil
		}, exitUsage, nil, []string{"chmod 700"}, nil},
		{"--all with a module ID", func(*backupEnv) []string { return []string{"imkerei"} }, exitUsage, nil, []string{"either --all or one module ID"}, nil},
		{"keep-days 0", func(*backupEnv) []string { return []string{"--keep-days", "0"} }, exitUsage, nil, []string{"--keep-days"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "backup directory 0755" && runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			e := allEnv(t)
			oldArchiv := oldBackups(t, e, "archiv", 4)
			oldImkerei := oldBackups(t, e, "imkerei", 4)
			var extra []string
			if tc.setup != nil {
				extra = tc.setup(e)
			}
			psBefore := e.d.psCalls
			r := runMain(t, e.d, append([]string{"backup", "create", "--all", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients}, extra...)...)
			if tc.name != "module locked" {
				e.assertClean(t)
			}
			if r.code != tc.want {
				t.Fatalf("exit %d, want %d\nstdout %q\n%s", r.code, tc.want, r.stdout, r.stderr)
			}
			for _, s := range tc.stderr {
				if !strings.Contains(r.stderr, s) {
					t.Errorf("stderr lacks %q:\n%s", s, r.stderr)
				}
			}
			var want []string
			for _, id := range tc.backedUp {
				want = append(want, filepath.Join(e.out, "vereinos-module-"+id+"-20261023T100000Z.tar.age"))
			}
			if got := strings.Fields(r.stdout); !slices.Equal(got, want) {
				t.Fatalf("stdout %q, want the paths %q", r.stdout, want)
			}
			for _, p := range want {
				if _, err := os.Stat(p); err != nil {
					t.Fatal(err)
				}
			}
			// Rotation runs only after a backup of the same module.
			for _, name := range oldArchiv {
				if _, err := os.Stat(filepath.Join(e.out, name)); err != nil {
					t.Fatalf("old backup of the skipped module deleted: %v", err)
				}
			}
			kept := 0
			for _, name := range oldImkerei {
				if _, err := os.Stat(filepath.Join(e.out, name)); err == nil {
					kept++
				}
			}
			if wantKept := map[bool]int{true: 2, false: 4}[slices.Contains(tc.backedUp, "imkerei")]; kept != wantKept {
				t.Fatalf("%d old backups of imkerei kept, want %d", kept, wantKept)
			}
			// No pg_dump for skipped modules; nothing at all after a failed check.
			for _, x := range e.d.execs {
				if strings.HasPrefix(x, DBContainer("archiv")) || strings.HasPrefix(x, DBContainer("chor")) || strings.HasPrefix(x, DBContainer("info")) {
					t.Fatalf("docker exec for a skipped module: %s", x)
				}
			}
			if tc.want == exitUsage && (len(e.d.execs) > 0 || e.d.psCalls != psBefore) {
				t.Fatalf("docker touched after a failed check: execs %v, ps %d", e.d.execs, e.d.psCalls-psBefore)
			}
			assertRuns(t, e.out, tc.runs)
		})
	}
}

func TestBackupCreateAllWithoutModules(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	empty := privateDir(t)
	for _, dir := range []string{empty, filepath.Join(empty, "missing")} {
		r := runMain(t, e.d, "backup", "create", "--all", "--dir", dir, "--out-dir", e.out, "--recipients", e.recipients)
		if r.code != 0 || r.stdout != "" || !strings.Contains(r.stderr, "no modules installed, nothing to back up") {
			t.Fatalf("%s: exit %d, stdout %q\n%s", dir, r.code, r.stdout, r.stderr)
		}
	}
	if _, err := os.Stat(filepath.Join(empty, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("--all created the state directory: %v", err)
	}
}

// A broken state.json fails that module only.
func TestBackupCreateAllBrokenState(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	kasse := []byte(strings.ReplaceAll(string(imkereiPG(t)), "imkerei", "kasse"))
	if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, kasse), "--dir", e.dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	if err := os.WriteFile(statePath(moduleDir(e.dir, "kasse")), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runMain(t, e.d, "backup", "create", "--all", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients)
	if r.code != exitRuntime || !strings.Contains(r.stderr, "backed up 1, skipped 0, failed: kasse") || strings.Count(r.stdout, "\n") != 1 {
		t.Fatalf("exit %d, stdout %q\n%s", r.code, r.stdout, r.stderr)
	}
}

// assertRuns checks the run markers of the modules in out: want maps each
// module to "ok" or the code of its failed run; others have none.
func assertRuns(t *testing.T, out string, want map[string]string) {
	t.Helper()
	runs, err := backup.ReadRuns(out)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for kind, r := range runs {
		id, _ := backup.ModuleID(kind)
		if !r.At.Equal(time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC)) {
			t.Errorf("%s: marker at %v", id, r.At)
		}
		got[id] = r.Code
		if r.Result == backup.RunOK {
			got[id] = "ok"
		}
	}
	if len(got) != len(want) {
		t.Fatalf("run markers %v, want %v", got, want)
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("run marker of %s: %q, want %q", id, got[id], w)
		}
	}
}
