package api

import (
	"database/sql"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// carryReason is the reason of the correction; it must never reach a log.
const carryReason = "Anfangsbestand Zaehlfehler-7Q"

// newCarryBooks is closingBooks with 2026 open, K1 opened there with
// 30.00 by hand and counted on 2026-01-02: a correctable conflict of
// −10.00.
func newCarryBooks(t *testing.T) closingBooks {
	t.Helper()
	b := newClosingBooks(t)
	b.openYears(b.kasse, 2026, 2026)
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": 3_000}), http.StatusOK)
	b.count(b.cash.ID, "2026-01-02", 3_000)
	return b
}

// closeWith is the body of POST …/close with the corrections.
func (b closingBooks) closeWith(corrections ...map[string]any) map[string]any {
	body := b.closeBody(b.checklist().ChecklistSHA256, 30_000)
	if corrections != nil {
		body["corrections"] = corrections
	}
	return body
}

// TestCarryCorrectionAPI: preview, refusals that change nothing, the
// closing with a correction and how every view shows it (AK 2, 3, 5, 6,
// 8, 9).
func TestCarryCorrectionAPI(t *testing.T) {
	b := newCarryBooks(t)
	c := b.checklist()
	var carry store.ClosingCarry
	for _, cr := range c.Carry {
		if cr.AccountID == b.cash.ID {
			carry = cr
		}
	}
	if !carry.Conflict || !carry.Correctable || carry.DifferenceCents != -1_000 {
		t.Fatalf("%+v", carry)
	}
	good := map[string]any{"account_id": b.cash.ID, "area": "WGB", "reason": carryReason}
	for _, tc := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"without correction", b.closeWith(), 409, "checklist_failed"},
		{"without reason", b.closeWith(map[string]any{"account_id": b.cash.ID}), 400, "invalid"},
		{"empty reason", b.closeWith(map[string]any{"account_id": b.cash.ID, "reason": " "}), 400, "invalid"},
		{"long reason", b.closeWith(map[string]any{"account_id": b.cash.ID, "reason": strings.Repeat("x", 141)}), 400, "invalid"},
		{"unknown area", b.closeWith(map[string]any{"account_id": b.cash.ID, "area": "SPORT", "reason": "x"}), 400, "invalid"},
		{"account twice", b.closeWith(good, good), 400, "invalid"},
		{"no conflict", b.closeWith(good, map[string]any{"account_id": b.bank.ID, "reason": "x"}), 400, "invalid"},
		{"unknown field", b.closeWith(map[string]any{"account_id": b.cash.ID, "reason": "x", "amount_cents": 1}), 400, "invalid"},
	} {
		w := b.do(b.kasse, "POST", "/api/years/2025/close", tc.body)
		wantError(t, w, tc.status, tc.code)
		if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
			t.Fatalf("%s: closings %v", tc.name, n)
		}
	}
	closer := b.signIn("sub-teil", RightSubCash)
	wantError(t, b.do(closer, "POST", "/api/years/2025/close", b.closeWith(good)), http.StatusForbidden, "forbidden")
	wantError(t, b.do(closer, "GET", "/api/years/2025/closing", nil), http.StatusForbidden, "forbidden")

	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeWith(good))
	mustStatus(t, w, http.StatusOK)
	closing := decodeBody[store.YearClosing](t, w)
	if len(closing.CarryCorrections) != 1 || closing.CarryCorrections[0].AmountCents != -1_000 || strings.Contains(w.Body.String(), "sub-kasse") {
		t.Fatalf("%s", w.Body.String())
	}
	entryID := closing.CarryCorrections[0].EntryID
	e := b.get(entryID)
	if e.CarryCorrection == nil || e.CarryCorrection.Reason != carryReason || e.CarryCorrection.ClosedYear != 2025 ||
		e.Kind != "OUT" || e.AmountCents != 1_000 || e.BookedOn != "2026-01-01" || e.Lines[0].Area != "WGB" {
		t.Fatalf("%+v", e)
	}
	wantError(t, b.reverse(entryID, map[string]any{"booked_on": "2026-01-02", "reason": "Fehler"}), http.StatusConflict, "carry_correction")

	// A sub cash box sees the mark on its own box, and only there.
	b.core.SetRoles("festkasse")
	b.core.SetMembers("festkasse", "sub-teil")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/sub-cash", map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	w = b.do(closer, "GET", "/api/entries?"+url.Values{"account_id": {b.cash.ID}, "year": {"2026"}}.Encode(), nil)
	mustStatus(t, w, http.StatusOK)
	list := decodeBody[listView](t, w).Entries
	if !slices.ContainsFunc(list, func(e store.Entry) bool { return e.ID == entryID && e.CarryCorrection != nil }) {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(closer, "GET", "/api/entries?"+url.Values{"account_id": {b.bank.ID}, "year": {"2026"}}.Encode(), nil),
		http.StatusForbidden, "forbidden")

	o := decodeBody[overviewView](t, b.do(b.kasse, "GET", "/api/years/2026/overview", nil))
	if len(o.CarryCorrections) != 1 || o.CarryCorrections[0].DocNo != e.DocNo || o.CarryCorrections[0].AmountCents != -1_000 {
		t.Fatalf("%+v", o.CarryCorrections)
	}
	for _, target := range []string{"/api/years/2026/report", "/api/years/2026/overview.html"} {
		w := b.do(b.kasse, "GET", target, nil)
		mustStatus(t, w, http.StatusOK)
		if !strings.Contains(w.Body.String(), "Enthält eine Übertragskorrektur am 1.1.") || !strings.Contains(w.Body.String(), e.DocNo) {
			t.Errorf("%s lacks the correction", target)
		}
	}
	page := decodeBody[store.AuditPage](t, b.do(b.kasse, "GET", "/api/years/2026/audit", nil))
	if len(page.CarryCorrections) != 1 || page.CarryCorrections[0].Reason != carryReason {
		t.Fatalf("%+v", page.CarryCorrections)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'CARRY_CORRECTION' AND object_id = ?`, entryID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}

	w = b.vosCall("GET", "/vos/export?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.CarryCorrections) != 1 || exp.Data.CarryCorrections[0].Year != 2025 || strings.Contains(w.Body.String(), carryReason) {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	if erased := decodeBody[struct {
		Retained []string `json:"retained"`
	}](t, w); !slices.Contains(erased.Retained, "carry_corrections") {
		t.Fatalf("%s", w.Body.String())
	}
	logs := b.logs.String()
	for _, s := range []string{carryReason, "sub-kasse", "sub-teil", "1000", b.cash.ID, e.DocNo} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestCarryCategoryMissing: without a category cash_difference the
// closing is refused with 409 category_missing and changes nothing.
func TestCarryCategoryMissing(t *testing.T) {
	b := newCarryBooks(t)
	db, err := sql.Open("sqlite", b.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	for _, q := range []string{`DROP TRIGGER categories_fixed`, `UPDATE categories SET key = 'kassendifferenz' WHERE key = 'cash_difference'`} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeWith(map[string]any{"account_id": b.cash.ID, "reason": "x"}))
	wantError(t, w, http.StatusConflict, "category_missing")
	if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
		t.Fatalf("closings %v", n)
	}
}
