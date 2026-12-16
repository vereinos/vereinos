package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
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
		"VOS_CORE_URL": "http://core:8080/", "VOS_MODULE_URL": "https://beitraege-x.verein.example/",
		"VOS_OIDC_ISSUER": "https://verein.example/", "VOS_OIDC_CLIENT_ID": "beitraege", "VOS_OIDC_CLIENT_SECRET_FILE": "/run/secret",
		"BEITRAEGE_ADDR": ":9000", "VOS_TIMEZONE": "Europe/Vienna", "VOS_DATA_KEY_FILE": "/run/secrets/data_key", "VOS_RESTORED_AT_FILE": "/run/secrets/restored_at",
	}
	c := configFromEnv(func(k string) string { return env[k] })
	if c.coreURL != "http://core:8080" || c.moduleURL != "https://beitraege-x.verein.example" || c.issuer != "https://verein.example" ||
		c.addr != ":9000" || c.dataDir != "/data" || c.moduleID != "beitraege" || c.version != "dev" || c.timezone != "Europe/Vienna" || c.dataKeyFile != "/run/secrets/data_key" || c.restoredAtFile != "/run/secrets/restored_at" || !c.signInConfigured() {
		t.Fatalf("%+v", c)
	}
	empty := configFromEnv(func(string) string { return "" })
	if empty.addr != ":8080" || empty.timezone != "Europe/Berlin" || empty.dataKeyFile != "" || empty.restoredAtFile != "" || empty.signInConfigured() {
		t.Fatalf("defaults %+v", empty)
	}
}

func TestLoadZone(t *testing.T) {
	for _, tc := range []struct {
		name string
		ok   bool
	}{
		{"Europe/Berlin", true},
		{"UTC", true},
		{"Europe/Vienna", true},
		{"Local", false},
		{"Mars/Olympus", false},
	} {
		if _, err := loadZone(tc.name); (err == nil) != tc.ok {
			t.Errorf("%q: %v", tc.name, err)
		}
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
	const own = "github.com/vereinos/vereinos/modules/beitraege/"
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

type fakePurger struct {
	results     []store.Purged
	mandates    []store.PurgedMandates
	collections []store.PurgedCollections
	ledger      []int
	expired     []int
	err         error
	calls       int
	// order records the calls of the first round.
	order []string
}

func (p *fakePurger) PurgeCharges(context.Context) (store.Purged, error) {
	p.calls++
	if p.err != nil {
		return store.Purged{}, p.err
	}
	return p.results[min(p.calls, len(p.results))-1], nil
}

func (p *fakePurger) ExpireMandates(context.Context) (int, error) {
	p.order = append(p.order, "expire")
	if p.err != nil {
		return 0, p.err
	}
	return p.expired[min(p.calls, len(p.expired))-1], nil
}

func (p *fakePurger) PurgeMandates(context.Context) (store.PurgedMandates, error) {
	p.order = append(p.order, "purge")
	if p.err != nil {
		return store.PurgedMandates{}, p.err
	}
	return p.mandates[min(p.calls, len(p.mandates))-1], nil
}

func (p *fakePurger) PurgeCollections(context.Context) (store.PurgedCollections, error) {
	p.order = append(p.order, "collections")
	if p.err != nil {
		return store.PurgedCollections{}, p.err
	}
	return p.collections[min(p.calls, len(p.collections))-1], nil
}

func (p *fakePurger) PurgeLedger(context.Context) (int, error) {
	p.order = append(p.order, "ledger")
	if p.err != nil {
		return 0, p.err
	}
	return p.ledger[min(p.calls, len(p.ledger))-1], nil
}

// TestPurge: the purge of charges, mandates, collections and the ledger
// feed runs at once and at
// every tick, and logs only numbers.
func TestPurge(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewJSONHandler(&buf, nil))
	p := &fakePurger{results: []store.Purged{{}, {Keys: 2, Charges: 5, Payments: 3, Holds: 1}},
		mandates: []store.PurgedMandates{{}, {Mandates: 4, Audit: 6}}, expired: []int{0, 7},
		collections: []store.PurgedCollections{{}, {Collections: 8, Items: 9}}, ledger: []int{0, 11}}
	ctx, cancel := context.WithCancel(context.Background())
	tick := make(chan time.Time)
	done := make(chan struct{})
	go func() { purge(ctx, p, log, tick); close(done) }()
	tick <- time.Now()
	cancel()
	<-done
	if p.calls != 2 {
		t.Fatalf("calls %d", p.calls)
	}
	out := buf.String()
	if strings.Count(out, "charges purged") != 1 || !strings.Contains(out, `"keys":2,"charges":5,"payments":3,"holds":1`) ||
		strings.Count(out, "mandates purged") != 1 || !strings.Contains(out, `"mandates":4,"audit":6`) ||
		strings.Count(out, "mandates expired") != 1 || !strings.Contains(out, `"mandates":7}`) ||
		strings.Count(out, "collections purged") != 1 || !strings.Contains(out, `"collections":8,"items":9`) ||
		strings.Count(out, "ledger feed purged") != 1 || !strings.Contains(out, `"entries":11}`) {
		t.Fatalf("log %s", out)
	}
	// Expiry runs before the purge, so that an expired mandate past its
	// retention goes the same day.
	if fmt.Sprint(p.order[:4]) != "[expire purge collections ledger]" {
		t.Fatalf("order %v", p.order)
	}
	buf.Reset()
	failing := &fakePurger{err: errors.New("store: purge charges: disk")}
	ctx, cancel = context.WithCancel(context.Background())
	cancel()
	purge(ctx, failing, log, nil)
	if failing.calls != 1 || strings.Contains(buf.String(), "failed") {
		t.Fatalf("an error after the end is logged: %s", buf.String())
	}
}
