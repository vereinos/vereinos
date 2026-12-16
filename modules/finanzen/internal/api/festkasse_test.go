package api

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// openFest opens the cash box code with cents of change money from the
// bank on day as b.kasse.
func (b books) openFest(code string, cents int64, day string) store.CashBoxResult {
	b.t.Helper()
	w := b.do(b.kasse, "POST", "/api/festkassen", map[string]any{"code": code, "name": "Sommerfest", "from_account_id": b.bank.ID,
		"amount_cents": cents, "booked_on": day})
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[store.CashBoxResult](b.t, w)
}

// TestFestkasseRights: both routes need finanzen.einrichten and
// finanzen.buchen; either alone, every other right and finanzen.teilkasse
// on its own box give 403 and change nothing (AK 5).
func TestFestkasseRights(t *testing.T) {
	b := newSubCash(t)
	fest := b.openFest("F1", 2_000, "2026-11-25")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+fest.Account.ID+"/sub-cash", map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	b.count(fest.Account.ID, "2026-11-25", 2_000)
	routes := []struct {
		method, target string
		body           map[string]any
		ok             int
	}{
		{"POST", "/api/festkassen", map[string]any{"code": "F2", "name": "Turnier", "from_account_id": b.bank.ID, "amount_cents": 100, "booked_on": "2026-11-25"}, http.StatusCreated},
		{"POST", "/api/accounts/" + fest.Account.ID + "/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"}, http.StatusOK},
	}
	var others []string
	for _, r := range allRights {
		if r != RightSetup && r != RightBook {
			others = append(others, r)
		}
	}
	sessions := map[string][]string{
		"einrichten":            {RightRead, RightSetup},
		"buchen":                {RightRead, RightBook},
		"every other":           others,
		"einrichten and others": append([]string{RightSetup}, others...),
		"buchen and others":     append([]string{RightBook}, others...),
	}
	for _, rt := range routes {
		t.Run(rt.method+" "+rt.target, func(t *testing.T) {
			before := b.query(`SELECT count(*) || '/' || (SELECT count(*) FROM entries) || '/' || (SELECT count(*) FROM accounts WHERE active = 1) FROM accounts`)
			wantError(t, b.do(nil, rt.method, rt.target, rt.body), http.StatusUnauthorized, "unauthorized")
			for name, rights := range sessions {
				wantError(t, b.do(b.signIn("sub-"+name, rights...), rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
			}
			wantError(t, b.do(b.teil, rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
			wantError(t, b.do(b.signIn("sub-teil", RightSubCash, RightRead), rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
			after := b.query(`SELECT count(*) || '/' || (SELECT count(*) FROM entries) || '/' || (SELECT count(*) FROM accounts WHERE active = 1) FROM accounts`)
			if after != before {
				t.Fatalf("%v, was %v", after, before)
			}
			with := b.signIn("sub-kassenwart", RightRead, RightSetup, RightBook)
			wantError(t, b.doOrigin(with, "https://evil.example", rt.method, rt.target, rt.body), http.StatusForbidden, "forbidden")
			mustStatus(t, b.do(with, rt.method, rt.target, rt.body), rt.ok)
		})
	}
}

// TestFestkasseFlow: open, take, count and close over the API; the chain
// stays complete, the count shows the change money as a deposit, and
// the closed box refuses entries and counts (AK 2, 3).
func TestFestkasseFlow(t *testing.T) {
	b := newBooks(t)
	fest := b.openFest("F1", 5_000, "2026-11-24")
	box := fest.Account
	if box.CashMode == nil || *box.CashMode != store.CashOpenTill || len(fest.Entries) != 2 || fest.Entries[1].DocNo != "F1-2026-0001" {
		t.Fatalf("%+v", fest)
	}
	w := b.do(b.kasse, "GET", "/api/years/2026/chain", nil)
	mustStatus(t, w, http.StatusOK)
	if chain := decodeBody[store.ChainResult](t, w); chain.State != store.ChainComplete {
		t.Fatal(chain.State)
	}
	if p := b.preview(box.ID, "2026-11-24"); p.TransferInCents != 5_000 {
		t.Fatalf("%+v", p)
	}
	b.count(box.ID, "2026-11-24", 12_000)
	w = b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-24"})
	mustStatus(t, w, http.StatusOK)
	closed := decodeBody[store.CashBoxResult](t, w)
	if closed.Account.Active || len(closed.Entries) != 2 || closed.Entries[0].AmountCents != 12_000 {
		t.Fatalf("%+v", closed)
	}
	if p := b.preview(box.ID, "2026-11-25"); p.BookCents != 0 {
		t.Fatalf("%+v", p)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.income(box.ID, "2026-11-25", 100)), http.StatusConflict, "account_inactive")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/counts", b.countBody("2026-11-25", 0, 0, 0)), http.StatusConflict, "account_inactive")
}

// TestFestkasseClosingSubject: /vos/export and /vos/erase of the subject
// that closed a cash box run; the mark in cash_box_closings holds no
// personal data, so neither names it, and erase keeps it (F3a-iv AK 5).
func TestFestkasseClosingSubject(t *testing.T) {
	b := newBooks(t)
	box := b.openFest("F1", 5_000, "2026-11-24").Account
	b.count(box.ID, "2026-11-24", 12_000)
	mustStatus(t, b.do(b.kasse, "POST", "/api/accounts/"+box.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-24"}), http.StatusOK)
	if n := b.query(`SELECT count(*) FROM cash_box_closings`); n != int64(1) {
		t.Fatalf("%v marks", n)
	}
	w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), "cash_box_closing") {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	if erased := decodeBody[struct {
		Retained []string `json:"retained"`
	}](t, w); slices.Contains(erased.Retained, "cash_box_closings") || !slices.Contains(erased.Retained, "entries") {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM cash_box_closings`); n != int64(1) {
		t.Fatalf("%v marks", n)
	}
}

// TestFestkasseErrors: each refusal answers its code (AK 1, 4).
func TestFestkasseErrors(t *testing.T) {
	b := newBooks(t)
	open := map[string]any{"code": "F1", "name": "Fest", "from_account_id": b.cash.ID, "amount_cents": cashOpening + 1, "booked_on": "2026-11-25"}
	w := b.do(b.kasse, "POST", "/api/festkassen", open)
	if w.Code != http.StatusConflict || decodeBody[map[string]string](t, w)["error"] != "cash_negative" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	open["code"], open["amount_cents"] = "K1", 1
	wantError(t, b.do(b.kasse, "POST", "/api/festkassen", open), http.StatusConflict, "code_exists")
	open["extra"] = true
	wantError(t, b.do(b.kasse, "POST", "/api/festkassen", open), http.StatusBadRequest, "invalid")

	box := b.openFest("F1", 2_000, "2026-11-25").Account
	closeAt := func(to string) map[string]any { return map[string]any{"to_account_id": to, "day": "2026-11-25"} }
	target := "/api/accounts/" + box.ID + "/close"
	wantError(t, b.do(b.kasse, "POST", target, closeAt(b.bank.ID)), http.StatusConflict, "not_counted")
	b.count(box.ID, "2026-11-25", 2_000)
	wantError(t, b.do(b.kasse, "POST", target, closeAt(box.ID)), http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", target, closeAt(store.NewUUID())), http.StatusBadRequest, "invalid")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+b.bank.ID+"/close", closeAt(b.cash.ID)), http.StatusConflict, "not_cash")
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+store.NewUUID()+"/close", closeAt(b.cash.ID)), http.StatusNotFound, "not_found")
	b.book(b.transfer(b.bank.ID, box.ID, "2026-11-25", 100))
	wantError(t, b.do(b.kasse, "POST", target, closeAt(b.bank.ID)), http.StatusConflict, "count_stale")
	if p := b.preview(box.ID, "2026-11-25"); p.BookCents != 2_100 {
		t.Fatalf("changed: %+v", p)
	}

	// Closed two days after the count: a target counted in between, an
	// opening of the box in a later year.
	early := b.openFest("F3", 1_000, "2026-11-23").Account
	till := b.openFest("F4", 1_000, "2026-11-23").Account
	b.count(early.ID, "2026-11-23", 1_000)
	b.count(till.ID, "2026-11-24", 1_000)
	earlyAt := "/api/accounts/" + early.ID + "/close"
	w = b.do(b.kasse, "POST", earlyAt, map[string]any{"to_account_id": till.ID, "day": "2026-11-23"})
	if got := decodeBody[map[string]string](t, w); w.Code != http.StatusConflict || got["error"] != "target_counted" || got["day"] != "2026-11-24" {
		t.Fatalf("%d %v", w.Code, got)
	}
	b.openYears(b.kasse, 2027, 2027)
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+early.ID+"/opening/2027", map[string]any{"amount_cents": 1_000}), http.StatusOK)
	wantError(t, b.do(b.kasse, "POST", earlyAt, map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-23"}), http.StatusConflict, "count_new_year")
}

// TestCountRemindersRecords: /vos/records names count_reminders; the
// table holds no subject, so /vos/export and /vos/erase leave it out and
// alone (AK 11).
func TestCountRemindersRecords(t *testing.T) {
	b := newBooks(t)
	box := b.openFest("F1", 2_000, "2026-11-24").Account
	if err := b.store.MarkCountReminder(context.Background(), box.ID, store.ReminderTill, "2026-11-24"); err != nil {
		t.Fatal(err)
	}
	w := b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"storage":"count_reminders"`) {
		t.Fatal(w.Body.String())
	}
	for _, call := range [][2]string{{"GET", "/vos/export?subject=sub-kasse"}, {"POST", "/vos/erase?subject=sub-kasse"}} {
		w := b.vosCall(call[0], call[1])
		mustStatus(t, w, http.StatusOK)
		if strings.Contains(w.Body.String(), "count_reminders") {
			t.Fatalf("%s: %s", call[1], w.Body.String())
		}
	}
	if n := b.query(`SELECT count(*) FROM count_reminders`); n != int64(1) {
		t.Fatalf("%v rows after erase", n)
	}
}
