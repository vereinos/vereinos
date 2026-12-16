package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// encode makes a real 4 × 3 image, so its header tells the size.
func encode(f func(io.Writer, image.Image) error) []byte {
	var b bytes.Buffer
	if err := f(&b, image.NewGray(image.Rect(0, 0, 4, 3))); err != nil {
		panic(err)
	}
	return b.Bytes()
}

// Contents whose type the server must sniff.
var (
	jpegData = encode(func(w io.Writer, m image.Image) error { return jpeg.Encode(w, m, nil) })
	pngData  = encode(png.Encode)
	// Lossless WebP header of 4 × 3 (3 | 2 << 14), then filler.
	webpData = append([]byte("RIFF\x24\x00\x00\x00WEBPVP8L\x18\x00\x00\x00\x2f\x03\x80\x00\x00"), bytes.Repeat([]byte{3}, 100)...)
	gifData  = []byte("GIF89a\x01\x00\x01\x00")
	htmlData = []byte("<!DOCTYPE html><html><script>alert(document.cookie)</script></html>")
	svgData  = []byte(`<?xml version="1.0"?><svg xmlns="http://www.w3.org/2000/svg" onload="alert(1)"></svg>`)
	pdfData  = []byte("%PDF-1.7\n1 0 obj\n<<>>\nendobj\n")
)

// raw sends method path with body of length bytes (-1: unknown) as
// subject ("" = none); writes carry the right Origin and an
// application/octet-stream body unless headers override them.
func (e *env) raw(subject, method, path string, body io.Reader, length int64, headers ...string) reply {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, body)
	if err != nil {
		e.t.Fatal(err)
	}
	if body != nil {
		req.ContentLength = length
	}
	req.Header.Set("Origin", moduleURL)
	req.Header.Set("Content-Type", "application/octet-stream")
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	if subject != "" {
		req.AddCookie(&http.Cookie{Name: "s", Value: subject})
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: raw}
}

func (e *env) createUpload(subject string, conv int64, name string, size int64) (int64, reply) {
	e.t.Helper()
	r := e.call(subject, "POST", fmt.Sprintf("/api/v1/conversations/%d/uploads", conv), map[string]any{"name": name, "size": size})
	if r.status != 201 {
		return 0, r
	}
	var out struct {
		ID         int64 `json:"id"`
		ChunkBytes int64 `json:"chunk_bytes"`
	}
	r.decode(e.t, &out)
	if out.ChunkBytes != ChunkBytes {
		e.t.Fatalf("chunk_bytes %d", out.ChunkBytes)
	}
	return out.ID, r
}

func (e *env) chunk(subject string, id, offset int64, data []byte) reply {
	e.t.Helper()
	return e.raw(subject, "PUT", fmt.Sprintf("/api/v1/uploads/%d?offset=%d", id, offset), bytes.NewReader(data), int64(len(data)))
}

// upload sends data in pieces of ChunkBytes and returns the attachment
// and the last answer.
func (e *env) upload(subject string, conv int64, name string, data []byte) (store.Attachment, reply) {
	e.t.Helper()
	id, r := e.createUpload(subject, conv, name, int64(len(data)))
	if id == 0 {
		e.t.Fatalf("create upload: %d %s", r.status, r.body)
	}
	var offset int64
	for {
		end := min(offset+ChunkBytes, int64(len(data)))
		r = e.chunk(subject, id, offset, data[offset:end])
		if r.status != 200 {
			e.t.Fatalf("chunk at %d: %d %s", offset, r.status, r.body)
		}
		var out struct {
			Received   *int64            `json:"received"`
			Attachment *store.Attachment `json:"attachment"`
		}
		r.decode(e.t, &out)
		if out.Attachment != nil {
			return *out.Attachment, r
		}
		offset = *out.Received
	}
}

func (e *env) postWith(subject string, conv int64, body string, attachments ...int64) reply {
	e.t.Helper()
	return e.call(subject, "POST", fmt.Sprintf("/api/v1/conversations/%d/messages", conv),
		map[string]any{"body": body, "attachments": attachments})
}

type download struct {
	status int
	header http.Header
	body   []byte
}

func (e *env) download(subject, path string, headers ...string) download {
	e.t.Helper()
	req, _ := http.NewRequest("GET", e.srv.URL+path, nil)
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	if subject != "" {
		req.AddCookie(&http.Cookie{Name: "s", Value: subject})
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return download{status: resp.StatusCode, header: resp.Header, body: raw}
}

// blobFiles lists the stored contents under files/ (not tmp).
func (e *env) blobFiles() []string {
	e.t.Helper()
	var out []string
	root := filepath.Join(e.data, "files")
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == "tmp" {
			return filepath.SkipDir
		}
		if !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) tempFiles() []string {
	e.t.Helper()
	entries, err := os.ReadDir(filepath.Join(e.data, "files", "tmp"))
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, d := range entries {
		out = append(out, d.Name())
	}
	return out
}

// pattern is content made up on the fly, so tests of large files hold
// nothing in memory.
type pattern struct{ size int64 }

func (p pattern) ReadAt(b []byte, off int64) (int, error) {
	if off >= p.size {
		return 0, io.EOF
	}
	n := len(b)
	if rest := p.size - off; int64(n) > rest {
		n = int(rest)
	}
	for i := 0; i < n; i++ {
		x := off + int64(i)
		b[i] = byte(x*7 + x>>9 + x>>17)
	}
	if n < len(b) {
		return n, io.EOF
	}
	return n, nil
}

// TestLargeUploadInPieces: 25 MB go up in pieces, come back byte for
// byte, and the server's allocations stay far below the file's size.
func TestLargeUploadInPieces(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	const size = 25 << 20
	src := pattern{size}
	want := sha256.New()
	if _, err := io.Copy(want, io.NewSectionReader(src, 0, size)); err != nil {
		t.Fatal(err)
	}
	id, r := e.createUpload("a", g.ID, "Einsatz.bin", size)
	if id == 0 {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	url := fmt.Sprintf("%s/api/v1/uploads/%d?offset=", e.srv.URL, id)
	client := e.srv.Client()
	put := func(offset, n int64) *http.Response {
		req, _ := http.NewRequest("PUT", fmt.Sprint(url, offset), io.NewSectionReader(src, offset, n))
		req.ContentLength = n
		req.Header.Set("Origin", moduleURL)
		req.Header.Set("Content-Type", "application/octet-stream")
		req.AddCookie(&http.Cookie{Name: "s", Value: "a"})
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	var last []byte
	for offset := int64(0); offset < size; offset += ChunkBytes {
		resp := put(offset, min(ChunkBytes, size-offset))
		last, _ = io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != 200 {
			t.Fatalf("piece at %d: %d %s", offset, resp.StatusCode, last)
		}
	}
	runtime.ReadMemStats(&after)
	grown := after.TotalAlloc - before.TotalAlloc
	if grown >= 8<<20 {
		t.Fatalf("TotalAlloc grew by %d bytes during the upload", grown)
	}
	t.Logf("TotalAlloc grew by %d bytes for %d bytes uploaded", grown, size)

	var out struct {
		Attachment store.Attachment `json:"attachment"`
	}
	if err := json.Unmarshal(last, &out); err != nil || out.Attachment.ID != id || out.Attachment.Size != size ||
		out.Attachment.Name != "Einsatz.bin" || out.Attachment.Image {
		t.Fatalf("last answer %s", last)
	}
	resp, err := func() (*http.Response, error) {
		req, _ := http.NewRequest("GET", fmt.Sprintf("%s/api/v1/files/%d", e.srv.URL, id), nil)
		req.AddCookie(&http.Cookie{Name: "s", Value: "a"})
		return client.Do(req)
	}()
	if err != nil {
		t.Fatal(err)
	}
	got := sha256.New()
	n, _ := io.Copy(got, resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || n != size || !bytes.Equal(got.Sum(nil), want.Sum(nil)) {
		t.Fatalf("download: %d, %d bytes, equal %v", resp.StatusCode, n, bytes.Equal(got.Sum(nil), want.Sum(nil)))
	}
	if tmp := e.tempFiles(); len(tmp) != 0 {
		t.Fatalf("temporary files left: %v", tmp)
	}
}

func TestUploadTooLarge(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	if _, r := e.createUpload("a", g.ID, "x", 25<<20+1); r.status != 413 || r.errCode() != "file_too_large" {
		t.Fatalf("25 MB + 1: %d %s", r.status, r.body)
	}
	if id, r := e.createUpload("a", g.ID, "x", 25<<20); id == 0 {
		t.Fatalf("25 MB: %d %s", r.status, r.body)
	} else if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/uploads/%d", id), nil); r.status != 204 {
		t.Fatalf("cancel: %d", r.status)
	}
	for _, size := range []any{-1, nil, "3"} {
		r := e.call("a", "POST", fmt.Sprintf("/api/v1/conversations/%d/uploads", g.ID), map[string]any{"name": "x", "size": size})
		if r.status != 400 {
			t.Fatalf("size %v: %d %s", size, r.status, r.body)
		}
	}

	tests := []struct {
		name   string
		size   int64
		piece  int
		length int64 // -1: unknown, the server must stop reading itself
	}{
		{"piece over 4 MiB", 10 << 20, MaxChunk + 1, MaxChunk + 1},
		{"piece over 4 MiB, length unknown", 10 << 20, MaxChunk + 1, -1},
		{"more than announced", 10, 11, 11},
		{"more than announced, length unknown", 10, 11, -1},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			id, r := e.createUpload("a", g.ID, "x", tc.size)
			if id == 0 {
				t.Fatalf("create: %d %s", r.status, r.body)
			}
			data := bytes.Repeat([]byte{7}, tc.piece)
			var body io.Reader = bytes.NewReader(data)
			if tc.length < 0 {
				body = struct{ io.Reader }{body} // hides the length
			}
			r = e.raw("a", "PUT", fmt.Sprintf("/api/v1/uploads/%d?offset=0", id), body, tc.length)
			if r.status != 413 {
				t.Fatalf("%d %s", r.status, r.body)
			}
			if tmp := e.tempFiles(); len(tmp) != 0 {
				t.Fatalf("temporary file left: %v", tmp)
			}
			if r := e.chunk("a", id, 0, []byte{1}); r.status != 404 {
				t.Fatalf("upload not discarded: %d %s", r.status, r.body)
			}
		})
	}
}

// TestQuota: concurrent reservations get exactly as many 201 as fit,
// and cancelling or expiring frees the space.
func TestQuota(t *testing.T) {
	e := newEnv(t, events.Options{})
	opts := e.opts
	opts.QuotaBytes = 10 << 20
	e.restart(opts)
	people := make([]string, 20)
	for i := range people {
		people[i] = fmt.Sprintf("p%02d", i)
	}
	e.account(people...)
	g := e.group(people[0], people[1:]...)

	var mu sync.Mutex
	var created []int64
	codes := map[int]int{}
	var wg sync.WaitGroup
	for _, p := range people {
		wg.Add(1)
		go func() {
			defer wg.Done()
			id, r := e.createUpload(p, g.ID, "x", 1<<20)
			mu.Lock()
			defer mu.Unlock()
			codes[r.status]++
			if r.status == 507 && r.errCode() != "quota_exceeded" {
				t.Errorf("507 with %s", r.body)
			}
			if id != 0 {
				created = append(created, id)
			}
		}()
	}
	wg.Wait()
	if codes[201] != 10 || codes[507] != 10 {
		t.Fatalf("answers %v", codes)
	}
	// Space comes back when an upload is cancelled ...
	owner := func(id int64) string {
		for _, p := range people {
			if _, err := e.st.Upload(context.Background(), p, id); err == nil {
				return p
			}
		}
		t.Fatalf("no owner of %d", id)
		return ""
	}
	if r := e.call(owner(created[0]), "DELETE", fmt.Sprintf("/api/v1/uploads/%d", created[0]), nil); r.status != 204 {
		t.Fatalf("cancel: %d", r.status)
	}
	if id, r := e.createUpload("p00", g.ID, "x", 1<<20); id == 0 {
		t.Fatalf("after cancel: %d %s", r.status, r.body)
	}
	if _, r := e.createUpload("p01", g.ID, "x", 1); r.status != 507 {
		t.Fatalf("full again: %d", r.status)
	}
	// ... and when uploads expire.
	if c, err := e.st.Purge(context.Background(), e.clock().Add(store.UploadTTL+time.Minute), 365*24*time.Hour); err != nil || c.Uploads != 10 {
		t.Fatalf("purge %+v %v", c, err)
	}
	if id, r := e.createUpload("p01", g.ID, "x", 10<<20); id == 0 {
		t.Fatalf("after expiry: %d %s", r.status, r.body)
	}
}

func TestOpenUploadsPerAccount(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	g := e.group("a")
	for i := 0; i < store.MaxOpenUploads; i++ {
		if id, r := e.createUpload("a", g.ID, "x", 10); id == 0 {
			t.Fatalf("upload %d: %d %s", i, r.status, r.body)
		}
	}
	if _, r := e.createUpload("a", g.ID, "x", 10); r.status != 429 || r.errCode() != "too_many_uploads" {
		t.Fatalf("fourth: %d %s", r.status, r.body)
	}
	// Complete ones count apart: enough for two messages may wait.
	e.account("b")
	g2 := e.group("b")
	var ids []int64
	for i := 0; i < store.MaxUnsentUploads; i++ {
		att, _ := e.upload("b", g2.ID, "x", []byte{byte(i)})
		ids = append(ids, att.ID)
	}
	if _, r := e.createUpload("b", g2.ID, "x", 1); r.status != 429 || r.errCode() != "too_many_uploads" {
		t.Fatalf("over the unsent ones: %d %s", r.status, r.body)
	}
	if r := e.postWith("b", g2.ID, "", ids[:store.MaxAttachments]...); r.status != 201 {
		t.Fatalf("send: %d %s", r.status, r.body)
	}
	if id, r := e.createUpload("b", g2.ID, "x", 1); id == 0 {
		t.Fatalf("after sending: %d %s", r.status, r.body)
	}
}

// TestPreviewQuota: a preview with a content no attachment uses yet
// counts against the quota; refused, its file goes at once.
func TestPreviewQuota(t *testing.T) {
	e := newEnv(t, events.Options{})
	opts := e.opts
	opts.QuotaBytes = int64(len(pngData)+len(jpegData)) + 10
	e.restart(opts)
	e.account("a", "b")
	g := e.group("a")
	e.upload("b", e.group("b").ID, "y.jpg", jpegData)
	att, _ := e.upload("a", g.ID, "x.png", pngData)
	thumb := fmt.Sprintf("/api/v1/uploads/%d/thumbnail", att.ID)
	// At a full quota every preview is refused alike, whether its content
	// is new, someone else's or one's own: the answer tells nothing.
	var first reply
	for i, data := range [][]byte{webpData, jpegData, pngData} {
		r := e.raw("a", "PUT", thumb, bytes.NewReader(data), int64(len(data)))
		if r.status != 507 || r.errCode() != "quota_exceeded" {
			t.Fatalf("preview %d over the quota: %d %s", i, r.status, r.body)
		}
		if i == 0 {
			first = r
		} else if string(r.body) != string(first.body) {
			t.Fatalf("answers differ: %s / %s", first.body, r.body)
		}
	}
	if f := e.blobFiles(); len(f) != 2 {
		t.Fatalf("%d contents after refused previews", len(f))
	}
	if f := e.tempFiles(); len(f) != 0 {
		t.Fatalf("temporary files left: %v", f)
	}
	opts.QuotaBytes += int64(len(pngData))
	e.restart(opts)
	if r := e.raw("a", "PUT", thumb, bytes.NewReader(pngData), int64(len(pngData))); r.status != 204 {
		t.Fatalf("preview within the quota: %d %s", r.status, r.body)
	}
	// A content that is stored already takes no more room.
	if used, err := e.st.UsedBytes(context.Background()); err != nil || used != int64(len(pngData)+len(jpegData)) {
		t.Fatalf("used %d %v", used, err)
	}
	// A preview without readable size is no preview.
	broken := append([]byte("\x89PNG\x0D\x0A\x1A\x0A"), make([]byte, 64)...)
	if r := e.raw("a", "PUT", thumb, bytes.NewReader(broken), int64(len(broken))); r.status != 415 {
		t.Fatalf("preview without size: %d %s", r.status, r.body)
	}
}

// TestLeaveLastCollects: when the last member leaves, the conversation
// goes, and its files at once, not with the next retention run.
func TestLeaveLastCollects(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	g := e.group("a")
	att, _ := e.upload("a", g.ID, "x.pdf", pdfData)
	if r := e.postWith("a", g.ID, "", att.ID); r.status != 201 {
		t.Fatalf("send: %d %s", r.status, r.body)
	}
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/a", g.ID), nil); r.status != 204 {
		t.Fatalf("leave: %d %s", r.status, r.body)
	}
	if f := e.blobFiles(); len(f) != 0 {
		t.Fatalf("files left: %d", len(f))
	}
}

// TestDuplicates: the same content twice lies once on disk and counts
// once, the answers look alike and tell nothing, and the file goes with
// its last reference.
func TestDuplicates(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g1 := e.group("a", "b")
	g2 := e.group("b")
	data := bytes.Repeat([]byte("Protokoll der Sitzung "), 1000)
	sum := sha256.Sum256(data)
	hexSum := hex.EncodeToString(sum[:])

	id1, c1 := e.createUpload("a", g1.ID, "Protokoll.txt", int64(len(data)))
	id2, c2 := e.createUpload("b", g2.ID, "Protokoll.txt", int64(len(data)))
	r1 := e.chunk("a", id1, 0, data)
	r2 := e.chunk("b", id2, 0, data)
	strip := func(r reply, id int64) string {
		return strings.ReplaceAll(string(r.body), fmt.Sprintf(`"id":%d`, id), `"id":ID`)
	}
	if strip(c1, id1) != strip(c2, id2) || strip(r1, id1) != strip(r2, id2) || r1.status != r2.status {
		t.Fatalf("answers differ:\n%s %s\n%s %s", c1.body, r1.body, c2.body, r2.body)
	}
	for _, r := range []reply{c1, c2, r1, r2} {
		if strings.Contains(string(r.body), hexSum) || strings.Contains(string(r.body), "sha") {
			t.Fatalf("hash in answer %s", r.body)
		}
	}
	if f := e.blobFiles(); len(f) != 1 || filepath.Base(f[0]) != hexSum {
		t.Fatalf("files %v", f)
	}
	if used, err := e.st.UsedBytes(context.Background()); err != nil || used != int64(len(data)) {
		t.Fatalf("used %d %v", used, err)
	}

	m1 := e.postWith("a", g1.ID, "", id1)
	m2 := e.postWith("b", g2.ID, "Nochmal", id2)
	if m1.status != 201 || m2.status != 201 {
		t.Fatalf("send: %d %s / %d %s", m1.status, m1.body, m2.status, m2.body)
	}
	var msg store.Message
	m1.decode(t, &msg)
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/messages/%d", msg.ID), nil); r.status != 200 || !strings.Contains(string(r.body), `"attachments":[]`) {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if f := e.blobFiles(); len(f) != 1 {
		t.Fatal("file went with the first reference")
	}
	if d := e.download("a", fmt.Sprintf("/api/v1/files/%d", id1)); d.status != 404 {
		t.Fatalf("deleted attachment: %d", d.status)
	}
	if d := e.download("b", fmt.Sprintf("/api/v1/files/%d", id2)); d.status != 200 || !bytes.Equal(d.body, data) {
		t.Fatalf("remaining attachment: %d", d.status)
	}
	m2.decode(t, &msg)
	if r := e.call("b", "DELETE", fmt.Sprintf("/api/v1/messages/%d", msg.ID), nil); r.status != 200 {
		t.Fatalf("delete: %d", r.status)
	}
	if f := e.blobFiles(); len(f) != 0 {
		t.Fatalf("file stays after the last reference: %v", f)
	}
}

// TestTypes: only the content decides; only JPEG, PNG and WebP are
// images and inline.
func TestTypes(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	g := e.group("a")
	tests := []struct {
		name  string
		data  []byte
		image bool
		typ   string // in the API
	}{
		{"foto.jpg", jpegData, true, "image/jpeg"},
		{"bild.png", pngData, true, "image/png"},
		{"bild.webp", webpData, true, "image/webp"},
		{"bild.gif", gifData, false, "image/gif"},
		{"harmlos.jpg", htmlData, false, "text/html"},
		{"logo.svg", svgData, false, "text/xml"},
		{"protokoll.pdf", pdfData, false, "application/pdf"},
		{"programm.exe", pngData, true, "image/png"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			att, _ := e.upload("a", g.ID, tc.name, tc.data)
			if att.Image != tc.image || att.Type != tc.typ || att.Name != tc.name || att.Thumbnail {
				t.Fatalf("attachment %+v", att)
			}
			d := e.download("a", fmt.Sprintf("/api/v1/files/%d", att.ID))
			ct, cd := d.header.Get("Content-Type"), d.header.Get("Content-Disposition")
			if tc.image && (ct != tc.typ || !strings.HasPrefix(cd, "inline;")) {
				t.Fatalf("image served as %q, %q", ct, cd)
			}
			if !tc.image && (ct != "application/octet-stream" || !strings.HasPrefix(cd, "attachment;")) {
				t.Fatalf("file served as %q, %q", ct, cd)
			}
			if !bytes.Equal(d.body, tc.data) {
				t.Fatal("content differs")
			}
			// Previews only for images, and only images as previews.
			thumb := fmt.Sprintf("/api/v1/uploads/%d/thumbnail", att.ID)
			if !tc.image {
				if r := e.raw("a", "PUT", thumb, bytes.NewReader(jpegData), int64(len(jpegData))); r.status != 415 {
					t.Fatalf("preview of a file: %d %s", r.status, r.body)
				}
				return
			}
			for _, bad := range [][]byte{htmlData, svgData, gifData, pdfData} {
				if r := e.raw("a", "PUT", thumb, bytes.NewReader(bad), int64(len(bad))); r.status != 415 || r.errCode() != "unsupported_type" {
					t.Fatalf("preview %.10q: %d %s", bad, r.status, r.body)
				}
			}
			big := append(append([]byte{}, jpegData...), make([]byte, MaxThumbnail)...)
			if r := e.raw("a", "PUT", thumb, bytes.NewReader(big), int64(len(big))); r.status != 413 {
				t.Fatalf("large preview: %d", r.status)
			}
			if r := e.raw("a", "PUT", thumb, bytes.NewReader(webpData), int64(len(webpData))); r.status != 204 {
				t.Fatalf("preview: %d %s", r.status, r.body)
			}
			m := e.postWith("a", g.ID, "", att.ID)
			if m.status != 201 || !strings.Contains(string(m.body), `"thumbnail":true,"thumbnail_width":4,"thumbnail_height":3`) {
				t.Fatalf("send: %d %s", m.status, m.body)
			}
			d = e.download("a", fmt.Sprintf("/api/v1/files/%d/thumbnail", att.ID))
			if d.status != 200 || d.header.Get("Content-Type") != "image/webp" || !bytes.Equal(d.body, webpData) ||
				d.header.Get("ETag") == e.download("a", fmt.Sprintf("/api/v1/files/%d", att.ID)).header.Get("ETag") {
				t.Fatalf("preview download: %d %v", d.status, d.header)
			}
			// After sending, the preview is fixed.
			if r := e.raw("a", "PUT", thumb, bytes.NewReader(pngData), int64(len(pngData))); r.status != 404 {
				t.Fatalf("preview after sending: %d", r.status)
			}
		})
	}
	// Uploads of the same image and previews share contents; nothing of a
	// replaced preview stays.
	att, _ := e.upload("a", g.ID, "x.png", pngData)
	thumb := fmt.Sprintf("/api/v1/uploads/%d/thumbnail", att.ID)
	before := len(e.blobFiles())
	for _, p := range [][]byte{append([]byte{}, append(jpegData, 'x')...), append([]byte{}, append(jpegData, 'y')...)} {
		if r := e.raw("a", "PUT", thumb, bytes.NewReader(p), int64(len(p))); r.status != 204 {
			t.Fatalf("preview: %d", r.status)
		}
	}
	if after := len(e.blobFiles()); after != before+1 {
		t.Fatalf("%d files before, %d after replacing a preview", before, after)
	}
	if d := e.download("a", fmt.Sprintf("/api/v1/files/%d/thumbnail", att.ID)); d.status != 200 || d.body[len(d.body)-1] != 'y' {
		t.Fatalf("preview: %d", d.status)
	}
	// No preview: 404.
	plain, _ := e.upload("a", g.ID, "y.png", append(append([]byte{}, pngData...), 'z'))
	if d := e.download("a", fmt.Sprintf("/api/v1/files/%d/thumbnail", plain.ID)); d.status != 404 {
		t.Fatalf("missing preview: %d", d.status)
	}
	// An incomplete upload has no preview yet.
	id, _ := e.createUpload("a", g.ID, "z.png", 1000)
	if r := e.raw("a", "PUT", fmt.Sprintf("/api/v1/uploads/%d/thumbnail", id), bytes.NewReader(jpegData), int64(len(jpegData))); r.status != 409 {
		t.Fatalf("preview of an incomplete upload: %d", r.status)
	}
}

func TestDownloadHeaders(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	g := e.group("a")
	data := append(append([]byte{}, pdfData...), bytes.Repeat([]byte("Seite "), 500)...)
	att, _ := e.upload("a", g.ID, "Übersicht März.pdf", data)
	img, _ := e.upload("a", g.ID, "Grüße.png", pngData)
	sum := sha256.Sum256(data)
	for _, tc := range []struct {
		path, disposition string
	}{
		{fmt.Sprintf("/api/v1/files/%d", att.ID), `attachment; filename*=utf-8''%C3%9Cbersicht%20M%C3%A4rz.pdf`},
		{fmt.Sprintf("/api/v1/files/%d", img.ID), `inline; filename*=utf-8''Gr%C3%BC%C3%9Fe.png`},
	} {
		d := e.download("a", tc.path)
		h := d.header
		etag := h.Get("ETag")
		if d.status != 200 || h.Get("X-Content-Type-Options") != "nosniff" ||
			h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
			h.Get("Cross-Origin-Resource-Policy") != "same-origin" || h.Get("Cache-Control") != "private, no-cache" ||
			h.Get("Content-Disposition") != tc.disposition || etag == "" || strings.Contains(etag, hex.EncodeToString(sum[:])[:8]) {
			t.Fatalf("%s: %d %v", tc.path, d.status, h)
		}
		if d := e.download("a", tc.path, "If-None-Match", etag); d.status != 304 {
			t.Fatalf("If-None-Match: %d", d.status)
		}
	}
	if etag := e.download("a", fmt.Sprintf("/api/v1/files/%d", att.ID)).header.Get("ETag"); etag != fmt.Sprintf(`"%d"`, att.ID) {
		t.Fatalf("ETag %s", etag)
	}
	d := e.download("a", fmt.Sprintf("/api/v1/files/%d", att.ID), "Range", "bytes=10-19")
	if d.status != 206 || !bytes.Equal(d.body, data[10:20]) {
		t.Fatalf("range: %d %q", d.status, d.body)
	}
}

// TestFileAccess: only members see sent files, only the uploader sees an
// unsent one; the rest is 404, without session 401, from elsewhere 403.
func TestFileAccess(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b", "c", "x")
	g := e.group("a", "b", "c")
	sent, _ := e.upload("a", g.ID, "sent.pdf", pdfData)
	if r := e.postWith("a", g.ID, "", sent.ID); r.status != 201 {
		t.Fatalf("send: %d %s", r.status, r.body)
	}
	unsent, _ := e.upload("a", g.ID, "unsent.png", pngData)
	open, _ := e.createUpload("a", g.ID, "open.bin", 100)
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/c", g.ID), nil); r.status != 204 {
		t.Fatalf("remove c: %d", r.status)
	}
	file := func(id int64) string { return fmt.Sprintf("/api/v1/files/%d", id) }

	if d := e.download("b", file(sent.ID)); d.status != 200 {
		t.Fatalf("member: %d", d.status)
	}
	for _, tc := range []struct {
		who, what string
		r         func() int
	}{
		{"x", "sent file", func() int { return e.download("x", file(sent.ID)).status }},
		{"c", "sent file after leaving", func() int { return e.download("c", file(sent.ID)).status }},
		{"b", "unsent file", func() int { return e.download("b", file(unsent.ID)).status }},
		{"b", "preview of an unsent file", func() int { return e.download("b", file(unsent.ID)+"/thumbnail").status }},
		{"b", "piece of a foreign upload", func() int { return e.chunk("b", open, 0, []byte{1}).status }},
		{"b", "preview of a foreign upload", func() int {
			return e.raw("b", "PUT", fmt.Sprintf("/api/v1/uploads/%d/thumbnail", unsent.ID), bytes.NewReader(jpegData), int64(len(jpegData))).status
		}},
		{"b", "cancel a foreign upload", func() int { return e.call("b", "DELETE", fmt.Sprintf("/api/v1/uploads/%d", open), nil).status }},
		{"b", "send a foreign upload", func() int { return e.postWith("b", g.ID, "", unsent.ID).status }},
		{"x", "upload into a foreign conversation", func() int { _, r := e.createUpload("x", g.ID, "x", 1); return r.status }},
		{"c", "upload after leaving", func() int { _, r := e.createUpload("c", g.ID, "x", 1); return r.status }},
		{"x", "unknown file", func() int { return e.download("x", file(9999)).status }},
	} {
		want := 404
		if strings.HasPrefix(tc.what, "send") {
			want = 400 // the conversation is b's, the attachment is not
		}
		if got := tc.r(); got != want {
			t.Errorf("%s, %s: %d, want %d", tc.who, tc.what, got, want)
		}
	}
	if d := e.download("a", file(unsent.ID)); d.status != 200 {
		t.Fatalf("uploader: %d", d.status)
	}

	// Without session 401, from elsewhere 403.
	if d := e.download("", file(sent.ID)); d.status != 401 {
		t.Fatalf("no session: %d", d.status)
	}
	if r := e.chunk("", open, 0, []byte{1}); r.status != 401 {
		t.Fatalf("no session: %d", r.status)
	}
	put := fmt.Sprintf("/api/v1/uploads/%d?offset=0", open)
	for _, h := range [][]string{
		{"Origin", "https://evil.example"},
		{"Origin", ""},
		{"Content-Type", "text/plain"},
		{"Content-Type", ""},
	} {
		if r := e.raw("a", "PUT", put, bytes.NewReader([]byte{1}), 1, h...); r.status != 403 {
			t.Fatalf("%v: %d", h, r.status)
		}
	}
	if r := e.call("a", "POST", fmt.Sprintf("/api/v1/conversations/%d/uploads", g.ID), map[string]any{"name": "x", "size": 1}, "Origin", "https://evil.example"); r.status != 403 {
		t.Fatalf("create from elsewhere: %d", r.status)
	}
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/uploads/%d", open), nil, "Origin", "https://evil.example"); r.status != 403 {
		t.Fatalf("cancel from elsewhere: %d", r.status)
	}
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/uploads/%d", open), nil); r.status != 204 {
		t.Fatalf("cancel: %d", r.status)
	}
	if r := e.call("a", "DELETE", fmt.Sprintf("/api/v1/uploads/%d", open), nil); r.status != 404 {
		t.Fatalf("cancel twice: %d", r.status)
	}
}

// TestOffset: a wrong offset gives 409 with what arrived, and the upload
// goes on from there (tus).
func TestOffset(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	g := e.group("a")
	data := bytes.Repeat([]byte("abcdefgh"), 3<<17) // 3 MiB
	id, _ := e.createUpload("a", g.ID, "x.bin", int64(len(data)))
	if r := e.chunk("a", id, 0, data[:1<<20]); r.status != 200 || strings.TrimSpace(string(r.body)) != `{"received":1048576}` {
		t.Fatalf("first: %d %s", r.status, r.body)
	}
	for _, offset := range []int64{0, 5, 2 << 20} {
		r := e.chunk("a", id, offset, data[:10])
		var out struct {
			Error    string `json:"error"`
			Received int64  `json:"received"`
		}
		r.decode(t, &out)
		if r.status != 409 || out.Error != "offset_mismatch" || out.Received != 1<<20 {
			t.Fatalf("offset %d: %d %s", offset, r.status, r.body)
		}
	}
	for _, q := range []string{"", "?offset=", "?offset=-1", "?offset=x"} {
		if r := e.raw("a", "PUT", fmt.Sprintf("/api/v1/uploads/%d%s", id, q), bytes.NewReader([]byte{1}), 1); r.status != 400 {
			t.Fatalf("%q: %d", q, r.status)
		}
	}
	if r := e.chunk("a", id, 1<<20, data[1<<20:]); r.status != 200 || !strings.Contains(string(r.body), `"attachment"`) {
		t.Fatalf("rest: %d %s", r.status, r.body)
	}
	if d := e.download("a", fmt.Sprintf("/api/v1/files/%d", id)); !bytes.Equal(d.body, data) {
		t.Fatal("content differs")
	}
	if r := e.chunk("a", id, 0, data[:1]); r.status != 409 {
		t.Fatalf("piece after completion: %d", r.status)
	}
}

func TestSendAttachments(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	other := e.group("a")
	var ids []int64
	for i := 0; i < store.MaxAttachments+1; i++ {
		att, _ := e.upload("a", g.ID, fmt.Sprintf("f%d.txt", i), []byte(fmt.Sprintf("Datei %d", i)))
		ids = append(ids, att.ID)
	}
	elsewhere, _ := e.upload("a", other.ID, "x.txt", []byte("woanders"))
	open, _ := e.createUpload("a", g.ID, "open.txt", 100)
	for _, tc := range []struct {
		name string
		body string
		ids  []int64
		code string
	}{
		{"too many", "", ids, "too_many_attachments"},
		{"no text, no files", "", nil, "invalid_body"},
		{"twice the same", "", []int64{ids[0], ids[0]}, "invalid_attachments"},
		{"incomplete", "", []int64{open}, "invalid_attachments"},
		{"other conversation", "", []int64{elsewhere.ID}, "invalid_attachments"},
		{"unknown", "", []int64{99999}, "invalid_attachments"},
		{"control characters", "\x01", ids[:1], "invalid_body"},
	} {
		if r := e.postWith("a", g.ID, tc.body, tc.ids...); r.status != 400 || r.errCode() != tc.code {
			t.Fatalf("%s: %d %s", tc.name, r.status, r.body)
		}
	}
	r := e.postWith("a", g.ID, "", ids[:store.MaxAttachments]...)
	if r.status != 201 {
		t.Fatalf("send: %d %s", r.status, r.body)
	}
	var m store.Message
	r.decode(t, &m)
	if m.Body != "" || len(m.Attachments) != store.MaxAttachments || m.Attachments[0].ID != ids[0] || m.Attachments[3].Name != "f3.txt" ||
		m.Attachments[3].Size != 7 || m.Attachments[3].Type != "text/plain" {
		t.Fatalf("message %+v", m)
	}
	if r := e.postWith("a", g.ID, "nochmal", ids[0]); r.status != 400 {
		t.Fatalf("sent twice: %d", r.status)
	}
	// b sees them in the history and may download.
	r = e.call("b", "GET", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), nil)
	var page struct {
		Messages []store.Message `json:"messages"`
	}
	r.decode(t, &page)
	if len(page.Messages) != 1 || len(page.Messages[0].Attachments) != store.MaxAttachments {
		t.Fatalf("history %s", r.body)
	}
	if d := e.download("b", fmt.Sprintf("/api/v1/files/%d", ids[2])); d.status != 200 || string(d.body) != "Datei 2" {
		t.Fatalf("download: %d %q", d.status, d.body)
	}
	// Plain messages carry an empty list.
	if plain := e.post("a", g.ID, "Hallo"); plain.Attachments == nil || len(plain.Attachments) != 0 {
		t.Fatalf("plain message %+v", plain)
	}
}

func TestCleanName(t *testing.T) {
	long := strings.Repeat("ä", 200) + ".pdf"
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"Protokoll.pdf", "Protokoll.pdf", true},
		{"../../etc/passwd", ".._.._etc_passwd", true},
		{`C:\Users\x.txt`, "C:_Users_x.txt", true},
		{"  ", "datei", true},
		{"", "datei", true},
		{"a\x00b", "", false},
		{"a\nb", "", false},
		{"Rechnung\u202efdp.exe", "Rechnung_fdp.exe", true},
		{"a\u2066b\u200fc", "a_b_c", true},
		{"\xff", "", false},
		{long, strings.Repeat("ä", 125) + ".pdf", true},
		{strings.Repeat("x", 300), strings.Repeat("x", 255), true},
	}
	for _, tc := range tests {
		got, ok := cleanName(tc.in)
		if got != tc.want || ok != tc.ok || len(got) > MaxFileName {
			t.Errorf("cleanName(%.20q) = %.20q, %v", tc.in, got, ok)
		}
	}
}

func TestUploadSlots(t *testing.T) {
	s := newUploadSlots()
	r1, ok1 := s.acquire("a", 1)
	_, ok2 := s.acquire("a", 1) // the same upload
	r3, ok3 := s.acquire("a", 2)
	_, ok4 := s.acquire("a", 3) // a third for a
	if !ok1 || ok2 || !ok3 || ok4 {
		t.Fatal(ok1, ok2, ok3, ok4)
	}
	r1()
	r3()
	var releases []func()
	for i := 0; i < MaxUploadRequests; i++ {
		r, ok := s.acquire(fmt.Sprint("p", i), int64(10+i))
		if !ok {
			t.Fatalf("slot %d", i)
		}
		releases = append(releases, r)
	}
	if _, ok := s.acquire("q", 99); ok {
		t.Fatal("more than the overall limit")
	}
	for _, r := range releases {
		r()
	}
	if s.total != 0 || len(s.per) != 0 || len(s.busy) != 0 {
		t.Fatalf("not released: %+v", s)
	}
}
