package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"VOS_CORE_URL": "http://core:8080/", "VOS_MODULE_URL": "https://finanzen-x.verein.example/",
		"VOS_OIDC_ISSUER": "https://verein.example/", "VOS_OIDC_CLIENT_ID": "finanzen", "VOS_OIDC_CLIENT_SECRET_FILE": "/run/secret",
		"FINANZEN_ADDR": ":9000", "FINANZEN_DATA": "/var/finanzen", "VOS_DATA_KEY_FILE": "/run/secrets/data_key", "VOS_RESTORED_AT_FILE": "/run/secrets/restored_at",
	}
	c := configFromEnv(func(k string) string { return env[k] })
	if c.coreURL != "http://core:8080" || c.moduleURL != "https://finanzen-x.verein.example" || c.issuer != "https://verein.example" ||
		c.addr != ":9000" || c.dataDir != "/var/finanzen" || c.moduleID != "finanzen" || c.version != "dev" || c.dataKeyFile != "/run/secrets/data_key" ||
		c.restoredAtFile != "/run/secrets/restored_at" || !c.signInConfigured() {
		t.Fatalf("%+v", c)
	}
	empty := configFromEnv(func(string) string { return "" })
	if empty.addr != ":8080" || empty.dataDir != "/data" || empty.dataKeyFile != "" || empty.restoredAtFile != "" || empty.signInConfigured() {
		t.Fatalf("defaults %+v", empty)
	}
}

func TestReadSecret(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good")
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(good, []byte(" s3cret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(empty, []byte("\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := readSecret(good); err != nil || s != "s3cret" {
		t.Fatalf("%q %v", s, err)
	}
	if _, err := readSecret(empty); err == nil {
		t.Fatal("empty secret accepted")
	}
	if _, err := readSecret(filepath.Join(dir, "none")); err == nil {
		t.Fatal("missing file accepted")
	}
}

// TestImports: the module uses the standard library, modernc.org/sqlite,
// its own packages, sdk/vosauth, sdk/vosdatakey and sdk/vosconform (the
// ledger inbox checks every page of a feed itself, F8-i) only; its tests may use
// the rest of sdk/ (the conformance checks). No new dependency, no core
// package, no other module.
func TestImports(t *testing.T) {
	const own = "github.com/vereinos/vereinos/modules/finanzen/"
	root := filepath.Join("..", "..")
	files := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return err
		}
		files++
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.ImportsOnly)
		if err != nil {
			return err
		}
		test := strings.HasSuffix(path, "_test.go") || strings.Contains(filepath.ToSlash(path), "/internal/fakecore/")
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			first, _, _ := strings.Cut(p, "/")
			switch {
			case strings.HasPrefix(p, own):
			case p == "github.com/vereinos/vereinos/sdk/vosauth", p == "github.com/vereinos/vereinos/sdk/vosdatakey",
				p == "github.com/vereinos/vereinos/sdk/vosconform":
			case test && strings.HasPrefix(p, "github.com/vereinos/vereinos/sdk/"):
			case p == "modernc.org/sqlite":
			case !strings.Contains(first, "."):
				// The standard library has no dot in its first element.
			default:
				t.Errorf("%s imports %s", path, p)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if files < 10 {
		t.Fatalf("only %d Go files found under %s", files, root)
	}
}
