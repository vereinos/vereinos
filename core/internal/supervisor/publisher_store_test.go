package supervisor

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// storeEnv is a state directory with a package catalog (imkerei), the
// allowed_signers of vereinos and of the administration (acme), and the
// handler of the publishers entered in the browser.
type storeEnv struct {
	vk   catalogKey
	pk   publisherKeys
	pkg  string
	dir  string
	h    *publishersHandler
	logs *lockedBuffer
}

func newStoreEnv(t *testing.T) *storeEnv {
	t.Helper()
	e := &storeEnv{vk: newCatalogKey(t), pk: newPublisherKeys(t, "acme"), pkg: catalogDir(t, imkerei(t)), dir: privateDir(t), logs: &lockedBuffer{}}
	log := slog.New(slog.NewTextHandler(e.logs, nil))
	e.h = newPublishersHandler(e.source(), func() time.Time { return time.Date(2026, 10, 23, 10, 0, 0, 0, time.UTC) }, log)
	return e
}

func (e *storeEnv) source() catalogSource {
	return newCatalogSource(e.pkg, e.dir, e.vk.signers, e.pk.signers)
}

func (e *storeEnv) add(body string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.add(rec, httptest.NewRequest(http.MethodPost, PublishersPath, strings.NewReader(body)))
	return rec
}

func (e *storeEnv) remove(p string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	e.h.remove(rec, p)
	return rec
}

func (e *storeEnv) upload(t *testing.T, p string, raw, sig []byte) *httptest.ResponseRecorder {
	t.Helper()
	body, ctype := catalogUpload(t, raw, sig)
	req := httptest.NewRequest(http.MethodPost, CatalogsPath+"/"+p, body)
	req.Header.Set("Content-Type", ctype)
	rec := httptest.NewRecorder()
	e.h.importCatalog(rec, req, p)
	return rec
}

func (e *storeEnv) list(t *testing.T) []Publisher {
	t.Helper()
	rec := httptest.NewRecorder()
	e.h.list(rec, httptest.NewRequest(http.MethodGet, PublishersPath, nil))
	var out struct {
		Publishers []Publisher `json:"publishers"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &out) != nil {
		t.Fatalf("GET /v1/publishers: %d %s", rec.Code, rec.Body)
	}
	return out.Publishers
}

func catalogUpload(t *testing.T, raw, sig []byte) (io.Reader, string) {
	t.Helper()
	var b bytes.Buffer
	mw := multipart.NewWriter(&b)
	for _, part := range []struct {
		name string
		data []byte
	}{{CatalogPart, raw}, {SignaturePart, sig}} {
		if part.data == nil {
			continue
		}
		w, err := mw.CreateFormFile(part.name, part.name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(part.data)
	}
	if err := mw.Close(); err != nil {
		t.Fatal(err)
	}
	return &b, mw.FormDataContentType()
}

func publisherBody(p, key string) string {
	data, _ := json.Marshal(storedPublisher{Publisher: p, Key: key})
	return string(data)
}

// snapshot lists every file under dir with mode and content.
func snapshot(t *testing.T, dir string) string {
	t.Helper()
	var lines []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		fi, _ := d.Info()
		data := []byte{}
		if d.Type().IsRegular() {
			data, _ = os.ReadFile(path)
		}
		lines = append(lines, fmt.Sprintf("%s %v %x", path, fi.Mode(), data))
		return nil
	})
	sort.Strings(lines)
	return strings.Join(lines, "\n")
}

func ecdsaKeyLine(t *testing.T) string {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	pub, err := ssh.NewPublicKey(&k.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(pub)))
}

// Acceptance 1: POST /v1/publishers.
func TestAddPublisher(t *testing.T) {
	_, line := newSigningKey(t)
	key := keyOf(line)
	_, other := newSigningKey(t)
	cases := []struct {
		name   string
		body   string
		before func(t *testing.T, e *storeEnv)
		status int
		code   string
	}{
		{name: "vereinos", body: publisherBody("vereinos", key), status: 400, code: "invalid_publisher"},
		{name: "vereinos-x", body: publisherBody("vereinos-x", key), status: 400, code: "invalid_publisher"},
		{name: "upper case", body: publisherBody("Neu", key), status: 400, code: "invalid_publisher"},
		{name: "too short", body: publisherBody("ab", key), status: 400, code: "invalid_publisher"},
		{name: "path", body: publisherBody("../neu", key), status: 400, code: "invalid_publisher"},
		{name: "ecdsa key", body: publisherBody("neu", ecdsaKeyLine(t)), status: 400, code: "invalid_key"},
		{name: "two keys", body: publisherBody("neu", key+"\n"+keyOf(other)), status: 400, code: "invalid_key"},
		{name: "key with comment", body: publisherBody("neu", key+" laptop"), status: 400, code: "invalid_key"},
		{name: "key with options", body: publisherBody("neu", `namespaces="vereinos-catalog" `+key), status: 400, code: "invalid_key"},
		{name: "no base64", body: publisherBody("neu", "ssh-ed25519 !!!"), status: 400, code: "invalid_key"},
		{name: "unknown field", body: `{"publisher":"neu","key":"` + key + `","url":"https://x"}`, status: 400, code: "invalid_request"},
		{name: "no key", body: `{"publisher":"neu"}`, status: 400, code: "invalid_request"},
		{name: "two values", body: publisherBody("neu", key) + "{}", status: 400, code: "invalid_request"},
		{name: "too large", body: publisherBody("neu", key+strings.Repeat(" ", maxPublisherBody)), status: 413, code: "too_large"},
		{name: "in /etc", body: publisherBody("acme", key), status: 409, code: "publisher_exists"},
		{name: "already entered", body: publisherBody("neu", key), status: 409, code: "publisher_exists",
			before: func(t *testing.T, e *storeEnv) {
				if rec := e.add(publisherBody("neu", keyOf(other))); rec.Code != http.StatusCreated {
					t.Fatalf("first: %d %s", rec.Code, rec.Body)
				}
			}},
		{name: "21st publisher", body: publisherBody("neu", key), status: 409, code: "too_many_publishers",
			before: func(t *testing.T, e *storeEnv) {
				for i := range maxStoredPublishers {
					_, l := newSigningKey(t)
					if rec := e.add(publisherBody(fmt.Sprintf("p%02d", i), keyOf(l))); rec.Code != http.StatusCreated {
						t.Fatalf("publisher %d: %d %s", i, rec.Code, rec.Body)
					}
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newStoreEnv(t)
			if tc.before != nil {
				tc.before(t, e)
			}
			before := snapshot(t, e.dir)
			rec := e.add(tc.body)
			if rec.Code != tc.status || errorOf(t, rec) != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if after := snapshot(t, e.dir); after != before {
				t.Fatalf("state changed:\n%s\n---\n%s", before, after)
			}
		})
	}

	t.Run("valid", func(t *testing.T) {
		e := newStoreEnv(t)
		rec := e.add(publisherBody("neu", key))
		var got Publisher
		if rec.Code != http.StatusCreated || json.Unmarshal(rec.Body.Bytes(), &got) != nil {
			t.Fatalf("%d %s", rec.Code, rec.Body)
		}
		pub, _, _, _, _ := ssh.ParseAuthorizedKey([]byte(key))
		if got.Publisher != "neu" || got.Source != SourceBrowser || got.Fingerprint != ssh.FingerprintSHA256(pub) {
			t.Fatalf("answer %+v", got)
		}
		dfi, err := os.Lstat(publishersDir(e.dir))
		if err != nil || dfi.Mode().Perm() != 0o700 {
			t.Fatalf("directory: %v %v", dfi, err)
		}
		fi, err := os.Lstat(storedPublisherPath(publishersDir(e.dir), "neu"))
		if err != nil || fi.Mode().Perm() != 0o600 {
			t.Fatalf("file: %v %v", fi, err)
		}
		list := e.list(t)
		if len(list) != 2 || list[0].Publisher != "acme" || list[0].Source != SourceServer || list[1] != got {
			t.Fatalf("list %+v", list)
		}
	})
}

// Acceptance 2: a key entered in the browser signs only for its publisher.
func TestStoredKeyOnlyForItsPublisher(t *testing.T) {
	e := newStoreEnv(t)
	priv, line := newSigningKey(t)
	if rec := e.add(publisherBody("neu", keyOf(line))); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	files := e.source().signers
	ours := catalogJSON(t, issued1)
	for _, ns := range []string{catalogNamespace, "vereinos-release", publisherNamespace("neu")} {
		if _, err := verifySignedCatalog(files, ours, signSSHSig(t, priv, ns, "sha512", ours), log); err == nil {
			t.Fatalf("a catalog of vereinos verified with the key of neu for %s", ns)
		}
	}
	acme := publisherCatalogJSON(t, "acme", issued1)
	if _, err := verifySignedCatalog(files, acme, signSSHSig(t, priv, publisherNamespace("acme"), "sha512", acme), log); err == nil {
		t.Fatal("a catalog of acme verified with the key of neu")
	}

	// imkerei of neu does not replace that of vereinos.
	newer := signedModule(t, withVersion(imkerei(t), "2026.11.0"), otherDigest)
	content := publisherCatalogJSON(t, "neu", issued1, newer)
	if rec := e.upload(t, "neu", content, signSSHSig(t, priv, publisherNamespace("neu"), "sha512", content)); rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	got, ok := findCatalog(readCatalog(e.source(), log), "imkerei")
	if !ok || got.publisherName() != catalogPublisher || got.m.Version != "2026.10.0" {
		t.Fatalf("imkerei: %+v", got)
	}
}

// Acceptance 3: POST /v1/catalogs/{p}.
func TestUploadCatalog(t *testing.T) {
	e := newStoreEnv(t)
	priv, line := newSigningKey(t)
	if rec := e.add(publisherBody("neu", keyOf(line))); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	sign := func(content []byte) []byte { return signSSHSig(t, priv, publisherNamespace("neu"), "sha512", content) }
	foo := signedModule(t, withID(t, "foo"), otherDigest)
	first := publisherCatalogJSON(t, "neu", issued2, foo)
	if rec := e.upload(t, "neu", first, sign(first)); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"issued":"`+issued2+`"`) {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	if list := e.list(t); len(list) != 2 || list[1].Issued != issued2 {
		t.Fatalf("list %+v", list)
	}
	other, _ := newSigningKey(t)
	vereinos := catalogJSON(t, issued3)
	acme := publisherCatalogJSON(t, "acme", issued3)
	tooLarge := publisherCatalogJSON(t, "neu", issued3, signedCatalogModule{ID: "foo", Version: "2026.10.0", Digest: otherDigest,
		Manifest: json.RawMessage(`"` + strings.Repeat("x", maxSignedCatalog) + `"`)})
	older := publisherCatalogJSON(t, "neu", issued1, foo)
	ahead := publisherCatalogJSON(t, "neu", "2026-10-25T10:00:01Z", foo)
	cases := []struct {
		name      string
		p         string
		raw, sig  []byte
		status    int
		code      string
		signature bool
	}{
		{name: "same issued", p: "neu", raw: first, sig: sign(first), status: 409, code: "not_newer"},
		{name: "older", p: "neu", raw: older, sig: sign(older), status: 409, code: "not_newer"},
		{name: "wrong key", p: "neu", raw: publisherCatalogJSON(t, "neu", issued3, foo), sig: signSSHSig(t, other, publisherNamespace("neu"), "sha512", publisherCatalogJSON(t, "neu", issued3, foo)), status: 400, code: "invalid_signature"},
		{name: "no signature part", p: "neu", raw: first, status: 400, code: "invalid_request"},
		{name: "issued too far ahead", p: "neu", raw: ahead, sig: sign(ahead), status: 400, code: "invalid_catalog"},
		{name: "catalog of vereinos", p: "neu", raw: vereinos, sig: e.vk.sign(t, vereinos), status: 400, code: "invalid_catalog"},
		{name: "catalog of acme under neu", p: "neu", raw: acme, sig: e.pk.sign(t, "acme", acme), status: 400, code: "invalid_catalog"},
		{name: "vereinos as path", p: "vereinos", raw: vereinos, sig: e.vk.sign(t, vereinos), status: 400, code: "invalid_publisher"},
		{name: "too large", p: "neu", raw: tooLarge, sig: sign(tooLarge), status: 413, code: "too_large"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := snapshot(t, e.dir)
			rec := e.upload(t, tc.p, tc.raw, tc.sig)
			if rec.Code != tc.status || errorOf(t, rec) != tc.code {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body, tc.status, tc.code)
			}
			if after := snapshot(t, e.dir); after != before {
				t.Fatalf("state changed:\n%s\n---\n%s", before, after)
			}
		})
	}
	if l := e.logs.String(); strings.Contains(l, "Beekeeping") || strings.Contains(l, strings.TrimPrefix(otherDigest, "sha256:")[:16]) {
		t.Fatalf("log shows content:\n%s", l)
	}
}

// Acceptance 4: DELETE /v1/publishers/{p}.
func TestRemovePublisher(t *testing.T) {
	e := newStoreEnv(t)
	priv, line := newSigningKey(t)
	if rec := e.add(publisherBody("neu", keyOf(line))); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	foo := withID(t, "foo")
	content := publisherCatalogJSON(t, "neu", issued2, signedModule(t, withVersion(foo, "2026.11.0"), otherDigest))
	if rec := e.upload(t, "neu", content, signSSHSig(t, priv, publisherNamespace("neu"), "sha512", content)); rec.Code != http.StatusOK {
		t.Fatalf("upload: %d %s", rec.Code, rec.Body)
	}
	// foo 2026.10.0 is installed from neu; the catalog offers an update.
	m := &publisherMerge{dir: e.dir}
	m.install(t, "foo", "neu")
	d := newFake()
	log := slog.New(slog.NewTextHandler(e.logs, nil))
	jobs := &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log}, catalog: e.source(), dir: e.dir, ingressDir: t.TempDir(),
		env: Env{Docker: d, Stdout: io.Discard, Stderr: io.Discard, Getenv: func(string) string { return "" }, Now: time.Now}, log: log}
	if got := catalogModule(t, getCatalog(t, jobs), "foo"); got.Publisher != "neu" || !got.UpdateAvailable {
		t.Fatalf("before: %+v", got)
	}

	for _, tc := range []struct {
		p      string
		status int
		code   string
	}{{"acme", 409, "server_managed"}, {"vereinos", 400, "invalid_publisher"}, {"beta", 404, "not_found"}} {
		before := snapshot(t, e.dir)
		if rec := e.remove(tc.p); rec.Code != tc.status || errorOf(t, rec) != tc.code {
			t.Fatalf("%s: %d %s", tc.p, rec.Code, rec.Body)
		}
		if snapshot(t, e.dir) != before {
			t.Fatalf("%s: state changed", tc.p)
		}
	}

	if rec := e.remove("neu"); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	for _, path := range []string{storedPublisherPath(publishersDir(e.dir), "neu"), catalogDirOf(e.dir, "neu")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("%s still there: %v", path, err)
		}
	}
	for _, m := range getCatalog(t, jobs) {
		if m.Publisher == "neu" || m.ID == "foo" {
			t.Fatalf("GET /v1/catalog still offers %+v", m)
		}
	}
	if list := e.list(t); len(list) != 1 || list[0].Publisher != "acme" {
		t.Fatalf("list %+v", list)
	}
	// The module stays installed and goes with remove, which needs only its ID.
	if st, err := readState(moduleDir(e.dir, "foo")); err != nil || st == nil || st.Publisher != "neu" {
		t.Fatalf("state %+v %v", st, err)
	}
	if j := socketJob(t, jobs, `{"action":"remove","module":"foo","purge":false}`); j.State != JobSucceeded {
		t.Fatalf("remove foo: %+v\n%s", j, e.logs.String())
	}
	if st, err := readState(moduleDir(e.dir, "foo")); err != nil || st != nil {
		t.Fatalf("state after remove %+v %v", st, err)
	}
}

// The socket routes the endpoints and takes changes only from a known peer.
func TestServePublisherRoutes(t *testing.T) {
	e := newStoreEnv(t)
	api := &serveAPI{publishers: e.h, peers: peerPolicy{allowUnverified: true}, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	_, line := newSigningKey(t)
	for _, tc := range []struct {
		method, path, body string
		status             int
	}{
		{http.MethodGet, PublishersPath, "", 200},
		{http.MethodPost, PublishersPath, publisherBody("neu", keyOf(line)), 201},
		{http.MethodPut, PublishersPath, "", 405},
		{http.MethodGet, PublishersPath + "/neu", "", 405},
		{http.MethodGet, CatalogsPath + "/neu", "", 405},
		{http.MethodPost, CatalogsPath + "/neu", "", 400},
		{http.MethodDelete, PublishersPath + "/neu", "", 204},
	} {
		req := httptest.NewRequest(tc.method, "http://"+Host+tc.path, strings.NewReader(tc.body))
		rec := httptest.NewRecorder()
		api.ServeHTTP(rec, req)
		if rec.Code != tc.status {
			t.Fatalf("%s %s: %d %s", tc.method, tc.path, rec.Code, rec.Body)
		}
	}
	refusing := &serveAPI{publishers: e.h, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	rec := httptest.NewRecorder()
	refusing.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "http://"+Host+PublishersPath, strings.NewReader(publisherBody("neu", keyOf(line)))))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("unverified peer: %d", rec.Code)
	}
}
