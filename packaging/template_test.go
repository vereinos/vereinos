package packaging

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// templates/module is the start of a module of one's own. It must show
// the module boundary: its own Go module that needs only the SDK, and
// sources that import the standard library, the SDK and the root package
// of the template (it embeds module.json), nothing else.
// It is never published, so no release, catalog or pin names it.

// templateDir is the template, from the repository root.
const templateDir = "templates/module"

// checkTemplateGoMod: the go.mod of the template is no module of this
// repository, requires only the SDK and replaces it only by ../../sdk.
func checkTemplateGoMod(data []byte) (module string, err error) {
	dirs, err := goModDirectives(data)
	if err != nil {
		return "", err
	}
	var errs []error
	for _, d := range dirs {
		switch {
		case d[0] == "module" && len(d) >= 2:
			module = strings.Trim(d[1], `"`)
		case d[0] == "require" && len(d) >= 2 && d[1] != sdkModule:
			errs = append(errs, fmt.Errorf("require %s: the template may depend on the SDK only", d[1]))
		case d[0] == "replace" && !slices.Equal(d[1:], []string{sdkModule, "=>", "../../sdk"}):
			errs = append(errs, fmt.Errorf("%s: the template replaces only the SDK by ../../sdk", strings.Join(d, " ")))
		case d[0] == "tool":
			errs = append(errs, fmt.Errorf("%s: the template has no tools", strings.Join(d, " ")))
		}
	}
	switch {
	case module == "":
		errs = append(errs, errors.New("no module line"))
	case module == "vereinos.org/vereinos" || strings.HasPrefix(module, "vereinos.org/vereinos/"):
		errs = append(errs, fmt.Errorf("module %s is a path of VereinOS; a copy gets a path of its own", module))
	}
	return module, errors.Join(errs...)
}

// checkTemplateSource: name imports only the standard library (no dot
// in the first element of the path), packages of the SDK and own, the
// module path of the template itself.
func checkTemplateSource(name, own string, src []byte) error {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.ImportsOnly)
	if err != nil {
		return err
	}
	var errs []error
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return err
		}
		first, _, _ := strings.Cut(p, "/")
		if !strings.Contains(first, ".") || p == own || p == sdkModule || strings.HasPrefix(p, sdkModule+"/") {
			continue
		}
		errs = append(errs, fmt.Errorf("%s imports %s; the template may use the standard library, the SDK and its own root package only", name, p))
	}
	return errors.Join(errs...)
}

// TestTemplateModule checks go.mod and every Go file of the template.
func TestTemplateModule(t *testing.T) {
	root := filepath.Join(repoRoot, templateDir)
	gomod, err := os.ReadFile(filepath.Join(root, "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	own, err := checkTemplateGoMod(gomod)
	if err != nil {
		t.Errorf("%s/go.mod: %v", templateDir, err)
	}
	n := 0
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n++
		rel, err := filepath.Rel(repoRoot, p)
		if err != nil {
			return err
		}
		if err := checkTemplateSource(filepath.ToSlash(rel), own, src); err != nil {
			t.Error(err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Fatalf("only %d Go files found under %s", n, templateDir)
	}
}

// TestTemplateNotPublished: release, catalog and pins take modules/*
// only; none of them names the template or its id.
func TestTemplateNotPublished(t *testing.T) {
	for _, f := range []string{"packaging/module-images.json", "packaging/write-catalog", "packaging/write-pins", "packaging/unreleased-modules", "scripts/release"} {
		content := read(t, filepath.Join(repoRoot, f))
		for _, word := range []string{"templates/", "beispiel"} {
			if strings.Contains(content, word) {
				t.Errorf("%s names %q; the template is never published", f, word)
			}
		}
	}
}

func TestCheckTemplateGoMod(t *testing.T) {
	const req = "require vereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000\n"
	const repl = "replace vereinos.org/vereinos/sdk => ../../sdk\n"
	for _, tc := range []struct {
		name, gomod string
		ok          bool
	}{
		{"template", "module example.org/vereinos-beispiel\ngo 1.27\n" + req + repl, true},
		{"copy with a version", "module example.org/acme-lager\ngo 1.27\nrequire vereinos.org/vereinos/sdk v0.0.0-20261217000000-0123456789ab\n", true},
		{"path of the repository", "module vereinos.org/vereinos/templates/module\n" + req + repl, false},
		{"no module line", "go 1.27\n" + req, false},
		{"other require", "module example.org/x\n" + req + "require golang.org/x/crypto v0.57.0\n", false},
		{"require of the root", "module example.org/x\nrequire (\n\tvereinos.org/vereinos v0.0.0\n)\n", false},
		{"replace of the root", "module example.org/x\n" + req + "replace vereinos.org/vereinos => ../..\n", false},
		{"tool", "module example.org/x\n" + req + "tool golang.org/x/tools/cmd/stringer\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := checkTemplateGoMod([]byte(tc.gomod)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestCheckTemplateSource(t *testing.T) {
	for _, tc := range []struct {
		name, src string
		ok        bool
	}{
		{"standard library and SDK", "package main\nimport (\n\t\"net/http\"\n\t\"vereinos.org/vereinos/sdk/vosauth\"\n\t\"vereinos.org/vereinos/sdk/vosconform/conformtest\"\n)\n", true},
		{"own root package", "package main\nimport beispiel \"example.org/vereinos-beispiel\"\n", true},
		{"look-alike of the own path", "package main\nimport \"example.org/vereinos-beispielx\"\n", false},
		{"other package below the own path", "package main\nimport \"example.org/vereinos-beispiel/cmd/beispiel\"\n", false},
		{"core package", "package main\nimport _ \"vereinos.org/vereinos/core/internal/version\"\n", false},
		{"core command", "package main\nimport \"vereinos.org/vereinos/core/cmd/vos\"\n", false},
		{"module package", "package main\nimport \"vereinos.org/vereinos/modules/chat/internal/fakecore\"\n", false},
		{"look-alike of the SDK", "package main\nimport \"vereinos.org/vereinos/sdkx\"\n", false},
		{"third party", "package main\nimport \"github.com/coreos/go-oidc/v3/oidc\"\n", false},
		{"no Go", "packag main\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkTemplateSource("templates/module/cmd/beispiel/a.go", "example.org/vereinos-beispiel", []byte(tc.src)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}
