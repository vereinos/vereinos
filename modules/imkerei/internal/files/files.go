// Package files keeps the receipts (attachments) of the module in its
// volume: one file per content under <data>/files/<ab>/<sha256>
// (directories 0700, files 0600), uploads in progress under
// <data>/files/tmp/ (the image has no /tmp). It is an adapted copy of
// modules/chat/internal/files: a module cannot import the internal
// package of another one.
//
// An upload is streamed into a temporary file, synced and renamed into
// place; only then does the transaction commit that refers to it.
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
	"strings"
	"sync"
	"time"
)

// SweepAge is how old a file without row must be before the hourly Sweep
// deletes it; at the start, before any upload runs, everything goes.
const SweepAge = time.Hour

// copyBuffer is the buffer size of all copies; buffers are pooled so an
// upload costs no memory in proportion to its size.
const copyBuffer = 32 << 10

var buffers = sync.Pool{New: func() any { b := make([]byte, copyBuffer); return &b }}

var (
	// ErrMissing means the file of a content is not there.
	ErrMissing = errors.New("files: content missing")
	// ErrTooLarge means an upload longer than its limit.
	ErrTooLarge = errors.New("files: content too large")
	// ErrUnsupported means a content that is no PDF, JPEG, PNG or WebP,
	// or an image whose structure cannot be read.
	ErrUnsupported = errors.New("files: unsupported type")
)

// Store is what the package needs of the database (*store.Store).
type Store interface {
	DeleteUnreferencedBlobs(ctx context.Context) ([]string, error)
	HasBlob(ctx context.Context, sum string) (bool, error)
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

// WriteError is an error writing to the volume (as opposed to reading
// the request).
type WriteError struct{ Err error }

func (e *WriteError) Error() string { return e.Err.Error() }
func (e *WriteError) Unwrap() error { return e.Err }

// Types are the media types a receipt may have, sniffed from its content.
var Types = []string{"application/pdf", "image/jpeg", "image/png", "image/webp"}

// imageTypes are shown inline; everything else is a file to save.
var imageTypes = map[string]bool{"image/jpeg": true, "image/png": true, "image/webp": true}

// Detect sniffs the type of content from its first bytes; extension and
// the type a client claims do not count. ok is false for anything but
// PDF, JPEG, PNG and WebP: HEIC, HTML, SVG, archives and the rest.
func Detect(head []byte) (typ string, ok bool) {
	typ, _, err := mime.ParseMediaType(http.DetectContentType(head))
	if err != nil {
		return "application/octet-stream", false
	}
	for _, t := range Types {
		if t == typ {
			return typ, true
		}
	}
	return typ, false
}

// Temp is a received upload in a temporary file: Keep puts it in place.
type Temp struct {
	Path   string
	SHA256 string
	Size   int64
	Type   string
}

// limitReader returns ErrTooLarge as soon as more than n bytes come.
type limitReader struct {
	r io.Reader
	n int64
}

func (l *limitReader) Read(p []byte) (int, error) {
	if int64(len(p)) > l.n+1 {
		p = p[:l.n+1]
	}
	k, err := l.r.Read(p)
	l.n -= int64(k)
	if l.n < 0 {
		return k, ErrTooLarge
	}
	return k, err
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

// WriteAt patches the file, which must be an io.WriterAt.
func (c *countingWriter) WriteAt(p []byte, off int64) (int, error) {
	n, err := c.w.(io.WriterAt).WriteAt(p, off)
	if err != nil {
		c.err = err
	}
	return n, err
}

// onlyWriter hides io.ReaderFrom, so io.CopyBuffer uses the pooled
// buffer instead of a fresh one.
type onlyWriter struct{ io.Writer }
type onlyReader struct{ io.Reader }

// Receive streams src, at most max bytes, into a new synced temporary
// file and returns it with the hash of what was written. The type is
// sniffed from the first bytes before anything is written: anything but
// PDF, JPEG, PNG and WebP is ErrUnsupported. An image is written without
// its metadata (Exif, XMP: GPS position, camera, time; StripJPEG,
// StripPNG, StripWebP) and without anything after its end; the hash is
// that of the cleaned file. More
// than max bytes is ErrTooLarge, errors writing are *WriteError, and on
// any error nothing is left behind.
func (d *Dir) Receive(src io.Reader, max int64) (Temp, error) {
	lr := &limitReader{r: src, n: max}
	head := make([]byte, 512)
	n, err := io.ReadFull(lr, head)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Temp{}, err
	}
	head = head[:n]
	typ, ok := Detect(head)
	if !ok {
		return Temp{}, ErrUnsupported
	}
	f, err := os.CreateTemp(d.tmp, "u-*")
	if err != nil {
		return Temp{}, &WriteError{pathless("create", err)}
	}
	path := f.Name()
	fail := func(err error) (Temp, error) {
		_ = f.Close()
		_ = os.Remove(path)
		return Temp{}, err
	}
	h := sha256.New()
	cw := &countingWriter{w: f}
	out := io.MultiWriter(cw, h)
	in := io.MultiReader(strings.NewReader(string(head)), lr)
	buf := buffers.Get().(*[]byte)
	defer buffers.Put(buf)
	switch typ {
	case "image/jpeg":
		err = StripJPEG(out, in)
	case "image/png":
		err = StripPNG(out, in)
	case "image/webp":
		// The size in the header changes at the end: hashed below.
		err = StripWebP(cw, cw, in)
	default:
		_, err = io.CopyBuffer(onlyWriter{out}, onlyReader{in}, *buf)
	}
	if err == nil && typ != "application/pdf" {
		// The rest after the end of the image is dropped, but it counts.
		_, err = io.CopyBuffer(io.Discard, onlyReader{lr}, *buf)
	}
	if cw.err != nil {
		return fail(&WriteError{pathless("write", cw.err)})
	}
	if err != nil {
		return fail(err)
	}
	if typ == "image/webp" {
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return fail(&WriteError{pathless("seek", err)})
		}
		if _, err := io.CopyBuffer(h, onlyReader{f}, *buf); err != nil {
			return fail(&WriteError{pathless("read", err)})
		}
	}
	if err := f.Sync(); err != nil {
		return fail(&WriteError{pathless("sync", err)})
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(path)
		return Temp{}, &WriteError{pathless("close", err)}
	}
	return Temp{Path: path, SHA256: hex.EncodeToString(h.Sum(nil)), Size: cw.n, Type: typ}, nil
}

// RemoveTemp deletes a temporary file of Receive, if it is still there.
func (d *Dir) RemoveTemp(t Temp) {
	if t.Path != "" && filepath.Dir(t.Path) == d.tmp {
		_ = os.Remove(t.Path)
	}
}

// Keep puts the synced file at tmp in place as content sum and then runs
// commit, which records the reference in the database. If the content is
// there already, tmp is deleted instead. Both happen under the lock, so
// no Collect or Sweep runs in between. If commit fails, a file just put
// in place goes at once unless a row for it exists (st.HasBlob); then it
// is that row's file now, and if the check fails, Sweep removes it later.
// tmp is gone afterwards in every case.
func (d *Dir) Keep(ctx context.Context, st Store, tmp, sum string, commit func() error) error {
	if !ValidSum(sum) {
		_ = os.Remove(tmp)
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
			_ = os.Remove(tmp)
			return &WriteError{pathless("create directory", err)}
		}
		if err := os.Rename(tmp, final); err != nil {
			_ = os.Remove(tmp)
			return &WriteError{pathless("rename", err)}
		}
		if err := syncDir(dir); err != nil {
			_ = os.Remove(final)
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
		_ = os.Remove(tmp)
		return pathless("stat", err)
	}
	err = commit()
	if rerr := os.Remove(tmp); err == nil && rerr != nil {
		return pathless("remove duplicate", rerr)
	}
	return err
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

// Collect deletes the files of contents no attachment uses any more,
// after the commit that recorded that (st.DeleteUnreferencedBlobs). It
// returns how many went.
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

// Sweep deletes what no row refers to and was last changed before
// cutoff: temporary files of interrupted uploads and contents without
// attachment. At the start, before any upload runs, the cutoff is now;
// later SweepAge before now. It returns how many went.
func (d *Dir) Sweep(ctx context.Context, st Store, cutoff time.Time) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	old := func(e fs.DirEntry) bool {
		info, err := e.Info()
		return err == nil && !info.ModTime().After(cutoff)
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
		if !e.IsDir() && old(e) {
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
	ID     string
	SHA256 string
	Name   string
}

// Serve sends the content of dl with Range support, without reading it
// into memory. The type is sniffed from the content again: JPEG, PNG and
// WebP go out inline, PDF as a file to save (attachment), anything else
// as application/octet-stream to save. nosniff and a sandbox CSP keep a
// browser from running anything in the module's origin; no cache keeps
// it. ErrMissing (or another error) means nothing was written.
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
	typ, ok := Detect(head[:n])
	disposition := "attachment"
	switch {
	case !ok:
		typ = "application/octet-stream"
	case imageTypes[typ]:
		disposition = "inline"
	}
	if v := mime.FormatMediaType(disposition, map[string]string{"filename": dl.Name}); v != "" {
		disposition = v
	}
	h := w.Header()
	h.Set("Content-Type", typ)
	h.Set("Content-Disposition", disposition)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Cache-Control", "no-store")
	h.Set("ETag", `"`+dl.ID+`"`)
	http.ServeContent(w, r, "", time.Time{}, f)
	return nil
}
