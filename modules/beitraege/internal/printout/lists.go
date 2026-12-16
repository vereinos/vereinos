package printout

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"html/template"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// listTexts are the texts of the list of pre-notifications and of the
// CSV files.
type listTexts struct {
	Title, Intro, CollectionDate, Total, Count, Holder, None  string
	PrenoticeFile, AuditFile                                  string
	AuditAt, AuditSub, AuditWhat, AuditMandateID, AuditDetail string
	actions, details                                          map[string]string
	sep                                                       rune
	decimal                                                   byte
}

var listCatalog = map[string]listTexts{
	"de": {
		Title: "Vorabankündigung der SEPA-Lastschriften",
		Intro: "Diese Liste nennt je Mandat, welchen Betrag der Verein an welchem Tag abbucht. Teilen Sie das jedem Kontoinhaber " +
			"vor dem Einzug mit, etwa per Serienbrief aus der CSV-Datei. Mit dem Erzeugen speichert das Modul je Mandat einen Nachweis der Ankündigung.",
		CollectionDate: "Ausführungsdatum", Total: "Summe", Count: "Anzahl der Mandate", Holder: "Kontoinhaber", None: "Keine Lastschriften",
		PrenoticeFile: "vorabankuendigung", AuditFile: "kassenpruefung",
		AuditAt: "Zeitpunkt (UTC)", AuditSub: "Zugang", AuditWhat: "Was", AuditMandateID: "Mandat-ID", AuditDetail: "Änderung",
		actions: map[string]string{store.AuditMandateChanged: "Mandat", store.AuditCreditorChanged: "Gläubigerdaten"},
		details: map[string]string{"CREATED": "angelegt", "CHANGED": "geändert", "DELETED": "gelöscht", "PAYERS": "Zahler geändert",
			"ENDED": "beendet", "REVOKED": "widerrufen", "EXPIRED": "verfallen", "NAME": "Kontoinhaber geändert", "IBAN": "IBAN geändert",
			"CREDITOR": "Gläubiger-ID geändert"},
		sep: ';', decimal: ',',
	},
	"en": {
		Title: "Pre-notification of SEPA direct debits",
		Intro: "This list gives for each mandate which amount the club debits on which day. Tell each account holder before the " +
			"collection, for example by a serial letter from the CSV file. Making the list stores a proof of the pre-notification for each mandate.",
		CollectionDate: "Collection date", Total: "Total", Count: "Number of mandates", Holder: "Account holder", None: "No direct debits",
		PrenoticeFile: "prenotice", AuditFile: "audit-report",
		AuditAt: "Time (UTC)", AuditSub: "Account", AuditWhat: "What", AuditMandateID: "Mandate ID", AuditDetail: "Change",
		actions: map[string]string{store.AuditMandateChanged: "Mandate", store.AuditCreditorChanged: "Creditor data"},
		details: map[string]string{"CREATED": "created", "CHANGED": "changed", "DELETED": "deleted", "PAYERS": "payers changed",
			"ENDED": "ended", "REVOKED": "revoked", "EXPIRED": "expired", "NAME": "account holder changed", "IBAN": "IBAN changed",
			"CREDITOR": "creditor identifier changed"},
		sep: ',', decimal: '.',
	},
}

type prenoticeRow struct {
	Reference, Holder, IBAN, Amount string
}

type prenoticePage struct {
	Lang, CSS          string
	T                  texts
	L                  listTexts
	CreditorName       string
	CreditorID         string
	Date, Total, Count string
	Rows               []prenoticeRow
	Created            string
}

// PrenoticeList renders the list of pre-notifications l in lang as a page
// to print.
func PrenoticeList(lang string, l store.PrenoticeListing) ([]byte, error) {
	t, lt := catalog[lang], listCatalog[lang]
	p := prenoticePage{Lang: lang, CSS: css, T: t, L: lt, CreditorName: l.CreditorName, CreditorID: l.CreditorID,
		Date: t.day(l.CollectionDate), Count: strconv.Itoa(len(l.Lines)), Created: l.Today.Format(t.dateFormat)}
	var total int64
	for _, line := range l.Lines {
		total += line.AmountCents
		p.Rows = append(p.Rows, prenoticeRow{Reference: line.Reference, Holder: line.HolderName, IBAN: line.IBAN, Amount: t.money(line.AmountCents)})
	}
	p.Total = t.money(total)
	return execute(prenoticeTemplate, p)
}

// FileName is the name of a CSV file of kind ("prenotice", "audit" or
// "department-report") in lang for day, or for the period of the
// department report.
func FileName(lang, kind, day string) string {
	lt := listCatalog[lang]
	base := lt.PrenoticeFile
	switch kind {
	case "audit":
		base = lt.AuditFile
	case "department-report":
		base = reportCatalog[lang].File
	}
	return base + "-" + day + ".csv"
}

// PrenoticeCSV writes the list l in lang for a serial letter: one line
// per mandate with reference, account holder, masked IBAN, amount,
// collection date, creditor name and identifier.
func PrenoticeCSV(lang string, l store.PrenoticeListing) ([]byte, error) {
	t, lt := catalog[lang], listCatalog[lang]
	rows := [][]string{{t.Reference, lt.Holder, t.IBAN, t.Amount, lt.CollectionDate, t.Creditor, t.CreditorID}}
	for _, line := range l.Lines {
		rows = append(rows, []string{csvText(line.Reference), csvText(line.HolderName), csvText(line.IBAN), csvAmount(line.AmountCents, lt.decimal),
			l.CollectionDate, csvText(l.CreditorName), csvText(l.CreditorID)})
	}
	return writeCSV(lt.sep, rows)
}

// AuditCSV writes the report r in lang, one line per entry.
func AuditCSV(lang string, r store.AuditReport) ([]byte, error) {
	t, lt := catalog[lang], listCatalog[lang]
	rows := [][]string{{lt.AuditAt, lt.AuditSub, lt.AuditWhat, lt.AuditMandateID, t.Reference, lt.AuditDetail}}
	for _, e := range r.Entries {
		what := lt.actions[e.Action]
		if what == "" {
			what = e.Action
		}
		detail := deref(e.Detail)
		if d := lt.details[detail]; d != "" {
			detail = d
		}
		rows = append(rows, []string{e.At, csvText(deref(e.Sub)), csvText(what), csvText(deref(e.MandateID)), csvText(deref(e.MandateReference)),
			csvText(detail)})
	}
	return writeCSV(lt.sep, rows)
}

// writeCSV writes rows as UTF-8 with BOM, CRLF and sep, quoted by RFC
// 4180.
func writeCSV(sep rune, rows [][]string) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteRune(0xFEFF) // BOM
	w := csv.NewWriter(&buf)
	w.Comma, w.UseCRLF = sep, true
	if err := w.WriteAll(rows); err != nil {
		return nil, fmt.Errorf("printout: csv: %w", err)
	}
	return buf.Bytes(), nil
}

// csvText guards a text cell against formulas in spreadsheets: a cell
// that starts like one, also after leading spaces, gets a leading
// apostrophe.
func csvText(s string) string {
	if t := strings.TrimLeft(s, " "); t != "" && strings.ContainsRune("=+-@\t\r", rune(t[0])) {
		return "'" + s
	}
	return s
}

// csvAmount writes cents as a plain number with decimal, without
// thousands separator or currency.
func csvAmount(cents int64, decimal byte) string {
	sign := ""
	if cents < 0 {
		sign, cents = "-", -cents
	}
	return fmt.Sprintf("%s%d%c%02d", sign, cents/100, decimal, cents%100)
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

var prenoticeTemplate = template.Must(template.New("prenotices").Parse(head + `<title>{{.L.Title}}</title>
<style>` + css + `</style>
</head>
<body>
<div class="hint" role="note"><p>{{.T.HowToPrint}}</p></div>
<header>
<h1>{{.L.Title}}</h1>
</header>
<main>
<p>{{.L.Intro}}</p>
<dl>
<dt>{{.T.Creditor}}</dt><dd>{{.CreditorName}}</dd>
<dt>{{.T.CreditorID}}</dt><dd>{{.CreditorID}}</dd>
<dt>{{.L.CollectionDate}}</dt><dd>{{.Date}}</dd>
<dt>{{.L.Count}}</dt><dd>{{.Count}}</dd>
<dt>{{.L.Total}}</dt><dd>{{.Total}}</dd>
</dl>
<table aria-label="{{.L.Title}}">
<thead><tr><th scope="col">{{.T.Reference}}</th><th scope="col">{{.L.Holder}}</th><th scope="col">{{.T.IBAN}}</th><th scope="col" class="num">{{.T.Amount}}</th><th scope="col">{{.L.CollectionDate}}</th></tr></thead>
<tbody>
{{range .Rows}}<tr><td>{{.Reference}}</td><td>{{.Holder}}</td><td class="iban">{{.IBAN}}</td><td class="num">{{.Amount}}</td><td>{{$.Date}}</td></tr>
{{else}}<tr><td class="none" colspan="5">{{.L.None}}</td></tr>
{{end}}</tbody>
</table>
</main>
<footer><p>{{.T.Created}} {{.Created}}</p></footer>
</body>
</html>
`))
