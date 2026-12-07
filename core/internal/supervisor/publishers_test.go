package supervisor

import (
	"bytes"
	"codeberg.org/oerm/vereinos/core/internal/backup"
	"codeberg.org/oerm/vereinos/core/internal/sshsig"
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// publisherKeys are throwaway signing keys of other publishers and an
// allowed_signers file of the administration with one line per
// publisher, never a key from ~/.ssh.
type publisherKeys struct {
	priv map[string]ed25519.PrivateKey
	// pub is "ssh-ed25519 <base64>" per publisher.
	pub     map[string]string
	signers string
}

// keyOf is "ssh-ed25519 <base64>" of a line newSigningKey returns.
func keyOf(line string) string {
	f := strings.Fields(line)
	return f[2] + " " + f[3]
}

func newPublisherKeys(t *testing.T, names ...string) publisherKeys {
	t.Helper()
	k := publisherKeys{priv: map[string]ed25519.PrivateKey{}, pub: map[string]string{}, signers: filepath.Join(t.TempDir(), "allowed_signers")}
	var b strings.Builder
	b.WriteString("# publishers\n")
	for _, p := range names {
		priv, line := newSigningKey(t)
		k.priv[p], k.pub[p] = priv, keyOf(line)
		b.WriteString(p + ` namespaces="vereinos-catalog-` + p + `" ` + k.pub[p] + " test\n")
	}
	writeTestFile(t, k.signers, []byte(b.String()))
	if err := os.Chmod(k.signers, 0o644); err != nil {
		t.Fatal(err)
	}
	return k
}

func (k publisherKeys) sign(t *testing.T, p string, content []byte) []byte {
	t.Helper()
	return signSSHSig(t, k.priv[p], publisherNamespace(p), "sha512", content)
}

func publisherCatalogJSON(t *testing.T, p, issued string, mods ...signedCatalogModule) []byte {
	t.Helper()
	if mods == nil {
		mods = []signedCatalogModule{}
	}
	data, err := json.Marshal(signedCatalogFile{Format: 1, Publisher: p, Issued: issued, Modules: mods})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// importAs runs catalog import of content, signed by publisher p (with
// vk for vereinos), into dir.
func (k publisherKeys) importAs(t *testing.T, vk catalogKey, dir, p string, content []byte) result {
	t.Helper()
	sig := vk.sign(t, content)
	if p != catalogPublisher {
		sig = k.sign(t, p, content)
	}
	return runMain(t, newFake(), "catalog", "import", writeSigned(t, content, sig),
		"--signers", vk.signers, "--publisher-signers", k.signers, "--dir", dir)
}

func TestParsePublisherSigners(t *testing.T) {
	_, line := newSigningKey(t)
	key := keyOf(line)
	cases := []struct {
		name   string
		line   string
		reason string
	}{
		{name: "publisher", line: `acme namespaces="vereinos-catalog-acme" ` + key + " acme release key"},
		{name: "release@vereinos", line: `release@vereinos namespaces="vereinos-catalog" ` + key, reason: "principal is not a publisher name"},
		{name: "namespace vereinos-catalog", line: `acme namespaces="vereinos-catalog" ` + key, reason: "namespace is not vereinos-catalog-<principal>"},
		{name: "namespace vereinos-release", line: `acme namespaces="vereinos-release" ` + key, reason: "namespace is not vereinos-catalog-<principal>"},
		{name: "two namespaces", line: `acme namespaces="vereinos-catalog-acme,vereinos-catalog-beta" ` + key, reason: "more than one namespace"},
		{name: "namespace of another", line: `acme namespaces="vereinos-catalog-beta" ` + key, reason: "namespace is not vereinos-catalog-<principal>"},
		{name: "pattern", line: `* namespaces="vereinos-catalog-acme" ` + key, reason: "principal is not a publisher name"},
		{name: "pattern in a name", line: `ac*e namespaces="vereinos-catalog-ac*e" ` + key, reason: "principal is not a publisher name"},
		{name: "two principals", line: `acme,beta namespaces="vereinos-catalog-acme" ` + key, reason: "more than one principal"},
		{name: "vereinosx", line: `vereinosx namespaces="vereinos-catalog-vereinosx" ` + key, reason: "principal is not a publisher name"},
		{name: "vereinos", line: `vereinos namespaces="vereinos-catalog-vereinos" ` + key, reason: "principal is not a publisher name"},
		{name: "upper case", line: `Acme namespaces="vereinos-catalog-Acme" ` + key, reason: "principal is not a publisher name"},
		{name: "no namespaces", line: "acme " + key, reason: "no namespaces option"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			signers, problems := parsePublisherSigners([]byte("# admin\n" + tc.line + "\n"))
			if tc.reason == "" {
				if len(signers) != 1 || len(problems) != 0 || signers[0].Principals[0] != "acme" {
					t.Fatalf("signers %+v, problems %v", signers, problems)
				}
				return
			}
			if want := []sshsig.Problem{{Line: 2, Reason: tc.reason}}; len(signers) != 0 || !slices.Equal(problems, want) {
				t.Fatalf("signers %d, problems %v, want %v", len(signers), problems, want)
			}
		})
	}
}

func TestValidPublisher(t *testing.T) {
	for p, want := range map[string]bool{
		"acme": true, "a-1": true, "abc": true, "ab": false, "a": false, "-acme": false, "acme-": false, "1acme": false,
		"acme_x": false, "Acme": false, "vereinos": false, "vereinosx": false, "vereinos-beta": false, "x-vereinos": true,
		strings.Repeat("a", 32): true, strings.Repeat("a", 33): false, "": false,
	} {
		if got := validPublisher(p); got != want {
			t.Errorf("validPublisher(%q) = %v, want %v", p, got, want)
		}
	}
}

// The core (core/internal/modules) and the surface (web/app) keep copies
// of publisherPattern, as they cannot import this package; all three must
// stay the same.
func TestPublisherPatternCopies(t *testing.T) {
	want := strings.Trim(publisherPattern.String(), "^$")
	for file, quoted := range map[string]string{
		"../modules/jobs.go":                  "regexp.MustCompile(`^" + want + "$`)",
		"../../../web/app/src/lib/modules.ts": "/^" + want + "$/",
	} {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), quoted) {
			t.Errorf("%s has no %s; keep the publisher pattern the same as in publisher_signers.go", file, quoted)
		}
	}
}

// Acceptance 2: which trust anchor, principal and namespace a catalog
// needs.
func TestVerifyPublisherCatalog(t *testing.T) {
	vk := newCatalogKey(t)
	pk := newPublisherKeys(t, "acme")
	mod := signedModule(t, withID(t, "foo"), otherDigest)
	acme := publisherCatalogJSON(t, "acme", issued1, mod)
	beta := publisherCatalogJSON(t, "beta", issued1, mod)
	ours := publisherCatalogJSON(t, catalogPublisher, issued1, mod)
	acmeKey, acmePub := pk.priv["acme"], pk.pub["acme"]
	signersFile := func(content string) string {
		path := filepath.Join(t.TempDir(), "allowed_signers")
		writeTestFile(t, path, []byte(content))
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		return path
	}
	// beta has the key of acme too.
	shared := signersFile(`acme namespaces="vereinos-catalog-acme" ` + acmePub + "\n" + `beta namespaces="vereinos-catalog-beta" ` + acmePub + "\n")
	// The package file with a line for acme.
	pkgWithAcme := signersFile(`acme namespaces="vereinos-catalog-acme" ` + acmePub + "\n")
	// /etc with the key of acme as release@vereinos (left out), the
	// package with another key.
	etcWithRelease := signersFile(`release@vereinos namespaces="vereinos-catalog" ` + acmePub + "\n")
	_, other := newSigningKey(t)
	pkgOther := signersFile(other)
	missing := filepath.Join(t.TempDir(), "allowed_signers")
	cases := []struct {
		name    string
		files   signerFiles
		content []byte
		sig     []byte
		want    string
	}{
		{name: "acme", files: signerFiles{vereinos: vk.signers, publishers: pk.signers}, content: acme, sig: pk.sign(t, "acme", acme)},
		{name: "acme signed for vereinos-catalog", files: signerFiles{vereinos: vk.signers, publishers: pk.signers}, content: acme,
			sig: signSSHSig(t, acmeKey, catalogNamespace, "sha512", acme), want: "invalid signature: wrong namespace"},
		{name: "beta with the key of acme", files: signerFiles{vereinos: vk.signers, publishers: pk.signers}, content: beta,
			sig: pk.sign(t, "acme", beta), want: "invalid signature: wrong namespace"},
		{name: "beta with the key of acme for beta", files: signerFiles{vereinos: vk.signers, publishers: pk.signers}, content: beta,
			sig: signSSHSig(t, acmeKey, publisherNamespace("beta"), "sha512", beta), want: "invalid signature: key not allowed"},
		{name: "beta with the key of acme, both lines the same key", files: signerFiles{vereinos: vk.signers, publishers: shared}, content: beta,
			sig: pk.sign(t, "acme", beta), want: "invalid signature: wrong namespace"},
		{name: "acme only in the package file", files: signerFiles{vereinos: pkgWithAcme, publishers: missing}, content: acme,
			sig: pk.sign(t, "acme", acme), want: "invalid signature: allowed_signers: no allowed_signers"},
		{name: "vereinos with a key only in /etc", files: signerFiles{vereinos: pkgOther, publishers: etcWithRelease}, content: ours,
			sig: signSSHSig(t, acmeKey, catalogNamespace, "sha512", ours), want: "invalid signature: key not allowed"},
		{name: "vereinos", files: signerFiles{vereinos: vk.signers, publishers: pk.signers}, content: ours, sig: vk.sign(t, ours)},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var logs bytes.Buffer
			c, err := verifySignedCatalog(tc.files, tc.content, tc.sig, slog.New(slog.NewTextHandler(&logs, nil)))
			if tc.want != "" {
				if err == nil || !strings.Contains(err.Error(), tc.want) {
					t.Fatalf("err %v, want %q", err, tc.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := "acme"
			if bytes.Equal(tc.content, ours) {
				want = catalogPublisher
			}
			if c.publisher != want || len(c.entries) != 1 || c.entries[0].publisher != want {
				t.Fatalf("catalog %+v", c)
			}
		})
	}
}

// Acceptance 3: a directory and a rollback protection per publisher.
func TestCatalogImportPublisher(t *testing.T) {
	vk := newCatalogKey(t)
	pk := newPublisherKeys(t, "acme")
	dir := privateDir(t)
	mod := signedModule(t, withID(t, "foo"), otherDigest)
	if r := pk.importAs(t, vk, dir, catalogPublisher, catalogJSON(t, issued2, signedModule(t, imkerei(t), testDigest))); r.code != 0 {
		t.Fatalf("vereinos: %s", r.stderr)
	}
	ours := signedFiles(t, dir)

	// Older than the catalog of vereinos: counts on its own.
	first := publisherCatalogJSON(t, "acme", issued1, mod)
	r := pk.importAs(t, vk, dir, "acme", first)
	if r.code != 0 || !strings.Contains(r.stdout, "Publisher: acme (not published by VereinOS)\n") || !strings.Contains(r.stdout, "  foo 2026.10.0\n") {
		t.Fatalf("acme: %d %s %s", r.code, r.stdout, r.stderr)
	}
	acmeDir := catalogDirOf(dir, "acme")
	if acmeDir != filepath.Join(dir, "catalogs", "acme") {
		t.Fatal(acmeDir)
	}
	st, _, err := readSignedState(acmeDir)
	if err != nil || st == nil || st.Issued != issued1 {
		t.Fatalf("current.json of acme: %+v %v", st, err)
	}
	if got := signedFiles(t, dir); !maps.Equal(got, ours) {
		t.Fatalf("catalog/ changed: %v", got)
	}
	if fi, err := os.Lstat(publisherCatalogsDir(dir)); err != nil || fi.Mode().Perm() != 0o700 {
		t.Fatalf("catalogs/: %v %v", fi, err)
	}

	// Not after the one of acme: refused, even though vereinos is older.
	if r := pk.importAs(t, vk, dir, "acme", publisherCatalogJSON(t, "acme", issued1, mod)); r.code != 2 || !strings.Contains(r.stderr, "not after the one imported before ("+issued1+")") {
		t.Fatalf("same issued: %d %s", r.code, r.stderr)
	}
	// After vereinos: the rollback state of vereinos stays.
	if r := pk.importAs(t, vk, dir, "acme", publisherCatalogJSON(t, "acme", issued3, mod)); r.code != 0 {
		t.Fatalf("newer: %d %s", r.code, r.stderr)
	}
	if got := signedFiles(t, dir); !maps.Equal(got, ours) {
		t.Fatalf("catalog/ changed: %v", got)
	}
	between := "2026-10-23T11:00:00Z"
	if r := pk.importAs(t, vk, dir, catalogPublisher, catalogJSON(t, between)); r.code != 0 {
		t.Fatalf("vereinos after acme: %d %s", r.code, r.stderr)
	}

	show := runMain(t, newFake(), "catalog", "show", "--signers", vk.signers, "--publisher-signers", pk.signers, "--dir", dir)
	if show.code != 0 || !strings.Contains(show.stdout, "Publisher: vereinos\nIssued:    "+between) ||
		!strings.Contains(show.stdout, "Publisher: acme (not published by VereinOS)\nIssued:    "+issued3) || !strings.Contains(show.stdout, "  foo 2026.10.0") {
		t.Fatalf("show: %d %q %s", show.code, show.stdout, show.stderr)
	}
	only := runMain(t, newFake(), "catalog", "show", "acme", "--signers", vk.signers, "--publisher-signers", pk.signers, "--dir", dir)
	if only.code != 0 || strings.Contains(only.stdout, "vereinos\n") || !strings.Contains(only.stdout, "Publisher: acme") {
		t.Fatalf("show acme: %d %q %s", only.code, only.stdout, only.stderr)
	}
	none := runMain(t, newFake(), "catalog", "show", "beta", "--publisher-signers", pk.signers, "--dir", dir)
	if none.code != 0 || none.stdout != "No signed module catalog of beta imported.\n" {
		t.Fatalf("show beta: %d %q %s", none.code, none.stdout, none.stderr)
	}
	if r := runMain(t, newFake(), "catalog", "show", "Acme", "--dir", dir); r.code != 2 || !strings.Contains(r.stderr, "not vereinos or the name of a publisher") {
		t.Fatalf("show Acme: %d %s", r.code, r.stderr)
	}

	// Revoked: without its line the catalog of acme is ignored, that of
	// vereinos still counts.
	revoked := runMain(t, newFake(), "catalog", "show", "--signers", vk.signers, "--publisher-signers", noPublisherSigners, "--dir", dir)
	if revoked.code != 2 || !strings.Contains(revoked.stdout, "Publisher: vereinos") ||
		!strings.Contains(revoked.stderr, "the catalog of acme: invalid signature: allowed_signers: no allowed_signers; it is ignored") {
		t.Fatalf("revoked: %d %q %s", revoked.code, revoked.stdout, revoked.stderr)
	}
}

// A valid catalog of acme copied into the directory of vereinos or of
// another publisher does not count there.
func TestPublisherCatalogInWrongDirectory(t *testing.T) {
	vk := newCatalogKey(t)
	pk := newPublisherKeys(t, "acme", "beta")
	dir := privateDir(t)
	if r := pk.importAs(t, vk, dir, "acme", publisherCatalogJSON(t, "acme", issued1, signedModule(t, withID(t, "foo"), otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	for _, p := range []string{catalogPublisher, "beta"} {
		if err := os.CopyFS(catalogDirOf(dir, p), os.DirFS(catalogDirOf(dir, "acme"))); err != nil {
			t.Fatal(err)
		}
		_, err := loadSignedCatalog(catalogDirOf(dir, p), p, signerFiles{vereinos: vk.signers, publishers: pk.signers}, slog.New(slog.NewTextHandler(io.Discard, nil)))
		if err == nil || !strings.Contains(err.Error(), "publisher is not "+p) {
			t.Fatalf("%s: %v", p, err)
		}
	}
}

// publisherMerge is a state directory with a package catalog and signed
// catalogs of acme and beta.
type publisherMerge struct {
	vk   catalogKey
	pk   publisherKeys
	pkg  string
	dir  string
	logs bytes.Buffer
}

func (e *publisherMerge) source() catalogSource {
	return newCatalogSource(e.pkg, e.dir, e.vk.signers, e.pk.signers)
}

// install writes the state.json of module id as installed from publisher
// p ("" as written before there were publishers).
func (e *publisherMerge) install(t *testing.T, id, p string) {
	t.Helper()
	for _, d := range []string{modulesDir(e.dir), moduleDir(e.dir, id)} {
		if err := ensurePrivateDir(d); err != nil {
			t.Fatal(err)
		}
	}
	raw := withID(t, id)
	if err := writeFileAtomic(manifestPath(e.dir, id), raw); err != nil {
		t.Fatal(err)
	}
	if err := writeState(moduleDir(e.dir, id), State{ID: id, Version: "2026.10.0", Image: "x@" + testDigest, Digest: testDigest, Publisher: p}); err != nil {
		t.Fatal(err)
	}
}

// Acceptance 4 and 6: which entry counts per ID.
func TestReadCatalogPublishers(t *testing.T) {
	foo := func(t *testing.T) signedCatalogModule {
		return signedModule(t, withVersion(withID(t, "foo"), "2026.11.0"), otherDigest)
	}
	newerImkerei := func(t *testing.T) signedCatalogModule {
		return signedModule(t, withVersion(imkerei(t), "2026.11.0"), otherDigest)
	}
	type mods func(t *testing.T) []signedCatalogModule
	one := func(f func(*testing.T) signedCatalogModule) mods {
		return func(t *testing.T) []signedCatalogModule { return []signedCatalogModule{f(t)} }
	}
	cases := []struct {
		name string
		// pkg are further manifests in the package next to imkerei.
		pkg       func(t *testing.T) [][]byte
		acme      mods
		beta      mods
		installed map[string]string
		// want is ID → publisher of readCatalog, served ID → publisher of
		// GET /v1/catalog.
		want, served map[string]string
		log          string
	}{
		{name: "imkerei from the package and acme", acme: one(newerImkerei),
			want: map[string]string{"imkerei": "vereinos"}, served: map[string]string{"imkerei": "vereinos"}, log: "reason=\"offered by vereinos\""},
		{name: "only acme has foo", acme: one(foo),
			want: map[string]string{"imkerei": "vereinos", "foo": "acme"}, served: map[string]string{"imkerei": "vereinos", "foo": "acme"}},
		{name: "foo at acme and beta", acme: one(foo), beta: one(foo),
			want: map[string]string{"imkerei": "vereinos"}, served: map[string]string{"imkerei": "vereinos"}, log: "reason=ambiguous"},
		{name: "foo installed from acme, vereinos offers foo later", pkg: func(t *testing.T) [][]byte { return [][]byte{withVersion(withID(t, "foo"), "2026.12.0")} },
			acme: one(foo), installed: map[string]string{"foo": "acme"},
			want: map[string]string{"imkerei": "vereinos", "foo": "acme"}, served: map[string]string{"imkerei": "vereinos", "foo": "acme"}},
		{name: "foo installed from acme, beta offers it too", acme: one(foo), beta: one(foo), installed: map[string]string{"foo": "acme"},
			want: map[string]string{"imkerei": "vereinos", "foo": "acme"}, served: map[string]string{"imkerei": "vereinos", "foo": "acme"},
			log: "reason=\"installed from another publisher\""},
		{name: "foo installed from acme, acme does not offer it", pkg: func(t *testing.T) [][]byte { return [][]byte{withID(t, "foo")} },
			beta: one(foo), installed: map[string]string{"foo": "acme"},
			want: map[string]string{"imkerei": "vereinos"}, served: map[string]string{"imkerei": "vereinos"}},
		{name: "state.json without publisher", acme: one(newerImkerei), installed: map[string]string{"imkerei": ""},
			want: map[string]string{"imkerei": "vereinos"}, served: map[string]string{"imkerei": "vereinos"}, log: "reason=\"installed from vereinos\""},
		{name: "foo installed from vereinos", acme: one(foo), installed: map[string]string{"foo": ""},
			want: map[string]string{"imkerei": "vereinos"}, served: map[string]string{"imkerei": "vereinos"}, log: "reason=\"installed from vereinos\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifests := [][]byte{imkerei(t)}
			if tc.pkg != nil {
				manifests = append(manifests, tc.pkg(t)...)
			}
			e := &publisherMerge{vk: newCatalogKey(t), pk: newPublisherKeys(t, "acme", "beta"), pkg: pinnedCatalogDir(t, manifests...), dir: privateDir(t)}
			for p, m := range map[string]mods{"acme": tc.acme, "beta": tc.beta} {
				if m == nil {
					continue
				}
				if r := e.pk.importAs(t, e.vk, e.dir, p, publisherCatalogJSON(t, p, issued1, m(t)...)); r.code != 0 {
					t.Fatalf("import %s: %s", p, r.stderr)
				}
			}
			for id, p := range tc.installed {
				e.install(t, id, p)
			}
			log := slog.New(slog.NewTextHandler(&e.logs, nil))
			got := map[string]string{}
			for _, en := range readCatalog(e.source(), log) {
				got[en.m.ID] = en.publisherName()
			}
			if !maps.Equal(got, tc.want) {
				t.Fatalf("entries %v, want %v; log:\n%s", got, tc.want, e.logs.String())
			}
			h := &jobsHandler{catalog: e.source(), dir: e.dir, log: log}
			served := map[string]string{}
			for _, m := range getCatalog(t, h) {
				served[m.ID] = m.Publisher
			}
			if !maps.Equal(served, tc.served) {
				t.Fatalf("GET /v1/catalog %v, want %v", served, tc.served)
			}
			for id := range tc.want {
				rec := httptest.NewRecorder()
				h.catalogEntry(rec, id)
				if _, ok := tc.served[id]; ok != (rec.Code == http.StatusOK) {
					t.Fatalf("GET /v1/catalog/%s: %d", id, rec.Code)
				}
			}
			logs := e.logs.String()
			if tc.log != "" && !strings.Contains(logs, tc.log) {
				t.Fatalf("log %q, want %q", logs, tc.log)
			}
			for _, s := range []string{strings.TrimPrefix(otherDigest, "sha256:")[:16], "codeberg.org", "Beekeeping"} {
				if strings.Contains(logs, s) {
					t.Fatalf("log shows content %q:\n%s", s, logs)
				}
			}
		})
	}
}

// publisherEnv installs and updates foo of acme with the fake Docker.
type publisherEnv struct {
	vk                   catalogKey
	pk                   publisherKeys
	d                    *fakeDocker
	pkg, dir, out, recip string
}

const fooRepo = "codeberg.org/oerm/vereinos-foo"

func newPublisherEnv(t *testing.T) *publisherEnv {
	t.Helper()
	e := &publisherEnv{vk: newCatalogKey(t), pk: newPublisherKeys(t, "acme", "beta"), d: newFake(), pkg: catalogDir(t), dir: privateDir(t), out: privateDir(t)}
	e.recip = filepath.Join(t.TempDir(), "recipients.txt")
	if _, _, err := backup.Keygen(e.recip, time.Now()); err != nil {
		t.Fatal(err)
	}
	return e
}

// offer imports a catalog of acme with foo in version, pinned to digest,
// and lets the fake registry answer with that digest.
func (e *publisherEnv) offer(t *testing.T, issued, version, digest string) {
	t.Helper()
	content := publisherCatalogJSON(t, "acme", issued, signedModule(t, withVersion(withID(t, "foo"), version), digest))
	if r := e.pk.importAs(t, e.vk, e.dir, "acme", content); r.code != 0 {
		t.Fatalf("import: %s", r.stderr)
	}
	e.d.mu.Lock()
	e.d.image.RepoDigests = []string{fooRepo + "@" + digest}
	e.d.mu.Unlock()
}

func (e *publisherEnv) run(t *testing.T, args ...string) result {
	t.Helper()
	return runMain(t, e.d, append(args, "--dir", e.dir, "--catalog", e.pkg, "--signers", e.vk.signers, "--publisher-signers", e.pk.signers)...)
}

func (e *publisherEnv) state(t *testing.T) *State {
	t.Helper()
	st, err := readState(moduleDir(e.dir, "foo"))
	if err != nil || st == nil {
		t.Fatalf("state: %+v %v", st, err)
	}
	return st
}

// Acceptance 5 and 7: install on the command line only with --publisher,
// update only from the catalog of the same publisher.
func TestInstallAndUpdateFromPublisher(t *testing.T) {
	e := newPublisherEnv(t)
	e.offer(t, issued1, "2026.10.0", testDigest)
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := &jobsHandler{catalog: newCatalogSource(e.pkg, e.dir, e.vk.signers, e.pk.signers), dir: e.dir, log: log}

	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "published by acme, not by VereinOS. To install it anyway: --publisher acme"},
		{[]string{"--publisher", "beta"}, "published by acme, not by beta"},
		{[]string{"--publisher", "vereinos"}, "published by acme, not by vereinos"},
		{[]string{"--publisher", "Acme"}, `--publisher "Acme" is not vereinos or the name of a publisher`},
	} {
		r := e.run(t, append([]string{"install", "--catalog-id", "foo"}, tc.args...)...)
		if r.code != 2 || !strings.Contains(r.stderr, tc.want) || len(e.d.pulls) != 0 {
			t.Fatalf("%v: %d %s", tc.args, r.code, r.stderr)
		}
	}
	r := e.run(t, "install", "--catalog-id", "foo", "--publisher", "acme")
	if r.code != 0 || !strings.Contains(r.stdout, "Module foo 2026.10.0, publisher acme (not published by VereinOS).\n") ||
		!strings.Contains(r.stdout, "Module foo 2026.10.0 is running.") {
		t.Fatalf("install: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if !slices.Equal(e.d.pulls, []string{fooRepo + "@" + testDigest}) || e.state(t).Publisher != "acme" {
		t.Fatalf("pulls %q, state %+v", e.d.pulls, e.state(t))
	}
	if !strings.Contains(r.stderr, "publisher=acme") {
		t.Fatalf("log does not name the publisher:\n%s", r.stderr)
	}
	// Installed: GET /v1/catalog shows it with its publisher.
	if m := catalogModule(t, getCatalog(t, h), "foo"); m.Publisher != "acme" || !m.Installed {
		t.Fatalf("GET /v1/catalog: %+v", m)
	}
	// A manifest of the same ID does not take it over.
	if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, withID(t, "foo")), "--dir", e.dir); r.code != 2 || !strings.Contains(r.stderr, "installed from publisher acme") {
		t.Fatalf("install --manifest: %d %s", r.code, r.stderr)
	}

	// The newer catalog of acme updates it by digest; the publisher stays.
	e.offer(t, issued2, "2026.11.0", otherDigest)
	e.d.pulls = nil
	r = e.run(t, "update", "foo", "--out-dir", e.out, "--recipients", e.recip)
	if r.code != 0 || !strings.Contains(r.stdout, "Module foo updated from 2026.10.0 to 2026.11.0.") {
		t.Fatalf("update: %d %s %s", r.code, r.stdout, r.stderr)
	}
	if st := e.state(t); !slices.Equal(e.d.pulls, []string{fooRepo + "@" + otherDigest}) || st.Publisher != "acme" || st.Version != "2026.11.0" {
		t.Fatalf("pulls %q, state %+v", e.d.pulls, st)
	}

	// Without the catalog of acme there is no update, not even from
	// vereinos.
	if r := e.pk.importAs(t, e.vk, e.dir, catalogPublisher, catalogJSON(t, issued2, signedModule(t, withVersion(withID(t, "foo"), "2026.12.0"), otherDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	if err := os.RemoveAll(catalogDirOf(e.dir, "acme")); err != nil {
		t.Fatal(err)
	}
	e.d.pulls = nil
	r = e.run(t, "update", "foo", "--out-dir", e.out, "--recipients", e.recip)
	if r.code != 2 || !strings.Contains(r.stderr, "module foo is not in the catalog") || len(e.d.pulls) != 0 || e.state(t).Version != "2026.11.0" {
		t.Fatalf("update without acme: %d %s %q", r.code, r.stderr, e.d.pulls)
	}
}

// socketJob posts body to h and waits for the job it starts.
func socketJob(t *testing.T, h *jobsHandler, body string) Job {
	t.Helper()
	rec := post(h, body)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("job: %d %s", rec.Code, rec.Body)
	}
	h.runner.wait()
	return h.runner.list()[0]
}

// Acceptance 20b-iii-b 2 to 4: a module of acme over the socket, bound to
// the publisher the administration saw.
func TestSocketInstallFromPublisher(t *testing.T) {
	e := newPublisherEnv(t)
	e.offer(t, issued1, "2026.10.0", testDigest)
	var logs lockedBuffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	h := &jobsHandler{runner: &jobRunner{base: context.Background(), now: time.Now, log: log},
		catalog: newCatalogSource(e.pkg, e.dir, e.vk.signers, e.pk.signers), dir: e.dir,
		env: Env{Docker: e.d, Stdout: io.Discard, Stderr: io.Discard, Getenv: func(string) string { return "" }, Now: time.Now}, log: log}

	shown := catalogModule(t, getCatalog(t, h), "foo")
	if shown.Publisher != "acme" || shown.Installed {
		t.Fatalf("GET /v1/catalog: %+v", shown)
	}
	rec := httptest.NewRecorder()
	h.catalogEntry(rec, "foo")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/catalog/foo: %d", rec.Code)
	}

	// Another publisher than the one of the entry: refused, nothing pulled.
	for _, p := range []string{"vereinos", "beta"} {
		other := shown
		other.Publisher = p
		if rec := post(h, boundRequest(ActionInstall, other)); rec.Code != http.StatusConflict || errorOf(t, rec) != "catalog_differs" {
			t.Fatalf("install as %s: %d %s", p, rec.Code, rec.Body)
		}
	}
	if jobs := h.runner.list(); len(jobs) != 0 || len(e.d.pulls) != 0 {
		t.Fatalf("jobs %+v, pulls %q", jobs, e.d.pulls)
	}
	if l := logs.String(); !strings.Contains(l, "publisher=beta") || !strings.Contains(l, "module=foo") {
		t.Fatalf("log:\n%s", l)
	}

	// Data kept for beta: the job fails with publisher_differs.
	if err := writePublisherMark(e.dir, "foo", "beta"); err != nil {
		t.Fatal(err)
	}
	if j := socketJob(t, h, boundRequest(ActionInstall, shown)); j.State != JobFailed || j.Code != CodePublisherDiffers || len(e.d.pulls) != 0 {
		t.Fatalf("install over data of beta: %+v, pulls %q", j, e.d.pulls)
	}
	if st, err := readState(moduleDir(e.dir, "foo")); st != nil || err != nil {
		t.Fatalf("state %+v %v", st, err)
	}

	// Without the mark it installs, bound to acme.
	if err := removeSecretFile(e.dir, "foo", publisherMarkName); err != nil {
		t.Fatal(err)
	}
	if j := socketJob(t, h, boundRequest(ActionInstall, shown)); j.State != JobSucceeded {
		t.Fatalf("install: %+v\n%s", j, logs.String())
	}
	if !slices.Equal(e.d.pulls, []string{fooRepo + "@" + testDigest}) || e.state(t).Publisher != "acme" {
		t.Fatalf("pulls %q, state %+v", e.d.pulls, e.state(t))
	}
	if m := catalogModule(t, getCatalog(t, h), "foo"); m.Publisher != "acme" || !m.Installed {
		t.Fatalf("GET /v1/catalog after install: %+v", m)
	}
}

// A state.json that cannot be read keeps remove from deleting
// modules/<id> without --purge (the publisher mark could not be written);
// --purge deletes it.
func TestRemoveWithBrokenState(t *testing.T) {
	d := newFake()
	dir := privateDir(t)
	if r := runMain(t, d, "install", "--manifest", writeManifest(t, imkerei(t)), "--dir", dir); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	mdir := moduleDir(dir, "imkerei")
	if err := os.WriteFile(statePath(mdir), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := runMain(t, d, "remove", "imkerei", "--dir", dir); r.code == 0 || !exists(mdir) {
		t.Fatalf("remove: %d %s, modules/imkerei kept: %v", r.code, r.stderr, exists(mdir))
	}
	if _, err := os.Lstat(filepath.Join(moduleSecretsDir(dir, "imkerei"), publisherMarkName)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mark: %v", err)
	}
	if r := runMain(t, d, "remove", "imkerei", "--purge", "--yes", "--dir", dir); r.code != 0 || exists(mdir) {
		t.Fatalf("remove --purge: %d %s", r.code, r.stderr)
	}
}

// An entry of another publisher than the one in state.json is refused
// before anything else (publisher_differs), without a pull; also by the
// check of a transport.
func TestUpdatePublisherDiffers(t *testing.T) {
	e := newUpdateEnv(t, imkerei(t))
	e.offer(t, withVersion(imkerei(t), newVersion), otherDigest)
	st, err := readState(moduleDir(e.dir, "imkerei"))
	if err != nil {
		t.Fatal(err)
	}
	st.Publisher = "acme"
	before := moduleFileContents(t, e.dir)
	// Without a state directory readCatalog does not know the binding, so
	// the entry of vereinos reaches updateModule.
	src := catalogSource{dir: e.catalog}
	var out bytes.Buffer
	env := Env{Docker: e.d, Stdout: &out, Stderr: io.Discard, Getenv: func(string) string { return "" }, Now: time.Now}
	err = updateModule(context.Background(), env, slog.New(slog.NewTextHandler(io.Discard, nil)), e.dir, src, st,
		updateOptions{catalog: src, recipients: e.recipients, outDir: e.out, version: "2026.12.0"})
	var ue *usageError
	if code := jobCode(t.Context(), err); code != CodePublisherDiffers || !errors.As(err, &ue) ||
		!strings.Contains(err.Error(), "installed from publisher acme, but the catalog offers it from vereinos") {
		t.Fatalf("code %q, err %v", code, err)
	}
	e.assertUnchanged(t, before)

	entries := readCatalog(src, slog.New(slog.NewTextHandler(io.Discard, nil)))
	err = checkUpdatable(e.dir, entries, st, TransportUpdate{Module: "imkerei", Version: newVersion})
	if code := jobCode(t.Context(), err); code != CodePublisherDiffers {
		t.Fatalf("transport: code %q, err %v", code, err)
	}
}

// remove without --purge keeps the data bound to its publisher: another
// publisher, or a manifest, cannot take it over; --purge lifts the binding.
func TestKeptDataStaysWithPublisher(t *testing.T) {
	e := newPublisherEnv(t)
	e.offer(t, issued1, "2026.10.0", testDigest)
	mark := filepath.Join(moduleSecretsDir(e.dir, "foo"), publisherMarkName)
	remove := func(args ...string) {
		t.Helper()
		if r := runMain(t, e.d, append([]string{"remove", "foo", "--dir", e.dir}, args...)...); r.code != 0 {
			t.Fatalf("remove %v: %d %s", args, r.code, r.stderr)
		}
	}
	install := func(args ...string) result {
		t.Helper()
		e.d.pulls = nil
		return e.run(t, append([]string{"install", "--catalog-id", "foo"}, args...)...)
	}

	if r := install("--publisher", "acme"); r.code != 0 {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	remove()
	if data, err := os.ReadFile(mark); err != nil || string(data) != "acme\n" {
		t.Fatalf("mark: %q %v", data, err)
	}
	// The same publisher finds its data again; state.json binds it then.
	if r := install("--publisher", "acme"); r.code != 0 {
		t.Fatalf("reinstall: %d %s", r.code, r.stderr)
	}
	if _, err := os.Lstat(mark); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mark after reinstall: %v", err)
	}
	remove()

	// acme withdraws foo, beta offers it.
	if err := os.RemoveAll(catalogDirOf(e.dir, "acme")); err != nil {
		t.Fatal(err)
	}
	if r := e.pk.importAs(t, e.vk, e.dir, "beta", publisherCatalogJSON(t, "beta", issued1, signedModule(t, withVersion(withID(t, "foo"), "2026.10.0"), testDigest))); r.code != 0 {
		t.Fatal(r.stderr)
	}
	const refused = "the kept data of module foo belongs to publisher acme; installing it from %s would hand that data over. To delete the data first: vos-supervisor remove foo --purge"
	if r := install("--publisher", "beta"); r.code != 2 || !strings.Contains(r.stderr, fmt.Sprintf(refused, "beta")) || len(e.d.pulls) != 0 {
		t.Fatalf("install from beta: %d %s %q", r.code, r.stderr, e.d.pulls)
	}
	if r := runMain(t, e.d, "install", "--manifest", writeManifest(t, withID(t, "foo")), "--dir", e.dir); r.code != 2 || !strings.Contains(r.stderr, fmt.Sprintf(refused, "vereinos")) {
		t.Fatalf("install --manifest: %d %s", r.code, r.stderr)
	}

	// A mark that names no publisher is refused, not ignored.
	if err := os.WriteFile(mark, []byte("Acme\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if r := install("--publisher", "beta"); r.code != 2 || !strings.Contains(r.stderr, "names no valid publisher") {
		t.Fatalf("broken mark: %d %s", r.code, r.stderr)
	}

	remove("--purge", "--yes")
	if _, err := os.Lstat(mark); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mark after --purge: %v", err)
	}
	if r := install("--publisher", "beta"); r.code != 0 || e.state(t).Publisher != "beta" {
		t.Fatalf("install from beta after --purge: %d %s", r.code, r.stderr)
	}
}

// Data kept before remove marked it (before 20b-iii-a) came from vereinos:
// a third party gets publisher_differs. A failed attempt of a third party
// binds what it created to that publisher.
func TestUnmarkedKeptData(t *testing.T) {
	const refused = "the kept data of module foo belongs to publisher vereinos; installing it from acme would hand that data over"
	mark := func(e *publisherEnv) string { return filepath.Join(moduleSecretsDir(e.dir, "foo"), publisherMarkName) }
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, e *publisherEnv)
	}{
		{"data volume", func(_ *testing.T, e *publisherEnv) { e.d.volumes[Volume("foo")] = true }},
		{"database volume", func(_ *testing.T, e *publisherEnv) { e.d.volumes[DBVolume("foo")] = true }},
		{"credentials", func(t *testing.T, e *publisherEnv) {
			for _, d := range []string{secretsDir(e.dir), moduleSecretsDir(e.dir, "foo")} {
				if err := ensurePrivateDir(d); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(moduleSecretsDir(e.dir, "foo"), passwordName), []byte("x\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newPublisherEnv(t)
			e.offer(t, issued1, "2026.10.0", testDigest)
			e.d.mu.Lock()
			if e.d.volumes == nil {
				e.d.volumes = map[string]bool{}
			}
			e.d.mu.Unlock()
			tc.setup(t, e)
			r := e.run(t, "install", "--catalog-id", "foo", "--publisher", "acme")
			if r.code != 2 || !strings.Contains(r.stderr, refused) || len(e.d.pulls) != 0 {
				t.Fatalf("install: %d %s %q", r.code, r.stderr, e.d.pulls)
			}
			if _, err := os.Lstat(mark(e)); !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("mark: %v", err)
			}
		})
	}

	// Without kept data a failed attempt leaves the mark of acme; the next
	// attempt of acme succeeds and removes it.
	e := newPublisherEnv(t)
	e.offer(t, issued1, "2026.10.0", testDigest)
	e.d.upErr = errors.New("compose up failed")
	if r := e.run(t, "install", "--catalog-id", "foo", "--publisher", "acme"); r.code == 0 {
		t.Fatalf("install with failing compose up: %d %s", r.code, r.stderr)
	}
	if data, err := os.ReadFile(mark(e)); err != nil || string(data) != "acme\n" {
		t.Fatalf("mark after failed install: %q %v", data, err)
	}
	e.d.upErr = nil
	if r := e.run(t, "install", "--catalog-id", "foo", "--publisher", "acme"); r.code != 0 || e.state(t).Publisher != "acme" {
		t.Fatalf("install: %d %s", r.code, r.stderr)
	}
	if _, err := os.Lstat(mark(e)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("mark after install: %v", err)
	}
}
