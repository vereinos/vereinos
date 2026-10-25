package inbox

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"time"
)

// pdfMagic is how every PDF starts.
var pdfMagic = []byte("%PDF-")

// tempPrefix marks uploads that are not committed yet.
const tempPrefix = ".upload-"

// fileGrace is how old a file without document (or an upload left by a
// crash) must be before the purge removes it, so it never races with an
// upload whose transaction has not committed yet.
const fileGrace = time.Hour

var finalName = regexp.MustCompile(`^[0-9a-f]{64}\.pdf$`)

func filePath(dir, sha string) string { return filepath.Join(dir, sha+".pdf") }

// upload is a PDF written to a temporary file in the directory.
type upload struct {
	tmp  string
	sha  string
	size int64
}

// headWriter keeps the first bytes written to it.
type headWriter struct{ b []byte }

func (h *headWriter) Write(p []byte) (int, error) {
	if n := len(pdfMagic) - len(h.b); n > 0 {
		h.b = append(h.b, p[:min(n, len(p))]...)
	}
	return len(p), nil
}

// receive writes r to a temporary file while hashing it. It returns
// ErrTooLarge beyond MaxFileSize and ErrNotPDF without %PDF-; then no file
// stays behind. The file is synced and read-only.
func (s *Service) receive(r io.Reader) (upload, error) {
	if err := os.MkdirAll(s.dir, 0o700); err != nil {
		return upload{}, fmt.Errorf("inbox: directory: %w", err)
	}
	f, err := os.CreateTemp(s.dir, tempPrefix+"*")
	if err != nil {
		return upload{}, fmt.Errorf("inbox: temporary file: %w", err)
	}
	u := upload{tmp: f.Name()}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(u.tmp)
		}
	}()
	h := sha256.New()
	head := &headWriter{}
	n, err := io.Copy(io.MultiWriter(f, h, head), io.LimitReader(r, MaxFileSize+1))
	if err != nil {
		return upload{}, fmt.Errorf("inbox: receive: %w", err)
	}
	switch {
	case n > MaxFileSize:
		return upload{}, ErrTooLarge
	case !bytes.Equal(head.b, pdfMagic):
		return upload{}, ErrNotPDF
	}
	if err := f.Sync(); err != nil {
		return upload{}, fmt.Errorf("inbox: sync: %w", err)
	}
	if err := f.Close(); err != nil {
		return upload{}, fmt.Errorf("inbox: close: %w", err)
	}
	if err := os.Chmod(u.tmp, 0o400); err != nil {
		return upload{}, fmt.Errorf("inbox: chmod: %w", err)
	}
	ok = true
	u.sha, u.size = hex.EncodeToString(h.Sum(nil)), n
	return u, nil
}

// discard removes the temporary file if it is still there.
func (s *Service) discard(u upload) {
	if u.tmp != "" {
		_ = removeFile(u.tmp)
	}
}

// commit moves the upload to <sha256>.pdf. If a file with that content is
// there already and still matches hash and size, the upload goes and the
// stored file stays (one file per content); its modification time is
// renewed, so fileGrace protects it as a file just stored. A damaged file
// is replaced by the upload. The caller holds s.files for reading until
// the document is stored, so the purge cannot remove the file in between.
func (s *Service) commit(u *upload) error {
	final := filePath(s.dir, u.sha)
	if _, err := os.Stat(final); err == nil {
		f, err := s.openChecked(u.sha, u.size)
		if err == nil {
			_ = f.Close()
			now := s.now()
			if err := os.Chtimes(final, now, now); err != nil {
				return fmt.Errorf("inbox: renew file: %w", err)
			}
			s.discard(*u)
			u.tmp = ""
			return nil
		}
		if !errors.Is(err, ErrFileCorrupt) {
			return err
		}
		s.log.Warn("inbox: stored file does not match its hash, replaced by the upload")
		// Windows does not rename over a read-only file.
		if err := removeFile(final); err != nil && !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("inbox: replace file: %w", err)
		}
	}
	if err := os.Rename(u.tmp, final); err != nil {
		// A delivery of the same content at the same time may have
		// stored it first; Windows then refuses the rename.
		if f, cerr := s.openChecked(u.sha, u.size); cerr == nil {
			_ = f.Close()
			s.discard(*u)
			u.tmp = ""
			return nil
		}
		return fmt.Errorf("inbox: store file: %w", err)
	}
	u.tmp = ""
	return syncDir(s.dir)
}

// syncDir makes the rename durable. Windows cannot sync a directory; its
// file system orders the rename itself.
func syncDir(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return fmt.Errorf("inbox: sync directory: %w", err)
	}
	defer d.Close()
	if err := d.Sync(); err != nil {
		return fmt.Errorf("inbox: sync directory: %w", err)
	}
	return nil
}

// removeFile deletes a read-only file; Windows refuses that without write
// permission.
func removeFile(path string) error {
	_ = os.Chmod(path, 0o600)
	return os.Remove(path)
}

// openVerified opens the PDF of a document and checks it against the
// stored hash and size before anything goes out. It returns
// ErrFileCorrupt for a missing or changed file and logs it with the ID of
// the document, which names no person. The caller closes the file.
func (s *Service) openVerified(ctx context.Context, documentID, sha string, size int64) (*os.File, error) {
	f, err := s.openChecked(sha, size)
	if errors.Is(err, ErrFileCorrupt) {
		s.log.ErrorContext(ctx, "inbox: stored file does not match its hash", "document", documentID)
	}
	return f, err
}

func (s *Service) openChecked(sha string, size int64) (*os.File, error) {
	f, err := os.Open(filePath(s.dir, sha))
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrFileCorrupt
	}
	if err != nil {
		return nil, fmt.Errorf("inbox: open file: %w", err)
	}
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err == nil && (n != size || hex.EncodeToString(h.Sum(nil)) != sha) {
		err = ErrFileCorrupt
	}
	if err == nil {
		_, err = f.Seek(0, io.SeekStart)
	}
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// removeOrphans deletes PDFs no document names any more and uploads left
// behind, if older than fileGrace. It returns how many files went.
func (s *Service) removeOrphans(referenced map[string]bool) (int, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("inbox: read directory: %w", err)
	}
	cutoff := s.now().Add(-fileGrace)
	n := 0
	for _, e := range entries {
		name := e.Name()
		orphan := strings.HasPrefix(name, tempPrefix) ||
			(finalName.MatchString(name) && !referenced[strings.TrimSuffix(name, ".pdf")])
		if !orphan || e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		if err := removeFile(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
			return n, fmt.Errorf("inbox: remove file: %w", err)
		}
		n++
	}
	return n, nil
}
