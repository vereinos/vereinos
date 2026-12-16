package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// ownModule is the module of VereinOS itself; its code is under the EUPL
// and needs no third-party notice.
const ownModule = "vereinos.org/vereinos"

// workspacePrefix names the npm packages of the web workspace (web/* and modules/*/web).
const workspacePrefix = "@vereinos/"

// licencePrefixes are the beginnings of file names (upper-cased) in the
// root of a module or package that carry licence terms.
var licencePrefixes = []string{"LICENSE", "LICENCE", "COPYING", "NOTICE", "PATENTS"}

// component is one third-party module or package with the directory its
// licence files are read from.
type component struct {
	Name    string
	Version string
	Kind    string // "go" or "npm"
	Dir     string
}

func (c component) String() string { return c.Name + " " + c.Version + " (" + c.Kind + ")" }

// exception stands in for the licence files of a component that ships
// none (packaging/notices/exceptions.txt).
type exception struct {
	License string
	Reason  string
	Text    string
}

// goPackage is the part of `go list -json` the generator reads.
type goPackage struct {
	Standard bool
	Module   *goModule
}

type goModule struct {
	Path    string
	Version string
	Dir     string
	Main    bool
	Replace *goModule
}

// goComponents reads the JSON stream of `go list -deps -json` and returns
// the third-party modules in it; std reports whether a package of the
// standard library is among them.
func goComponents(r io.Reader) (comps []component, std bool, err error) {
	dec := json.NewDecoder(r)
	for {
		var p goPackage
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			return nil, false, fmt.Errorf("read go list output: %w", err)
		}
		if p.Standard {
			std = true
			continue
		}
		m := p.Module
		if m == nil || m.Main || m.Path == ownModule || strings.HasPrefix(m.Path, ownModule+"/") {
			continue
		}
		version, dir := m.Version, m.Dir
		if m.Replace != nil {
			if m.Replace.Version != "" {
				version = m.Replace.Version
			}
			dir = m.Replace.Dir
		}
		if dir == "" {
			return nil, false, fmt.Errorf("module %s %s is not in the module cache (go mod download)", m.Path, version)
		}
		comps = append(comps, component{Name: m.Path, Version: version, Kind: "go", Dir: dir})
	}
	return comps, std, nil
}

// npmDep is a project or dependency in the output of
// `pnpm list --json --depth Infinity`.
type npmDep struct {
	Name         string             `json:"name"`
	Version      string             `json:"version"`
	Path         string             `json:"path"`
	Dependencies map[string]*npmDep `json:"dependencies"`
}

// npmComponents reads the output of `pnpm list --prod --json --depth
// Infinity` and returns the packages in it, without the packages of the
// workspace (whose dependencies it does include).
func npmComponents(r io.Reader) ([]component, error) {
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
				comps = append(comps, component{Name: name, Version: d.Version, Kind: "npm", Dir: d.Path})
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

// readExceptions parses exceptions.txt: one component per line as
// "name | licence | reason | where the text is", # starts a comment.
func readExceptions(r io.Reader) (map[string]exception, error) {
	out := map[string]exception{}
	sc := bufio.NewScanner(r)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "|")
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		if len(f) != 4 || slices.Contains(f, "") {
			return nil, fmt.Errorf("exceptions line %d: want \"name | licence | reason | where the text is\"", n)
		}
		if _, dup := out[f[0]]; dup {
			return nil, fmt.Errorf("exceptions line %d: %s is listed twice", n, f[0])
		}
		out[f[0]] = exception{License: f[1], Reason: f[2], Text: f[3]}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read exceptions: %w", err)
	}
	return out, nil
}

// licenceFiles returns the names of the licence files in the root of dir,
// sorted.
func licenceFiles(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", dir, err)
	}
	var names []string
	for _, e := range entries {
		upper := strings.ToUpper(e.Name())
		if !slices.ContainsFunc(licencePrefixes, func(p string) bool { return strings.HasPrefix(upper, p) }) {
			continue
		}
		// Stat follows symbolic links (pnpm, module caches on other systems).
		fi, err := os.Stat(filepath.Join(dir, e.Name()))
		if err != nil || !fi.Mode().IsRegular() {
			continue
		}
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names, nil
}

// dedupe sorts comps by name, version and kind and keeps one of each; of
// several directories (pnpm keeps a package once per peer set) it keeps
// the first in sort order, so the result does not depend on input order.
func dedupe(comps []component) []component {
	slices.SortFunc(comps, func(a, b component) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Version, b.Version),
			cmp.Compare(a.Kind, b.Kind), cmp.Compare(a.Dir, b.Dir))
	})
	return slices.CompactFunc(comps, func(a, b component) bool {
		return a.Name == b.Name && a.Version == b.Version && a.Kind == b.Kind
	})
}

// missingError lists the components without licence file and exception.
type missingError []component

func (m missingError) Error() string {
	var b strings.Builder
	b.WriteString("no licence file (LICENSE, LICENCE, COPYING, NOTICE, PATENTS) and no entry in exceptions.txt for:")
	for _, c := range m {
		b.WriteString("\n  " + c.String())
	}
	return b.String()
}

const header = `Third-party components in VereinOS and their licence texts.
Generated by packaging/notices from go list and pnpm list; do not edit.
`

// render writes the notices of comps, sorted by name and version. It fails
// with a missingError, and writes nothing, when a component has neither a
// licence file nor an exception.
func render(w io.Writer, comps []component, exc map[string]exception) error {
	comps = dedupe(comps)
	var b bytes.Buffer
	b.WriteString(header)
	var missing missingError
	for _, c := range comps {
		names, err := licenceFiles(c.Dir)
		if err != nil {
			return fmt.Errorf("%s: %w", c, err)
		}
		fmt.Fprintf(&b, "\n== %s\n", c)
		if len(names) == 0 {
			e, ok := exc[c.Name]
			if !ok {
				missing = append(missing, c)
				continue
			}
			fmt.Fprintf(&b, "No licence file in the package (packaging/notices/exceptions.txt).\nLicence: %s\nReason: %s\nText: %s\n", e.License, e.Reason, e.Text)
			continue
		}
		for _, n := range names {
			data, err := os.ReadFile(filepath.Join(c.Dir, n))
			if err != nil {
				return fmt.Errorf("%s: %w", c, err)
			}
			data = bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
			fmt.Fprintf(&b, "-- %s\n", n)
			b.Write(data)
			if len(data) > 0 && data[len(data)-1] != '\n' {
				b.WriteByte('\n')
			}
		}
	}
	if len(missing) > 0 {
		return missing
	}
	_, err := w.Write(b.Bytes())
	return err
}
