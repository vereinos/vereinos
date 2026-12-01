package api

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/approvalnotice"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// countDiffBody is a count of cents on day against book, with a line of
// the category both and a reason for a difference.
func (b books) countDiffBody(day string, book, cents int64) map[string]any {
	body := map[string]any{"counted_on": day, "book_cents": book, "denominations": map[string]int64{"100": cents / 100, "1": cents % 100}}
	if diff := cents - book; diff != 0 {
		body["lines"] = []map[string]any{{"area": "IDEELL", "category_id": b.cat.both, "amount_cents": max(diff, -diff)}}
		body["reason"] = "Fehlbetrag beim Wechseln"
	}
	return body
}

// postCount posts a count of cents of account on day as cookie after a
// preview.
func (b books) postCount(cookie *http.Cookie, account, day string, cents int64) *httptest.ResponseRecorder {
	b.t.Helper()
	book := b.preview(account, day).BookCents
	return b.do(cookie, "POST", "/api/accounts/"+account+"/counts", b.countDiffBody(day, book, cents))
}

// TestApprovalVisibleCountDifference: who sees a count with a difference
// he did not request: buchen or bestaetigen; a sub cash box only on its
// own accounts, which a bare approval has none of (F4d-vii AK 7).
func TestApprovalVisibleCountDifference(t *testing.T) {
	own := scope{accounts: map[string]bool{"k": true}}
	a := store.Approval{Action: store.ActionCountDifference, ObjectID: "k"}
	for _, tc := range []struct {
		name   string
		rights []string
		sc     scope
		want   bool
	}{
		{"buchen", []string{RightRead, RightBook}, everyAccount, true},
		{"bestaetigen", []string{RightRead, RightConfirm}, everyAccount, true},
		{"einrichten", []string{RightRead, RightSetup}, everyAccount, false},
		{"abschliessen", []string{RightRead, RightClose}, everyAccount, false},
		{"pruefen", []string{RightRead, RightAudit}, everyAccount, false},
		{"teilkasse without the account", []string{RightSubCash}, own, false},
	} {
		if got := approvalVisible(&session.Session{Sub: "sub-x", Rights: tc.rights}, tc.sc, a); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

// TestCountDifferenceRoutes: every way to save a count with four eyes off
// and on; only a ledger box with a difference and four eyes on is 202
// with COUNT_DIFFERENCE and saves nothing (F4d-vii AK 2, 3).
func TestCountDifferenceRoutes(t *testing.T) {
	for _, tc := range []struct {
		name    string
		till    bool
		delta   int64
		fourEye bool
		want    int
	}{
		{"ledger shortfall, off", false, -150, false, http.StatusCreated},
		{"ledger surplus, off", false, 300, false, http.StatusCreated},
		{"ledger shortfall, on", false, -150, true, http.StatusAccepted},
		{"ledger surplus, on", false, 300, true, http.StatusAccepted},
		{"ledger without difference, on", false, 0, true, http.StatusCreated},
		{"open till without takings, on", true, 0, true, http.StatusCreated},
		{"open till with takings, on", true, 2_500, true, http.StatusCreated},
	} {
		t.Run(tc.name, func(t *testing.T) {
			b := newBooks(t)
			account := b.cash.ID
			if tc.till {
				account = b.withTill().ID
			}
			b.fourEyes(tc.fourEye)
			book := b.preview(account, "2026-11-25").BookCents
			body := b.countDiffBody("2026-11-25", book, book+tc.delta)
			if tc.till {
				body = b.countBody("2026-11-25", book, book+tc.delta, tc.delta)
			}
			counts, entries := b.query(`SELECT count(*) FROM cash_counts`), b.query(`SELECT count(*) FROM entries`)
			w := b.do(b.kasse, "POST", "/api/accounts/"+account+"/counts", body)
			mustStatus(t, w, tc.want)
			if tc.want == http.StatusCreated {
				return
			}
			a := decodeBody[approvalView](t, w).Approval
			if a.Action != store.ActionCountDifference || a.ObjectID != account || a.CashBox != "K1" || !a.Mine {
				t.Fatalf("%s", w.Body.String())
			}
			if b.query(`SELECT count(*) FROM cash_counts`) != counts || b.query(`SELECT count(*) FROM entries`) != entries {
				t.Fatal("saved")
			}
			wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+account+"/counts", body), http.StatusConflict, "approval_pending")
		})
	}
}

// TestCountDifferenceApproval: the notification names the code only; the
// cash box counts as not counted; who may decide sees and decides, a sub
// cash box requests, sees and withdraws on its own box only; count_changed
// keeps the approval open; buchen confirms as the requesting account; the
// log has no payload (F4d-vii AK 3–8).
func TestCountDifferenceApproval(t *testing.T) {
	b := newSubCash(t)
	k4 := b.createAccount(b.kasse, map[string]any{"code": "K4", "name": "Jugendkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+k4.ID+"/opening/2026", map[string]any{"amount_cents": 5_000}), http.StatusOK)
	b.fourEyes(true)
	request := func(cookie *http.Cookie, account string, cents int64) store.Approval {
		t.Helper()
		w := b.postCount(cookie, account, "2026-11-25", cents)
		mustStatus(t, w, http.StatusAccepted)
		v := decodeBody[approvalView](t, w)
		if !v.Notified {
			t.Fatalf("not notified: %s", w.Body.String())
		}
		return v.Approval
	}
	k1 := request(b.kasse, b.cash.ID, cashOpening-150)
	own := request(b.teil, b.k3.ID, cashOpening+200)
	other := request(b.kasse, k4.ID, 4_000)
	if k1.Categories[b.cat.both].De != "Kategorie cash_difference" {
		t.Fatalf("%+v", k1.Categories)
	}
	var notes []string
	for _, n := range b.core.Notifications() {
		if n.Kind == approvalnotice.Kind {
			notes = append(notes, n.Text["de"])
		}
	}
	for i, code := range []string{"K1", "K3", "K4"} {
		if i >= len(notes) || notes[i] != "Eine Zählung der Kasse "+code+" mit Differenz wartet auf die Bestätigung durch eine zweite Person, "+
			"die Buchen oder Bestätigen darf. Offen bis 02.12.2026." {
			t.Fatalf("notifications %q", notes)
		}
	}
	if len(notes) != 3 {
		t.Fatalf("notifications %q", notes)
	}
	if n := b.query(`SELECT count(*) FROM cash_counts`); n != int64(0) {
		t.Fatalf("%v counts", n)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+b.cash.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-25"}),
		http.StatusConflict, "not_counted")

	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	buchen := b.signIn("sub-buchen", RightRead, RightBook)
	setup := b.signIn("sub-setup2", RightRead, RightSetup)
	closer := b.signIn("sub-close2", RightRead, RightClose)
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
	all := map[string]bool{k1.ID: true, own.ID: true, other.ID: true}
	for name, tc := range map[string]struct {
		cookie *http.Cookie
		want   map[string]bool
	}{
		"kasse":    {b.kasse, all},
		"vorstand": {vorstand, all},
		"buchen":   {buchen, all},
		"setup":    {setup, map[string]bool{}},
		"closer":   {closer, map[string]bool{}},
		"teil":     {b.teil, map[string]bool{k1.ID: true, own.ID: true}},
		"norole":   {b.norole, map[string]bool{}},
	} {
		if got := visible(tc.cookie); !maps.Equal(got, tc.want) {
			t.Errorf("%s sees %v", name, got)
		}
	}
	for _, cookie := range []*http.Cookie{setup, closer} {
		wantError(t, b.do(cookie, "GET", "/api/approvals/"+k1.ID, nil), http.StatusNotFound, "not_found")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+k1.ID+"/confirm", confirmBody(k1.PayloadSHA256)), http.StatusForbidden, "forbidden")
		wantError(t, b.do(cookie, "POST", "/api/approvals/"+k1.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	}
	// The sub cash box never confirms, declines no other's and does not
	// see one on a box of another.
	for _, a := range []store.Approval{k1, own} {
		wantError(t, b.do(b.teil, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusForbidden, "forbidden")
	}
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+k1.ID+"/cancel", confirmed), http.StatusForbidden, "forbidden")
	wantError(t, b.do(b.teil, "GET", "/api/approvals/"+other.ID, nil), http.StatusNotFound, "not_found")
	wantError(t, b.do(b.teil, "POST", "/api/approvals/"+other.ID+"/cancel", confirmed), http.StatusNotFound, "not_found")
	w := b.do(b.teil, "POST", "/api/approvals/"+own.ID+"/cancel", confirmed)
	mustStatus(t, w, http.StatusOK)
	if a := decodeBody[store.Approval](t, w); a.State != store.ApprovalWithdrawn {
		t.Fatalf("%+v", a)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/approvals/"+k1.ID+"/confirm", confirmBody(k1.PayloadSHA256)), http.StatusForbidden, "same_person")
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+k1.ID+"/confirm", confirmBody(strings.Repeat("0", 64))), http.StatusConflict,
		"payload_mismatch")

	// An entry on the day changes the balance the count was made against:
	// the approval stays open; withdrawn and requested again it goes
	// through.
	b.book(b.income(b.cash.ID, "2026-11-25", 100))
	wantError(t, b.do(vorstand, "POST", "/api/approvals/"+k1.ID+"/confirm", confirmBody(k1.PayloadSHA256)), http.StatusConflict, "count_changed")
	if s := b.query(`SELECT state FROM approvals WHERE id = ?`, k1.ID); s != "PENDING" {
		t.Fatalf("state %v", s)
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/approvals/"+k1.ID+"/cancel", confirmed), http.StatusOK)
	k1 = request(b.kasse, b.cash.ID, cashOpening)
	mustStatus(t, b.do(buchen, "POST", "/api/approvals/"+k1.ID+"/confirm", confirmBody(k1.PayloadSHA256)), http.StatusOK)
	mustStatus(t, b.do(vorstand, "POST", "/api/approvals/"+other.ID+"/cancel", confirmed), http.StatusOK)
	for q, want := range map[string]any{
		`SELECT counted_by_sub FROM cash_counts WHERE account_id = '` + b.cash.ID + `'`:                                           "sub-kasse",
		`SELECT count(*) FROM entries WHERE source = 'COUNT' AND created_by_sub = 'sub-kasse'`:                                    int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'CONFIRMED' AND sub = 'sub-buchen'`:                int64(1),
		`SELECT count(*) FROM audit_log WHERE action = 'COUNT_SAVED' AND detail = 'DIFFERENCE' AND sub = 'sub-kasse'`:             int64(1),
		`SELECT count(*) FROM approvals WHERE action = 'COUNT_DIFFERENCE' AND state = 'DECLINED' AND object_id = '` + k4.ID + `'`: int64(1),
	} {
		if got := b.query(q); got != want {
			t.Errorf("%s: %v, want %v", q, got, want)
		}
	}
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2026/chain", nil))
	if chain.State != store.ChainComplete || chain.CountsState != store.ChainComplete {
		t.Fatalf("%+v", chain)
	}
	if logs := b.logs.String(); strings.Contains(logs, k1.PayloadSHA256) || strings.Contains(logs, "Fehlbetrag") ||
		strings.Contains(logs, "denominations") || strings.Contains(logs, "diff_cents") {
		t.Fatalf("log: %s", logs)
	}
}

// TestCountDifferenceSubjects: /vos/export holds the approval with its
// count, /vos/erase withdraws the open one; /vos/records names the
// contents and who may decide (F4d-vii AK 8).
func TestCountDifferenceSubjects(t *testing.T) {
	b := newBooks(t)
	b.fourEyes(true)
	mustStatus(t, b.postCount(b.kasse, b.cash.ID, "2026-11-25", cashOpening-150), http.StatusAccepted)
	w := b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, `"COUNT_DIFFERENCE"`) || !strings.Contains(body, `denominations`) {
		t.Fatalf("%s", body)
	}
	mustStatus(t, b.vosCall("POST", "/vos/erase?subject=sub-kasse"), http.StatusOK)
	if n := b.query(`SELECT count(*) FROM approvals WHERE action = 'COUNT_DIFFERENCE' AND state = 'WITHDRAWN' AND requested_by_sub IS NULL`); n != int64(1) {
		t.Fatalf("%v withdrawn", n)
	}
	w = b.vosCall("GET", "/vos/records")
	mustStatus(t, w, http.StatusOK)
	if body := w.Body.String(); !strings.Contains(body, "bei einer Zählung mit Differenz") || !strings.Contains(body, "Stückelung") ||
		!strings.Contains(body, "Zählung mit Differenz finanzen.buchen oder finanzen.bestaetigen") {
		t.Fatalf("%s", body)
	}
}
