package printout

import (
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// reservesOverview is overview(false) with three reserves with moves, a
// name with markup and one without moves.
func reservesOverview(exceeds bool) store.Overview {
	o := overview(false)
	o.Reserves = store.ReserveYear{Year: 2026, FundsCents: 1_530_000, Hints: []string{store.HintTimelyUseExempt, store.HintFreeCap},
		Reserves: []store.ReserveInYear{
			{Reserve: store.Reserve{ID: "r1", Kind: store.ReservePurpose, Name: "Neues Vereinsheim", HasMoves: true},
				ReserveFigures: store.ReserveFigures{OpeningCents: 500_000, AllocatedCents: 200_000, ClosingCents: 700_000}},
			{Reserve: store.Reserve{ID: "r2", Kind: store.ReserveReplacement, Name: "<b>Rasenmäher</b>", HasMoves: true},
				ReserveFigures: store.ReserveFigures{OpeningCents: 120_000, ReleasedCents: 120_000}},
			{Reserve: store.Reserve{ID: "r3", Kind: store.ReserveFree, Name: "Freie Rücklage", HasMoves: true},
				ReserveFigures: store.ReserveFigures{AllocatedCents: 30_000, ClosingCents: 30_000}},
			{Reserve: store.Reserve{ID: "r4", Kind: store.ReserveFree, Name: "Ohne Beschluss"}},
		},
		Totals: store.ReserveFigures{OpeningCents: 620_000, AllocatedCents: 230_000, ReleasedCents: 120_000, ClosingCents: 730_000},
	}
	if exceeds {
		o.Reserves.FundsCents = 700_000
		o.Reserves.Hints = append(o.Reserves.Hints, store.HintExceedsFunds)
	}
	return o
}

// TestReportReserves: the section Rücklagen after Soll und Ist and before
// Buchungskette, a row per reserve with a move, the sum, the sentence on
// bookings and, with exceeds_funds, the one on the funds; the name is
// escaped (AK 9).
func TestReportReserves(t *testing.T) {
	page, err := Report(reservesOverview(true), "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	golden(t, "report_reserves.html", s)
	inOrder(t, s, "<h2>Gesamt</h2>", "<h2>Rücklagen (§ 62 AO)</h2>",
		"<p>Rücklagen sind Beschlüsse, keine Buchungen; sie ändern Bestände und Überschuss nicht.</p>",
		"<p>Die Rücklagen sind nicht Gegenstand der Kassenprüfung.</p>",
		"<p>Die Rücklagen zum 31.12. (7.300,00 €) sind höher als die Endbestände aller Konten zusammen (7.000,00 €).</p>",
		`<td data-label="Rücklage">Neues Vereinsheim</td><td data-label="Art">Zweckgebunden (§ 62 Abs. 1 Nr. 1 AO)</td><td class="num" data-label="Stand 1.1.">5.000,00 €</td><td class="num" data-label="Zuführungen">2.000,00 €</td><td class="num" data-label="Auflösungen">0,00 €</td><td class="num" data-label="Stand 31.12.">7.000,00 €</td>`,
		"&lt;b&gt;Rasenmäher&lt;/b&gt;", "Wiederbeschaffung (§ 62 Abs. 1 Nr. 2 AO)",
		"Freie Rücklage", "Frei (§ 62 Abs. 1 Nr. 3 AO)",
		`<tr class="sum"><th scope="row" data-label="Rücklage">Summe</th><td></td><td class="num" data-label="Stand 1.1.">6.200,00 €</td><td class="num" data-label="Zuführungen">2.300,00 €</td><td class="num" data-label="Auflösungen">1.200,00 €</td><td class="num" data-label="Stand 31.12.">7.300,00 €</td></tr>`,
		"<h2>Buchungskette</h2>")
	for _, never := range []string{"Ohne Beschluss", "<b>"} {
		if strings.Contains(s, never) {
			t.Errorf("holds %q", never)
		}
	}
	page, err = Report(reservesOverview(false), "")
	if err != nil {
		t.Fatal(err)
	}
	if s := string(page); !strings.Contains(s, ReservesNote) || strings.Contains(s, "höher als die Endbestände") {
		t.Error("exceeds_funds sentence without the hint")
	}
	with := budgetOverview()
	with.Reserves = reservesOverview(false).Reserves
	page, err = Report(with, "")
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, string(page), "<h2>Soll und Ist 2026</h2>", "<h2>Rücklagen (§ 62 AO)</h2>", "<h2>Buchungskette</h2>")
}

// TestReportWithoutReserves: no reserve, or only reserves without a
// move, leave the cash report byte for byte as before (golden files of
// F4b and F5-iii-b).
func TestReportWithoutReserves(t *testing.T) {
	idle := store.ReserveYear{Year: 2026, Reserves: []store.ReserveInYear{{Reserve: store.Reserve{ID: "r", Kind: store.ReserveFree, Name: "Leer"}}},
		Hints: []string{store.HintTimelyUseExempt}}
	for _, tc := range []struct {
		file string
		o    store.Overview
	}{
		{"report_draft.html", overview(false)},
		{"report_budget.html", budgetOverview()},
	} {
		for _, r := range []store.ReserveYear{{}, idle} {
			o := tc.o
			o.Reserves = r
			page, err := Report(o, "")
			if err != nil {
				t.Fatal(err)
			}
			golden(t, tc.file, string(page))
			if strings.Contains(string(page), "Rücklage") {
				t.Errorf("%s names reserves", tc.file)
			}
		}
	}
}
