package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestBudgetCSVRoute: without an adopted budget, also with a draft only,
// soll-ist.csv is 404 not_found; with one it is the file with its name,
// type and policy; a sub cash box alone gets 403, finanzen.lesen and an
// auditor 200. Neither the file nor the report nor the overview page
// holds the reference of the decision or a sub (F5-iii-b AK 6–8).
func TestBudgetCSVRoute(t *testing.T) {
	b := newBudgetBooks(t)
	const target = "/api/years/2026/soll-ist.csv"
	wantError(t, b.do(b.kasse, "GET", target, nil), http.StatusNotFound, "not_found")
	v1 := b.create(b.kasse, 2026)
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	wantError(t, b.do(b.kasse, "GET", target, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.kasse, "GET", "/api/years/2030/soll-ist.csv", nil), http.StatusNotFound, "year_not_found")
	b.adopt(b.kasse, v1.ID, "2026-02-01", v1.LinesSHA256)

	wantError(t, b.do(b.signIn("sub-teil", RightSubCash), "GET", target, nil), http.StatusForbidden, "forbidden")
	for _, c := range []*http.Cookie{b.kasse, b.signIn("sub-auditor", RightRead, RightAudit), b.signIn("sub-reader", RightRead)} {
		w := b.do(c, "GET", target, nil)
		mustStatus(t, w, http.StatusOK)
		h := w.Header()
		if h.Get("Content-Type") != "text/csv; charset=utf-8" || h.Get("Content-Security-Policy") != "default-src 'none'" ||
			h.Get("Content-Disposition") != `attachment; filename=soll-ist-2026.csv` {
			t.Fatalf("headers %v", h)
		}
		body := w.Body.String()
		if !strings.HasPrefix(body, "\uFEFFAbschnitt;Bereich;Schlüssel;Name;Soll Einnahmen;") ||
			!strings.Contains(body, "\r\nHaushaltsplan;;;Version 1, beschlossen am 01.02.2026 (Mitgliederversammlung);") ||
			!strings.Contains(body, ";47112,30;") {
			t.Fatalf("file %q", body)
		}
	}
	for _, target := range []string{target, "/api/years/2026/report", "/api/years/2026/overview.html"} {
		w := b.do(b.kasse, "GET", target, nil)
		mustStatus(t, w, http.StatusOK)
		for _, never := range []string{budgetRef, "Hilde", "TOP 5", "sub-kasse", "adopted_ref"} {
			if strings.Contains(w.Body.String(), never) {
				t.Errorf("%s holds %q", target, never)
			}
		}
		if target != "/api/years/2026/soll-ist.csv" && !strings.Contains(w.Body.String(), "<h2>Soll und Ist 2026</h2>") {
			t.Errorf("%s lacks the section", target)
		}
	}
}

// TestBudgetCSVFigures: the file says what the overview says: the
// planned, actual and difference of every category and area of
// budget, centgenau.
func TestBudgetCSVFigures(t *testing.T) {
	b := newOverviewBooks(t)
	bb := budgetBooks{env: b.env, kasse: b.kasse, cat: b.cat}
	d := bb.create(b.kasse, 2026)
	d = bb.setLines(b.kasse, d.ID, []map[string]any{line(b.cat.in, "IDEELL", "IN", 1_000_000), line(b.cat.out, "WGB", "OUT", 3_000)})
	bb.adopt(b.kasse, d.ID, "2026-02-01", d.LinesSHA256)
	w := b.do(b.kasse, "GET", "/api/years/2026/overview", nil)
	mustStatus(t, w, http.StatusOK)
	o := decodeBody[overviewWithBudget](t, w)
	w = b.do(b.kasse, "GET", "/api/years/2026/soll-ist.csv", nil)
	mustStatus(t, w, http.StatusOK)
	file, err := printout.BudgetCSV(store.Overview{Budget: o.Budget})
	if err != nil {
		t.Fatal(err)
	}
	if w.Body.String() != string(file) {
		t.Errorf("file\n%q\nfrom the overview\n%q", w.Body.String(), file)
	}
	for _, want := range []string{
		"Kategorie;WGB;theke;<script>alert(1)</script>;0,00;40000,00;40000,00;0,00;0,00;0,00;0,00;40000,00;40000,00;Einnahmen nicht geplant\r\n",
		"Summe;;;Gesamt;10000,00;47345,91;37345,91;30,00;6182,73;6152,73;9970,00;41163,18;31193,18;\r\n",
	} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("lacks %q in\n%s", want, w.Body.String())
		}
	}
}

// TestBudgetPrintAuditFacts: in a closed and audited year, reading the
// cash report, the overview page and soll-ist.csv writes nothing into the
// audit log; neither that nor adopting a supplement after the audit
// changes facts_sha256, the head of the chain, the audit note or
// checklist_sha256. The report then compares with the supplement and says
// it came after the audit (F5-iii-b AK 9, Prüfpunkt 1 B).
func TestBudgetPrintAuditFacts(t *testing.T) {
	cb := newClosingBooks(t)
	first := cb.signIn("sub-pruefer", RightRead, RightAudit)
	second := cb.signIn("sub-pruefer-2", RightRead, RightAudit)
	bb := budgetBooks{env: cb.env, kasse: cb.kasse, cat: cb.cat}
	v1 := bb.create(cb.kasse, 2025)
	v1 = bb.setLines(cb.kasse, v1.ID, []map[string]any{line(cb.cat.in, "IDEELL", "IN", 30_000), line(cb.cat.out, "IDEELL", "OUT", 1_000)})
	bb.adopt(cb.kasse, v1.ID, "2025-02-01", v1.LinesSHA256)
	cb.setToday("2026-01-02")
	mustStatus(t, cb.do(cb.kasse, "POST", "/api/years/2025/close", cb.closeBody(cb.checklist().ChecklistSHA256, 30_000)), http.StatusOK)
	w := cb.do(first, "POST", "/api/years/2025/audit/drafts", draftBody(cb.auditPage(first).FactsSHA256))
	mustStatus(t, w, http.StatusCreated)
	sign := "/api/audit-drafts/" + decodeBody[store.AuditDraft](t, w).ID + "/sign"
	mustStatus(t, cb.do(first, "POST", sign, map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)
	mustStatus(t, cb.do(second, "POST", sign, map[string]any{"confirm": true, "display_name": "Max Muster"}), http.StatusOK)

	state := func() []string {
		t.Helper()
		page := cb.auditPage(first)
		audit, err := json.Marshal(page.Audit)
		if err != nil {
			t.Fatal(err)
		}
		return []string{page.FactsSHA256, string(audit),
			fmt.Sprint(cb.query(`SELECT group_concat(chain_head || checklist_sha256, ';') FROM year_closings WHERE year = 2025`)),
			fmt.Sprint(cb.query(`SELECT group_concat(chain_head || snapshot_sha256 || created_at, ';') FROM audits WHERE year = 2025`))}
	}
	read := func(want ...string) {
		t.Helper()
		logged := cb.query(`SELECT count(*) FROM audit_log`)
		for _, target := range []string{"/api/years/2025/report", "/api/years/2025/overview.html", "/api/years/2025/soll-ist.csv"} {
			w := cb.do(first, "GET", target, nil)
			mustStatus(t, w, http.StatusOK)
			if target == "/api/years/2025/report" {
				for _, s := range want {
					if !strings.Contains(w.Body.String(), s) {
						t.Errorf("report lacks %q", s)
					}
				}
			}
		}
		if n := cb.query(`SELECT count(*) FROM audit_log`); n != logged {
			t.Errorf("audit log %v → %v", logged, n)
		}
	}
	before := state()
	read("Haushaltsplan Version 1, beschlossen am 01.02.2025 (Mitgliederversammlung).", "<p>Das Soll ist nicht Gegenstand der Kassenprüfung.</p>")

	cb.setToday("2026-01-05")
	v2 := bb.create(cb.kasse, 2025)
	v2 = bb.setLines(cb.kasse, v2.ID, []map[string]any{line(cb.cat.in, "IDEELL", "IN", 35_000), line(cb.cat.out, "IDEELL", "OUT", 1_000)})
	bb.adopt(cb.kasse, v2.ID, "2026-01-05", v2.LinesSHA256)
	read("Haushaltsplan Version 2, beschlossen am 05.01.2026 (Mitgliederversammlung).",
		"<p>Das Soll ist nicht Gegenstand der Kassenprüfung. Version 2 wurde nach der Kassenprüfung beschlossen.</p>")
	if after := state(); !reflect.DeepEqual(before, after) {
		t.Fatalf("audit values changed:\n%v\n%v", before, after)
	}
	w = cb.do(first, "GET", "/api/years/2025/overview", nil)
	mustStatus(t, w, http.StatusOK)
	var raw map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if got := keys(t, raw["audit"]); !reflect.DeepEqual(got, sorted("audited_on", "result")) {
		t.Errorf("audit of the overview: %v", got)
	}
	if got := keys(t, raw["budget"]); !reflect.DeepEqual(got, sorted("budget_id", "version", "adopted_on", "adopted_body", "lines", "areas", "totals")) {
		t.Errorf("budget of the overview: %v", got)
	}
}
