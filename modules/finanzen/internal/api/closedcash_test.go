package api

import (
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestReverseClosedCashBoxAPI: a reversal of either half of the return of
// a closed cash box answers 409 cash_box_closed, without and with four
// eyes, and books nothing and writes no approval (F3a-v AK 6).
func TestReverseClosedCashBoxAPI(t *testing.T) {
	b := newBooks(t)
	box := b.openFest("F1", 2_000, "2026-11-24")
	b.count(box.Account.ID, "2026-11-24", 2_000)
	w := b.do(b.kasse, "POST", "/api/accounts/"+box.Account.ID+"/close", map[string]any{"to_account_id": b.bank.ID, "day": "2026-11-24"})
	mustStatus(t, w, http.StatusOK)
	ret := decodeBody[store.CashBoxResult](t, w).Entries
	if len(ret) != 2 {
		t.Fatalf("%+v", ret)
	}
	entries := b.query(`SELECT count(*) FROM entries`)
	body := map[string]any{"booked_on": "2026-11-25", "reason": stornoReason}
	for _, on := range []bool{false, true} {
		if on {
			b.fourEyes(true)
		}
		for _, e := range ret {
			wantError(t, b.reverse(e.ID, body), http.StatusConflict, "cash_box_closed")
		}
	}
	if n := b.query(`SELECT count(*) FROM entries`); n != entries {
		t.Fatalf("%v entries, were %v", n, entries)
	}
	if n := b.query(`SELECT count(*) FROM approvals WHERE action = 'REVERSE'`); n != int64(0) {
		t.Fatalf("%v approvals", n)
	}
}
