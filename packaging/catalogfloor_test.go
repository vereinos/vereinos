package packaging

import (
	"errors"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// packaging/catalog-floor names the oldest core version whose supervisor
// must take the signed module catalog, and the commit of its tag;
// scripts/catalog-sign checks every manifest with the code of that commit
// and leaves out what it refuses. It rises only by pull request, together
// with a release note.

var floorLine = regexp.MustCompile(`^([0-9]{4}\.(1[0-2]|[1-9])\.(0|[1-9][0-9]*)) ([0-9a-f]{40}([0-9a-f]{24})?)$`)

// checkFloor checks the content of catalog-floor, exactly one line
// "<version> <commit>", the form scripts/catalog-sign reads, and returns
// both.
func checkFloor(raw string) (version, commit string, err error) {
	v, ok := strings.CutSuffix(raw, "\n")
	if !ok || strings.Contains(v, "\n") {
		return "", "", errors.New("not exactly one line")
	}
	m := floorLine.FindStringSubmatch(v)
	if m == nil {
		return "", "", errors.New(`not "YYYY.M.N <commit>"`)
	}
	return m[1], m[4], nil
}

func TestCatalogFloor(t *testing.T) {
	raw, err := os.ReadFile("catalog-floor")
	if err != nil {
		t.Fatal(err)
	}
	version, commit, err := checkFloor(string(raw))
	if err != nil {
		t.Fatalf("packaging/catalog-floor: %v", err)
	}
	if version != "2026.11.14" {
		t.Fatalf("packaging/catalog-floor names %s; it rises only together with a release note (CONTRIBUTING.md, Katalog signieren), then update this test", version)
	}
	// The tag must name the commit of the file. Without git or the tag
	// (the Go image, a shallow clone) only scripts/catalog-sign checks it.
	out, err := exec.Command("git", "rev-parse", "-q", "--verify", "refs/tags/v"+version+"^{commit}").Output()
	if err != nil {
		t.Logf("tag v%s not checked: %v", version, err)
		return
	}
	if tag := strings.TrimSpace(string(out)); tag != commit {
		t.Fatalf("the tag v%s points to %s, but packaging/catalog-floor names %s", version, tag, commit)
	}
}

func TestCheckFloor(t *testing.T) {
	const c = "9c0a6852d09f49cea02bc674b02f994f735e23e6"
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"2026.11.14 " + c + "\n", true},
		{"2027.1.0 " + c + "\n", true},
		{"2027.1.0 " + c + "0123456789abcdef01234567\n", true},
		{"", false},
		{"\n", false},
		{"2026.11.14\n", false},
		{"2026.11.14 " + c, false},
		{"2026.11.14 " + c + "\n2026.11.20 " + c + "\n", false},
		{"2026.11.14 " + c + "\n\n", false},
		{" 2026.11.14 " + c + "\n", false},
		{"2026.11.14  " + c + "\n", false},
		{"2026.11.14 " + c + " \n", false},
		{"2026.11.14 " + strings.ToUpper(c) + "\n", false},
		{"2026.11.14 " + c[:39] + "\n", false},
		{"2026.11.14 v2026.11.14\n", false},
		{"v2026.11.14 " + c + "\n", false},
		{"2026.11 " + c + "\n", false},
		{"2026.13.1 " + c + "\n", false},
		{"2026.11.014 " + c + "\n", false},
		{"26.11.14 " + c + "\n", false},
		{"latest " + c + "\n", false},
	} {
		if _, _, err := checkFloor(tc.raw); (err == nil) != tc.ok {
			t.Errorf("%q: %v, want ok %v", tc.raw, err, tc.ok)
		}
	}
}
