package supervisor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// A snapshot is a plain local copy of a module's data that update takes
// right after the encrypted backup, before it changes anything. A failed
// update puts it back, so the old version runs again with its data
// without the identity of the backups, which never lies on the server
// (docs/supervisor.md, "Update"). It never leaves the state directory or
// the database volume of the module: no backup, export or socket answer
// carries it. update.json names it, and after a succeeded update
// rollback.json for rollbackWindow (rollback.go); a snapshot without
// either mark, or with an expired rollback.json, is orphaned and goes at
// the next update, backup create, remove or start of serve
// (removeOrphanSnapshot).
const (
	// snapshotName is modules/<id>/snapshot/, which holds volumeEntry, the
	// filtered copy of the data volume of a sqlite module.
	snapshotName = "snapshot"
	// Kinds of snapshot in update.json.
	snapshotVolume   = "volume"
	snapshotDatabase = "database"
	// A postgres module keeps its snapshot as the database
	// <name>_preupdate in its own db; during the rollback the data of the
	// new version is <name>_failed until the module runs again.
	preupdateSuffix = "_preupdate"
	failedSuffix    = "_failed"
	// maxDBName is the longest name PostgreSQL keeps (NAMEDATALEN - 1);
	// a longer one it cuts off without an error.
	maxDBName = 63
)

// errSnapshotMissing means update.json names a snapshot that is not there;
// errSnapshotDamaged one that is of no use; errSnapshotAbandoned one given
// up with update --rollback --abandon-snapshot. Only these make a
// rollback give the snapshot up; any other error leaves it for the next
// update --rollback (snapshotUnusable).
var (
	errSnapshotMissing   = errors.New("the snapshot from before the update is missing")
	errSnapshotDamaged   = errors.New("the snapshot from before the update is damaged")
	errSnapshotAbandoned = errors.New("the snapshot from before the update was abandoned with --abandon-snapshot")
)

func snapshotUnusable(err error) bool {
	return errors.Is(err, errSnapshotMissing) || errors.Is(err, errSnapshotDamaged) || errors.Is(err, errSnapshotAbandoned)
}

func snapshotDir(dir, id string) string  { return filepath.Join(moduleDir(dir, id), snapshotName) }
func snapshotFile(dir, id string) string { return filepath.Join(snapshotDir(dir, id), volumeEntry) }

// snapshotNames returns the name of the database of module id, of its
// snapshot and of the data of the new version during a rollback.
func snapshotNames(id string) (name, pre, failed string, err error) {
	if name, err = dbName(id); err != nil {
		return "", "", "", err
	}
	return checkSnapshotNames(id, name)
}

// checkSnapshotNames refuses (exit 2) a database name whose snapshot
// names PostgreSQL would cut off. dbName allows no name that long today,
// so only TestCheckSnapshotNames reaches the refusal; it stays as a safety
// net in case dbName is relaxed later: a name cut off would make the
// snapshot and the database of the module the same.
func checkSnapshotNames(id, name string) (string, string, string, error) {
	pre, failed := name+preupdateSuffix, name+failedSuffix
	for _, n := range []string{pre, failed} {
		if len(n) > maxDBName {
			return "", "", "", usagef("module %s: the snapshot of its database needs the name %s, which is longer than the %d bytes PostgreSQL allows; nothing was changed", id, n, maxDBName)
		}
	}
	return name, pre, failed, nil
}

// keepVolumeSnapshot moves the plain copy tmp of a data volume
// (backup-tmp/, the same file system) to target, snapshotFile of its
// module, and returns its size.
func keepVolumeSnapshot(tmp, target string) (int64, error) {
	if err := ensurePrivateDir(filepath.Dir(target)); err != nil {
		return 0, err
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		return 0, err
	}
	if err := os.Rename(tmp, target); err != nil {
		return 0, err
	}
	fi, err := os.Stat(target)
	if err != nil {
		return 0, err
	}
	return fi.Size(), nil
}

// removeVolumeSnapshot deletes snapshot/ of module id and reports whether
// there was one.
func removeVolumeSnapshot(dir, id string) (bool, error) {
	exists, err := existingPrivateDir(snapshotDir(dir, id))
	if err != nil || !exists {
		return false, err
	}
	return true, removeOwnDir(snapshotDir(dir, id), []string{volumeEntry})
}

// takeDatabaseSnapshot copies the database of the postgres module st to
// <name>_preupdate in its own db, owned by postgres: the role of the
// module, which owns <name>, can neither connect to it nor drop it.
// Before, the service of the module
// stops (db keeps running), marked like for a backup, so that a run cut
// off here leaves it to restartLeftStopped; it stays stopped for the
// update. On an error the partial copy goes again; the caller starts the
// module (restartIfLeftStopped).
func takeDatabaseSnapshot(ctx context.Context, env Env, log *slog.Logger, dir string, st *State) error {
	id := st.ID
	name, pre, _, err := snapshotNames(id)
	if err != nil {
		return err
	}
	cs, err := env.Docker.ComposePS(ctx, Project(id), composePath(dir, id))
	if err != nil {
		return err
	}
	if c := serviceState(cs, id); c.State != "not created" && !stoppedStates[c.State] {
		if err := ensurePrivateDir(backupTmpDir(dir)); err != nil {
			return err
		}
		if err := markStopped(dir, id, env.Now()); err != nil {
			return err
		}
		log.Info("stopping module for the snapshot", "module", id)
		if err := stopService(ctx, env, dir, id); err != nil {
			return err
		}
	}
	start := time.Now()
	// CREATE DATABASE … TEMPLATE needs the template without connections.
	err = psql(ctx, env, id, terminateSQL(name), dropDatabaseSQL(pre),
		`CREATE DATABASE "`+pre+`" TEMPLATE "`+name+`" OWNER "postgres"`,
		`REVOKE CONNECT ON DATABASE "`+pre+`" FROM PUBLIC`)
	if err != nil {
		if derr := psql(context.WithoutCancel(ctx), env, id, dropDatabaseSQL(pre)); derr != nil {
			err = errors.Join(err, fmt.Errorf("drop the partial snapshot %s: %w", pre, derr))
		}
		return err
	}
	log.Info("snapshot taken", "module", id, "kind", snapshotDatabase, "duration", time.Since(start).Round(time.Millisecond).String())
	return nil
}

// terminateSQL ends every session on database name but its own.
func terminateSQL(name string) string {
	return `SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname = '` + name + `' AND pid <> pg_backend_pid()`
}

// dropDatabaseSQL drops database name if it exists, even with sessions on it.
func dropDatabaseSQL(name string) string {
	return `DROP DATABASE IF EXISTS "` + name + `" WITH (FORCE)`
}

func renameDatabaseSQL(from, to string) string {
	return `ALTER DATABASE "` + from + `" RENAME TO "` + to + `"`
}

// ownModuleDatabaseSQL gives database name back to the role of the
// module, which has the same name; the objects in it it owns anyway.
func ownModuleDatabaseSQL(name string) string {
	return `ALTER DATABASE "` + name + `" OWNER TO "` + name + `"`
}

// pgDatabases reports which of names exist in the db of module id. The
// names come from dbName, so they need no quoting beyond the literal.
func pgDatabases(ctx context.Context, env Env, id string, names ...string) (map[string]bool, error) {
	var out bytes.Buffer
	sql := `SELECT datname FROM pg_database WHERE datname IN ('` + strings.Join(names, `', '`) + `')`
	if err := env.Docker.Exec(ctx, DBContainer(id), nil, nil, &limitedWriter{w: &out, n: 4096}, psqlTimeout,
		"psql", "-X", "-q", "-A", "-t", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "postgres", "-c", sql); err != nil {
		return nil, withStderr(fmt.Errorf("psql: %w", err), err)
	}
	found := map[string]bool{}
	for _, line := range strings.Split(out.String(), "\n") {
		if n := strings.TrimSpace(line); slices.Contains(names, n) {
			found[n] = true
		}
	}
	return found, nil
}

// limitedWriter keeps at most n bytes and drops the rest.
type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	k := min(len(p), l.n)
	if k > 0 {
		if _, err := l.w.Write(p[:k]); err != nil {
			return 0, err
		}
		l.n -= k
	}
	return len(p), nil
}

// waitDBReady waits like start until the db of module id runs and is
// healthy.
func waitDBReady(ctx context.Context, env Env, dir, id string) error {
	deadline := time.Now().Add(orDefault(env.WaitTimeout, defaultWait))
	for {
		err := dbReady(ctx, env, dir, id)
		var nr *dbNotReadyError
		if err == nil || !errors.As(err, &nr) || time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(orDefault(env.PollInterval, defaultPoll)):
		}
	}
}

// restoreSnapshot puts the snapshot mk names back into the module of st,
// whose containers compose down removed; the volumes are there.
func restoreSnapshot(ctx context.Context, env Env, dir string, st *State, mk *updateMarker) error {
	switch {
	case mk.Snapshot == snapshotVolume && mk.Database == "sqlite":
		return restoreVolumeSnapshot(ctx, env, dir, st, mk.SnapshotSHA256)
	case mk.Snapshot == snapshotDatabase && mk.Database == "postgres":
		return restoreDatabaseSnapshot(ctx, env, dir, st.ID)
	}
	return fmt.Errorf("%w: update.json names a snapshot of kind %q for a module with database %q", errSnapshotDamaged, mk.Snapshot, mk.Database)
}

// restoreVolumeSnapshot checks snapshot/volume.tar of module st against
// want, its SHA-256 in update.json, and replaces the data volume with it
// like restore does with a backup: through filterVolume again.
func restoreVolumeSnapshot(ctx context.Context, env Env, dir string, st *State, want string) error {
	path := snapshotFile(dir, st.ID)
	if err := checkSnapshotSum(path, want); err != nil {
		return err
	}
	return replaceVolume(ctx, env, dir, st, func(container string) error {
		f, err := os.Open(path)
		if err != nil {
			return err
		}
		defer f.Close()
		h := sha256.New()
		if err := copyIntoVolume(ctx, env.Docker, container, io.TeeReader(f, h)); err != nil {
			return err
		}
		if _, err := io.Copy(h, f); err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != want {
			return fmt.Errorf("%w: it changed while it was restored", errSnapshotDamaged)
		}
		return nil
	})
}

// checkSnapshotSum compares the SHA-256 of the regular file path with want.
func checkSnapshotSum(path, want string) error {
	if want == "" {
		return fmt.Errorf("%w: update.json holds no checksum of it", errSnapshotDamaged)
	}
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return errSnapshotMissing
	}
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return fmt.Errorf("%w: it is not a regular file", errSnapshotDamaged)
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return fmt.Errorf("%w: its checksum differs from the one in update.json", errSnapshotDamaged)
	}
	return nil
}

// restoreDatabaseSnapshot starts the db of module id and makes
// <name>_preupdate its database again: <name> becomes <name>_failed,
// then <name>_preupdate becomes <name> and goes back to the role of the
// module (takeDatabaseSnapshot gave it to postgres). Before each step it looks which
// databases exist, so update --rollback continues a run cut off anywhere.
// <name>_failed stays until the module runs (dropSnapshot): until then
// <name>_preupdate missing is no sign of a lost snapshot.
func restoreDatabaseSnapshot(ctx context.Context, env Env, dir, id string) error {
	name, pre, failed, err := snapshotNames(id)
	if err != nil {
		return err
	}
	if err := env.Docker.ComposeUpService(ctx, Project(id), composePath(dir, id), dbService); err != nil {
		return fmt.Errorf("its database did not start: %w", err)
	}
	if err := waitDBReady(ctx, env, dir, id); err != nil {
		return err
	}
	have, err := pgDatabases(ctx, env, id, name, pre, failed)
	if err != nil {
		return err
	}
	switch {
	case !have[pre] && have[name] && have[failed]:
		// An earlier run swapped them already, maybe cut off before the owner.
		return psql(ctx, env, id, ownModuleDatabaseSQL(name))
	case !have[pre]:
		return errSnapshotMissing
	}
	if have[name] {
		var stmts []string
		if have[failed] {
			// Left by an earlier rollback that was given up.
			stmts = append(stmts, dropDatabaseSQL(failed))
		}
		stmts = append(stmts, terminateSQL(name), renameDatabaseSQL(name, failed))
		if err := psql(ctx, env, id, stmts...); err != nil {
			return err
		}
		if have, err = pgDatabases(ctx, env, id, name, pre, failed); err != nil {
			return err
		}
	}
	if have[name] || !have[pre] {
		return fmt.Errorf("the databases %s and %s are not as the rollback expects them", name, pre)
	}
	return psql(ctx, env, id, terminateSQL(pre), renameDatabaseSQL(pre, name), ownModuleDatabaseSQL(name))
}

// dropSnapshot deletes the snapshot of module id with database kind: the
// file of a sqlite module; <name>_preupdate and <name>_failed of a
// postgres module, whose db must run. A postgres snapshot goes only while
// <name> exists; is <name> missing after a rollback cut off between its
// renames, <name>_failed becomes <name> again first. It reports whether
// there was anything to delete.
func dropSnapshot(ctx context.Context, env Env, dir, id, kind string) (bool, error) {
	removed, err := removeVolumeSnapshot(dir, id)
	if err != nil || kind != "postgres" {
		return removed, err
	}
	name, pre, failed, err := snapshotNames(id)
	if err != nil {
		return removed, err
	}
	have, err := pgDatabases(ctx, env, id, name, pre, failed)
	if err != nil {
		return removed, err
	}
	if !have[pre] && !have[failed] {
		return removed, nil
	}
	if !have[name] {
		if !have[failed] {
			return removed, fmt.Errorf("its database %s is missing, so the snapshot %s stays", name, pre)
		}
		if err := psql(ctx, env, id, renameDatabaseSQL(failed, name)); err != nil {
			return removed, err
		}
		have[failed] = false
	}
	var stmts []string
	for _, n := range []string{pre, failed} {
		if have[n] {
			stmts = append(stmts, dropDatabaseSQL(n))
		}
	}
	if len(stmts) == 0 {
		return removed, nil
	}
	return true, psql(ctx, env, id, stmts...)
}

// removeOrphanSnapshot deletes the snapshot of module st if no update.json
// stands for it and no rollback.json that has not expired: an update cut
// off between snapshot and mark, one whose deletion failed, or the way
// back of a succeeded update after rollbackWindow, whose rollback.json
// goes as well. force deletes the way back even before it expired (the
// next update replaces it, remove takes the module). A postgres snapshot
// only while db runs; until then rollback.json stays too. Failures go to
// the log only: the next run tries again, and an update replaces the
// snapshot anyway. The caller holds the lock.
func removeOrphanSnapshot(ctx context.Context, env Env, log *slog.Logger, dir string, st *State, force bool) {
	if mk, err := readUpdateMarker(dir, st.ID); err != nil || mk != nil {
		return
	}
	if !force && keptRollback(dir, st.ID, env.Now()) {
		return
	}
	kind := ""
	if st.Database == "postgres" {
		if dbReady(ctx, env, dir, st.ID) == nil {
			kind = "postgres"
		}
	}
	removed, err := dropSnapshot(ctx, env, dir, st.ID, kind)
	switch {
	case err != nil:
		log.Warn("deleting the orphaned snapshot of the module failed", "module", st.ID, "err", err)
		return
	case removed:
		log.Info("orphaned snapshot of the module deleted", "module", st.ID)
	}
	if st.Database == "postgres" && kind == "" {
		return
	}
	dropRollbackMarker(dir, st.ID, log)
}

// dropRollbackMarker deletes rollback.json of module id, if there is one.
func dropRollbackMarker(dir, id string, log *slog.Logger) {
	if _, err := os.Lstat(rollbackMarkerPath(dir, id)); errors.Is(err, os.ErrNotExist) {
		return
	}
	if err := removeRollbackMarker(dir, id); err != nil {
		log.Warn("deleting the mark of the way back of the last update failed", "module", id, "err", err)
		return
	}
	log.Info("the way back of the last update is gone", "module", id)
}

// removeExpiredSnapshots runs removeOrphanSnapshot at the start of serve
// for every module with a snapshot/ or a rollback.json; a snapshot/
// without state.json goes unless update.json names it. postgres
// snapshots without either file wait for the next backup run.
func removeExpiredSnapshots(ctx context.Context, env Env, dir string, log *slog.Logger) {
	var found []string
	for _, name := range []string{snapshotName, rollbackMarkerName} {
		m, err := filepath.Glob(filepath.Join(modulesDir(dir), "*", name))
		if err == nil {
			found = append(found, m...)
		}
	}
	if len(found) == 0 {
		return
	}
	unlock, err := lock(dir)
	if err != nil {
		log.Warn("deleting orphaned snapshots skipped; the next backup run deletes them", "err", err)
		return
	}
	defer func() {
		if err := unlock(); err != nil {
			log.Error("remove lock", "err", err)
		}
	}()
	seen := map[string]bool{}
	for _, p := range found {
		id := filepath.Base(filepath.Dir(p))
		if !manifest.ValidID(id) || seen[id] {
			continue
		}
		seen[id] = true
		st, err := readState(moduleDir(dir, id))
		if err != nil {
			continue
		}
		if st != nil {
			removeOrphanSnapshot(ctx, env, log, dir, st, false)
			continue
		}
		mk, err := readUpdateMarker(dir, id)
		if err != nil || mk != nil {
			continue
		}
		if _, err := removeVolumeSnapshot(dir, id); err != nil {
			log.Warn("deleting the orphaned snapshot of the module failed", "module", id, "err", err)
			continue
		}
		log.Info("orphaned snapshot of the module deleted", "module", id)
	}
}
