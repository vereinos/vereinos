package files_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/files"
	"vereinos.org/vereinos/modules/imkerei/internal/store"
	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

var day = time.Date(2026, 9, 1, 10, 0, 0, 0, time.UTC)

type env struct {
	t    *testing.T
	st   *store.Store
	dir  *files.Dir
	data string
	// movements are one movement of glasses per keeper.
	movements map[string]string
}

var bigQuota = store.AttachmentQuota{Owner: 1 << 40, Module: 1 << 40}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	data := t.TempDir()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(data, "imkerei.db")), store.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir, err := files.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, dir: dir, data: data, movements: map[string]string{}}
	for _, sub := range []string{"a", "w0", "w1", "w2", "w3"} {
		it, err := st.CreateStockItem(ctx, store.Owner(sub), store.NewStockItem{StockItem: store.StockItem{Name: "Glas", Category: "PACKAGING", Unit: "pcs"}})
		if err != nil {
			t.Fatal(err)
		}
		m, err := st.CreateStockMovement(ctx, store.Owner(sub), it.ID, store.StockMovement{Type: store.MovementPurchase, Quantity: 1, Date: day})
		if err != nil {
			t.Fatal(err)
		}
		e.movements[sub] = m.ID
	}
	return e
}

func hash(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// pdf is a small PDF with text after its header.
func pdf(text string) []byte { return []byte("%PDF-1.7\n" + text + "\n%%EOF\n") }

// put receives data as a receipt of sub the way the API does and returns
// it.
func (e *env) put(sub string, data []byte) store.Attachment {
	e.t.Helper()
	ctx := context.Background()
	tmp, err := e.dir.Receive(bytes.NewReader(data), 1<<20)
	if err != nil {
		e.t.Fatal(err)
	}
	var a store.Attachment
	err = e.dir.Keep(ctx, e.st, tmp.Path, tmp.SHA256, func() error {
		var err error
		a, err = e.st.CreateAttachment(ctx, store.Owner(sub), store.TargetMovement, e.movements[sub],
			store.Attachment{SHA256: tmp.SHA256, Name: "Beleg.pdf", Type: tmp.Type, Size: tmp.Size}, bigQuota)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return a
}

func (e *env) drop(sub string, a store.Attachment) {
	e.t.Helper()
	if err := e.st.DeleteAttachment(context.Background(), store.Owner(sub), store.TargetMovement, e.movements[sub], a.ID); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) blob(sum string) string { return filepath.Join(e.data, "files", sum[:2], sum) }

func (e *env) noTemp() {
	e.t.Helper()
	if entries, _ := os.ReadDir(filepath.Join(e.data, "files", "tmp")); len(entries) != 0 {
		e.t.Fatalf("%d temporary files left", len(entries))
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestModesAndLayout(t *testing.T) {
	e := newEnv(t)
	data := pdf("Rechnung")
	e.put("a", data)
	for path, want := range map[string]fs.FileMode{
		filepath.Join(e.data, "files"):                             0o700 | fs.ModeDir,
		filepath.Join(e.data, "files", "tmp"):                      0o700 | fs.ModeDir,
		filepath.Join(e.data, "files", hash(data)[:2]):             0o700 | fs.ModeDir,
		filepath.Join(e.data, "files", hash(data)[:2], hash(data)): 0o600,
	} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode() != want {
			t.Errorf("%s: %v, want %v", filepath.Base(path), info.Mode(), want)
		}
	}
	e.noTemp()
}

// webp is a minimal lossless WebP header, enough for sniffing.
func webp() []byte {
	b := []byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x00")
	return append(b, make([]byte, 16)...)
}

func pngImage(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegImage(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 16, 16))
	for x := 0; x < 16; x++ {
		for y := 0; y < 16; y++ {
			img.Set(x, y, color.RGBA{uint8(x * 16), uint8(y * 16), 200, 255})
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// heic is the start of an HEIC file: an ftyp box with brand heic.
func heic() []byte {
	return append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), make([]byte, 64)...)
}

func zipFile() []byte { return append([]byte("PK\x03\x04"), make([]byte, 40)...) }

// TestDetect: only PDF, JPEG, PNG and WebP pass, by content.
func TestDetect(t *testing.T) {
	for _, tc := range []struct {
		name string
		data []byte
		typ  string
		ok   bool
	}{
		{"pdf", pdf("x"), "application/pdf", true},
		{"jpeg", jpegImage(t), "image/jpeg", true},
		{"png", pngImage(t), "image/png", true},
		{"webp", webp(), "image/webp", true},
		{"heic", heic(), "", false},
		{"html", []byte("<!DOCTYPE html><script>alert(1)</script>"), "", false},
		{"svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), "", false},
		{"zip", zipFile(), "", false},
		{"text", []byte("Rechnung"), "", false},
		{"empty", nil, "", false},
	} {
		typ, ok := files.Detect(tc.data)
		if ok != tc.ok || ok && typ != tc.typ {
			t.Errorf("%s: %s %v", tc.name, typ, ok)
		}
	}
}

// segment is a JPEG segment with marker m and payload p.
func segment(m byte, p string) []byte {
	b := []byte{0xff, m, 0, 0}
	binary.BigEndian.PutUint16(b[2:], uint16(len(p)+2))
	return append(b, p...)
}

// withMetadata puts an Exif segment with a GPS position and an XMP
// segment behind the SOI of img, and data after its end.
func withMetadata(img []byte) []byte {
	out := append([]byte{}, img[:2]...)
	out = append(out, segment(0xe1, "Exif\x00\x00MM\x00*GPSLatitude 50.8312 GPSLongitude 12.9255")...)
	out = append(out, segment(0xe1, "http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta>Imkerhof Sonnenschein</x:xmpmeta>")...)
	out = append(out, img[2:]...)
	return append(out, "Trailer Bienenstadt"...)
}

// TestStripJPEG: Exif with GPS, XMP and a trailer go, the image decodes
// as before, the hash is that of the cleaned file.
func TestStripJPEG(t *testing.T) {
	e := newEnv(t)
	plain := jpegImage(t)
	dirty := withMetadata(plain)
	tmp, err := e.dir.Receive(bytes.NewReader(dirty), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer e.dir.RemoveTemp(tmp)
	got, err := os.ReadFile(tmp.Path)
	if err != nil {
		t.Fatal(err)
	}
	for _, marker := range []string{"GPSLatitude", "50.8312", "xmpmeta", "Sonnenschein", "Bienenstadt", "Exif"} {
		if bytes.Contains(got, []byte(marker)) {
			t.Errorf("%s left in the file", marker)
		}
	}
	if bytes.Contains(got, []byte{0xff, 0xe1}) {
		t.Error("an APP1 marker is left")
	}
	if !bytes.Equal(got, plain) {
		t.Errorf("cleaned file differs from the image without metadata: %d bytes, want %d", len(got), len(plain))
	}
	if tmp.Type != "image/jpeg" || tmp.SHA256 != hash(got) || tmp.Size != int64(len(got)) {
		t.Fatalf("temp: %+v, want hash and size of the cleaned file", tmp)
	}
	a, b := decode(t, got), decode(t, plain)
	if a.Bounds() != b.Bounds() {
		t.Fatal("bounds differ")
	}

	// A progressive JPEG with an APP1 between the scans, restart markers
	// and stuffed bytes keeps its data.
	var src bytes.Buffer
	src.Write([]byte{0xff, 0xd8})
	src.Write(segment(0xe0, "JFIF\x00"))
	src.Write(segment(0xda, "scan1"))
	src.Write([]byte{1, 2, 0xff, 0x00, 3, 0xff, 0xd0, 4})
	src.Write(segment(0xe1, "Exif\x00\x00GPS"))
	src.Write([]byte{0xff, 0xff}) // fill bytes before the next marker
	src.Write(segment(0xda, "scan2"))
	src.Write([]byte{5, 6, 0xff, 0xd9})
	var out bytes.Buffer
	if err := files.StripJPEG(&out, &src); err != nil {
		t.Fatal(err)
	}
	var want bytes.Buffer
	want.Write([]byte{0xff, 0xd8})
	want.Write(segment(0xe0, "JFIF\x00"))
	want.Write(segment(0xda, "scan1"))
	want.Write([]byte{1, 2, 0xff, 0x00, 3, 0xff, 0xd0, 4})
	want.Write(segment(0xda, "scan2"))
	want.Write([]byte{5, 6, 0xff, 0xd9})
	if !bytes.Equal(out.Bytes(), want.Bytes()) {
		t.Fatalf("progressive:\n%x\nwant\n%x", out.Bytes(), want.Bytes())
	}

	for name, broken := range map[string][]byte{
		"cut in a segment": plain[:30],
		"cut in the scan":  plain[:len(plain)-2],
		"no SOI":           append([]byte{0xff, 0xd9}, plain...),
		"length 1":         append([]byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x01}, plain[2:]...),
	} {
		if err := files.StripJPEG(io.Discard, bytes.NewReader(broken)); !errors.Is(err, files.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func decode(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, typ, err := image.Decode(bytes.NewReader(data))
	if err != nil || typ != "jpeg" {
		t.Fatalf("decode: %s %v", typ, err)
	}
	return img
}

// failingReader returns its data, then err.
type failingReader struct {
	data []byte
	err  error
}

func (f *failingReader) Read(p []byte) (int, error) {
	if len(f.data) == 0 {
		return 0, f.err
	}
	n := copy(p, f.data)
	f.data = f.data[n:]
	return n, nil
}

// TestReceive: size, type and read errors; nothing stays behind.
func TestReceive(t *testing.T) {
	e := newEnv(t)
	const max = 4096
	pad := func(b []byte, n int) []byte { return append(append([]byte{}, b...), make([]byte, n-len(b))...) }
	cut := errors.New("connection reset")
	img := jpegImage(t)
	for _, tc := range []struct {
		name string
		src  io.Reader
		err  error
	}{
		{"pdf at the limit", bytes.NewReader(pad(pdf("x"), max)), nil},
		{"pdf one byte over", bytes.NewReader(pad(pdf("x"), max+1)), files.ErrTooLarge},
		{"jpeg with a trailer over", bytes.NewReader(pad(img, max+1)), files.ErrTooLarge},
		{"short over", bytes.NewReader(pad(pdf("x"), 10*max)), files.ErrTooLarge},
		{"html", strings.NewReader("<html><body>x</body></html>"), files.ErrUnsupported},
		{"heic", bytes.NewReader(heic()), files.ErrUnsupported},
		{"broken jpeg", bytes.NewReader(img[:100]), files.ErrUnsupported},
		{"cut pdf", &failingReader{data: pad(pdf("x"), 1000), err: cut}, cut},
		{"cut jpeg", &failingReader{data: img[:200], err: cut}, cut},
	} {
		tmp, err := e.dir.Receive(tc.src, max)
		if tc.err == nil && err != nil || tc.err != nil && !errors.Is(err, tc.err) {
			t.Errorf("%s: %v", tc.name, err)
		}
		e.dir.RemoveTemp(tmp)
		e.noTemp()
	}
}

func TestErrorsHoldNoPath(t *testing.T) {
	e := newEnv(t)
	data := pdf("x")
	sum := hash(data)
	err := e.dir.Keep(context.Background(), e.st, filepath.Join(e.data, "files", "tmp", sum), sum, func() error { return nil })
	if err == nil || strings.Contains(err.Error(), sum) || strings.Contains(err.Error(), e.data) {
		t.Fatalf("err %v", err)
	}
	wrapped := &fs.PathError{Op: "write", Path: "/data/files/ab/" + sum, Err: syscall.ENOSPC}
	if err := (&files.WriteError{Err: wrapped}); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal("ENOSPC lost")
	}
}

// TestCollectAndSweep: contents go with their last receipt (of any
// keeper), leftovers by Sweep; nothing a row refers to.
func TestCollectAndSweep(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	shared := pdf("zweimal")
	one := e.put("a", shared)
	two := e.put("w0", shared)
	alone := pdf("einmal")
	three := e.put("a", alone)
	e.drop("a", one)
	if n, err := e.dir.Collect(ctx, e.st); n != 0 || err != nil || !exists(e.blob(hash(shared))) {
		t.Fatalf("collect with a receipt of another keeper left: %d %v", n, err)
	}
	e.drop("w0", two)
	e.drop("a", three)
	if n, err := e.dir.Collect(ctx, e.st); n != 2 || err != nil || exists(e.blob(hash(shared))) || exists(e.blob(hash(alone))) {
		t.Fatalf("collect: %d %v", n, err)
	}

	now := time.Now()
	old := now.Add(-files.SweepAge - time.Minute)
	write := func(path string, mod time.Time) {
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte("rest"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	orphanOld, orphanYoung := hash([]byte("alt")), hash([]byte("jung"))
	write(e.blob(orphanOld), old)
	write(e.blob(orphanYoung), now)
	kept := pdf("bleibt")
	e.put("a", kept) // has its row, however old
	if err := os.Chtimes(e.blob(hash(kept)), old, old); err != nil {
		t.Fatal(err)
	}
	tmpOld, tmpYoung := filepath.Join(e.data, "files", "tmp", "u-old"), filepath.Join(e.data, "files", "tmp", "u-young")
	write(tmpOld, old)
	write(tmpYoung, now)

	n, err := e.dir.Sweep(ctx, e.st, now.Add(-files.SweepAge))
	if err != nil || n != 2 {
		t.Fatalf("hourly sweep: %d %v", n, err)
	}
	for path, want := range map[string]bool{
		e.blob(orphanOld): false, e.blob(orphanYoung): true, e.blob(hash(kept)): true, tmpOld: false, tmpYoung: true,
	} {
		if exists(path) != want {
			t.Errorf("%s exists: %v", filepath.Base(path), !want)
		}
	}
	// At the start everything without row goes, however young.
	if n, err := e.dir.Sweep(ctx, e.st, time.Now().Add(time.Second)); err != nil || n != 2 || exists(tmpYoung) || exists(e.blob(orphanYoung)) ||
		!exists(e.blob(hash(kept))) {
		t.Fatalf("sweep at the start: %d %v", n, err)
	}
}

// TestDuplicateRacesCollect: receipts of one content of several keepers
// come and go while collections run; afterwards every content the
// database refers to is on disk (as in chat).
func TestDuplicateRacesCollect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	data := pdf("Lieferschein Gläser")
	sum := hash(data)
	stop := make(chan struct{})
	var collector sync.WaitGroup
	collector.Add(1)
	go func() {
		defer collector.Done()
		for {
			select {
			case <-stop:
				return
			default:
			}
			if _, err := e.dir.Collect(ctx, e.st); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	var uploaders sync.WaitGroup
	for w := 0; w < 4; w++ {
		uploaders.Add(1)
		go func() {
			defer uploaders.Done()
			who := "w" + string(rune('0'+w))
			for i := 0; i < 15; i++ {
				a := e.put(who, data)
				if !exists(e.blob(sum)) {
					t.Error("content gone while referred to")
					return
				}
				if i%5 != 0 {
					e.drop(who, a)
				}
			}
		}()
	}
	uploaders.Wait()
	close(stop)
	collector.Wait()
	if has, err := e.st.HasBlob(ctx, sum); err != nil || !has {
		t.Fatalf("has blob: %v %v", has, err)
	}
	got, err := os.ReadFile(e.blob(sum))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("content %q %v", got, err)
	}
	e.noTemp()
}

// TestKeepFailedCommit: a content put in place for a commit that fails
// goes at once, unless a row refers to it; a duplicate's file stays; the
// temporary file goes in every case.
func TestKeepFailedCommit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	failed := errors.New("commit failed")
	keep := func(data []byte) error {
		t.Helper()
		tmp, err := e.dir.Receive(bytes.NewReader(data), 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		err = e.dir.Keep(ctx, e.st, tmp.Path, tmp.SHA256, func() error { return failed })
		if exists(tmp.Path) {
			t.Error("temporary file left")
		}
		return err
	}
	fresh := pdf("neu")
	if err := keep(fresh); !errors.Is(err, failed) || exists(e.blob(hash(fresh))) {
		t.Fatalf("fresh: %v", err)
	}
	dup := pdf("schon da")
	e.put("a", dup)
	if err := keep(dup); !errors.Is(err, failed) || !exists(e.blob(hash(dup))) {
		t.Fatalf("duplicate: %v", err)
	}
	lost := pdf("verloren")
	e.put("a", lost)
	if err := os.Remove(e.blob(hash(lost))); err != nil {
		t.Fatal(err)
	}
	if err := keep(lost); !errors.Is(err, failed) || !exists(e.blob(hash(lost))) {
		t.Fatalf("row without file: %v", err)
	}
	e.noTemp()
}

// TestServe: headers, inline only for images, Range, and a missing
// content writes nothing.
func TestServe(t *testing.T) {
	e := newEnv(t)
	for _, tc := range []struct {
		name, typ, disposition string
		data                   []byte
	}{
		{"pdf", "application/pdf", "attachment", pdf("Rechnung")},
		{"png", "image/png", "inline", pngImage(t)},
		{"jpeg", "image/jpeg", "inline", jpegImage(t)},
	} {
		a := e.put("a", tc.data)
		w := httptest.NewRecorder()
		if err := e.dir.Serve(w, httptest.NewRequest("GET", "/", nil), files.Download{ID: a.ID, SHA256: a.SHA256, Name: "Beleg März \"1\".pdf"}); err != nil {
			t.Fatal(err)
		}
		h := w.Header()
		if w.Code != http.StatusOK || !bytes.Equal(w.Body.Bytes(), tc.data) || h.Get("Content-Type") != tc.typ ||
			!strings.HasPrefix(h.Get("Content-Disposition"), tc.disposition+"; filename*=utf-8''Beleg%20M%C3%A4rz") ||
			h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Cache-Control") != "no-store" || h.Get("Cross-Origin-Resource-Policy") != "same-origin" || h.Get("ETag") != `"`+a.ID+`"` {
			t.Errorf("%s: %d %v", tc.name, w.Code, h)
		}
	}
	a := e.put("a", pdf("0123456789"))
	r := httptest.NewRequest("GET", "/", nil)
	r.Header.Set("Range", "bytes=0-3")
	w := httptest.NewRecorder()
	if err := e.dir.Serve(w, r, files.Download{ID: a.ID, SHA256: a.SHA256, Name: "x.pdf"}); err != nil || w.Code != http.StatusPartialContent || w.Body.String() != "%PDF" {
		t.Fatalf("range: %d %q %v", w.Code, w.Body.String(), err)
	}
	w = httptest.NewRecorder()
	if err := e.dir.Serve(w, r, files.Download{ID: "x", SHA256: hash([]byte("nie")), Name: "x"}); !errors.Is(err, files.ErrMissing) || len(w.Header()) != 0 {
		t.Fatalf("missing: %v %v", err, w.Header())
	}
}

// pngChunk is a PNG chunk with its checksum.
func pngChunk(typ, data string) []byte {
	b := binary.BigEndian.AppendUint32(nil, uint32(len(data)))
	b = append(b, typ...)
	b = append(b, data...)
	return binary.BigEndian.AppendUint32(b, crc32.ChecksumIEEE([]byte(typ+data)))
}

func TestStripPNG(t *testing.T) {
	e := newEnv(t)
	var enc bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 4, 4))
	img.Set(1, 1, color.RGBA{R: 200, A: 255})
	if err := png.Encode(&enc, img); err != nil {
		t.Fatal(err)
	}
	plain := enc.Bytes()
	// After the signature and IHDR (8 + 25 bytes) come the metadata.
	var dirty []byte
	dirty = append(dirty, plain[:33]...)
	dirty = append(dirty, pngChunk("eXIf", "MM\x00*GPSLatitude 50.8312")...)
	dirty = append(dirty, pngChunk("iTXt", "XML:com.adobe.xmp\x00\x00\x00\x00\x00<x:xmpmeta>Imkerhof Sonnenschein</x:xmpmeta>")...)
	dirty = append(dirty, pngChunk("tEXt", "Comment\x00Bienenstadt")...)
	dirty = append(dirty, pngChunk("zTXt", "Author\x00\x00x")...)
	dirty = append(dirty, pngChunk("tIME", "\x07\xea\x09\x01\x0a\x00\x00")...)
	dirty = append(dirty, plain[33:]...)
	dirty = append(dirty, "trailing GPSLatitude"...)
	tmp, err := e.dir.Receive(bytes.NewReader(dirty), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer e.dir.RemoveTemp(tmp)
	got, err := os.ReadFile(tmp.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, plain) {
		t.Fatalf("cleaned PNG differs from the image without metadata: %d bytes, want %d", len(got), len(plain))
	}
	if tmp.Type != "image/png" || tmp.SHA256 != hash(got) || tmp.Size != int64(len(got)) {
		t.Fatalf("temp: %+v", tmp)
	}
	if _, err := png.Decode(bytes.NewReader(got)); err != nil {
		t.Fatal(err)
	}
	for name, broken := range map[string][]byte{
		"cut in a chunk":  plain[:40],
		"no IEND":         plain[:len(plain)-12],
		"bad signature":   append([]byte("\x89PNG\r\n\x1a\x00"), plain[8:]...),
		"bad chunk name":  append(append([]byte{}, plain[:12]...), append([]byte("I\x00DR"), plain[16:]...)...),
		"huge length":     append(append([]byte{}, plain[:8]...), append([]byte{0xff, 0xff, 0xff, 0xff}, plain[12:]...)...),
		"cut in metadata": append(append([]byte{}, plain[:33]...), pngChunk("tEXt", "Comment\x00x")[:10]...),
	} {
		if err := files.StripPNG(io.Discard, bytes.NewReader(broken)); !errors.Is(err, files.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// riffChunk is a chunk of a WebP, padded to an even length.
func riffChunk(name, data string) []byte {
	b := append([]byte(name), binary.LittleEndian.AppendUint32(nil, uint32(len(data)))...)
	b = append(b, data...)
	if len(data)%2 == 1 {
		b = append(b, 0)
	}
	return b
}

func webpOf(chunks ...[]byte) []byte {
	body := []byte("WEBP")
	for _, c := range chunks {
		body = append(body, c...)
	}
	return append(append([]byte("RIFF"), binary.LittleEndian.AppendUint32(nil, uint32(len(body)))...), body...)
}

// memFile is a file in memory for StripWebP.
type memFile struct{ b []byte }

func (m *memFile) Write(p []byte) (int, error) { m.b = append(m.b, p...); return len(p), nil }
func (m *memFile) WriteAt(p []byte, off int64) (int, error) {
	return copy(m.b[off:], p), nil
}

func TestStripWebP(t *testing.T) {
	e := newEnv(t)
	vp8x := "\x2c\x00\x00\x00" + "\x03\x00\x00\x03\x00\x00" // ICC, Exif, XMP; 4×4
	plainX := "\x20\x00\x00\x00" + "\x03\x00\x00\x03\x00\x00"
	icc := riffChunk("ICCP", "icc-profile")
	frame := riffChunk("VP8L", "\x2f\x03\x00\x00pixels") // odd: padded
	dirty := webpOf(riffChunk("VP8X", vp8x), icc, frame,
		riffChunk("EXIF", "MM\x00*GPSLatitude 50.8312"), riffChunk("XMP ", "<x:xmpmeta>Imkerhof Sonnenschein</x:xmpmeta>"))
	dirty = append(dirty, "trailing GPSLatitude"...)
	want := webpOf(riffChunk("VP8X", plainX), icc, frame)
	tmp, err := e.dir.Receive(bytes.NewReader(dirty), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	defer e.dir.RemoveTemp(tmp)
	got, err := os.ReadFile(tmp.Path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("cleaned WebP:\n%q\nwant\n%q", got, want)
	}
	if tmp.Type != "image/webp" || tmp.SHA256 != hash(got) || tmp.Size != int64(len(got)) {
		t.Fatalf("temp: %+v, want hash and size of the cleaned file", tmp)
	}

	// A simple WebP without metadata stays as it is.
	simple := webpOf(riffChunk("VP8 ", "simple-frame"))
	var m memFile
	if err := files.StripWebP(&m, &m, bytes.NewReader(simple)); err != nil || !bytes.Equal(m.b, simple) {
		t.Fatalf("simple: %v %q", err, m.b)
	}

	for name, broken := range map[string][]byte{
		"cut in a chunk":    want[:len(want)-3],
		"chunk too long":    webpOf(append(riffChunk("VP8 ", "ab")[:4], 0xff, 0, 0, 0, 'a', 'b')),
		"not WEBP":          append([]byte("RIFF\x04\x00\x00\x00WAVE"), make([]byte, 8)...),
		"bad chunk name":    webpOf(riffChunk("V\x00P8", "ab")),
		"odd RIFF size":     append([]byte("RIFF\x0b\x00\x00\x00WEBP"), make([]byte, 8)...),
		"empty container":   []byte("RIFF\x04\x00\x00\x00WEBP"),
		"cut in metadata":   webpOf(riffChunk("VP8 ", "ab"), riffChunk("EXIF", "xxxx"))[:30],
		"half chunk header": webpOf(riffChunk("VP8 ", "ab"), []byte("XXXX")),
	} {
		var m memFile
		if err := files.StripWebP(&m, &m, bytes.NewReader(broken)); !errors.Is(err, files.ErrUnsupported) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
