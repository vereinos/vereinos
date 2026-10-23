package supervisor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// State is what the supervisor remembers about an installed module
// (<dir>/modules/<id>/state.json).
type State struct {
	ID          string    `json:"id"`
	Version     string    `json:"version"`
	Image       string    `json:"image"`
	Digest      string    `json:"digest"`
	InstalledAt time.Time `json:"installed_at"`
}

const (
	stateFile    = "state.json"
	composeName  = "compose.json"
	manifestName = "module.json"
	lockName     = "lock"
)

func modulesDir(dir string) string       { return filepath.Join(dir, "modules") }
func moduleDir(dir, id string) string    { return filepath.Join(modulesDir(dir), id) }
func composePath(dir, id string) string  { return filepath.Join(moduleDir(dir, id), composeName) }
func statePath(moduleDir string) string  { return filepath.Join(moduleDir, stateFile) }
func manifestPath(dir, id string) string { return filepath.Join(moduleDir(dir, id), manifestName) }
func lockPath(dir string) string         { return filepath.Join(dir, lockName) }

// ensurePrivateDir creates path with mode 0700 if needed and checks that it
// is a real directory (no symlink) that only the current user can use, so
// no other local user can plant a module directory or compose.json. A
// directory that fails the check is never repaired silently (exit 2).
func ensurePrivateDir(path string) error {
	return checkPrivateDir(path, os.Getuid())
}

func checkPrivateDir(path string, uid int) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		if err := os.MkdirAll(path, 0o700); err != nil {
			return fmt.Errorf("state directory: %w", err)
		}
		fi, err = os.Lstat(path)
	}
	if err != nil {
		return fmt.Errorf("state directory: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return usagef("state directory %s must be a directory, not a symlink or file", path)
	}
	return checkOwner(path, fi, uid)
}

// existingPrivateDir reports whether path exists and, if it does, applies
// the checks of ensurePrivateDir without creating anything.
func existingPrivateDir(path string) (bool, error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("state directory: %w", err)
	}
	if fi.Mode()&os.ModeSymlink != 0 || !fi.IsDir() {
		return true, usagef("state directory %s must be a directory, not a symlink or file", path)
	}
	return true, checkOwner(path, fi, os.Getuid())
}

// removeModuleDir deletes the files the supervisor writes into a module
// directory, state.json first so an interrupted run never leaves a module
// that looks installed without its compose file, then the directory. Files
// it does not know are left alone: the directory then stays and the error
// names it.
func removeModuleDir(mdir string) error {
	for _, name := range []string{stateFile, composeName, manifestName} {
		if err := removeFile(filepath.Join(mdir, name)); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(mdir)
	if err != nil {
		return err
	}
	var foreign []string
	for _, e := range entries {
		if !e.IsDir() && isTempName(e.Name()) {
			if err := removeFile(filepath.Join(mdir, e.Name())); err != nil {
				return err
			}
			continue
		}
		foreign = append(foreign, e.Name())
	}
	if len(foreign) > 0 {
		return fmt.Errorf("%s still contains files the supervisor did not write (%s); the containers are removed, the directory was left in place: check and delete it by hand", mdir, strings.Join(foreign, ", "))
	}
	return os.Remove(mdir)
}

// isTempName reports whether name is a temporary file of writeFileAtomic
// for one of the module files, left behind by an interrupted run.
func isTempName(name string) bool {
	for _, f := range []string{stateFile, composeName, manifestName} {
		if strings.HasPrefix(name, "."+f+".") {
			return true
		}
	}
	return false
}

func removeFile(path string) error {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if fi.IsDir() {
		return fmt.Errorf("%s is a directory, expected a file; delete it by hand", path)
	}
	return os.Remove(path)
}

// readState returns the state in moduleDir, or nil if there is none.
func readState(moduleDir string) (*State, error) {
	data, err := os.ReadFile(statePath(moduleDir))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s State
	if err := json.Unmarshal(data, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", statePath(moduleDir), err)
	}
	return &s, nil
}

func writeState(moduleDir string, s State) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return writeFileAtomic(statePath(moduleDir), append(data, '\n'))
}

// writeFileAtomic writes data to path with mode 0600 through a temporary
// file in the same directory, so readers see the old or the new content.
func writeFileAtomic(path string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	// After a successful rename the temporary name is gone; Remove then fails harmlessly.
	defer func() { _ = os.Remove(tmp) }()
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// errLocked means another run holds the lock file.
var errLocked = errors.New("locked")

// lock creates <dir>/lock exclusively. A leftover file from a crashed run
// is reported, never taken over silently.
func lock(dir string) (unlock func() error, err error) {
	path := lockPath(dir)
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil, fmt.Errorf("%w: %s exists: another vos-supervisor run is active, or one was aborted; remove the file only if no other run is active", errLocked, path)
	}
	if err != nil {
		return nil, fmt.Errorf("lock: %w", err)
	}
	_, werr := f.WriteString(strconv.Itoa(os.Getpid()) + "\n")
	cerr := f.Close()
	if err := errors.Join(werr, cerr); err != nil {
		_ = os.Remove(path)
		return nil, fmt.Errorf("lock: %w", err)
	}
	return func() error { return os.Remove(path) }, nil
}

// downStubPath is where remove writes downStub for the time of one call.
func downStubPath(dir, id string) string { return filepath.Join(dir, ".down-"+id+".json") }
