package printout

import (
	"cmp"
	"encoding/csv"
	"errors"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// planned is a planned line of budgetOf.
type planned struct {
	area, id, key, name, dir string
	cents                    int64
}

// budgetOf compares lines with the sums of o the way the store does
// (store.BudgetComparison): a category without a planned line counts
// with 0, areas and totals add up the lines.
func budgetOf(o store.Overview, lines ...planned) *store.BudgetComparison {
	b := &store.BudgetComparison{BudgetID: "b2", Version: 2, AdoptedOn: "2026-03-14", AdoptedBody: store.BodyMembersMeeting,
		AdoptedAt: "2026-03-15T18:00:00.000000Z"}
	byKey := map[string]*store.BudgetCompareLine{}
	get := func(area, id, key, name string) *store.BudgetCompareLine {
		if l := byKey[area+id]; l != nil {
			return l
		}
		l := &store.BudgetCompareLine{Area: area, CategoryID: id, Key: key, NameDe: name}
		byKey[area+id] = l
		return l
	}
	for _, p := range lines {
		l := get(p.area, p.id, p.key, p.name)
		if p.dir == store.DirIn {
			l.PlannedInCents, l.PlannedIn = p.cents, true
		} else {
			l.PlannedOutCents, l.PlannedOut = p.cents, true
		}
	}
	for _, c := range o.Categories {
		l := get(c.Area, c.CategoryID, c.Key, c.NameDe)
		l.InCents, l.OutCents = c.InCents, c.OutCents
	}
	finish := func(f *store.BudgetFigures) {
		f.PlannedSurplusCents = f.PlannedInCents - f.PlannedOutCents
		f.SurplusCents = f.InCents - f.OutCents
		f.DiffInCents, f.DiffOutCents = f.InCents-f.PlannedInCents, f.OutCents-f.PlannedOutCents
		f.DiffSurplusCents = f.SurplusCents - f.PlannedSurplusCents
	}
	for _, a := range o.Areas {
		fa := store.BudgetAreaFigures{Area: a.Area}
		fa.InCents, fa.OutCents = a.InCents, a.OutCents
		for _, l := range byKey {
			if l.Area == a.Area {
				fa.PlannedInCents += l.PlannedInCents
				fa.PlannedOutCents += l.PlannedOutCents
			}
		}
		finish(&fa.BudgetFigures)
		b.Areas = append(b.Areas, fa)
		b.Totals.PlannedInCents += fa.PlannedInCents
		b.Totals.PlannedOutCents += fa.PlannedOutCents
	}
	b.Totals.InCents, b.Totals.OutCents = o.Totals.InCents, o.Totals.OutCents
	finish(&b.Totals)
	for _, l := range byKey {
		l.DiffInCents, l.DiffOutCents = l.InCents-l.PlannedInCents, l.OutCents-l.PlannedOutCents
		b.Lines = append(b.Lines, *l)
	}
	order := func(a string) int { return slices.Index(store.Areas, a) }
	slices.SortFunc(b.Lines, func(x, y store.BudgetCompareLine) int {
		return cmp.Or(cmp.Compare(order(x.Area), order(y.Area)), strings.Compare(x.Key, y.Key))
	})
	return b
}

// budgetOverview is overview(false) with a category only in the actual
// figures (Spenden), a reversed one (Fahrtkosten, 0 after the reversal)
// and the adopted version 2 of a plan in two areas: a category only in
// the plan (Zuschuss Stadt), one more and one less than planned, and
// income and expense of one category (the script).
func budgetOverview() store.Overview {
	o := overview(false)
	o.Categories = []store.CategorySum{
		{Area: "IDEELL", CategoryID: "c1", Key: "beitraege", NameDe: "Mitgliedsbeiträge", InCents: 600_000},
		{Area: "IDEELL", CategoryID: "c5", Key: "spenden", NameDe: "Spenden", InCents: 30_000},
		{Area: "IDEELL", CategoryID: "c2", Key: "versicherung", NameDe: "Versicherungen", OutCents: 125_000},
		{Area: "IDEELL", CategoryID: "c6", Key: "fahrt", NameDe: "Fahrtkosten"},
		{Area: "WGB", CategoryID: "c3", Key: "theke", NameDe: "<script>alert(1)</script>", InCents: 55_000},
	}
	o.Areas[0] = store.AreaSum{Area: "IDEELL", InCents: 630_000, OutCents: 125_000, SurplusCents: 505_000}
	o.Totals = store.Totals{InCents: 685_000, OutCents: 125_000, SurplusCents: 560_000}
	o.Budget = budgetOf(o,
		planned{"IDEELL", "c1", "beitraege", "Mitgliedsbeiträge", store.DirIn, 500_000},
		planned{"IDEELL", "c9", "zuschuss", "Zuschuss Stadt", store.DirIn, 20_000},
		planned{"IDEELL", "c2", "versicherung", "Versicherungen", store.DirOut, 150_000},
		planned{"WGB", "c3", "theke", "<script>alert(1)</script>", store.DirIn, 50_000},
		planned{"WGB", "c3", "theke", "<script>alert(1)</script>", store.DirOut, 10_000},
	)
	return o
}

// section is the part of page from the heading of Soll und Ist up to the
// next section, "" without one.
func section(page string) string {
	i := strings.Index(page, "<h2>Soll und Ist ")
	if i < 0 {
		return ""
	}
	end := strings.Index(page[i:], "</section>")
	return page[i : i+end]
}

// TestReportBudget: the section Soll und Ist of the cash report between
// Gesamt and Buchungskette, its head, every row centgenau as in Budget,
// "nicht geplant", the empty areas, the total and no reference or sub
// (AK 1, AK 8).
func TestReportBudget(t *testing.T) {
	o := budgetOverview()
	page, err := Report(o, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	golden(t, "report_budget.html", s)
	inOrder(t, s, "<h2>Gesamt</h2>", "<h2>Soll und Ist 2026</h2>",
		"<p>Haushaltsplan Version 2, beschlossen am 14.03.2026 (Mitgliederversammlung). Verglichen wird die zuletzt beschlossene Fassung; ein Nachtrag ersetzt die frühere.</p>",
		"<p>Soll gilt für das ganze Jahr, das Ist umfasst die Buchungen bis 26.11.2026. Mitten im Jahr liegt das Ist deshalb meist unter dem Soll.</p>",
		"<p>Das Soll ist nicht Gegenstand der Kassenprüfung.</p>",
		"<h3>Ideeller Bereich</h3>\n<table class=\"stack\" aria-label=\"Soll und Ist: Ideeller Bereich\">",
		`<td data-label="Kategorie">Mitgliedsbeiträge – Einnahmen</td><td class="num" data-label="Soll">5.000,00 €</td><td class="num" data-label="Ist">6.000,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.000,00 €</span> mehr eingenommen als geplant</td>`,
		`<td data-label="Kategorie">Spenden – Einnahmen</td><td class="val" data-label="Soll"><span class="num">0,00 €</span>, nicht geplant</td><td class="num" data-label="Ist">300,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+300,00 €</span> mehr eingenommen als geplant</td>`,
		`<td data-label="Kategorie">Versicherungen – Ausgaben</td><td class="num" data-label="Soll">1.500,00 €</td><td class="num" data-label="Ist">1.250,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">−250,00 €</span> weniger ausgegeben als geplant</td>`,
		`<td data-label="Kategorie">Zuschuss Stadt – Einnahmen</td><td class="num" data-label="Soll">200,00 €</td><td class="num" data-label="Ist">0,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">−200,00 €</span> weniger eingenommen als geplant</td>`,
		`<th scope="row" data-label="Kategorie">Summe Einnahmen</th><td class="num" data-label="Soll">5.200,00 €</td><td class="num" data-label="Ist">6.300,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.100,00 €</span> mehr eingenommen als geplant</td>`,
		`<th scope="row" data-label="Kategorie">Summe Ausgaben</th><td class="num" data-label="Soll">1.500,00 €</td><td class="num" data-label="Ist">1.250,00 €</td>`,
		`<th scope="row" data-label="Kategorie">Überschuss</th><td class="num" data-label="Soll">3.700,00 €</td><td class="num" data-label="Ist">5.050,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.350,00 €</span> Überschuss höher als geplant</td>`,
		"<h3>Vermögensverwaltung</h3>\n<p>Keine Planposition und keine Buchung.</p>\n<h3>Zweckbetrieb</h3>\n<p>Keine Planposition und keine Buchung.</p>\n<h3>Wirtschaftlicher Geschäftsbetrieb</h3>\n<table class=\"stack\" aria-label=\"Soll und Ist: Wirtschaftlicher Geschäftsbetrieb\">",
		`<td data-label="Kategorie">&lt;script&gt;alert(1)&lt;/script&gt; – Einnahmen</td><td class="num" data-label="Soll">500,00 €</td><td class="num" data-label="Ist">550,00 €</td>`,
		`<td data-label="Kategorie">&lt;script&gt;alert(1)&lt;/script&gt; – Ausgaben</td><td class="num" data-label="Soll">100,00 €</td><td class="num" data-label="Ist">0,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">−100,00 €</span> weniger ausgegeben als geplant</td>`,
		`<th scope="row" data-label="Kategorie">Überschuss</th><td class="num" data-label="Soll">400,00 €</td><td class="num" data-label="Ist">550,00 €</td>`,
		"<h3>Gesamt Soll und Ist</h3>\n<table class=\"stack\" aria-label=\"Soll und Ist: Gesamt\">",
		`<th scope="row" data-label="Summe">Einnahmen</th><td class="num" data-label="Soll">5.700,00 €</td><td class="num" data-label="Ist">6.850,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.150,00 €</span> mehr eingenommen als geplant</td>`,
		`<th scope="row" data-label="Summe">Ausgaben</th><td class="num" data-label="Soll">1.600,00 €</td><td class="num" data-label="Ist">1.250,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">−350,00 €</span> weniger ausgegeben als geplant</td>`,
		`<th scope="row" data-label="Summe">Überschuss</th><td class="num" data-label="Soll">4.100,00 €</td><td class="num" data-label="Ist">5.600,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.500,00 €</span> Überschuss höher als geplant</td>`,
		"<h2>Buchungskette</h2>",
	)
	sec := section(s)
	if strings.Contains(sec, "Fahrtkosten") {
		t.Error("a reversed category without plan has a row")
	}
	if strings.Contains(sec, "nach der Kassenprüfung") {
		t.Error("draft says the version came after the audit")
	}
	// The two empty areas have their sentence instead of a table of zeros.
	if strings.Count(sec, "<h3>") != 5 || strings.Count(sec, `<table class="stack" aria-label="Soll und Ist: `) != 3 {
		t.Errorf("areas and total: %d headings, %d tables", strings.Count(sec, "<h3>"), strings.Count(sec, `<table class="stack"`))
	}
	if strings.Contains(s, "<script>") {
		t.Error("unescaped name")
	}
}

// TestReportBudgetAudit: the section stays with the audit note, with the
// sentence on a version adopted after it only when budgets.adopted_at is
// after audits.created_at (Prüfpunkt 1 B).
func TestReportBudgetAudit(t *testing.T) {
	const after = "<p>Das Soll ist nicht Gegenstand der Kassenprüfung. Version 2 wurde nach der Kassenprüfung beschlossen.</p>"
	for _, tc := range []struct {
		name, createdAt string
		after           bool
	}{
		{"audited after the decision", "2026-03-16T09:00:00.000000Z", false},
		{"audited the same moment", "2026-03-15T18:00:00.000000Z", false},
		{"decision after the audit", "2026-03-15T17:59:59.999999Z", true},
		{"note without time", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := budgetOverview()
			o.Audit = &store.OverviewAudit{AuditedOn: "2026-02-14", Result: store.AuditClean, CreatedAt: tc.createdAt}
			page, err := Report(o, "")
			if err != nil {
				t.Fatal(err)
			}
			s := string(page)
			inOrder(t, s, "Geprüft von der Kassenprüfung am 14.02.2026", "<h2>Soll und Ist 2026</h2>", "Das Soll ist nicht Gegenstand der Kassenprüfung.", "<h2>Buchungskette</h2>")
			if got := strings.Contains(s, after); got != tc.after {
				t.Errorf("sentence after the audit: %v, want %v", got, tc.after)
			}
		})
	}
}

// TestBudgetAbsent: without an adopted budget the report and the overview
// page are the same as before (golden files), and neither says Soll or
// Haushaltsplan (AK 2, AK 3).
func TestBudgetAbsent(t *testing.T) {
	o := overview(false)
	page, err := Report(o, "")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "report_draft.html", string(page))
	o.Audit = &store.OverviewAudit{AuditedOn: "2026-02-14", Result: store.AuditFindings, CreatedAt: "2026-02-14T10:00:00.000000Z"}
	audited, err := Report(o, "")
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "report_audited.html", string(audited))
	ov, err := OverviewPage(overview(false), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range [][]byte{page, audited, ov} {
		s := strings.Replace(string(p), css, "", 1)
		for _, never := range []string{"Soll", "Haushaltsplan", "stack", "data-label"} {
			if strings.Contains(s, never) {
				t.Errorf("holds %q without a plan", never)
			}
		}
	}
	withPlan := overview(false)
	withPlan.Budget = budgetOverview().Budget
	withPlan.Categories = budgetOverview().Categories
	ovPlan, err := OverviewPage(withPlan, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	// Without the section, the page with a plan is the page without one.
	s := string(ovPlan)
	i := strings.Index(s, "<section>\n<h2>Soll und Ist")
	j := strings.Index(s, "<section>\n<h2>Kostenstellen</h2>")
	if i < 0 || j < i || s[:i]+s[j:] != string(ov) {
		t.Error("the overview page with a plan differs beyond its section")
	}
}

// TestOverviewPageBudget: the overview page has the section after the
// areas with the sums of every area and of the year only, no category
// (AK 3).
func TestOverviewPageBudget(t *testing.T) {
	o := budgetOverview()
	page, err := OverviewPage(o, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	inOrder(t, s, "<h2>Einnahmen und Ausgaben nach Bereichen</h2>", "<h2>Soll und Ist 2026</h2>",
		"<p>Haushaltsplan Version 2, beschlossen am 14.03.2026 (Mitgliederversammlung). Verglichen wird die zuletzt beschlossene Fassung; ein Nachtrag ersetzt die frühere.</p>",
		"<p>Das Soll ist nicht Gegenstand der Kassenprüfung.</p>\n<p>Die Posten je Kategorie stehen im Kassenbericht.</p>\n<table class=\"stack\" aria-label=\"Soll und Ist nach Bereichen\">",
		`<th scope="col">Bereich</th><th scope="col" class="num">Soll</th><th scope="col" class="num">Ist</th><th scope="col" class="val">Ist − Soll</th>`,
		`<td data-label="Bereich">Ideeller Bereich – Einnahmen</td><td class="num" data-label="Soll">5.200,00 €</td><td class="num" data-label="Ist">6.300,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.100,00 €</span> mehr eingenommen als geplant</td>`,
		`<td data-label="Bereich">Ideeller Bereich – Ausgaben</td>`, `<td data-label="Bereich">Ideeller Bereich – Überschuss</td>`,
		`<td data-label="Bereich">Vermögensverwaltung – Einnahmen</td>`, `<td data-label="Bereich">Zweckbetrieb – Überschuss</td>`,
		`<td data-label="Bereich">Wirtschaftlicher Geschäftsbetrieb – Ausgaben</td><td class="num" data-label="Soll">100,00 €</td><td class="num" data-label="Ist">0,00 €</td>`,
		`<th scope="row" data-label="Bereich">Gesamt – Einnahmen</th><td class="num" data-label="Soll">5.700,00 €</td><td class="num" data-label="Ist">6.850,00 €</td>`,
		`<th scope="row" data-label="Bereich">Gesamt – Überschuss</th><td class="num" data-label="Soll">4.100,00 €</td><td class="num" data-label="Ist">5.600,00 €</td><td class="val" data-label="Ist − Soll"><span class="num">+1.500,00 €</span> Überschuss höher als geplant</td>`,
		"<h2>Kostenstellen</h2>",
	)
	sec := section(s)
	for _, never := range []string{"Mitgliedsbeiträge", "Spenden", "Zuschuss", "nicht geplant", "<h3>", ">Kategorie<", "data-label=\"Kategorie\""} {
		if strings.Contains(sec, never) {
			t.Errorf("section holds %q", never)
		}
	}
	if n := strings.Count(sec, "<tr>") + strings.Count(sec, `<tr class="sum">`); n != 1+4*3+3 {
		t.Errorf("%d rows, want head, 12 of the areas and 3 of the total", n)
	}
}

// TestBudgetStack: every table of the section has the class stack and a
// name (aria-label, no caption), no frame of a wide table and data-label
// on every cell; the head of every table has the four columns (AK 4).
func TestBudgetStack(t *testing.T) {
	report, err := Report(budgetOverview(), "")
	if err != nil {
		t.Fatal(err)
	}
	ov, err := OverviewPage(budgetOverview(), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	cell := regexp.MustCompile(`<t[dh] [^>]*>|<t[dh]>`)
	for name, page := range map[string]string{"report": string(report), "overview": string(ov)} {
		sec := section(page)
		if sec == "" {
			t.Fatalf("%s: no section", name)
		}
		if strings.Contains(sec, "wide") || strings.Contains(sec, "<div") || strings.Contains(sec, "<caption") {
			t.Errorf("%s: a frame in the section", name)
		}
		if strings.Count(sec, "<table") != strings.Count(sec, `<table class="stack" aria-label="Soll und Ist`) {
			t.Errorf("%s: a table without the class stack", name)
		}
		_, body, _ := strings.Cut(sec, "<tbody>")
		for _, tbody := range strings.Split(sec, "<tbody>")[1:] {
			tbody, _, _ = strings.Cut(tbody, "</tbody>")
			for _, c := range cell.FindAllString(tbody, -1) {
				if !strings.Contains(c, "data-label=") {
					t.Errorf("%s: cell without data-label: %s", name, c)
				}
			}
		}
		if body == "" || strings.Count(sec, "<thead>") != strings.Count(sec, "<table") || strings.Count(sec, `<th scope="col"`) != 4*strings.Count(sec, "<thead>") {
			t.Errorf("%s: heads of the tables", name)
		}
	}
}

// TestBudgetCSV: head, BOM, ";", CRLF, decimal comma, the order version,
// categories, areas, total, differences with "-", the notes of a
// direction without plan and the formula guard (AK 6, AK 7).
func TestBudgetCSV(t *testing.T) {
	o := budgetOverview()
	for i := range o.Budget.Lines {
		if o.Budget.Lines[i].Key == "spenden" {
			o.Budget.Lines[i].NameDe = "=SUM(A1)"
		}
	}
	file, err := BudgetCSV(o)
	if err != nil {
		t.Fatal(err)
	}
	s := string(file)
	const head = "Abschnitt;Bereich;Schlüssel;Name;Soll Einnahmen;Ist Einnahmen;Abweichung Einnahmen (Ist − Soll);Soll Ausgaben;Ist Ausgaben;Abweichung Ausgaben (Ist − Soll);Soll Überschuss;Ist Überschuss;Abweichung Überschuss (Ist − Soll);Hinweis\r\n"
	if !strings.HasPrefix(s, "\uFEFF"+head) {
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
		strings.Split(strings.TrimSuffix(head, "\r\n"), ";"),
		{"Haushaltsplan", "", "", "Version 2, beschlossen am 14.03.2026 (Mitgliederversammlung)", "", "", "", "", "", "", "", "", "", ""},
		{"Kategorie", "IDEELL", "beitraege", "Mitgliedsbeiträge", "5000,00", "6000,00", "1000,00", "0,00", "0,00", "0,00", "5000,00", "6000,00", "1000,00", ""},
		{"Kategorie", "IDEELL", "fahrt", "Fahrtkosten", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", ""},
		{"Kategorie", "IDEELL", "spenden", "'=SUM(A1)", "0,00", "300,00", "300,00", "0,00", "0,00", "0,00", "0,00", "300,00", "300,00", "Einnahmen nicht geplant"},
		{"Kategorie", "IDEELL", "versicherung", "Versicherungen", "0,00", "0,00", "0,00", "1500,00", "1250,00", "-250,00", "-1500,00", "-1250,00", "250,00", ""},
		{"Kategorie", "IDEELL", "zuschuss", "Zuschuss Stadt", "200,00", "0,00", "-200,00", "0,00", "0,00", "0,00", "200,00", "0,00", "-200,00", ""},
		{"Kategorie", "WGB", "theke", "<script>alert(1)</script>", "500,00", "550,00", "50,00", "100,00", "0,00", "-100,00", "400,00", "550,00", "150,00", ""},
		{"Bereich", "IDEELL", "", "Ideeller Bereich", "5200,00", "6300,00", "1100,00", "1500,00", "1250,00", "-250,00", "3700,00", "5050,00", "1350,00", ""},
		{"Bereich", "VV", "", "Vermögensverwaltung", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", ""},
		{"Bereich", "ZB", "", "Zweckbetrieb", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", "0,00", ""},
		{"Bereich", "WGB", "", "Wirtschaftlicher Geschäftsbetrieb", "500,00", "550,00", "50,00", "100,00", "0,00", "-100,00", "400,00", "550,00", "150,00", ""},
		{"Summe", "", "", "Gesamt", "5700,00", "6850,00", "1150,00", "1600,00", "1250,00", "-350,00", "4100,00", "5600,00", "1500,00", ""},
	}
	if len(rows) != len(want) {
		t.Fatalf("rows %q", rows)
	}
	for i := range want {
		if strings.Join(rows[i], "|") != strings.Join(want[i], "|") {
			t.Errorf("row %d: %q, want %q", i, rows[i], want[i])
		}
	}
	if BudgetCSVName(2026) != "soll-ist-2026.csv" {
		t.Fatal(BudgetCSVName(2026))
	}

	o.Budget.Lines = append(o.Budget.Lines, store.BudgetCompareLine{Area: "ZB", CategoryID: "c7", Key: "kurs", NameDe: "Kurse", InCents: 100, OutCents: 50, DiffInCents: 100, DiffOutCents: 50})
	file, err = BudgetCSV(o)
	if err != nil || !strings.Contains(string(file), "\r\nKategorie;ZB;kurs;Kurse;0,00;1,00;1,00;0,00;0,50;0,50;0,00;0,50;0,50;Einnahmen nicht geplant, Ausgaben nicht geplant\r\n") {
		t.Fatalf("both directions without plan: %v", err)
	}

	o.Budget = nil
	if _, err := BudgetCSV(o); !errors.Is(err, ErrNoBudget) {
		t.Fatal(err)
	}
	o = budgetOverview()
	o.Budget.Lines[0].InCents, o.Budget.Lines[0].OutCents = math.MaxInt64, -1
	if _, err := BudgetCSV(o); err == nil {
		t.Fatal("overflow")
	}
}

// TestDiffText: sign and word of every direction, 0 without sign.
func TestDiffText(t *testing.T) {
	for _, tc := range []struct {
		cents        int64
		kind, amount string
		word         string
	}{
		{123_456, kindIn, "+1.234,56 €", "mehr eingenommen als geplant"},
		{-5, kindOut, "−0,05 €", "weniger ausgegeben als geplant"},
		{0, kindSurplus, "0,00 €", "wie geplant"},
		{math.MinInt64, kindSurplus, "−92.233.720.368.547.758,08 €", "Überschuss niedriger als geplant"},
	} {
		if a, w := diffText(tc.cents, tc.kind); a != tc.amount || w != tc.word {
			t.Errorf("%d %s: %q %q", tc.cents, tc.kind, a, w)
		}
	}
}
