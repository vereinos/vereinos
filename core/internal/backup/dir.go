package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Default backup directories; the Debian package creates them (0700).
const (
	DefaultCoreDir    = "/var/backups/vereinos/core"
	DefaultModulesDir = "/var/backups/vereinos/modules"
)

// OutDir returns the backup directory: flag, else VOS_BACKUP_DIR, else def,
// as an absolute path.
func OutDir(flag string, getenv func(string) string, def string) (string, error) {
	dir := flag
	if dir == "" && getenv != nil {
		dir = getenv("VOS_BACKUP_DIR")
	}
	if dir == "" {
		dir = def
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", usagef("backup directory %q: %v", dir, err)
	}
	return abs, nil
}

// CheckDir requires that path is an existing directory, no symlink, that
// belongs to uid and grants nothing to group or others (on Windows only
// the first two). It creates nothing; every problem wraps ErrUsage.
func CheckDir(path string, uid int) error {
	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return usagef("backup directory %s does not exist; create it with: sudo install -d -m 0700 -o <service user> %s", path, path)
	}
	if err != nil {
		return usagef("backup directory: %v", err)
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return usagef("backup directory %s must be a directory, not a symlink or file", path)
	}
	return checkOwner(path, info, uid)
}

// MkdirPrivate creates a new directory with mode 0700 in parent whose name
// starts with prefix, for plain text that must not stay.
func MkdirPrivate(parent, prefix string) (string, error) {
	dir, err := os.MkdirTemp(parent, prefix)
	if err != nil {
		return "", fmt.Errorf("backup: temporary directory: %w", err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		_ = os.RemoveAll(dir)
		return "", fmt.Errorf("backup: temporary directory: %w", err)
	}
	return dir, nil
}
