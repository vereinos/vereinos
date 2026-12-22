package supervisor

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/backup"
	"vereinos.org/vereinos/core/internal/manifest"
)

const imkereiRepo = "ghcr.io/vereinos/vereinos-imkerei"

// addPin writes <dir>/<id>/image.json with mode 0644.
func addPin(t *testing.T, dir, id, content string) string {
	t.Helper()
	path := filepath.Join(dir, id, "image.json")
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func pinJSON(version, digest string) string {
	return `{"version": "` + version + `", "digest": "` + digest + `"}` + "\n"
}

// pinnedCatalog is a catalog with the one manifest raw, pinned to digest
// unless digest is "".
func pinnedCatalog(t *testing.T, raw []byte, digest string) string {
	t.Helper()
	dir := catalogDir(t, raw)
	if digest != "" {
		m := parseManifest(t, raw)
		addPin(t, dir, m.ID, pinJSON(m.Version, digest))
	}
	return dir
}

func TestReadCatalogPin(t *testing.T) {
	symlinks := true
	cases := []struct {
		name string
		// pin writes the image.json of the entry; nil writes none.
		pin     func(t *testing.T, dir string)
		wantPin bool
		problem string
	}{
		{name: "valid", pin: func(t *testing.T, dir string) { addPin(t, dir, "imkerei", pinJSON("2026.10.0", testDigest)) }, wantPin: true},
		{name: "missing", wantPin: false},
		{name: "other version", pin: func(t *testing.T, dir string) { addPin(t, dir, "imkerei", pinJSON("2026.10.1", testDigest)) },
			problem: "image.json is for another version"},
		{name: "digest without sha256", pin: func(t *testing.T, dir string) {
			addPin(t, dir, "imkerei", pinJSON("2026.10.0", strings.TrimPrefix(testDigest, "sha256:")))
		}, problem: "invalid image.json"},
		{name: "digest in capitals", pin: func(t *testing.T, dir string) {
			addPin(t, dir, "imkerei", pinJSON("2026.10.0", "sha256:"+strings.ToUpper(strings.TrimPrefix(testDigest, "sha256:"))))
		}, problem: "invalid image.json"},
		{name: "unknown field", pin: func(t *testing.T, dir string) {
			addPin(t, dir, "imkerei", `{"version": "2026.10.0", "digest": "`+testDigest+`", "tag": "latest"}`)
		}, problem: "invalid image.json"},
		{name: "two values", pin: func(t *testing.T, dir string) {
			addPin(t, dir, "imkerei", pinJSON("2026.10.0", testDigest)+pinJSON("2026.10.0", testDigest))
		}, problem: "invalid image.json"},
		{name: "too large", pin: func(t *testing.T, dir string) {
			addPin(t, dir, "imkerei", pinJSON("2026.10.0", testDigest)+strings.Repeat(" ", 4<<10))
		}, problem: "image.json too large"},
		{name: "directory", pin: func(t *testing.T, dir string) { mkdir(t, filepath.Join(dir, "imkerei", "image.json")) },
			problem: "image.json: not a regular file"},
		{name: "symlink", pin: func(t *testing.T, dir string) {
			target := addPin(t, catalogDir(t, imkerei(t)), "imkerei", pinJSON("2026.10.0", testDigest))
			if err := os.Symlink(target, filepath.Join(dir, "imkerei", "image.json")); err != nil {
				symlinks = false
			}
		}, problem: "image.json: symlink"},
		{name: "writable by others", pin: func(t *testing.T, dir string) {
			p := addPin(t, dir, "imkerei", pinJSON("2026.10.0", testDigest))
			if err := os.Chmod(p, 0o666); err != nil {
				t.Fatal(err)
			}
		}, problem: "image.json: writable by group or others"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := catalogDir(t, imkerei(t))
			if tc.pin != nil {
				tc.pin(t, dir)
			}
			if tc.name == "symlink" && !symlinks {
				t.Skip("no symlinks")
			}
			if tc.name == "writable by others" && runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			var logs bytes.Buffer
			entries := readPackageCatalog(dir, slog.New(slog.NewTextHandler(&logs, nil)))
			if tc.problem != "" {
				if len(entries) != 0 || !strings.Contains(logs.String(), `problem="`+tc.problem+`"`) {
					t.Fatalf("entries %d, log:\n%s", len(entries), logs.String())
				}
				// The kind of problem only, never the content.
				for _, s := range []string{strings.TrimPrefix(testDigest, "sha256:")[:16], strings.ToUpper(strings.TrimPrefix(testDigest, "sha256:"))[:16], "latest", "codeberg.org"} {
					if strings.Contains(logs.String(), s) {
						t.Fatalf("log shows content %q:\n%s", s, logs.String())
					}
				}
				return
			}
			if len(entries) != 1 || (entries[0].pin != nil) != tc.wantPin {
				t.Fatalf("entries %+v, log:\n%s", entries, logs.String())
			}
			if tc.wantPin && *entries[0].pin != (imagePin{Version: "2026.10.0", Digest: testDigest}) {
				t.Fatalf("pin %+v", entries[0].pin)
			}
		})
	}
}

func TestInstallFromCatalogPulls(t *testing.T) {
	cases := []struct {
		name       string
		pin        string // digest in image.json, "" for none
		args       []string
		image      []string // RepoDigests of the pulled image
		code       int
		jobCode    string
		wantPulls  []string
		wantDigest string
	}{
		{name: "pinned", pin: testDigest, code: 0, wantPulls: []string{imkereiRepo + "@" + testDigest}, wantDigest: testDigest},
		{name: "pinned, other digests besides", pin: testDigest, image: []string{imkereiRepo + "@" + otherDigest, imkereiRepo + "@" + testDigest},
			code: 0, wantPulls: []string{imkereiRepo + "@" + testDigest}, wantDigest: testDigest},
		{name: "digest mismatch", pin: testDigest, image: []string{imkereiRepo + "@" + otherDigest}, code: 2, jobCode: CodeDigestMismatch,
			wantPulls: []string{imkereiRepo + "@" + testDigest}},
		{name: "not pinned", code: 2, jobCode: CodeNotPinned},
		{name: "not pinned, no pull", args: []string{"--no-pull"}, code: 0, wantDigest: testDigest},
		{name: "pinned, no pull", pin: testDigest, args: []string{"--no-pull"}, code: 0, wantDigest: testDigest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			catalog := pinnedCatalog(t, imkerei(t), tc.pin)
			dir := privateDir(t)
			d := newFake()
			if tc.image != nil {
				d.image.RepoDigests = tc.image
			}
			r := runMain(t, d, append([]string{"install", "--catalog-id", "imkerei", "--catalog", catalog, "--dir", dir}, tc.args...)...)
			if r.code != tc.code {
				t.Fatalf("exit %d, stderr %s", r.code, r.stderr)
			}
			if !slices.Equal(d.pulls, tc.wantPulls) {
				t.Fatalf("pulls %q, want %q", d.pulls, tc.wantPulls)
			}
			for _, p := range d.pulls {
				if strings.Contains(p, imkereiRepo+":") {
					t.Fatalf("pulled by tag: %s", p)
				}
			}
			st, err := readState(moduleDir(dir, "imkerei"))
			if err != nil {
				t.Fatal(err)
			}
			if tc.code != 0 {
				if d.ups != 0 || st != nil {
					t.Fatalf("compose up %d, state %+v", d.ups, st)
				}
				// The same through the code of a job of serve.
				entry, _ := findCatalog(readPackageCatalog(catalog, slog.New(slog.NewTextHandler(io.Discard, nil))), "imkerei")
				ctx := context.Background()
				err := installFromManifest(ctx, Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, Getenv: func(string) string { return "" }},
					slog.New(slog.NewTextHandler(io.Discard, nil)), entry.raw,
					installOptions{manifest: entry.path, dir: privateDir(t), fromCatalog: true, imagePin: entry.pin})
				if got := jobCode(ctx, err); got != tc.jobCode {
					t.Fatalf("job code %q, want %q (%v)", got, tc.jobCode, err)
				}
				return
			}
			if st == nil || st.Digest != tc.wantDigest || st.Image != imkereiRepo+"@"+tc.wantDigest {
				t.Fatalf("state %+v", st)
			}
		})
	}
}

func TestInstallCatalogIDUsage(t *testing.T) {
	catalog := pinnedCatalog(t, imkerei(t), testDigest)
	cases := []struct {
		name    string
		args    []string
		wantErr string
	}{
		{"manifest and catalog-id", []string{"--catalog-id", "imkerei", "--manifest", "x.json"}, "not both"},
		{"digest with catalog-id", []string{"--catalog-id", "imkerei", "--digest", testDigest}, "--digest is for --manifest"},
		{"not an ID", []string{"--catalog-id", "../x"}, "not a module ID"},
		{"not in the catalog", []string{"--catalog-id", "kasse"}, "not in the catalog"},
		{"neither", nil, "--catalog-id <id> is required"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := newFake()
			r := runMain(t, d, append([]string{"install", "--catalog", catalog, "--dir", privateDir(t)}, tc.args...)...)
			if r.code != 2 || !strings.Contains(r.stderr, tc.wantErr) || len(d.pulls) != 0 {
				t.Fatalf("exit %d, pulls %v, stderr %s", r.code, d.pulls, r.stderr)
			}
		})
	}
}

const newVersion = "2026.11.0"

var newRef = imkereiRepo + "@" + otherDigest

// updateEnv is module imkerei installed in version 2026.10.0 with digest
// testDigest, recipients for its backup and a catalog.
type updateEnv struct {
	dir, out, recipients, identity, ingress, catalog string
	d                                                *fakeDocker
}

func newUpdateEnv(t *testing.T, installed []byte) *updateEnv {
	t.Helper()
	e := &updateEnv{dir: privateDir(t), out: privateDir(t), ingress: filepath.Join(t.TempDir(), "ingress"), d: newFake()}
	if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, installed), "--dir", e.dir, "--ingress-dir", e.ingress); r.code != 0 {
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
	e.d.seq, e.d.pulls, e.d.execs = nil, nil, nil
	return e
}

// offer puts raw into the catalog, pinned to digest ("" for none), and lets
// the fake registry answer a pull with that digest.
func (e *updateEnv) offer(t *testing.T, raw []byte, digest string) {
	t.Helper()
	e.catalog = pinnedCatalog(t, raw, digest)
	if digest != "" {
		e.d.mu.Lock()
		e.d.image.RepoDigests = []string{imkereiRepo + "@" + digest}
		e.d.mu.Unlock()
	}
}

func (e *updateEnv) update(t *testing.T, args ...string) result {
	t.Helper()
	return runMain(t, e.d, append([]string{"update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--out-dir", e.out, "--recipients", e.recipients}, args...)...)
}

// assertUnchanged checks that a refused update changed nothing.
func (e *updateEnv) assertUnchanged(t *testing.T, before map[string][]byte) {
	t.Helper()
	if len(e.d.pulls) != 0 || len(e.d.seq) != 0 || len(e.d.execs) != 0 {
		t.Fatalf("docker called: pulls %q, seq %q, execs %q", e.d.pulls, e.d.seq, e.d.execs)
	}
	if got := ageBackups(t, e.out); len(got) != 0 {
		t.Fatalf("backups written: %v", got)
	}
	for _, p := range []string{previousDir(e.dir, "imkerei"), updateMarkerPath(e.dir, "imkerei")} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s exists: %v", p, err)
		}
	}
	if after := moduleFileContents(t, e.dir); !equalContents(before, after) {
		t.Fatal("module files changed")
	}
}

// ageBackups lists the backup files in dir, without their .sha256 files.
func ageBackups(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "vereinos-*.age"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

func moduleFileContents(t *testing.T, dir string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	for _, name := range []string{manifestName, composeName, stateFile} {
		data, err := os.ReadFile(filepath.Join(moduleDir(dir, "imkerei"), name))
		if err != nil {
			t.Fatal(err)
		}
		out[name] = data
	}
	return out
}

func equalContents(a, b map[string][]byte) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if !bytes.Equal(v, b[k]) {
			return false
		}
	}
	return true
}

func TestUpdateRefused(t *testing.T) {
	newer := func(t *testing.T, raw []byte) []byte { return withVersion(raw, newVersion) }
	replace := func(old, new string) func(t *testing.T, raw []byte) []byte {
		return func(t *testing.T, raw []byte) []byte {
			t.Helper()
			if !strings.Contains(string(raw), old) {
				t.Fatalf("manifest lacks %q", old)
			}
			return []byte(strings.Replace(string(newer(t, raw)), old, new, 1))
		}
	}
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		offered   func(t *testing.T, raw []byte) []byte
		digest    string
		args      []string
		code      int
		want      string
	}{
		{name: "up to date", offered: func(t *testing.T, raw []byte) []byte { return raw }, digest: testDigest, code: 0, want: "Module imkerei 2026.10.0 is up to date."},
		{name: "older version", offered: func(t *testing.T, raw []byte) []byte { return withVersion(raw, "2026.9.3") }, digest: otherDigest, code: 2, want: "never goes back"},
		{name: "same version, other digest", offered: func(t *testing.T, raw []byte) []byte { return raw }, digest: otherDigest, code: 2, want: "needs a new version"},
		{name: "same version and digest, other manifest", offered: func(t *testing.T, raw []byte) []byte { return withMemory(t, raw) }, digest: testDigest, code: 2, want: "another module.json than the catalog has for the same version"},
		{name: "not pinned", offered: newer, code: 2, want: "no image.json"},
		{name: "permissions", offered: replace(`"core.ai.use"`, `"core.mail.send"`), digest: otherDigest, code: 2, want: "changes permissions compared to 2026.10.0. Such an update needs the consent of the administration"},
		{name: "more permissions", offered: replace(`"core.ai.use"`, `"core.ai.use", "core.mail.send"`), digest: otherDigest, code: 2, want: "changes permissions"},
		{name: "egress", offered: replace(`"egress": false`, `"egress": true`), digest: otherDigest, code: 2, want: "changes egress"},
		{name: "ingress added", offered: replace(`"database"`, `"ingress": { "port": 3000, "path": "/" }, "database"`), digest: otherDigest, code: 2, want: "changes ingress"},
		{name: "ingress port", installed: imkereiIngress, offered: replace(`"port": 3000`, `"port": 3001`), digest: otherDigest, code: 2, want: "changes ingress"},
		{name: "ingress path", installed: imkereiIngress, offered: replace(`"path": "/"`, `"path": "/app"`), digest: otherDigest, code: 2, want: "changes ingress"},
		{name: "database", offered: replace(`"database": "sqlite"`, `"database": "postgres"`), digest: otherDigest, code: 2, want: "changes database"},
		{name: "database dropped", offered: replace(`"database": "sqlite"`, `"database": ""`), digest: otherDigest, code: 2, want: "changes database"},
		{name: "rights", offered: replace(`"imkerei.nachweise.drucken"`, `"imkerei.nachweise.loeschen"`), digest: otherDigest, code: 2, want: "changes provides"},
		{name: "image", offered: replace(`"ghcr.io/vereinos/vereinos-imkerei"`, `"codeberg.org/other/imkerei"`), digest: otherDigest, code: 2, want: "changes image"},
		{name: "missing recipients", offered: newer, digest: otherDigest, args: []string{"--recipients", "/nonexistent/recipients.txt"}, code: 2, want: "vos-core backup keygen"},
		{name: "missing recipients, postgres", installed: imkereiPG, offered: newer, digest: otherDigest, args: []string{"--recipients", "/nonexistent/recipients.txt"}, code: 2, want: "vos-core backup keygen"},
		{name: "rollback without interrupted update", offered: func(t *testing.T, raw []byte) []byte { return raw }, digest: testDigest, args: []string{"--rollback"}, code: 2, want: "there is no update to roll back"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := imkerei(t)
			if tc.installed != nil {
				installed = tc.installed(t)
			}
			e := newUpdateEnv(t, installed)
			e.offer(t, tc.offered(t, installed), tc.digest)
			before := moduleFileContents(t, e.dir)
			r := e.update(t, tc.args...)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.want) {
				t.Fatalf("exit %d (want %d), stdout %q, stderr %q, want %q", r.code, tc.code, r.stdout, r.stderr, tc.want)
			}
			e.assertUnchanged(t, before)
		})
	}
}

func TestUpdateNotInstalledOrNotInCatalog(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	e.offer(t, withID(t, "kasse"), otherDigest)
	if r := e.update(t); r.code != 2 || !strings.Contains(r.stderr, "not in the catalog") {
		t.Fatalf("not in catalog: %d %s", r.code, r.stderr)
	}
	r := runMain(t, e.d, "update", "kasse", "--dir", e.dir, "--catalog", e.catalog, "--recipients", e.recipients)
	if r.code != 2 || !strings.Contains(r.stderr, "not installed") || len(e.d.pulls) != 0 {
		t.Fatalf("not installed: %d %s", r.code, r.stderr)
	}
}

// updateEvents records the steps of an update as the fake sees them.
type updateEvents struct {
	mu     sync.Mutex
	events []string
}

func (u *updateEvents) add(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.events = append(u.events, s)
}

func (u *updateEvents) list() []string {
	u.mu.Lock()
	defer u.mu.Unlock()
	return slices.Clone(u.events)
}

// watch makes the fake report backup and compose up of module imkerei
// into ev, with what was there at that moment: the pull, previous/, the
// mark and a backup file.
func watch(e *updateEnv, ev *updateEvents) {
	exists := func(p string) bool { _, err := os.Lstat(p); return err == nil }
	// pulls is called with the lock of the fake held.
	state := func(pulls int) string {
		backups, _ := filepath.Glob(filepath.Join(e.out, "*.age"))
		return "pulled=" + boolStr(pulls == 1) +
			" previous=" + boolStr(exists(filepath.Join(previousDir(e.dir, "imkerei"), stateFile))) +
			" mark=" + boolStr(exists(updateMarkerPath(e.dir, "imkerei"))) +
			" backup=" + boolStr(len(backups) > 0)
	}
	locked := func() int {
		e.d.mu.Lock()
		defer e.d.mu.Unlock()
		return len(e.d.pulls)
	}
	e.d.copyFrom = func(_ context.Context, w io.Writer) error {
		ev.add("backup " + state(locked()))
		_, err := w.Write(defaultVolumeTar)
		return err
	}
	e.d.exec = func(_ string, _ io.Reader, stdout io.Writer, args []string) error {
		if args[0] == "pg_dump" {
			ev.add("backup " + state(locked()))
			_, err := io.WriteString(stdout, fakeDump)
			return err
		}
		return nil
	}
	e.d.afterUp = func() { ev.add("up " + state(len(e.d.pulls))) }
}

func boolStr(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func TestUpdateSuccess(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		backup    bool
	}{
		{"sqlite", imkerei, true},
		{"postgres", imkereiPG, true},
		{"without database", noDatabase, false},
		{"sqlite with surface", imkereiIngress, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := tc.installed(t)
			e := newUpdateEnv(t, installed)
			before, err := readState(moduleDir(e.dir, "imkerei"))
			if err != nil {
				t.Fatal(err)
			}
			oldCompose, _ := os.ReadFile(composePath(e.dir, "imkerei"))
			// name and resources may change.
			offered := []byte(strings.Replace(strings.Replace(string(withVersion(installed, newVersion)), `"memory_mb": 384`, `"memory_mb": 512`, 1),
				`"Beekeeping"`, `"Beekeeping (new)"`, 1))
			e.offer(t, offered, otherDigest)
			ev := &updateEvents{}
			watch(e, ev)
			r := e.update(t)
			if r.code != 0 || !strings.Contains(r.stdout, "Module imkerei updated from 2026.10.0 to 2026.11.0.") {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			want := []string{"backup pulled=yes previous=no mark=no backup=no", "up pulled=yes previous=yes mark=yes backup=yes"}
			if !tc.backup {
				want = []string{"up pulled=yes previous=yes mark=yes backup=no"}
			}
			// Then the check of the start: the steps end with compose up.
			if got := ev.list(); !slices.Equal(got, want) {
				t.Fatalf("steps %q, want %q", got, want)
			}
			if !slices.Equal(e.d.pulls, []string{newRef}) {
				t.Fatalf("pulls %q", e.d.pulls)
			}
			// The check of the start looked at the restart count before and after.
			if e.d.restartCalls != 2 {
				t.Fatalf("restart count asked %d times", e.d.restartCalls)
			}
			st, err := readState(moduleDir(e.dir, "imkerei"))
			if err != nil {
				t.Fatal(err)
			}
			if st.Version != newVersion || st.Digest != otherDigest || st.Image != newRef || !st.InstalledAt.Equal(before.InstalledAt) ||
				st.UpdatedAt.IsZero() || st.Database != before.Database || st.Ingress != before.Ingress {
				t.Fatalf("state %+v, before %+v", st, before)
			}
			for _, p := range []string{updateMarkerPath(e.dir, "imkerei"), stopMarkPath(e.dir, "imkerei")} {
				if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("%s stays: %v", p, err)
				}
			}
			prev, err := readState(previousDir(e.dir, "imkerei"))
			if err != nil || prev.Version != "2026.10.0" {
				t.Fatalf("previous state %+v %v", prev, err)
			}
			if fi, err := os.Stat(previousDir(e.dir, "imkerei")); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
				t.Fatalf("previous/: %v %v", fi, err)
			}
			if data, _ := os.ReadFile(filepath.Join(previousDir(e.dir, "imkerei"), composeName)); !bytes.Equal(data, oldCompose) {
				t.Fatal("previous/compose.json is not the old one")
			}
			stored, _ := os.ReadFile(manifestPath(e.dir, "imkerei"))
			if !bytes.Equal(stored, offered) {
				t.Fatal("module.json is not the new one")
			}
			var cf composeFile
			data, _ := os.ReadFile(composePath(e.dir, "imkerei"))
			if err := json.Unmarshal(data, &cf); err != nil {
				t.Fatal(err)
			}
			svc := cf.Services["imkerei"]
			if svc.Image != newRef || svc.MemLimit != 512<<20 || svc.Labels["org.vereinos.version"] != newVersion || svc.Environment["VOS_MODULE_VERSION"] != newVersion {
				t.Fatalf("compose service %+v", svc)
			}
			backups := ageBackups(t, e.out)
			if tc.backup != (len(backups) == 1) {
				t.Fatalf("backups %v", backups)
			}
			if tc.backup && !strings.Contains(r.stdout, "Backup before the update: "+backups[0]) {
				t.Fatalf("backup not named: %s", r.stdout)
			}
			// The log names no file content, only versions and digests.
			if strings.Contains(r.stderr, fakeDump) {
				t.Fatal("dump in the log")
			}

			// Again: up to date.
			e.d.seq = nil
			if r := e.update(t); r.code != 0 || !strings.Contains(r.stdout, "is up to date") || len(e.d.seq) != 0 {
				t.Fatalf("second update: %d %s %s %q", r.code, r.stdout, r.stderr, e.d.seq)
			}
			// remove deletes previous/ as well.
			if r := runMain(t, e.d, "remove", "imkerei", "--dir", e.dir, "--ingress-dir", e.ingress); r.code != 0 {
				t.Fatalf("remove: %d %s", r.code, r.stderr)
			}
			if _, err := os.Lstat(moduleDir(e.dir, "imkerei")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("module directory stays: %v", err)
			}
		})
	}
}

func TestUpdateFails(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		setup     func(d *fakeDocker)
		// cancel cancels the context of the run at compose up (SIGTERM).
		cancel  bool
		wantErr string
	}{
		{name: "no database, does not start", installed: noDatabase, setup: func(d *fakeDocker) { d.imageStates = map[string]string{newRef: "restarting"} }, wantErr: "container not running"},
		{name: "no database, restarts", installed: noDatabase, setup: func(d *fakeDocker) { d.restarts = []int{0, 3} }, wantErr: "restarted 3 times"},
		{name: "no database, stops after the start", installed: noDatabase, setup: func(d *fakeDocker) {
			calls := 0
			d.afterUp = func() {
				calls++
				if calls == 1 {
					d.imageStates = map[string]string{}
					go func() {
						time.Sleep(5 * time.Millisecond)
						d.mu.Lock()
						if d.imageStates != nil {
							d.imageStates[newRef] = "exited"
						}
						d.mu.Unlock()
					}()
				} else {
					d.imageStates = nil
				}
			}
		}, wantErr: "did not keep running"},
		{name: "no database, SIGTERM", installed: noDatabase, cancel: true, wantErr: "context canceled"},
		{name: "sqlite", installed: imkerei, setup: func(d *fakeDocker) { d.imageStates = map[string]string{newRef: "restarting"} }, wantErr: "not running"},
		{name: "postgres", installed: imkereiPG, setup: func(d *fakeDocker) {
			newFakePG(d)
			d.imageStates = map[string]string{newRef: "exited"}
		}, wantErr: "not running"},
		{name: "postgres, SIGTERM", installed: imkereiPG, setup: func(d *fakeDocker) { newFakePG(d) }, cancel: true, wantErr: "context canceled"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			installed := tc.installed(t)
			e := newUpdateEnv(t, installed)
			before := moduleFileContents(t, e.dir)
			e.offer(t, withVersion(installed, newVersion), otherDigest)
			if tc.setup != nil {
				tc.setup(e.d)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				e.d.afterUp = func() { cancel() }
			}
			var stdout, stderr bytes.Buffer
			code := Main(ctx, []string{"update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--out-dir", e.out, "--recipients", e.recipients},
				Env{Docker: e.d, Stdout: &stdout, Stderr: &stderr, Getenv: func(string) string { return "" },
					WaitTimeout: 200 * time.Millisecond, PollInterval: 10 * time.Millisecond, SettleTime: 20 * time.Millisecond, Executable: fakeExecutable(t)})
			if code != 1 || !strings.Contains(stderr.String(), "update of module imkerei to 2026.11.0 failed") || !strings.Contains(stderr.String(), tc.wantErr) {
				t.Fatalf("exit %d, stdout %q, stderr %s", code, stdout.String(), stderr.String())
			}
			// The old files are back; the mark is gone or awaits the restore.
			if after := moduleFileContents(t, e.dir); !equalContents(before, after) {
				t.Fatalf("files not rolled back:\n%s", after[composeName])
			}
			db := parseManifest(t, installed).Database
			assertRolledBack(t, e, db, stdout.String())
		})
	}
}

// assertRolledBack checks what a rollback did after the update was cut
// off: the old version runs again, with a database on the data of the
// snapshot from before the update.
func assertRolledBack(t *testing.T, e *updateEnv, db, stdout string) {
	t.Helper()
	seq := e.d.seq
	stop := slices.Index(seq, "stop")
	if stop < 0 {
		t.Fatalf("no compose stop: %q", seq)
	}
	after := seq[stop+1:]
	if db != "" {
		want := map[string][]string{
			"sqlite":   {"down", "volume rm " + Volume("imkerei"), "create", "cp to vos-imkerei-imkerei-1 /data", "up"},
			"postgres": {"down", "up db", "up"},
		}[db]
		if !slices.Equal(after, want) || !strings.Contains(stdout, "Module imkerei rolled back to 2026.10.0 with its data from before the update; it is running.") {
			t.Fatalf("after the stop %q, want %q; stdout %q", after, want, stdout)
		}
		for _, p := range []string{updateMarkerPath(e.dir, "imkerei"), snapshotDir(e.dir, "imkerei")} {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("%s stays: %v", p, err)
			}
		}
		return
	}
	if db == "" {
		if !slices.Equal(after, []string{"down", "up"}) || !strings.Contains(stdout, "Module imkerei rolled back to 2026.10.0; it is running.") {
			t.Fatalf("after the stop %q, stdout %q", after, stdout)
		}
		if e.d.upFiles[len(e.d.upFiles)-1] != "vos-imkerei "+composePath(e.dir, "imkerei") {
			t.Fatalf("up %q", e.d.upFiles)
		}
		if _, err := os.Lstat(updateMarkerPath(e.dir, "imkerei")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("mark stays: %v", err)
		}
		return
	}
	t.Fatalf("database %q", db)
}

// assertRestorePendingAfter checks what a rollback did when it had no
// snapshot to put back: the module stays stopped and the output names
// the backup and the commands.
func assertRestorePendingAfter(t *testing.T, e *updateEnv, db, stdout string) {
	t.Helper()
	seq := e.d.seq
	stop := slices.Index(seq, "stop")
	if stop < 0 {
		t.Fatalf("no compose stop: %q", seq)
	}
	after := seq[stop+1:]
	want := []string{"down"}
	if db == "postgres" {
		// Once for the snapshot, once for the restore.
		want = []string{"down", "up db", "up db"}
	}
	if !slices.Equal(after, want) {
		t.Fatalf("after the stop %q, want %q", after, want)
	}
	backups := ageBackups(t, e.out)
	if len(backups) != 1 {
		t.Fatalf("backups %v", backups)
	}
	for _, s := range []string{"but stopped", "vos-supervisor backup restore " + backups[0] + " --identity - --yes", "the restore starts the module again"} {
		if !strings.Contains(stdout, s) {
			t.Fatalf("stdout lacks %q:\n%s", s, stdout)
		}
	}
	assertRestorePending(t, e, backups[0])
}

// assertRestorePending checks that the mark of module imkerei awaits the
// restore of backupPath.
func assertRestorePending(t *testing.T, e *updateEnv, backupPath string) {
	t.Helper()
	mk, err := readUpdateMarker(e.dir, "imkerei")
	if err != nil || mk == nil || !mk.restorePending() || mk.Backup != backupPath {
		t.Fatalf("mark %+v, %v", mk, err)
	}
}

// interrupt leaves module imkerei in dir as an update killed between the
// mark and the new state would: the files of the old version in
// previous/, the mark, the new compose.json and module.json.
func interrupt(t *testing.T, e *updateEnv, installed []byte, backupPath string) {
	t.Helper()
	st, err := readState(moduleDir(e.dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	if err := keepPrevious(e.dir, "imkerei"); err != nil {
		t.Fatal(err)
	}
	m := parseManifest(t, installed)
	if err := writeUpdateMarker(e.dir, updateMarker{ID: "imkerei", From: st.Version, To: newVersion, FromDigest: st.Digest, ToDigest: otherDigest,
		Database: m.Database, Backup: backupPath, StartedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	newRaw := withVersion(installed, newVersion)
	old, _ := os.ReadFile(composePath(e.dir, "imkerei"))
	compose, _, err := updatedCompose(old, parseManifest(t, newRaw), newRef, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(composePath(e.dir, "imkerei"), compose); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(manifestPath(e.dir, "imkerei"), newRaw); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateInterrupted(t *testing.T) {
	for _, installed := range []func(t *testing.T) []byte{imkerei, imkereiPG, noDatabase} {
		raw := installed(t)
		db := parseManifest(t, raw).Database
		t.Run("database "+db, func(t *testing.T) {
			e := newUpdateEnv(t, raw)
			before := moduleFileContents(t, e.dir)
			backupPath := ""
			if db != "" {
				backupPath = filepath.Join(e.out, "imkerei-before-update.age")
				if err := os.WriteFile(backupPath, []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			interrupt(t, e, raw, backupPath)
			e.offer(t, withVersion(raw, newVersion), otherDigest)

			refused := map[string][]string{
				"start":   {"start", "imkerei", "--dir", e.dir},
				"update":  {"update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--recipients", e.recipients, "--out-dir", e.out},
				"install": {"install", "--manifest", writeManifest(t, raw), "--dir", e.dir},
			}
			if db != "" {
				refused["backup create"] = []string{"backup", "create", "imkerei", "--dir", e.dir, "--recipients", e.recipients, "--out-dir", e.out}
			}
			for name, args := range refused {
				r := runMain(t, e.d, args...)
				if r.code != 2 || !strings.Contains(r.stderr, "vos-supervisor update imkerei --rollback") {
					t.Fatalf("%s: exit %d, %s", name, r.code, r.stderr)
				}
			}
			if len(e.d.seq) != 0 || len(e.d.pulls) != 0 {
				t.Fatalf("docker called: %q %q", e.d.seq, e.d.pulls)
			}
			if r := runMain(t, e.d, "list", "--dir", e.dir); r.code != 0 || !strings.Contains(r.stdout, "updating") {
				t.Fatalf("list: %d %q %s", r.code, r.stdout, r.stderr)
			}

			r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
			if r.code != 0 {
				t.Fatalf("rollback: %d %s %s", r.code, r.stdout, r.stderr)
			}
			if after := moduleFileContents(t, e.dir); !equalContents(before, after) {
				t.Fatal("files not rolled back")
			}
			if db != "" {
				if !strings.Contains(r.stdout, "vos-supervisor backup restore "+backupPath+" --identity - --yes") {
					t.Fatalf("stdout %q", r.stdout)
				}
				stop := slices.Index(e.d.seq, "stop")
				if stop < 0 || slices.Contains(e.d.seq[stop:], "up") {
					t.Fatalf("seq %q", e.d.seq)
				}
				// The restore of the backup is pending (TestUpdateRestorePending).
				assertRestorePending(t, e, backupPath)
				return
			}
			if _, err := os.Lstat(updateMarkerPath(e.dir, "imkerei")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("mark stays: %v", err)
			}
			if !strings.Contains(r.stdout, "rolled back to 2026.10.0") || !slices.Equal(e.d.seq, []string{"stop", "down", "up"}) {
				t.Fatalf("stdout %q, seq %q", r.stdout, e.d.seq)
			}
			// Now start works again.
			if r := runMain(t, e.d, "start", "imkerei", "--dir", e.dir); r.code != 0 {
				t.Fatalf("start: %d %s", r.code, r.stderr)
			}
			if r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir); r.code != 2 || !strings.Contains(r.stderr, "there is no update to roll back") {
				t.Fatalf("second rollback: %d %s", r.code, r.stderr)
			}
		})
	}
}

// TestUpdateRestorePending rolls back a failed update of a module with a
// database: until its backup from before the update is restored, the
// module refuses start, install, update and backup create, list shows it,
// and backup restore takes only that backup (or an older one).
func TestUpdateRestorePending(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		state     string
	}{
		{"sqlite", imkerei, "restarting"},
		{"postgres", imkereiPG, "exited"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: tc.state}
			loseSnapshot(e.d, e.dir)
			r := e.update(t)
			if r.code != 1 || !strings.Contains(r.stdout, "the snapshot of its data from before the update could not be restored") {
				t.Fatalf("update: %d %s %s", r.code, r.stdout, r.stderr)
			}
			assertRestorePendingAfter(t, e, parseManifest(t, raw).Database, r.stdout)
			e.d.afterUp = nil
			backups := ageBackups(t, e.out)
			if len(backups) != 1 {
				t.Fatalf("backups %v", backups)
			}
			before := backups[0]
			assertRestorePending(t, e, before)
			e.d.imageStates = nil
			hint := "vos-supervisor backup restore " + before + " --identity - --yes"

			refused := map[string][]string{
				"start":         {"start", "imkerei", "--dir", e.dir},
				"update":        {"update", "imkerei", "--dir", e.dir, "--catalog", e.catalog, "--recipients", e.recipients, "--out-dir", e.out},
				"install":       {"install", "--manifest", writeManifest(t, raw), "--dir", e.dir},
				"backup create": {"backup", "create", "imkerei", "--dir", e.dir, "--recipients", e.recipients, "--out-dir", e.out},
			}
			e.d.seq, e.d.pulls = nil, nil
			for name, args := range refused {
				r := runMain(t, e.d, args...)
				if r.code != 2 || !strings.Contains(r.stderr, "was rolled back") || !strings.Contains(r.stderr, hint) {
					t.Fatalf("%s: exit %d, %s", name, r.code, r.stderr)
				}
			}
			if len(e.d.seq) != 0 || len(e.d.pulls) != 0 || len(ageBackups(t, e.out)) != 1 {
				t.Fatalf("docker called: %q %q", e.d.seq, e.d.pulls)
			}
			if r := runMain(t, e.d, "list", "--dir", e.dir); r.code != 0 || !strings.Contains(r.stdout, "restore pending") {
				t.Fatalf("list: %d %q %s", r.code, r.stdout, r.stderr)
			}

			// --rollback again repeats the command (and starts db again).
			r = runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
			if r.code != 0 || !strings.Contains(r.stdout, hint) {
				t.Fatalf("rollback again: %d %s %s", r.code, r.stdout, r.stderr)
			}
			wantSeq := []string{}
			if tc.name == "postgres" {
				wantSeq = []string{"up db"}
			}
			if !slices.Equal(e.d.seq, wantSeq) {
				t.Fatalf("seq %q, want %q", e.d.seq, wantSeq)
			}
			assertRestorePending(t, e, before)

			// A copy is not the backup from before the update: it may
			// as well be one made later.
			other := filepath.Join(t.TempDir(), "imkerei-later.age")
			data, err := os.ReadFile(before)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(other, data, 0o600); err != nil {
				t.Fatal(err)
			}
			// Its own --out-dir: the fake clock would give the backup of
			// the current data the name of the one before the update.
			restoreOut := privateDir(t)
			restore := func(path string) result {
				return runMain(t, e.d, "backup", "restore", path, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", restoreOut)
			}
			if r := restore(other); r.code != 2 || !strings.Contains(r.stderr, "made after its update to 2026.11.0 began") || !strings.Contains(r.stderr, hint) {
				t.Fatalf("restore of a later backup: %d %s", r.code, r.stderr)
			}
			assertRestorePending(t, e, before)

			if r := restore(before); r.code != 0 || !strings.Contains(r.stdout, "it is running") {
				t.Fatalf("restore: %d %s %s", r.code, r.stdout, r.stderr)
			}
			if _, err := os.Lstat(updateMarkerPath(e.dir, "imkerei")); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("mark stays after the restore: %v", err)
			}
			if r := runMain(t, e.d, "start", "imkerei", "--dir", e.dir); r.code != 0 {
				t.Fatalf("start: %d %s", r.code, r.stderr)
			}
		})
	}
}

// TestRestorePendingFails: a failed restore of the backup from before a
// rolled back update never starts the module, keeps the mark and names the
// restore command; the old version must not run on data the new one may
// have migrated.
func TestRestorePendingFails(t *testing.T) {
	cases := []struct {
		name      string
		installed func(t *testing.T) []byte
		state     string
		// stopMark leaves the mark of a module stopped by a backup, which
		// starts it again after an ordinary failed restore.
		stopMark bool
		fail     func(d *fakeDocker)
		want     string
	}{
		{"postgres pg_restore", imkereiPG, "exited", false, func(d *fakeDocker) {
			d.exec = func(_ string, stdin io.Reader, _ io.Writer, args []string) error {
				if args[0] == "pg_restore" {
					_, _ = io.Copy(io.Discard, stdin)
					return errors.New("exit status 1")
				}
				return nil
			}
		}, "its database is unchanged"},
		{"sqlite compose down", imkerei, "restarting", true, func(d *fakeDocker) {
			d.downErr = errors.New("docker compose down: no answer")
		}, "its data is unchanged"},
		{"sqlite volume", imkerei, "restarting", true, func(d *fakeDocker) {
			d.volumeErr = errors.New("docker volume rm: in use")
		}, "after its data volume was removed"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw := tc.installed(t)
			e := newUpdateEnv(t, raw)
			e.offer(t, withVersion(raw, newVersion), otherDigest)
			e.d.imageStates = map[string]string{newRef: tc.state}
			loseSnapshot(e.d, e.dir)
			if r := e.update(t); r.code != 1 {
				t.Fatalf("update: %d %s", r.code, r.stderr)
			}
			e.d.afterUp = nil
			before := ageBackups(t, e.out)[0]
			assertRestorePending(t, e, before)
			e.d.imageStates = nil
			if tc.stopMark {
				if err := markStopped(e.dir, "imkerei", time.Now()); err != nil {
					t.Fatal(err)
				}
			}
			tc.fail(e.d)
			e.d.seq, e.d.execs = nil, nil

			r := runMain(t, e.d, "backup", "restore", before, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", privateDir(t))
			hint := "vos-supervisor backup restore " + before + " --identity - --yes"
			if r.code != 1 || !strings.Contains(r.stderr, tc.want) || !strings.Contains(r.stderr, "stays stopped until the backup from before the update is restored") || !strings.Contains(r.stderr, hint) {
				t.Fatalf("exit %d, %s", r.code, r.stderr)
			}
			if slices.Contains(e.d.seq, "up") || slices.Contains(e.d.seq, "up imkerei") {
				t.Fatalf("module started: %q", e.d.seq)
			}
			assertRestorePending(t, e, before)
			if tc.name == "postgres pg_restore" && !slices.ContainsFunc(e.d.execs, func(s string) bool {
				return strings.Contains(s, `DROP DATABASE IF EXISTS "imkerei_restore"`)
			}) {
				t.Fatalf("half restored database not dropped: %q", e.d.execs)
			}
		})
	}
}

// TestRestoreWhileUpdateInterrupted: backup restore refuses a module whose
// update was cut off; it needs update --rollback first.
func TestRestoreWhileUpdateInterrupted(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	r := runMain(t, e.d, "backup", "create", "imkerei", "--dir", e.dir, "--recipients", e.recipients, "--out-dir", e.out)
	if r.code != 0 {
		t.Fatalf("backup: %d %s", r.code, r.stderr)
	}
	path := ageBackups(t, e.out)[0]
	interrupt(t, e, imkerei(t), path)
	e.d.seq = nil
	r = runMain(t, e.d, "backup", "restore", path, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", e.out)
	if r.code != 2 || !strings.Contains(r.stderr, "vos-supervisor update imkerei --rollback") || len(e.d.seq) != 0 {
		t.Fatalf("exit %d, seq %q, %s", r.code, e.d.seq, r.stderr)
	}
}

func TestUpdateRollbackFails(t *testing.T) {
	e := newUpdateEnv(t, noDatabase(t))
	interrupt(t, e, noDatabase(t), "")
	e.d.stopErr = errors.New("docker compose stop: no answer")
	r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir)
	if r.code != 1 || !strings.Contains(r.stderr, "nothing was restored") || !strings.Contains(r.stderr, "update imkerei --rollback again") {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
	if _, err := os.Lstat(updateMarkerPath(e.dir, "imkerei")); err != nil {
		t.Fatalf("mark gone: %v", err)
	}
	e.d.stopErr = nil
	if r := runMain(t, e.d, "update", "imkerei", "--rollback", "--dir", e.dir); r.code != 0 {
		t.Fatalf("second try: %d %s", r.code, r.stderr)
	}
}

func TestUpdateBackupFails(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	before := moduleFileContents(t, e.dir)
	e.offer(t, withVersion(imkerei(t), newVersion), otherDigest)
	e.d.copyFrom = func(context.Context, io.Writer) error { return errors.New("docker cp: no space left") }
	r := e.update(t)
	if r.code != 1 || !strings.Contains(r.stderr, "the backup before the update failed; nothing was changed") {
		t.Fatalf("exit %d, %s", r.code, r.stderr)
	}
	if after := moduleFileContents(t, e.dir); !equalContents(before, after) {
		t.Fatal("files changed")
	}
	for _, p := range []string{previousDir(e.dir, "imkerei"), updateMarkerPath(e.dir, "imkerei"), stopMarkPath(e.dir, "imkerei")} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("%s exists: %v", p, err)
		}
	}
	// The module stopped for the backup runs again.
	if !slices.Equal(e.d.seq, []string{"stop imkerei", "cp from vos-imkerei-imkerei-1 /data", "up imkerei"}) {
		t.Fatalf("seq %q", e.d.seq)
	}
}

// selfServiceJSON is a provides.self_service for the update tests.
const selfServiceJSON = `{"path": "/mine", "name": {"de": "Meine Völker", "en": "My colonies"}}`

func TestConsentChanges(t *testing.T) {
	base := imkereiIngress(t)
	cases := []struct {
		name, old, new string
		want           []string
	}{
		{"same", "", "", nil},
		{"permissions reordered", `["core.members.read", "core.roles.read", "core.events.subscribe", "core.ai.use"]`,
			`["core.ai.use", "core.events.subscribe", "core.roles.read", "core.members.read"]`, nil},
		{"resources", `"memory_mb": 384, "cpu": 1`, `"memory_mb": 128, "cpu": 0.25`, nil},
		{"name", `"Beekeeping"`, `"Bees"`, nil},
		{"egress", `"egress": false`, `"egress": true`, []string{"egress"}},
		{"browser origins added", `"egress": false`, `"egress": false, "browser_origins": ["https://tile.openstreetmap.org"]`, []string{"browser_origins"}},
		{"ingress removed", ingressLine, "", []string{"ingress"}},
		{"guest rights", `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], "guest_rights": ["imkerei.staende.lesen"]`, []string{"provides"}},
		{"ledger", `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], ` + ledgerJSON(feeKind), []string{"provides"}},
		// A page for every member makes the module visible to all members
		// (K-S1): the administration agrees to it, and to every change.
		{"self-service page added", `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], "self_service": ` + selfServiceJSON, []string{"provides"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			old := parseManifest(t, base)
			raw := string(base)
			if tc.old != "" {
				if !strings.Contains(raw, tc.old) {
					t.Fatalf("manifest lacks %q", tc.old)
				}
				raw = strings.Replace(raw, tc.old, tc.new, 1)
			}
			if got := consentChanges(old, parseManifest(t, []byte(raw))); !slices.Equal(got, tc.want) {
				t.Fatalf("changes %q, want %q", got, tc.want)
			}
		})
	}
	// browser_origins: a change of the set counts, a new order does not.
	origins := func(list string) *manifest.Manifest {
		return parseManifest(t, []byte(strings.Replace(string(base), `"egress": false`, `"egress": false, "browser_origins": `+list, 1)))
	}
	two := origins(`["https://a.example", "https://b.example"]`)
	for list, want := range map[string][]string{
		`["https://b.example", "https://a.example"]`:                      nil,
		`["https://a.example"]`:                                           {"browser_origins"},
		`["https://a.example", "https://c.example"]`:                      {"browser_origins"},
		`["https://a.example", "https://b.example", "https://c.example"]`: {"browser_origins"},
	} {
		if got := consentChanges(two, origins(list)); !slices.Equal(got, want) {
			t.Errorf("browser_origins %s: changes %q, want %q", list, got, want)
		}
	}
	if got := consentChanges(two, parseManifest(t, base)); !slices.Equal(got, []string{"browser_origins"}) {
		t.Errorf("browser_origins removed: changes %q", got)
	}
	// A changed page counts as well.
	withPage := strings.Replace(string(base), `"imkerei.nachweise.drucken"]`, `"imkerei.nachweise.drucken"], "self_service": `+selfServiceJSON, 1)
	renamed := strings.Replace(withPage, `"Meine Völker"`, `"Meine Bienen"`, 1)
	if got := consentChanges(parseManifest(t, []byte(withPage)), parseManifest(t, []byte(renamed))); !slices.Equal(got, []string{"provides"}) {
		t.Fatalf("changes of a renamed page %q, want provides", got)
	}
}

// TestUpdatedCompose checks that the Compose file of an update is the one
// install writes for the new version, and that reading and writing it
// again loses nothing of the relay, sign-in and database.
func TestUpdatedCompose(t *testing.T) {
	signIn := &SignInFiles{ModuleURL: "https://imkerei-abcdefgh.verein.example", Issuer: "https://verein.example", SecretFile: "/state/secrets/imkerei/oidc", Rev: "r1"}
	// dropHardening makes old the file of an older supervisor without
	// pids_limit and security_opt.
	dropHardening := func(t *testing.T, old []byte) []byte {
		t.Helper()
		var f map[string]any
		if err := json.Unmarshal(old, &f); err != nil {
			t.Fatal(err)
		}
		for _, svc := range f["services"].(map[string]any) {
			delete(svc.(map[string]any), "pids_limit")
			delete(svc.(map[string]any), "security_opt")
		}
		out, err := json.MarshalIndent(f, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	cases := []struct {
		name string
		raw  []byte
		db   DBFiles
		ing  *Ingress
		// old turns the file install wrote into the installed one.
		old func(t *testing.T, old []byte) []byte
	}{
		{name: "sqlite", raw: imkerei(t)},
		{name: "postgres", raw: imkereiPG(t), db: testDBFiles(t)},
		{name: "none", raw: noDatabase(t)},
		{name: "sqlite with surface and sign-in", raw: imkereiIngress(t), ing: &Ingress{RelayImage: otherDigest, Dir: "/run/ingress/imkerei", SignIn: signIn}},
		{name: "postgres with relay over TCP", raw: imkereiPGIngress(t), db: testDBFiles(t), ing: &Ingress{RelayImage: otherDigest, Port: 20000}},
		{name: "paths with $", raw: imkereiPGIngress(t), db: DBFiles{AdminPassword: "/st$te/a", Password: "/st$te/p", InitScript: "/st$te/i.sql"},
			ing: &Ingress{RelayImage: otherDigest, Dir: "/run/in$gress/imkerei", SignIn: &SignInFiles{ModuleURL: signIn.ModuleURL, Issuer: signIn.Issuer, SecretFile: "/st$te/oidc", Rev: "r2"}}},
		{name: "older hardening, sqlite", raw: imkerei(t), old: dropHardening},
		{name: "older hardening, postgres with surface", raw: imkereiPGIngress(t), db: testDBFiles(t),
			ing: &Ingress{RelayImage: otherDigest, Dir: "/run/ingress/imkerei", SignIn: signIn}, old: dropHardening},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			oldM := parseManifest(t, tc.raw)
			old, err := Compose(oldM, imkereiRepo+"@"+testDigest, tc.db, tc.ing, nil)
			if err != nil {
				t.Fatal(err)
			}
			if tc.old == nil {
				same, stale, err := updatedCompose(old, oldM, imkereiRepo+"@"+testDigest, nil)
				if err != nil || stale != nil || !bytes.Equal(same, old) {
					t.Fatalf("round trip: %v %v\n%s\n%s", err, stale, old, same)
				}
			} else {
				old = tc.old(t, old)
			}
			newRaw := []byte(strings.Replace(string(withVersion(tc.raw, newVersion)), `"memory_mb": 384, "cpu": 1`, `"memory_mb": 128, "cpu": 0.25`, 1))
			newM := parseManifest(t, newRaw)
			want, err := Compose(newM, newRef, tc.db, tc.ing, nil)
			if err != nil {
				t.Fatal(err)
			}
			got, stale, err := updatedCompose(old, newM, newRef, nil)
			if err != nil || stale != nil || !bytes.Equal(got, want) {
				t.Fatalf("updated: %v %v\n%s\nwant\n%s", err, stale, got, want)
			}
		})
	}
	t.Run("db image stays", func(t *testing.T) {
		oldM := parseManifest(t, imkereiPG(t))
		old, err := Compose(oldM, imkereiRepo+"@"+testDigest, testDBFiles(t), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		const olderPG = postgresRepo + ":18-alpine@" + otherDigest
		old = bytes.Replace(old, []byte(PostgresImage), []byte(olderPG), 1)
		got, stale, err := updatedCompose(old, parseManifest(t, withVersion(imkereiPG(t), newVersion)), newRef, nil)
		var f composeFile
		if err == nil {
			err = json.Unmarshal(got, &f)
		}
		if err != nil || stale != nil || f.Services[dbService].Image != olderPG || f.Services["imkerei"].PidsLimit != 256 {
			t.Fatalf("%v %v %+v", err, stale, f.Services[dbService])
		}
	})
	// What composeInputs cannot read falls back to the derivation of the
	// old file, which keeps its settings, and says why.
	t.Run("inputs unreadable", func(t *testing.T) {
		oldM := parseManifest(t, imkereiPG(t))
		old, err := Compose(oldM, imkereiRepo+"@"+testDigest, testDBFiles(t), nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		var f map[string]any
		if err := json.Unmarshal(old, &f); err != nil {
			t.Fatal(err)
		}
		delete(f, "configs")
		delete(f["services"].(map[string]any)["imkerei"].(map[string]any), "pids_limit")
		old, _ = json.MarshalIndent(f, "", "  ")
		newM := parseManifest(t, withVersion(imkereiPG(t), newVersion))
		got, stale, err := updatedCompose(old, newM, newRef, nil)
		want, derr := derivedCompose(old, newM, newRef, nil)
		if err != nil || derr != nil || stale == nil || !strings.Contains(stale.Error(), "lacks a file of the database") || !bytes.Equal(got, want) {
			t.Fatalf("%v %v %v\n%s", err, derr, stale, got)
		}
	})
	if _, _, err := updatedCompose([]byte(`{"name": "x", "services": {}, "extra": 1}`), parseManifest(t, imkerei(t)), newRef, nil); err == nil {
		t.Fatal("unknown field accepted")
	}
	if _, _, err := updatedCompose([]byte(`{"name": "x", "services": {}}`), parseManifest(t, imkerei(t)), newRef, nil); err == nil {
		t.Fatal("compose without the module accepted")
	}
	if _, _, err := updatedCompose([]byte(`{}`), parseManifest(t, imkerei(t)), imkereiRepo+":"+newVersion, nil); err == nil {
		t.Fatal("tag accepted")
	}
}

// A module from the catalog stores the digest of the image index (the
// list of platforms) that packaging/module-images.json pins, not the
// digest of the image of the machine's platform: on amd64 and on arm64
// alike, Docker names the pulled index in RepoDigests while the local
// image (its ID, the platform manifest) differs per platform. The core
// compares exactly that stored digest with
// packaging/published-module-digests.json (core/internal/capability).
// Counter-check: if Docker reported only the digest of the platform
// manifest, the install stops with digest_mismatch instead of storing it.
func TestInstallStoresIndexDigest(t *testing.T) {
	const index = "sha256:6a02e6330dec197f4feedffcf0cc4956fdf111fa7a573693dcc3ebcf2d0bf83c"
	platforms := map[string]string{
		"amd64": "sha256:1111111111111111111111111111111111111111111111111111111111111111",
		"arm64": "sha256:2222222222222222222222222222222222222222222222222222222222222222",
	}
	for _, arch := range []string{"amd64", "arm64"} {
		platform := platforms[arch]
		t.Run(arch, func(t *testing.T) {
			catalog := pinnedCatalog(t, imkerei(t), index)
			dir := privateDir(t)
			d := newFake()
			d.image = Image{ID: platform, RepoDigests: []string{imkereiRepo + "@" + index}}
			if r := runMain(t, d, "install", "--catalog-id", "imkerei", "--catalog", catalog, "--dir", dir); r.code != 0 {
				t.Fatalf("install: %d %s", r.code, r.stderr)
			}
			st, err := readState(moduleDir(dir, "imkerei"))
			if err != nil || st == nil || st.Digest != index || st.Image != imkereiRepo+"@"+index {
				t.Fatalf("state %+v, %v", st, err)
			}
			mods, _, err := collect(context.Background(), d, dir, false, time.Now(), slog.New(slog.DiscardHandler))
			if err != nil || len(mods) != 1 || mods[0].Digest != index {
				t.Fatalf("status %+v, %v", mods, err)
			}

			// Only the platform digest: refused, nothing stored.
			dir = privateDir(t)
			d = newFake()
			d.image = Image{ID: platform, RepoDigests: []string{imkereiRepo + "@" + platform}}
			if r := runMain(t, d, "install", "--catalog-id", "imkerei", "--catalog", catalog, "--dir", dir); r.code == 0 {
				t.Fatal("installed with only the platform digest")
			}
			entry, _ := findCatalog(readPackageCatalog(catalog, slog.New(slog.DiscardHandler)), "imkerei")
			ctx := context.Background()
			err = installFromManifest(ctx, Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Now: time.Now, Getenv: func(string) string { return "" }},
				slog.New(slog.DiscardHandler), entry.raw,
				installOptions{manifest: entry.path, dir: dir, fromCatalog: true, imagePin: entry.pin})
			if got := jobCode(ctx, err); got != CodeDigestMismatch {
				t.Fatalf("job code %q, want %q (%v)", got, CodeDigestMismatch, err)
			}
			if st, _ := readState(moduleDir(dir, "imkerei")); st != nil {
				t.Fatalf("stored %+v", st)
			}
		})
	}
}
