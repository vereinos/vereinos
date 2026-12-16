package printout

import (
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func str(s string) *string { return &s }

// testReport has a named department with a fee type and bank fees, one
// whose name starts like a formula and one the core no longer knows.
func testReport() store.DepartmentReport {
	fee := store.ReportSums{Members: 3, ChargedCents: 21000, ReceivedCents: 21000, ReturnedCents: 18000, ReturnedCount: 1, OffsetCents: 1000,
		PaidCents: 4000, OpenCents: 17000}
	bank := store.ReportSums{Members: 1, ChargedCents: 350, OpenCents: 350}
	dep1 := store.ReportSums{Members: 3, ChargedCents: 21350, ReceivedCents: 21000, ReturnedCents: 18000, ReturnedCount: 1, OffsetCents: 1000,
		PaidCents: 4000, OpenCents: 17350}
	small := store.ReportSums{Members: 1, ChargedCents: 123456, ReceivedCents: 130000, RefundedCents: 500, PaidCents: 129500, CreditCents: 6044}
	return store.DepartmentReport{Within: "2027", Departments: []store.ReportDepartment{
		{DepartmentID: "dep-1", DepartmentName: str("Fußball"), Total: dep1, Rows: []store.ReportRow{
			{Kind: store.ReportKindFee, FeeTypeID: str("fee-a"), FeeTypeName: str("Jahresbeitrag"), ReportSums: fee},
			{Kind: store.ReportKindBankFees, ReportSums: bank},
		}},
		{DepartmentID: "dep-2", DepartmentName: str("=Kegeln"), Total: small, Rows: []store.ReportRow{
			{Kind: store.ReportKindFee, FeeTypeID: str("e02d6a10-0000-4000-8000-00000000000b"), ReportSums: small},
		}},
		{DepartmentID: "0f3c9a7e-1111-4000-8000-000000000000", Total: store.ReportSums{}, Rows: []store.ReportRow{}},
	}, Total: store.ReportSums{Members: 4, ChargedCents: 144806, ReceivedCents: 151000, ReturnedCents: 18000, ReturnedCount: 1, RefundedCents: 500,
		OffsetCents: 1000, PaidCents: 133500, OpenCents: 17350, CreditCents: 6044}}
}

// TestDepartmentReportCSV: separator and decimal of the language, a head
// from the catalog, members, a sum per department, the grand total last;
// a name like a formula is defused, an unknown department and fee type
// named by the start of their ID.
func TestDepartmentReportCSV(t *testing.T) {
	for _, tc := range []struct{ lang, want string }{
		{"de", "\uFEFFAbteilung;Beitragsart;Mitglieder;Soll;Eingänge;Rücklastschriften;Anzahl Rücklastschriften;Erstattungen;Verrechnungen;Ist;Offen;Guthaben\r\n" +
			"Fußball;Jahresbeitrag;3;210,00;210,00;180,00;1;0,00;10,00;40,00;170,00;0,00\r\n" +
			"Fußball;Rücklastschriftgebühren;1;3,50;0,00;0,00;0;0,00;0,00;0,00;3,50;0,00\r\n" +
			"Fußball;Summe;3;213,50;210,00;180,00;1;0,00;10,00;40,00;173,50;0,00\r\n" +
			"'=Kegeln;Unbekannte Beitragsart (e02d6a10);1;1234,56;1300,00;0,00;0;5,00;0,00;1295,00;0,00;60,44\r\n" +
			"'=Kegeln;Summe;1;1234,56;1300,00;0,00;0;5,00;0,00;1295,00;0,00;60,44\r\n" +
			"Unbekannte Abteilung (0f3c9a7e);Summe;0;0,00;0,00;0,00;0;0,00;0,00;0,00;0,00;0,00\r\n" +
			"Gesamt;;4;1448,06;1510,00;180,00;1;5,00;10,00;1335,00;173,50;60,44\r\n"},
		{"en", "\uFEFFDepartment,Fee type,Members,Charged,Received,Returned debits,Number of returned debits,Refunds,Offsets,Paid,Open,Credit\r\n" +
			"Fußball,Jahresbeitrag,3,210.00,210.00,180.00,1,0.00,10.00,40.00,170.00,0.00\r\n" +
			"Fußball,Bank fees for returned debits,1,3.50,0.00,0.00,0,0.00,0.00,0.00,3.50,0.00\r\n" +
			"Fußball,Total,3,213.50,210.00,180.00,1,0.00,10.00,40.00,173.50,0.00\r\n" +
			"'=Kegeln,Unknown fee type (e02d6a10),1,1234.56,1300.00,0.00,0,5.00,0.00,1295.00,0.00,60.44\r\n" +
			"'=Kegeln,Total,1,1234.56,1300.00,0.00,0,5.00,0.00,1295.00,0.00,60.44\r\n" +
			"Unknown department (0f3c9a7e),Total,0,0.00,0.00,0.00,0,0.00,0.00,0.00,0.00,0.00\r\n" +
			"Grand total,,4,1448.06,1510.00,180.00,1,5.00,10.00,1335.00,173.50,60.44\r\n"},
	} {
		got, err := DepartmentReportCSV(tc.lang, testReport())
		if err != nil || string(got) != tc.want {
			t.Errorf("%s: %v\n%q\nwant %q", tc.lang, err, got, tc.want)
		}
	}
	if FileName("de", "department-report", "2027-H1") != "abrechnung-abteilungen-2027-H1.csv" ||
		FileName("en", "department-report", "2027") != "department-report-2027.csv" {
		t.Fatal("file names")
	}
}

// TestDepartmentReportPage: head with club, period and day; per
// department its rows, sum and, with few members, the hint; the note on
// bank fees below a year only; the one style of the package.
func TestDepartmentReportPage(t *testing.T) {
	today := time.Date(2027, 3, 10, 0, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		lang, within, club string
		want, not          []string
	}{
		{"de", "2027", "TSV Musterstadt e. V.", []string{"<h1>Abrechnung je Abteilung</h1>", "<dd>TSV Musterstadt e. V.</dd>", "<dd>2027</dd>",
			"<dd>10.03.2027</dd>", "<h2 id=\"dep-1\">Fußball</h2>", "Rücklastschriftgebühren", "180,00 € (1)", "173,50 €",
			"<h2 id=\"dep-2\">=Kegeln</h2>", "Unbekannte Beitragsart (e02d6a10)", "Unbekannte Abteilung (0f3c9a7e)", "1.448,06 €", "Wenige Mitglieder",
			"egal wann das Geld eingegangen ist", "wählst du im Menü des Browsers"},
			[]string{"ganzen Jahr", "<script", "wählen Sie"}},
		{"en", "2027-H1", "", []string{"<h1>Account by department</h1>", "<dd>H1 2027</dd>", "<dd>10 Mar 2027</dd>", "€1,448.06",
			"whole year", "Few members", "no matter when the money came in"}, []string{"<dt>Club</dt>"}},
	} {
		r := testReport()
		r.Within = tc.within
		page, err := DepartmentReportPage(tc.lang, r, tc.club, today)
		if err != nil {
			t.Fatal(err)
		}
		body := string(page)
		for _, w := range tc.want {
			if !strings.Contains(body, w) {
				t.Errorf("%s: page lacks %q", tc.lang, w)
			}
		}
		for _, n := range tc.not {
			if strings.Contains(body, n) {
				t.Errorf("%s: page holds %q", tc.lang, n)
			}
		}
		if strings.Count(body, "<style>") != 1 || !strings.Contains(body, "<style>"+css+"</style>") {
			t.Errorf("%s: style", tc.lang)
		}
	}
	// Fußball has 3 members: its row of bank fees (1 member) is marked, with
	// the hint on marked rows; the two small departments get the hint as a
	// whole, their rows no mark.
	page, _ := DepartmentReportPage("de", testReport(), "", today)
	body := string(page)
	for _, tc := range []struct {
		what string
		n    int
	}{
		{`<p class="draft-note"><strong>Wenige Mitglieder in markierten Zeilen:`, 1},
		{`<th scope="row">Rücklastschriftgebühren <strong>(Wenige Mitglieder)</strong></th><td class="num">1</td>`, 1},
		{`<p class="draft-note"><strong>Wenige Mitglieder: Summen`, 2},
		{"(Wenige Mitglieder)", 1},
	} {
		if n := strings.Count(body, tc.what); n != tc.n {
			t.Errorf("%q: %d times, want %d", tc.what, n, tc.n)
		}
	}
	empty, _ := DepartmentReportPage("de", store.DepartmentReport{Within: "2028", Departments: []store.ReportDepartment{}}, "", today)
	if !strings.Contains(string(empty), "keine Sollposten") {
		t.Errorf("empty %s", empty)
	}
}
