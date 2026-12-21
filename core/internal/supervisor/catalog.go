package supervisor

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"vereinos.org/vereinos/core/internal/manifest"
)

// DefaultCatalog is where the package installs the module catalog:
// <catalog>/<id>/module.json, owned by root.
const DefaultCatalog = "/usr/share/vereinos/catalog"

// Limits of the catalog.
const (
	maxCatalogFile    = 64 << 10
	maxPinFile        = 4 << 10
	maxCatalogEntries = 200
)

// pinName is the file next to module.json that pins the module's image
// to the digest of its multi-arch index; the package writes it from
// packaging/module-images.json.
const pinName = "image.json"

// imagePin is the content of image.json.
type imagePin struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// catalogEntry is a module of the catalog that passed every check.
type catalogEntry struct {
	m   *manifest.Manifest
	raw []byte
	// path is the module.json, only for the log and the sign-in hint.
	path string
	// pin is the image.json of the entry; nil without one (only
	// installable with --no-pull).
	pin *imagePin
	// source is sourcePackage or sourceSigned (path is "" then).
	source string
	// publisher is vereinos for the package and its signed catalog, else
	// the publisher of the signed catalog; "" counts as vereinos.
	publisher string
}

// publisherName is the publisher of e.
func (e catalogEntry) publisherName() string { return cmp.Or(e.publisher, catalogPublisher) }

// publisherLabel names publisher p for people, saying so when it is not
// VereinOS.
func publisherLabel(p string) string {
	if p == catalogPublisher {
		return p
	}
	return p + " (not published by VereinOS)"
}

// CatalogModule is what GET /v1/catalog tells about a module of the
// catalog: its image only by name (never a digest), never a path.
type CatalogModule struct {
	ID       string            `json:"id"`
	Name     map[string]string `json:"name"`
	Version  string            `json:"version"`
	Database string            `json:"database"`
	Egress   bool              `json:"egress"`
	Ingress  bool              `json:"ingress"`
	// Image is the image name of the manifest, without tag or digest.
	Image string `json:"image"`
	// IngressPath is ingress.path of the manifest; "" without surface.
	IngressPath string           `json:"ingress_path"`
	Resources   CatalogResources `json:"resources"`
	Permissions []string         `json:"permissions"`
	Installed   bool             `json:"installed"`
	// Publisher is vereinos or the publisher of the signed catalog the
	// entry comes from (mergePublishers decides which one counts).
	Publisher string `json:"publisher"`
	// ManifestSHA256 is manifestSHA256 of the entry: install and update
	// name it, so they run with exactly the manifest shown.
	ManifestSHA256 string `json:"manifest_sha256"`
	// InstalledVersion is "" without installation.
	InstalledVersion string `json:"installed_version"`
	// UpdateAvailable: installed, the catalog has a newer version, and
	// its image is pinned (or serve runs with --no-pull).
	UpdateAvailable bool `json:"update_available"`
	// Consent lists what the catalog version changes that needs the
	// consent of the administration (consentChanges); [] without
	// installation.
	Consent []string `json:"consent"`
	// Unsupported lists what the catalog version changes that no update
	// can do (unsupportedChanges); [] without installation.
	Unsupported []string `json:"unsupported"`
	// Previous describes the installed version from its stored
	// module.json; nil exactly without installation.
	Previous *CatalogPrevious `json:"previous"`
	// RoleHints are the suggested roles of the catalog version
	// (provides.role_hints) with the names of their rights; [] without.
	RoleHints []CatalogRoleHint `json:"role_hints"`
	// GuestRights are provides.guest_rights of the catalog version; [] without.
	GuestRights []string `json:"guest_rights"`
	// GuestRightNames are the names of the guest rights from
	// provides.right_names (a right without a name is missing there).
	GuestRightNames map[string]map[string]string `json:"guest_right_names"`
	// Ledger are the kinds of provides.ledger of the catalog version in
	// their order; [] without.
	Ledger []CatalogLedgerKind `json:"ledger"`
	// BrowserOrigins are browser_origins of the catalog version; [] without.
	BrowserOrigins []string `json:"browser_origins"`
	// Contract is the module contract of the catalog version (1 without
	// the field) and Capabilities its capabilities; [] without. The core
	// asks the administration before it allows one.
	Contract     int      `json:"contract"`
	Capabilities []string `json:"capabilities"`
}

// CatalogLedgerKind is a kind of provides.ledger: the booking
// suggestions the module offers the cash book, and whether they are
// single items of a person.
type CatalogLedgerKind struct {
	Kind     string            `json:"kind"`
	Name     map[string]string `json:"name"`
	Personal bool              `json:"personal"`
}

// ledgerKinds returns the kinds of provides.ledger of m for the catalog.
func ledgerKinds(m *manifest.Manifest) []CatalogLedgerKind {
	out := []CatalogLedgerKind{}
	if m.Provides.Ledger == nil {
		return out
	}
	for _, k := range m.Provides.Ledger.Kinds {
		out = append(out, CatalogLedgerKind{Kind: k.Kind, Name: k.Name, Personal: k.Personal != nil && *k.Personal})
	}
	return out
}

// guestRights returns the guest rights of m and their names for the
// catalog.
func guestRights(m *manifest.Manifest) ([]string, map[string]map[string]string) {
	names := map[string]map[string]string{}
	for _, r := range m.Provides.GuestRights {
		if n, ok := m.Provides.RightNames[r]; ok {
			names[r] = n
		}
	}
	return nonNil(m.Provides.GuestRights), names
}

// CatalogRoleHint is a suggested role of a catalog entry: its ID, name
// and rights, and the names of these rights from provides.right_names
// (a right without a name is missing there).
type CatalogRoleHint struct {
	Role       string                       `json:"role"`
	Name       map[string]string            `json:"name"`
	Rights     []string                     `json:"rights"`
	RightNames map[string]map[string]string `json:"right_names"`
}

// roleHints returns the suggested roles of m for the catalog.
func roleHints(m *manifest.Manifest) []CatalogRoleHint {
	out := make([]CatalogRoleHint, 0, len(m.Provides.RoleHints))
	for _, h := range m.Provides.RoleHints {
		names := map[string]map[string]string{}
		for _, r := range h.Rights {
			if n, ok := m.Provides.RightNames[r]; ok {
				names[r] = n
			}
		}
		out = append(out, CatalogRoleHint{Role: h.Role, Name: h.Name, Rights: h.Rights, RightNames: names})
	}
	return out
}

// CatalogPrevious is the installed version of a module as GET
// /v1/catalog shows it next to the catalog version. If the stored
// module.json cannot be read, only Version is known (from state.json)
// and no update is offered.
type CatalogPrevious struct {
	Version     string   `json:"version"`
	Image       string   `json:"image"`
	Egress      bool     `json:"egress"`
	IngressPath string   `json:"ingress_path"`
	Permissions []string `json:"permissions"`
	// GuestRights are provides.guest_rights of the installed version; []
	// without, and when the stored module.json cannot be read.
	GuestRights []string `json:"guest_rights"`
	// Ledger are the kinds of provides.ledger of the installed version;
	// [] without, and when the stored module.json cannot be read.
	Ledger []CatalogLedgerKind `json:"ledger"`
	// BrowserOrigins are browser_origins of the installed version; []
	// without, and when the stored module.json cannot be read.
	BrowserOrigins []string `json:"browser_origins"`
	// Contract and Capabilities of the installed version; 0 and [] when
	// the stored module.json cannot be read.
	Contract     int      `json:"contract"`
	Capabilities []string `json:"capabilities"`
}

// CatalogResources are the limits from the manifest.
type CatalogResources struct {
	MemoryMB int     `json:"memory_mb"`
	CPU      float64 `json:"cpu"`
}

// TooNewModule is an entry of a catalog whose manifest needs a newer
// contract than this core knows (manifest.ErrContractTooNew): it is left
// out alone, and GET /v1/catalog names it under "too_new", without its
// manifest.
type TooNewModule struct {
	ID        string `json:"id"`
	Version   string `json:"version"`
	Publisher string `json:"publisher"`
}

// problemContract is the problem of a package entry whose manifest needs
// a newer VereinOS.
const problemContract = "contract"

// readCatalog reads the catalog of the package and the signed catalogs of
// src anew, checks the signatures again and merges them (mergeCatalogs,
// mergePublishers).
func readCatalog(src catalogSource, log *slog.Logger) []catalogEntry {
	entries, _ := readCatalogAll(src, log)
	return entries
}

// readCatalogAll is readCatalog that also returns the entries left out
// because they need a newer VereinOS, sorted and without duplicates.
func readCatalogAll(src catalogSource, log *slog.Logger) ([]catalogEntry, []TooNewModule) {
	pkg, tooNew := readPackageCatalogAll(src.dir, log)
	signed := readSignedCatalog(src, log)
	others := readPublisherCatalogs(src, log)
	for _, c := range append([]*signedCatalog{signed}, others...) {
		if c == nil {
			continue
		}
		for _, m := range c.tooNew {
			if catalogLogs.changed("too new "+c.dir+" "+m.ID, c.issued+" "+c.fingerprint) {
				log.Info("signed module catalog: entry left out", "module", m.ID, "publisher", c.publisher, "problem", problemContract)
			}
		}
		tooNew = append(tooNew, c.tooNew...)
	}
	installed := installedPublisher(src.state)
	ours := mergeCatalogs(pkg, signed, log)
	// An ID vereinos offers only to a newer core stays reserved for it,
	// so no other publisher takes it before the core is updated.
	reserved := map[string]bool{}
	for _, m := range tooNew {
		if m.Publisher == catalogPublisher {
			reserved[m.ID] = true
		}
	}
	for _, e := range ours {
		reserved[e.m.ID] = true
	}
	// Entries of other publishers follow the rule of mergePublishers, so
	// none shows up under an ID of vereinos or of another publisher.
	tooNew = slices.DeleteFunc(tooNew, func(m TooNewModule) bool {
		if m.Publisher == catalogPublisher {
			return false
		}
		p, ok, err := installed(m.ID)
		switch {
		case err != nil:
			return true
		case ok:
			return p != m.Publisher
		}
		return reserved[m.ID]
	})
	slices.SortFunc(tooNew, func(a, b TooNewModule) int {
		return cmp.Or(strings.Compare(a.ID, b.ID), strings.Compare(a.Version, b.Version), strings.Compare(a.Publisher, b.Publisher))
	})
	tooNew = slices.Compact(tooNew)
	if tooNew == nil {
		tooNew = []TooNewModule{}
	}
	return mergePublishers(ours, reserved, others, installed, log), tooNew
}

// readPackageCatalog reads the catalog in dir anew, sorted by ID. Entries
// that fail a check are left out and logged with their name (if it is a
// module ID) and the kind of problem, never with content. A catalog
// directory that is missing or fails the checks gives an empty catalog.
func readPackageCatalog(dir string, log *slog.Logger) []catalogEntry {
	out, _ := readPackageCatalogAll(dir, log)
	return out
}

// readPackageCatalogAll is readPackageCatalog that also returns the
// entries left out with problemContract.
func readPackageCatalogAll(dir string, log *slog.Logger) (_ []catalogEntry, tooNew []TooNewModule) {
	fi, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Warn("module catalog missing; no module can be installed from it", "catalog", dir)
		} else {
			log.Error("module catalog unreadable", "catalog", dir, "err", err)
		}
		return nil, nil
	}
	if problem := catalogProblem(fi, true); problem != "" {
		log.Error("module catalog refused", "catalog", dir, "problem", problem)
		return nil, nil
	}
	// ReadDir sorts by name.
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Error("module catalog unreadable", "catalog", dir, "err", err)
		return nil, nil
	}
	if len(entries) > maxCatalogEntries {
		log.Warn("module catalog too large; only the first entries count", "catalog", dir, "entries", len(entries), "limit", maxCatalogEntries)
		entries = entries[:maxCatalogEntries]
	}
	var out []catalogEntry
	for _, e := range entries {
		entry, problem := readCatalogEntry(dir, e.Name())
		if problem != "" {
			name := e.Name()
			if !manifest.ValidID(name) {
				name = ""
			}
			log.Warn("module catalog: entry left out", "entry", name, "problem", problem)
			if problem == problemContract {
				tooNew = append(tooNew, TooNewModule{ID: entry.m.ID, Version: entry.m.Version, Publisher: catalogPublisher})
			}
			continue
		}
		out = append(out, entry)
	}
	return out, tooNew
}

// readCatalogEntry reads and checks <dir>/<name>/module.json; problem is
// "" when it may be installed. With problemContract the entry holds only
// the ID and version of the manifest.
func readCatalogEntry(dir, name string) (catalogEntry, string) {
	sub := filepath.Join(dir, name)
	fi, err := os.Lstat(sub)
	if err != nil {
		return catalogEntry{}, "unreadable"
	}
	if problem := catalogProblem(fi, true); problem != "" {
		return catalogEntry{}, problem
	}
	path := filepath.Join(sub, manifestName)
	raw, problem := readCatalogFile(path, maxCatalogFile)
	if problem != "" {
		return catalogEntry{}, problem
	}
	// The served manifest is these bytes inside {"manifest": …}: data after
	// the first value would add keys of its own there.
	if !json.Valid(raw) {
		return catalogEntry{}, "not a single JSON value"
	}
	m, err := manifest.Parse(raw)
	if errors.Is(err, manifest.ErrContractTooNew) {
		id, version, ok := manifest.Head(raw)
		switch {
		case !ok:
			return catalogEntry{}, "invalid manifest"
		case id != name:
			return catalogEntry{}, "directory name is not the module ID"
		}
		return catalogEntry{m: &manifest.Manifest{ID: id, Version: version}}, problemContract
	}
	switch {
	case err != nil:
		return catalogEntry{}, "invalid manifest"
	case m.ID != name:
		return catalogEntry{}, "directory name is not the module ID"
	case checkDatabase(m) != nil:
		return catalogEntry{}, "unusable database name"
	}
	pin, problem := readPin(filepath.Join(sub, pinName), m.Version)
	if problem != "" {
		return catalogEntry{}, problem
	}
	return catalogEntry{m: m, raw: raw, path: path, pin: pin, source: sourcePackage, publisher: catalogPublisher}, ""
}

// readPin reads and checks the image.json at path for a module of
// version; a missing file gives no pin and no problem.
func readPin(path, version string) (*imagePin, string) {
	if _, err := os.Lstat(path); errors.Is(err, os.ErrNotExist) {
		return nil, ""
	}
	raw, problem := readCatalogFile(path, maxPinFile)
	if problem != "" {
		if !strings.Contains(problem, pinName) {
			problem = pinName + ": " + problem
		}
		return nil, problem
	}
	var pin imagePin
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pin); err != nil {
		return nil, "invalid image.json"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, "invalid image.json"
	}
	switch {
	case !digestPattern.MatchString(pin.Digest):
		return nil, "invalid image.json"
	case pin.Version != version:
		return nil, "image.json is for another version"
	}
	return &pin, ""
}

// readCatalogFile reads a regular file of at most limit bytes that is the
// same file Lstat saw, so no symlink is followed. Problems name the file
// by its base name.
func readCatalogFile(path string, limit int64) ([]byte, string) {
	name := filepath.Base(path)
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, "no " + name
	}
	if problem := catalogProblem(fi, false); problem != "" {
		return nil, problem
	}
	if fi.Size() > limit {
		return nil, name + " too large"
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "unreadable"
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(fi, opened) {
		return nil, "replaced while reading"
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, "unreadable"
	}
	if int64(len(raw)) > limit {
		return nil, name + " too large"
	}
	return raw, ""
}

// catalogProblem checks a directory (dir) or regular file of the catalog:
// no symlink, owned by root or the current user, not writable by group
// or others.
func catalogProblem(fi os.FileInfo, dir bool) string {
	switch {
	case fi.Mode()&os.ModeSymlink != 0:
		return "symlink"
	case dir && !fi.IsDir():
		return "not a directory"
	case !dir && !fi.Mode().IsRegular():
		return "not a regular file"
	}
	return catalogOwnerProblem(fi)
}

// findCatalog returns the entry of module id, if the catalog has it.
func findCatalog(entries []catalogEntry, id string) (catalogEntry, bool) {
	for _, e := range entries {
		if e.m.ID == id {
			return e, true
		}
	}
	return catalogEntry{}, false
}

// servedManifest is what GET /v1/catalog/{id} returns as "manifest" for
// the manifest bytes raw of a catalog entry: raw without the whitespace
// around it, which a JSON decoder of the answer would drop.
func servedManifest(raw []byte) []byte { return bytes.TrimSpace(raw) }

// manifestSHA256 is the SHA-256 (lowercase hex) of the manifest bytes raw
// of a catalog entry, exactly as GET /v1/catalog/{id} returns them. It
// binds a job to the manifest the administration saw; it is no trust
// anchor (that is the package or the signature of the catalog).
func manifestSHA256(raw []byte) string {
	sum := sha256.Sum256(servedManifest(raw))
	return hex.EncodeToString(sum[:])
}

// catalogModules describes the entries for GET /v1/catalog; installed
// says whether the state directory dir has a state.json for the module.
// noPull is that of serve: without it an entry without image.json offers
// no update. An entry is left out when the module is installed from
// another publisher (servedOnSocket).
func catalogModules(entries []catalogEntry, dir string, noPull bool, log *slog.Logger) []CatalogModule {
	out := make([]CatalogModule, 0, len(entries))
	for _, e := range entries {
		m := e.m
		st, err := readState(moduleDir(dir, m.ID))
		if err != nil {
			log.Warn("module catalog: installed state unknown", "module", m.ID, "err", err)
		}
		if !servedOnSocket(e, st) {
			continue
		}
		cm := CatalogModule{Publisher: e.publisherName(),
			ID: m.ID, Name: m.Name, Version: m.Version, Database: m.Database, Egress: m.Egress, Ingress: m.Ingress != nil,
			Image: m.Image, IngressPath: ingressPath(m),
			Resources:   CatalogResources{MemoryMB: m.Resources.MemoryMB, CPU: m.Resources.CPU},
			Permissions: nonNil(m.Permissions), Installed: st != nil, ManifestSHA256: manifestSHA256(e.raw),
			Consent: []string{}, Unsupported: []string{}, RoleHints: roleHints(m), Ledger: ledgerKinds(m),
			BrowserOrigins: nonNil(m.BrowserOrigins), Contract: m.ContractNumber(), Capabilities: nonNil(m.Capabilities),
		}
		cm.GuestRights, cm.GuestRightNames = guestRights(m)
		if st != nil {
			cm.InstalledVersion = st.Version
			updateOffer(&cm, e, dir, st, noPull, log)
		}
		out = append(out, cm)
	}
	return out
}

// servedOnSocket reports whether serve offers entry e, whose module has
// the state st (nil without installation): to install the module, or to
// update it when it is installed from the same publisher. Which entry an
// ID gets, vereinos first, decides mergePublishers already; this only
// keeps an entry of another publisher away from an installed module.
func servedOnSocket(e catalogEntry, st *State) bool {
	return st == nil || st.publisherName() == e.publisherName()
}

// updateOffer fills in what cm, the entry e of an installed module st,
// tells about an update: whether it is one, what of it needs consent or
// cannot be done, and the installed version. A stored manifest that
// cannot be read offers no update.
func updateOffer(cm *CatalogModule, e catalogEntry, dir string, st *State, noPull bool, log *slog.Logger) {
	cm.Previous = &CatalogPrevious{Version: st.Version, Permissions: []string{}, GuestRights: []string{}, Ledger: []CatalogLedgerKind{},
		BrowserOrigins: []string{}, Capabilities: []string{}}
	oldRaw, err := os.ReadFile(manifestPath(dir, st.ID))
	var old *manifest.Manifest
	if err == nil {
		old, _, err = manifest.ParseInstalled(oldRaw)
	}
	if err != nil {
		log.Warn("module catalog: the stored module.json is unreadable; no update offered", "module", st.ID)
		return
	}
	cm.Previous = &CatalogPrevious{Version: old.Version, Image: old.Image, Egress: old.Egress, IngressPath: ingressPath(old), Permissions: nonNil(old.Permissions),
		GuestRights: nonNil(old.Provides.GuestRights), Ledger: ledgerKinds(old), BrowserOrigins: nonNil(old.BrowserOrigins),
		Contract: old.ContractNumber(), Capabilities: nonNil(old.Capabilities)}
	cm.Consent = nonNil(consentChanges(old, e.m))
	cm.Unsupported = nonNil(unsupportedChanges(old, e.m))
	c, err := compareVersions(st.Version, e.m.Version)
	cm.UpdateAvailable = err == nil && c < 0 && (e.pin != nil || noPull)
}

// ingressPath is ingress.path of m, "" without surface.
func ingressPath(m *manifest.Manifest) string {
	if m.Ingress == nil {
		return ""
	}
	return m.Ingress.Path
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
