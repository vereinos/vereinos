// Package files keeps the contents of attachments in the module's volume:
// one file per content under <data>/files/<ab>/<sha256> (directories
// 0700, files 0600), uploads in progress under <data>/files/tmp/ (the
// image has no /tmp).
//
// A content is written to a temporary file first, synced and renamed
// into place; only then does the transaction commit that refers to it.
// Putting a content in place (Keep) and deleting contents no longer used
// (Collect, Sweep) take the same lock in the process: otherwise a
// duplicate could find the file present, and a collection running at the
// same time could delete it before the duplicate's commit. A file is only
// deleted after the commit that removed its row.
//
// Errors never hold a path: paths hold hashes, which stay out of logs.
package files

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// SweepAge is how old a file without row must be before Sweep deletes it.
const SweepAge = time.Hour

// copyBuffer is the buffer size of all copies; buffers are pooled so an
// upload costs no memory in proportion to its size.
const copyBuffer = 32 << 10

var buffers = sync.Pool{New: func() any { b := make([]byte, copyBuffer); return &b }}

// ErrMissing means the file of a content is not there.
var ErrMissing = errors.New("files: content missing")

// Store is what the package needs of the database (*store.Store).
type Store interface {
	DeleteUnreferencedBlobs(ctx context.Context) ([]string, error)
	HasBlob(ctx context.Context, sum string) (bool, error)
	UploadOpen(ctx context.Context, id int64) (bool, error)
}

// Dir is the storage under <data>/files.
type Dir struct {
	root string
	tmp  string
	mu   sync.Mutex
}

// Open creates <dataDir>/files and its tmp directory if needed.
func Open(dataDir string) (*Dir, error) {
	root, err := filepath.Abs(filepath.Join(dataDir, "files"))
	if err != nil {
		return nil, fmt.Errorf("files: %w", err)
	}
	d := &Dir{root: root, tmp: filepath.Join(root, "tmp")}
	if err := os.MkdirAll(d.tmp, 0o700); err != nil {
		return nil, pathless("create directory", err)
	}
	return d, nil
}

// pathless drops the path from file system errors and keeps the cause,
// so errors.Is still finds syscall.ENOSPC.
func pathless(op string, err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return fmt.Errorf("files: %s: %s: %w", op, pe.Op, pe.Err)
	}
	var le *os.LinkError
	if errors.As(err, &le) {
		return fmt.Errorf("files: %s: %s: %w", op, le.Op, le.Err)
	}
	var se *os.SyscallError
	if errors.As(err, &se) {
		return fmt.Errorf("files: %s: %w", op, se)
	}
	return fmt.Errorf("files: %s: %w", op, err)
}

// ValidSum reports whether sum is a SHA-256 in lower-case hex.
func ValidSum(sum string) bool {
	if len(sum) != 64 {
		return false
	}
	for i := 0; i < len(sum); i++ {
		c := sum[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func (d *Dir) blobPath(sum string) string { return filepath.Join(d.root, sum[:2], sum) }

// TempPath is the temporary file of upload id.
func (d *Dir) TempPath(id int64) string {
	return filepath.Join(d.tmp, strconv.FormatInt(id, 10))
}

// RemoveTemp deletes the temporary file of upload id, if there is one.
func (d *Dir) RemoveTemp(id int64) error {
	if err := os.Remove(d.TempPath(id)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return pathless("remove upload", err)
	}
	return nil
}

// WriteError is an error writing to the volume (as opposed to reading
// the request).
type WriteError struct{ Err error }

func (e *WriteError) Error() string { return e.Err.Error() }
func (e *WriteError) Unwrap() error { return e.Err }

// onlyWriter hides io.ReaderFrom, so io.CopyBuffer uses the pooled
// buffer instead of a fresh one.
type onlyWriter struct{ io.Writer }
type onlyReader struct{ io.Reader }

// WriteAt writes r to the temporary file of upload id from offset on,
// after cutting off anything beyond offset (left by an interrupted
// request), and syncs it. It returns the bytes written. On error the
// file is cut back to offset; errors writing are *WriteError.
func (d *Dir) WriteAt(id, offset int64, r io.Reader) (int64, error) {
	f, err := os.OpenFile(d.TempPath(id), os.O_WRONLY|os.O_CREATE, 0o600)
	if err != nil {
		return 0, &WriteError{pathless("open upload", err)}
	}
	defer f.Close()
	if err := f.Truncate(offset); err != nil {
		return 0, &WriteError{pathless("truncate upload", err)}
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return 0, &WriteError{pathless("seek upload", err)}
	}
	buf := buffers.Get().(*[]byte)
	defer buffers.Put(buf)
	w := &countingWriter{w: f}
	_, err = io.CopyBuffer(onlyWriter{w}, onlyReader{r}, *buf)
	if err == nil {
		if err = f.Sync(); err != nil {
			w.err = err
		}
	}
	if err != nil {
		_ = f.Truncate(offset)
		if w.err != nil {
			return 0, &WriteError{pathless("write upload", w.err)}
		}
		return 0, err
	}
	return w.n, nil
}

// countingWriter remembers bytes written and the write error, so a read
// error of the request is told apart from a full disk.
type countingWriter struct {
	w   io.Writer
	n   int64
	err error
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	if err != nil {
		c.err = err
	}
	return n, err
}

// Content describes a file: hash, size and the type sniffed from it.
type Content struct {
	SHA256 string
	Size   int64
	Type   string // media type without parameters
	Image  bool
}

// Inspect hashes the file at path and sniffs its type.
func Inspect(path string) (Content, error) {
	f, err := os.Open(path)
	if err != nil {
		return Content{}, pathless("open", err)
	}
	defer f.Close()
	buf := buffers.Get().(*[]byte)
	defer buffers.Put(buf)
	head := make([]byte, 0, 512)
	h := sha256.New()
	var n int64
	for {
		k, err := f.Read(*buf)
		if k > 0 {
			if len(head) < cap(head) {
				head = append(head, (*buf)[:min(k, cap(head)-len(head))]...)
			}
			h.Write((*buf)[:k])
			n += int64(k)
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return Content{}, pathless("read", err)
		}
	}
	typ, image := Detect(head)
	return Content{SHA256: hex.EncodeToString(h.Sum(nil)), Size: n, Type: typ, Image: image}, nil
}

// imageTypes are the only types that count as image: shown inline and
// previewed. Everything else, SVG and HTML above all, is a file to save.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// Detect sniffs the type of content from its first bytes; extension and
// the type a client claims do not count.
func Detect(head []byte) (typ string, image bool) {
	typ, _, err := mime.ParseMediaType(http.DetectContentType(head))
	if err != nil {
		typ = "application/octet-stream"
	}
	return typ, imageTypes[typ]
}

// WriteTemp writes data to a new synced temporary file and returns its
// path; Keep moves it into place or deletes it.
func (d *Dir) WriteTemp(data []byte) (string, error) {
	f, err := os.CreateTemp(d.tmp, "t-*")
	if err != nil {
		return "", &WriteError{pathless("create", err)}
	}
	path := f.Name()
	_, err = f.Write(data)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		_ = os.Remove(path)
		return "", &WriteError{pathless("write", err)}
	}
	return path, nil
}

// Keep puts the synced file at tmp in place as content sum and then runs
// commit, which records the reference in the database. If the content is
// there already, tmp is deleted instead. Both happen under the lock, so
// no Collect or Sweep runs in between. If commit fails, a file just put
// in place goes at once unless a row for it exists (st.HasBlob); then it
// is that row's file now, and if the check fails, Sweep removes it later.
//
// The duplicate branch syncs the directory as well, so its answer takes
// about as long as for a new content (see docs/datenschutz/chat.md).
func (d *Dir) Keep(ctx context.Context, st Store, tmp, sum string, commit func() error) error {
	if !ValidSum(sum) {
		return errors.New("files: invalid sum")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	final := d.blobPath(sum)
	dir := filepath.Dir(final)
	_, err := os.Stat(final)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return &WriteError{pathless("create directory", err)}
		}
		if err := os.Rename(tmp, final); err != nil {
			return &WriteError{pathless("rename", err)}
		}
		if err := syncDir(dir); err != nil {
			return &WriteError{err}
		}
		if err := commit(); err != nil {
			if known, herr := st.HasBlob(context.WithoutCancel(ctx), sum); herr == nil && !known {
				_ = os.Remove(final)
			}
			return err
		}
		return nil
	case err != nil:
		return pathless("stat", err)
	}
	if err := syncDir(dir); err != nil {
		_ = os.Remove(tmp)
		return &WriteError{err}
	}
	if err := commit(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Remove(tmp); err != nil {
		return pathless("remove duplicate", err)
	}
	return nil
}

func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return pathless("open directory", err)
	}
	defer f.Close()
	if err := f.Sync(); err != nil {
		return pathless("sync directory", err)
	}
	return nil
}

// Collect deletes the rows of contents no attachment uses any more and,
// after their commit, their files. It returns how many went.
func (d *Dir) Collect(ctx context.Context, st Store) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	sums, err := st.DeleteUnreferencedBlobs(ctx)
	var errs []error
	if err != nil {
		errs = append(errs, err)
	}
	for _, sum := range sums {
		if !ValidSum(sum) {
			continue
		}
		if err := os.Remove(d.blobPath(sum)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, pathless("remove", err))
		}
	}
	return len(sums), errors.Join(errs...)
}

// Sweep deletes what no row refers to: contents without blob row older
// than SweepAge, temporary files of uploads that are no longer open, and
// other temporary files older than SweepAge. It returns how many went.
func (d *Dir) Sweep(ctx context.Context, st Store, now time.Time) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	cutoff := now.Add(-SweepAge)
	old := func(e fs.DirEntry) bool {
		info, err := e.Info()
		return err == nil && info.ModTime().Before(cutoff)
	}
	removed := 0
	var errs []error
	remove := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, pathless("sweep", err))
			return
		}
		removed++
	}

	tmps, err := os.ReadDir(d.tmp)
	if err != nil {
		return 0, pathless("read directory", err)
	}
	for _, e := range tmps {
		if e.IsDir() {
			continue
		}
		if id, err := strconv.ParseInt(e.Name(), 10, 64); err == nil {
			open, err := st.UploadOpen(ctx, id)
			if err != nil {
				return removed, err
			}
			if !open {
				remove(filepath.Join(d.tmp, e.Name()))
			}
			continue
		}
		if old(e) {
			remove(filepath.Join(d.tmp, e.Name()))
		}
	}

	dirs, err := os.ReadDir(d.root)
	if err != nil {
		return removed, pathless("read directory", err)
	}
	for _, de := range dirs {
		if !de.IsDir() || len(de.Name()) != 2 {
			continue
		}
		dir := filepath.Join(d.root, de.Name())
		entries, err := os.ReadDir(dir)
		if err != nil {
			errs = append(errs, pathless("read directory", err))
			continue
		}
		for _, e := range entries {
			sum := e.Name()
			if e.IsDir() || !ValidSum(sum) || !strings.HasPrefix(sum, de.Name()) || !old(e) {
				continue
			}
			known, err := st.HasBlob(ctx, sum)
			if err != nil {
				return removed, err
			}
			if !known {
				remove(filepath.Join(dir, sum))
			}
		}
		if err := ctx.Err(); err != nil {
			return removed, err
		}
	}
	return removed, errors.Join(errs...)
}

// Download is a content to hand out.
type Download struct {
	// ID is the attachment's; the ETag comes from it, never from the hash.
	ID        int64
	SHA256    string
	Name      string
	Thumbnail bool
	// NoStore forbids every cache, for the export to the core
	// (sdk/pflicht-endpunkte.md); otherwise a browser may keep and
	// revalidate it.
	NoStore bool
}

// Serve sends the content of dl with Range support, without reading it
// into memory. Only JPEG, PNG and WebP, sniffed from the content, go out
// with their type and inline; everything else as
// application/octet-stream to save. nosniff and a sandbox CSP keep a
// browser from running anything in the chat's origin. ErrMissing (or
// another error) means nothing was written.
func (d *Dir) Serve(w http.ResponseWriter, r *http.Request, dl Download) error {
	if !ValidSum(dl.SHA256) {
		return ErrMissing
	}
	f, err := os.Open(d.blobPath(dl.SHA256))
	if errors.Is(err, fs.ErrNotExist) {
		return ErrMissing
	}
	if err != nil {
		return pathless("open", err)
	}
	defer f.Close()
	head := make([]byte, 512)
	n, err := io.ReadFull(f, head)
	if err != nil && !errors.Is(err, io.ErrUnexpectedEOF) && !errors.Is(err, io.EOF) {
		return pathless("read", err)
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return pathless("seek", err)
	}
	typ, image := Detect(head[:n])
	disposition := "attachment"
	if image {
		disposition = "inline"
	} else {
		typ = "application/octet-stream"
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": dl.Name}); v != "" {
		disposition = v
	}
	etag := `"` + strconv.FormatInt(dl.ID, 10)
	if dl.Thumbnail {
		etag += "-t"
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Disposition", disposition)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	if dl.NoStore {
		h.Set("Cache-Control", "no-store")
	} else {
		h.Set("Cache-Control", "private, no-cache")
	}
	h.Set("ETag", etag+`"`)
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}
