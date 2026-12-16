package printout

import (
	"bytes"
	"fmt"
	"html/template"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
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

// The section of the recorded reconciliation with the sources (F8-iv-b,
// R13-i), worded for a reader of the general meeting who never saw the
// audit page: a source is a "Bereich" of the club's administration, the
// verdict is a snapshot at the time of the reconciliation. The help says
// it word for word (TestReconcileHelp).
const (
	ReconcileTitle    = "Abstimmung mit den angeschlossenen Bereichen"
	ReconcileIntro    = "Die Kasse wurde mit den Daten der angeschlossenen Bereiche der Vereinsverwaltung verglichen, zum Beispiel Beiträge oder Spenden. Bereiche, die nicht angeschlossen sind, wurden nicht geprüft."
	ReconcileVerdict  = "Stand %s: %s Spätere Änderungen sind nicht berücksichtigt."
	ReconcileRecorded = "Für diesen Bericht festgehalten am %s."
	ReconcileAlso     = "Außerdem hat nicht jeder Bereich vollständig geantwortet."
	// A source disconnected in the inbox (F8-ii-d) was not asked: the
	// report says so in its own words, without the day of the UI.
	ReconcileDisconnected     = "der Bereich war zu diesem Zeitpunkt nicht angeschlossen"
	ReconcileAlsoDisconnected = "Außerdem war nicht jeder Bereich angeschlossen."
	// The verdict incomplete when only disconnected sources made it so,
	// and when disconnected sources and ones that did not answer did.
	ReconcileOnlyDisconnected = "Zu diesem Zeitpunkt war nicht jeder Bereich angeschlossen; was nicht angeschlossen war, wurde nicht geprüft. Ob Kasse und Bereiche übereinstimmten, lässt sich so nicht sagen."
	ReconcileBothIncomplete   = "Zu diesem Zeitpunkt war nicht jeder Bereich angeschlossen, und nicht jeder angeschlossene hat vollständig geantwortet. Ob Kasse und Bereiche übereinstimmten, lässt sich so nicht sagen."
	ReconcileCutoff           = "Berücksichtigt ab %s."
	ReconcileNotChecked       = "nicht geprüft (%s)"
	ReconcileIn               = "Einnahmen %s"
	ReconcileOut              = "Ausgaben %s"
)

// reconcileVerdicts are the sentences of the verdicts, for the time of
// the reconciliation; only ok says that cash book and sources match.
var reconcileVerdicts = map[string]string{
	store.VerdictNoSources:  "Es war kein Bereich angeschlossen, mit dem die Kasse hätte verglichen werden können. Geprüft wurde darum nichts.",
	store.VerdictDeviations: "Zu diesem Zeitpunkt wichen Kasse und Bereiche voneinander ab. Unten steht je Bereich, was nicht übereinstimmte.",
	store.VerdictIncomplete: "Nicht jeder Bereich hat vollständig geantwortet. Ob Kasse und Bereiche zu diesem Zeitpunkt übereinstimmten, lässt sich so nicht sagen.",
	store.VerdictPending:    "Zu diesem Zeitpunkt gab es keine Abweichung, aber die Kasse hatte noch nicht alles aus den Bereichen bearbeitet. Unten steht, was noch offen war.",
	store.VerdictOK:         "Zu diesem Zeitpunkt passten Kasse und Bereiche zusammen.",
}

// reconcileGroups are the names of the groups, in the order of the page.
var reconcileGroups = []struct{ key, name string }{
	{store.GroupBooked, "als neue Buchung übernommen"},
	{store.GroupMatched, "einer schon vorhandenen Buchung zugeordnet"},
	{store.GroupIgnoredCutoff, "nicht übernommen (liegt vor diesem Tag)"},
	{store.GroupIgnored, "bewusst nicht übernommen (anderer Grund)"},
	{store.GroupOpen, "noch nicht bearbeitet"},
	{store.GroupSuperseded, "durch eine spätere Änderung ersetzt"},
	{store.GroupGone, "in der Kasse, im Bereich nicht mehr vorhanden"},
	{store.GroupNotFetched, "im Bereich, noch nicht bei der Kasse angekommen"},
	{store.GroupMissingInCash, "fehlt in der Kasse, müsste aber schon da sein"},
}

// reconcileStates name why a source is not checked, as the audit page
// does (reconciliation.state.* in de.json, TestReconcileWording).
var reconcileStates = map[string]string{
	store.SourceUnavailable: "nicht erreichbar",
	store.SourceInvalid:     "Antwort unbrauchbar",
	store.SourceMissing:     "nicht mehr vorhanden",
	store.ReconcileBusy:     "ausgelastet",
	store.ReconcileTooMany:  "zu viele Einträge",
	store.ReconcileChanged:  "hat sich während der Abstimmung geändert",
	store.ReconcileTimeout:  "Zeit abgelaufen",
}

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

// reconcileSource is a source of the recorded reconciliation: its groups,
// or why it is not checked.
type reconcileSource struct {
	Name, Cutoff, NotChecked string
	Groups                   []auditCount
}

type reconcilePage struct {
	Intro, Verdict, Recorded string
	Sources                  []reconcileSource
}

type auditPage struct {
	// Club is the name of the club from the core; "" leaves the line out.
	Club      string
	Draft     bool
	Title     string
	Scope     auditScope
	Counts    []auditCount
	Reconcile *reconcilePage
	Sample    []string
	Clean     bool
	Result    string
	Findings  []string
	Discharge string
	Auditors  []auditorRow
	SignLines []struct{}
	Footer    string
	Mark      string
	// ReconcileTitle heads the section of the reconciliation.
	ReconcileTitle string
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
// the recorded reconciliation with the sources if there is one (R13-i),
// the sample, the result with the findings, the discharge, the auditors
// with time and rights and the lines to sign by hand. A draft is marked
// as such. No sub, no booking text, no reason. club, the name of the
// club, heads it unless it is "".
func Audit(r store.AuditReport, club string) ([]byte, error) {
	f := r.Facts
	p := auditPage{Club: club, Draft: r.Draft, Title: fmt.Sprintf(AuditTitle, r.Year), Footer: AuditFooter, Mark: AuditDraftMark, ReconcileTitle: ReconcileTitle,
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
	if r.Reconciliation != nil {
		p.Reconcile = reconcileSection(*r.Reconciliation)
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

// reconcileSection is the section of the recorded reconciliation rc. The
// verdict is computed anew from the sources: a source that did not
// answer never ends in "passten Kasse und Bereiche zusammen".
func reconcileSection(rc store.AuditReconciliation) *reconcilePage {
	verdict := store.ReconciliationVerdict(rc.Sources)
	sentence := reconcileVerdicts[verdict]
	out := &reconcilePage{Intro: ReconcileIntro, Recorded: fmt.Sprintf(ReconcileRecorded, signedAt(rc.RecordedAt))}
	failed, disconnected := false, false
	for _, s := range rc.Sources {
		src := reconcileSource{Name: s.Module, Cutoff: fmt.Sprintf(ReconcileCutoff, germanDay(s.CutoffOn))}
		if s.Name != nil && s.Name.De != "" {
			src.Name = s.Name.De
		}
		if s.State != store.ReconcileComplete || s.Groups == nil {
			why, ok := reconcileStates[s.State]
			switch {
			case s.State == store.ReconcileDisconnected:
				disconnected, why = true, ReconcileDisconnected
			case !ok:
				failed, why = true, s.State
			default:
				failed = true
			}
			src.NotChecked = fmt.Sprintf(ReconcileNotChecked, why)
			out.Sources = append(out.Sources, src)
			continue
		}
		g := *s.Groups
		cash := map[string]store.CashGroup{store.GroupBooked: g.Booked, store.GroupMatched: g.Matched, store.GroupIgnoredCutoff: g.IgnoredCutoff,
			store.GroupIgnored: g.Ignored, store.GroupOpen: g.Open, store.GroupSuperseded: g.Superseded, store.GroupGone: g.Gone}
		counts := g.Counts()
		for _, grp := range reconcileGroups {
			n := counts[grp.key]
			// As on the page: the groups with entries, the two deviations always.
			if n == 0 && grp.key != store.GroupGone && grp.key != store.GroupMissingInCash {
				continue
			}
			parts := []string{plural(n, "Eintrag", "Einträge")}
			if c, ok := cash[grp.key]; ok {
				if c.InCents > 0 {
					parts = append(parts, fmt.Sprintf(ReconcileIn, Money(c.InCents)))
				}
				if c.OutCents > 0 {
					parts = append(parts, fmt.Sprintf(ReconcileOut, Money(c.OutCents)))
				}
			}
			src.Groups = append(src.Groups, auditCount{grp.name, strings.Join(parts, " · ")})
		}
		out.Sources = append(out.Sources, src)
	}
	switch {
	case verdict == store.VerdictIncomplete && disconnected && failed:
		sentence = ReconcileBothIncomplete
	case verdict == store.VerdictIncomplete && disconnected:
		sentence = ReconcileOnlyDisconnected
	case verdict == store.VerdictDeviations:
		if failed {
			sentence += " " + ReconcileAlso
		}
		if disconnected {
			sentence += " " + ReconcileAlsoDisconnected
		}
	}
	out.Verdict = fmt.Sprintf(ReconcileVerdict, signedAt(rc.CheckedAt), sentence)
	return out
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
{{with .Reconcile}}<section>
<h2>{{$.ReconcileTitle}}</h2>
<p>{{.Intro}}</p>
<p>{{.Verdict}}</p>
<p>{{.Recorded}}</p>
{{range .Sources}}<h3>{{.Name}}</h3>
<p>{{.Cutoff}}</p>
{{if .NotChecked}}<p>{{.NotChecked}}</p>
{{else}}<table class="facts">
<tbody>
{{range .Groups}}<tr><th scope="row">{{.Label}}</th><td class="val">{{.Value}}</td></tr>
{{end}}</tbody>
</table>
{{end}}{{end}}</section>
{{end}}<section>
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
