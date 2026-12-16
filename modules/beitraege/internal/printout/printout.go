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

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

//go:embed print.css
var css string

// StyleSource is the CSP source of the one inline style of the pages,
// 'sha256-…'. The UI opens a page as blob: URL, which keeps the policy
// of the UI, so webui.CSP allows this style too.
var StyleSource = func() string {
	sum := sha256.Sum256([]byte(css))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}()

// CSP is the Content-Security-Policy of every page of this package.
var CSP = "default-src 'none'; style-src " + StyleSource

// ValidLang reports a language the pages are written in.
func ValidLang(lang string) bool {
	_, ok := catalog[lang]
	return ok
}

type texts struct {
	FormTitle, Creditor, CreditorID, Reference, PaymentType, Recurrent, Terms string
	Authorisation, Refund, RefundHelp, Holder, IBAN, Members, NoMembers       string
	Unknown, UnknownFeeType, Plan, PlanIntro, Draft, DraftNote                string
	DueOn, For, Amount, NoPlan, PlanNote, HolderAddress, PlaceDate, Signature string
	Privacy, Art14Title, HowToPrint, Created                                  string
	Art14Who, Art14From, Art14Purpose, Art14Basis, Art14Period, Art14Rights   string
	Art14Contact                                                              string
	ReportTitle, OldIBAN, OldIBANNote, Status, SignedOn, EndedOn              string
	LastCollected, Prenotices, PrenoticesIntro, CreatedAt, Source             string
	PayerCount, None, ReportNote                                              string
	statuses, sources                                                         map[string]string
	art14                                                                     art14Texts
	dateFormat                                                                string
	money                                                                     func(cents int64) string
	period                                                                    func(p store.Period) string
	item                                                                      func(count int, what string) string
}

// art14Texts are the answers of the notice under Art. 14 GDPR; From
// takes nothing, Period the months, Who the controller and Contact the
// mandate reference.
type art14Texts struct {
	Who, From, Purpose, Basis, Period, Rights, Contact string
}

var germanMonths = [...]string{"Januar", "Februar", "März", "April", "Mai", "Juni", "Juli", "August", "September", "Oktober", "November", "Dezember"}

var catalog = map[string]texts{
	"de": {
		FormTitle: "SEPA-Lastschriftmandat", Creditor: "Zahlungsempfänger (Gläubiger)", CreditorID: "Gläubiger-Identifikationsnummer",
		Reference: "Mandatsreferenz", PaymentType: "Zahlungsart", Recurrent: "Wiederkehrende Zahlung",
		Terms: "Gläubiger ist der Verein, der die Beiträge einzieht. Gläubiger-Identifikationsnummer und Mandatsreferenz kennzeichnen den Verein " +
			"und dieses Mandat; beide stehen bei jeder Abbuchung auf Ihrem Kontoauszug. „Wiederkehrende Zahlung“ heißt: Der Verein darf mit " +
			"diesem Mandat regelmäßig abbuchen, nicht nur einmal.",
		Authorisation: "Ich ermächtige %s, Zahlungen von meinem Konto mittels Lastschrift einzuziehen. Zugleich weise ich mein Kreditinstitut an, " +
			"die von %s auf mein Konto gezogenen Lastschriften einzulösen",
		Refund: "Hinweis: Ich kann innerhalb von acht Wochen, beginnend mit dem Belastungsdatum, die Erstattung des belasteten Betrages verlangen. " +
			"Es gelten dabei die mit meinem Kreditinstitut vereinbarten Bedingungen.",
		RefundHelp: "Wenden Sie sich dafür an Ihre Bank.",
		Holder:     "Kontoinhaber", IBAN: "IBAN", Members: "Eingezogen werden die Beiträge für", NoMembers: "Derzeit keinem Mitglied zugeordnet",
		Unknown: "(Name nicht verfügbar)", UnknownFeeType: "Beitrag",
		Plan: "Wann wir wie viel abbuchen (Vorabankündigung)",
		PlanIntro: "Mit dieser Vorabankündigung teilen wir Ihnen vorher mit, an welchem Tag wir welchen Betrag von Ihrem Konto abbuchen. " +
			"Jede Zeile ist die Summe eines Tages und nennt, wofür sie ist.",
		Draft: "Entwurf",
		DraftNote: "Dieser Plan ist vorläufig: Beträge und Termine können sich noch ändern, etwa wenn der Verein Beiträge neu festlegt. " +
			"Ändert sich etwas, kündigen wir es Ihnen vor dem Einzug an. Ihre Unterschrift gilt für das Mandat, nicht für diese Beträge.",
		DueOn: "Fällig am", For: "Wofür", Amount: "Betrag",
		NoPlan: "Derzeit sind keine Beiträge fällig.",
		PlanNote: "Wir buchen am Fälligkeitstag ab oder, wenn das kein Bankarbeitstag ist, am nächsten Bankarbeitstag. " +
			"Wenn sich Beträge oder Termine ändern, kündigen wir das vorher an.",
		HolderAddress: "Anschrift des Kontoinhabers", PlaceDate: "Ort, Datum", Signature: "Unterschrift des Kontoinhabers",
		Privacy: "Datenschutz: Name und IBAN verarbeiten wir nur für den Einzug der Mitgliedsbeiträge (Art. 6 Abs. 1 lit. b DSGVO). " +
			"Näheres steht im Datenschutzhinweis des Vereins.",
		Art14Title: "Datenschutzhinweis für Kontoinhaber ohne Mitgliedschaft (Art. 14 DSGVO)",
		Art14Who:   "Wer ist verantwortlich?", Art14From: "Woher haben wir Ihre Daten?", Art14Purpose: "Wozu nutzen wir sie?",
		Art14Basis: "Warum dürfen wir das?", Art14Period: "Wie lange speichern wir sie?", Art14Rights: "Welche Rechte haben Sie?",
		Art14Contact: "Wie erreichen Sie uns?",
		art14: art14Texts{
			Who:     "%s",
			From:    "Ihren Namen und Ihre IBAN hat uns das Mitglied gegeben, für das Sie zahlen.",
			Purpose: "Nur um die Beiträge dieses Mitglieds per SEPA-Lastschrift von Ihrem Konto einzuziehen.",
			Basis:   "Der Verein hat ein berechtigtes Interesse daran, die Beiträge einzuziehen (Art. 6 Abs. 1 lit. f DSGVO).",
			Period: "Solange das Mandat besteht. Danach noch bis %d Monate nach dem letzten Einzug oder dem Ende des Mandats, " +
				"je nachdem, welcher Tag später ist.",
			Rights: "Sie können Auskunft über Ihre Daten verlangen und sie berichtigen oder löschen lassen. Sie können verlangen, " +
				"dass wir sie nur eingeschränkt nutzen (Einschränkung), und der Nutzung widersprechen (Widerspruch). " +
				"Sie können sich außerdem bei einer Datenschutz-Aufsichtsbehörde beschweren.",
			Contact: "Schreiben Sie an die Anschrift unter „Wer ist verantwortlich?“ und nennen Sie die Mandatsreferenz %s.",
		},
		HowToPrint: "Zum Drucken oder Speichern als PDF wählen Sie im Menü des Browsers „Drucken“ (am Computer Strg+P, " +
			"auf dem Handy im Browsermenü über „Teilen“ oder „Drucken“). Dieser Hinweis steht nicht auf dem Ausdruck.",
		Created:     "Erstellt am",
		ReportTitle: "Auskunft zum SEPA-Lastschriftmandat", OldIBAN: "Bisherige IBAN",
		OldIBANNote: "Wird nicht mehr belastet. Ab dem nächsten Einzug buchen wir von der neuen IBAN ab und melden Ihrer Bank dabei " +
			"den Kontowechsel; bis dahin bewahren wir die bisherige IBAN auf.",
		Status:   "Status",
		SignedOn: "Unterschrieben am", EndedOn: "Beendet am", LastCollected: "Letzter Einzug",
		Prenotices: "Angekündigte Abbuchungen (Vorabankündigungen)",
		PrenoticesIntro: "Jede Zeile ist eine Vorabankündigung: an welchem Tag wir welchen Betrag abbuchen und wann und wie wir Ihnen das " +
			"mitgeteilt haben. Ein Betrag kann die Beiträge mehrerer Mitglieder und Zeiträume zusammenfassen.",
		CreatedAt: "Angekündigt am", Source: "Angekündigt durch", PayerCount: "Anzahl der Mitglieder, für die eingezogen wird", None: "Keine",
		ReportNote: "Diese Auskunft enthält alle Angaben, die der Verein zu diesem Mandat über Sie als Kontoinhaber gespeichert hat.",
		statuses:   map[string]string{"ACTIVE": "aktiv", "REVOKED": "widerrufen", "EXPIRED": "verfallen", "INVALID": "ungültig"},
		sources:    map[string]string{"FORM": "das Mandatsformular", "LIST": "eine Liste", "MAIL": "eine E-Mail"},
		dateFormat: "02.01.2006",
		money:      func(c int64) string { return amount(c, '.', ',') + " €" },
		period: func(p store.Period) string {
			y, m := p.Start.Year(), int(p.Start.Month())
			switch p.Kind {
			case "HALF":
				return fmt.Sprintf("%d. Halbjahr %d", (m-1)/6+1, y)
			case "QUARTER":
				return fmt.Sprintf("%d. Quartal %d", (m-1)/3+1, y)
			case "MONTH":
				return fmt.Sprintf("%s %d", germanMonths[m-1], y)
			}
			return strconv.Itoa(y)
		},
		item: func(n int, what string) string { return fmt.Sprintf("%s für %d Mitglieder", what, n) },
	},
	"en": {
		FormTitle: "SEPA Direct Debit Mandate", Creditor: "Creditor", CreditorID: "Creditor identifier",
		Reference: "Mandate reference", PaymentType: "Type of payment", Recurrent: "Recurrent payment",
		Terms: "The creditor is the club that collects the fees. The creditor identifier and the mandate reference identify the club " +
			"and this mandate; both appear on your bank statement with every debit. “Recurrent payment” means the club may debit your " +
			"account regularly under this mandate, not just once.",
		Authorisation: "By signing this mandate form, you authorise (A) %s to send instructions to your bank to debit your account and " +
			"(B) your bank to debit your account in accordance with the instructions from %s",
		Refund: "As part of your rights, you are entitled to a refund from your bank under the terms and conditions of your agreement with your bank. " +
			"A refund must be claimed within 8 weeks starting from the date on which your account was debited.",
		RefundHelp: "Contact your bank for this.",
		Holder:     "Account holder", IBAN: "IBAN", Members: "Fees are collected for", NoMembers: "Currently not assigned to any member",
		Unknown: "(name not available)", UnknownFeeType: "Fee",
		Plan: "When we debit how much (pre-notification)",
		PlanIntro: "With this pre-notification we tell you in advance on which day we debit which amount from your account. " +
			"Each line is the sum of one day and says what it is for.",
		Draft: "Draft",
		DraftNote: "This plan is provisional: amounts and dates may still change, for example when the club sets new fees. " +
			"If anything changes, we will tell you before the collection. Your signature is for the mandate, not for these amounts.",
		DueOn: "Due on", For: "For", Amount: "Amount",
		NoPlan: "No fees are due at present.",
		PlanNote: "We debit on the due date or, if that is not a bank working day, on the next bank working day. " +
			"If amounts or dates change, we will tell you beforehand.",
		HolderAddress: "Address of the account holder", PlaceDate: "Place, date", Signature: "Signature of the account holder",
		Privacy: "Data protection: we process name and IBAN only to collect membership fees (Art. 6(1)(b) GDPR). " +
			"See the privacy notice of the club for details.",
		Art14Title: "Privacy notice for account holders who are not members (Art. 14 GDPR)",
		Art14Who:   "Who is responsible?", Art14From: "Where did we get your data?", Art14Purpose: "What do we use it for?",
		Art14Basis: "Why are we allowed to?", Art14Period: "How long do we keep it?", Art14Rights: "What are your rights?",
		Art14Contact: "How to reach us?",
		art14: art14Texts{
			Who:     "%s",
			From:    "The member you pay for gave us your name and IBAN.",
			Purpose: "Only to collect that member's fees from your account by SEPA direct debit.",
			Basis:   "The club has a legitimate interest in collecting the fees (Art. 6(1)(f) GDPR).",
			Period: "While the mandate exists. After that until %d months after the last collection or the end of the mandate, " +
				"whichever day is later.",
			Rights: "You can ask what data we hold about you and have it corrected or erased. You can ask us to limit its use (restriction) " +
				"and object to its use (objection). You can also lodge a complaint with a data protection authority.",
			Contact: "Write to the address under “Who is responsible?” and quote the mandate reference %s.",
		},
		HowToPrint: "To print or save as PDF, choose “Print” in the browser menu (Ctrl+P on a computer; on a phone through " +
			"“Share” or “Print” in the browser menu). This note is not part of the printout.",
		Created:     "Created on",
		ReportTitle: "Information on the SEPA direct debit mandate", OldIBAN: "Previous IBAN",
		OldIBANNote: "No longer debited. From the next collection we debit the new IBAN and tell your bank about the change of account; " +
			"until then we keep the previous IBAN.",
		Status:   "Status",
		SignedOn: "Signed on", EndedOn: "Ended on", LastCollected: "Last collection",
		Prenotices: "Announced debits (pre-notifications)",
		PrenoticesIntro: "Each line is a pre-notification: on which day we debit which amount, and when and how we told you. " +
			"One amount can combine the fees of several members and periods.",
		CreatedAt: "Announced on", Source: "Announced through", PayerCount: "Number of members collected for", None: "None",
		ReportNote: "This information holds everything the club has stored about you as account holder of this mandate.",
		statuses:   map[string]string{"ACTIVE": "active", "REVOKED": "revoked", "EXPIRED": "expired", "INVALID": "invalid"},
		sources:    map[string]string{"FORM": "the mandate form", "LIST": "a list", "MAIL": "an email"},
		dateFormat: "2 Jan 2006",
		money:      func(c int64) string { return "€" + amount(c, ',', '.') },
		period: func(p store.Period) string {
			y, m := p.Start.Year(), p.Start.Month()
			switch p.Kind {
			case "HALF":
				return fmt.Sprintf("H%d %d", (int(m)-1)/6+1, y)
			case "QUARTER":
				return fmt.Sprintf("Q%d %d", (int(m)-1)/3+1, y)
			case "MONTH":
				return fmt.Sprintf("%s %d", m, y)
			}
			return strconv.Itoa(y)
		},
		item: func(n int, what string) string { return fmt.Sprintf("%s for %d members", what, n) },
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

// sentence ends s with a full stop unless it has one: a name such as
// "TSV e. V." may end the sentence.
func sentence(s string) string {
	if strings.HasSuffix(s, ".") {
		return s
	}
	return s + "."
}

// row is a line of a table: For on the form, Announced and Source on
// the report.
type row struct {
	Day, Amount, Announced, Source string
	For                            []string
}

// art14Page is the notice under Art. 14 GDPR as question and answer.
type art14Page struct{ Q, A string }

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
	Art14         []art14Page
	Created       string
}

// Form renders the mandate form f in lang; names maps the pseudonyms of
// the payers to their names and feeTypes the fee type IDs to their names,
// both from the register cache.
func Form(lang string, f store.MandateForm, names, feeTypes map[string]string) ([]byte, error) {
	t := catalog[lang]
	p := formPage{Lang: lang, CSS: css, T: t, F: f, Address: f.CreditorAddress, IBAN: groupIBAN(f.IBAN),
		Authorisation: sentence(fmt.Sprintf(t.Authorisation, f.CreditorName, f.CreditorName)), Draft: store.PrenoticePlanDraft,
		Created: f.Today.Format(t.dateFormat)}
	for _, m := range f.Members {
		name, ok := names[m]
		if !ok {
			name = t.Unknown
		}
		p.Members = append(p.Members, name)
	}
	for _, l := range f.Plan {
		r := row{Day: t.day(l.DueOn), Amount: t.money(l.AmountCents)}
		for _, it := range l.Items {
			what := t.planItem(it, feeTypes)
			if len(l.Items) > 1 {
				what += " (" + t.money(it.AmountCents) + ")"
			}
			r.For = append(r.For, what)
		}
		p.Plan = append(p.Plan, r)
	}
	if !f.HolderIsMember {
		controller := f.CreditorName + ", " + strings.ReplaceAll(f.CreditorAddress, "\n", ", ")
		a := t.art14
		p.Art14 = []art14Page{
			{t.Art14Who, fmt.Sprintf(a.Who, controller)},
			{t.Art14From, a.From},
			{t.Art14Purpose, a.Purpose},
			{t.Art14Basis, a.Basis},
			{t.Art14Period, fmt.Sprintf(a.Period, store.MandateRetainMonths)},
			{t.Art14Rights, a.Rights},
			{t.Art14Contact, fmt.Sprintf(a.Contact, f.Reference)},
		}
	}
	return execute(formTemplate, p)
}

// planItem names a part of a plan line: fee type and period, and how
// many members if more than one.
func (t texts) planItem(it store.PlanItem, feeTypes map[string]string) string {
	name, ok := feeTypes[it.FeeTypeID]
	if !ok || name == "" {
		name = t.UnknownFeeType
	}
	what := name
	if p, err := store.ParsePeriod(it.Period); err == nil {
		what += ", " + t.period(p)
	}
	if it.Count > 1 {
		what = t.item(it.Count, what)
	}
	return what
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
		p.Prenotices = append(p.Prenotices, row{Day: t.day(n.DueOn), Amount: t.money(n.AmountCents),
			Announced: t.day(n.CreatedAt[:min(10, len(n.CreatedAt))]), Source: src})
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
<p class="small">{{.T.Terms}}</p>
<p>{{.Authorisation}}</p>
<p>{{.T.Refund}}</p>
<p>{{.T.RefundHelp}}</p>
<dl>
<dt>{{.T.Holder}}</dt><dd>{{.F.HolderName}}</dd>
<dt>{{.T.IBAN}}</dt><dd class="iban">{{.IBAN}}</dd>
<dt>{{.T.Members}}</dt><dd>{{range $i, $m := .Members}}{{if $i}}, {{end}}{{$m}}{{else}}{{.T.NoMembers}}{{end}}</dd>
</dl>
<h2 id="plan">{{.T.Plan}}</h2>
<p>{{.T.PlanIntro}}</p>
{{if .Draft}}<p class="draft-note"><strong class="draft">{{.T.Draft}}</strong> {{.T.DraftNote}}</p>
{{end}}<table aria-labelledby="plan">
<thead><tr><th scope="col">{{.T.DueOn}}</th><th scope="col">{{.T.For}}</th><th scope="col" class="num">{{.T.Amount}}</th></tr></thead>
<tbody>
{{range .Plan}}<tr><td>{{.Day}}</td><td>{{range $i, $f := .For}}{{if $i}}<br>{{end}}{{$f}}{{end}}</td><td class="num">{{.Amount}}</td></tr>
{{else}}<tr><td class="none" colspan="3">{{$.T.NoPlan}}</td></tr>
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
<dl class="qa">
{{range .Art14}}<dt>{{.Q}}</dt><dd>{{.A}}</dd>
{{end}}</dl>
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
{{if .OldIBAN}}<dt>{{.T.OldIBAN}}</dt><dd><span class="iban">{{.OldIBAN}}</span><br><span class="small">{{.T.OldIBANNote}}</span></dd>
{{end}}<dt>{{.T.Reference}}</dt><dd>{{.R.Reference}}</dd>
<dt>{{.T.Status}}</dt><dd>{{.Status}}</dd>
<dt>{{.T.SignedOn}}</dt><dd>{{.SignedOn}}</dd>
{{if .EndedOn}}<dt>{{.T.EndedOn}}</dt><dd>{{.EndedOn}}</dd>
{{end}}<dt>{{.T.LastCollected}}</dt><dd>{{if .LastCollect}}{{.LastCollect}}{{else}}{{.T.None}}{{end}}</dd>
<dt>{{.T.PayerCount}}</dt><dd>{{.R.PayerCount}}</dd>
</dl>
<h2 id="prenotices">{{.T.Prenotices}}</h2>
<p>{{.T.PrenoticesIntro}}</p>
<table aria-labelledby="prenotices">
<thead><tr><th scope="col">{{.T.DueOn}}</th><th scope="col" class="num">{{.T.Amount}}</th><th scope="col">{{.T.CreatedAt}}</th><th scope="col">{{.T.Source}}</th></tr></thead>
<tbody>
{{range .Prenotices}}<tr><td>{{.Day}}</td><td class="num">{{.Amount}}</td><td>{{.Announced}}</td><td>{{.Source}}</td></tr>
{{else}}<tr><td class="none" colspan="4">{{$.T.None}}</td></tr>
{{end}}</tbody>
</table>
</main>
<footer><p>{{.T.Created}} {{.Created}}</p></footer>
</body>
</html>
`))
