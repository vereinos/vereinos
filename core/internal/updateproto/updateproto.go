// Package updateproto holds what vos-core and the root service
// vos-upgrade share about an update of the core (docs/installation.md,
// "Update"): the fixed paths of the package, the files they exchange and
// the codes of a result. Standard library only: vos-upgrade runs as root
// and stays small.
package updateproto

import (
	"bufio"
	"bytes"
	"errors"
	"regexp"
	"strconv"
	"strings"
)

// Paths the package fixes. The data directory of the core is the one of
// the package (core.json may name another one; then the automatic update
// is off, see the core).
const (
	// PackageDataDir is data_dir of the package: request.json and
	// started.json are below it, in RequestDir.
	PackageDataDir = "/var/lib/vereinos"
	// StateDir is the StateDirectory of vos-core-upgrade.service, 0750
	// root:vereinos: the core reads state, result and log there.
	StateDir = "/var/lib/vos-core-upgrade"
	// Updater is the program of the service; without it the core offers
	// no update (development, Windows).
	Updater = "/usr/lib/vereinos/vos-upgrade"
	// AllowedSigners is the trust anchor installed with the package.
	AllowedSigners = "/usr/share/vereinos/allowed_signers"
)

// Names below the data directory of the core.
const (
	// RequestDir holds request.json, started.json and the downloaded
	// files, one directory per version.
	RequestDir  = "core-update"
	RequestFile = "request.json"
	StartedFile = "started.json"
	// SnapshotDir is the copy of core.db vos-core update snapshot writes
	// before the package changes; SnapshotMeta tells when. vos-upgrade
	// deletes it when the update ends; one it left (a failed rollback, a
	// power cut) the core deletes after SnapshotDays.
	SnapshotDir  = "update-snapshot"
	SnapshotMeta = "snapshot.json"
	SnapshotDays = 7
	// BeforeRollbackPrefix starts the directory that keeps core.db of the
	// new version after a rollback; the core deletes it after
	// BeforeRollbackDays.
	BeforeRollbackPrefix = "before-rollback-"
	BeforeRollbackDays   = 7
)

// Names below StateDir.
const (
	StateFile    = "state.json"
	ResultFile   = "result.json"
	InflightFile = "inflight"
	LogDir       = "log"
	WorkDir      = "work"
)

// Signature of a release: SHA256SUMS signed with ssh-keygen -Y sign.
const (
	Principal = "release@vereinos"
	Namespace = "vereinos-release"
	SumsFile  = "SHA256SUMS"
	SigFile   = "SHA256SUMS.sig"
)

// Size limits of the files.
const (
	MaxRequest = 4 << 10
	MaxStarted = 4 << 10
	MaxSums    = 64 << 10
	MaxSig     = 16 << 10
	MaxDeb     = 256 << 20
	MaxLog     = 64 << 10
	// KeepLogs is how many logs of updates stay.
	KeepLogs = 10
)

// Outcomes of an update.
const (
	OutcomeUpdated        = "updated"
	OutcomeRefused        = "refused"
	OutcomeRolledBack     = "rolled_back"
	OutcomeRollbackFailed = "rollback_failed"
)

// Codes of a result. A rollback that fails has code rollback_<step>.
const (
	CodeBadRequest       = "bad_request"
	CodeVersionMismatch  = "version_mismatch"
	CodeNotNewer         = "not_newer"
	CodeFilesMissing     = "files_missing"
	CodeSignatureInvalid = "signature_invalid"
	CodeChecksumMismatch = "checksum_mismatch"
	CodePackageMismatch  = "package_mismatch"
	CodeNoSpace          = "no_space"
	CodeSnapshotFailed   = "snapshot_failed"
	CodeBackupFailed     = "backup_failed"
	CodeInstallFailed    = "install_failed"
	CodeCoreFailed       = "core_failed"
	CodeHealthTimeout    = "health_timeout"
	CodeInterrupted      = "interrupted"
	// CodeRollbackPrefix starts the code of a rollback that failed.
	CodeRollbackPrefix = "rollback_"
)

// Request is request.json: the core asks for an update from From to To.
type Request struct {
	ID   string `json:"id"`
	From string `json:"from"`
	To   string `json:"to"`
	Arch string `json:"arch"`
}

// Started is started.json: the core writes it once its migrations ran and
// it listens.
type Started struct {
	Version   string `json:"version"`
	StartedAt string `json:"started_at"`
}

// State is state.json while vos-upgrade runs: the request, the phase and,
// once taken, the hash of the snapshot.
type State struct {
	ID             string `json:"id"`
	From           string `json:"from"`
	To             string `json:"to"`
	Arch           string `json:"arch"`
	Phase          string `json:"phase"`
	SnapshotSHA256 string `json:"snapshot_sha256,omitempty"`
	StartedAt      string `json:"started_at"`
	UpdatedAt      string `json:"updated_at"`
	BootID         string `json:"boot_id,omitempty"`
}

// Phases of State.
const (
	PhaseChecking    = "checking"
	PhaseSnapshot    = "snapshot"
	PhaseInstalling  = "installing"
	PhaseStarting    = "starting"
	PhaseHealth      = "health"
	PhaseRollingBack = "rolling_back"
)

// Result is result.json: the end of the last update.
type Result struct {
	ID         string `json:"id"`
	From       string `json:"from"`
	To         string `json:"to"`
	Outcome    string `json:"outcome"`
	Code       string `json:"code"`
	Step       string `json:"step"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	// Replays is how many erasures the rollback queued again; -1 without
	// rollback.
	Replays int `json:"replays"`
}

// SnapshotInfo is SnapshotMeta.
type SnapshotInfo struct {
	CreatedAt string `json:"created_at"`
	SHA256    string `json:"sha256"`
	Version   string `json:"version"`
}

var (
	versionPattern = regexp.MustCompile(`^20\d\d\.(1[0-2]|[1-9])\.(0|[1-9]\d{0,2})$`)
	idPattern      = regexp.MustCompile(`^[0-9a-f]{16}$`)
	archPattern    = regexp.MustCompile(`^[a-z0-9]{1,16}$`)
	sha256Pattern  = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// ValidVersion reports whether v is a release the update takes:
// YYYY.M.N from 2000 on, N below 1000.
func ValidVersion(v string) bool { return versionPattern.MatchString(v) }

// ValidID reports whether id is the ID of an update: 16 hex digits.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// ValidArch reports whether a looks like a Debian architecture.
func ValidArch(a string) bool { return archPattern.MatchString(a) }

// ValidSHA256 reports whether s is a SHA-256 in lower-case hex.
func ValidSHA256(s string) bool { return sha256Pattern.MatchString(s) }

// CompareVersions compares two valid versions like cmp.Compare.
func CompareVersions(a, b string) int {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range 3 {
		x, _ := strconv.Atoi(pa[i])
		y, _ := strconv.Atoi(pb[i])
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

// DebName is the file of the package for version and arch.
func DebName(version, arch string) string { return "vereinos_" + version + "_" + arch + ".deb" }

// ErrSums means SHA256SUMS has not exactly one well-formed line for the
// file.
var ErrSums = errors.New("SHA256SUMS has no single line for the package")

// SumOf returns the SHA-256 SHA256SUMS lists for name: exactly one line
// "<64 hex>  <name>" (sha256sum, text mode) must name it.
func SumOf(sums []byte, name string) (string, error) {
	var found []string
	sc := bufio.NewScanner(bytes.NewReader(sums))
	sc.Buffer(make([]byte, 0, 4096), MaxSums)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasSuffix(line, "  "+name) && !strings.HasSuffix(line, " *"+name) && !strings.HasSuffix(line, " "+name) {
			continue
		}
		found = append(found, line)
	}
	if sc.Err() != nil || len(found) != 1 {
		return "", ErrSums
	}
	sum, rest, ok := strings.Cut(found[0], "  ")
	if !ok || rest != name || !ValidSHA256(sum) {
		return "", ErrSums
	}
	return sum, nil
}
