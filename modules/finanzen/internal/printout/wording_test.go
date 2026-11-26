package printout

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/limits"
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
