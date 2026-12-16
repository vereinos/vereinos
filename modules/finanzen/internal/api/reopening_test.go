package api

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// reason is the reason of the requests in these tests; it must never
// reach a log.
const reason = "Beleg von Hilde Muster fehlt"

// closed closes 2025 as kasse and returns the closing.
func (b closingBooks) closed() store.YearClosing {
	b.t.Helper()
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(b.checklist().ChecklistSHA256, 30_000))
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.YearClosing](b.t, w)
}

func reopenBody(closingID string) map[string]any {
	return map[string]any{"confirm": true, "reason": reason, "closing_id": closingID}
}

// request requests to reopen 2025 as cookie and returns the request.
func (b closingBooks) request(cookie *http.Cookie, closingID string) store.Reopening {
	b.t.Helper()
	w := b.do(cookie, "POST", "/api/years/2025/reopenings", reopenBody(closingID))
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[store.Reopening](b.t, w)
}

var confirmed = map[string]any{"confirm": true}

// TestReopenRoutes: request, its refusals, the closing view with
// reopenings, mine and reopen_blocked, confirmation by another account
// with bestaetigen only; then the year books, reverses, counts and takes
// drafts again and closes a second time (AK 2, 3, 4, 7, 10).
func TestReopenRoutes(t *testing.T) {
	b := newClosingBooks(t)
	closing := b.closed()
	for _, tc := range []struct {
		name   string
		target string
		body   any
		status int
		code   string
	}{
		{"empty reason", "/api/years/2025/reopenings", map[string]any{"confirm": true, "reason": " ", "closing_id": closing.ID}, 400, "invalid"},
		{"reason too long", "/api/years/2025/reopenings", map[string]any{"confirm": true, "reason": strings.Repeat("x", 141), "closing_id": closing.ID}, 400, "invalid"},
		{"without reason", "/api/years/2025/reopenings", map[string]any{"confirm": true, "closing_id": closing.ID}, 400, "invalid"},
		{"without closing", "/api/years/2025/reopenings", map[string]any{"confirm": true, "reason": reason}, 400, "invalid"},
		{"without confirm", "/api/years/2025/reopenings", map[string]any{"reason": reason, "closing_id": closing.ID}, 400, "unconfirmed"},
		{"open year", "/api/years/2026/reopenings", reopenBody(closing.ID), 409, "year_open"},
		{"no year", "/api/years/2030/reopenings", reopenBody(closing.ID), 404, "year_not_found"},
		{"other closing", "/api/years/2025/reopenings", reopenBody(store.NewUUID()), 409, "closing_changed"},
	} {
		w := b.do(b.kasse, "POST", tc.target, tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
	}
	if err := os.WriteFile(b.marker, []byte("2026-01-02T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/reopenings", reopenBody(closing.ID)), http.StatusConflict, "restore_unconfirmed")
	if err := os.WriteFile(b.marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if n := b.query(`SELECT count(*) FROM year_reopenings`); n != int64(0) {
		t.Fatalf("%v requests", n)
	}

	r := b.request(b.kasse, closing.ID)
	if r.State != store.ReopenPending || r.Reason != reason || !r.Mine || r.ExpiresAt <= r.RequestedAt {
		t.Fatalf("%+v", r)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/reopenings", reopenBody(closing.ID)), http.StatusConflict, "reopening_pending")

	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	for cookie, mine := range map[*http.Cookie]bool{b.kasse: true, vorstand: false} {
		w := b.do(cookie, "GET", "/api/years/2025/closing", nil)
		mustStatus(t, w, http.StatusOK)
		c := decodeBody[store.YearChecklist](t, w)
		if len(c.Reopenings) != 1 || c.Reopenings[0].Mine != mine || c.ReopenBlocked == nil || *c.ReopenBlocked != store.BlockedPending {
			t.Fatalf("%s", w.Body.String())
		}
		if strings.Contains(w.Body.String(), "sub-") {
			t.Fatalf("sub in %s", w.Body.String())
		}
	}

	// The same person, even with both rights.
	wantError(t, b.do(b.kasse, "POST", "/api/reopenings/"+r.ID+"/confirm", confirmed), http.StatusForbidden, "same_person")
	wantError(t, b.do(vorstand, "POST", "/api/reopenings/"+r.ID+"/confirm", map[string]any{}), http.StatusBadRequest, "unconfirmed")
	wantError(t, b.do(vorstand, "POST", "/api/reopenings/"+store.NewUUID()+"/confirm", confirmed), http.StatusNotFound, "not_found")
	if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "CLOSED" {
		t.Fatalf("state %v", s)
	}
	w := b.do(vorstand, "POST", "/api/reopenings/"+r.ID+"/confirm", confirmed)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.Reopening](t, w); got.State != store.ReopenConfirmed || got.Mine {
		t.Fatalf("%+v", got)
	}
	if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "OPEN" {
		t.Fatalf("state %v", s)
	}
	wantError(t, b.do(vorstand, "POST", "/api/reopenings/"+r.ID+"/confirm", confirmed), http.StatusConflict, "reopening_closed")
	wantError(t, b.do(b.kasse, "POST", "/api/reopenings/"+r.ID+"/cancel", confirmed), http.StatusConflict, "reopening_closed")
	if c := b.checklist(); c.ReopenBlocked == nil || *c.ReopenBlocked != store.BlockedYearOpen {
		t.Fatalf("%v", c.ReopenBlocked)
	}
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusConflict, "opening_carried")

	// The year works again.
	mustStatus(t, b.reverse(b.entry.ID, map[string]any{"booked_on": "2025-12-30", "reason": "Doppelt"}), http.StatusCreated)
	b.book(b.income(b.bank.ID, "2025-12-30", 500))
	b.count(b.cash.ID, "2025-12-31", 4_000)
	w = b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"booked_on": "2025-12-30"}})
	mustStatus(t, w, http.StatusCreated)
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/drafts/"+decodeBody[store.Draft](t, w).ID, nil), http.StatusNoContent)

	b.setToday("2026-01-03")
	w = b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(b.checklist().ChecklistSHA256, 10_500))
	mustStatus(t, w, http.StatusOK)
	if n := b.query(`SELECT count(*) FROM year_closings WHERE year = 2025`); n != int64(2) {
		t.Fatalf("%v closings", n)
	}
	if v := b.query(`SELECT amount_cents FROM opening_balances WHERE account_id = ? AND year = 2026`, b.bank.ID); v != int64(10_500) {
		t.Fatalf("carried %v", v)
	}
}

// TestReopenCancelRoutes: the requesting account withdraws, another with
// abschliessen declines; without abschliessen or bestaetigen 403 (AK 6).
func TestReopenCancelRoutes(t *testing.T) {
	b := newClosingBooks(t)
	closing := b.closed()
	other := b.signIn("sub-kasse2", RightRead, RightClose)
	for _, tc := range []struct {
		cookie *http.Cookie
		state  string
	}{
		{b.kasse, store.ReopenWithdrawn},
		{other, store.ReopenDeclined},
	} {
		r := b.request(b.kasse, closing.ID)
		for _, rights := range [][]string{{RightRead}, {RightRead, RightBook, RightSetup, RightAudit}, {RightSubCash}} {
			wantError(t, b.do(b.signIn("sub-"+strings.Join(rights, "-"), rights...), "POST", "/api/reopenings/"+r.ID+"/cancel", confirmed),
				http.StatusForbidden, "forbidden")
		}
		w := b.do(tc.cookie, "POST", "/api/reopenings/"+r.ID+"/cancel", confirmed)
		mustStatus(t, w, http.StatusOK)
		if got := decodeBody[store.Reopening](t, w); got.State != tc.state {
			t.Fatalf("%+v", got)
		}
	}
	if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "CLOSED" {
		t.Fatalf("state %v", s)
	}
}

// TestReopenExpired: after 7 days the confirmation answers 409 expired,
// the request is EXPIRED and a new one is possible (AK 4).
func TestReopenExpired(t *testing.T) {
	b := newClosingBooks(t)
	closing := b.closed()
	r := b.request(b.kasse, closing.ID)
	b.setToday("2026-01-09")
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	wantError(t, b.do(vorstand, "POST", "/api/reopenings/"+r.ID+"/confirm", confirmed), http.StatusConflict, "expired")
	if s := b.query(`SELECT state FROM year_reopenings WHERE id = ?`, r.ID); s != "EXPIRED" {
		t.Fatalf("%v", s)
	}
	if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "CLOSED" {
		t.Fatalf("state %v", s)
	}
	b.request(b.kasse, closing.ID)
}

// TestReopenRights: requesting only with abschliessen, confirming and
// cancelling with abschliessen or bestaetigen; teilkasse nowhere (AK 9).
func TestReopenRights(t *testing.T) {
	b := newClosingBooks(t)
	closing := b.closed()
	r := b.request(b.kasse, closing.ID)
	for _, tc := range []struct {
		rights           []string
		request, decides bool
	}{
		{[]string{RightRead}, false, false},
		{[]string{RightRead, RightConfirm}, false, true},
		{[]string{RightRead, RightBook}, false, false},
		{[]string{RightRead, RightSetup}, false, false},
		{[]string{RightRead, RightAudit}, false, false},
		{[]string{RightBook, RightSetup, RightAudit}, false, false},
		{[]string{RightClose}, true, true},
		{[]string{RightConfirm}, false, true},
		{[]string{RightSubCash}, false, false},
	} {
		cookie := b.signIn("sub-"+strings.Join(tc.rights, "-"), tc.rights...)
		// An invalid body: a right that passes gets 400, none 403.
		for target, ok := range map[string]bool{
			"/api/years/2025/reopenings":           tc.request,
			"/api/reopenings/" + r.ID + "/confirm": tc.decides,
			"/api/reopenings/" + r.ID + "/cancel":  tc.decides,
		} {
			w := b.do(cookie, "POST", target, map[string]any{"confirm": true, "unknown": 1})
			if want := map[bool]int{true: http.StatusBadRequest, false: http.StatusForbidden}[ok]; w.Code != want {
				t.Errorf("%v %s: %d, want %d", tc.rights, target, w.Code, want)
			}
		}
	}
	if s := b.query(`SELECT state FROM year_reopenings WHERE id = ?`, r.ID); s != "PENDING" {
		t.Fatalf("%v", s)
	}
}

// TestReopenSubjectAndLogs: export lists requests and decisions, erase
// names a confirmed request in retained and withdraws an open one;
// records names the record; no log holds the reason or a sub (AK 11, 12).
func TestReopenSubjectAndLogs(t *testing.T) {
	b := newClosingBooks(t)
	closing := b.closed()
	vorstand := b.signIn("sub-vorstand", RightRead, RightConfirm)
	declined := b.request(b.kasse, closing.ID)
	mustStatus(t, b.do(vorstand, "POST", "/api/reopenings/"+declined.ID+"/cancel", confirmed), http.StatusOK)
	r := b.request(b.kasse, closing.ID)
	mustStatus(t, b.do(vorstand, "POST", "/api/reopenings/"+r.ID+"/confirm", confirmed), http.StatusOK)

	w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.ReopenRequests) != 2 || exp.Data.ReopenRequests[0].Reason != reason {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("GET", "/vos/export?"+url.Values{"subject": {"sub-vorstand"}}.Encode())
	exp = decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.ReopenDecisions) != 2 || strings.Contains(w.Body.String(), reason) {
		t.Fatalf("%s", w.Body.String())
	}
	for _, sub := range []string{"sub-kasse", "sub-vorstand"} {
		w = b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {sub}}.Encode())
		mustStatus(t, w, http.StatusOK)
		erased := decodeBody[struct {
			Retained []string `json:"retained"`
		}](t, w)
		if !slices.Contains(erased.Retained, recordYearReopenings) {
			t.Fatalf("%s: %s", sub, w.Body.String())
		}
	}
	if n := b.query(`SELECT count(*) FROM year_reopenings WHERE requested_by_sub IS NOT NULL AND state <> 'CONFIRMED'`); n != int64(0) {
		t.Fatalf("%v", n)
	}
	w = b.vosCall("GET", "/vos/records")
	if !strings.Contains(w.Body.String(), `"id":"year_reopenings"`) {
		t.Fatal("records lack year_reopenings")
	}
	logs := b.logs.String()
	for _, secret := range []string{reason, "Hilde", "sub-kasse", "sub-vorstand", "30000"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE object_id LIKE '%Hilde%' OR detail LIKE '%Hilde%'`); n != int64(0) {
		t.Fatal("reason in audit_log")
	}
}

// TestReopenErrors: every error of reopening has its status and code.
func TestReopenErrors(t *testing.T) {
	s := newServer(Config{})
	for err, want := range map[error]struct {
		status int
		code   string
	}{
		store.ErrSamePerson:         {403, "same_person"},
		store.ErrYearOpen:           {409, "year_open"},
		store.ErrAudited:            {409, "audited"},
		store.ErrNextYearClosed:     {409, "next_year_closed"},
		store.ErrReopeningPending:   {409, "reopening_pending"},
		store.ErrClosingChanged:     {409, "closing_changed"},
		store.ErrReopeningClosed:    {409, "reopening_closed"},
		store.ErrExpired:            {409, "expired"},
		store.ErrRestoreUnconfirmed: {409, "restore_unconfirmed"},
	} {
		w := httptest.NewRecorder()
		s.fail(w, httptest.NewRequest("POST", "/api/x", nil), err)
		wantError(t, w, want.status, want.code)
	}
}
