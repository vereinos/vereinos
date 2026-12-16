package main

import (
	"go/parser"
	"go/token"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"VOS_CORE_URL": "http://core:8080/", "VOS_MODULE_URL": "https://spenden-x.verein.example/",
		"VOS_OIDC_ISSUER": "https://verein.example/", "VOS_OIDC_CLIENT_ID": "spenden", "VOS_OIDC_CLIENT_SECRET_FILE": "/run/secret",
		"SPENDEN_ADDR": ":9000", "SPENDEN_DATA": "/var/spenden", "VOS_DATA_KEY_FILE": "/run/secrets/data_key", "VOS_RESTORED_AT_FILE": "/run/secrets/restored_at",
	}
	c := configFromEnv(func(k string) string { return env[k] })
	if c.coreURL != "http://core:8080" || c.moduleURL != "https://spenden-x.verein.example" || c.issuer != "https://verein.example" ||
		c.addr != ":9000" || c.dataDir != "/var/spenden" || c.moduleID != "spenden" || c.version != "dev" || c.dataKeyFile != "/run/secrets/data_key" ||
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
// its own packages, sdk/vosauth and sdk/vosdatakey only; its tests may use
// the rest of sdk/ (the conformance checks). No new dependency, no core
// package, no other module.
func TestImports(t *testing.T) {
	const own = "github.com/vereinos/vereinos/modules/spenden/"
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
			case p == "github.com/vereinos/vereinos/sdk/vosauth", p == "github.com/vereinos/vereinos/sdk/vosdatakey":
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

// TestMailWorker: without module URL, core URL or secret the mails stay
// PENDING (no worker).
func TestMailWorker(t *testing.T) {
	client := &http.Client{Timeout: time.Second}
	full := config{coreURL: "http://core:8080", moduleURL: "https://spenden.verein.example", clientID: "spenden"}
	for _, tc := range []struct {
		name   string
		cfg    config
		secret string
		want   bool
	}{
		{"complete", full, "s", true},
		{"no module URL", config{coreURL: full.coreURL, clientID: full.clientID}, "s", false},
		{"no core URL", config{moduleURL: full.moduleURL, clientID: full.clientID}, "s", false},
		{"no secret", full, "", false},
	} {
		if got := mailWorker(tc.cfg, tc.secret, nil, nil, client, slog.Default()) != nil; got != tc.want {
			t.Errorf("%s: %v", tc.name, got)
		}
	}
}
