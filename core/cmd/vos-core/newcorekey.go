package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/config"
)

// newCoreKeyArg is the one-time command that creates a new core.key.
const newCoreKeyArg = "--new-core-key"

// runNewCoreKey is `vos-core --new-core-key`: the last resort when core.key
// is lost and no backup holds it. It creates a new key with auth.CreateKey
// and never replaces an existing one. It runs only as the owner of the
// data directory and only while vos-core is stopped (core.lock). It
// returns the exit code: 0 on success, 1 while vos-core runs or on errors
// of the file system, 2 for an invalid configuration, the wrong user or an
// existing core.key.
func runNewCoreKey(env recoverEnv) int {
	errf := func(format string, a ...any) {
		fmt.Fprintf(env.stderr, "vos-core "+newCoreKeyArg+": "+format+"\n", a...)
	}

	cfg, err := config.Load(env.environ)
	if err != nil {
		printConfigErrors(env.stderr, err)
		return exitConfig
	}
	// The owner of core.db, or of data_dir before the first start. As
	// another user (root, say) the service user could not read the key.
	path := filepath.Join(cfg.DataDir, "core.db")
	info, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) {
		path = cfg.DataDir
		info, err = os.Stat(path)
	}
	if errors.Is(err, fs.ErrNotExist) {
		errf("there is no data directory at %s. Check data_dir (VOS_DATA_DIR, config file); on the first start vos-core creates core.key itself.", cfg.DataDir)
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	if code := checkOwner(path, info, newCoreKeyArg, env.euid(), errf); code != 0 {
		return code
	}

	unlock, err := backup.TryLock(filepath.Join(cfg.DataDir, coreLockFile))
	if errors.Is(err, backup.ErrLocked) {
		errf("%s is in use: stop vos-core first (systemctl stop vereinos), or wait for `vos-core backup restore` to finish.", filepath.Join(cfg.DataDir, coreLockFile))
		return exitRuntime
	}
	if err != nil {
		errf("%v", err)
		return exitRuntime
	}
	defer func() { _ = unlock() }()

	keyPath := filepath.Join(cfg.DataDir, auth.KeyFile)
	if err := auth.CreateKey(cfg.DataDir); err != nil {
		if errors.Is(err, auth.ErrKeyExists) {
			errf("%s exists; nothing changed (there is no rotation).", keyPath)
			return exitConfig
		}
		errf("%v", err)
		return exitRuntime
	}
	fmt.Fprintf(env.stderr, newCoreKeyNotice, keyPath)
	return 0
}

// newCoreKeyNotice lists what a new core.key costs, as docs/backup.md
// does, and the next steps. The argument is the path of the new key.
const newCoreKeyNotice = `Created a new core.key at %s.
WARNING: everything that depended on the old key is lost for good:
  - encrypted fields of modules with data_key (such as IBANs) cannot be
    read any more; enter SEPA mandates again
  - records under old pseudonyms can no longer be matched to members
  - every TOTP second factor has to be set up again
  - the chain of the audit log breaks here; older entries cannot be checked
  - the OIDC signature and the pairwise subjects are new: modules see new accounts
  - client secrets of external sign-in providers have to be set again
  - an update of a module with data_key ends with data_key_changed
Next steps:
  1. systemctl start vereinos
  2. have every account with TOTP set it up again
  3. reinstall modules with data_key, or enter their data again
  4. set the client secrets of external providers again (vos-core external-login set)
Putting the old core.key back later loses what was set up with this one
(see docs/backup.md, section "core.key verloren oder ersetzt").
`
