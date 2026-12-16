package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestCheck(t *testing.T) {
	tests := []struct {
		dir  string
		ok   bool
		want []string // lines of the output, in part
	}{
		// pl may add _few and _many next to _other; fr is still empty.
		{"valid", true, []string{"de 100 %", "fr 0 %", "pl 75 %"}},
		// 1: key only in de or only in en, empty text in de or en.
		{"only-de", false, []string{"de.json: app.extra: only in de"}},
		{"only-en", false, []string{"en.json: app.extra: only in en"}},
		{"empty-de", false, []string{"de.json: app.name: empty text"}},
		// 2: key of a language that en does not have.
		{"unknown-key", false, []string{"fr.json: app.nope: key not in en"}},
		{"plural-without-other", false, []string{"pl.json: hello_few: key not in en"}},
		// 3: placeholders differ from en, also for de.
		{"placeholder", false, []string{"pl.json: app.items_other: placeholders [anzahl], en has [count]"}},
		{"placeholder-de", false, []string{"de.json: app.items_other: placeholders [anzahl], en has [count]"}},
		// 4: broken JSON, values other than text, unknown codes, missing source.
		{"invalid-json", false, []string{"fr.json: invalid JSON"}},
		{"number", false, []string{"fr.json: app.name: value is neither text nor object"}},
		{"array", false, []string{"fr.json: app.name: value is neither text nor object"}},
		{"unknown-code", false, []string{"zh.json: unknown language code zh"}},
		{"missing-en", false, []string{"en.json is missing"}},
	}
	for _, tt := range tests {
		t.Run(tt.dir, func(t *testing.T) {
			var out strings.Builder
			ok := check(filepath.Join("testdata", tt.dir), &out)
			if ok != tt.ok {
				t.Errorf("check = %v, want %v\n%s", ok, tt.ok, out.String())
			}
			for _, w := range tt.want {
				if !strings.Contains(out.String(), w) {
					t.Errorf("output lacks %q:\n%s", w, out.String())
				}
			}
		})
	}
}

func TestCheckWebLocales(t *testing.T) {
	for _, dir := range []string{"web/app", "modules/chat/web", "modules/imkerei/web", "web/topbar"} {
		t.Run(dir, func(t *testing.T) {
			var out strings.Builder
			if !check(filepath.Join("..", "..", filepath.FromSlash(dir), "src", "locales"), &out) {
				t.Fatalf("%s locales:\n%s", dir, out.String())
			}
		})
	}
}

func TestPlaceholders(t *testing.T) {
	tests := []struct {
		text string
		want string
	}{
		{"no placeholder", ""},
		{"{{count}} of {{ total }}", "count total"},
		{"{{count}} and {{count}} again", "count"},
		{"{{date, datetime}} and {{- html}}", "date html"},
	}
	for _, tt := range tests {
		if got := strings.Join(placeholders(tt.text), " "); got != tt.want {
			t.Errorf("placeholders(%q) = %q, want %q", tt.text, got, tt.want)
		}
	}
}
