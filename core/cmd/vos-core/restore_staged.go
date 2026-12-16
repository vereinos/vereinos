package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/backuprestore"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/restoreproto"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/updateproto"
)

// signInTables are the sessions, sign-in tokens and codes a restore in
// the browser deletes: everyone signs in again. Passkeys and TOTP stay.
var signInTables = []string{"sessions", "oidc_tokens", "oidc_codes", "mcp_tokens", "mcp_codes", "recovery_tokens"}

// restoreActor records the restore when vos-upgrade names no account.
var restoreActor = audit.Actor{Type: audit.ActorSystem, ID: "vos-upgrade"}

// runBackupRestoreStaged is the part of vos-upgrade restore that runs as
// the owner of core.db while vos-core is stopped: it puts the backup the
// core checked into core-restore/<id>/staged/ in place, or with
// --rollback the data from before back.
func runBackupRestoreStaged(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "restore-staged")
	fset := newBackupFlags("restore-staged", env)
	id := fset.String("id", "", "ID of the restore (16 hex digits)")
	account := fset.String("account", "", "account that asked for the restore, for the audit log")
	rollback := fset.Bool("rollback", false, "put the data from before the restore back")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 || !restoreproto.ValidID(*id) || (*account != "" && !restoreproto.ValidAccount(*account)) {
		fmt.Fprint(env.stderr, backupUsage)
		return exitConfig
	}
	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return exitConfig
	}
	dataDir := cfg.DataDir
	if code := checkDataDir(dataDir, env.euid(), errf); code != 0 {
		return code
	}
	unlock, code := lockForUpdate(dataDir, errf)
	if code != 0 {
		return code
	}
	defer unlock()
	// A signal must not stop either direction halfway.
	ctx = context.WithoutCancel(ctx)
	dir := filepath.Join(dataDir, restoreproto.RequestDir, *id)
	if *rollback {
		return rollbackStaged(dataDir, dir, env, errf)
	}
	actor := restoreActor
	if *account != "" {
		actor = audit.Actor{Type: audit.ActorUser, ID: *account}
	}
	return restoreStaged(ctx, dataDir, dir, *id, actor, env, errf)
}

// restoreStaged moves the data of data_dir to before-restore-<time>/,
// the staged files into data_dir, opens them (migrations), queues the
// erasures since the backup, deletes all sessions and sign-in tokens and
// records backup.restore. It prints the number of erasures queued again.
// After a failure vos-upgrade runs it with --rollback.
func restoreStaged(ctx context.Context, dataDir, dir, id string, actor audit.Actor, env recoverEnv, errf func(string, ...any)) int {
	staged := filepath.Join(dir, restoreproto.StagedDir)
	for _, f := range []string{"core.db", auth.KeyFile} {
		fi, err := os.Lstat(filepath.Join(staged, f))
		if err != nil || !fi.Mode().IsRegular() {
			errf("%s holds no %s; nothing was changed", staged, f)
			return exitConfig
		}
	}
	var info restoreproto.Staged
	data, err := readSmallFile(filepath.Join(dir, restoreproto.StagedInfo), restoreproto.MaxInfo)
	if err == nil {
		err = json.Unmarshal(data, &info)
	}
	created, terr := time.Parse(time.RFC3339, info.CreatedAt)
	if err != nil || terr != nil {
		errf("%s is missing or unreadable; nothing was changed", filepath.Join(dir, restoreproto.StagedInfo))
		return exitConfig
	}
	existing, err := existingCoreData(dataDir)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	before, err := makeBeforeDir(dataDir, env.now())
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	// before.json first: a rollback after a power cut then knows where
	// the data went, whatever moved already.
	if err := writePrivateJSON(filepath.Join(dir, restoreproto.BeforeFile), restoreproto.Before{Dir: filepath.Base(before), Existing: existing}); err != nil {
		_ = os.Remove(before)
		errf("%v", err)
		return exitRuntime
	}
	if err := moveInto(dataDir, before, existing); err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if err := moveIn(staged, dataDir); err != nil {
		errf("%v", err)
		return exitRuntime
	}
	st, err := store.Open(ctx, filepath.Join(dataDir, "core.db"))
	if err != nil {
		errf("the backup is in place, but opening it failed: %v", err)
		return exitRuntime
	}
	defer st.Close()
	key, code := readCoreKey(dataDir, errf)
	if code != 0 {
		return code
	}
	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	target := audit.Target{Type: backuprestore.TargetType, ID: id}
	replayed, err := queueReplays(ctx, st, log, actor, filepath.Join(before, "core.db"), target, created)
	if err != nil {
		errf("reading the erasures since the backup from %s failed: %v", before, err)
		return exitRuntime
	}
	replayed = max(replayed, 0)
	schema, err := st.SchemaVersion(ctx)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		for _, t := range signInTables {
			if _, err := tx.ExecContext(ctx, `DELETE FROM `+t); err != nil {
				return fmt.Errorf("delete %s: %w", t, err)
			}
		}
		_, err := log.AppendTx(ctx, tx, audit.Entry{Actor: actor, Action: backuprestore.ActionRestore, Target: target,
			Details: map[string]string{"via": "browser", "source": info.Source, "created_at": created.UTC().Format(time.RFC3339),
				"schema_version": strconv.Itoa(info.SchemaVersion), "schema_now": strconv.Itoa(schema), "replays": strconv.Itoa(replayed)}})
		return err
	})
	if err != nil {
		errf("the backup is in place, but ending the sessions or recording it failed: %v", err)
		return exitRuntime
	}
	if err := os.RemoveAll(staged); err != nil {
		errf("removing %s failed: %v", staged, err)
	}
	fmt.Fprintf(env.stderr, "vos-core backup restore-staged: restored the core backup of %s; the previous data is in %s (deleted after %d days)\n",
		created.UTC().Format(time.RFC3339), before, restoreproto.BeforeRestoreDays)
	fmt.Fprintln(env.stdout, replayed)
	return 0
}

// rollbackStaged puts the data from before the restore back, as
// before.json in dir names it: each entry that went to the directory
// comes back, what the restore put in its place is deleted. Without
// before.json or its directory nothing was moved, and nothing changes.
func rollbackStaged(dataDir, dir string, env recoverEnv, errf func(string, ...any)) int {
	var b restoreproto.Before
	data, err := readSmallFile(filepath.Join(dir, restoreproto.BeforeFile), restoreproto.MaxInfo)
	if errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(env.stderr, "vos-core backup restore-staged: nothing was moved; nothing to roll back")
		return 0
	}
	if err == nil {
		err = json.Unmarshal(data, &b)
	}
	if err != nil || !restoreproto.ValidBeforeDir(b.Dir) || slices.ContainsFunc(b.Existing, func(n string) bool { return !slices.Contains(coreData, n) }) {
		errf("%s is unreadable; nothing was changed", filepath.Join(dir, restoreproto.BeforeFile))
		return exitConfig
	}
	before := filepath.Join(dataDir, b.Dir)
	if fi, err := os.Lstat(before); errors.Is(err, fs.ErrNotExist) {
		fmt.Fprintln(env.stderr, "vos-core backup restore-staged: nothing was moved; nothing to roll back")
		return 0
	} else if err != nil || !fi.IsDir() {
		errf("%s is no directory; nothing was changed", before)
		return exitRuntime
	}
	discard, err := backup.MkdirPrivate(dataDir, restorePrefix)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	for _, n := range coreData {
		// Reading the erasures from the old core.db may leave a -wal or
		// -shm in before; only what was there before comes back.
		_, berr := os.Lstat(filepath.Join(before, n))
		saved := berr == nil && slices.Contains(b.Existing, n)
		if saved || !slices.Contains(b.Existing, n) {
			if err := os.Rename(filepath.Join(dataDir, n), filepath.Join(discard, n)); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errf("move the restored %s aside: %v; the data from before is in %s", n, err, before)
				return exitRuntime
			}
		}
		if saved {
			if err := os.Rename(filepath.Join(before, n), filepath.Join(dataDir, n)); err != nil {
				errf("move %s back: %v; the data from before is in %s", n, err, before)
				return exitRuntime
			}
		}
	}
	syncDirectory(dataDir)
	if err := os.RemoveAll(discard); err != nil {
		errf("deleting the restored data in %s failed: %v", discard, err)
	}
	if err := os.RemoveAll(before); err != nil {
		errf("removing %s failed: %v", before, err)
	}
	_ = os.Remove(filepath.Join(dir, restoreproto.BeforeFile))
	fmt.Fprintln(env.stderr, "vos-core backup restore-staged: the data from before the restore is back")
	return 0
}

// makeBeforeDir creates data_dir/before-restore-<time> (0700), with a
// number if it exists.
func makeBeforeDir(dataDir string, now time.Time) (string, error) {
	dir := filepath.Join(dataDir, beforeRestorePrefix+now.UTC().Format("20060102T150405Z"))
	err := os.Mkdir(dir, 0o700)
	if errors.Is(err, fs.ErrExist) {
		return backup.MkdirPrivate(dataDir, filepath.Base(dir)+"-")
	}
	return dir, err
}

// readSmallFile reads a regular file (no link) of at most limit bytes.
func readSmallFile(path string, limit int64) ([]byte, error) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, fmt.Errorf("%s is no regular file of at most %d bytes", path, limit)
	}
	return os.ReadFile(path)
}

// writePrivateJSON writes v to path (0600) and syncs it.
func writePrivateJSON(path string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// checkRestorePhase refuses the start of the server while vos-upgrade
// restore exchanges the data (inflight, phase restoring or rolling_back):
// after a power cut in that moment, data_dir may lack core.db, and the
// core would offer the first setup to anyone. vos-upgrade goes back and
// starts the core itself. In the phases starting and health it starts the
// core for its check. It returns exitConfig after a message on w, so
// systemd does not restart the core in a loop.
func checkRestorePhase(stateDir string, w io.Writer) int {
	if _, err := os.Lstat(filepath.Join(stateDir, restoreproto.BlockedFile)); err == nil {
		fmt.Fprintf(w, "vos-core: a restore of a core backup failed and so did its rollback; the data may be half exchanged.\n"+
			"Finish the rollback by hand as its log says (%s/log/), then remove %s. See docs/backup.md.\n",
			stateDir, filepath.Join(stateDir, restoreproto.BlockedFile))
		return exitConfig
	}
	if _, err := os.Lstat(filepath.Join(stateDir, updateproto.InflightFile)); err != nil {
		return 0
	}
	var st restoreproto.State
	data, err := readSmallFile(filepath.Join(stateDir, updateproto.StateFile), restoreproto.MaxRequest)
	if err == nil {
		err = json.Unmarshal(data, &st)
	}
	if err != nil || st.Phase == restoreproto.PhaseRestoring || st.Phase == restoreproto.PhaseRollingBack {
		fmt.Fprintf(w, "vos-core: a restore of a core backup is exchanging the data (%s); vos-core-restore.service starts vos-core when it is done.\n"+
			"Its state: %s. See docs/backup.md.\n", printablePhase(st.Phase), stateDir)
		return exitConfig
	}
	return 0
}

// printablePhase keeps a phase from state.json short and plain.
func printablePhase(p string) string {
	if p == "" || len(p) > 32 || strings.ContainsFunc(p, func(r rune) bool { return (r < 'a' || r > 'z') && r != '_' }) {
		return "unknown phase"
	}
	return "phase " + p
}
