package main

import (
	"bytes"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Output of `go version -m` for one program built for two architectures:
// arm64 links golang.org/x/sys in addition, both replace example.com/old.
// The SDK module comes from ./sdk (replace in the root go.mod); it is own
// code, not a component.
const (
	buildInfoAmd64 = "/src/.bin/amd64/vos-core: go1.27.3\n" +
		"\tpath\tvereinos.org/vereinos/core/cmd/vos-core\n" +
		"\tmod\tvereinos.org/vereinos\t(devel)\t\n" +
		"\tdep\tgithub.com/google/uuid\tv1.6.0\th1:uuid=\n" +
		"\tdep\texample.com/old\tv1.0.0\th1:old=\n" +
		"\t=>\texample.com/new\tv1.2.0\th1:new=\n" +
		"\tdep\tmodernc.org/sqlite\tv1.40.0\th1:sqlite=\n" +
		"\tdep\tvereinos.org/vereinos/sdk\tv0.0.0-00010101000000-000000000000\n" +
		"\t=>\t./sdk\t(devel)\t\n" +
		"\tbuild\t-buildmode=exe\n" +
		"\tbuild\tGOARCH=amd64\n"
	buildInfoArm64 = "/src/.bin/arm64/vos-core: go1.27.3\n" +
		"\tpath\tvereinos.org/vereinos/core/cmd/vos-core\n" +
		"\tmod\tvereinos.org/vereinos\t(devel)\t\n" +
		"\tdep\tgithub.com/google/uuid\tv1.6.0\th1:uuid=\n" +
		"\tdep\texample.com/old\tv1.0.0\th1:old=\n" +
		"\t=>\texample.com/new\tv1.2.0\th1:new=\n" +
		"\tdep\tgolang.org/x/sys\tv0.30.0\th1:sys=\n" +
		"\tdep\tmodernc.org/sqlite\tv1.40.0\th1:sqlite=\n" +
		"\tdep\tvereinos.org/vereinos/sdk\tv0.0.0-00010101000000-000000000000\n" +
		"\t=>\t./sdk\t(devel)\t\n" +
		"\tbuild\tGOARCH=arm64\n"
)

func fakeBuildInfo(out map[string]string) buildInfo {
	return func(binary string) ([]byte, error) {
		o, ok := out[binary]
		if !ok {
			return nil, errors.New("no build info for " + binary)
		}
		return []byte(o), nil
	}
}

// sri returns the integrity and the expected hex of a made-up SHA-512.
func sri(s string) (integrity, hexsum string) {
	sum := sha512.Sum512([]byte(s))
	return "sha512-" + base64.StdEncoding.EncodeToString(sum[:]), hex.EncodeToString(sum[:])
}

func writeFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

// npmFixture writes a pnpm list output, the package.json files it points
// to and a lockfile; it returns their paths and the expected hashes.
func npmFixture(t *testing.T) (list, lock string, hashes map[string]string) {
	t.Helper()
	dir := t.TempDir()
	reactInt, reactHex := sri("react")
	scopedInt, scopedHex := sri("radix")
	sha1Int := "sha1-" + base64.StdEncoding.EncodeToString(make([]byte, 20))
	writeFile(t, dir, "react/package.json", `{"name":"react","license":"MIT"}`)
	writeFile(t, dir, "slot/package.json", `{"name":"@radix-ui/react-slot","license":"(MIT OR Apache-2.0)"}`)
	writeFile(t, dir, "old/package.json", `{"name":"old","license":{"type":"BSD"}}`)
	writeFile(t, dir, "odd/package.json", `{"name":"odd","license":"SEE LICENSE IN LICENSE.txt"}`)
	writeFile(t, dir, "closed/package.json", `{"name":"closed","license":"UNLICENSED"}`)
	list = writeFile(t, dir, "list.json", `[
  {"name":"@vereinos/app","version":"0.0.0","path":"`+dir+`/app","dependencies":{
    "@vereinos/ui":{"version":"link:../ui","path":"`+dir+`/ui","dependencies":{
      "@radix-ui/react-slot":{"version":"1.5.0","path":"`+dir+`/slot"}}},
    "react":{"version":"19.3.1","path":"`+dir+`/react"},
    "old":{"version":"1.0.0","path":"`+dir+`/old"},
    "odd":{"version":"2.0.0-rc.1+b","path":"`+dir+`/odd"},
    "closed":{"version":"1.0.0","path":"`+dir+`/closed"},
    "nolock":{"version":"3.0.0","path":"`+dir+`/missing"}}},
  {"name":"@vereinos/topbar","version":"0.0.0","path":"`+dir+`/topbar","dependencies":{
    "react":{"version":"19.3.1","path":"`+dir+`/react"}}}
]`)
	lock = writeFile(t, dir, "pnpm-lock.yaml", `---
lockfileVersion: '9.0'

importers:

  .:
    packageManagerDependencies:
      pnpm:
        specifier: 12.14.0
        version: 12.14.0

packages:

  pnpm@12.14.0:
    resolution: {integrity: `+sha1Int+`}

---
lockfileVersion: '9.0'

importers:

  app:
    dependencies:
      react:
        specifier: 19.3.1
        version: 19.3.1

packages:

  '@radix-ui/react-slot@1.5.0':
    resolution: {integrity: `+scopedInt+`}
    peerDependencies:
      react: ^19

  old@1.0.0:
    resolution: {integrity: `+sha1Int+`}

  react@19.3.1:
    resolution: {integrity: `+reactInt+`, tarball: https://example.org/react.tgz}
    engines: {node: '>=0.10.0'}

snapshots:

  react@19.3.1:
    resolution: {integrity: sha512-bm90IGEgaGFzaA==}
`)
	return list, lock, map[string]string{"react": reactHex, "@radix-ui/react-slot": scopedHex}
}

func generate(t *testing.T, args ...string) (bom, []byte) {
	t.Helper()
	var out bytes.Buffer
	info := fakeBuildInfo(map[string]string{"amd64": buildInfoAmd64, "arm64": buildInfoArm64})
	if err := run(args, &out, info); err != nil {
		t.Fatal(err)
	}
	var b bom
	if err := json.Unmarshal(out.Bytes(), &b); err != nil {
		t.Fatalf("output is no JSON: %v\n%s", err, out.Bytes())
	}
	return b, out.Bytes()
}

func byPurl(b bom) map[string]component {
	m := map[string]component{}
	for _, c := range b.Components {
		m[c.Purl] = c
	}
	return m
}

func TestBOM(t *testing.T) {
	list, lock, hashes := npmFixture(t)
	args := []string{"-name", "vos-core", "-version", "2026.11.0", "-time", "1762000000",
		"go", "amd64", "arm64", "npm", list, "-lock", lock}
	b, first := generate(t, args...)

	if b.BOMFormat != "CycloneDX" || b.SpecVersion != "1.6" || b.Version != 1 {
		t.Errorf("bomFormat %q, specVersion %q, version %d", b.BOMFormat, b.SpecVersion, b.Version)
	}
	if b.Metadata.Timestamp != "2025-11-01T12:26:40Z" {
		t.Errorf("timestamp %q", b.Metadata.Timestamp)
	}
	want := component{BOMRef: "pkg:generic/vereinos/vos-core@2026.11.0", Type: "application",
		Name: "vos-core", Version: "2026.11.0", Purl: "pkg:generic/vereinos/vos-core@2026.11.0"}
	if got := b.Metadata.Component; got.Name != want.Name || got.Purl != want.Purl || got.Type != want.Type || got.BOMRef != want.BOMRef {
		t.Errorf("metadata.component = %+v, want %+v", got, want)
	}
	if len(b.Metadata.Tools.Components) != 1 || b.Metadata.Tools.Components[0].Name != "packaging/sbom" {
		t.Errorf("tools = %+v", b.Metadata.Tools)
	}
	if bytes.Contains(first, []byte("serialNumber")) {
		t.Error("serialNumber would differ between runs")
	}

	comps := byPurl(b)
	tests := []struct {
		purl       string
		properties []property
		hash       string
		license    license
	}{
		{purl: "pkg:golang/stdlib@1.27.3"},
		{purl: "pkg:golang/github.com/google/uuid@v1.6.0", properties: []property{{"go:h1", "h1:uuid="}}},
		{purl: "pkg:golang/example.com/new@v1.2.0", properties: []property{{"go:h1", "h1:new="}, {"go:replaces", "example.com/old@v1.0.0"}}},
		{purl: "pkg:golang/golang.org/x/sys@v0.30.0", properties: []property{{"go:h1", "h1:sys="}}},
		{purl: "pkg:golang/modernc.org/sqlite@v1.40.0", properties: []property{{"go:h1", "h1:sqlite="}}},
		{purl: "pkg:npm/react@19.3.1", hash: hashes["react"], license: license{Expression: "MIT"}},
		{purl: "pkg:npm/%40radix-ui/react-slot@1.5.0", hash: hashes["@radix-ui/react-slot"], license: license{Expression: "(MIT OR Apache-2.0)"}},
		{purl: "pkg:npm/old@1.0.0"},
		{purl: "pkg:npm/odd@2.0.0-rc.1%2Bb", license: license{License: &licenseName{Name: "SEE LICENSE IN LICENSE.txt"}}},
		{purl: "pkg:npm/closed@1.0.0", license: license{License: &licenseName{Name: "UNLICENSED"}}},
		{purl: "pkg:npm/nolock@3.0.0"},
	}
	for _, tt := range tests {
		t.Run(tt.purl, func(t *testing.T) {
			c, ok := comps[tt.purl]
			if !ok {
				t.Fatalf("missing; have %v", slices.Sorted(maps.Keys(comps)))
			}
			if c.BOMRef != tt.purl || c.Type != "library" {
				t.Errorf("bom-ref %q, type %q", c.BOMRef, c.Type)
			}
			if !slices.Equal(c.Properties, tt.properties) {
				t.Errorf("properties %v, want %v", c.Properties, tt.properties)
			}
			var gotHash string
			if len(c.Hashes) == 1 && c.Hashes[0].Alg == "SHA-512" {
				gotHash = c.Hashes[0].Content
			} else if len(c.Hashes) > 0 {
				t.Errorf("hashes %v", c.Hashes)
			}
			if gotHash != tt.hash {
				t.Errorf("SHA-512 %q, want %q", gotHash, tt.hash)
			}
			var gotLicense license
			if len(c.Licenses) == 1 {
				gotLicense = c.Licenses[0]
			}
			if gotLicense.Expression != tt.license.Expression || (gotLicense.License == nil) != (tt.license.License == nil) ||
				(gotLicense.License != nil && gotLicense.License.Name != tt.license.License.Name) {
				t.Errorf("licenses %+v, want %+v", c.Licenses, tt.license)
			}
		})
	}
	if len(comps) != len(tests) || len(b.Components) != len(tests) {
		t.Errorf("%d components (%d distinct), want %d", len(b.Components), len(comps), len(tests))
	}
	for _, c := range b.Components {
		if strings.Contains(c.Name, "vereinos") || strings.Contains(c.Purl, "example.com/old") {
			t.Errorf("component %s should not be there", c.Purl)
		}
	}
	purls := make([]string, len(b.Components))
	for i, c := range b.Components {
		purls[i] = c.Purl
	}
	if !slices.IsSorted(purls) {
		t.Errorf("components not sorted by purl: %v", purls)
	}
	if len(b.Dependencies) != 1 || b.Dependencies[0].Ref != want.Purl || !slices.Equal(b.Dependencies[0].DependsOn, purls) {
		t.Errorf("dependencies = %+v", b.Dependencies)
	}

	// Another run, with the binaries in the other order: same bytes.
	args[7], args[8] = args[8], args[7]
	if _, second := generate(t, args...); !bytes.Equal(first, second) {
		t.Errorf("two runs differ:\n%s\n---\n%s", first, second)
	}
}

func TestBOMDebian(t *testing.T) {
	b, _ := generate(t, "-name", "vos-supervisor", "-version", "2026.11.0", "-time", "0", "go", "amd64", "deb", "busybox-static")
	c, ok := byPurl(b)["pkg:deb/debian/busybox-static"]
	if !ok || c.Type != "application" || c.Name != "busybox-static" || c.Version != "" || c.BOMRef != c.Purl ||
		len(c.Properties) != 1 || c.Properties[0].Name != "vereinos:use" {
		t.Fatalf("component = %+v (%v)", c, ok)
	}
	if !slices.Contains(b.Dependencies[0].DependsOn, c.Purl) {
		t.Errorf("dependsOn lacks %s", c.Purl)
	}
	// Only Debian packages are enough for an SBOM, too.
	if b, _ := generate(t, "-name", "p", "-version", "1", "-time", "0", "deb", "busybox-static"); len(b.Components) != 1 {
		t.Errorf("components = %+v", b.Components)
	}
}

func TestParseBuildInfo(t *testing.T) {
	tests := []struct {
		name, in string
		want     goBinary
		wantErr  bool
	}{
		{
			name: "replace with version",
			in:   buildInfoAmd64,
			want: goBinary{GoVersion: "1.27.3", Deps: []goModule{
				{Path: "github.com/google/uuid", Version: "v1.6.0", Sum: "h1:uuid="},
				{Path: "example.com/new", Version: "v1.2.0", Sum: "h1:new=", Replaces: "example.com/old@v1.0.0"},
				{Path: "modernc.org/sqlite", Version: "v1.40.0", Sum: "h1:sqlite="},
				{Path: "vereinos.org/vereinos/sdk", Version: "v0.0.0-00010101000000-000000000000", LocalDir: "./sdk"},
			}},
		},
		{
			name: "local replace, dep without sum, experiment in version",
			in: "bin: go1.27.3 X:nocoverageredesign\n\tpath\tx\n\tmod\tx\t(devel)\t\n\t=>\t../x\t\n" +
				"\tdep\tm\tv1.0.0\th1:m=\n\t=>\t../m\t\n\tdep\tn\tv0.1.0\n",
			want: goBinary{GoVersion: "1.27.3", Deps: []goModule{
				{Path: "m", Version: "v1.0.0", LocalDir: "../m"},
				{Path: "n", Version: "v0.1.0"},
			}},
		},
		{name: "no build info", in: "bin: could not read Go build info\n", wantErr: true},
		{name: "no path line", in: "bin: go1.27.3\n\tmod\tx\t(devel)\t\n", wantErr: true},
		{name: "empty", in: "", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseBuildInfo([]byte(tt.in))
			if (err != nil) != tt.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, tt.wantErr)
			}
			if tt.wantErr {
				return
			}
			if got.GoVersion != tt.want.GoVersion || !slices.Equal(got.Deps, tt.want.Deps) {
				t.Errorf("got %+v\nwant %+v", got, tt.want)
			}
		})
	}
}

func TestLockIntegrityBadHash(t *testing.T) {
	_, err := lockIntegrity(strings.NewReader("packages:\n\n  a@1.0.0:\n    resolution: {integrity: sha512-AAAA}\n"))
	if err == nil {
		t.Fatal("a short SHA-512 must be an error")
	}
}

func TestRunErrors(t *testing.T) {
	list, lock, _ := npmFixture(t)
	bad := writeFile(t, t.TempDir(), "bad.json", "{not json")
	base := []string{"-name", "p", "-version", "1", "-time", "0"}
	tests := []struct {
		name  string
		args  []string
		usage bool
	}{
		{"no name", []string{"-version", "1", "-time", "0", "go", "amd64"}, true},
		{"bad time", []string{"-name", "p", "-version", "1", "-time", "gestern", "go", "amd64"}, true},
		{"nothing to do", base, true},
		{"no section", append(slices.Clone(base), "amd64"), true},
		{"npm without lock", append(slices.Clone(base), "npm", list), true},
		{"lock without file", append(slices.Clone(base), "npm", list, "-lock"), true},
		{"unknown flag", append([]string{"-x"}, base...), true},
		{"bad Debian package", append(slices.Clone(base), "deb", "Busybox_static"), true},
		{"binary without build info", append(slices.Clone(base), "go", "plain"), false},
		{"broken JSON", append(slices.Clone(base), "npm", bad, "-lock", lock), false},
		{"missing lockfile", append(slices.Clone(base), "npm", list, "-lock", filepath.Join(t.TempDir(), "x")), false},
	}
	info := fakeBuildInfo(map[string]string{"amd64": buildInfoAmd64, "plain": "plain: not a Go executable\n"})
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out bytes.Buffer
			err := run(tt.args, &out, info)
			if err == nil {
				t.Fatal("no error")
			}
			var u usageError
			if errors.As(err, &u) != tt.usage {
				t.Errorf("usage error = %v, want %v (%v)", !tt.usage, tt.usage, err)
			}
			if out.Len() > 0 {
				t.Errorf("wrote output on error: %s", out.Bytes())
			}
		})
	}
}

// TestRealBinary builds programs and checks that every module go list
// says they link is in their SBOM, and the standard library. vos links no
// third-party module, vos-supervisor some.
func TestRealBinary(t *testing.T) {
	if testing.Short() {
		t.Skip("builds binaries")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		program    string
		minModules int
	}{{"vos", 0}, {"vos-supervisor", 1}} {
		t.Run(tt.program, func(t *testing.T) {
			pkg := "./core/cmd/" + tt.program
			bin := filepath.Join(t.TempDir(), tt.program)
			build := exec.Command("go", "build", "-trimpath", "-o", bin, pkg)
			build.Dir = root
			if out, err := build.CombinedOutput(); err != nil {
				t.Fatalf("go build: %v\n%s", err, out)
			}
			var out bytes.Buffer
			if err := run([]string{"-name", tt.program, "-version", "dev", "-time", "0", "go", bin}, &out, goVersionM); err != nil {
				t.Fatal(err)
			}
			var b bom
			if err := json.Unmarshal(out.Bytes(), &b); err != nil {
				t.Fatal(err)
			}
			comps := byPurl(b)

			list := exec.Command("go", "list", "-deps", "-f", "{{with .Module}}{{.Path}}@{{.Version}}{{end}}", pkg)
			list.Dir = root
			mods, err := list.Output()
			if err != nil {
				t.Fatalf("go list: %v", err)
			}
			want := map[string]bool{}
			for _, m := range strings.Fields(string(mods)) {
				if strings.HasPrefix(m, ownModule+"@") {
					continue
				}
				path, version, _ := strings.Cut(m, "@")
				want["pkg:golang/"+escape(path, true)+"@"+escape(version, false)] = true
			}
			for purl := range want {
				if _, ok := comps[purl]; !ok {
					t.Errorf("%s (go list) is not in the SBOM", purl)
				}
			}
			if len(want) < tt.minModules {
				t.Errorf("go list found %d third-party modules, want at least %d", len(want), tt.minModules)
			}
			stdlib := 0
			for p := range comps {
				if strings.HasPrefix(p, "pkg:golang/stdlib@") {
					stdlib++
				}
			}
			if stdlib != 1 || len(comps) != len(want)+1 {
				t.Errorf("%d stdlib and %d components, want 1 and %d", stdlib, len(comps), len(want)+1)
			}
		})
	}
}
