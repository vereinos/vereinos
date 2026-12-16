package api

import (
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

func historyRoleCases() []roleCase {
	return []roleCase{
		{"GET", "/api/charge-history", func(e *env, admin *http.Cookie) (string, any) {
			e.setupRun(admin)
			e.run(admin, "2027")
			return historyURL(anna, feeA, "2027"), nil
		}, 200},
	}
}

func historyURL(member, feeType, period string) string {
	return "/api/charge-history?" + url.Values{"member": {member}, "fee_type_id": {feeType}, "period": {period}}.Encode()
}

func (e *env) history(c *http.Cookie, member, period string) store.ChargeHistory {
	e.t.Helper()
	w := e.do(c, "GET", historyURL(member, feeA, period), nil)
	mustStatus(e.t, w, http.StatusOK)
	return decodeBody[store.ChargeHistory](e.t, w)
}

// keyWithRevisions gives Anna in 2027 revision 1 with a payment of 2000,
// its cancellation, revision 2 of 10000 and a payment of 3000 on it.
func (e *env) keyWithRevisions(kasse *http.Cookie) {
	e.t.Helper()
	e.setupRun(kasse)
	e.run(kasse, "2027")
	first := e.current(kasse, anna, "2027")
	e.pay(kasse, first.ID, 2000)
	mustStatus(e.t, e.do(kasse, "POST", "/api/charges/"+first.ID+"/correct", map[string]any{"amount_cents": 10000}), http.StatusCreated)
	mustStatus(e.t, e.do(kasse, "POST", "/api/payments", map[string]any{"charge_id": e.current(kasse, anna, "2027").ID,
		"amount_cents": 3000, "paid_on": "2027-03-01", "method": "CASH", "note": "Kasse Sommerfest"}), http.StatusCreated)
}

// TestChargeHistory: every charge of the key with its payments, the item
// as open-items has it, nothing of who booked.
func TestChargeHistory(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.keyWithRevisions(kasse)

	w := e.do(kasse, "GET", historyURL(anna, feeA, "2027"), nil)
	mustStatus(t, w, http.StatusOK)
	for _, field := range []string{"created_by_sub", "retain_until", "sub-kasse"} {
		if strings.Contains(w.Body.String(), field) {
			t.Errorf("answer holds %q: %s", field, w.Body.String())
		}
	}
	h := decodeBody[store.ChargeHistory](t, w)
	type row struct {
		revision     int
		amount       int64
		cancellation bool
		cancelled    bool
		payments     []int64
	}
	want := []row{
		{1, 12000, false, true, []int64{2000}},
		{1, -12000, true, false, nil},
		{2, 10000, false, false, []int64{3000}},
	}
	if len(h.Charges) != len(want) {
		t.Fatalf("charges %+v", h.Charges)
	}
	for i, c := range h.Charges {
		var pays []int64
		for _, p := range c.Payments {
			pays = append(pays, p.AmountCents)
		}
		got := row{c.Revision, c.AmountCents, c.CancelsChargeID != nil, c.Cancelled, pays}
		if got.revision != want[i].revision || got.amount != want[i].amount || got.cancellation != want[i].cancellation ||
			got.cancelled != want[i].cancelled || len(got.payments) != len(want[i].payments) ||
			(len(pays) == 1 && pays[0] != want[i].payments[0]) {
			t.Errorf("charge %d: %+v, want %+v", i, got, want[i])
		}
		if c.Payments == nil {
			t.Errorf("charge %d: payments null, want []", i)
		}
	}
	if n := h.Charges[2].Payments[0].Note; n == nil || *n != "Kasse Sommerfest" || h.Charges[2].Payments[0].Method != "CASH" {
		t.Errorf("payment %+v", h.Charges[2].Payments[0])
	}
	items := e.openItems(kasse, "?state=all&member="+anna+"&period=2027")
	if len(items) != 1 {
		t.Fatalf("open items %+v", items)
	}
	it, oi := h.Item, items[0]
	if it.BalanceCents != 5000 || it.BalanceCents != oi.BalanceCents || it.ChargedCents != oi.ChargedCents || it.PaidCents != oi.PaidCents ||
		it.DueOn != oi.DueOn || it.DepartmentID != oi.DepartmentID || it.CurrentChargeID == nil || *it.CurrentChargeID != *oi.CurrentChargeID ||
		*it.CurrentChargeID != h.Charges[2].ID || h.Held {
		t.Fatalf("item %+v held %v, open item %+v", it, h.Held, oi)
	}

	// Everything cancelled: no current charge, as in open-items; credit
	// of the payments.
	mustStatus(t, e.do(kasse, "POST", "/api/charges/"+h.Charges[2].ID+"/cancel", map[string]any{}), http.StatusCreated)
	h = e.history(kasse, anna, "2027")
	oi = e.openItems(kasse, "?state=all&member="+anna+"&period=2027")[0]
	if len(h.Charges) != 4 || h.Item.CurrentChargeID != nil || oi.CurrentChargeID != nil || h.Item.BalanceCents != -5000 ||
		h.Item.BalanceCents != oi.BalanceCents || h.Item.DueOn != oi.DueOn {
		t.Fatalf("all cancelled: item %+v, open item %+v", h.Item, oi)
	}

	// A held member: the page says so.
	mustStatus(t, e.vosCall("POST", "/vos/erase?subject="+anna+"&subject_kind=member"), http.StatusOK)
	if h = e.history(kasse, anna, "2027"); !h.Held {
		t.Fatal("held member not marked")
	}
}

func TestChargeHistoryInvalid(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.setupRun(kasse)
	e.run(kasse, "2027")
	full := url.Values{"member": {anna}, "fee_type_id": {feeA}, "period": {"2027"}}
	without := func(name string) string {
		q := url.Values{}
		for k, v := range full {
			if k != name {
				q[k] = v
			}
		}
		return "/api/charge-history?" + q.Encode()
	}
	with := func(name, value string) string {
		q := url.Values{}
		for k, v := range full {
			q[k] = v
		}
		q.Set(name, value)
		return "/api/charge-history?" + q.Encode()
	}
	for _, tc := range []struct {
		name, target string
		status       int
		code         string
	}{
		{"no member", without("member"), 400, "invalid"},
		{"no fee type", without("fee_type_id"), 400, "invalid"},
		{"no period", without("period"), 400, "invalid"},
		{"nothing", "/api/charge-history", 400, "invalid"},
		{"empty member", with("member", ""), 400, "invalid"},
		{"bad member", with("member", "a b"), 400, "invalid"},
		{"bad period", with("period", "2027-Q5"), 400, "invalid"},
		{"bad fee type", with("fee_type_id", "a b"), 400, "invalid"},
		{"member twice", with("member", anna) + "&member=" + ben, 400, "invalid"},
		{"unknown member", with("member", stranger), 404, "not_found"},
		{"other period", with("period", "2028"), 404, "not_found"},
		{"other fee type", with("fee_type_id", feeB), 404, "not_found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, e.do(kasse, "GET", tc.target, nil), tc.status, tc.code)
		})
	}
}

// TestChargeHistoryLogs: the history leaves no pseudonym, amount, period
// or note in the log.
func TestChargeHistoryLogs(t *testing.T) {
	e := newEnv(t)
	kasse := e.signIn("sub-kasse", allRights...)
	e.keyWithRevisions(kasse)
	e.history(kasse, anna, "2027")
	wantError(t, e.do(kasse, "GET", historyURL(ben, feeA, "2026"), nil), http.StatusNotFound, "not_found")
	logs := e.logs.String()
	if !strings.Contains(logs, `"route":"/api/charge-history"`) {
		t.Fatalf("no line of the route:\n%s", logs)
	}
	for _, secret := range []string{anna, ben, "12000", "10000", "3000", "2027", "2026", "Sommerfest", "sub-kasse"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestMeToday: today counts in the time zone of the club, here just after
// midnight in Berlin (UTC+1) while UTC still has the day before.
func TestMeToday(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 11, 22, 23, 30, 0, 0, time.UTC), "2026-11-23"},
		{time.Date(2026, 11, 22, 22, 59, 0, 0, time.UTC), "2026-11-22"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2027-01-01"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			e := newEnv(t, store.Options{Now: func() time.Time { return tc.now }, Location: berlin})
			w := e.do(e.signIn("sub-reader", RightRead), "GET", "/api/me", nil)
			mustStatus(t, w, http.StatusOK)
			if got := decodeBody[struct {
				Today string `json:"today"`
			}](t, w).Today; got != tc.want {
				t.Fatalf("today %q, want %q", got, tc.want)
			}
		})
	}
}
