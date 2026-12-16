package printout

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

var update = flag.Bool("update", false, "rewrite the golden files in testdata")

// countReport is the report of a count on the till T1 (OPEN_TILL) or of
// the cash box K1 (LEDGER).
func countReport(mode string) store.CountReport {
	c := store.Count{ID: "11111111-1111-4111-8111-111111111111", AccountID: "t", CountedOn: "2026-11-20", Mode: mode,
		Denominations: map[string]int64{"5000": 2, "1000": 3, "200": 5, "50": 4}, CountedCents: 14_200, BookCents: 9_000, DiffCents: 5_200,
		Hash: strings.Repeat("c4", 32), CreatedAt: "2026-11-20T21:00:00.000000Z"}
	r := store.CountReport{Count: c, AccountCode: "T1", AccountName: "Theke", DayOpeningCents: 8_000,
		Expenses:         []store.CountItem{{DocNo: "T1-2026-0041", Text: "Eis <Großmarkt>", AmountCents: 2_350}, {DocNo: "T1-2026-0042", Text: "Storno Eis", AmountCents: -350}},
		WithdrawalsCents: 1_000, DepositsCents: 2_000, OtherIncomeCents: 500, TakingsBeforeCents: 1_500, EntryCents: 5_200}
	r.Count.Entry = &store.CountEntry{ID: "e", DocNo: "T1-2026-0043", Kind: store.KindTakings}
	if mode == store.CashLedger {
		r.AccountCode, r.AccountName = "K1", "Barkasse"
		r.Count.Entry = &store.CountEntry{ID: "e", DocNo: "K1-2026-0007", Kind: store.KindIn}
		r.Count.Reason = ptr("Wechselgeld <falsch> herausgegeben")
	}
	return r
}

// TestDayReport: the report of an open till calculates the takings
// backwards, the count record of a ledger box shows book, count,
// difference, reason and entry; both have the denominations, the hash,
// the line to sign, the fixed sentence and no person; every value is
// escaped (AK 10). The golden files hold the whole page.
func TestDayReport(t *testing.T) {
	for _, tc := range []struct {
		mode, golden string
		want         []string
	}{
		{store.CashOpenTill, "day_open_till.html", []string{"<title>Kassenbericht Tag 20.11.2026 – T1 Theke</title>",
			"Gezählter Kassenbestand bei Geschäftsschluss</th><td></td><td class=\"num\">142,00 €",
			"T1-2026-0041 Eis &lt;Großmarkt&gt;", "23,50 €", "T1-2026-0042 Storno Eis", "-3,50 €",
			"Entnahmen (Umbuchungen aus der Kasse)</th><td></td><td class=\"num\">10,00 €",
			"Einlagen (Umbuchungen in die Kasse)</th><td></td><td class=\"num\">20,00 €",
			"Sonstige Einnahmen</th><td></td><td class=\"num\">5,00 €", "schon gebuchte Tageslosung</th><td></td><td class=\"num\">15,00 €",
			"Endbestand des Vortags laut Kassenbuch)</th><td></td><td class=\"num\">80,00 €",
			"= Tageslosung</th><td>gebucht als T1-2026-0043 (Tageslosung, 52,00 €)</td><td class=\"num\">52,00 €"}},
		{store.CashLedger, "day_ledger.html", []string{"<title>Zählprotokoll 20.11.2026 – K1 Barkasse</title>",
			"Soll (Bestand laut Kassenbuch)</th><td class=\"num\">90,00 €", "Ist (gezählt)</th><td class=\"num\">142,00 €",
			"Differenz</th><td class=\"num\">52,00 €", "Wechselgeld &lt;falsch&gt; herausgegeben", "K1-2026-0007 (Einnahme, 52,00 €)"}},
	} {
		page, err := DayReport(countReport(tc.mode), "")
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		for _, want := range append(tc.want, NoTill, "<td>50 €</td><td class=\"num\">2</td><td class=\"num\">100,00 €</td>",
			"<td>50 ct</td><td class=\"num\">4</td><td class=\"num\">2,00 €</td>", "<td>500 €</td><td class=\"num\">0</td>",
			strings.Repeat("c4", 32), "<p>gezählt von</p><p>Datum</p>", "<style>"+css+"</style>") {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q", tc.mode, want)
			}
		}
		for _, bad := range []string{"<script", "sub", "Großmarkt>", "<falsch>"} {
			if strings.Contains(html, bad) {
				t.Errorf("%s has %q", tc.mode, bad)
			}
		}
		// The style has a test of its own (TestReport); without it a change
		// of report.css does not touch the golden files.
		page = []byte(strings.Replace(html, css, "", 1))
		path := filepath.Join("testdata", tc.golden)
		if *update {
			if err := os.WriteFile(path, page, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		golden, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(golden) != string(page) {
			t.Errorf("%s differs from %s; go test -update writes it", tc.mode, path)
		}
	}
}
