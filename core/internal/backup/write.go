package backup

import (
	"archive/tar"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"filippo.io/age"
)

// Entry is one file of a backup: Name inside the archive (slash-separated,
// relative), Path on disk.
type Entry struct {
	Name string
	Path string
}

// Result describes a written backup.
type Result struct {
	// Path is the absolute path of the archive.
	Path string
	// Size is its size in bytes.
	Size int64
}

// checksums is checksums.json: the SHA-256 (hex) of every entry before it,
// manifest.json included.
type checksums struct {
	SHA256 map[string]string `json:"sha256"`
}

// Create writes the backup of m and entries to dir, encrypted to
// recipients, and next to it the checksum file. Both are written as .part
// files with mode 0600, synced and then renamed; on error no .part file
// stays behind. A backup with the same name must not exist yet.
func Create(dir string, recipients []age.Recipient, m Manifest, entries []Entry) (Result, error) {
	m.Format = Format
	m.CreatedAt = m.CreatedAt.UTC().Truncate(time.Second)
	if err := m.check(); err != nil {
		return Result{}, fmt.Errorf("backup: manifest: %w", err)
	}
	if len(recipients) == 0 {
		return Result{}, usagef("no recipients")
	}
	seen := map[string]bool{ManifestName: true, ChecksumsName: true}
	for _, e := range entries {
		if !fs.ValidPath(e.Name) || e.Name == "." || seen[e.Name] {
			return Result{}, fmt.Errorf("backup: invalid or repeated entry name %q", e.Name)
		}
		seen[e.Name] = true
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return Result{}, err
	}
	name := FileName(m.Kind, m.CreatedAt)
	final := filepath.Join(dir, name)
	for _, p := range []string{final, final + SumSuffix} {
		if _, err := os.Lstat(p); err == nil {
			return Result{}, fmt.Errorf("backup: %s exists already; try again in a second", p)
		}
	}

	part, sumPart := final+partSuffix, final+SumSuffix+partSuffix
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = f.Close()
			_ = os.Remove(part)
			_ = os.Remove(sumPart)
		}
	}()

	outer := sha256.New()
	cw := &countWriter{w: io.MultiWriter(f, outer)}
	aw, err := age.Encrypt(cw, recipients...)
	if err != nil {
		return Result{}, usagef("encrypt: %v", err)
	}
	tw := tar.NewWriter(aw)
	sums := checksums{SHA256: map[string]string{}}
	mdata, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return Result{}, err
	}
	if err := writeBytes(tw, ManifestName, append(mdata, '\n'), m.CreatedAt, sums); err != nil {
		return Result{}, err
	}
	for _, e := range entries {
		if err := writeFile(tw, e, m.CreatedAt, sums); err != nil {
			return Result{}, err
		}
	}
	sdata, err := json.MarshalIndent(sums, "", "  ")
	if err != nil {
		return Result{}, err
	}
	if err := writeBytes(tw, ChecksumsName, append(sdata, '\n'), m.CreatedAt, checksums{}); err != nil {
		return Result{}, err
	}
	if err := tw.Close(); err != nil {
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	if err := aw.Close(); err != nil {
		return Result{}, fmt.Errorf("backup: encrypt: %w", err)
	}
	if err := f.Sync(); err != nil {
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	if err := f.Close(); err != nil {
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	line := hex.EncodeToString(outer.Sum(nil)) + "  " + name + "\n"
	if err := writeSynced(sumPart, []byte(line)); err != nil {
		return Result{}, err
	}
	// The checksum file first: an archive without it never appears.
	if err := os.Rename(sumPart, final+SumSuffix); err != nil {
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	if err := os.Rename(part, final); err != nil {
		_ = os.Remove(final + SumSuffix)
		return Result{}, fmt.Errorf("backup: %w", err)
	}
	ok = true
	syncDir(dir)
	return Result{Path: final, Size: cw.n}, nil
}

func writeBytes(tw *tar.Writer, name string, data []byte, mtime time.Time, sums checksums) error {
	if err := tw.WriteHeader(header(name, int64(len(data)), mtime)); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if _, err := tw.Write(data); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	if sums.SHA256 != nil {
		sum := sha256.Sum256(data)
		sums.SHA256[name] = hex.EncodeToString(sum[:])
	}
	return nil
}

// writeFile copies the file of e into the archive. A file that changes its
// size while it is read is an error.
func writeFile(tw *tar.Writer, e Entry, mtime time.Time, sums checksums) error {
	f, err := os.Open(e.Path)
	if err != nil {
		return fmt.Errorf("backup: %s: %w", e.Name, err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return fmt.Errorf("backup: %s: %w", e.Name, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("backup: %s is not a regular file", e.Name)
	}
	if err := tw.WriteHeader(header(e.Name, info.Size(), mtime)); err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	h := sha256.New()
	n, err := io.Copy(tw, io.TeeReader(f, h))
	if err != nil {
		return fmt.Errorf("backup: %s: %w", e.Name, err)
	}
	if n != info.Size() {
		return fmt.Errorf("backup: %s changed while it was read", e.Name)
	}
	sums.SHA256[e.Name] = hex.EncodeToString(h.Sum(nil))
	return nil
}

func header(name string, size int64, mtime time.Time) *tar.Header {
	return &tar.Header{Typeflag: tar.TypeReg, Name: name, Size: size, Mode: 0o600, ModTime: mtime}
}

// writeSynced creates path exclusively with mode 0600, writes data and syncs.
func writeSynced(path string, data []byte) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return fmt.Errorf("backup: %w", err)
	}
	_, werr := f.Write(data)
	if werr == nil {
		werr = f.Sync()
	}
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return fmt.Errorf("backup: %w", werr)
	}
	return nil
}

// syncDir makes renames in dir durable where the system allows it.
func syncDir(dir string) {
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
}

type countWriter struct {
	w io.Writer
	n int64
}

func (c *countWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// SumFile checks the checksum file next to the archive at path. present is
// false if there is none. A mismatch or a malformed checksum file gives an
// error wrapping ErrCorrupt.
func SumFile(path string) (present bool, err error) {
	data, err := os.ReadFile(path + SumSuffix)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	want, name, ok := parseSumLine(string(data))
	if !ok {
		return true, corruptf("%s%s is not a sha256sum line", filepath.Base(path), SumSuffix)
	}
	if name != filepath.Base(path) {
		return true, corruptf("%s%s names %q", filepath.Base(path), SumSuffix, name)
	}
	f, err := os.Open(path)
	if err != nil {
		return true, err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return true, err
	}
	if hex.EncodeToString(h.Sum(nil)) != want {
		return true, corruptf("the checksum in %s%s does not match the file (changed or incomplete copy)", filepath.Base(path), SumSuffix)
	}
	return true, nil
}

// parseSumLine reads "<64 hex>  <name>" or "<64 hex> *<name>" (binary mode).
func parseSumLine(s string) (sum, name string, ok bool) {
	s = strings.TrimSuffix(strings.TrimSuffix(s, "\n"), "\r")
	if len(s) < 66 || s[64] != ' ' || (s[65] != ' ' && s[65] != '*') {
		return "", "", false
	}
	sum = s[:64]
	if _, err := hex.DecodeString(sum); err != nil || sum != strings.ToLower(sum) {
		return "", "", false
	}
	return sum, s[66:], s[66:] != ""
}
