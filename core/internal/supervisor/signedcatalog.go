package supervisor

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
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

	sourcePackage = "package"
	sourceSigned  = "signed"
)

// signedCatalogDir is where catalog import keeps the signed catalog.
func signedCatalogDir(dir string) string { return filepath.Join(dir, "catalog") }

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

// signedCatalog is a signed catalog that passed every check.
type signedCatalog struct {
	publisher, issued string
	issuedAt          time.Time
	fingerprint       string
	entries           []catalogEntry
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
	issued, err := time.Parse(time.RFC3339, f.Issued)
	if err != nil || !strings.HasSuffix(f.Issued, "Z") {
		return nil, catalogContentError("issued is not RFC 3339 in UTC")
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

// readSigners reads the trust anchor like a file of the package catalog
// (no symlink, owner, mode) and logs the lines it leaves out.
func readSigners(path string, log *slog.Logger) ([]allowedSigner, error) {
	raw, problem := readCatalogFile(path, maxSignersFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: allowed_signers: %s", errSignature, problem)
	}
	signers, problems := parseAllowedSigners(raw)
	for _, p := range problems {
		log.Warn("allowed_signers: line left out", "file", path, "line", p.line, "reason", p.reason)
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

// loadSignedCatalog reads the imported signed catalog in dir and checks
// it again; nil without one.
func loadSignedCatalog(dir, signers string, log *slog.Logger) (*signedCatalog, error) {
	path := filepath.Join(dir, signedCatalogName)
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	fi, err := os.Lstat(dir)
	if err != nil {
		return nil, fmt.Errorf("%w: directory unreadable", errCatalogContent)
	}
	if problem := catalogProblem(fi, true); problem != "" {
		return nil, fmt.Errorf("%w: directory: %s", errCatalogContent, problem)
	}
	raw, problem := readCatalogFile(path, maxSignedCatalog)
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", errCatalogContent, problem)
	}
	sig, problem := readCatalogFile(filepath.Join(dir, signedCatalogSigName), maxSignatureFile)
	if problem != "" {
		return nil, fmt.Errorf("%w: %s", errSignature, problem)
	}
	return verifySignedCatalog(signers, raw, sig, log)
}

// readSignedCatalog is the signed catalog of src for readCatalog: nil
// without one, and nil (logged without content) when it does not verify.
func readSignedCatalog(src catalogSource, log *slog.Logger) *signedCatalog {
	if src.signed == "" {
		return nil
	}
	c, err := loadSignedCatalog(src.signed, src.signers, log)
	if err != nil {
		log.Error("signed module catalog ignored; only the catalog of the package counts", "problem", err.Error())
		return nil
	}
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
			log.Warn("signed module catalog: entry left out", "module", s.m.ID, "problem", "version not comparable")
		case c < 0:
			out[i] = s
		case c > 0:
			// The package is newer: it counts.
		case !sameManifest(p.raw, s.raw) || (p.pin != nil && p.pin.Digest != s.pin.Digest):
			log.Warn("signed module catalog: same version as the package with another manifest or digest; the package counts", "module", s.m.ID)
		case p.pin == nil:
			out[i] = s
		}
	}
	slices.SortFunc(out, func(a, b catalogEntry) int { return strings.Compare(a.m.ID, b.m.ID) })
	return out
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
	old, oerr := loadSignedCatalog(sdir, *signers, log)
	if oerr != nil {
		log.Warn("the signed catalog imported before does not verify; it is replaced", "problem", oerr.Error())
	}
	if old != nil && !c.issuedAt.After(old.issuedAt) {
		return withCode(CodeNotNewer, usagef("catalog import: the catalog was issued %s, not after the one imported before (%s); nothing was changed", c.issued, old.issued))
	}
	// The signature last: until both are in place, the pair does not
	// verify and only the catalog of the package counts.
	if err := writeFileAtomic(filepath.Join(sdir, signedCatalogName), raw); err != nil {
		return fmt.Errorf("catalog import: %w", err)
	}
	if err := writeFileAtomic(filepath.Join(sdir, signedCatalogSigName), sig); err != nil {
		return fmt.Errorf("catalog import: %w", err)
	}
	log.Info("signed module catalog imported", "publisher", c.publisher, "issued", c.issued, "key", c.fingerprint, "modules", len(c.entries))
	fmt.Fprintln(env.Stdout, "Imported the signed module catalog:")
	printSignedCatalog(env.Stdout, c)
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
