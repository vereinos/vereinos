package printout

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/retention"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// The wording of the report of the audit (Prüfpunkt R13-g) and of the
// note on the cash report (R13-h), in this one place.
const (
	// AuditTitle takes the year.
	AuditTitle       = "Bericht der Kassenprüfung für das Geschäftsjahr %d"
	AuditClean       = "Die Prüfung hat keine Beanstandungen ergeben."
	AuditFindings    = "Die Prüfung hat folgende Feststellungen ergeben:"
	AuditDischargeY  = "Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands."
	AuditDischargeN  = "Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht."
	AuditFooter      = "Umfang, Durchführung und Bericht der Kassenprüfung richten sich nach der Satzung des Vereins. Dieser Ausdruck ersetzt keine Steuer- oder Rechtsberatung."
	AuditDraftMark   = "Entwurf"
	AuditRightsNone  = "keine"
	AuditRightsLabel = "Weitere Rechte im Modul beim Unterschreiben: "
	// ReportAudited is the note on the cash report with an audit note;
	// it takes audited_on and ReportAuditedClean or ReportAuditedFindings.
	ReportAudited         = "Geprüft von der Kassenprüfung am %s; Ergebnis: %s."
	ReportAuditedClean    = "ohne Beanstandungen"
	ReportAuditedFindings = "mit Feststellungen (siehe Prüfbericht)"
)

// rightNames are the German names of store.AuditorRights, as the UI
// writes them (audit.right in de.json, TestAuditRightNames).
var rightNames = map[string]string{
	"finanzen.buchen":       "Buchen",
	"finanzen.abschliessen": "Abschließen",
	"finanzen.bestaetigen":  "Bestätigen",
	"finanzen.einrichten":   "Einrichten",
}

// germanList joins words as Intl.ListFormat does in German: "A, B und C".
func germanList(words []string) string {
	if len(words) < 2 {
		return strings.Join(words, "")
	}
	return strings.Join(words[:len(words)-1], ", ") + " und " + words[len(words)-1]
}

// plural writes n with the word in its number: "1 Buchung", "0 Buchungen".
func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// ReportAuditNote is the sentence of the cash report on the audit note a.
func ReportAuditNote(a store.OverviewAudit) string {
	result := ReportAuditedClean
	if a.Result == store.AuditFindings {
		result = ReportAuditedFindings
	}
	return fmt.Sprintf(ReportAudited, germanDay(a.AuditedOn), result)
}

// germanDay writes an ISO day as 02.01.2006; anything else as it is.
func germanDay(day string) string {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return day
	}
	return d.Format("02.01.2006")
}

type auditCount struct {
	Label string
	Value string
}

type auditorRow struct {
	Name, SignedAt, Rights string
}

// auditScope fills the sentence of the scope; the head stands apart so
// that it may break on a narrow screen.
type auditScope struct {
	AuditedOn, ClosedOn string
	Year                int
	Head                string
	Entries, Counts     string
}

type auditPage struct {
	// Club is the name of the club from the core; "" leaves the line out.
	Club      string
	Draft     bool
	Title     string
	Scope     auditScope
	Counts    []auditCount
	Sample    []string
	Clean     bool
	Result    string
	Findings  []string
	Discharge string
	Auditors  []auditorRow
	SignLines []struct{}
	Footer    string
	Mark      string
}

// signedAt writes an RFC 3339 time as day and minute in Europe/Berlin.
func signedAt(at string) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return at
	}
	return retention.Local(t).Format("02.01.2006, 15:04 Uhr")
}

// Audit renders the report of an audit (R13-g): the scope with the
// closing and its head, the numbers of every section of the audit page,
// the sample, the result with the findings, the discharge, the auditors
// with time and rights and the lines to sign by hand. A draft is marked
// as such. No sub, no booking text, no reason. club, the name of the
// club, heads it unless it is "".
func Audit(r store.AuditReport, club string) ([]byte, error) {
	f := r.Facts
	p := auditPage{Club: club, Draft: r.Draft, Title: fmt.Sprintf(AuditTitle, r.Year), Footer: AuditFooter, Mark: AuditDraftMark,
		Clean: r.Result == store.AuditClean, Sample: []string{}}
	p.Scope = auditScope{AuditedOn: germanDay(r.AuditedOn), Year: r.Year, ClosedOn: germanDay(dayOf(r.ClosedAt)), Head: r.ChainHead,
		Entries: plural(r.EntryCount, "Buchung", "Buchungen"), Counts: plural(r.CountCount, "Zählung", "Zählungen")}
	p.Result = AuditClean
	if !p.Clean {
		p.Result = AuditFindings
		if r.Findings != nil {
			p.Findings = strings.Split(*r.Findings, "\n")
		}
	}
	switch r.Discharge {
	case store.DischargeYes:
		p.Discharge = AuditDischargeY
	case store.DischargeNo:
		p.Discharge = AuditDischargeN
	}
	yesNo := map[bool]string{true: "ja", false: "nein"}
	chain := "vollständig"
	if f.Chain.State != store.ChainComplete {
		chain = "unterbrochen"
	}
	counts := "vollständig"
	if f.Chain.CountsState != store.ChainComplete {
		counts = "unterbrochen"
	}
	gaps, restored := 0, 0
	for _, g := range f.Chain.Gaps {
		gaps++
		if g.AfterRestore {
			restored++
		}
	}
	imported := 0
	for _, i := range f.Imports.Items {
		imported += i.Count
	}
	headMatches := false
	if f.Closing != nil {
		headMatches = f.Closing.HeadMatches
	}
	p.Counts = []auditCount{
		{"Buchungskette", chain},
		{"Kettenkopf heute wie beim Abschluss", yesNo[headMatches]},
		{"Zählungen unverändert", counts},
		{"Lücken in den Belegnummern", fmt.Sprintf("%d (davon nach Wiederherstellung: %d)", gaps, restored)},
		{"Stornos", fmt.Sprint(f.Reversals.Count)},
		{"Kassendifferenzen", fmt.Sprint(f.Differences.Count)},
		{"Nachbuchungen", fmt.Sprint(f.Late.Count)},
		{"Wiederabschlüsse", fmt.Sprint(f.Reopenings.Count)},
		{"Wiederöffnungen", fmt.Sprint(len(f.Reopenings.Requests))},
		{"Änderungen an Konten, Teilkassen, Anfangsbeständen und Einstellungen", fmt.Sprint(f.Changes.Count)},
		{"Importierte Buchungen", fmt.Sprint(imported)},
	}
	if f.Closing != nil && len(f.Closing.CarryDocNos) > 0 {
		p.Counts = append(p.Counts, auditCount{"Übertragskorrekturen des Abschlusses im Folgejahr", docNos(f.Closing.CarryDocNos)})
	}
	if len(f.CarryCorrections) > 0 {
		var list []string
		for _, c := range f.CarryCorrections {
			list = append(list, c.DocNo)
		}
		p.Counts = append(p.Counts, auditCount{"Übertragskorrekturen am 1.1.", docNos(list)})
	}
	for _, s := range r.Sample {
		p.Sample = append(p.Sample, s.DocNo)
	}
	for _, a := range r.Auditors {
		var names []string
		for _, right := range a.HeldRights {
			names = append(names, rightNames[right])
		}
		rights := AuditRightsNone
		if len(names) > 0 {
			rights = germanList(names)
		}
		p.Auditors = append(p.Auditors, auditorRow{Name: a.DisplayName, SignedAt: signedAt(a.SignedAt), Rights: AuditRightsLabel + rights + "."})
	}
	p.SignLines = make([]struct{}, max(r.AuditorsExpected, len(r.Auditors)))
	var buf bytes.Buffer
	if err := auditTemplate.Execute(&buf, p); err != nil {
		return nil, fmt.Errorf("printout: %w", err)
	}
	return buf.Bytes(), nil
}

// docNos is the number of document numbers and the numbers, "2 (K-2026-0001, …)".
func docNos(list []string) string {
	return fmt.Sprintf("%d (%s)", len(list), strings.Join(list, ", "))
}

// dayOf is the day of an RFC 3339 time in Europe/Berlin as ISO day.
func dayOf(at string) string {
	t, err := time.Parse(time.RFC3339Nano, at)
	if err != nil {
		return at
	}
	return retention.Local(t).Format(time.DateOnly)
}

var auditTemplate = template.Must(template.New("audit").Parse(`<!doctype html>
<html lang="de">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<meta name="robots" content="noindex">
<meta name="referrer" content="no-referrer">
<title>{{.Title}}{{if .Draft}} – {{.Mark}}{{end}}</title>
<style>` + css + `</style>
</head>
<body>
<header>
{{if .Club}}<p class="club">{{.Club}}</p>
{{end}}{{if .Draft}}<p class="draft">{{.Mark}}</p>
{{end}}<h1>{{.Title}}</h1>
</header>
<main>
<section>
{{with .Scope}}<p>Die Unterzeichnenden haben am {{.AuditedOn}} das Kassenbuch des Geschäftsjahres {{.Year}} in VereinOS (Abschluss vom {{.ClosedOn}}, Kettenkopf <span class="head">{{.Head}}</span>, {{.Entries}}, {{.Counts}}) und die zugehörigen Belege geprüft.</p>{{end}}
</section>
<section>
<h2>Prüfseite</h2>
<table class="facts">
<tbody>
{{range .Counts}}<tr><th scope="row">{{.Label}}</th><td class="val">{{.Value}}</td></tr>
{{end}}</tbody>
</table>
</section>
<section>
<h2>Stichprobe</h2>
<p>{{range $i, $d := .Sample}}{{if $i}}, {{end}}{{$d}}{{else}}keine Buchungen{{end}}</p>
</section>
<section>
<h2>Ergebnis</h2>
<p>{{.Result}}</p>
{{range .Findings}}<p>{{.}}</p>
{{end}}{{if .Discharge}}<p>{{.Discharge}}</p>
{{end}}</section>
<section>
<h2>Unterschriften</h2>
{{range .Auditors}}<p>{{.Name}}, bestätigt im eigenen Konto am {{.SignedAt}}. {{.Rights}}</p>
{{else}}<p>Noch keine Unterschrift.</p>
{{end}}{{range .SignLines}}<div class="sign"><p>Ort, Datum</p><p>Unterschrift</p></div>
{{end}}</section>
<section class="notes">
<p>{{.Footer}}</p>
</section>
</main>
</body>
</html>
`))
