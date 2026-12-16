package printout

import (
	"fmt"
	"html/template"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// SmallDepartment is the most members a department may have for its sums
// to get the hint before passing them on: they may point to a person.
const SmallDepartment = 2

// shortID is how many characters of the ID name an unknown department or
// fee type.
const shortID = 8

// reportTexts are the texts of the department report, on the page and in
// the CSV file.
type reportTexts struct {
	Title, Intro, Club, Period, AsOf, File                               string
	Department, FeeType, Members, Charged, Received, Returned, ReturnedN string
	Refunded, Offset, Paid, Open, Credit, PaidParts                      string
	BankFees, Sum, Total, UnknownDepartment, UnknownFeeType              string
	Small, SmallRows, SmallRow, NoBankFees, None, ByPeriod, HowToPrint   string
}

var reportCatalog = map[string]reportTexts{
	"de": {
		Title: "Abrechnung je Abteilung",
		Intro: "Was die Mitglieder für diesen Zeitraum zahlen sollen (Soll), was davon bis zum Stand bezahlt ist (Ist) und was noch fehlt (Offen) " +
			"oder zu viel gezahlt wurde (Guthaben) – je Abteilung und Beitragsart. Nur Summen und Anzahlen, keine Namen.",
		ByPeriod: "Es zählen die Beiträge für diesen Zeitraum, egal wann das Geld eingegangen ist: " +
			"Eine Zahlung im März für den Januar steht beim Januar.",
		HowToPrint: "Zum Drucken oder Speichern als PDF wählst du im Menü des Browsers „Drucken“ (am Computer Strg+P, " +
			"auf dem Handy im Browsermenü über „Teilen“ oder „Drucken“). Dieser Hinweis steht nicht auf dem Ausdruck.",
		Club: "Verein", Period: "Zeitraum", AsOf: "Stand", File: "abrechnung-abteilungen",
		Department: "Abteilung", FeeType: "Beitragsart", Members: "Mitglieder", Charged: "Soll", Received: "Eingänge",
		Returned: "Rücklastschriften", ReturnedN: "Anzahl Rücklastschriften", Refunded: "Erstattungen", Offset: "Verrechnungen",
		Paid: "Ist", Open: "Offen", Credit: "Guthaben", PaidParts: "Woraus sich das Ist zusammensetzt",
		BankFees: "Rücklastschriftgebühren", Sum: "Summe", Total: "Gesamt",
		UnknownDepartment: "Unbekannte Abteilung (%s)", UnknownFeeType: "Unbekannte Beitragsart (%s)",
		Small:      "Wenige Mitglieder: Summen lassen auf einzelne Personen schließen, vor Weitergabe prüfen.",
		SmallRows:  "Wenige Mitglieder in markierten Zeilen: Deren Summen lassen auf einzelne Personen schließen, vor Weitergabe prüfen.",
		SmallRow:   "Wenige Mitglieder",
		NoBankFees: "Rücklastschriftgebühren gehören zum ganzen Jahr; sie erscheinen nur in der Abrechnung eines Jahres.",
		None:       "Für diesen Zeitraum gibt es keine Sollposten.",
	},
	"en": {
		Title: "Account by department",
		Intro: "What members should pay for this period (charged), what of it is paid up to the date shown (paid) and what is still missing (open) " +
			"or was paid too much (credit) – by department and fee type. Sums and counts only, no names.",
		ByPeriod: "What counts are the fees for this period, no matter when the money came in: " +
			"a payment in March for January counts in January.",
		HowToPrint: "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer; on a phone through " +
			"“Share” or “Print” in the browser menu). This note is not part of the printout.",
		Club: "Club", Period: "Period", AsOf: "As of", File: "department-report",
		Department: "Department", FeeType: "Fee type", Members: "Members", Charged: "Charged", Received: "Received",
		Returned: "Returned debits", ReturnedN: "Number of returned debits", Refunded: "Refunds", Offset: "Offsets",
		Paid: "Paid", Open: "Open", Credit: "Credit", PaidParts: "What makes up the paid amount",
		BankFees: "Bank fees for returned debits", Sum: "Total", Total: "Grand total",
		UnknownDepartment: "Unknown department (%s)", UnknownFeeType: "Unknown fee type (%s)",
		Small:      "Few members: the sums may point to individual people; check before passing them on.",
		SmallRows:  "Few members in marked rows: their sums may point to individual people; check before passing them on.",
		SmallRow:   "Few members",
		NoBankFees: "Bank fees for returned debits belong to the whole year; they appear only in the account of a year.",
		None:       "There are no charges for this period.",
	},
}

func short(id string) string { return id[:min(shortID, len(id))] }

// DepartmentName is the name of d in lang, or "Unknown department (…)"
// with the start of its ID when the core does not know it.
func DepartmentName(lang string, d store.ReportDepartment) string {
	if d.DepartmentName != nil {
		return *d.DepartmentName
	}
	return fmt.Sprintf(reportCatalog[lang].UnknownDepartment, short(d.DepartmentID))
}

// rowName names a row: its fee type, or the bank fees.
func rowName(lang string, r store.ReportRow) string {
	rt := reportCatalog[lang]
	switch {
	case r.FeeTypeID == nil:
		return rt.BankFees
	case r.FeeTypeName != nil:
		return *r.FeeTypeName
	}
	return fmt.Sprintf(rt.UnknownFeeType, short(*r.FeeTypeID))
}

// DepartmentReportCSV writes r in lang: per department one line per row
// and its sum, the grand total last.
func DepartmentReportCSV(lang string, r store.DepartmentReport) ([]byte, error) {
	rt, lt := reportCatalog[lang], listCatalog[lang]
	rows := [][]string{{rt.Department, rt.FeeType, rt.Members, rt.Charged, rt.Received, rt.Returned, rt.ReturnedN, rt.Refunded, rt.Offset,
		rt.Paid, rt.Open, rt.Credit}}
	line := func(dep, what string, s store.ReportSums) []string {
		a := func(c int64) string { return csvAmount(c, lt.decimal) }
		return []string{csvText(dep), csvText(what), strconv.Itoa(s.Members), a(s.ChargedCents), a(s.ReceivedCents), a(s.ReturnedCents),
			strconv.Itoa(s.ReturnedCount), a(s.RefundedCents), a(s.OffsetCents), a(s.PaidCents), a(s.OpenCents), a(s.CreditCents)}
	}
	for _, d := range r.Departments {
		dep := DepartmentName(lang, d)
		for _, row := range d.Rows {
			rows = append(rows, line(dep, rowName(lang, row), row.ReportSums))
		}
		rows = append(rows, line(dep, rt.Sum, d.Total))
	}
	rows = append(rows, line(rt.Total, "", r.Total))
	return writeCSV(lt.sep, rows)
}

type reportLine struct {
	Name, Members, Charged, Received, Returned, Refunded, Offset, Paid, Open, Credit string
	// Small marks a row with few members in a department that is not small.
	Small bool
}

type reportSection struct {
	ID, Name string
	// Small: the department has few members; SmallRows: only some rows do.
	Small, SmallRows bool
	Rows             []reportLine
	Sum              reportLine
}

type departmentPage struct {
	Lang, CSS string
	T         texts
	R         reportTexts
	Club      string
	Period    string
	AsOf      string
	Year      bool
	Sections  []reportSection
	Total     reportLine
}

// DepartmentReportPage renders r in lang as a page to print, headed by
// the name of the club (none when "") and the day today.
func DepartmentReportPage(lang string, r store.DepartmentReport, club string, today time.Time) ([]byte, error) {
	t, rt := catalog[lang], reportCatalog[lang]
	p := departmentPage{Lang: lang, CSS: css, T: t, R: rt, Club: club, Period: r.Within, AsOf: today.Format(t.dateFormat)}
	if per, err := store.ParsePeriod(r.Within); err == nil {
		p.Period, p.Year = t.period(per), per.Kind == "YEAR"
	}
	line := func(name string, s store.ReportSums) reportLine {
		returned := t.money(s.ReturnedCents)
		if s.ReturnedCount > 0 {
			returned += " (" + strconv.Itoa(s.ReturnedCount) + ")"
		}
		return reportLine{Name: name, Members: strconv.Itoa(s.Members), Charged: t.money(s.ChargedCents), Received: t.money(s.ReceivedCents),
			Returned: returned, Refunded: t.money(s.RefundedCents), Offset: t.money(s.OffsetCents), Paid: t.money(s.PaidCents),
			Open: t.money(s.OpenCents), Credit: t.money(s.CreditCents)}
	}
	for i, d := range r.Departments {
		sec := reportSection{ID: "dep-" + strconv.Itoa(i+1), Name: DepartmentName(lang, d), Small: d.Total.Members <= SmallDepartment,
			Sum: line(rt.Sum, d.Total)}
		for _, row := range d.Rows {
			l := line(rowName(lang, row), row.ReportSums)
			l.Small = !sec.Small && row.Members <= SmallDepartment
			sec.SmallRows = sec.SmallRows || l.Small
			sec.Rows = append(sec.Rows, l)
		}
		p.Sections = append(p.Sections, sec)
	}
	p.Total = line(rt.Total, r.Total)
	return execute(departmentTemplate, p)
}

var departmentTemplate = template.Must(template.New("department").Parse(head + `<title>{{.R.Title}}</title>
<style>` + css + `</style>
</head>
<body>
<div class="hint" role="note"><p>{{.R.HowToPrint}}</p></div>
<header>
<h1>{{.R.Title}}</h1>
</header>
<main>
<dl>
{{if .Club}}<dt>{{.R.Club}}</dt><dd>{{.Club}}</dd>
{{end}}<dt>{{.R.Period}}</dt><dd>{{.Period}}</dd>
<dt>{{.R.AsOf}}</dt><dd>{{.AsOf}}</dd>
</dl>
<p>{{.R.Intro}}</p>
<p>{{.R.ByPeriod}}</p>
{{if not .Year}}<p class="small">{{.R.NoBankFees}}</p>
{{end}}{{range .Sections}}<h2 id="{{.ID}}">{{.Name}}</h2>
{{if .Small}}<p class="draft-note"><strong>{{$.R.Small}}</strong></p>
{{else if .SmallRows}}<p class="draft-note"><strong>{{$.R.SmallRows}}</strong></p>
{{end}}<table aria-labelledby="{{.ID}}">
<thead><tr><th scope="col">{{$.R.FeeType}}</th><th scope="col" class="num">{{$.R.Members}}</th><th scope="col" class="num">{{$.R.Charged}}</th><th scope="col" class="num">{{$.R.Paid}}</th><th scope="col" class="num">{{$.R.Open}}</th><th scope="col" class="num">{{$.R.Credit}}</th></tr></thead>
<tbody>
{{range .Rows}}<tr><th scope="row">{{.Name}}{{if .Small}} <strong>({{$.R.SmallRow}})</strong>{{end}}</th><td class="num">{{.Members}}</td><td class="num">{{.Charged}}</td><td class="num">{{.Paid}}</td><td class="num">{{.Open}}</td><td class="num">{{.Credit}}</td></tr>
{{end}}<tr><th scope="row">{{.Sum.Name}}</th><td class="num">{{.Sum.Members}}</td><td class="num">{{.Sum.Charged}}</td><td class="num">{{.Sum.Paid}}</td><td class="num">{{.Sum.Open}}</td><td class="num">{{.Sum.Credit}}</td></tr>
</tbody>
</table>
<p class="small">{{$.R.PaidParts}}</p>
<table aria-label="{{$.R.PaidParts}}: {{.Name}}">
<thead><tr><th scope="col">{{$.R.FeeType}}</th><th scope="col" class="num">{{$.R.Received}}</th><th scope="col" class="num">{{$.R.Returned}}</th><th scope="col" class="num">{{$.R.Refunded}}</th><th scope="col" class="num">{{$.R.Offset}}</th></tr></thead>
<tbody>
{{range .Rows}}<tr><th scope="row">{{.Name}}</th><td class="num">{{.Received}}</td><td class="num">{{.Returned}}</td><td class="num">{{.Refunded}}</td><td class="num">{{.Offset}}</td></tr>
{{end}}<tr><th scope="row">{{.Sum.Name}}</th><td class="num">{{.Sum.Received}}</td><td class="num">{{.Sum.Returned}}</td><td class="num">{{.Sum.Refunded}}</td><td class="num">{{.Sum.Offset}}</td></tr>
</tbody>
</table>
{{else}}<p>{{.R.None}}</p>
{{end}}<h2 id="total">{{.R.Total}}</h2>
<dl aria-labelledby="total">
<dt>{{.R.Members}}</dt><dd>{{.Total.Members}}</dd>
<dt>{{.R.Charged}}</dt><dd>{{.Total.Charged}}</dd>
<dt>{{.R.Received}}</dt><dd>{{.Total.Received}}</dd>
<dt>{{.R.Returned}}</dt><dd>{{.Total.Returned}}</dd>
<dt>{{.R.Refunded}}</dt><dd>{{.Total.Refunded}}</dd>
<dt>{{.R.Offset}}</dt><dd>{{.Total.Offset}}</dd>
<dt>{{.R.Paid}}</dt><dd>{{.Total.Paid}}</dd>
<dt>{{.R.Open}}</dt><dd>{{.Total.Open}}</dd>
<dt>{{.R.Credit}}</dt><dd>{{.Total.Credit}}</dd>
</dl>
</main>
<footer><p>{{.T.Created}} {{.AsOf}}</p></footer>
</body>
</html>
`))
