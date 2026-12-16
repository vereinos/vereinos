package printout

import (
	"bytes"
	"fmt"
	"html/template"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The fixed texts of the report of a count (Prüfpunkt R3).
const (
	// NoTill says the module is no cash register (R3-a, R3-b).
	NoTill = "Kein Kassensystem. Keine Einzelverkäufe erfassen."
	// DayTitle is the report of an open till (R3-c), CountTitle the
	// count record of a ledger box (R3-e).
	DayTitle   = "Kassenbericht Tag"
	CountTitle = "Zählprotokoll"
)

var entryKindNames = map[string]string{store.KindIn: "Einnahme", store.KindOut: "Ausgabe", store.KindTakings: "Tageslosung"}

type expenseRow struct{ DocNo, Text, Amount string }

type denominationRow struct{ Value, Pieces, Sum string }

type dayPage struct {
	// Club is the name of the club from the core; "" leaves the line out.
	Club                string
	Title, Day, Account string
	OpenTill            bool
	Counted, DayOpening string
	Expenses            []expenseRow
	Withdrawals         string
	Deposits            string
	OtherIncome         string
	TakingsBefore       string
	Diff, Book          string
	Reason              string
	Entry               string
	Denominations       []denominationRow
	ID, Hash            string
	NoTill              string
}

// denominationName writes 50000 as "500 €" and 50 as "50 ct".
func denominationName(cents int64) string {
	if cents >= 100 {
		return strconv.FormatInt(cents/100, 10) + " €"
	}
	return strconv.FormatInt(cents, 10) + " ct"
}

// DayReport renders the report of a count: for an open till the
// Kassenbericht Tag with the retrograde calculation of the takings, for a
// ledger box the count record with book balance, count and difference.
// Both have the denominations, the hash, a line to sign by hand and no
// person. club, the name of the club, heads it unless it is "".
func DayReport(r store.CountReport, club string) ([]byte, error) {
	c := r.Count
	day, err := time.Parse(time.DateOnly, c.CountedOn)
	if err != nil {
		return nil, fmt.Errorf("printout: day: %w", err)
	}
	p := dayPage{Club: club, Title: CountTitle, Day: day.Format("02.01.2006"), Account: r.AccountCode + " " + r.AccountName,
		OpenTill: c.Mode == store.CashOpenTill, Counted: Money(c.CountedCents), DayOpening: Money(r.DayOpeningCents),
		Withdrawals: Money(r.WithdrawalsCents), Deposits: Money(r.DepositsCents), OtherIncome: Money(r.OtherIncomeCents),
		TakingsBefore: Money(r.TakingsBeforeCents), Diff: Money(c.DiffCents), Book: Money(c.BookCents),
		ID: c.ID, Hash: c.Hash, NoTill: NoTill, Expenses: []expenseRow{}}
	if p.OpenTill {
		p.Title = DayTitle
	}
	for _, e := range r.Expenses {
		p.Expenses = append(p.Expenses, expenseRow{DocNo: e.DocNo, Text: e.Text, Amount: Money(e.AmountCents)})
	}
	if c.Reason != nil {
		p.Reason = *c.Reason
	}
	if c.Entry != nil {
		p.Entry = c.Entry.DocNo + " (" + entryKindNames[c.Entry.Kind] + ", " + Money(r.EntryCents) + ")"
	}
	for _, d := range store.Denominations {
		n := c.Denominations[strconv.FormatInt(d, 10)]
		p.Denominations = append(p.Denominations, denominationRow{Value: denominationName(d), Pieces: strconv.FormatInt(n, 10), Sum: Money(d * n)})
	}
	var buf bytes.Buffer
	if err := dayTemplate.Execute(&buf, p); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

var dayTemplate = template.Must(template.New("day").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
<title>{{.Title}} {{.Day}} – {{.Account}}</title>
<style>` + css + `</style>
</head>
<body>
<header>
{{if .Club}}<p class="club">{{.Club}}</p>
{{end}}<h1>{{.Title}} {{.Day}}</h1>
<p>Kasse: {{.Account}}</p>
<p class="fixed">{{.NoTill}}</p>
</header>
<main>
{{if .OpenTill}}<section>
<h2>Ermittlung der Tageslosung</h2>
<table>
<tbody>
<tr><th scope="row">Gezählter Kassenbestand bei Geschäftsschluss</th><td></td><td class="num">{{.Counted}}</td></tr>
{{range .Expenses}}<tr><th scope="row">+ Ausgabe</th><td>{{.DocNo}} {{.Text}}</td><td class="num">{{.Amount}}</td></tr>
{{else}}<tr><th scope="row">+ Ausgaben</th><td>keine</td><td class="num">0,00 €</td></tr>
{{end}}<tr><th scope="row">+ Entnahmen (Umbuchungen aus der Kasse)</th><td></td><td class="num">{{.Withdrawals}}</td></tr>
<tr><th scope="row">− Einlagen (Umbuchungen in die Kasse)</th><td></td><td class="num">{{.Deposits}}</td></tr>
<tr><th scope="row">− Sonstige Einnahmen</th><td></td><td class="num">{{.OtherIncome}}</td></tr>
<tr><th scope="row">− Am Tag schon gebuchte Tageslosung</th><td></td><td class="num">{{.TakingsBefore}}</td></tr>
<tr><th scope="row">− Anfangsbestand des Tages (Endbestand des Vortags laut Kassenbuch)</th><td></td><td class="num">{{.DayOpening}}</td></tr>
<tr class="sum"><th scope="row">= Tageslosung</th><td>{{if .Entry}}gebucht als {{.Entry}}{{else}}keine Buchung{{end}}</td><td class="num">{{.Diff}}</td></tr>
</tbody>
</table>
</section>
{{else}}<section>
<h2>Soll und Ist</h2>
<table>
<tbody>
<tr><th scope="row">Soll (Bestand laut Kassenbuch)</th><td class="num">{{.Book}}</td></tr>
<tr><th scope="row">Ist (gezählt)</th><td class="num">{{.Counted}}</td></tr>
<tr class="sum"><th scope="row">Differenz</th><td class="num">{{.Diff}}</td></tr>
<tr><th scope="row">Begründung</th><td>{{if .Reason}}{{.Reason}}{{else}}keine{{end}}</td></tr>
<tr><th scope="row">Differenzbuchung</th><td>{{if .Entry}}{{.Entry}}{{else}}keine{{end}}</td></tr>
</tbody>
</table>
</section>
{{end}}<section>
<h2>Stückelung</h2>
<table>
<thead><tr><th scope="col">Wert</th><th scope="col" class="num">Anzahl</th><th scope="col" class="num">Betrag</th></tr></thead>
<tbody>
{{range .Denominations}}<tr><td>{{.Value}}</td><td class="num">{{.Pieces}}</td><td class="num">{{.Sum}}</td></tr>
{{end}}<tr class="sum"><th scope="row">Summe</th><td></td><td class="num">{{.Counted}}</td></tr>
</tbody>
</table>
</section>
<section>
<h2>Nachweis</h2>
<p>Zählung: <span class="head">{{.ID}}</span></p>
<p>Hash: <span class="head">{{.Hash}}</span></p>
</section>
<div class="sign"><p>gezählt von</p><p>Datum</p></div>
</main>
</body>
</html>
`))
