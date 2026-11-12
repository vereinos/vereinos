package i18n

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// listIn returns the quoted codes of the first list after start in the
// file at path (relative to the repository root).
func listIn(t *testing.T, path, start, end string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", path))
	if err != nil {
		t.Fatal(err)
	}
	m := regexp.MustCompile(`(?s)` + regexp.QuoteMeta(start) + `(.*?)` + regexp.QuoteMeta(end)).FindSubmatch(raw)
	if m == nil {
		t.Fatalf("%s: no list after %q", path, start)
	}
	var out []string
	for _, q := range regexp.MustCompile(`["']([A-Za-z-]+)["']`).FindAllSubmatch(m[1], -1) {
		out = append(out, string(q[1]))
	}
	return out
}

func TestCodesMatchCopies(t *testing.T) {
	for _, c := range []struct{ path, start, end string }{
		{"web/ui/src/lib/languages.ts", "export const LANGUAGES = [", "]"},
		{"scripts/i18ncheck/main.go", "var languages = []string{", "}"},
		{"core/internal/store/migrations/0033_account_language.sql", "language IN (", ")"},
		// account.language of the top bar; the first enum of the contract.
		{"sdk/contracts/topbar.v1.json", `"enum": [`, "]"},
	} {
		if got := listIn(t, c.path, c.start, c.end); !slices.Equal(got, Codes) {
			t.Errorf("%s: %v, want %v", c.path, got, Codes)
		}
	}
}

func TestValid(t *testing.T) {
	for _, tc := range []struct {
		code string
		want bool
	}{
		{"de", true},
		{"en", true},
		{"zh-Hans", true},
		{"ga", true},
		{"", false},
		{"DE", false},
		{"xx", false},
		{"zh-hans", false},
		{"de-DE", false},
		{"de ", false},
		{"../de", false},
	} {
		if got := Valid(tc.code); got != tc.want {
			t.Errorf("Valid(%q) = %v, want %v", tc.code, got, tc.want)
		}
	}
}

func TestNamesMatchWeb(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "web", "app", "src", "locales", "en.json"))
	if err != nil {
		t.Fatal(err)
	}
	var web struct {
		Language map[string]string `json:"language"`
	}
	if err := json.Unmarshal(raw, &web); err != nil {
		t.Fatal(err)
	}
	if !maps.Equal(names, web.Language) {
		t.Errorf("names = %v, web language = %v", names, web.Language)
	}
	for _, c := range Codes {
		if Name(c) == "" {
			t.Errorf("Name(%q) is empty", c)
		}
	}
	if got := Name("xx"); got != "" {
		t.Errorf("Name(xx) = %q", got)
	}
}
