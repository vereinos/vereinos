package supervisor

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
)

// freshKey is the "ssh-ed25519 <base64>" of a new throwaway key.
func freshKey(t *testing.T) string {
	t.Helper()
	_, line := newSigningKey(t)
	return keyOf(line)
}

// futureManifest is a manifest of module id that needs contract 99 and
// has a field no core knows yet.
func futureManifest(t *testing.T, id string) []byte {
	t.Helper()
	return []byte(strings.Replace(string(withVersion(withID(t, id), "2027.4.0")), `"egress": false`,
		`"egress": false, "contract": 99, "connections": [{"kind": "http", "host": "example.org"}]`, 1))
}

// catalogDoc is a signed catalog of format with the entries mods; extra
// adds fields at the top level, entryExtra to every entry.
func catalogDoc(t *testing.T, format int, p, issued string, extra, entryExtra map[string]any, mods ...signedCatalogModule) []byte {
	t.Helper()
	entries := []map[string]any{}
	for _, m := range mods {
		e := map[string]any{"id": m.ID, "version": m.Version, "digest": m.Digest, "manifest": m.Manifest}
		for k, v := range entryExtra {
			e[k] = v
		}
		entries = append(entries, e)
	}
	doc := map[string]any{"format": format, "publisher": p, "issued": issued, "modules": entries}
	for k, v := range extra {
		doc[k] = v
	}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// tooNewOf answers GET /v1/catalog with h and returns its too_new.
func tooNewOf(t *testing.T, h *jobsHandler) []TooNewModule {
	t.Helper()
	rec := httptest.NewRecorder()
	h.catalogList(rec, httptest.NewRequest(http.MethodGet, CatalogPath, nil))
	var res struct {
		Modules []CatalogModule `json:"modules"`
		TooNew  []TooNewModule  `json:"too_new"`
	}
	dec := json.NewDecoder(rec.Body)
	dec.DisallowUnknownFields()
	if rec.Code != http.StatusOK || dec.Decode(&res) != nil || res.TooNew == nil {
		t.Fatalf("GET %s: %d", CatalogPath, rec.Code)
	}
	return res.TooNew
}

// Acceptance 2: an entry of a newer contract falls out alone, in the
// signed catalogs of format 1 and 2, of vereinos and of other publishers.
func TestSignedCatalogSkipsTooNew(t *testing.T) {
	for _, format := range []int{1, 2} {
		for _, p := range []string{catalogPublisher, "acme"} {
			t.Run(p+" format "+string(rune('0'+format)), func(t *testing.T) {
				e := &publisherMerge{vk: newCatalogKey(t), pk: newPublisherKeys(t, "acme"), pkg: catalogDir(t), dir: privateDir(t)}
				foo := signedModule(t, withID(t, "foo"), otherDigest)
				future := signedCatalogModule{ID: "zukunft", Version: "2027.4.0", Digest: testDigest, Manifest: futureManifest(t, "zukunft")}
				doc := catalogDoc(t, format, p, issued1, nil, nil, foo, future)
				r := e.pk.importAs(t, e.vk, e.dir, p, doc)
				if r.code != 0 {
					t.Fatalf("import: %d %s", r.code, r.stderr)
				}
				if !strings.Contains(r.stdout, "  foo 2026.10.0\n") || !strings.Contains(r.stdout, "Skipped, need a newer VereinOS:\n  zukunft 2027.4.0\n") {
					t.Fatalf("import output:\n%s", r.stdout)
				}
				show := runMain(t, newFake(), "catalog", "show", p, "--signers", e.vk.signers, "--publisher-signers", e.pk.signers, "--dir", e.dir)
				if show.code != 0 || !strings.Contains(show.stdout, "Skipped, need a newer VereinOS:\n  zukunft 2027.4.0\n") {
					t.Fatalf("show: %d %s %s", show.code, show.stdout, show.stderr)
				}
				var logs bytes.Buffer
				log := slog.New(slog.NewTextHandler(&logs, nil))
				entries, tooNew := readCatalogAll(e.source(), log)
				if _, ok := findCatalog(entries, "foo"); !ok {
					t.Fatalf("foo is not installable: %+v", entries)
				}
				if _, ok := findCatalog(entries, "zukunft"); ok {
					t.Fatal("zukunft is installable")
				}
				want := []TooNewModule{{ID: "zukunft", Version: "2027.4.0", Publisher: p}}
				if !slices.Equal(tooNew, want) {
					t.Fatalf("too new %+v", tooNew)
				}
				if got := tooNewOf(t, &jobsHandler{catalog: e.source(), dir: e.dir, log: log}); !slices.Equal(got, want) {
					t.Fatalf("GET /v1/catalog too_new %+v", got)
				}
				if l := logs.String(); !strings.Contains(l, "module=zukunft") || !strings.Contains(l, "problem=contract") || strings.Contains(l, "example.org") {
					t.Fatalf("log:\n%s", l)
				}
			})
		}
	}
}

// too_new follows the rule of mergePublishers: an ID vereinos offers only
// to a newer core stays reserved, and no other publisher shows a too new
// entry under an ID of vereinos or installed from another publisher.
func TestTooNewPublisherRule(t *testing.T) {
	e := &publisherMerge{vk: newCatalogKey(t), pk: newPublisherKeys(t, "acme", "beta"), pkg: catalogDir(t), dir: privateDir(t)}
	foo := signedModule(t, withID(t, "foo"), otherDigest)
	future := func(id string) signedCatalogModule {
		return signedCatalogModule{ID: id, Version: "2027.4.0", Digest: testDigest, Manifest: futureManifest(t, id)}
	}
	for _, c := range []struct {
		p    string
		mods []signedCatalogModule
	}{
		{catalogPublisher, []signedCatalogModule{foo, future("zukunft")}},
		// acme offers zukunft now and foo, kasse and eigen only too new.
		{"acme", []signedCatalogModule{signedModule(t, withID(t, "zukunft"), otherDigest), future("foo"), future("kasse"), future("eigen")}},
		{"beta", []signedCatalogModule{future("neu")}},
	} {
		if r := e.pk.importAs(t, e.vk, e.dir, c.p, catalogDoc(t, 2, c.p, issued1, nil, nil, c.mods...)); r.code != 0 {
			t.Fatalf("import %s: %d %s", c.p, r.code, r.stderr)
		}
	}
	e.install(t, "kasse", "beta")
	e.install(t, "eigen", "acme")
	entries, tooNew := readCatalogAll(e.source(), slog.New(slog.NewTextHandler(&e.logs, nil)))
	if got, ok := findCatalog(entries, "zukunft"); ok {
		t.Fatalf("zukunft of %s is installable", got.publisher)
	}
	want := []TooNewModule{
		{ID: "eigen", Version: "2027.4.0", Publisher: "acme"},
		{ID: "neu", Version: "2027.4.0", Publisher: "beta"},
		{ID: "zukunft", Version: "2027.4.0", Publisher: catalogPublisher},
	}
	if !slices.Equal(tooNew, want) {
		t.Fatalf("too new %+v", tooNew)
	}
	if !strings.Contains(e.logs.String(), `module=zukunft publisher=acme reason="offered by vereinos"`) {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

// Acceptance 2: the same for the catalog of the package.
func TestPackageCatalogSkipsTooNew(t *testing.T) {
	dir := catalogDir(t, imkerei(t))
	addCatalogEntry(t, dir, "zukunft", futureManifest(t, "zukunft"))
	addCatalogEntry(t, dir, "anders", futureManifest(t, "zukunft"))
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	src := newCatalogSource(dir, "", "", "")
	entries, tooNew := readCatalogAll(src, log)
	if len(entries) != 1 || entries[0].m.ID != "imkerei" {
		t.Fatalf("entries %+v", entries)
	}
	if want := []TooNewModule{{ID: "zukunft", Version: "2027.4.0", Publisher: catalogPublisher}}; !slices.Equal(tooNew, want) {
		t.Fatalf("too new %+v", tooNew)
	}
	l := logs.String()
	if !strings.Contains(l, "entry=zukunft problem=contract") || !strings.Contains(l, `entry=anders problem="directory name is not the module ID"`) {
		t.Fatalf("log:\n%s", l)
	}
	if got := tooNewOf(t, &jobsHandler{catalog: src, log: log}); len(got) != 1 {
		t.Fatalf("GET /v1/catalog too_new %+v", got)
	}
}

// Acceptance 3: format 2 ignores unknown fields; everything it knows is
// still checked strictly.
func TestCatalogFormat2(t *testing.T) {
	foo := signedModule(t, withID(t, "foo"), otherDigest)
	future := signedCatalogModule{ID: "zukunft", Version: "2027.4.0", Digest: testDigest, Manifest: futureManifest(t, "zukunft")}
	unknown := map[string]any{"channel": "beta", "mirrors": []string{"https://example.org"}}
	cases := []struct {
		name, p string
		doc     func(t *testing.T) []byte
		want    string // "" accepted
	}{
		{name: "unknown fields", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, unknown, map[string]any{"size": 12, "tag": "latest"}, foo)
		}},
		{name: "replacement key", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": freshKey(t)}, nil, foo)
		}},
		{name: "format 3", p: "acme", doc: func(t *testing.T) []byte { return catalogDoc(t, 3, "acme", issued1, nil, nil, foo) }, want: "format is not 1 or 2"},
		{name: "issued a number", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"issued": 20261022}, nil, foo)
		}, want: "not JSON of the expected form"},
		{name: "modules an object", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"modules": map[string]any{}}, nil)
		}, want: "not JSON of the expected form"},
		{name: "digest a number", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, nil, map[string]any{"digest": 1}, foo)
		}, want: "not JSON of the expected form"},
		{name: "replacement key with comment", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": freshKey(t) + " backup"}, nil, foo)
		}, want: "replacement_key is not ssh-ed25519 <base64>"},
		{name: "replacement key null", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": nil}, nil, foo)
		}, want: "replacement_key is not ssh-ed25519 <base64>"},
		{name: "replacement key not ed25519", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": ecdsaKeyLine(t)}, nil, foo)
		}, want: "replacement_key is not ssh-ed25519 <base64>"},
		{name: "replacement key is the signing key", p: "acme", doc: nil, want: "replacement_key is the key that signed the catalog"},
		{name: "replacement key of vereinos", p: catalogPublisher, doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, catalogPublisher, issued1, map[string]any{"replacement_key": freshKey(t)}, nil, foo)
		}, want: "replacement_key in the catalog of vereinos"},
		{name: "known field in another case", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, map[string]any{"Replacement_Key": freshKey(t)}, nil, foo)
		}, want: "a field name differs from replacement_key only in case"},
		{name: "known field of an entry in another case", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, nil, map[string]any{"DIGEST": testDigest}, foo)
		}, want: "a field name differs from digest only in case"},
		{name: "field twice", p: "acme", doc: func(t *testing.T) []byte {
			return bytes.Replace(catalogDoc(t, 2, "acme", issued1, nil, nil, foo), []byte(`"format":2,`), []byte(`"format":2,"format":2,`), 1)
		}, want: "a field name is used twice"},
		{name: "unknown field twice", p: "acme", doc: func(t *testing.T) []byte {
			return bytes.Replace(catalogDoc(t, 2, "acme", issued1, unknown, nil, foo), []byte(`"channel":"beta",`), []byte(`"channel":"beta","channel":"x",`), 1)
		}, want: "a field name is used twice"},
		{name: "field of an entry twice", p: "acme", doc: func(t *testing.T) []byte {
			return bytes.Replace(catalogDoc(t, 2, "acme", issued1, nil, nil, foo), []byte(`"digest":`), []byte(`"digest":"sha256:x","digest":`), 1)
		}, want: "a field name is used twice"},
		{name: "too new entry with bad digest", p: "acme", doc: func(t *testing.T) []byte {
			bad := future
			bad.Digest = "sha256:x"
			return catalogDoc(t, 2, "acme", issued1, nil, nil, foo, bad)
		}, want: "module zukunft: digest is not sha256"},
		{name: "too new entry with bad version", p: "acme", doc: func(t *testing.T) []byte {
			bad := future
			bad.Version = "next"
			return catalogDoc(t, 1, "acme", issued1, nil, nil, foo, bad)
		}, want: "module zukunft: version is not YYYY.M.N"},
		{name: "too new entry with another id", p: "acme", doc: func(t *testing.T) []byte {
			bad := future
			bad.ID = "anders"
			return catalogDoc(t, 2, "acme", issued1, nil, nil, foo, bad)
		}, want: "module anders: manifest has another id or version"},
		{name: "too new entry listed twice", p: "acme", doc: func(t *testing.T) []byte {
			return catalogDoc(t, 2, "acme", issued1, nil, nil, future, future)
		}, want: "module zukunft: listed twice"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			vk, pk, dir := newCatalogKey(t), newPublisherKeys(t, "acme"), privateDir(t)
			doc := tc.doc
			if doc == nil {
				doc = func(t *testing.T) []byte {
					return catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": pk.pub["acme"]}, nil, foo)
				}
			}
			r := pk.importAs(t, vk, dir, tc.p, doc(t))
			switch {
			case tc.want == "" && r.code != 0:
				t.Fatalf("refused: %s", r.stderr)
			case tc.want != "" && (r.code != 2 || !strings.Contains(r.stderr, tc.want)):
				t.Fatalf("exit %d %s, want %q", r.code, r.stderr, tc.want)
			}
		})
	}
}

// Acceptance 4: a catalog of format 1 as scripts/catalog-sign of
// 2026.12.5 wrote it imports as before.
func TestCatalogFormat1Of2026125(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "catalog-format1-2026.12.5.json"))
	if err != nil {
		t.Fatal(err)
	}
	k := newCatalogKey(t)
	dir := privateDir(t)
	r := k.importCatalog(t, dir, raw)
	if r.code != 0 || !strings.Contains(r.stdout, "  imkerei 2026.11.22\n") || strings.Contains(r.stdout, "Skipped") {
		t.Fatalf("exit %d: %s %s", r.code, r.stdout, r.stderr)
	}
	if got := signedFiles(t, dir)[signedCatalogName]; got != string(raw) {
		t.Fatal("the stored catalog differs from the imported one")
	}
}

// replacementEnv is a storeEnv with the publisher neu entered in the
// browser with key k.
type replacementEnv struct {
	*storeEnv
	keys map[string]string // name → "ssh-ed25519 <base64>"
	priv map[string][]byte
}

func newReplacementEnv(t *testing.T) *replacementEnv {
	t.Helper()
	e := &replacementEnv{storeEnv: newStoreEnv(t), keys: map[string]string{}, priv: map[string][]byte{}}
	for _, name := range []string{"k", "r", "r2", "x"} {
		priv, line := newSigningKey(t)
		e.keys[name], e.priv[name] = keyOf(line), priv
	}
	if rec := e.add(publisherBody("neu", e.keys["k"])); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	return e
}

// catalog is a catalog of neu issued at issued, announcing replacement
// ("" for none), signed with the key named by.
func (e *replacementEnv) catalog(t *testing.T, issued, replacement, by string) (raw, sig []byte) {
	t.Helper()
	extra := map[string]any{}
	if replacement != "" {
		extra["replacement_key"] = e.keys[replacement]
	}
	raw = catalogDoc(t, 2, "neu", issued, extra, nil, signedModule(t, withID(t, "foo"), otherDigest))
	return raw, signSSHSig(t, e.priv[by], publisherNamespace("neu"), "sha512", raw)
}

func (e *replacementEnv) send(t *testing.T, issued, replacement, by string) *httptest.ResponseRecorder {
	t.Helper()
	raw, sig := e.catalog(t, issued, replacement, by)
	return e.upload(t, "neu", raw, sig)
}

// fp is the fingerprint of the key named.
func (e *replacementEnv) fp(t *testing.T, name string) string {
	t.Helper()
	pub, _, _, _, err := ssh.ParseAuthorizedKey([]byte(e.keys[name]))
	if err != nil {
		t.Fatal(err)
	}
	return ssh.FingerprintSHA256(pub)
}

// stored returns <neu>.json read as the supervisor of 2026.12.5 reads it,
// and the replacement key of <neu>.replacement ("" without), which must
// be bound to that key.
func (e *replacementEnv) stored(t *testing.T) (key, replacement string) {
	t.Helper()
	raw, err := os.ReadFile(storedPublisherPath(publishersDir(e.dir), "neu"))
	if err != nil {
		t.Fatal(err)
	}
	var old struct {
		Publisher string `json:"publisher"`
		Key       string `json:"key"`
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&old); err != nil || old.Publisher != "neu" {
		t.Fatalf("neu.json is not readable by 2026.12.5: %v %s", err, raw)
	}
	if _, ok := publisherKeySigner("neu", old.Key); !ok {
		t.Fatalf("neu.json has no usable key: %s", raw)
	}
	path := storedReplacementPath(publishersDir(e.dir), "neu")
	r, err := os.ReadFile(path)
	if err == nil {
		if fi, err := os.Lstat(path); runtime.GOOS != "windows" && (err != nil || fi.Mode() != 0o600) {
			t.Fatalf("neu.replacement: %v %v", fi.Mode(), err)
		}
		lines := strings.Split(strings.TrimSuffix(string(r), "\n"), "\n")
		if len(lines) != 2 || lines[1] != old.Key {
			t.Fatalf("neu.replacement is not bound to the key: %q", r)
		}
		replacement = lines[0]
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if names, err := storedPublishers(publishersDir(e.dir)); err != nil || !slices.Equal(names, []string{"neu"}) {
		t.Fatalf("stored publishers %v %v", names, err)
	}
	return old.Key, replacement
}

func (e *replacementEnv) entry(t *testing.T) Publisher {
	t.Helper()
	for _, p := range e.list(t) {
		if p.Publisher == "neu" {
			return p
		}
	}
	t.Fatal("neu not listed")
	return Publisher{}
}

const (
	issued4 = "2026-10-24T09:30:00Z"
	issued5 = "2026-10-24T09:45:00Z"
)

// Acceptance 5 and 6: remembering, changing to and replacing the
// replacement key of a publisher entered in the browser.
func TestReplacementKey(t *testing.T) {
	e := newReplacementEnv(t)
	type step struct {
		name                   string
		issued, replacement    string
		by                     string
		status                 int
		code                   string
		key, wantReplacement   string // names of keys after the step
		rotated                bool
		listFP, listReplacedFP string
	}
	steps := []step{
		{name: "never announced", issued: issued1, by: "r", status: 400, code: "invalid_signature", key: "k"},
		{name: "remember", issued: issued1, replacement: "r", by: "k", status: 200, key: "k", wantReplacement: "r"},
		{name: "another replacement with the old key", issued: issued2, replacement: "x", by: "k", status: 400, code: "invalid_catalog", key: "k", wantReplacement: "r"},
		{name: "without replacement keeps it", issued: issued2, by: "k", status: 200, key: "k", wantReplacement: "r"},
		{name: "same replacement", issued: "2026-10-23T11:00:00Z", replacement: "r", by: "k", status: 200, key: "k", wantReplacement: "r"},
		{name: "replacement replayed with an old issued", issued: issued1, replacement: "r2", by: "r", status: 409, code: "not_newer", key: "k", wantReplacement: "r"},
		{name: "rotate naming the replaced key", issued: issued3, replacement: "k", by: "r", status: 400, code: "invalid_catalog", key: "k", wantReplacement: "r"},
		{name: "rotate", issued: issued3, replacement: "r2", by: "r", status: 200, key: "r", wantReplacement: "r2", rotated: true},
		{name: "old key no longer counts", issued: issued4, by: "k", status: 400, code: "invalid_signature", key: "r", wantReplacement: "r2"},
		{name: "unknown key", issued: issued4, by: "x", status: 400, code: "invalid_signature", key: "r", wantReplacement: "r2"},
		{name: "rotate without new replacement", issued: issued5, by: "r2", status: 200, key: "r2", rotated: true},
	}
	for _, s := range steps {
		before := snapshot(t, e.dir)
		rec := e.send(t, s.issued, s.replacement, s.by)
		if rec.Code != s.status {
			t.Fatalf("%s: %d %s", s.name, rec.Code, rec.Body)
		}
		if s.code != "" {
			if errorOf(t, rec) != s.code {
				t.Fatalf("%s: %s, want %s", s.name, rec.Body, s.code)
			}
			if after := snapshot(t, e.dir); after != before {
				t.Fatalf("%s: state changed", s.name)
			}
		} else {
			var res struct {
				Rotated     bool   `json:"rotated"`
				Fingerprint string `json:"fingerprint"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || res.Rotated != s.rotated || res.Fingerprint != e.fp(t, s.by) {
				t.Fatalf("%s: %s", s.name, rec.Body)
			}
		}
		key, replacement := e.stored(t)
		if key != e.keys[s.key] {
			t.Fatalf("%s: key is not %s", s.name, s.key)
		}
		if want := e.keys[s.wantReplacement]; replacement != want {
			t.Fatalf("%s: replacement %q, want %s", s.name, replacement, s.wantReplacement)
		}
		got := e.entry(t)
		wantFP := ""
		if s.wantReplacement != "" {
			wantFP = e.fp(t, s.wantReplacement)
		}
		if got.Fingerprint != e.fp(t, s.key) || got.ReplacementFingerprint != wantFP {
			t.Fatalf("%s: listed %+v", s.name, got)
		}
	}
	logs := e.logs.String()
	for _, want := range []string{`problem="invalid signed catalog: replacement_key differs"`,
		`problem="invalid signed catalog: replacement_key is the key replaced"`, "publisher key changed to the replacement key announced before"} {
		if !strings.Contains(logs, want) {
			t.Fatalf("log lacks %q:\n%s", want, logs)
		}
	}
	if strings.Contains(logs, "Beekeeping") {
		t.Fatalf("log shows content:\n%s", logs)
	}
}

// A rotation cut short after <p>.json leaves the replacement equal to
// the key: it counts as none, and the next catalog may announce another.
func TestReplacementKeyCutShort(t *testing.T) {
	e := newReplacementEnv(t)
	stored := publishersDir(e.dir)
	if err := writeStoredPublisher(stored, "neu", e.keys["r"]); err != nil {
		t.Fatal(err)
	}
	if err := writeFileAtomic(storedReplacementPath(stored, "neu"), []byte(e.keys["r"]+"\n"+e.keys["k"]+"\n")); err != nil {
		t.Fatal(err)
	}
	if got := e.entry(t); got.Fingerprint != e.fp(t, "r") || got.ReplacementFingerprint != "" {
		t.Fatalf("listed %+v", got)
	}
	if rec := e.send(t, issued1, "", "k"); rec.Code != 400 || errorOf(t, rec) != "invalid_signature" {
		t.Fatalf("old key: %d %s", rec.Code, rec.Body)
	}
	if rec := e.send(t, issued1, "r2", "r"); rec.Code != 200 || strings.Contains(rec.Body.String(), `"rotated":true`) {
		t.Fatalf("key after the cut: %d %s", rec.Code, rec.Body)
	}
	if key, replacement := e.stored(t); key != e.keys["r"] || replacement != e.keys["r2"] {
		t.Fatalf("key %q replacement %q", key, replacement)
	}
}

// Removing a publisher and entering it again forgets the replacement key.
func TestReplacementKeyForgotten(t *testing.T) {
	e := newReplacementEnv(t)
	if rec := e.send(t, issued1, "r", "k"); rec.Code != 200 {
		t.Fatalf("remember: %d %s", rec.Code, rec.Body)
	}
	if rec := e.remove("neu"); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Lstat(storedReplacementPath(publishersDir(e.dir), "neu")); !os.IsNotExist(err) {
		t.Fatalf("neu.replacement after DELETE: %v", err)
	}
	if rec := e.add(publisherBody("neu", e.keys["k"])); rec.Code != http.StatusCreated {
		t.Fatalf("add: %d %s", rec.Code, rec.Body)
	}
	// Left over from before (a crash between the two removals).
	if err := writeFileAtomic(storedReplacementPath(publishersDir(e.dir), "neu"), []byte(e.keys["r"]+"\n"+e.keys["k"]+"\n")); err != nil {
		t.Fatal(err)
	}
	if rec := e.remove("neu"); rec.Code != http.StatusNoContent {
		t.Fatalf("remove: %d %s", rec.Code, rec.Body)
	}
	if err := writeFileAtomic(storedReplacementPath(publishersDir(e.dir), "neu"), []byte(e.keys["r"]+"\n"+e.keys["k"]+"\n")); err != nil {
		t.Fatal(err)
	}
	if rec := e.add(publisherBody("neu", e.keys["k"])); rec.Code != http.StatusCreated {
		t.Fatalf("add again: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Lstat(storedReplacementPath(publishersDir(e.dir), "neu")); !os.IsNotExist(err) {
		t.Fatalf("neu.replacement after POST: %v", err)
	}
	if rec := e.send(t, issued2, "", "r"); rec.Code != 400 || errorOf(t, rec) != "invalid_signature" {
		t.Fatalf("forgotten replacement: %d %s", rec.Code, rec.Body)
	}
}

// 2026.12.5 leaves <p>.replacement behind when a publisher is ended and
// entered anew with another key; after updating again it counts for
// nothing, and the next catalog may announce another.
func TestReplacementKeyStale(t *testing.T) {
	e := newReplacementEnv(t)
	if rec := e.send(t, issued1, "r", "k"); rec.Code != 200 {
		t.Fatalf("remember: %d %s", rec.Code, rec.Body)
	}
	// What 2026.12.5 does: DELETE and POST leave neu.replacement.
	if err := writeStoredPublisher(publishersDir(e.dir), "neu", e.keys["x"]); err != nil {
		t.Fatal(err)
	}
	if got := e.entry(t); got.Fingerprint != e.fp(t, "x") || got.ReplacementFingerprint != "" {
		t.Fatalf("listed %+v", got)
	}
	if rec := e.send(t, issued2, "", "r"); rec.Code != 400 || errorOf(t, rec) != "invalid_signature" {
		t.Fatalf("stale replacement: %d %s", rec.Code, rec.Body)
	}
	if rec := e.send(t, issued2, "r2", "x"); rec.Code != 200 || strings.Contains(rec.Body.String(), `"rotated":true`) {
		t.Fatalf("new replacement: %d %s", rec.Code, rec.Body)
	}
	if key, replacement := e.stored(t); key != e.keys["x"] || replacement != e.keys["r2"] {
		t.Fatalf("key %q replacement %q", key, replacement)
	}
}

// A broken <p>.replacement takes no catalog: the publisher must be
// entered anew.
func TestReplacementKeyFileBroken(t *testing.T) {
	e := newReplacementEnv(t)
	if err := writeFileAtomic(storedReplacementPath(publishersDir(e.dir), "neu"), []byte(e.keys["r"]+"\n")); err != nil {
		t.Fatal(err)
	}
	if rec := e.send(t, issued1, "", "k"); rec.Code != http.StatusInternalServerError {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if got := e.entry(t); got.ReplacementFingerprint != "" {
		t.Fatalf("listed %+v", got)
	}
}

// A publisher of /etc/vereinos/allowed_signers never changes its key: the
// field is checked, not remembered.
func TestReplacementKeyOfServerPublisher(t *testing.T) {
	e := newReplacementEnv(t)
	foo := signedModule(t, withID(t, "foo"), otherDigest)
	raw := catalogDoc(t, 2, "acme", issued1, map[string]any{"replacement_key": e.keys["r"]}, nil, foo)
	if rec := e.upload(t, "acme", raw, e.pk.sign(t, "acme", raw)); rec.Code != 200 || strings.Contains(rec.Body.String(), `"rotated":true`) {
		t.Fatalf("acme: %d %s", rec.Code, rec.Body)
	}
	if _, err := os.Lstat(storedReplacementPath(publishersDir(e.dir), "acme")); !os.IsNotExist(err) {
		t.Fatalf("acme.replacement: %v", err)
	}
	later := catalogDoc(t, 2, "acme", issued2, nil, nil, foo)
	if rec := e.upload(t, "acme", later, signSSHSig(t, e.priv["r"], publisherNamespace("acme"), "sha512", later)); rec.Code != 400 || errorOf(t, rec) != "invalid_signature" {
		t.Fatalf("acme with the replacement: %d %s", rec.Code, rec.Body)
	}
	for _, p := range e.list(t) {
		if p.Publisher == "acme" && (p.Source != SourceServer || p.ReplacementFingerprint != "") {
			t.Fatalf("acme listed %+v", p)
		}
	}
}

// catalog import on the server takes the same steps as POST
// /v1/catalogs/{p}.
func TestReplacementKeyCatalogImport(t *testing.T) {
	e := newReplacementEnv(t)
	run := func(issued, replacement, by string) result {
		raw, sig := e.catalog(t, issued, replacement, by)
		return runMain(t, newFake(), "catalog", "import", writeSigned(t, raw, sig),
			"--signers", e.vk.signers, "--publisher-signers", e.pk.signers, "--dir", e.dir)
	}
	if r := run(issued1, "r", "k"); r.code != 0 || !strings.Contains(r.stdout, "Replacement key: "+e.fp(t, "r")) {
		t.Fatalf("remember: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if r := run(issued2, "x", "k"); r.code != 2 || !strings.Contains(r.stderr, "replacement_key differs") {
		t.Fatalf("another replacement: %d %s", r.code, r.stderr)
	}
	r := run(issued2, "", "r")
	if r.code != 0 || !strings.Contains(r.stdout, "The key of neu changed from "+e.fp(t, "k")+" to the replacement key announced before") {
		t.Fatalf("rotate: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if key, replacement := e.stored(t); key != e.keys["r"] || replacement != "" {
		t.Fatalf("key %q replacement %q", key, replacement)
	}
	show := runMain(t, newFake(), "catalog", "show", "neu", "--signers", e.vk.signers, "--publisher-signers", e.pk.signers, "--dir", e.dir)
	if show.code != 0 || !strings.Contains(show.stdout, "Key:       "+e.fp(t, "r")) {
		t.Fatalf("show: %d %s %s", show.code, show.stdout, show.stderr)
	}
}
