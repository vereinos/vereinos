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
// the suggested roles auditor and board, what beitraege.lesen takes out of
// the system (report as CSV and printout, audit as CSV), what stays closed
// and that taking over extends an existing role for all its holders, within
// 60 lines a page; the README names the menu group and the least core
// version; the record of processing names both roles as recipients
// (B9-ii AK 7). None of them may claim the right excludes every printout:
// the report per department prints with beitraege.lesen (server.go). The
// routes with beitraege.lesen must be exactly those in readRoutes, so a new
// reading route fails here until the four texts say what it shows.
func TestRolesDocumented(t *testing.T) {
	// readRoutes are the routes with RightRead and the personal data each
	// shows; the four texts below list all of it.
	readRoutes := map[string]string{
		"GET /api/me":                       "rights of the session, no names",
		"GET /api/fee-types":                "fee types and current rates, none",
		"GET /api/members":                  "names and member numbers",
		"GET /api/settings":                 "creditor details of the club, IBAN masked",
		"GET /api/fee-rates":                "rates, none",
		"GET /api/reductions":               "kinds of reductions, none",
		"GET /api/member-reductions":        "reduction per member, period, date the proof was checked",
		"GET /api/payers":                   "payer and method per member",
		"GET /api/charges":                  "charges per member",
		"GET /api/charges/{id}":             "charge with history and payments",
		"GET /api/open-items":               "open items and credit per member",
		"GET /api/charge-history":           "history per member",
		"GET /api/mandates":                 "mandates with holder, reference, masked IBAN",
		"GET /api/mandates/{id}":            "mandate with holder, reference, masked IBAN, payers",
		"GET /api/mandates/{id}/prenotices": "pre-notifications per mandate",
		"GET /api/collections":              "collections",
		"GET /api/collections/{id}":         "collection items with return reason",
		"GET /api/audit-report":             "audit: sub, mandate reference, change",
		"GET /api/audit-report/csv":         "audit as CSV",
		"GET /api/department-report":        "report per department",
		"GET /api/department-report/csv":    "report per department as CSV",
		"GET /api/department-report/print":  "report per department to print",
	}
	got := map[string]bool{}
	for _, rt := range (&server{}).routes() {
		if rt.right != RightRead {
			continue
		}
		got[rt.pattern] = true
		if _, ok := readRoutes[rt.pattern]; !ok {
			t.Errorf("%s needs %s but is not in readRoutes: add it and say what it shows in docs/hilfe/{de,en}/beitraege.md {#rollen}, modules/beitraege/README.md and docs/datenschutz/beitraege.md", rt.pattern, RightRead)
		}
	}
	for p := range readRoutes {
		if !got[p] {
			t.Errorf("%s is in readRoutes but does not need %s: remove it and check the four texts", p, RightRead)
		}
	}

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
		wrong         string
	}{
		{"docs/hilfe/de/beitraege.md", "## Funktionen und Menü Finanzen {#rollen}", []string{"**Kassenprüfer**", "**Vorstand**", "verdeckter IBAN",
			"Abrechnung je Abteilung als CSV und zum Drucken", "Kassenprüfung als CSV", "Gläubigerdaten des Vereins (IBAN verdeckt)",
			"Die volle IBAN, das Mandatsformular", "Liste der Vorabankündigungen, die Lastschriftdatei und jede Änderung",
			"Alle bisherigen Inhaber bekommen das Recht sofort, ohne neue Zuweisung", "**Finanzen**",
			"Ermäßigungen je Mitglied mit Art, Zeitraum und Datum der Nachweisprüfung (nie der Nachweis selbst", "soziale Lage oder die Gesundheit"}, "die Druckseiten"},
		{"docs/hilfe/en/beitraege.md", "## Roles and the menu Finances {#rollen}", []string{"**Auditor**", "**Board**", "masked IBAN",
			"report per department as CSV and printout", "audit as CSV", "creditor details of the club (IBAN masked)",
			"The full IBAN, the mandate form", "list of pre-notifications, the debit file and every change",
			"everyone who already holds it gets the right at once, without a new assignment", "**Finances**",
			"reductions per member with type, period and the date the proof was checked (never the proof itself", "social situation or health"}, "the printouts"},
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
			if strings.Contains(section, tt.wrong) {
				t.Errorf("section still says %q is closed", tt.wrong)
			}
		})
	}
	readme := read("modules/beitraege/README.md")
	for _, w := range []string{"Menügruppe „Finanzen“", "**Mindest-Kernversion:** das erste Release mit K-F1 und K-F3", "`kassenpruefer`", "`vorstand`",
		"auch als CSV und Druckseite, `GET /api/department-report/csv` und `…/print`", "`GET /api/audit-report/csv` mit `sub`, Mandatsreferenz",
		"Gläubigerdaten des Vereins (`GET /api/settings`, IBAN verdeckt)", "die Druckseiten von Mandatsformular und Auskunft für Kontoinhaber",
		"die Lastschriftdatei", "Alle bisherigen Inhaber haben `beitraege.lesen` sofort, ohne neue Zuweisung",
		"Ermäßigungen je Mitglied (`GET /api/member-reductions`: welches Mitglied welche Ermäßigung hat", "Datum „Nachweis geprüft am“, nie der Nachweis selbst"} {
		if !strings.Contains(readme, w) {
			t.Errorf("README lacks %q", w)
		}
	}
	if strings.Contains(readme, "Nicht dabei: die volle IBAN, die Druckseiten und") {
		t.Error("README still says beitraege.lesen excludes every printout")
	}
	privacy := read("docs/datenschutz/beitraege.md")
	for _, w := range []string{"**Kassenprüfer** (`kassenpruefer`)", "**Vorstand** (`vorstand`)", "soweit die Verwaltung die Vorschläge übernimmt",
		"die Abrechnung je Abteilung als CSV und Druckseite", "die Kassenprüfung als CSV (Zeit, Konto-Kennung `sub`, Mandatsreferenz",
		"Gläubigerdaten des Vereins (Name, Anschrift, Gläubiger-ID, Konto nur verdeckt)",
		"die Druckseiten von Mandatsformular und Auskunft für Kontoinhaber", "die Lastschriftdatei und alle Schreibrechte",
		"Alle bisherigen Inhaber erhalten `beitraege.lesen` sofort, ohne neue Zuweisung",
		"Ermäßigungen je Mitglied mit Art (etwa „Sozialtarif“), Zeitraum und Datum der Nachweisprüfung, nie der Nachweis selbst",
		"schon die Art einer Ermäßigung kann Rückschlüsse auf die soziale Lage"} {
		if !strings.Contains(privacy, w) {
			t.Errorf("docs/datenschutz/beitraege.md lacks %q", w)
		}
	}
	if strings.Contains(privacy, "nicht die Druckseiten") {
		t.Error("docs/datenschutz/beitraege.md still says beitraege.lesen excludes every printout")
	}
}
