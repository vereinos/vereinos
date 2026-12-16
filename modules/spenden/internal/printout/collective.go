package printout

import (
	"bytes"
	"errors"
	"html/template"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
	"github.com/vereinos/vereinos/modules/spenden/internal/words"
)

// annexRow is a donation in the annex of a collective receipt.
type annexRow struct {
	Day, Amount string
}

// collectivePage is receiptPage with the period (the calendar year), the
// number and the annex.
type collectivePage struct {
	receiptPage
	Number   string
	From, To string
	Rows     []annexRow
}

// CollectiveReceipt renders the collective receipt of money donations
// (Sammelbestätigung über Geldzuwendungen) with its annex, one row per
// donation by day, without footer. Waivers and gifts in kind are not in
// it, so the annex always says "nein" to the waiver.
func CollectiveReceipt(n store.Numbered) ([]byte, error) {
	d := n.Draft
	if d.Kind != store.Collective || len(d.Donations) == 0 {
		return nil, errors.New("printout: not a collective receipt")
	}
	p, err := page(n)
	if err != nil {
		return nil, err
	}
	c := collectivePage{receiptPage: p, Number: n.Number}
	var sum int64
	for _, dn := range d.Donations {
		if dn.Kind != store.KindMoney {
			return nil, errors.New("printout: not a money donation")
		}
		if len(c.Rows) > 0 && dn.ReceivedOn < d.Donations[len(c.Rows)-1].ReceivedOn {
			return nil, errors.New("printout: donations not by day")
		}
		received, err := day(dn.ReceivedOn)
		if err != nil {
			return nil, err
		}
		c.Rows = append(c.Rows, annexRow{Day: received, Amount: Money(dn.AmountCents)})
		sum += dn.AmountCents
	}
	if sum != d.TotalCents {
		return nil, errors.New("printout: total differs from the donations")
	}
	// The period is the calendar year of the donations (Prüfpunkt R9-a,
	// decision of 2026-11-24), all of one year.
	year := d.Donations[0].ReceivedOn[:4]
	if d.Donations[len(d.Donations)-1].ReceivedOn[:4] != year {
		return nil, errors.New("printout: donations of more than one year")
	}
	c.From, c.To = "01.01."+year, "31.12."+year
	return execute(collectiveTemplate, c)
}

// proofPage is what the simplified proof shows.
type proofPage struct {
	ClubName                           string
	ClubStreet, ClubPostcode, ClubCity string
	Name, Amount, Day                  string
	Freistellung                       bool
	Office, TaxNumber, NoticeDay       string
	PeriodTo                           int
	Purposes                           string
	Nonce                              string
}

// SimpleProof renders the receipt of the simplified proof
// (Beleg zum vereinfachten Zuwendungsnachweis) without footer.
func SimpleProof(pp store.ProofPage) ([]byte, error) {
	d := pp.Draft
	if len(d.Donations) != 1 {
		return nil, errors.New("printout: a proof names one donation")
	}
	st := d.Settings
	if st.ClubName == nil || st.ClubAddress == nil || st.TaxNumber == nil {
		return nil, errors.New("printout: settings incomplete")
	}
	e := d.Exemption
	free := e.Kind == exemption.Freistellung || e.Kind == exemption.AnlageKSt
	if free && e.PeriodTo == nil {
		return nil, errors.New("printout: exemption without period_to")
	}
	if _, err := words.Euro(d.TotalCents); err != nil {
		return nil, err
	}
	received, err := day(d.Donations[0].ReceivedOn)
	if err != nil {
		return nil, err
	}
	noticeDay, err := day(e.IssuedOn)
	if err != nil {
		return nil, err
	}
	p := proofPage{
		ClubName: *st.ClubName, ClubStreet: st.ClubAddress.Street, ClubPostcode: st.ClubAddress.Postcode, ClubCity: st.ClubAddress.City,
		Name: pp.Name, Amount: Money(d.TotalCents), Day: received,
		Freistellung: free, Office: e.Office, TaxNumber: *st.TaxNumber, NoticeDay: noticeDay, Purposes: join(e.Purposes), Nonce: pp.Nonce,
	}
	if free {
		p.PeriodTo = *e.PeriodTo
	}
	return execute(proofTemplate, p)
}

// Sheet is a stored page (without footer) and the footer line it gets.
type Sheet struct {
	Page   []byte
	Footer []byte
}

// bodyStart is where the content of a stored page begins.
var bodyStart = []byte("<body>\n")

// Sheets puts stored pages on one page to print, each with its footer
// line and a page break before the next. The content of each is copied
// as stored, from its body on.
func Sheets(sheets []Sheet) ([]byte, error) {
	if len(sheets) == 0 {
		return nil, errors.New("printout: no sheets")
	}
	var buf bytes.Buffer
	buf.WriteString(sheetsHead)
	for _, s := range sheets {
		i := bytes.Index(s.Page, bodyStart)
		if i < 0 {
			return nil, errors.New("printout: stored page without body")
		}
		buf.WriteString("<div class=\"sheet\">\n")
		buf.Write(s.Page[i+len(bodyStart):])
		buf.Write(s.Footer)
		buf.WriteString("</div>\n")
	}
	buf.WriteString("</body>\n</html>\n")
	return buf.Bytes(), nil
}

// numberRow is a row of the printed list of numbers.
type numberRow struct {
	Gap                                               bool
	Number, Day, Kind, State, Amount, Replaces, ByNew string
	From, To, Note                                    string
}

// kindNames and stateNames are the German words of the list of numbers.
var (
	kindNames = map[store.ReceiptKind]string{
		store.SingleMoney: "Einzelbestätigung (Geld)", store.Collective: "Sammelbestätigung (Geld)", store.SingleInKind: "Einzelbestätigung (Sache)",
	}
	stateNames = map[string]string{store.ReceiptIssued: "ausgestellt", store.ReceiptRevoked: "widerrufen"}
)

// Numbers renders the list of numbers of a year for the audit of the
// books, as of today: the state of the chain, every receipt and every
// gap. It holds no names, addresses or reasons.
func Numbers(list store.NumberList, today time.Time) ([]byte, error) {
	data := struct {
		Year         int
		Today, Chain string
		Copies       string
		Rows         []numberRow
		Empty        bool
	}{Year: list.Year, Today: today.Format("02.01.2006")}
	if list.Chain.State == store.ChainComplete {
		data.Chain = "Kette vollständig"
	} else {
		data.Chain = "Kette unterbrochen bei Nr. " + list.Chain.BrokenAt
	}
	data.Copies = "Doppel mit ihrem Prüfwert verglichen"
	if !list.Chain.CopiesChecked {
		data.Copies = "Doppel nicht verglichen (Datenschlüssel nicht verfügbar)"
	}
	for _, r := range list.Rows {
		switch {
		case r.Receipt != nil:
			x := r.Receipt
			issued, err := day(x.IssuedOn)
			if err != nil {
				return nil, err
			}
			row := numberRow{Number: x.Number, Day: issued, Kind: kindNames[x.Kind], State: stateNames[x.State], Amount: Money(x.TotalCents)}
			if x.Replaces != nil {
				row.Replaces = *x.Replaces
			}
			if x.ReplacedBy != nil {
				row.ByNew = *x.ReplacedBy
			}
			data.Rows = append(data.Rows, row)
		case r.Gap != nil:
			g := r.Gap
			row := numberRow{Gap: true, From: g.From, To: g.To, Note: "Lücke ohne Erklärung"}
			if g.Explained && g.Next != nil && g.SetAt != nil {
				at, err := time.Parse(time.RFC3339Nano, *g.SetAt)
				if err != nil {
					return nil, errors.New("printout: time of a number floor")
				}
				row.Note = "Lücke nach Wiederherstellung (nächste Nummer ab " + *g.Next + ", gesetzt am " + exemption.Today(at).Format("02.01.2006") + ")"
			}
			data.Rows = append(data.Rows, row)
		}
	}
	data.Empty = len(data.Rows) == 0
	return execute(numbersTemplate, data)
}

// head is the start of every page of S2b up to its title.
const head = `<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
`

// styles are the two styles of the pages of S2b.
var styles = "<style>" + css + "</style>\n<style>" + sheetsCSS + "</style>\n"

var sheetsHead = head + "<title>Zuwendungsbestätigungen</title>\n" + styles + "</head>\n<body>\n"

// noticeBlock is the sentence on the notice of the tax office (Prüfpunkt
// R8-c), the same in every form.
const noticeBlock = `{{if .Freistellung}}<p>Wir sind wegen Förderung {{.Purposes}} nach dem Freistellungsbescheid bzw. nach der Anlage zum Körperschaftsteuerbescheid des Finanzamtes {{.Office}} StNr. {{.TaxNumber}} vom {{.NoticeDay}} für den letzten Veranlagungszeitraum {{.PeriodTo}} nach § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes von der Körperschaftsteuer und nach § 3 Nr. 6 des Gewerbesteuergesetzes von der Gewerbesteuer befreit.</p>
{{else}}<p>Die Einhaltung der satzungsmäßigen Voraussetzungen nach den §§ 51, 59, 60 und 61 AO wurde vom Finanzamt {{.Office}} StNr. {{.TaxNumber}} mit Bescheid vom {{.NoticeDay}} nach § 60a AO gesondert festgestellt. Wir fördern nach unserer Satzung {{.Purposes}}.</p>
{{end}}`

// usageLine and feeClause are the sentences on the use of the gift and on
// membership fees (Prüfpunkt R8-d).
const (
	usageLine = `<p>Es wird bestätigt, dass die Zuwendung nur zur Förderung {{.Purposes}} verwendet wird.</p>
`
	feeClause = `{{if .FeeClause}}<p>Es wird bestätigt, dass es sich nicht um einen Mitgliedsbeitrag handelt, dessen Abzug nach § 10b Abs. 1 des Einkommensteuergesetzes ausgeschlossen ist.</p>
{{end}}`
)

// closing is the end of every receipt: place, date, signature, the notice
// on liability (Prüfpunkt R8-e) and the note of a replacement.
const closing = `<div class="signature">
<p>{{.Place}}, {{.Date}}</p>
<div class="line"></div>
<p class="small">(Ort, Datum und Unterschrift des Zuwendungsempfängers)</p>
{{if .Signer}}<p>{{.Signer}}</p>
{{end}}</div>
<p class="notice">Hinweis: Wer vorsätzlich oder grob fahrlässig eine unrichtige Zuwendungsbestätigung erstellt oder veranlasst, dass Zuwendungen nicht zu den in der Zuwendungsbestätigung angegebenen steuerbegünstigten Zwecken verwendet werden, haftet für die entgangene Steuer (§ 10b Abs. 4 EStG, § 9 Abs. 3 KStG, § 9 Nr. 5 GewStG). Diese Bestätigung wird nicht als Nachweis für die steuerliche Berücksichtigung der Zuwendung anerkannt, wenn das Datum des Freistellungsbescheides länger als 5 Jahre bzw. das Datum der Feststellung der Einhaltung der satzungsmäßigen Voraussetzungen nach § 60a Abs. 1 AO länger als 3 Jahre seit Ausstellung des Bescheides zurückliegt (§ 63 Abs. 5 AO).</p>
{{if .ReplacesNumber}}<p class="notice">Diese Bestätigung ersetzt die Bestätigung Nr. {{.ReplacesNumber}} vom {{.ReplacesDay}}, die hiermit ungültig ist.</p>
{{end}}</main>
`

// collectiveTemplate follows the official form of the collective receipt
// line by line (docs/datenschutz/spenden.md, Prüfpunkt R9): a change of
// wording is a change here and of the golden files.
var collectiveTemplate = template.Must(template.New("collective").Parse(head + `{{if .Nonce}}<meta name="vos-nonce" content="{{.Nonce}}">
{{end}}<title>Sammelbestätigung über Geldzuwendungen</title>
` + styles + `</head>
<body>
<main>
<p class="label">Aussteller (Bezeichnung und Anschrift der steuerbegünstigten Einrichtung)</p>
<p class="box">{{.ClubName}}<br>{{.ClubStreet}}<br>{{.ClubPostcode}} {{.ClubCity}}</p>
<h1>Sammelbestätigung über Geldzuwendungen</h1>
<p>im Sinne des § 10b des Einkommensteuergesetzes an eine der in § 5 Abs. 1 Nr. 9 des Körperschaftsteuergesetzes bezeichneten Körperschaften, Personenvereinigungen oder Vermögensmassen</p>
<p class="label">Name und Anschrift des Zuwendenden</p>
<p class="box">{{.Name}}<br>{{.Street}}<br>{{.Postcode}} {{.City}}{{if .Country}}<br>{{.Country}}{{end}}</p>
<table>
<tr><th scope="col">Gesamtbetrag der Zuwendung – in Ziffern –</th><th scope="col">– in Buchstaben –</th><th scope="col">Zeitraum der Sammelbestätigung</th></tr>
<tr><td class="amount">{{.Amount}}</td><td>{{.Words}}</td><td class="amount">{{.From}} – {{.To}}</td></tr>
</table>
` + noticeBlock + usageLine + feeClause + `<p>Es wird bestätigt, dass über die in der Gesamtsumme enthaltenen Zuwendungen keine weiteren Bestätigungen, weder formelle Zuwendungsbestätigungen noch Beitragsquittungen oder ähnliches ausgestellt wurden und werden.</p>
<p>Ob es sich um den Verzicht auf Erstattung von Aufwendungen handelt, ist der Anlage zur Sammelbestätigung zu entnehmen.</p>
` + closing + `<section class="annex">
<h2>Anlage zur Sammelbestätigung</h2>
<p>{{.Name}}{{if .Number}} · Nr. {{.Number}}{{end}}</p>
<table>
<tr><th scope="col">Datum der Zuwendung</th><th scope="col">Art der Zuwendung (Geldzuwendung)</th><th scope="col">Verzicht auf die Erstattung von Aufwendungen (ja/nein)</th><th scope="col">Betrag</th></tr>
{{range .Rows}}<tr><td class="amount">{{.Day}}</td><td>Geldzuwendung</td><td>nein</td><td class="amount">{{.Amount}}</td></tr>
{{end}}<tr><td colspan="3" class="total">Gesamtsumme</td><td class="amount total">{{.Amount}}</td></tr>
</table>
</section>
`))

// proofTemplate is the receipt of the simplified proof (Prüfpunkt R9-d).
var proofTemplate = template.Must(template.New("proof").Parse(head + `{{if .Nonce}}<meta name="vos-nonce" content="{{.Nonce}}">
{{end}}<title>Beleg zum vereinfachten Zuwendungsnachweis</title>
` + styles + `</head>
<body>
<main>
<h1>Beleg zum vereinfachten Zuwendungsnachweis (§ 50 Abs. 4 Satz 1 Nr. 2 Buchstabe b EStDV)</h1>
<p class="label">Zuwendungsempfänger</p>
<p class="box">{{.ClubName}}<br>{{.ClubStreet}}<br>{{.ClubPostcode}} {{.ClubCity}}</p>
<table>
<tr><th scope="col">Zuwendender</th><th scope="col">Betrag der Zuwendung</th><th scope="col">Tag der Zuwendung</th></tr>
<tr><td>{{.Name}}</td><td class="amount">{{.Amount}}</td><td class="amount">{{.Day}}</td></tr>
</table>
` + noticeBlock + `<p>Die Zuwendung wird nur zur Förderung {{.Purposes}} verwendet.</p>
<p>Es handelt sich um eine Spende.</p>
<p class="notice">Gilt nur zusammen mit Ihrem Kontoauszug oder der Buchungsbestätigung Ihres Kreditinstituts.</p>
</main>
`))

// numbersTemplate is the list of numbers for the audit of the books.
var numbersTemplate = template.Must(template.New("numbers").Parse(head + `<title>Nummernliste der Zuwendungsbestätigungen {{.Year}}</title>
` + styles + `</head>
<body>
<main>
<h1>Nummernliste der Zuwendungsbestätigungen {{.Year}}</h1>
<p>Stand: {{.Today}} · {{.Chain}} · {{.Copies}}</p>
{{if .Empty}}<p>Keine Bestätigungen in diesem Jahr.</p>
{{else}}<table>
<tr><th scope="col">Nummer</th><th scope="col">Datum</th><th scope="col">Art</th><th scope="col">Status</th><th scope="col">Summe</th><th scope="col">ersetzt Nr.</th><th scope="col">ersetzt durch Nr.</th></tr>
{{range .Rows}}{{if .Gap}}<tr><td>{{.From}} – {{.To}}</td><td colspan="6">{{.Note}}</td></tr>
{{else}}<tr><td>{{.Number}}</td><td>{{.Day}}</td><td>{{.Kind}}</td><td>{{.State}}</td><td class="amount">{{.Amount}}</td><td>{{.Replaces}}</td><td>{{.ByNew}}</td></tr>
{{end}}{{end}}</table>
{{end}}</main>
</body>
</html>
`))
