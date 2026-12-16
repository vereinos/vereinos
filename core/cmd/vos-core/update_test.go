package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const testUpdateID = "0123456789abcdef"

func (f *backupFixture) update(args ...string) (int, string, string) {
	f.t.Helper()
	var out, errOut bytes.Buffer
	code := runUpdate(context.Background(), args, recoverEnv{environ: f.environ, stdout: &out, stderr: &errOut,
		euid: func() int { return os.Geteuid() }, now: func() time.Time { return f.now }})
	return code, out.String(), errOut.String()
}

func fileSum(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// The snapshot before an update and its way back: a wrong hash or a
// running core change nothing; the right hash puts the snapshot in place,
// keeps the newer database in before-rollback-*, queues the erasure made
// after the snapshot and records core_update.rolled_back.
func TestUpdateSnapshotRestore(t *testing.T) {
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
	c.ingress.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// While the core runs, neither command touches the data.
	unlock, err := backup.TryLock(filepath.Join(f.dataDir, coreLockFile))
	if err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.update("snapshot"); code != exitRuntime || !strings.Contains(stderr, "vos-core is running") {
		t.Fatalf("snapshot while running: %d %s", code, stderr)
	}
	_ = unlock()

	f.now = time.Now().UTC().Add(-time.Minute)
	code, stdout, stderr := f.update("snapshot", "--id", testUpdateID)
	hash := strings.TrimSpace(stdout)
	if code != 0 || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(hash) {
		t.Fatalf("snapshot: %d %q %s", code, stdout, stderr)
	}
	snap := filepath.Join(f.dataDir, updateproto.SnapshotDir, "core.db")
	if got := fileSum(t, snap); got != hash {
		t.Fatalf("snapshot has %s, printed %s", got, hash)
	}
	if fi, err := os.Stat(filepath.Dir(snap)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("snapshot directory: %v %v", fi.Mode(), err)
	}

	// The new version runs and erases Max.
	c, b.h, st = coreOn(t, f.dataDir, &logs)
	b.want(b.do("POST", members.Prefix+"/"+max+"/erase", nil), http.StatusOK)
	c.ingress.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	newer := fileSum(t, filepath.Join(f.dataDir, "core.db"))

	if code, _, stderr := f.update("restore-snapshot", "--sha256", strings.Repeat("0", 64)); code != exitConfig || !strings.Contains(stderr, "nothing was changed") {
		t.Fatalf("wrong hash: %d %s", code, stderr)
	}
	unlock, err = backup.TryLock(filepath.Join(f.dataDir, coreLockFile))
	if err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.update("restore-snapshot", "--sha256", hash); code != exitRuntime || !strings.Contains(stderr, "vos-core is running") {
		t.Fatalf("restore while running: %d %s", code, stderr)
	}
	_ = unlock()
	if got := fileSum(t, filepath.Join(f.dataDir, "core.db")); got != newer {
		t.Fatal("core.db changed")
	}
	if left, _ := filepath.Glob(filepath.Join(f.dataDir, updateproto.BeforeRollbackPrefix+"*")); len(left) != 0 || fileSum(t, snap) != hash {
		t.Fatalf("a refusal changed something: %v", left)
	}

	code, stdout, stderr = f.update("restore-snapshot", "--sha256", hash, "--id", testUpdateID)
	if code != 0 || stdout != "1\n" || !strings.Contains(stderr, "Documents deleted since then must be deleted again by hand") {
		t.Fatalf("restore: %d %q %s", code, stdout, stderr)
	}
	before, _ := filepath.Glob(filepath.Join(f.dataDir, updateproto.BeforeRollbackPrefix+"*"))
	if len(before) != 1 {
		t.Fatalf("before-rollback: %v", before)
	}
	if fi, err := os.Stat(before[0]); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("%s: %v %v", before[0], fi.Mode(), err)
	}
	if got := fileSum(t, filepath.Join(before[0], "core.db")); got != newer {
		t.Fatal("before-rollback holds another database")
	}
	if _, err := os.Stat(filepath.Join(f.dataDir, updateproto.SnapshotDir)); !os.IsNotExist(err) {
		t.Fatalf("the snapshot directory stayed: %v", err)
	}
	st2 := openStore(t, f.dataDir)
	defer st2.Close()
	var replay string
	if err := st2.DB().QueryRow(`SELECT target_type || '/' || target_id FROM erasure_replays`).Scan(&replay); err != nil || replay != "member/"+max {
		t.Fatalf("erasure_replays %q %v", replay, err)
	}
	var details string
	if err := st2.DB().QueryRow(`SELECT details FROM audit_log WHERE action = 'core_update.rolled_back' AND target_type = 'core_update' AND target_id = ?`, testUpdateID).Scan(&details); err != nil ||
		!strings.Contains(details, `"replays":"1"`) {
		t.Fatalf("core_update.rolled_back: %q %v", details, err)
	}
	if err := st2.DB().QueryRow(`SELECT details FROM audit_log WHERE action = 'erasure.replay_queued' AND target_type = 'core_update' AND target_id = ?`, testUpdateID).Scan(&details); err != nil {
		t.Fatalf("erasure.replay_queued: %v", err)
	}
}

func TestUpdateUsage(t *testing.T) {
	f := newBackupFixture(t)
	for _, tc := range []struct {
		args []string
		code int
		out  string
	}{
		{nil, exitUsage, "vos-core update snapshot"},
		{[]string{"help"}, 0, "restore-snapshot --sha256"},
		{[]string{"rollback"}, exitUsage, "unknown command"},
		{[]string{"restore-snapshot"}, exitUsage, "--sha256 <64 hex digits> is required"},
		{[]string{"snapshot", "--id", "../x"}, exitUsage, "not 16 hex digits"},
		{[]string{"restore-snapshot", "--sha256", strings.Repeat("a", 64)}, exitConfig, "there is no snapshot"},
	} {
		code, stdout, stderr := f.update(tc.args...)
		if code != tc.code || !strings.Contains(stdout+stderr, tc.out) {
			t.Errorf("%v: %d %s%s", tc.args, code, stdout, stderr)
		}
	}
}
