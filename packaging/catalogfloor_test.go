package packaging

import (
	"errors"
	"os"
	"regexp"
	"strings"
	"testing"
)

// packaging/catalog-floor names the oldest core version whose supervisor
// must take the signed module catalog; scripts/catalog-sign checks every
// manifest with the tag v<floor> and leaves out what it refuses. It rises
// only by pull request, together with a release note.

var floorVersion = regexp.MustCompile(`^[0-9]{4}\.(1[0-2]|[1-9])\.(0|[1-9][0-9]*)$`)

// checkFloor checks the content of catalog-floor: exactly one line with a
// calendar version, the form scripts/catalog-sign reads.
func checkFloor(raw string) error {
	v, ok := strings.CutSuffix(raw, "\n")
	if !ok || strings.Contains(v, "\n") {
		return errors.New("not exactly one line")
	}
	if !floorVersion.MatchString(v) {
		return errors.New("not a version YYYY.M.N")
	}
	return nil
}

func TestCatalogFloor(t *testing.T) {
	raw, err := os.ReadFile("catalog-floor")
	if err != nil {
		t.Fatal(err)
	}
	if err := checkFloor(string(raw)); err != nil {
		t.Fatalf("packaging/catalog-floor: %v", err)
	}
	if string(raw) != "2026.11.14\n" {
		t.Fatalf("packaging/catalog-floor is %q; it rises only together with a release note (CONTRIBUTING.md, Katalog signieren), then update this test", raw)
	}
}

func TestCheckFloor(t *testing.T) {
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"2026.11.14\n", true},
		{"2027.1.0\n", true},
		{"", false},
		{"\n", false},
		{"2026.11.14", false},
		{"2026.11.14\n2026.11.20\n", false},
		{"2026.11.14\n\n", false},
		{" 2026.11.14\n", false},
		{"v2026.11.14\n", false},
		{"2026.11\n", false},
		{"2026.13.1\n", false},
		{"2026.11.014\n", false},
		{"26.11.14\n", false},
		{"latest\n", false},
	} {
		if err := checkFloor(tc.raw); (err == nil) != tc.ok {
			t.Errorf("%q: %v, want ok %v", tc.raw, err, tc.ok)
		}
	}
}
