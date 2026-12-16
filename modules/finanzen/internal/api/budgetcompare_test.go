package api

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// overviewWithBudget is the part of GET /api/years/{year}/overview these
// tests read of the comparison.
type overviewWithBudget struct {
	Chain struct {
		Head string `json:"head"`
	} `json:"chain"`
	Audit  *store.OverviewAudit    `json:"audit"`
	Budget *store.BudgetComparison `json:"budget"`
}

// TestOverviewBudgetUnchanged: an adopted budget adds budget to the
// overview and changes no other field of it, nor a byte of the CSV file;
// the cash report and the overview to print gain the section Soll und
// Ist and change nowhere else (F5-iii-a AK 4, F5-iii-b AK 2, 3, 7).
func TestOverviewBudgetUnchanged(t *testing.T) {
	b := newOverviewBooks(t)
	targets := []string{"/api/years/2026/report", "/api/years/2026/overview.html", "/api/years/2026/overview.csv"}
	read := func() (map[string]any, []string) {
		w := b.do(b.kasse, "GET", "/api/years/2026/overview", nil)
		mustStatus(t, w, http.StatusOK)
		var body map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		var pages []string
		for _, target := range targets {
			w := b.do(b.kasse, "GET", target, nil)
			mustStatus(t, w, http.StatusOK)
			pages = append(pages, w.Body.String())
		}
		return body, pages
	}
	before, beforePages := read()
	if v, ok := before["budget"]; !ok || v != nil {
		t.Fatalf("budget without a plan: %v", v)
	}

	bb := budgetBooks{env: b.env, kasse: b.kasse, cat: b.cat}
	d := bb.create(b.kasse, 2026)
	d = bb.setLines(b.kasse, d.ID, []map[string]any{line(b.cat.in, "IDEELL", "IN", 1_000_000), line(b.script, "WGB", "IN", 3_000_000)})
	bb.adopt(b.kasse, d.ID, "2026-02-01", d.LinesSHA256)

	after, afterPages := read()
	if after["budget"] == nil {
		t.Fatal("no budget with an adopted plan")
	}
	if got := keys(t, after["budget"]); !reflect.DeepEqual(got, sorted("budget_id", "version", "adopted_on", "adopted_body", "lines", "areas", "totals")) {
		t.Errorf("budget: %v", got)
	}
	budget := after["budget"].(map[string]any)
	if got := keys(t, budget["lines"].([]any)[0]); !reflect.DeepEqual(got, sorted("area", "category_id", "key", "name_de", "name_en",
		"planned_in_cents", "planned_out_cents", "in_cents", "out_cents", "diff_in_cents", "diff_out_cents", "planned_in", "planned_out")) {
		t.Errorf("line: %v", got)
	}
	figures := sorted("planned_in_cents", "planned_out_cents", "planned_surplus_cents", "in_cents", "out_cents", "surplus_cents",
		"diff_in_cents", "diff_out_cents", "diff_surplus_cents")
	if got := keys(t, budget["totals"]); !reflect.DeepEqual(got, figures) {
		t.Errorf("totals: %v", got)
	}
	if got := keys(t, budget["areas"].([]any)[0]); !reflect.DeepEqual(got, sorted(append([]string{"area"}, figures...)...)) {
		t.Errorf("area: %v", got)
	}
	raw, _ := json.Marshal(budget)
	for _, never := range []string{budgetRef, "sub-kasse", "adopted_ref", "created_by", "adopted_by"} {
		if strings.Contains(string(raw), never) {
			t.Errorf("budget holds %q", never)
		}
	}

	delete(before, "budget")
	delete(after, "budget")
	if !reflect.DeepEqual(before, after) {
		t.Errorf("the other fields changed:\n%v\n%v", before, after)
	}
	if beforePages[2] != afterPages[2] {
		t.Error("overview.csv differs with an adopted plan")
	}
	for i, next := range []string{"<section>\n<h2>Buchungskette</h2>", "<section>\n<h2>Kostenstellen</h2>"} {
		page := afterPages[i]
		start := strings.Index(page, "<section>\n<h2>Soll und Ist 2026</h2>")
		end := strings.Index(page, next)
		if start < 0 || end < start || page[:start]+page[end:] != beforePages[i] {
			t.Errorf("%s differs beyond the section Soll und Ist", targets[i])
		}
	}
}

// TestOverviewBudgetRights: a sub cash box alone gets 403 on the
// overview; finanzen.lesen, also as auditor without further rights, gets
// the comparison (AK 5).
func TestOverviewBudgetRights(t *testing.T) {
	b := newBudgetBooks(t)
	v1 := b.create(b.kasse, 2026)
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	b.adopt(b.kasse, v1.ID, "2026-02-01", v1.LinesSHA256)
	wantError(t, b.do(b.signIn("sub-teil", RightSubCash), "GET", "/api/years/2026/overview", nil), http.StatusForbidden, "forbidden")
	for _, c := range []*http.Cookie{b.signIn("sub-auditor", RightRead, RightAudit), b.signIn("sub-reader", RightRead)} {
		w := b.do(c, "GET", "/api/years/2026/overview", nil)
		mustStatus(t, w, http.StatusOK)
		if o := decodeBody[overviewWithBudget](t, w); o.Budget == nil || o.Budget.BudgetID != v1.ID || len(o.Budget.Lines) != 4 {
			t.Fatalf("%+v", o.Budget)
		}
	}
}

// TestOverviewBudgetAuditFacts: reading the overview of an audited year
// with an adopted budget changes neither facts_sha256 of the audit page,
// nor the head of the chain or the audit note, and writes nothing into
// the audit log (AK 6).
func TestOverviewBudgetAuditFacts(t *testing.T) {
	cb := newClosingBooks(t)
	first := cb.signIn("sub-pruefer", RightRead, RightAudit)
	second := cb.signIn("sub-pruefer-2", RightRead, RightAudit)
	bb := budgetBooks{env: cb.env, kasse: cb.kasse, cat: cb.cat}
	v1 := bb.create(cb.kasse, 2025)
	v1 = bb.setLines(cb.kasse, v1.ID, []map[string]any{line(cb.cat.in, "IDEELL", "IN", 30_000), line(cb.cat.out, "IDEELL", "OUT", 1_000)})
	bb.adopt(cb.kasse, v1.ID, "2025-02-01", v1.LinesSHA256)
	cb.setToday("2026-01-02")
	mustStatus(t, cb.do(cb.kasse, "POST", "/api/years/2025/close", cb.closeBody(cb.checklist().ChecklistSHA256, 30_000)), http.StatusOK)
	facts := cb.auditPage(first).FactsSHA256
	w := cb.do(first, "POST", "/api/years/2025/audit/drafts", draftBody(facts))
	mustStatus(t, w, http.StatusCreated)
	sign := "/api/audit-drafts/" + decodeBody[store.AuditDraft](t, w).ID + "/sign"
	mustStatus(t, cb.do(first, "POST", sign, map[string]any{"confirm": true, "display_name": "Erika Muster"}), http.StatusOK)
	mustStatus(t, cb.do(second, "POST", sign, map[string]any{"confirm": true, "display_name": "Max Muster"}), http.StatusOK)

	page := cb.auditPage(first)
	logged := cb.query(`SELECT count(*) FROM audit_log`)
	var views []overviewWithBudget
	for range 2 {
		w := cb.do(first, "GET", "/api/years/2025/overview", nil)
		mustStatus(t, w, http.StatusOK)
		views = append(views, decodeBody[overviewWithBudget](t, w))
	}
	if views[0].Budget == nil || views[0].Budget.BudgetID != v1.ID || views[0].Audit == nil || !reflect.DeepEqual(views[0], views[1]) {
		t.Fatalf("%+v", views)
	}
	if now := cb.auditPage(first); now.FactsSHA256 != page.FactsSHA256 || now.FactsSHA256 != facts || !reflect.DeepEqual(now.Audit, page.Audit) {
		t.Fatalf("facts %s → %s, audit %+v → %+v", page.FactsSHA256, now.FactsSHA256, page.Audit, now.Audit)
	}
	if n := cb.query(`SELECT count(*) FROM audit_log`); n != logged {
		t.Fatalf("audit log %v → %v", logged, n)
	}
}
