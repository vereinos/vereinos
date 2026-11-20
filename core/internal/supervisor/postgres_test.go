package supervisor

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// readPasswords returns the two credential files of imkerei.
func readPasswords(t *testing.T, dir string) map[string]string {
	t.Helper()
	pw := map[string]string{}
	for _, n := range []string{"db_admin_password", "db_password"} {
		data, err := os.ReadFile(filepath.Join(dir, "secrets", "imkerei", n))
		if err != nil {
			t.Fatal(err)
		}
		pw[n] = string(data)
	}
	return pw
}

var hex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

func TestInstallPostgres(t *testing.T) {
	dir := privateDir(t)
	path := writeManifest(t, imkereiPG(t))
	d := newFake()
	r := runMain(t, d, "install", "--manifest", path, "--dir", dir)
	if r.code != 0 || r.stdout != "Module imkerei 2026.10.0 is running.\n" {
		t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
	}
	if want := []string{"codeberg.org/oerm/vereinos-imkerei:2026.10.0", "docker.io/library/postgres@" + postgresDigest}; !slices.Equal(d.pulls, want) {
		t.Fatalf("pulls %v, want %v", d.pulls, want)
	}
	pw := readPasswords(t, dir)
	for n, p := range pw {
		if !hex64.MatchString(p) {
			t.Errorf("%s: %d characters, not 64 hex digits", n, len(p))
		}
	}
	if pw["db_password"] == pw["db_admin_password"] {
		t.Error("both passwords are equal")
	}
	st, err := readState(filepath.Join(dir, "modules", "imkerei"))
	if err != nil || st.Database != "postgres" {
		t.Fatalf("state: %+v %v", st, err)
	}
	script, err := os.ReadFile(filepath.Join(dir, "modules", "imkerei", "initdb.sql"))
	if err != nil || string(script) != initScript {
		t.Fatalf("init script: %v", err)
	}
	if runtime.GOOS != "windows" {
		for p, want := range map[string]os.FileMode{
			filepath.Join(dir, "secrets"):                                 0o700,
			filepath.Join(dir, "secrets", "imkerei"):                      0o700,
			filepath.Join(dir, "secrets", "imkerei", "db_password"):       0o644,
			filepath.Join(dir, "secrets", "imkerei", "db_admin_password"): 0o644,
			filepath.Join(dir, "modules", "imkerei", "initdb.sql"):        0o644,
			filepath.Join(dir, "modules", "imkerei", "compose.json"):      0o600,
		} {
			if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != want {
				t.Errorf("%s: %v; want mode %v", p, err, want)
			}
		}
	}

	// A second install keeps the credentials, also once the volume exists.
	d.volumes[DBVolume("imkerei")] = true
	if r := runMain(t, d, "install", "--manifest", path, "--dir", dir); r.code != 0 {
		t.Fatalf("second install: %d %s", r.code, r.stderr)
	}
	if again := readPasswords(t, dir); !reflect.DeepEqual(again, pw) {
		t.Fatal("credentials changed on reinstall")
	}
}

// TestInstallPostgresNoSecrets searches everything the supervisor writes
// or hands to Docker for the passwords.
func TestInstallPostgresNoSecrets(t *testing.T) {
	dir := privateDir(t)
	path := writeManifest(t, imkereiPG(t))
	d := newFake()
	var outputs []string
	for _, args := range [][]string{
		{"install", "--manifest", path, "--dir", dir},
		{"list", "--dir", dir},
		{"stop", "imkerei", "--dir", dir},
		{"start", "imkerei", "--dir", dir},
		{"remove", "imkerei", "--dir", dir},
		{"install", "--manifest", path, "--dir", dir},
	} {
		r := runMain(t, d, args...)
		if r.code != 0 {
			t.Fatalf("%v: exit %d, %s", args, r.code, r.stderr)
		}
		outputs = append(outputs, r.stdout, r.stderr)
	}
	pw := readPasswords(t, dir)
	for _, name := range []string{"compose.json", "state.json", "module.json", "initdb.sql"} {
		data, err := os.ReadFile(filepath.Join(dir, "modules", "imkerei", name))
		if err != nil {
			t.Fatal(err)
		}
		outputs = append(outputs, string(data))
	}
	outputs = append(outputs, d.pulls...)
	outputs = append(outputs, d.inspects...)
	outputs = append(outputs, d.upFiles...)
	outputs = append(outputs, d.calls...)
	outputs = append(outputs, d.downFiles...)
	for n, p := range pw {
		for i, out := range outputs {
			if strings.Contains(out, p) {
				t.Errorf("%s found in output %d:\n%s", n, i, out)
			}
		}
	}
}

func TestInstallPostgresSecretsDirRefused(t *testing.T) {
	install := func(t *testing.T, dir string) (result, *fakeDocker) {
		t.Helper()
		d := newFake()
		r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir)
		return r, d
	}
	t.Run("symlink", func(t *testing.T) {
		dir := privateDir(t)
		if err := os.Mkdir(filepath.Join(dir, "secrets"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(t.TempDir(), filepath.Join(dir, "secrets", "imkerei")); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		if r, d := install(t, dir); r.code != 2 || !strings.Contains(r.stderr, "not a symlink") || d.ups != 0 || len(d.pulls) != 0 {
			t.Fatalf("exit %d, ups %d, stderr %s", r.code, d.ups, r.stderr)
		}
		assertNoLock(t, dir)
	})
	t.Run("password file is a symlink", func(t *testing.T) {
		dir := privateDir(t)
		sdir := filepath.Join(dir, "secrets", "imkerei")
		if err := os.MkdirAll(sdir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(filepath.Join(t.TempDir(), "x"), filepath.Join(sdir, "db_password")); err != nil {
			t.Skipf("cannot create a symlink here: %v", err)
		}
		if r, d := install(t, dir); r.code != 2 || !strings.Contains(r.stderr, "regular file") || d.ups != 0 {
			t.Fatalf("exit %d, ups %d, stderr %s", r.code, d.ups, r.stderr)
		}
	})
	if runtime.GOOS == "windows" {
		return
	}
	for _, p := range []string{"secrets", "secrets/imkerei"} {
		t.Run("mode 0755 "+p, func(t *testing.T) {
			dir := privateDir(t)
			if err := os.MkdirAll(filepath.Join(dir, "secrets", "imkerei"), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(dir, filepath.FromSlash(p)), 0o755); err != nil {
				t.Fatal(err)
			}
			if r, d := install(t, dir); r.code != 2 || !strings.Contains(r.stderr, "chmod 700") || d.ups != 0 {
				t.Fatalf("exit %d, ups %d, stderr %s", r.code, d.ups, r.stderr)
			}
		})
	}
}

func TestInstallPostgresVolumeWithoutCredentials(t *testing.T) {
	for _, missing := range [][]string{{"db_admin_password", "db_password"}, {"db_password"}} {
		dir, d := installedPG(t)
		for _, n := range missing {
			if err := os.Remove(filepath.Join(dir, "secrets", "imkerei", n)); err != nil {
				t.Fatal(err)
			}
		}
		ups := d.ups
		r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir)
		if r.code != 1 || !strings.Contains(r.stderr, "vos-supervisor remove imkerei --purge") || !strings.Contains(r.stderr, "vos-db-imkerei") ||
			!strings.Contains(r.stderr, "this deletes the module's database") || d.ups != ups {
			t.Fatalf("%v: exit %d, ups %d, stderr %s", missing, r.code, d.ups, r.stderr)
		}
		for _, n := range missing {
			if exists(filepath.Join(dir, "secrets", "imkerei", n)) {
				t.Fatalf("%s created anew", n)
			}
		}
		assertNoLock(t, dir)
	}
	// The whole secrets/<id> directory gone, as the spec puts it.
	dir, d := installedPG(t)
	if err := os.RemoveAll(filepath.Join(dir, "secrets", "imkerei")); err != nil {
		t.Fatal(err)
	}
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir); r.code != 1 || !strings.Contains(r.stderr, "remove imkerei --purge") {
		t.Fatalf("no secrets directory: exit %d, %s", r.code, r.stderr)
	}
	// Without the volume, missing credentials are simply created.
	dir = privateDir(t)
	if err := os.MkdirAll(filepath.Join(dir, "secrets", "imkerei"), 0o700); err != nil {
		t.Fatal(err)
	}
	if r := runMain(t, newFake(), "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir); r.code != 0 {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
}

func TestInstallPostgresFailures(t *testing.T) {
	cases := []struct {
		name    string
		args    []string
		setup   func(*fakeDocker)
		wantUp  bool
		wantErr string
	}{
		{name: "no-pull without the image", args: []string{"--no-pull"}, setup: func(d *fakeDocker) {
			d.inspectErrs = map[string]error{postgresPullRef: errors.New("docker image inspect: No such image")}
		}, wantErr: "docker pull docker.io/library/postgres@" + postgresDigest},
		{name: "pull fails", setup: func(d *fakeDocker) { d.pullErr = errors.New("docker pull: toomanyrequests") }, wantErr: "toomanyrequests"},
		{name: "db not healthy", setup: func(d *fakeDocker) { d.dbHealth = "unhealthy" }, wantUp: true,
			wantErr: "containers not running after 200ms (module: running, db: running, unhealthy)"},
		{name: "db exited", setup: func(d *fakeDocker) { d.dbState, d.dbHealth = "exited", "unhealthy" }, wantUp: true,
			wantErr: "db: exited, unhealthy"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			d := newFake()
			tc.setup(d)
			r := runMain(t, d, append([]string{"install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir}, tc.args...)...)
			if r.code != 1 || !strings.Contains(r.stderr, tc.wantErr) || (d.ups > 0) != tc.wantUp {
				t.Fatalf("exit %d, ups %d, stderr %q (want %q)", r.code, d.ups, r.stderr, tc.wantErr)
			}
			// A container that does not come up points to its logs.
			if strings.Contains(tc.wantErr, "db: ") && !strings.Contains(r.stderr, "see docker compose -p vos-imkerei -f ") {
				t.Errorf("no hint to the logs: %s", r.stderr)
			}
			if exists(filepath.Join(dir, "modules", "imkerei", "state.json")) {
				t.Fatal("state.json written")
			}
			assertNoLock(t, dir)
		})
	}
}

func TestInstallPostgresNoPull(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkereiPG(t)), "--dir", dir, "--no-pull"); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if len(d.pulls) != 0 || !slices.Contains(d.inspects, "docker.io/library/postgres@"+postgresDigest) {
		t.Fatalf("pulls %v, inspects %v", d.pulls, d.inspects)
	}
}

func TestListPostgres(t *testing.T) {
	dir, d := installedPG(t)
	row := func() []string {
		t.Helper()
		r := runMain(t, d, "list", "--dir", dir)
		if r.code != 0 {
			t.Fatalf("exit %d: %s", r.code, r.stderr)
		}
		lines := strings.Split(strings.TrimSpace(r.stdout), "\n")
		return strings.Fields(lines[1])[3:]
	}
	if got := row(); !slices.Equal(got, []string{"running"}) {
		t.Fatalf("state %v", got)
	}
	d.dbHealth = "starting"
	if got := row(); !slices.Equal(got, []string{"running", "(db:", "running,", "starting)"}) {
		t.Fatalf("state %v", got)
	}
	d.dbHealth = "unhealthy"
	if got := row(); !slices.Equal(got, []string{"running", "(db:", "running,", "unhealthy)"}) {
		t.Fatalf("state %v", got)
	}
	d.dbState = "exited"
	if got := row(); !slices.Equal(got, []string{"running", "(db:", "exited)"}) {
		t.Fatalf("state %v", got)
	}
	d.psState, d.dbState = "exited", "exited"
	if got := row(); !slices.Equal(got, []string{"exited", "(db:", "exited)"}) {
		t.Fatalf("state %v", got)
	}
}

// TestInstallForeignObjects: a network or volume of the module that exists
// but was not created by Compose for vos-<id> stops install (exit 2)
// before anything is written or started.
func TestInstallForeignObjects(t *testing.T) {
	cases := []struct {
		name     string
		manifest func(*testing.T) []byte
		object   string // "<kind> <name>"
		project  string // its Compose project label
	}{
		{"db network of foo-db style neighbour", imkereiPG, "network vos-db-imkerei", "vos-imkerei-db"},
		{"db network without label", imkereiPG, "network vos-db-imkerei", ""},
		{"db volume of another project", imkereiPG, "volume vos-db-imkerei", "vos-other"},
		{"module network", imkereiPG, "network vos-mod-imkerei", "vos-other"},
		{"sqlite volume without label", imkerei, "volume vos-mod-imkerei-data", ""},
		{"module network, no database", noDatabase, "network vos-mod-imkerei", "vos-x"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			d := newFake()
			d.objects = map[string]string{tc.object: tc.project}
			r := runMain(t, d, "install", "--manifest", writeManifest(t, tc.manifest(t)), "--dir", dir)
			kind, name, _ := strings.Cut(tc.object, " ")
			if r.code != 2 || !strings.Contains(r.stderr, "the "+kind+" "+name+" already exists") || !strings.Contains(r.stderr, "not to vos-imkerei") {
				t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
			}
			if tc.project == "" && !strings.Contains(r.stderr, "belongs to no Compose project") {
				t.Errorf("stderr %s", r.stderr)
			}
			if d.ups != 0 || exists(filepath.Join(dir, "secrets", "imkerei", "db_password")) || exists(filepath.Join(dir, "modules", "imkerei", "compose.json")) {
				t.Fatalf("ups %d; credentials or compose.json written", d.ups)
			}
			assertNoLock(t, dir)
		})
	}
}

// Objects of its own project are fine, and their existence counts: an
// own database volume without credentials is the known exit 1.
func TestInstallOwnObjects(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	d.objects = map[string]string{
		"network vos-mod-imkerei": "vos-imkerei",
		"network vos-db-imkerei":  "vos-imkerei",
	}
	path := writeManifest(t, imkereiPG(t))
	if r := runMain(t, d, "install", "--manifest", path, "--dir", dir); r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	want := []string{"network vos-mod-imkerei", "network vos-db-imkerei", "volume vos-db-imkerei"}
	if !slices.Equal(d.objectCalls, want) {
		t.Fatalf("checked %v, want %v", d.objectCalls, want)
	}

	dir = privateDir(t)
	d = newFake()
	d.objects = map[string]string{"volume vos-db-imkerei": "vos-imkerei"}
	if r := runMain(t, d, "install", "--manifest", path, "--dir", dir); r.code != 1 || !strings.Contains(r.stderr, "credentials") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}

	d = newFake()
	d.objectErr = errors.New("Cannot connect to the Docker daemon")
	if r := runMain(t, d, "install", "--manifest", path, "--dir", privateDir(t)); r.code != 1 || !strings.Contains(r.stderr, "Cannot connect") || d.ups != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// A "postgres" module named db would replace its own database service.
func TestInstallPostgresIDdb(t *testing.T) {
	raw := strings.ReplaceAll(strings.Replace(string(imkereiPG(t)), `"id": "imkerei"`, `"id": "db"`, 1), `"imkerei.`, `"db.`)
	if !strings.Contains(raw, `"id": "db"`) {
		t.Fatal("id not replaced")
	}
	d := newFake()
	r := runMain(t, d, "install", "--manifest", writeManifest(t, []byte(raw)), "--dir", privateDir(t))
	if r.code != 2 || !strings.Contains(r.stderr, "database service") || len(d.pulls) != 0 {
		t.Fatalf("exit %d, pulls %v: %s", r.code, d.pulls, r.stderr)
	}
	if _, err := Compose(parseManifest(t, []byte(raw)), testDigest, DBFiles{}, nil, nil); err == nil {
		t.Fatal("Compose accepted a postgres module with ID db")
	}
	sqlite := strings.Replace(raw, `"database": "postgres"`, `"database": "sqlite"`, 1)
	if _, err := Compose(parseManifest(t, []byte(sqlite)), testDigest, DBFiles{}, nil, nil); err != nil {
		t.Fatalf("sqlite module db: %v", err)
	}
}
