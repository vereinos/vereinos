package main

import (
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/backupstatus"
	"github.com/vereinos/vereinos/core/internal/modules"
)

// backupStatusTestOptions lets tests point the backup status at their own
// recipients file and backup directory; nil in production.
var backupStatusTestOptions func(*backupstatus.Options)

// newBackupStatus returns the state of the backups (docs/backup.md,
// "Status in der Verwaltung"): the backup directory of the core as
// vos-core backup create uses it (VOS_BACKUP_DIR), the recipients file of
// the package and, with supervisor_socket, the module backups. newCore
// builds it once as c.backups; the backup API and the system state share it.
func newBackupStatus(c *core) (*backupstatus.Source, error) {
	dir, err := backup.OutDir("", os.Getenv, backup.DefaultCoreDir)
	if err != nil {
		return nil, err
	}
	opts := backupstatus.Options{Recipients: backup.DefaultRecipients, CoreDir: dir, Logger: slog.Default()}
	if c.supervisorSocket != "" {
		opts.Supervisor = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	if backupStatusTestOptions != nil {
		backupStatusTestOptions(&opts)
	}
	return backupstatus.New(opts)
}

// backupAPITestOptions lets tests trust their own WebDAV server and point
// at their own result file; nil in production.
var backupAPITestOptions func(*backupstatus.HandlerOptions)

// newBackupAPI serves /api/v1/system/backup: the state, the setup of the
// backup key, whose public part goes to vos-backup-key.path, and the
// setup of the copy off-site, whose request goes to
// vos-backup-offsite-setup.path.
func newBackupAPI(c *core, authz access.Authorizer) (http.Handler, error) {
	opts := backupstatus.HandlerOptions{Audit: c.audit, DataDir: c.cfg.DataDir, RunDir: runDir(os.Getenv, c.cfg.DataDir, slog.Default()), Logger: slog.Default()}
	if backupAPITestOptions != nil {
		backupAPITestOptions(&opts)
	}
	return backupstatus.NewHandler(c.backups, opts, authz)
}

// runDir is the runtime directory of the core: $RUNTIME_DIRECTORY
// (RuntimeDirectory=vereinos, a tmpfs) under systemd, else data_dir/run,
// which is no tmpfs: a request with a password may then stay on disk for
// up to a minute.
func runDir(getenv func(string) string, dataDir string, log *slog.Logger) string {
	if d := getenv("RUNTIME_DIRECTORY"); d != "" {
		// Several directories are separated by ":"; the core has one.
		d, _, _ = strings.Cut(d, ":")
		return d
	}
	d := filepath.Join(dataDir, "run")
	log.Warn("no $RUNTIME_DIRECTORY (not started by systemd): requests of the off-site setup go to data_dir/run, which is no RAM file system", "dir", d)
	return d
}
