package main

import (
	"bytes"
	"context"
	"errors"
	"go/parser"
	"go/token"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestConfigFromEnv(t *testing.T) {
	env := map[string]string{
		"VOS_CORE_URL":                "http://core:8080/",
		"VOS_MODULE_URL":              "https://imkerei-k7m2qx9a.verein.example",
		"VOS_OIDC_ISSUER":             "https://verein.example",
		"VOS_OIDC_CLIENT_ID":          "imkerei",
		"VOS_OIDC_CLIENT_SECRET_FILE": "/run/secrets/oidc_client_secret",
	}
	c := configFromEnv(func(k string) string { return env[k] })
	if c.moduleID != "imkerei" || c.addr != ":8080" || c.dataDir != "/data" || c.coreURL != "http://core:8080" || !c.signInConfigured() ||
		c.timezone != "Europe/Berlin" {
		t.Fatalf("config = %+v", c)
	}
	env["VOS_TIMEZONE"] = "UTC"
	if c := configFromEnv(func(k string) string { return env[k] }); c.timezone != "UTC" {
		t.Fatalf("timezone = %q", c.timezone)
	}
	delete(env, "VOS_OIDC_CLIENT_SECRET_FILE")
	if configFromEnv(func(k string) string { return env[k] }).signInConfigured() {
		t.Fatal("sign-in configured without secret file")
	}
}

// TestLoadZone: IANA names load, from the embedded tzdata as well; a
// wrong name or Local stops the start with the variable in the message.
func TestLoadZone(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"Europe/Berlin", true},
		{"UTC", true},
		{"America/New_York", true},
		{"Mars/Olympus", false},
		{"Local", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			loc, err := loadZone(tc.name)
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), `VOS_TIMEZONE "`+tc.name+`"`) {
					t.Fatalf("loadZone(%q) = %v, %v", tc.name, loc, err)
				}
				return
			}
			if err != nil || loc.String() != tc.name {
				t.Fatalf("loadZone(%q) = %v, %v", tc.name, loc, err)
			}
		})
	}
}

func TestReadSecret(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret")
	if err := os.WriteFile(path, []byte("abc\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if s, err := readSecret(path); err != nil || s != "abc" {
		t.Fatalf("secret %q, %v", s, err)
	}
	empty := filepath.Join(dir, "empty")
	if err := os.WriteFile(empty, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readSecret(empty); err == nil {
		t.Fatal("empty secret accepted")
	}
	if _, err := readSecret(filepath.Join(dir, "none")); err == nil {
		t.Fatal("missing file accepted")
	}
}

// TestImports: the module uses the standard library, modernc.org/sqlite
// and its own packages only (no new dependency, no core package).
func TestImports(t *testing.T) {
	const own = "codeberg.org/oerm/vereinos/modules/imkerei/"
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
		for _, imp := range f.Imports {
			p, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				return err
			}
			first, _, _ := strings.Cut(p, "/")
			switch {
			case strings.HasPrefix(p, own):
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

type countingPurger struct {
	calls chan int
	n     int
	err   error
}

func (p *countingPurger) PurgeHolds(context.Context) (int, error) {
	p.calls <- 1
	return p.n, p.err
}

// TestPurgeHolds: the purge runs at once and at every tick, until the
// context ends; it logs the number only.
func TestPurgeHolds(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	ctx, cancel := context.WithCancel(context.Background())
	p := &countingPurger{calls: make(chan int, 4), n: 3}
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() {
		purgeHolds(ctx, p, log, tick)
		close(done)
	}()
	<-p.calls
	tick <- time.Now()
	<-p.calls
	cancel()
	<-done
	if got := strings.Count(logs.String(), "count=3"); got != 2 {
		t.Errorf("log: %s", logs.String())
	}
	p = &countingPurger{calls: make(chan int, 4), err: errors.New("disk full")}
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	logs.Reset()
	purgeHolds(ctx, p, log, nil)
	if len(p.calls) != 1 || strings.Contains(logs.String(), "failed") {
		t.Errorf("after the end of the context: %d calls, log %s", len(p.calls), logs.String())
	}
	p = &countingPurger{calls: make(chan int, 4), err: errors.New("disk full")}
	ctx, cancel = context.WithCancel(context.Background())
	tick = make(chan time.Time)
	done = make(chan struct{})
	go func() {
		purgeHolds(ctx, p, log, tick)
		close(done)
	}()
	<-p.calls
	// The tick is taken once the first error is logged.
	tick <- time.Now()
	<-p.calls
	cancel()
	<-done
	if !strings.Contains(logs.String(), "purging held medicine records failed") {
		t.Errorf("error not logged: %s", logs.String())
	}
}
