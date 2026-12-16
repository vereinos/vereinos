package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	repoModule = "github.com/vereinos/vereinos/"
	ownPrefix  = repoModule + "modules/chat/"
)

// allowedImport reports whether a package of the chat module may import
// path: the standard library, the SQLite driver, its own packages and the
// contract in sdk/. Nothing else of the repository, above all nothing of
// the core: modules talk to the core only over its API.
func allowedImport(path string) bool {
	switch {
	case strings.HasPrefix(path, ownPrefix), strings.HasPrefix(path, repoModule+"sdk/"):
		return true
	case strings.HasPrefix(path, repoModule):
		return false
	case path == "modernc.org/sqlite":
		return true
	}
	first, _, _ := strings.Cut(path, "/")
	return !strings.Contains(first, ".")
}

func TestOnlyAllowedImports(t *testing.T) {
	cases := map[string]bool{
		"net/http":                                true,
		ownPrefix + "internal/store":              true,
		repoModule + "sdk/vosconform":             true,
		repoModule + "sdk/vosconform/conformtest": true,
		"modernc.org/sqlite":                      true,
		repoModule + "core/internal/modcall":      false,
		repoModule + "core/cmd/vos":               false,
		repoModule + "modules/imkerei/x":          false,
		"github.com/coreos/go-oidc/v3/oidc":       false,
		"golang.org/x/crypto/hkdf":                false,
	}
	for path, want := range cases {
		if allowedImport(path) != want {
			t.Fatalf("allowedImport(%q) = %v", path, !want)
		}
	}

	root := filepath.Join("..", "..")
	files := 0
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") {
			return err
		}
		f, err := parser.ParseFile(token.NewFileSet(), p, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		files++
		for _, imp := range f.Imports {
			path, _ := strconv.Unquote(imp.Path.Value)
			if !allowedImport(path) {
				t.Errorf("%s imports %s", p, path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 10 {
		t.Fatalf("only %d files checked", files)
	}
}
