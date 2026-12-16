package printout

import (
	"math"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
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

// lateOverview is reservesOverview(exceeds) audited on 2027-03-10 with a
// note written at 00:30 on 2027-03-11 in Berlin and a move of r1 recorded
// after it.
func lateOverview(exceeds bool) store.Overview {
	o := reservesOverview(exceeds)
	o.Audit = &store.OverviewAudit{AuditedOn: "2027-03-10", Result: store.AuditClean, CreatedAt: "2027-03-10T23:30:00.000000Z"}
	o.Reserves.Reserves[0].Moves = []store.ReserveMove{{ID: "m1", Year: 2026}, {ID: "m2", Year: 2026, AfterAudit: true}}
	return o
}

// TestReportReservesAfterAudit: a move recorded after the audit note adds
// the sentence with the day of the audit (audited_on, here not the day the
// note was written in Europe/Berlin) after the one on
// the audit, before exceeds_funds, and names no move; without one the
// report stays as it was (F6-iii AK 3).
func TestReportReservesAfterAudit(t *testing.T) {
	page, err := Report(lateOverview(true), "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	inOrder(t, s, "<p>Die Rücklagen sind nicht Gegenstand der Kassenprüfung.</p>",
		"<p>Nach dem Prüfvermerk vom 10.03.2027 wurden Bewegungen eingetragen.</p>",
		"<p>Die Rücklagen zum 31.12.")
	if strings.Contains(s, "m2") {
		t.Error("the report names the move")
	}
	o := lateOverview(false)
	o.Reserves.Reserves[0].Moves[1].AfterAudit = false
	page, err = Report(o, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(page), "Nach dem Prüfvermerk") {
		t.Error("sentence without a late move")
	}
	plain, err := Report(reservesOverview(true), "")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "report_reserves.html", string(plain))
}

// TestOverviewPageReserves: the overview page has the section Rücklagen
// of the cash report after Soll und Ist and before Kostenstellen, with
// table, sum, both fixed sentences, the one on late moves and
// exceeds_funds; the name is escaped (F6-iii AK 4).
func TestOverviewPageReserves(t *testing.T) {
	o := lateOverview(true)
	page, err := OverviewPage(o, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	golden(t, "overview_reserves.html", s)
	inOrder(t, s, "<h2>Einnahmen und Ausgaben nach Bereichen</h2>", "<h2>Rücklagen (§ 62 AO)</h2>",
		"<p>"+ReservesNote+"</p>", "<p>Die Rücklagen sind nicht Gegenstand der Kassenprüfung.</p>",
		"<p>Nach dem Prüfvermerk vom 10.03.2027 wurden Bewegungen eingetragen.</p>",
		"höher als die Endbestände aller Konten zusammen (7.000,00 €).",
		`<table class="stack" aria-label="Rücklagen">`, "Neues Vereinsheim", "&lt;b&gt;Rasenmäher&lt;/b&gt;",
		`<tr class="sum"><th scope="row" data-label="Rücklage">Summe</th>`, "<h2>Kostenstellen</h2>")
	if strings.Contains(s, "Ohne Beschluss") || strings.Contains(s, "<b>") {
		t.Error("a reserve without a move or markup")
	}
	with := budgetOverview()
	with.Reserves = reservesOverview(false).Reserves
	page, err = OverviewPage(with, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, string(page), "<h2>Soll und Ist 2026</h2>", "<h2>Rücklagen (§ 62 AO)</h2>", "<h2>Kostenstellen</h2>")
	if strings.Contains(string(page), "Nach dem Prüfvermerk") || strings.Contains(string(page), "höher als die Endbestände") {
		t.Error("sentences without their cause")
	}
}

// TestReservesCSV: head, a row per reserve with a move with kind, name
// guarded against formulas, planned year, figures and the mark of late
// moves, the sum; no purpose, reference or reason; only the head without
// a reserve with a move; an overflowing sum fails (F6-iii AK 5).
func TestReservesCSV(t *testing.T) {
	o := lateOverview(false)
	y := o.Reserves
	y.Reserves[0].Purpose = "Dach des Vereinsheims"
	y.Reserves[0].PlannedYear = ptr(2030)
	y.Reserves[0].Moves = append(y.Reserves[0].Moves, store.ReserveMove{ID: "m3", DecidedRef: ptr("TOP 7 Protokoll"), Reason: ptr("Tippfehler Erika")})
	y.Reserves[2].Name = "=SUMME(A1)"
	file, err := ReservesCSV(y)
	if err != nil {
		t.Fatal(err)
	}
	want := "\uFEFFArt;Name;Geplantes Jahr;Stand 1.1.;Zuführungen;Auflösungen;Stand 31.12.;Bewegungen nach Prüfvermerk\r\n" +
		"Zweckgebunden (§ 62 Abs. 1 Nr. 1 AO);Neues Vereinsheim;2030;5000,00;2000,00;0,00;7000,00;ja\r\n" +
		"Wiederbeschaffung (§ 62 Abs. 1 Nr. 2 AO);<b>Rasenmäher</b>;;1200,00;0,00;1200,00;0,00;\r\n" +
		"Frei (§ 62 Abs. 1 Nr. 3 AO);'=SUMME(A1);;0,00;300,00;0,00;300,00;\r\n" +
		";Summe;;6200,00;2300,00;1200,00;7300,00;\r\n"
	if string(file) != want {
		t.Fatalf("%q\nwant %q", file, want)
	}
	for _, never := range []string{"Dach", "TOP 7", "Tippfehler", "Ohne Beschluss"} {
		if strings.Contains(string(file), never) {
			t.Errorf("holds %q", never)
		}
	}
	for _, name := range []string{"+1", "-1", "@a", " =x"} {
		y.Reserves[2].Name = name
		file, err := ReservesCSV(y)
		if err != nil || !strings.Contains(string(file), ";'"+name+";") {
			t.Errorf("%q not guarded: %v", name, err)
		}
	}
	file, err = ReservesCSV(store.ReserveYear{Year: 2026, Reserves: []store.ReserveInYear{{Reserve: store.Reserve{ID: "r", Name: "Leer"}}}})
	if err != nil || string(file) != "\uFEFFArt;Name;Geplantes Jahr;Stand 1.1.;Zuführungen;Auflösungen;Stand 31.12.;Bewegungen nach Prüfvermerk\r\n" {
		t.Fatalf("%q %v", file, err)
	}
	big := store.ReserveInYear{Reserve: store.Reserve{ID: "x", Kind: store.ReserveFree, Name: "x", HasMoves: true},
		ReserveFigures: store.ReserveFigures{ClosingCents: math.MaxInt64}}
	if _, err := ReservesCSV(store.ReserveYear{Reserves: []store.ReserveInYear{big, big}}); err == nil {
		t.Fatal("overflow")
	}
	if ReservesCSVName(2026) != "ruecklagen-2026.csv" {
		t.Fatal(ReservesCSVName(2026))
	}
}
