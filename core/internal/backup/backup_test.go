package backup

import (
	"archive/tar"
	"bytes"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"filippo.io/age"
)

var created = time.Date(2026, 10, 26, 3, 15, 0, 0, time.UTC)

// keypair returns a fresh post-quantum identity and its recipient; no key
// is ever stored in the repository.
func keypair(t *testing.T) (*age.HybridIdentity, age.Recipient) {
	t.Helper()
	id, err := age.GenerateHybridIdentity()
	if err != nil {
		t.Fatal(err)
	}
	return id, id.Recipient()
}

func privateTemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	return dir
}

func put(t *testing.T, path string, data []byte) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

// fixture writes three files, one of them larger than an age chunk (64 KiB).
func fixture(t *testing.T) (entries []Entry, content map[string][]byte) {
	t.Helper()
	src := t.TempDir()
	big := make([]byte, 200_000)
	_, _ = rand.Read(big)
	content = map[string][]byte{
		"core.db":                   big,
		"core.key":                  bytes.Repeat([]byte{7}, 32),
		"inbox/" + hexName + ".pdf": []byte("%PDF-1.7\nhello\n%%EOF\n"),
	}
	for _, name := range []string{"core.db", "core.key", "inbox/" + hexName + ".pdf"} {
		p := filepath.Join(src, filepath.FromSlash(name))
		put(t, p, content[name])
		entries = append(entries, Entry{Name: name, Path: p})
	}
	return entries, content
}

const hexName = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func coreManifest() Manifest {
	return Manifest{Kind: KindCore, CreatedAt: created, Program: "test", SchemaVersion: 26}
}

func readAll(t *testing.T, path string, ids ...age.Identity) (Manifest, map[string][]byte, error) {
	t.Helper()
	got := map[string][]byte{}
	m, _, err := ReadFile(path, ids, Handler{Entry: func(name string, _ int64, r io.Reader) error {
		data, err := io.ReadAll(r)
		got[name] = data
		return err
	}})
	return m, got, err
}

func TestRoundTrip(t *testing.T) {
	id, rcpt := keypair(t)
	dir := privateTemp(t)
	entries, content := fixture(t)
	res, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if want := filepath.Join(dir, "vereinos-core-20261026T031500Z.tar.age"); res.Path != want {
		t.Fatalf("path %s, want %s", res.Path, want)
	}
	if fi, err := os.Stat(res.Path); err != nil || fi.Size() != res.Size {
		t.Fatalf("size %d, stat %v %v", res.Size, fi, err)
	}
	if runtime.GOOS != "windows" {
		for _, p := range []string{res.Path, res.Path + SumSuffix} {
			if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
				t.Errorf("%s: %v %v, want 0600", p, fi.Mode(), err)
			}
		}
	}
	if present, err := SumFile(res.Path); !present || err != nil {
		t.Fatalf("SumFile: %v %v", present, err)
	}
	m, got, err := readAll(t, res.Path, id)
	if err != nil {
		t.Fatal(err)
	}
	if m.Kind != KindCore || !m.CreatedAt.Equal(created) || m.SchemaVersion != 26 || m.Format != Format || m.Program != "test" {
		t.Fatalf("manifest %+v", m)
	}
	if len(got) != len(content) {
		t.Fatalf("entries %v", slices.Collect(func(yield func(string) bool) {
			for k := range got {
				yield(k)
			}
		}))
	}
	for name, want := range content {
		if !bytes.Equal(got[name], want) {
			t.Errorf("%s differs", name)
		}
	}
	m2, err := ReadManifest(mustOpen(t, res.Path), []age.Identity{id})
	if err != nil || m2.Kind != KindCore {
		t.Fatalf("ReadManifest: %+v %v", m2, err)
	}
	assertNoPart(t, dir)
}

func mustOpen(t *testing.T, path string) io.Reader {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(data)
}

func assertNoPart(t *testing.T, dir string) {
	t.Helper()
	files, _ := filepath.Glob(filepath.Join(dir, "*.part"))
	if len(files) > 0 {
		t.Fatalf(".part files left: %v", files)
	}
}

// The X25519 type (age1…) is accepted as well.
func TestRoundTripX25519(t *testing.T) {
	id, err := age.GenerateX25519Identity()
	if err != nil {
		t.Fatal(err)
	}
	dir := privateTemp(t)
	entries, _ := fixture(t)
	res, err := Create(dir, []age.Recipient{id.Recipient()}, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := readAll(t, res.Path, id); err != nil {
		t.Fatal(err)
	}
}

func TestDamaged(t *testing.T) {
	id, rcpt := keypair(t)
	entries, _ := fixture(t)
	dir := privateTemp(t)
	res, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	orig, err := os.ReadFile(res.Path)
	if err != nil {
		t.Fatal(err)
	}
	flip := func(pos int) []byte {
		b := slices.Clone(orig)
		b[pos] ^= 0x01
		return b
	}
	cases := map[string][]byte{
		"byte in the header":      flip(20),
		"byte in the first chunk": flip(len(orig) / 4),
		"byte in the last chunk":  flip(len(orig) - 10),
		"cut at a chunk boundary": orig[:chunkBoundary(t, orig)],
		"cut in the middle":       orig[:len(orig)/2],
		"cut by one byte":         orig[:len(orig)-1],
		"appended bytes":          append(slices.Clone(orig), 0),
		"not an age file":         []byte("hello world\n"),
		"empty":                   {},
	}
	for name, data := range cases {
		t.Run(name, func(t *testing.T) {
			p := filepath.Join(t.TempDir(), filepath.Base(res.Path))
			put(t, p, data)
			// The age layer must notice without the checksum file.
			if _, _, err := readAll(t, p, id); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("Read: %v, want ErrCorrupt", err)
			}
			if err := os.WriteFile(p+SumSuffix, mustRead(t, res.Path+SumSuffix), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := SumFile(p); !errors.Is(err, ErrCorrupt) {
				t.Fatalf("SumFile: %v, want ErrCorrupt", err)
			}
		})
	}
}

// chunkBoundary returns the offset after the first full payload chunk:
// header, 16 bytes nonce, 64 KiB plus 16 bytes tag.
func chunkBoundary(t *testing.T, file []byte) int {
	t.Helper()
	i := bytes.Index(file, []byte("\n---"))
	j := bytes.IndexByte(file[i+1:], '\n')
	if i < 0 || j < 0 {
		t.Fatal("no age header")
	}
	end := i + 1 + j + 1 + 16 + 64*1024 + 16
	if end >= len(file) {
		t.Fatal("payload has a single chunk")
	}
	return end
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestWrongIdentity(t *testing.T) {
	_, rcpt := keypair(t)
	other, _ := keypair(t)
	entries, _ := fixture(t)
	res, err := Create(privateTemp(t), []age.Recipient{rcpt}, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := readAll(t, res.Path, other); !errors.Is(err, ErrWrongIdentity) {
		t.Fatalf("Read: %v, want ErrWrongIdentity", err)
	}
	classic, _ := age.GenerateX25519Identity()
	if _, _, err := readAll(t, res.Path, classic); !errors.Is(err, ErrWrongIdentity) {
		t.Fatalf("Read with X25519: %v, want ErrWrongIdentity", err)
	}
}

// craft encrypts a tar built by write, to test the checks of the layout.
func craft(t *testing.T, rcpt age.Recipient, write func(tw *tar.Writer)) string {
	t.Helper()
	var buf bytes.Buffer
	aw, err := age.Encrypt(&buf, rcpt)
	if err != nil {
		t.Fatal(err)
	}
	tw := tar.NewWriter(aw)
	write(tw)
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "crafted.tar.age")
	put(t, p, buf.Bytes())
	return p
}

func add(t *testing.T, tw *tar.Writer, name string, data []byte) {
	t.Helper()
	if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: name, Size: int64(len(data)), Mode: 0o600}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
}

func TestLayout(t *testing.T) {
	id, rcpt := keypair(t)
	man, _ := json.Marshal(Manifest{Format: Format, Kind: KindCore, CreatedAt: created})
	data := []byte("data")
	sums := func(m map[string]string) []byte {
		b, _ := json.Marshal(checksums{SHA256: m})
		return b
	}
	good := map[string]string{ManifestName: sum(man), "core.db": sum(data)}
	cases := []struct {
		name  string
		write func(tw *tar.Writer)
		ok    bool
	}{
		{"valid", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
			add(t, tw, ChecksumsName, sums(good))
		}, true},
		{"wrong checksum", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
			add(t, tw, ChecksumsName, sums(map[string]string{ManifestName: sum(man), "core.db": sum([]byte("other"))}))
		}, false},
		{"checksum missing for an entry", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
			add(t, tw, ChecksumsName, sums(map[string]string{ManifestName: sum(man)}))
		}, false},
		{"checksum for a missing entry", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, ChecksumsName, sums(good))
		}, false},
		{"no checksums.json", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
		}, false},
		{"manifest not first", func(tw *tar.Writer) {
			add(t, tw, "core.db", data)
			add(t, tw, ManifestName, man)
			add(t, tw, ChecksumsName, sums(good))
		}, false},
		{"data after checksums.json", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
			add(t, tw, ChecksumsName, sums(good))
			add(t, tw, "extra", data)
		}, false},
		{"entry twice", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "core.db", data)
			add(t, tw, "core.db", data)
			add(t, tw, ChecksumsName, sums(good))
		}, false},
		{"path outside", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			add(t, tw, "../core.db", data)
			add(t, tw, ChecksumsName, sums(map[string]string{ManifestName: sum(man), "../core.db": sum(data)}))
		}, false},
		{"symlink", func(tw *tar.Writer) {
			add(t, tw, ManifestName, man)
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: "core.db", Linkname: "/etc/passwd"}); err != nil {
				t.Fatal(err)
			}
			add(t, tw, ChecksumsName, sums(good))
		}, false},
		{"unknown format", func(tw *tar.Writer) {
			m, _ := json.Marshal(Manifest{Format: 2, Kind: KindCore, CreatedAt: created})
			add(t, tw, ManifestName, m)
			add(t, tw, ChecksumsName, sums(map[string]string{ManifestName: sum(m)}))
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := craft(t, rcpt, tc.write)
			_, _, err := readAll(t, p, id)
			if tc.ok != (err == nil) || (!tc.ok && !errors.Is(err, ErrCorrupt)) {
				t.Fatalf("Read: %v, want ok=%v or ErrCorrupt", err, tc.ok)
			}
		})
	}
}

// An error of the handler comes back unchanged, unless reading failed.
func TestHandlerError(t *testing.T) {
	id, rcpt := keypair(t)
	entries, _ := fixture(t)
	res, err := Create(privateTemp(t), []age.Recipient{rcpt}, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	boom := errors.New("disk full")
	_, _, err = ReadFile(res.Path, []age.Identity{id}, Handler{Entry: func(string, int64, io.Reader) error { return boom }})
	if !errors.Is(err, boom) || errors.Is(err, ErrCorrupt) {
		t.Fatalf("err %v", err)
	}
	_, _, err = ReadFile(res.Path, []age.Identity{id}, Handler{Manifest: func(Manifest) error { return boom }})
	if !errors.Is(err, boom) {
		t.Fatalf("manifest err %v", err)
	}
}

func TestCreateFailureLeavesNoPart(t *testing.T) {
	_, rcpt := keypair(t)
	dir := privateTemp(t)
	entries, _ := fixture(t)
	entries = append(entries, Entry{Name: "inbox/missing.pdf", Path: filepath.Join(t.TempDir(), "missing.pdf")})
	if _, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), entries); err == nil {
		t.Fatal("Create with a missing file succeeded")
	}
	if left, _ := os.ReadDir(dir); len(left) != 0 {
		t.Fatalf("files left: %v", left)
	}
	if _, err := Create(dir, nil, coreManifest(), nil); !errors.Is(err, ErrUsage) {
		t.Fatalf("no recipients: %v", err)
	}
	if _, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), []Entry{{Name: "../x", Path: entries[0].Path}}); err == nil {
		t.Fatal("entry outside accepted")
	}
	// A second backup in the same second is refused, the first one stays.
	res, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), entries[:1])
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Create(dir, []age.Recipient{rcpt}, coreManifest(), entries[:1]); err == nil {
		t.Fatal("second backup with the same name accepted")
	}
	if _, err := os.Stat(res.Path); err != nil {
		t.Fatal(err)
	}
	assertNoPart(t, dir)
}

func TestSumFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "vereinos-core-20261026T031500Z.tar.age")
	put(t, p, []byte("x"))
	if present, err := SumFile(p); present || err != nil {
		t.Fatalf("no checksum file: %v %v", present, err)
	}
	for name, line := range map[string]string{
		"garbage":    "nonsense\n",
		"other name": sum([]byte("x")) + "  other.tar.age\n",
		"upper case": strings.ToUpper(sum([]byte("x"))) + "  " + filepath.Base(p) + "\n",
		"wrong sum":  sum([]byte("y")) + "  " + filepath.Base(p) + "\n",
	} {
		put(t, p+SumSuffix, []byte(line))
		if _, err := SumFile(p); !errors.Is(err, ErrCorrupt) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for _, line := range []string{sum([]byte("x")) + "  " + filepath.Base(p) + "\n", sum([]byte("x")) + " *" + filepath.Base(p) + "\r\n"} {
		put(t, p+SumSuffix, []byte(line))
		if present, err := SumFile(p); !present || err != nil {
			t.Errorf("%q: %v %v", line, present, err)
		}
	}
}

func TestFileName(t *testing.T) {
	at := time.Date(2026, 10, 26, 5, 15, 0, 0, time.FixedZone("CET", 3600))
	if got := FileName(ModuleKind("imkerei"), at); got != "vereinos-module-imkerei-20261026T041500Z.tar.age" {
		t.Fatalf("FileName = %s", got)
	}
	cases := []struct {
		name string
		kind string
		ok   bool
	}{
		{"vereinos-core-20261026T031500Z.tar.age", "core", true},
		{"vereinos-module-imkerei-20261026T031500Z.tar.age", "module-imkerei", true},
		{"vereinos-module-foo-db-20261026T031500Z.tar.age", "module-foo-db", true},
		{"vereinos-module-core-20261026T031500Z.tar.age", "", false},
		{"vereinos-other-20261026T031500Z.tar.age", "", false},
		{"vereinos-core-20261026T031500Z.tar.age.sha256", "", false},
		{"vereinos-core-20261026T031500Z.tar.age.part", "", false},
		{"vereinos-core-2026-10-26.tar.age", "", false},
		{"vereinos-core20261026T031500Z.tar.age", "", false},
		{"notes.txt", "", false},
	}
	for _, tc := range cases {
		kind, at, ok := ParseFileName(tc.name)
		if ok != tc.ok || kind != tc.kind || (ok && !at.Equal(created)) {
			t.Errorf("ParseFileName(%q) = %q %v %v", tc.name, kind, at, ok)
		}
	}
}

func TestRotate(t *testing.T) {
	now := time.Date(2026, 10, 26, 3, 0, 0, 0, time.UTC)
	day := func(n int) string { return now.Add(-time.Duration(n) * 24 * time.Hour).Format(stampLayout) }
	cases := []struct {
		name    string
		files   []string
		kind    string
		keep    int
		removed []string
	}{
		{
			name:  "older than N days go, the rest stays",
			files: []string{"core-" + day(0), "core-" + day(1), "core-" + day(2), "core-" + day(10), "core-" + day(15), "core-" + day(30)},
			kind:  "core", keep: 14,
			removed: []string{"core-" + day(15), "core-" + day(30)},
		},
		{
			name:  "the 3 newest stay whatever their age",
			files: []string{"core-" + day(20), "core-" + day(30), "core-" + day(40), "core-" + day(50)},
			kind:  "core", keep: 14,
			removed: []string{"core-" + day(50)},
		},
		{
			name:  "exactly N days old stays",
			files: []string{"core-" + day(0), "core-" + day(1), "core-" + day(2), "core-" + day(14)},
			kind:  "core", keep: 14,
		},
		{
			name: "other kinds and modules are not touched",
			files: []string{"module-foo-" + day(0), "module-foo-" + day(1), "module-foo-" + day(2), "module-foo-" + day(30),
				"module-foo-db-" + day(30), "module-foo-db-" + day(31), "module-foo-db-" + day(32), "module-foo-db-" + day(33), "core-" + day(30)},
			kind: "module-foo", keep: 7,
			removed: []string{"module-foo-" + day(30)},
		},
		{
			name:  "keep 1 day",
			files: []string{"core-" + day(0), "core-" + day(1), "core-" + day(2), "core-" + day(3), "core-" + day(4)},
			kind:  "core", keep: 1,
			removed: []string{"core-" + day(3), "core-" + day(4)},
		},
	}
	foreign := []string{"notes.txt", "vereinos-core-" + day(60) + ".tar.age.part", "vereinos-core-old.tar.age", "vereinos-core-" + day(60) + ".tar.age.sha256x"}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			for _, f := range append(slices.Clone(tc.files), foreign...) {
				name := f
				if !slices.Contains(foreign, f) {
					name = "vereinos-" + f + ".tar.age"
					put(t, filepath.Join(dir, name+SumSuffix), []byte("x"))
				}
				put(t, filepath.Join(dir, name), []byte("x"))
			}
			removed, err := Rotate(dir, tc.kind, now, tc.keep)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, r := range tc.removed {
				want = append(want, "vereinos-"+r+".tar.age")
			}
			slices.Sort(removed)
			slices.Sort(want)
			if !slices.Equal(removed, want) {
				t.Fatalf("removed %v, want %v", removed, want)
			}
			for _, f := range tc.files {
				name := "vereinos-" + f + ".tar.age"
				gone := slices.Contains(want, name)
				for _, p := range []string{name, name + SumSuffix} {
					if _, err := os.Stat(filepath.Join(dir, p)); gone != errors.Is(err, os.ErrNotExist) {
						t.Errorf("%s: gone=%v, stat %v", p, gone, err)
					}
				}
			}
			for _, f := range foreign {
				if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
					t.Errorf("foreign file %s: %v", f, err)
				}
			}
		})
	}
	if _, err := Rotate(t.TempDir(), "core", now, 0); !errors.Is(err, ErrUsage) {
		t.Fatalf("keep 0: %v", err)
	}
}

func TestRecipients(t *testing.T) {
	_, pq := keypair(t)
	classic, _ := age.GenerateX25519Identity()
	pq2, _ := keypair(t)
	cases := []struct {
		name    string
		content *string
		mode    os.FileMode
		n       int
	}{
		{"missing", nil, 0o644, 0},
		{"empty", ptr(""), 0o644, 0},
		{"only comments", ptr("# board\n\n# treasurer\n"), 0o644, 0},
		{"one key", ptr("# board\n" + pq.(*age.HybridRecipient).String() + "\n"), 0o644, 1},
		{"two keys", ptr(pq.(*age.HybridRecipient).String() + "\n" + pq2.Recipient().String() + "\n"), 0o644, 2},
		{"X25519 key", ptr(classic.Recipient().String() + "\n"), 0o644, 1},
		{"mixed kinds", ptr(pq.(*age.HybridRecipient).String() + "\n" + classic.Recipient().String() + "\n"), 0o644, 0},
		{"invalid line", ptr("age1nonsense\n"), 0o644, 0},
		{"private key by mistake", ptr(classic.String() + "\n"), 0o644, 0},
		{"writable by others", ptr(pq.(*age.HybridRecipient).String() + "\n"), 0o666, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.mode&0o022 != 0 && runtime.GOOS == "windows" {
				t.Skip("no mode bits on Windows")
			}
			p := filepath.Join(t.TempDir(), "backup-recipients.txt")
			if tc.content != nil {
				put(t, p, []byte(*tc.content))
				if err := os.Chmod(p, tc.mode); err != nil {
					t.Fatal(err)
				}
			}
			rs, err := ReadRecipients(p)
			if tc.n == 0 {
				if !errors.Is(err, ErrUsage) {
					t.Fatalf("err %v, want ErrUsage", err)
				}
				// Only a missing file or one without a key means no key pair yet.
				noKey := tc.name == "missing" || tc.name == "empty" || tc.name == "only comments"
				if errors.Is(err, ErrNoRecipients) != noKey {
					t.Fatalf("err %v: ErrNoRecipients %v, want %v", err, errors.Is(err, ErrNoRecipients), noKey)
				}
				if err != nil && strings.Contains(err.Error(), "AGE-SECRET-KEY") {
					t.Fatal("private key in the error")
				}
				return
			}
			if err != nil || len(rs) != tc.n {
				t.Fatalf("%d recipients, %v", len(rs), err)
			}
		})
	}
}

func ptr(s string) *string { return &s }

func TestKeygen(t *testing.T) {
	p := filepath.Join(t.TempDir(), "backup-recipients.txt")
	identity, recipient, err := Keygen(p, created)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(recipient, "age1pq1") {
		t.Fatalf("recipient %s, want a post-quantum key", recipient)
	}
	file := mustRead(t, p)
	if strings.Contains(string(file), "AGE-SECRET-KEY") || !strings.Contains(string(file), recipient+"\n") {
		t.Fatalf("recipients file:\n%s", file)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(p); fi.Mode().Perm() != 0o644 {
			t.Fatalf("mode %v", fi.Mode())
		}
	}
	ids, err := ReadIdentities(strings.NewReader(identity))
	if err != nil || len(ids) != 1 {
		t.Fatalf("identity does not parse: %v", err)
	}
	rs, err := ReadRecipients(p)
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := fixture(t)
	res, err := Create(privateTemp(t), rs, coreManifest(), entries)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := readAll(t, res.Path, ids...); err != nil {
		t.Fatal(err)
	}
	// The identity is in neither the archive nor the checksum file.
	for _, f := range []string{res.Path, res.Path + SumSuffix, p} {
		if bytes.Contains(mustRead(t, f), []byte("AGE-SECRET-KEY")) {
			t.Errorf("%s contains a private key", f)
		}
	}
	before := mustRead(t, p)
	if _, _, err := Keygen(p, created); !errors.Is(err, ErrUsage) {
		t.Fatalf("second keygen: %v", err)
	}
	if !bytes.Equal(before, mustRead(t, p)) {
		t.Fatal("second keygen changed the file")
	}
	if _, _, err := Keygen(filepath.Join(t.TempDir(), "missing", "r.txt"), created); !errors.Is(err, ErrUsage) {
		t.Fatalf("keygen into a missing directory: %v", err)
	}
}

func TestReadIdentities(t *testing.T) {
	for name, in := range map[string]string{"empty": "", "comments": "# x\n", "garbage": "AGE-SECRET-KEY-1XYZ\n", "public key": "age1pq1abc\n"} {
		if _, err := ReadIdentities(strings.NewReader(in)); !errors.Is(err, ErrUsage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := ReadIdentityFile("-", nil); !errors.Is(err, ErrUsage) {
		t.Errorf("stdin nil: %v", err)
	}
	if _, err := ReadIdentityFile(filepath.Join(t.TempDir(), "missing"), nil); !errors.Is(err, ErrUsage) {
		t.Errorf("missing file: %v", err)
	}
}

func TestCheckDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("mode bits and symlinks differ on Windows")
	}
	uid := os.Getuid()
	ok := privateTemp(t)
	open := filepath.Join(t.TempDir(), "open")
	if err := os.Mkdir(open, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(open, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(ok, link); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(t.TempDir(), "file")
	put(t, file, nil)
	if err := CheckDir(ok, uid); err != nil {
		t.Fatalf("private dir: %v", err)
	}
	for name, p := range map[string]string{"0755": open, "symlink": link, "file": file, "missing": filepath.Join(ok, "missing")} {
		if err := CheckDir(p, uid); !errors.Is(err, ErrUsage) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if err := CheckDir(ok, uid+1); !errors.Is(err, ErrUsage) {
		t.Errorf("other owner: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ok, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Error("CheckDir created a directory")
	}
}

func TestOutDir(t *testing.T) {
	env := func(v string) func(string) string { return func(string) string { return v } }
	abs := filepath.Join(t.TempDir(), "b")
	for _, tc := range []struct {
		flag, env, want string
	}{
		{abs, "/x", abs},
		{"", abs, abs},
		{"", "", DefaultCoreDir},
	} {
		got, err := OutDir(tc.flag, env(tc.env), DefaultCoreDir)
		if err != nil || got != filepath.Clean(tc.want) {
			t.Errorf("OutDir(%q, %q) = %s %v", tc.flag, tc.env, got, err)
		}
	}
}

func TestTryLock(t *testing.T) {
	if !LockSupported {
		t.Skip("no flock")
	}
	p := filepath.Join(t.TempDir(), "core.lock")
	unlock, err := TryLock(p)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := TryLock(p); !errors.Is(err, ErrLocked) {
		t.Fatalf("second lock: %v", err)
	}
	if err := unlock(); err != nil {
		t.Fatal(err)
	}
	unlock, err = TryLock(p)
	if err != nil {
		t.Fatalf("lock after unlock: %v", err)
	}
	_ = unlock()
}

func TestMkdirPrivate(t *testing.T) {
	parent := t.TempDir()
	dir, err := MkdirPrivate(parent, ".backup-x-")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(filepath.Base(dir), ".backup-x-") {
		t.Fatalf("name %s", dir)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(dir); fi.Mode().Perm() != 0o700 {
			t.Fatalf("mode %v", fi.Mode())
		}
	}
}

// rawHeader is a ustar header block, for entries archive/tar does not write.
func rawHeader(name string, typeflag byte, size int64) []byte {
	b := make([]byte, 512)
	copy(b[0:100], name)
	copy(b[100:108], "0000600\x00")
	copy(b[108:116], "0000000\x00")
	copy(b[116:124], "0000000\x00")
	copy(b[124:136], fmt.Sprintf("%011o\x00", size))
	copy(b[136:148], "00000000000\x00")
	b[156] = typeflag
	copy(b[257:263], "ustar\x00")
	copy(b[263:265], "00")
	for i := 148; i < 156; i++ {
		b[i] = ' '
	}
	var s int
	for _, c := range b {
		s += int(c)
	}
	copy(b[148:156], fmt.Sprintf("%06o\x00 ", s))
	return b
}

func padBlock(data []byte) []byte {
	if r := len(data) % 512; r != 0 {
		data = append(data, make([]byte, 512-r)...)
	}
	return data
}

func paxRecord(k, v string) string {
	rest := " " + k + "=" + v + "\n"
	n := len(rest)
	for len(strconv.Itoa(n))+len(rest) != n {
		n = len(strconv.Itoa(n)) + len(rest)
	}
	return strconv.Itoa(n) + rest
}

// encryptRaw encrypts a hand-made tar like craft.
func encryptRaw(t *testing.T, rcpt age.Recipient, tarData []byte) string {
	t.Helper()
	var buf bytes.Buffer
	aw, err := age.Encrypt(&buf, rcpt)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := aw.Write(tarData); err != nil {
		t.Fatal(err)
	}
	if err := aw.Close(); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(t.TempDir(), "crafted.tar.age")
	put(t, p, buf.Bytes())
	return p
}

// A few KiB must not unpack into terabytes: archive/tar fills the holes of
// a PAX sparse entry with zeros, and a header may claim any size.
func TestSizeBombs(t *testing.T) {
	id, rcpt := keypair(t)
	man, _ := json.Marshal(Manifest{Format: Format, Kind: KindCore, CreatedAt: created})
	start := append(rawHeader(ManifestName, tar.TypeReg, int64(len(man))), padBlock(append([]byte(nil), man...))...)
	end := make([]byte, 1024)

	pax := paxRecord("GNU.sparse.major", "1") + paxRecord("GNU.sparse.minor", "0") +
		paxRecord("GNU.sparse.name", "core.db") + paxRecord("GNU.sparse.realsize", "1099511627776")
	sparseMap := padBlock([]byte("1\n0\n0\n"))
	var sparse []byte
	sparse = append(sparse, start...)
	sparse = append(sparse, rawHeader("PaxHeaders/core.db", tar.TypeXHeader, int64(len(pax)))...)
	sparse = append(sparse, padBlock([]byte(pax))...)
	sparse = append(sparse, rawHeader("GNUSparseFile.0/core.db", tar.TypeReg, int64(len(sparseMap)))...)
	sparse = append(sparse, sparseMap...)
	sparse = append(sparse, end...)

	var huge []byte
	huge = append(huge, start...)
	huge = append(huge, rawHeader("core.db", tar.TypeReg, 1<<30)...)
	huge = append(huge, make([]byte, 4096)...)
	huge = append(huge, end...)

	cases := []struct {
		name, tar, want string
		fromFile        bool
	}{
		{"sparse from file", string(sparse), "sparse file", true},
		{"sparse from stream", string(sparse), "sparse file", false},
		{"size larger than the file", string(huge), "claims more bytes", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := encryptRaw(t, rcpt, []byte(tc.tar))
			var got int64
			h := Handler{Entry: func(_ string, _ int64, r io.Reader) error {
				n, err := io.Copy(io.Discard, r)
				got += n
				return err
			}}
			var err error
			if tc.fromFile {
				_, _, err = ReadFile(p, []age.Identity{id}, h)
			} else {
				f, ferr := os.Open(p)
				if ferr != nil {
					t.Fatal(ferr)
				}
				defer f.Close()
				_, _, err = Read(f, []age.Identity{id}, h)
			}
			if !errors.Is(err, ErrCorrupt) || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err %v, want ErrCorrupt with %q", err, tc.want)
			}
			if got > 0 {
				t.Fatalf("handler read %d bytes", got)
			}
		})
	}
}

// An entry may not hand on more bytes than tar read from the backup.
func TestRecordReaderLimit(t *testing.T) {
	c := &countReader{r: strings.NewReader(strings.Repeat("h", 512))}
	if _, err := io.Copy(io.Discard, c); err != nil {
		t.Fatal(err)
	}
	rec := &recordReader{r: bytes.NewReader(make([]byte, 600)), counted: c}
	n, _ := io.Copy(io.Discard, rec)
	if rec.err == nil || n > 600 {
		t.Fatalf("read %d bytes, err %v", n, rec.err)
	}
	ok := &recordReader{r: bytes.NewReader(make([]byte, 100)), counted: &countReader{n: 512}}
	if _, err := io.Copy(io.Discard, ok); err != nil || ok.err != nil {
		t.Fatalf("err %v %v", err, ok.err)
	}
}

// The recipients file must belong to root or to the user this runs as.
func TestRecipientsOwner(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no owner check on Windows")
	}
	_, pq := keypair(t)
	p := filepath.Join(t.TempDir(), "backup-recipients.txt")
	put(t, p, []byte(pq.(*age.HybridRecipient).String()+"\n"))
	if err := os.Chmod(p, 0o644); err != nil {
		t.Fatal(err)
	}
	euid := os.Geteuid()
	if _, err := readRecipients(p, euid); err != nil {
		t.Fatalf("own file: %v", err)
	}
	other := euid + 1
	if euid == 0 {
		// As root, give the file to someone else.
		if err := os.Chown(p, 4242, -1); err != nil {
			t.Fatal(err)
		}
		other = 0
	}
	_, err := readRecipients(p, other)
	if !errors.Is(err, ErrUsage) || !strings.Contains(err.Error(), "chown root") {
		t.Fatalf("file of another user: %v, want ErrUsage with chown", err)
	}
}
