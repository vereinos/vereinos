package api

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

type roleHint struct {
	Role   string            `json:"role"`
	Name   map[string]string `json:"name"`
	Rights []string          `json:"rights"`
}

func readRoleHints(t *testing.T, path string) map[string]roleHint {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Provides struct {
			RoleHints []roleHint `json:"role_hints"`
		} `json:"provides"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	out := map[string]roleHint{}
	for _, h := range m.Provides.RoleHints {
		if _, dup := out[h.Role]; dup {
			t.Fatalf("%s: role %q twice", path, h.Role)
		}
		out[h.Role] = h
	}
	return out
}

// TestManifestRoleHints: module.json suggests the roles kassenpruefer and
// vorstand with exactly the right to read, under the IDs and names of the
// same roles in modules/finanzen/module.json, so the administration sees
// one role per person across the group "Finanzen"; kassenwart and
// beitraege-lesen stay as they were (B9-ii AK 1).
func TestManifestRoleHints(t *testing.T) {
	own := readRoleHints(t, filepath.Join("..", "..", "module.json"))
	finanzen := readRoleHints(t, filepath.Join("..", "..", "..", "finanzen", "module.json"))

	tests := []struct {
		role   string
		name   map[string]string
		rights []string
	}{
		{"kassenwart", map[string]string{"de": "Kassenwart", "en": "Treasurer"}, []string{"beitraege.lesen", "beitraege.verwalten", "beitraege.einziehen", "beitraege.einrichten"}},
		{"beitraege-lesen", map[string]string{"de": "Beiträge ansehen", "en": "View membership fees"}, []string{"beitraege.lesen"}},
		{"kassenpruefer", finanzen["kassenpruefer"].Name, []string{"beitraege.lesen"}},
		{"vorstand", finanzen["vorstand"].Name, []string{"beitraege.lesen"}},
	}
	if len(own) != len(tests) {
		t.Errorf("%d role hints, want %d", len(own), len(tests))
	}
	for _, tt := range tests {
		t.Run(tt.role, func(t *testing.T) {
			got, ok := own[tt.role]
			if !ok {
				t.Fatal("missing")
			}
			if len(tt.name) != 2 || tt.name["de"] == "" || tt.name["en"] == "" {
				t.Fatalf("want name %v: not in modules/finanzen/module.json with de and en", tt.name)
			}
			if len(got.Name) != 2 || got.Name["de"] != tt.name["de"] || got.Name["en"] != tt.name["en"] {
				t.Errorf("name %v, want %v", got.Name, tt.name)
			}
			if !slices.Equal(got.Rights, tt.rights) {
				t.Errorf("rights %v, want %v", got.Rights, tt.rights)
			}
		})
	}
}

// TestRolesDocumented: the help (de/en) has the section {#rollen} naming
// the suggested roles auditor and board and what they do not see, within
// 60 lines a page; the README names the menu group and the least core
// version; the record of processing names both roles as recipients
// (B9-ii AK 7).
func TestRolesDocumented(t *testing.T) {
	root := filepath.Join("..", "..", "..", "..")
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tests := []struct {
		file, heading string
		want          []string
	}{
		{"docs/hilfe/de/beitraege.md", "## Rollen und Menü Finanzen {#rollen}", []string{"**Kassenprüfer**", "**Vorstand**", "verdeckter IBAN", "Die volle IBAN", "**Finanzen**"}},
		{"docs/hilfe/en/beitraege.md", "## Roles and the menu Finances {#rollen}", []string{"**Auditor**", "**Board**", "masked IBAN", "The full IBAN", "**Finances**"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			text := read(tt.file)
			if n := strings.Count(text, "\n"); n > 60 {
				t.Errorf("%d lines, at most 60", n)
			}
			_, section, ok := strings.Cut(text, tt.heading+"\n")
			if !ok {
				t.Fatalf("no section %q", tt.heading)
			}
			section, _, _ = strings.Cut(section, "\n## ")
			for _, w := range tt.want {
				if !strings.Contains(section, w) {
					t.Errorf("section lacks %q", w)
				}
			}
		})
	}
	readme := read("modules/beitraege/README.md")
	for _, w := range []string{"Menügruppe „Finanzen“", "**Mindest-Kernversion:** das erste Release mit K-F1 und K-F3", "`kassenpruefer`", "`vorstand`"} {
		if !strings.Contains(readme, w) {
			t.Errorf("README lacks %q", w)
		}
	}
	privacy := read("docs/datenschutz/beitraege.md")
	for _, w := range []string{"**Kassenprüfer** (`kassenpruefer`)", "**Vorstand** (`vorstand`)", "soweit die Verwaltung die Vorschläge übernimmt"} {
		if !strings.Contains(privacy, w) {
			t.Errorf("docs/datenschutz/beitraege.md lacks %q", w)
		}
	}
}
