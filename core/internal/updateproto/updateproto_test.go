package updateproto

import (
	"errors"
	"strings"
	"testing"
)

func TestValidVersion(t *testing.T) {
	for v, want := range map[string]bool{
		"2026.11.0": true, "2026.1.999": true, "2099.12.10": true,
		"2026.13.0": false, "2026.0.1": false, "2026.01.1": false, "2026.1.01": false, "2026.1.1000": false,
		"1999.1.0": false, "2026.1": false, "v2026.1.0": false, "2026.1.0\n": false, "": false, "dev+abc": false,
	} {
		if got := ValidVersion(v); got != want {
			t.Errorf("ValidVersion(%q) = %v, want %v", v, got, want)
		}
	}
}

func TestCompareVersions(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		want int
	}{
		{"2026.11.0", "2026.11.0", 0},
		{"2026.11.0", "2026.10.9", 1},
		{"2026.9.0", "2026.10.0", -1},
		{"2027.1.0", "2026.12.99", 1},
		{"2026.11.2", "2026.11.10", -1},
	} {
		if got := CompareVersions(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareVersions(%s, %s) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestSumOf(t *testing.T) {
	sum := strings.Repeat("ab", 32)
	other := strings.Repeat("cd", 32)
	name := DebName("2026.11.0", "amd64")
	for _, tc := range []struct {
		name, sums string
		ok         bool
	}{
		{"one line", sum + "  " + name + "\n" + other + "  install.sh\n", true},
		{"no line", other + "  install.sh\n", false},
		{"two lines", sum + "  " + name + "\n" + other + "  " + name + "\n", false},
		{"binary mode", sum + " *" + name + "\n", false},
		{"one blank", sum + " " + name + "\n", false},
		{"short hash", sum[:63] + "  " + name + "\n", false},
		{"upper case", strings.ToUpper(sum) + "  " + name + "\n", false},
		{"other arch", sum + "  " + DebName("2026.11.0", "arm64") + "\n", false},
		{"prefix", sum + "  x" + name + "\n", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SumOf([]byte(tc.sums), name)
			if tc.ok && (err != nil || got != sum) || !tc.ok && !errors.Is(err, ErrSums) {
				t.Fatalf("SumOf = %q, %v", got, err)
			}
		})
	}
}

func TestValidIDAndArch(t *testing.T) {
	if !ValidID("0123456789abcdef") || ValidID("0123456789ABCDEF") || ValidID("0123456789abcde") {
		t.Error("ValidID")
	}
	if !ValidArch("amd64") || !ValidArch("arm64") || ValidArch("../x") || ValidArch("") {
		t.Error("ValidArch")
	}
}
