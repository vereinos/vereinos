package printout

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// auditReport is the audit of 2025 by two auditors with findings, or a
// draft of it with one signature.
func auditReport(draft bool) store.AuditReport {
	f := store.AuditFacts{Year: 2025,
		Closing: &store.AuditClosing{ID: "c", ClosedAt: "2026-01-02T11:00:00.000000Z", ChainHead: strings.Repeat("ab", 32), EntryCount: 412, CountCount: 31, HeadMatches: true,
			CarryDocNos: []string{"K1-2026-0007"}},
		CarryCorrections: []store.AuditCarryCorrection{{DocNo: "K1-2025-0001", AccountID: "k", ClosedYear: 2024, AmountCents: -1_000,
			FromCents: 3_000, ToCents: 4_000, Reason: "Grund <geheim>"}},
		Chain: store.ChainResult{State: store.ChainComplete, CountsState: store.ChainComplete,
			Gaps: []store.NumberGap{{AccountID: "b", From: 4, To: 9, AfterRestore: true}}},
		Reopenings: store.AuditReopenings{Count: 1, ClosedAt: []string{"2026-01-09T10:00:00.000000Z"}, Requests: []store.AuditReopening{
			{RequestedAt: "2026-01-05T10:00:00.000000Z", Reason: "Beleg <geheim> fehlte", ConfirmedAt: "2026-01-06T10:00:00.000000Z"}}},
	}
	f.Reversals.Count = 3
	f.Reversals.Items = []store.AuditReversal{{DocNo: "B1-2025-0002", Reason: "Grund <geheim>"}}
	f.Differences.Count = 1
	f.Late.Count = 2
	f.Changes.Count = 7
	f.Imports.Items = []store.AuditImport{{AccountID: "b", Count: 40, SumCents: 100}, {AccountID: "k", Count: 2, SumCents: 5}}
	f.Imports.Count = 2
	r := store.AuditReport{Year: 2025, AuditedOn: "2026-02-14", ClosedAt: "2026-01-02T11:00:00.000000Z", ChainHead: strings.Repeat("ab", 32),
		EntryCount: 412, CountCount: 31, Facts: f, Result: store.AuditFindings, Findings: ptr("Beleg B1-2025-0017 fehlt.\nSonst <in Ordnung>."),
		Discharge: store.DischargeYes, AuditorsExpected: 2, Sample: []store.AuditSample{{DocNo: "B1-2025-0003"}, {DocNo: "K1-2025-0010"}},
		Auditors: []store.AuditSignature{
			{DisplayName: "Erika <Muster>", HeldRights: []string{}, SignedAt: "2026-02-14T17:05:00.000000Z"},
			{DisplayName: "Max Beispiel", HeldRights: []string{"finanzen.buchen", "finanzen.bestaetigen"}, SignedAt: "2026-02-15T09:30:00.000000Z"},
		}}
	if draft {
		r.Draft, r.Auditors = true, r.Auditors[:1]
	}
	return r
}

// TestAudit: the report says R13-g word for word, the numbers of every
// section, the sample, the result with the findings, the discharge, the
// auditors with time and rights and a line to sign each; no sub, no
// booking text, no reason; the draft is marked (AK 7). The golden files
// hold the whole page.
func TestAudit(t *testing.T) {
	for _, tc := range []struct {
		name, golden string
		draft        bool
		want, never  []string
	}{
		{"note", "audit_note.html", false, []string{
			"<title>Bericht der Kassenprüfung für das Geschäftsjahr 2025</title>",
			"Die Unterzeichnenden haben am 14.02.2026 das Kassenbuch des Geschäftsjahres 2025 in VereinOS (Abschluss vom 02.01.2026, Kettenkopf " +
				`<span class="head">` + strings.Repeat("ab", 32) + "</span>, 412 Buchungen, 31 Zählungen) und die zugehörigen Belege geprüft.",
			"Die Prüfung hat folgende Feststellungen ergeben:", "<p>Beleg B1-2025-0017 fehlt.</p>", "<p>Sonst &lt;in Ordnung&gt;.</p>",
			"Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands.",
			"Umfang, Durchführung und Bericht der Kassenprüfung richten sich nach der Satzung des Vereins. Dieser Ausdruck ersetzt keine Steuer- oder Rechtsberatung.",
			"Erika &lt;Muster&gt;, bestätigt im eigenen Konto am 14.02.2026, 18:05 Uhr. Weitere Rechte im Modul beim Unterschreiben: keine.",
			"Max Beispiel, bestätigt im eigenen Konto am 15.02.2026, 10:30 Uhr. Weitere Rechte im Modul beim Unterschreiben: Buchen und Bestätigen.",
			"Lücken in den Belegnummern</th><td class=\"val\">1 (davon nach Wiederherstellung: 1)", "Stornos</th><td class=\"val\">3",
			"Importierte Buchungen</th><td class=\"val\">42", "B1-2025-0003, K1-2025-0010",
			"Wiederabschlüsse</th><td class=\"val\">1", "Wiederöffnungen</th><td class=\"val\">1",
			"Übertragskorrekturen des Abschlusses im Folgejahr</th><td class=\"val\">1 (K1-2026-0007)",
			"Übertragskorrekturen am 1.1.</th><td class=\"val\">1 (K1-2025-0001)",
		}, []string{"Entwurf", "Noch keine Unterschrift", `class="num"`}},
		{"draft", "audit_draft.html", true, []string{"<title>Bericht der Kassenprüfung für das Geschäftsjahr 2025 – Entwurf</title>",
			`<p class="draft">Entwurf</p>`, "Erika &lt;Muster&gt;", `Kettenkopf <span class="head">`, `<td class="val">`}, []string{"Max Beispiel"}},
	} {
		page, err := Audit(auditReport(tc.draft), "")
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		for _, want := range tc.want {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q", tc.name, want)
			}
		}
		for _, bad := range append(tc.never, "<script", "sub", "Grund", "geheim", "<Muster>") {
			if strings.Contains(html, bad) {
				t.Errorf("%s has %q", tc.name, bad)
			}
		}
		if n := strings.Count(html, `<div class="sign">`); n != 2 {
			t.Errorf("%s: %d lines to sign", tc.name, n)
		}
		golden(t, tc.golden, html)
	}
	r := auditReport(false)
	r.Result, r.Findings, r.Discharge = store.AuditClean, nil, store.DischargeNo
	page, err := Audit(r, "")
	if err != nil || !strings.Contains(string(page), "Die Prüfung hat keine Beanstandungen ergeben.") ||
		!strings.Contains(string(page), "Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.") ||
		strings.Contains(string(page), "Feststellungen") {
		t.Fatalf("%v", err)
	}
	r.Discharge = store.DischargeNone
	page, _ = Audit(r, "")
	if strings.Contains(string(page), "Entlastung") {
		t.Fatal("discharge NONE has a sentence")
	}
}

// TestReportAudited: with an audit note the cash report says so instead
// of "Entwurf"; without one it stays a draft, also when closed (AK 8).
func TestReportAudited(t *testing.T) {
	o := overview(false)
	page, err := Report(o, "")
	if err != nil || !strings.Contains(string(page), `<p class="draft">Entwurf</p>`) || !strings.Contains(string(page), "ohne Prüfvermerk") {
		t.Fatalf("%v", err)
	}
	golden(t, "report_draft.html", string(page))
	for result, want := range map[string]string{
		store.AuditClean:    "Geprüft von der Kassenprüfung am 14.02.2026; Ergebnis: ohne Beanstandungen.",
		store.AuditFindings: "Geprüft von der Kassenprüfung am 14.02.2026; Ergebnis: mit Feststellungen (siehe Prüfbericht).",
	} {
		o.Audit = &store.OverviewAudit{AuditedOn: "2026-02-14", Result: result}
		page, err := Report(o, "")
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		if !strings.Contains(html, "<p>"+want+"</p>") || strings.Contains(html, "Entwurf") || strings.Contains(html, "ohne Prüfvermerk") {
			t.Errorf("%s: %s", result, html[:400])
		}
		if result == store.AuditFindings {
			golden(t, "report_audited.html", html)
		}
	}
}

// golden compares page without the style (TestReport checks it) to the
// file in testdata; go test -update writes it.
func golden(t *testing.T, name, page string) {
	t.Helper()
	page = strings.Replace(page, css, "", 1)
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(want) != page {
		t.Errorf("%s differs; go test -update writes it", path)
	}
}

// TestAuditRightNames: the report names the rights in the words of the UI
// (audit.right in web/finanzen/src/locales/de.json), every right of
// store.AuditorRights and no other.
func TestAuditRightNames(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/finanzen/src/locales/de.json")
	if err != nil {
		t.Fatalf("locales of the UI: %v", err)
	}
	var de struct {
		Audit struct {
			Right map[string]string `json:"right"`
		} `json:"audit"`
	}
	if err := json.Unmarshal(raw, &de); err != nil {
		t.Fatal(err)
	}
	if len(rightNames) != len(de.Audit.Right) || len(rightNames) != len(store.AuditorRights) {
		t.Errorf("%d names, %d in the UI, %d rights", len(rightNames), len(de.Audit.Right), len(store.AuditorRights))
	}
	for _, right := range store.AuditorRights {
		name, ok := rightNames[right]
		if !ok {
			t.Errorf("%s has no name", right)
		}
		if ui := de.Audit.Right[strings.TrimPrefix(right, "finanzen.")]; name != ui {
			t.Errorf("%s: report %q, UI %q", right, name, ui)
		}
	}
}

// TestAuditRightsSentence: the rights joined as Intl.ListFormat (de) does, in their order.
func TestAuditRightsSentence(t *testing.T) {
	for _, tc := range []struct {
		held []string
		want string
	}{
		{nil, "keine."},
		{[]string{"finanzen.bestaetigen"}, "Bestätigen."},
		{[]string{"finanzen.abschliessen", "finanzen.bestaetigen"}, "Abschließen und Bestätigen."},
		{[]string{"finanzen.buchen", "finanzen.abschliessen", "finanzen.einrichten"}, "Buchen, Abschließen und Einrichten."},
	} {
		r := auditReport(false)
		r.Auditors[1].HeldRights = tc.held
		page, err := Audit(r, "")
		if err != nil {
			t.Fatal(err)
		}
		if want := "10:30 Uhr. " + AuditRightsLabel + tc.want + "</p>"; !strings.Contains(string(page), want) {
			t.Errorf("%v: lacks %q", tc.held, want)
		}
	}
}

// TestAuditPlural: one entry and one count are singular, 0 and more plural,
// in the report, its draft, the cash report and the overview.
func TestAuditPlural(t *testing.T) {
	for _, tc := range []struct {
		entries, counts int
		want            string
	}{
		{1, 1, "</span>, 1 Buchung, 1 Zählung) und"},
		{0, 0, "</span>, 0 Buchungen, 0 Zählungen) und"},
		{412, 31, "</span>, 412 Buchungen, 31 Zählungen) und"},
		{2, 1, "</span>, 2 Buchungen, 1 Zählung) und"},
	} {
		for _, draft := range []bool{false, true} {
			r := auditReport(draft)
			r.EntryCount, r.CountCount = tc.entries, tc.counts
			page, err := Audit(r, "")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(page), tc.want) {
				t.Errorf("draft %v: lacks %q", draft, tc.want)
			}
		}
	}
	for _, tc := range []struct {
		count int
		want  string
	}{{1, "<p>1 Buchung · Kette vollständig</p>"}, {0, "<p>0 Buchungen · "}, {2, "<p>2 Buchungen · "}} {
		o := overview(false)
		o.Chain.Count = tc.count
		for name, render := range map[string]func(store.Overview) ([]byte, error){"report": func(o store.Overview) ([]byte, error) { return Report(o, "") }, "overview": func(o store.Overview) ([]byte, error) { return OverviewPage(o, nil, "") }} {
			page, err := render(o)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(page), tc.want) {
				t.Errorf("%s %d: lacks %q", name, tc.count, tc.want)
			}
		}
	}
}

// TestAuditNarrow: the heads of the rows of the audit page break only
// between words (with hyphens), its values between words and a word only
// when it does not fit (anywhere would let the table squeeze them to
// "Wiederherstel|lung"); the chain head anywhere. Every other table keeps
// breaking anywhere: with whole words its heads would make the cash report
// and the overview wider at 360 px.
func TestAuditNarrow(t *testing.T) {
	for _, want := range []string{
		".facts th { overflow-wrap: normal; hyphens: auto; }",
		".val { text-align: right; font-variant-numeric: tabular-nums; overflow-wrap: break-word; }",
		".head { font-family: ui-monospace, monospace; overflow-wrap: anywhere; }",
	} {
		if !strings.Contains(css, want) {
			t.Errorf("report.css lacks %q", want)
		}
	}
	for _, draft := range []bool{false, true} {
		page, err := Audit(auditReport(draft), "")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(page), `<h2>Prüfseite</h2>
<table class="facts">`) {
			t.Errorf("draft %v: the table of the audit page is not .facts", draft)
		}
	}
}

// reconciled is the recorded reconciliation of the report: one source
// with a deviation and one that did not answer.
func reconciled() *store.AuditReconciliation {
	return &store.AuditReconciliation{Year: 2025, ClosingID: "c", CheckedAt: "2026-02-14T09:30:00Z", RecordedAt: "2026-02-14T09:31:00.000000Z",
		Verdict: store.VerdictDeviations, Sources: []store.RecordedSource{
			{Module: "beitraege", Name: &store.SourceName{De: "Beiträge <Verein>", En: "Fees"}, CutoffOn: "2025-01-01", State: store.ReconcileComplete,
				Groups: &store.ReconcileGroups{Booked: store.CashGroup{Count: 40, InCents: 120_000}, Matched: store.CashGroup{Count: 2, InCents: 5_000, OutCents: 1_000},
					MissingInCash: store.SourceGroup{Count: 1}}},
			{Module: "spenden", CutoffOn: "2025-03-01", State: "unavailable"},
		}}
}

// TestAuditReconciliation: the section stands between "Prüfseite" and
// "Stichprobe" with the verdict, both times and per source its groups
// or why it is not checked; the reports without it stay as they were
// (golden files above). A source that did not answer never ends in
// "passen zusammen", whatever verdict is stored (AK 3, 5).
func TestAuditReconciliation(t *testing.T) {
	for _, tc := range []struct {
		name, golden string
		draft        bool
	}{
		{"draft", "audit_draft_reconciled.html", true},
		{"note", "audit_note_reconciled.html", false},
	} {
		r := auditReport(tc.draft)
		r.Reconciliation = reconciled()
		page, err := Audit(r, "")
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		for _, want := range []string{
			"<h2>Abstimmung mit den angeschlossenen Bereichen</h2>",
			"<p>" + ReconcileIntro + "</p>",
			"<p>Stand 14.02.2026, 10:30 Uhr: Zu diesem Zeitpunkt wichen Kasse und Bereiche voneinander ab. Unten steht je Bereich, was nicht übereinstimmte. " +
				"Außerdem hat nicht jeder Bereich vollständig geantwortet. Spätere Änderungen sind nicht berücksichtigt.</p>",
			"<p>Für diesen Bericht festgehalten am 14.02.2026, 10:31 Uhr.</p>",
			"<h3>Beiträge &lt;Verein&gt;</h3>", "<p>Berücksichtigt ab 01.01.2025.</p>",
			`als neue Buchung übernommen</th><td class="val">40 Einträge · Einnahmen 1.200,00 €`,
			`einer schon vorhandenen Buchung zugeordnet</th><td class="val">2 Einträge · Einnahmen 50,00 € · Ausgaben 10,00 €`,
			`in der Kasse, im Bereich nicht mehr vorhanden</th><td class="val">0 Einträge`,
			`fehlt in der Kasse, müsste aber schon da sein</th><td class="val">1 Eintrag<`,
			"<h3>spenden</h3>", "<p>Berücksichtigt ab 01.03.2025.</p>", "<p>nicht geprüft (nicht erreichbar)</p>",
		} {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q", tc.name, want)
			}
		}
		if p, s, r := strings.Index(html, "<h2>Prüfseite</h2>"), strings.Index(html, "<h2>Abstimmung"), strings.Index(html, "<h2>Stichprobe</h2>"); !(p < s && s < r) {
			t.Errorf("%s: section out of order", tc.name)
		}
		for _, bad := range []string{"passten Kasse", "noch nicht bearbeitet", "Eingangskorb", "Quelle", "Stichtag", "verknüpft", "überholt", "<script", "sub-"} {
			if strings.Contains(html[strings.Index(html, "<h2>Abstimmung"):strings.Index(html, "<h2>Stichprobe</h2>")], bad) {
				t.Errorf("%s has %q", tc.name, bad)
			}
		}
		golden(t, tc.golden, html)
	}
	// Honest: a stored "ok" with a source not answering is incomplete.
	r := auditReport(true)
	r.Reconciliation = reconciled()
	r.Reconciliation.Verdict = store.VerdictOK
	r.Reconciliation.Sources[0].Groups = &store.ReconcileGroups{Booked: store.CashGroup{Count: 1, InCents: 100}}
	page, err := Audit(r, "")
	if err != nil {
		t.Fatal(err)
	}
	if html := string(page); strings.Contains(html, "passten Kasse") || !strings.Contains(html, reconcileVerdicts[store.VerdictIncomplete]) ||
		!strings.Contains(html, "nicht geprüft (nicht erreichbar)") {
		t.Errorf("%s", html)
	}
	r.Reconciliation.Sources = r.Reconciliation.Sources[:1]
	page, _ = Audit(r, "")
	if !strings.Contains(string(page), "<p>Stand 14.02.2026, 10:30 Uhr: Zu diesem Zeitpunkt passten Kasse und Bereiche zusammen. Spätere Änderungen sind nicht berücksichtigt.</p>") {
		t.Error("all clear missing")
	}
	// Not a single source: nothing compared, never all clear.
	r.Reconciliation.Sources = nil
	page, _ = Audit(r, "")
	if html := string(page); strings.Contains(html, "passten Kasse") || !strings.Contains(html, reconcileVerdicts[store.VerdictNoSources]) {
		t.Errorf("%s", html)
	}
}

// TestAuditReconciliationDisconnected: a source disconnected in the
// inbox (F8-ii-d) is "nicht geprüft" in the words of the meeting, and the
// verdict says why it is incomplete: only disconnected, disconnected and
// not answered, or beside a deviation. Never all clear.
func TestAuditReconciliationDisconnected(t *testing.T) {
	disc := store.RecordedSource{Module: "spenden", Name: &store.SourceName{De: "Spenden", En: "Donations"}, CutoffOn: "2025-03-01", State: store.ReconcileDisconnected}
	clean := store.RecordedSource{Module: "beitraege", CutoffOn: "2025-01-01", State: store.ReconcileComplete,
		Groups: &store.ReconcileGroups{Booked: store.CashGroup{Count: 3, InCents: 9_000}}}
	failed := store.RecordedSource{Module: "imkerei", CutoffOn: "2025-01-01", State: store.SourceUnavailable}
	deviating := clean
	deviating.Groups = &store.ReconcileGroups{Gone: store.CashGroup{Count: 1, InCents: 100}}
	const not = "<p>nicht geprüft (der Bereich war zu diesem Zeitpunkt nicht angeschlossen)</p>"
	for _, tc := range []struct {
		name    string
		sources []store.RecordedSource
		want    []string
		golden  string
	}{
		{"only disconnected", []store.RecordedSource{clean, disc},
			[]string{"10:30 Uhr: " + ReconcileOnlyDisconnected + " Spätere", not, "<h3>Spenden</h3>"}, "audit_note_disconnected.html"},
		{"disconnected and not answered", []store.RecordedSource{clean, disc, failed},
			[]string{"10:30 Uhr: " + ReconcileBothIncomplete + " Spätere", not, "<p>nicht geprüft (nicht erreichbar)</p>"}, ""},
		{"deviation and disconnected", []store.RecordedSource{deviating, disc},
			[]string{reconcileVerdicts[store.VerdictDeviations] + " " + ReconcileAlsoDisconnected + " Spätere", not}, ""},
		{"deviation, disconnected and not answered", []store.RecordedSource{deviating, disc, failed},
			[]string{reconcileVerdicts[store.VerdictDeviations] + " " + ReconcileAlso + " " + ReconcileAlsoDisconnected + " Spätere"}, ""},
	} {
		r := auditReport(false)
		r.Reconciliation = reconciled()
		// The stored verdict is not trusted; the report judges anew.
		r.Reconciliation.Verdict = store.VerdictOK
		r.Reconciliation.Sources = tc.sources
		page, err := Audit(r, "")
		if err != nil {
			t.Fatal(err)
		}
		html := string(page)
		for _, want := range tc.want {
			if !strings.Contains(html, want) {
				t.Errorf("%s lacks %q", tc.name, want)
			}
		}
		section := html[strings.Index(html, "<h2>Abstimmung"):strings.Index(html, "<h2>Stichprobe</h2>")]
		for _, bad := range []string{"passten Kasse", "getrennt", "Eingangskorb", "Quelle", "{{", "%!"} {
			if strings.Contains(section, bad) {
				t.Errorf("%s has %q", tc.name, bad)
			}
		}
		if strings.Contains(section, reconcileVerdicts[store.VerdictIncomplete]) {
			t.Errorf("%s says that every source was asked: %q", tc.name, section)
		}
		if tc.golden != "" {
			golden(t, tc.golden, html)
		}
	}
}

// TestReconcileWording: why a source is not checked says on paper what
// the audit page says (reconciliation.state.* in
// web/finanzen/src/locales/de.json). The rest of the section has words of
// its own for readers who never saw the page: no word of the software,
// every verdict with "zu diesem Zeitpunkt" or as not to be told.
func TestReconcileWording(t *testing.T) {
	raw, err := os.ReadFile("../../../../web/finanzen/src/locales/de.json")
	if err != nil {
		t.Fatal(err)
	}
	var de struct {
		Reconciliation struct {
			State map[string]string `json:"state"`
		} `json:"reconciliation"`
	}
	if err := json.Unmarshal(raw, &de); err != nil {
		t.Fatal(err)
	}
	ui := de.Reconciliation
	// complete is no reason, and disconnected has its own words on paper
	// (the page names the day, the report does not keep it).
	if len(ui.State) != len(reconcileStates)+2 || ui.State[store.ReconcileDisconnected] == "" || !store.KnownReconcileState(store.ReconcileDisconnected) {
		t.Errorf("%d states in the UI", len(ui.State))
	}
	for k, want := range reconcileStates {
		if ui.State[k] != want || !store.KnownReconcileState(k) {
			t.Errorf("state.%s = %q, want %q", k, ui.State[k], want)
		}
	}
	texts := []string{ReconcileTitle, ReconcileIntro, ReconcileVerdict, ReconcileRecorded, ReconcileAlso, ReconcileCutoff,
		ReconcileDisconnected, ReconcileAlsoDisconnected, ReconcileOnlyDisconnected, ReconcileBothIncomplete}
	for _, g := range reconcileGroups {
		texts = append(texts, g.name)
	}
	for k, v := range reconcileVerdicts {
		texts = append(texts, v)
		if !strings.Contains(v, "zu diesem Zeitpunkt") && !strings.Contains(v, "Zu diesem Zeitpunkt") && k != store.VerdictNoSources {
			t.Errorf("verdict %s is no snapshot: %q", k, v)
		}
	}
	for _, s := range texts {
		for _, word := range []string{"Eingangskorb", "Quelle", "Stichtag", "verknüpft", "überholt", "abgeholt", "System", "Modul", "getrennt"} {
			if strings.Contains(s, word) {
				t.Errorf("%q says %q", s, word)
			}
		}
	}
	if n := strings.Count(strings.Join(texts, "\n"), "passten Kasse"); n != 1 {
		t.Errorf("%d all clear", n)
	}
}

// TestReconcileHelp: the help on recording quotes the section word for
// word, as %s stands the date there.
func TestReconcileHelp(t *testing.T) {
	raw, err := os.ReadFile("../../../../docs/hilfe/de/finanzen-abstimmung-festhalten.md")
	if err != nil {
		t.Fatal(err)
	}
	help := string(raw)
	for _, want := range []string{ReconcileTitle, ReconcileIntro, ReconcileAlso, reconcileVerdicts[store.VerdictOK], reconcileVerdicts[store.VerdictNoSources],
		"Spätere Änderungen sind nicht berücksichtigt.", "Für diesen Bericht festgehalten am", "Berücksichtigt ab", "nicht geprüft (nicht erreichbar)",
		"nicht geprüft (" + ReconcileDisconnected + ")"} {
		if !strings.Contains(help, want) {
			t.Errorf("the help lacks %q", want)
		}
	}
}
