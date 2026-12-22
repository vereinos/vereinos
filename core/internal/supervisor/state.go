package supervisor

import (
	"cmp"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
	// UpdatedAt is the time of the last update (vos-supervisor update).
	UpdatedAt time.Time `json:"updated_at,omitzero"`
	// Database is "postgres" if the module has a db service; empty otherwise.
	Database string `json:"database,omitempty"`
	// Ingress is true if the module has the relay service vos_relay.
	Ingress bool `json:"ingress,omitempty"`
	// Publisher is the publisher of the catalog the module was installed
	// from, only for one other than vereinos; "" counts as vereinos. Only
	// its catalog may update the module.
	Publisher string `json:"publisher,omitempty"`
	// Origin is where the installed version comes from (origin.go). A
	// supervisor that does not know the field drops it when it writes the
	// file, so it never stays behind for another version.
	Origin string `json:"origin,omitempty"`
}

// publisherName is the publisher the module is bound to.
func (s *State) publisherName() string { return cmp.Or(s.Publisher, catalogPublisher) }

const (
	stateFile    = "state.json"
	composeName  = "compose.json"
	manifestName = "module.json"
	lockName     = "lock"
	// initScriptName is the copy of initScript the db service mounts.
	initScriptName = "initdb.sql"
)

func modulesDir(dir string) string         { return filepath.Join(dir, "modules") }
func moduleDir(dir, id string) string      { return filepath.Join(modulesDir(dir), id) }
func composePath(dir, id string) string    { return filepath.Join(moduleDir(dir, id), composeName) }
func statePath(moduleDir string) string    { return filepath.Join(moduleDir, stateFile) }
func manifestPath(dir, id string) string   { return filepath.Join(moduleDir(dir, id), manifestName) }
func lockPath(dir string) string           { return filepath.Join(dir, lockName) }
func initScriptPath(dir, id string) string { return filepath.Join(moduleDir(dir, id), initScriptName) }

// secretsDir holds one directory of database credentials per module, outside
// modules/<id>, so remove without --purge keeps them for the kept database.
func secretsDir(dir string) string           { return filepath.Join(dir, "secrets") }
func moduleSecretsDir(dir, id string) string { return filepath.Join(secretsDir(dir), id) }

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

// moduleFiles are the files the supervisor writes into modules/<id>,
// state.json first: removeModuleDir deletes them in this order, so an
// interrupted run never leaves a module that looks installed without its
// compose file.
var moduleFiles = []string{stateFile, composeName, manifestName, initScriptName, updateMarkerName, rollbackMarkerName}

// secretFiles are the files the supervisor writes into secrets/<id>.
var secretFiles = []string{adminPasswordName, passwordName}

// removeModuleDir deletes the files the supervisor writes into a module
// directory, the copy of the previous version an update keeps and the
// snapshot of an update, then the directory.
func removeModuleDir(mdir string) error {
	for _, sub := range []struct {
		name  string
		files []string
	}{{snapshotName, []string{volumeEntry}}, {previousName, previousFiles}} {
		path := filepath.Join(mdir, sub.name)
		exists, err := existingPrivateDir(path)
		if err != nil {
			return err
		}
		if exists {
			if err := removeOwnDir(path, sub.files); err != nil {
				return err
			}
		}
	}
	return removeOwnDir(mdir, moduleFiles)
}

// removeOwnDir deletes the files named in known, their temporary files and
// then the directory. Files it does not know are left alone: the directory
// then stays and the error names it.
func removeOwnDir(path string, known []string) error {
	for _, name := range known {
		if err := removeFile(filepath.Join(path, name)); err != nil {
			return err
		}
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return err
	}
	var foreign []string
	for _, e := range entries {
		if !e.IsDir() && isTempName(e.Name(), known) {
			if err := removeFile(filepath.Join(path, e.Name())); err != nil {
				return err
			}
			continue
		}
		foreign = append(foreign, e.Name())
	}
	if len(foreign) > 0 {
		return fmt.Errorf("%s still contains files the supervisor did not write (%s); the containers are removed, the directory was left in place: check and delete it by hand", path, strings.Join(foreign, ", "))
	}
	return os.Remove(path)
}

// isTempName reports whether name is a temporary file of writeFileAtomic
// for one of the files in known, left behind by an interrupted run.
func isTempName(name string, known []string) bool {
	for _, f := range known {
		if strings.HasPrefix(name, "."+f+".") {
			return true
		}
	}
	return false
}

// existingSecretsDir reports whether secrets/<id> exists and applies the
// checks of ensurePrivateDir to it and to secrets/, creating nothing.
func existingSecretsDir(dir, id string) (bool, error) {
	exists, err := existingPrivateDir(secretsDir(dir))
	if err != nil || !exists {
		return false, err
	}
	return existingPrivateDir(moduleSecretsDir(dir, id))
}

// removeSecretsDir deletes secrets/<id> with the credentials, the client
// secret, the publisher mark, the data key and the restore mark in it; a directory that is already gone
// is no error.
func removeSecretsDir(dir, id string) error {
	path := moduleSecretsDir(dir, id)
	exists, err := existingPrivateDir(path)
	if err != nil || !exists {
		return err
	}
	return removeOwnDir(path, append(slices.Clone(secretFiles), oidcSecretName, publisherMarkName, dataKeyName, restoredAtName))
}

// publisherMarkName is the file in secrets/<id> that remove without
// --purge writes: state.json goes, so the kept data stays bound to its
// publisher only through this file.
const publisherMarkName = "publisher"

// writePublisherMark records publisher p next to the kept data of module id.
func writePublisherMark(dir, id, p string) error {
	for _, d := range []string{secretsDir(dir), moduleSecretsDir(dir, id)} {
		if err := ensurePrivateDir(d); err != nil {
			return err
		}
	}
	return writeFileAtomic(filepath.Join(moduleSecretsDir(dir, id), publisherMarkName), []byte(p+"\n"))
}

// readPublisherMark returns the publisher the kept data of module id
// belongs to, "" if there is no mark. A mark that is no regular file or
// names no valid publisher is an error (exit 2): the data would otherwise
// lose its binding.
func readPublisherMark(dir, id string) (string, error) {
	exists, err := existingSecretsDir(dir, id)
	if err != nil || !exists {
		return "", err
	}
	path := filepath.Join(moduleSecretsDir(dir, id), publisherMarkName)
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() > 64 {
		return "", usagef("%s must be a small regular file; check it or delete the module's data with vos-supervisor remove %s --purge", path, id)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	p := strings.TrimSuffix(string(data), "\n")
	if p != catalogPublisher && !validPublisher(p) {
		return "", usagef("%s names no valid publisher; check it or delete the module's data with vos-supervisor remove %s --purge", path, id)
	}
	return p, nil
}

// removeSecretFile deletes secrets/<id>/<name> and then secrets/<id> if
// nothing else is left in it.
func removeSecretFile(dir, id, name string) error {
	exists, err := existingSecretsDir(dir, id)
	if err != nil || !exists {
		return err
	}
	sdir := moduleSecretsDir(dir, id)
	if err := removeFile(filepath.Join(sdir, name)); err != nil {
		return err
	}
	entries, err := os.ReadDir(sdir)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return os.Remove(sdir)
	}
	return nil
}

// hasDBCredentials reports whether secrets/<id> holds credentials of a
// database, checking the directories like existingSecretsDir.
func hasDBCredentials(dir, id string) (bool, error) {
	exists, err := existingSecretsDir(dir, id)
	if err != nil || !exists {
		return false, err
	}
	for _, name := range secretFiles {
		if _, err := os.Lstat(filepath.Join(moduleSecretsDir(dir, id), name)); err == nil {
			return true, nil
		} else if !errors.Is(err, os.ErrNotExist) {
			return false, err
		}
	}
	return false, nil
}

// ensureCredentials makes sure secrets/<id> holds both passwords of the
// module's database. Existing files are kept and never read. Missing ones
// are created, unless the database volume already exists: a new password
// would not match the role in it (exit 1).
func ensureCredentials(sdir, id string, volumeExists bool) error {
	var missing []string
	for _, name := range secretFiles {
		path := filepath.Join(sdir, name)
		fi, err := os.Lstat(path)
		switch {
		case errors.Is(err, os.ErrNotExist):
			missing = append(missing, name)
		case err != nil:
			return err
		case !fi.Mode().IsRegular():
			return usagef("%s must be a regular file, not a symlink or directory", path)
		}
	}
	if len(missing) == 0 {
		return nil
	}
	if volumeExists {
		return fmt.Errorf("module %s: the database volume %s exists, but its credentials in %s are missing (%s), so the database cannot be used. To start anew, run vos-supervisor remove %s --purge; this deletes the module's database and all data in it",
			id, DBVolume(id), sdir, strings.Join(missing, ", "), id)
	}
	for _, name := range missing {
		pw, err := newPassword()
		if err != nil {
			return err
		}
		// 0644: the container user (70 for db, 65532 for the module) reads
		// the bind mount, and under rootless Docker the file belongs to root
		// in the container. The 0700 directory protects it on the host.
		if err := writeFileAtomicMode(filepath.Join(sdir, name), pw, 0o644); err != nil {
			return err
		}
	}
	return nil
}

// newPassword returns 32 random bytes, hex-encoded (64 characters).
func newPassword() ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, fmt.Errorf("generate password: %w", err)
	}
	return []byte(hex.EncodeToString(b)), nil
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
	return writeFileAtomicMode(path, data, 0o600)
}

// writeFileAtomicMode is writeFileAtomic with the given mode.
func writeFileAtomicMode(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	// After a successful rename the temporary name is gone; Remove then fails harmlessly.
	defer func() { _ = os.Remove(tmp) }()
	if mode != 0o600 {
		if err := f.Chmod(mode); err != nil {
			_ = f.Close()
			return err
		}
	}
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
