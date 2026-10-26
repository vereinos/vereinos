package supervisor

import (
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// DefaultCatalog is where the package installs the module catalog:
// <catalog>/<id>/module.json, owned by root.
const DefaultCatalog = "/usr/share/vereinos/catalog"

// Limits of the catalog.
const (
	maxCatalogFile    = 64 << 10
	maxCatalogEntries = 200
)

// catalogEntry is a module of the catalog that passed every check.
type catalogEntry struct {
	m   *manifest.Manifest
	raw []byte
	// path is the module.json, only for the log and the sign-in hint.
	path string
}

// CatalogModule is what GET /v1/catalog tells about a module of the
// catalog: never its image or a path.
type CatalogModule struct {
	ID          string            `json:"id"`
	Name        map[string]string `json:"name"`
	Version     string            `json:"version"`
	Database    string            `json:"database"`
	Egress      bool              `json:"egress"`
	Ingress     bool              `json:"ingress"`
	Resources   CatalogResources  `json:"resources"`
	Permissions []string          `json:"permissions"`
	Installed   bool              `json:"installed"`
}

// CatalogResources are the limits from the manifest.
type CatalogResources struct {
	MemoryMB int     `json:"memory_mb"`
	CPU      float64 `json:"cpu"`
}

// readCatalog reads the catalog in dir anew, sorted by ID. Entries that
// fail a check are left out and logged with their name (if it is a module
// ID) and the kind of problem, never with content. A catalog directory
// that is missing or fails the checks gives an empty catalog.
func readCatalog(dir string, log *slog.Logger) []catalogEntry {
	fi, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			log.Warn("module catalog missing; no module can be installed from it", "catalog", dir)
		} else {
			log.Error("module catalog unreadable", "catalog", dir, "err", err)
		}
		return nil
	}
	if problem := catalogProblem(fi, true); problem != "" {
		log.Error("module catalog refused", "catalog", dir, "problem", problem)
		return nil
	}
	// ReadDir sorts by name.
	entries, err := os.ReadDir(dir)
	if err != nil {
		log.Error("module catalog unreadable", "catalog", dir, "err", err)
		return nil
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
			continue
		}
		out = append(out, entry)
	}
	return out
}

// readCatalogEntry reads and checks <dir>/<name>/module.json; problem is
// "" when it may be installed.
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
	raw, problem := readCatalogFile(path)
	if problem != "" {
		return catalogEntry{}, problem
	}
	m, err := manifest.Parse(raw)
	switch {
	case err != nil:
		return catalogEntry{}, "invalid manifest"
	case m.ID != name:
		return catalogEntry{}, "directory name is not the module ID"
	case checkDatabase(m) != nil:
		return catalogEntry{}, "unusable database name"
	}
	return catalogEntry{m: m, raw: raw, path: path}, ""
}

// readCatalogFile reads a regular file of at most maxCatalogFile bytes
// that is the same file Lstat saw, so no symlink is followed.
func readCatalogFile(path string) ([]byte, string) {
	fi, err := os.Lstat(path)
	if err != nil {
		return nil, "no module.json"
	}
	if problem := catalogProblem(fi, false); problem != "" {
		return nil, problem
	}
	if fi.Size() > maxCatalogFile {
		return nil, "module.json too large"
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "unreadable"
	}
	defer f.Close()
	if opened, err := f.Stat(); err != nil || !os.SameFile(fi, opened) {
		return nil, "replaced while reading"
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxCatalogFile+1))
	if err != nil {
		return nil, "unreadable"
	}
	if len(raw) > maxCatalogFile {
		return nil, "module.json too large"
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

// catalogModules describes the entries for GET /v1/catalog; installed
// says whether the state directory dir has a state.json for the module.
func catalogModules(entries []catalogEntry, dir string, log *slog.Logger) []CatalogModule {
	out := make([]CatalogModule, 0, len(entries))
	for _, e := range entries {
		m := e.m
		perms := m.Permissions
		if perms == nil {
			perms = []string{}
		}
		st, err := readState(moduleDir(dir, m.ID))
		if err != nil {
			log.Warn("module catalog: installed state unknown", "module", m.ID, "err", err)
		}
		out = append(out, CatalogModule{
			ID: m.ID, Name: m.Name, Version: m.Version, Database: m.Database, Egress: m.Egress, Ingress: m.Ingress != nil,
			Resources:   CatalogResources{MemoryMB: m.Resources.MemoryMB, CPU: m.Resources.CPU},
			Permissions: perms, Installed: st != nil,
		})
	}
	return out
}
