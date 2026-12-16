package main

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// backupFixture is a data directory with a migrated core.db and core.key,
// a private backup directory and a key pair made for this test only.
type backupFixture struct {
	t          *testing.T
	dataDir    string
	outDir     string
	recipients string
	identity   string
	environ    []string
	now        time.Time
}

func privateTempDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func newBackupFixture(t *testing.T) *backupFixture {
	t.Helper()
	f := &backupFixture{t: t, dataDir: privateTempDir(t), outDir: privateTempDir(t), now: time.Date(2026, 10, 26, 3, 15, 0, 0, time.UTC)}
	cfgFile := filepath.Join(t.TempDir(), "core.json")
	if err := os.WriteFile(cfgFile, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	f.environ = []string{"VOS_CONFIG=" + cfgFile, "VOS_DATA_DIR=" + f.dataDir, "VOS_BACKUP_DIR=" + f.outDir}
	st, err := store.Open(context.Background(), filepath.Join(f.dataDir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(f.dataDir, auth.KeyFile), testKey, 0o600); err != nil {
		t.Fatal(err)
	}
	keys := t.TempDir()
	f.recipients = filepath.Join(keys, "backup-recipients.txt")
	code, stdout, stderr := f.run("", "keygen", "--recipients", f.recipients)
	if code != 0 {
		t.Fatalf("keygen: %d %s", code, stderr)
	}
	f.identity = filepath.Join(keys, "identity.txt")
	if err := os.WriteFile(f.identity, []byte(stdout), 0o600); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *backupFixture) run(stdin string, args ...string) (int, string, string) {
	return f.runAs(os.Geteuid(), stdin, args...)
}

func (f *backupFixture) runAs(euid int, stdin string, args ...string) (int, string, string) {
	f.t.Helper()
	var out, errOut bytes.Buffer
	code := runBackup(context.Background(), args, recoverEnv{
		environ: f.environ, stdout: &out, stderr: &errOut, stdin: strings.NewReader(stdin),
		euid: func() int { return euid }, now: func() time.Time { return f.now },
	})
	if strings.Contains(errOut.String(), "AGE-SECRET-KEY") {
		f.t.Errorf("backup %v: the identity is on stderr", args)
	}
	return code, out.String(), errOut.String()
}

// create runs backup create and returns the path it prints.
func (f *backupFixture) create(args ...string) string {
	f.t.Helper()
	code, stdout, stderr := f.run("", append([]string{"create", "--recipients", f.recipients}, args...)...)
	if code != 0 {
		f.t.Fatalf("create: exit %d\n%s", code, stderr)
	}
	path := strings.TrimSuffix(stdout, "\n")
	if strings.Contains(path, "\n") || !filepath.IsAbs(path) {
		f.t.Fatalf("create printed %q, want one absolute path", stdout)
	}
	f.assertNoLeftovers()
	return path
}

// assertNoLeftovers checks that no snapshot or restore directory and no
// .part file stayed.
func (f *backupFixture) assertNoLeftovers() {
	f.t.Helper()
	for _, pattern := range []string{filepath.Join(f.dataDir, ".backup-*"), filepath.Join(f.dataDir, ".restore-*"), filepath.Join(f.outDir, "*.part")} {
		if left, _ := filepath.Glob(pattern); len(left) > 0 {
			f.t.Fatalf("left behind: %v", left)
		}
	}
}

func TestBackupRoundTrip(t *testing.T) {
	f := newBackupFixture(t)
	path := f.create()
	if filepath.Dir(path) != f.outDir || filepath.Base(path) != "vereinos-core-20261026T031500Z.tar.age" {
		t.Fatalf("path %s", path)
	}
	code, stdout, stderr := f.run("", "verify", path)
	if code != 0 || !strings.Contains(stdout, "checksum ok") || !strings.Contains(stdout, "content not checked") {
		t.Fatalf("verify without identity: %d %q %s", code, stdout, stderr)
	}
	code, stdout, stderr = f.run("", "verify", path, "--identity", f.identity)
	if code != 0 || !strings.Contains(stdout, "backup intact") || !strings.Contains(stdout, fmt.Sprintf("schema version %d", store.Latest())) {
		t.Fatalf("verify: %d %q %s", code, stdout, stderr)
	}
	identity, err := os.ReadFile(f.identity)
	if err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr = f.run(string(identity), "verify", "--identity", "-", path); code != 0 {
		t.Fatalf("verify with identity on stdin: %d %q %s", code, stdout, stderr)
	}
	// The identity is in no file the commands wrote.
	for _, p := range []string{path, path + backup.SumSuffix, f.recipients} {
		data, err := os.ReadFile(p)
		if err != nil || bytes.Contains(data, []byte("AGE-SECRET-KEY")) {
			t.Errorf("%s: %v, or it contains the identity", p, err)
		}
	}
	var recs int
	db := openStore(t, f.dataDir)
	if err := db.DB().QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'backup.create' AND actor_type = 'system' AND actor_id = 'cli' AND target_type = 'backup' AND target_id = ?`, filepath.Base(path)).Scan(&recs); err != nil || recs != 1 {
		t.Fatalf("audit entries backup.create: %d %v", recs, err)
	}
}

func openStore(t *testing.T, dataDir string) *store.Store {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(dataDir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func TestBackupVerifyDamaged(t *testing.T) {
	f := newBackupFixture(t)
	path := f.create()
	orig, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	flipped := slices.Clone(orig)
	flipped[len(flipped)/2] ^= 0x10
	other := t.TempDir()
	foreign, err := backup.ReadRecipients(f.recipients)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name     string
		data     []byte
		withSum  bool // keep a matching .sha256, so only the content check can tell
		identity string
		want     int
	}{
		{"changed byte", flipped, false, f.identity, exitBroken},
		{"changed byte, checksum file adjusted", flipped, true, f.identity, exitBroken},
		{"cut off", orig[:len(orig)-100], true, f.identity, exitBroken},
		{"wrong checksums.json", craftCoreBackup(t, foreign), true, f.identity, exitBroken},
		{"foreign identity", orig, true, writeForeignIdentity(t, other), exitConfig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), filepath.Base(path))
			if err := os.WriteFile(p, tc.data, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.withSum {
				sum := sha256.Sum256(tc.data)
				if err := os.WriteFile(p+backup.SumSuffix, []byte(hex.EncodeToString(sum[:])+"  "+filepath.Base(p)+"\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if code, stdout, stderr := f.run("", "verify", p, "--identity", tc.identity); code != tc.want {
				t.Fatalf("exit %d, want %d: %s%s", code, tc.want, stdout, stderr)
			}
		})
	}
	// Without identity a changed file is noticed through its .sha256.
	p := filepath.Join(t.TempDir(), filepath.Base(path))
	if err := os.WriteFile(p, flipped, 0o600); err != nil {
		t.Fatal(err)
	}
	sum, _ := os.ReadFile(path + backup.SumSuffix)
	if err := os.WriteFile(p+backup.SumSuffix, sum, 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.run("", "verify", p); code != exitBroken {
		t.Fatalf("verify without identity: exit %d %s", code, stderr)
	}
}

func writeForeignIdentity(t *testing.T, dir string) string {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, "foreign.txt")
	if err := os.WriteFile(p, []byte(id.String()+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// craftCoreBackup encrypts a core backup whose checksums.json names a
// wrong hash for core.db.
func craftCoreBackup(t *testing.T, rs []age.Recipient) []byte {
	t.Helper()
	var buf bytes.Buffer
	aw, err := age.Encrypt(&buf, rs...)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(aw)
	man, _ := json.Marshal(backup.Manifest{Format: backup.Format, Kind: backup.KindCore, CreatedAt: time.Now().UTC().Truncate(time.Second), SchemaVersion: 1})
	db := []byte("not the database")
	sums, _ := json.Marshal(map[string]map[string]string{"sha256": {backup.ManifestName: hexSum(man), "core.db": hexSum([]byte("other"))}})
	for _, e := range []struct {
		name string
		data []byte
	}{{backup.ManifestName, man}, {"core.db", db}, {backup.ChecksumsName, sums}} {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: e.name, Size: int64(len(e.data)), Mode: 0o600}); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func hexSum(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

func TestBackupCreateRefuses(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("owners and mode bits differ on Windows")
	}
	f := newBackupFixture(t)
	open := filepath.Join(t.TempDir(), "open")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.outDir, link); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty.txt")
	if err := os.WriteFile(empty, []byte("# nothing yet\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name string
		euid int
		args []string
		want int
		// code is that of the run marker; "" for none.
		code string
	}{
		{"wrong user", os.Geteuid() + 1, nil, exitConfig, ""},
		{"backup directory 0755", os.Geteuid(), []string{"--out-dir", open}, exitConfig, ""},
		{"backup directory is a symlink", os.Geteuid(), []string{"--out-dir", link}, exitConfig, ""},
		{"missing backup directory", os.Geteuid(), []string{"--out-dir", filepath.Join(f.outDir, "missing")}, exitConfig, ""},
		{"missing recipients file", os.Geteuid(), []string{"--recipients", filepath.Join(t.TempDir(), "none.txt")}, exitConfig, backup.CodeNoRecipients},
		{"empty recipients file", os.Geteuid(), []string{"--recipients", empty}, exitConfig, backup.CodeNoRecipients},
		{"keep-days 0", os.Geteuid(), []string{"--keep-days", "0"}, exitConfig, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{"create", "--recipients", f.recipients}, tc.args...)
			code, stdout, stderr := f.runAs(tc.euid, "", args...)
			if code != tc.want || stdout != "" {
				t.Fatalf("exit %d, want %d; stdout %q\n%s", code, tc.want, stdout, stderr)
			}
			if tc.name == "missing recipients file" && !strings.Contains(stderr, "keygen") {
				t.Errorf("no hint on keygen: %s", stderr)
			}
			f.assertNoLeftovers()
			entries, _ := os.ReadDir(f.outDir)
			entries = slices.DeleteFunc(entries, func(e os.DirEntry) bool { return e.Name() == backup.StatusDir })
			if len(entries) != 0 {
				t.Fatalf("backup directory not empty: %v", entries)
			}
			// Once the backup directory is fine, every run leaves its marker.
			run := readRuns(t, f.outDir)[backup.KindCore]
			if want := tc.code; want != "" && (run.Result != backup.RunFailed || run.Code != want) {
				t.Errorf("run marker %+v, want failed %s", run, want)
			}
			_ = os.RemoveAll(filepath.Join(f.outDir, backup.StatusDir))
		})
	}

	// A failure after the snapshot (the directory cannot be written) leaves
	// neither the snapshot nor a .part file; an old leftover goes as well.
	if os.Geteuid() == 0 {
		t.Skip("root writes into read-only directories")
	}
	if err := os.Mkdir(filepath.Join(f.dataDir, ".backup-20260101T000000Z-123"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(f.outDir, 0o500); err != nil {
		t.Fatal(err)
	}
	code, _, stderr := f.run("", "create", "--recipients", f.recipients)
	_ = os.Chmod(f.outDir, 0o700)
	if code != exitRuntime {
		t.Fatalf("read-only directory: exit %d %s", code, stderr)
	}
	f.assertNoLeftovers()
}

func TestBackupCreateRotates(t *testing.T) {
	f := newBackupFixture(t)
	var paths []string
	for _, days := range []int{40, 30, 20, 10} {
		f.now = time.Date(2026, 10, 26, 3, 15, 0, 0, time.UTC).AddDate(0, 0, -days)
		paths = append(paths, f.create())
	}
	foreign := filepath.Join(f.outDir, "notes.txt")
	if err := os.WriteFile(foreign, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	f.now = time.Date(2026, 10, 26, 3, 15, 0, 0, time.UTC)
	f.create("--keep-days", "14")
	// 40 and 30 days are older than 14 days; 20 stays as one of the 3 newest.
	for i, p := range paths {
		_, err := os.Stat(p)
		_, serr := os.Stat(p + backup.SumSuffix)
		if gone := i < 2; gone != (err != nil) || gone != (serr != nil) {
			t.Errorf("%s: gone=%v, stat %v %v", filepath.Base(p), gone, err, serr)
		}
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal("a foreign file was deleted")
	}
}

// totpCode computes the code of an authenticator app for step.
func totpCode(t *testing.T, secret string, step int64) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], uint64(step))
	mac := hmac.New(sha1.New, key)
	mac.Write(msg[:])
	sum := mac.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	v := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", v%1_000_000)
}

// coreOn builds the services and the handler of vos-core on the data
// directory dir.
func coreOn(t *testing.T, dir string, logs io.Writer) (*core, http.Handler, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Defaults()
	cfg.DataDir = dir
	c, err := newCore(st, cfg, testKey, slog.New(slog.NewTextHandler(logs, nil)))
	if err != nil {
		t.Fatal(err)
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, h, st
}

// The whole way: member, account with authenticator app and an inbox PDF,
// backup, changes, restore --replace; afterwards the old data is back and
// all checks pass.
func TestBackupRestoreFlow(t *testing.T) {
	ctx := context.Background()
	f := newBackupFixture(t)
	var logs bytes.Buffer
	c, h, st := coreOn(t, f.dataDir, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatalf("no setup code:\n%s", logs.String())
	}
	b := newBrowser(t, h)
	b.setup(m[1])
	begin := b.want(b.do("POST", auth.Prefix+"/totp/begin", map[string]any{}), http.StatusOK)
	secret := begin.str("secret")
	step := time.Now().Unix() / 30
	b.want(b.do("POST", auth.Prefix+"/totp/finish", map[string]string{"ceremony": begin.str("ceremony"), "code": totpCode(t, secret, step)}), http.StatusOK)
	erika := b.want(b.do("POST", members.Prefix, map[string]string{"given_name": "Erika", "family_name": "Mustermann", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	deliver := func(key, content string) {
		t.Helper()
		if _, err := c.inbox.Deliver(ctx, inbox.Input{Source: "core.test", Kind: "notice", Title: map[string]string{"de": "Hinweis"}, Filename: "h.pdf",
			Key: key, Members: []string{erika}}, strings.NewReader("%PDF-1.7\n"+content+"\n%%EOF\n")); err != nil {
			t.Fatal(err)
		}
	}
	deliver("k1", "first")

	path := f.create()
	created := f.now

	// Changes after the backup: a second member and a second document.
	b.want(b.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "Muster", "joined_on": "2021-01-01"}), http.StatusCreated)
	deliver("k2", "second")
	c.ingress.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	f.now = created.Add(2 * time.Hour)
	code, stdout, stderr := f.run("", "restore", path, "--identity", f.identity, "--replace")
	if code != 0 {
		t.Fatalf("restore: exit %d\n%s%s", code, stdout, stderr)
	}
	for _, want := range []string{"systemctl start", created.Format(time.RFC3339), "before-restore-20261026T051500Z", "rm -r"} {
		if !strings.Contains(stdout+stderr, want) {
			t.Errorf("restore output lacks %q:\n%s%s", want, stdout, stderr)
		}
	}
	f.assertNoLeftovers()
	before := filepath.Join(f.dataDir, "before-restore-20261026T051500Z")
	if fi, err := os.Stat(before); err != nil || (runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700) {
		t.Fatalf("before-restore: %v %v", fi, err)
	}
	if pdfs, _ := filepath.Glob(filepath.Join(before, "inbox", "*.pdf")); len(pdfs) != 2 {
		t.Fatalf("previous inbox: %v", pdfs)
	}
	for _, n := range []string{"core.db", auth.KeyFile} {
		if _, err := os.Stat(filepath.Join(before, n)); err != nil {
			t.Errorf("previous %s: %v", n, err)
		}
	}

	env := &recoverFixture{t: t, environ: f.environ, now: f.now}
	if code, out, errOut := env.runAudit("verify"); code != 0 {
		t.Fatalf("audit verify: %d %s%s", code, out, errOut)
	}
	if code, out, errOut := runInboxVerify(f); code != 0 || !strings.Contains(out, "1 document") {
		t.Fatalf("inbox verify: %d %s%s", code, out, errOut)
	}

	c2, h2, st2 := coreOn(t, f.dataDir, io.Discard)
	defer func() { c2.ingress.Close(); _ = st2.Close() }()
	var names []string
	rows, err := st2.DB().Query(`SELECT id FROM members`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var id string
		_ = rows.Scan(&id)
		names = append(names, id)
	}
	_ = rows.Close()
	if !slices.Equal(names, []string{erika}) {
		t.Fatalf("members after restore: %v, want only %s", names, erika)
	}
	b.h = h2
	b.want(b.do("POST", auth.Prefix+"/reauth/totp", map[string]string{"code": totpCode(t, secret, step+1)}), http.StatusOK)
	var details string
	if err := st2.DB().QueryRow(`SELECT details FROM audit_log WHERE action = 'backup.restore' AND target_id = ?`, filepath.Base(path)).Scan(&details); err != nil || !strings.Contains(details, created.Format(time.RFC3339)) {
		t.Fatalf("backup.restore entry: %q %v", details, err)
	}
	if pdfs, _ := filepath.Glob(filepath.Join(f.dataDir, "inbox", "*.pdf")); len(pdfs) != 1 {
		t.Fatalf("restored inbox: %v", pdfs)
	}
}

func runInboxVerify(f *backupFixture) (int, string, string) {
	var out, errOut bytes.Buffer
	code := runInbox(context.Background(), []string{"verify"}, recoverEnv{
		environ: f.environ, stdout: &out, stderr: &errOut, euid: os.Geteuid, now: time.Now,
	})
	return code, out.String(), errOut.String()
}

// snapshotDir returns mode and content of everything below dir.
func snapshotDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		v := info.Mode().String()
		if d.Type().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			v += " " + hexSum(data)
		}
		out[p] = v
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestBackupRestoreRefuses(t *testing.T) {
	f := newBackupFixture(t)
	path := f.create()
	rs, err := backup.ReadRecipients(f.recipients)
	if err != nil {
		t.Fatal(err)
	}
	newer := newerSchemaBackup(t, f, rs)
	// core.lock exists on every system where vos-core ran once.
	unlock, err := backup.TryLock(filepath.Join(f.dataDir, coreLockFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name string
		args []string
		lock bool
		want int
	}{
		{"vos-core runs", []string{path, "--replace"}, true, exitRuntime},
		{"newer schema", []string{newer, "--replace"}, false, exitConfig},
		{"existing data without --replace", []string{path}, false, exitConfig},
		{"no identity", []string{path, "--replace", "--identity", ""}, false, exitConfig},
		{"wrong user", []string{path, "--replace", "--euid"}, false, exitConfig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.lock && !backup.LockSupported {
				t.Skip("no flock")
			}
			if tc.lock {
				unlock, err := backup.TryLock(filepath.Join(f.dataDir, coreLockFile))
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = unlock() }()
			}
			before := snapshotDir(t, f.dataDir)
			euid := os.Geteuid()
			args := []string{"restore", "--identity", f.identity}
			for _, a := range tc.args {
				if a == "--euid" {
					euid++
					continue
				}
				args = append(args, a)
			}
			code, stdout, stderr := f.runAs(euid, "", args...)
			if code != tc.want {
				t.Fatalf("exit %d, want %d\n%s%s", code, tc.want, stdout, stderr)
			}
			if tc.name == "vos-core runs" && !strings.Contains(stderr, "stop vos-core first") {
				t.Errorf("stderr: %s", stderr)
			}
			if tc.name == "newer schema" && !strings.Contains(stderr, "update vos-core first") {
				t.Errorf("stderr: %s", stderr)
			}
			if after := snapshotDir(t, f.dataDir); !mapsEqual(before, after) {
				t.Fatalf("data_dir changed:\nbefore %v\nafter  %v", before, after)
			}
		})
	}
	// A module backup is no core backup.
	mod := filepath.Join(t.TempDir(), "mod")
	if err := os.Mkdir(mod, 0o700); err != nil {
		t.Fatal(err)
	}
	dump := filepath.Join(t.TempDir(), "dump")
	if err := os.WriteFile(dump, []byte("PGDMP"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := backup.Create(mod, rs, backup.Manifest{Kind: backup.ModuleKind("imkerei"), ID: "imkerei", Version: "2026.10.0", CreatedAt: f.now}, []backup.Entry{{Name: "database.pgdump", Path: dump}})
	if err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.run("", "restore", res.Path, "--identity", f.identity, "--replace"); code != exitConfig || !strings.Contains(stderr, "vos-supervisor") {
		t.Fatalf("module backup: exit %d %s", code, stderr)
	}
	if code, stdout, _ := f.run("", "verify", res.Path, "--identity", f.identity); code != 0 || !strings.Contains(stdout, "module imkerei 2026.10.0") {
		t.Fatalf("verify module backup: exit %d %s", code, stdout)
	}
}

func mapsEqual(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if b[k] != v {
			return false
		}
	}
	return true
}

// newerSchemaBackup writes a core backup whose database has a schema
// version this binary does not know.
func newerSchemaBackup(t *testing.T, f *backupFixture, rs []age.Recipient) string {
	t.Helper()
	src := t.TempDir()
	st, err := store.Open(context.Background(), filepath.Join(src, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`INSERT INTO schema_migrations (version, name, checksum, applied_at) VALUES (?, 'future', 'x', '2030-01-01T00:00:00Z')`, store.Latest()+1); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	res, err := backup.Create(dir, rs, backup.Manifest{Kind: backup.KindCore, CreatedAt: f.now, SchemaVersion: store.Latest() + 1},
		[]backup.Entry{{Name: "core.db", Path: filepath.Join(src, "core.db")}, {Name: auth.KeyFile, Path: filepath.Join(f.dataDir, auth.KeyFile)}})
	if err != nil {
		t.Fatal(err)
	}
	return res.Path
}

// Restore into an empty data directory needs no --replace; a second
// vos-core cannot start while one holds core.lock.
func TestBackupRestoreEmptyAndLock(t *testing.T) {
	f := newBackupFixture(t)
	path := f.create()
	empty := privateTempDir(t)
	f.environ[1] = "VOS_DATA_DIR=" + empty
	code, stdout, stderr := f.run("", "restore", path, "--identity", f.identity)
	if code != 0 || strings.Contains(stderr, "before-restore") || strings.Contains(stdout, "Queued") {
		t.Fatalf("restore into empty: %d %s%s", code, stdout, stderr)
	}
	if key, err := os.ReadFile(filepath.Join(empty, auth.KeyFile)); err != nil || !bytes.Equal(key, testKey) {
		t.Fatalf("core.key: %v", err)
	}
	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(filepath.Join(empty, auth.KeyFile)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("core.key mode: %v %v", fi, err)
		}
	}

	if !backup.LockSupported {
		return
	}
	var w bytes.Buffer
	unlock, code := lockDataDir(empty, &w)
	if code != 0 {
		t.Fatalf("lock: %d %s", code, w.String())
	}
	defer func() { _ = unlock() }()
	if _, code := lockDataDir(empty, &w); code != exitRuntime || !strings.Contains(w.String(), "backup restore") {
		t.Fatalf("second lock: %d %s", code, w.String())
	}
}

func TestBackupKeygenRefusesExisting(t *testing.T) {
	f := newBackupFixture(t)
	before, _ := os.ReadFile(f.recipients)
	code, stdout, stderr := f.run("", "keygen", "--recipients", f.recipients)
	if code != exitConfig || stdout != "" {
		t.Fatalf("second keygen: %d %q %s", code, stdout, stderr)
	}
	if after, _ := os.ReadFile(f.recipients); !bytes.Equal(before, after) {
		t.Fatal("recipients file changed")
	}
	if code, _, _ := f.run("", "nonsense"); code != exitConfig {
		t.Fatalf("unknown subcommand: %d", code)
	}
}

// A backup whose database fails PRAGMA integrity_check is damaged (exit 3)
// for verify and restore; restore then changes nothing.
func TestBackupDamagedDatabase(t *testing.T) {
	f := newBackupFixture(t)
	src := t.TempDir()
	db := filepath.Join(src, "core.db")
	st, err := store.Open(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`CREATE TABLE filler (v TEXT) STRICT;
		WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 2000)
		INSERT INTO filler SELECT printf('%0100d', i) FROM n;
		PRAGMA wal_checkpoint(TRUNCATE)`); err != nil {
		t.Fatal(err)
	}
	_ = st.Close()
	data, err := os.ReadFile(db)
	if err != nil {
		t.Fatal(err)
	}
	for i := len(data) - 3*4096 + 100; i < len(data)-4096; i++ {
		data[i] = 0xa5
	}
	if err := os.WriteFile(db, data, 0o600); err != nil {
		t.Fatal(err)
	}
	rs, err := backup.ReadRecipients(f.recipients)
	if err != nil {
		t.Fatal(err)
	}
	res, err := backup.Create(t.TempDir(), rs, backup.Manifest{Kind: backup.KindCore, CreatedAt: f.now, SchemaVersion: store.Latest()},
		[]backup.Entry{{Name: "core.db", Path: db}, {Name: auth.KeyFile, Path: filepath.Join(f.dataDir, auth.KeyFile)}})
	if err != nil {
		t.Fatal(err)
	}
	if code, stdout, stderr := f.run("", "verify", res.Path, "--identity", f.identity); code != exitBroken || !strings.Contains(stdout, "backup damaged") {
		t.Fatalf("verify: %d %s%s", code, stdout, stderr)
	}
	before := snapshotDir(t, f.dataDir)
	if code, _, stderr := f.run("", "restore", res.Path, "--identity", f.identity, "--replace"); code != exitBroken {
		t.Fatalf("restore: %d %s", code, stderr)
	}
	f.assertNoLeftovers()
	after := snapshotDir(t, f.dataDir)
	delete(after, filepath.Join(f.dataDir, coreLockFile))
	delete(after, filepath.Join(f.dataDir, backupLockFile))
	if !mapsEqual(before, after) {
		t.Fatalf("data_dir changed:\nbefore %v\nafter  %v", before, after)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("no space left on device") }

// If the identity cannot be printed it is lost; the recipients file must
// not stay, or every later backup would be unreadable.
func TestBackupKeygenStdoutFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup-recipients.txt")
	var errOut bytes.Buffer
	code := runBackup(context.Background(), []string{"keygen", "--recipients", path}, recoverEnv{
		stdout: failingWriter{}, stderr: &errOut, euid: os.Geteuid, now: time.Now,
	})
	if code != exitRuntime || !strings.Contains(errOut.String(), "was removed again") || strings.Contains(errOut.String(), "AGE-SECRET-KEY") {
		t.Fatalf("keygen: %d %s", code, errOut.String())
	}
	if _, err := os.Stat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("recipients file still there: %v", err)
	}
}

// restore and create exclude each other through backup.lock.
func TestBackupLockExcludes(t *testing.T) {
	if !backup.LockSupported {
		t.Skip("no flock on this system")
	}
	f := newBackupFixture(t)
	path := f.create()
	touchLock(t, filepath.Join(f.dataDir, coreLockFile))
	before := snapshotDir(t, f.dataDir)
	unlock, err := backup.TryLock(filepath.Join(f.dataDir, backupLockFile))
	if err != nil {
		t.Fatal(err)
	}
	code, _, stderr := f.run("", "restore", path, "--identity", f.identity, "--replace")
	if code != exitRuntime || !strings.Contains(stderr, "backup create is running") {
		t.Fatalf("restore during create: %d %s", code, stderr)
	}
	code, _, stderr = f.run("", "create", "--recipients", f.recipients)
	if code != exitRuntime || !strings.Contains(stderr, "another vos-core backup create") {
		t.Fatalf("second create: %d %s", code, stderr)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	if after := snapshotDir(t, f.dataDir); !mapsEqual(before, after) {
		t.Fatalf("data_dir changed:\n%v\n%v", before, after)
	}
	f.assertNoLeftovers()
}

// A cancelled run (Ctrl+C, SIGTERM) removes its plain text and changes nothing.
func TestBackupCancelled(t *testing.T) {
	f := newBackupFixture(t)
	path := f.create()
	tmp := privateTempDir(t)
	t.Setenv("TMPDIR", tmp)
	touchLock(t, filepath.Join(f.dataDir, coreLockFile))
	before := snapshotDir(t, f.dataDir)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	for _, args := range [][]string{
		{"verify", path, "--identity", f.identity},
		{"restore", path, "--identity", f.identity, "--replace"},
	} {
		var out, errOut bytes.Buffer
		code := runBackup(ctx, args, recoverEnv{environ: f.environ, stdout: &out, stderr: &errOut, euid: os.Geteuid, now: time.Now})
		if code != exitRuntime || !strings.Contains(errOut.String(), "canceled") {
			t.Fatalf("%s: %d %s%s", args[0], code, out.String(), errOut.String())
		}
		if left, _ := os.ReadDir(tmp); len(left) > 0 {
			t.Fatalf("%s left %v in the temp directory", args[0], left)
		}
		f.assertNoLeftovers()
	}
	if after := snapshotDir(t, f.dataDir); !mapsEqual(before, after) {
		t.Fatalf("data_dir changed:\n%v\n%v", before, after)
	}
}

// touchLock creates the lock file at path, as a first run would.
func touchLock(t *testing.T, path string) {
	t.Helper()
	unlock, err := backup.TryLock(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
}

// The ZIPs of access reports in <data_dir>/exports never go into a backup.
func TestBackupLeavesOutAccessReports(t *testing.T) {
	f := newBackupFixture(t)
	dir := exportsDir(f.dataDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "0123.zip"), []byte("PK report"), 0o600); err != nil {
		t.Fatal(err)
	}
	path := f.create()
	code, stdout, stderr := f.run("", "verify", path, "--identity", f.identity)
	if code != 0 || !strings.Contains(stdout, "2 files") {
		t.Fatalf("verify: %d %q %s", code, stdout, stderr)
	}
}

// Deletions made after the backup are queued by the restore and carried
// out again when the core starts, with reason restore; the table is
// empty afterwards. Without an old core.db nothing is queued
// (TestBackupRestoreEmptyAndLock).
func TestBackupRestoreReplaysErasures(t *testing.T) {
	ctx := context.Background()
	f := newBackupFixture(t)
	var logs bytes.Buffer
	c, h, st := coreOn(t, f.dataDir, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatalf("no setup code:\n%s", logs.String())
	}
	b := newBrowser(t, h)
	b.setup(m[1])
	max := b.want(b.do("POST", members.Prefix, map[string]string{"given_name": "Max", "family_name": "Muster", "joined_on": "2021-01-01"}), http.StatusCreated).str("id")
	_, kaiID, kaiMember := invited(t, h, b, "Kai")
	path := f.create()

	b.want(b.do("POST", members.Prefix+"/"+max+"/erase", nil), http.StatusOK)
	b.want(b.do("DELETE", auth.AccountsPrefix+"/"+kaiID, nil), http.StatusNoContent)
	c.ingress.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	f.now = f.now.Add(2 * time.Hour)
	code, stdout, stderr := f.run("", "restore", path, "--identity", f.identity, "--replace")
	if code != 0 || !strings.Contains(stdout, "Queued 2 erasure(s)") {
		t.Fatalf("restore: exit %d\n%s%s", code, stdout, stderr)
	}
	st2 := openStore(t, f.dataDir)
	replays := func(db *store.Store) []string {
		t.Helper()
		var out []string
		rows, err := db.DB().Query(`SELECT target_type || '/' || target_id FROM erasure_replays ORDER BY target_type`)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			out = append(out, s)
		}
		return out
	}
	if got, want := replays(st2), []string{"account/" + kaiID, "member/" + max}; !slices.Equal(got, want) {
		t.Fatalf("replays = %q, want %q", got, want)
	}
	var details string
	if err := st2.DB().QueryRow(`SELECT details FROM audit_log WHERE action = 'erasure.replay_queued' AND target_type = 'backup' AND target_id = ?`, filepath.Base(path)).Scan(&details); err != nil || details != `{"count":"2"}` {
		t.Fatalf("erasure.replay_queued: %q %v", details, err)
	}
	_ = st2.Close()

	// The start of the core.
	c2, _, st3 := coreOn(t, f.dataDir, io.Discard)
	defer func() { c2.ingress.Close(); _ = st3.Close() }()
	if err := replayErasures(ctx, c2.members, c2.auth, c2.erasure); err != nil {
		t.Fatal(err)
	}
	if got := replays(st3); len(got) != 0 {
		t.Fatalf("replays after the start: %q", got)
	}
	if _, err := c2.members.Get(ctx, max); !errors.Is(err, members.ErrNotFound) {
		t.Fatalf("member after the start: %v", err)
	}
	if _, err := c2.auth.Account(ctx, kaiID); !errors.Is(err, auth.ErrNotFound) {
		t.Fatalf("account after the start: %v", err)
	}
	if _, err := c2.members.Get(ctx, kaiMember); err != nil {
		t.Fatalf("Kai's member: %v", err)
	}
	for _, q := range []struct{ action, target string }{{"member.erase", max}, {"account.delete", kaiID}} {
		recs, err := c2.audit.List(ctx, audit.Filter{Action: q.action, TargetID: q.target})
		if err != nil || len(recs) != 1 || recs[0].Details["reason"] != "restore" {
			t.Fatalf("%s = %+v, %v", q.action, recs, err)
		}
	}
}

// The backup's time and audit entries carry whole seconds, and the
// snapshot is taken after the time: a deletion in that same second may be
// missing from the backup, so it is queued too. Queuing one the backup
// holds already is harmless (the erasure is idempotent).
func TestQueueReplaysSameSecond(t *testing.T) {
	ctx := context.Background()
	const memberID = "aaaaaaaa-0000-4000-8000-0000000000e1"
	old := filepath.Join(t.TempDir(), "core.db")
	prev, err := store.Open(ctx, old)
	if err != nil {
		t.Fatal(err)
	}
	prevLog, err := audit.New(prev, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := prevLog.Append(ctx, audit.Entry{
		Actor:  audit.Actor{Type: audit.ActorSystem, ID: "members"},
		Action: "member.erase",
		Target: audit.Target{Type: "member", ID: memberID},
	}); err != nil {
		t.Fatal(err)
	}
	var at string
	if err := prev.DB().QueryRow(`SELECT at FROM audit_log WHERE action = 'member.erase'`).Scan(&at); err != nil {
		t.Fatal(err)
	}
	if err := prev.Close(); err != nil {
		t.Fatal(err)
	}
	erased, err := time.Parse(time.RFC3339, at)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name    string
		created time.Time
		want    int
	}{
		{"same second", erased, 1},
		{"a second later", erased.Add(time.Second), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			st := storetest.New(t)
			log, err := audit.New(st, audit.Options{Key: testKey})
			if err != nil {
				t.Fatal(err)
			}
			n, err := queueReplays(ctx, st, log, cliActor, old, audit.Target{Type: "backup", ID: "core-test.tar.age"}, tc.created)
			if err != nil || n != tc.want {
				t.Fatalf("queueReplays = %d, %v, want %d", n, err, tc.want)
			}
			var got int
			if err := st.DB().QueryRow(`SELECT count(*) FROM erasure_replays WHERE target_type = 'member' AND target_id = ?`, memberID).Scan(&got); err != nil || got != tc.want {
				t.Fatalf("erasure_replays = %d, %v, want %d", got, err, tc.want)
			}
		})
	}
}

func readRuns(t *testing.T, dir string) map[string]backup.Run {
	t.Helper()
	runs, err := backup.ReadRuns(dir)
	if err != nil {
		t.Fatal(err)
	}
	return runs
}

// Every run of create leaves the marker of its result in the backup
// directory: ok after a backup, failed with a code after none.
func TestBackupCreateRunMarker(t *testing.T) {
	f := newBackupFixture(t)
	f.create()
	if got, want := readRuns(t, f.outDir)[backup.KindCore], backup.OKRun(f.now); got != want {
		t.Fatalf("after a backup: %+v, want %+v", got, want)
	}
	info, err := os.Stat(filepath.Join(f.outDir, backup.StatusDir, backup.KindCore+".json"))
	if err != nil || (runtime.GOOS != "windows" && info.Mode().Perm() != 0o600) {
		t.Fatalf("marker: %v %v", info, err)
	}
	if !backup.LockSupported {
		return
	}
	unlock, err := backup.TryLock(filepath.Join(f.dataDir, backupLockFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = unlock() }()
	f.now = f.now.Add(time.Hour)
	if code, _, stderr := f.run("", "create", "--recipients", f.recipients); code != exitRuntime {
		t.Fatalf("locked: exit %d %s", code, stderr)
	}
	if got, want := readRuns(t, f.outDir)[backup.KindCore], backup.FailedRun(f.now, backup.CodeLocked); got != want {
		t.Fatalf("after a locked run: %+v, want %+v", got, want)
	}
}

// install-recipient creates the recipients file from a request of the
// owner given and removes the request; anything else is exit 2.
func TestBackupInstallRecipient(t *testing.T) {
	k, err := backup.GenerateKeyPair(time.Now())
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name    string
		content string
		owner   int
		want    int
	}{
		{"valid", k.Recipient + "\n", os.Geteuid(), 0},
		{"two keys", k.Recipient + "\n" + k.Recipient + "\n", os.Geteuid(), exitConfig},
		{"other owner", k.Recipient + "\n", os.Geteuid() + 1, exitConfig},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.owner != os.Geteuid() && runtime.GOOS == "windows" {
				t.Skip("no owners on Windows")
			}
			dir := privateTempDir(t)
			request := filepath.Join(dir, "request.txt")
			if err := os.WriteFile(request, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			recipients := filepath.Join(t.TempDir(), "backup-recipients.txt")
			var out, errOut bytes.Buffer
			code := runBackup(context.Background(), []string{"install-recipient", "--request", request, "--recipients", recipients, "--owner", fmt.Sprint(tc.owner)},
				recoverEnv{stdout: &out, stderr: &errOut, euid: os.Geteuid, now: time.Now})
			if code != tc.want || out.Len() != 0 {
				t.Fatalf("exit %d, want %d; %q %s", code, tc.want, out.String(), errOut.String())
			}
			if strings.Contains(errOut.String(), k.Recipient) {
				t.Errorf("the key is in the output: %s", errOut.String())
			}
			if tc.want == 0 {
				if state := backup.RecipientsState(recipients); state != backup.RecipientsOK {
					t.Errorf("recipients file %s", state)
				}
			} else if _, err := os.Stat(recipients); !errors.Is(err, fs.ErrNotExist) {
				t.Errorf("recipients file written: %v", err)
			}
			if tc.owner == os.Geteuid() {
				if _, err := os.Stat(request); !errors.Is(err, fs.ErrNotExist) {
					t.Errorf("request still there: %v", err)
				}
			}
		})
	}
	var errOut bytes.Buffer
	if code := runBackup(context.Background(), []string{"install-recipient"}, recoverEnv{stdout: io.Discard, stderr: &errOut, euid: os.Geteuid, now: time.Now}); code != exitConfig {
		t.Errorf("without --request: exit %d", code)
	}
}
