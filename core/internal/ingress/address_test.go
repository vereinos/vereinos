package ingress

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// dnsLabel is RFC 1035/1123 for the leftmost label: a–z, 0–9 and dashes,
// at most 63 characters, no dash at either end.
var dnsLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func TestEnsureAddressLabels(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	for _, id := range []string{"ab", "imkerei", "it-1a2b", "a" + strings.Repeat("b", 31)} {
		t.Run(id, func(t *testing.T) {
			label, err := EnsureAddress(ctx, st, id)
			if err != nil {
				t.Fatal(err)
			}
			if !regexp.MustCompile(`^` + regexp.QuoteMeta(id) + `-[a-hjkmnp-z2-9]{8}$`).MatchString(label) {
				t.Errorf("label %q does not fit <id>-<8 random characters>", label)
			}
			if len(label) > 63 || !dnsLabel.MatchString(label) || !ValidAddress(id, label) {
				t.Errorf("label %q is no DNS label or address", label)
			}
		})
	}
	for _, id := range []string{"ab-", "core", "Imkerei", "a", ""} {
		if _, err := EnsureAddress(ctx, st, id); !errors.Is(err, ErrNotDNSLabel) {
			t.Errorf("EnsureAddress(%q) = %v, want ErrNotDNSLabel", id, err)
		}
	}
}

func TestRandomSuffixDistinct(t *testing.T) {
	seen := make(map[string]bool, 1000)
	for range 1000 {
		s, err := randomSuffix()
		if err != nil {
			t.Fatal(err)
		}
		if len(s) != addressRandLen || strings.Trim(s, addressAlphabet) != "" {
			t.Fatalf("suffix %q", s)
		}
		if seen[s] {
			t.Fatalf("suffix %q drawn twice", s)
		}
		seen[s] = true
	}
}

func TestValidAddress(t *testing.T) {
	for _, tc := range []struct {
		id, label string
		want      bool
	}{
		{"imkerei", "imkerei-k7m2qx9a", true},
		{"it-1a2b", "it-1a2b-23456789", true},
		{"imkerei", "imkerei", false},
		{"imkerei", "imkerei-", false},
		{"imkerei", "imkerei-k7m2qx9", false},
		{"imkerei", "imkerei-k7m2qx9ab", false},
		{"imkerei", "imkerei-k7m2qx90", false}, // 0 is not in the alphabet
		{"imkerei", "imkerei-k7m2qxla", false}, // nor l
		{"imkerei", "imkerei-K7M2QX9A", false},
		{"imkerei", "kasse-k7m2qx9a", false},
		{"ab-", "ab--k7m2qx9a", false},
	} {
		if got := ValidAddress(tc.id, tc.label); got != tc.want {
			t.Errorf("ValidAddress(%q, %q) = %v, want %v", tc.id, tc.label, got, tc.want)
		}
	}
}

// seq returns the given suffixes in turn and counts the calls.
func seq(suffixes ...string) (func() (string, error), *int) {
	n := 0
	return func() (string, error) {
		s := suffixes[min(n, len(suffixes)-1)]
		n++
		return s, nil
	}, &n
}

func TestEnsureAddressCollision(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	now := time.Date(2026, 10, 24, 9, 0, 0, 0, time.UTC)
	gen, _ := seq("k7m2qx9a")
	first, err := ensureAddress(ctx, st, "imkerei", gen, now)
	if err != nil || first != "imkerei-k7m2qx9a" {
		t.Fatalf("first: %q, %v", first, err)
	}
	// The label is unique across modules, so force a collision through a
	// row that holds the label of another ID.
	if _, err := st.DB().Exec(`INSERT INTO module_addresses (module_id, label, created_at) VALUES ('other', 'kasse-23456789', 'x')`); err != nil {
		t.Fatal(err)
	}
	gen, n := seq("23456789", "23456789", "abcdefgh")
	label, err := ensureAddress(ctx, st, "kasse", gen, now)
	if err != nil || label != "kasse-abcdefgh" || *n != 3 {
		t.Fatalf("after collisions: %q, %v, %d draws", label, err, *n)
	}
	// Always the same taken label: an error after 5 draws, nothing stored.
	gen, n = seq("23456789")
	if _, err := st.DB().Exec(`INSERT INTO module_addresses (module_id, label, created_at) VALUES ('third', 'kasse2-23456789', 'x')`); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureAddress(ctx, st, "kasse2", gen, now); !errors.Is(err, ErrAddressCollision) || *n != addressTries {
		t.Fatalf("always colliding: %v after %d draws", err, *n)
	}
	if _, err := Address(ctx, st, "kasse2"); !errors.Is(err, ErrNoAddress) {
		t.Fatalf("address stored: %v", err)
	}
	// Errors of the source stop at once.
	boom := errors.New("no entropy")
	if _, err := ensureAddress(ctx, st, "kasse3", func() (string, error) { return "", boom }, now); !errors.Is(err, boom) {
		t.Fatalf("source error: %v", err)
	}
	// An invalid draw is refused instead of stored.
	if _, err := ensureAddress(ctx, st, "kasse3", func() (string, error) { return "0000000O", nil }, now); err == nil {
		t.Fatal("stored an invalid label")
	}
}

// The address stays until the OIDC client goes; a new client gets a new
// one.
func TestAddressLifecycle(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	if _, err := Address(ctx, st, "imkerei"); !errors.Is(err, ErrNoAddress) {
		t.Fatalf("before: %v", err)
	}
	label, err := EnsureAddress(ctx, st, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	if again, err := EnsureAddress(ctx, st, "imkerei"); err != nil || again != label {
		t.Fatalf("again: %q, %v; want %q", again, err, label)
	}
	if got, err := Address(ctx, st, "imkerei"); err != nil || got != label {
		t.Fatalf("Address = %q, %v", got, err)
	}
	// Without client, DropUnusedAddress removes it.
	if err := DropUnusedAddress(ctx, st, "imkerei"); err != nil {
		t.Fatal(err)
	}
	if _, err := Address(ctx, st, "imkerei"); !errors.Is(err, ErrNoAddress) {
		t.Fatalf("after drop: %v", err)
	}
	label, err = EnsureAddress(ctx, st, "imkerei")
	if err != nil {
		t.Fatal(err)
	}
	addClient(t, st, testManifest("imkerei", &manifest.Ingress{Port: 3000, Path: "/"}))
	// With client, it stays.
	if err := DropUnusedAddress(ctx, st, "imkerei"); err != nil {
		t.Fatal(err)
	}
	if got, err := Address(ctx, st, "imkerei"); err != nil || got != label {
		t.Fatalf("dropped although the client exists: %q, %v", got, err)
	}
	addrs, err := Addresses(ctx, st)
	if err != nil || len(addrs) != 1 || addrs["imkerei"] != label {
		t.Fatalf("Addresses = %v, %v", addrs, err)
	}
	if _, err := st.DB().Exec(`DELETE FROM oidc_clients WHERE id = 'imkerei'`); err != nil {
		t.Fatal(err)
	}
	if _, err := Address(ctx, st, "imkerei"); !errors.Is(err, ErrNoAddress) {
		t.Fatalf("after the client was removed: %v", err)
	}
	next, err := EnsureAddress(ctx, st, "imkerei")
	if err != nil || next == label {
		t.Fatalf("new installation: %q, %v; old %q", next, err, label)
	}
}
