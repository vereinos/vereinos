package packaging

import (
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// The SDK is a Go module of its own (sdk/go.mod), so a module provider
// outside the repository pulls in the standard library only, not the core's
// dependencies. These tests hold the boundary: the SDK requires nothing,
// imports nothing of the root module and reads no file outside sdk/.

// sdkModule is the module path of sdk/.
const sdkModule = "vereinos.org/vereinos/sdk"

// goModDirectives returns the directives of a go.mod, one slice of fields
// each with the verb first; a block such as require ( … ) yields one
// directive per line.
func goModDirectives(data []byte) ([][]string, error) {
	var dirs [][]string
	block := ""
	for i, line := range strings.Split(string(data), "\n") {
		line, _, _ = strings.Cut(line, "//")
		f := strings.Fields(line)
		switch {
		case len(f) == 0:
		case block != "" && len(f) == 1 && f[0] == ")":
			block = ""
		case block != "":
			dirs = append(dirs, append([]string{block}, f...))
		case len(f) == 2 && f[1] == "(":
			block = f[0]
		case len(f) == 1:
			return nil, fmt.Errorf("line %d: %q has no arguments", i+1, line)
		default:
			dirs = append(dirs, f)
		}
	}
	if block != "" {
		return nil, fmt.Errorf("block %s is not closed", block)
	}
	return dirs, nil
}

// checkSDKGoMod: the go.mod of sdk/ names sdkModule and requires and
// replaces nothing.
func checkSDKGoMod(data []byte) error {
	dirs, err := goModDirectives(data)
	if err != nil {
		return err
	}
	var errs []error
	module := ""
	for _, d := range dirs {
		switch d[0] {
		case "module":
			module, _ = strconv.Unquote(d[1])
			if module == "" {
				module = d[1]
			}
		case "require", "replace", "tool":
			errs = append(errs, fmt.Errorf("%s: the SDK may depend on the standard library only", strings.Join(d, " ")))
		}
	}
	if module != sdkModule {
		errs = append(errs, fmt.Errorf("module %q, want %q", module, sdkModule))
	}
	return errors.Join(errs...)
}

// checkRootReplace: the root go.mod requires the SDK and resolves it from
// ./sdk, so the repository builds against its own SDK and never one from
// the module proxy.
func checkRootReplace(data []byte) error {
	dirs, err := goModDirectives(data)
	if err != nil {
		return err
	}
	required, replaced := false, false
	for _, d := range dirs {
		switch {
		case d[0] == "require" && len(d) >= 2 && d[1] == sdkModule:
			required = true
		case d[0] == "replace" && slices.Equal(d[1:], []string{sdkModule, "=>", "./sdk"}):
			replaced = true
		}
	}
	var errs []error
	if !required {
		errs = append(errs, errors.New("lacks require "+sdkModule))
	}
	if !replaced {
		errs = append(errs, errors.New("lacks replace "+sdkModule+" => ./sdk"))
	}
	return errors.Join(errs...)
}

// checkSDKSource checks the Go file name (slash-separated, from the
// repository root, under sdk/): it imports nothing of the root module but
// the SDK, and no string literal leads out of sdk/ by a relative path
// (such as "../../.." from sdk/vosauth/vosauthtest).
func checkSDKSource(name string, src []byte) error {
	f, err := parser.ParseFile(token.NewFileSet(), name, src, parser.SkipObjectResolution)
	if err != nil {
		return err
	}
	var errs []error
	for _, imp := range f.Imports {
		p, err := strconv.Unquote(imp.Path.Value)
		if err != nil {
			return err
		}
		if (p == "vereinos.org/vereinos" || strings.HasPrefix(p, "vereinos.org/vereinos/")) &&
			p != sdkModule && !strings.HasPrefix(p, sdkModule+"/") {
			errs = append(errs, fmt.Errorf("%s imports %s from outside the SDK module", name, p))
		}
	}
	dir := path.Dir(name)
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil || path.IsAbs(s) || !slices.Contains(strings.Split(s, "/"), "..") {
			return true
		}
		if p := path.Join(dir, s); p != "sdk" && !strings.HasPrefix(p, "sdk/") {
			errs = append(errs, fmt.Errorf("%s reads %q, outside sdk/", name, s))
		}
		return true
	})
	return errors.Join(errs...)
}

// TestSDKModule checks sdk/go.mod, the replace in the root go.mod and
// every Go file under sdk/.
func TestSDKModule(t *testing.T) {
	gomod, err := os.ReadFile("../sdk/go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkSDKGoMod(gomod); err != nil {
		t.Errorf("sdk/go.mod: %v", err)
	}
	root, err := os.ReadFile("../go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkRootReplace(root); err != nil {
		t.Errorf("go.mod: %v", err)
	}
	n := 0
	err = filepath.WalkDir("../sdk", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		n++
		if err := checkSDKSource(strings.TrimPrefix(filepath.ToSlash(p), "../"), src); err != nil {
			t.Error(err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n < 20 {
		t.Fatalf("only %d Go files found under sdk/", n)
	}
}

func TestCheckSDKGoMod(t *testing.T) {
	for _, tc := range []struct {
		name, gomod string
		ok          bool
	}{
		{"plain", "module vereinos.org/vereinos/sdk\n\ngo 1.27\n", true},
		{"quoted path, comment", "// the SDK\nmodule \"vereinos.org/vereinos/sdk\" // path\ngo 1.27\n", true},
		{"other path", "module vereinos.org/vereinos\ngo 1.27\n", false},
		{"no module line", "go 1.27\n", false},
		{"require", "module vereinos.org/vereinos/sdk\ngo 1.27\nrequire golang.org/x/crypto v0.57.0\n", false},
		{"require block", "module vereinos.org/vereinos/sdk\ngo 1.27\nrequire (\n\tgolang.org/x/crypto v0.57.0\n)\n", false},
		{"require of the root", "module vereinos.org/vereinos/sdk\nrequire vereinos.org/vereinos v0.0.0\n", false},
		{"replace", "module vereinos.org/vereinos/sdk\nreplace vereinos.org/vereinos => ../\n", false},
		{"open block", "module vereinos.org/vereinos/sdk\nrequire (\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkSDKGoMod([]byte(tc.gomod)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestCheckRootReplace(t *testing.T) {
	const req = "require vereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000\n"
	for _, tc := range []struct {
		name, gomod string
		ok          bool
	}{
		{"line", "module vereinos.org/vereinos\n" + req + "replace vereinos.org/vereinos/sdk => ./sdk\n", true},
		{"blocks", "module vereinos.org/vereinos\nrequire (\n\tvereinos.org/vereinos/sdk v0.0.0-00010101000000-000000000000\n)\nreplace (\n\tvereinos.org/vereinos/sdk => ./sdk\n)\n", true},
		{"no replace", "module vereinos.org/vereinos\n" + req, false},
		{"replace elsewhere", "module vereinos.org/vereinos\n" + req + "replace vereinos.org/vereinos/sdk => ../sdk\n", false},
		{"replace by a version", "module vereinos.org/vereinos\n" + req + "replace vereinos.org/vereinos/sdk => vereinos.org/vereinos/sdk v1.202612.0\n", false},
		{"no require", "module vereinos.org/vereinos\nreplace vereinos.org/vereinos/sdk => ./sdk\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkRootReplace([]byte(tc.gomod)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}

func TestCheckSDKSource(t *testing.T) {
	for _, tc := range []struct {
		name, file, src string
		ok              bool
	}{
		{"standard library and SDK", "sdk/vosauth/a.go", "package a\nimport (\n\t\"net/http\"\n\t\"vereinos.org/vereinos/sdk/vosdatakey\"\n)\n", true},
		{"core package", "sdk/vosauth/a.go", "package a\nimport _ \"vereinos.org/vereinos/core/internal/version\"\n", false},
		{"module package", "sdk/vosauth/a_test.go", "package a\nimport \"vereinos.org/vereinos/modules/chat/internal/fakecore\"\n", false},
		{"root module", "sdk/vosauth/a.go", "package a\nimport \"vereinos.org/vereinos\"\n", false},
		{"look-alike path", "sdk/vosauth/a.go", "package a\nimport \"vereinos.org/vereinos/sdkx\"\n", false},
		{"test data in sdk", "sdk/vosauth/a_test.go", "package a\nconst dir = \"../testdata/vos-call/\"\n", true},
		{"go.mod of the SDK", "sdk/vosconform/a_test.go", "package a\nvar name = `../go.mod`\n", true},
		{"repository root", "sdk/vosauth/vosauthtest/a_test.go", "package a\nconst root = \"../../..\"\n", false},
		{"core from sdk", "sdk/vosauth/a_test.go", "package a\nvar p = \"../../core/cmd\"\n", false},
		{"dots in text", "sdk/vosauth/a.go", "package a\nvar s = \"wait... and see ..\"\n", true},
		{"no Go", "sdk/vosauth/a.go", "packag a\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := checkSDKSource(tc.file, []byte(tc.src)); (err == nil) != tc.ok {
				t.Errorf("err = %v, want ok %v", err, tc.ok)
			}
		})
	}
}
