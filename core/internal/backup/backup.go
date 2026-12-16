// Package backup is the format of VereinOS backups, shared by vos-core
// (core data) and vos-supervisor (module databases): an uncompressed tar,
// encrypted with age to recipient keys, next to a checksum file. It also
// checks backup directories, rotates old backups and creates keys.
//
// The package never imports store, auth or supervisor: each program brings
// its own data as files (docs/backup.md).
package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
)

// Format is the version of the archive layout in manifest.json.
const Format = 1

// Names of the fixed entries: manifest.json comes first, checksums.json last.
const (
	ManifestName  = "manifest.json"
	ChecksumsName = "checksums.json"
)

// KindCore is the kind of a core backup; ModuleKind gives that of a module.
const KindCore = "core"

// ModuleKind returns the kind of a backup of module id.
func ModuleKind(id string) string { return "module-" + id }

// ModuleID returns the module ID of a module kind.
func ModuleID(kind string) (string, bool) {
	id, ok := strings.CutPrefix(kind, "module-")
	if !ok || !manifest.ValidID(id) {
		return "", false
	}
	return id, true
}

// ValidKind reports whether kind is "core" or "module-<id>".
func ValidKind(kind string) bool {
	if kind == KindCore {
		return true
	}
	_, ok := ModuleID(kind)
	return ok
}

// Manifest is manifest.json, the first entry of every backup.
type Manifest struct {
	Format    int       `json:"format"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"created_at"`
	// Program is the version of the program that wrote the backup.
	Program string `json:"program_version"`
	// SchemaVersion is the schema of core.db (core backups only).
	SchemaVersion int `json:"schema_version,omitempty"`
	// ID, Version and Digest describe the module, PostgresDigest the
	// image of its database (module backups only).
	ID             string `json:"id,omitempty"`
	Version        string `json:"version,omitempty"`
	Digest         string `json:"digest,omitempty"`
	PostgresDigest string `json:"postgres_digest,omitempty"`
}

func (m Manifest) check() error {
	if m.Format != Format {
		return fmt.Errorf("format %d, this program reads format %d", m.Format, Format)
	}
	if !ValidKind(m.Kind) {
		return errors.New("unknown kind")
	}
	if m.CreatedAt.IsZero() {
		return errors.New("no created_at")
	}
	if id, ok := ModuleID(m.Kind); ok && m.ID != id {
		return errors.New("module ID does not match the kind")
	}
	return nil
}

const (
	filePrefix = "vereinos-"
	fileSuffix = ".tar.age"
	// stampLayout is the UTC time in file names, e.g. 20261026T031500Z.
	stampLayout = "20060102T150405Z"
	// SumSuffix is appended to the archive name for its checksum file.
	SumSuffix = ".sha256"
	// partSuffix marks a file that is still being written.
	partSuffix = ".part"
)

// FileName returns vereinos-<kind>-<UTC time>.tar.age.
func FileName(kind string, t time.Time) string {
	return filePrefix + kind + "-" + t.UTC().Format(stampLayout) + fileSuffix
}

// ParseFileName returns kind and time of a backup file name; ok is false
// for any other name.
func ParseFileName(name string) (kind string, t time.Time, ok bool) {
	rest, ok1 := strings.CutPrefix(name, filePrefix)
	rest, ok2 := strings.CutSuffix(rest, fileSuffix)
	if !ok1 || !ok2 || len(rest) < len(stampLayout)+2 {
		return "", time.Time{}, false
	}
	stamp := rest[len(rest)-len(stampLayout):]
	kind, ok3 := strings.CutSuffix(rest[:len(rest)-len(stampLayout)], "-")
	t, err := time.Parse(stampLayout, stamp)
	if !ok3 || err != nil || !ValidKind(kind) {
		return "", time.Time{}, false
	}
	return kind, t, true
}

var (
	// ErrCorrupt means the backup is damaged: checksum, authentication,
	// truncation or an unexpected layout (exit code 3).
	ErrCorrupt = errors.New("backup is damaged")
	// ErrWrongIdentity means none of the given identities can decrypt the
	// backup (exit code 2).
	ErrWrongIdentity = errors.New("none of the given identities can decrypt this backup; use the identity that belongs to a recipient in the recipients file at the time of the backup")
	// ErrUsage marks a wrong call or configuration: missing or empty
	// recipients file, a directory with wrong rights (exit code 2).
	ErrUsage = errors.New("usage")
	// ErrNoRecipients means the recipients file is missing or holds no
	// key: backups need a key pair first (vos-core backup keygen). Errors
	// wrapping it also wrap ErrUsage.
	ErrNoRecipients = errors.New("no backup recipients")
	// ErrRecipientsExist means a new recipients file was refused because
	// one exists already; it is never changed. Errors wrapping it also
	// wrap ErrUsage.
	ErrRecipientsExist = errors.New("recipients file exists")
)

func corruptf(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrCorrupt}, args...)...)
}

// usageError is an error that wraps ErrUsage, and kind if set, but
// prints only its message.
type usageError struct {
	msg  string
	kind error
}

func (e *usageError) Error() string { return e.msg }
func (e *usageError) Unwrap() []error {
	if e.kind == nil {
		return []error{ErrUsage}
	}
	return []error{ErrUsage, e.kind}
}

func usagef(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...)}
}

// fileErrf is usagef that also wraps fs.ErrPermission if err does.
func fileErrf(err error, format string, args ...any) error {
	if errors.Is(err, fs.ErrPermission) {
		return &usageError{msg: fmt.Sprintf(format, args...), kind: fs.ErrPermission}
	}
	return usagef(format, args...)
}

func noRecipientsf(format string, args ...any) error {
	return &usageError{msg: fmt.Sprintf(format, args...), kind: ErrNoRecipients}
}

// ErrLocked means another process holds the lock of TryLock.
var ErrLocked = errors.New("locked by another process")
