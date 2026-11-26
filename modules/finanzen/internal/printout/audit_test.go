package printout

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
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
				strings.Repeat("ab", 32) + ", 412 Buchungen, 31 Zählungen) und die zugehörigen Belege geprüft.",
			"Die Prüfung hat folgende Feststellungen ergeben:", "<p>Beleg B1-2025-0017 fehlt.</p>", "<p>Sonst &lt;in Ordnung&gt;.</p>",
			"Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands.",
			"Umfang, Durchführung und Bericht der Kassenprüfung richten sich nach der Satzung des Vereins. Dieser Ausdruck ersetzt keine Steuer- oder Rechtsberatung.",
			"Erika &lt;Muster&gt;, bestätigt im eigenen Konto am 14.02.2026, 18:05 Uhr. Weitere Rechte im Modul beim Unterschreiben: keine.",
			"Max Beispiel, bestätigt im eigenen Konto am 15.02.2026, 10:30 Uhr. Weitere Rechte im Modul beim Unterschreiben: buchen, bestaetigen.",
			"Lücken in den Belegnummern</th><td class=\"num\">1 (davon nach Wiederherstellung: 1)", "Stornos</th><td class=\"num\">3",
			"Importierte Buchungen</th><td class=\"num\">42", "B1-2025-0003, K1-2025-0010",
			"Wiederabschlüsse</th><td class=\"num\">1", "Wiederöffnungen</th><td class=\"num\">1",
			"Übertragskorrekturen des Abschlusses im Folgejahr</th><td class=\"num\">1 (K1-2026-0007)",
			"Übertragskorrekturen am 1.1.</th><td class=\"num\">1 (K1-2025-0001)",
		}, []string{"Entwurf", "Noch keine Unterschrift"}},
		{"draft", "audit_draft.html", true, []string{"<title>Bericht der Kassenprüfung für das Geschäftsjahr 2025 – Entwurf</title>",
			`<p class="draft">Entwurf</p>`, "Erika &lt;Muster&gt;"}, []string{"Max Beispiel"}},
	} {
		page, err := Audit(auditReport(tc.draft))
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
	page, err := Audit(r)
	if err != nil || !strings.Contains(string(page), "Die Prüfung hat keine Beanstandungen ergeben.") ||
		!strings.Contains(string(page), "Die Kassenprüfung empfiehlt der Mitgliederversammlung die Entlastung des Vorstands nicht.") ||
		strings.Contains(string(page), "Feststellungen") {
		t.Fatalf("%v", err)
	}
	r.Discharge = store.DischargeNone
	page, _ = Audit(r)
	if strings.Contains(string(page), "Entlastung") {
		t.Fatal("discharge NONE has a sentence")
	}
}

// TestReportAudited: with an audit note the cash report says so instead
// of "Entwurf"; without one it stays a draft, also when closed (AK 8).
func TestReportAudited(t *testing.T) {
	o := overview(false)
	page, err := Report(o)
	if err != nil || !strings.Contains(string(page), `<p class="draft">Entwurf</p>`) || !strings.Contains(string(page), "ohne Prüfvermerk") {
		t.Fatalf("%v", err)
	}
	golden(t, "report_draft.html", string(page))
	for result, want := range map[string]string{
		store.AuditClean:    "Geprüft von der Kassenprüfung am 14.02.2026; Ergebnis: ohne Beanstandungen.",
		store.AuditFindings: "Geprüft von der Kassenprüfung am 14.02.2026; Ergebnis: mit Feststellungen (siehe Prüfbericht).",
	} {
		o.Audit = &store.OverviewAudit{AuditedOn: "2026-02-14", Result: result}
		page, err := Report(o)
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
