package supervisor

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// installed returns a state directory with imkerei installed through the fake.
func installed(t *testing.T) (string, *fakeDocker) {
	t.Helper()
	dir := privateDir(t)
	d := newFake()
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	return dir, d
}

func assertNoLock(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, "lock")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("lock left behind: %v", err)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestStopStart(t *testing.T) {
	dir, d := installed(t)
	mdir := filepath.Join(dir, "modules", "imkerei")
	compose := filepath.Join(mdir, "compose.json")
	before, err := os.ReadFile(filepath.Join(mdir, "state.json"))
	if err != nil {
		t.Fatal(err)
	}

	r := runMain(t, d, "stop", "imkerei", "--dir", dir)
	if r.code != 0 || r.stdout != "Module imkerei is stopped.\n" {
		t.Fatalf("stop: exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
	}
	if want := []string{"stop vos-imkerei " + compose}; !slices.Equal(d.calls, want) {
		t.Fatalf("calls %v, want %v", d.calls, want)
	}
	after, _ := os.ReadFile(filepath.Join(mdir, "state.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("stop changed state.json")
	}
	assertNoLock(t, dir)

	// The --dir flag may also come before the ID.
	r = runMain(t, d, "start", "--dir", dir, "imkerei")
	if r.code != 0 || r.stdout != "Module imkerei 2026.10.0 is running.\n" {
		t.Fatalf("start: exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
	}
	if d.ups != 2 || d.upFiles[1] != "vos-imkerei "+compose {
		t.Fatalf("compose up: %d %v", d.ups, d.upFiles)
	}
	after, _ = os.ReadFile(filepath.Join(mdir, "state.json"))
	if !bytes.Equal(before, after) {
		t.Fatal("start changed state.json")
	}
	assertNoLock(t, dir)

	d.psState = "restarting"
	r = runMain(t, d, "start", "imkerei", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stderr, "docker compose -p vos-imkerei -f ") {
		t.Fatalf("start, not running: exit %d, %s", r.code, r.stderr)
	}
	assertNoLock(t, dir)

	d.stopErr = errors.New("docker compose stop: no answer within 2m0s")
	if r := runMain(t, d, "stop", "imkerei", "--dir", dir); r.code != 1 || !strings.Contains(r.stderr, "no answer") {
		t.Fatalf("stop fails: exit %d, %s", r.code, r.stderr)
	}
	assertNoLock(t, dir)
}

func TestStopStartRefused(t *testing.T) {
	for _, cmd := range []string{"stop", "start"} {
		t.Run(cmd, func(t *testing.T) {
			dir := privateDir(t)
			cases := []struct {
				name  string
				setup func(t *testing.T)
				args  []string
				want  string
			}{
				{name: "not installed", args: []string{cmd, "imkerei", "--dir", dir}, want: "module imkerei is not installed (installed modules: vos-supervisor list)"},
				{name: "no state.json", setup: func(t *testing.T) {
					if err := os.MkdirAll(filepath.Join(dir, "modules", "imkerei"), 0o700); err != nil {
						t.Fatal(err)
					}
				}, args: []string{cmd, "imkerei", "--dir", dir}, want: "module imkerei is not installed (installed modules: vos-supervisor list)"},
				{name: "no ID", args: []string{cmd, "--dir", dir}, want: "exactly one module ID"},
				{name: "two IDs", args: []string{cmd, "imkerei", "kasse", "--dir", dir}, want: "exactly one module ID"},
				{name: "path", args: []string{cmd, "../x", "--dir", dir}, want: "not a module ID"},
				{name: "core", args: []string{cmd, "core", "--dir", dir}, want: "not a module ID"},
			}
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					if tc.setup != nil {
						tc.setup(t)
					}
					d := newFake()
					r := runMain(t, d, tc.args...)
					if r.code != 2 || !strings.Contains(r.stderr, tc.want) {
						t.Fatalf("exit %d, stderr %q, want %q", r.code, r.stderr, tc.want)
					}
					if len(d.calls) != 0 || d.ups != 0 {
						t.Fatalf("docker called: %v, ups %d", d.calls, d.ups)
					}
					assertNoLock(t, dir)
				})
			}
		})
	}
}

func TestRemove(t *testing.T) {
	oidcMsg := "If the module was registered for sign-in, also remove its client in the core: vos-core oidc-client remove imkerei\n"
	keptMsg := "Module imkerei removed; its data was kept (volume vos-mod-imkerei-data). Delete it with: vos-supervisor remove imkerei --purge\n" + oidcMsg
	purgedMsg := "Module imkerei and its data removed.\n" + oidcMsg
	write := func(t *testing.T, mdir string, names ...string) {
		t.Helper()
		if err := os.MkdirAll(mdir, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, n := range names {
			if err := os.WriteFile(filepath.Join(mdir, n), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
	cases := []struct {
		name string
		// setup prepares dir; nil means imkerei installed through the fake.
		setup     func(t *testing.T, dir, mdir string)
		args      []string
		withFile  bool // ComposeDown gets compose.json, not ""
		wantCalls []string
		stdout    string
	}{
		{name: "installed", withFile: true, stdout: keptMsg},
		{name: "installed purge", args: []string{"--purge", "--yes"}, withFile: true, stdout: purgedMsg,
			wantCalls: purgeCalls},
		{name: "already removed, purge", args: []string{"--purge", "--yes"}, stdout: purgedMsg,
			setup:     func(*testing.T, string, string) {},
			wantCalls: purgeCalls},
		{name: "failed first install", withFile: true, stdout: keptMsg,
			setup: func(t *testing.T, _, mdir string) { write(t, mdir, "compose.json", "module.json") }},
		{name: "empty directory", stdout: keptMsg,
			setup: func(t *testing.T, _, mdir string) { write(t, mdir) }},
		{name: "no compose.json", stdout: keptMsg,
			setup: func(t *testing.T, _, mdir string) { write(t, mdir, "state.json", "module.json") }},
		{name: "temporary files left", withFile: true, stdout: keptMsg,
			setup: func(t *testing.T, _, mdir string) {
				write(t, mdir, "state.json", "compose.json", ".state.json.123", ".compose.json.456", ".module.json.789")
			}},
		{name: "flags first", args: []string{"--purge", "--yes"}, withFile: true, stdout: purgedMsg,
			wantCalls: purgeCalls},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var dir string
			d := newFake()
			if tc.setup == nil {
				dir, d = installed(t)
			} else {
				dir = privateDir(t)
				tc.setup(t, dir, filepath.Join(dir, "modules", "imkerei"))
			}
			mdir := filepath.Join(dir, "modules", "imkerei")
			args := append([]string{"remove", "imkerei", "--dir", dir}, tc.args...)
			if tc.name == "flags first" {
				args = append([]string{"remove"}, append(tc.args, "--dir", dir, "imkerei")...)
			}
			r := runMain(t, d, args...)
			if r.code != 0 || r.stdout != tc.stdout {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			file := filepath.Join(dir, ".down-imkerei.json")
			if tc.withFile {
				file = filepath.Join(mdir, "compose.json")
			}
			want := append([]string{"down vos-imkerei " + file}, tc.wantCalls...)
			if !slices.Equal(d.calls, want) {
				t.Fatalf("calls %q, want %q", d.calls, want)
			}
			if !tc.withFile {
				assertDownStub(t, d.downFiles[0])
				if exists(file) {
					t.Fatalf("stub %s left behind", file)
				}
			}
			if exists(mdir) {
				t.Fatalf("%s still there", mdir)
			}
			if !exists(filepath.Join(dir, "modules")) {
				t.Fatal("modules/ removed")
			}
			if !strings.Contains(r.stderr, "vos-core oidc-client remove imkerei") {
				t.Fatalf("no OIDC hint: %s", r.stderr)
			}
			if !strings.Contains(r.stderr, "purge=") {
				t.Fatalf("no log line with purge: %s", r.stderr)
			}
			assertNoLock(t, dir)
			if r := runMain(t, d, "list", "--dir", dir); !strings.Contains(r.stdout, "no modules installed") {
				t.Fatalf("list after remove: %s", r.stdout)
			}
		})
	}
}

// purgeCalls are the Docker calls of remove --purge after compose down.
var purgeCalls = []string{"volume rm vos-mod-imkerei-data", "volume rm vos-db-imkerei"}

// assertDownStub checks the Compose file remove passes when compose.json
// is gone: no service that could start, all module networks to remove
// (the one of a relay over TCP as well).
func assertDownStub(t *testing.T, content string) {
	t.Helper()
	var f struct {
		Name     string
		Services map[string]struct {
			Image    string
			Scale    *int
			Networks []string
		}
		Networks map[string]struct{ Name string }
	}
	if err := json.Unmarshal([]byte(content), &f); err != nil {
		t.Fatalf("stub: %v\n%s", err, content)
	}
	svc, ok := f.Services["down"]
	if f.Name != "vos-imkerei" || len(f.Services) != 1 || !ok || svc.Scale == nil || *svc.Scale != 0 ||
		!slices.Equal(svc.Networks, []string{"vos-mod-imkerei", "vos-db-imkerei", "vos-relay-imkerei"}) ||
		len(f.Networks) != 3 || f.Networks["vos-mod-imkerei"].Name != "vos-mod-imkerei" ||
		f.Networks["vos-db-imkerei"].Name != "vos-db-imkerei" || f.Networks["vos-relay-imkerei"].Name != "vos-relay-imkerei" {
		t.Fatalf("stub:\n%s", content)
	}
}

// installedPG returns a state directory with imkerei (database postgres)
// installed through the fake.
func installedPG(t *testing.T) (string, *fakeDocker) {
	t.Helper()
	dir := privateDir(t)
	d := newFake()
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	d.volumes[DBVolume("imkerei")] = true // Compose created it
	return dir, d
}

func TestStopStartPostgres(t *testing.T) {
	dir, d := installedPG(t)
	if r := runMain(t, d, "stop", "imkerei", "--dir", dir); r.code != 0 {
		t.Fatalf("stop: %d %s", r.code, r.stderr)
	}
	d.dbHealth = "starting"
	r := runMain(t, d, "start", "imkerei", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stderr, "db: running, starting") {
		t.Fatalf("start, db not healthy: exit %d, %s", r.code, r.stderr)
	}
	d.dbHealth = ""
	if r := runMain(t, d, "start", "imkerei", "--dir", dir); r.code != 0 {
		t.Fatalf("start: %d %s", r.code, r.stderr)
	}
}

func TestRemovePostgres(t *testing.T) {
	t.Run("keeps database", func(t *testing.T) {
		dir, d := installedPG(t)
		sdir := filepath.Join(dir, "secrets", "imkerei")
		r := runMain(t, d, "remove", "imkerei", "--dir", dir)
		want := "Module imkerei removed; its database was kept (volume vos-db-imkerei, credentials in " + sdir +
			"). Delete them with: vos-supervisor remove imkerei --purge\n"
		if r.code != 0 || !strings.HasPrefix(r.stdout, want) {
			t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
		}
		if len(d.calls) != 1 || !strings.HasPrefix(d.calls[0], "down ") {
			t.Fatalf("calls: %v", d.calls)
		}
		for _, n := range []string{"db_admin_password", "db_password"} {
			if !exists(filepath.Join(sdir, n)) {
				t.Fatalf("%s deleted", n)
			}
		}
		if exists(filepath.Join(dir, "modules", "imkerei")) {
			t.Fatal("module directory left")
		}
	})
	t.Run("purge", func(t *testing.T) {
		dir, d := installedPG(t)
		sdir := filepath.Join(dir, "secrets", "imkerei")
		var secretsAtDown bool
		d.afterDown = func(string) { secretsAtDown = exists(sdir) }
		r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
		if r.code != 0 || !strings.HasPrefix(r.stdout, "Module imkerei and its data removed.\n") {
			t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
		}
		want := append([]string{"down vos-imkerei " + filepath.Join(dir, "modules", "imkerei", "compose.json")}, purgeCalls...)
		if !slices.Equal(d.calls, want) {
			t.Fatalf("calls %q, want %q", d.calls, want)
		}
		if !secretsAtDown || exists(sdir) || exists(filepath.Join(dir, "modules", "imkerei")) {
			t.Fatalf("secrets at down %v, secrets left %v", secretsAtDown, exists(sdir))
		}
		if !exists(filepath.Join(dir, "secrets")) {
			t.Fatal("secrets/ removed")
		}
		assertNoLock(t, dir)
	})
	t.Run("purge, database volume fails", func(t *testing.T) {
		dir, d := installedPG(t)
		sdir := filepath.Join(dir, "secrets", "imkerei")
		d.volumeErrs = map[string]error{DBVolume("imkerei"): errors.New("docker volume rm: volume is in use")}
		r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
		if r.code != 1 || !strings.Contains(r.stderr, "delete database volume of module imkerei") ||
			!strings.Contains(r.stderr, "run vos-supervisor remove imkerei --purge again to continue") {
			t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
		}
		for _, p := range []string{filepath.Join(sdir, "db_password"), filepath.Join(sdir, "db_admin_password"), filepath.Join(dir, "modules", "imkerei", "state.json")} {
			if !exists(p) {
				t.Fatalf("%s deleted", p)
			}
		}
		assertNoLock(t, dir)
		d.volumeErrs, d.calls = nil, nil
		if r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir); r.code != 0 {
			t.Fatalf("second remove: exit %d, %s", r.code, r.stderr)
		}
		if exists(sdir) || exists(filepath.Join(dir, "modules", "imkerei")) || d.volumes[DBVolume("imkerei")] {
			t.Fatal("second remove did not finish")
		}
	})
	t.Run("purge, foreign file in secrets", func(t *testing.T) {
		dir, d := installedPG(t)
		foreign := filepath.Join(dir, "secrets", "imkerei", "notes.txt")
		if err := os.WriteFile(foreign, []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
		if r.code != 1 || !strings.Contains(r.stderr, "notes.txt") {
			t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
		}
		if !exists(foreign) || !exists(filepath.Join(dir, "modules", "imkerei", "state.json")) {
			t.Fatal("foreign file or state deleted")
		}
	})
	t.Run("already removed, purge", func(t *testing.T) {
		dir, d := installedPG(t)
		if r := runMain(t, d, "remove", "imkerei", "--dir", dir); r.code != 0 {
			t.Fatalf("remove: %d %s", r.code, r.stderr)
		}
		if r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir); r.code != 0 {
			t.Fatalf("purge: %d %s", r.code, r.stderr)
		}
		if exists(filepath.Join(dir, "secrets", "imkerei")) || d.volumes[DBVolume("imkerei")] {
			t.Fatal("database left")
		}
	})
}

func TestRemoveSecretsDirRefused(t *testing.T) {
	t.Run("symlink", func(t *testing.T) {
		dir, d := installedPG(t)
		sdir := filepath.Join(dir, "secrets", "imkerei")
		target := t.TempDir()
		if err := os.Rename(sdir, filepath.Join(target, "moved")); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(target, "moved"), sdir); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		d.calls = nil
		r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
		if r.code != 2 || !strings.Contains(r.stderr, "not a symlink") || len(d.calls) != 0 {
			t.Fatalf("exit %d, calls %v, stderr %s", r.code, d.calls, r.stderr)
		}
		if !exists(filepath.Join(target, "moved", "db_password")) || !exists(filepath.Join(dir, "modules", "imkerei", "state.json")) {
			t.Fatal("something was deleted")
		}
		assertNoLock(t, dir)
	})
	if runtime.GOOS == "windows" {
		return
	}
	t.Run("mode 0755", func(t *testing.T) {
		dir, d := installedPG(t)
		if err := os.Chmod(filepath.Join(dir, "secrets", "imkerei"), 0o755); err != nil {
			t.Fatal(err)
		}
		d.calls = nil
		r := runMain(t, d, "remove", "imkerei", "--dir", dir)
		if r.code != 2 || !strings.Contains(r.stderr, "chmod 700") || len(d.calls) != 0 {
			t.Fatalf("exit %d, calls %v, stderr %s", r.code, d.calls, r.stderr)
		}
	})
}

func TestRemoveStubFails(t *testing.T) {
	dir := privateDir(t)
	// A directory where the stub goes: writing it fails, Docker is not called.
	if err := os.Mkdir(filepath.Join(dir, ".down-imkerei.json"), 0o700); err != nil {
		t.Fatal(err)
	}
	d := newFake()
	r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
	if r.code != 1 || len(d.calls) != 0 {
		t.Fatalf("exit %d, calls %v, stderr %s", r.code, d.calls, r.stderr)
	}
	assertNoLock(t, dir)
}

// TestRemoveStubCleanupFails checks that a failure to delete the stub after
// compose down reaches the result of remove.
func TestRemoveStubCleanupFails(t *testing.T) {
	dir := privateDir(t)
	stub := filepath.Join(dir, ".down-imkerei.json")
	d := newFake()
	// Replace the stub by a non-empty directory, so deleting it fails.
	d.afterDown = func(file string) {
		if err := os.Remove(file); err != nil {
			t.Error(err)
		}
		if err := os.MkdirAll(filepath.Join(file, "x"), 0o700); err != nil {
			t.Error(err)
		}
	}
	r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stderr, "remove "+stub) {
		t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
	}
	if want := append([]string{"down vos-imkerei " + stub}, purgeCalls...); !slices.Equal(d.calls, want) {
		t.Fatalf("calls %q, want %q", d.calls, want)
	}
	assertNoLock(t, dir)
}

func TestRemoveRefused(t *testing.T) {
	cases := []struct {
		name        string
		args        []string // after "remove"; "DIR" becomes the state directory
		stdin       string
		interactive bool
		notInstall  bool
		code        int
		want        string
	}{
		{name: "path", args: []string{"../x", "--dir", "DIR"}, code: 2, want: "not a module ID"},
		{name: "path with purge", args: []string{"../imkerei", "--purge", "--yes", "--dir", "DIR"}, code: 2, want: "not a module ID"},
		{name: "core", args: []string{"core", "--dir", "DIR"}, code: 2, want: "not a module ID"},
		{name: "no ID", args: []string{"--dir", "DIR"}, code: 2, want: "exactly one module ID"},
		{name: "two IDs", args: []string{"imkerei", "kasse", "--dir", "DIR"}, code: 2, want: "exactly one module ID"},
		{name: "unknown flag", args: []string{"imkerei", "--force", "--dir", "DIR"}, code: 2, want: "flag"},
		{name: "not installed", args: []string{"imkerei", "--dir", "DIR"}, notInstall: true, code: 2, want: "module imkerei is not installed (installed modules: vos-supervisor list)"},
		{name: "purge not interactive", args: []string{"imkerei", "--purge", "--dir", "DIR"}, stdin: "imkerei\n", code: 2, want: "--yes"},
		{name: "purge wrong answer", args: []string{"imkerei", "--purge", "--dir", "DIR"}, stdin: "yes\n", interactive: true, code: 2, want: "did not match"},
		{name: "purge empty answer", args: []string{"imkerei", "--purge", "--dir", "DIR"}, interactive: true, code: 2, want: "did not match"},
		{name: "purge answer with spaces", args: []string{"imkerei", "--purge", "--dir", "DIR"}, stdin: " imkerei\n", interactive: true, code: 2, want: "did not match"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := privateDir(t), newFake()
			if !tc.notInstall {
				dir, d = installed(t)
			}
			files, _ := filepath.Glob(filepath.Join(dir, "modules", "*", "*"))
			args := []string{"remove"}
			for _, a := range tc.args {
				args = append(args, strings.ReplaceAll(a, "DIR", dir))
			}
			r := runMainWithInput(t, d, tc.stdin, tc.interactive, args...)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.want) {
				t.Fatalf("exit %d (want %d), stderr %q (want %q)", r.code, tc.code, r.stderr, tc.want)
			}
			if len(d.calls) != 0 {
				t.Fatalf("docker called: %v", d.calls)
			}
			for _, f := range files {
				if !exists(f) {
					t.Fatalf("%s deleted", f)
				}
			}
			assertNoLock(t, dir)
		})
	}
}

func TestRemovePurgeConfirmed(t *testing.T) {
	for _, answer := range []string{"imkerei\n", "imkerei\r\n", "imkerei"} {
		dir, d := installed(t)
		r := runMainWithInput(t, d, answer, true, "remove", "imkerei", "--purge", "--dir", dir)
		if r.code != 0 || !strings.HasPrefix(r.stdout, "Module imkerei and its data removed.\n") {
			t.Fatalf("%q: exit %d, stdout %q, stderr %s", answer, r.code, r.stdout, r.stderr)
		}
		if !strings.Contains(r.stderr, "This permanently deletes the data of module imkerei. Type the module ID to confirm:") {
			t.Fatalf("no prompt: %s", r.stderr)
		}
		if !slices.Contains(d.calls, "volume rm vos-mod-imkerei-data") {
			t.Fatalf("calls: %v", d.calls)
		}
	}
}

func TestRemoveDockerFails(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		setup func(*fakeDocker)
		want  string
		retry string
	}{
		{name: "down", setup: func(d *fakeDocker) {
			d.downErr = errors.New("docker compose down: Cannot connect to the Docker daemon")
		}, want: "Cannot connect", retry: "vos-supervisor remove imkerei"},
		{name: "down timeout", setup: func(d *fakeDocker) { d.downErr = errors.New("docker compose down: no answer within 2m0s") }, want: "no answer", retry: "vos-supervisor remove imkerei"},
		{name: "volume rm", args: []string{"--purge", "--yes"}, setup: func(d *fakeDocker) {
			d.volumeErr = errors.New("docker volume rm: volume is in use")
		}, want: "delete data volume of module imkerei: docker volume rm: volume is in use", retry: "vos-supervisor remove imkerei --purge"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir, d := installed(t)
			tc.setup(d)
			r := runMain(t, d, append([]string{"remove", "imkerei", "--dir", dir}, tc.args...)...)
			if r.code != 1 || !strings.Contains(r.stderr, tc.want) || !strings.Contains(r.stderr, "run "+tc.retry+" again to continue") {
				t.Fatalf("exit %d, stderr %q", r.code, r.stderr)
			}
			for _, n := range []string{"state.json", "compose.json", "module.json"} {
				if !exists(filepath.Join(dir, "modules", "imkerei", n)) {
					t.Fatalf("%s deleted", n)
				}
			}
			assertNoLock(t, dir)
			// A second remove, once Docker works again, finishes the job.
			d.downErr, d.volumeErr = nil, nil
			if r := runMain(t, d, append([]string{"remove", "imkerei", "--dir", dir}, tc.args...)...); r.code != 0 {
				t.Fatalf("second remove: exit %d, %s", r.code, r.stderr)
			}
		})
	}
}

func TestRemoveForeignFile(t *testing.T) {
	dir, d := installed(t)
	mdir := filepath.Join(dir, "modules", "imkerei")
	foreign := filepath.Join(mdir, "notes.txt")
	if err := os.WriteFile(foreign, []byte("mine"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runMain(t, d, "remove", "imkerei", "--dir", dir)
	if r.code != 1 || !strings.Contains(r.stderr, mdir) || !strings.Contains(r.stderr, "notes.txt") {
		t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
	}
	if data, err := os.ReadFile(foreign); err != nil || string(data) != "mine" {
		t.Fatalf("foreign file: %q %v", data, err)
	}
	for _, n := range []string{"state.json", "compose.json", "module.json"} {
		if exists(filepath.Join(mdir, n)) {
			t.Fatalf("%s still there", n)
		}
	}
	assertNoLock(t, dir)
}

func TestRemoveModuleDirRefused(t *testing.T) {
	t.Run("symlink", func(t *testing.T) {
		dir := privateDir(t)
		target := t.TempDir()
		kept := filepath.Join(target, "state.json")
		if err := os.WriteFile(kept, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(dir, "modules"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(target, filepath.Join(dir, "modules", "imkerei")); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		for _, args := range [][]string{{}, {"--purge", "--yes"}} {
			d := newFake()
			r := runMain(t, d, append([]string{"remove", "imkerei", "--dir", dir}, args...)...)
			if r.code != 2 || !strings.Contains(r.stderr, "not a symlink") || len(d.calls) != 0 {
				t.Fatalf("%v: exit %d, calls %v, stderr %s", args, r.code, d.calls, r.stderr)
			}
			if !exists(kept) || !exists(filepath.Join(dir, "modules", "imkerei")) {
				t.Fatal("something was deleted")
			}
			assertNoLock(t, dir)
		}
	})
	if runtime.GOOS == "windows" {
		return
	}
	t.Run("group permissions", func(t *testing.T) {
		dir, d := installed(t)
		mdir := filepath.Join(dir, "modules", "imkerei")
		if err := os.Chmod(mdir, 0o750); err != nil {
			t.Fatal(err)
		}
		d.calls = nil
		r := runMain(t, d, "remove", "imkerei", "--dir", dir)
		if r.code != 2 || !strings.Contains(r.stderr, "chmod 700") || len(d.calls) != 0 {
			t.Fatalf("exit %d, calls %v, stderr %s", r.code, d.calls, r.stderr)
		}
		if !exists(filepath.Join(mdir, "state.json")) {
			t.Fatal("state.json deleted")
		}
		assertNoLock(t, dir)
	})
}

func TestLifecycleLocked(t *testing.T) {
	for _, args := range [][]string{{"stop", "imkerei"}, {"start", "imkerei"}, {"remove", "imkerei"}, {"remove", "imkerei", "--purge", "--yes"}} {
		dir, d := installed(t)
		lockFile := filepath.Join(dir, "lock")
		if err := os.WriteFile(lockFile, []byte("123\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		r := runMain(t, d, append(args, "--dir", dir)...)
		if r.code != 1 || !strings.Contains(r.stderr, lockFile) || len(d.calls) != 0 || d.ups != 1 {
			t.Fatalf("%v: exit %d, calls %v, ups %d, stderr %s", args, r.code, d.calls, d.ups, r.stderr)
		}
		if data, err := os.ReadFile(lockFile); err != nil || string(data) != "123\n" {
			t.Fatalf("%v: lock file touched: %q %v", args, data, err)
		}
		if !exists(filepath.Join(dir, "modules", "imkerei", "state.json")) {
			t.Fatalf("%v: state.json deleted", args)
		}
	}
}
