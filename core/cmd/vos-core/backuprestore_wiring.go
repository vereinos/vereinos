package main

import (
	"context"
	"log/slog"
	"net/http"
	"os"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/backuprestore"
	"github.com/vereinos/vereinos/core/internal/modules"
)

// backupRestoreTestOptions lets tests point the restore at their own
// paths and shorten its time limits; nil in production.
var backupRestoreTestOptions func(*backuprestore.Options)

// newBackupRestore returns the restore of a core backup in the browser
// (docs/backup.md): the backup directory of vos-core backup create, the
// paths of the package, restore_upload_max_mb, and as busy an update of
// the core or a job of the supervisor (transport, module job).
func newBackupRestore(c *core, key []byte) (*backuprestore.Manager, error) {
	dir, err := backup.OutDir("", os.Getenv, backup.DefaultCoreDir)
	if err != nil {
		return nil, err
	}
	var jobs *modules.Client
	if c.supervisorSocket != "" {
		jobs = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	opts := backuprestore.Options{Store: c.st, Audit: c.audit, DataDir: c.cfg.DataDir, BackupDir: dir, CoreKey: key,
		UploadMax: int64(c.cfg.RestoreUploadMaxMB) << 20, Logger: slog.Default(),
		Busy: func(ctx context.Context) bool { return restoreBusy(ctx, c, jobs) }}
	if backupRestoreTestOptions != nil {
		backupRestoreTestOptions(&opts)
	}
	return backuprestore.New(opts)
}

// restoreBusy reports whether an update of the core or a job of the
// supervisor runs. A supervisor that does not answer runs no job: after a
// total failure the restore must still work.
func restoreBusy(ctx context.Context, c *core, jobs *modules.Client) bool {
	if st, err := c.coreUpdate.Status(ctx); err != nil || st.Busy() {
		return true
	}
	if jobs == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	list, err := jobs.Jobs(ctx)
	if err != nil {
		slog.WarnContext(ctx, "backup restore: asking the supervisor for its jobs failed; going on", "err", err)
		return false
	}
	return slices.ContainsFunc(list, func(j modules.Job) bool { return j.State == modules.JobRunning })
}

// newBackupRestoreAPI serves /api/v1/system/backup/restore.
func newBackupRestoreAPI(c *core, authz access.Authorizer) (http.Handler, error) {
	return backuprestore.NewHandler(c.restore, authz)
}

// backupRestorePurgeJob deletes after 7 days the data a restore replaced.
func backupRestorePurgeJob(m *backuprestore.Manager) purgeJob {
	return purgeJob{"data replaced by a restore of the core", func(ctx context.Context) error {
		_, err := m.PurgeBeforeRestore(ctx)
		return err
	}}
}
