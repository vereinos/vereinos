package ingress

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func TestValidLabel(t *testing.T) {
	for id, want := range map[string]bool{
		"imkerei": true, "it-1a2b": true, "ab": true,
		"ab-": false, "imkerei-": false, "core": false, "Imkerei": false, "a.b": false, "": false,
	} {
		if got := ValidLabel(id); got != want {
			t.Errorf("ValidLabel(%q) = %v, want %v", id, got, want)
		}
	}
}

func TestModuleURL(t *testing.T) {
	for pub, want := range map[string]string{
		"http://localhost:8300":        "http://imkerei-k7m2qx9a.localhost:8300/",
		"https://verein.example":       "https://imkerei-k7m2qx9a.verein.example/",
		"https://Verein.Example:8443":  "https://imkerei-k7m2qx9a.verein.example:8443/",
		"https://verein.example./":     "https://imkerei-k7m2qx9a.verein.example/",
		"http://verein.localhost:8300": "http://imkerei-k7m2qx9a.verein.localhost:8300/",
	} {
		if got, err := ModuleURL(pub, "imkerei-k7m2qx9a"); err != nil || got != want {
			t.Errorf("ModuleURL(%q) = %q, %v; want %q", pub, got, err, want)
		}
	}
}

// Hosts reads the current entries, without a restart, and lists only
// addresses with their random part.
func TestHosts(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	const pub = "https://Verein.Example:8443"
	check := func(label string, want ...string) {
		t.Helper()
		got, err := Hosts(ctx, st, pub)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Hosts = %q, %v; want %q", got, err, want)
		}
		probes := []string{"imkerei.verein.example", "IMKEREI.verein.example.", "kasse.verein.example", "verein.example", "evil.example"}
		if label != "" {
			probes = append(probes, label+".verein.example", strings.ToUpper(label)+".verein.example.", "x."+label+".verein.example")
		}
		for _, h := range probes {
			ok, err := HostAllowed(ctx, st, pub, h)
			// Case and a trailing dot do not matter.
			wantOK := slices.Contains(want, strings.TrimSuffix(strings.ToLower(h), "."))
			if err != nil || ok != wantOK {
				t.Errorf("HostAllowed(%q) = %v, %v; want %v", h, ok, err, wantOK)
			}
		}
	}
	check("", "verein.example")
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	label, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	check(label, label+".verein.example", "verein.example")
	if ok, _ := HostAllowed(ctx, st, pub, "IMKEREI.verein.example"); ok {
		t.Fatal("the module ID alone is allowed")
	}
	if ok, _ := HostAllowed(ctx, st, pub, strings.ToUpper(label)+".verein.example."); !ok {
		t.Fatal("the address in capitals with trailing dot is not allowed")
	}
	if err := Remove(ctx, st, log, cli, "imkerei"); err != nil {
		t.Fatal(err)
	}
	check(label, "verein.example")

	// An entry without address (from before 0016) has no host.
	if _, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().Exec(`DELETE FROM module_addresses`); err != nil {
		t.Fatal(err)
	}
	check(label, "verein.example")

	label, err = Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	check(label, label+".verein.example", "verein.example")
	if _, err := st.DB().Exec(`DELETE FROM oidc_clients WHERE id = 'imkerei'`); err != nil {
		t.Fatal(err)
	}
	check(label, "verein.example")

	// An IP address has no subdomains.
	if got, err := Hosts(ctx, st, "https://10.0.0.2"); err != nil || !slices.Equal(got, []string{"10.0.0.2"}) {
		t.Fatalf("IP: %q, %v", got, err)
	}
	if _, err := Hosts(ctx, st, "verein.example"); err == nil {
		t.Fatal("accepted a public URL without scheme")
	}
}

// Hosts are sorted across several modules.
func TestHostsSorted(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"verein.example"}
	for _, id := range []string{"zoo", "imkerei", "kasse"} {
		addClient(t, st, testManifest(id, &manifest.Ingress{Port: 3000, Path: "/"}))
		label, err := Set(ctx, st, log, cli, id, "http://"+id+":3000", time.Now())
		if err != nil {
			t.Fatal(err)
		}
		want = append(want, label+".verein.example")
	}
	slices.Sort(want)
	if got, err := Hosts(ctx, st, "https://verein.example"); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Hosts = %q, %v; want %q", got, err, want)
	}
}

// With public_url http://<name>.localhost the module hosts are subdomains
// of the core host, so they belong to the same site.
func TestHostsLocalhostSubdomain(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	const pub = "http://verein.localhost:8300"
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	label, err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	want := []string{label + ".verein.localhost", "verein.localhost"}
	if got, err := Hosts(ctx, st, pub); err != nil || !slices.Equal(got, want) {
		t.Fatalf("Hosts = %q, %v; want %q", got, err, want)
	}
	for h, wantOK := range map[string]bool{
		label + ".verein.localhost": true,
		"verein.localhost":          true,
		label + ".localhost":        false,
		"localhost":                 false,
	} {
		if ok, err := HostAllowed(ctx, st, pub, h); err != nil || ok != wantOK {
			t.Errorf("HostAllowed(%q) = %v, %v; want %v", h, ok, err, wantOK)
		}
	}
}

func TestSetRefusesNonLabel(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	addClient(t, st, testManifest("ab-", &manifest.Ingress{Port: 3000, Path: "/"}))
	if _, err := Set(ctx, st, log, cli, "ab-", "http://ab:3000", time.Now()); !errors.Is(err, ErrNotDNSLabel) {
		t.Fatalf("Set: %v", err)
	}
}
