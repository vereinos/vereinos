package printout

import (
	"crypto/sha256"
	"encoding/base64"
	"math"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// inOrder fails unless every part is in s, each after the one before.
func inOrder(t *testing.T, s string, parts ...string) {
	t.Helper()
	at := 0
	for _, p := range parts {
		i := strings.Index(s[at:], p)
		if i < 0 {
			t.Fatalf("lacks %q after position %d", p, at)
		}
		at += i + len(p)
	}
}

// TestOverviewPage: head, areas in fixed order with total and transfers,
// cost centres with the one without last, escaped names, no categories
// or year before, chain, notes and the style hash (F1d-ii AK 2, AK 5).
func TestOverviewPage(t *testing.T) {
	o := overview(true)
	o.CostCenters[0].Name = ptr("<script>x</script>")
	page, err := OverviewPage(o, limits.Lights(o.Year, o.Basis, o.Settings, nil), "")
	if err != nil {
		t.Fatal(err)
	}
	s := string(page)
	inOrder(t, s,
		"<title>Jahresübersicht 2026 – Arbeitsstand</title>",
		"<h1>Jahresübersicht 2026 – Arbeitsstand</h1>", "kein Kassenbericht, ohne Prüfvermerk", "Stand: 26.11.2026 · Jahr abgeschlossen",
		"<td>Ideeller Bereich</td><td class=\"num\">6.000,00 €</td><td class=\"num\">1.250,00 €</td><td class=\"num\">4.750,00 €</td>",
		"<td>Vermögensverwaltung</td>", "<td>Zweckbetrieb</td>",
		"<td>Wirtschaftlicher Geschäftsbetrieb</td><td class=\"num\">550,00 €</td>",
		"<th scope=\"row\">Gesamt</th><td class=\"num\">6.550,00 €</td><td class=\"num\">1.250,00 €</td><td class=\"num\">5.300,00 €</td>",
		"Umbuchungen zwischen den Konten: 200,00 € (nicht in der Einnahmen-Überschuss-Rechnung).",
		"<td>&lt;script&gt;x&lt;/script&gt;</td><td class=\"num\">550,00 €</td>",
		"<td>ohne Kostenstelle</td><td class=\"num\">6.000,00 €</td>",
		"Ampeln zu steuerlichen Grenzen",
		"Gelb ab 80 % der Grenze ist eine Wahl des Moduls, keine Rechtsvorschrift.",
		"412 Buchungen · Kette vollständig", strings.Repeat("ab", 32),
		NoTaxAdvice, VATNote(2026), Depreciation,
	)
	for _, never := range []string{"<script>", "Mitgliedsbeiträge", "Versicherungen", "Zuschuss", "2025", "Girokonto", "Barkasse", "Entwurf",
		"<form", " style=", "Kette unterbrochen"} {
		if strings.Contains(s, never) {
			t.Errorf("holds %q", never)
		}
	}
	styles := regexp.MustCompile(`(?s)<style>(.*?)</style>`).FindAllStringSubmatch(s, -1)
	if len(styles) != 1 {
		t.Fatalf("styles %d", len(styles))
	}
	sum := sha256.Sum256([]byte(styles[0][1]))
	if StyleSource != "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'" {
		t.Fatal("style hash")
	}

	o = overview(false)
	o.State, o.CostCenters = store.YearOpen, nil
	o.Chain.BrokenAt = ptr(17)
	page, err = OverviewPage(o, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, string(page), "Jahr offen", "<h2>Kostenstellen</h2>", "Keine Buchungen.", "Kette unterbrochen bei Nr. 17")

	o.Totals = store.Totals{InCents: math.MaxInt64, OutCents: -1}
	if _, err := OverviewPage(o, nil, ""); err == nil {
		t.Fatal("overflow")
	}
	o = overview(false)
	o.AsOf = "26.11.2026"
	if _, err := OverviewPage(o, nil, ""); err == nil {
		t.Fatal("as of")
	}
}

// TestOverviewLights: every state as a word, every reason and every red
// light as a sentence, no limit or share when grey or off, the share
// rounded down (F1d-ii AK 3).
func TestOverviewLights(t *testing.T) {
	lim := ptr(int64(5_000_000))
	y := ptr(2026)
	for _, tc := range []struct {
		name string
		l    limits.Light
		want lightRow
	}{
		{"green", limits.Light{Key: limits.WGB, State: limits.Green, BasisCents: 1_000_000, LimitCents: lim, Law: limits.LawWGB, LimitsYear: y},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Grün", "light-green", "10.000,00 €", "50.000,00 €", "20 %", "§ 64 Abs. 3 AO", "2026", ""}},
		{"green with a negative basis", limits.Light{Key: limits.WGB, State: limits.Green, BasisCents: -30, LimitCents: lim, Law: limits.LawWGB, LimitsYear: y},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Grün", "light-green", "-0,30 €", "50.000,00 €", "", "§ 64 Abs. 3 AO", "2026", ""}},
		{"yellow at 80 %", limits.Light{Key: limits.WGB, State: limits.Yellow, BasisCents: 4_000_000, LimitCents: lim, Law: limits.LawWGB, LimitsYear: y},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Gelb", "light-yellow", "40.000,00 €", "50.000,00 €", "80 %", "§ 64 Abs. 3 AO", "2026", ""}},
		{"yellow rounded down", limits.Light{Key: limits.WGB, State: limits.Yellow, BasisCents: 4_999_999, LimitCents: lim, Law: limits.LawWGB, LimitsYear: y},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Gelb", "light-yellow", "49.999,99 €", "50.000,00 €", "99 %", "§ 64 Abs. 3 AO", "2026", ""}},
		{"red wgb", limits.Light{Key: limits.WGB, State: limits.Red, BasisCents: 5_000_001, LimitCents: lim, Law: limits.LawWGB, LimitsYear: y},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Rot", "light-red", "50.000,01 €", "50.000,00 €", "100 %", "§ 64 Abs. 3 AO", "2026",
				"Steuerberatung hinzuziehen"}},
		{"red sport", limits.Light{Key: limits.SportEvents, State: limits.Red, BasisCents: math.MaxInt64, LimitCents: lim, Law: limits.LawSportEvents, LimitsYear: y},
			lightRow{"Sportliche Veranstaltungen", "Rot", "light-red", Money(math.MaxInt64), "50.000,00 €", strconv.FormatInt(math.MaxInt64/50_000, 10) + " %",
				"§ 67a Abs. 1 S. 1 AO", "2026", "wird wirtschaftlicher Geschäftsbetrieb, Option nach § 67a Abs. 2 AO prüfen"}},
		{"red timely use", limits.Light{Key: limits.TimelyUse, State: limits.Red, BasisCents: 10_000_001, LimitCents: ptr(int64(10_000_000)), Law: limits.LawTimelyUse, LimitsYear: y},
			lightRow{"Zeitnahe Mittelverwendung", "Rot", "light-red", "100.000,01 €", "100.000,00 €", "100 %", "§ 55 Abs. 1 Nr. 5 S. 4 AO", "2026",
				"Mittel bis Ende des zweiten Folgejahres verwenden"}},
		{"red small business current", limits.Light{Key: limits.SmallBusinessCurrent, State: limits.Red, BasisCents: 10_000_001, LimitCents: ptr(int64(10_000_000)),
			Law: limits.LawSmallBusiness, LimitsYear: y},
			lightRow{"Kleinunternehmer, Umsatz des laufenden Jahres", "Rot", "light-red", "100.000,01 €", "100.000,00 €", "100 %", "§ 19 Abs. 1 UStG", "2026",
				"Kleinunternehmerregelung entfällt sofort, Steuerberatung hinzuziehen"}},
		{"yellow next year", limits.Light{Key: limits.SmallBusinessCurrent, State: limits.Yellow, Reason: ptr(limits.ReasonNextYearNoSmallBusiness),
			BasisCents: 2_500_001, LimitCents: ptr(int64(10_000_000)), Law: limits.LawSmallBusiness, LimitsYear: y},
			lightRow{"Kleinunternehmer, Umsatz des laufenden Jahres", "Gelb", "light-yellow", "25.000,01 €", "100.000,00 €", "25 %", "§ 19 Abs. 1 UStG", "2026",
				"Ab dem Folgejahr kein Kleinunternehmer."}},
		{"grey prior missing", limits.Light{Key: limits.SmallBusinessPrior, State: limits.Grey, Reason: ptr(limits.ReasonPriorYearMissing), Law: limits.LawSmallBusiness},
			lightRow{"Kleinunternehmer, Umsatz des Vorjahres", "Grau", "light-grey", "0,00 €", "", "", "§ 19 Abs. 1 UStG", "", "Vorjahr fehlt in der Kasse."}},
		{"grey no limits", limits.Light{Key: limits.WGB, State: limits.Grey, Reason: ptr(limits.ReasonNoLimits), BasisCents: 100, Law: limits.LawWGB},
			lightRow{"Wirtschaftlicher Geschäftsbetrieb", "Grau", "light-grey", "1,00 €", "", "", "§ 64 Abs. 3 AO", "", "Für 2028 sind keine Grenzwerte hinterlegt."}},
		{"off", limits.Light{Key: limits.SportEvents, State: limits.Off, Law: limits.LawSportEvents},
			lightRow{"Sportliche Veranstaltungen", "greift nicht", "light-off", "0,00 €", "", "", "§ 67a Abs. 1 S. 1 AO", "", ""}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			year := 2026
			if tc.l.Reason != nil && *tc.l.Reason == limits.ReasonNoLimits {
				year = 2028
			}
			if got := lightRowOf(tc.l, year); got != tc.want {
				t.Fatalf("%+v\nwant %+v", got, tc.want)
			}
		})
	}

	// The page shows the rows in the order given.
	o := overview(false)
	page, err := OverviewPage(o, []limits.Light{
		{Key: limits.TimelyUse, State: limits.Red, BasisCents: 10_000_001, LimitCents: ptr(int64(10_000_000)), Law: limits.LawTimelyUse, LimitsYear: ptr(2026)},
		{Key: limits.SportEvents, State: limits.Off, Law: limits.LawSportEvents},
		{Key: limits.WGB, State: limits.Green, BasisCents: -30, LimitCents: ptr(int64(5_000_000)), Law: limits.LawWGB, LimitsYear: ptr(2026)},
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	inOrder(t, string(page),
		`<tr><td>Zeitnahe Mittelverwendung</td><td class="light light-red">Rot</td><td class="num">100.000,01 €</td><td class="num">100.000,00 €</td><td class="num">100 %</td><td>§ 55 Abs. 1 Nr. 5 S. 4 AO</td><td>2026</td><td>Mittel bis Ende des zweiten Folgejahres verwenden</td></tr>`,
		`<tr><td>Sportliche Veranstaltungen</td><td class="light light-off">greift nicht</td><td class="num">0,00 €</td><td class="num"></td><td class="num"></td><td>§ 67a Abs. 1 S. 1 AO</td><td></td><td></td></tr>`,
		`<tr><td>Wirtschaftlicher Geschäftsbetrieb</td><td class="light light-green">Grün</td><td class="num">-0,30 €</td><td class="num">50.000,00 €</td><td class="num"></td><td>§ 64 Abs. 3 AO</td><td>2026</td><td></td></tr>`)
	if strings.Contains(string(page), "-1 %") {
		t.Error("the page shows a share of a negative basis")
	}
}

// TestLightWords: every key, state and reason of package limits has its
// German words.
func TestLightWords(t *testing.T) {
	for _, k := range []string{limits.WGB, limits.SportEvents, limits.SmallBusinessPrior, limits.SmallBusinessCurrent, limits.TimelyUse} {
		if lightNames[k] == "" || redNotes[k] == "" {
			t.Errorf("key %s", k)
		}
	}
	for _, s := range []string{limits.Green, limits.Yellow, limits.Red, limits.Grey, limits.Off} {
		if stateWords[s] == "" {
			t.Errorf("state %s", s)
		}
	}
	for _, r := range []string{limits.ReasonNoLimits, limits.ReasonPriorYearMissing, limits.ReasonNextYearNoSmallBusiness} {
		if reasonNotes[r] == "" {
			t.Errorf("reason %s", r)
		}
	}
}

func TestSharePercent(t *testing.T) {
	for _, tc := range []struct {
		basis, limit int64
		want         int64
		ok           bool
	}{
		{4_000_000, 5_000_000, 80, true},
		{3_999_999, 5_000_000, 79, true},
		{0, 5_000_000, 0, true},
		{4_999_999, 5_000_000, 99, true},
		{-1, 5_000_000, 0, false},
		{-30, 5_000_000, 0, false},
		{-1_000_000, 5_000_000, 0, false},
		{-50_000, 5_000_000, 0, false},
		{math.MaxInt64, 5_000_000, math.MaxInt64 / 50_000, true},
		{math.MinInt64, 5_000_000, 0, false},
		{math.MaxInt64, 100, math.MaxInt64, true},
		{50, 99, 0, false},
		{0, 0, 0, false},
	} {
		got, ok := sharePercent(tc.basis, tc.limit)
		if got != tc.want || ok != tc.ok {
			t.Errorf("%d/%d: %d %v", tc.basis, tc.limit, got, ok)
		}
	}
}

// TestOverviewPageWithoutReserves: no reserve, or only reserves without
// a move, leave the overview page byte for byte as before F6-iii.
func TestOverviewPageWithoutReserves(t *testing.T) {
	idle := store.ReserveYear{Year: 2026, Reserves: []store.ReserveInYear{{Reserve: store.Reserve{ID: "r", Kind: store.ReserveFree, Name: "Leer"}}},
		Hints: []string{store.HintTimelyUseExempt}}
	for _, tc := range []struct {
		file string
		o    store.Overview
	}{
		{"overview_page.html", overview(true)},
		{"overview_budget.html", budgetOverview()},
	} {
		for _, r := range []store.ReserveYear{{}, idle} {
			o := tc.o
			o.Reserves = r
			page, err := OverviewPage(o, limits.Lights(o.Year, o.Basis, o.Settings, nil), "")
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
