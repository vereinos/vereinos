package printout

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/csv"
	"math"
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

func ptr[T any](v T) *T { return &v }

// overview is an overview of 2026 with a category named <script>.
func overview(prior bool) store.Overview {
	o := store.Overview{Year: 2026, State: store.YearClosed, AsOf: "2026-11-26",
		Chain: store.OverviewChain{Head: strings.Repeat("ab", 32), Count: 412},
		Accounts: []store.AccountBalance{
			{ID: "a", Code: "B1", Name: "Girokonto", Kind: store.KindBank, OpeningCents: 1_000_000, InCents: 650_000, OutCents: 120_000, ClosingCents: 1_530_000},
			{ID: "k", Code: "K1", Name: "Barkasse", Kind: store.KindCash, OpeningMissing: true, InCents: 5_000, OutCents: 5_000},
		},
		YearSums: store.YearSums{
			Areas: []store.AreaSum{
				{Area: "IDEELL", InCents: 600_000, OutCents: 125_000, SurplusCents: 475_000},
				{Area: "VV"}, {Area: "ZB"},
				{Area: "WGB", InCents: 55_000, SurplusCents: 55_000},
			},
			Categories: []store.CategorySum{
				{Area: "IDEELL", CategoryID: "c1", Key: "beitraege", NameDe: "Mitgliedsbeiträge", InCents: 600_000},
				{Area: "IDEELL", CategoryID: "c2", Key: "versicherung", NameDe: "Versicherungen", OutCents: 125_000},
				{Area: "WGB", CategoryID: "c3", Key: "theke", NameDe: "<script>alert(1)</script>", InCents: 55_000},
			},
			CostCenters: []store.CostCenterSum{
				{CostCenterID: ptr("cc"), Name: ptr("Sommerfest"), InCents: 55_000},
				{InCents: 600_000, OutCents: 125_000},
			},
			Totals:         store.Totals{InCents: 655_000, OutCents: 125_000, SurplusCents: 530_000},
			TransfersCents: 20_000,
		},
	}
	if prior {
		o.Prior = &store.YearSums{
			Areas: []store.AreaSum{{Area: "IDEELL", InCents: 500_000, OutCents: 100_000, SurplusCents: 400_000}, {Area: "VV"}, {Area: "ZB"}, {Area: "WGB"}},
			Categories: []store.CategorySum{
				{Area: "IDEELL", CategoryID: "c1", Key: "beitraege", NameDe: "Mitgliedsbeiträge", InCents: 480_000},
				{Area: "IDEELL", CategoryID: "c9", Key: "zuschuss", NameDe: "Zuschuss Stadt", InCents: 20_000},
				{Area: "IDEELL", CategoryID: "c2", Key: "versicherung", NameDe: "Versicherungen", OutCents: 100_000},
			},
			Totals: store.Totals{InCents: 500_000, OutCents: 100_000, SurplusCents: 400_000},
		}
	}
	return o
}

// TestReport: draft also for a closed year, the fixed sentences, the
// column of the year before only with one, escaped names, the style hash
// of the CSP (AK 10) and the state of the chain (AK 4).
func TestReport(t *testing.T) {
	for _, tc := range []struct {
		name  string
		o     store.Overview
		want  []string
		never []string
	}{
		{"with prior", overview(true), []string{
			`<p class="draft">Entwurf</p>`, "Kassenbericht 2026", "Stand: 26.11.2026",
			"Diese Übersicht ersetzt keine Steuererklärung und keine Steuerberatung.",
			"Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen; Durchschnittssatz § 23a UStG (7 %) bei Vorjahresumsatz bis 50.000 €.",
			"Anschaffungen zählen voll im Jahr der Zahlung; keine Abschreibungen, Forderungen oder Verbindlichkeiten. Abschreibung und geringwertige Wirtschaftsgüter im WGB klärt die Steuerberatung.",
			"Einnahmen 2025", "Zuschuss Stadt", "4.800,00 €", "4.000,00 €",
			"&lt;script&gt;alert(1)&lt;/script&gt;",
			"B1 Girokonto", "15.300,00 €", "0,00 € (fehlt)", "200,00 €",
			"412 Buchungen · Kette vollständig", strings.Repeat("ab", 32),
			"6.550,00 €", "5.300,00 €", "Wirtschaftlicher Geschäftsbetrieb", "Vermögensverwaltung",
		}, []string{"<script>", "Kette unterbrochen"}},
		{"without prior", overview(false), []string{"Entwurf", "Einnahmen 2026", "Keine Buchungen."}, []string{"2025", "<script>"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page, err := Report(tc.o, "")
			if err != nil {
				t.Fatal(err)
			}
			s := string(page)
			for _, w := range tc.want {
				if !strings.Contains(s, w) {
					t.Errorf("lacks %q", w)
				}
			}
			for _, n := range tc.never {
				if strings.Contains(s, n) {
					t.Errorf("holds %q", n)
				}
			}
			styles := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllStringSubmatch(s, -1)
			if len(styles) != 1 {
				t.Fatalf("styles %d", len(styles))
			}
			sum := sha256.Sum256([]byte(styles[0][1]))
			if src := "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"; CSP != "default-src 'none'; style-src "+src || StyleSource != src {
				t.Fatalf("csp %s, style %s", CSP, src)
			}
			if strings.Contains(s, "<script") || strings.Contains(s, "<form") || strings.Contains(s, " style=") {
				t.Fatal("script, form or style attribute")
			}
		})
	}
	o := overview(false)
	o.Chain.BrokenAt = ptr(17)
	page, err := Report(o, "")
	if err != nil || !strings.Contains(string(page), "Kette unterbrochen bei Nr. 17") {
		t.Fatalf("%v", err)
	}
	o.Totals = store.Totals{InCents: math.MaxInt64, OutCents: -1}
	if _, err := Report(o, ""); err == nil {
		t.Fatal("overflow")
	}
}

func TestVATNote(t *testing.T) {
	for year, want := range map[int]string{
		2025: "Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen; Durchschnittssatz § 23a UStG (7 %) bei Vorjahresumsatz bis 45.000 €.",
		2027: "Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen; Durchschnittssatz § 23a UStG (7 %) bei Vorjahresumsatz bis 50.000 €.",
		2028: "Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen.",
	} {
		if got := VATNote(year); got != want {
			t.Errorf("%d: %s", year, got)
		}
	}
}

func TestMoney(t *testing.T) {
	for cents, want := range map[int64]string{
		0: "0,00 €", 5: "0,05 €", 123_456: "1.234,56 €", -100_000: "-1.000,00 €", 100_000_000_000: "1.000.000.000,00 €",
		math.MinInt64: "-92.233.720.368.547.758,08 €",
	} {
		if got := Money(cents); got != want {
			t.Errorf("%d: %s", cents, got)
		}
	}
}

// TestOverviewCSV: BOM, ";", CRLF, decimal comma, the formula guard,
// the lines of every section and the balances only on accounts, a
// missing opening one as 0,00 (F1d AK 11, F1d-ii AK 6).
func TestOverviewCSV(t *testing.T) {
	o := overview(false)
	o.Accounts[0].Name = "=1+1"
	o.Accounts[1].Name = " +A"
	o.Categories[0].NameDe = "-B"
	o.Categories[1].NameDe = "@C"
	o.CostCenters[0].Name = ptr("\tD")
	o.Categories[2].NameDe = "Theke; Bar"
	o.Accounts[1].ClosingCents = -12_345
	file, err := OverviewCSV(o)
	if err != nil {
		t.Fatal(err)
	}
	s := string(file)
	if !strings.HasPrefix(s, "\uFEFFAbschnitt;Bereich;Schlüssel;Name;Einnahmen;Ausgaben;Überschuss;Anfangsbestand;Endbestand\r\n") {
		t.Fatalf("head %q", s[:80])
	}
	if strings.Count(s, "\r\n") != strings.Count(s, "\n") {
		t.Fatal("not CRLF")
	}
	r := csv.NewReader(strings.NewReader(strings.TrimPrefix(s, "\uFEFF")))
	r.Comma = ';'
	rows, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{
		{"Abschnitt", "Bereich", "Schlüssel", "Name", "Einnahmen", "Ausgaben", "Überschuss", "Anfangsbestand", "Endbestand"},
		{"Konto", "", "B1", "'=1+1", "6500,00", "1200,00", "5300,00", "10000,00", "15300,00"},
		{"Konto", "", "K1", "' +A", "50,00", "50,00", "0,00", "0,00", "-123,45"},
		{"Bereich", "IDEELL", "", "Ideeller Bereich", "6000,00", "1250,00", "4750,00", "", ""},
		{"Bereich", "VV", "", "Vermögensverwaltung", "0,00", "0,00", "0,00", "", ""},
		{"Bereich", "ZB", "", "Zweckbetrieb", "0,00", "0,00", "0,00", "", ""},
		{"Bereich", "WGB", "", "Wirtschaftlicher Geschäftsbetrieb", "550,00", "0,00", "550,00", "", ""},
		{"Kategorie", "IDEELL", "beitraege", "'-B", "6000,00", "0,00", "6000,00", "", ""},
		{"Kategorie", "IDEELL", "versicherung", "'@C", "0,00", "1250,00", "-1250,00", "", ""},
		{"Kategorie", "WGB", "theke", "Theke; Bar", "550,00", "0,00", "550,00", "", ""},
		{"Kostenstelle", "", "", "'\tD", "550,00", "0,00", "550,00", "", ""},
		{"Kostenstelle", "", "", "ohne Kostenstelle", "6000,00", "1250,00", "4750,00", "", ""},
		{"Summe", "", "", "Einnahmen-Überschuss-Rechnung", "6550,00", "1250,00", "5300,00", "", ""},
	}
	for i, row := range rows {
		if len(row) != 9 {
			t.Errorf("row %d has %d columns", i, len(row))
		}
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %q", rows)
	}
	for i := range want {
		if strings.Join(rows[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d: %q, want %q", i, rows[i], want[i])
		}
	}
	if CSVName(2026) != "jahresuebersicht-2026.csv" {
		t.Fatal(CSVName(2026))
	}
}

func TestCSVText(t *testing.T) {
	for in, want := range map[string]string{
		"=1+1": "'=1+1", " +A": "' +A", "-B": "'-B", "@C": "'@C", "\tD": "'\tD", "\rE": "'\rE", "  =F": "'  =F",
		"Theke": "Theke", "": "", "   ": "   ", "1-2": "1-2",
	} {
		if got := csvText(in); got != want {
			t.Errorf("%q: %q", in, got)
		}
	}
}

// TestCarryNote: the cash report and the overview page name a carry
// correction with account, document number and amount and the sentence
// of R4-y; without one neither says anything of it (AK 8).
func TestCarryNote(t *testing.T) {
	o := overview(false)
	lights := []limits.Light{}
	for _, render := range []func(store.Overview) ([]byte, error){
		func(o store.Overview) ([]byte, error) { return Report(o, "") }, func(o store.Overview) ([]byte, error) { return OverviewPage(o, lights, "") },
	} {
		page, err := render(o)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(page), "Übertragskorrektur") {
			t.Fatal("note without a correction")
		}
		with := o
		with.CarryCorrections = []store.CarryCorrection{{AccountID: "k", EntryID: "e", DocNo: "K1-2026-0007", AmountCents: -1_000}}
		page, err = render(with)
		if err != nil {
			t.Fatal(err)
		}
		inOrder(t, string(page), "<p>Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres.</p>",
			"<td>K1 Barkasse</td><td>K1-2026-0007</td><td class=\"num\">-10,00 €</td>")
	}
}
