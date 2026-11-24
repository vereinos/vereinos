// Package printout renders the donation receipt to print (Bestätigung
// über Geldzuwendungen, official form of BMF 07.11.2013), always in
// German. The page has one inline style allowed by its hash, no script
// and no form; every value is escaped by html/template. The browser makes
// the PDF. The stored copy is the page without footer; Footer completes
// it when it is served.
package printout

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"errors"
	"fmt"
	"html"
	"html/template"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/exemption"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/words"
)

//go:embed receipt.css
var css string

// StyleSource is the CSP source of the one inline style, 'sha256-…'.
var StyleSource = func() string {
	sum := sha256.Sum256([]byte(css))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// CSP is the Content-Security-Policy of the pages.
var CSP = "default-src 'none'; style-src " + StyleSource

// FooterKind is the line under a page.
type FooterKind int

const (
	// Original: number and check value of the receipt as issued.
	Original FooterKind = iota
	// Preview: no number, no receipt.
	Preview
	// Duplicate: a second copy of an issued receipt (S2b).
	Duplicate
)

// prefixLen is how much of html_sha256 the footer shows.
const prefixLen = 12

// Footer is the end of a page: the line with number and the first 12
// characters of sha256 (or the note of a preview) and the closing tags.
func Footer(number, sha256 string, kind FooterKind) []byte {
	if len(sha256) > prefixLen {
		sha256 = sha256[:prefixLen]
	}
	var line string
	switch kind {
	case Preview:
		line = "Vorschau – keine Zuwendungsbestätigung"
	case Duplicate:
		line = "Zweitschrift · Nr. " + number + " · Prüfwert " + sha256
	default:
		line = "Nr. " + number + " · Prüfwert " + sha256
	}
	return []byte("<footer><p>" + html.EscapeString(line) + "</p></footer>\n</body>\n</html>\n")
}

// receiptPage is what the template shows; every field is plain text.
type receiptPage struct {
	ClubName                           string
	ClubStreet, ClubPostcode, ClubCity string
	Name                               string
	Street, Postcode, City, Country    string
	Amount, Words, Day                 string
	Freistellung                       bool
	Office, TaxNumber, NoticeDay       string
	PeriodTo                           int
	Purposes                           string
	FeeClause                          bool
	Place, Date, Signer                string
}

// MoneyReceipt renders the receipt of a single money donation, without
// footer.
func MoneyReceipt(n store.Numbered) ([]byte, error) {
	d := n.Draft
	if d.Kind != store.SingleMoney || len(d.Donations) != 1 {
		return nil, errors.New("printout: not a single money donation")
	}
	if n.ReplacesNumber != "" {
		return nil, errors.New("printout: replacement receipts come with S2b")
	}
	st := d.Settings
	if st.ClubName == nil || st.ClubAddress == nil || st.TaxNumber == nil || st.FeeClause == nil {
		return nil, errors.New("printout: settings incomplete")
	}
	e := d.Exemption
	free := e.Kind == exemption.Freistellung || e.Kind == exemption.AnlageKSt
	if free && e.PeriodTo == nil {
		return nil, errors.New("printout: exemption without period_to")
	}
	amount, err := words.Euro(d.TotalCents)
	if err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	received, err := day(d.Donations[0].ReceivedOn)
	if err != nil {
		return nil, err
	}
	noticeDay, err := day(e.IssuedOn)
	if err != nil {
		return nil, err
	}
	a := n.Recipient.Address
	p := receiptPage{
		ClubName: *st.ClubName, ClubStreet: st.ClubAddress.Street, ClubPostcode: st.ClubAddress.Postcode, ClubCity: st.ClubAddress.City,
		Name: n.Recipient.Name, Street: a.Street, Postcode: a.Postcode, City: a.City,
		Amount: Money(d.TotalCents), Words: amount, Day: received,
		Freistellung: free, Office: e.Office, TaxNumber: *st.TaxNumber, NoticeDay: noticeDay,
		Purposes:  join(e.Purposes),
		FeeClause: *st.FeeClause,
		Place:     st.ClubAddress.City, Date: n.IssuedOn.Format("02.01.2006"),
	}
	if a.Country != nil && *a.Country != "DE" {
		p.Country = *a.Country
	}
	if free {
		p.PeriodTo = *e.PeriodTo
	}
	if st.SignerName != nil {
		p.Signer = *st.SignerName
	}
	var buf bytes.Buffer
	if err := receiptTemplate.Execute(&buf, p); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

// day writes an ISO date as DD.MM.YYYY.
func day(iso string) (string, error) {
	t, err := time.Parse(time.DateOnly, iso)
	if err != nil {
		return "", fmt.Errorf("printout: day: %w", err)
	}
	return t.Format("02.01.2006"), nil
}

// join lists the purposes as "a, b und c".
func join(list []string) string {
	switch len(list) {
	case 0:
		return ""
	case 1:
		return list[0]
	}
	return strings.Join(list[:len(list)-1], ", ") + " und " + list[len(list)-1]
}

// Money writes cents as "1.322,00 €".
func Money(cents int64) string {
	euros := fmt.Sprintf("%d", cents/100)
	var b strings.Builder
	for i, r := range euros {
		if i > 0 && (len(euros)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(r)
	}
	return fmt.Sprintf("%s,%02d €", b.String(), cents%100)
}

// receiptTemplate follows the official form line by line
// (docs/datenschutz/spenden.md, Prüfpunkte R8/R14): a change of wording
// is a change here and of the golden files.
var receiptTemplate = template.Must(template.New("receipt").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
<title>Bestätigung über Geldzuwendungen</title>
<style>` + css + `</style>
</head>
<body>
<main>
<p class="label">Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)</p>
<p class="box">{{.ClubName}}<br>{{.ClubStreet}}<br>{{.ClubPostcode}} {{.ClubCity}}</p>
<h1>Bestätigung über Geldzuwendungen</h1>
<p>im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen</p>
<p class="label">Name und Anschrift des Zuwendenden</p>
<p class="box">{{.Name}}<br>{{.Street}}<br>{{.Postcode}} {{.City}}{{if .Country}}<br>{{.Country}}{{end}}</p>
<table>
<tr><th scope="col">Betrag der Zuwendung – in Ziffern –</th><th scope="col">– in Buchstaben –</th><th scope="col">Tag der Zuwendung</th></tr>
<tr><td class="amount">{{.Amount}}</td><td>{{.Words}}</td><td class="amount">{{.Day}}</td></tr>
</table>
<p>Es handelt sich um den Verzicht auf Erstattung von Aufwendungen Ja ☐ Nein ☒</p>
{{if .Freistellung}}<p>Wir sind wegen Förderung {{.Purposes}} nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes {{.Office}} StNr. {{.TaxNumber}} vom {{.NoticeDay}} für den letzten Veranlagungszeitraum {{.PeriodTo}} nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.</p>
{{else}}<p>Die Einhaltung der satzungsmäßigen Voraussetzungen nach den §§ 51, 59, 60 und 61 AO wurde vom Finanzamt {{.Office}} StNr. {{.TaxNumber}} mit Bescheid vom {{.NoticeDay}} nach § 60a AO gesondert festgestellt. Wir fördern nach unserer Satzung {{.Purposes}}.</p>
{{end}}<p>Es wird bestätigt, dass die Zuwendung nur zur Förderung {{.Purposes}} verwendet wird.</p>
{{if .FeeClause}}<p>Es wird bestätigt, dass es sich nicht um einen Mitgliedsbeitrag handelt, dessen Abzug nach § 10b Abs. 1 des Einkommensteuergesetzes ausgeschlossen ist.</p>
{{end}}<div class="signature">
<p>{{.Place}}, {{.Date}}</p>
<div class="line"></div>
<p class="small">(Ort, Datum und Unterschrift des Zuwendungsempfängers)</p>
{{if .Signer}}<p>{{.Signer}}</p>
{{end}}</div>
<p class="notice">Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).</p>
</main>
`))
