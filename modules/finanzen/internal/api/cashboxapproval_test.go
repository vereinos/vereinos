package api

import (
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestApprovalVisibleCashBox: who sees an approval of the new actions he
// did not request: bestaetigen, or einrichten and buchen together; never
// a sub cash box, whatever its accounts (F4d-viii AK 7).
func TestApprovalVisibleCashBox(t *testing.T) {
	own := scope{accounts: map[string]bool{"k": true}}
	for _, action := range []string{store.ActionOpenCashBox, store.ActionCloseCashBox} {
		a := store.Approval{Action: action, ObjectID: "k"}
		for _, tc := range []struct {
			name   string
			rights []string
			sc     scope
			want   bool
		}{
			{"bestaetigen", []string{RightRead, RightConfirm}, everyAccount, true},
			{"einrichten and buchen", []string{RightRead, RightSetup, RightBook}, everyAccount, true},
			{"buchen", []string{RightRead, RightBook}, everyAccount, false},
			{"einrichten", []string{RightRead, RightSetup}, everyAccount, false},
			{"abschliessen", []string{RightRead, RightClose}, everyAccount, false},
			{"pruefen", []string{RightRead, RightAudit}, everyAccount, false},
			{"teilkasse", []string{RightSubCash}, own, false},
			{"teilkasse with every right", []string{RightSubCash, RightConfirm, RightSetup, RightBook}, own, false},
		} {
			if got := approvalVisible(&session.Session{Sub: "sub-x", Rights: tc.rights}, tc.sc, a); got != tc.want {
				t.Errorf("%s %s: %v, want %v", action, tc.name, got, tc.want)
			}
		}
	}
}

// TestCashBoxApproval: with four eyes off both routes answer as before
// without an approval; on, each answers 202 with its approval and
// changes nothing; a second request is 409; who may not decide neither
// sees nor decides; cash_box_changed keeps a closing open; bestaetigen
// opens, einrichten with buchen closes as the requesting account
// (F4d-viii AK 2, 3, 5–7).
func TestCashBoxApproval(t *testing.T) {
	b := newSubCash(t)
	box := b.openFest("F1", 2_000, "2026-11-25").Account
	if n := b.query(`SELECT count(*) FROM approvals`); n != int64(0) {
		t.Fatalf("%v approvals with four eyes off", n)
	}
	b.count(box.ID, "2026-11-25", 2_000)
	b.fourEyes(true)

	open := map[string]any{"code": "F2", "name": "Turnier", "from_account_id": b.bank.ID, "amount_cents": 3_000, "booked_on": "2026-11-25"}
	w := b.do(b.kasse, "POST", "/api/festkassen", open)
	mustStatus(t, w, http.StatusAccepted)
	opening := decodeBody[approvalView](t, w).Approval
	if opening.Action != store.ActionOpenCashBox || opening.ObjectID != "F2" || opening.CashBox != "F2" || !opening.Mine ||
		!strings.Contains(string(opening.Payload), `"amount_cents":3000`) {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM accounts WHERE code = 'F2'`); n != int64(0) {
		t.Fatal("opened")
	}
	wantError(t, b.do(b.kasse, "POST", "/api/festkassen", open), http.StatusConflict, "approval_pending")
	wantError(t, b.do(b.kasse, "POST", "/api/festkassen", map[string]any{"code": "K1", "name": "Fest", "booked_on": "2026-11-25"}),
		http.StatusConflict, "code_exists")

	closeBody := map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"}
	w = b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", closeBody)
	mustStatus(t, w, http.StatusAccepted)
	closing := decodeBody[approvalView](t, w).Approval
	if closing.Action != store.ActionCloseCashBox || closing.ObjectID != box.ID || closing.CashBox != "F1" ||
		!strings.Contains(string(closing.Payload), `"amount_cents":2000`) {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT active FROM accounts WHERE id = ?`, box.ID); n != int64(1) {
		t.Fatal("closed")
	}
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", closeBody), http.StatusConflict, "approval_pending")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+b.cash.ID+"/close", closeBody), http.StatusConflict, "not_counted")

	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	kassenwart := b.signIn("sub-kassenwart", RightRead, RightSetup, RightBook)
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	closer := b.signIn("sub-close2", RightRead, RightClose)
	both := map[string]bool{opening.ID: true, closing.ID: true}
	visible := func(cookie *http.Cookie) map[string]bool {
		t.Helper()
		w := b.do(cookie, "GET", "/api/approvals", nil)
		mustStatus(t, w, http.StatusOK)
		out := map[string]bool{}
		for _, a := range decodeBody[approvalsView](t, w).Approvals {
			out[a.ID] = true
		}
		return out
	}
	for name, tc := range map[string]struct {
		cookie *http.Cookie
		want   map[string]bool
	}{
		"kasse":      {b.kasse, both},
		"vorstand":   {vorstand, both},
		"kassenwart": {kassenwart, both},
		"buchen":     {buchen, map[string]bool{}},
		"setup":      {setup, map[string]bool{}},
		"closer":     {closer, map[string]bool{}},
		"teil":       {b.teil, map[string]bool{}},
	} {
		if got := visible(tc.cookie); !maps.Equal(got, tc.want) {
			t.Errorf("%s sees %v", name, got)
		}
	}
	for _, a := range []store.Approval{opening, closing} {
		for _, cookie := range []*http.Cookie{buchen, setup, closer} {
			wantError(t, b.do(cookie, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
			wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
			wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
		}
		wantError(t, b.do(b.teil, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
		wantError(t, b.do(b.teil, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
		wantError(t, b.do(b.teil, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
		wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")
		wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(strings.Repeat("0", 64))), http.StatusConflict,
			"payload_mismatch")
	}

	// A new count on the day changes the check value: the closing stays
	// open; withdrawn and requested again it goes through.
	b.count(box.ID, "2026-11-25", 2_000)
	wantError(t, b.do(kassenwart, "POST", "/api/approvals/"+closing.ID+"/confirm", confirmBody(closing.PayloadSHA256)), http.StatusConflict,
		"cash_box_changed")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, closing.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/approvals/"+closing.ID+"/cancel", confirmed), http.StatusOK)
	w = b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", closeBody)
	mustStatus(t, w, http.StatusAccepted)
	closing = decodeBody[approvalView](t, w).Approval

	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+opening.ID+"/confirm", confirmBody(opening.PayloadSHA256)), http.StatusOK)
	mustStatus(t, b.do(kassenwart, "POST", "/api/approvals/"+closing.ID+"/confirm", confirmBody(closing.PayloadSHA256)), http.StatusOK)
	for q, want := range map[string]any{
		`SELECT created_by_sub FROM accounts WHERE code = 'F2'`:                                                            "sub-kasse",
		`SELECT active FROM accounts WHERE code = 'F1'`:                                                                    int64(0),
		`SELECT count(*) FROM cash_box_closings WHERE account_id = '` + box.ID + `'`:                                       int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'DEACTIVATED' AND sub = 'sub-kasse'`: int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-vorstand'`:       int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-kassenwart'`:     int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2026/chain", nil))
	if chain.State != store.ChainComplete {
		t.Fatalf("%+v", chain)
	}
	if logs := b.logs.String(); strings.Contains(logs, opening.PayloadSHA256) || strings.Contains(logs, closing.PayloadSHA256) ||
		strings.Contains(logs, "Turnier") || strings.Contains(logs, "amount_cents") || strings.Contains(logs, "count_id") {
		t.Fatalf("log: %s", logs)
	}
}

// TestCashBoxApprovalSubjects: /vos/export holds the new approvals with
// their payload, /vos/erase withdraws the open one; /vos/records names
// the new contents and the period of 1 year (F4d-viii AK 8).
func TestCashBoxApprovalSubjects(t *testing.T) {
	b := newBooks(t)
	box := b.openFest("F1", 2_000, "2026-11-25").Account
	b.count(box.ID, "2026-11-25", 2_000)
	b.fourEyes(true)
	mustStatus(t, b.do(b.kasse, "POST", "/api/festkassen", map[string]any{"code": "F2", "name": "Turnier", "booked_on": "2026-11-25"}),
		http.StatusAccepted)
	w := b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"})
	mustStatus(t, w, http.StatusAccepted)
	closing := decodeBody[approvalView](t, w).Approval

	w = b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, `"OPEN_CASH_BOX"`) || !strings.Contains(body, `"CLOSE_CASH_BOX"`) ||
		!strings.Contains(body, `"count_id"`) {
		t.Fatalf("%s", body)
	}
	mustStatus(t, b.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if n := b.query(`SELECT count(*) FROM approvals WHERE state = 'WITHDRAWN' AND requested_by_sub IS NULL`); n != int64(2) {
		t.Fatalf("%v withdrawn", n)
	}
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, closing.ID); s != "WITHDRAWN" {
		t.Fatalf("state %v", s)
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, "beim Öffnen einer Kasse") || !strings.Contains(body, "Kennung der letzten Zählung") ||
		!strings.Contains(body, "1 Jahr nach der Anfrage") {
		t.Fatalf("%s", body)
	}
}
