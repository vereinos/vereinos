package supervisor

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"
)

// Names of the files in secrets/<id>/ of a module with "data_key": true and
// of the Compose secrets that carry them (sdk/datenschluessel.md): its data
// key derived from core.key by the core, and the restore mark.
const (
	dataKeyName    = "data_key"
	restoredAtName = "restored_at"
)

// dataKeySize is the length of a data key (oidc.ModuleDataKey).
const dataKeySize = 32

// dataKeyPattern is data_key of a job: 32 bytes, base64url without padding.
var dataKeyPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// DataKeyFiles are the files of a module with "data_key": true as its
// Compose file carries them, both absolute.
type DataKeyFiles struct {
	DataKey, RestoredAt string
}

// dataKeyFiles are the files in secrets/<id> of module id.
func dataKeyFiles(dir, id string) *DataKeyFiles {
	sdir := moduleSecretsDir(dir, id)
	return &DataKeyFiles{DataKey: filepath.Join(sdir, dataKeyName), RestoredAt: filepath.Join(sdir, restoredAtName)}
}

// decodeDataKey returns the 32 bytes of data_key s, checked against
// dataKeyPattern.
func decodeDataKey(s string) ([]byte, bool) {
	if !dataKeyPattern.MatchString(s) {
		return nil, false
	}
	k, err := base64.RawURLEncoding.Strict().DecodeString(s)
	return k, err == nil && len(k) == dataKeySize
}

// needsCore refuses to install a module with "data_key": true without its
// key: only the core can derive it.
func needsCore(id string) error {
	return usagef("module %s needs a data key that only the core derives from core.key; install it through the core (Administration → Modules), not with the command line. Nothing was installed", id)
}

// writeDataKey writes key into secrets/<id>/data_key unless the file is
// there with the same content. Another content is never overwritten: the
// module's data is encrypted with the old key (data_key_changed). The
// caller has created secrets/<id>. No error carries the key.
func writeDataKey(dir, id string, key []byte) error {
	path := dataKeyFiles(dir, id).DataKey
	old, exists, err := readSecretFile(path, dataKeySize)
	switch {
	case err != nil:
		return err
	case exists && bytes.Equal(old, key):
		return nil
	case exists:
		return withCode(CodeDataKeyChanged, usagef("module %s: its data key in %s differs from the one the core derives from core.key now; nothing was changed. Was core.key replaced? See sdk/datenschluessel.md", id, path))
	}
	// 0644 like db_password: the module reads the bind mount as a user
	// other than the owner; the 0700 directory protects it on the host.
	return writeFileAtomicMode(path, key, 0o644)
}

// readSecretFile reads the regular file path of at most limit bytes;
// exists is false if there is none. Too long counts as another content,
// it is never read whole.
func readSecretFile(path string, limit int64) (data []byte, exists bool, err error) {
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case !fi.Mode().IsRegular():
		return nil, false, usagef("%s must be a regular file, not a symlink or directory", path)
	case fi.Size() > limit:
		return nil, true, nil
	}
	data, err = os.ReadFile(path)
	return data, true, err
}

// checkKeptDataKey makes sure secrets/<id>/data_key is there for an
// update without a key (command line, transport), which keeps the file.
func checkKeptDataKey(dir, id string) error {
	_, exists, err := readSecretFile(dataKeyFiles(dir, id).DataKey, dataKeySize)
	if err == nil && !exists {
		err = usagef("module %s needs a data key and has none yet; update it through the core (Administration → Modules). Nothing was changed", id)
	}
	return err
}

// ensureRestoredAt creates an empty secrets/<id>/restored_at, "never
// restored", unless it is there. The caller has created secrets/<id>.
func ensureRestoredAt(dir, id string) error {
	path := dataKeyFiles(dir, id).RestoredAt
	_, exists, err := readSecretFile(path, 64)
	if err != nil || exists {
		return err
	}
	return writeFileAtomicMode(path, nil, 0o644)
}

// markRestored writes at, the time of the data now in module id, into its
// restore mark, if it has one. The module is stopped. It writes in place:
// a container created before keeps the inode of the file in its bind
// mount and sees the new content.
func markRestored(dir, id string, at time.Time) error {
	path := dataKeyFiles(dir, id).RestoredAt
	fi, err := os.Lstat(path)
	switch {
	case errors.Is(err, os.ErrNotExist):
		return nil
	case err != nil:
		return err
	case !fi.Mode().IsRegular():
		return usagef("%s must be a regular file, not a symlink or directory", path)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_TRUNC, 0)
	if err != nil {
		return err
	}
	_, err = f.WriteString(at.UTC().Format(time.RFC3339) + "\n")
	if err == nil {
		err = f.Sync()
	}
	return errors.Join(err, f.Close())
}

// markedRestored wraps the error of markRestored after the data of module
// id was put back: the module stays stopped, so it never runs on restored
// data without knowing. retry is the command that puts it back again.
func markedRestored(id, retry string, err error) error {
	return fmt.Errorf("the data of module %s is back, but its restore mark (secrets/%s/%s) could not be written, so the module stays stopped; fix the file, then %s: %w", id, id, restoredAtName, retry, err)
}
