// Package printout renders the cash report (Kassenbericht) of a fiscal
// year as a page to print, always in German and marked as draft until
// the year has its audit note (then it carries a note on it instead),
// the overview of the year as a page to print, marked as working state,
// and as CSV, the report of a cash count (DayReport) and the report of
// the audit (Audit). Every page shares one inline style allowed by its
// hash, no script and no form; every value is escaped by html/template.
// Only the report of the audit names persons (the auditors, as they
// typed their names); only the report of a count lists the expenses of
// its day.
package printout

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

//go:embed report.css
var css string

// StyleSource is the CSP source of the style of every page, 'sha256-…',
// also for the policy of the UI that opens them as blob: URL.
var StyleSource = func() string {
	sum := sha256.Sum256([]byte(css))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// CSP is the Content-Security-Policy of every page: their style and
// nothing else.
var CSP = "default-src 'none'; style-src " + StyleSource

// The fixed sentences of the report (Prüfpunkte R11 and R12).
const (
	NoTaxAdvice  = "Diese Übersicht ersetzt keine Steuererklärung und keine Steuerberatung."
	vatNote      = "Umsatzsteuer rechnet das Modul nicht. Entfällt die Kleinunternehmerregelung, Steuerberatung hinzuziehen"
	Depreciation = "Anschaffungen zählen voll im Jahr der Zahlung; keine Abschreibungen, Forderungen oder Verbindlichkeiten. " +
		"Abschreibung und geringwertige Wirtschaftsgüter im WGB klärt die Steuerberatung."
)

// CarryNote is the sentence of the overview and the cash report on a
// carry correction on January 1st (Prüfpunkt R4-y).
const CarryNote = "Enthält eine Übertragskorrektur am 1.1.: Der Anfangsbestand war von Hand anders gesetzt als der gezählte Endbestand des Vorjahres."

// carryRow is a carry correction as a row: the account, the document
// number and the amount with sign.
type carryRow struct{ Account, DocNo, Amount string }

// carryRows are the carry corrections of o as rows, the account by code
// and name.
func carryRows(o store.Overview) []carryRow {
	names := map[string]string{}
	for _, a := range o.Accounts {
		names[a.ID] = a.Code + " " + a.Name
	}
	var out []carryRow
	for _, c := range o.CarryCorrections {
		out = append(out, carryRow{Account: names[c.AccountID], DocNo: c.DocNo, Amount: Money(c.AmountCents)})
	}
	return out
}

// VATNote is the note on VAT for year (R11): with the limit of § 23a
// UStG of the year when limits.Table has one.
func VATNote(year int) string {
	lim, ok := limits.Table[year]
	if !ok {
		return vatNote + "."
	}
	return vatNote + "; Durchschnittssatz " + limits.LawVATAverage + " (7 %) bei Vorjahresumsatz bis " + euros(lim.VATAverage) + "."
}

// AreaNames are the German names of the areas.
var AreaNames = map[string]string{
	"IDEELL": "Ideeller Bereich",
	"VV":     "Vermögensverwaltung",
	"ZB":     "Zweckbetrieb",
	"WGB":    "Wirtschaftlicher Geschäftsbetrieb",
}

var kindNames = map[string]string{store.KindBank: "Bankkonto", store.KindCash: "Kasse"}

// amounts is a row of income, expense and surplus as text.
type amounts struct{ In, Out, Surplus string }

type accountRow struct {
	Code, Name, Kind string
	Opening          string
	OpeningMissing   bool
	In, Out, Closing string
}

type categoryRow struct {
	Name       string
	Cur, Prior amounts
}

type areaBlock struct {
	Name       string
	Rows       []categoryRow
	Cur, Prior amounts
}

type reportPage struct {
	// Club is the name of the club from the core; "" leaves the line out.
	Club            string
	Year, PriorYear int
	HasPrior        bool
	AsOf            string
	Accounts        []accountRow
	Areas           []areaBlock
	Total, Prior    amounts
	Transfers       string
	Chain           string
	Entries         string
	Head            string
	Notes           []string
	// Audited is the note on the audit (ReportAuditNote); "" keeps the
	// report a draft (R13-h).
	Audited string
	// Carry are the carry corrections, CarryNote their sentence.
	Carry     []carryRow
	CarryNote string
	// Plan is the section Soll und Ist, nil without an adopted budget.
	Plan *planSection
	// Reserves is the section Rücklagen, nil without a reserve with a
	// move (F6-i).
	Reserves *reservesSection
}

// Report renders the cash report of o: balances per account, income and
// expense per area and category, the surplus, a column of the year
// before when o.Prior is set, the adopted budget against the actual
// figures when o.Budget is set, the reserves when one has a move and the
// head of the hash chain; club, the name of the club, heads it unless it
// is "".
func Report(o store.Overview, club string) ([]byte, error) {
	asOf, err := time.Parse(time.DateOnly, o.AsOf)
	if err != nil {
		return nil, fmt.Errorf("printout: as of: %w", err)
	}
	var c calc
	p := reportPage{Club: club, Year: o.Year, PriorYear: o.Year - 1, HasPrior: o.Prior != nil, AsOf: asOf.Format("02.01.2006"),
		Transfers: Money(o.TransfersCents), Chain: chainState(o.Chain), Entries: plural(o.Chain.Count, "Buchung", "Buchungen"), Head: o.Chain.Head,
		Notes: []string{NoTaxAdvice, VATNote(o.Year), Depreciation}}
	if o.Audit != nil {
		p.Audited = ReportAuditNote(*o.Audit)
	}
	if p.Carry = carryRows(o); len(p.Carry) > 0 {
		p.CarryNote = CarryNote
	}
	if p.Plan, err = planOf(o, true); err != nil {
		return nil, err
	}
	p.Reserves = reservesOf(o)
	for _, a := range o.Accounts {
		p.Accounts = append(p.Accounts, accountRow{Code: a.Code, Name: a.Name, Kind: kindNames[a.Kind], Opening: Money(a.OpeningCents),
			OpeningMissing: a.OpeningMissing, In: Money(a.InCents), Out: Money(a.OutCents), Closing: Money(a.ClosingCents)})
	}
	prior := store.YearSums{}
	if o.Prior != nil {
		prior = *o.Prior
	}
	for i, area := range o.Areas {
		b := areaBlock{Name: AreaNames[area.Area], Cur: c.amounts(area.InCents, area.OutCents)}
		if o.Prior != nil {
			b.Prior = c.amounts(prior.Areas[i].InCents, prior.Areas[i].OutCents)
		}
		priorCats := map[string]store.CategorySum{}
		for _, cs := range prior.Categories {
			if cs.Area == area.Area {
				priorCats[cs.CategoryID] = cs
			}
		}
		for _, cs := range o.Categories {
			if cs.Area != area.Area {
				continue
			}
			row := categoryRow{Name: cs.NameDe, Cur: c.amounts(cs.InCents, cs.OutCents)}
			if pc, ok := priorCats[cs.CategoryID]; ok {
				row.Prior = c.amounts(pc.InCents, pc.OutCents)
				delete(priorCats, cs.CategoryID)
			} else if o.Prior != nil {
				row.Prior = c.amounts(0, 0)
			}
			b.Rows = append(b.Rows, row)
		}
		// Categories of the year before only, in the order of the store.
		for _, cs := range prior.Categories {
			if _, ok := priorCats[cs.CategoryID]; ok && cs.Area == area.Area {
				b.Rows = append(b.Rows, categoryRow{Name: cs.NameDe, Cur: c.amounts(0, 0), Prior: c.amounts(cs.InCents, cs.OutCents)})
			}
		}
		p.Areas = append(p.Areas, b)
	}
	p.Total = c.amounts(o.Totals.InCents, o.Totals.OutCents)
	if o.Prior != nil {
		p.Prior = c.amounts(prior.Totals.InCents, prior.Totals.OutCents)
	}
	if c.err != nil {
		return nil, c.err
	}
	var buf bytes.Buffer
	if err := reportTemplate.Execute(&buf, p); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

// errOverflow means a surplus does not fit into int64.
var errOverflow = errors.New("printout: sum overflow")

// calc computes surpluses and remembers an overflow.
type calc struct{ err error }

func (c *calc) surplus(in, out int64) int64 {
	r := in - out
	if (out > 0 && r > in) || (out < 0 && r < in) {
		c.err = errOverflow
	}
	return r
}

func (c *calc) add(a, b int64) int64 {
	r := a + b
	if (b > 0 && r < a) || (b < 0 && r > a) {
		c.err = errOverflow
	}
	return r
}

func (c *calc) amounts(in, out int64) amounts {
	return amounts{In: Money(in), Out: Money(out), Surplus: Money(c.surplus(in, out))}
}

// Money writes cents as "-1.322,00 €".
func Money(cents int64) string {
	return amount(cents, true) + " €"
}

// euros writes whole euros as "50.000 €".
func euros(cents int64) string {
	s := amount(cents, true)
	return strings.TrimSuffix(s, ",00") + " €"
}

// amount writes cents with decimal comma, with or without thousands
// dots, and a minus sign when negative.
func amount(cents int64, dots bool) string {
	sign := ""
	u := uint64(cents)
	if cents < 0 {
		sign, u = "-", -u
	}
	whole := strconv.FormatUint(u/100, 10)
	if dots {
		var b strings.Builder
		for i, r := range whole {
			if i > 0 && (len(whole)-i)%3 == 0 {
				b.WriteByte('.')
			}
			b.WriteRune(r)
		}
		whole = b.String()
	}
	return fmt.Sprintf("%s%s,%02d", sign, whole, u%100)
}

var reportTemplate = template.Must(template.New("report").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
<title>Kassenbericht {{.Year}}{{if not .Audited}} – Entwurf{{end}}</title>
<style>` + css + `</style>
</head>
<body>
<header>
{{if .Club}}<p class="club">{{.Club}}</p>
{{end}}{{if not .Audited}}<p class="draft">Entwurf</p>
{{end}}<h1>Kassenbericht {{.Year}}</h1>
<p>Stand: {{.AsOf}} · Einnahmen-Überschuss-Rechnung nach dem Zuflussprinzip{{if not .Audited}}, ohne Prüfvermerk{{end}}</p>
{{if .Audited}}<p>{{.Audited}}</p>
{{end}}</header>
<main>
<section>
<h2>Bestände der Konten</h2>
<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>
<div class="wide" role="region" tabindex="0" aria-label="Bestände der Konten">
<table>
<thead><tr><th scope="col">Konto</th><th scope="col" class="kind">Art</th><th scope="col" class="num">Anfangsbestand 1.1.</th><th scope="col" class="num">Zugänge</th><th scope="col" class="num">Abgänge</th><th scope="col" class="num">Endbestand</th></tr></thead>
<tbody>
{{range .Accounts}}<tr><td>{{.Code}} {{.Name}}</td><td class="kind">{{.Kind}}</td><td class="num">{{.Opening}}{{if .OpeningMissing}} (fehlt){{end}}</td><td class="num">{{.In}}</td><td class="num">{{.Out}}</td><td class="num">{{.Closing}}</td></tr>
{{else}}<tr><td colspan="6">Keine Konten.</td></tr>
{{end}}</tbody>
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
<section>
<h2>Einnahmen und Ausgaben nach Bereichen</h2>
<p class="wide-hint">Breite Tabelle: zum Weiterlesen seitlich scrollen oder wischen.</p>
{{range .Areas}}<h3>{{.Name}}</h3>
<div class="wide" role="region" tabindex="0" aria-label="Einnahmen und Ausgaben: {{.Name}}">
<table>
<thead><tr><th scope="col">Kategorie</th><th scope="col" class="num">Einnahmen {{$.Year}}</th><th scope="col" class="num">Ausgaben {{$.Year}}</th>{{if $.HasPrior}}<th scope="col" class="num prior">Einnahmen {{$.PriorYear}}</th><th scope="col" class="num prior">Ausgaben {{$.PriorYear}}</th>{{end}}</tr></thead>
<tbody>
{{range .Rows}}<tr><td>{{.Name}}</td><td class="num">{{.Cur.In}}</td><td class="num">{{.Cur.Out}}</td>{{if $.HasPrior}}<td class="num prior">{{.Prior.In}}</td><td class="num prior">{{.Prior.Out}}</td>{{end}}</tr>
{{else}}<tr><td colspan="{{if $.HasPrior}}5{{else}}3{{end}}">Keine Buchungen.</td></tr>
{{end}}<tr class="sum"><th scope="row">Summe</th><td class="num">{{.Cur.In}}</td><td class="num">{{.Cur.Out}}</td>{{if $.HasPrior}}<td class="num prior">{{.Prior.In}}</td><td class="num prior">{{.Prior.Out}}</td>{{end}}</tr>
<tr class="sum"><th scope="row">Überschuss</th><td class="num" colspan="2">{{.Cur.Surplus}}</td>{{if $.HasPrior}}<td class="num prior" colspan="2">{{.Prior.Surplus}}</td>{{end}}</tr>
</tbody>
</table>
</div>
{{end}}</section>
<section>
<h2>Gesamt</h2>
<table>
<thead><tr><th scope="col"></th><th scope="col" class="num">{{.Year}}</th>{{if .HasPrior}}<th scope="col" class="num prior">{{.PriorYear}}</th>{{end}}</tr></thead>
<tbody>
<tr><th scope="row">Einnahmen</th><td class="num">{{.Total.In}}</td>{{if .HasPrior}}<td class="num prior">{{.Prior.In}}</td>{{end}}</tr>
<tr><th scope="row">Ausgaben</th><td class="num">{{.Total.Out}}</td>{{if .HasPrior}}<td class="num prior">{{.Prior.Out}}</td>{{end}}</tr>
<tr class="sum"><th scope="row">Überschuss</th><td class="num">{{.Total.Surplus}}</td>{{if .HasPrior}}<td class="num prior">{{.Prior.Surplus}}</td>{{end}}</tr>
</tbody>
</table>
</section>
` + reportPlanHTML + reportReservesHTML + `<section>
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
