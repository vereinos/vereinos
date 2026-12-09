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

// TestManifestRoleHints: module.json suggests kassenpruefer with exactly
// the right to read, under the ID and name of the same role in
// modules/finanzen/module.json; kassenwart, vorstand and spenden-lesen stay
// as they were (S7-ii AK 1).
func TestManifestRoleHints(t *testing.T) {
	own := readRoleHints(t, filepath.Join("..", "..", "module.json"))
	finanzen := readRoleHints(t, filepath.Join("..", "..", "..", "finanzen", "module.json"))

	tests := []struct {
		role   string
		name   map[string]string
		rights []string
	}{
		{"kassenwart", map[string]string{"de": "Kassenwart", "en": "Treasurer"}, []string{RightRead, RightManage, RightConfirm, RightSetup}},
		{"vorstand", map[string]string{"de": "Vorstand", "en": "Board"}, []string{RightRead, RightSetup}},
		{"spenden-lesen", map[string]string{"de": "Spenden ansehen", "en": "View donations"}, []string{RightRead}},
		{"kassenpruefer", finanzen["kassenpruefer"].Name, []string{RightRead}},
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

// TestRolesDocumented: the routes with spenden.lesen must be exactly those
// in readRoutes, so a new reading route fails here until the help (de/en),
// the README and the record of processing say what it shows; those texts
// name the suggested role, what it sees and that taking it over extends an
// existing role for all its holders (S7-ii, decision of 2026-11-30).
func TestRolesDocumented(t *testing.T) {
	// readRoutes are the routes with RightRead and the personal data each
	// shows; the texts below list all of it.
	readRoutes := map[string]string{
		"GET /api/settings":               "club data with the name of the signer",
		"GET /api/exemptions":             "notices of the tax office, none",
		"GET /api/exemptions/status":      "state of the notice, none",
		"GET /api/donors":                 "external donors with name, postcode and town; members as pseudonym",
		"GET /api/donors/{id}":            "the same for one donor",
		"GET /api/donations":              "donations per donor, details of gifts in kind",
		"GET /api/receipts":               "receipts without content: number, donor, day, amount, state",
		"GET /api/receipts/numbers":       "list of numbers, no names",
		"GET /api/receipts/numbers/print": "list of numbers to print, no names",
		"GET /api/simple-proofs":          "simplified proofs without content",
	}
	got := map[string]bool{}
	for _, rt := range (&server{}).routes() {
		if rt.right != RightRead {
			continue
		}
		got[rt.pattern] = true
		if _, ok := readRoutes[rt.pattern]; !ok {
			t.Errorf("%s needs %s but is not in readRoutes: add it and say what it shows in docs/hilfe/{de,en}/spenden.md, modules/spenden/README.md and docs/datenschutz/spenden.md", rt.pattern, RightRead)
		}
	}
	for p := range readRoutes {
		if !got[p] {
			t.Errorf("%s is in readRoutes but does not need %s: remove it and check the texts", p, RightRead)
		}
	}

	root := filepath.Join("..", "..", "..", "..")
	read := func(name string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	tests := []struct {
		file string
		want []string
	}{
		{"docs/hilfe/de/spenden.md", []string{"**Kassenprüfer**", "**Finanzen**",
			"Alle bisherigen Inhaber bekommen das Recht sofort, ohne neue Zuweisung", "wie vielen Personen die Funktion zugewiesen ist",
			"mit dem Namen der Person, die unterschreibt", "externe mit Namen, Postleitzahl und Ort", "Mitglieder nur als „Mitglied“",
			"alle Zuwendungen mit Tag, Betrag, Zahlart, Zweck", "bei Sachspenden Bezeichnung, Alter, Zustand, Kaufpreis und Notiz zur Wertermittlung",
			"Nummer, Spender, Tag, Betrag und Zustand, aber ohne Inhalt", "die Nummernliste, auch zum Drucken", "Eine CSV-Datei gibt es nicht",
			"Volle Anschriften, Vorschauen, Doppel und Drucke der Bestätigungen und Nachweise"}},
		{"docs/hilfe/en/spenden.md", []string{"**Auditor**", "**Finances**",
			"everyone who already holds it gets the right at once, without a new assignment", "how many people hold the role",
			"the name of the person who signs", "external ones with name, postcode and town", "members only as \"Member\"",
			"every donation with day, amount, method, purpose", "for gifts in kind description, age, condition, purchase price and the note on the valuation",
			"number, donor, day, amount and state, but without content", "the list of numbers, also to print", "There is no CSV file",
			"Full addresses, previews, copies and printouts of receipts and proofs"}},
		{"modules/spenden/README.md", []string{"Menügruppe „Finanzen“", "**Mindest-Kernversion:** das erste Release mit K-F1", "`kassenpruefer`",
			"Alle bisherigen Inhaber haben `spenden.lesen` sofort, ohne neue Zuweisung", "wie vielen Personen sie zugewiesen ist",
			"Eine CSV-Ausgabe gibt es nicht"}},
		{"docs/datenschutz/spenden.md", []string{"**Kassenprüfer** (`kassenpruefer`)", "soweit die Verwaltung den Vorschlag übernimmt",
			"Alle bisherigen Inhaber erhalten `spenden.lesen` sofort, ohne neue Zuweisung", "wie vielen Personen die Rolle zugewiesen ist",
			"den Namen der unterzeichnenden Person", "die Angaben zu Sachspenden", "die Nummernliste auch als Druckseite",
			"was die lesenden Routen des Moduls zeigen", "das Prüfprotokoll zeigt keine Route des Moduls"}},
	}
	for _, tt := range tests {
		t.Run(tt.file, func(t *testing.T) {
			text := read(tt.file)
			if strings.HasPrefix(tt.file, "docs/hilfe/") {
				if n := strings.Count(text, "\n"); n > 60 {
					t.Errorf("%d lines, at most 60", n)
				}
			}
			for _, w := range tt.want {
				if !strings.Contains(text, w) {
					t.Errorf("lacks %q", w)
				}
			}
		})
	}
	// The rows of the table name more than the routes show (S7-ii).
	if text := read("docs/datenschutz/spenden.md"); strings.Contains(text, "alles, was in der Tabelle oben") {
		t.Error("docs/datenschutz/spenden.md still says the readers see everything the table names")
	}
	// Every reading route is named in the README, so a new one shows up there.
	readme := read("modules/spenden/README.md")
	for p := range readRoutes {
		path := strings.TrimPrefix(p, "GET ")
		if !strings.Contains(readme, path) {
			t.Errorf("README does not name %s", p)
		}
	}
}
