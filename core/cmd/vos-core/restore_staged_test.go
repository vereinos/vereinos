package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/backuprestore"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

const stagedID = "0123456789abcdef"

// stage decrypts the backup at path into core-restore/<id>/staged/ of
// the fixture as the core does before vos-upgrade restore.
func (f *backupFixture) stage(path string) {
	f.t.Helper()
	ids, err := backup.ReadIdentityFile(f.identity, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	dir := filepath.Join(f.dataDir, restoreproto.RequestDir, stagedID)
	staged := filepath.Join(dir, restoreproto.StagedDir)
	if err := os.MkdirAll(staged, 0o700); err != nil {
		f.t.Fatal(err)
	}
	man, _, err := backuprestore.Extract(context.Background(), path, ids, staged, func(string) bool { return true }, nil, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	info, _ := json.Marshal(restoreproto.Staged{Source: "local", CreatedAt: man.CreatedAt.UTC().Format(time.RFC3339), ProgramVersion: man.Program, SchemaVersion: man.SchemaVersion})
	if err := os.WriteFile(filepath.Join(dir, restoreproto.StagedInfo), info, 0o600); err != nil {
		f.t.Fatal(err)
	}
}

// coreDataSnapshot hashes the core data of data_dir: what a rollback must
// bring back byte for byte.
func coreDataSnapshot(t *testing.T, dataDir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, n := range coreData {
		p := filepath.Join(dataDir, n)
		if _, err := os.Lstat(p); err != nil {
			continue
		}
		for k, v := range snapshotDir(t, p) {
			out[strings.TrimPrefix(k, dataDir)] = v
		}
	}
	return out
}

// Acceptance (a): restore-staged puts the checked backup in place, keeps
// the data from before, queues the erasures since the backup, ends every
// session and records backup.restore; --rollback brings the data from
// before back byte for byte.
func TestRestoreStaged(t *testing.T) {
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
	path := f.create()
	b.want(b.do("POST", members.Prefix+"/"+max+"/erase", nil), http.StatusOK)
	c.ingress.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	f.stage(path)
	f.now = f.now.Add(2 * time.Hour)
	beforeData := coreDataSnapshot(t, f.dataDir)

	for _, args := range [][]string{{}, {"--id", "../x"}, {"--id", stagedID, "--account", "nobody"}, {"--id", stagedID, "extra"}} {
		if code, _, stderr := f.run("", append([]string{"restore-staged"}, args...)...); code != exitConfig {
			t.Fatalf("%v: exit %d %s", args, code, stderr)
		}
	}
	const account = "11111111-1111-4111-8111-111111111111"
	code, stdout, stderr := f.run("", "restore-staged", "--id", stagedID, "--account", account)
	if code != 0 || stdout != "1\n" {
		t.Fatalf("restore-staged: exit %d %q %s", code, stdout, stderr)
	}
	before := filepath.Join(f.dataDir, "before-restore-20261026T051500Z")
	if fi, err := os.Stat(before); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("before-restore: %v", err)
	}
	if _, err := os.Stat(filepath.Join(f.dataDir, restoreproto.RequestDir, stagedID, restoreproto.StagedDir)); !os.IsNotExist(err) {
		t.Fatalf("staged stayed: %v", err)
	}
	db := openStore(t, f.dataDir)
	for _, table := range signInTables {
		var n int
		if err := db.DB().QueryRow(`SELECT count(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d %v", table, n, err)
		}
	}
	var replay string
	if err := db.DB().QueryRow(`SELECT target_type || '/' || target_id FROM erasure_replays`).Scan(&replay); err != nil || replay != "member/"+max {
		t.Fatalf("erasure_replays %q %v", replay, err)
	}
	var replayActor string
	if err := db.DB().QueryRow(`SELECT actor_type || '/' || actor_id FROM audit_log WHERE action = 'erasure.replay_queued' AND target_id = ?`, stagedID).Scan(&replayActor); err != nil || replayActor != "user/"+account {
		t.Fatalf("erasure.replay_queued by %q: %v", replayActor, err)
	}
	var actor, details string
	if err := db.DB().QueryRow(`SELECT actor_type || '/' || actor_id, details FROM audit_log WHERE action = ? AND target_type = ? AND target_id = ?`,
		backuprestore.ActionRestore, backuprestore.TargetType, stagedID).Scan(&actor, &details); err != nil {
		t.Fatal(err)
	}
	var d map[string]string
	if err := json.Unmarshal([]byte(details), &d); err != nil || actor != "user/"+account || d["via"] != "browser" || d["source"] != "local" ||
		d["replays"] != "1" || d["created_at"] != "2026-10-26T03:15:00Z" || d["schema_version"] == "" {
		t.Fatalf("backup.restore %s %v", actor, d)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}

	code, _, stderr = f.run("", "restore-staged", "--id", stagedID, "--rollback")
	if code != 0 {
		t.Fatalf("rollback: exit %d %s", code, stderr)
	}
	if got := coreDataSnapshot(t, f.dataDir); !maps.Equal(got, beforeData) {
		t.Fatalf("after rollback:\n%v\nwant\n%v", got, beforeData)
	}
	if _, err := os.Stat(before); !os.IsNotExist(err) {
		t.Fatalf("before-restore stayed: %v", err)
	}
	if left, _ := filepath.Glob(filepath.Join(f.dataDir, restorePrefix+"*")); len(left) > 0 {
		t.Fatalf("left behind: %v", left)
	}
	// A second rollback finds nothing to do.
	if code, _, stderr := f.run("", "restore-staged", "--id", stagedID, "--rollback"); code != 0 || !strings.Contains(stderr, "nothing to roll back") {
		t.Fatalf("second rollback: %d %s", code, stderr)
	}
}

// A power cut after the data went aside, before the backup came in: the
// rollback brings it back.
func TestRestoreStagedRollbackHalfway(t *testing.T) {
	f := newBackupFixture(t)
	f.stage(f.create())
	beforeData := coreDataSnapshot(t, f.dataDir)
	dir := filepath.Join(f.dataDir, restoreproto.RequestDir, stagedID)
	existing, err := existingCoreData(f.dataDir)
	if err != nil {
		t.Fatal(err)
	}
	before, err := makeBeforeDir(f.dataDir, f.now)
	if err != nil {
		t.Fatal(err)
	}
	if err := writePrivateJSON(filepath.Join(dir, restoreproto.BeforeFile), restoreproto.Before{Dir: filepath.Base(before), Existing: existing}); err != nil {
		t.Fatal(err)
	}
	// core.db went aside, core.key not yet.
	if err := os.Rename(filepath.Join(f.dataDir, "core.db"), filepath.Join(before, "core.db")); err != nil {
		t.Fatal(err)
	}
	if code, _, stderr := f.run("", "restore-staged", "--id", stagedID, "--rollback"); code != 0 {
		t.Fatalf("rollback: %d %s", code, stderr)
	}
	if got := coreDataSnapshot(t, f.dataDir); !maps.Equal(got, beforeData) {
		t.Fatalf("after rollback:\n%v\nwant\n%v", got, beforeData)
	}
	// A before.json pointing elsewhere is refused.
	if err := os.WriteFile(filepath.Join(dir, restoreproto.BeforeFile), []byte(`{"dir":"../etc","existing":["core.db"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if code, _, _ := f.run("", "restore-staged", "--id", stagedID, "--rollback"); code != exitConfig {
		t.Fatalf("bad before.json: %d", code)
	}
	if got := coreDataSnapshot(t, f.dataDir); !maps.Equal(got, beforeData) {
		t.Fatal("a refused rollback changed the data")
	}
}

// vos-core does not start while vos-upgrade restore exchanges the data;
// in the phases of its health check and without inflight it does.
func TestCheckRestorePhase(t *testing.T) {
	for _, tc := range []struct {
		name     string
		inflight bool
		state    string
		want     int
		blocked  bool
	}{
		{"no restore", false, "", 0, false},
		{"rollback failed", false, "", exitConfig, true},
		{"rollback failed, state left", true, `{"id":"` + stagedID + `","phase":"starting"}`, exitConfig, true},
		{"state without inflight", false, `{"id":"` + stagedID + `","phase":"restoring"}`, 0, false},
		{"restoring", true, `{"id":"` + stagedID + `","phase":"restoring"}`, exitConfig, false},
		{"rolling back", true, `{"id":"` + stagedID + `","phase":"rolling_back"}`, exitConfig, false},
		{"unreadable state", true, `{`, exitConfig, false},
		{"starting", true, `{"id":"` + stagedID + `","phase":"starting"}`, 0, false},
		{"health", true, `{"id":"` + stagedID + `","phase":"health"}`, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if tc.inflight {
				if err := os.WriteFile(filepath.Join(dir, updateproto.InflightFile), nil, 0o640); err != nil {
					t.Fatal(err)
				}
			}
			if tc.blocked {
				if err := os.WriteFile(filepath.Join(dir, restoreproto.BlockedFile), nil, 0o640); err != nil {
					t.Fatal(err)
				}
			}
			if tc.state != "" {
				if err := os.WriteFile(filepath.Join(dir, updateproto.StateFile), []byte(tc.state), 0o640); err != nil {
					t.Fatal(err)
				}
			}
			var out bytes.Buffer
			hint := "vos-core-restore.service starts vos-core"
			if tc.blocked {
				hint = "then remove " + filepath.Join(dir, restoreproto.BlockedFile)
			}
			if got := checkRestorePhase(dir, &out); got != tc.want || (tc.want != 0) != strings.Contains(out.String(), hint) {
				t.Fatalf("exit %d, want %d: %s", got, tc.want, out.String())
			}
		})
	}
}
