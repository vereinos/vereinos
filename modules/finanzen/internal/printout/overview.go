package printout

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/limits"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// The German words of the overview page, all in one place: names and
// states of the lights, the notes of a reason and of a red light. The
// red sentences are approved Prüfpunkte (R6, R15, R7, R10).
var (
	lightNames = map[string]string{
		limits.WGB:                  "Wirtschaftlicher Geschäftsbetrieb",
		limits.SportEvents:          "Sportliche Veranstaltungen",
		limits.SmallBusinessPrior:   "Kleinunternehmer, Umsatz des Vorjahres",
		limits.SmallBusinessCurrent: "Kleinunternehmer, Umsatz des laufenden Jahres",
		limits.TimelyUse:            "Zeitnahe Mittelverwendung",
	}
	stateWords = map[string]string{
		limits.Green:  "Grün",
		limits.Yellow: "Gelb",
		limits.Red:    "Rot",
		limits.Grey:   "Grau",
		limits.Off:    "greift nicht",
	}
	reasonNotes = map[string]string{
		limits.ReasonNoLimits:                "Für %d sind keine Grenzwerte hinterlegt.",
		limits.ReasonPriorYearMissing:        "Vorjahr fehlt in der Kasse.",
		limits.ReasonNextYearNoSmallBusiness: "Ab dem Folgejahr kein Kleinunternehmer.",
	}
	redNotes = map[string]string{
		limits.WGB:                  "Steuerberatung hinzuziehen",
		limits.SportEvents:          "wird wirtschaftlicher Geschäftsbetrieb, Option nach § 67a Abs. 2 AO prüfen",
		limits.SmallBusinessPrior:   "Steuerberatung hinzuziehen",
		limits.SmallBusinessCurrent: "Kleinunternehmerregelung entfällt sofort, Steuerberatung hinzuziehen",
		limits.TimelyUse:            "Mittel bis Ende des zweiten Folgejahres verwenden",
	}
	yellowNote = "Gelb ab " + strconv.Itoa(limits.YellowPercent) + " % der Grenze ist eine Wahl des Moduls, keine Rechtsvorschrift."
	yearStates = map[string]string{store.YearOpen: "offen", store.YearClosed: "abgeschlossen"}
)

type lightRow struct {
	Name, State, Class, Basis, Limit, Share, Law, LimitsYear, Note string
}

type sumRow struct {
	Name string
	amounts
}

type overviewPage struct {
	// Club is the name of the club from the core; "" leaves the line out.
	Club        string
	Year        int
	AsOf, State string
	Areas       []sumRow
	Total       amounts
	Transfers   string
	CostCenters []sumRow
	Lights      []lightRow
	YellowNote  string
	Chain       string
	Entries     string
	Head        string
	Notes       []string
	Carry       []carryRow
	CarryNote   string
	// Plan is the section Soll und Ist with sums only, nil without an
	// adopted budget.
	Plan *planSection
	// Reserves is the section Rücklagen as in the cash report, nil
	// without a reserve with a move (F6-iii).
	Reserves *reservesSection
}

// OverviewPage renders the overview of o to print, always in German and
// marked as working state: sums per area and cost centre, the adopted
// budget against them per area when o.Budget is set, the reserves with a
// move as in the cash report, and lights,
// which the caller computes so that page and JSON agree. No categories,
// no year before, no entries. club, the name of the club, heads it
// unless it is "".
func OverviewPage(o store.Overview, lights []limits.Light, club string) ([]byte, error) {
	asOf, err := time.Parse(time.DateOnly, o.AsOf)
	if err != nil {
		return nil, fmt.Errorf("printout: as of: %w", err)
	}
	var c calc
	p := overviewPage{Club: club, Year: o.Year, AsOf: asOf.Format("02.01.2006"), State: yearStates[o.State],
		Transfers: Money(o.TransfersCents), Chain: chainState(o.Chain), Entries: plural(o.Chain.Count, "Buchung", "Buchungen"), Head: o.Chain.Head,
		YellowNote: yellowNote, Notes: []string{NoTaxAdvice, VATNote(o.Year), Depreciation}}
	for _, a := range o.Areas {
		p.Areas = append(p.Areas, sumRow{Name: AreaNames[a.Area], amounts: c.amounts(a.InCents, a.OutCents)})
	}
	p.Total = c.amounts(o.Totals.InCents, o.Totals.OutCents)
	if p.Carry = carryRows(o); len(p.Carry) > 0 {
		p.CarryNote = CarryNote
	}
	if p.Plan, err = planOf(o, false); err != nil {
		return nil, err
	}
	p.Reserves = reservesOf(o)
	for _, cc := range o.CostCenters {
		name := "ohne Kostenstelle"
		if cc.Name != nil {
			name = *cc.Name
		}
		p.CostCenters = append(p.CostCenters, sumRow{Name: name, amounts: c.amounts(cc.InCents, cc.OutCents)})
	}
	if c.err != nil {
		return nil, c.err
	}
	for _, l := range lights {
		p.Lights = append(p.Lights, lightRowOf(l, o.Year))
	}
	var buf bytes.Buffer
	if err := overviewTemplate.Execute(&buf, p); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

// chainState is "Kette vollständig" or where the chain is broken.
func chainState(ch store.OverviewChain) string {
	if ch.BrokenAt != nil {
		return "Kette unterbrochen bei Nr. " + strconv.Itoa(*ch.BrokenAt)
	}
	return "Kette vollständig"
}

// lightRowOf is l of the overview of year as a row of text.
func lightRowOf(l limits.Light, year int) lightRow {
	r := lightRow{Name: lightNames[l.Key], State: stateWords[l.State], Class: "light-" + l.State, Basis: Money(l.BasisCents), Law: l.Law}
	if l.LimitCents != nil {
		r.Limit = Money(*l.LimitCents)
		if share, ok := sharePercent(l.BasisCents, *l.LimitCents); ok {
			r.Share = strconv.FormatInt(share, 10) + " %"
		}
	}
	if l.LimitsYear != nil {
		r.LimitsYear = strconv.Itoa(*l.LimitsYear)
	}
	switch {
	case l.Reason != nil && *l.Reason == limits.ReasonNoLimits:
		r.Note = fmt.Sprintf(reasonNotes[*l.Reason], year)
	case l.Reason != nil:
		r.Note = reasonNotes[*l.Reason]
	case l.State == limits.Red:
		r.Note = redNotes[l.Key]
	}
	return r
}

// sharePercent is basis in whole percent of limit, rounded down. It
// divides basis by a hundredth of limit, so it cannot overflow; a limit
// below 100 cents has no share.
func sharePercent(basis, limit int64) (int64, bool) {
	if limit < 100 {
		return 0, false
	}
	d := limit / 100
	q := basis / d
	if basis%d != 0 && basis < 0 {
		q--
	}
	return q, true
}

var overviewTemplate = template.Must(template.New("overview").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
<title>Jahresübersicht {{.Year}} – Arbeitsstand</title>
<style>` + css + `</style>
</head>
<body>
<header>
{{if .Club}}<p class="club">{{.Club}}</p>
{{end}}<p class="draft">Arbeitsstand</p>
<h1>Jahresübersicht {{.Year}} – Arbeitsstand</h1>
<p>kein Kassenbericht, ohne Prüfvermerk</p>
<p>Stand: {{.AsOf}} · Jahr {{.State}}</p>
</header>
<main>
<section>
<h2>Einnahmen und Ausgaben nach Bereichen</h2>
<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>
<div class="wide" role="region" tabindex="0" aria-label="Einnahmen und Ausgaben nach Bereichen">
<table>
<thead><tr><th scope="col">Bereich</th><th scope="col" class="num">Einnahmen</th><th scope="col" class="num">Ausgaben</th><th scope="col" class="num">Überschuss</th></tr></thead>
<tbody>
{{range .Areas}}<tr><td>{{.Name}}</td><td class="num">{{.In}}</td><td class="num">{{.Out}}</td><td class="num">{{.Surplus}}</td></tr>
{{end}}<tr class="sum"><th scope="row">Gesamt</th><td class="num">{{.Total.In}}</td><td class="num">{{.Total.Out}}</td><td class="num">{{.Total.Surplus}}</td></tr>
</tbody>
</table>
</div>
<p>Umbuchungen zwischen den Konten: {{.Transfers}} (nicht in der Einnahmen-Überschuss-Rechnung).</p>
{{if .Carry}}<p>{{.CarryNote}}</p>
<table>
<thead><tr><th scope="col">Konto</th><th scope="col">Beleg</th><th scope="col" class="num">Betrag</th></tr></thead>
<tbody>
{{range .Carry}}<tr><td>{{.Account}}</td><td>{{.DocNo}}</td><td class="num">{{.Amount}}</td></tr>
{{end}}</tbody>
</table>
{{end}}</section>
` + overviewPlanHTML + reportReservesHTML + `<section>
<h2>Kostenstellen</h2>
<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>
<div class="wide" role="region" tabindex="0" aria-label="Kostenstellen">
<table>
<thead><tr><th scope="col">Kostenstelle</th><th scope="col" class="num">Einnahmen</th><th scope="col" class="num">Ausgaben</th><th scope="col" class="num">Überschuss</th></tr></thead>
<tbody>
{{range .CostCenters}}<tr><td>{{.Name}}</td><td class="num">{{.In}}</td><td class="num">{{.Out}}</td><td class="num">{{.Surplus}}</td></tr>
{{else}}<tr><td colspan="4">Keine Buchungen.</td></tr>
{{end}}</tbody>
</table>
</div>
</section>
<section>
<h2>Ampeln zu steuerlichen Grenzen</h2>
<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>
<div class="wide" role="region" tabindex="0" aria-label="Ampeln zu steuerlichen Grenzen">
<table>
<thead><tr><th scope="col">Ampel</th><th scope="col">Zustand</th><th scope="col" class="num">Grundlage</th><th scope="col" class="num">Grenze</th><th scope="col" class="num">Anteil</th><th scope="col">Rechtsgrundlage</th><th scope="col">Grenzwerte aus</th><th scope="col">Hinweis</th></tr></thead>
<tbody>
{{range .Lights}}<tr><td>{{.Name}}</td><td class="light {{.Class}}">{{.State}}</td><td class="num">{{.Basis}}</td><td class="num">{{.Limit}}</td><td class="num">{{.Share}}</td><td>{{.Law}}</td><td>{{.LimitsYear}}</td><td>{{.Note}}</td></tr>
{{end}}</tbody>
</table>
</div>
<p>{{.YellowNote}}</p>
</section>
<section>
<h2>Buchungskette</h2>
<p>{{.Entries}} · {{.Chain}}</p>
<p>Kopf: <span class="head">{{.Head}}</span></p>
</section>
<section class="notes">
<h2>Hinweise</h2>
{{range .Notes}}<p>{{.}}</p>
{{end}}</section>
</main>
</body>
</html>
`))
