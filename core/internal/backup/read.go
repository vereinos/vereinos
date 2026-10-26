package backup

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"

	"filippo.io/age"
)

// Size limits of the fixed entries.
const (
	maxManifest  = 64 << 10
	maxChecksums = 16 << 20
)

// Handler receives the content of a backup while Read checks it.
type Handler struct {
	// Manifest, if set, gets manifest.json before any data. An error stops
	// Read and is returned unchanged.
	Manifest func(Manifest) error
	// Entry, if set, gets every data entry in order; r yields its content,
	// the part Entry does not read is skipped. An error stops Read and is
	// returned unchanged, unless reading r failed: then Read returns that
	// failure, which wraps ErrCorrupt.
	Entry func(name string, size int64, r io.Reader) error
}

// ReadFile is Read on the file at path. The entries of the tar may not
// claim more bytes than the file has: an uncompressed tar inside age is
// never larger than the file.
func ReadFile(path string, ids []age.Identity, h Handler) (Manifest, map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return Manifest{}, nil, err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return Manifest{}, nil, err
	}
	return read(f, info.Size(), ids, h)
}

// Read decrypts the backup from src with one of ids and checks it in one
// pass: age authenticates every chunk and notices a cut-off end, then the
// layout (manifest.json first, checksums.json last, regular files with
// clean names in between) and the SHA-256 of every entry. It returns the
// manifest and the checksums. A damaged backup gives an error wrapping
// ErrCorrupt, no matching identity ErrWrongIdentity. Read never writes
// anything itself; h decides what happens with the content.
func Read(src io.Reader, ids []age.Identity, h Handler) (Manifest, map[string]string, error) {
	return read(src, -1, ids, h)
}

// read is Read; srcSize, if not negative, is the size of src and bounds
// the sizes the tar headers claim.
func read(src io.Reader, srcSize int64, ids []age.Identity, h Handler) (Manifest, map[string]string, error) {
	if len(ids) == 0 {
		return Manifest{}, nil, usagef("no identity given")
	}
	plain, err := age.Decrypt(src, ids...)
	if err != nil {
		var nomatch *age.NoIdentityMatchError
		if errors.As(err, &nomatch) {
			return Manifest{}, nil, ErrWrongIdentity
		}
		return Manifest{}, nil, corruptf("cannot read the encryption header: %v", err)
	}
	// tar may hand out bytes it never read (sparse files): what the
	// entries deliver is checked against what tar took from age.
	counted := &countReader{r: plain}
	tr := tar.NewReader(counted)
	var claimed int64
	next := func() (*tar.Header, error) {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil, corruptf("the backup ends too early (no %s)", ChecksumsName)
		}
		if err != nil {
			return nil, corruptf("%v", err)
		}
		if hdr.Typeflag != tar.TypeReg || !fs.ValidPath(hdr.Name) || hdr.Name == "." || hdr.Size < 0 {
			return nil, corruptf("unexpected entry %q", hdr.Name)
		}
		// archive/tar turns PAX sparse files into regular entries whose
		// holes it fills with zeros: a few bytes could claim terabytes.
		for k := range hdr.PAXRecords {
			if strings.HasPrefix(k, "GNU.sparse.") {
				return nil, corruptf("entry %q is a sparse file", hdr.Name)
			}
		}
		claimed += hdr.Size
		if srcSize >= 0 && (hdr.Size > srcSize || claimed > srcSize) {
			return nil, corruptf("entry %q claims more bytes than the backup has", hdr.Name)
		}
		return hdr, nil
	}

	hdr, err := next()
	if err != nil {
		return Manifest{}, nil, err
	}
	if hdr.Name != ManifestName {
		return Manifest{}, nil, corruptf("first entry is %q, not %s", hdr.Name, ManifestName)
	}
	data, err := readSmall(tr, hdr, maxManifest)
	if err != nil {
		return Manifest{}, nil, err
	}
	var m Manifest
	if err := json.Unmarshal(data, &m); err != nil {
		return Manifest{}, nil, corruptf("%s: %v", ManifestName, err)
	}
	if err := m.check(); err != nil {
		return m, nil, corruptf("%s: %v", ManifestName, err)
	}
	computed := map[string]string{ManifestName: sum(data)}
	if h.Manifest != nil {
		if err := h.Manifest(m); err != nil {
			return m, nil, err
		}
	}

	var stored checksums
	for {
		hdr, err := next()
		if err != nil {
			return m, nil, err
		}
		if hdr.Name == ChecksumsName {
			data, err := readSmall(tr, hdr, maxChecksums)
			if err != nil {
				return m, nil, err
			}
			if err := json.Unmarshal(data, &stored); err != nil {
				return m, nil, corruptf("%s: %v", ChecksumsName, err)
			}
			break
		}
		if _, dup := computed[hdr.Name]; dup {
			return m, nil, corruptf("entry %q appears twice", hdr.Name)
		}
		hash := sha256.New()
		rec := &recordReader{r: tr, counted: counted}
		in := io.TeeReader(rec, hash)
		var herr error
		if h.Entry != nil {
			herr = h.Entry(hdr.Name, hdr.Size, in)
		}
		if herr == nil {
			_, herr = io.Copy(io.Discard, in)
		}
		if rec.err != nil {
			return m, nil, corruptf("%s: %v", hdr.Name, rec.err)
		}
		if herr != nil {
			return m, nil, herr
		}
		computed[hdr.Name] = hex.EncodeToString(hash.Sum(nil))
	}
	if _, err := tr.Next(); !errors.Is(err, io.EOF) {
		return m, nil, corruptf("data after %s", ChecksumsName)
	}
	// Reading to the end makes age check the last chunk: only then is a
	// cut-off file noticed.
	if _, err := io.Copy(io.Discard, plain); err != nil {
		return m, nil, corruptf("%v", err)
	}
	if err := compareSums(computed, stored.SHA256); err != nil {
		return m, nil, err
	}
	return m, computed, nil
}

// ReadManifest decrypts only as far as manifest.json and returns it; the
// rest of the backup is not checked.
func ReadManifest(src io.Reader, ids []age.Identity) (Manifest, error) {
	var got Manifest
	_, _, err := Read(src, ids, Handler{Manifest: func(m Manifest) error {
		got = m
		return errStop
	}})
	if errors.Is(err, errStop) {
		return got, nil
	}
	return Manifest{}, err
}

var errStop = errors.New("stop")

func compareSums(computed, stored map[string]string) error {
	names := make([]string, 0, len(computed))
	for n := range computed {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		want, ok := stored[n]
		if !ok {
			return corruptf("%s lacks the checksum of %s", ChecksumsName, n)
		}
		if want != computed[n] {
			return corruptf("checksum of %s does not match", n)
		}
	}
	for n := range stored {
		if _, ok := computed[n]; !ok {
			return corruptf("%s names %s, which is missing", ChecksumsName, n)
		}
	}
	return nil
}

func readSmall(tr *tar.Reader, hdr *tar.Header, limit int64) ([]byte, error) {
	if hdr.Size > limit {
		return nil, corruptf("%s is too large", hdr.Name)
	}
	var buf bytes.Buffer
	if _, err := io.Copy(&buf, tr); err != nil {
		return nil, corruptf("%s: %v", hdr.Name, err)
	}
	return buf.Bytes(), nil
}

func sum(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// recordReader keeps the first error other than io.EOF that r returns.
// It also fails once the entries together delivered more bytes than tar
// read from counted, which only an entry without real data can do.
type recordReader struct {
	r       io.Reader
	counted *countReader
	err     error
}

func (r *recordReader) Read(p []byte) (int, error) {
	n, err := r.r.Read(p)
	r.counted.delivered += int64(n)
	if r.counted.delivered > r.counted.n && err == nil {
		err = errors.New("an entry yields more bytes than the backup holds")
	}
	if err != nil && !errors.Is(err, io.EOF) && r.err == nil {
		r.err = err
	}
	return n, err
}

// countReader counts the bytes read from r (n) and those the entries
// handed on (delivered).
type countReader struct {
	r            io.Reader
	n, delivered int64
}

func (c *countReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}
