package api

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/approvalnotice"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// accountState is everything a change of an account could touch, without
// the approvals: accounts, roles, opening balances and entries.
func (b subCashBooks) accountState() string {
	b.t.Helper()
	return fmt.Sprint(b.query(`SELECT group_concat(r, '|') FROM (
			SELECT concat_ws(',', code, name, cash_mode, default_area, iban_last4, active) AS r FROM accounts
			UNION ALL SELECT concat_ws(',', account_id, role_id) FROM sub_cash_roles
			UNION ALL SELECT concat_ws(',', account_id, year, amount_cents, source) FROM opening_balances
			UNION ALL SELECT concat_ws(',', id, account_id) FROM entries ORDER BY 1)`))
}

// accountWrite is one writing route on accounts.
type accountWrite struct {
	name   string
	method string
	target func(b subCashBooks) string
	body   map[string]any
	prep   func(b subCashBooks)
	// ok is the status without four eyes (and with it for a free change).
	ok int
	// action is the approval with four eyes on; "" for a free change.
	action string
	// field is the field of an ACCOUNT_CHANGE.
	field string
	// none: the request changes nothing, with four eyes or without.
	none bool
	// mixed: with four eyes on 400 invalid, nothing changed.
	mixed bool
}

// deactivated readies the account of id as inactive, before four eyes is
// switched on.
func deactivated(id func(b subCashBooks) string) func(b subCashBooks) {
	return func(b subCashBooks) {
		mustStatus(b.t, b.do(b.kasse, "PATCH", "/api/accounts/"+id(b), map[string]any{"active": false}), http.StatusOK)
	}
}

func accountWrites() []accountWrite {
	path := func(id func(b subCashBooks) string, rest string) func(b subCashBooks) string {
		return func(b subCashBooks) string { return "/api/accounts/" + id(b) + rest }
	}
	cash := func(b subCashBooks) string { return b.cash.ID }
	bank := func(b subCashBooks) string { return b.bank.ID }
	k3 := func(b subCashBooks) string { return b.k3.ID }
	accounts := func(subCashBooks) string { return "/api/accounts" }
	return []accountWrite{
		{name: "create bank", method: "POST", target: accounts, body: map[string]any{"code": "B2", "name": "Tagesgeld", "kind": "BANK"},
			ok: http.StatusCreated, action: store.ActionAccountChange, field: store.FieldCreate},
		{name: "create cash ledger", method: "POST", target: accounts, body: map[string]any{"code": "K4", "name": "Kasse", "kind": "CASH", "cash_mode": "LEDGER"},
			ok: http.StatusCreated, action: store.ActionAccountChange, field: store.FieldCreate},
		{name: "create open till", method: "POST", target: accounts, body: map[string]any{"code": "K4", "name": "Kasse", "kind": "CASH", "cash_mode": "OPEN_TILL"},
			ok: http.StatusCreated, action: store.ActionAccountChange, field: store.FieldCreate},
		{name: "deactivate cash", method: "PATCH", target: path(cash, ""), body: map[string]any{"active": false},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldActive},
		{name: "deactivate bank", method: "PATCH", target: path(bank, ""), body: map[string]any{"active": false},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldActive},
		{name: "deactivate with the same name", method: "PATCH", target: path(cash, ""), body: map[string]any{"active": false, "name": "Barkasse"},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldActive},
		{name: "cash mode", method: "PATCH", target: path(cash, ""), body: map[string]any{"cash_mode": "OPEN_TILL"},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldCashMode},
		{name: "cash mode and name", method: "PATCH", target: path(cash, ""), body: map[string]any{"cash_mode": "OPEN_TILL", "name": "Handkasse"},
			ok: http.StatusOK, mixed: true},
		{name: "deactivate and area", method: "PATCH", target: path(bank, ""), body: map[string]any{"active": false, "default_area": "VV"},
			ok: http.StatusOK, mixed: true},
		{name: "sub cash", method: "PUT", target: path(cash, "/sub-cash"), body: map[string]any{"role_ids": []string{"kassenwart"}},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldSubCash},
		{name: "sub cash removed", method: "PUT", target: path(k3, "/sub-cash"), body: map[string]any{"role_ids": []string{}},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldSubCash},
		{name: "opening new", method: "PUT", target: path(bank, "/opening/2026"), body: map[string]any{"amount_cents": 5_000},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldOpening},
		{name: "opening changed", method: "PUT", target: path(k3, "/opening/2026"), body: map[string]any{"amount_cents": 7_000},
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldOpening},
		{name: "open a cash box", method: "POST", target: func(subCashBooks) string { return "/api/festkassen" },
			body: map[string]any{"code": "F1", "name": "Fest", "booked_on": "2026-11-25"}, ok: http.StatusCreated, action: store.ActionOpenCashBox},
		{name: "close a cash box", method: "POST", target: path(k3, "/close"), body: map[string]any{"day": "2026-11-25"},
			prep: func(b subCashBooks) { b.count(b.k3.ID, "2026-11-25", cashOpening) }, ok: http.StatusOK, action: store.ActionCloseCashBox},
		{name: "name", method: "PATCH", target: path(cash, ""), body: map[string]any{"name": "Handkasse"}, ok: http.StatusOK},
		{name: "default area", method: "PATCH", target: path(cash, ""), body: map[string]any{"default_area": "WGB"}, ok: http.StatusOK},
		{name: "iban digits", method: "PATCH", target: path(bank, ""), body: map[string]any{"iban_last4": "1234"}, ok: http.StatusOK},
		{name: "cash mode unchanged and name", method: "PATCH", target: path(cash, ""), body: map[string]any{"cash_mode": "LEDGER", "name": "Handkasse"},
			ok: http.StatusOK},
		{name: "reactivate open till", method: "PATCH", target: path(k3, ""), body: map[string]any{"active": true}, prep: deactivated(k3),
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldActive},
		{name: "reactivate bank", method: "PATCH", target: path(bank, ""), body: map[string]any{"active": true}, prep: deactivated(bank),
			ok: http.StatusOK, action: store.ActionAccountChange, field: store.FieldActive},
		{name: "reactivate and cash mode", method: "PATCH", target: path(cash, ""), body: map[string]any{"active": true, "cash_mode": "OPEN_TILL"},
			prep: deactivated(cash), ok: http.StatusOK, mixed: true},
		{name: "reactivate and name", method: "PATCH", target: path(k3, ""), body: map[string]any{"active": true, "name": "Kiosk neu"},
			prep: deactivated(k3), ok: http.StatusOK, mixed: true},
		{name: "inactive on an inactive account", method: "PATCH", target: path(k3, ""), body: map[string]any{"active": false},
			prep: deactivated(k3), ok: http.StatusOK, none: true},
		{name: "active on an active account", method: "PATCH", target: path(cash, ""), body: map[string]any{"active": true}, ok: http.StatusOK, none: true},
		{name: "sub cash unchanged", method: "PUT", target: path(cash, "/sub-cash"), body: map[string]any{"role_ids": []string{"festkasse"}},
			ok: http.StatusOK, none: true},
		{name: "opening unchanged", method: "PUT", target: path(cash, "/opening/2026"), body: map[string]any{"amount_cents": cashOpening},
			ok: http.StatusOK, none: true},
	}
}

// TestAccountWritesFourEyes: every writing route on accounts, with every
// field. With four eyes on (read in the same transaction as the change) a
// change of the table of F4d-vi answers 202 with its approval and has no
// effect, a free change takes effect at once, a mixed patch is 400; with
// four eyes off every route answers as before and no approval is written
// (F4d-vi AK 2–7, the gap of the security review of F4d-viii).
func TestAccountWritesFourEyes(t *testing.T) {
	for _, on := range []bool{true, false} {
		for _, tc := range accountWrites() {
			name := fmt.Sprintf("four eyes %v/%s", on, tc.name)
			b := newSubCash(t)
			body := maps.Clone(tc.body)
			if tc.name == "close a cash box" {
				body["to_account_id"] = b.bank.ID
			}
			if tc.prep != nil {
				tc.prep(b)
			}
			if on {
				b.fourEyes(true)
			}
			approvals := b.query(`SELECT count(*) FROM approvals`)
			before := b.accountState()
			w := b.do(b.kasse, tc.method, tc.target(b), body)
			after := b.accountState()
			newApprovals := b.query(`SELECT count(*) FROM approvals`).(int64) - approvals.(int64)
			switch {
			case on && tc.mixed:
				if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"invalid"`) || after != before || newApprovals != 0 {
					t.Errorf("%s: %d %s, changed %v", name, w.Code, w.Body.String(), after != before)
				}
			case on && tc.action != "":
				if w.Code != http.StatusAccepted || after != before || newApprovals != 1 {
					t.Errorf("%s: %d %s, changed %v, %d approvals", name, w.Code, w.Body.String(), after != before, newApprovals)
					continue
				}
				a := decodeBody[approvalView](t, w).Approval
				if field, _ := a.AccountChange(); a.Action != tc.action || field != tc.field || !a.Mine {
					t.Errorf("%s: %+v", name, a)
				}
			default:
				if w.Code != tc.ok || (after == before) != tc.none || newApprovals != 0 {
					t.Errorf("%s: %d %s, changed %v, %d approvals", name, w.Code, w.Body.String(), after != before, newApprovals)
				}
			}
		}
	}
}

// TestReactivateClosedCashBox: the way of the security review of F4d-vi
// round 1. A cash box closed with an approval is not reactivated by one
// person: PATCH active true answers 202 with an ACCOUNT_CHANGE of ACTIVE,
// the box stays inactive and a transfer to it stays refused; only the
// confirmation of a second person reactivates it, with its cash mode.
func TestReactivateClosedCashBox(t *testing.T) {
	b := newSubCash(t)
	box := b.openFest("F1", 2_000, "2026-11-25").Account
	b.count(box.ID, "2026-11-25", 2_000)
	b.fourEyes(true)
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	w := b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"})
	mustStatus(t, w, http.StatusAccepted)
	closing := decodeBody[approvalView](t, w).Approval
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+closing.ID+"/confirm", confirmBody(closing.PayloadSHA256)), http.StatusOK)

	w = b.do(b.kasse, "PATCH", "/api/accounts/"+box.ID, map[string]any{"active": true})
	mustStatus(t, w, http.StatusAccepted)
	a := decodeBody[approvalView](t, w).Approval
	if field, id := a.AccountChange(); a.Action != store.ActionAccountChange || a.ObjectID != "F1" || field != store.FieldActive || id != box.ID ||
		!strings.Contains(string(a.Payload), `"before":false,"after":true`) {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT active FROM accounts WHERE id = ?`, box.ID); n != int64(0) {
		t.Fatal("reactivated")
	}
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.transfer(b.bank.ID, box.ID, "2026-11-25", 500)), http.StatusConflict, "account_inactive")
	wantError(t, b.do(b.kasse, "PATCH", "/api/accounts/"+box.ID, map[string]any{"active": true}), http.StatusConflict, "approval_pending")
	wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")

	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusOK)
	for q, want := range map[string]any{
		`SELECT active FROM accounts WHERE id = '` + box.ID + `'`:                                                          int64(1),
		`SELECT cash_mode FROM accounts WHERE id = '` + box.ID + `'`:                                                       "OPEN_TILL",
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'REACTIVATED' AND sub = 'sub-kasse'`: int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
}

// TestApprovalVisibleAccountChange: who sees an ACCOUNT_CHANGE he did not
// request: bestaetigen or einrichten; never a sub cash box, whatever its
// accounts (F4d-vi AK 8).
func TestApprovalVisibleAccountChange(t *testing.T) {
	own := scope{accounts: map[string]bool{"k": true}}
	a := store.Approval{Action: store.ActionAccountChange, ObjectID: "K1"}
	for _, tc := range []struct {
		name   string
		rights []string
		sc     scope
		want   bool
	}{
		{"bestaetigen", []string{RightRead, RightConfirm}, everyAccount, true},
		{"einrichten", []string{RightRead, RightSetup}, everyAccount, true},
		{"buchen", []string{RightRead, RightBook}, everyAccount, false},
		{"abschliessen", []string{RightRead, RightClose}, everyAccount, false},
		{"pruefen", []string{RightRead, RightAudit}, everyAccount, false},
		{"teilkasse", []string{RightSubCash}, own, false},
		{"teilkasse with every right", []string{RightSubCash, RightConfirm, RightSetup, RightBook}, own, false},
	} {
		if got := approvalVisible(&session.Session{Sub: "sub-x", Rights: tc.rights}, tc.sc, a); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestAccountChangeApproval: requests of each field, a second request of
// the account is 409; who may not decide neither sees nor decides; a
// sub cash box sees none; account_changed keeps a deactivation open;
// bestaetigen and einrichten confirm as the requesting account; a
// confirmed SUB_CASH tells notify_role; the notification of an approval
// names the code only, the log no payload (F4d-vi AK 3–9).
func TestAccountChangeApproval(t *testing.T) {
	b := newSubCash(t)
	b.core.SetRoles("festkasse", "kassenwart", "vorstand", "jugend")
	b.fourEyes(true)
	notes := func() []string {
		var out []string
		for _, n := range b.core.Notifications() {
			if n.Kind == approvalnotice.Kind {
				out = append(out, n.Text["de"])
			}
		}
		return out
	}
	request := func(method, target string, body map[string]any) store.Approval {
		t.Helper()
		w := b.do(b.kasse, method, target, body)
		mustStatus(t, w, http.StatusAccepted)
		v := decodeBody[approvalView](t, w)
		if !v.Notified {
			t.Fatalf("not notified: %s", w.Body.String())
		}
		return v.Approval
	}
	create := request("POST", "/api/accounts", map[string]any{"code": "B2", "name": "Tagesgeld Hilde", "kind": "BANK", "iban_last4": "4711"})
	wantError(t, b.do(b.kasse, "POST", "/api/accounts", map[string]any{"code": "B2", "name": "Anders", "kind": "BANK"}), http.StatusConflict, "approval_pending")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts", map[string]any{"code": "K1", "name": "Doppelt", "kind": "BANK"}), http.StatusConflict, "code_exists")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts", map[string]any{"code": "x", "name": "Klein", "kind": "BANK"}), http.StatusBadRequest, "invalid")
	deactivate := request("PATCH", "/api/accounts/"+b.cash.ID, map[string]any{"active": false})
	if !strings.Contains(string(deactivate.Payload), fmt.Sprintf(`"balance_cents":%d`, cashOpening)) {
		t.Fatalf("%s", deactivate.Payload)
	}
	wantError(t, b.do(b.kasse, "PATCH", "/api/accounts/"+b.cash.ID, map[string]any{"cash_mode": "OPEN_TILL"}), http.StatusConflict, "approval_pending")
	roles := request("PUT", "/api/accounts/"+b.k3.ID+"/sub-cash", map[string]any{"role_ids": []string{"jugend", "festkasse"}})
	if !strings.Contains(string(roles.Payload), `"after":[{"role_id":"festkasse","name":"Rolle festkasse"},{"role_id":"jugend","name":"Rolle jugend"}]`) {
		t.Fatalf("%s", roles.Payload)
	}
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/sub-cash", map[string]any{"role_ids": []string{"unbekannt"}}),
		http.StatusUnprocessableEntity, "unknown_role")
	opening := request("PUT", "/api/accounts/"+b.bank.ID+"/opening/2026", map[string]any{"amount_cents": 123_456})
	b.book(b.income(b.cash.ID, "2026-11-20", 100))
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusConflict, "opening_locked")

	all := []store.Approval{create, deactivate, roles, opening}
	for i, text := range notes() {
		code := all[i].ObjectID
		if text != "Eine Änderung am Konto "+code+" wartet auf die Bestätigung durch eine zweite Person, die Bestätigen oder Einrichten darf. Offen bis 02.12.2026." {
			t.Errorf("notification %d: %s", i, text)
		}
	}
	if n := len(notes()); n != len(all) {
		t.Fatalf("%d notifications", n)
	}

	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	closer := b.signIn("sub-close2", RightRead, RightClose)
	ids := map[string]bool{}
	for _, a := range all {
		ids[a.ID] = true
	}
	for name, tc := range map[string]struct {
		cookie *http.Cookie
		want   map[string]bool
	}{
		"kasse":    {b.kasse, ids},
		"vorstand": {vorstand, ids},
		"setup":    {setup, ids},
		"buchen":   {buchen, map[string]bool{}},
		"closer":   {closer, map[string]bool{}},
		"teil":     {b.teil, map[string]bool{}},
	} {
		w := b.do(tc.cookie, "GET", "/api/approvals", nil)
		mustStatus(t, w, http.StatusOK)
		got := map[string]bool{}
		for _, a := range decodeBody[approvalsView](t, w).Approvals {
			got[a.ID] = true
		}
		if !maps.Equal(got, tc.want) {
			t.Errorf("%s sees %v", name, got)
		}
	}
	for _, a := range all {
		for _, cookie := range []*http.Cookie{buchen, closer} {
			wantError(t, b.do(cookie, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
			wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
			wantError(t, b.do(cookie, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
		}
		wantError(t, b.do(b.teil, "GET", "/api/approvals/"+a.ID, nil), http.StatusNotFound, "not_found")
		wantError(t, b.do(b.teil, "POST", "/api/approvals/"+a.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
		wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "same_person")
		wantError(t, b.do(vorstand, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(strings.Repeat("0", 64))), http.StatusConflict,
			"payload_mismatch")
	}

	// The entry above changed the balance: the deactivation stays open.
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+deactivate.ID+"/confirm", confirmBody(deactivate.PayloadSHA256)), http.StatusConflict,
		"account_changed")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, deactivate.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+deactivate.ID+"/cancel", confirmed), http.StatusOK)

	before := len(b.core.Notifications())
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+create.ID+"/confirm", confirmBody(create.PayloadSHA256)), http.StatusOK)
	mustStatus(t, b.do(setup, "POST", "/api/approvals/"+roles.ID+"/confirm", confirmBody(roles.PayloadSHA256)), http.StatusOK)
	mustStatus(t, b.do(setup, "POST", "/api/approvals/"+opening.ID+"/confirm", confirmBody(opening.PayloadSHA256)), http.StatusOK)
	scope := b.core.Notifications()[before:]
	if len(scope) != 1 || scope[0].Kind != ScopeKind || !strings.Contains(scope[0].Text["de"], "„Festkasse“") {
		t.Fatalf("%+v", scope)
	}
	for q, want := range map[string]any{
		`SELECT created_by_sub FROM accounts WHERE code = 'B2'`:                                                                  "sub-kasse",
		`SELECT group_concat(role_id) FROM (SELECT role_id FROM sub_cash_roles WHERE account_id = '` + b.k3.ID + `' ORDER BY 1)`: "festkasse,jugend",
		`SELECT set_by_sub FROM opening_balances WHERE account_id = '` + b.bank.ID + `' AND amount_cents = 123456`:               "sub-kasse",
		`SELECT count(*) FROM audit_log WHERE action = 'SCOPE_CHANGED' AND object_id = '` + b.k3.ID + `' AND sub = 'sub-kasse'`:  int64(2),
		`SELECT active FROM accounts WHERE id = '` + b.cash.ID + `'`:                                                             int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	if logs := b.logs.String(); strings.Contains(logs, "Tagesgeld") || strings.Contains(logs, "Rolle jugend") || strings.Contains(logs, "123456") ||
		strings.Contains(logs, "balance_cents") || strings.Contains(logs, create.PayloadSHA256) {
		t.Fatalf("log: %s", logs)
	}
	for _, text := range notes() {
		if strings.Contains(text, "Tagesgeld") || strings.Contains(text, "jugend") || strings.Contains(text, "sub-") {
			t.Fatalf("notification %s", text)
		}
	}
}

// TestAccountChangeSubjects: /vos/export holds an ACCOUNT_CHANGE with its
// payload, /vos/erase withdraws it; /vos/records names the new contents
// (F4d-vi AK 9).
func TestAccountChangeSubjects(t *testing.T) {
	b := newSubCash(t)
	b.fourEyes(true)
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/sub-cash", map[string]any{"role_ids": []string{"vorstand"}}), http.StatusAccepted)
	w := b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, `"ACCOUNT_CHANGE"`) || !strings.Contains(body, `SUB_CASH`) {
		t.Fatalf("%s", body)
	}
	mustStatus(t, b.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if n := b.query(`SELECT count(*) FROM approvals WHERE action = 'ACCOUNT_CHANGE' AND state = 'WITHDRAWN' AND requested_by_sub IS NULL`); n != int64(1) {
		t.Fatalf("%v withdrawn", n)
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, "bei einer Kontoänderung") || !strings.Contains(body, "Name der Funktionen im Kern") ||
		!strings.Contains(body, "Kontoänderung finanzen.bestaetigen oder finanzen.einrichten") {
		t.Fatalf("%s", body)
	}
}
