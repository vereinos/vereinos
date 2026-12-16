package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// ownModule is the module of VereinOS itself: it is the program, not one
// of its components.
const ownModule = "vereinos.org/vereinos"

// workspacePrefix names the npm packages of the web workspace (web/* and modules/*/web).
const workspacePrefix = "@vereinos/"

// The parts of CycloneDX 1.6 the generator writes; field order is the
// order in the JSON.
type bom struct {
	Schema       string       `json:"$schema"`
	BOMFormat    string       `json:"bomFormat"`
	SpecVersion  string       `json:"specVersion"`
	Version      int          `json:"version"`
	Metadata     metadata     `json:"metadata"`
	Components   []component  `json:"components"`
	Dependencies []dependency `json:"dependencies"`
}

type metadata struct {
	Timestamp string    `json:"timestamp"`
	Tools     tools     `json:"tools"`
	Component component `json:"component"`
}

type tools struct {
	Components []component `json:"components"`
}

type component struct {
	BOMRef     string     `json:"bom-ref,omitempty"`
	Type       string     `json:"type"`
	Name       string     `json:"name"`
	Version    string     `json:"version,omitempty"`
	Purl       string     `json:"purl,omitempty"`
	Hashes     []hash     `json:"hashes,omitempty"`
	Licenses   []license  `json:"licenses,omitempty"`
	Properties []property `json:"properties,omitempty"`
}

type hash struct {
	Alg     string `json:"alg"`
	Content string `json:"content"`
}

// license is either an SPDX expression or, for what is not one (such as
// "SEE LICENSE IN …"), a name.
type license struct {
	Expression string       `json:"expression,omitempty"`
	License    *licenseName `json:"license,omitempty"`
}

type licenseName struct {
	Name string `json:"name"`
}

type property struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

type dependency struct {
	Ref       string   `json:"ref"`
	DependsOn []string `json:"dependsOn"`
}

// newBOM returns the SBOM of program name: comps deduplicated by purl and
// sorted, the program depending on each of them (go version -m knows no
// graph).
func newBOM(name, version string, unix int64, comps []component) bom {
	slices.SortStableFunc(comps, func(a, b component) int { return cmp.Compare(a.Purl, b.Purl) })
	comps = slices.CompactFunc(comps, func(a, b component) bool { return a.Purl == b.Purl })
	refs := make([]string, 0, len(comps))
	for i := range comps {
		comps[i].BOMRef = comps[i].Purl
		refs = append(refs, comps[i].Purl)
	}
	if comps == nil {
		comps = []component{}
	}
	purl := "pkg:generic/vereinos/" + escape(name, false) + "@" + escape(version, false)
	return bom{
		Schema:      "http://cyclonedx.org/schema/bom-1.6.schema.json",
		BOMFormat:   "CycloneDX",
		SpecVersion: "1.6",
		Version:     1,
		Metadata: metadata{
			Timestamp: time.Unix(unix, 0).UTC().Format(time.RFC3339),
			Tools:     tools{Components: []component{{Type: "application", Name: "packaging/sbom"}}},
			Component: component{BOMRef: purl, Type: "application", Name: name, Version: version, Purl: purl},
		},
		Components:   comps,
		Dependencies: []dependency{{Ref: purl, DependsOn: refs}},
	}
}

func write(w io.Writer, b bom) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(b); err != nil {
		return err
	}
	_, err := w.Write(buf.Bytes())
	return err
}

// escape percent-encodes s for a purl; slash keeps the segments of a
// namespace.
func escape(s string, slash bool) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9',
			c == '.', c == '-', c == '_', c == '~', slash && c == '/':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

// goModule is a dep line of `go version -m`, with its replacement.
type goModule struct {
	Path, Version, Sum string
	Replaces           string // path@version of the module it replaces
	LocalDir           string // directory of a local replacement
}

// goBinary is what `go version -m` reports about one binary.
type goBinary struct {
	GoVersion string
	Deps      []goModule
}

// parseBuildInfo reads the text of `go version -m <binary>`: a first line
// "<file>: go1.x.y", then tab-separated lines path, mod, dep, => and build.
// A => line replaces the dep (or mod) before it.
func parseBuildInfo(out []byte) (goBinary, error) {
	var bi goBinary
	sc := bufio.NewScanner(bytes.NewReader(out))
	sawPath := false
	last := -1 // index in bi.Deps of the latest dep, -1 after mod
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "\t") {
			if bi.GoVersion != "" || strings.TrimSpace(line) == "" {
				continue
			}
			i := strings.LastIndex(line, ": ")
			if i < 0 {
				return bi, fmt.Errorf("unexpected first line %q of go version -m", line)
			}
			v, _, _ := strings.Cut(strings.TrimSpace(line[i+2:]), " ")
			if !strings.HasPrefix(v, "go") {
				return bi, fmt.Errorf("no Go version in %q", line)
			}
			bi.GoVersion = strings.TrimPrefix(v, "go")
			continue
		}
		f := strings.Split(strings.TrimPrefix(line, "\t"), "\t")
		switch f[0] {
		case "path":
			sawPath = true
		case "mod":
			last = -1
		case "dep":
			if len(f) < 3 {
				return bi, fmt.Errorf("dep line %q without version", line)
			}
			m := goModule{Path: f[1], Version: f[2]}
			if len(f) > 3 {
				m.Sum = f[3]
			}
			bi.Deps = append(bi.Deps, m)
			last = len(bi.Deps) - 1
		case "=>":
			if last < 0 || len(f) < 2 {
				continue // a replaced main module is the program itself
			}
			d := &bi.Deps[last]
			if len(f) < 3 || f[2] == "" || f[2] == "(devel)" {
				// A local directory has no version of its own; the
				// component keeps the original's name, without its hash.
				d.LocalDir, d.Sum = f[1], ""
				continue
			}
			d.Replaces = d.Path + "@" + d.Version
			d.Path, d.Version, d.Sum = f[1], f[2], ""
			if len(f) > 3 {
				d.Sum = f[3]
			}
		}
	}
	if err := sc.Err(); err != nil {
		return bi, err
	}
	if bi.GoVersion == "" || !sawPath {
		return bi, errors.New("no Go build information (go version -m)")
	}
	return bi, nil
}

// goComponents returns the components of one binary: its modules except
// VereinOS itself, and the standard library.
func goComponents(bi goBinary) []component {
	comps := []component{{
		Type: "library", Name: "stdlib", Version: bi.GoVersion,
		Purl: "pkg:golang/stdlib@" + escape(bi.GoVersion, false),
	}}
	for _, d := range bi.Deps {
		if d.Path == ownModule || strings.HasPrefix(d.Path, ownModule+"/") {
			continue
		}
		c := component{
			Type: "library", Name: d.Path, Version: d.Version,
			Purl: "pkg:golang/" + escape(d.Path, true) + "@" + escape(d.Version, false),
		}
		if d.Sum != "" {
			c.Properties = append(c.Properties, property{Name: "go:h1", Value: d.Sum})
		}
		if d.Replaces != "" {
			c.Properties = append(c.Properties, property{Name: "go:replaces", Value: d.Replaces})
		}
		if d.LocalDir != "" {
			c.Properties = append(c.Properties, property{Name: "go:replace-dir", Value: d.LocalDir})
		}
		comps = append(comps, c)
	}
	return comps
}

// debName matches the name of a Debian package (Debian Policy 5.6.1).
var debName = regexp.MustCompile(`^[a-z0-9][a-z0-9+.-]+$`)

// debComponent is a package of Debian the program copies files of at run
// time. It is a dependency of the Debian package, so its version is the
// one installed on the server, not known when building.
func debComponent(name string) component {
	return component{
		Type: "application", Name: name, Purl: "pkg:deb/debian/" + escape(name, false),
		Properties: []property{{Name: "vereinos:use", Value: "Depends of the Debian package; used at run time in the installed version"}},
	}
}

// npmDep is a project or dependency in the output of
// `pnpm list --json --depth Infinity`.
type npmDep struct {
	Version      string             `json:"version"`
	Path         string             `json:"path"`
	Dependencies map[string]*npmDep `json:"dependencies"`
}

// npmComponents reads the output of `pnpm list --prod --json --depth
// Infinity` and returns its packages, without those of the workspace
// (whose dependencies it does include). integrity maps name@version to
// the SHA-512 in hex; the licence comes from the package's package.json.
func npmComponents(r io.Reader, integrity map[string]string) ([]component, error) {
	var projects []*npmDep
	if err := json.NewDecoder(r).Decode(&projects); err != nil {
		return nil, fmt.Errorf("read pnpm list output: %w", err)
	}
	var comps []component
	var walk func(deps map[string]*npmDep)
	walk = func(deps map[string]*npmDep) {
		for name, d := range deps {
			if d == nil {
				continue
			}
			if !strings.HasPrefix(name, workspacePrefix) {
				c := component{
					Type: "library", Name: name, Version: d.Version,
					Purl: "pkg:npm/" + escape(name, true) + "@" + escape(d.Version, false),
				}
				if h, ok := integrity[name+"@"+d.Version]; ok {
					c.Hashes = []hash{{Alg: "SHA-512", Content: h}}
				}
				if l := packageLicense(d.Path); l != "" {
					c.Licenses = []license{licenseOf(l)}
				}
				comps = append(comps, c)
			}
			walk(d.Dependencies)
		}
	}
	for _, p := range projects {
		if p != nil {
			walk(p.Dependencies)
		}
	}
	return comps, nil
}

// packageLicense returns the field license of dir/package.json when it is
// a string; old packages with an object or none give "".
func packageLicense(dir string) string {
	if dir == "" {
		return ""
	}
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return ""
	}
	var p struct {
		License json.RawMessage `json:"license"`
	}
	var s string
	if json.Unmarshal(data, &p) != nil || json.Unmarshal(p.License, &s) != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

// spdxID matches a licence id or exception of SPDX (with + for "or
// later").
var spdxID = regexp.MustCompile(`^[A-Za-z0-9.\-]+\+?$`)

// isSPDXExpression reports whether s looks like an SPDX expression: ids
// joined by AND, OR or WITH, with parentheses. npm's "SEE LICENSE IN …"
// and "UNLICENSED" do not.
func isSPDXExpression(s string) bool {
	if s == "UNLICENSED" {
		return false
	}
	tokens := strings.Fields(strings.NewReplacer("(", " ", ")", " ").Replace(s))
	if len(tokens)%2 == 0 {
		return false
	}
	for i, tok := range tokens {
		op := tok == "AND" || tok == "OR" || tok == "WITH"
		if (i%2 == 1) != op || (!op && !spdxID.MatchString(tok)) {
			return false
		}
	}
	return true
}

func licenseOf(s string) license {
	if isSPDXExpression(s) {
		return license{Expression: s}
	}
	return license{License: &licenseName{Name: s}}
}

// lockIntegrity reads the packages sections of a pnpm lockfile (v9) line
// by line and returns name@version → SHA-512 in hex for every package with
// a sha512 integrity.
func lockIntegrity(r io.Reader) (map[string]string, error) {
	out := map[string]string{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	inPackages := false
	key := ""
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		switch {
		case line == "---" || (line != "" && line[0] != ' ' && line[0] != '#'):
			inPackages = line == "packages:"
			key = ""
		case !inPackages:
		case strings.HasPrefix(line, "  ") && len(line) > 2 && line[2] != ' ':
			k := strings.TrimSpace(line)
			if i := strings.LastIndex(k, ":"); i > 0 {
				k = k[:i]
			}
			key = strings.Trim(k, `'"`)
		case key != "" && strings.HasPrefix(line, "    resolution:"):
			_, v, ok := strings.Cut(line, "integrity: ")
			if !ok {
				continue
			}
			v, _, _ = strings.Cut(v, ",")
			v = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(v), "}"))
			for _, sri := range strings.Fields(v) {
				b64, ok := strings.CutPrefix(sri, "sha512-")
				if !ok {
					continue
				}
				sum, err := base64.StdEncoding.DecodeString(b64)
				if err != nil || len(sum) != 64 {
					return nil, fmt.Errorf("line %d: integrity of %s is not a SHA-512", n, key)
				}
				out[key] = hex.EncodeToString(sum)
			}
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read lockfile: %w", err)
	}
	return out, nil
}
