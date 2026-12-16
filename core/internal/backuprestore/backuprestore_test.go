package backuprestore

import (
	"archive/tar"
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const (
	adminID = "11111111-1111-4111-8111-111111111111"
	otherID = "22222222-2222-4222-8222-222222222222"
)

// fakeAudit records entries; for each it notes whether request.json
// existed when it was appended.
type fakeAudit struct {
	mu        sync.Mutex
	request   string
	entries   []audit.Entry
	withFile  []bool
	appendErr error
	lists     int
}

func (f *fakeAudit) Append(_ context.Context, e audit.Entry) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.appendErr != nil {
		return 0, f.appendErr
	}
	_, err := os.Lstat(f.request)
	f.entries = append(f.entries, e)
	f.withFile = append(f.withFile, err == nil)
	return int64(len(f.entries)), nil
}

func (f *fakeAudit) List(_ context.Context, flt audit.Filter) ([]audit.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lists++
	var out []audit.Record
	for i, e := range f.entries {
		if (flt.Action == "" || e.Action == flt.Action) && (flt.TargetType == "" || e.Target.Type == flt.TargetType) && (flt.TargetID == "" || e.Target.ID == flt.TargetID) {
			out = append(out, audit.Record{Seq: int64(i + 1), Entry: e})
		}
	}
	return out, nil
}

func (f *fakeAudit) actions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, e := range f.entries {
		out = append(out, e.Action)
	}
	return out
}

// clock is a settable time for the idle limit.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// syncBuffer is a log sink safe for the background work.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) String() string { s.mu.Lock(); defer s.mu.Unlock(); return s.b.String() }

type env struct {
	t                                        *testing.T
	m                                        *Manager
	st                                       *store.Store
	dataDir, backupDir, stateDir, recipients string
	key                                      []byte
	id                                       *age.X25519Identity
	audit                                    *fakeAudit
	logs                                     *syncBuffer
	clock                                    *clock
	busy                                     bool
	free                                     uint64
	busyMu                                   sync.Mutex
}

func newEnv(t *testing.T, change ...func(*Options)) *env {
	t.Helper()
	e := &env{t: t, dataDir: t.TempDir(), backupDir: t.TempDir(), stateDir: t.TempDir(), key: randomKey(t),
		logs: &syncBuffer{}, clock: &clock{t: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}, free: 1 << 40}
	e.recipients = filepath.Join(t.TempDir(), "backup-recipients.txt")
	var err error
	if e.id, err = age.GenerateX25519Identity(); err != nil {
		t.Fatal(err)
	}
	if e.st, err = store.Open(context.Background(), filepath.Join(e.dataDir, "core.db")); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = e.st.Close() })
	e.audit = &fakeAudit{request: filepath.Join(e.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)}
	opts := Options{Store: e.st, Audit: e.audit, DataDir: e.dataDir, BackupDir: e.backupDir, StateDir: e.stateDir,
		Recipients: e.recipients, Updater: filepath.Join(t.TempDir(), "vos-upgrade"), PackageDataDir: e.dataDir, CoreKey: e.key,
		UploadMax: 64 << 20, TakeTimeout: 300 * time.Millisecond, Poll: 10 * time.Millisecond, Now: e.clock.now,
		Busy:      func(context.Context) bool { e.busyMu.Lock(); defer e.busyMu.Unlock(); return e.busy },
		FreeSpace: func(string) (uint64, error) { return e.free, nil },
		Logger:    slog.New(slog.NewTextHandler(e.logs, &slog.HandlerOptions{Level: slog.LevelDebug}))}
	for _, c := range change {
		c(&opts)
	}
	if e.m, err = New(opts); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(e.m.Close)
	return e
}

func (e *env) setBusy(b bool) { e.busyMu.Lock(); e.busy = b; e.busyMu.Unlock() }

func randomKey(t *testing.T) []byte {
	t.Helper()
	k := make([]byte, auth.KeySize)
	if _, err := rand.Read(k); err != nil {
		t.Fatal(err)
	}
	return k
}

func (e *env) identity() Identity { return Identity{text: e.id.String() + "\n"} }

// source is the data of a core a backup is made of.
type source struct {
	key       []byte
	club      string
	admin     bool // adminID holds the role admin
	factor    bool // adminID has a passkey
	members   int
	schema    int // manifest schema version; 0 means store.Latest()
	kind      string
	createdAt time.Time
}

// makeBackup writes a backup of src into the backup directory and returns
// its name.
func (e *env) makeBackup(src source) string {
	t := e.t
	t.Helper()
	dir := t.TempDir()
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(dir, "core.db"))
	if err != nil {
		t.Fatal(err)
	}
	db := st.DB()
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	if src.club != "" {
		exec(`UPDATE club SET name = ? WHERE id = 1`, src.club)
	}
	for i := range src.members {
		exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'G', 'F', '2020-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
			fmt.Sprintf("33333333-3333-4333-8333-%012d", i))
	}
	exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, adminID)
	exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'B', '2026-01-01T00:00:00Z')`, otherID)
	if src.admin {
		exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-01-01T00:00:00Z')`, adminID)
	}
	if src.factor {
		exec(`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, backup_eligible, created_at) VALUES (randomblob(16), ?, x'01', 0, 0, '2026-01-01T00:00:00Z')`, adminID)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	key := src.key
	if key == nil {
		key = e.key
	}
	if err := os.WriteFile(filepath.Join(dir, auth.KeyFile), key, 0o600); err != nil {
		t.Fatal(err)
	}
	man := backup.Manifest{Kind: backup.KindCore, CreatedAt: src.createdAt, Program: "2026.12.1", SchemaVersion: src.schema}
	if man.SchemaVersion == 0 {
		man.SchemaVersion = store.Latest()
	}
	if man.CreatedAt.IsZero() {
		man.CreatedAt = time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)
	}
	if src.kind != "" {
		man.Kind = src.kind
		man.ID, _ = backup.ModuleID(src.kind)
	}
	res, err := backup.Create(e.backupDir, []age.Recipient{e.id.Recipient()}, man,
		[]backup.Entry{{Name: "core.db", Path: filepath.Join(dir, "core.db")}, {Name: auth.KeyFile, Path: filepath.Join(dir, auth.KeyFile)}})
	if err != nil {
		t.Fatal(err)
	}
	return filepath.Base(res.Path)
}

// goodSource is a backup of this installation someone can sign in to.
var goodSource = source{club: "TSV Beispiel", admin: true, factor: true, members: 3}

// waitSession waits until the check of the session ended.
func (e *env) waitSession() *SessionView {
	e.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		s := e.m.Status(context.Background(), adminID).Session
		if s == nil || (s.State != StatePreparing && s.State != StateUploading) {
			return s
		}
		time.Sleep(10 * time.Millisecond)
	}
	e.t.Fatal("the check did not end")
	return nil
}

// sessionDirs lists the directories below core-restore/.
func (e *env) sessionDirs() []string {
	entries, _ := os.ReadDir(filepath.Join(e.dataDir, restoreproto.RequestDir))
	var out []string
	for _, x := range entries {
		out = append(out, x.Name())
	}
	return out
}

// assertNoSecret checks that the identity is in no log and no file below
// data_dir and the state directory.
func (e *env) assertNoSecret() {
	e.t.Helper()
	secret := strings.TrimSpace(e.id.String())
	if strings.Contains(e.logs.String(), secret) || strings.Contains(e.logs.String(), "AGE-SECRET-KEY") {
		e.t.Fatal("the identity is in the log")
	}
	for _, dir := range []string{e.dataDir, e.stateDir} {
		_ = filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			data, _ := os.ReadFile(p)
			if bytes.Contains(data, []byte(secret)) {
				e.t.Fatalf("the identity is in %s", p)
			}
			return nil
		})
	}
}

func (e *env) prepareLocal(name string) (*SessionView, error) {
	e.t.Helper()
	if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceLocal, Name: name, Identity: e.identity()}); err != nil {
		return nil, err
	}
	return e.waitSession(), nil
}

func (e *env) upload(data []byte) string {
	e.t.Helper()
	id, err := e.m.Upload(context.Background(), bytes.NewReader(data), int64(len(data)))
	if err != nil {
		e.t.Fatalf("upload: %v", err)
	}
	return id
}

func TestUpload(t *testing.T) {
	data := bytes.Repeat([]byte{7}, 1000)
	for _, tc := range []struct {
		name string
		size int64
		body []byte
		free uint64
		want string
	}{
		{"empty", 0, nil, 1 << 40, CodeIncomplete},
		{"too large", 64<<20 + 1, data, 1 << 40, CodeTooLarge},
		{"no space", 1000, data, 2*1000 + spaceReserve - 1, CodeNoSpace},
		{"body shorter", 2000, data, 1 << 40, CodeIncomplete},
		{"ok", 1000, data, 1 << 40, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.free = tc.free
			id, err := e.m.Upload(context.Background(), bytes.NewReader(tc.body), tc.size)
			if got := Code(err); got != tc.want {
				t.Fatalf("code %q, want %q (%v)", got, tc.want, err)
			}
			if tc.want != "" {
				if dirs := e.sessionDirs(); len(dirs) != 0 {
					t.Fatalf("left behind: %v", dirs)
				}
				if s := e.m.Status(context.Background(), adminID).Session; s != nil {
					t.Fatalf("session %+v", s)
				}
				return
			}
			dir := filepath.Join(e.dataDir, restoreproto.RequestDir, id)
			for p, mode := range map[string]os.FileMode{dir: 0o700, filepath.Join(dir, restoreproto.UploadFile): 0o600} {
				fi, err := os.Stat(p)
				if err != nil || fi.Mode().Perm() != mode {
					t.Fatalf("%s: %v %v", p, fi.Mode(), err)
				}
			}
			s := e.m.Status(context.Background(), adminID).Session
			if s == nil || s.State != StateUploaded || s.Source != SourceUpload || s.Progress.Done != 1000 || s.Name != "" {
				t.Fatalf("session %+v", s)
			}
			// One session at a time.
			if _, err := e.m.Upload(context.Background(), bytes.NewReader(data), 1000); !errors.Is(err, ErrBusy) {
				t.Fatalf("second upload: %v", err)
			}
			if _, err := e.prepareLocal(e.makeBackup(goodSource)); !errors.Is(err, ErrBusy) {
				t.Fatalf("local check during a session: %v", err)
			}
			if err := e.m.Cancel(); err != nil || len(e.sessionDirs()) != 0 {
				t.Fatalf("cancel: %v %v", err, e.sessionDirs())
			}
		})
	}
}

func TestLocalNames(t *testing.T) {
	e := newEnv(t)
	good := e.makeBackup(goodSource)
	module := e.makeBackup(source{kind: backup.ModuleKind("kasse"), createdAt: time.Date(2026, 12, 2, 0, 0, 0, 0, time.UTC)})
	link := backup.FileName(backup.KindCore, time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC))
	if err := os.Symlink(filepath.Join(e.backupDir, good), filepath.Join(e.backupDir, link)); err != nil {
		t.Fatal(err)
	}
	outside := t.TempDir()
	foreign := backup.FileName(backup.KindCore, time.Date(2026, 12, 4, 0, 0, 0, 0, time.UTC))
	if err := os.WriteFile(filepath.Join(outside, foreign), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../x", "x", "", module, link, "../" + filepath.Base(outside) + "/" + foreign, foreign, filepath.Join(e.backupDir, good)} {
		if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceLocal, Name: name, Identity: e.identity()}); !errors.Is(err, ErrInvalidName) {
			t.Errorf("%q: %v, want invalid name", name, err)
		}
	}
	got := e.m.Status(context.Background(), adminID).Backups
	if len(got) != 1 || got[0].Name != good || !got[0].Checksum || got[0].Size == 0 || !got[0].CreatedAt.Equal(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("backups %+v", got)
	}
}

// craft encrypts a tar with a valid manifest and checksums.json around
// the given entries.
func craft(t *testing.T, r age.Recipient, entries []*tar.Header, data [][]byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	aw, err := age.Encrypt(&buf, r)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(aw)
	man, _ := json.Marshal(backup.Manifest{Format: backup.Format, Kind: backup.KindCore, CreatedAt: time.Now().UTC().Truncate(time.Second), SchemaVersion: store.Latest()})
	sums := map[string]string{backup.ManifestName: hexSum(man)}
	write := func(h *tar.Header, d []byte) {
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(d); err != nil {
			t.Fatal(err)
		}
	}
	write(&tar.Header{Typeflag: tar.TypeReg, Name: backup.ManifestName, Size: int64(len(man)), Mode: 0o600}, man)
	for i, h := range entries {
		write(h, data[i])
		sums[h.Name] = hexSum(data[i])
	}
	s, _ := json.Marshal(map[string]map[string]string{"sha256": sums})
	write(&tar.Header{Typeflag: tar.TypeReg, Name: backup.ChecksumsName, Size: int64(len(s)), Mode: 0o600}, s)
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

func reg(name string, n int) *tar.Header {
	return &tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(n), Mode: 0o600}
}

func TestPrepareRefuses(t *testing.T) {
	ref := newEnv(t)
	valid, err := os.ReadFile(filepath.Join(ref.backupDir, ref.makeBackup(goodSource)))
	if err != nil {
		t.Fatal(err)
	}
	foreignID, _ := age.GenerateX25519Identity()
	evil := []byte("evil")
	for _, tc := range []struct {
		name   string
		data   func(e *env) []byte
		want   string
		state  string
		upload bool // the upload stays for another identity
	}{
		{"wrong identity", func(e *env) []byte {
			e.id = foreignID
			return valid
		}, CodeNoIdentityMatch, StateUploaded, true},
		{"module backup", func(e *env) []byte {
			return mustRead(t, filepath.Join(e.backupDir, e.makeBackup(source{kind: backup.ModuleKind("kasse")})))
		}, CodeNotCore, StateFailed, false},
		{"schema too new", func(e *env) []byte {
			return mustRead(t, filepath.Join(e.backupDir, e.makeBackup(source{schema: store.Latest() + 1})))
		}, CodeSchemaTooNew, StateFailed, false},
		{"truncated", func(e *env) []byte {
			e.id = ref.id
			return valid[:len(valid)-200]
		}, CodeCorrupt, StateFailed, false},
		{"dot dot", func(e *env) []byte {
			return craft(t, e.id.Recipient(), []*tar.Header{reg("../core.db", 4)}, [][]byte{evil})
		}, CodeCorrupt, StateFailed, false},
		{"absolute", func(e *env) []byte {
			return craft(t, e.id.Recipient(), []*tar.Header{reg("/etc/x", 4)}, [][]byte{evil})
		}, CodeCorrupt, StateFailed, false},
		{"symlink", func(e *env) []byte {
			return craft(t, e.id.Recipient(), []*tar.Header{{Typeflag: tar.TypeSymlink, Name: "core.db", Linkname: "/etc/passwd", Mode: 0o600}}, [][]byte{nil})
		}, CodeCorrupt, StateFailed, false},
		{"unknown entry", func(e *env) []byte {
			return craft(t, e.id.Recipient(), []*tar.Header{reg("evil.txt", 4)}, [][]byte{evil})
		}, CodeCorrupt, StateFailed, false},
		{"no database", func(e *env) []byte {
			return craft(t, e.id.Recipient(), []*tar.Header{reg("core.db", 4)}, [][]byte{evil})
		}, CodeCorrupt, StateFailed, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			before := dirState(t, e.dataDir)
			data := tc.data(e)
			id := e.upload(data)
			if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceUpload, Identity: e.identity()}); err != nil {
				t.Fatalf("prepare: %v", err)
			}
			s := e.waitSession()
			if s == nil || s.Code != tc.want || s.State != tc.state || s.Preview != nil {
				t.Fatalf("session %+v, want %s/%s", s, tc.state, tc.want)
			}
			dir := filepath.Join(e.dataDir, restoreproto.RequestDir, id)
			if _, err := os.Stat(filepath.Join(dir, restoreproto.StagedDir)); !errors.Is(err, fs.ErrNotExist) {
				t.Fatalf("staging stayed: %v", err)
			}
			_, err := os.Stat(filepath.Join(dir, restoreproto.UploadFile))
			if tc.upload != (err == nil) {
				t.Fatalf("upload kept %v: %v", tc.upload, err)
			}
			if !tc.upload && len(e.sessionDirs()) != 0 {
				t.Fatalf("left behind: %v", e.sessionDirs())
			}
			if got := dirState(t, e.dataDir); got != before {
				t.Fatalf("data_dir changed:\n%s\n%s", before, got)
			}
			if err := e.m.Apply(context.Background(), adminID, id, ""); err == nil {
				t.Fatal("apply of a refused backup")
			}
			e.assertNoSecret()
		})
	}
}

func mustRead(t *testing.T, p string) []byte {
	t.Helper()
	data, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// dirState lists the files of dir outside core-restore with their
// contents' hash, the database files aside (the open store writes them).
func dirState(t *testing.T, dir string) string {
	t.Helper()
	var b strings.Builder
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range entries {
		if x.Name() == restoreproto.RequestDir || strings.HasPrefix(x.Name(), "core.db") {
			continue
		}
		fmt.Fprintf(&b, "%s ", x.Name())
		if !x.IsDir() {
			b.WriteString(hexSum(mustRead(t, filepath.Join(dir, x.Name()))))
		}
		b.WriteString("\n")
	}
	return b.String()
}

func TestPrepareLocal(t *testing.T) {
	e := newEnv(t)
	name := e.makeBackup(goodSource)
	// A changed checksum file: the backup is not decrypted at all.
	sum := filepath.Join(e.backupDir, name+backup.SumSuffix)
	orig := mustRead(t, sum)
	if err := os.WriteFile(sum, []byte(strings.Repeat("0", 64)+"  "+name+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	s, err := e.prepareLocal(name)
	if err != nil || s.State != StateFailed || s.Code != CodeCorrupt {
		t.Fatalf("checksum: %+v %v", s, err)
	}
	if err := os.WriteFile(sum, orig, 0o600); err != nil {
		t.Fatal(err)
	}
	// A failed session gives way to a new one.
	s, err = e.prepareLocal(name)
	if err != nil || s.State != StateReady || s.Source != SourceLocal || s.Name != name || s.Progress.Done == 0 {
		t.Fatalf("local: %+v %v", s, err)
	}
	p := s.Preview
	if p == nil || !p.SameInstallation || p.ClubNameRequired || !p.CanSignIn || !p.YouExist || p.Members != 3 || p.Accounts != 2 ||
		p.ClubName != "TSV Beispiel" || p.SchemaVersion != store.Latest() || p.ProgramVersion != "2026.12.1" || p.PreBackup != PreBackupOff ||
		!p.CreatedAt.Equal(time.Date(2026, 12, 1, 3, 0, 0, 0, time.UTC)) {
		t.Fatalf("preview %+v", p)
	}
	if other := e.m.Status(context.Background(), otherID).Session.Preview; other.YouExist {
		t.Fatal("you_exist for an account without the rights")
	}
	staged := filepath.Join(e.dataDir, restoreproto.RequestDir, s.ID, restoreproto.StagedDir)
	for _, f := range []string{"core.db", auth.KeyFile} {
		if fi, err := os.Stat(filepath.Join(staged, f)); err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("staged %s: %v", f, err)
		}
	}
	var info restoreproto.Staged
	if err := json.Unmarshal(mustRead(t, filepath.Join(filepath.Dir(staged), restoreproto.StagedInfo)), &info); err != nil ||
		info.Source != SourceLocal || info.SchemaVersion != store.Latest() || info.CreatedAt != "2026-12-01T03:00:00Z" {
		t.Fatalf("staged.json %+v %v", info, err)
	}
	// The local backup stays.
	if _, err := os.Stat(filepath.Join(e.backupDir, name)); err != nil {
		t.Fatal(err)
	}
	e.assertNoSecret()
	if strings.Contains(e.logs.String(), "TSV Beispiel") || strings.Contains(e.logs.String(), name) {
		t.Fatalf("the log names the club or the file:\n%s", e.logs.String())
	}
	if err := e.m.Cancel(); err != nil || len(e.sessionDirs()) != 0 {
		t.Fatalf("cancel: %v %v", err, e.sessionDirs())
	}
}

func TestPrepareUpload(t *testing.T) {
	e := newEnv(t)
	data := mustRead(t, filepath.Join(e.backupDir, e.makeBackup(goodSource)))
	if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceUpload, Identity: e.identity()}); !errors.Is(err, ErrNotReady) {
		t.Fatalf("without upload: %v", err)
	}
	id := e.upload(data)
	for _, bad := range []Identity{{}, {text: "not an identity"}} {
		if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceUpload, Identity: bad}); Code(err) != CodeInvalidIdentity {
			t.Fatalf("identity %q: %v", bad.text, err)
		}
	}
	if _, err := e.m.Prepare(context.Background(), PrepareRequest{Source: SourceUpload, Identity: e.identity()}); err != nil {
		t.Fatal(err)
	}
	s := e.waitSession()
	if s.ID != id || s.State != StateReady || s.Preview == nil || !s.Preview.CanSignIn {
		t.Fatalf("session %+v", s)
	}
	if _, err := os.Stat(filepath.Join(e.dataDir, restoreproto.RequestDir, id, restoreproto.UploadFile)); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the upload stayed after unpacking: %v", err)
	}
	e.assertNoSecret()
}

func TestPreviewInstallations(t *testing.T) {
	t.Run("nobody can sign in", func(t *testing.T) {
		e := newEnv(t)
		for _, src := range []source{{admin: true}, {factor: true}} {
			s, err := e.prepareLocal(e.makeBackup(src))
			if err != nil || s.State != StateReady || s.Preview.CanSignIn {
				t.Fatalf("%+v: %+v %v", src, s, err)
			}
			if err := e.m.Apply(context.Background(), adminID, s.ID, ""); Code(err) != CodeNobodyCanSignIn {
				t.Fatalf("apply: %v", err)
			}
			if err := e.m.Cancel(); err != nil {
				t.Fatal(err)
			}
			_ = os.RemoveAll(e.backupDir)
			_ = os.Mkdir(e.backupDir, 0o700)
		}
	})
	t.Run("other installation on a fresh core", func(t *testing.T) {
		e := newEnv(t)
		src := goodSource
		src.key = randomKey(t)
		s, err := e.prepareLocal(e.makeBackup(src))
		if err != nil || s.State != StateReady || s.Preview.SameInstallation || !s.Preview.ClubNameRequired {
			t.Fatalf("%+v %v", s, err)
		}
		for _, typed := range []string{"", "TSV", "TSV Anders"} {
			if err := e.m.Apply(context.Background(), adminID, s.ID, typed); Code(err) != CodeClubNameMismatch {
				t.Fatalf("%q: %v", typed, err)
			}
		}
		if err := e.m.Apply(context.Background(), adminID, s.ID, "  tsv   beispiel "); err != nil {
			t.Fatalf("typed name: %v", err)
		}
	})
	t.Run("other installation without a club name", func(t *testing.T) {
		e := newEnv(t)
		src := goodSource
		src.key, src.club = randomKey(t), ""
		s, err := e.prepareLocal(e.makeBackup(src))
		if err != nil || s.State != StateReady || s.Preview.SameInstallation || s.Preview.ClubNameRequired || s.Preview.ClubName != "" {
			t.Fatalf("%+v %v", s, err)
		}
		if err := e.m.Apply(context.Background(), adminID, s.ID, ""); err != nil {
			t.Fatalf("apply: %v", err)
		}
	})
	t.Run("core used after the check", func(t *testing.T) {
		e := newEnv(t)
		src := goodSource
		src.key = randomKey(t)
		s, err := e.prepareLocal(e.makeBackup(src))
		if err != nil || s.State != StateReady {
			t.Fatalf("%+v %v", s, err)
		}
		if _, err := e.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('44444444-4444-4444-8444-444444444444', 'G', 'F', '2020-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		if err := e.m.Apply(context.Background(), adminID, s.ID, "TSV Beispiel"); Code(err) != CodeOtherInstallation {
			t.Fatalf("apply: %v", err)
		}
		v := e.m.Status(context.Background(), adminID).Session
		if v.State != StateFailed || v.Code != CodeOtherInstallation || len(e.sessionDirs()) != 0 || len(e.audit.actions()) != 0 {
			t.Fatalf("%+v %v %v", v, e.sessionDirs(), e.audit.actions())
		}
	})
	t.Run("other installation on a used core", func(t *testing.T) {
		e := newEnv(t)
		if _, err := e.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES ('44444444-4444-4444-8444-444444444444', 'G', 'F', '2020-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`); err != nil {
			t.Fatal(err)
		}
		src := goodSource
		src.key = randomKey(t)
		s, err := e.prepareLocal(e.makeBackup(src))
		if err != nil || s.State != StateFailed || s.Code != CodeOtherInstallation || len(e.sessionDirs()) != 0 {
			t.Fatalf("%+v %v %v", s, err, e.sessionDirs())
		}
	})
}

// fakeAuth: X-Rights lists the rights held, X-Fresh "1" a fresh
// confirmation; without X-Rights nobody is signed in.
type fakeAuth struct{}

func (fakeAuth) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	rights, ok := r.Header["X-Rights"]
	if !ok {
		return access.Principal{}, access.ErrUnauthenticated
	}
	if !strings.Contains(strings.Join(rights, ","), string(right)) {
		return access.Principal{}, access.ErrForbidden
	}
	return access.Principal{ID: adminID, Fresh: r.Header.Get("X-Fresh") == "1"}, nil
}

const bothRights = "core.modules.manage,core.accounts.manage"

func (e *env) do(method, path, body string, header map[string]string, ctx context.Context) *httptest.ResponseRecorder {
	e.t.Helper()
	h, err := NewHandler(e.m, fakeAuth{})
	if err != nil {
		e.t.Fatal(err)
	}
	r := httptest.NewRequestWithContext(ctx, method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Header().Get("Cache-Control") != "no-store" {
		e.t.Fatalf("%s %s: no Cache-Control: no-store", method, path)
	}
	return w
}

func errorCode(w *httptest.ResponseRecorder) string {
	var b struct{ Error string }
	_ = json.Unmarshal(w.Body.Bytes(), &b)
	return b.Error
}

func TestHTTP(t *testing.T) {
	ctx := context.Background()
	admin := map[string]string{"X-Rights": bothRights, "X-Fresh": "1"}
	t.Run("rights", func(t *testing.T) {
		e := newEnv(t)
		for _, h := range []map[string]string{nil, {"X-Rights": "core.modules.manage"}, {"X-Rights": "core.accounts.manage"}} {
			w := e.do(http.MethodGet, Prefix, "", h, ctx)
			if w.Code != http.StatusUnauthorized && w.Code != http.StatusForbidden {
				t.Fatalf("%v: %d", h, w.Code)
			}
		}
		w := e.do(http.MethodGet, Prefix, "", admin, ctx)
		var st Status
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &st) != nil || st.Available || st.UploadMax != 64<<20 || st.PreBackup != PreBackupOff || st.Backups == nil {
			t.Fatalf("status %d %s", w.Code, w.Body)
		}
	})
	t.Run("upload", func(t *testing.T) {
		e := newEnv(t)
		h, _ := NewHandler(e.m, fakeAuth{})
		r := httptest.NewRequest(http.MethodPost, UploadPath, io.NopCloser(strings.NewReader("abc")))
		r.ContentLength = -1
		r.Header.Set("X-Rights", bothRights)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusLengthRequired {
			t.Fatalf("without length: %d", w.Code)
		}
		if w := e.do(http.MethodPost, UploadPath, "abc", admin, ctx); w.Code != http.StatusCreated {
			t.Fatalf("upload: %d %s", w.Code, w.Body)
		}
		if w := e.do(http.MethodPost, UploadPath, "abc", admin, ctx); w.Code != http.StatusConflict || errorCode(w) != CodeBusy {
			t.Fatalf("second upload: %d %s", w.Code, w.Body)
		}
		e.free = 0
		e.do(http.MethodDelete, Prefix, "", admin, ctx)
		if w := e.do(http.MethodPost, UploadPath, "abc", admin, ctx); w.Code != http.StatusInsufficientStorage || errorCode(w) != CodeNoSpace {
			t.Fatalf("no space: %d %s", w.Code, w.Body)
		}
	})
	t.Run("prepare", func(t *testing.T) {
		e := newEnv(t)
		name := e.makeBackup(goodSource)
		quoted, _ := json.Marshal(e.id.String())
		for body, want := range map[string]int{
			`{"source":"local","name":"../x","identity":` + string(quoted) + `}`:                      http.StatusBadRequest,
			`{"source":"elsewhere","identity":` + string(quoted) + `}`:                                http.StatusBadRequest,
			`{"source":"local","name":"` + name + `","identity":` + string(quoted) + `,"x":1}`:        http.StatusBadRequest,
			`{"source":"local","name":"` + name + `","identity":"` + strings.Repeat("A", 9000) + `"}`: http.StatusRequestEntityTooLarge,
			`{"source":"local","name":"` + name + `","identity":"AGE-SECRET-KEY-1NOTAKEY"}`:           http.StatusBadRequest,
			`{"source":"local","name":"` + name + `","identity":` + string(quoted) + `}`:              http.StatusAccepted,
		} {
			if w := e.do(http.MethodPost, PreparePath, body, admin, ctx); w.Code != want {
				t.Errorf("%.60s: %d %s, want %d", body, w.Code, w.Body, want)
			}
		}
		if s := e.waitSession(); s.State != StateReady {
			t.Fatalf("session %+v", s)
		}
		e.assertNoSecret()
	})
	t.Run("apply", func(t *testing.T) {
		e := newEnv(t)
		s, err := e.prepareLocal(e.makeBackup(goodSource))
		if err != nil || s.State != StateReady {
			t.Fatalf("%+v %v", s, err)
		}
		body := `{"id":"` + s.ID + `"}`
		for _, tc := range []struct {
			name   string
			header map[string]string
			ctx    context.Context
			busy   bool
			status int
			code   string
		}{
			{"missing right", map[string]string{"X-Rights": "core.modules.manage", "X-Fresh": "1"}, ctx, false, http.StatusForbidden, "forbidden"},
			{"not fresh", map[string]string{"X-Rights": bothRights}, ctx, false, http.StatusForbidden, CodeReauthRequired},
			{"web terminal", admin, auth.WithTerminal(ctx, "t1"), false, http.StatusForbidden, CodeNotInTerminal},
			{"busy", admin, ctx, true, http.StatusConflict, CodeBusy},
		} {
			e.setBusy(tc.busy)
			if w := e.do(http.MethodPost, ApplyPath, body, tc.header, tc.ctx); w.Code != tc.status || errorCode(w) != tc.code {
				t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
			}
		}
		e.setBusy(false)
		if len(e.audit.actions()) != 0 {
			t.Fatalf("audit after refusals: %v", e.audit.actions())
		}
		if w := e.do(http.MethodPost, ApplyPath, `{"id":"0000000000000000"}`, admin, ctx); w.Code != http.StatusNotFound {
			t.Fatalf("unknown id: %d", w.Code)
		}
		if w := e.do(http.MethodPost, ApplyPath, body, admin, ctx); w.Code != http.StatusAccepted {
			t.Fatalf("apply: %d %s", w.Code, w.Body)
		}
		req := filepath.Join(e.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)
		fi, err := os.Stat(req)
		if err != nil || fi.Mode().Perm() != 0o600 || fi.Size() > restoreproto.MaxRequest {
			t.Fatalf("request.json: %v", err)
		}
		var got restoreproto.Request
		if err := json.Unmarshal(mustRead(t, req), &got); err != nil || got != (restoreproto.Request{V: 1, ID: s.ID, Account: adminID}) {
			t.Fatalf("request %+v %v", got, err)
		}
		e.audit.mu.Lock()
		first, withFile, target := e.audit.entries[0].Action, e.audit.withFile[0], e.audit.entries[0].Target
		e.audit.mu.Unlock()
		if first != ActionRequested || withFile || target != (audit.Target{Type: TargetType, ID: s.ID}) {
			t.Fatalf("audit %s with file %v target %v", first, withFile, target)
		}
		// Asked for: no second request, no cancel, no new session.
		if w := e.do(http.MethodPost, ApplyPath, body, admin, ctx); w.Code != http.StatusConflict {
			t.Fatalf("second apply: %d", w.Code)
		}
		if w := e.do(http.MethodDelete, Prefix, "", admin, ctx); w.Code != http.StatusConflict {
			t.Fatalf("cancel while asked: %d", w.Code)
		}
		// Nobody takes it: the core removes it after TakeTimeout.
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			if v := e.m.Status(ctx, adminID).Session; v.State == StateReady {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		v := e.m.Status(ctx, adminID).Session
		if v.State != StateReady || v.Code != restoreproto.CodeNotTaken {
			t.Fatalf("not taken: %+v", v)
		}
		if _, err := os.Stat(req); !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("request.json stayed: %v", err)
		}
		if a := e.audit.actions(); len(a) != 2 || a[1] != ActionResult {
			t.Fatalf("audit %v", a)
		}
		e.audit.mu.Lock()
		d := e.audit.entries[1].Details
		e.audit.mu.Unlock()
		if d["outcome"] != restoreproto.OutcomeRefused || d["code"] != restoreproto.CodeNotTaken {
			t.Fatalf("result %v", d)
		}
	})
}

func TestApplyTaken(t *testing.T) {
	e := newEnv(t, func(o *Options) { o.TakeTimeout = 10 * time.Second })
	s, err := e.prepareLocal(e.makeBackup(goodSource))
	if err != nil {
		t.Fatal(err)
	}
	e.audit.appendErr = errors.New("disk full")
	if err := e.m.Apply(context.Background(), adminID, s.ID, ""); err == nil {
		t.Fatal("apply without audit entry")
	}
	req := filepath.Join(e.dataDir, restoreproto.RequestDir, restoreproto.RequestFile)
	if _, err := os.Stat(req); !errors.Is(err, fs.ErrNotExist) {
		t.Fatal("request.json without audit entry")
	}
	e.audit.appendErr = nil
	if err := e.m.Apply(context.Background(), adminID, s.ID, ""); err != nil {
		t.Fatal(err)
	}
	// vos-upgrade takes it.
	if err := os.Remove(req); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.StateFile), []byte(`{"id":"`+s.ID+`","phase":"stopping"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	var st Status
	for time.Now().Before(deadline) {
		if st = e.m.Status(context.Background(), adminID); st.Session.State == StateRunning {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if st.Session.State != StateRunning || st.Run == nil || st.Run.ID != s.ID || st.Run.Phase != "stopping" {
		t.Fatalf("status %+v %+v", st.Session, st.Run)
	}
	// A restore under way: the sweep leaves the staged data alone.
	e.clock.add(2 * time.Hour)
	e.m.sweep()
	if len(e.sessionDirs()) != 1 {
		t.Fatalf("dirs %v", e.sessionDirs())
	}
}

func TestIngest(t *testing.T) {
	e := newEnv(t)
	id := "0123456789abcdef"
	if err := os.MkdirAll(filepath.Join(e.stateDir, updateproto.LogDir), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.LogDir, id+".log"), []byte("restore-staged ok\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	res := restoreproto.Result{ID: id, Outcome: restoreproto.OutcomeRolledBack, Code: restoreproto.CodeHealthTimeout, Step: restoreproto.StepHealth,
		StartedAt: "2026-12-10T08:00:00Z", FinishedAt: "2026-12-10T08:05:00Z", Replays: 2}
	data, _ := json.Marshal(res)
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.ResultFile), data, 0o640); err != nil {
		t.Fatal(err)
	}
	// A leftover session directory goes at the start.
	if err := os.MkdirAll(filepath.Join(e.dataDir, restoreproto.RequestDir, "fedcba9876543210", restoreproto.StagedDir), 0o700); err != nil {
		t.Fatal(err)
	}
	e.m.Start(context.Background())
	e.m.Start(context.Background())
	st := e.m.Status(context.Background(), adminID)
	if a := e.audit.actions(); len(a) != 1 || a[0] != ActionResult {
		t.Fatalf("audit %v", a)
	}
	e.audit.mu.Lock()
	got := e.audit.entries[0]
	e.audit.mu.Unlock()
	if got.Target.ID != id || got.Details["outcome"] != "rolled_back" || got.Details["code"] != "health_timeout" || got.Details["replays"] != "2" || got.Actor.Type != audit.ActorSystem {
		t.Fatalf("entry %+v", got)
	}
	if st.Result == nil || st.Result.ID != id || st.Result.Log != "restore-staged ok\n" || st.Result.Outcome != "rolled_back" {
		t.Fatalf("result %+v", st.Result)
	}
	if len(e.sessionDirs()) != 0 {
		t.Fatalf("leftover %v", e.sessionDirs())
	}
	// Not a result: refused.
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.ResultFile), []byte(`{"id":"../x","outcome":"restored"}`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := e.m.Ingest(context.Background()); err == nil {
		t.Fatal("bad result.json ingested")
	}
}

func TestSweepAndStartKeepRestore(t *testing.T) {
	e := newEnv(t)
	s, err := e.prepareLocal(e.makeBackup(goodSource))
	if err != nil {
		t.Fatal(err)
	}
	e.clock.add(59 * time.Minute)
	e.m.sweep()
	if len(e.sessionDirs()) != 1 {
		t.Fatal("ended before the idle limit")
	}
	e.clock.add(time.Minute)
	e.m.sweep()
	if len(e.sessionDirs()) != 0 || e.m.Status(context.Background(), adminID).Session != nil {
		t.Fatalf("idle session stayed: %v", e.sessionDirs())
	}
	// With inflight the start leaves the staged data of vos-upgrade.
	dir := filepath.Join(e.dataDir, restoreproto.RequestDir, s.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.InflightFile), nil, 0o640); err != nil {
		t.Fatal(err)
	}
	e.m.Start(context.Background())
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("start removed a restore under way: %v", err)
	}
	if _, err := e.m.Upload(context.Background(), strings.NewReader("x"), 1); !errors.Is(err, ErrBusy) {
		t.Fatalf("upload during a restore: %v", err)
	}
}

func TestPurgeBeforeRestore(t *testing.T) {
	e := newEnv(t)
	for _, n := range []string{"before-restore-20261201T000000Z", "before-restore-20261202T085959Z-2", "before-restore-20261205T000000Z", "keep"} {
		if err := os.Mkdir(filepath.Join(e.dataDir, n), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	// 2026-12-10T09:00 minus 7 days = 2026-12-03T09:00.
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.InflightFile), nil, 0o640); err != nil {
		t.Fatal(err)
	}
	if n, err := e.m.PurgeBeforeRestore(context.Background()); n != 0 || err != nil {
		t.Fatalf("during a restore: %d %v", n, err)
	}
	_ = os.Remove(filepath.Join(e.stateDir, updateproto.InflightFile))
	if n, err := e.m.PurgeBeforeRestore(context.Background()); n != 2 || err != nil {
		t.Fatalf("purge: %d %v", n, err)
	}
	for n, want := range map[string]bool{"before-restore-20261201T000000Z": false, "before-restore-20261202T085959Z-2": false, "before-restore-20261205T000000Z": true, "keep": true} {
		if _, err := os.Stat(filepath.Join(e.dataDir, n)); (err == nil) != want {
			t.Errorf("%s: %v", n, err)
		}
	}
}

func TestIdentityRedacted(t *testing.T) {
	id, _ := age.GenerateX25519Identity()
	secret := id.String()
	var i Identity
	if err := json.Unmarshal([]byte(`"`+secret+`"`), &i); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "identity", i, "req", PrepareRequest{Identity: i})
	out, _ := json.Marshal(PrepareRequest{Identity: i})
	for _, s := range []string{fmt.Sprint(i), fmt.Sprintf("%v %+v %#v %s %q", i, i, i, i, i), fmt.Sprintf("%+v %#v", PrepareRequest{Identity: i}, PrepareRequest{Identity: i}), log.String(), string(out)} {
		if strings.Contains(s, "AGE-SECRET-KEY") {
			t.Fatalf("identity shown: %s", s)
		}
	}
	if ids, err := i.Parse(); err != nil || len(ids) != 1 {
		t.Fatalf("parse: %v", err)
	}
	i.Forget()
	if !i.Empty() {
		t.Fatal("not forgotten")
	}
}

// GET of the state only reads: no audit query, no cleanup; Run and Start
// take result.json over, once until it changes.
func TestStatusReadsOnly(t *testing.T) {
	e := newEnv(t, func(o *Options) { o.Tick = 20 * time.Millisecond })
	res, _ := json.Marshal(restoreproto.Result{ID: "0123456789abcdef", Outcome: restoreproto.OutcomeRefused, Code: restoreproto.CodeBackupFailed, Step: restoreproto.StepPreBackup, Replays: -1})
	if err := os.WriteFile(filepath.Join(e.stateDir, updateproto.ResultFile), res, 0o640); err != nil {
		t.Fatal(err)
	}
	leftover := filepath.Join(e.dataDir, restoreproto.RequestDir, "fedcba9876543210")
	if err := os.MkdirAll(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	for range 5 {
		if st := e.m.Status(context.Background(), adminID); st.Result == nil || st.Result.Code != restoreproto.CodeBackupFailed {
			t.Fatalf("result %+v", st.Result)
		}
	}
	e.audit.mu.Lock()
	lists := e.audit.lists
	e.audit.mu.Unlock()
	if lists != 0 || len(e.audit.actions()) != 0 {
		t.Fatalf("GET queried the audit log %d times: %v", lists, e.audit.actions())
	}
	if _, err := os.Stat(leftover); err != nil {
		t.Fatalf("GET cleaned up: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { e.m.Run(ctx); close(done) }()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) && len(e.audit.actions()) == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	<-done
	e.audit.mu.Lock()
	lists = e.audit.lists
	e.audit.mu.Unlock()
	if a := e.audit.actions(); len(a) != 1 || a[0] != ActionResult || lists != 1 {
		t.Fatalf("Run: %v, %d queries", a, lists)
	}
	if _, err := os.Stat(leftover); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Run did not clean up: %v", err)
	}
}
