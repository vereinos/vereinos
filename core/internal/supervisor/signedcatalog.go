package supervisor

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// DefaultSigners is the trust anchor of the signed catalog: the
// allowed_signers file of the package, owned by root.
const DefaultSigners = "/usr/share/vereinos/allowed_signers"

// The signed module catalog (docs/supervisor.md, "Signierter Katalog").
const (
	catalogPrincipal = "release@vereinos"
	catalogNamespace = "vereinos-catalog"
	catalogPublisher = "vereinos"
	catalogFormat    = 1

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

// signedCatalogDir is where catalog import keeps the signed catalog.
func signedCatalogDir(dir string) string { return filepath.Join(dir, "catalog") }

// pairPattern matches the names os.MkdirTemp gives pair directories.
var pairPattern = regexp.MustCompile(`^pair-[0-9]{1,20}$`)

// signedCatalogState is current.json in the signed catalog directory.
type signedCatalogState struct {
	Pair   string `json:"pair"`
	Issued string `json:"issued"`
}

// catalogSource names everything readCatalog reads: the catalog of the
// package, the directory of the imported signed catalog and the
// allowed_signers file that must have signed it. signed "" means no
// signed catalog.
type catalogSource struct {
	dir, signed, signers string
}

// newCatalogSource is the source for the package catalog pkg and the
// state directory state (both absolute).
func newCatalogSource(pkg, state, signers string) catalogSource {
	return catalogSource{dir: pkg, signed: signedCatalogDir(state), signers: signers}
}

// String names the catalog of the package in messages.
func (c catalogSource) String() string { return c.dir }

// signedCatalogFile is vereinos-catalog.json.
type signedCatalogFile struct {
	Format    int                   `json:"format"`
	Publisher string                `json:"publisher"`
	Issued    string                `json:"issued"`
	Modules   []signedCatalogModule `json:"modules"`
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
	dir               string
}

// errCatalogContent marks a signed catalog whose content is invalid; the
// text after it names at most a module ID, never other content.
var errCatalogContent = errors.New("invalid signed catalog")

func catalogContentError(format string, args ...any) error {
	return fmt.Errorf("%w: %s", errCatalogContent, fmt.Sprintf(format, args...))
}

// parseSignedCatalog checks the content of a signed catalog. One invalid
// entry makes the whole catalog invalid.
func parseSignedCatalog(raw []byte) (*signedCatalog, error) {
	var f signedCatalogFile
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return nil, catalogContentError("not JSON of the expected form")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, catalogContentError("more than one JSON value")
	}
	switch {
	case f.Format != catalogFormat:
		return nil, catalogContentError("format is not %d", catalogFormat)
	case f.Publisher != catalogPublisher:
		return nil, catalogContentError("publisher is not %s", catalogPublisher)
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
		case !digestPattern.MatchString(e.Digest):
			return nil, catalogContentError("%s: digest is not sha256:<64 hex digits>", name)
		case len(e.Manifest) > maxCatalogFile:
			return nil, catalogContentError("%s: manifest too large", name)
		}
		seen[e.ID] = true
		m, err := manifest.Parse(e.Manifest)
		switch {
		case err != nil:
			return nil, catalogContentError("%s: invalid manifest", name)
		case m.ID != e.ID || m.Version != e.Version:
			return nil, catalogContentError("%s: manifest has another id or version", name)
		case checkDatabase(m) != nil:
			return nil, catalogContentError("%s: unusable database name", name)
		}
		c.entries = append(c.entries, catalogEntry{m: m, raw: slices.Clone([]byte(e.Manifest)),
			pin: &imagePin{Version: e.Version, Digest: e.Digest}, source: sourceSigned})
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

// readSigners reads the trust anchor like a file of the package catalog
// (no symlink, owner, mode) and logs the lines it leaves out, once per
// content of the file.
func readSigners(path string, log *slog.Logger) ([]allowedSigner, error) {
	raw, problem := readCatalogFile(path, maxSignersFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: allowed_signers: %s", errSignature, problem)
	}
	signers, problems := parseAllowedSigners(raw)
	if catalogLogs.changed("signers "+path, stampOf(raw)) {
		for _, p := range problems {
			log.Warn("allowed_signers: line left out", "file", path, "line", p.line, "reason", p.reason)
		}
	}
	return signers, nil
}

// verifySignedCatalog checks signature and content of a signed catalog
// against the trust anchor signers.
func verifySignedCatalog(signers string, raw, sig []byte, log *slog.Logger) (*signedCatalog, error) {
	allowed, err := readSigners(signers, log)
	if err != nil {
		return nil, err
	}
	fp, err := verifySSHSig(allowed, catalogPrincipal, catalogNamespace, raw, sig)
	if err != nil {
		return nil, err
	}
	c, err := parseSignedCatalog(raw)
	if err != nil {
		return nil, err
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

// loadSignedCatalog reads the imported signed catalog in dir, the pair
// current.json names, and checks it again; nil without one.
func loadSignedCatalog(dir, signers string, log *slog.Logger) (*signedCatalog, error) {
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
	sig, problem := readCatalogFile(filepath.Join(pair, signedCatalogSigName), maxSignatureFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", errSignature, problem)
	}
	c, err := verifySignedCatalog(signers, raw, sig, log)
	if err != nil {
		return nil, err
	}
	if c.issued != st.Issued {
		return nil, fmt.Errorf("%w: issued differs from %s", errCatalogContent, signedStateName)
	}
	c.dir = dir
	return c, nil
}

// readSignedCatalog is the signed catalog of src for readCatalog: nil
// without one, and nil (logged without content, once per state of the
// files) when it does not verify.
func readSignedCatalog(src catalogSource, log *slog.Logger) *signedCatalog {
	if src.signed == "" {
		return nil
	}
	c, err := loadSignedCatalog(src.signed, src.signers, log)
	key := "catalog " + src.signed
	if err != nil {
		if catalogLogs.changed(key, err.Error()+"\n"+filesStamp(src.signers, src.signed)) {
			log.Error("signed module catalog ignored; only the catalog of the package counts", "problem", err.Error())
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

// catalogImport checks a signed catalog and keeps it in <dir>/catalog,
// unless it is not newer than the one there.
func catalogImport(args []string, env Env, log *slog.Logger) (err error) {
	fs := newFlags("catalog import")
	signers := fs.String("signers", DefaultSigners, "allowed_signers file")
	dirFlag := fs.String("dir", "", "state directory")
	files, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(files) != 1 {
		return usagef("catalog import: exactly one file expected, e.g. vos-supervisor catalog import vereinos-catalog.json (with vereinos-catalog.json.sig next to it)")
	}
	file := files[0]
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	raw, err := readLimited(file, maxSignedCatalog)
	if err != nil {
		return usagef("catalog import: %v; nothing was changed", err)
	}
	sig, err := readLimited(file+".sig", maxSignatureFile)
	if err != nil {
		return usagef("catalog import: the signature %s.sig is missing or unreadable (%v); nothing was changed", file, err)
	}
	c, err := verifySignedCatalog(*signers, raw, sig, log)
	if err != nil {
		return usagef("catalog import: %v; nothing was changed", err)
	}
	if now := env.Now().UTC(); c.issuedAt.After(now.Add(maxIssuedAhead)) {
		return usagef("catalog import: the catalog was issued %s, more than a day after the clock of this system (%s); nothing was changed", c.issued, now.Format(time.RFC3339))
	}

	if err := ensurePrivateDir(dir); err != nil {
		return err
	}
	sdir := signedCatalogDir(dir)
	if err := ensurePrivateDir(sdir); err != nil {
		return err
	}
	unlock, err := lock(sdir)
	if err != nil {
		return err
	}
	defer releaseLock(unlock, &err)
	// current.json keeps the highest issued even when the catalog it
	// names no longer verifies, so that never lets an older one in.
	prev, prevIssued, err := readSignedState(sdir)
	if err != nil {
		return fmt.Errorf("catalog import: %w; remove %s to start over; nothing was changed", err, sdir)
	}
	if prev != nil {
		if !c.issuedAt.After(prevIssued) {
			return withCode(CodeNotNewer, usagef("catalog import: the catalog was issued %s, not after the one imported before (%s); nothing was changed", c.issued, prev.Issued))
		}
		if _, oerr := loadSignedCatalog(sdir, *signers, log); oerr != nil {
			log.Warn("the signed catalog imported before does not verify; it is replaced", "problem", oerr.Error())
		}
	}
	if err := storeSignedCatalog(sdir, prev, c, raw, sig); err != nil {
		return fmt.Errorf("catalog import: %w", err)
	}
	log.Info("signed module catalog imported", "publisher", c.publisher, "issued", c.issued, "key", c.fingerprint, "modules", len(c.entries))
	fmt.Fprintln(env.Stdout, "Imported the signed module catalog:")
	printSignedCatalog(env.Stdout, c)
	return nil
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

// catalogShow prints the imported signed catalog after checking it again.
func catalogShow(args []string, env Env, log *slog.Logger) error {
	fs := newFlags("catalog show")
	signers := fs.String("signers", DefaultSigners, "allowed_signers file")
	dirFlag := fs.String("dir", "", "state directory")
	if err := parseFlags(fs, args); err != nil {
		return err
	}
	dir, err := stateDir(*dirFlag, env)
	if err != nil {
		return err
	}
	c, err := loadSignedCatalog(signedCatalogDir(dir), *signers, log)
	if err != nil {
		return usagef("catalog show: %v; only the catalog of the package counts", err)
	}
	if c == nil {
		fmt.Fprintln(env.Stdout, "No signed module catalog imported; only the catalog of the package counts.")
		return nil
	}
	printSignedCatalog(env.Stdout, c)
	return nil
}

func printSignedCatalog(w io.Writer, c *signedCatalog) {
	fmt.Fprintf(w, "Publisher: %s\nIssued:    %s\nKey:       %s\n", c.publisher, c.issued, c.fingerprint)
	if len(c.entries) == 0 {
		fmt.Fprintln(w, "Modules:   none")
		return
	}
	fmt.Fprintln(w, "Modules:")
	for _, e := range c.entries {
		fmt.Fprintf(w, "  %s %s\n", e.m.ID, e.m.Version)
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
