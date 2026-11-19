package main

import (
	"log/slog"
	"net/http"
	"os"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/backup"
	"codeberg.org/oerm/vereinos/core/internal/backupstatus"
	"codeberg.org/oerm/vereinos/core/internal/modules"
)

// backupStatusTestOptions lets tests point the backup status at their own
// recipients file and backup directory; nil in production.
var backupStatusTestOptions func(*backupstatus.Options)

// newBackupStatus returns the state of the backups (docs/backup.md,
// "Status in der Verwaltung"): the backup directory of the core as
// vos-core backup create uses it (VOS_BACKUP_DIR), the recipients file of
// the package and, with supervisor_socket, the module backups.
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

// newBackupAPI serves /api/v1/system/backup: the state and the setup of
// the backup key, whose public part goes to vos-backup-key.path.
func newBackupAPI(c *core, authz access.Authorizer) (http.Handler, error) {
	src, err := newBackupStatus(c)
	if err != nil {
		return nil, err
	}
	return backupstatus.NewHandler(src, backupstatus.HandlerOptions{Audit: c.audit, DataDir: c.cfg.DataDir, Logger: slog.Default()}, authz)
}
