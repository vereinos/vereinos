package printout

import (
	"errors"
	"html/template"

	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// inKindPage is receiptPage with the description of the gift in kind.
type inKindPage struct {
	receiptPage
	Description, Age, Condition, Price string
	Documents                          bool
}

// InKindReceipt renders the receipt of a single gift in kind from private
// assets (Bestätigung über Sachzuwendungen, BMF 07.11.2013, Anlage 4),
// without footer. A gift from business assets is refused: its value would
// be that of the withdrawal (E7).
func InKindReceipt(n store.Numbered) ([]byte, error) {
	d := n.Draft
	if d.Kind != store.SingleInKind || len(d.Donations) != 1 {
		return nil, errors.New("printout: not a single gift in kind")
	}
	dn := d.Donations[0]
	k := dn.InKind
	switch {
	case dn.Kind != store.KindInKind || k == nil:
		return nil, errors.New("printout: gift in kind without details")
	case k.BusinessAssets:
		return nil, errors.New("printout: gift in kind from business assets")
	}
	p, err := page(n)
	if err != nil {
		return nil, err
	}
	if p.Day, err = day(dn.ReceivedOn); err != nil {
		return nil, err
	}
	out := inKindPage{receiptPage: p, Description: k.Description, Age: k.Age, Condition: k.Condition, Price: "unbekannt",
		Documents: k.ValuationPresent}
	if k.PurchasePriceCents != nil {
		out.Price = Money(*k.PurchasePriceCents)
	}
	return execute(inKindTemplate, out)
}

// inKindTemplate follows the official form for gifts in kind line by line
// (docs/datenschutz/spenden.md, Prüfpunkt R7): a change of wording is a
// change here and of the golden files in-kind-*.html. Of the lines to
// tick it prints only those that apply (R7-b): private assets, and the
// documents of the valuation when they are at hand.
var inKindTemplate = template.Must(template.New("in-kind").Parse(head + `{{if .Nonce}}<meta name="vos-nonce" content="{{.Nonce}}">
{{end}}<title>Bestätigung über Sachzuwendungen</title>
<style>` + css + `</style>
</head>
<body>
<main>
<p class="label">Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)</p>
<p class="box">{{.ClubName}}<br>{{.ClubStreet}}<br>{{.ClubPostcode}} {{.ClubCity}}</p>
<h1>Bestätigung über Sachzuwendungen</h1>
<p>im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen</p>
<p class="label">Name und Anschrift des Zuwendenden</p>
<p class="box">{{.Name}}<br>{{.Street}}<br>{{.Postcode}} {{.City}}{{if .Country}}<br>{{.Country}}{{end}}</p>
<table>
<tr><th scope="col">Wert der Zuwendung – in Ziffern –</th><th scope="col">– in Buchstaben –</th><th scope="col">Tag der Zuwendung</th></tr>
<tr><td class="amount">{{.Amount}}</td><td>{{.Words}}</td><td class="amount">{{.Day}}</td></tr>
</table>
<p class="label">Genaue Bezeichnung der Sachzuwendung mit Alter, Zustand, Kaufpreis usw.</p>
<p class="box">{{.Description}}<br>Alter: {{.Age}}<br>Zustand: {{.Condition}}<br>Kaufpreis: {{.Price}}</p>
<p>☒ Die Sachzuwendung stammt nach den Angaben des Zuwendenden aus dem Privatvermögen.</p>
{{if .Documents}}<p>☒ Geeignete Unterlagen, die zur Wertermittlung gedient haben, z. B. Rechnung, Gutachten, liegen vor.</p>
{{end}}` + noticeBlock + usageLine + closing))
