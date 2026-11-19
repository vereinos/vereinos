package syshealth

import (
	"context"
	"fmt"

	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// ActionBackupCreate is the entry `vos-core backup create` writes for
// every backup of the core.
const ActionBackupCreate = "backup.create"

// AuditBackups is the source of the backup state until K1 brings its
// own: the newest backup.create of the audit log is the last success. The
// log has no failures, and a core without any entry counts as not set up.
type AuditBackups struct {
	Log *audit.Log
}

var _ BackupSource = AuditBackups{}

func (a AuditBackups) BackupState(ctx context.Context) (BackupState, error) {
	recs, err := a.Log.List(ctx, audit.Filter{Action: ActionBackupCreate, Limit: 1})
	if err != nil {
		return BackupState{}, fmt.Errorf("syshealth: backups: %w", err)
	}
	if len(recs) == 0 {
		return BackupState{}, nil
	}
	return BackupState{Configured: true, LastSuccess: recs[0].At}, nil
}
