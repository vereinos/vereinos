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
	unreleased := unreleasedModules(t, root)
	for _, m := range mods {
		id := filepath.Base(filepath.Dir(m))
		_, err := os.Stat(filepath.Join(dest, id))
		switch {
		case unreleased[id] && !errors.Is(err, os.ErrNotExist):
			t.Errorf("catalog has %s, which is not released yet: %v", id, err)
		case !unreleased[id] && err != nil:
			t.Errorf("catalog lacks %s: %v", id, err)
		}
	}
}

// imageRoot is a repository with the modules a (2026.10.1) and b
// (2026.11.0), which have an image, and c (2026.9.0) without one.
func imageRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for _, m := range []struct{ id, version, image string }{
		{"a", "2026.10.1", "codeberg.org/x/a"},
		{"b", "2026.11.0", "codeberg.org/x/b"},
		{"c", "2026.9.0", ""},
	} {
		dir := filepath.Join(root, "modules", m.id)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		image := ""
		if m.image != "" {
			image = fmt.Sprintf("  \"image\": %q,\n", m.image)
		}
		manifest := fmt.Sprintf("{\n  \"id\": %q,\n  \"version\": %q,\n%s  \"provides\": { \"version\": \"x\" }\n}\n", m.id, m.version, image)
		if err := os.WriteFile(filepath.Join(dir, "module.json"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestWritePins(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	script, err := filepath.Abs("write-pins")
	if err != nil {
		t.Fatal(err)
	}
	other := "sha256:" + strings.Repeat("f", 64)
	cases := []struct {
		name, digests, want, wantErr string
	}{
		{name: "complete", digests: "b " + other + "\na " + testDigest + "\n",
			want: "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"},` + "\n" +
				`  "b": {"version": "2026.11.0", "digest": "` + other + `"}` + "\n}\n"},
		{name: "without last newline", digests: "a " + testDigest + "\nb " + other,
			want: "{\n" + `  "a": {"version": "2026.10.1", "digest": "` + testDigest + `"},` + "\n" +
				`  "b": {"version": "2026.11.0", "digest": "` + other + `"}` + "\n}\n"},
		{name: "missing digest", digests: "a " + testDigest + "\n", wantErr: "b has an image"},
		{name: "empty", digests: "", wantErr: "a has an image"},
		{name: "capitals", digests: "a " + strings.ToUpper(testDigest) + "\nb " + other + "\n", wantErr: "not sha256:"},
		{name: "short digest", digests: "a " + testDigest[:70] + "\nb " + other + "\n", wantErr: "not sha256:"},
		{name: "without sha256", digests: "a " + strings.Repeat("0", 64) + "\nb " + other + "\n", wantErr: "not sha256:"},
		{name: "unknown ID", digests: "a " + testDigest + "\nb " + other + "\nd " + other + "\n", wantErr: "d is not a module"},
		{name: "not an ID", digests: "../a " + testDigest + "\nb " + other + "\n", wantErr: "not a module ID"},
		{name: "module without image", digests: "a " + testDigest + "\nb " + other + "\nc " + other + "\n", wantErr: "c has no \"image\""},
		{name: "twice", digests: "a " + testDigest + "\na " + testDigest + "\nb " + other + "\n", wantErr: "more than one digest"},
		{name: "no digest on the line", digests: "a\nb " + other + "\n", wantErr: "is not \"<id> <digest>\""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			root := imageRoot(t)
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
					t.Fatalf("err %v, stderr %q, want %q", err, stderr.String(), tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("%v: %s", err, stderr.String())
			}
			if stdout.String() != tc.want {
				t.Fatalf("output\n%s\nwant\n%s", stdout.String(), tc.want)
			}
			if err := checkPins(stdout.Bytes(), filepath.Join(root, "modules")); err != nil {
				t.Fatalf("checkPins: %v", err)
			}
		})
	}
}

// TestReleaseBuildsModuleImages checks the module image step of
// scripts/release as text: building it needs Docker and a registry.
func TestReleaseBuildsModuleImages(t *testing.T) {
	release := read(t, filepath.Join("..", "scripts", "release"))
	pins := strings.Index(release, `packaging/write-pins" "$work/src"`)
	deb := strings.Index(release, "packaging/build-deb")
	if pins < 0 || deb < 0 || pins > deb {
		t.Fatalf("scripts/release must call write-pins (at %d) before build-deb (at %d)", pins, deb)
	}
	for _, want := range []string{
		"--provenance=false",
		"build_image --no-cache --output \"type=oci,",
		"--sbom=false",
		"rewrite-timestamp=true",
		"IMAGE_PLATFORMS=linux/amd64,linux/arm64",
		`--platform "$IMAGE_PLATFORMS"`,
		`--build-arg "SOURCE_DATE_EPOCH=$mepoch"`,
		"--driver docker-container",
		`--driver-opt "image=$BUILDKIT_IMAGE"`,
		`echo "Image-Buildkit: $BUILDKIT_IMAGE"`,
		"Module-Images: unpublished",
		`$publish || out=dist/$version-unpublished`,
		"module-images.json $sboms >SHA256SUMS",
		`tag_missing "$ref" "$images/$id.inspect" || {`,
	} {
		if !strings.Contains(release, want) {
			t.Errorf("scripts/release lacks %q", want)
		}
	}
	m := regexp.MustCompile(`(?m)^BUILDKIT_IMAGE=(\S+)$`).FindStringSubmatch(release)
	if m == nil || !strings.Contains(m[1], pinned) {
		t.Errorf("BUILDKIT_IMAGE is not pinned by digest: %q", m)
	}
	for _, id := range []string{"chat", "imkerei", "beitraege"} {
		df := read(t, filepath.Join("..", "modules", id, "Dockerfile"))
		if n := strings.Count(df, "\nFROM --platform=$BUILDPLATFORM "); n != 2 {
			t.Errorf("modules/%s/Dockerfile: %d stages FROM --platform=$BUILDPLATFORM, want web and build", id, n)
		}
		for _, want := range []string{"GOARCH=$TARGETARCH", "-buildid=", "\nFROM scratch\n"} {
			if !strings.Contains(df, want) {
				t.Errorf("modules/%s/Dockerfile lacks %q", id, want)
			}
		}
	}
}

// TestReleaseTagMissing runs tag_missing from scripts/release: only a
// registry answer that the very reference is missing may lead to a push.
func TestReleaseTagMissing(t *testing.T) {
	release := read(t, filepath.Join("..", "scripts", "release"))
	fn := regexp.MustCompile(`(?ms)^tag_missing\(\) \{\n.*?^\}\n`).FindString(release)
	if fn == "" {
		t.Fatal("scripts/release has no function tag_missing")
	}
	// The same answers from ghcr.io (where the VereinOS images live) and
	// from Codeberg (a registry third-party publishers may still use).
	for _, reg := range []struct{ host, repo string }{
		{"ghcr.io", "ghcr.io/vereinos/vereinos-"},
		{"codeberg.org", "codeberg.org/acme/vereinos-"},
	} {
		ref := reg.repo + "chat:2026.11.4"
		tests := []struct {
			name    string
			stderr  string
			missing bool
		}{
			{"missing tag", "ERROR: " + ref + ": not found\n", true},
			{"without ERROR prefix", ref + ": not found\n", true},
			{"with carriage return", "ERROR: " + ref + ": not found\r\n", true},
			{"manifest unknown", "ERROR: failed to resolve " + ref + ": manifest unknown\n", true},
			{"name unknown", "ERROR: " + ref + ": name unknown\n", true},
			{"credential helper", `ERROR: error getting credentials - err: exec: "docker-credential-pass": executable file not found in $PATH, out: ` + "``\n", false},
			{"other reference", "ERROR: " + ref + "0: not found\n", false},
			{"other image", "ERROR: " + reg.repo + "imkerei:2026.11.4: not found\n", false},
			{"manifest unknown elsewhere", "ERROR: " + reg.host + "/acme/other:1: manifest unknown\n", false},
			{"unauthorized", "ERROR: " + ref + ": unauthorized: authentication required\n", false},
			{"denied", "ERROR: " + ref + ": denied: requested access to the resource is denied\n", false},
			{"denied without reference", "ERROR: failed to authorize: failed to fetch anonymous token: unexpected status from GET request to https://" + reg.host + "/token: 403 Forbidden\n", false},
			{"network", "ERROR: dial tcp: lookup " + reg.host + ": no such host\n", false},
			{"not found in text", "ERROR: " + ref + ": not found, retrying\n", false},
			{"empty", "", false},
		}
		for _, tt := range tests {
			t.Run(reg.host+"/"+tt.name, func(t *testing.T) {
				file := filepath.Join(t.TempDir(), "inspect")
				if err := os.WriteFile(file, []byte(tt.stderr), 0o644); err != nil {
					t.Fatal(err)
				}
				err := exec.Command("sh", "-c", fn+`tag_missing "$1" "$2"`, "sh", ref, file).Run()
				var ee *exec.ExitError
				if err != nil && !errors.As(err, &ee) {
					t.Fatal(err)
				}
				if got := err == nil; got != tt.missing {
					t.Errorf("tag_missing = %v, want %v for %q", got, tt.missing, tt.stderr)
				}
			})
		}
	}
}
