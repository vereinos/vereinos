package packaging

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// packaging/unreleased-modules lists modules that are under modules/ but
// not released yet: no catalog entry in the package, no image, no pin.
// ./scripts/check still validates their manifests and runs their tests.

// unreleasedModules reads <root>/packaging/unreleased-modules: one module
// ID per line, "#" starts a comment. A missing file is an empty list.
func unreleasedModules(t *testing.T, root string) map[string]bool {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(root, "packaging", "unreleased-modules"))
	if errors.Is(err, os.ErrNotExist) {
		return map[string]bool{}
	}
	if err != nil {
		t.Fatal(err)
	}
	ids := map[string]bool{}
	for _, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "#")
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if !pinID.MatchString(line) || ids[line] {
			t.Fatalf("packaging/unreleased-modules: %q is not a module ID or comes twice", line)
		}
		ids[line] = true
	}
	return ids
}

// TestUnreleasedModules: every entry is a module with an image and has no
// pin in module-images.json.
func TestUnreleasedModules(t *testing.T) {
	ids := unreleasedModules(t, "..")
	raw, err := os.ReadFile("module-images.json")
	if err != nil {
		t.Fatal(err)
	}
	var pins map[string]modulePin
	if err := json.Unmarshal(raw, &pins); err != nil {
		t.Fatal(err)
	}
	for id := range ids {
		data, err := os.ReadFile(filepath.Join("..", "modules", id, "module.json"))
		if err != nil {
			t.Errorf("%s is not a module under modules/: %v", id, err)
			continue
		}
		var m struct {
			Image string `json:"image"`
		}
		if err := json.Unmarshal(data, &m); err != nil || m.Image == "" {
			t.Errorf("modules/%s/module.json has no image: %v", id, err)
		}
		if _, ok := pins[id]; ok {
			t.Errorf("%s is pinned in module-images.json but not released yet", id)
		}
	}
}

// TestUnreleasedEmpty: a file with comments only is an empty list, and
// write-catalog then takes every module with a pin into the catalog. The
// mechanism stays for modules to come while no module waits.
func TestUnreleasedEmpty(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "packaging"), 0o755); err != nil {
		t.Fatal(err)
	}
	writeUnreleased(t, root, "# Modules not released yet.\n\n   # none at the moment\n")
	if ids := unreleasedModules(t, root); len(ids) != 0 {
		t.Fatalf("ids %v", ids)
	}
	pin := "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"}` + "\n}\n"
	root = pinRoot(t, pin)
	writeUnreleased(t, root, "# comment only\n")
	dest, out, err := runWriteCatalog(t, root)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dest, "a", "image.json")); err != nil {
		t.Fatalf("a: %v", err)
	}
}

func writeUnreleased(t *testing.T, root, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(root, "packaging", "unreleased-modules"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriteCatalogUnreleased(t *testing.T) {
	pin := "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"}` + "\n}\n"
	root := pinRoot(t, pin)
	writeUnreleased(t, root, "# comment\n  b   # until later\r\n\n")
	dest, out, err := runWriteCatalog(t, root)
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dest, "a", "image.json")); err != nil {
		t.Fatalf("a: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dest, "b")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("catalog has the unreleased module b: %v", err)
	}
	// A pin for a module not released yet is a mistake.
	writeUnreleased(t, root, "a\n")
	if _, out, err := runWriteCatalog(t, root); err == nil || !strings.Contains(out, "a is pinned, but packaging/unreleased-modules") {
		t.Fatalf("err %v, output %q", err, out)
	}
}

func TestWritePinsUnreleased(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	script, err := filepath.Abs("write-pins")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, digests, want, wantErr string
	}{
		{name: "without digest", digests: "a " + testDigest + "\n",
			want: "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"}` + "\n}\n"},
		{name: "with digest", digests: "a " + testDigest + "\nb " + testDigest + "\n", wantErr: "b has a digest, but packaging/unreleased-modules"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := imageRoot(t)
			if err := os.MkdirAll(filepath.Join(root, "packaging"), 0o755); err != nil {
				t.Fatal(err)
			}
			writeUnreleased(t, root, "b # not yet\n")
			digests := filepath.Join(t.TempDir(), "digests")
			if err := os.WriteFile(digests, []byte(tc.digests), 0o644); err != nil {
				t.Fatal(err)
			}
			var stdout, stderr bytes.Buffer
			cmd := exec.Command("sh", script, root, digests)
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(stderr.String(), tc.wantErr) {
					t.Fatalf("err %v, stderr %q", err, stderr.String())
				}
				return
			}
			if err != nil || stdout.String() != tc.want {
				t.Fatalf("%v: %q, stderr %q", err, stdout.String(), stderr.String())
			}
		})
	}
}

// TestReleaseSkipsUnreleased checks as text that scripts/release builds no
// image for a module not released yet.
func TestReleaseSkipsUnreleased(t *testing.T) {
	release := read(t, filepath.Join("..", "scripts", "release"))
	skip := strings.Index(release, `if unreleased "$work/src" "$id"; then`)
	build := strings.Index(release, `build_image --no-cache`)
	if skip < 0 || build < 0 || skip > build {
		t.Fatalf("scripts/release must skip unreleased modules (at %d) before building their image (at %d)", skip, build)
	}
}
