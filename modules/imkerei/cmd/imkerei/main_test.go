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

	"github.com/vereinos/vereinos/modules/imkerei/internal/api"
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

// TestImports: the module uses the standard library, modernc.org/sqlite,
// its own packages and the contract in sdk/ only (no new dependency, no
// core package).
func TestImports(t *testing.T) {
	const own = "github.com/vereinos/vereinos/modules/imkerei/"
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
			case strings.HasPrefix(p, "github.com/vereinos/vereinos/sdk/"):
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
	calls     chan int
	n         int
	err       error
	deletions chan int
}

func (p *countingPurger) PurgeHolds(context.Context) (int, error) {
	p.calls <- 1
	return p.n, p.err
}

func (p *countingPurger) CollectFiles(context.Context) (int, error) { return 0, nil }

func (p *countingPurger) PurgeDeletions(context.Context) (int, error) {
	if p.deletions != nil {
		p.deletions <- 1
	}
	return 2, p.err
}

func (p *countingPurger) PurgeTasks(context.Context) (int, error) { return 0, p.err }

func (p *countingPurger) PurgeSales(context.Context) (int, int, error) {
	if p.deletions != nil {
		return 4, 5, p.err
	}
	return 0, 0, p.err
}

// TestPurgeHolds: the purge runs at once and at every tick, until the
// context ends; it logs the number only.
func TestPurgeHolds(t *testing.T) {
	var logs bytes.Buffer
	log := slog.New(slog.NewTextHandler(&logs, nil))
	ctx, cancel := context.WithCancel(context.Background())
	p := &countingPurger{calls: make(chan int, 4), n: 3, deletions: make(chan int, 4)}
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
	// The tombstones of deleted inspections go in the same run.
	if got := strings.Count(logs.String(), `tombstones of deleted inspections purged" count=2`); got != 2 || len(p.deletions) != 2 {
		t.Errorf("tombstones: %d runs, log %s", len(p.deletions), logs.String())
	}
	// Sales and customers too, by number only.
	if got := strings.Count(logs.String(), `sales and customers purged" sales=4 customers=5`); got != 2 {
		t.Errorf("sales: log %s", logs.String())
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
	if !strings.Contains(logs.String(), "purging held medicine records failed") ||
		!strings.Contains(logs.String(), "purging tombstones of deleted inspections failed") {
		t.Errorf("error not logged: %s", logs.String())
	}
}

// TestMapConfig: IMKEREI_MAP_TILES takes {z}, {x} and {y} only, https or
// http on the loopback (the test core); everything else stops the start.
func TestMapConfig(t *testing.T) {
	def := configFromEnv(func(string) string { return "" })
	if def.mapTiles != "https://tile.openstreetmap.org/{z}/{x}/{y}.png" || def.mapAttribution != "" {
		t.Fatalf("default map = %q %q", def.mapTiles, def.mapAttribution)
	}
	for _, tc := range []struct {
		name, tiles string
		origin      string // "" with ok: off
		ok          bool
	}{
		{"default", def.mapTiles, "https://tile.openstreetmap.org", true},
		{"off", "off", "", true},
		{"own https host", "https://Karte.Verein.example:8443/osm/{z}/{x}/{y}.png?key=abc", "https://karte.verein.example:8443", true},
		{"test core", "http://tiles-test2345.localhost:8399/{z}/{x}/{y}.png", "http://tiles-test2345.localhost:8399", true},
		{"localhost", "http://localhost:8080/{z}/{x}/{y}.png", "http://localhost:8080", true},
		{"loopback ip", "http://127.0.0.1:8080/{z}/{x}/{y}.png", "http://127.0.0.1:8080", true},
		{"loopback ipv6", "http://[::1]:8080/{z}/{x}/{y}.png", "http://[::1]:8080", true},
		{"http elsewhere", "http://example.org/{z}/{x}/{y}.png", "", false},
		{"http private ip", "http://192.168.1.2/{z}/{x}/{y}.png", "", false},
		{"http localhost lookalike", "http://localhost.example.org/{z}/{x}/{y}.png", "", false},
		{"no {z}", "https://tile.example/{x}/{y}.png", "", false},
		{"no {y}", "https://tile.example/{z}/{x}.png", "", false},
		{"subdomains", "https://{s}.tile.example/{z}/{x}/{y}.png", "", false},
		{"retina", "https://tile.example/{z}/{x}/{y}{r}.png", "", false},
		{"open brace", "https://tile.example/{z}/{x}/{y}.png?a={", "", false},
		{"no URL", "tiles", "", false},
		{"no host", "https:///{z}/{x}/{y}.png", "", false},
		{"relative", "/{z}/{x}/{y}.png", "", false},
		{"ftp", "ftp://tile.example/{z}/{x}/{y}.png", "", false},
		{"javascript", "javascript:{z}{x}{y}", "", false},
		{"credentials", "https://user:pw@tile.example/{z}/{x}/{y}.png", "", false},
		{"empty off", "OFF", "", false},
		{"semicolon in host", "https://a.example;object-src */{z}/{x}/{y}.png", "", false},
		{"semicolon no space", "https://a.example;script-src*/{z}/{x}/{y}.png", "", false},
		{"quote in host", "https://a.example'unsafe-inline'/{z}/{x}/{y}.png", "", false},
		{"comma in host", "https://a.example,b.example/{z}/{x}/{y}.png", "", false},
		{"wildcard host", "https://*.example/{z}/{x}/{y}.png", "", false},
		{"space in host", "https://a.example script-src/{z}/{x}/{y}.png", "", false},
		{"encoded space in host", "https://a.example%20data:/{z}/{x}/{y}.png", "", false},
		{"underscore in host", "https://a_b.example/{z}/{x}/{y}.png", "", false},
		{"ipv6 zone", "http://[fe80::1%25eth0]:8080/{z}/{x}/{y}.png", "", false},
		{"port zero", "https://tile.example:0/{z}/{x}/{y}.png", "", false},
		{"port too big", "https://tile.example:65536/{z}/{x}/{y}.png", "", false},
		{"port leading zero", "https://tile.example:08443/{z}/{x}/{y}.png", "", false},
		{"https ip", "https://203.0.113.7/{z}/{x}/{y}.png", "https://203.0.113.7", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m, err := mapConfig(tc.tiles, "Kacheln: Verein")
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "IMKEREI_MAP_TILES") {
					t.Fatalf("mapConfig(%q) = %+v, %v", tc.tiles, m, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("mapConfig(%q): %v", tc.tiles, err)
			}
			if tc.origin == "" {
				if m != nil {
					t.Fatalf("off: %+v", m)
				}
				return
			}
			if m == nil || m.Tiles != tc.tiles || m.Origin != tc.origin || m.Attribution != "Kacheln: Verein" {
				t.Fatalf("mapConfig(%q) = %+v", tc.tiles, m)
			}
		})
	}
}

// TestRunRefusesMapTiles: a wrong tile URL stops the start before the
// database opens (exit 1 in main).
func TestRunRefusesMapTiles(t *testing.T) {
	t.Setenv("IMKEREI_MAP_TILES", "http://example.org/{z}/{x}/{y}.png")
	t.Setenv("IMKEREI_DATA", t.TempDir())
	t.Setenv("IMKEREI_ADDR", "127.0.0.1:0")
	err := run(slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "IMKEREI_MAP_TILES") {
		t.Fatalf("run = %v", err)
	}
	if entries, _ := os.ReadDir(os.Getenv("IMKEREI_DATA")); len(entries) != 0 {
		t.Errorf("database opened before the check: %v", entries)
	}
}

// TestGeocoderConfig: IMKEREI_GEOCODER takes https or http on the loopback
// (the test core), a path but no query, fragment, credentials or
// placeholders; everything else stops the start. Without a map there is
// no address search.
func TestGeocoderConfig(t *testing.T) {
	def := configFromEnv(func(string) string { return "" })
	if def.geocoder != "https://nominatim.openstreetmap.org" {
		t.Fatalf("default geocoder = %q", def.geocoder)
	}
	osm := &api.MapConfig{Tiles: def.mapTiles, Origin: "https://tile.openstreetmap.org"}
	for _, tc := range []struct {
		name, raw   string
		url, origin string // "" with ok: off
		ok          bool
	}{
		{"default", def.geocoder, "https://nominatim.openstreetmap.org", "https://nominatim.openstreetmap.org", true},
		{"off", "off", "", "", true},
		{"own instance with path", "https://x/nominatim/", "https://x/nominatim", "https://x", true},
		{"upper case host", "https://Geo.Verein.example:8443/osm", "https://geo.verein.example:8443/osm", "https://geo.verein.example:8443", true},
		{"trailing slash", "https://geo.example/", "https://geo.example", "https://geo.example", true},
		{"test core", "http://geocoder-test2345.localhost:8399", "http://geocoder-test2345.localhost:8399", "http://geocoder-test2345.localhost:8399", true},
		{"localhost", "http://localhost:8080", "http://localhost:8080", "http://localhost:8080", true},
		{"loopback ipv6", "http://[::1]:8080/n", "http://[::1]:8080/n", "http://[::1]:8080", true},
		{"http elsewhere", "http://example.org", "", "", false},
		{"http localhost lookalike", "http://localhost.example.org", "", "", false},
		{"query", "https://geo.example/?key=abc", "", "", false},
		{"empty query", "https://geo.example/?", "", "", false},
		{"fragment", "https://geo.example/#x", "", "", false},
		{"credentials", "https://user:pw@geo.example", "", "", false},
		{"user only", "https://user@geo.example", "", "", false},
		{"placeholder", "https://geo.example/{q}", "", "", false},
		{"open brace", "https://geo.example/{", "", "", false},
		{"semicolon in host", "https://a.example;connect-src *", "", "", false},
		{"semicolon no space", "https://a.example;script-src*", "", "", false},
		{"space in host", "https://a.example script-src", "", "", false},
		{"space in path", "https://a.example/a b", "", "", false},
		{"quote in host", "https://a.example'unsafe-inline'", "", "", false},
		{"wildcard host", "https://*.example", "", "", false},
		{"encoded space in host", "https://a.example%20data:", "", "", false},
		{"port zero", "https://geo.example:0", "", "", false},
		{"ftp", "ftp://geo.example", "", "", false},
		{"javascript", "javascript:alert(1)", "", "", false},
		{"no URL", "nominatim", "", "", false},
		{"no host", "https:///search", "", "", false},
		{"upper case off", "OFF", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g, err := geocoderConfig(tc.raw, osm)
			if !tc.ok {
				if err == nil || !strings.Contains(err.Error(), "IMKEREI_GEOCODER") {
					t.Fatalf("geocoderConfig(%q) = %+v, %v", tc.raw, g, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("geocoderConfig(%q): %v", tc.raw, err)
			}
			if tc.url == "" {
				if g != nil {
					t.Fatalf("off: %+v", g)
				}
				return
			}
			if g == nil || g.URL != tc.url || g.Origin != tc.origin {
				t.Fatalf("geocoderConfig(%q) = %+v", tc.raw, g)
			}
		})
	}
	// The search sits above the map: map off is geocoder off, yet a wrong
	// URL still stops the start.
	if g, err := geocoderConfig(def.geocoder, nil); g != nil || err != nil {
		t.Errorf("map off: %+v, %v", g, err)
	}
	if _, err := geocoderConfig("http://example.org", nil); err == nil {
		t.Error("map off: a wrong URL passes")
	}
}

// TestRunRefusesGeocoder: a wrong geocoder stops the start before the
// database opens (exit 1 in main).
func TestRunRefusesGeocoder(t *testing.T) {
	t.Setenv("IMKEREI_GEOCODER", "https://geo.example/?key=1")
	t.Setenv("IMKEREI_DATA", t.TempDir())
	t.Setenv("IMKEREI_ADDR", "127.0.0.1:0")
	err := run(slog.New(slog.DiscardHandler))
	if err == nil || !strings.Contains(err.Error(), "IMKEREI_GEOCODER") {
		t.Fatalf("run = %v", err)
	}
	if entries, _ := os.ReadDir(os.Getenv("IMKEREI_DATA")); len(entries) != 0 {
		t.Errorf("database opened before the check: %v", entries)
	}
}

func TestMinFreeBytes(t *testing.T) {
	for _, tc := range []struct {
		in   string
		want uint64
		ok   bool
	}{
		{"", 512 << 20, true}, {"1", 1 << 20, true}, {"2048", 2048 << 20, true}, {"1048576", 1 << 40, true},
		{"0", 0, false}, {"-1", 0, false}, {"1.5", 0, false}, {"512MB", 0, false}, {"1048577", 0, false},
	} {
		got, err := minFreeBytes(tc.in)
		if (err == nil) != tc.ok || got != tc.want {
			t.Errorf("minFreeBytes(%q) = %d, %v", tc.in, got, err)
		}
	}
}
