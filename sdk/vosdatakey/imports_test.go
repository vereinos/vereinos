package vosdatakey_test

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImports: modules import this package, so it may use the standard
// library and sdk/ only, never core/internal, a module or a new dependency.
func TestImports(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	if len(files) < 3 {
		t.Fatalf("only %d Go files found", len(files))
	}
	for _, path := range files {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatal(err)
			}
			first, _, _ := strings.Cut(p, "/")
			// The standard library has no dot in its first element.
			if strings.Contains(first, ".") && !strings.HasPrefix(p, "github.com/vereinos/vereinos/sdk/") {
				t.Errorf("%s imports %s", path, p)
			}
		}
	}
}
