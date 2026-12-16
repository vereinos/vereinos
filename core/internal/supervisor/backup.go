package supervisor

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/version"
)

const (
	// exitCorrupt is the exit code for a damaged backup.
	exitCorrupt = 3

	// backupTmpName is the private directory for the plain dump or volume
	// copy while it is encrypted; neither stays, but update moves the
	// volume copy to its snapshot.
	backupTmpName = "backup-tmp"
	// dumpEntry is the name of the pg_dump file in a module backup.
	dumpEntry = "database.pgdump"

	dumpTimeout = 30 * time.Minute
	psqlTimeout = 2 * time.Minute
)

func backupTmpDir(dir string) string { return filepath.Join(dir, backupTmpName) }

// backupCmd is `vos-supervisor backup create|verify|restore`.
func backupCmd(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	if len(args) == 0 {
		return usagef("backup: create, verify or restore expected, e.g. vos-supervisor backup create <id>")
	}
	switch args[0] {
	case "create":
		return backupCreate(ctx, args[1:], env, log)
	case "verify":
		return backupVerify(args[1:], env)
	case "restore":
		return backupRestore(ctx, args[1:], env, log)
	case "-h", "--help", "help":
		return flag.ErrHelp
	}
	return usagef("backup: unknown command %q; create, verify or restore expected", args[0])
}

// fromBackup turns the usage errors of package backup into those of the
// supervisor (exit 2); ErrCorrupt stays as it is (exit 3).
func fromBackup(err error) error {
	if errors.Is(err, backup.ErrUsage) || errors.Is(err, backup.ErrWrongIdentity) {
		return &usageError{msg: err.Error()}
	}
	return err
}

func backupCreate(ctx context.Context, args []string, env Env, log *slog.Logger) error {
	fs := newFlags("backup create")
	all := fs.Bool("all", false, "every installed module with a database of its own")
	outFlag := fs.String("out-dir", "", "backup directory")
	keepDays := fs.Int("keep-days", backup.DefaultKeepDays, "delete backups older than this many days")
	recipients := fs.String("recipients", backup.DefaultRecipients, "recipients file")
	dirFlag := fs.String("dir", "", "state directory")
	ids, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	var id string
	if *all {
		if len(ids) > 0 {
			return usagef("backup create: either --all or one module ID, not both")
		}
	} else if id, err = oneID(fs, ids); err != nil {
		return err
	}
	if *keepDays < 1 || *keepDays > backup.MaxKeepDays {
		return usagef("backup create: --keep-days must be between 1 and %d", backup.MaxKeepDays)
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	return createBackups(ctx, env, log, dir, id, *all, backupOptions{outDir: *outFlag, keepDays: *keepDays,
		recipients: *recipients, paths: env.Stdout})
}

// backupOptions are the options of backup create; a job of serve takes
// the defaults.
type backupOptions struct {
	outDir, recipients string
	keepDays           int
	// paths gets the path of every new backup, one per line; nil for none.
	paths io.Writer
}

// createBackups backs up module id, or with all every module, into the
// state directory dir; backup create and the jobs of serve share it. It
// writes to stdout only what o.paths is.
func createBackups(ctx context.Context, env Env, log *slog.Logger, dir, id string, all bool, o backupOptions) error {
	// Recipients and backup directory are checked once, before any module.
	t, err := newBackupTarget(dir, o.outDir, o.recipients, env)
	if err != nil {
		if !all {
			if outDir, derr := backup.OutDir(o.outDir, env.Getenv, backup.DefaultModulesDir); derr == nil && backup.CheckDir(outDir, os.Getuid()) == nil {
				markRun(ctx, env, log, outDir, id, err)
			}
		}
		return err
	}
	t.keepDays, t.paths = o.keepDays, o.paths
	if all {
		return backupAll(ctx, env, log, t)
	}
	err = backupModule(ctx, env, log, t, id, withCode(CodeNotInstalled, usagef("module %s is not installed (installed modules: vos-supervisor list)", id)))
	if jobCode(ctx, err) != CodeNotInstalled {
		markRun(ctx, env, log, t.outDir, id, err)
	}
	return err
}

// markRun writes the run marker of module id into outDir (docs/backup.md,
// "Laufmarker"): ok for err nil, else failed with the code a job would
// report. A marker that cannot be written is logged; it never fails the
// backup.
func markRun(ctx context.Context, env Env, log *slog.Logger, outDir, id string, err error) {
	run := backup.OKRun(env.Now())
	if err != nil {
		run = backup.FailedRun(env.Now(), jobCode(ctx, err))
	}
	if werr := backup.WriteRun(outDir, backup.ModuleKind(id), run); werr != nil {
		log.Warn("writing the run marker failed", "module", id, "err", werr)
	}
}

// backupTarget is what every module backup of one run shares.
type backupTarget struct {
	dir, outDir string
	recipients  []age.Recipient
	keepDays    int
	// rotated: outDir is the directory create uses without --out-dir, so
	// the nightly run deletes old backups there.
	rotated bool
	// paths gets the path of every new backup; nil for none.
	paths io.Writer
}

// newBackupTarget reads the recipients file and checks the backup
// directory (exit 2 if either is wrong; a job without a key pair fails
// with no_recipients, one that may not read the file with
// recipients_unreadable).
func newBackupTarget(dir, outFlag, recipients string, env Env) (backupTarget, error) {
	rs, err := backup.ReadRecipients(recipients)
	if errors.Is(err, backup.ErrNoRecipients) {
		return backupTarget{}, withCode(CodeNoRecipients, fromBackup(err))
	}
	if errors.Is(err, fs.ErrPermission) {
		return backupTarget{}, withCode(CodeRecipientsUnreadable, fromBackup(err))
	}
	if err != nil {
		return backupTarget{}, fromBackup(err)
	}
	outDir, err := backup.OutDir(outFlag, env.Getenv, backup.DefaultModulesDir)
	if err == nil {
		err = backup.CheckDir(outDir, os.Getuid())
	}
	if err != nil {
		return backupTarget{}, fromBackup(err)
	}
	def, err := backup.OutDir("", env.Getenv, backup.DefaultModulesDir)
	return backupTarget{dir: dir, outDir: outDir, recipients: rs, rotated: err == nil && def == outDir}, nil
}

// errModuleGone is the "not installed" error of backupAll: the module was
// removed after the list was read.
var errModuleGone = errors.New("module removed meanwhile")

// backupAll backs up every installed module with a database of its own,
// one after the other, each like backup create <id>; sqlite modules also
// when they are stopped. Modules without a database of their own and
// postgres modules with a stopped db are skipped; a failure does not stop
// the others but ends with exit 1.
func backupAll(ctx context.Context, env Env, log *slog.Logger, t backupTarget) error {
	var mods []State
	for _, d := range []string{t.dir, modulesDir(t.dir)} {
		if exists, err := existingPrivateDir(d); err != nil || !exists {
			if err == nil {
				fmt.Fprintln(env.Stderr, "vos-supervisor: no modules installed, nothing to back up")
			}
			return err
		}
	}
	entries, err := os.ReadDir(modulesDir(t.dir))
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	var failed []string
	for _, e := range entries {
		if !e.IsDir() || !manifest.ValidID(e.Name()) {
			continue
		}
		st, err := readState(moduleDir(t.dir, e.Name()))
		if err != nil {
			log.Error("module backup failed", "module", e.Name(), "err", err)
			failed = append(failed, e.Name())
			continue
		}
		if st != nil {
			mods = append(mods, *st)
		}
	}
	if len(mods) == 0 && len(failed) == 0 {
		fmt.Fprintln(env.Stderr, "vos-supervisor: no modules installed, nothing to back up")
		return nil
	}
	done, skipped := 0, 0
	for _, st := range mods {
		id := st.ID
		if st.Database != "postgres" {
			// state.json names postgres only; the kind of the others is in
			// the stored module.json.
			db, err := storedDatabase(t.dir, id)
			switch {
			case err != nil:
				log.Warn("stored module.json unreadable, so the kind of database is unknown; skipped", "module", id, "err", err)
			case db == "":
				log.Info("module has no database of its own, skipped", "module", id)
			case db != "sqlite":
				log.Warn("backups of this kind of database are not supported yet, skipped", "module", id, "database", db)
			}
			if err != nil || db != "sqlite" {
				skipped++
				continue
			}
		}
		err := backupModule(ctx, env, log, t, id, errModuleGone)
		var nr *dbNotReadyError
		switch {
		case err == nil:
			markRun(ctx, env, log, t.outDir, id, nil)
			done++
		case errors.As(err, &nr) && nr.db.State != "running":
			log.Warn("db not running, skipped; older backups kept", "module", id, "db", nr.db.State)
			skipped++
		case errors.Is(err, errModuleGone):
			log.Info("module removed meanwhile, skipped", "module", id)
			skipped++
		default:
			log.Error("module backup failed", "module", id, "err", err)
			markRun(ctx, env, log, t.outDir, id, err)
			failed = append(failed, id)
		}
	}
	summary := fmt.Sprintf("backed up %d, skipped %d, failed: ", done, skipped)
	if len(failed) > 0 {
		return errors.New(summary + strings.Join(failed, ", "))
	}
	fmt.Fprintf(env.Stderr, "vos-supervisor: %snone\n", summary)
	return nil
}

// storedDatabase returns the database of the module.json install stored.
func storedDatabase(dir, id string) (string, error) {
	raw, err := os.ReadFile(manifestPath(dir, id))
	if err != nil {
		return "", err
	}
	m, _, err := manifest.ParseInstalled(raw)
	if err != nil {
		return "", errors.New("it does not validate")
	}
	return m.Database, nil
}

// backupModule backs up module id into t.outDir, prints the path of the
// new file to t.paths and deletes its old backups. notInstalled is the
// error if id is not installed.
func backupModule(ctx context.Context, env Env, log *slog.Logger, t backupTarget, id string, notInstalled error) (err error) {
	exists, unlock, err := lockModule(t.dir, id)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	if err := removeStaleDumps(t.dir); err != nil {
		return err
	}
	st, kind, err := backupState(t.dir, id, exists, notInstalled)
	if err != nil {
		return err
	}
	// The containers may be of either version until update --rollback.
	if err := refuseWhileUpdating(t.dir, id); err != nil {
		return err
	}
	// A failed start does not hold up the backup; the run still fails.
	rerr := restartIfLeftStopped(ctx, env, log, t.dir, id)
	removeOrphanSnapshot(ctx, env, log, t.dir, st, false)
	if kind == "sqlite" {
		res, _, err := backupVolume(ctx, env, log, t, st, startAfterCopy, "")
		if res.Path == "" {
			return errors.Join(rerr, err)
		}
		return errors.Join(rerr, err, rotate(env, log, t, id, res))
	}
	res, err := dumpDatabase(ctx, env, log, t, st)
	if err != nil {
		return errors.Join(rerr, err)
	}
	return errors.Join(rerr, rotate(env, log, t, id, res))
}

// dumpDatabase writes a backup of the PostgreSQL database of module st
// into t.outDir; its db must run. The caller holds the lock and rotates.
func dumpDatabase(ctx context.Context, env Env, log *slog.Logger, t backupTarget, st *State) (res backup.Result, err error) {
	id := st.ID
	name, err := dbName(id)
	if err != nil {
		return backup.Result{}, err
	}
	if err := dbReady(ctx, env, t.dir, id); err != nil {
		return backup.Result{}, err
	}

	tmp := backupTmpDir(t.dir)
	if err := ensurePrivateDir(tmp); err != nil {
		return backup.Result{}, err
	}
	f, err := os.CreateTemp(tmp, "dump-*")
	if err != nil {
		return backup.Result{}, fmt.Errorf("backup: %w", err)
	}
	defer func() {
		_ = f.Close()
		if rerr := os.Remove(f.Name()); rerr != nil && !errors.Is(rerr, os.ErrNotExist) {
			err = errors.Join(err, fmt.Errorf("remove the plain dump %s: %w", f.Name(), rerr))
		}
	}()

	start := time.Now()
	createdAt := env.Now()
	log.Info("dumping module database", "module", id)
	// Peer authentication at the socket inside the container: docker exec
	// runs as the postgres user of the image, no password is needed.
	if err := env.Docker.Exec(ctx, DBContainer(id), nil, nil, f, dumpTimeout, "pg_dump", "--format=custom", "-U", "postgres", "-d", name); err != nil {
		return backup.Result{}, withStderr(fmt.Errorf("module %s: pg_dump failed: %w", id, err), err)
	}
	if err := f.Close(); err != nil {
		return backup.Result{}, fmt.Errorf("backup: %w", err)
	}
	m := backup.Manifest{Kind: backup.ModuleKind(id), CreatedAt: createdAt, Program: version.Version,
		ID: id, Version: st.Version, Digest: st.Digest, PostgresDigest: postgresDigest}
	res, err = backup.Create(t.outDir, t.recipients, m, []backup.Entry{{Name: dumpEntry, Path: f.Name()}})
	if err != nil {
		return backup.Result{}, fromBackup(err)
	}
	log.Info("backup written", "module", id, "file", filepath.Base(res.Path), "size", res.Size,
		"duration", time.Since(start).Round(time.Millisecond).String())
	return res, nil
}

// rotate prints the path of the new backup res of module id to t.paths
// and deletes the module's old backups.
func rotate(env Env, log *slog.Logger, t backupTarget, id string, res backup.Result) error {
	if t.paths != nil {
		fmt.Fprintln(t.paths, res.Path)
	}
	removed, err := backup.Rotate(t.outDir, backup.ModuleKind(id), env.Now(), t.keepDays)
	if len(removed) > 0 {
		log.Info("old backups deleted", "module", id, "deleted_old", len(removed))
	}
	if err != nil {
		return fmt.Errorf("the backup is complete, but deleting old backups failed: %w", err)
	}
	return nil
}

// withStderr adds the end of the command's stderr to err; only for
// commands whose messages carry no data (pg_dump, psql with our own
// statements), never for pg_restore.
func withStderr(err, cause error) error {
	var ee *ExecError
	if errors.As(cause, &ee) && ee.Stderr != "" {
		return fmt.Errorf("%w: %s", err, ee.Stderr)
	}
	return err
}

// backupState returns the state of module id and the kind of its
// database, "postgres" or "sqlite"; a module without a database of its
// own is refused (exit 2). notInstalled is the error if it is not
// installed at all.
func backupState(dir, id string, exists bool, notInstalled error) (*State, string, error) {
	var st *State
	var err error
	if exists {
		if st, err = readState(moduleDir(dir, id)); err != nil {
			return nil, "", err
		}
	}
	if st == nil {
		return nil, "", notInstalled
	}
	if st.Database == "postgres" {
		return st, st.Database, nil
	}
	// state.json names postgres only; the kind of the others is in the
	// stored module.json.
	db, err := storedDatabase(dir, id)
	switch {
	case err != nil:
		return nil, "", fmt.Errorf("module %s: the stored module.json is unreadable, so the kind of its database is unknown: %w", id, err)
	case db == "sqlite":
		return st, db, nil
	case db == "":
		return nil, "", usagef("module %s has no database of its own; backups of such modules are not supported yet", id)
	}
	return nil, "", usagef("module %s keeps its data in a %s database; backups of such modules are not supported yet", id, db)
}

// dbNotReadyError means the db container of a module does not run or is
// not healthy.
type dbNotReadyError struct {
	id string
	db Container
}

func (e *dbNotReadyError) Error() string {
	return fmt.Sprintf("module %s: its database is not ready (%s); start the module first: vos-supervisor start %s", e.id, describe(e.db), e.id)
}

// dbReady requires the db container of module id to run and be healthy.
func dbReady(ctx context.Context, env Env, dir, id string) error {
	cs, err := env.Docker.ComposePS(ctx, Project(id), composePath(dir, id))
	if err != nil {
		return err
	}
	if db := serviceState(cs, dbService); db.State != "running" || db.Health != "healthy" {
		return &dbNotReadyError{id: id, db: db}
	}
	return nil
}

// parseWithFile parses flags that may come before or after the one
// positional argument, a backup file.
func parseWithFile(fs *flag.FlagSet, args []string) (string, error) {
	files, err := parseArgs(fs, args)
	if err != nil {
		return "", err
	}
	if len(files) != 1 {
		return "", usagef("%s: exactly one backup file expected, e.g. vos-supervisor %s <file>", fs.Name(), fs.Name())
	}
	info, err := os.Stat(files[0])
	if err != nil {
		return "", usagef("%s: %v", fs.Name(), err)
	}
	if !info.Mode().IsRegular() {
		return "", usagef("%s: %s is not a regular file", fs.Name(), files[0])
	}
	return filepath.Abs(files[0])
}

func backupVerify(args []string, env Env) error {
	fs := newFlags("backup verify")
	identity := fs.String("identity", "", "identity file, or - for stdin")
	path, err := parseWithFile(fs, args)
	if err != nil {
		return err
	}
	present, err := backup.SumFile(path)
	if err != nil {
		return err
	}
	if *identity == "" {
		if !present {
			return usagef("there is no %s%s, so nothing was checked; pass --identity to decrypt and check the content", filepath.Base(path), backup.SumSuffix)
		}
		fmt.Fprintf(env.Stdout, "checksum ok: %s (content not checked; pass --identity to decrypt and check it)\n", filepath.Base(path))
		return nil
	}
	ids, err := backup.ReadIdentityFile(*identity, env.Stdin)
	if err != nil {
		return fromBackup(err)
	}
	var module bool
	m, sums, err := backup.ReadFile(path, ids, backup.Handler{
		Manifest: func(m backup.Manifest) error {
			_, module = backup.ModuleID(m.Kind)
			return nil
		},
		Entry: func(n string, _ int64, r io.Reader) error {
			if module && n == volumeEntry {
				_, err := filterVolume(r, nil, tarFromBackup)
				return err
			}
			return nil
		},
	})
	if err != nil {
		return fromBackup(err)
	}
	line := fmt.Sprintf("backup intact: %s, kind %s, created %s by %s, %d file(s)", filepath.Base(path), m.Kind,
		m.CreatedAt.UTC().Format(time.RFC3339), m.Program, len(sums)-1)
	if m.ID != "" {
		line += fmt.Sprintf(", module %s %s", m.ID, m.Version)
	} else {
		line += "; check the database copy with vos-core backup verify"
	}
	fmt.Fprintln(env.Stdout, line)
	return nil
}

func backupRestore(ctx context.Context, args []string, env Env, log *slog.Logger) (err error) {
	fs := newFlags("backup restore")
	identity := fs.String("identity", "", "identity file, or - for stdin")
	yes := fs.Bool("yes", false, "do not ask before replacing the data")
	dirFlag := fs.String("dir", "", "state directory")
	outFlag := fs.String("out-dir", "", "backup directory for the backup of the current data (sqlite modules)")
	recipients := fs.String("recipients", backup.DefaultRecipients, "recipients file for the backup of the current data (sqlite modules)")
	path, err := parseWithFile(fs, args)
	if err != nil {
		return err
	}
	if *identity == "" {
		return usagef("backup restore: --identity <file> (or - for stdin) is required: restoring decrypts the backup")
	}
	if *identity == "-" && !*yes {
		return usagef("backup restore: with --identity - stdin carries the identity and cannot confirm; pass --yes")
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	if _, err := backup.SumFile(path); err != nil {
		return err
	}
	ids, err := backup.ReadIdentityFile(*identity, env.Stdin)
	if err != nil {
		return fromBackup(err)
	}
	m, err := readManifest(path, ids)
	if err != nil {
		return fromBackup(err)
	}
	id, ok := backup.ModuleID(m.Kind)
	if !ok {
		return usagef("backup restore: this is a backup of the core; restore it with vos-core backup restore")
	}
	if !*yes {
		if err := confirmRestore(id, m, env); err != nil {
			return err
		}
	}

	exists, unlock, err := lockModule(dir, id)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	if err := removeStaleDumps(dir); err != nil {
		return err
	}
	st, kind, err := backupState(dir, id, exists,
		usagef("module %s is not installed; install version %s first: vos-supervisor install --manifest <module.json of %s %s>, then restore", id, m.Version, id, m.Version))
	if err != nil {
		return err
	}
	// A rolled back update allows only the backup from before it; one cut
	// off needs update --rollback first.
	mk, err := readUpdateMarker(dir, id)
	if err != nil {
		return err
	}
	if mk != nil && !mk.restorePending() {
		return refuseWhileUpdating(dir, id)
	}
	if mk != nil {
		if err := checkPendingRestore(mk, path, m.CreatedAt); err != nil {
			return err
		}
	}
	var t backupTarget
	if kind == "sqlite" {
		// Before any change: the restore backs up the current data first.
		if t, err = newBackupTarget(dir, *outFlag, *recipients, env); err != nil {
			return err
		}
	}
	switch c, cerr := compareVersions(st.Version, m.Version); {
	case cerr != nil:
		return usagef("backup restore: %v", cerr)
	case c < 0:
		return usagef("module %s %s is installed, but the backup is of the newer version %s; install %s first: vos-supervisor remove %s (keeps the data), then vos-supervisor install --manifest <module.json of %s %s>", id, st.Version, m.Version, m.Version, id, id, m.Version)
	case c > 0:
		log.Warn("the backup is of an older version of the module; the module migrates its data forward when it starts", "module", id, "backup_version", m.Version, "installed_version", st.Version)
	}
	if kind == "sqlite" {
		if err := restoreVolume(ctx, env, log, t, st, path, ids, m, mk); err != nil {
			return err
		}
		return clearPendingRestore(dir, id, mk)
	}
	name, err := dbName(id)
	if err != nil {
		return err
	}

	log.Info("checking backup", "module", id, "file", filepath.Base(path))
	_, sums, err := backup.ReadFile(path, ids, backup.Handler{Entry: checkModuleEntry(id, kind)})
	if err != nil {
		return fromBackup(err)
	}
	want, ok := sums[dumpEntry]
	if !ok {
		return fmt.Errorf("%w: the backup holds no database dump", backup.ErrCorrupt)
	}
	password, err := modulePassword(dir, id)
	if err != nil {
		return err
	}
	if err := dbReady(ctx, env, dir, id); err != nil {
		return err
	}

	project, file := Project(id), composePath(dir, id)
	log.Info("stopping module for the restore", "module", id)
	if err := env.Docker.ComposeStopService(ctx, project, file, id); err != nil {
		return err
	}
	start := time.Now()
	if err := restoreDatabase(ctx, env, id, name, password, path, ids, want); err != nil {
		// Cleanup runs even if ctx ended (SIGTERM), with its own time limits.
		cctx := context.WithoutCancel(ctx)
		cleanup := psql(cctx, env, id, `DROP DATABASE IF EXISTS "`+name+`_restore"`)
		if cleanup != nil {
			cleanup = fmt.Errorf("drop the half restored database %s_restore: %w", name, cleanup)
		}
		failed := fmt.Errorf("restore of module %s failed; its database is unchanged: %w", id, err)
		if mk != nil {
			// The unchanged database may hold data of the rolled back
			// version: the old one must not run on it.
			return errors.Join(fmt.Errorf("%w. The module stays stopped until the backup from before the update is restored: %s", failed, mk.restoreCommand()), cleanup)
		}
		return errors.Join(failed, cleanup, startModule(cctx, env, dir, st))
	}
	if err := markRestored(dir, id, m.CreatedAt); err != nil {
		return markedRestored(id, "run the same restore again", err)
	}
	if err := startModule(ctx, env, dir, st); err != nil {
		return fmt.Errorf("the database of module %s is restored, but the module did not start: %w", id, err)
	}
	created := m.CreatedAt.UTC().Format(time.RFC3339)
	log.Info("module restored", "module", id, "file", filepath.Base(path), "duration", time.Since(start).Round(time.Millisecond).String())
	fmt.Fprintf(env.Stdout, "Module %s restored from the backup of %s; it is running.\n", id, created)
	fmt.Fprintf(env.Stdout, "Everything changed or deleted in the module after %s is missing. Delete again what was deleted since then (docs/backup.md).\n", created)
	return clearPendingRestore(dir, id, mk)
}

// readManifest decrypts the backup at path as far as its manifest.
func readManifest(path string, ids []age.Identity) (backup.Manifest, error) {
	f, err := os.Open(path)
	if err != nil {
		return backup.Manifest{}, err
	}
	defer f.Close()
	return backup.ReadManifest(f, ids)
}

// restoreDatabase restores the dump into a new database <name>_restore
// and swaps it with <name> only once pg_restore succeeded and the backup
// was read to its end with the checksum want of the dump. The module must
// be stopped. On error <name> is unchanged; the caller drops
// <name>_restore.
func restoreDatabase(ctx context.Context, env Env, id, name, password, path string, ids []age.Identity, want string) error {
	restoreDB, oldDB := name+"_restore", name+"_old"
	if err := psql(ctx, env, id,
		`DROP DATABASE IF EXISTS "`+restoreDB+`"`,
		`CREATE DATABASE "`+restoreDB+`" OWNER "`+name+`"`,
		`REVOKE CONNECT ON DATABASE "`+restoreDB+`" FROM PUBLIC`); err != nil {
		return err
	}
	_, _, err := backup.ReadFile(path, ids, backup.Handler{Entry: func(n string, _ int64, r io.Reader) error {
		h := sha256.New()
		in := io.TeeReader(r, h)
		// Logged in as the module role over TCP, not as postgres with
		// --role: SET ROLE is no boundary, a crafted dump could RESET ROLE
		// and run COPY … PROGRAM as superuser. The password goes only into
		// the environment, never into argv.
		if err := env.Docker.Exec(ctx, DBContainer(id), []string{"PGPASSWORD=" + password}, in, io.Discard, dumpTimeout,
			"pg_restore", "--single-transaction", "--exit-on-error", "--no-password",
			"-h", "127.0.0.1", "-p", "5432", "-U", name, "-d", restoreDB); err != nil {
			// Not the messages of pg_restore: they may quote rows.
			return fmt.Errorf("pg_restore failed (%w); the log of the database tells why: docker logs %s", unwrapExec(err), DBContainer(id))
		}
		if _, err := io.Copy(h, r); err != nil {
			return err
		}
		if hex.EncodeToString(h.Sum(nil)) != want {
			return fmt.Errorf("%w: the backup changed while it was restored", backup.ErrCorrupt)
		}
		return nil
	}})
	if err != nil {
		return err
	}
	// One transaction: either both names change or none.
	if err := psql(ctx, env, id,
		`DROP DATABASE IF EXISTS "`+oldDB+`"`,
		`ALTER DATABASE "`+name+`" RENAME TO "`+oldDB+`"; ALTER DATABASE "`+restoreDB+`" RENAME TO "`+name+`"`); err != nil {
		return err
	}
	if err := psql(ctx, env, id, `DROP DATABASE "`+oldDB+`"`); err != nil {
		// The restore itself is done; the old data must not stay unnoticed.
		fmt.Fprintf(env.Stderr, "vos-supervisor: the old database of module %s is kept as %s and holds personal data; delete it: docker exec %s psql -U postgres -d postgres -c 'DROP DATABASE \"%s\"' (%v)\n",
			id, oldDB, DBContainer(id), oldDB, err)
	}
	return nil
}

// modulePassword reads the password of the module role from
// secrets/<id>/db_password. It is never logged and goes to the database
// only through the environment of docker exec.
func modulePassword(dir, id string) (string, error) {
	missing := fmt.Errorf("module %s: its database password %s is missing, so the backup cannot be restored as the module role; reinstall the module (vos-supervisor install) or put the file back",
		id, filepath.Join(moduleSecretsDir(dir, id), passwordName))
	exists, err := existingSecretsDir(dir, id)
	if err != nil {
		return "", err
	}
	if !exists {
		return "", missing
	}
	path := filepath.Join(moduleSecretsDir(dir, id), passwordName)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", missing
	}
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 1024 {
		return "", usagef("%s must be a regular file with the password of the module role", path)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	pw := strings.TrimSpace(string(data))
	if pw == "" || strings.ContainsAny(pw, "\x00\n\r") {
		return "", usagef("%s holds no valid password", path)
	}
	return pw, nil
}

// removeStaleDumps deletes plain dumps and volume copies that a run
// killed in the middle of pg_dump or docker cp left in backup-tmp/. The
// caller holds the lock of the state directory, so no other run is using
// them.
func removeStaleDumps(dir string) error {
	if exists, err := existingPrivateDir(backupTmpDir(dir)); err != nil || !exists {
		return err
	}
	for _, pattern := range []string{"dump-*", volumeTmpPattern} {
		left, err := filepath.Glob(filepath.Join(backupTmpDir(dir), pattern))
		if err != nil {
			return err
		}
		for _, p := range left {
			if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
				return fmt.Errorf("remove the leftover plain copy %s: %w", p, err)
			}
		}
	}
	return nil
}

// unwrapExec returns the exit status of a failed command without its stderr.
func unwrapExec(err error) error {
	var ee *ExecError
	if errors.As(err, &ee) {
		return ee.Err
	}
	return err
}

// psql runs the statements one by one as the superuser postgres in the
// db container of module id, at the socket (peer authentication).
func psql(ctx context.Context, env Env, id string, statements ...string) error {
	args := []string{"psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-U", "postgres", "-d", "postgres"}
	for _, s := range statements {
		args = append(args, "-c", s)
	}
	if err := env.Docker.Exec(ctx, DBContainer(id), nil, nil, io.Discard, psqlTimeout, args...); err != nil {
		return withStderr(fmt.Errorf("psql: %w", err), err)
	}
	return nil
}

// startModule starts the module of st again and waits like start.
func startModule(ctx context.Context, env Env, dir string, st *State) error {
	project, file := Project(st.ID), composePath(dir, st.ID)
	if st.Ingress {
		if err := ensureRelayDir(dir, st.ID); err != nil {
			return err
		}
	}
	if err := env.Docker.ComposeUp(ctx, project, file); err != nil {
		return err
	}
	if err := waitRunning(ctx, env, project, file, st.ID, st.Database == "postgres", st.Ingress); err != nil {
		return fmt.Errorf("%w; see docker compose -p %s -f %s logs", err, project, file)
	}
	return nil
}

// confirmRestore asks for the module ID on stdin before its data is replaced.
func confirmRestore(id string, m backup.Manifest, env Env) error {
	if !env.Interactive || env.Stdin == nil {
		return usagef("backup restore replaces the data of module %s; stdin is not a terminal to confirm it, pass --yes to confirm", id)
	}
	fmt.Fprintf(env.Stderr, "This replaces the data of module %s with the backup of %s; changes since then are lost. Type the module ID to confirm: ",
		id, m.CreatedAt.UTC().Format(time.RFC3339))
	line, err := bufio.NewReader(env.Stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return fmt.Errorf("read confirmation: %w", err)
	}
	if strings.TrimRight(line, "\r\n") != id {
		return usagef("confirmation did not match the module ID; nothing was changed")
	}
	return nil
}

// compareVersions compares two calendar versions YYYY.M.N.
func compareVersions(a, b string) (int, error) {
	pa, err := parseVersion(a)
	if err != nil {
		return 0, err
	}
	pb, err := parseVersion(b)
	if err != nil {
		return 0, err
	}
	for i := range pa {
		if pa[i] != pb[i] {
			if pa[i] < pb[i] {
				return -1, nil
			}
			return 1, nil
		}
	}
	return 0, nil
}

func parseVersion(v string) ([3]int, error) {
	var out [3]int
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return out, fmt.Errorf("%q is not a version YYYY.M.N", v)
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, fmt.Errorf("%q is not a version YYYY.M.N", v)
		}
		out[i] = n
	}
	return out, nil
}
