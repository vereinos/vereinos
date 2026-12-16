package printout

import (
	"fmt"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The German words of the section Soll und Ist (F5-iii-b), the same as
// overview.plan.* and budget.body.* in the UI (TestUIWording). The
// sentence on the audit is the decision of Prüfpunkt 1 (B) of
// 2026-11-29 and on paper only.
const (
	planTitle      = "Soll und Ist %d"
	planHead       = "Haushaltsplan Version %d, beschlossen am %s (%s)."
	planLatest     = "Verglichen wird die zuletzt beschlossene Fassung; ein Nachtrag ersetzt die frühere."
	planYearly     = "Soll gilt für das ganze Jahr, das Ist umfasst die Buchungen bis %s. Mitten im Jahr liegt das Ist deshalb meist unter dem Soll."
	planNotAudited = "Das Soll ist nicht Gegenstand der Kassenprüfung."
	planAfterAudit = "Version %d wurde nach der Kassenprüfung beschlossen."
	planPlanned    = "Soll"
	planActual     = "Ist"
	planDiff       = "Ist − Soll"
	planNotPlanned = "%s, nicht geplant"
	planEqual      = "wie geplant"
	planEmpty      = "Keine Planposition und keine Buchung."
	planTotal      = "Gesamt"
	// planTotalHead heads the total of the year in the cash report; the
	// h2 of the year above is Gesamt already.
	planTotalHead = "Gesamt Soll und Ist"
	// The names of the tables for a screen reader, as "Einnahmen und
	// Ausgaben: …" in report.go; a caption would print.
	planTableArea  = "Soll und Ist: "
	planTableAreas = "Soll und Ist nach Bereichen"
	// planDetails tells the reader of the overview page where the
	// categories are; it has the sums only.
	planDetails = "Die Posten je Kategorie stehen im Kassenbericht."
)

// The kinds of a comparison: income, expense and their surplus.
const (
	kindIn      = "in"
	kindOut     = "out"
	kindSurplus = "surplus"
)

var (
	planMore = map[string]string{
		kindIn:      "mehr eingenommen als geplant",
		kindOut:     "mehr ausgegeben als geplant",
		kindSurplus: "Überschuss höher als geplant",
	}
	planLess = map[string]string{
		kindIn:      "weniger eingenommen als geplant",
		kindOut:     "weniger ausgegeben als geplant",
		kindSurplus: "Überschuss niedriger als geplant",
	}
	// bodyNames are the German names of the bodies that adopt a budget.
	bodyNames = map[string]string{
		store.BodyMembersMeeting: "Mitgliederversammlung",
		store.BodyBoard:          "Vorstand",
		store.BodyOther:          "anderes Gremium",
	}
	// dirNames name the direction of a row.
	dirNames = map[string]string{kindIn: "Einnahmen", kindOut: "Ausgaben", kindSurplus: "Überschuss"}
)

// planRow is a row of planned, actual and actual − planned as text: the
// amount of the planned figure (NotPlanned: with "nicht geplant") and of
// the difference with its sign, then the word of the difference.
type planRow struct {
	Label      string
	Planned    string
	NotPlanned bool
	Actual     string
	// DiffPlus puts "+" before DiffAmount; html/template would escape it
	// as a value.
	DiffPlus   bool
	DiffAmount string
	DiffWord   string
}

// planArea is an area of the section: the rows of its categories (none
// on the overview page) and its sums.
type planArea struct {
	Name string
	Rows []planRow
	Sums []planRow
}

// planSection is the section Soll und Ist of the cash report and of the
// overview page.
type planSection struct {
	Title string
	Lines []string
	Areas []planArea
	Total []planRow
}

// day writes a day of the store (YYYY-MM-DD) as DD.MM.YYYY.
func day(s string) (string, error) {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return "", fmt.Errorf("printout: day: %w", err)
	}
	return d.Format("02.01.2006"), nil
}

// planOf is the section Soll und Ist of o, nil without an adopted
// budget. It takes every figure from o.Budget as it is. categories adds
// the rows of the categories to every area (the cash report); without,
// an area has its sums only (the overview page).
func planOf(o store.Overview, categories bool) (*planSection, error) {
	b := o.Budget
	if b == nil {
		return nil, nil
	}
	adopted, err := day(b.AdoptedOn)
	if err != nil {
		return nil, err
	}
	asOf, err := day(o.AsOf)
	if err != nil {
		return nil, err
	}
	audit := planNotAudited
	// Both are formatTime of the store: UTC, fixed width, so they order
	// as strings.
	if o.Audit != nil && o.Audit.CreatedAt != "" && b.AdoptedAt > o.Audit.CreatedAt {
		audit += " " + fmt.Sprintf(planAfterAudit, b.Version)
	}
	p := &planSection{Title: fmt.Sprintf(planTitle, o.Year), Lines: []string{
		fmt.Sprintf(planHead, b.Version, adopted, bodyName(b.AdoptedBody)) + " " + planLatest,
		fmt.Sprintf(planYearly, asOf),
		audit,
	}}
	for _, a := range b.Areas {
		name := AreaNames[a.Area]
		pa := planArea{Name: name}
		if categories {
			for _, l := range b.Lines {
				if l.Area != a.Area {
					continue
				}
				if l.PlannedIn || l.InCents != 0 {
					pa.Rows = append(pa.Rows, compareRow(l.NameDe+" – "+dirNames[kindIn], kindIn, l.PlannedInCents, l.InCents, l.DiffInCents, !l.PlannedIn))
				}
				if l.PlannedOut || l.OutCents != 0 {
					pa.Rows = append(pa.Rows, compareRow(l.NameDe+" – "+dirNames[kindOut], kindOut, l.PlannedOutCents, l.OutCents, l.DiffOutCents, !l.PlannedOut))
				}
			}
			pa.Sums = figureRows(a.BudgetFigures, "Summe "+dirNames[kindIn], "Summe "+dirNames[kindOut], dirNames[kindSurplus])
		} else {
			pa.Sums = figureRows(a.BudgetFigures, name+" – "+dirNames[kindIn], name+" – "+dirNames[kindOut], name+" – "+dirNames[kindSurplus])
		}
		p.Areas = append(p.Areas, pa)
	}
	if categories {
		p.Total = figureRows(b.Totals, dirNames[kindIn], dirNames[kindOut], dirNames[kindSurplus])
	} else {
		p.Total = figureRows(b.Totals, planTotal+" – "+dirNames[kindIn], planTotal+" – "+dirNames[kindOut], planTotal+" – "+dirNames[kindSurplus])
	}
	return p, nil
}

// bodyName is the German name of a body, the code itself when unknown.
func bodyName(body string) string {
	if n, ok := bodyNames[body]; ok {
		return n
	}
	return body
}

// figureRows are the rows of income, expense and surplus of f, labelled
// in, out and surplus.
func figureRows(f store.BudgetFigures, in, out, surplus string) []planRow {
	return []planRow{
		compareRow(in, kindIn, f.PlannedInCents, f.InCents, f.DiffInCents, false),
		compareRow(out, kindOut, f.PlannedOutCents, f.OutCents, f.DiffOutCents, false),
		compareRow(surplus, kindSurplus, f.PlannedSurplusCents, f.SurplusCents, f.DiffSurplusCents, false),
	}
}

func compareRow(label, kind string, planned, actual, diff int64, notPlanned bool) planRow {
	amount, word := diffText(diff, kind)
	plus := strings.HasPrefix(amount, "+")
	return planRow{Label: label, Planned: Money(planned), NotPlanned: notPlanned, Actual: Money(actual),
		DiffPlus: plus, DiffAmount: strings.TrimPrefix(amount, "+"), DiffWord: word}
}

// diffText is actual − planned as an amount with sign ("+", "−", none
// for 0) and the word of its direction, as the UI words it
// (overview.plan.more|less|equal).
func diffText(cents int64, kind string) (amount, word string) {
	switch {
	case cents > 0:
		return "+" + Money(cents), planMore[kind]
	case cents < 0:
		return "−" + strings.TrimPrefix(Money(cents), "-"), planLess[kind]
	}
	return Money(0), planEqual
}

// planRowHTML is a row of the section: the first cell names it, every
// cell carries its label for a narrow screen (report.css). The amounts
// never break; the words after them may.
var planRowHTML = `<td class="{{if .NotPlanned}}val{{else}}num{{end}}" data-label="` + planPlanned + `">{{if .NotPlanned}}<span class="num">{{.Planned}}</span>` +
	strings.TrimPrefix(planNotPlanned, "%s") + `{{else}}{{.Planned}}{{end}}</td>` +
	`<td class="num" data-label="` + planActual + `">{{.Actual}}</td>` +
	`<td class="val" data-label="` + planDiff + `"><span class="num">{{if .DiffPlus}}+{{end}}{{.DiffAmount}}</span> {{.DiffWord}}</td></tr>
`

// planHeadHTML is the head of a table of the section, first the name of
// its first column.
func planHeadHTML(first string) string {
	return `<thead><tr><th scope="col">` + first + `</th><th scope="col" class="num">` + planPlanned + `</th><th scope="col" class="num">` + planActual +
		`</th><th scope="col" class="val">` + planDiff + `</th></tr></thead>
`
}

// reportPlanHTML is the section Soll und Ist of the cash report, after
// Gesamt; without a plan it writes nothing. An area without a row has
// the sentence planEmpty instead of its table: all its sums are 0.
var reportPlanHTML = `{{with .Plan}}<section>
<h2>{{.Title}}</h2>
{{range .Lines}}<p>{{.}}</p>
{{end}}{{range .Areas}}<h3>{{.Name}}</h3>
{{if .Rows}}<table class="stack" aria-label="` + planTableArea + `{{.Name}}">
` + planHeadHTML("Kategorie") + `<tbody>
{{range .Rows}}<tr><td data-label="Kategorie">{{.Label}}</td>` + planRowHTML + `{{end}}{{range .Sums}}<tr class="sum"><th scope="row" data-label="Kategorie">{{.Label}}</th>` + planRowHTML + `{{end}}</tbody>
</table>
{{else}}<p>` + planEmpty + `</p>
{{end}}{{end}}<h3>` + planTotalHead + `</h3>
<table class="stack" aria-label="` + planTableArea + planTotal + `">
` + planHeadHTML("Summe") + `<tbody>
{{range .Total}}<tr class="sum"><th scope="row" data-label="Summe">{{.Label}}</th>` + planRowHTML + `{{end}}</tbody>
</table>
</section>
{{end}}`

// overviewPlanHTML is the section Soll und Ist of the overview page: one
// table with the sums of every area and of the year, no category.
var overviewPlanHTML = `{{with .Plan}}<section>
<h2>{{.Title}}</h2>
{{range .Lines}}<p>{{.}}</p>
{{end}}<p>` + planDetails + `</p>
<table class="stack" aria-label="` + planTableAreas + `">
` + planHeadHTML("Bereich") + `<tbody>
{{range .Areas}}{{range .Sums}}<tr><td data-label="Bereich">{{.Label}}</td>` + planRowHTML + `{{end}}{{end}}{{range .Total}}<tr class="sum"><th scope="row" data-label="Bereich">{{.Label}}</th>` + planRowHTML + `{{end}}</tbody>
</table>
</section>
{{end}}`
