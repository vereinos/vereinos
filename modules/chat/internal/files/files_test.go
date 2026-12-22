package files_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"image"
	"image/jpeg"
	"image/png"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/files"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

type env struct {
	t    *testing.T
	st   *store.Store
	dir  *files.Dir
	data string
	conv int64
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	data := t.TempDir()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(data, store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir, err := files.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"a", "w0", "w1", "w2", "w3"} {
		if err := st.SignIn(ctx, s, store.HashToken(s), t0, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	g, err := st.CreateGroup(ctx, "a", "g", "", []string{"w0", "w1", "w2", "w3"}, t0, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, st: st, dir: dir, data: data, conv: g.ID}
}

func hash(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

// put uploads data as a complete, unsent attachment of a, the way the
// API does, and returns its ID.
func (e *env) put(data []byte) int64 { return e.putAs("a", data) }

func (e *env) putAs(subject string, data []byte) int64 {
	e.t.Helper()
	ctx := context.Background()
	id, err := e.st.CreateUpload(ctx, subject, e.conv, "x", int64(len(data)), 1<<40, t0)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.dir.WriteAt(id, 0, bytes.NewReader(data)); err != nil {
		e.t.Fatal(err)
	}
	c, err := files.Inspect(e.dir.TempPath(id))
	if err != nil {
		e.t.Fatal(err)
	}
	err = e.dir.Keep(ctx, e.st, e.dir.TempPath(id), c.SHA256, func() error {
		_, err := e.st.CompleteUpload(ctx, subject, id, store.Blob{SHA256: c.SHA256, Size: c.Size}, c.Type, c.Image, t0)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return id
}

func (e *env) blob(sum string) string { return filepath.Join(e.data, "files", sum[:2], sum) }

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func TestModesAndLayout(t *testing.T) {
	e := newEnv(t)
	data := []byte("Inhalt")
	e.put(data)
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
	if entries, _ := os.ReadDir(filepath.Join(e.data, "files", "tmp")); len(entries) != 0 {
		t.Fatalf("temporary files left: %d", len(entries))
	}
}

func TestWriteAt(t *testing.T) {
	e := newEnv(t)
	const id = 7
	if n, err := e.dir.WriteAt(id, 0, strings.NewReader("abcdef")); n != 6 || err != nil {
		t.Fatal(n, err)
	}
	// An interrupted piece left more than was recorded: cut off.
	if n, err := e.dir.WriteAt(id, 3, strings.NewReader("XY")); n != 2 || err != nil {
		t.Fatal(n, err)
	}
	if got, _ := os.ReadFile(e.dir.TempPath(id)); string(got) != "abcXY" {
		t.Fatalf("%q", got)
	}
	// A read error leaves the file as before.
	broken := errors.New("connection reset")
	_, err := e.dir.WriteAt(id, 5, &failingReader{data: []byte("123"), err: broken})
	var werr *files.WriteError
	if !errors.Is(err, broken) || errors.As(err, &werr) {
		t.Fatalf("err %v", err)
	}
	if got, _ := os.ReadFile(e.dir.TempPath(id)); string(got) != "abcXY" {
		t.Fatalf("after a read error: %q", got)
	}
	if err := e.dir.RemoveTemp(id); err != nil || exists(e.dir.TempPath(id)) {
		t.Fatal(err)
	}
	if err := e.dir.RemoveTemp(id); err != nil {
		t.Fatalf("second remove: %v", err)
	}
}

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

func TestDetect(t *testing.T) {
	tests := []struct {
		head  string
		typ   string
		image bool
	}{
		{"\xFF\xD8\xFF\xE0", "image/jpeg", true},
		{"\x89PNG\x0D\x0A\x1A\x0A", "image/png", true},
		{"RIFF\x00\x00\x00\x00WEBPVP8 ", "image/webp", true},
		{"GIF89a", "image/gif", false},
		{"<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>", "text/plain", false},
		{"<?xml version=\"1.0\"?><svg/>", "text/xml", false},
		{"<html><body>", "text/html", false},
		{"%PDF-1.4", "application/pdf", false},
		{"", "text/plain", false},
	}
	for _, tc := range tests {
		typ, image := files.Detect([]byte(tc.head))
		if typ != tc.typ || image != tc.image {
			t.Errorf("%q: %s %v", tc.head, typ, image)
		}
	}
}

func TestErrorsHoldNoPath(t *testing.T) {
	e := newEnv(t)
	data := []byte("x")
	sum := hash(data)
	_, err := files.Inspect(filepath.Join(e.data, "files", sum))
	if err == nil || strings.Contains(err.Error(), sum) || strings.Contains(err.Error(), e.data) || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("err %v", err)
	}
	wrapped := &fs.PathError{Op: "write", Path: "/data/files/ab/" + sum, Err: syscall.ENOSPC}
	if err := (&files.WriteError{Err: wrapped}); !errors.Is(err, syscall.ENOSPC) {
		t.Fatal("ENOSPC lost")
	}
}

// TestCollectAndSweep: contents go with their last reference, leftovers
// after an hour; nothing a row refers to.
func TestCollectAndSweep(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	shared := []byte("zweimal")
	one := e.put(shared)
	two := e.put(shared)
	alone := []byte("einmal")
	three := e.put(alone)
	if err := e.st.CancelUpload(ctx, "a", one); err != nil {
		t.Fatal(err)
	}
	if n, err := e.dir.Collect(ctx, e.st); n != 0 || err != nil || !exists(e.blob(hash(shared))) {
		t.Fatalf("collect with a reference left: %d %v", n, err)
	}
	for _, id := range []int64{two, three} {
		if err := e.st.CancelUpload(ctx, "a", id); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := e.dir.Collect(ctx, e.st); n != 2 || err != nil || exists(e.blob(hash(shared))) || exists(e.blob(hash(alone))) {
		t.Fatalf("collect: %d %v", n, err)
	}

	// Leftovers of interruptions.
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
	e.put([]byte("bleibt")) // has its row, however old
	if err := os.Chtimes(e.blob(hash([]byte("bleibt"))), old, old); err != nil {
		t.Fatal(err)
	}
	openID, err := e.st.CreateUpload(ctx, "a", e.conv, "x", 100, 1<<40, t0)
	if err != nil {
		t.Fatal(err)
	}
	write(e.dir.TempPath(openID), old) // an open upload keeps its file
	write(e.dir.TempPath(9999), now)   // an upload that is gone
	write(filepath.Join(e.data, "files", "tmp", "t-old"), old)
	write(filepath.Join(e.data, "files", "tmp", "t-young"), now)

	n, err := e.dir.Sweep(ctx, e.st, now)
	if err != nil || n != 3 {
		t.Fatalf("sweep: %d %v", n, err)
	}
	for path, want := range map[string]bool{
		e.blob(orphanOld):                                false,
		e.blob(orphanYoung):                              true,
		e.blob(hash([]byte("bleibt"))):                   true,
		e.dir.TempPath(openID):                           true,
		e.dir.TempPath(9999):                             false,
		filepath.Join(e.data, "files", "tmp", "t-old"):   false,
		filepath.Join(e.data, "files", "tmp", "t-young"): true,
	} {
		if exists(path) != want {
			t.Errorf("%s exists: %v", filepath.Base(path), !want)
		}
	}
}

// TestDuplicateRacesCollect: uploads of one content and collections run
// at the same time; afterwards every content the database refers to is
// on disk.
func TestDuplicateRacesCollect(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	data := []byte("Foto vom Arbeitseinsatz")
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
			for i := 0; i < 50; i++ {
				id := e.putAs(who, data)
				// While this attachment refers to it, the content is there.
				if !exists(e.blob(sum)) {
					t.Error("content gone while referred to")
					return
				}
				// Most go again at once, so the content keeps losing its
				// last reference while others bring it back.
				if i%5 != 0 {
					if err := e.st.CancelUpload(ctx, who, id); err != nil {
						t.Error(err)
						return
					}
				}
			}
		}()
	}
	uploaders.Wait()
	close(stop)
	collector.Wait()

	used, err := e.st.UsedBytes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if used != int64(len(data)) {
		t.Fatalf("used %d", used)
	}
	if !exists(e.blob(sum)) {
		t.Fatal("the database refers to a content that is gone")
	}
	got, err := os.ReadFile(e.blob(sum))
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("content %q %v", got, err)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.data, "files", "tmp")); len(entries) != 0 {
		t.Fatalf("%d temporary files left", len(entries))
	}
}

// TestKeepFailedCommit: a content put in place for a commit that fails
// goes at once, unless a row refers to it; a duplicate's file stays.
func TestKeepFailedCommit(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	failed := errors.New("commit failed")
	keep := func(data []byte) error {
		t.Helper()
		tmp, err := e.dir.WriteTemp(data)
		if err != nil {
			t.Fatal(err)
		}
		err = e.dir.Keep(ctx, e.st, tmp, hash(data), func() error { return failed })
		if exists(tmp) {
			t.Error("temporary file left")
		}
		return err
	}

	fresh := []byte("neu")
	if err := keep(fresh); !errors.Is(err, failed) {
		t.Fatalf("err = %v", err)
	}
	if exists(e.blob(hash(fresh))) {
		t.Fatal("content without row stays")
	}

	dup := []byte("schon da")
	e.put(dup)
	if err := keep(dup); !errors.Is(err, failed) || !exists(e.blob(hash(dup))) {
		t.Fatalf("duplicate: %v, exists %v", err, exists(e.blob(hash(dup))))
	}

	// A row whose file was lost: the new file is its file now.
	lost := []byte("verloren")
	e.put(lost)
	if err := os.Remove(e.blob(hash(lost))); err != nil {
		t.Fatal(err)
	}
	if err := keep(lost); !errors.Is(err, failed) || !exists(e.blob(hash(lost))) {
		t.Fatalf("row without file: %v, exists %v", err, exists(e.blob(hash(lost))))
	}
}

func TestPreviewSize(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 48, 36))
	var p, j bytes.Buffer
	if err := png.Encode(&p, img); err != nil {
		t.Fatal(err)
	}
	if err := jpeg.Encode(&j, img, nil); err != nil {
		t.Fatal(err)
	}
	riff := func(chunk string, payload ...byte) []byte {
		b := append([]byte("RIFF\x00\x00\x00\x00WEBP"+chunk+"\x00\x00\x00\x00"), payload...)
		return append(b, make([]byte, 16)...)
	}
	big := image.NewGray(image.Rect(0, 0, files.MaxPreviewSide+1, 1))
	var huge bytes.Buffer
	if err := png.Encode(&huge, big); err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name string
		data []byte
		w, h int
		ok   bool
	}{
		{"png", p.Bytes(), 48, 36, true},
		{"jpeg", j.Bytes(), 48, 36, true},
		// Key frame, start code, 480 × 360.
		{"webp lossy", riff("VP8 ", 0x10, 0, 0, 0x9d, 0x01, 0x2a, 0xe0, 0x01, 0x68, 0x01), 480, 360, true},
		// 479 | 359 << 14
		{"webp lossless", riff("VP8L", 0x2f, 0xdf, 0xc1, 0x59, 0x00), 480, 360, true},
		{"webp extended", riff("VP8X", 0, 0, 0, 0, 0xdf, 0x01, 0x00, 0x67, 0x01, 0x00), 480, 360, true},
		{"webp lossy without start code", riff("VP8 ", 0x10, 0, 0, 0, 0, 0, 0xe0, 0x01, 0x68, 0x01), 0, 0, false},
		{"png signature only", append([]byte("\x89PNG\x0D\x0A\x1A\x0A"), make([]byte, 64)...), 0, 0, false},
		{"jpeg signature only", append([]byte("\xFF\xD8\xFF\xE0\x00\x10JFIF\x00"), make([]byte, 64)...), 0, 0, false},
		{"too wide", huge.Bytes(), 0, 0, false},
		{"gif", []byte("GIF89a\x01\x00\x01\x00"), 0, 0, false},
		{"empty", nil, 0, 0, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			w, h, ok := files.PreviewSize(tc.data)
			if w != tc.w || h != tc.h || ok != tc.ok {
				t.Fatalf("got %d × %d %v, want %d × %d %v", w, h, ok, tc.w, tc.h, tc.ok)
			}
		})
	}
}
