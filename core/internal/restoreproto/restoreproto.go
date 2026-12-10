// Package restoreproto holds what vos-core and the root service
// vos-upgrade restore share about restoring a core backup in the browser
// (docs/backup.md): the fixed paths, the files they exchange and the codes
// of a result. Standard library only: vos-upgrade runs as root and stays
// small. The names of state, result, inflight and log are those of the
// core update (updateproto); only the directories differ.
package restoreproto

import "regexp"

// Paths the package fixes.
const (
	// StateDir is the StateDirectory of vos-core-restore.service, 0750
	// root:vereinos: the core reads state, result and log there.
	StateDir = "/var/lib/vos-core-restore"
	// Recipients is the recipients file of the backups: with it,
	// vos-upgrade backs up the core before it restores.
	Recipients = "/etc/vereinos/backup-recipients.txt"
	// BackupUnit backs up the core before the restore.
	BackupUnit = "vos-core-backup.service"
	// BlockedFile in StateDir keeps vos-core from starting after a
	// rollback failed while it moved the data back: data_dir may be half
	// exchanged. It is no trigger of the path unit; whoever finishes the
	// rollback by hand removes it.
	BlockedFile = "blocked"
)

// Names below the data directory of the core.
const (
	// RequestDir holds request.json and one directory per restore
	// session, <id>/, with StagedDir, StagedInfo and BeforeFile.
	RequestDir  = "core-restore"
	RequestFile = "request.json"
	// StagedDir holds the checked plain text of the backup: core.db,
	// core.key and inbox/.
	StagedDir = "staged"
	// StagedInfo describes the staged backup (Staged).
	StagedInfo = "staged.json"
	// UploadFile is an uploaded backup until it is unpacked.
	UploadFile = "upload.tar.age"
	// BeforeFile names the directory the restore moved the replaced data
	// to (Before), so a rollback finds it.
	BeforeFile = "before.json"
	// BeforeRestorePrefix starts the directory in data_dir that keeps the
	// replaced data; the core deletes it after BeforeRestoreDays, also
	// after a restore on the command line.
	BeforeRestorePrefix = "before-restore-"
	BeforeRestoreDays   = 7
)

// Size limits of the files.
const (
	MaxRequest = 4 << 10
	MaxInfo    = 4 << 10
)

// Outcomes of a restore.
const (
	OutcomeRestored       = "restored"
	OutcomeRefused        = "refused"
	OutcomeRolledBack     = "rolled_back"
	OutcomeRollbackFailed = "rollback_failed"
)

// Codes of a result. A rollback that fails has code rollback_<step>.
const (
	CodeBadRequest    = "bad_request"
	CodeBackupFailed  = "backup_failed"
	CodeCoreFailed    = "core_failed"
	CodeRestoreFailed = "restore_failed"
	CodeHealthTimeout = "health_timeout"
	CodeInterrupted   = "interrupted"
	// CodeBusy: the lock stayed taken (a core update runs).
	CodeBusy = "busy"
	// CodeNotTaken: nobody took request.json within a minute (no
	// vos-upgrade, as in development); the core removed it.
	CodeNotTaken = "not_taken"
	// CodeRequestFailed: the core could not write request.json.
	CodeRequestFailed  = "request_failed"
	CodeRollbackPrefix = "rollback_"
)

// Phases of State.
const (
	PhaseChecking    = "checking"
	PhasePreBackup   = "pre_backup"
	PhaseStopping    = "stopping"
	PhaseRestoring   = "restoring"
	PhaseStarting    = "starting"
	PhaseHealth      = "health"
	PhaseRollingBack = "rolling_back"
)

// Steps of a result and of the log.
const (
	StepRequest   = "request"
	StepPreBackup = "pre_backup"
	StepStop      = "stop"
	StepRestore   = "restore"
	StepStart     = "start"
	StepHealth    = "health"
	StepRollback  = "rollback"
	StepDone      = "done"
)

// Version is the version of Request.
const Version = 1

// Request is request.json: a person with a fresh confirmation asked to
// restore the staged backup ID.
type Request struct {
	V       int    `json:"v"`
	ID      string `json:"id"`
	Account string `json:"account"`
}

// State is state.json while vos-upgrade restores.
type State struct {
	ID        string `json:"id"`
	Account   string `json:"account,omitempty"`
	Phase     string `json:"phase"`
	StartedAt string `json:"started_at"`
	UpdatedAt string `json:"updated_at"`
	BootID    string `json:"boot_id,omitempty"`
}

// Result is result.json: the end of the last restore.
type Result struct {
	ID         string `json:"id"`
	Outcome    string `json:"outcome"`
	Code       string `json:"code"`
	Step       string `json:"step"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	// Replays is how many erasures the restore queued again; -1 if it did
	// not get that far or was rolled back.
	Replays int `json:"replays"`
}

// Staged is StagedInfo: what the core read from the manifest of the
// backup. It holds no personal data.
type Staged struct {
	Source         string `json:"source"`
	CreatedAt      string `json:"created_at"`
	ProgramVersion string `json:"program_version"`
	SchemaVersion  int    `json:"schema_version"`
}

// Before is BeforeFile: Dir is the name of the directory in data_dir,
// Existing the entries of data_dir the restore moves there.
type Before struct {
	Dir      string   `json:"dir"`
	Existing []string `json:"existing"`
}

var (
	idPattern      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	accountPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
	beforePattern  = regexp.MustCompile(`^` + BeforeRestorePrefix + `[0-9]{8}T[0-9]{6}Z(-[0-9]+)?$`)
)

// ValidID reports whether id is the ID of a restore: 16 hex digits.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// ValidAccount reports whether a is the ID of an account (UUID).
func ValidAccount(a string) bool { return accountPattern.MatchString(a) }

// ValidBeforeDir reports whether name is a directory a restore made in
// data_dir: before-restore-<time>, perhaps with a number.
func ValidBeforeDir(name string) bool { return beforePattern.MatchString(name) }
