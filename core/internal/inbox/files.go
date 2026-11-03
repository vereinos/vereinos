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
// is moved to damaged/ for the board to inspect and replaced by the
// upload. The caller holds s.files for reading until the document is
// stored, so the purge cannot remove the file in between.
func (s *Service) commit(u *upload) error {
	final := filePath(s.dir, u.sha)
	if _, err := os.Stat(final); err == nil {
		f, err := s.openChecked(u.sha, u.size)
		if err == nil {
			_ = f.Close()
			// Only a second guard: the lock already keeps the purge away,
			// so a file whose time cannot be set (say, owned by an earlier
			// service account) does not stop the delivery.
			now := s.now()
			if err := s.touch(final, now, now); err != nil {
				s.log.Warn("inbox: could not renew the time of a stored file", "sha256", u.sha, "error", err)
			}
			s.discard(*u)
			u.tmp = ""
			return nil
		}
		if !errors.Is(err, ErrFileCorrupt) {
			return err
		}
		name, err := s.quarantine(final, u.sha)
		if err != nil {
			return err
		}
		if name != "" {
			s.log.Warn("inbox: stored file does not match its hash, moved to damaged/ and replaced by the upload",
				"sha256", u.sha, "damaged", name)
		}
	}
	stored, err := s.moveIn(u)
	if err != nil {
		return err
	}
	if !stored {
		s.discard(*u)
		u.tmp = ""
		return nil
	}
	u.tmp = ""
	return syncDir(s.dir)
}

// renameWaits are the pauses between the tries to move an upload: five
// tries, 150 ms in all.
var renameWaits = []time.Duration{10 * time.Millisecond, 20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond}

// moveIn moves the upload to its final name. It reports false if instead
// a delivery of the same content at the same time stored the file: on
// Windows the rename fails while that delivery creates the target or
// holds it open, so a refused rename looks again for a complete file and
// tries anew a few times before it gives up.
func (s *Service) moveIn(u *upload) (bool, error) {
	final := filePath(s.dir, u.sha)
	tries := len(renameWaits) + 1
	var err error
	for try := range tries {
		if try > 0 {
			time.Sleep(renameWaits[try-1])
		}
		if err = s.rename(u.tmp, final); err == nil {
			return true, nil
		}
		if f, cerr := s.openChecked(u.sha, u.size); cerr == nil {
			_ = f.Close()
			return false, nil
		}
	}
	s.log.Warn("inbox: could not store a file", "sha256", u.sha, "tries", tries)
	return false, fmt.Errorf("inbox: store file: %w", err)
}

// damagedDir, below the inbox directory, keeps stored files that no longer
// matched their hash. Neither the purge nor verify looks into it; the
// board inspects its files and removes them by hand.
const damagedDir = "damaged"

// quarantine moves the damaged file at path to
// damaged/<sha256>-<time>.pdf, read-only, and returns the new file name.
// It returns "" if the file is gone already (a delivery at the same time
// moved it).
func (s *Service) quarantine(path, sha string) (string, error) {
	dir := filepath.Join(s.dir, damagedDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("inbox: damaged directory: %w", err)
	}
	stamp := s.now().UTC().Format("20060102T150405.000000000Z")
	name := sha + "-" + stamp + ".pdf"
	for i := 1; ; i++ {
		if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, os.ErrNotExist) {
			break
		}
		name = fmt.Sprintf("%s-%s-%d.pdf", sha, stamp, i)
	}
	target := filepath.Join(dir, name)
	if err := os.Rename(path, target); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", fmt.Errorf("inbox: move damaged file: %w", err)
	}
	if err := os.Chmod(target, 0o400); err != nil {
		return "", fmt.Errorf("inbox: protect damaged file: %w", err)
	}
	if err := syncDir(dir); err != nil {
		return "", err
	}
	return name, nil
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
