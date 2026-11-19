package supervisor

import (
	"bytes"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// catalogDir returns a catalog with one entry per manifest, the directory
// named after the module ID, modes as the package installs them.
func catalogDir(t *testing.T, manifests ...[]byte) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "catalog")
	mkdir(t, dir)
	for _, raw := range manifests {
		addCatalogEntry(t, dir, parseManifest(t, raw).ID, raw)
	}
	return dir
}

// pinnedCatalogDir is catalogDir with an image.json per entry, pinned to
// the digest the fake reports for its image: testDigest for imkerei, the
// image ID otherwise (the fake has no repo digest for other images).
func pinnedCatalogDir(t *testing.T, manifests ...[]byte) string {
	t.Helper()
	dir := catalogDir(t, manifests...)
	for _, raw := range manifests {
		m := parseManifest(t, raw)
		digest := otherDigest
		if m.Image == "codeberg.org/oerm/vereinos-imkerei" {
			digest = testDigest
		}
		addPin(t, dir, m.ID, pinJSON(m.Version, digest))
	}
	return dir
}

func mkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.Mkdir(path, 0o755); err != nil {
		t.Fatal(err)
	}
	// Mkdir applies the umask; the catalog needs exactly 0755.
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func addCatalogEntry(t *testing.T, dir, name string, raw []byte) string {
	t.Helper()
	sub := filepath.Join(dir, name)
	mkdir(t, sub)
	path := filepath.Join(sub, "module.json")
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// withID returns the imkerei manifest (sqlite) for module id, its rights renamed.
func withID(t *testing.T, id string) []byte {
	t.Helper()
	return []byte(strings.ReplaceAll(string(imkerei(t)), "imkerei", id))
}

func TestReadCatalogEntryRefusesTrailingData(t *testing.T) {
	valid := withID(t, "kasse")
	tests := []struct {
		name    string
		content []byte
		want    string
	}{
		{name: "valid", content: valid},
		{name: "valid with trailing space", content: append(append([]byte{}, valid...), " \n"...)},
		{name: "second manifest key", content: append(append([]byte{}, bytes.TrimRight(valid, " \n")...), `, "manifest": {"id": "kasse"}`...), want: "not a single JSON value"},
		{name: "second value", content: append(append([]byte{}, valid...), `{"id": "kasse"}`...), want: "not a single JSON value"},
		{name: "trailing garbage", content: append(append([]byte{}, valid...), "x"...), want: "not a single JSON value"},
		{name: "not JSON", content: []byte("id: kasse"), want: "not a single JSON value"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			addCatalogEntry(t, dir, "kasse", tt.content)
			e, problem := readCatalogEntry(dir, "kasse")
			if problem != tt.want {
				t.Fatalf("problem %q, want %q", problem, tt.want)
			}
			if tt.want == "" && e.m.ID != "kasse" {
				t.Fatalf("entry %+v", e)
			}
		})
	}
}

func TestReadCatalog(t *testing.T) {
	dir := catalogDir(t, imkereiIngress(t))
	addCatalogEntry(t, dir, "kasse", withID(t, "kasse"))

	// A symlinked module.json and a symlinked entry directory.
	linkTarget := addCatalogEntry(t, t.TempDir(), "link", withID(t, "link"))
	mkdir(t, filepath.Join(dir, "link"))
	symlinks := true
	if err := os.Symlink(linkTarget, filepath.Join(dir, "link", "module.json")); err != nil {
		symlinks = false
	}
	if symlinks {
		if err := os.Symlink(filepath.Dir(linkTarget), filepath.Join(dir, "linkdir")); err != nil {
			t.Fatal(err)
		}
	}
	// Writable by everyone.
	p := addCatalogEntry(t, dir, "offen", withID(t, "offen"))
	if err := os.Chmod(p, 0o666); err != nil {
		t.Fatal(err)
	}
	// Directory name is not the module ID.
	addCatalogEntry(t, dir, "andere", withID(t, "fremd"))
	// Not a manifest.
	addCatalogEntry(t, dir, "kaputt", []byte(`{"id": "kaputt", "image": "x"}`))
	// Larger than 64 KiB (a valid manifest followed by spaces).
	addCatalogEntry(t, dir, "gross", append(withID(t, "gross"), bytes.Repeat([]byte(" "), 64<<10)...))
	// postgres with an ID that gives no usable role name.
	addCatalogEntry(t, dir, "pg-x", []byte(strings.ReplaceAll(string(imkereiPG(t)), "imkerei", "pg-x")))
	// A file, not a directory, and a directory without module.json.
	if err := os.WriteFile(filepath.Join(dir, "readme"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	mkdir(t, filepath.Join(dir, "leer"))

	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	entries := readPackageCatalog(dir, log)
	var ids []string
	for _, e := range entries {
		ids = append(ids, e.m.ID)
	}
	want := []string{"imkerei", "kasse"}
	if runtime.GOOS == "windows" {
		// No mode bits: the open entry passes.
		want = []string{"imkerei", "kasse", "offen"}
	}
	if strings.Join(ids, ",") != strings.Join(want, ",") {
		t.Fatalf("catalog %v, want %v; log:\n%s", ids, want, logs.String())
	}
	for _, problem := range []string{"directory name is not the module ID", "invalid manifest", "module.json too large", "unusable database name", "not a directory", "no module.json"} {
		if !strings.Contains(logs.String(), problem) {
			t.Errorf("log lacks %q:\n%s", problem, logs.String())
		}
	}
	if symlinks && strings.Count(logs.String(), "problem=symlink") != 2 {
		t.Errorf("want two symlinks refused:\n%s", logs.String())
	}
	if runtime.GOOS != "windows" && !strings.Contains(logs.String(), `entry=offen problem="writable by group or others"`) {
		t.Errorf("open file not refused:\n%s", logs.String())
	}
	// Nothing of the content: no image, no names.
	for _, s := range []string{"codeberg.org", "Beekeeping"} {
		if strings.Contains(logs.String(), s) {
			t.Errorf("log shows content %q:\n%s", s, logs.String())
		}
	}

	// installed follows state.json.
	state := privateDir(t)
	mdir := filepath.Join(state, "modules", "kasse")
	if err := os.MkdirAll(mdir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := writeState(mdir, State{ID: "kasse", Version: "2026.10.0"}); err != nil {
		t.Fatal(err)
	}
	mods := catalogModules(entries, state, false, log)
	if len(mods) != 2 || mods[0].Installed || !mods[1].Installed {
		t.Fatalf("installed: %+v", mods)
	}
	m := mods[0]
	if m.ID != "imkerei" || m.Name["de"] != "Imkerei" || m.Version != "2026.10.0" || m.Database != "sqlite" || m.Egress ||
		!m.Ingress || m.Resources.MemoryMB != 384 || m.Resources.CPU != 1 || len(m.Permissions) != 4 {
		t.Fatalf("entry: %+v", m)
	}
}

func TestReadCatalogRefusesDirectory(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	if got := readPackageCatalog(filepath.Join(t.TempDir(), "gibtsnicht"), log); len(got) != 0 || !strings.Contains(logs.String(), "catalog missing") {
		t.Fatalf("missing catalog: %v %s", got, logs.String())
	}
	if runtime.GOOS == "windows" {
		return
	}
	dir := catalogDir(t, imkerei(t))
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	logs.Reset()
	if got := readPackageCatalog(dir, log); len(got) != 0 || !strings.Contains(logs.String(), "catalog refused") {
		t.Fatalf("writable catalog: %v %s", got, logs.String())
	}
}

func TestReadCatalogLimit(t *testing.T) {
	dir := catalogDir(t)
	for i := range maxCatalogEntries + 5 {
		id := "m" + strings.Repeat("a", 1+i/26) + string(rune('a'+i%26))
		addCatalogEntry(t, dir, id, withID(t, id))
	}
	var logs bytes.Buffer
	if got := readPackageCatalog(dir, slog.New(slog.NewTextHandler(&logs, nil))); len(got) != maxCatalogEntries || !strings.Contains(logs.String(), "too large") {
		t.Fatalf("%d entries: %s", len(got), logs.String())
	}
}

// The catalog shows the suggested roles of an entry with the names of
// their rights; an entry without any shows [].
func TestCatalogRoleHints(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "modules", "imkerei", "module.json"))
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	entries := readPackageCatalog(catalogDir(t, raw, withID(t, "kasse")), log)
	mods := catalogModules(entries, privateDir(t), false, log)
	if len(mods) != 2 || mods[0].ID != "imkerei" {
		t.Fatalf("catalog %+v", mods)
	}
	hints := mods[0].RoleHints
	if len(hints) != 3 || hints[0].Role != "imker" || hints[0].Name["de"] != "Imker" || len(hints[0].Rights) != 4 ||
		hints[0].RightNames["imkerei.nachweise.drucken"]["en"] != "Print medicine records and proofs" || len(hints[1].RightNames) != 1 ||
		hints[2].Role != "imkerei-helfer" || hints[2].RightNames["imkerei.helfen"]["de"] != "An freigegebenen Ständen mitarbeiten" {
		t.Fatalf("role hints %+v", hints)
	}
	if mods[1].RoleHints == nil || len(mods[1].RoleHints) != 0 {
		t.Fatalf("role hints without any: %#v", mods[1].RoleHints)
	}
}
