package supervisor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"golang.org/x/crypto/ssh"
	"io"
	"io/fs"
	"log/slog"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/sshsig"
)

// DefaultSigners is the trust anchor of the signed catalog: the
// allowed_signers file of the package, owned by root.
const DefaultSigners = "/usr/share/vereinos/allowed_signers"

// DefaultPublisherSigners is the trust anchor of the catalogs of other
// publishers: an allowed_signers file the administration keeps, owned by
// root; the package does not ship it. Without it there are none.
const DefaultPublisherSigners = "/etc/vereinos/allowed_signers"

// The signed module catalog (docs/supervisor-schnittstelle.md, "Signierter Katalog").
const (
	catalogPrincipal = "release@vereinos"
	catalogNamespace = "vereinos-catalog"
	catalogPublisher = "vereinos"
	// catalogFormat is the format of a signed catalog: 1 is read
	// strictly, 2 ignores unknown fields (docs/supervisor-schnittstelle.md).
	catalogFormat  = 1
	catalogFormat2 = 2

	signedCatalogName    = "vereinos-catalog.json"
	signedCatalogSigName = signedCatalogName + ".sig"
	maxSignedCatalog     = 1 << 20

	// signedStateName names the pair directory that counts and the
	// highest issued imported; replacing it switches both files at once.
	signedStateName = "current.json"
	maxSignedState  = 4 << 10
	pairPrefix      = "pair-"

	// maxIssuedAhead is how far issued may lie after the clock: a catalog
	// signed with a wrong clock would otherwise block every later import.
	maxIssuedAhead = 24 * time.Hour

	sourcePackage = "package"
	sourceSigned  = "signed"
)

// signedCatalogDir is where catalog import keeps the signed catalog of
// vereinos.
func signedCatalogDir(dir string) string { return filepath.Join(dir, "catalog") }

// publisherCatalogsDir holds one directory per other publisher.
func publisherCatalogsDir(dir string) string { return filepath.Join(dir, "catalogs") }

// catalogDirOf is where catalog import keeps the catalog of publisher p.
func catalogDirOf(dir, p string) string {
	if p == catalogPublisher {
		return signedCatalogDir(dir)
	}
	return filepath.Join(publisherCatalogsDir(dir), p)
}

// pairPattern matches the names os.MkdirTemp gives pair directories.
var pairPattern = regexp.MustCompile(`^pair-[0-9]{1,20}$`)

// signedCatalogState is current.json in the signed catalog directory.
type signedCatalogState struct {
	Pair   string `json:"pair"`
	Issued string `json:"issued"`
}

// catalogSource names everything readCatalog reads: the catalog of the
// package, the state directory with the imported signed catalogs and the
// installed modules, and the allowed_signers files that must have signed
// them. state "" means no signed catalogs.
type catalogSource struct {
	dir, state string
	signers    signerFiles
}

// signerFiles are the trust anchors: that of the package for vereinos,
// and for other publishers that of the administration and the keys
// entered in the browser (stored, <dir>/publishers; "" for none).
type signerFiles struct {
	vereinos, publishers, stored string
}

// newCatalogSource is the source for the package catalog pkg and the
// state directory state (both absolute).
func newCatalogSource(pkg, state, signers, publisherSigners string) catalogSource {
	files := signerFiles{vereinos: signers, publishers: publisherSigners}
	if state != "" {
		files.stored = publishersDir(state)
	}
	return catalogSource{dir: pkg, state: state, signers: files}
}

// String names the catalog of the package in messages.
func (c catalogSource) String() string { return c.dir }

// signedCatalogFile is vereinos-catalog.json of format 1.
type signedCatalogFile struct {
	Format    int                   `json:"format"`
	Publisher string                `json:"publisher"`
	Issued    string                `json:"issued"`
	Modules   []signedCatalogModule `json:"modules"`
}

// signedCatalogFile2 is a catalog of format 2: format 1 with an optional
// replacement key, and unknown fields ignored. replacement_key is kept
// raw so that null is told apart from a missing field.
type signedCatalogFile2 struct {
	signedCatalogFile
	ReplacementKey json.RawMessage `json:"replacement_key"`
}

type signedCatalogModule struct {
	ID       string          `json:"id"`
	Version  string          `json:"version"`
	Digest   string          `json:"digest"`
	Manifest json.RawMessage `json:"manifest"`
}

// signedCatalog is a signed catalog that passed every check. dir is
// the directory it was read from, "" for one not imported yet.
type signedCatalog struct {
	publisher, issued string
	issuedAt          time.Time
	fingerprint       string
	entries           []catalogEntry
	// tooNew are the entries left out because their manifest needs a
	// newer VereinOS.
	tooNew []TooNewModule
	// replacement is replacement_key ("ssh-ed25519 <base64>", "" without)
	// and replacementFingerprint its fingerprint.
	replacement, replacementFingerprint string
	dir                                 string
	// rotated is set by importSignedCatalog when the catalog was signed
	// with the replacement key announced before, which is the key of the
	// publisher from then on; oldFingerprint is that of the key before.
	rotated        bool
	oldFingerprint string
}

// errCatalogContent marks a signed catalog whose content is invalid; the
// text after it names at most a module ID, never other content.
var errCatalogContent = errors.New("invalid signed catalog")

func catalogContentError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errCatalogContent, fmt.Sprintf(format, args...))
}

// decodeSignedCatalog reads a catalog of format 1 strictly and one of
// format 2 with unknown fields ignored; the fields both know keep their
// types either way.
func decodeSignedCatalog(raw []byte) (signedCatalogFile2, error) {
	var head struct {
		Format json.RawMessage `json:"format"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&head); err != nil {
		return signedCatalogFile2{}, catalogContentError("not JSON of the expected form")
	}
	var f signedCatalogFile2
	dec := json.NewDecoder(bytes.NewReader(raw))
	switch string(head.Format) {
	case "1":
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f.signedCatalogFile); err != nil {
			return f, catalogContentError("not JSON of the expected form")
		}
	case "2":
		if err := checkNames2(raw); err != nil {
			return f, err
		}
		if err := dec.Decode(&f); err != nil {
			return f, catalogContentError("not JSON of the expected form")
		}
	default:
		return f, catalogContentError("format is not %d or %d", catalogFormat, catalogFormat2)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return f, catalogContentError("more than one JSON value")
	}
	return f, nil
}

// Field names of format 2 that encoding/json would match regardless of
// case.
var (
	catalogFields2 = []string{"format", "publisher", "issued", "modules", "replacement_key"}
	entryFields2   = []string{"id", "version", "digest", "manifest"}
)

// checkNames2 rejects a catalog of format 2 that names a field twice, at
// the top or in an entry, or that spells a known field in another case:
// encoding/json would take the last value and ignore case, while other
// readers (tools of publishers, encoding/json/v2) read the same signed
// file differently. Other errors are left to the decoding after it.
func checkNames2(raw []byte) error {
	top, err := objectFields(raw, catalogFields2)
	if err != nil || top == nil {
		return err
	}
	var entries []json.RawMessage
	if json.Unmarshal(top["modules"], &entries) != nil {
		return nil
	}
	for _, e := range entries {
		if _, err := objectFields(e, entryFields2); err != nil {
			return err
		}
	}
	return nil
}

// objectFields reads the JSON object raw name by name; nil without an
// object. A name seen twice or a name that equals one of known only when
// case is ignored is an error.
func objectFields(raw []byte, known []string) (map[string]json.RawMessage, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, nil
	}
	out := map[string]json.RawMessage{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, nil
		}
		name, _ := t.(string)
		if _, ok := out[name]; ok {
			return nil, catalogContentError("a field name is used twice")
		}
		for _, k := range known {
			if name != k && strings.EqualFold(name, k) {
				return nil, catalogContentError("a field name differs from %s only in case", k)
			}
		}
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, nil
		}
		out[name] = v
	}
	return out, nil
}

// parseSignedCatalog checks the content of a signed catalog of publisher.
// One invalid entry makes the whole catalog invalid; an entry whose
// manifest needs a newer VereinOS is left out alone, after its id,
// version and digest passed the checks.
func parseSignedCatalog(raw []byte, publisher string) (*signedCatalog, error) {
	f, err := decodeSignedCatalog(raw)
	if err != nil {
		return nil, err
	}
	switch {
	case f.Publisher != publisher:
		return nil, catalogContentError("publisher is not %s", publisher)
	case f.Modules == nil:
		return nil, catalogContentError("no modules list")
	case len(f.Modules) > maxCatalogEntries:
		return nil, catalogContentError("more than %d modules", maxCatalogEntries)
	}
	issued, err := parseIssued(f.Issued)
	if err != nil {
		return nil, err
	}
	c := &signedCatalog{publisher: f.Publisher, issued: f.Issued, issuedAt: issued}
	if f.ReplacementKey != nil {
		var key string
		if publisher == catalogPublisher {
			// vereinos changes keys through allowed_signers of the package.
			return nil, catalogContentError("replacement_key in the catalog of %s", catalogPublisher)
		}
		if err := json.Unmarshal(f.ReplacementKey, &key); err != nil || f.ReplacementKey[0] != '"' {
			return nil, catalogContentError("replacement_key is not ssh-ed25519 <base64>")
		}
		s, ok := publisherKeySigner(publisher, key)
		if !ok {
			return nil, catalogContentError("replacement_key is not ssh-ed25519 <base64>")
		}
		c.replacement, c.replacementFingerprint = key, ssh.FingerprintSHA256(s.Key)
	}
	seen := map[string]bool{}
	for i, e := range f.Modules {
		name := fmt.Sprintf("module %d", i+1)
		if manifest.ValidID(e.ID) {
			name = "module " + e.ID
		}
		switch {
		case !manifest.ValidID(e.ID):
			return nil, catalogContentError("%s: id is not a module ID", name)
		case seen[e.ID]:
			return nil, catalogContentError("%s: listed twice", name)
		case !manifest.ValidVersion(e.Version):
			return nil, catalogContentError("%s: version is not YYYY.M.N", name)
		case !digestPattern.MatchString(e.Digest):
			return nil, catalogContentError("%s: digest is not sha256:<64 hex digits>", name)
		case len(e.Manifest) > maxCatalogFile:
			return nil, catalogContentError("%s: manifest too large", name)
		}
		seen[e.ID] = true
		m, err := manifest.Parse(e.Manifest)
		if errors.Is(err, manifest.ErrContractTooNew) {
			if id, version, ok := manifest.Head(e.Manifest); !ok || id != e.ID || version != e.Version {
				return nil, catalogContentError("%s: manifest has another id or version", name)
			}
			c.tooNew = append(c.tooNew, TooNewModule{ID: e.ID, Version: e.Version, Publisher: publisher})
			continue
		}
		switch {
		case err != nil:
			return nil, catalogContentError("%s: invalid manifest", name)
		case m.ID != e.ID || m.Version != e.Version:
			return nil, catalogContentError("%s: manifest has another id or version", name)
		case checkDatabase(m) != nil:
			return nil, catalogContentError("%s: unusable database name", name)
		}
		c.entries = append(c.entries, catalogEntry{m: m, raw: slices.Clone([]byte(e.Manifest)),
			pin: &imagePin{Version: e.Version, Digest: e.Digest}, source: sourceSigned, publisher: publisher})
	}
	slices.SortFunc(c.entries, func(a, b catalogEntry) int { return strings.Compare(a.m.ID, b.m.ID) })
	return c, nil
}

// parseIssued reads issued: RFC 3339 in UTC.
func parseIssued(issued string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339, issued)
	if err != nil || !strings.HasSuffix(issued, "Z") {
		return time.Time{}, catalogContentError("issued is not RFC 3339 in UTC")
	}
	return t, nil
}

// logOnce remembers per subject the stamp a problem was last logged for.
// readCatalog runs on every request, so the same problem is logged again
// only after the files behind it change.
type logOnce struct {
	mu   sync.Mutex
	last map[string]string
}

// changed records stamp for key and reports whether it differs from the
// one recorded before.
func (o *logOnce) changed(key, stamp string) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if v, ok := o.last[key]; ok && v == stamp {
		return false
	}
	o.last[key] = stamp
	return true
}

var catalogLogs = &logOnce{last: map[string]string{}}

// stampOf describes the content of raw for logOnce.
func stampOf(raw ...[]byte) string {
	h := sha256.New()
	for _, r := range raw {
		fmt.Fprintf(h, "%d:", len(r))
		h.Write(r)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// filesStamp describes the files at paths (directories with what is in
// them, except the lock and temporary files) by name, size and time of
// change for logOnce.
func filesStamp(paths ...string) string {
	var b strings.Builder
	for _, root := range paths {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				fmt.Fprintf(&b, "%s missing\n", path)
				return nil
			}
			if path != root && (d.Name() == "lock" || strings.HasPrefix(d.Name(), ".")) {
				return nil
			}
			if fi, err := d.Info(); err == nil {
				fmt.Fprintf(&b, "%s %v %d %d\n", path, fi.Mode(), fi.Size(), fi.ModTime().UnixNano())
			}
			return nil
		})
	}
	return b.String()
}

// readSigners reads a trust anchor like a file of the package catalog
// (no symlink, owner, mode) with parse and logs the lines it leaves out,
// once per content of the file.
func readSigners(path string, parse func([]byte) ([]sshsig.Signer, []sshsig.Problem), log *slog.Logger) ([]sshsig.Signer, error) {
	raw, problem := readCatalogFile(path, sshsig.MaxSignersFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: allowed_signers: %s", sshsig.ErrSignature, problem)
	}
	signers, problems := parse(raw)
	if catalogLogs.changed("signers "+path, stampOf(raw)) {
		for _, p := range problems {
			log.Warn("allowed_signers: line left out", "file", path, "line", p.Line, "reason", p.Reason)
		}
	}
	return signers, nil
}

// peekPublisher reads only publisher from a catalog whose signature is not
// checked yet: it says which trust anchor, principal and namespace the
// signature must have. parseSignedCatalog reads the file strictly after
// the signature checked out.
func peekPublisher(raw []byte) (string, error) {
	var head struct {
		Publisher string `json:"publisher"`
	}
	if err := json.NewDecoder(bytes.NewReader(raw)).Decode(&head); err != nil {
		return "", catalogContentError("not JSON of the expected form")
	}
	if head.Publisher != catalogPublisher && !validPublisher(head.Publisher) {
		return "", catalogContentError("publisher is not %s or the name of a publisher", catalogPublisher)
	}
	return head.Publisher, nil
}

// verifySignedCatalog checks signature and content of a signed catalog:
// one of vereinos against the allowed_signers of the package (principal
// release@vereinos, namespace vereinos-catalog), one of another publisher
// p against that of the administration and the key entered for p in the
// browser (principal p, namespace vereinos-catalog-<p>). The signature
// covers the whole file, publisher included.
func verifySignedCatalog(files signerFiles, raw, sig []byte, log *slog.Logger) (*signedCatalog, error) {
	p, err := peekPublisher(raw)
	if err != nil {
		return nil, err
	}
	var allowed []sshsig.Signer
	if p == catalogPublisher {
		allowed, err = readSigners(files.vereinos, sshsig.ParseAllowedSigners, log)
	} else {
		allowed, err = publisherSignersOf(files, p, log)
	}
	if err != nil {
		return nil, err
	}
	return verifyCatalogBy(allowed, p, raw, sig)
}

// verifyCatalogBy checks the signature of the catalog raw of publisher p
// against allowed, then its content.
func verifyCatalogBy(allowed []sshsig.Signer, p string, raw, sig []byte) (*signedCatalog, error) {
	principal, namespace := catalogPrincipal, catalogNamespace
	if p != catalogPublisher {
		principal, namespace = p, publisherNamespace(p)
	}
	fp, err := sshsig.Verify(allowed, principal, namespace, raw, sig)
	if err != nil {
		return nil, err
	}
	c, err := parseSignedCatalog(raw, p)
	if err != nil {
		return nil, err
	}
	if c.replacementFingerprint == fp {
		return nil, catalogContentError("replacement_key is the key that signed the catalog")
	}
	c.fingerprint = fp
	return c, nil
}

// readSignedState reads current.json in dir: nil without one.
func readSignedState(dir string) (*signedCatalogState, time.Time, error) {
	path := filepath.Join(dir, signedStateName)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, time.Time{}, nil
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: directory unreadable", errCatalogContent)
	}
	if problem := catalogProblem(fi, true); problem != "" {
		return nil, time.Time{}, fmt.Errorf("%w: directory: %s", errCatalogContent, problem)
	}
	raw, problem := readCatalogFile(path, maxSignedState)
	if problem != "" {
		return nil, time.Time{}, fmt.Errorf("%w: %s", errCatalogContent, problem)
	}
	var st signedCatalogState
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&st); err != nil || !pairPattern.MatchString(st.Pair) {
		return nil, time.Time{}, fmt.Errorf("%w: %s is not of the expected form", errCatalogContent, signedStateName)
	}
	issued, err := parseIssued(st.Issued)
	if err != nil {
		return nil, time.Time{}, fmt.Errorf("%w: %s is not of the expected form", errCatalogContent, signedStateName)
	}
	return &st, issued, nil
}

// loadSignedCatalog reads the imported signed catalog of publisher in dir,
// the pair current.json names, and checks it again; nil without one.
func loadSignedCatalog(dir, publisher string, files signerFiles, log *slog.Logger) (*signedCatalog, error) {
	st, _, err := readSignedState(dir)
	if err != nil || st == nil {
		return nil, err
	}
	pair := filepath.Join(dir, st.Pair)
	fi, err := os.Lstat(pair)
	if err != nil {
		return nil, fmt.Errorf("%w: no %s", errCatalogContent, st.Pair)
	}
	if problem := catalogProblem(fi, true); problem != "" {
		return nil, fmt.Errorf("%w: %s: %s", errCatalogContent, st.Pair, problem)
	}
	raw, problem := readCatalogFile(filepath.Join(pair, signedCatalogName), maxSignedCatalog)
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", errCatalogContent, problem)
	}
	sig, problem := readCatalogFile(filepath.Join(pair, signedCatalogSigName), sshsig.MaxSignatureFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", sshsig.ErrSignature, problem)
	}
	c, err := verifySignedCatalog(files, raw, sig, log)
	if err != nil {
		return nil, err
	}
	if c.publisher != publisher {
		// A valid catalog of another publisher put into this directory.
		return nil, fmt.Errorf("%w: publisher is not %s", errCatalogContent, publisher)
	}
	if c.issued != st.Issued {
		return nil, fmt.Errorf("%w: issued differs from %s", errCatalogContent, signedStateName)
	}
	c.dir = dir
	return c, nil
}

// readSignedCatalog is the signed catalog of vereinos in src for
// readCatalog: nil without one, and nil (logged without content, once per
// state of the files) when it does not verify.
func readSignedCatalog(src catalogSource, log *slog.Logger) *signedCatalog {
	if src.state == "" {
		return nil
	}
	return loadLogged(src, catalogPublisher, src.signers.vereinos, log,
		"signed module catalog ignored; only the catalog of the package counts")
}

// readPublisherCatalogs are the signed catalogs of other publishers in
// src, sorted by publisher; one that does not verify is left out and
// logged like readSignedCatalog does.
func readPublisherCatalogs(src catalogSource, log *slog.Logger) []*signedCatalog {
	if src.state == "" {
		return nil
	}
	root := publisherCatalogsDir(src.state)
	fi, err := os.Lstat(root)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	problem := "unreadable"
	if err == nil {
		problem = catalogProblem(fi, true)
	}
	var entries []os.DirEntry
	if problem == "" {
		if entries, err = os.ReadDir(root); err != nil {
			problem = "unreadable"
		}
	}
	if catalogLogs.changed("catalogs "+root, problem) && problem != "" {
		log.Error("signed module catalogs of other publishers ignored", "problem", "directory catalogs: "+problem)
	}
	if problem != "" {
		return nil
	}
	var out []*signedCatalog
	for _, e := range entries {
		p := e.Name()
		if !validPublisher(p) {
			if catalogLogs.changed("catalogs entry "+filepath.Join(root, p), "invalid") {
				log.Warn("signed module catalogs: directory left out", "problem", "name is not a publisher")
			}
			continue
		}
		if c := loadLogged(src, p, src.signers.publishers, log,
			"signed module catalog of a publisher ignored; its installed modules get no updates"); c != nil {
			out = append(out, c)
		}
	}
	return out
}

// loadLogged loads the catalog of publisher p in src; a problem is logged
// with msg once per state of the files signers and the directory.
func loadLogged(src catalogSource, p, signers string, log *slog.Logger, msg string) *signedCatalog {
	dir := catalogDirOf(src.state, p)
	c, err := loadSignedCatalog(dir, p, src.signers, log)
	key := "catalog " + dir
	if err != nil {
		stamp := filesStamp(signers, dir)
		if p != catalogPublisher && src.signers.stored != "" {
			stamp += filesStamp(storedPublisherPath(src.signers.stored, p))
		}
		if catalogLogs.changed(key, err.Error()+"\n"+stamp) {
			log.Error(msg, "publisher", p, "problem", err.Error())
		}
		return nil
	}
	catalogLogs.changed(key, "")
	return c
}

// mergeCatalogs adds the entries of the signed catalog to those of the
// package, sorted by ID. Per ID a newer version in the signed catalog
// wins; the same version counts only with the same manifest and digest
// (an unpinned package entry takes the pin of the signed one); an older
// one never.
func mergeCatalogs(pkg []catalogEntry, signed *signedCatalog, log *slog.Logger) []catalogEntry {
	if signed == nil {
		return pkg
	}
	out := slices.Clone(pkg)
	for _, s := range signed.entries {
		i := slices.IndexFunc(out, func(e catalogEntry) bool { return e.m.ID == s.m.ID })
		if i < 0 {
			out = append(out, s)
			continue
		}
		p := out[i]
		c, err := compareVersions(p.m.Version, s.m.Version)
		switch {
		case err != nil:
			if mergeChanged(signed, p, s) {
				log.Warn("signed module catalog: entry left out", "module", s.m.ID, "problem", "version not comparable")
			}
		case c < 0:
			out[i] = s
		case c > 0:
			// The package is newer: it counts.
		case !sameManifest(p.raw, s.raw) || (p.pin != nil && p.pin.Digest != s.pin.Digest):
			if mergeChanged(signed, p, s) {
				log.Warn("signed module catalog: same version as the package with another manifest or digest; the package counts", "module", s.m.ID)
			}
		case p.pin == nil:
			out[i] = s
		}
	}
	slices.SortFunc(out, func(a, b catalogEntry) int { return strings.Compare(a.m.ID, b.m.ID) })
	return out
}

// installedFrom tells about module id whether it is installed and from
// which publisher (installedPublisher).
type installedFrom func(id string) (publisher string, installed bool, err error)

// installedPublisher reads state.json of module id in the state directory
// dir; without dir nothing is installed.
func installedPublisher(dir string) installedFrom {
	return func(id string) (string, bool, error) {
		if dir == "" {
			return "", false, nil
		}
		st, err := readState(moduleDir(dir, id))
		if err != nil || st == nil {
			return "", false, err
		}
		return st.publisherName(), true, nil
	}
}

// publisherOffer is an entry of the catalog of another publisher.
type publisherOffer struct {
	e catalogEntry
	c *signedCatalog
}

// mergePublishers adds the entries of the catalogs of other publishers to
// those of vereinos (package and signed catalog, after mergeCatalogs). An
// installed module counts only with the entry of the publisher in its
// state.json, so no publisher replaces a module of another. An ID not
// installed goes to vereinos if it offers it, and to nobody if only
// several other publishers do.
// reserved are further IDs of vereinos: those it offers only to a newer
// core.
func mergePublishers(entries []catalogEntry, reserved map[string]bool, others []*signedCatalog, installed installedFrom, log *slog.Logger) []catalogEntry {
	out := make([]catalogEntry, 0, len(entries))
	ours := maps.Clone(reserved)
	if ours == nil {
		ours = map[string]bool{}
	}
	for _, e := range entries {
		ours[e.m.ID] = true
		if p, ok, err := installed(e.m.ID); err == nil && ok && p != catalogPublisher {
			continue
		}
		out = append(out, e)
	}
	offers := map[string][]publisherOffer{}
	for _, c := range others {
		for _, e := range c.entries {
			offers[e.m.ID] = append(offers[e.m.ID], publisherOffer{e, c})
		}
	}
	for _, id := range slices.Sorted(maps.Keys(offers)) {
		list := offers[id]
		p, ok, err := installed(id)
		var keep *catalogEntry
		reason := ""
		switch {
		case err != nil:
			reason = "installed state unknown"
		case ok:
			reason = "installed from another publisher"
			if p == catalogPublisher {
				reason = "installed from vereinos"
			}
			for _, o := range list {
				if o.e.publisher == p {
					keep = &o.e
				}
			}
		case ours[id]:
			reason = "offered by vereinos"
		case len(list) > 1:
			reason = "ambiguous"
		default:
			keep = &list[0].e
		}
		if keep != nil {
			out = append(out, *keep)
		}
		for _, o := range list {
			if keep != nil && o.e.publisher == keep.publisher {
				continue
			}
			if catalogLogs.changed("publisher entry "+o.c.publisher+" "+id, reason+" "+o.c.issued+" "+o.c.fingerprint) {
				log.Warn("module catalog of a publisher: entry left out", "module", id, "publisher", o.c.publisher, "reason", reason)
			}
		}
	}
	slices.SortFunc(out, func(a, b catalogEntry) int { return strings.Compare(a.m.ID, b.m.ID) })
	return out
}

// mergeChanged reports whether the conflict between the package entry p
// and the signed entry s is new, so it is logged once per change of the
// package entry or of the imported catalog.
func mergeChanged(signed *signedCatalog, p, s catalogEntry) bool {
	digest := ""
	if p.pin != nil {
		digest = p.pin.Digest
	}
	return catalogLogs.changed("merge "+signed.dir+" "+s.m.ID,
		signed.issued+" "+signed.fingerprint+" "+digest+" "+stampOf(p.raw))
}

// sameManifest compares two manifests as JSON values: order of keys and
// white space do not count.
func sameManifest(a, b []byte) bool {
	va, ea := canonicalJSON(a)
	vb, eb := canonicalJSON(b)
	return ea == nil && eb == nil && reflect.DeepEqual(va, vb)
}

func canonicalJSON(raw []byte) (any, error) {
	var v any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// catalogCmd runs catalog import and catalog show.
func catalogCmd(args []string, env Env, log *slog.Logger) error {
	if len(args) == 0 {
		return usagef("catalog: import or show expected, e.g. vos-supervisor catalog import vereinos-catalog.json")
	}
	switch args[0] {
	case "import":
		return catalogImport(args[1:], env, log)
	case "show":
		return catalogShow(args[1:], env, log)
	case "-h", "--help", "help":
		return flag.ErrHelp
	}
	return usagef("catalog: unknown command %q; import or show expected", args[0])
}

// catalogImport checks a signed catalog and keeps it in <dir>/catalog
// (vereinos) or <dir>/catalogs/<publisher>, unless it is not newer than
// the one of the same publisher there.
func catalogImport(args []string, env Env, log *slog.Logger) (err error) {
	fs := newFlags("catalog import")
	files := signerFlags(fs)
	dirFlag := fs.String("dir", "", "state directory")
	paths, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(paths) != 1 {
		return usagef("catalog import: exactly one file expected, e.g. vos-supervisor catalog import vereinos-catalog.json (with vereinos-catalog.json.sig next to it)")
	}
	file := paths[0]
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	raw, err := readLimited(file, maxSignedCatalog)
	if err != nil {
		return usagef("catalog import: %v; nothing was changed", err)
	}
	sig, err := readLimited(file+".sig", sshsig.MaxSignatureFile)
	if err != nil {
		return usagef("catalog import: the signature %s.sig is missing or unreadable (%v); nothing was changed", file, err)
	}
	files.stored = publishersDir(dir)
	c, err := importSignedCatalog(dir, *files, raw, sig, env.Now(), log)
	var refused *importRefusal
	switch {
	case errors.As(err, &refused) && errors.Is(err, errNotNewer):
		return withCode(CodeNotNewer, usagef("catalog import: %v; nothing was changed", err))
	case errors.As(err, &refused):
		return usagef("catalog import: %v; nothing was changed", err)
	case err != nil:
		return err
	}
	fmt.Fprintln(env.Stdout, "Imported the signed module catalog:")
	printSignedCatalog(env.Stdout, c)
	if c.rotated {
		fmt.Fprintf(env.Stdout, "The key of %s changed from %s to the replacement key announced before; the old key no longer counts.\n", c.publisher, c.oldFingerprint)
	}
	return nil
}

// Kinds of importRefusal besides a catalog that does not verify.
var (
	errNotNewer    = errors.New("not newer")
	errIssuedAhead = errors.New("issued ahead")
)

// importRefusal is a catalog importSignedCatalog refused before changing
// anything; kind is errNotNewer, errIssuedAhead or the error of
// verifySignedCatalog.
type importRefusal struct {
	kind error
	msg  string
}

func (e *importRefusal) Error() string { return e.msg }
func (e *importRefusal) Unwrap() error { return e.kind }

// importSignedCatalog checks a signed catalog and keeps it in
// <dir>/catalog (vereinos) or <dir>/catalogs/<publisher>, unless it is not
// newer than the one of the same publisher there: catalog import and POST
// /v1/catalogs/{p}. For a publisher entered in the browser it remembers an
// announced replacement key and changes to it (checkCatalogKeys). A
// refused catalog is an *importRefusal; nothing is changed then.
func importSignedCatalog(dir string, files signerFiles, raw, sig []byte, now time.Time, log *slog.Logger) (_ *signedCatalog, err error) {
	c, _, err := checkCatalogKeys(files, raw, sig, log)
	if errors.Is(err, errReplacementFile) {
		return nil, err
	}
	if err != nil {
		return nil, &importRefusal{kind: err, msg: err.Error()}
	}
	if now := now.UTC(); c.issuedAt.After(now.Add(maxIssuedAhead)) {
		return nil, &importRefusal{kind: errIssuedAhead, msg: fmt.Sprintf("the catalog was issued %s, more than a day after the clock of this system (%s)", c.issued, now.Format(time.RFC3339))}
	}

	sdir := catalogDirOf(dir, c.publisher)
	dirs := []string{dir, sdir}
	if c.publisher != catalogPublisher {
		dirs = []string{dir, publisherCatalogsDir(dir), sdir}
	}
	for _, d := range dirs {
		if err := ensurePrivateDir(d); err != nil {
			return nil, err
		}
	}
	unlock, err := lock(sdir)
	if err != nil {
		return nil, err
	}
	defer releaseLock(unlock, &err)
	// Again under the lock: another import may have changed the key files
	// of the publisher since.
	c, plan, err := checkCatalogKeys(files, raw, sig, log)
	if errors.Is(err, errReplacementFile) {
		return nil, err
	}
	if err != nil {
		return nil, &importRefusal{kind: err, msg: err.Error()}
	}
	// current.json keeps the highest issued even when the catalog it
	// names no longer verifies, so that never lets an older one in.
	prev, prevIssued, err := readSignedState(sdir)
	if err != nil {
		return nil, fmt.Errorf("catalog import: %w; remove %s to start over; nothing was changed", err, sdir)
	}
	if prev != nil {
		if !c.issuedAt.After(prevIssued) {
			return nil, &importRefusal{kind: errNotNewer, msg: fmt.Sprintf("the catalog was issued %s, not after the one imported before (%s)", c.issued, prev.Issued)}
		}
		if _, oerr := loadSignedCatalog(sdir, c.publisher, files, log); oerr != nil && !c.rotated {
			log.Warn("the signed catalog imported before does not verify; it is replaced", "problem", oerr.Error())
		}
	}
	if err := applyKeyPlan(files.stored, c.publisher, plan); err != nil {
		return nil, fmt.Errorf("catalog import: the key files of %s: %w", c.publisher, err)
	}
	if c.rotated {
		log.Warn("publisher key changed to the replacement key announced before", "publisher", c.publisher, "old_key", c.oldFingerprint, "key", c.fingerprint)
	}
	if plan.remember != "" && !plan.rotate {
		log.Info("replacement key of a publisher remembered", "publisher", c.publisher, "key", c.replacementFingerprint)
	}
	if err := storeSignedCatalog(sdir, prev, c, raw, sig); err != nil {
		return nil, fmt.Errorf("catalog import: %w", err)
	}
	log.Info("signed module catalog imported", "publisher", c.publisher, "issued", c.issued, "key", c.fingerprint, "modules", len(c.entries), "too_new", len(c.tooNew))
	return c, nil
}

// signerFlags adds --signers and --publisher-signers to fs.
func signerFlags(fs *flag.FlagSet) *signerFiles {
	var f signerFiles
	fs.StringVar(&f.vereinos, "signers", DefaultSigners, "allowed_signers file of the signed catalog of vereinos")
	fs.StringVar(&f.publishers, "publisher-signers", DefaultPublisherSigners, "allowed_signers file of the catalogs of other publishers")
	return &f
}

// storeSignedCatalog writes raw and sig into a new pair directory and
// then names it in current.json, so readers see the old pair or the new
// one, never a mix. It keeps the pair of prev for readers that are still
// on it and removes older ones.
func storeSignedCatalog(sdir string, prev *signedCatalogState, c *signedCatalog, raw, sig []byte) (err error) {
	pair, err := os.MkdirTemp(sdir, pairPrefix)
	if err != nil {
		return err
	}
	defer func() {
		if err != nil {
			_ = os.RemoveAll(pair)
		}
	}()
	if err := writeFileAtomic(filepath.Join(pair, signedCatalogName), raw); err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(pair, signedCatalogSigName), sig); err != nil {
		return err
	}
	st, err := json.Marshal(signedCatalogState{Pair: filepath.Base(pair), Issued: c.issued})
	if err != nil {
		return err
	}
	if err := writeFileAtomic(filepath.Join(sdir, signedStateName), append(st, '\n')); err != nil {
		return err
	}
	entries, rerr := os.ReadDir(sdir)
	if rerr != nil {
		return nil
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, pairPrefix) && name != filepath.Base(pair) && (prev == nil || name != prev.Pair) {
			_ = os.RemoveAll(filepath.Join(sdir, name))
		}
	}
	return nil
}

// catalogShow prints the imported signed catalogs, or only that of the
// publisher named, after checking them again.
func catalogShow(args []string, env Env, log *slog.Logger) error {
	fs := newFlags("catalog show")
	files := signerFlags(fs)
	dirFlag := fs.String("dir", "", "state directory")
	rest, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 1 {
		return usagef("catalog show: at most one publisher expected, e.g. vos-supervisor catalog show acme")
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	files.stored = publishersDir(dir)
	publishers := []string{catalogPublisher}
	if len(rest) == 1 {
		if p := rest[0]; p != catalogPublisher && !validPublisher(p) {
			return usagef("catalog show: %q is not vereinos or the name of a publisher", p)
		}
		publishers = rest
	} else if entries, err := os.ReadDir(publisherCatalogsDir(dir)); err == nil {
		for _, e := range entries {
			if validPublisher(e.Name()) {
				publishers = append(publishers, e.Name())
			}
		}
	}
	var problems []string
	printed := false
	for _, p := range publishers {
		c, err := loadSignedCatalog(catalogDirOf(dir, p), p, *files, log)
		if err != nil {
			reason := "only the catalog of the package counts"
			if p != catalogPublisher {
				reason = "it is ignored, its installed modules get no updates"
			}
			problems = append(problems, fmt.Sprintf("the catalog of %s: %v; %s", p, err, reason))
			continue
		}
		if printed {
			fmt.Fprintln(env.Stdout)
		}
		printed = true
		switch {
		case c == nil && p == catalogPublisher:
			fmt.Fprintln(env.Stdout, "No signed module catalog of vereinos imported; only the catalog of the package counts.")
		case c == nil:
			fmt.Fprintf(env.Stdout, "No signed module catalog of %s imported.\n", p)
		default:
			printSignedCatalog(env.Stdout, c)
		}
	}
	if problems != nil {
		return usagef("catalog show: %s", strings.Join(problems, "; "))
	}
	return nil
}

func printSignedCatalog(w io.Writer, c *signedCatalog) {
	fmt.Fprintf(w, "Publisher: %s\n", publisherLabel(c.publisher))
	fmt.Fprintf(w, "Issued:    %s\nKey:       %s\n", c.issued, c.fingerprint)
	if c.replacementFingerprint != "" {
		fmt.Fprintf(w, "Replacement key: %s\n", c.replacementFingerprint)
	}
	if len(c.entries) == 0 {
		fmt.Fprintln(w, "Modules:   none")
	} else {
		fmt.Fprintln(w, "Modules:")
		for _, e := range c.entries {
			fmt.Fprintf(w, "  %s %s\n", e.m.ID, e.m.Version)
		}
	}
	if len(c.tooNew) > 0 {
		fmt.Fprintln(w, "Skipped, need a newer VereinOS:")
		for _, m := range c.tooNew {
			fmt.Fprintf(w, "  %s %s\n", m.ID, m.Version)
		}
	}
}

// readLimited reads a file of at most limit bytes.
func readLimited(path string, limit int64) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("%s is larger than %d bytes", path, limit)
	}
	return raw, nil
}
