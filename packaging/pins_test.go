package packaging

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// module-images.json pins the image of a module of the catalog to the
// digest of its multi-arch index; build-deb turns each entry into
// catalog/<id>/image.json, and the supervisor pulls only that digest
// (docs/supervisor.md, Katalog). These tests keep the file valid and in the
// one form write-catalog reads without a JSON parser.

var (
	pinDigest = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)
	pinID     = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
)

type modulePin struct {
	Version string `json:"version"`
	Digest  string `json:"digest"`
}

// checkPins checks the content of module-images.json against the
// manifests in modulesDir.
func checkPins(raw []byte, modulesDir string) error {
	var pins map[string]modulePin
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pins); err != nil {
		return fmt.Errorf("not valid JSON of the expected form: %w", err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one JSON value")
	}
	if pins == nil {
		return errors.New("not an object")
	}
	ids := make([]string, 0, len(pins))
	for id := range pins {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var lines []string
	for _, id := range ids {
		p := pins[id]
		if !pinID.MatchString(id) {
			return fmt.Errorf("%q is not a module ID", id)
		}
		data, err := os.ReadFile(filepath.Join(modulesDir, id, "module.json"))
		if err != nil {
			return fmt.Errorf("%s is not a module under modules/: %w", id, err)
		}
		var m struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			return fmt.Errorf("modules/%s/module.json: %w", id, err)
		}
		if p.Version != m.Version {
			return fmt.Errorf("%s is pinned for version %q, but modules/%s/module.json has %q", id, p.Version, id, m.Version)
		}
		if !pinDigest.MatchString(p.Digest) {
			return fmt.Errorf("%s: digest %q is not sha256:<64 hex digits>", id, p.Digest)
		}
		lines = append(lines, fmt.Sprintf(`  %q: {"version": %q, "digest": %q}`, id, p.Version, p.Digest))
	}
	canonical := "{}\n"
	if len(lines) > 0 {
		canonical = "{\n" + strings.Join(lines, ",\n") + "\n}\n"
	}
	if string(raw) != canonical {
		return fmt.Errorf("not in the form write-catalog reads, one module per line, sorted by ID:\n%s", canonical)
	}
	return nil
}

func TestModuleImages(t *testing.T) {
	raw, err := os.ReadFile("module-images.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkPins(raw, filepath.Join("..", "modules")); err != nil {
		t.Fatalf("packaging/module-images.json: %v", err)
	}
}

const testDigest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

// pinRoot is a repository with the modules a (2026.10.1) and b
// (2026.11.0) and the given module-images.json.
func pinRoot(t *testing.T, pins string) string {
	t.Helper()
	root := t.TempDir()
	for id, version := range map[string]string{"a": "2026.10.1", "b": "2026.11.0"} {
		dir := filepath.Join(root, "modules", id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := fmt.Sprintf("{\n  \"id\": %q,\n  \"version\": %q,\n  \"provides\": { \"version\": \"x\" }\n}\n", id, version)
		if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(root, "packaging"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "packaging", "module-images.json"), []byte(pins), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestCheckPins(t *testing.T) {
	line := func(id, version, digest string) string {
		return fmt.Sprintf(`  %q: {"version": %q, "digest": %q}`, id, version, digest)
	}
	cases := []struct {
		name, pins, wantErr string
	}{
		{"empty", "{}\n", ""},
		{"one", "{\n" + line("a", "2026.10.1", testDigest) + "\n}\n", ""},
		{"two", "{\n" + line("a", "2026.10.1", testDigest) + ",\n" + line("b", "2026.11.0", testDigest) + "\n}\n", ""},
		{"other version", "{\n" + line("a", "2026.10.0", testDigest) + "\n}\n", "pinned for version"},
		{"unknown module", "{\n" + line("c", "2026.10.1", testDigest) + "\n}\n", "not a module under modules/"},
		{"not a module ID", "{\n" + line("../a", "2026.10.1", testDigest) + "\n}\n", "not a module ID"},
		{"digest without sha256", "{\n" + line("a", "2026.10.1", strings.TrimPrefix(testDigest, "sha256:")) + "\n}\n", "not sha256:"},
		{"digest in capitals", "{\n" + line("a", "2026.10.1", strings.ToUpper(testDigest)) + "\n}\n", "not sha256:"},
		{"short digest", "{\n" + line("a", "2026.10.1", testDigest[:70]) + "\n}\n", "not sha256:"},
		{"unknown field", "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `", "tag": "latest"}` + "\n}\n", "unknown field"},
		{"not an object", "[]\n", "expected form"},
		{"two values", "{}\n{}\n", "more than one"},
		{"unsorted", "{\n" + line("b", "2026.11.0", testDigest) + ",\n" + line("a", "2026.10.1", testDigest) + "\n}\n", "form write-catalog reads"},
		{"one line", `{"a": {"version": "2026.10.1", "digest": "` + testDigest + `"}}` + "\n", "form write-catalog reads"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := pinRoot(t, tc.pins)
			err := checkPins([]byte(tc.pins), filepath.Join(root, "modules"))
			if tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tc.wantErr)) {
				t.Fatalf("err %v, want %q", err, tc.wantErr)
			}
		})
	}
}

// runWriteCatalog runs write-catalog for root into a new directory.
func runWriteCatalog(t *testing.T, root string) (string, string, error) {
	t.Helper()
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	dest := filepath.Join(t.TempDir(), "catalog")
	script, err := filepath.Abs("write-catalog")
	if err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("sh", script, root, dest).CombinedOutput()
	return dest, string(out), err
}

func TestWriteCatalog(t *testing.T) {
	pins := "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"}` + "\n}\n"
	root := pinRoot(t, pins)
	if err := checkPins([]byte(pins), filepath.Join(root, "modules")); err != nil {
		t.Fatal(err)
	}
	dest, out, err := runWriteCatalog(t, root)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	for _, id := range []string{"a", "b"} {
		if _, err := os.Stat(filepath.Join(dest, id, "module.json")); err != nil {
			t.Fatalf("module.json of %s: %v", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "b", "image.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("image.json for the module without pin: %v", err)
	}
	path := filepath.Join(dest, "a", "image.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got modulePin
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&got); err != nil || got != (modulePin{Version: "2026.10.1", Digest: testDigest}) {
		t.Fatalf("image.json %q: %+v %v", data, got, err)
	}
	if fi, err := os.Stat(path); err != nil || (os.PathSeparator == '/' && fi.Mode().Perm() != 0o644) {
		t.Fatalf("mode of image.json: %v %v", fi.Mode(), err)
	}
}

func TestWriteCatalogRefuses(t *testing.T) {
	cases := []struct{ name, pins, wantErr string }{
		{"other version", "{\n" + `  "a": {"version": "2026.10.0", "digest": "` + testDigest + `"}` + "\n}\n", "pinned for version 2026.10.0"},
		{"unknown module", "{\n" + `  "c": {"version": "2026.10.1", "digest": "` + testDigest + `"}` + "\n}\n", "c is not a module"},
		{"short digest", "{\n" + `  "a": {"version": "2026.10.1", "digest": "sha256:0123"}` + "\n}\n", "not of the form"},
		{"other form", `{"a": {"version": "2026.10.1", "digest": "` + testDigest + `"}}` + "\n", "not of the form"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, out, err := runWriteCatalog(t, pinRoot(t, tc.pins))
			if err == nil || !strings.Contains(out, tc.wantErr) {
				t.Fatalf("err %v, output %q, want %q", err, out, tc.wantErr)
			}
		})
	}
}

// TestWriteCatalogRepository runs write-catalog on the modules and pins of
// this repository, as build-deb does.
func TestWriteCatalogRepository(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}
	dest, out, err := runWriteCatalog(t, root)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if !strings.Contains(read(t, "build-deb"), `sh "$here/write-catalog" "$root" "$pkg$catalog"`) {
		t.Fatal("build-deb does not write the catalog with write-catalog")
	}
	mods, err := filepath.Glob(filepath.Join(root, "modules", "*", "module.json"))
	if err != nil || len(mods) == 0 {
		t.Fatalf("modules: %v %v", mods, err)
	}
	for _, m := range mods {
		id := filepath.Base(filepath.Dir(m))
		if _, err := os.Stat(filepath.Join(dest, id, "module.json")); err != nil {
			t.Errorf("catalog lacks %s: %v", id, err)
		}
	}
}
