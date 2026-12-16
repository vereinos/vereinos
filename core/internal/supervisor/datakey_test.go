package supervisor

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
)

// testKey and otherKey are data keys as the core derives them.
var (
	testKey  = bytes.Repeat([]byte{0xa5}, dataKeySize)
	otherKey = bytes.Repeat([]byte{0x5a}, dataKeySize)
)

func b64(k []byte) string { return base64.RawURLEncoding.EncodeToString(k) }

// withDataKey returns raw with "data_key": true.
func withDataKey(t *testing.T, raw []byte) []byte {
	t.Helper()
	out := bytes.Replace(raw, []byte(`"egress": `), []byte(`"data_key": true, "egress": `), 1)
	if bytes.Equal(out, raw) {
		t.Fatal("no egress in the manifest")
	}
	return out
}

// keyEnvOf is an Env of the tests with the fake d, now as its clock and
// the log in logs.
func keyEnvOf(t *testing.T, d *fakeDocker, now time.Time) Env {
	t.Helper()
	return Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Getenv: func(string) string { return "" },
		Now: func() time.Time { return now }, WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond,
		SettleTime: 20 * time.Millisecond, Executable: fakeExecutable(t)}
}

// installKeyed installs raw into dir with key, as a job of serve does.
func installKeyed(t *testing.T, d *fakeDocker, dir string, raw, key []byte) {
	t.Helper()
	err := installFromManifest(context.Background(), keyEnvOf(t, d, time.Now()), slog.New(slog.NewTextHandler(io.Discard, nil)), raw,
		installOptions{manifest: "module.json", dir: dir, dataKey: key})
	if err != nil {
		t.Fatalf("install: %v", err)
	}
}

func assertMode(t *testing.T, path string, want os.FileMode) {
	t.Helper()
	fi, err := os.Lstat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fi.Mode().Perm(); got != want {
		t.Fatalf("%s: mode %o, want %o", path, got, want)
	}
}

func readText(t *testing.T, path string) string {
	t.Helper()
	return string(readFile(t, path))
}

func TestDecodeDataKey(t *testing.T) {
	for _, tc := range []struct {
		name, in string
		ok       bool
	}{
		{"valid", b64(testKey), true},
		{"all characters", "AZaz09_-" + strings.Repeat("A", 34) + "A", true},
		{"padding", b64(testKey) + "=", false},
		{"short", b64(testKey)[:42], false},
		{"long", b64(testKey) + "A", false},
		{"standard base64", strings.Repeat("+", 43), false},
		{"empty", "", false},
		{"trailing bits", strings.Repeat("A", 42) + "B", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k, ok := decodeDataKey(tc.in)
			if ok != tc.ok || (ok && len(k) != dataKeySize) {
				t.Fatalf("decodeDataKey(%q) = %x, %v; want ok %v", tc.in, k, ok, tc.ok)
			}
		})
	}
}

// Acceptance 5: a module with data_key gets both secrets and their
// variables; the files come back through composeInputs, "$" included.
func TestComposeDataKey(t *testing.T) {
	keys := &DataKeyFiles{DataKey: "/st$te/secrets/imkerei/data_key", RestoredAt: "/st$te/secrets/imkerei/restored_at"}
	m := parseManifest(t, withDataKey(t, imkerei(t)))
	out, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, nil, keys)
	if err != nil {
		t.Fatal(err)
	}
	var f composeFile
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	svc := f.Services["imkerei"]
	if !slices.Equal(svc.Secrets, []string{dataKeyName, restoredAtName}) ||
		f.Secrets[dataKeyName].File != "/st$$te/secrets/imkerei/data_key" || f.Secrets[restoredAtName].File != "/st$$te/secrets/imkerei/restored_at" ||
		svc.Environment["VOS_DATA_KEY_FILE"] != "/run/secrets/data_key" || svc.Environment["VOS_RESTORED_AT_FILE"] != "/run/secrets/restored_at" {
		t.Fatalf("compose.json:\n%s", out)
	}
	if _, _, got, err := composeInputs(out, "imkerei"); err != nil || *got != *keys {
		t.Fatalf("composeInputs: %+v %v", got, err)
	}
	// The same file as without data_key, plus the secrets and variables.
	plain, err := Compose(parseManifest(t, imkerei(t)), m.Image+"@"+testDigest, DBFiles{}, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	var p composeFile
	if err := json.Unmarshal(plain, &p); err != nil {
		t.Fatal(err)
	}
	if _, _, got, err := composeInputs(plain, "imkerei"); err != nil || got != nil {
		t.Fatalf("composeInputs without data key: %+v %v", got, err)
	}
	f.Secrets = nil
	svc.Secrets = nil
	delete(svc.Environment, "VOS_DATA_KEY_FILE")
	delete(svc.Environment, "VOS_RESTORED_AT_FILE")
	f.Services["imkerei"] = svc
	if a, b := mustJSON(t, f), mustJSON(t, p); a != b {
		t.Fatalf("data_key changes more than its secrets:\n%s\n%s", a, b)
	}

	// With a database and sign-in, after their secrets.
	pg := parseManifest(t, withDataKey(t, imkereiPGIngress(t)))
	ing := testIngress(t)
	ing.SignIn = &SignInFiles{ModuleURL: "https://imkerei-k7m2qx9a.verein.example", Issuer: "https://verein.example", SecretFile: "/state/oidc", Rev: "r1"}
	out, err = Compose(pg, pg.Image+"@"+testDigest, testDBFiles(t), ing, keys)
	if err != nil {
		t.Fatal(err)
	}
	f = composeFile{}
	if err := json.Unmarshal(out, &f); err != nil {
		t.Fatal(err)
	}
	if got := f.Services["imkerei"].Secrets; !slices.Equal(got, []string{passwordName, oidcSecretName, dataKeyName, restoredAtName}) {
		t.Fatalf("secrets %q", got)
	}
	if len(f.Secrets) != 5 || slices.Contains(f.Services[dbService].Secrets, dataKeyName) || slices.Contains(f.Services[relayService].Secrets, dataKeyName) {
		t.Fatalf("secrets %+v, db %q", f.Secrets, f.Services[dbService].Secrets)
	}

	for name, call := range map[string]func() error{
		"data_key without files": func() error { _, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, nil, nil); return err },
		"files without data_key": func() error {
			_, err := Compose(parseManifest(t, imkerei(t)), m.Image+"@"+testDigest, DBFiles{}, nil, keys)
			return err
		},
		"relative path": func() error {
			_, err := Compose(m, m.Image+"@"+testDigest, DBFiles{}, nil, &DataKeyFiles{DataKey: "data_key", RestoredAt: "/x/restored_at"})
			return err
		},
	} {
		if call() == nil {
			t.Errorf("%s: want an error", name)
		}
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	out, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// keyEnv is serve's job handler on a state directory, with a catalog
// holding raw.
type keyEnv struct {
	dir, out, recipients string
	d                    *fakeDocker
	logs                 *lockedBuffer
	h                    *jobsHandler
}

func newKeyEnv(t *testing.T, raw []byte) *keyEnv {
	t.Helper()
	e := &keyEnv{dir: filepath.Join(privateDir(t), "state"), out: privateDir(t), d: newFake(), logs: &lockedBuffer{}}
	e.recipients = filepath.Join(t.TempDir(), "recipients.txt")
	if _, _, err := backup.Keygen(e.recipients, time.Now()); err != nil {
		t.Fatal(err)
	}
	env := keyEnvOf(t, e.d, time.Now())
	env.Getenv = func(k string) string {
		if k == "VOS_BACKUP_DIR" {
			return e.out
		}
		return ""
	}
	log := slog.New(slog.NewTextHandler(e.logs, nil))
	e.h = &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, dir: e.dir,
		catalog: catalogSource{dir: pinnedCatalogDir(t, raw)}, recipients: e.recipients, env: env, log: log}
	return e
}

// request is the bound body of action for imkerei with data_key key ("" for none).
func (e *keyEnv) request(t *testing.T, action, key string) string {
	t.Helper()
	body := boundRequest(action, catalogModule(t, getCatalog(t, e.h), "imkerei"))
	if key != "" {
		body = strings.TrimSuffix(body, "}") + `,"data_key":"` + key + `"}`
	}
	return body
}

// run posts body, waits for the job and returns it.
func (e *keyEnv) run(t *testing.T, body string) Job {
	t.Helper()
	rec := post(e.h, body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("%s: %d %s", body, rec.Code, rec.Body)
	}
	e.h.runner.wait()
	return e.h.runner.list()[0]
}

// assertNoKeyIn fails if s holds testKey or otherKey in any form.
func assertNoKeyIn(t *testing.T, what, s string) {
	t.Helper()
	for _, k := range [][]byte{testKey, otherKey} {
		for _, form := range []string{b64(k), base64.StdEncoding.EncodeToString(k), hex.EncodeToString(k), string(k)} {
			if strings.Contains(s, form) {
				t.Fatalf("%s holds a data key:\n%s", what, s)
			}
		}
	}
}

// Acceptance 5, 6, 11, 12: install, reinstall and remove of a module with
// data_key through the jobs of serve.
func TestDataKeyInstallRemove(t *testing.T) {
	e := newKeyEnv(t, withDataKey(t, imkerei(t)))
	sdir := moduleSecretsDir(e.dir, "imkerei")
	keyFile, markFile := filepath.Join(sdir, dataKeyName), filepath.Join(sdir, restoredAtName)

	if j := e.run(t, e.request(t, ActionInstall, b64(testKey))); j.State != JobSucceeded {
		t.Fatalf("install: %+v\n%s", j, e.logs.String())
	}
	if got := readText(t, keyFile); got != string(testKey) {
		t.Fatalf("data_key %x", got)
	}
	if got := readText(t, markFile); got != "" {
		t.Fatalf("restored_at %q", got)
	}
	// 0644: the module reads the bind mount as another user; the 0700
	// directories keep everyone else on the host out.
	assertMode(t, keyFile, 0o644)
	assertMode(t, markFile, 0o644)
	assertMode(t, sdir, 0o700)
	assertMode(t, secretsDir(e.dir), 0o700)
	compose := readText(t, composePath(e.dir, "imkerei"))
	for _, s := range []string{`"data_key": {`, `"restored_at": {`, keyFile, markFile, `"VOS_DATA_KEY_FILE": "/run/secrets/data_key"`, `"VOS_RESTORED_AT_FILE": "/run/secrets/restored_at"`} {
		if !strings.Contains(compose, s) {
			t.Fatalf("compose.json lacks %q:\n%s", s, compose)
		}
	}
	keyInfo, err := os.Stat(keyFile)
	if err != nil {
		t.Fatal(err)
	}

	// The same install again does not write the key again.
	if j := e.run(t, e.request(t, ActionInstall, b64(testKey))); j.State != JobSucceeded {
		t.Fatalf("install again: %+v\n%s", j, e.logs.String())
	}
	if again, err := os.Stat(keyFile); err != nil || !os.SameFile(keyInfo, again) {
		t.Fatalf("data_key written again: %v", err)
	}

	// Another key is never written over the one there.
	ups := e.d.ups
	e.d.pulls = nil
	j := e.run(t, e.request(t, ActionInstall, b64(otherKey)))
	if j.State != JobFailed || j.Code != CodeDataKeyChanged {
		t.Fatalf("install with another key: %+v", j)
	}
	if got := readText(t, keyFile); got != string(testKey) || e.d.ups != ups || len(e.d.pulls) != 0 {
		t.Fatalf("data_key %x, ups %d, pulls %q", got, e.d.ups, e.d.pulls)
	}

	// Remove without purge: the key goes, the mark stays with the data.
	if err := os.WriteFile(markFile, []byte("2026-10-01T03:00:00Z\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if j := e.run(t, `{"action":"remove","module":"imkerei","purge":false}`); j.State != JobSucceeded {
		t.Fatalf("remove: %+v\n%s", j, e.logs.String())
	}
	if exists(keyFile) || readText(t, markFile) != "2026-10-01T03:00:00Z\n" {
		t.Fatalf("after remove: data_key %v, restored_at %q", exists(keyFile), readText(t, markFile))
	}
	// The same core.key gives the same key again; the mark is kept.
	if j := e.run(t, e.request(t, ActionInstall, b64(testKey))); j.State != JobSucceeded {
		t.Fatalf("reinstall: %+v\n%s", j, e.logs.String())
	}
	if readText(t, keyFile) != string(testKey) || readText(t, markFile) != "2026-10-01T03:00:00Z\n" {
		t.Fatal("reinstall changed the key or the mark")
	}

	// Purge deletes both and secrets/<id>.
	if j := e.run(t, `{"action":"remove","module":"imkerei","purge":true,"confirm":"imkerei"}`); j.State != JobSucceeded {
		t.Fatalf("purge: %+v\n%s", j, e.logs.String())
	}
	if exists(sdir) {
		t.Fatalf("%s stays", sdir)
	}

	// Without a key the job fails, nothing is installed.
	if j := e.run(t, e.request(t, ActionInstall, "")); j.State != JobFailed {
		t.Fatalf("install without key: %+v", j)
	}
	if exists(moduleDir(e.dir, "imkerei")) || exists(sdir) {
		t.Fatal("install without key left files")
	}
	assertNoKeyIn(t, "the log", e.logs.String())
}

// Acceptance 7: the command line cannot install a module with data_key.
func TestDataKeyCLIInstall(t *testing.T) {
	dir := privateDir(t)
	d := newFake()
	r := runMain(t, d, "install", "--manifest", writeManifest(t, withDataKey(t, imkerei(t))), "--dir", dir)
	if r.code != exitUsage || !strings.Contains(r.stderr, "install it through the core") {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
	if d.ups != 0 || len(d.pulls) != 0 || exists(moduleSecretsDir(dir, "imkerei")) {
		t.Fatalf("ups %d, pulls %q", d.ups, d.pulls)
	}
	// A key for a module that asks for none is refused as well.
	err := installFromManifest(context.Background(), keyEnvOf(t, d, time.Now()), slog.New(slog.NewTextHandler(io.Discard, nil)), imkerei(t),
		installOptions{manifest: "module.json", dir: dir, dataKey: testKey})
	if err == nil || d.ups != 0 {
		t.Fatalf("key for a module without data_key: %v", err)
	}
}

// Acceptance 4: data_key only in its shape, only for install and update,
// and only for a module that asks for it.
func TestServeRefusesDataKey(t *testing.T) {
	e := newKeyEnv(t, imkerei(t))
	k := `,"data_key":"` + b64(testKey) + `"`
	for _, tc := range []struct{ name, body string }{
		{"remove", `{"action":"remove","module":"imkerei","purge":false` + k + `}`},
		{"backup", `{"action":"backup","module":"imkerei"` + k + `}`},
		{"backup all", `{"action":"backup","all":true` + k + `}`},
		{"start", `{"action":"start","module":"imkerei"` + k + `}`},
		{"stop", `{"action":"stop","module":"imkerei"` + k + `}`},
		{"transport", `{"action":"transport","updates":[{"module":"imkerei","version":"2026.11.0"}]` + k + `}`},
		{"install, short", e.request(t, ActionInstall, b64(testKey)[:42])},
		{"install, padding", e.request(t, ActionInstall, b64(testKey)+"=")},
		{"install, standard base64", e.request(t, ActionInstall, strings.Repeat("/", 43))},
		{"install, a number", strings.TrimSuffix(e.request(t, ActionInstall, ""), "}") + `,"data_key":1}`},
		{"update, too long", e.request(t, ActionUpdate, b64(testKey)+"AAAA")},
		{"install of a module without data_key", e.request(t, ActionInstall, b64(testKey))},
		{"update of a module without data_key", e.request(t, ActionUpdate, b64(testKey))},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := post(e.h, tc.body)
			if rec.Code != http.StatusBadRequest || errorOf(t, rec) != "invalid_request" {
				t.Fatalf("%d %s", rec.Code, rec.Body)
			}
		})
	}
	if len(e.h.runner.list()) != 0 || len(e.d.calls) != 0 || e.d.ups != 0 {
		t.Fatalf("jobs %+v, calls %q", e.h.runner.list(), e.d.calls)
	}
	assertNoKeyIn(t, "the log", e.logs.String())
}

// Acceptance 6 and 7: an update with another key changes nothing; one
// without a key (command line, transport) keeps the file there.
func TestDataKeyUpdate(t *testing.T) {
	installed := withDataKey(t, noDatabase(t))
	newer := func(e *keyEnv) {
		e.h.catalog = catalogSource{dir: catalogDir(t, withVersion(installed, newVersion))}
		addPin(t, e.h.catalog.dir, "imkerei", pinJSON(newVersion, otherDigest))
		e.d.image.RepoDigests = []string{imkereiRepo + "@" + otherDigest}
	}
	t.Run("another key", func(t *testing.T) {
		e := newKeyEnv(t, installed)
		if j := e.run(t, e.request(t, ActionInstall, b64(testKey))); j.State != JobSucceeded {
			t.Fatalf("install: %+v\n%s", j, e.logs.String())
		}
		keyFile := filepath.Join(moduleSecretsDir(e.dir, "imkerei"), dataKeyName)
		newer(e)
		before := moduleFileContents(t, e.dir)
		e.d.seq, e.d.pulls, e.d.calls = nil, nil, nil
		j := e.run(t, e.request(t, ActionUpdate, b64(otherKey)))
		if j.State != JobFailed || j.Code != CodeDataKeyChanged {
			t.Fatalf("update: %+v\n%s", j, e.logs.String())
		}
		if readText(t, keyFile) != string(testKey) || len(e.d.seq) != 0 || len(e.d.pulls) != 0 || !equalContents(before, moduleFileContents(t, e.dir)) {
			t.Fatalf("changed: seq %q pulls %q", e.d.seq, e.d.pulls)
		}
		if exists(previousDir(e.dir, "imkerei")) || exists(updateMarkerPath(e.dir, "imkerei")) {
			t.Fatal("update began")
		}
		assertNoKeyIn(t, "the log", e.logs.String())

		// With the same key the update runs.
		if j := e.run(t, e.request(t, ActionUpdate, b64(testKey))); j.State != JobSucceeded {
			t.Fatalf("update: %+v\n%s", j, e.logs.String())
		}
		if compose := readText(t, composePath(e.dir, "imkerei")); !strings.Contains(compose, keyFile) || !strings.Contains(compose, newVersion) {
			t.Fatalf("compose.json:\n%s", compose)
		}
	})

	t.Run("command line keeps the file", func(t *testing.T) {
		e := newKeyEnv(t, installed)
		if j := e.run(t, e.request(t, ActionInstall, b64(testKey))); j.State != JobSucceeded {
			t.Fatalf("install: %+v\n%s", j, e.logs.String())
		}
		newer(e)
		r := runMain(t, e.d, "update", "imkerei", "--dir", e.dir, "--catalog", e.h.catalog.dir, "--recipients", e.recipients, "--out-dir", e.out)
		if r.code != 0 {
			t.Fatalf("update: %d %s", r.code, r.stderr)
		}
		keyFile := filepath.Join(moduleSecretsDir(e.dir, "imkerei"), dataKeyName)
		compose := readText(t, composePath(e.dir, "imkerei"))
		if readText(t, keyFile) != string(testKey) || !strings.Contains(compose, keyFile) || !strings.Contains(compose, `"VOS_DATA_KEY_FILE"`) {
			t.Fatalf("compose.json:\n%s", compose)
		}
	})

	t.Run("command line, new version asks for a key", func(t *testing.T) {
		e := newKeyEnv(t, noDatabase(t))
		if j := e.run(t, e.request(t, ActionInstall, "")); j.State != JobSucceeded {
			t.Fatalf("install: %+v\n%s", j, e.logs.String())
		}
		newer(e)
		before := moduleFileContents(t, e.dir)
		r := runMain(t, e.d, "update", "imkerei", "--dir", e.dir, "--catalog", e.h.catalog.dir, "--recipients", e.recipients, "--out-dir", e.out)
		if r.code != exitUsage || !strings.Contains(r.stderr, "update it through the core") || !equalContents(before, moduleFileContents(t, e.dir)) {
			t.Fatalf("update: %d %s", r.code, r.stderr)
		}
		// Through the core the key comes with the update.
		if j := e.run(t, e.request(t, ActionUpdate, b64(testKey))); j.State != JobSucceeded {
			t.Fatalf("update: %+v\n%s", j, e.logs.String())
		}
		sdir := moduleSecretsDir(e.dir, "imkerei")
		if readText(t, filepath.Join(sdir, dataKeyName)) != string(testKey) || readText(t, filepath.Join(sdir, restoredAtName)) != "" {
			t.Fatal("update did not write the key and the mark")
		}
		if compose := readText(t, composePath(e.dir, "imkerei")); !strings.Contains(compose, `"VOS_RESTORED_AT_FILE"`) {
			t.Fatalf("compose.json:\n%s", compose)
		}
	})
}

// markWatch records the restore mark at every compose up of d.
type markWatch struct {
	path string
	seen []string
}

func watchMark(d *fakeDocker, path string) *markWatch {
	w := &markWatch{path: path}
	d.afterUp = func() {
		data, _ := os.ReadFile(path)
		w.seen = append(w.seen, string(data))
	}
	return w
}

// keyedBackupEnv is newBackupEnv for raw with data_key.
func keyedBackupEnv(t *testing.T, raw []byte) *backupEnv {
	t.Helper()
	e := &backupEnv{dir: privateDir(t), out: privateDir(t), d: newFake()}
	installKeyed(t, e.d, e.dir, raw, testKey)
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

// Acceptance 8 and 10: backup restore writes the time of the backup into
// the restore mark before the module starts, in place; the backup holds
// neither file.
func TestRestoreWritesMark(t *testing.T) {
	at := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	for _, db := range []string{"sqlite", "postgres"} {
		t.Run(db, func(t *testing.T) {
			raw := imkerei(t)
			if db == "postgres" {
				raw = imkereiPG(t)
			}
			e := keyedBackupEnv(t, withDataKey(t, raw))
			mark := filepath.Join(moduleSecretsDir(e.dir, "imkerei"), restoredAtName)
			before, err := os.Stat(mark)
			if err != nil {
				t.Fatal(err)
			}
			var path string
			if db == "sqlite" {
				path = volumeBackup(t, e, "2026.10.0", normalized(t), at)
			} else {
				path = moduleBackup(t, e, "2026.10.0", []byte(fakeDump))
			}
			// What a backup of the module holds.
			r := e.create(t, "--out-dir", privateDir(t))
			if r.code != 0 {
				t.Fatalf("create: %d %s", r.code, r.stderr)
			}
			names, vol := e.outerEntries(t, strings.TrimSuffix(r.stdout, "\n"))
			for _, n := range names {
				if strings.Contains(n, dataKeyName) || strings.Contains(n, restoredAtName) {
					t.Fatalf("backup entries %q", names)
				}
			}
			if bytes.Contains(vol, testKey) {
				t.Fatal("volume.tar holds the data key")
			}

			w := watchMark(e.d, mark)
			if r := e.restore(t, path, "--yes"); r.code != 0 {
				t.Fatalf("restore: %d %s", r.code, r.stderr)
			}
			want := at.Format(time.RFC3339) + "\n"
			if len(w.seen) != 1 || w.seen[0] != want {
				t.Fatalf("mark at the start %q, want %q", w.seen, want)
			}
			after, err := os.Stat(mark)
			if err != nil || !os.SameFile(before, after) || after.Mode().Perm() != 0o644 {
				t.Fatalf("mark replaced or mode changed: %v", err)
			}
		})
	}
}

// A mark that cannot be written keeps the module stopped.
func TestRestoreMarkFails(t *testing.T) {
	e := keyedBackupEnv(t, withDataKey(t, imkerei(t)))
	mark := filepath.Join(moduleSecretsDir(e.dir, "imkerei"), restoredAtName)
	path := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
	if err := os.Remove(mark); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(mark, 0o700); err != nil {
		t.Fatal(err)
	}
	e.d.seq = nil
	r := e.restore(t, path, "--yes")
	if r.code == 0 || !strings.Contains(r.stderr, "restore mark") || slices.Contains(e.d.seq, "up") {
		t.Fatalf("exit %d, seq %q\n%s", r.code, e.d.seq, r.stderr)
	}
}

// Acceptance 9: a rollback that puts the data back from the snapshot
// writes the start of the update into the mark; one without data, or
// whose restore fails, writes nothing. Acceptance 10: the snapshot holds
// neither file.
func TestRollbackWritesMark(t *testing.T) {
	started := time.Date(2026, 11, 2, 8, 30, 0, 0, time.UTC)
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		setup     func(d *fakeDocker)
		want      string
	}{
		{"sqlite", imkerei, nil, started.Format(time.RFC3339) + "\n"},
		{"postgres", imkereiPG, func(d *fakeDocker) { newFakePG(d) }, started.Format(time.RFC3339) + "\n"},
		{"no database", noDatabase, nil, ""},
		{"snapshot not restored", imkerei, func(d *fakeDocker) {
			d.copyTo = func(context.Context, io.Reader) error { return errors.New("docker cp: no space left on device") }
		}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := withDataKey(t, tc.installed(t))
			e := &updateEnv{dir: privateDir(t), out: privateDir(t), d: newFake()}
			installKeyed(t, e.d, e.dir, installed, testKey)
			e.recipients = filepath.Join(t.TempDir(), "recipients.txt")
			if _, _, err := backup.Keygen(e.recipients, time.Now()); err != nil {
				t.Fatal(err)
			}
			e.offer(t, withVersion(installed, newVersion), otherDigest)
			if tc.setup != nil {
				tc.setup(e.d)
			}
			var snapshot []byte
			e.d.afterUp = func() {
				if snapshot == nil {
					snapshot, _ = os.ReadFile(snapshotFile(e.dir, "imkerei"))
				}
			}
			e.d.imageStates = map[string]string{newRef: "exited"}
			mark := filepath.Join(moduleSecretsDir(e.dir, "imkerei"), restoredAtName)
			before, err := os.Stat(mark)
			if err != nil {
				t.Fatal(err)
			}
			env := keyEnvOf(t, e.d, started)
			code := Main(context.Background(), []string{"update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--out-dir", e.out, "--recipients", e.recipients}, env)
			if code != exitRuntime {
				t.Fatalf("update: exit %d", code)
			}
			after, err := os.Stat(mark)
			if err != nil || !os.SameFile(before, after) {
				t.Fatalf("mark replaced: %v", err)
			}
			if got := readText(t, mark); got != tc.want {
				t.Fatalf("mark %q, want %q", got, tc.want)
			}
			if bytes.Contains(snapshot, testKey) {
				t.Fatal("the snapshot holds the data key")
			}
		})
	}
}

// Acceptance 10: the supervisor never opens core.key; it gets only the
// key derived from it. No string of its code names the file as a path.
func TestNeverOpensCoreKey(t *testing.T) {
	for _, pattern := range []string{"*.go", "../../cmd/vos-supervisor/*.go"} {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", pattern, err)
		}
		for _, file := range files {
			if strings.HasSuffix(file, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), file, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				lit, ok := n.(*ast.BasicLit)
				if !ok || lit.Kind != token.STRING {
					return true
				}
				s, _ := strconv.Unquote(lit.Value)
				if s == "core.key" || strings.HasSuffix(s, "/core.key") || s == "KeyFile" {
					t.Errorf("%s names core.key: %s", file, lit.Value)
				}
				return true
			})
		}
	}
}

func testIngress(t *testing.T) *Ingress {
	return &Ingress{RelayImage: otherDigest, Dir: filepath.Join(t.TempDir(), "ingress", "imkerei")}
}
