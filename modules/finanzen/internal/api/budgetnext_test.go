package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestBudgetNextYear: with the years 2025 and 2026 the budget of 2027 is
// drawn up, changed, adopted, supplemented and discarded before 2027 is
// opened, opened false; 2028, 2024 and every year without a fiscal year
// are year_not_found; the overview, its files, the cash report, the
// closing and booking stay closed to 2027; opening 2027 keeps the plan,
// the overview compares with it and 2028 takes a budget (AK 3, 4, 6, 7).
func TestBudgetNextYear(t *testing.T) {
	b := newBudgetBooks(t)
	if l := b.list(2026); !l.Opened {
		t.Fatalf("2026: %+v", l)
	}
	if l := b.list(2027); l.Opened || l.Year != 2027 || len(l.Budgets) != 0 {
		t.Fatalf("2027: %+v", l)
	}
	for _, year := range []int{2028, 2024, 2030} {
		target := fmt.Sprintf("/api/years/%d/budgets", year)
		wantError(t, b.do(b.kasse, "POST", target, map[string]any{}), http.StatusNotFound, "year_not_found")
		wantError(t, b.do(b.kasse, "GET", target, nil), http.StatusNotFound, "year_not_found")
	}

	v1 := b.create(b.kasse, 2027)
	if v1.Year != 2027 || v1.Version != 1 || v1.State != "DRAFT" {
		t.Fatalf("%+v", v1)
	}
	v1 = b.setLines(b.kasse, v1.ID, b.lines())
	wantError(t, b.do(b.kasse, "POST", "/api/budgets/"+v1.ID+"/adopt", adoptBody("2025-12-31", v1.LinesSHA256)), http.StatusBadRequest, "invalid")
	v1 = b.adopt(b.kasse, v1.ID, "2026-01-01", v1.LinesSHA256)
	if retain := b.query(`SELECT retain_until FROM budgets WHERE id = ?`, v1.ID); retain != "2037-12-31" {
		t.Fatalf("retain_until %v", retain)
	}
	v2 := b.create(b.kasse, 2027)
	if v2.Version != 2 || v2.LinesSHA256 != v1.LinesSHA256 {
		t.Fatalf("%+v", v2)
	}
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/budgets/"+v2.ID, nil), http.StatusNoContent)
	if l := b.list(2027); l.Opened || len(l.Budgets) != 1 || l.Current == nil || *l.Current != v1.ID {
		t.Fatalf("2027: %+v", l)
	}

	reader := b.signIn("sub-reader", RightRead)
	mustStatus(t, b.do(reader, "GET", "/api/years/2027/budgets", nil), http.StatusOK)
	wantError(t, b.do(reader, "POST", "/api/years/2027/budgets", map[string]any{}), http.StatusForbidden, "forbidden")
	teil := b.signIn("sub-teil", RightSubCash)
	wantError(t, b.do(teil, "GET", "/api/years/2027/budgets", nil), http.StatusForbidden, "forbidden")

	for _, target := range []string{"overview", "overview.csv", "overview.html", "soll-ist.csv", "report", "closing"} {
		wantError(t, b.do(b.kasse, "GET", "/api/years/2027/"+target, nil), http.StatusNotFound, "year_not_found")
	}
	acct := b.createAccount(b.kasse, bank())
	w := b.do(b.kasse, "POST", "/api/entries", map[string]any{"kind": "IN", "account_id": acct.ID, "booked_on": "2027-01-02", "text": "Spende",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": 100}}})
	if w.Code < 400 {
		t.Fatalf("booked in 2027: %d %s", w.Code, w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM entries WHERE year = 2027`); n != int64(0) {
		t.Fatalf("%v entries in 2027", n)
	}

	b.openYears(b.kasse, 2027, 2027)
	l := b.list(2027)
	if !l.Opened || len(l.Budgets) != 1 || *l.Current != v1.ID || l.Budgets[0].Version != 1 || *l.Budgets[0].AdoptedOn != "2026-01-01" ||
		l.Budgets[0].LinesSHA256 != v1.LinesSHA256 || *l.Budgets[0].AdoptedAt != *v1.AdoptedAt {
		t.Fatalf("after opening: %+v", l)
	}
	w = b.do(b.kasse, "GET", "/api/years/2027/overview", nil)
	mustStatus(t, w, http.StatusOK)
	if o := decodeBody[struct {
		Budget *store.BudgetComparison `json:"budget"`
	}](t, w); o.Budget == nil || o.Budget.BudgetID != v1.ID {
		t.Fatalf("overview budget %+v", o.Budget)
	}
	if d := b.create(b.kasse, 2028); d.Year != 2028 {
		t.Fatalf("%+v", d)
	}
}

// TestBudgetNextYearCopy: copy_from with the current version of 2026
// opens version 1 of 2027 before 2027 is opened; budget_exists and
// budget_changed as before (AK 5).
func TestBudgetNextYearCopy(t *testing.T) {
	b := newBudgetBooks(t)
	old := b.create(b.kasse, 2026)
	old = b.setLines(b.kasse, old.ID, b.lines()[:2])
	old = b.adopt(b.kasse, old.ID, "2026-01-10", old.LinesSHA256)
	cur := b.create(b.kasse, 2026)
	cur = b.setLines(b.kasse, cur.ID, b.lines())
	cur = b.adopt(b.kasse, cur.ID, "2026-03-10", cur.LinesSHA256)
	post := func(from string) *httptest.ResponseRecorder {
		return b.do(b.kasse, "POST", "/api/years/2027/budgets", map[string]any{"copy_from": from})
	}
	wantError(t, post(old.ID), http.StatusConflict, "budget_changed")
	mustStatus(t, post(cur.ID), http.StatusCreated)
	l := b.list(2027)
	if len(l.Budgets) != 1 || l.Budgets[0].Version != 1 || l.Budgets[0].LinesSHA256 != cur.LinesSHA256 || l.Opened {
		t.Fatalf("%+v", l)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE detail = 'CREATED_FROM_PREVIOUS' AND object_id = ?`, l.Budgets[0].ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	wantError(t, post(cur.ID), http.StatusConflict, "budget_exists")
}

// TestBudgetNoFiscalYear: without a fiscal year no year takes a budget.
func TestBudgetNoFiscalYear(t *testing.T) {
	e := newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1)})
	kasse := e.signIn("sub-kasse", allRights...)
	for _, year := range []int{2025, 2026, 2027} {
		target := fmt.Sprintf("/api/years/%d/budgets", year)
		wantError(t, e.do(kasse, "POST", target, map[string]any{}), http.StatusNotFound, "year_not_found")
		wantError(t, e.do(kasse, "GET", target, nil), http.StatusNotFound, "year_not_found")
	}
}

// TestBudgetNextYearExportErase: the budgets of the next year are
// exported and erased like every budget (AK 8).
func TestBudgetNextYearExportErase(t *testing.T) {
	b := newBudgetBooks(t)
	adopter := b.signIn("sub-adopter", RightRead, RightClose)
	drafter := b.signIn("sub-drafter", RightRead, RightClose)
	v1 := b.create(adopter, 2027)
	v1 = b.setLines(adopter, v1.ID, b.lines())
	b.adopt(adopter, v1.ID, "2026-11-20", v1.LinesSHA256)
	v2 := b.create(drafter, 2027)

	export := func(sub string) []store.BudgetRef {
		t.Helper()
		w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		return decodeBody[struct {
			Data store.AccountExport `json:"data"`
		}](t, w).Data.Budgets
	}
	if got := export("sub-adopter"); !slices.Equal(got, []store.BudgetRef{{ID: v1.ID, Year: 2027, Version: 1, State: "ADOPTED"}}) {
		t.Fatalf("%+v", got)
	}
	if got := export("sub-drafter"); !slices.Equal(got, []store.BudgetRef{{ID: v2.ID, Year: 2027, Version: 2, State: "DRAFT"}}) {
		t.Fatalf("%+v", got)
	}
	erase := func(sub string) []string {
		t.Helper()
		w := b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		return decodeBody[struct {
			Retained []string `json:"retained"`
		}](t, w).Retained
	}
	if r := erase("sub-drafter"); slices.Contains(r, "budgets") {
		t.Fatalf("%v", r)
	}
	if n := b.query(`SELECT count(*) FROM budgets WHERE id = ? AND created_by_sub IS NULL`, v2.ID); n != int64(1) {
		t.Fatalf("draft keeps its sub: %v", n)
	}
	if r := erase("sub-adopter"); !slices.Contains(r, "budgets") {
		t.Fatalf("%v", r)
	}
	if n := b.query(`SELECT count(*) FROM budgets WHERE id = ? AND created_by_sub = 'sub-adopter' AND adopted_by_sub = 'sub-adopter'
		AND retain_until = '2037-12-31'`, v1.ID); n != int64(1) {
		t.Fatalf("adopted version: %v", n)
	}
}
