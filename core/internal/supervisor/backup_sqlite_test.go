package supervisor

import (
	"archive/tar"
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
	_ "modernc.org/sqlite" // only for TestVolumeBackupKeepsWAL

	"github.com/vereinos/vereinos/core/internal/backup"
)

// personalName stands for a file name in a volume that must never reach a
// log or a message.
const personalName = "mitglied-erika.txt"

// tarEntry is one entry of a test archive; typ 0 means a regular file.
type tarEntry struct {
	name     string
	typ      byte
	body     string
	mode     int64
	uid      int
	linkname string
}

func buildTar(entries ...tarEntry) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Uid: e.uid, Gid: e.uid, Linkname: e.linkname,
			ModTime: time.Date(2026, 10, 20, 8, 0, 0, 0, time.UTC)}
		if h.Typeflag == 0 {
			h.Typeflag = tar.TypeReg
			h.Size = int64(len(e.body))
		}
		if h.Mode == 0 {
			h.Mode = 0o644
		}
		if err := tw.WriteHeader(h); err != nil {
			panic(err)
		}
		if _, err := io.WriteString(tw, e.body); err != nil {
			panic(err)
		}
	}
	if err := tw.Close(); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

// defaultVolumeTar is what CopyFrom of the fake writes: docker cp of a
// small /data.
var defaultVolumeTar = buildTar(
	tarEntry{name: "data/", typ: tar.TypeDir, mode: 0o755, uid: 65532},
	tarEntry{name: "data/app.db", body: "SQLite format 3", uid: 65532},
)

// dockerVolume is the volume of most tests as docker cp delivers it: a
// database with WAL, attachments, a symlink and a setuid file of root.
var dockerVolume = buildTar(
	tarEntry{name: "data/", typ: tar.TypeDir, mode: 0o755, uid: 65532},
	tarEntry{name: "data/app.db", body: "SQLite format 3 main", uid: 65532},
	tarEntry{name: "data/app.db-wal", body: "WAL frames", uid: 65532},
	tarEntry{name: "data/files/", typ: tar.TypeDir, mode: 0o750, uid: 65532},
	tarEntry{name: "data/files/" + personalName, body: "Anhang", uid: 65532},
	tarEntry{name: "data/files/link", typ: tar.TypeSymlink, linkname: "/etc/passwd", uid: 65532},
	tarEntry{name: "data/tool", body: "#!/bin/sh", mode: 0o4755, uid: 0},
)

// tarHeaders lists the entries of a tar.
func tarHeaders(t *testing.T, data []byte) []*tar.Header {
	t.Helper()
	var hs []*tar.Header
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return hs
		}
		if err != nil {
			t.Fatal(err)
		}
		hs = append(hs, h)
	}
}

func tarNames(t *testing.T, data []byte) []string {
	t.Helper()
	var names []string
	for _, h := range tarHeaders(t, data) {
		names = append(names, h.Name)
	}
	return names
}

// runAt runs Main like runMain, with ctx and the clock at now.
func runAt(t *testing.T, ctx context.Context, d Docker, now time.Time, args ...string) result {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := Main(ctx, args, Env{
		Docker: d, Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""),
		Getenv:       func(string) string { return "" },
		Now:          func() time.Time { return now },
		WaitTimeout:  200 * time.Millisecond,
		PollInterval: 10 * time.Millisecond,
		Executable:   fakeExecutable(t),
	})
	return result{code, stdout.String(), stderr.String()}
}

func (e *backupEnv) identities(t *testing.T) []age.Identity {
	t.Helper()
	ids, err := backup.ReadIdentityFile(e.identity, nil)
	if err != nil {
		t.Fatal(err)
	}
	return ids
}

// outerEntries decrypts the backup at path and returns the names of its
// entries and the content of volume.tar.
func (e *backupEnv) outerEntries(t *testing.T, path string) ([]string, []byte) {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	plain, err := age.Decrypt(f, e.identities(t)...)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	var vol []byte
	tr := tar.NewReader(plain)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return names, vol
		}
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, h.Name)
		if h.Name == volumeEntry {
			if vol, err = io.ReadAll(tr); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// volumeBackup writes a backup of imkerei in version v with vol as
// volume.tar into a directory of its own, straight through package backup.
func volumeBackup(t *testing.T, e *backupEnv, v string, vol []byte, at time.Time) string {
	t.Helper()
	rs, err := backup.ReadRecipients(e.recipients)
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "volume")
	if err := os.WriteFile(p, vol, 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := backup.Create(t.TempDir(), rs, backup.Manifest{Kind: backup.ModuleKind("imkerei"), ID: "imkerei", Version: v, CreatedAt: at},
		[]backup.Entry{{Name: volumeEntry, Path: p}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Path
}

// normalized is dockerVolume as filterVolume writes it.
func normalized(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, err := filterVolume(bytes.NewReader(dockerVolume), &buf, tarFromDocker); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// isChange reports whether a call of the fake changes something.
func isChange(call string) bool { return !strings.HasPrefix(call, "cp from ") }

func listBackups(t *testing.T, dir string) []string {
	t.Helper()
	names, err := filepath.Glob(filepath.Join(dir, "vereinos-*"))
	if err != nil {
		t.Fatal(err)
	}
	return names
}

const sqliteContainer = "vos-imkerei-imkerei-1"

func TestSQLiteBackupCreate(t *testing.T) {
	cp := "cp from " + sqliteContainer + " /data"
	cases := []struct {
		name  string
		setup func(d *fakeDocker)
		seq   []string
	}{
		{"running", nil, []string{"stop imkerei", cp, "up imkerei"}},
		{"stop reported late once", func(d *fakeDocker) { d.stopLag = 1 }, []string{"stop imkerei", cp, "up imkerei"}},
		{"stop reported late three times", func(d *fakeDocker) { d.stopLag = 3 }, []string{"stop imkerei", cp, "up imkerei"}},
		{"stopped", func(d *fakeDocker) { d.serviceStates = map[string]string{"imkerei": "exited"} }, []string{cp}},
		{"never started", func(d *fakeDocker) { d.serviceStates = map[string]string{"imkerei": "created"} }, []string{cp}},
		{"no container", func(d *fakeDocker) { d.serviceStates = map[string]string{"imkerei": ""} }, []string{"create", cp}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			e.d.volumeTar = dockerVolume
			if tc.setup != nil {
				tc.setup(e.d)
			}
			e.d.seq = nil
			written := -1
			e.d.afterUp = func() { written = len(listBackups(t, e.out)) }
			r := e.create(t)
			if r.code != 0 {
				t.Fatalf("create: %d %s", r.code, r.stderr)
			}
			if !slices.Equal(e.d.seq, tc.seq) {
				t.Fatalf("calls %q, want %q", e.d.seq, tc.seq)
			}
			if tc.seq[0] == "stop imkerei" && written != 0 {
				t.Fatalf("backup written before the module started again (%d files)", written)
			}
			path := strings.TrimSuffix(r.stdout, "\n")
			if want := filepath.Join(e.out, "vereinos-module-imkerei-20261023T100000Z.tar.age"); path != want {
				t.Fatalf("stdout %q, want %s", r.stdout, want)
			}
			names, vol := e.outerEntries(t, path)
			if !slices.Equal(names, []string{backup.ManifestName, volumeEntry, backup.ChecksumsName}) {
				t.Fatalf("entries %q", names)
			}
			want := []string{"app.db", "app.db-wal", "files/", "files/" + personalName, "tool"}
			if got := tarNames(t, vol); !slices.Equal(got, want) {
				t.Fatalf("volume.tar %q, want %q", got, want)
			}
			for _, h := range tarHeaders(t, vol) {
				if h.Uid != volumeOwner || h.Gid != volumeOwner || h.Mode&^0o777 != 0 || h.Uname != "" {
					t.Errorf("%s: owner %d:%d %q, mode %o", h.Name, h.Uid, h.Gid, h.Uname, h.Mode)
				}
			}
			if !strings.Contains(r.stderr, "level=WARN") || !strings.Contains(r.stderr, "skipped=1") {
				t.Fatalf("no warning about the symlink:\n%s", r.stderr)
			}
			if strings.Contains(r.stderr+r.stdout, personalName) || strings.Contains(r.stderr, "not supported yet") {
				t.Fatalf("output:\n%s%s", r.stdout, r.stderr)
			}
			if r := runMain(t, e.d, "backup", "verify", path, "--identity", e.identity); r.code != 0 ||
				!strings.Contains(r.stdout, "backup intact") || !strings.Contains(r.stdout, "module imkerei 2026.10.0") {
				t.Fatalf("verify: %d %s %s", r.code, r.stdout, r.stderr)
			}
		})
	}
}

func TestSQLiteBackupCreateFails(t *testing.T) {
	cp := "cp from " + sqliteContainer + " /data"
	cases := []struct {
		name string
		// setup may cancel the context of the run.
		setup  func(d *fakeDocker, cancel context.CancelFunc)
		seq    []string
		stderr string
		// written: the backup is there despite the error.
		written bool
	}{
		{"docker cp fails", func(d *fakeDocker, _ context.CancelFunc) {
			d.copyFrom = func(_ context.Context, w io.Writer) error {
				_, _ = w.Write(dockerVolume[:1024])
				return &ExecError{Name: "docker cp", Err: errors.New("exit status 1"), Stderr: "write /data/files/" + personalName + ": i/o error"}
			}
		}, []string{"stop imkerei", cp, "up imkerei"}, "docker cp: exit status 1", false},
		{"SIGTERM during the copy", func(d *fakeDocker, cancel context.CancelFunc) {
			d.copyFrom = func(ctx context.Context, w io.Writer) error {
				_, _ = w.Write(dockerVolume[:512])
				cancel()
				<-ctx.Done()
				return fmt.Errorf("docker cp: %w", ctx.Err())
			}
		}, []string{"stop imkerei", cp, "up imkerei"}, "context canceled", false},
		{"unexpected archive", func(d *fakeDocker, _ context.CancelFunc) {
			d.volumeTar = buildTar(tarEntry{name: "etc/", typ: tar.TypeDir})
		}, []string{"stop imkerei", cp, "up imkerei"}, "is not the directory /data", false},
		{"module does not stop", func(d *fakeDocker, _ context.CancelFunc) {
			d.stopIgnored = true
			d.restarts = []int{2}
		}, []string{"stop imkerei", "stop imkerei", "up imkerei"},
			"module imkerei did not stop (state: running): container " + sqliteContainer + " after 200ms, restart count 2", false},
		{"only the start fails", func(d *fakeDocker, _ context.CancelFunc) {
			d.upErr = errors.New("docker compose up: boom")
		}, []string{"stop imkerei", cp, "up imkerei"}, "the module did not start: docker compose up: boom", true},
		{"no container and create fails", func(d *fakeDocker, _ context.CancelFunc) {
			d.serviceStates = map[string]string{"imkerei": ""}
			d.createErr = errors.New("docker compose up: no such image")
		}, []string{"create"}, "no such image", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			e.d.volumeTar = dockerVolume
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			tc.setup(e.d, cancel)
			e.d.seq = nil
			r := runAt(t, ctx, e.d, time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC),
				"backup", "create", "imkerei", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients)
			// Only a module that did not start again keeps its mark, for the
			// next run.
			mark := stopMarkPath(e.dir, "imkerei")
			if _, err := os.Stat(mark); (err == nil) != (tc.name == "only the start fails") {
				t.Fatalf("mark: %v", err)
			}
			_ = os.Remove(mark)
			e.assertClean(t)
			if r.code != exitRuntime || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want 1 with %q\n%s", r.code, tc.stderr, r.stderr)
			}
			if !slices.Equal(e.d.seq, tc.seq) {
				t.Fatalf("calls %q, want %q", e.d.seq, tc.seq)
			}
			files := listBackups(t, e.out)
			if tc.written != (len(files) == 2) || !tc.written && len(files) != 0 {
				t.Fatalf("files in the backup directory: %v", files)
			}
			if tc.written != (r.stdout != "") {
				t.Fatalf("stdout %q", r.stdout)
			}
			if strings.Contains(r.stderr+r.stdout, personalName) {
				t.Fatalf("a name from the volume in the output:\n%s", r.stderr)
			}
		})
	}
}

func TestServiceStopped(t *testing.T) {
	c := func(service, state string) Container {
		return Container{Name: "vos-imkerei-" + service + "-" + state, Service: service, State: state}
	}
	cases := []struct {
		name    string
		cs      []Container
		stopped bool
		first   string
	}{
		{"no container", nil, true, ""},
		{"only the relay runs", []Container{c("relay", "running"), c("imkerei", "exited")}, true, ""},
		{"one exited, one running", []Container{c("imkerei", "exited"), c("imkerei", "running")}, false, "vos-imkerei-imkerei-running"},
		{"both stopped", []Container{c("imkerei", "exited"), c("imkerei", "dead")}, true, ""},
		{"restarting", []Container{c("imkerei", "restarting")}, false, "vos-imkerei-imkerei-restarting"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, stopped := serviceStopped(tc.cs, "imkerei")
			if stopped != tc.stopped || got.Name != tc.first {
				t.Fatalf("serviceStopped = %q, %v; want %q, %v", got.Name, stopped, tc.first, tc.stopped)
			}
		})
	}
}

// A run killed during docker cp leaves the plain copy behind; the next
// create or restore deletes it right after taking the lock.
func TestSQLiteBackupRemovesStaleCopies(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	stale := func() {
		t.Helper()
		tmp := backupTmpDir(e.dir)
		if err := os.MkdirAll(tmp, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(tmp, "volume-x"), dockerVolume, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	stale()
	r := e.create(t) // assertClean: backup-tmp is empty
	if r.code != 0 {
		t.Fatalf("create: %d %s", r.code, r.stderr)
	}
	stale()
	// The restore runs a second later, so its own backup gets another name.
	r = runAt(t, context.Background(), e.d, time.Date(2026, 10, 23, 10, 0, 1, 0, time.UTC),
		"backup", "restore", strings.TrimSpace(r.stdout), "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", e.out)
	e.assertClean(t)
	if r.code != 0 {
		t.Fatalf("restore: %d %s", r.code, r.stderr)
	}
}

func TestSQLiteBackupCreateAll(t *testing.T) {
	e := newBackupEnv(t, imkereiPG(t))
	for _, raw := range [][]byte{
		[]byte(strings.ReplaceAll(string(imkerei(t)), "imkerei", "chor")),
		[]byte(strings.ReplaceAll(string(imkerei(t)), "imkerei", "lager")),
		[]byte(strings.ReplaceAll(string(noDatabase(t)), "imkerei", "info")),
	} {
		if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, raw), "--dir", e.dir); r.code != 0 {
			t.Fatalf("install: %d %s", r.code, r.stderr)
		}
	}
	e.d.serviceStates = map[string]string{"lager": "exited"}
	e.d.seq = nil
	r := runMain(t, e.d, "backup", "create", "--all", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients)
	e.assertClean(t)
	if r.code != 0 || !strings.Contains(r.stderr, "vos-supervisor: backed up 3, skipped 1, failed: none") || strings.Contains(r.stderr, "not supported yet") {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	var want []string
	for _, id := range []string{"chor", "imkerei", "lager"} {
		want = append(want, filepath.Join(e.out, "vereinos-module-"+id+"-20261023T100000Z.tar.age"))
	}
	if got := strings.Fields(r.stdout); !slices.Equal(got, want) {
		t.Fatalf("stdout %q, want %q", got, want)
	}
	wantSeq := []string{"stop chor", "cp from vos-chor-chor-1 /data", "up chor", "cp from vos-lager-lager-1 /data"}
	if !slices.Equal(e.d.seq, wantSeq) {
		t.Fatalf("calls %q, want %q", e.d.seq, wantSeq)
	}
}

func TestSQLiteBackupVerify(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	at := time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)
	good := volumeBackup(t, e, "2026.10.0", normalized(t), at)
	r := runMain(t, e.d, "backup", "verify", good, "--identity", e.identity)
	if r.code != 0 || !strings.Contains(r.stdout, "backup intact") || !strings.Contains(r.stdout, "module imkerei 2026.10.0") {
		t.Fatalf("good backup: %d %s %s", r.code, r.stdout, r.stderr)
	}
	dir := tarEntry{name: "files/", typ: tar.TypeDir, mode: 0o755}
	cases := []struct {
		name    string
		entries []tarEntry
	}{
		{"symlink", []tarEntry{{name: "link", typ: tar.TypeSymlink, linkname: "/etc/shadow"}}},
		{"hard link", []tarEntry{{name: "a", body: "x"}, {name: "b", typ: tar.TypeLink, linkname: "a"}}},
		{"device", []tarEntry{{name: "null", typ: tar.TypeChar}}},
		{"parent directory", []tarEntry{{name: "../x", body: "x"}}},
		{"absolute path", []tarEntry{{name: "/etc/cron.d/x", body: "x"}}},
		{"dot", []tarEntry{{name: "./", typ: tar.TypeDir}}},
		{"twice", []tarEntry{{name: personalName, body: "a"}, {name: personalName, body: "b"}}},
		{"file below a file", []tarEntry{{name: "a", body: "x"}, {name: "a/b", body: "y"}}},
		{"file before its directory", []tarEntry{{name: "files/" + personalName, body: "x"}, dir}},
		{"directory twice", []tarEntry{dir, dir}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := volumeBackup(t, e, "2026.10.0", buildTar(tc.entries...), at)
			r := runMain(t, e.d, "backup", "verify", bad, "--identity", e.identity)
			if r.code != exitCorrupt || strings.Contains(r.stderr+r.stdout, personalName) {
				t.Fatalf("exit %d, want %d\n%s%s", r.code, exitCorrupt, r.stdout, r.stderr)
			}
		})
	}
}

func TestSQLiteRestore(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	vol := normalized(t)
	path := volumeBackup(t, e, "2026.10.0", vol, time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
	e.d.seq = nil
	r := e.restore(t, path, "--yes")
	if r.code != 0 {
		t.Fatalf("restore: %d %s", r.code, r.stderr)
	}
	want := []string{"stop imkerei", "cp from " + sqliteContainer + " /data", "down", "volume rm vos-mod-imkerei-data", "create", "cp to " + sqliteContainer + " /data", "up"}
	if !slices.Equal(e.d.seq, want) {
		t.Fatalf("calls %q, want %q", e.d.seq, want)
	}
	if !bytes.Equal(e.d.copied, vol) {
		t.Fatalf("docker cp got %q, want volume.tar %q", tarNames(t, e.d.copied), tarNames(t, vol))
	}
	before := filepath.Join(e.out, "vereinos-module-imkerei-20261023T100000Z.tar.age")
	if _, err := os.Stat(before); err != nil {
		t.Fatalf("no backup of the data before: %v", err)
	}
	for _, s := range []string{"Module imkerei restored from the backup of 2026-10-01T03:00:00Z; it is running.", "Delete again what was deleted", before} {
		if !strings.Contains(r.stdout, s) {
			t.Errorf("stdout lacks %q:\n%s", s, r.stdout)
		}
	}
	if strings.Contains(r.stderr+r.stdout, personalName) {
		t.Fatalf("a name from the volume in the output:\n%s", r.stderr)
	}
}

func TestSQLiteRestoreRefuses(t *testing.T) {
	cases := []struct {
		name     string
		manifest func(*testing.T) []byte
		// backup returns the file to restore and extra arguments.
		backup func(t *testing.T, e *backupEnv) (string, []string)
		want   int
		stderr string
	}{
		{"damaged", imkerei, func(t *testing.T, e *backupEnv) (string, []string) {
			p := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			data[len(data)/2] ^= 1
			if err := os.WriteFile(p, data, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.Remove(p + backup.SumSuffix); err != nil {
				t.Fatal(err)
			}
			return p, nil
		}, exitCorrupt, "damaged"},
		{"symlink inside", imkerei, func(t *testing.T, e *backupEnv) (string, []string) {
			vol := buildTar(tarEntry{name: "files/", typ: tar.TypeDir, mode: 0o755}, tarEntry{name: "files/x", typ: tar.TypeSymlink, linkname: "/etc"})
			return volumeBackup(t, e, "2026.10.0", vol, time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)), nil
		}, exitCorrupt, "neither a directory nor a regular file"},
		{"no recipients file", imkerei, func(t *testing.T, e *backupEnv) (string, []string) {
			p := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
			return p, []string{"--recipients", filepath.Join(t.TempDir(), "none.txt")}
		}, exitUsage, "keygen"},
		{"newer version", imkerei, func(t *testing.T, e *backupEnv) (string, []string) {
			return volumeBackup(t, e, "2026.11.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)), nil
		}, exitUsage, "install 2026.11.0 first"},
		{"PostgreSQL backup on a sqlite module", imkerei, func(t *testing.T, e *backupEnv) (string, []string) {
			return moduleBackup(t, e, "2026.10.0", []byte(fakeDump)), nil
		}, exitUsage, "backup of a PostgreSQL database"},
		{"sqlite backup on a PostgreSQL module", imkereiPG, func(t *testing.T, e *backupEnv) (string, []string) {
			return volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)), nil
		}, exitUsage, "backup of a data volume"},
		{"module without database", noDatabase, func(t *testing.T, e *backupEnv) (string, []string) {
			return volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC)), nil
		}, exitUsage, "no database of its own"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, tc.manifest(t))
			path, extra := tc.backup(t, e)
			e.d.seq, e.d.execs = nil, nil
			r := e.restore(t, path, append([]string{"--yes"}, extra...)...)
			if r.code != tc.want || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want %d with %q\n%s", r.code, tc.want, tc.stderr, r.stderr)
			}
			if slices.ContainsFunc(e.d.seq, isChange) || len(e.d.execs) > 0 {
				t.Fatalf("docker changed something: %q %q", e.d.seq, e.d.execs)
			}
			if files := listBackups(t, e.out); len(files) > 0 {
				t.Fatalf("backup written: %v", files)
			}
		})
	}
}

// After the volume is gone, a failure leaves the module stopped and names
// the backup of the data from before; the same restore again succeeds.
func TestSQLiteRestoreCopyFails(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	path := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
	e.d.copyTo = func(_ context.Context, r io.Reader) error {
		_, _ = io.CopyN(io.Discard, r, 700)
		return &ExecError{Name: "docker cp", Err: errors.New("exit status 1"), Stderr: "open /data/files/" + personalName + ": no space left on device"}
	}
	e.d.seq = nil
	args := []string{"backup", "restore", path, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients, "--out-dir", e.out}
	r := runAt(t, context.Background(), e.d, time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC), args...)
	e.assertClean(t)
	before := filepath.Join(e.out, "vereinos-module-imkerei-20261023T100000Z.tar.age")
	if r.code != exitRuntime || !strings.Contains(r.stderr, "module stays stopped") || !strings.Contains(r.stderr, "vos-supervisor backup restore "+before) {
		t.Fatalf("exit %d\n%s", r.code, r.stderr)
	}
	if slices.ContainsFunc(e.d.seq, func(c string) bool { return strings.HasPrefix(c, "up") }) {
		t.Fatalf("module started with an incomplete volume: %q", e.d.seq)
	}
	if strings.Contains(r.stderr+r.stdout, personalName) {
		t.Fatalf("a name from the volume in the output:\n%s", r.stderr)
	}

	e.d.copyTo, e.d.seq = nil, nil
	r = runAt(t, context.Background(), e.d, time.Date(2026, 10, 23, 10, 5, 0, 0, time.UTC), args...)
	e.assertClean(t)
	if r.code != 0 || !bytes.Equal(e.d.copied, normalized(t)) {
		t.Fatalf("second restore: %d\n%s", r.code, r.stderr)
	}
	// The module was stopped, so the second backup of the data before
	// stops nothing.
	if want := []string{"cp from " + sqliteContainer + " /data", "down", "volume rm vos-mod-imkerei-data", "create", "cp to " + sqliteContainer + " /data", "up"}; !slices.Equal(e.d.seq, want) {
		t.Fatalf("calls %q, want %q", e.d.seq, want)
	}
}

// Failures before the volume is removed leave the data as it is and start
// the module again, unless it was stopped before the restore.
func TestSQLiteRestoreFailsBeforeChange(t *testing.T) {
	failCopy := func(d *fakeDocker) {
		d.copyFrom = func(context.Context, io.Writer) error { return errors.New("docker cp: exit status 1") }
	}
	failDown := func(d *fakeDocker) { d.downErr = errors.New("docker compose down: boom") }
	stopped := func(d *fakeDocker) { d.serviceStates = map[string]string{"imkerei": "exited"} }
	cases := []struct {
		name   string
		setup  []func(d *fakeDocker)
		stderr string
		// started: the last call starts the module.
		started bool
	}{
		{"backup of the data before fails", []func(*fakeDocker){failCopy}, "stopped before any change", true},
		{"compose down fails", []func(*fakeDocker){failDown}, "its data is unchanged", true},
		{"backup of the data before fails, module was stopped", []func(*fakeDocker){stopped, failCopy}, "stopped before any change", false},
		{"compose down fails, module was stopped", []func(*fakeDocker){stopped, failDown}, "the module was stopped before and stays stopped", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			path := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
			for _, f := range tc.setup {
				f(e.d)
			}
			e.d.seq = nil
			r := e.restore(t, path, "--yes")
			if r.code != exitRuntime || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d\n%s", r.code, r.stderr)
			}
			if slices.Contains(e.d.seq, "volume rm vos-mod-imkerei-data") {
				t.Fatalf("calls %q", e.d.seq)
			}
			upped := slices.ContainsFunc(e.d.seq, func(c string) bool { return strings.HasPrefix(c, "up") })
			if upped != tc.started || tc.started && !strings.HasPrefix(e.d.seq[len(e.d.seq)-1], "up") {
				t.Fatalf("calls %q, module started: %v", e.d.seq, upped)
			}
		})
	}
}

// The backup of the data before a restore goes into the backup directory;
// only the default one is rotated by the nightly run, so for another the
// output asks to delete the file.
func TestSQLiteRestoreBeforeBackupDirectory(t *testing.T) {
	cases := []struct {
		name   string
		env    string // VOS_BACKUP_DIR
		outDir bool   // pass --out-dir
		want   string
	}{
		{"other directory", "", true, "delete the file once you no longer need it"},
		{"VOS_BACKUP_DIR", "out", false, "it goes with the other backups after --keep-days"},
		{"--out-dir is VOS_BACKUP_DIR", "out", true, "it goes with the other backups after --keep-days"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			path := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
			args := []string{"backup", "restore", path, "--yes", "--dir", e.dir, "--identity", e.identity, "--recipients", e.recipients}
			if tc.outDir {
				args = append(args, "--out-dir", e.out)
			}
			var stdout, stderr bytes.Buffer
			code := Main(context.Background(), args, Env{
				Docker: e.d, Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""),
				Getenv: func(k string) string {
					if k == "VOS_BACKUP_DIR" && tc.env != "" {
						return e.out
					}
					return ""
				},
				Now:          func() time.Time { return time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC) },
				WaitTimeout:  200 * time.Millisecond,
				PollInterval: 10 * time.Millisecond,
				Executable:   fakeExecutable(t),
			})
			e.assertClean(t)
			before := filepath.Join(e.out, "vereinos-module-imkerei-20261023T100000Z.tar.age")
			if code != 0 || !strings.Contains(stdout.String(), before) || !strings.Contains(stdout.String(), tc.want) {
				t.Fatalf("exit %d, want %q\n%s%s", code, tc.want, stdout.String(), stderr.String())
			}
		})
	}
}

// A backup marks the module before it stops it and deletes the mark once
// it runs again. A run killed in between leaves the mark (and the module
// stopped); the next backup of the module starts it again, unless the
// administration stopped it meanwhile.
func TestSQLiteBackupStopMark(t *testing.T) {
	cp := "cp from " + sqliteContainer + " /data"
	cases := []struct {
		name string
		// setup runs after a killed run left the module stopped and marked.
		setup  func(t *testing.T, e *backupEnv)
		code   int
		seq    []string
		stderr string
		// marked: the mark is still there after the run.
		marked bool
	}{
		{"started again", nil, 0, []string{"up imkerei", "stop imkerei", cp, "up imkerei"},
			"an interrupted backup left the module stopped; starting it again", false},
		{"running again meanwhile", func(t *testing.T, e *backupEnv) { e.d.stopped = nil },
			0, []string{"stop imkerei", cp, "up imkerei"}, "", false},
		{"start fails", func(t *testing.T, e *backupEnv) { e.d.upErr = errors.New("docker compose up: boom") },
			exitRuntime, []string{"up imkerei", cp}, "did not start again (vos-supervisor start imkerei)", true},
		{"stopped by the administration", func(t *testing.T, e *backupEnv) {
			if r := runMain(t, e.d, "stop", "imkerei", "--dir", e.dir); r.code != 0 {
				t.Fatalf("stop: %d %s", r.code, r.stderr)
			}
			e.d.serviceStates = map[string]string{"imkerei": "exited"}
		}, 0, []string{cp}, "", false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newBackupEnv(t, imkerei(t))
			mark := stopMarkPath(e.dir, "imkerei")
			// The killed run: the mark is there, 0600, while the module is
			// stopped.
			e.d.copyFrom = func(_ context.Context, w io.Writer) error {
				fi, err := os.Stat(mark)
				if err != nil {
					return err
				}
				if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
					return fmt.Errorf("mark has mode %o", fi.Mode().Perm())
				}
				_, err = w.Write(defaultVolumeTar)
				return err
			}
			if r := e.create(t); r.code != 0 {
				t.Fatalf("create: %d %s", r.code, r.stderr)
			}
			e.d.copyFrom = nil
			e.d.stopped = map[string]bool{"imkerei": true}
			if err := markStopped(e.dir, "imkerei", time.Now()); err != nil {
				t.Fatal(err)
			}
			if tc.setup != nil {
				tc.setup(t, e)
			}
			e.d.seq = nil
			r := runAt(t, context.Background(), e.d, time.Date(2026, 10, 23, 11, 0, 0, 0, time.UTC),
				"backup", "create", "imkerei", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients)
			if _, err := os.Stat(mark); (err == nil) != tc.marked {
				t.Fatalf("mark there: %v, want %v", err == nil, tc.marked)
			}
			_ = os.Remove(mark)
			e.assertClean(t)
			if r.code != tc.code || !strings.Contains(r.stderr, tc.stderr) {
				t.Fatalf("exit %d, want %d with %q\n%s", r.code, tc.code, tc.stderr, r.stderr)
			}
			if !slices.Equal(e.d.seq, tc.seq) {
				t.Fatalf("calls %q, want %q", e.d.seq, tc.seq)
			}
			// The backup is written in any case.
			if len(listBackups(t, e.out)) != 4 {
				t.Fatalf("backups: %v", listBackups(t, e.out))
			}
		})
	}
}

// The backup of the data before a restore is not rotated: an old backup
// that create would delete stays.
func TestSQLiteRestoreDoesNotRotate(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	path := volumeBackup(t, e, "2026.10.0", normalized(t), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
	old := backup.FileName(backup.ModuleKind("imkerei"), time.Date(2026, 9, 23, 3, 0, 0, 0, time.UTC))
	names := []string{old}
	for day := 19; day <= 22; day++ {
		names = append(names, backup.FileName(backup.ModuleKind("imkerei"), time.Date(2026, 10, day, 3, 0, 0, 0, time.UTC)))
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(e.out, n), []byte("old"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if r := e.restore(t, path, "--yes"); r.code != 0 {
		t.Fatalf("restore: %d %s", r.code, r.stderr)
	}
	if _, err := os.Stat(filepath.Join(e.out, old)); err != nil {
		t.Fatalf("restore rotated: %v", err)
	}
	// create with --keep-days 14 does delete it.
	r := runAt(t, context.Background(), e.d, time.Date(2026, 10, 23, 11, 0, 0, 0, time.UTC),
		"backup", "create", "imkerei", "--keep-days", "14", "--dir", e.dir, "--out-dir", e.out, "--recipients", e.recipients)
	if _, err := os.Stat(filepath.Join(e.out, old)); r.code != 0 || !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("create: %d %v\n%s", r.code, err, r.stderr)
	}
}

// Rows in the WAL that were never checkpointed survive the way through
// the filter, the backup and the restore filter.
func TestVolumeBackupKeepsWAL(t *testing.T) {
	src := t.TempDir()
	db, err := sql.Open("sqlite", filepath.Join(src, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	for _, q := range []string{"PRAGMA journal_mode=WAL", "PRAGMA wal_autocheckpoint=0", "CREATE TABLE probe (v INTEGER)"} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	for i := range 100 {
		if _, err := db.Exec("INSERT INTO probe VALUES (?)", i); err != nil {
			t.Fatal(err)
		}
	}
	if fi, err := os.Stat(filepath.Join(src, "app.db-wal")); err != nil || fi.Size() == 0 {
		t.Fatalf("no WAL: %v", err)
	}
	if err := os.Mkdir(filepath.Join(src, "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "files", personalName), []byte("Anhang"), 0o600); err != nil {
		t.Fatal(err)
	}

	// As docker cp of the stopped container: the database is open, so
	// nothing was checkpointed.
	var vol bytes.Buffer
	if _, err := filterVolume(bytes.NewReader(dirTar(t, src)), &vol, tarFromDocker); err != nil {
		t.Fatal(err)
	}
	e := newBackupEnv(t, imkerei(t))
	path := volumeBackup(t, e, "2026.10.0", vol.Bytes(), time.Date(2026, 10, 1, 3, 0, 0, 0, time.UTC))
	dst := t.TempDir()
	_, _, err = backup.ReadFile(path, e.identities(t), backup.Handler{Entry: func(_ string, _ int64, r io.Reader) error {
		var out bytes.Buffer
		if _, err := filterVolume(r, &out, tarFromBackup); err != nil {
			return err
		}
		return extractTar(out.Bytes(), dst)
	}})
	if err != nil {
		t.Fatal(err)
	}
	restored, err := sql.Open("sqlite", filepath.Join(dst, "app.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer restored.Close()
	var n int
	if err := restored.QueryRow("SELECT count(*) FROM probe").Scan(&n); err != nil || n != 100 {
		t.Fatalf("rows after the restore: %d %v", n, err)
	}
	if data, err := os.ReadFile(filepath.Join(dst, "files", personalName)); err != nil || string(data) != "Anhang" {
		t.Fatalf("attachment: %q %v", data, err)
	}
}

// dirTar packs dir like docker cp <c>:/data -.
func dirTar(t *testing.T, dir string) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		h, err := tar.FileInfoHeader(fi, "")
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		h.Name = "data"
		if rel != "." {
			h.Name += "/" + filepath.ToSlash(rel)
		}
		if d.IsDir() {
			h.Name += "/"
		}
		if err := tw.WriteHeader(h); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		_, err = tw.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// extractTar unpacks a tar that filterVolume wrote into dir.
func extractTar(data []byte, dir string) error {
	tr := tar.NewReader(bytes.NewReader(data))
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		p := filepath.Join(dir, filepath.FromSlash(strings.TrimSuffix(h.Name, "/")))
		if h.Typeflag == tar.TypeDir {
			if err := os.Mkdir(p, 0o700); err != nil {
				return err
			}
			continue
		}
		body, err := io.ReadAll(tr)
		if err != nil {
			return err
		}
		if err := os.WriteFile(p, body, 0o600); err != nil {
			return err
		}
	}
}

func TestFilterVolume(t *testing.T) {
	root := tarEntry{name: "data/", typ: tar.TypeDir, mode: 0o755}
	cases := []struct {
		name    string
		from    tarSource
		in      []byte
		skipped int
		names   []string
		err     string
	}{
		{"docker", tarFromDocker, dockerVolume, 1, []string{"app.db", "app.db-wal", "files/", "files/" + personalName, "tool"}, ""},
		{"docker, devices and links skipped", tarFromDocker, buildTar(root,
			tarEntry{name: "data/fifo", typ: tar.TypeFifo}, tarEntry{name: "data/a", body: "a"},
			tarEntry{name: "data/b", typ: tar.TypeLink, linkname: "data/a"}), 2, []string{"a"}, ""},
		{"docker, root not first", tarFromDocker, buildTar(tarEntry{name: "data/a", body: "a"}), 0, nil, "is not the directory /data"},
		{"docker, outside /data", tarFromDocker, buildTar(root, tarEntry{name: "etc/passwd", body: "a"}), 0, nil, "outside of /data"},
		{"docker, nothing", tarFromDocker, nil, 0, nil, "delivered no /data"},
		{"backup", tarFromBackup, normalizedTar(), 0, []string{"app.db", "app.db-wal", "files/", "files/" + personalName, "tool"}, ""},
		{"backup, empty volume", tarFromBackup, buildTar(), 0, nil, ""},
		{"backup, symlink", tarFromBackup, buildTar(tarEntry{name: "l", typ: tar.TypeSymlink, linkname: "/"}), 0, nil, "neither a directory nor a regular file"},
		{"backup, invalid name", tarFromBackup, buildTar(tarEntry{name: "a//b", body: "x"}), 0, nil, "invalid name"},
		{"backup, truncated", tarFromBackup, normalizedTar()[:520], 0, nil, "unexpected EOF"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			skipped, err := filterVolume(bytes.NewReader(tc.in), &out, tc.from)
			if tc.err != "" {
				if err == nil || !strings.Contains(err.Error(), tc.err) {
					t.Fatalf("err %v, want %q", err, tc.err)
				}
				if tc.from == tarFromBackup && !errors.Is(err, backup.ErrCorrupt) {
					t.Fatalf("not ErrCorrupt: %v", err)
				}
				if strings.Contains(err.Error(), personalName) {
					t.Fatalf("a name from the volume in the error: %v", err)
				}
				return
			}
			if err != nil || skipped != tc.skipped {
				t.Fatalf("skipped %d, err %v", skipped, err)
			}
			if got := tarNames(t, out.Bytes()); !slices.Equal(got, tc.names) {
				t.Fatalf("names %q, want %q", got, tc.names)
			}
			// What the filter wrote, it accepts unchanged.
			var again bytes.Buffer
			if _, err := filterVolume(bytes.NewReader(out.Bytes()), &again, tarFromBackup); err != nil || !bytes.Equal(again.Bytes(), out.Bytes()) {
				t.Fatalf("filter not stable: %v", err)
			}
		})
	}
	// A failing writer is no damage of the input.
	_, err := filterVolume(bytes.NewReader(normalizedTar()), failWriter{}, tarFromBackup)
	var we *writeError
	if !errors.As(err, &we) || errors.Is(err, backup.ErrCorrupt) {
		t.Fatalf("write error: %v", err)
	}
}

func normalizedTar() []byte {
	var buf bytes.Buffer
	if _, err := filterVolume(bytes.NewReader(dockerVolume), &buf, tarFromDocker); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

func TestCLICopyArguments(t *testing.T) {
	ctx := context.Background()
	out := filepath.Join(t.TempDir(), "argv")
	t.Setenv("VOS_FAKE_DOCKER_OUT", out)
	cases := []struct {
		name string
		call func(c *CLI) error
		args string
	}{
		{"compose create", func(c *CLI) error {
			// ComposeCreate runs with UpTimeout; fakeCLI's 300ms is for the
			// tests of the timeout and too short under -race.
			c.UpTimeout = 10 * time.Second
			return c.ComposeCreate(ctx, "vos-a", "/x/compose.json")
		}, "compose -p vos-a -f /x/compose.json up --no-start --no-build"},
		{"copy from", func(c *CLI) error {
			var buf bytes.Buffer
			err := c.CopyFrom(ctx, "vos-a-a-1", "/data", &buf, 10*time.Second)
			if err == nil && buf.String() != "{}\n" {
				err = fmt.Errorf("stdout %q not passed on", buf.String())
			}
			return err
		}, "cp -- vos-a-a-1:/data -"},
		{"copy to", func(c *CLI) error {
			return c.CopyTo(ctx, "vos-a-a-1", "/data", strings.NewReader("tar"), 10*time.Second)
		}, "cp -a -- - vos-a-a-1:/data"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(fakeCLI(t, "argv")); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(out)
			if err != nil {
				t.Fatal(err)
			}
			if got := strings.SplitN(string(data), "\n", 2)[0]; got != tc.args {
				t.Fatalf("args %q, want %q", got, tc.args)
			}
		})
	}
	// docker's messages may name files of the volume: they stay out of the
	// error text.
	err := fakeCLI(t, "fail").CopyTo(ctx, "vos-a-a-1", "/data", strings.NewReader(""), 10*time.Second)
	var ee *ExecError
	if !errors.As(err, &ee) || strings.Contains(err.Error(), "Cannot connect") || !strings.Contains(ee.Stderr, "Cannot connect") {
		t.Fatalf("err %v", err)
	}
	c := fakeCLI(t, "hang")
	if err := c.CopyFrom(ctx, "vos-a-a-1", "/data", io.Discard, 200*time.Millisecond); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("timeout: %v", err)
	}
}

// serve starts modules an interrupted backup left stopped when it starts,
// e.g. after the reboot that killed the backup; a mark of a module that is
// no longer installed only goes.
func TestServeRestartsModulesLeftStopped(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	if err := os.MkdirAll(backupTmpDir(e.dir), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"imkerei", "chor"} {
		if err := markStopped(e.dir, id, time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	e.d.stopped = map[string]bool{"imkerei": true}
	e.d.seq = nil
	s := startServeEnv(t, e.d, e.dir, Env{Now: time.Now, WaitTimeout: time.Second, PollInterval: 10 * time.Millisecond})
	deadline := time.Now().Add(5 * time.Second)
	for {
		left, _ := filepath.Glob(filepath.Join(backupTmpDir(e.dir), stopMarkPrefix+"*"))
		if len(left) == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("marks left: %v\n%s", left, s.stop().stderr)
		}
		time.Sleep(10 * time.Millisecond)
	}
	r := s.stop()
	e.d.mu.Lock()
	seq := slices.Clone(e.d.seq)
	e.d.mu.Unlock()
	if !slices.Equal(seq, []string{"up imkerei"}) {
		t.Fatalf("calls %q\n%s", seq, r.stderr)
	}
	if !strings.Contains(r.stderr, "an interrupted backup left the module stopped; starting it again") || strings.Contains(r.stderr, "level=ERROR") {
		t.Fatalf("log:\n%s", r.stderr)
	}
	assertNoLock(t, e.dir)
}

// remove deletes the mark of its module: it would otherwise stay forever.
func TestRemoveClearsStopMark(t *testing.T) {
	e := newBackupEnv(t, imkerei(t))
	if err := os.MkdirAll(backupTmpDir(e.dir), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := markStopped(e.dir, "imkerei", time.Now()); err != nil {
		t.Fatal(err)
	}
	if r := runMain(t, e.d, "remove", "imkerei", "--dir", e.dir, "--ingress-dir", t.TempDir()); r.code != 0 {
		t.Fatalf("remove: %d %s", r.code, r.stderr)
	}
	e.assertClean(t)
}
