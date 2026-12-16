package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/coreupdate"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/updateproto"
	"github.com/vereinos/vereinos/core/internal/version"
)

const updateUsage = `usage:
  vos-core update snapshot [--id <update>]
      Copies core.db to <data_dir>/update-snapshot/ (VACUUM INTO) while
      vos-core is stopped and prints its SHA-256. vos-upgrade runs it
      before it installs a new package.
  vos-core update restore-snapshot --sha256 <hash> [--id <update>]
      Puts that snapshot back after a failed update, while vos-core is
      stopped: core.db and its -wal and -shm move to
      <data_dir>/before-rollback-<time>/ (deleted after 7 days), erasures
      of members and accounts made since the snapshot are queued again.
      Prints how many. Run with the program of the version of the snapshot.

Run as the owner of core.db (vereinos). Exit codes: 0 success, 1 runtime
error (vos-core running, disk), 2 usage, configuration or a snapshot
that does not match the hash. See docs/installation.md#update.
`

// sha256Of returns the SHA-256 of the file at path in hex.
func sha256Of(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func runUpdate(ctx context.Context, args []string, env recoverEnv) int {
	if len(args) == 0 || (len(args) == 1 && (args[0] == "help" || isFlagHelp(args[0]))) {
		fmt.Fprint(env.stdout, updateUsage)
		if len(args) == 0 {
			return exitUsage
		}
		return 0
	}
	switch args[0] {
	case "snapshot":
		return runUpdateSnapshot(ctx, args[1:], env)
	case "restore-snapshot":
		return runRestoreSnapshot(ctx, args[1:], env)
	}
	fmt.Fprintf(env.stderr, "vos-core update: unknown command %q\n\n%s", args[0], updateUsage)
	return exitUsage
}

// updateFlags parses the flags of an update command; --id is optional.
func updateFlags(name string, args []string, env recoverEnv, sha *string) (string, int, bool) {
	fset := flag.NewFlagSet("vos-core update "+name, flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	id := fset.String("id", "", "ID of the update (16 hex digits), for the audit log")
	if sha != nil {
		fset.StringVar(sha, "sha256", "", "SHA-256 the snapshot must have")
	}
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return "", 0, false
		}
		return "", exitUsage, false
	}
	if fset.NArg() > 0 {
		fmt.Fprintf(env.stderr, "vos-core update %s: unexpected argument %q\n", name, fset.Arg(0))
		return "", exitUsage, false
	}
	if *id != "" && !updateproto.ValidID(*id) {
		fmt.Fprintf(env.stderr, "vos-core update %s: --id is not 16 hex digits\n", name)
		return "", exitUsage, false
	}
	return *id, 0, true
}

// lockForUpdate takes core.lock and backup.lock of dataDir: vos-core must
// be stopped, and no backup may read core.db meanwhile.
func lockForUpdate(dataDir string, errf func(string, ...any)) (func(), int) {
	unlock, err := backup.TryLock(filepath.Join(dataDir, coreLockFile))
	if errors.Is(err, backup.ErrLocked) {
		errf("vos-core is running on %s: stop it first (systemctl stop vos-core)", dataDir)
		return nil, exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return nil, exitRuntime
	}
	unlockBackup, err := backup.TryLock(filepath.Join(dataDir, backupLockFile))
	if errors.Is(err, backup.ErrLocked) {
		_ = unlock()
		errf("a vos-core backup create is running on %s; wait until it is done", dataDir)
		return nil, exitRuntime
	}
	if err != nil {
		_ = unlock()
		errf("%v", err)
		return nil, exitRuntime
	}
	return func() { _ = unlockBackup(); _ = unlock() }, 0
}

// updateConfig loads the configuration and checks the data directory and
// core.db.
func updateConfig(cmd string, env recoverEnv, errf func(string, ...any)) (string, int) {
	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return "", exitConfig
	}
	if code := checkDataDir(cfg.DataDir, env.euid(), errf); code != 0 {
		return "", code
	}
	if _, code := checkDatabase(cfg, cmd, env.euid(), errf); code != 0 {
		return "", code
	}
	return cfg.DataDir, 0
}

// runUpdateSnapshot writes <data_dir>/update-snapshot/core.db and
// snapshot.json and prints the SHA-256 of the copy.
func runUpdateSnapshot(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core update snapshot: "+format+"\n", a...)
	}
	if _, code, ok := updateFlags("snapshot", args, env, nil); !ok {
		return code
	}
	dataDir, code := updateConfig("update snapshot", env, errf)
	if code != 0 {
		return code
	}
	unlock, code := lockForUpdate(dataDir, errf)
	if code != 0 {
		return code
	}
	defer unlock()
	dir := filepath.Join(dataDir, updateproto.SnapshotDir)
	if err := os.RemoveAll(dir); err != nil {
		errf("remove the old snapshot: %v", err)
		return exitRuntime
	}
	if err := os.Mkdir(dir, 0o700); err != nil {
		errf("%v", err)
		return exitRuntime
	}
	// Before the copy: a deletion in the same second counts as after it.
	created := env.now().UTC().Truncate(time.Second)
	st, err := store.OpenExisting(ctx, filepath.Join(dataDir, "core.db"))
	if err != nil {
		errf("open core.db: %v", err)
		_ = os.RemoveAll(dir)
		return exitRuntime
	}
	snap := filepath.Join(dir, "core.db")
	err = st.VacuumInto(ctx, snap)
	if cerr := st.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(snap, 0o600)
	}
	var sum string
	if err == nil {
		sum, err = sha256Of(snap)
	}
	if err == nil {
		var meta []byte
		meta, err = json.Marshal(updateproto.SnapshotInfo{CreatedAt: created.Format(time.RFC3339), SHA256: sum, Version: version.Version})
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, updateproto.SnapshotMeta), meta, 0o600)
		}
	}
	if err != nil {
		errf("%v", err)
		_ = os.RemoveAll(dir)
		return exitRuntime
	}
	syncDirectory(dir)
	fmt.Fprintln(env.stdout, sum)
	return 0
}

// snapshotFiles are what restore-snapshot moves aside: the database of
// the new version with its journal.
var snapshotFiles = []string{"core.db", "core.db-wal", "core.db-shm"}

// runRestoreSnapshot puts update-snapshot/core.db back as core.db if it
// has the SHA-256 --sha256 says, queues the erasures since the snapshot
// and records core_update.rolled_back. It prints the number of erasures.
func runRestoreSnapshot(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core update restore-snapshot: "+format+"\n", a...)
	}
	var want string
	id, code, ok := updateFlags("restore-snapshot", args, env, &want)
	if !ok {
		return code
	}
	if !updateproto.ValidSHA256(want) {
		errf("--sha256 <64 hex digits> is required: the hash vos-core update snapshot printed")
		return exitUsage
	}
	dataDir, code := updateConfig("update restore-snapshot", env, errf)
	if code != 0 {
		return code
	}
	unlock, code := lockForUpdate(dataDir, errf)
	if code != 0 {
		return code
	}
	defer unlock()
	dir := filepath.Join(dataDir, updateproto.SnapshotDir)
	snap := filepath.Join(dir, "core.db")
	fi, err := os.Lstat(snap)
	if err != nil || !fi.Mode().IsRegular() {
		errf("there is no snapshot %s; nothing was changed", snap)
		return exitConfig
	}
	got, err := sha256Of(snap)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if got != want {
		errf("the snapshot has SHA-256 %s, not %s; nothing was changed", got, want)
		return exitConfig
	}
	created := fi.ModTime().UTC().Truncate(time.Second)
	var meta updateproto.SnapshotInfo
	if data, err := os.ReadFile(filepath.Join(dir, updateproto.SnapshotMeta)); err == nil && json.Unmarshal(data, &meta) == nil {
		if t, err := time.Parse(time.RFC3339, meta.CreatedAt); err == nil {
			created = t
		}
	}
	key, code := readCoreKey(dataDir, errf)
	if code != 0 {
		return code
	}
	// From here on a signal must not stop the run halfway.
	ctx = context.WithoutCancel(ctx)
	var existing []string
	for _, n := range snapshotFiles {
		if _, err := os.Lstat(filepath.Join(dataDir, n)); err == nil {
			existing = append(existing, n)
		} else if !errors.Is(err, fs.ErrNotExist) {
			errf("%v", err)
			return exitRuntime
		}
	}
	before, err := moveAside(dataDir, updateproto.BeforeRollbackPrefix, existing, env.now().UTC().Format("20060102T150405Z"))
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if err := os.Rename(snap, filepath.Join(dataDir, "core.db")); err != nil {
		errf("put the snapshot in place: %v; the database of the new version is in %s, move it back by hand", err, before)
		return exitRuntime
	}
	_ = os.RemoveAll(dir)
	syncDirectory(dataDir)

	st, err := store.Open(ctx, filepath.Join(dataDir, "core.db"))
	if err != nil {
		errf("the snapshot is in place, but opening it failed: %v", err)
		return exitRuntime
	}
	defer st.Close()
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	about := audit.Target{Type: coreupdate.TargetType, ID: id}
	if id == "" {
		about.ID = "snapshot"
	}
	replayed, err := queueReplays(ctx, st, log, cliActor, filepath.Join(before, "core.db"), about, created)
	if err != nil {
		errf("the snapshot is in place, but reading the erasures since %s from %s failed: %v. "+
			"Delete again by hand the members and accounts deleted since then (docs/backup.md)", created.Format(time.RFC3339), before, err)
		return exitRuntime
	}
	replayed = max(replayed, 0)
	if _, err := log.Append(ctx, audit.Entry{Actor: cliActor, Action: coreupdate.ActionRolledBack, Target: about,
		Details: map[string]string{"snapshot_created_at": created.Format(time.RFC3339), "version": version.Version, "replays": strconv.Itoa(replayed)}}); err != nil {
		errf("the snapshot is in place, but recording it in the audit log failed: %v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, "vos-core update restore-snapshot: core.db of %s is back; the database of the newer version is in %s (deleted after %d days). Documents deleted since then must be deleted again by hand.\n",
		created.Format(time.RFC3339), before, updateproto.BeforeRollbackDays)
	fmt.Fprintln(env.stdout, replayed)
	return 0
}
