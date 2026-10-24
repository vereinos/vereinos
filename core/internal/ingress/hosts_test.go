package ingress

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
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
		"http://localhost:8300":       "http://imkerei.localhost:8300/",
		"https://verein.example":      "https://imkerei.verein.example/",
		"https://Verein.Example:8443": "https://imkerei.verein.example:8443/",
	} {
		if got, err := ModuleURL(pub, "imkerei"); err != nil || got != want {
			t.Errorf("ModuleURL(%q) = %q, %v; want %q", pub, got, err, want)
		}
	}
}

// Hosts reads the current entries, without a restart.
func TestHosts(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	const pub = "https://Verein.Example:8443"
	check := func(want ...string) {
		t.Helper()
		got, err := Hosts(ctx, st, pub)
		if err != nil || !slices.Equal(got, want) {
			t.Fatalf("Hosts = %q, %v; want %q", got, err, want)
		}
		for _, h := range []string{"imkerei.verein.example", "IMKEREI.verein.example.", "kasse.verein.example", "verein.example", "evil.example", "x.imkerei.verein.example"} {
			ok, err := HostAllowed(ctx, st, pub, h)
			// Case and a trailing dot do not matter.
			wantOK := slices.Contains(want, strings.TrimSuffix(strings.ToLower(h), "."))
			if err != nil || ok != wantOK {
				t.Errorf("HostAllowed(%q) = %v, %v; want %v", h, ok, err, wantOK)
			}
		}
	}
	check("verein.example")
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	if err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now()); err != nil {
		t.Fatal(err)
	}
	check("imkerei.verein.example", "verein.example")
	if err := Remove(ctx, st, log, cli, "imkerei"); err != nil {
		t.Fatal(err)
	}
	check("verein.example")

	if err := Set(ctx, st, log, cli, "imkerei", "http://imkerei:3000", time.Now()); err != nil {
		t.Fatal(err)
	}
	check("imkerei.verein.example", "verein.example")
	if _, err := st.DB().Exec(`DELETE FROM oidc_clients WHERE id = 'imkerei'`); err != nil {
		t.Fatal(err)
	}
	check("verein.example")

	// An IP address has no subdomains.
	if got, err := Hosts(ctx, st, "https://10.0.0.2"); err != nil || !slices.Equal(got, []string{"10.0.0.2"}) {
		t.Fatalf("IP: %q, %v", got, err)
	}
	if _, err := Hosts(ctx, st, "verein.example"); err == nil {
		t.Fatal("accepted a public URL without scheme")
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
	if err := Set(ctx, st, log, cli, "ab-", "http://ab:3000", time.Now()); !errors.Is(err, ErrNotDNSLabel) {
		t.Fatalf("Set: %v", err)
	}
}
