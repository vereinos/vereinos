package main

import (
	"context"
	"database/sql"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/signal"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"filippo.io/age"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/backup"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/erasure"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

const (
	// coreLockFile is held (flock) by a running vos-core and by
	// `vos-core backup restore`, so neither starts while the other runs.
	coreLockFile = "core.lock"
	// backupLockFile keeps two runs of `vos-core backup create` apart, so
	// one never removes the snapshot of the other.
	backupLockFile = "backup.lock"
	// snapshotPrefix and restorePrefix start the private directories with
	// plain text in data_dir; they never stay.
	snapshotPrefix = ".backup-"
	restorePrefix  = ".restore-"
	// beforeRestorePrefix is the directory that keeps the data replaced by
	// a restore.
	beforeRestorePrefix = "before-restore-"

	actionBackupCreate  = "backup.create"
	actionBackupRestore = "backup.restore"
)

const backupUsage = `usage:
  vos-core backup keygen [--recipients <file>]
      Creates a key pair: the public key goes into the recipients file
      (default /etc/vereinos/backup-recipients.txt, must not exist yet),
      the identity (private key) only to stdout. Usually run with sudo.
  vos-core backup install-recipient --request <file> [--recipients <file>] [--owner <user>]
      Run by vos-backup-key.service (root) only: creates the recipients
      file with the one public key the web UI asked for in <file>, which
      must belong to <owner> (default vereinos). An existing recipients
      file is never changed. The request is removed in any case.
  vos-core backup create [--out-dir <dir>] [--keep-days N] [--recipients <file>]
      Backs up core.db, core.key and the inbox PDFs, encrypted, into
      <dir> (default VOS_BACKUP_DIR or /var/backups/vereinos/core) and
      deletes backups older than N days (default 14; the 3 newest stay).
      Prints the path of the new file. Run as the owner of core.db.
  vos-core backup verify <file> [--identity <file>|-]
      Without identity: checks the .sha256 file only. With identity:
      decrypts and checks everything, the database copy included.
  vos-core backup restore <file> --identity <file>|- [--replace]
      Restores a core backup into data_dir while vos-core is stopped. The
      data it replaces moves to <data_dir>/before-restore-<time>/.
  vos-core backup offsite setup|push|status
      The nightly copy of the backups to a WebDAV folder; see
      vos-core backup offsite --help.

Exit codes: 0 success, 1 runtime error (disk, vos-core running), 2 usage,
configuration, user, rights, version or no matching identity, 3 damaged
backup. See docs/backup.md.
`

// runBackupMain runs runBackup with Ctrl+C and SIGTERM ending ctx, so a
// cancelled run still removes its plain text. SIGPIPE is ignored: a closed
// stdout then gives keygen a write error instead of killing it after the
// recipients file is written.
func runBackupMain(args []string, env recoverEnv) int {
	signal.Ignore(syscall.SIGPIPE)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	return runBackup(ctx, args, env)
}

// runBackup is `vos-core backup keygen|install-recipient|create|verify|restore|offsite`.
func runBackup(ctx context.Context, args []string, env recoverEnv) int {
	if len(args) == 0 {
		fmt.Fprint(env.stderr, backupUsage)
		return exitConfig
	}
	if isFlagHelp(args[0]) {
		fmt.Fprint(env.stdout, backupUsage)
		return 0
	}
	switch args[0] {
	case "keygen":
		return runBackupKeygen(args[1:], env)
	case "install-recipient":
		return runBackupInstallRecipient(args[1:], env)
	case "create":
		return runBackupCreate(ctx, args[1:], env)
	case "verify":
		return runBackupVerify(ctx, args[1:], env)
	case "restore":
		return runBackupRestore(ctx, args[1:], env)
	case "offsite":
		return runBackupOffsite(ctx, args[1:], env)
	}
	fmt.Fprint(env.stderr, backupUsage)
	return exitConfig
}

// backupErrf returns the error printer of one subcommand.
func backupErrf(env recoverEnv, cmd string) func(string, ...any) {
	return func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core backup "+cmd+": "+format+"\n", a...)
	}
}

// parseBackupFlags parses flags that may come before or after the
// positional arguments and returns those.
func parseBackupFlags(fset *flag.FlagSet, args []string) ([]string, error) {
	var rest []string
	for {
		if err := fset.Parse(args); err != nil {
			return nil, err
		}
		if fset.NArg() == 0 {
			return rest, nil
		}
		rest = append(rest, fset.Arg(0))
		args = fset.Args()[1:]
	}
}

func newBackupFlags(name string, env recoverEnv) *flag.FlagSet {
	fset := flag.NewFlagSet("vos-core backup "+name, flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	fset.Usage = func() { fmt.Fprint(env.stderr, backupUsage) }
	return fset
}

// exitFor maps errors of package backup and of the store to exit codes.
func exitFor(err error) int {
	switch {
	case errors.Is(err, backup.ErrCorrupt), errors.Is(err, store.ErrIntegrity):
		return exitBroken
	case errors.Is(err, backup.ErrUsage), errors.Is(err, backup.ErrWrongIdentity), errors.Is(err, store.ErrSchemaTooNew):
		return exitConfig
	}
	return exitRuntime
}

func runBackupKeygen(args []string, env recoverEnv) int {
	errf := backupErrf(env, "keygen")
	fset := newBackupFlags("keygen", env)
	recipients := fset.String("recipients", backup.DefaultRecipients, "recipients file to create")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 {
		fmt.Fprint(env.stderr, backupUsage)
		return exitConfig
	}
	identity, _, err := backup.Keygen(*recipients, env.now())
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	if _, err := io.WriteString(env.stdout, identity); err != nil {
		// The identity is lost: a recipients file without it would make
		// every backup unreadable.
		if rerr := os.Remove(*recipients); rerr != nil {
			errf("printing the identity failed (%v), and removing %s failed too: delete it by hand, then run keygen again: %v", err, *recipients, rerr)
		} else {
			errf("printing the identity failed, %s was removed again; run keygen again with a working stdout: %v", *recipients, err)
		}
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, `Wrote the public key (age1pq1…) to %s.
The identity (private key) above was printed to stdout only and is stored nowhere.
Keep it now in the password manager of the club and on paper with the board (see docs/backup.md),
never on this server. Without it, every backup is worthless; with it, anyone can read them.
`, *recipients)
	return 0
}

// defaultKeyOwner is the service user of the core in the package.
const defaultKeyOwner = "vereinos"

// runBackupInstallRecipient is the root part of setting up the backup key
// in the web UI (backup.InstallRecipient).
func runBackupInstallRecipient(args []string, env recoverEnv) int {
	errf := backupErrf(env, "install-recipient")
	fset := newBackupFlags("install-recipient", env)
	request := fset.String("request", "", "request file the core wrote")
	recipients := fset.String("recipients", backup.DefaultRecipients, "recipients file to create")
	owner := fset.String("owner", defaultKeyOwner, "user the request must belong to")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 || *request == "" {
		fmt.Fprint(env.stderr, backupUsage)
		return exitConfig
	}
	uid, err := lookupUID(*owner)
	if err != nil {
		errf("user %s: %v", *owner, err)
		return exitConfig
	}
	kind, err := backup.InstallRecipient(*request, *recipients, uid, env.now())
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	fmt.Fprintf(env.stderr, "vos-core backup install-recipient: wrote the public key (%s) to %s\n", kind, *recipients)
	return 0
}

// lookupUID returns the uid of name, or name itself if it is a number.
func lookupUID(name string) (int, error) {
	if n, err := strconv.Atoi(name); err == nil && n >= 0 {
		return n, nil
	}
	u, err := user.Lookup(name)
	if err != nil {
		return 0, err
	}
	return strconv.Atoi(u.Uid)
}

// getenv looks up key in environ.
func getenv(environ []string) func(string) string {
	return func(key string) string {
		for _, kv := range environ {
			if k, v, ok := strings.Cut(kv, "="); ok && k == key {
				return v
			}
		}
		return ""
	}
}

// kindError is an error that prints only msg and wraps kind, which
// decides the exit code (see exitFor).
type kindError struct {
	msg  string
	kind error
}

func (e *kindError) Error() string { return e.msg }
func (e *kindError) Unwrap() error { return e.kind }

func kindErrorf(kind error, format string, a ...any) error {
	return &kindError{msg: fmt.Sprintf(format, a...), kind: kind}
}

// errMissingFile means a file named by the snapshot is gone, e.g. a PDF the
// purge removed meanwhile; create then tries once more.
var errMissingFile = errors.New("a file named by the snapshot is missing")

func runBackupCreate(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "create")
	fset := newBackupFlags("create", env)
	outFlag := fset.String("out-dir", "", "backup directory")
	keepDays := fset.Int("keep-days", backup.DefaultKeepDays, "delete backups older than this many days")
	recipients := fset.String("recipients", backup.DefaultRecipients, "recipients file")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil || len(rest) > 0 {
		fmt.Fprint(env.stderr, backupUsage)
		return exitConfig
	}
	if *keepDays < 1 || *keepDays > backup.MaxKeepDays {
		errf("--keep-days must be between 1 and %d", backup.MaxKeepDays)
		return exitConfig
	}
	outDir, err := backup.OutDir(*outFlag, getenv(env.environ), backup.DefaultCoreDir)
	if err == nil {
		err = backup.CheckDir(outDir, env.euid())
	}
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	code, runCode := createCore(ctx, env, errf, outDir, *recipients, *keepDays)
	// The marker of the run (docs/backup.md, "Laufmarker"): the web UI
	// warns from it. It never decides the exit code.
	run := backup.OKRun(env.now())
	if runCode != "" {
		run = backup.FailedRun(env.now(), runCode)
	}
	if err := backup.WriteRun(outDir, backup.KindCore, run); err != nil {
		errf("%v", err)
	}
	return code
}

// createCore is backup create after the flags and the backup directory
// are checked. It returns the exit code and, if the backup failed, the
// code of its run marker ("" for a backup that was written).
func createCore(ctx context.Context, env recoverEnv, errf func(string, ...any), outDir, recipients string, keepDays int) (int, string) {
	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return exitConfig, backup.CodeFailed
	}
	dbPath, code := checkDatabase(cfg, "backup create", env.euid(), errf)
	if code != 0 {
		return code, backup.CodeFailed
	}
	key, code := readCoreKey(cfg.DataDir, errf)
	if code != 0 {
		return code, backup.CodeFailed
	}
	rs, err := backup.ReadRecipients(recipients)
	if err != nil {
		errf("%v", err)
		return exitFor(err), recipientsCode(err)
	}

	unlock, err := backup.TryLock(filepath.Join(cfg.DataDir, backupLockFile))
	if errors.Is(err, backup.ErrLocked) {
		errf("another vos-core backup create is running on %s; try again when it is done", cfg.DataDir)
		return exitRuntime, backup.CodeLocked
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime, backup.CodeFailed
	}
	defer func() { _ = unlock() }()
	removeStale(cfg.DataDir, snapshotPrefix, errf)

	st, err := store.OpenExisting(ctx, dbPath)
	if err != nil {
		if errors.Is(err, store.ErrSchemaTooNew) {
			errf("%v; update vos-core first, then back up", err)
			return exitConfig, backup.CodeFailed
		}
		errf("%v", err)
		return exitRuntime, backup.CodeFailed
	}
	defer st.Close()

	start := time.Now()
	var res backup.Result
	var m backup.Manifest
	for attempt := 1; ; attempt++ {
		res, m, err = createCoreBackup(ctx, st, cfg.DataDir, outDir, rs, env.now())
		if !errors.Is(err, errMissingFile) || attempt == 2 {
			break
		}
	}
	if err != nil {
		errf("%v", err)
		if errors.Is(err, errMissingFile) {
			errf("files changed twice while the backup was written; run it again later")
		}
		return exitFor(err), canceledCode(ctx)
	}
	name := filepath.Base(res.Path)
	log, err := audit.New(st, audit.Options{Key: key})
	if err == nil {
		_, err = log.Append(ctx, audit.Entry{Actor: cliActor, Action: actionBackupCreate,
			Target:  audit.Target{Type: "backup", ID: name},
			Details: map[string]string{"size": strconv.FormatInt(res.Size, 10), "schema_version": strconv.Itoa(m.SchemaVersion)}})
	}
	if err != nil {
		// Every backup has its entry: without one, the backup goes again.
		_ = os.Remove(res.Path)
		_ = os.Remove(res.Path + backup.SumSuffix)
		errf("recording the backup in the audit log failed, the backup was deleted again: %v", err)
		return exitRuntime, canceledCode(ctx)
	}
	removed, rerr := backup.Rotate(outDir, backup.KindCore, env.now(), keepDays)
	fmt.Fprintf(env.stderr, "vos-core backup create: wrote %s (%d bytes) in %s; deleted %d old backup(s)\n",
		name, res.Size, time.Since(start).Round(time.Millisecond), len(removed))
	fmt.Fprintln(env.stdout, res.Path)
	if rerr != nil {
		// The backup is there: the run counts as ok, the exit code tells.
		errf("the backup is complete, but deleting old backups failed: %v", rerr)
		return exitRuntime, ""
	}
	return 0, ""
}

// recipientsCode is the run code of an error of backup.ReadRecipients.
func recipientsCode(err error) string {
	switch {
	case errors.Is(err, backup.ErrNoRecipients):
		return backup.CodeNoRecipients
	case errors.Is(err, fs.ErrPermission):
		return backup.CodeRecipientsUnreadable
	}
	return backup.CodeFailed
}

// canceledCode is the run code of a backup that failed under ctx.
func canceledCode(ctx context.Context) string {
	if ctx.Err() != nil {
		return backup.CodeInterrupted
	}
	return backup.CodeFailed
}

// createCoreBackup takes a snapshot of core.db with VACUUM INTO in a
// private directory and writes it with core.key and the PDFs the snapshot
// names. The directory is removed again in any case.
func createCoreBackup(ctx context.Context, st *store.Store, dataDir, outDir string, rs []age.Recipient, now time.Time) (backup.Result, backup.Manifest, error) {
	now = now.UTC().Truncate(time.Second)
	tmp, err := backup.MkdirPrivate(dataDir, snapshotPrefix+now.Format("20060102T150405Z")+"-")
	if err != nil {
		return backup.Result{}, backup.Manifest{}, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	snap := filepath.Join(tmp, "core.db")
	if err := st.VacuumInto(ctx, snap); err != nil {
		return backup.Result{}, backup.Manifest{}, err
	}
	schema, shas, err := readSnapshot(ctx, snap)
	if err != nil {
		return backup.Result{}, backup.Manifest{}, err
	}
	entries := []backup.Entry{{Name: "core.db", Path: snap}, {Name: auth.KeyFile, Path: filepath.Join(dataDir, auth.KeyFile)}}
	for _, sha := range shas {
		p := filepath.Join(inboxDir(dataDir), sha+".pdf")
		if _, err := os.Lstat(p); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return backup.Result{}, backup.Manifest{}, errMissingFile
			}
			return backup.Result{}, backup.Manifest{}, err
		}
		entries = append(entries, backup.Entry{Name: "inbox/" + sha + ".pdf", Path: p})
	}
	m := backup.Manifest{Kind: backup.KindCore, CreatedAt: now, Program: version.Version, SchemaVersion: schema}
	res, err := backup.Create(outDir, rs, m, entries)
	if errors.Is(err, fs.ErrNotExist) {
		return res, m, fmt.Errorf("%w: %w", errMissingFile, err)
	}
	return res, m, err
}

// readSnapshot returns the schema version of the snapshot and the hashes of
// the PDFs its inbox_documents name.
func readSnapshot(ctx context.Context, path string) (int, []string, error) {
	st, err := store.OpenExisting(ctx, path)
	if err != nil {
		return 0, nil, err
	}
	defer st.Close()
	schema, err := st.SchemaVersion(ctx)
	if err != nil {
		return 0, nil, err
	}
	var n int
	if err := st.DB().QueryRowContext(ctx, `SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'inbox_documents'`).Scan(&n); err != nil || n == 0 {
		return schema, nil, err
	}
	rows, err := st.DB().QueryContext(ctx, `SELECT DISTINCT sha256 FROM inbox_documents ORDER BY sha256`)
	if err != nil {
		return 0, nil, err
	}
	defer rows.Close()
	var shas []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return 0, nil, err
		}
		if !sha256Hex.MatchString(s) {
			return 0, nil, fmt.Errorf("inbox_documents holds an invalid hash")
		}
		shas = append(shas, s)
	}
	return schema, shas, rows.Err()
}

var (
	sha256Hex    = regexp.MustCompile(`^[0-9a-f]{64}$`)
	inboxPDFName = regexp.MustCompile(`^inbox/[0-9a-f]{64}\.pdf$`)
)

// removeStale deletes private directories with prefix that an aborted run
// left in dataDir.
func removeStale(dataDir, prefix string, errf func(string, ...any)) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), prefix) {
			if err := os.RemoveAll(filepath.Join(dataDir, e.Name())); err != nil {
				errf("could not remove the leftover %s: %v", e.Name(), err)
			}
		}
	}
}

// coreEntry checks a name in a core backup: core.db, core.key or
// inbox/<sha256>.pdf.
func coreEntry(name string) error {
	if name == "core.db" || name == auth.KeyFile || inboxPDFName.MatchString(name) {
		return nil
	}
	return kindErrorf(backup.ErrCorrupt, "backup is damaged: unexpected entry %q in a core backup", name)
}

// readIdentities reads --identity; "" means none was given.
func readIdentities(path string, env recoverEnv) ([]age.Identity, error) {
	stdin := env.stdin
	if stdin == nil {
		stdin = os.Stdin
	}
	return backup.ReadIdentityFile(path, stdin)
}

// archiveFile checks the positional argument of verify and restore.
func archiveFile(rest []string) (string, error) {
	if len(rest) != 1 {
		return "", kindErrorf(backup.ErrUsage, "exactly one backup file expected")
	}
	info, err := os.Stat(rest[0])
	if err != nil {
		return "", kindErrorf(backup.ErrUsage, "%v", err)
	}
	if !info.Mode().IsRegular() {
		return "", kindErrorf(backup.ErrUsage, "%s is not a regular file", rest[0])
	}
	return filepath.Abs(rest[0])
}

func runBackupVerify(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "verify")
	fset := newBackupFlags("verify", env)
	identity := fset.String("identity", "", "identity file, or - for stdin")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return exitConfig
	}
	path, err := archiveFile(rest)
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	present, err := backup.SumFile(path)
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	if *identity == "" {
		if !present {
			errf("there is no %s%s, so nothing was checked; pass --identity to decrypt and check the content", filepath.Base(path), backup.SumSuffix)
			return exitConfig
		}
		fmt.Fprintf(env.stdout, "checksum ok: %s (content not checked; pass --identity to decrypt and check it)\n", filepath.Base(path))
		return 0
	}
	ids, err := readIdentities(*identity, env)
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	tmp, err := backup.MkdirPrivate("", "vereinos-verify-")
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	m, files, err := extractBackup(ctx, path, ids, tmp, func(name string) bool { return name == "core.db" }, nil)
	if err == nil && m.Kind == backup.KindCore {
		var schema int
		schema, err = checkCoreCopy(ctx, tmp)
		m.SchemaVersion = schema
	}
	if err != nil {
		errf("%v", err)
		if errors.Is(err, backup.ErrCorrupt) || errors.Is(err, store.ErrIntegrity) {
			fmt.Fprintf(env.stdout, "backup damaged: %s\n", filepath.Base(path))
		}
		return exitFor(err)
	}
	line := fmt.Sprintf("backup intact: %s, kind %s, created %s by %s, %s", filepath.Base(path), m.Kind,
		m.CreatedAt.UTC().Format(time.RFC3339), m.Program, plural(int64(files), "file", "files"))
	if m.Kind == backup.KindCore {
		line += fmt.Sprintf(", schema version %d", m.SchemaVersion)
		if m.SchemaVersion > store.Latest() {
			line += fmt.Sprintf(" (newer than this vos-core, which knows %d: update before restoring)", store.Latest())
		}
	} else {
		line += fmt.Sprintf(", module %s %s", m.ID, m.Version)
	}
	if !present {
		line += fmt.Sprintf("; no %s%s next to it", filepath.Base(path), backup.SumSuffix)
	}
	fmt.Fprintln(env.stdout, line)
	return 0
}

// extractBackup reads the backup at path completely and writes the entries
// keep selects below dst (mode 0600, directories 0700). In a core backup
// every name must be one coreEntry accepts and core.key must have the
// right size. manifest, if set, sees the manifest before any data. It
// returns the manifest and the number of data entries.
// It stops when ctx ends.
func extractBackup(ctx context.Context, path string, ids []age.Identity, dst string, keep func(string) bool, manifest func(backup.Manifest) error) (backup.Manifest, int, error) {
	var kind string
	files := 0
	m, _, err := backup.ReadFile(path, ids, backup.Handler{
		Manifest: func(m backup.Manifest) error {
			kind = m.Kind
			if manifest != nil {
				return manifest(m)
			}
			return nil
		},
		Entry: func(name string, size int64, r io.Reader) error {
			files++
			if kind == backup.KindCore {
				if err := coreEntry(name); err != nil {
					return err
				}
				if name == auth.KeyFile && size != auth.KeySize {
					return kindErrorf(backup.ErrCorrupt, "backup is damaged: %s has %d bytes, not %d", auth.KeyFile, size, auth.KeySize)
				}
			}
			r = ctxReader{ctx: ctx, r: r}
			if !keep(name) {
				_, err := io.Copy(io.Discard, r)
				return err
			}
			return writeEntry(filepath.Join(dst, filepath.FromSlash(name)), r)
		},
	})
	return m, files, err
}

// ctxReader fails with the error of ctx once it ends.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
}

func writeEntry(target string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// checkCoreCopy runs PRAGMA integrity_check on dir/core.db, a copy from a
// backup, and returns its schema version. A copy from a newer vos-core
// gives an error wrapping store.ErrSchemaTooNew, a damaged one
// store.ErrIntegrity.
func checkCoreCopy(ctx context.Context, dir string) (int, error) {
	st, err := store.OpenExisting(ctx, filepath.Join(dir, "core.db"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, kindErrorf(backup.ErrCorrupt, "backup is damaged: it holds no core.db")
	case errors.Is(err, store.ErrSchemaTooNew):
		return 0, err
	case err != nil:
		return 0, fmt.Errorf("%w: %v", store.ErrIntegrity, err)
	}
	defer st.Close()
	if err := st.IntegrityCheck(ctx); err != nil {
		return 0, err
	}
	return st.SchemaVersion(ctx)
}

func runBackupRestore(ctx context.Context, args []string, env recoverEnv) int {
	errf := backupErrf(env, "restore")
	fset := newBackupFlags("restore", env)
	identity := fset.String("identity", "", "identity file, or - for stdin")
	replace := fset.Bool("replace", false, "replace existing data (it moves to before-restore-<time>/)")
	rest, err := parseBackupFlags(fset, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return exitConfig
	}
	path, err := archiveFile(rest)
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	if *identity == "" {
		errf("--identity <file> (or - for stdin) is required: restoring decrypts the backup")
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
	existing, err := existingCoreData(dataDir)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if slices.Contains(existing, "core.db") {
		if _, code := checkDatabase(cfg, "backup restore", env.euid(), errf); code != 0 {
			return code
		}
	}
	if len(existing) > 0 {
		if !*replace {
			errf("%s already holds data (%s); nothing was changed. To replace it, pass --replace: the current data then moves to %s<time>/ and is not deleted", dataDir, strings.Join(existing, ", "), beforeRestorePrefix)
			return exitConfig
		}
	}
	ids, err := readIdentities(*identity, env)
	if err != nil {
		errf("%v", err)
		return exitFor(err)
	}

	unlock, err := backup.TryLock(filepath.Join(dataDir, coreLockFile))
	if errors.Is(err, backup.ErrLocked) {
		errf("vos-core is running on %s: stop vos-core first (e.g. sudo systemctl stop vereinos), then restore", dataDir)
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer func() { _ = unlock() }()
	if !backup.LockSupported {
		fmt.Fprintln(env.stderr, "vos-core backup restore: this system cannot tell whether vos-core runs; make sure it is stopped.")
	}
	// A backup create running now would read the old core.db and perhaps
	// the new core.key.
	unlockBackup, err := backup.TryLock(filepath.Join(dataDir, backupLockFile))
	if errors.Is(err, backup.ErrLocked) {
		errf("a vos-core backup create is running on %s; wait until it is done, then restore", dataDir)
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer func() { _ = unlockBackup() }()

	if _, err := backup.SumFile(path); err != nil {
		errf("%v", err)
		return exitFor(err)
	}
	removeStale(dataDir, restorePrefix, errf)
	tmp, err := backup.MkdirPrivate(dataDir, restorePrefix)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	m, _, err := extractBackup(ctx, path, ids, tmp, func(string) bool { return true }, func(m backup.Manifest) error {
		if m.Kind != backup.KindCore {
			return kindErrorf(backup.ErrUsage, "this is a backup of %s, not of the core; restore it with vos-supervisor backup restore", m.Kind)
		}
		if m.SchemaVersion > store.Latest() {
			return kindErrorf(store.ErrSchemaTooNew, "the backup has schema version %d, this vos-core knows up to %d", m.SchemaVersion, store.Latest())
		}
		return nil
	})
	if err == nil {
		_, err = checkCoreCopy(ctx, tmp)
	}
	if err != nil {
		if errors.Is(err, store.ErrSchemaTooNew) {
			errf("%v: update vos-core first. Nothing was changed.", err)
		} else {
			errf("%v; nothing was changed", err)
		}
		return exitFor(err)
	}
	for _, f := range []string{"core.db", auth.KeyFile} {
		if _, err := os.Stat(filepath.Join(tmp, f)); err != nil {
			errf("the backup holds no %s; nothing was changed", f)
			return exitBroken
		}
	}
	stamp := env.now().UTC().Format("20060102T150405Z")
	if ctx.Err() != nil {
		errf("interrupted; nothing was changed")
		return exitRuntime
	}
	// From here on a signal must not stop the run halfway: the data is
	// moved, opened and the restore recorded.
	ctx = context.WithoutCancel(ctx)

	var before string
	if len(existing) > 0 {
		if before, err = moveAside(dataDir, beforeRestorePrefix, existing, stamp); err != nil {
			errf("%v", err)
			return exitRuntime
		}
	}
	if err := moveIn(tmp, dataDir); err != nil {
		errf("%v", err)
		if before != "" {
			errf("the previous data is in %s; move core.db, core.key and inbox back from there by hand", before)
		}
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
	if err == nil {
		_, err = log.Append(ctx, audit.Entry{Actor: cliActor, Action: actionBackupRestore,
			Target:  audit.Target{Type: "backup", ID: filepath.Base(path)},
			Details: map[string]string{"created_at": m.CreatedAt.UTC().Format(time.RFC3339), "schema_version": strconv.Itoa(m.SchemaVersion)}})
	}
	if err != nil {
		errf("the backup is restored, but recording it in the audit log failed: %v", err)
		return exitRuntime
	}

	created := m.CreatedAt.UTC().Format(time.RFC3339)
	fmt.Fprintf(env.stdout, "Restored the core backup of %s into %s.\n", created, dataDir)
	replayed := -1
	if before != "" {
		if replayed, err = queueReplays(ctx, st, log, filepath.Join(before, "core.db"), audit.Target{Type: "backup", ID: filepath.Base(path)}, m.CreatedAt); err != nil {
			errf("the backup is restored, but reading the erasures since the backup from %s failed: %v. "+
				"Delete again by hand the members and accounts deleted since %s (docs/backup.md)", before, err, created)
			return exitRuntime
		}
	}
	if replayed >= 0 {
		fmt.Fprintf(env.stdout, "Queued %d erasure(s) of members and accounts made since the backup; vos-core carries them out when it starts.\n", replayed)
	}
	fmt.Fprintf(env.stderr, `Next steps:
  1. Start vos-core again, e.g. sudo systemctl start vereinos.
  2. Everything changed or deleted after %s is missing. vos-core erases members and accounts
     deleted since then again by itself; delete other things again by hand (documents, data
     in modules restored separately): the data protection law requires it (docs/backup.md).
`, created)
	if before != "" {
		fmt.Fprintf(env.stderr, `  3. The previous data is in %s. It holds personal data: once everything works,
     delete it: rm -r %s
`, before, before)
	}
	return 0
}

// queueReplays reads from the replaced database at old, if there is one,
// every member.erase and account.delete recorded since the second the
// backup or snapshot was created (the snapshot follows that time, and
// entries carry whole seconds), and queues them in st (erasure_replays),
// recorded as erasure.replay_queued about the backup or the update
// (about). vos-core erases them again at its next start. It returns how
// many, -1 without an old database.
func queueReplays(ctx context.Context, st *store.Store, log *audit.Log, old string, about audit.Target, created time.Time) (int, error) {
	prev, err := store.OpenReadOnly(ctx, old)
	if errors.Is(err, fs.ErrNotExist) {
		return -1, nil
	}
	if err != nil {
		return 0, err
	}
	defer prev.Close()
	deleted, err := deletionsSince(ctx, prev.DB(), created)
	if err != nil {
		return 0, err
	}
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		return erasure.QueueReplaysTx(ctx, tx, log, cliActor, about, deleted)
	})
	if err != nil {
		return 0, err
	}
	return len(deleted), nil
}

// queryer is a database or a transaction.
type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

// deletionsSince reads from the audit log of db every member.erase and
// account.delete recorded since the second since (entries carry whole
// seconds), each target with the time of its last such entry.
func deletionsSince(ctx context.Context, db queryer, since time.Time) (map[erasure.Target]time.Time, error) {
	// account.delete names the account as principal (auth).
	rows, err := db.QueryContext(ctx, `SELECT CASE action WHEN 'member.erase' THEN 'member' ELSE 'account' END, target_id, max(at)
		FROM audit_log
		WHERE ((action = 'member.erase' AND target_type = 'member') OR (action = 'account.delete' AND target_type = 'principal'))
			AND at >= ?
		GROUP BY action, target_id`, since.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	deleted := map[erasure.Target]time.Time{}
	for rows.Next() {
		var t erasure.Target
		var at string
		if err := rows.Scan(&t.Type, &t.ID, &at); err != nil {
			rows.Close()
			return nil, err
		}
		when, err := time.Parse(time.RFC3339, at)
		if err != nil {
			rows.Close()
			return nil, fmt.Errorf("audit entry about %s: %w", t.Type, err)
		}
		deleted[t] = when
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		return nil, err
	}
	return deleted, nil
}

// checkDataDir requires data_dir to exist as a directory of this user.
func checkDataDir(dir string, euid int, errf func(string, ...any)) int {
	info, err := os.Stat(dir)
	if errors.Is(err, fs.ErrNotExist) {
		errf("there is no data directory %s. Check data_dir (VOS_DATA_DIR, config file); on a new system install the package first, which creates it", dir)
		return exitConfig
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if !info.IsDir() {
		errf("%s is not a directory", dir)
		return exitConfig
	}
	if uid, ok := fileOwner(info); ok && uid != euid {
		name := "#" + strconv.Itoa(uid)
		if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
			name = u.Username
		}
		errf("%s belongs to %s (uid %d), but this runs as uid %d. Run it as the owner of the data directory:\n  sudo -u %s vos-core backup restore …", dir, name, uid, euid, name)
		return exitConfig
	}
	return 0
}

// coreData are the files and directories of the core a restore replaces,
// in the order they move.
var coreData = []string{"core.db", "core.db-wal", "core.db-shm", auth.KeyFile, "inbox"}

// existingCoreData returns the entries of coreData that exist in dataDir.
func existingCoreData(dataDir string) ([]string, error) {
	var out []string
	for _, n := range coreData {
		if _, err := os.Lstat(filepath.Join(dataDir, n)); err == nil {
			out = append(out, n)
		} else if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
	}
	return out, nil
}

// moveAside moves names from dataDir into a new directory <prefix><stamp>
// (0700), e.g. before-restore-<stamp>, and returns it. If a move fails,
// the ones done are moved back.
func moveAside(dataDir, prefix string, names []string, stamp string) (string, error) {
	dir := filepath.Join(dataDir, prefix+stamp)
	if err := os.Mkdir(dir, 0o700); err != nil {
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
		if dir, err = backup.MkdirPrivate(dataDir, prefix+stamp+"-"); err != nil {
			return "", err
		}
	}
	for i, n := range names {
		if err := os.Rename(filepath.Join(dataDir, n), filepath.Join(dir, n)); err != nil {
			for _, done := range names[:i] {
				_ = os.Rename(filepath.Join(dir, done), filepath.Join(dataDir, done))
			}
			_ = os.Remove(dir)
			return "", fmt.Errorf("move %s aside: %w; nothing was changed", n, err)
		}
	}
	return dir, nil
}

// moveIn moves the restored core.db, core.key and inbox from tmp into
// dataDir.
func moveIn(tmp, dataDir string) error {
	for _, n := range []string{"core.db", auth.KeyFile, "inbox"} {
		src := filepath.Join(tmp, n)
		if _, err := os.Lstat(src); errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if n == "inbox" {
			if err := protectPDFs(src); err != nil {
				return err
			}
		}
		if err := os.Rename(src, filepath.Join(dataDir, n)); err != nil {
			return fmt.Errorf("move the restored %s into place: %w", n, err)
		}
	}
	syncDirectory(dataDir)
	return nil
}

// protectPDFs makes the restored PDFs read-only, as the inbox keeps them.
func protectPDFs(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if err := os.Chmod(filepath.Join(dir, e.Name()), 0o400); err != nil {
			return err
		}
	}
	return nil
}

func syncDirectory(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}
