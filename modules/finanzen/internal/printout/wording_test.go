package printout

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
)

// TestUIWording: the German texts of the overview in the UI
// (web/finanzen/src/locales/de.json, overview.*) say word for word what
// the page to print says: names, states, reasons, red sentences, the
// yellow sentence and the notes. The sentence on § 23a UStG with its
// amount of the year stays on paper only.
func TestUIWording(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/finanzen/src/locales/de.json")
	if err != nil {
		t.Fatalf("locales of the UI: %v", err)
	}
	var de struct {
		Overview struct {
			Light struct {
				Name   map[string]string `json:"name"`
				State  map[string]string `json:"state"`
				Reason map[string]string `json:"reason"`
				Red    map[string]string `json:"red"`
				Yellow string            `json:"yellow"`
			} `json:"light"`
			Notes map[string]string `json:"notes"`
		} `json:"overview"`
	}
	if err := json.Unmarshal(raw, &de); err != nil {
		t.Fatal(err)
	}
	ui := de.Overview.Light
	for _, tc := range []struct {
		name     string
		ui, want map[string]string
	}{
		{"name", ui.Name, lightNames},
		{"state", ui.State, stateWords},
		{"red", ui.Red, redNotes},
	} {
		if len(tc.ui) != len(tc.want) {
			t.Errorf("overview.light.%s has %d keys, want %d", tc.name, len(tc.ui), len(tc.want))
		}
		for k, want := range tc.want {
			if tc.ui[k] != want {
				t.Errorf("overview.light.%s.%s = %q, want %q", tc.name, k, tc.ui[k], want)
			}
		}
	}
	if len(ui.Reason) != len(reasonNotes) {
		t.Errorf("overview.light.reason has %d keys, want %d", len(ui.Reason), len(reasonNotes))
	}
	for k, want := range reasonNotes {
		// The year goes in as %d on paper, as {{year}} in the UI.
		if want = strings.ReplaceAll(want, "%d", "{{year}}"); ui.Reason[k] != want {
			t.Errorf("overview.light.reason.%s = %q, want %q", k, ui.Reason[k], want)
		}
	}
	if ui.Yellow != yellowNote {
		t.Errorf("overview.light.yellow = %q, want %q", ui.Yellow, yellowNote)
	}
	for k, want := range map[string]string{
		"title":             "Hinweise",
		"no_tax_advice":     NoTaxAdvice,
		"no_depreciation":   Depreciation,
		"vat_not_in_module": vatNote + ".",
	} {
		if de.Overview.Notes[k] != want {
			t.Errorf("overview.notes.%s = %q, want %q", k, de.Overview.Notes[k], want)
		}
	}
	if len(de.Overview.Notes) != 4 {
		t.Errorf("overview.notes has %d keys, want 4", len(de.Overview.Notes))
	}
	for _, s := range de.Overview.Notes {
		if strings.Contains(s, limits.LawVATAverage) {
			t.Errorf("the UI names %s: %q", limits.LawVATAverage, s)
		}
	}
}

// TestPlanWording: the German words of the section Soll und Ist on paper
// are the words of the UI (overview.plan.*, budget.body.*), the values
// on paper as %d and %s, in the UI as {{…}} (F5-iii-b AK 10).
func TestPlanWording(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/finanzen/src/locales/de.json")
	if err != nil {
		t.Fatalf("locales of the UI: %v", err)
	}
	var de struct {
		Overview struct {
			Plan struct {
				Title      string            `json:"title"`
				Head       string            `json:"head"`
				Latest     string            `json:"latest"`
				Yearly     string            `json:"yearly"`
				Planned    string            `json:"planned"`
				Actual     string            `json:"actual"`
				Diff       string            `json:"diff"`
				NotPlanned string            `json:"notPlanned"`
				More       map[string]string `json:"more"`
				Less       map[string]string `json:"less"`
				Equal      string            `json:"equal"`
				Empty      string            `json:"empty"`
				Total      string            `json:"total"`
			} `json:"plan"`
			Sums map[string]string `json:"sums"`
		} `json:"overview"`
		Budget struct {
			Body map[string]string `json:"body"`
		} `json:"budget"`
	}
	if err := json.Unmarshal(raw, &de); err != nil {
		t.Fatal(err)
	}
	// ui replaces the verbs of s in order with the names of the UI.
	ui := func(s string, names ...string) string {
		for _, n := range names {
			i := strings.IndexAny(s, "%")
			if i < 0 || i+1 >= len(s) {
				t.Fatalf("%q lacks a verb for %s", s, n)
			}
			s = s[:i] + "{{" + n + "}}" + s[i+2:]
		}
		return s
	}
	ui0 := de.Overview.Plan
	for _, tc := range []struct{ name, ui, paper string }{
		{"title", ui0.Title, ui(planTitle, "year")},
		{"head", ui0.Head, ui(planHead, "version", "day", "body")},
		{"latest", ui0.Latest, planLatest},
		{"yearly", ui0.Yearly, ui(planYearly, "day")},
		{"planned", ui0.Planned, planPlanned},
		{"actual", ui0.Actual, planActual},
		{"diff", ui0.Diff, planDiff},
		{"notPlanned", ui0.NotPlanned, ui(planNotPlanned, "amount")},
		{"equal", ui0.Equal, planEqual},
		{"empty", ui0.Empty, planEmpty},
		{"total", ui0.Total, planTotalHead},
	} {
		if tc.ui != tc.paper {
			t.Errorf("overview.plan.%s = %q, on paper %q", tc.name, tc.ui, tc.paper)
		}
	}
	for _, tc := range []struct {
		name     string
		ui, want map[string]string
	}{
		{"overview.plan.more", ui0.More, planMore},
		{"overview.plan.less", ui0.Less, planLess},
		{"overview.sums", de.Overview.Sums, dirNames},
		{"budget.body", de.Budget.Body, bodyNames},
	} {
		if len(tc.ui) != len(tc.want) {
			t.Errorf("%s has %d keys, want %d", tc.name, len(tc.ui), len(tc.want))
		}
		for k, want := range tc.want {
			if tc.ui[k] != want {
				t.Errorf("%s.%s = %q, on paper %q", tc.name, k, tc.ui[k], want)
			}
		}
	}
}
