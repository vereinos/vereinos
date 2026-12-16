package backuprestore

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"

	"filippo.io/age"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/backup"
	"github.com/vereinos/vereinos/core/internal/store"
)

var inboxPDFName = regexp.MustCompile(`^inbox/[0-9a-f]{64}\.pdf$`)

// CoreEntry checks a name in a core backup: core.db, core.key or
// inbox/<sha256>.pdf. Any other name gives an error wrapping
// backup.ErrCorrupt.
func CoreEntry(name string) error {
	if name == "core.db" || name == auth.KeyFile || inboxPDFName.MatchString(name) {
		return nil
	}
	return fmt.Errorf("%w: unexpected entry %q in a core backup", backup.ErrCorrupt, name)
}

// Extract reads the backup at path completely and writes the entries keep
// selects below dst (mode 0600, directories 0700). In a core backup every
// name must be one CoreEntry accepts and core.key must have the right
// size. manifest, if set, sees the manifest before any data; progress, if
// set, the bytes of data read so far. It returns the manifest and the
// number of data entries. It stops when ctx ends. vos-core backup verify
// and restore use it as well as the restore in the browser.
func Extract(ctx context.Context, path string, ids []age.Identity, dst string, keep func(string) bool, manifest func(backup.Manifest) error, progress func(int64)) (backup.Manifest, int, error) {
	var kind string
	files := 0
	var done int64
	m, _, err := backup.ReadFile(path, ids, backup.Handler{
		Manifest: func(m backup.Manifest) error {
			kind = m.Kind
			if manifest != nil {
				return manifest(m)
			}
			return nil
		},
		Entry: func(name string, size int64, r io.Reader) error {
			files++
			if kind == backup.KindCore {
				if err := CoreEntry(name); err != nil {
					return err
				}
				if name == auth.KeyFile && size != auth.KeySize {
					return fmt.Errorf("%w: %s has %d bytes, not %d", backup.ErrCorrupt, auth.KeyFile, size, auth.KeySize)
				}
			}
			r = &ctxReader{ctx: ctx, r: r, done: &done, progress: progress}
			if !keep(name) {
				_, err := io.Copy(io.Discard, r)
				return err
			}
			return writeEntry(filepath.Join(dst, filepath.FromSlash(name)), r)
		},
	})
	return m, files, err
}

// ctxReader fails with the error of ctx once it ends and reports the bytes
// read to progress.
type ctxReader struct {
	ctx      context.Context
	r        io.Reader
	done     *int64
	progress func(int64)
}

func (c *ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	*c.done += int64(n)
	if c.progress != nil && n > 0 {
		c.progress(*c.done)
	}
	return n, err
}

func writeEntry(target string, r io.Reader) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	_, err = io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	return err
}

// CheckCoreCopy runs PRAGMA integrity_check on dir/core.db, a copy from a
// backup, and returns its schema version. A copy from a newer vos-core
// gives an error wrapping store.ErrSchemaTooNew, a damaged one
// store.ErrIntegrity, a missing one backup.ErrCorrupt.
func CheckCoreCopy(ctx context.Context, dir string) (int, error) {
	st, err := store.OpenExisting(ctx, filepath.Join(dir, "core.db"))
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return 0, fmt.Errorf("%w: it holds no core.db", backup.ErrCorrupt)
	case errors.Is(err, store.ErrSchemaTooNew):
		return 0, err
	case err != nil:
		return 0, fmt.Errorf("%w: %v", store.ErrIntegrity, err)
	}
	defer st.Close()
	if err := st.IntegrityCheck(ctx); err != nil {
		return 0, err
	}
	return st.SchemaVersion(ctx)
}
