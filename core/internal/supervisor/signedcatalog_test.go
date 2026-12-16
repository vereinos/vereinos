package supervisor

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/sshsig"
)

const (
	// runMain sets the clock to 2026-10-23T10:00:00Z.
	issued1 = "2026-10-22T10:00:00Z"
	issued2 = "2026-10-23T10:00:00Z"
	issued3 = "2026-10-24T09:00:00Z"
)

// catalogKey is a throwaway signing key and an allowed_signers file with
// its line, never a key from ~/.ssh.
type catalogKey struct {
	priv    ed25519.PrivateKey
	signers string
}

func newCatalogKey(t *testing.T) catalogKey {
	t.Helper()
	priv, line := newSigningKey(t)
	path := filepath.Join(t.TempDir(), "allowed_signers")
	writeTestFile(t, path, []byte("# test key\n"+line))
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	return catalogKey{priv: priv, signers: path}
}

func (k catalogKey) sign(t *testing.T, content []byte) []byte {
	t.Helper()
	return signSSHSig(t, k.priv, catalogNamespace, "sha512", content)
}

// signedModule is the entry of the signed catalog for manifest raw.
func signedModule(t *testing.T, raw []byte, digest string) signedCatalogModule {
	t.Helper()
	m := parseManifest(t, raw)
	return signedCatalogModule{ID: m.ID, Version: m.Version, Digest: digest, Manifest: raw}
}

func catalogJSON(t *testing.T, issued string, mods ...signedCatalogModule) []byte {
	t.Helper()
	if mods == nil {
		mods = []signedCatalogModule{}
	}
	data, err := json.Marshal(signedCatalogFile{Format: 1, Publisher: "vereinos", Issued: issued, Modules: mods})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// writeSigned writes content and, unless sig is nil, its signature into a
// new directory and returns the path of the catalog.
func writeSigned(t *testing.T, content, sig []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), signedCatalogName)
	writeTestFile(t, path, content)
	if sig != nil {
		writeTestFile(t, path+".sig", sig)
	}
	return path
}

func (k catalogKey) importCatalog(t *testing.T, dir string, content []byte) result {
	t.Helper()
	return runMain(t, newFake(), "catalog", "import", writeSigned(t, content, k.sign(t, content)), "--signers", k.signers, "--publisher-signers", noPublisherSigners, "--dir", dir)
}

// signedFiles returns current.json and the files of the pair it names,
// nil without current.json.
func signedFiles(t *testing.T, dir string) map[string]string {
	t.Helper()
	state, err := os.ReadFile(filepath.Join(signedCatalogDir(dir), signedStateName))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{signedStateName: string(state)}
	pair := currentPair(t, dir)
	entries, err := os.ReadDir(pair)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		data, err := os.ReadFile(filepath.Join(pair, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		out[e.Name()] = string(data)
	}
	return out
}

// currentPair is the pair directory current.json names.
func currentPair(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(signedCatalogDir(dir), signedStateName))
	if err != nil {
		t.Fatal(err)
	}
	var st signedCatalogState
	if err := json.Unmarshal(data, &st); err != nil || !pairPattern.MatchString(st.Pair) {
		t.Fatalf("current.json %q: %v", data, err)
	}
	return filepath.Join(signedCatalogDir(dir), st.Pair)
}

// pairDirs lists the pair directories in <dir>/catalog.
func pairDirs(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(signedCatalogDir(dir))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), pairPrefix) {
			out = append(out, e.Name())
		}
	}
	return out
}

func TestCatalogImport(t *testing.T) {
	k := newCatalogKey(t)
	dir := privateDir(t)
	newer := withVersion(imkerei(t), "2026.11.0")
	good := catalogJSON(t, issued1, signedModule(t, newer, otherDigest), signedModule(t, withID(t, "kasse"), testDigest))
	r := k.importCatalog(t, dir, good)
	if r.code != 0 {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	for _, want := range []string{"Publisher: vereinos\n", "Issued:    " + issued1 + "\n", "Key:       SHA256:", "  imkerei 2026.11.0\n", "  kasse 2026.10.0\n"} {
		if !strings.Contains(r.stdout, want) {
			t.Fatalf("stdout lacks %q:\n%s", want, r.stdout)
		}
	}
	files := signedFiles(t, dir)
	if files[signedCatalogName] != string(good) || !strings.HasPrefix(files[signedCatalogSigName], sshsig.ArmorBegin) ||
		files[signedStateName] != `{"pair":"`+filepath.Base(currentPair(t, dir))+`","issued":"`+issued1+`"}`+"\n" || len(files) != 3 {
		t.Fatalf("files %v", files)
	}
	if runtime.GOOS != "windows" {
		pair := currentPair(t, dir)
		for path, mode := range map[string]os.FileMode{
			signedCatalogDir(dir): 0o700 | os.ModeDir,
			pair:                  0o700 | os.ModeDir,
			filepath.Join(signedCatalogDir(dir), signedStateName): 0o600,
			filepath.Join(pair, signedCatalogName):                0o600,
			filepath.Join(pair, signedCatalogSigName):             0o600,
		} {
			if fi, err := os.Lstat(path); err != nil || fi.Mode() != mode {
				t.Fatalf("%s: %v %v", path, fi.Mode(), err)
			}
		}
	}

	show := runMain(t, newFake(), "catalog", "show", "--signers", k.signers, "--dir", dir)
	if show.code != 0 || !strings.Contains(show.stdout, "  imkerei 2026.11.0\n") || !strings.Contains(show.stdout, issued1) {
		t.Fatalf("show: %d %q %s", show.code, show.stdout, show.stderr)
	}
	// A newer one replaces it.
	later := catalogJSON(t, issued2, signedModule(t, newer, otherDigest))
	if r := k.importCatalog(t, dir, later); r.code != 0 || signedFiles(t, dir)[signedCatalogName] != string(later) {
		t.Fatalf("newer: %d %s", r.code, r.stderr)
	}
}

func TestCatalogImportRefused(t *testing.T) {
	k := newCatalogKey(t)
	other := newCatalogKey(t)
	newer := withVersion(imkerei(t), "2026.11.0")
	mod := signedModule(t, newer, otherDigest)
	with := func(change func(*signedCatalogModule)) signedCatalogModule {
		m := mod
		change(&m)
		return m
	}
	edit := func(old, new string) []byte {
		return []byte(strings.Replace(string(catalogJSON(t, issued2, mod)), old, new, 1))
	}
	cases := []struct {
		name    string
		before  []byte // imported first, issued1
		content []byte
		// sig signs content; nil: with k, "none": no .sig file.
		sig  func(content []byte) []byte
		want string
	}{
		{name: "invalid signature", content: catalogJSON(t, issued2, mod), sig: func(c []byte) []byte { return other.sign(t, c) }, want: "invalid signature: key not allowed"},
		{name: "signature of other content", content: catalogJSON(t, issued2, mod), sig: func([]byte) []byte { return k.sign(t, catalogJSON(t, issued1, mod)) }, want: "invalid signature: signature does not match"},
		{name: "missing .sig", content: catalogJSON(t, issued2, mod), sig: func([]byte) []byte { return nil }, want: ".sig is missing"},
		{name: "unknown field", content: edit(`"format":1`, `"format":1,"channel":"beta"`), want: "not JSON of the expected form"},
		{name: "unknown field in entry", content: edit(`"id":"imkerei"`, `"id":"imkerei","tag":"latest"`), want: "not JSON of the expected form"},
		{name: "duplicate ID", content: catalogJSON(t, issued2, mod, mod), want: "module imkerei: listed twice"},
		{name: "manifest with another id", content: catalogJSON(t, issued2, with(func(m *signedCatalogModule) { m.ID = "kasse" })), want: "module kasse: manifest has another id or version"},
		{name: "manifest with another version", content: catalogJSON(t, issued2, with(func(m *signedCatalogModule) { m.Version = "2026.12.0" })), want: "manifest has another id or version"},
		{name: "invalid manifest", content: catalogJSON(t, issued2, with(func(m *signedCatalogModule) {
			m.Manifest = []byte(strings.Replace(string(newer), `"version"`, `"versio"`, 1))
		})), want: "module imkerei: invalid manifest"},
		{name: "digest format", content: catalogJSON(t, issued2, with(func(m *signedCatalogModule) { m.Digest = strings.ToUpper(otherDigest) })), want: "digest is not sha256"},
		{name: "not a module ID", content: catalogJSON(t, issued2, with(func(m *signedCatalogModule) { m.ID = "../x" })), want: "module 1: id is not a module ID"},
		{name: "publisher of another", content: edit(`"publisher":"vereinos"`, `"publisher":"acme"`), want: "invalid signature: allowed_signers: no allowed_signers"},
		{name: "publisher not a name", content: edit(`"publisher":"vereinos"`, `"publisher":"Acme"`), want: "publisher is not vereinos or the name of a publisher"},
		{name: "publisher like vereinos", content: edit(`"publisher":"vereinos"`, `"publisher":"vereinos-beta"`), want: "publisher is not vereinos or the name of a publisher"},
		{name: "format 3", content: edit(`"format":1`, `"format":3`), want: "format is not 1 or 2"},
		{name: "format as text", content: edit(`"format":1`, `"format":"1"`), want: "format is not 1 or 2"},
		{name: "replacement key in format 1", content: edit(`"format":1`, `"format":1,"replacement_key":null`), want: "not JSON of the expected form"},
		{name: "replacement key of vereinos", content: edit(`"format":1`, `"format":2,"replacement_key":"`+freshKey(t)+`"`), want: "replacement_key in the catalog of vereinos"},
		{name: "issued not UTC", content: edit(issued2, "2026-10-23T11:00:00+01:00"), want: "issued is not RFC 3339 in UTC"},
		{name: "no modules", content: edit(`"modules":[`, `"modulez":[`), want: "not JSON of the expected form"},
		{name: "two values", content: append(catalogJSON(t, issued2, mod), catalogJSON(t, issued2, mod)...), want: "more than one JSON value"},
		{name: "issued the same", before: catalogJSON(t, issued1, mod), content: catalogJSON(t, issued1), want: "not after the one imported before"},
		{name: "issued before", before: catalogJSON(t, issued2, mod), content: catalogJSON(t, issued1, mod), want: "not after the one imported before"},
		{name: "issued more than a day ahead", content: catalogJSON(t, "2026-10-24T10:00:01Z", mod), want: "more than a day after the clock of this system"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := privateDir(t)
			if tc.before != nil {
				if r := k.importCatalog(t, dir, tc.before); r.code != 0 {
					t.Fatalf("first import: %d %s", r.code, r.stderr)
				}
			}
			before := signedFiles(t, dir)
			sig := k.sign(t, tc.content)
			if tc.sig != nil {
				sig = tc.sig(tc.content)
			}
			r := runMain(t, newFake(), "catalog", "import", writeSigned(t, tc.content, sig), "--signers", k.signers, "--publisher-signers", noPublisherSigners, "--dir", dir)
			if r.code != 2 || !strings.Contains(r.stderr, tc.want) || !strings.Contains(r.stderr, "nothing was changed") {
				t.Fatalf("exit %d, stderr %s, want %q", r.code, r.stderr, tc.want)
			}
			after := signedFiles(t, dir)
			if len(before) != len(after) {
				t.Fatalf("files changed: %v", after)
			}
			for name, data := range before {
				if after[name] != data {
					t.Fatalf("%s changed", name)
				}
			}
		})
	}
}

// TestCatalogImportPairs checks that each import writes a new pair
// directory, switches to it through current.json, keeps the one before
// for readers still on it and removes older ones and leftovers.
func TestCatalogImportPairs(t *testing.T) {
	k := newCatalogKey(t)
	dir := privateDir(t)
	mod := signedModule(t, imkerei(t), testDigest)
	if r := k.importCatalog(t, dir, catalogJSON(t, issued1, mod)); r.code != 0 {
		t.Fatal(r.stderr)
	}
	first := filepath.Base(currentPair(t, dir))
	// A leftover of an import that stopped before current.json.
	leftover := filepath.Join(signedCatalogDir(dir), "pair-1")
	if err := os.Mkdir(leftover, 0o700); err != nil {
		t.Fatal(err)
	}
	writeTestFile(t, filepath.Join(leftover, signedCatalogName), []byte("{}"))
	if r := runMain(t, newFake(), "catalog", "show", "--signers", k.signers, "--dir", dir); r.code != 0 || !strings.Contains(r.stdout, issued1) {
		t.Fatalf("show with leftover: %d %s", r.code, r.stderr)
	}
	if r := k.importCatalog(t, dir, catalogJSON(t, issued2, mod)); r.code != 0 {
		t.Fatal(r.stderr)
	}
	second := filepath.Base(currentPair(t, dir))
	if got := pairDirs(t, dir); !slices.Equal(got, slices.Sorted(slices.Values([]string{first, second}))) {
		t.Fatalf("pairs %v, want %s and %s", got, first, second)
	}
	if r := k.importCatalog(t, dir, catalogJSON(t, issued3, mod)); r.code != 0 {
		t.Fatal(r.stderr)
	}
	third := filepath.Base(currentPair(t, dir))
	if got := pairDirs(t, dir); !slices.Equal(got, slices.Sorted(slices.Values([]string{second, third}))) {
		t.Fatalf("pairs %v, want %s and %s", got, second, third)
	}
}

// TestCatalogImportRollbackInvalid checks that the highest issued counts
// even when the catalog imported before no longer verifies.
func TestCatalogImportRollbackInvalid(t *testing.T) {
	k := newCatalogKey(t)
	dir := privateDir(t)
	mod := signedModule(t, imkerei(t), testDigest)
	if r := k.importCatalog(t, dir, catalogJSON(t, issued2, mod)); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if err := os.Remove(filepath.Join(currentPair(t, dir), signedCatalogSigName)); err != nil {
		t.Fatal(err)
	}
	r := k.importCatalog(t, dir, catalogJSON(t, issued1, mod))
	if r.code != 2 || !strings.Contains(r.stderr, "not after the one imported before ("+issued2+")") {
		t.Fatalf("older: exit %d: %s", r.code, r.stderr)
	}
	r = k.importCatalog(t, dir, catalogJSON(t, issued3, mod))
	if r.code != 0 || !strings.Contains(r.stderr, "does not verify; it is replaced") {
		t.Fatalf("newer: exit %d: %s", r.code, r.stderr)
	}
	// A garbled current.json is never taken as "nothing imported".
	writeTestFile(t, filepath.Join(signedCatalogDir(dir), signedStateName), []byte(`{"pair":"../x","issued":"`+issued3+`"}`))
	if err := os.Chmod(filepath.Join(signedCatalogDir(dir), signedStateName), 0o600); err != nil {
		t.Fatal(err)
	}
	r = k.importCatalog(t, dir, catalogJSON(t, issued1, mod))
	if r.code != 1 || !strings.Contains(r.stderr, "current.json is not of the expected form") || !strings.Contains(r.stderr, "to start over") {
		t.Fatalf("garbled: exit %d: %s", r.code, r.stderr)
	}
}

// TestSignedCatalogLogsOnce checks that the same problem is logged once,
// not on every request, and again after the files change.
func TestSignedCatalogLogsOnce(t *testing.T) {
	e := newMergeEnv(t, true, signedModule(t, withID(t, "kasse"), otherDigest))
	sig := filepath.Join(currentPair(t, e.dir), signedCatalogSigName)
	if err := os.Rename(sig, sig+".off"); err != nil {
		t.Fatal(err)
	}
	// A line the parser leaves out.
	f, err := os.OpenFile(e.k.signers, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("release@vereinos ssh-ed25519 AAAA\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	count := func(s string) int { return strings.Count(e.logs.String(), s) }
	for range 3 {
		e.read()
	}
	if count("signed module catalog ignored") != 1 {
		t.Fatalf("logged %d times:\n%s", count("signed module catalog ignored"), e.logs.String())
	}
	if err := os.Rename(sig+".off", sig); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.read()
	}
	if count("signed module catalog ignored") != 1 || count("allowed_signers: line left out") != 1 {
		t.Fatalf("log:\n%s", e.logs.String())
	}
	// The same problem again after it was gone is logged again.
	if err := os.Remove(sig); err != nil {
		t.Fatal(err)
	}
	e.read()
	e.read()
	if count("signed module catalog ignored") != 2 {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

func TestSignedCatalogMergeLogsOnce(t *testing.T) {
	e := newMergeEnv(t, true, signedModule(t, imkerei(t), otherDigest))
	for range 3 {
		e.read()
	}
	if n := strings.Count(e.logs.String(), "the package counts"); n != 1 {
		t.Fatalf("logged %d times:\n%s", n, e.logs.String())
	}
	if r := e.k.importCatalog(t, e.dir, catalogJSON(t, issued2, signedModule(t, imkerei(t), otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	e.read()
	if n := strings.Count(e.logs.String(), "the package counts"); n != 2 {
		t.Fatalf("after a new import logged %d times:\n%s", n, e.logs.String())
	}
}

func TestCatalogCommandUsage(t *testing.T) {
	k := newCatalogKey(t)
	dir := privateDir(t)
	cases := []struct {
		args []string
		code int
		want string
	}{
		{args: []string{"catalog"}, code: 2, want: "import or show expected"},
		{args: []string{"catalog", "list"}, code: 2, want: `unknown command "list"`},
		{args: []string{"catalog", "import"}, code: 2, want: "exactly one file expected"},
		{args: []string{"catalog", "import", "/nonexistent/catalog.json", "--dir", dir, "--signers", k.signers}, code: 2, want: "no such file"},
		{args: []string{"catalog", "import", writeSigned(t, catalogJSON(t, issued1), nil), "--dir", dir, "--signers", "/nonexistent/allowed_signers"}, code: 2, want: ".sig is missing"},
		{args: []string{"catalog", "import", writeSigned(t, catalogJSON(t, issued1), k.sign(t, catalogJSON(t, issued1))), "--dir", dir, "--signers", "/nonexistent/allowed_signers"}, code: 2, want: "allowed_signers: no allowed_signers"},
		{args: []string{"catalog", "show", "--dir", dir, "--signers", k.signers}, code: 0, want: "No signed module catalog of vereinos imported"},
		{args: []string{"catalog", "--help"}, code: 0, want: "vos-supervisor catalog import"},
		{args: []string{"catalog", "import", "--help"}, code: 0, want: "vos-supervisor catalog import"},
	}
	for _, tc := range cases {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			r := runMain(t, newFake(), tc.args...)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.want) {
				t.Fatalf("exit %d (want %d), stdout %q, stderr %q, want %q", r.code, tc.code, r.stdout, r.stderr, tc.want)
			}
		})
	}
}

func TestCatalogShowRefusesChangedCatalog(t *testing.T) {
	k := newCatalogKey(t)
	dir := privateDir(t)
	if r := k.importCatalog(t, dir, catalogJSON(t, issued1, signedModule(t, imkerei(t), testDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	path := filepath.Join(currentPair(t, dir), signedCatalogName)
	data, _ := os.ReadFile(path)
	if err := os.WriteFile(path, bytes.Replace(data, []byte("2026.10.0"), []byte("2026.10.9"), 1), 0o600); err != nil {
		t.Fatal(err)
	}
	r := runMain(t, newFake(), "catalog", "show", "--signers", k.signers, "--dir", dir)
	if r.code != 2 || !strings.Contains(r.stderr, "invalid signature: signature does not match") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
}

// mergeEnv is a package catalog with imkerei 2026.10.0 (pinned to
// testDigest unless unpinned) and a state directory with a signed catalog.
type mergeEnv struct {
	k        catalogKey
	pkg, dir string
	// publisherSigners is the allowed_signers of other publishers;
	// noPublisherSigners unless a test sets it.
	publisherSigners string
	logs             bytes.Buffer
}

// noPublisherSigners is a trust anchor of other publishers that does not
// exist, so tests never read /etc/vereinos/allowed_signers.
const noPublisherSigners = "/nonexistent/vereinos/allowed_signers"

func newMergeEnv(t *testing.T, pinned bool, signed ...signedCatalogModule) *mergeEnv {
	t.Helper()
	e := &mergeEnv{k: newCatalogKey(t), dir: privateDir(t), publisherSigners: noPublisherSigners}
	digest := testDigest
	if !pinned {
		digest = ""
	}
	e.pkg = pinnedCatalog(t, imkerei(t), digest)
	if signed != nil {
		if r := e.k.importCatalog(t, e.dir, catalogJSON(t, issued1, signed...)); r.code != 0 {
			t.Fatalf("import: %s", r.stderr)
		}
	}
	return e
}

func (e *mergeEnv) source() catalogSource {
	return newCatalogSource(e.pkg, e.dir, e.k.signers, e.publisherSigners)
}

func (e *mergeEnv) read() []catalogEntry {
	return readCatalog(e.source(), slog.New(slog.NewTextHandler(&e.logs, nil)))
}

// catalogVersions answers GET /v1/catalog and returns ID → version.
func (e *mergeEnv) catalogVersions(t *testing.T) map[string]string {
	t.Helper()
	h := &jobsHandler{catalog: e.source(), dir: e.dir, log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	rec := httptest.NewRecorder()
	h.catalogList(rec, httptest.NewRequest(http.MethodGet, CatalogPath, nil))
	var body struct {
		Modules []CatalogModule `json:"modules"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &body) != nil {
		t.Fatalf("GET /v1/catalog: %d %s", rec.Code, rec.Body)
	}
	out := map[string]string{}
	for _, m := range body.Modules {
		out[m.ID] = m.Version
	}
	return out
}

func TestReadCatalogMerges(t *testing.T) {
	pkgEntry := entryWant{"2026.10.0", testDigest, sourcePackage}
	cases := []struct {
		name     string
		unpinned bool
		signed   func(t *testing.T) []signedCatalogModule
		// tamper changes the files after the import.
		tamper func(t *testing.T, e *mergeEnv)
		want   map[string]entryWant
		log    string
	}{
		{name: "no signed catalog", want: map[string]entryWant{"imkerei": pkgEntry}},
		{name: "signed version newer", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withVersion(imkerei(t), "2026.11.0"), otherDigest)}
		}, want: map[string]entryWant{"imkerei": {"2026.11.0", otherDigest, sourceSigned}}},
		{name: "same version, other digest", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, imkerei(t), otherDigest)}
		}, want: map[string]entryWant{"imkerei": pkgEntry}, log: "the package counts"},
		{name: "same version, other manifest", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, []byte(strings.Replace(string(imkerei(t)), `"memory_mb": 384`, `"memory_mb": 512`, 1)), testDigest)}
		}, want: map[string]entryWant{"imkerei": pkgEntry}, log: "the package counts"},
		{name: "same version and digest", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, imkerei(t), testDigest)}
		}, want: map[string]entryWant{"imkerei": pkgEntry}},
		{name: "same version, package unpinned", unpinned: true, signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, imkerei(t), otherDigest)}
		}, want: map[string]entryWant{"imkerei": {"2026.10.0", otherDigest, sourceSigned}}},
		{name: "signed version older", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withVersion(imkerei(t), "2026.9.3"), otherDigest)}
		}, want: map[string]entryWant{"imkerei": pkgEntry}},
		{name: "only signed", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withID(t, "kasse"), otherDigest)}
		}, want: map[string]entryWant{"imkerei": pkgEntry, "kasse": {"2026.10.0", otherDigest, sourceSigned}}},
		{name: "changed after the import", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withVersion(imkerei(t), "2026.11.0"), otherDigest), signedModule(t, withID(t, "kasse"), otherDigest)}
		}, tamper: func(t *testing.T, e *mergeEnv) {
			path := filepath.Join(currentPair(t, e.dir), signedCatalogName)
			data, _ := os.ReadFile(path)
			if err := os.WriteFile(path, bytes.Replace(data, []byte("2026.11.0"), []byte("2026.11.9"), 2), 0o600); err != nil {
				t.Fatal(err)
			}
		}, want: map[string]entryWant{"imkerei": pkgEntry}, log: "invalid signature: signature does not match"},
		{name: "signature removed", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withID(t, "kasse"), otherDigest)}
		}, tamper: func(t *testing.T, e *mergeEnv) {
			if err := os.Remove(filepath.Join(currentPair(t, e.dir), signedCatalogSigName)); err != nil {
				t.Fatal(err)
			}
		}, want: map[string]entryWant{"imkerei": pkgEntry}, log: "invalid signature: no vereinos-catalog.json.sig"},
		{name: "trust anchor missing", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withID(t, "kasse"), otherDigest)}
		}, tamper: func(t *testing.T, e *mergeEnv) { e.k.signers = filepath.Join(t.TempDir(), "allowed_signers") },
			want: map[string]entryWant{"imkerei": pkgEntry}, log: "allowed_signers: no allowed_signers"},
		{name: "trust anchor writable by others", signed: func(t *testing.T) []signedCatalogModule {
			return []signedCatalogModule{signedModule(t, withID(t, "kasse"), otherDigest)}
		}, tamper: func(t *testing.T, e *mergeEnv) {
			if err := os.Chmod(e.k.signers, 0o666); err != nil {
				t.Fatal(err)
			}
		}, want: map[string]entryWant{"imkerei": pkgEntry}, log: "allowed_signers: writable by group or others"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if strings.Contains(tc.name, "writable") && runtime.GOOS == "windows" {
				t.Skip("no mode bits")
			}
			var signed []signedCatalogModule
			if tc.signed != nil {
				signed = tc.signed(t)
			}
			e := newMergeEnv(t, !tc.unpinned, signed...)
			if tc.tamper != nil {
				tc.tamper(t, e)
			}
			entries := e.read()
			got := map[string]entryWant{}
			for _, en := range entries {
				w := entryWant{version: en.m.Version, source: en.source}
				if en.pin != nil {
					w.digest = en.pin.Digest
				}
				got[en.m.ID] = w
			}
			if len(got) != len(tc.want) {
				t.Fatalf("entries %v, want %v; log:\n%s", got, tc.want, e.logs.String())
			}
			for id, w := range tc.want {
				if got[id] != w {
					t.Fatalf("%s: %+v, want %+v; log:\n%s", id, got[id], w, e.logs.String())
				}
				en, ok := findCatalog(entries, id)
				if !ok || en.m.Version != w.version || (en.source == sourceSigned) != (en.path == "") {
					t.Fatalf("findCatalog %s: %+v %v", id, en, ok)
				}
			}
			if !slices.IsSortedFunc(entries, func(a, b catalogEntry) int { return strings.Compare(a.m.ID, b.m.ID) }) {
				t.Fatal("not sorted by ID")
			}
			versions := e.catalogVersions(t)
			for id, w := range tc.want {
				if versions[id] != w.version {
					t.Fatalf("GET /v1/catalog: %v", versions)
				}
			}
			logs := e.logs.String()
			if tc.log == "" && strings.Contains(logs, "level=WARN") || tc.log != "" && !strings.Contains(logs, tc.log) {
				t.Fatalf("log %q, want %q", logs, tc.log)
			}
			if tc.log == "the package counts" && !strings.Contains(logs, "module=imkerei") {
				t.Fatalf("log does not name the module:\n%s", logs)
			}
			// IDs and kinds of problems only, never content or digests.
			for _, s := range []string{strings.TrimPrefix(otherDigest, "sha256:")[:16], "ghcr.io", "Beekeeping", "2026.11.9"} {
				if strings.Contains(logs, s) {
					t.Fatalf("log shows content %q:\n%s", s, logs)
				}
			}
		})
	}
}

type entryWant struct {
	version, digest, source string
}

// A module only in the signed catalog installs like one of the package,
// by the digest of the signed catalog.
func TestInstallFromSignedCatalog(t *testing.T) {
	e := newMergeEnv(t, true, signedModule(t, withID(t, "kasse"), otherDigest))
	d := newFake()
	d.image.RepoDigests = []string{"ghcr.io/vereinos/vereinos-kasse@" + otherDigest}
	r := runMain(t, d, "install", "--catalog-id", "kasse", "--catalog", e.pkg, "--signers", e.k.signers, "--dir", e.dir)
	if r.code != 0 || !strings.Contains(r.stdout, "Module kasse 2026.10.0 is running.") {
		t.Fatalf("exit %d: %s", r.code, r.stderr)
	}
	if !slices.Equal(d.pulls, []string{"ghcr.io/vereinos/vereinos-kasse@" + otherDigest}) {
		t.Fatalf("pulls %q", d.pulls)
	}
	st, err := readState(moduleDir(e.dir, "kasse"))
	if err != nil || st.Digest != otherDigest {
		t.Fatalf("state %+v %v", st, err)
	}
}

// update takes a newer version from the signed catalog; a signed manifest
// with other rights still needs the approval of the administration.
func TestUpdateFromSignedCatalog(t *testing.T) {
	cases := []struct {
		name    string
		offered func(t *testing.T) []byte
		code    int
		want    string
		pulls   []string
	}{
		{name: "newer", offered: func(t *testing.T) []byte { return withVersion(imkerei(t), newVersion) }, code: 0,
			want: "Module imkerei updated from 2026.10.0 to 2026.11.0.", pulls: []string{newRef}},
		{name: "other rights", offered: func(t *testing.T) []byte {
			return []byte(strings.Replace(string(withVersion(imkerei(t), newVersion)), `"core.ai.use"`, `"core.mail.send"`, 1))
		}, code: 2, want: "changes permissions compared to 2026.10.0. Such an update needs the consent of the administration"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newUpdateEnv(t, imkerei(t))
			e.offer(t, imkerei(t), testDigest)
			k := newCatalogKey(t)
			if r := k.importCatalog(t, e.dir, catalogJSON(t, issued1, signedModule(t, tc.offered(t), otherDigest))); r.code != 0 {
				t.Fatalf("import: %s", r.stderr)
			}
			e.d.mu.Lock()
			e.d.image.RepoDigests = []string{newRef}
			e.d.mu.Unlock()
			before := moduleFileContents(t, e.dir)
			r := e.update(t, "--signers", k.signers)
			if r.code != tc.code || !strings.Contains(r.stdout+r.stderr, tc.want) {
				t.Fatalf("exit %d, stdout %q, stderr %s", r.code, r.stdout, r.stderr)
			}
			if tc.code != 0 {
				e.assertUnchanged(t, before)
				return
			}
			if !slices.Equal(e.d.pulls, tc.pulls) {
				t.Fatalf("pulls %q", e.d.pulls)
			}
			if !strings.Contains(r.stderr, "source=signed") {
				t.Fatalf("log does not name the source:\n%s", r.stderr)
			}
		})
	}
}

// The transport job refuses a signed update with other rights
// (consent_required) without pulling.
func TestTransportSignedConsent(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	e.offer(t, imkerei(t), testDigest)
	k := newCatalogKey(t)
	offered := []byte(strings.Replace(string(withVersion(imkerei(t), newVersion)), `"core.ai.use"`, `"core.mail.send"`, 1))
	if r := k.importCatalog(t, e.dir, catalogJSON(t, issued1, signedModule(t, offered, otherDigest))); r.code != 0 {
		t.Fatalf("import: %s", r.stderr)
	}
	entries := readCatalog(newCatalogSource(e.catalog, e.dir, k.signers, noPublisherSigners), slog.New(slog.NewTextHandler(io.Discard, nil)))
	st, err := readState(moduleDir(e.dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	err = checkUpdatable(e.dir, entries, st, TransportUpdate{Module: "imkerei", Version: newVersion})
	if code := jobCode(t.Context(), err); code != CodeConsentRequired {
		t.Fatalf("code %q, err %v", code, err)
	}
	if len(e.d.pulls) != 0 {
		t.Fatalf("pulls %q", e.d.pulls)
	}
}
