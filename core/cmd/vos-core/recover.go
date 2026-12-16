package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"text/tabwriter"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
)

// recoverEnv is what `vos-core recover` takes from the process, so tests
// can replace user and clock.
type recoverEnv struct {
	environ []string
	stdout  io.Writer
	stderr  io.Writer
	euid    func() int
	now     func() time.Time
	// stdin is read by `external-login set`; nil means os.Stdin.
	stdin io.Reader
	// httpClient checks external providers (`external-login enable`); nil
	// means the default client of package extoidc.
	httpClient *http.Client
}

// runRecover is `vos-core recover [--account <id>]`: it issues a one-time
// link for a new passkey and prints it on stdout only, never to a log.
// Hints and errors go to stderr. It returns the exit code: 0 on success,
// 1 if it cannot pick an account or the database fails, 2 for invalid
// usage or configuration, a missing or unusable core.key and when run as
// the wrong user.
func runRecover(ctx context.Context, args []string, env recoverEnv) int {
	errf := func(format string, a ...any) { fmt.Fprintf(env.stderr, "vos-core recover: "+format+"\n", a...) }

	fset := flag.NewFlagSet("vos-core recover", flag.ContinueOnError)
	fset.SetOutput(env.stderr)
	accountID := fset.String("account", "", "ID of the account to recover (needed when there are several)")
	fset.Usage = func() {
		fmt.Fprintln(env.stderr, "usage: vos-core recover [--account <id>]")
		fmt.Fprintln(env.stderr, "Prints a one-time link (valid 30 minutes) to create a new passkey for an account.")
		fset.PrintDefaults()
	}
	if err := fset.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return exitConfig
	}
	if fset.NArg() > 0 {
		fset.Usage()
		return exitConfig
	}

	cfg, key, st, code := openCoreStore(ctx, env, "recover", true, errf)
	if code != 0 {
		return code
	}
	defer st.Close()

	accounts, err := auth.ListAccounts(ctx, st)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	// Without --account only a member's or the first account counts: a
	// guest gets no recovery link.
	var regular []auth.AccountInfo
	for _, a := range accounts {
		if !a.Guest() {
			regular = append(regular, a)
		}
	}
	var acc *auth.AccountInfo
	switch {
	case len(regular) == 0:
		errf("there is no account yet. Start vos-core and set it up with the one-time code it prints.")
		return exitRuntime
	case *accountID != "":
		for i := range accounts {
			if accounts[i].ID == *accountID {
				acc = &accounts[i]
			}
		}
		if acc == nil {
			errf("there is no account %q. Accounts:", *accountID)
			printAccounts(env.stderr, accounts)
			return exitRuntime
		}
	case len(regular) == 1:
		acc = &regular[0]
	default:
		errf("there are several accounts. Choose one with --account <id>:")
		printAccounts(env.stderr, accounts)
		return exitRuntime
	}

	if acc.Guest() {
		errf(guestHint, acc.ID)
		return exitRuntime
	}
	if acc.Disabled() {
		errf(lockedHint, acc.ID)
		return exitRuntime
	}

	log, err := audit.New(st, audit.Options{Key: key})
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	cat, err := roles.NewCatalog()
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	rolesSvc, err := roles.New(st, log, cat)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	noAdmin, err := adminMissing(ctx, st, rolesSvc)
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if noAdmin && acc.MemberLeftOn != "" {
		// Redeeming would fail: the account would become admin, and an
		// account whose member leaves gets no new role (migration 0026).
		// From the leaving day on the leaving can no longer be undone
		// (members.ErrAlreadyLeft), so only then the hint leaves that out.
		hint := leavingHint
		if acc.MemberLeftOn <= env.now().Local().Format(time.DateOnly) {
			hint = leftHint
		}
		errf(hint, acc.ID)
		return exitRuntime
	}
	link, err := auth.IssueRecovery(ctx, st, log, cfg.PublicURL, acc.ID, env.now())
	if err != nil {
		if errors.Is(err, auth.ErrAccountDisabled) {
			errf(lockedHint, acc.ID)
			return exitRuntime
		}
		if errors.Is(err, auth.ErrGuestAccount) {
			errf(guestHint, acc.ID)
			return exitRuntime
		}
		errf("%v", err)
		return exitRuntime
	}

	fmt.Fprintf(env.stderr, "Recovery link for %q (%s). Open it within %d minutes in the browser to create a new passkey.\n",
		acc.DisplayName, acc.ID, int(auth.RecoveryTTL/time.Minute))
	fmt.Fprintln(env.stderr, "It works once and replaces any earlier link. Using it signs the account out everywhere else.")
	if noAdmin {
		fmt.Fprintln(env.stderr, "No account holds the admin role: this account becomes admin when the link is used.")
	}
	fmt.Fprintln(env.stderr, "Keep the link to yourself – whoever opens it gets into the account.")
	fmt.Fprintln(env.stdout, link)
	return 0
}

// openCoreStore is the common start of the local commands (vos-core
// recover, oidc-client, audit verify) for the command cmd: it loads the
// configuration, checks core.db with checkDatabase and opens it. With
// needKey it first reads the existing core.key with readCoreKey (never
// creating one) and returns it, for commands that write or check audit
// entries. It returns an exit code other than 0 after writing the reason
// to stderr.
func openCoreStore(ctx context.Context, env recoverEnv, cmd string, needKey bool, errf func(string, ...any)) (config.Config, []byte, *store.Store, int) {
	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return cfg, nil, nil, exitConfig
	}
	dbPath, code := checkDatabase(cfg, cmd, env.euid(), errf)
	if code != 0 {
		return cfg, nil, nil, code
	}
	var key []byte
	if needKey {
		if key, code = readCoreKey(cfg.DataDir, errf); code != 0 {
			return cfg, nil, nil, code
		}
	}
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		errf("%v", err)
		return cfg, nil, nil, exitRuntime
	}
	return cfg, key, st, 0
}

// lockedHint explains why a locked account gets no recovery link.
const lockedHint = "account %s is locked, so it gets no recovery link. Ask another administrator to unlock it first. If it was locked because its member left, it stays locked for good; ask the board how to go on."

// guestHint explains why a guest gets no recovery link
// (docs/konzept-gastkonten.md, E2).
const guestHint = "account %s is a guest account, so it gets no recovery link and never becomes admin. Its host sends it a new sign-in link (Mein Zugang → Meine Helfer → Neuen Link senden)."

// leavingHint explains why an account whose member has a leaving date gets
// no recovery link while no account is admin. It names only the account
// id: name and date are personal data.
const leavingHint = "account %s belongs to a member with a leaving date, so it cannot become admin, and no account is admin now. Choose another account with --account <id>, or have someone with core.members.write undo the leaving first."

// leftHint is leavingHint once the leaving date is reached: undoing the
// leaving is no longer possible then.
const leftHint = "account %s belongs to a member whose leaving date has been reached, so it cannot become admin, and no account is admin now. Choose another account with --account <id>."

func printAccounts(w io.Writer, accounts []auth.AccountInfo) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "  ID\tNAME\tCREATED\tPASSKEYS\tTOTP\tSTATUS")
	for _, a := range accounts {
		totp := "no"
		if a.TOTP {
			totp = "yes"
		}
		status := "active"
		switch {
		case a.Guest():
			status = "guest"
		case a.Disabled():
			status = "locked"
		case a.MemberLeftOn != "":
			status = "leaving"
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%d\t%s\t%s\n", a.ID, a.DisplayName, a.CreatedAt.UTC().Format(time.RFC3339), a.Passkeys, totp, status)
	}
	_ = tw.Flush()
}

// checkDatabase is the common check of the local commands (see
// openCoreStore): <data_dir>/core.db must exist and belong
// to this user. It returns the path, or the exit code after a message
// through errf.
func checkDatabase(cfg config.Config, cmd string, euid int, errf func(string, ...any)) (string, int) {
	// The database must exist: store.Open would create an empty one, e.g.
	// under a mistyped data_dir.
	dbPath := filepath.Join(cfg.DataDir, "core.db")
	info, err := os.Stat(dbPath)
	if errors.Is(err, fs.ErrNotExist) {
		errf("there is no database at %s. Check data_dir (VOS_DATA_DIR, config file) – it must be the same as for the running vos-core.", dbPath)
		return "", exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return "", exitRuntime
	}
	// As another user (root, say), SQLite would create -wal and -shm files
	// the service user cannot open any more.
	if code := checkOwner(dbPath, info, cmd, euid, errf); code != 0 {
		return "", code
	}
	return dbPath, 0
}

// checkOwner returns exit code 2 after a message through errf if the file
// at path (described by info) does not belong to euid, else 0.
func checkOwner(path string, info fs.FileInfo, cmd string, euid int, errf func(string, ...any)) int {
	uid, ok := fileOwner(info)
	if !ok || uid == euid {
		return 0
	}
	name := "#" + strconv.Itoa(uid)
	if u, err := user.LookupId(strconv.Itoa(uid)); err == nil {
		name = u.Username
	}
	errf("%s belongs to %s (uid %d), but this runs as uid %d. Run it as that user:\n  sudo -u %s vos-core %s", path, name, uid, euid, name, cmd)
	return exitConfig
}

// readCoreKey reads the existing core.key; the local commands never create
// one. Every problem with the key is exit code 2.
func readCoreKey(dataDir string, errf func(string, ...any)) ([]byte, int) {
	key, err := auth.ReadKey(dataDir)
	if errors.Is(err, fs.ErrNotExist) {
		errf("there is no %s in %s. Restore it from your backup of core.key (see docs/konfiguration.md, section \"core.key und Backup\"); this command does not create one.", auth.KeyFile, dataDir)
		return nil, exitConfig
	}
	if err != nil {
		errf("%v", err)
		return nil, exitConfig
	}
	return key, 0
}
