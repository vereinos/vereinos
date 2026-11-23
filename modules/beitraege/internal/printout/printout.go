// Package printout renders the pages the treasurer prints: the SEPA
// mandate form with its plan of due days and the report for an account
// holder. They have one inline style allowed by its hash, no script and
// no form; every value is escaped by html/template. The browser makes the
// PDF ("Print"); the module needs no library for it.
package printout

import (
	"bytes"
	"crypto/sha256"
	_ "embed"
	"encoding/base64"
	"fmt"
	"html/template"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/store"
)

//go:embed print.css
var css string

// CSP is the Content-Security-Policy of every page of this package.
var CSP = func() string {
	sum := sha256.Sum256([]byte(css))
	return "default-src 'none'; style-src 'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// ValidLang reports a language the pages are written in.
func ValidLang(lang string) bool {
	_, ok := catalog[lang]
	return ok
}

type texts struct {
	FormTitle, Creditor, CreditorID, Reference, PaymentType, Recurrent   string
	Authorisation, Refund, Holder, IBAN, Members, Unknown, Plan, Draft   string
	DueOn, Amount, NoPlan, PlanNote, HolderAddress, PlaceDate, Signature string
	Privacy, Art14Title, HowToPrint, Created                             string
	ReportTitle, OldIBAN, Status, SignedOn, EndedOn, LastCollected       string
	Prenotices, CreatedAt, Source, PayerCount, None, ReportNote          string
	statuses, sources                                                    map[string]string
	art14                                                                string
	dateFormat                                                           string
	money                                                                func(cents int64) string
}

var catalog = map[string]texts{
	"de": {
		FormTitle: "SEPA-Lastschriftmandat", Creditor: "Zahlungsempfänger (Gläubiger)", CreditorID: "Gläubiger-Identifikationsnummer",
		Reference: "Mandatsreferenz", PaymentType: "Zahlungsart", Recurrent: "Wiederkehrende Zahlung",
		Authorisation: "Ich ermächtige %s, Zahlungen von meinem Konto mittels Lastschrift einzuziehen. Zugleich weise ich mein Kreditinstitut an, " +
			"die von %s auf mein Konto gezogenen Lastschriften einzulösen.",
		Refund: "Hinweis: Ich kann innerhalb von acht Wochen, beginnend mit dem Belastungsdatum, die Erstattung des belasteten Betrages verlangen. " +
			"Es gelten dabei die mit meinem Kreditinstitut vereinbarten Bedingungen.",
		Holder: "Kontoinhaber", IBAN: "IBAN", Members: "Eingezogen werden die Beiträge für", Unknown: "(Name nicht verfügbar)",
		Plan: "Fälligkeitsplan (Vorabankündigung)", Draft: "Entwurf", DueOn: "Fällig am", Amount: "Betrag",
		NoPlan:        "Derzeit sind keine Beiträge fällig.",
		PlanNote:      "Die Beträge werden am Fälligkeitstag oder am nächsten Bankarbeitstag eingezogen. Ändern sie sich, kündigen wir das vorher an.",
		HolderAddress: "Anschrift des Kontoinhabers", PlaceDate: "Ort, Datum", Signature: "Unterschrift des Kontoinhabers",
		Privacy: "Datenschutz: Name und IBAN verarbeiten wir nur für den Einzug der Mitgliedsbeiträge (Art. 6 Abs. 1 lit. b DSGVO). " +
			"Näheres steht im Datenschutzhinweis des Vereins.",
		Art14Title: "Hinweis nach Art. 14 DSGVO für Kontoinhaber ohne Mitgliedschaft",
		art14: "Ihren Namen und Ihre IBAN haben wir von dem Mitglied erhalten, für das Sie zahlen (Quelle). Wir verarbeiten sie nur, um dessen " +
			"Beiträge per SEPA-Lastschrift einzuziehen (Zweck), auf Grundlage unseres berechtigten Interesses am Einzug (Art. 6 Abs. 1 lit. f DSGVO). " +
			"Wir speichern sie, solange das Mandat besteht, danach bis %d Monate nach dem späteren Datum aus letztem Einzug und Ende des Mandats (Frist). " +
			"Verantwortlich ist %s. Sie haben das Recht auf Auskunft, Berichtigung, Löschung, Einschränkung und Widerspruch sowie auf Beschwerde " +
			"bei einer Datenschutz-Aufsichtsbehörde.",
		HowToPrint:  "Zum Drucken oder Speichern als PDF wählen Sie im Menü des Browsers „Drucken“ (am Computer Strg+P). Dieser Hinweis steht nicht auf dem Ausdruck.",
		Created:     "Erstellt am",
		ReportTitle: "Auskunft zum SEPA-Lastschriftmandat", OldIBAN: "Bisherige IBAN (bis zum nächsten Einzug)", Status: "Status",
		SignedOn: "Unterschrieben am", EndedOn: "Beendet am", LastCollected: "Letzter Einzug", Prenotices: "Vorabankündigungen",
		CreatedAt: "Angekündigt am", Source: "Art", PayerCount: "Anzahl der Mitglieder, für die eingezogen wird", None: "Keine",
		ReportNote: "Diese Auskunft enthält alle Angaben, die der Verein zu diesem Mandat über Sie als Kontoinhaber gespeichert hat.",
		statuses:   map[string]string{"ACTIVE": "aktiv", "REVOKED": "widerrufen", "EXPIRED": "verfallen", "INVALID": "ungültig"},
		sources:    map[string]string{"FORM": "Mandatsformular", "LIST": "Liste", "MAIL": "E-Mail"},
		dateFormat: "02.01.2006",
		money:      func(c int64) string { return amount(c, '.', ',') + " €" },
	},
	"en": {
		FormTitle: "SEPA Direct Debit Mandate", Creditor: "Creditor", CreditorID: "Creditor identifier",
		Reference: "Mandate reference", PaymentType: "Type of payment", Recurrent: "Recurrent payment",
		Authorisation: "By signing this mandate form, you authorise (A) %s to send instructions to your bank to debit your account and " +
			"(B) your bank to debit your account in accordance with the instructions from %s.",
		Refund: "As part of your rights, you are entitled to a refund from your bank under the terms and conditions of your agreement with your bank. " +
			"A refund must be claimed within 8 weeks starting from the date on which your account was debited.",
		Holder: "Account holder", IBAN: "IBAN", Members: "Fees are collected for", Unknown: "(name not available)",
		Plan: "Due dates (pre-notification)", Draft: "Draft", DueOn: "Due on", Amount: "Amount",
		NoPlan:        "No fees are due at present.",
		PlanNote:      "The amounts are collected on the due date or the next bank working day. If they change, we will tell you beforehand.",
		HolderAddress: "Address of the account holder", PlaceDate: "Place, date", Signature: "Signature of the account holder",
		Privacy: "Data protection: we process name and IBAN only to collect membership fees (Art. 6(1)(b) GDPR). " +
			"See the privacy notice of the club for details.",
		Art14Title: "Notice under Art. 14 GDPR for account holders who are not members",
		art14: "We received your name and IBAN from the member you pay for (source). We process them only to collect that member's fees " +
			"by SEPA direct debit (purpose), based on our legitimate interest in the collection (Art. 6(1)(f) GDPR). " +
			"We keep them while the mandate exists, then until %d months after the later of the last collection and the end of the mandate (period). " +
			"The controller is %s. You have the right of access, rectification, erasure, restriction and objection, and to lodge a complaint " +
			"with a data protection authority.",
		HowToPrint:  "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer). This note is not part of the printout.",
		Created:     "Created on",
		ReportTitle: "Information on the SEPA direct debit mandate", OldIBAN: "Previous IBAN (until the next collection)", Status: "Status",
		SignedOn: "Signed on", EndedOn: "Ended on", LastCollected: "Last collection", Prenotices: "Pre-notifications",
		CreatedAt: "Announced on", Source: "Kind", PayerCount: "Number of members collected for", None: "None",
		ReportNote: "This information holds everything the club has stored about you as account holder of this mandate.",
		statuses:   map[string]string{"ACTIVE": "active", "REVOKED": "revoked", "EXPIRED": "expired", "INVALID": "invalid"},
		sources:    map[string]string{"FORM": "mandate form", "LIST": "list", "MAIL": "email"},
		dateFormat: "2006-01-02",
		money:      func(c int64) string { return "€" + amount(c, ',', '.') },
	},
}

// amount writes cents with thousands and decimal separators.
func amount(cents int64, thousands, decimal byte) string {
	neg := cents < 0
	if neg {
		cents = -cents
	}
	whole := strconv.FormatInt(cents/100, 10)
	var b strings.Builder
	if neg {
		b.WriteByte('-')
	}
	for i := range len(whole) {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte(thousands)
		}
		b.WriteByte(whole[i])
	}
	b.WriteByte(decimal)
	fmt.Fprintf(&b, "%02d", cents%100)
	return b.String()
}

func (t texts) day(s string) string {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		return s
	}
	return d.Format(t.dateFormat)
}

// groupIBAN writes an IBAN in groups of four.
func groupIBAN(iban string) string {
	var parts []string
	for i := 0; i < len(iban); i += 4 {
		parts = append(parts, iban[i:min(i+4, len(iban))])
	}
	return strings.Join(parts, " ")
}

type row struct{ Day, Amount, Extra string }

type formPage struct {
	Lang, CSS     string
	T             texts
	F             store.MandateForm
	Address       string
	Authorisation string
	IBAN          string
	Members       []string
	Plan          []row
	Draft         bool
	Art14         string
	Created       string
}

// Form renders the mandate form f in lang; names maps the pseudonyms of
// the payers to their names from the register cache.
func Form(lang string, f store.MandateForm, names map[string]string) ([]byte, error) {
	t := catalog[lang]
	p := formPage{Lang: lang, CSS: css, T: t, F: f, Address: f.CreditorAddress, IBAN: groupIBAN(f.IBAN),
		Authorisation: fmt.Sprintf(t.Authorisation, f.CreditorName, f.CreditorName), Draft: store.PrenoticePlanDraft,
		Created: f.Today.Format(t.dateFormat)}
	for _, m := range f.Members {
		name, ok := names[m]
		if !ok {
			name = t.Unknown
		}
		p.Members = append(p.Members, name)
	}
	for _, l := range f.Plan {
		p.Plan = append(p.Plan, row{Day: t.day(l.DueOn), Amount: t.money(l.AmountCents)})
	}
	if !f.HolderIsMember {
		p.Art14 = fmt.Sprintf(t.art14, store.MandateRetainMonths, f.CreditorName+", "+strings.ReplaceAll(f.CreditorAddress, "\n", ", "))
	}
	return execute(formTemplate, p)
}

type reportPage struct {
	Lang, CSS            string
	T                    texts
	R                    store.HolderReport
	IBAN, OldIBAN        string
	Status, SignedOn     string
	EndedOn, LastCollect string
	Prenotices           []row
	Created              string
}

// HolderReport renders the report for the account holder r in lang.
func HolderReport(lang string, r store.HolderReport) ([]byte, error) {
	t := catalog[lang]
	p := reportPage{Lang: lang, CSS: css, T: t, R: r, IBAN: groupIBAN(r.IBAN), Status: t.statuses[r.Status], SignedOn: t.day(r.SignedOn),
		Created: r.Today.Format(t.dateFormat)}
	if p.Status == "" {
		p.Status = r.Status
	}
	if r.OldIBAN != nil {
		p.OldIBAN = groupIBAN(*r.OldIBAN)
	}
	if r.EndedOn != nil {
		p.EndedOn = t.day(*r.EndedOn)
	}
	if r.LastCollectedOn != nil {
		p.LastCollect = t.day(*r.LastCollectedOn)
	}
	for _, n := range r.Prenotices {
		src := t.sources[n.Source]
		if src == "" {
			src = n.Source
		}
		p.Prenotices = append(p.Prenotices, row{Day: t.day(n.DueOn), Amount: t.money(n.AmountCents), Extra: t.day(n.CreatedAt[:min(10, len(n.CreatedAt))]) + " · " + src})
	}
	return execute(reportTemplate, p)
}

func execute(tmpl *template.Template, data any) ([]byte, error) {
	var buf bytes.Buffer
	if err := tmpl.Execute(&buf, data); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

const head = `<!doctype html>
<html lang="{{.Lang}}">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
`

var formTemplate = template.Must(template.New("form").Parse(head + `<title>{{.T.FormTitle}}</title>
<style>` + css + `</style>
</head>
<body>
<div class="hint" role="note"><p>{{.T.HowToPrint}}</p></div>
<header>
<h1>{{.T.FormTitle}}</h1>
</header>
<main>
<dl>
<dt>{{.T.Creditor}}</dt><dd>{{.F.CreditorName}}<br><span class="address">{{.Address}}</span></dd>
<dt>{{.T.CreditorID}}</dt><dd>{{.F.CreditorID}}</dd>
<dt>{{.T.Reference}}</dt><dd>{{.F.Reference}}</dd>
<dt>{{.T.PaymentType}}</dt><dd>{{.T.Recurrent}}</dd>
</dl>
<p>{{.Authorisation}}</p>
<p>{{.T.Refund}}</p>
<dl>
<dt>{{.T.Holder}}</dt><dd>{{.F.HolderName}}</dd>
<dt>{{.T.IBAN}}</dt><dd class="iban">{{.IBAN}}</dd>
<dt>{{.T.Members}}</dt><dd>{{range $i, $m := .Members}}{{if $i}}, {{end}}{{$m}}{{end}}</dd>
</dl>
<h2>{{.T.Plan}}</h2>
{{if .Draft}}<p class="draft">{{.T.Draft}}</p>
{{end}}<table>
<caption hidden>{{.T.Plan}}</caption>
<thead><tr><th scope="col">{{.T.DueOn}}</th><th scope="col" class="num">{{.T.Amount}}</th></tr></thead>
<tbody>
{{range .Plan}}<tr><td>{{.Day}}</td><td class="num">{{.Amount}}</td></tr>
{{else}}<tr><td class="none" colspan="2">{{$.T.NoPlan}}</td></tr>
{{end}}</tbody>
</table>
<p>{{.T.PlanNote}}</p>
<div class="fields">
<div class="field"><span>{{.T.HolderAddress}}</span></div>
<div class="field"><span>{{.T.PlaceDate}}</span></div>
<div class="field"><span>{{.T.Signature}}</span></div>
</div>
<section class="notice">
<p>{{.T.Privacy}}</p>
{{if .Art14}}<h2>{{.T.Art14Title}}</h2>
<p>{{.Art14}}</p>
{{end}}</section>
</main>
<footer><p>{{.T.Created}} {{.Created}}</p></footer>
</body>
</html>
`))

var reportTemplate = template.Must(template.New("report").Parse(head + `<title>{{.T.ReportTitle}}</title>
<style>` + css + `</style>
</head>
<body>
<div class="hint" role="note"><p>{{.T.HowToPrint}}</p></div>
<header>
<h1>{{.T.ReportTitle}}</h1>
</header>
<main>
<p>{{.T.ReportNote}}</p>
<dl>
<dt>{{.T.Holder}}</dt><dd>{{.R.HolderName}}</dd>
<dt>{{.T.IBAN}}</dt><dd class="iban">{{.IBAN}}</dd>
{{if .OldIBAN}}<dt>{{.T.OldIBAN}}</dt><dd class="iban">{{.OldIBAN}}</dd>
{{end}}<dt>{{.T.Reference}}</dt><dd>{{.R.Reference}}</dd>
<dt>{{.T.Status}}</dt><dd>{{.Status}}</dd>
<dt>{{.T.SignedOn}}</dt><dd>{{.SignedOn}}</dd>
{{if .EndedOn}}<dt>{{.T.EndedOn}}</dt><dd>{{.EndedOn}}</dd>
{{end}}<dt>{{.T.LastCollected}}</dt><dd>{{if .LastCollect}}{{.LastCollect}}{{else}}{{.T.None}}{{end}}</dd>
<dt>{{.T.PayerCount}}</dt><dd>{{.R.PayerCount}}</dd>
</dl>
<h2>{{.T.Prenotices}}</h2>
<table>
<caption hidden>{{.T.Prenotices}}</caption>
<thead><tr><th scope="col">{{.T.DueOn}}</th><th scope="col" class="num">{{.T.Amount}}</th><th scope="col">{{.T.CreatedAt}} · {{.T.Source}}</th></tr></thead>
<tbody>
{{range .Prenotices}}<tr><td>{{.Day}}</td><td class="num">{{.Amount}}</td><td>{{.Extra}}</td></tr>
{{else}}<tr><td class="none" colspan="3">{{$.T.None}}</td></tr>
{{end}}</tbody>
</table>
</main>
<footer><p>{{.T.Created}} {{.Created}}</p></footer>
</body>
</html>
`))
