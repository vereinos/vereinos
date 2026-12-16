package api_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
)

// multipartBody is a form with the part file named name with data, sent
// with the client type typ ("" for none).
func multipartBody(t *testing.T, name, typ string, data []byte) (string, []byte) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	h := textproto.MIMEHeader{}
	h.Set("Content-Disposition", mime.FormatMediaType("form-data", map[string]string{"name": "file", "filename": name}))
	if typ != "" {
		h.Set("Content-Type", typ)
	}
	w, err := mw.CreatePart(h)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return mw.FormDataContentType(), b.Bytes()
}

// upload posts data as the receipt name to path the way the browser
// does; typ is the type the client claims.
func (e *env) upload(c *http.Cookie, path, name, typ string, data []byte) *httptest.ResponseRecorder {
	e.t.Helper()
	ct, body := multipartBody(e.t, name, typ, data)
	r := httptest.NewRequest("POST", path, bytes.NewReader(body))
	r.AddCookie(c)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", ct)
	return e.do(r)
}

type attachmentT struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Type      string `json:"type"`
	Size      int64  `json:"size"`
	Protected bool   `json:"protected"`
	CreatedAt string `json:"createdAt"`
}

func (e *env) attach(c *http.Cookie, path, name string, data []byte) attachmentT {
	e.t.Helper()
	w := e.upload(c, path, name, "", data)
	mustStatus(e.t, w, http.StatusCreated)
	var a attachmentT
	decodeBody(e.t, w, &a)
	return a
}

// movementOf is the ID of the latest movement of item as c.
func (e *env) movementOf(c *http.Cookie, item string) string {
	e.t.Helper()
	var list []idJSON
	decodeBody(e.t, e.call(c, "GET", "/api/inventory/items/"+item+"/movements", nil), &list)
	if len(list) == 0 {
		e.t.Fatal("no movements")
	}
	return list[0].ID
}

func movementAttachments(id string) string { return "/api/inventory/movements/" + id + "/attachments" }
func lotAttachments(id string) string      { return "/api/honey/lots/" + id + "/attachments" }

// blob is the path of content sum in the volume.
func (e *env) blob(sum string) string { return filepath.Join(e.dataDir, "files", sum[:2], sum) }

func (e *env) noTemp() {
	e.t.Helper()
	if entries, _ := os.ReadDir(filepath.Join(e.dataDir, "files", "tmp")); len(entries) != 0 {
		e.t.Fatalf("%d temporary files left", len(entries))
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func sha(data []byte) string {
	s := sha256.Sum256(data)
	return hex.EncodeToString(s[:])
}

func pdfOf(text string) []byte { return []byte("%PDF-1.7\n" + text + "\n%%EOF\n") }

func pngOf(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 3, 3))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func jpegOf(t *testing.T) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 8))
	for x := 0; x < 8; x++ {
		img.Set(x, x, color.RGBA{200, 100, 0, 255})
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, img, nil); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// app1 is an APP1 segment with payload p.
func app1(p string) []byte {
	b := []byte{0xff, 0xe1, 0, 0}
	binary.BigEndian.PutUint16(b[2:], uint16(len(p)+2))
	return append(b, p...)
}

// receiptEnv is the honey fixture with a veterinary medicine of Anna
// bought once and her glasses' purchase.
type receiptEnv struct {
	*honeyEnv
	medicine, glasses string
}

func newReceiptEnv(t *testing.T) *receiptEnv {
	t.Helper()
	r := &receiptEnv{honeyEnv: newHoneyEnv(t)}
	product := r.create(r.anna, "/api/treatment-products", map[string]any{"name": "Oxalsäure", "physicalForm": "LIQUID", "withdrawalPeriodDays": 0})
	item := r.create(r.anna, "/api/inventory/items", map[string]any{"name": "Oxalsäure", "category": "TREATMENT", "unit": "ml",
		"treatmentProductId": product})
	mustStatus(t, r.call(r.anna, "POST", "/api/inventory/items/"+item+"/movements", map[string]any{"type": "PURCHASE", "quantity": 100,
		"date": "2026-09-01T10:00:00.000Z", "supplier": "Tierarztpraxis Wabenreich", "lotNumber": "L1"}), http.StatusCreated)
	r.medicine = r.movementOf(r.anna, item)
	r.glasses = r.movementOf(r.anna, r.glass)
	return r
}

// TestAttachmentsAPI: a PDF at a purchase of glasses comes back with the
// same bytes and the headers of a download; a receipt at the purchase of
// a veterinary medicine is protected (409), the other one goes (204) and
// its file with it; a lot takes receipts too.
func TestAttachmentsAPI(t *testing.T) {
	r := newReceiptEnv(t)
	data := pdfOf("Lieferschein 100 Gläser")
	path := movementAttachments(r.glasses)
	w := r.upload(r.anna, path, "Lieferschein März.pdf", "application/pdf", data)
	mustStatus(t, w, http.StatusCreated)
	var raw map[string]any
	decodeBody(t, w, &raw)
	for _, k := range []string{"id", "name", "type", "size", "protected"} {
		if _, ok := raw[k]; !ok {
			t.Errorf("answer without %s: %v", k, raw)
		}
	}
	var a attachmentT
	decodeBody(t, w, &a)
	if a.Name != "Lieferschein März.pdf" || a.Type != "application/pdf" || a.Size != int64(len(data)) || a.Protected {
		t.Fatalf("created: %+v", a)
	}
	var list []attachmentT
	decodeBody(t, r.call(r.anna, "GET", path, nil), &list)
	if len(list) != 1 || list[0] != a {
		t.Fatalf("list: %+v", list)
	}
	w = r.call(r.anna, "GET", path+"/"+a.ID, nil)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	if !bytes.Equal(w.Body.Bytes(), data) || h.Get("Content-Security-Policy") != "default-src 'none'; sandbox" ||
		h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Cache-Control") != "no-store" ||
		h.Get("Cross-Origin-Resource-Policy") != "same-origin" || !strings.HasPrefix(h.Get("Content-Disposition"), "attachment;") ||
		h.Get("Content-Type") != "application/pdf" {
		t.Fatalf("download: %v", h)
	}
	img := r.attach(r.anna, path, "Foto.png", pngOf(t))
	w = r.call(r.anna, "GET", path+"/"+img.ID, nil)
	if d := w.Header().Get("Content-Disposition"); !strings.HasPrefix(d, "inline;") || w.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("image: %v", w.Header())
	}

	prot := r.attach(r.anna, movementAttachments(r.medicine), "Rechnung Tierarzt.pdf", pdfOf("Rechnung"))
	if !prot.Protected {
		t.Fatalf("receipt of the medicine: %+v", prot)
	}
	w = r.call(r.anna, "DELETE", movementAttachments(r.medicine)+"/"+prot.ID, nil)
	mustStatus(t, w, http.StatusConflict)
	if message(t, w) != "attachment_protected" {
		t.Fatalf("message %q", message(t, w))
	}
	mustStatus(t, r.call(r.anna, "DELETE", path+"/"+a.ID, nil), http.StatusNoContent)
	if exists(r.blob(sha(data))) {
		t.Fatal("the file stays after the delete")
	}
	mustStatus(t, r.call(r.anna, "GET", path+"/"+a.ID, nil), http.StatusNotFound)
	mustStatus(t, r.call(r.anna, "DELETE", path+"/"+a.ID, nil), http.StatusNotFound)

	lot := r.attach(r.anna, lotAttachments(r.lot), "Befund.pdf", pdfOf("Wassergehalt 17,2"))
	decodeBody(t, r.call(r.anna, "GET", lotAttachments(r.lot), nil), &list)
	if len(list) != 1 || list[0].ID != lot.ID || lot.Protected {
		t.Fatalf("lot: %+v", list)
	}
	r.noTemp()
}

// TestAttachmentTypes: the content decides, never the name or the type
// the client claims.
func TestAttachmentTypes(t *testing.T) {
	r := newReceiptEnv(t)
	path := movementAttachments(r.glasses)
	webp := append([]byte("RIFF\x1a\x00\x00\x00WEBPVP8L\x0d\x00\x00\x00\x2f\x00\x00\x00\x00"), make([]byte, 16)...)
	heic := append([]byte("\x00\x00\x00\x18ftypheic\x00\x00\x00\x00mif1heic"), make([]byte, 64)...)
	for _, tc := range []struct {
		name, file, claimed string
		data                []byte
		status              int
		typ                 string
	}{
		{"pdf", "a.pdf", "application/pdf", pdfOf("a"), 201, "application/pdf"},
		{"jpeg", "a.jpg", "image/jpeg", jpegOf(t), 201, "image/jpeg"},
		{"png", "a.png", "image/png", pngOf(t), 201, "image/png"},
		{"webp", "a.webp", "image/webp", webp, 201, "image/webp"},
		{"pdf as html", "a.html", "text/html", pdfOf("b"), 201, "application/pdf"},
		{"heic", "a.heic", "image/heic", heic, 415, ""},
		{"html", "a.pdf", "application/pdf", []byte("<!DOCTYPE html><script>alert(1)</script>"), 415, ""},
		{"svg", "a.png", "image/png", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`), 415, ""},
		{"zip", "a.pdf", "application/pdf", append([]byte("PK\x03\x04"), make([]byte, 40)...), 415, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := r.upload(r.anna, path, tc.file, tc.claimed, tc.data)
			mustStatus(t, w, tc.status)
			if tc.status != 201 {
				if message(t, w) != "unsupported_type" {
					t.Errorf("message %q", message(t, w))
				}
				return
			}
			var a attachmentT
			decodeBody(t, w, &a)
			if a.Type != tc.typ {
				t.Errorf("type %s", a.Type)
			}
		})
	}
	r.noTemp()
}

// TestAttachmentJPEG: Exif with GPS and XMP do not reach the volume; the
// stored image decodes and its hash is that of the cleaned file.
func TestAttachmentJPEG(t *testing.T) {
	r := newReceiptEnv(t)
	plain := jpegOf(t)
	dirty := append(append(append([]byte{0xff, 0xd8}, app1("Exif\x00\x00MM\x00*GPSLatitude 50.8312")...),
		app1("http://ns.adobe.com/xap/1.0/\x00<x:xmpmeta/>")...), plain[2:]...)
	a := r.attach(r.anna, movementAttachments(r.glasses), "Foto.jpg", dirty)
	if a.Type != "image/jpeg" || a.Size != int64(len(plain)) {
		t.Fatalf("created: %+v", a)
	}
	if !exists(r.blob(sha(plain))) || exists(r.blob(sha(dirty))) {
		t.Fatal("stored under the hash of the original")
	}
	w := r.call(r.anna, "GET", movementAttachments(r.glasses)+"/"+a.ID, nil)
	mustStatus(t, w, http.StatusOK)
	if bytes.Contains(w.Body.Bytes(), []byte("GPSLatitude")) || bytes.Contains(w.Body.Bytes(), []byte("xmpmeta")) ||
		w.Header().Get("Content-Type") != "image/jpeg" {
		t.Fatal("metadata handed out")
	}
	if _, typ, err := image.Decode(bytes.NewReader(w.Body.Bytes())); err != nil || typ != "jpeg" {
		t.Fatalf("decode: %s %v", typ, err)
	}
	var ex struct {
		Files []struct {
			ID     string `json:"id"`
			SHA256 string `json:"sha256"`
		} `json:"files"`
	}
	decodeBody(t, r.vosCall("GET", "/vos/export?subject="+url.QueryEscape(anna.sub)), &ex)
	if len(ex.Files) != 1 || ex.Files[0].SHA256 != sha(plain) {
		t.Fatalf("export: %+v", ex.Files)
	}
}

// limitsEnv is an env with small limits, Anna signed in and her glasses
// bought.
type limitsEnv struct {
	*env
	anna   *http.Cookie
	path   string
	free   uint64
	freeOK bool
}

func newLimitsEnv(t *testing.T, limits api.UploadLimits) *limitsEnv {
	t.Helper()
	l := &limitsEnv{free: 1 << 40, freeOK: true}
	limits.FreeBytes = func() (uint64, bool, error) { return l.free, l.freeOK, nil }
	l.env = newEnv(t, func(c *api.Config) { c.Uploads = limits })
	l.anna = l.signIn(anna)
	item := l.packaging(l.anna, "Glas", 10)
	l.path = movementAttachments(l.movementOf(l.anna, item))
	return l
}

// TestAttachmentLimits: size, quotas, free space, name and form; no
// temporary file stays in any case.
func TestAttachmentLimits(t *testing.T) {
	l := newLimitsEnv(t, api.UploadLimits{MaxFileBytes: 1000, OwnerQuota: 2500, ModuleQuota: 1 << 40, MinFreeBytes: 512 << 20})
	pad := func(n int) []byte { return append(pdfOf("x"), make([]byte, n-len(pdfOf("x")))...) }
	l.attach(l.anna, l.path, "eins.pdf", pad(1000))
	for _, tc := range []struct {
		name, file string
		data       []byte
		prepare    func()
		status     int
		msg        string
	}{
		{"one byte too many", "x.pdf", pad(1001), nil, 413, "file_too_large"},
		{"far too many", "x.pdf", pad(50_000), nil, 413, "file_too_large"},
		{"quota of the keeper", "x.pdf", pad(1000), func() { l.attach(l.anna, l.path, "zwei.pdf", pad(1000)) }, 413, "quota_exceeded"},
		{"little free space", "x.pdf", pad(20), func() { l.free = 511 << 20 }, 507, "storage_full"},
		{"free space unknown", "x.pdf", pad(20), func() { l.free, l.freeOK = 0, false }, 201, ""},
		{"empty name", "", pad(20), nil, 400, "invalid_name"},
		{"blank name", "  ", pad(20), nil, 400, "invalid_name"},
		{"control character", "a\x07.pdf", pad(20), nil, 400, "invalid_name"},
		{"bidi", "rechnung\u202efdp.exe", pad(20), nil, 400, "invalid_name"},
		{"201 characters", strings.Repeat("ä", 201), pad(20), nil, 400, "invalid_name"},
		{"200 characters", strings.Repeat("ä", 200), pad(20), nil, 201, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l.free, l.freeOK = 1<<40, true
			if tc.prepare != nil {
				tc.prepare()
			}
			w := l.upload(l.anna, l.path, tc.file, "", tc.data)
			mustStatus(t, w, tc.status)
			if tc.msg != "" && message(t, w) != tc.msg {
				t.Errorf("message %q", message(t, w))
			}
			l.noTemp()
		})
	}
	// The quota of the module counts every keeper.
	m := newLimitsEnv(t, api.UploadLimits{MaxFileBytes: 1000, OwnerQuota: 1 << 40, ModuleQuota: 1500})
	m.attach(m.anna, m.path, "eins.pdf", pad(1000))
	cb := m.signIn(bernd)
	other := movementAttachments(m.movementOf(cb, m.packaging(cb, "Glas", 1)))
	w := m.upload(cb, other, "x.pdf", "", pad(600))
	mustStatus(t, w, http.StatusRequestEntityTooLarge)
	if message(t, w) != "quota_exceeded" {
		t.Errorf("module quota: %q", message(t, w))
	}
	// Not a form.
	r := httptest.NewRequest("POST", m.path, bytes.NewReader(pdfOf("x")))
	r.AddCookie(m.anna)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", "application/pdf")
	mustStatus(t, m.do(r), http.StatusUnsupportedMediaType)
	// A form without the part file.
	r = httptest.NewRequest("POST", m.path, strings.NewReader("--b\r\nContent-Disposition: form-data; name=\"x\"\r\n\r\n1\r\n--b--\r\n"))
	r.AddCookie(m.anna)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
	mustStatus(t, m.do(r), http.StatusBadRequest)
	// A form cut short.
	ct, body := multipartBody(t, "x.pdf", "", pad(900))
	r = httptest.NewRequest("POST", m.path, bytes.NewReader(body[:500]))
	r.AddCookie(m.anna)
	r.Header.Set("Origin", moduleURL)
	r.Header.Set("Content-Type", ct)
	mustStatus(t, m.do(r), http.StatusBadRequest)
	m.noTemp()
}

// TestAttachmentDefaultLimit: with the defaults, 10 MB pass and one byte
// more is 413.
func TestAttachmentDefaultLimit(t *testing.T) {
	l := newLimitsEnv(t, api.UploadLimits{})
	big := append(pdfOf("x"), make([]byte, api.DefaultMaxFileBytes-len(pdfOf("x")))...)
	l.attach(l.anna, l.path, "gross.pdf", big)
	w := l.upload(l.anna, l.path, "zu-gross.pdf", "", append(big, 0))
	mustStatus(t, w, http.StatusRequestEntityTooLarge)
	l.noTemp()
}

// TestAttachmentConcurrentUploads: a third upload of one person while
// two run is 429; another person goes on.
func TestAttachmentConcurrentUploads(t *testing.T) {
	l := newLimitsEnv(t, api.UploadLimits{})
	ct, body := multipartBody(t, "x.pdf", "", pdfOf("parallel"))
	type running struct {
		pw   *io.PipeWriter
		done chan *httptest.ResponseRecorder
	}
	start := func() running {
		pr, pw := io.Pipe()
		r := httptest.NewRequest("POST", l.path, pr)
		r.AddCookie(l.anna)
		r.Header.Set("Origin", moduleURL)
		r.Header.Set("Content-Type", ct)
		done := make(chan *httptest.ResponseRecorder, 1)
		go func() { done <- l.do(r) }()
		// The write returns once the handler reads, after it took its slot.
		if _, err := pw.Write(body[:20]); err != nil {
			t.Fatal(err)
		}
		return running{pw, done}
	}
	first, second := start(), start()
	w := l.upload(l.anna, l.path, "dritte.pdf", "", pdfOf("drei"))
	mustStatus(t, w, http.StatusTooManyRequests)
	if message(t, w) != "too_many_uploads" || w.Header().Get("Retry-After") == "" {
		t.Fatalf("third: %q %v", message(t, w), w.Header())
	}
	cb := l.signIn(bernd)
	mustStatus(t, l.upload(cb, movementAttachments(l.movementOf(cb, l.packaging(cb, "Glas", 1))), "b.pdf", "", pdfOf("b")), http.StatusCreated)
	for _, u := range []running{first, second} {
		if _, err := u.pw.Write(body[20:]); err != nil {
			t.Fatal(err)
		}
		_ = u.pw.Close()
		mustStatus(t, <-u.done, http.StatusCreated)
	}
	mustStatus(t, l.upload(l.anna, l.path, "dritte.pdf", "", pdfOf("drei")), http.StatusCreated)
	l.noTemp()
}

// TestAttachmentRoles: every route for the keeper; another keeper (who
// helps at her apiary) and an unknown ID get the same 404; a session with
// only the read right or only the right to help 403; an upload from
// another site 403.
func TestAttachmentRoles(t *testing.T) {
	r := newReceiptEnv(t)
	cl, ct := r.signIn(lena), r.signIn(tom)
	for _, target := range []struct{ name, path, unknown string }{
		{"movement", movementAttachments(r.glasses), movementAttachments("00000000-0000-4000-8000-999999999999")},
		{"lot", lotAttachments(r.lot), lotAttachments("00000000-0000-4000-8000-999999999999")},
	} {
		t.Run(target.name, func(t *testing.T) {
			a := r.attach(r.anna, target.path, "a.pdf", pdfOf(target.name))
			type route struct{ method, path string }
			routes := func(base, id string) []route {
				return []route{{"GET", base}, {"POST", base}, {"GET", base + "/" + id}, {"DELETE", base + "/" + id}}
			}
			send := func(c *http.Cookie, rt route) *httptest.ResponseRecorder {
				if rt.method == "POST" {
					return r.upload(c, rt.path, "b.pdf", "", pdfOf("b"))
				}
				return r.call(c, rt.method, rt.path, nil)
			}
			for _, u := range []struct {
				name string
				c    *http.Cookie
			}{{"editor at her apiary", r.bernd}, {"stranger", r.dieter}} {
				for _, rt := range routes(target.path, a.ID) {
					w := send(u.c, rt)
					mustStatus(t, w, http.StatusNotFound)
					unknown := send(r.anna, route{rt.method, strings.Replace(rt.path, target.path, target.unknown, 1)})
					if w.Body.String() != unknown.Body.String() || unknown.Code != http.StatusNotFound {
						t.Errorf("%s %s %s: %s, unknown %d %s", u.name, rt.method, rt.path, w.Body.String(), unknown.Code, unknown.Body.String())
					}
				}
			}
			for _, u := range []struct {
				name string
				c    *http.Cookie
			}{{"read only", cl}, {"guest", ct}} {
				for _, rt := range routes(target.path, a.ID) {
					mustStatus(t, send(u.c, rt), http.StatusForbidden)
				}
			}
			ctype, body := multipartBody(t, "c.pdf", "", pdfOf("c"))
			req := httptest.NewRequest("POST", target.path, bytes.NewReader(body))
			req.AddCookie(r.anna)
			req.Header.Set("Origin", "https://evil.example")
			req.Header.Set("Content-Type", ctype)
			mustStatus(t, r.do(req), http.StatusForbidden)
			mustStatus(t, r.foreignOrigin(r.anna, "DELETE", target.path+"/"+a.ID, ""), http.StatusForbidden)
			// The keeper, route by route.
			for _, s := range []struct {
				rt     route
				status int
			}{
				{route{"GET", target.path}, 200}, {route{"POST", target.path}, 201}, {route{"GET", target.path + "/" + a.ID}, 200},
				{route{"DELETE", target.path + "/" + a.ID}, 204},
			} {
				mustStatus(t, send(r.anna, s.rt), s.status)
			}
		})
	}
	r.noTemp()
}

// TestAttachmentsGoWithTheirTarget: deleting a filling (its PRODUCTION
// movement) or a lot takes their receipts; the file stays while a
// receipt of another keeper has the same content.
func TestAttachmentsGoWithTheirTarget(t *testing.T) {
	r := newReceiptEnv(t)
	mustStatus(t, r.fill(2, nil), http.StatusCreated)
	l := r.lotOf(r.anna, r.lot)
	production := r.movementOf(r.anna, l.Fillings[0].ProductItemID)
	shared, alone := pdfOf("Etikettenvorlage"), pdfOf("Befund")
	r.attach(r.anna, movementAttachments(production), "Etiketten.pdf", shared)
	r.attach(r.dieter, movementAttachments(r.movementOf(r.dieter, r.packaging(r.dieter, "Glas", 1))), "Etiketten.pdf", shared)
	r.attach(r.anna, lotAttachments(r.lot), "Befund.pdf", alone)

	mustStatus(t, r.call(r.anna, "DELETE", "/api/honey/fillings/"+l.Fillings[0].ID, nil), http.StatusOK)
	if n := r.count("attachments", "target_id = '"+production+"'"); n != 0 {
		t.Fatalf("%d receipts of the filling left", n)
	}
	if !exists(r.blob(sha(shared))) {
		t.Fatal("the content of the other keeper went")
	}
	mustStatus(t, r.call(r.anna, "DELETE", "/api/honey/lots/"+r.lot, nil), http.StatusNoContent)
	if n := r.count("attachments", "target_kind = 'lot'"); n != 0 || exists(r.blob(sha(alone))) {
		t.Fatalf("receipt of the lot: %d rows, file %v", n, exists(r.blob(sha(alone))))
	}
	if r.foreignKeyCheck() != 0 {
		t.Fatal("foreign_key_check")
	}
}

// TestAttachmentsErase: /vos/erase takes the receipt of the lot and its
// file; the receipt of the medicine stays with its file, held in the
// export and in files; the purge after the hold takes hold, receipt and
// file.
func TestAttachmentsErase(t *testing.T) {
	r := newReceiptEnv(t)
	med, lot := pdfOf("Rechnung Oxalsäure"), pdfOf("Befund Honigcharge")
	prot := r.attach(r.anna, movementAttachments(r.medicine), "Rechnung.pdf", med)
	r.attach(r.anna, lotAttachments(r.lot), "Befund.pdf", lot)
	w := r.vosCall("POST", "/vos/erase?subject="+url.QueryEscape(anna.sub))
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), "medicine_record_holds") {
		t.Fatalf("erase: %s", w.Body.String())
	}
	if exists(r.blob(sha(lot))) || !exists(r.blob(sha(med))) {
		t.Fatalf("files after the erase: lot %v, medicine %v", exists(r.blob(sha(lot))), exists(r.blob(sha(med))))
	}
	var ex struct {
		Data struct {
			Attachments []struct {
				ID       string `json:"id"`
				TargetID string `json:"targetId"`
				Held     bool   `json:"held"`
			} `json:"attachments"`
		} `json:"data"`
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	decodeBody(t, r.vosCall("GET", "/vos/export?subject="+url.QueryEscape(anna.sub)), &ex)
	if len(ex.Data.Attachments) != 1 || !ex.Data.Attachments[0].Held || ex.Data.Attachments[0].ID != prot.ID ||
		ex.Data.Attachments[0].TargetID != r.medicine || len(ex.Files) != 1 || ex.Files[0].ID != prot.ID {
		t.Fatalf("export after the erase: %+v", ex)
	}
	w = r.vosCall("GET", "/vos/export/files/"+prot.ID+"?subject="+url.QueryEscape(anna.sub))
	mustStatus(t, w, http.StatusOK)
	if !bytes.Equal(w.Body.Bytes(), med) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("export file: %v", w.Header())
	}
	for _, target := range []string{
		"/vos/export/files/" + prot.ID + "?subject=" + url.QueryEscape(bernd.sub),
		"/vos/export/files/nope?subject=" + url.QueryEscape(anna.sub),
	} {
		w = r.vosCall("GET", target)
		if w.Code != http.StatusNotFound || w.Body.String() != `{"error":"not_found"}`+"\n" {
			t.Errorf("%s: %d %s", target, w.Code, w.Body.String())
		}
	}
	if r.foreignKeyCheck() != 0 {
		t.Fatal("foreign_key_check after the erase")
	}
	r.now = time.Date(2033, 1, 1, 0, 0, 0, 0, time.UTC)
	if n, err := r.st.PurgeHolds(t.Context()); err != nil || n == 0 {
		t.Fatalf("purge: %d %v", n, err)
	}
	if _, err := r.files.Collect(t.Context(), r.st); err != nil {
		t.Fatal(err)
	}
	if n := r.count("attachments", "1 = 1"); n != 0 || exists(r.blob(sha(med))) {
		t.Fatalf("after the hold: %d receipts, file %v", n, exists(r.blob(sha(med))))
	}
	if r.foreignKeyCheck() != 0 {
		t.Fatal("foreign_key_check after the purge")
	}
}

// TestAttachmentsWithoutFiles: without storage the routes answer 503.
func TestAttachmentsWithoutFiles(t *testing.T) {
	e := newEnv(t, func(c *api.Config) { c.Files = nil })
	c := e.signIn(anna)
	path := movementAttachments(e.movementOf(c, e.packaging(c, "Glas", 1)))
	mustStatus(t, e.upload(c, path, "a.pdf", "", pdfOf("a")), http.StatusServiceUnavailable)
	mustStatus(t, e.call(c, "GET", path+"/x", nil), http.StatusServiceUnavailable)
}

// TestAttachmentLogs: names, hashes, paths and suppliers of receipts stay
// out of the log, also on refusals and failures.
func TestAttachmentLogs(t *testing.T) {
	r := newReceiptEnv(t)
	secretName := "Rechnung-Geheimlieferant-4711.pdf"
	data := pdfOf("Geheiminhalt")
	a := r.attach(r.anna, movementAttachments(r.glasses), secretName, data)
	prot := r.attach(r.anna, movementAttachments(r.medicine), secretName, pdfOf("Tierarzt"))
	r.call(r.anna, "GET", movementAttachments(r.glasses), nil)
	r.call(r.anna, "GET", movementAttachments(r.glasses)+"/"+a.ID, nil)
	r.call(r.anna, "DELETE", movementAttachments(r.medicine)+"/"+prot.ID, nil)
	r.upload(r.anna, movementAttachments(r.glasses), secretName, "text/html", []byte("<html>"+secretName))
	r.upload(r.anna, movementAttachments(r.glasses), secretName+"\u202e", "", data)
	r.upload(r.bernd, movementAttachments(r.glasses), secretName, "", data)
	// A content that is gone from the volume.
	if err := os.Remove(r.blob(sha(data))); err != nil {
		t.Fatal(err)
	}
	mustStatus(t, r.call(r.anna, "GET", movementAttachments(r.glasses)+"/"+a.ID, nil), http.StatusNotFound)
	r.vosCall("GET", "/vos/export?subject="+url.QueryEscape(anna.sub))
	r.vosCall("GET", "/vos/export/files/"+prot.ID+"?subject="+url.QueryEscape(anna.sub))
	r.vosCall("POST", "/vos/erase?subject="+url.QueryEscape(anna.sub))
	logs := r.logs.String()
	if !strings.Contains(logs, "content missing") {
		t.Fatalf("the missing content is not logged: %s", logs)
	}
	for _, s := range []string{secretName, "Geheimlieferant", sha(data), sha(pdfOf("Tierarzt")), r.dataDir, "Wabenreich", anna.sub} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q:\n%s", s, logs)
		}
	}
}

// slowReader hands out its data in pieces with a pause before each.
type slowReader struct {
	data  []byte
	piece int
	pause time.Duration
}

func (s *slowReader) Read(p []byte) (int, error) {
	if len(s.data) == 0 {
		return 0, io.EOF
	}
	time.Sleep(s.pause)
	n := min(len(p), s.piece, len(s.data))
	copy(p, s.data[:n])
	s.data = s.data[n:]
	return n, nil
}

// TestAttachmentSlowUpload: an upload taking longer than the read and
// write timeouts of the server still gets its answer.
func TestAttachmentSlowUpload(t *testing.T) {
	r := newReceiptEnv(t)
	srv := httptest.NewUnstartedServer(r.env.h)
	srv.Config.ReadTimeout = 200 * time.Millisecond
	srv.Config.WriteTimeout = 200 * time.Millisecond
	srv.Start()
	defer srv.Close()
	ct, body := multipartBody(t, "langsam.pdf", "", pdfOf(strings.Repeat("Lieferschein ", 20)))
	req, err := http.NewRequest("POST", srv.URL+movementAttachments(r.glasses), &slowReader{data: body, piece: len(body)/6 + 1, pause: 100 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	req.ContentLength = int64(len(body))
	req.AddCookie(r.anna)
	req.Header.Set("Origin", moduleURL)
	req.Header.Set("Content-Type", ct)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatalf("no answer: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("status %d: %s", resp.StatusCode, b)
	}
}

// TestMovementAttachmentCount: the movements of an item tell how many
// receipts each one has.
func TestMovementAttachmentCount(t *testing.T) {
	r := newReceiptEnv(t)
	r.attach(r.anna, movementAttachments(r.glasses), "a.pdf", pdfOf("a"))
	r.attach(r.anna, movementAttachments(r.glasses), "b.pdf", pdfOf("b"))
	var list []struct {
		ID          string `json:"id"`
		Attachments *int   `json:"attachments"`
	}
	decodeBody(t, r.call(r.anna, "GET", "/api/inventory/items/"+r.glass+"/movements", nil), &list)
	if len(list) == 0 {
		t.Fatal("no movements")
	}
	for _, m := range list {
		want := 0
		if m.ID == r.glasses {
			want = 2
		}
		if m.Attachments == nil || *m.Attachments != want {
			t.Errorf("movement %s: attachments %v, want %d", m.ID, m.Attachments, want)
		}
	}
}
