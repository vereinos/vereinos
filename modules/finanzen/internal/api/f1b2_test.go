package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestLateShown: GET /api/entries shows late (AK 2).
func TestLateShown(t *testing.T) {
	b := newBooks(t)
	b.book(b.income(b.bank.ID, "2026-11-14", 100))
	b.book(b.income(b.bank.ID, "2026-11-15", 100))
	w := b.do(b.kasse, "GET", "/api/entries?account_id="+b.bank.ID+"&year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	list := decodeBody[listView](t, w).Entries
	if len(list) != 2 || !list[0].Late || list[1].Late || !strings.Contains(w.Body.String(), `"late":true`) {
		t.Fatalf("%s", w.Body.String())
	}
}

// TestCashNegativeAPI: 409 cash_negative names the first day; the
// opening balance of a booked account is locked (AK 3, Nachtrag).
func TestCashNegativeAPI(t *testing.T) {
	b := newBooks(t)
	out := map[string]any{"kind": "OUT", "account_id": b.cash.ID, "booked_on": "2026-03-12", "text": "Einkauf",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": cashOpening}}}
	b.book(out)
	out["booked_on"], out["lines"] = "2026-03-11", []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": 1}}
	w := b.do(b.kasse, "POST", "/api/entries", out)
	if w.Code != http.StatusConflict || strings.TrimSpace(w.Body.String()) != `{"day":"2026-03-12","error":"cash_negative"}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusConflict, "opening_locked")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2026", map[string]any{"amount_cents": -500}), http.StatusOK)
	b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-03-13", 100))
	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2026", map[string]any{"amount_cents": 1}), http.StatusConflict, "opening_locked")
}

// restoreBooks is newBooks on a database with a restore marker.
func restoreBooks(t *testing.T) (books, string) {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	b := books{env: e, kasse: e.signIn("sub-kasse", allRights...)}
	e.openYears(b.kasse, 2026, 2026)
	b.cash = e.createAccount(b.kasse, map[string]any{"code": "K1", "name": "Barkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	b.bank = e.createAccount(b.kasse, map[string]any{"code": "B1", "name": "Girokonto", "kind": "BANK"})
	b.cat = e.seedCatalog(b.kasse)
	return b, marker
}

// TestRestoreLock: with a marker newer than restore_ack, and with a
// broken one, booking, reversing and booking a draft answer 409
// restore_unconfirmed, saving a draft 201; without a marker nothing is
// locked (AK 5).
func TestRestoreLock(t *testing.T) {
	b, marker := restoreBooks(t)
	first := b.book(b.income(b.bank.ID, "2026-11-20", 100))[0]
	for _, content := range []string{"2026-11-24T03:00:00Z\n", "kaputt"} {
		if err := os.WriteFile(marker, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		w := b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"text": "Miete"}})
		mustStatus(t, w, http.StatusCreated)
		draft := decodeBody[store.Draft](t, w)
		wantError(t, b.do(b.kasse, "POST", "/api/entries", b.income(b.bank.ID, "2026-11-21", 100)), http.StatusConflict, "restore_unconfirmed")
		wantError(t, b.reverse(first.ID, map[string]any{"booked_on": "2026-11-21", "reason": "Doppelt"}), http.StatusConflict, "restore_unconfirmed")
		body := b.income(b.bank.ID, "2026-11-21", 100)
		body["draft_id"] = draft.ID
		wantError(t, b.do(b.kasse, "POST", "/api/entries", body), http.StatusConflict, "restore_unconfirmed")
		st := decodeBody[store.RestoreStatus](t, b.do(b.kasse, "GET", "/api/restore", nil))
		if !st.Locked {
			t.Fatalf("%q: %+v", content, st)
		}
	}
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	b.book(b.income(b.bank.ID, "2026-11-21", 100))
}

// TestRestoreAck: the table of refusals, then the confirmation writes
// floors, restore_ack and one RESTORE_ACK; the next entry takes the
// floor and the gap is after_restore (AK 6).
func TestRestoreAck(t *testing.T) {
	b, marker := restoreBooks(t)
	b.book(b.income(b.bank.ID, "2026-11-20", 100))
	const at = "2026-11-24T03:00:00Z"
	if err := os.WriteFile(marker, []byte(at), 0o600); err != nil {
		t.Fatal(err)
	}
	w := b.do(b.kasse, "GET", "/api/restore", nil)
	mustStatus(t, w, http.StatusOK)
	st := decodeBody[store.RestoreStatus](t, w)
	if !st.Locked || st.RestoredAt == nil || *st.RestoredAt != at || st.AcknowledgedAt != nil || len(st.NextNumbers) != 2 ||
		st.NextNumbers[0] != (store.NextNumber{AccountID: b.bank.ID, Code: "B1", Year: 2026, Next: 2}) {
		t.Fatalf("%s", w.Body.String())
	}
	pair := func(account string, next int) map[string]any {
		return map[string]any{"account_id": account, "year": 2026, "next": next}
	}
	good := []map[string]any{pair(b.bank.ID, 7), pair(b.cash.ID, 1)}
	booker := b.signIn("sub-booker", RightRead, RightBook)
	for _, tc := range []struct {
		name   string
		cookie *http.Cookie
		body   map[string]any
		status int
		code   string
	}{
		{"missing pair", b.kasse, map[string]any{"restored_at": at, "confirm": true, "next_numbers": good[:1]}, 400, "invalid"},
		{"extra pair", b.kasse, map[string]any{"restored_at": at, "confirm": true, "next_numbers": append(good[:2:2], map[string]any{"account_id": b.bank.ID, "year": 2025, "next": 1})}, 400, "invalid"},
		{"next below", b.kasse, map[string]any{"restored_at": at, "confirm": true, "next_numbers": []map[string]any{pair(b.bank.ID, 1), good[1]}}, 400, "invalid"},
		{"wrong restored_at", b.kasse, map[string]any{"restored_at": "2026-11-23T03:00:00Z", "confirm": true, "next_numbers": good}, 400, "invalid"},
		{"without confirm", b.kasse, map[string]any{"restored_at": at, "next_numbers": good}, 400, "unconfirmed"},
		{"unknown field", b.kasse, map[string]any{"restored_at": at, "confirm": true, "next_numbers": good, "force": true}, 400, "invalid"},
		{"only finanzen.buchen", booker, map[string]any{"restored_at": at, "confirm": true, "next_numbers": good}, 403, "forbidden"},
	} {
		w := b.do(tc.cookie, "POST", "/api/restore/ack", tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"error":"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	if n := b.query(`SELECT count(*) FROM number_floors`); n != int64(0) {
		t.Fatalf("floors %v", n)
	}
	w = b.do(b.kasse, "POST", "/api/restore/ack", map[string]any{"restored_at": at, "confirm": true, "next_numbers": good})
	mustStatus(t, w, http.StatusOK)
	st = decodeBody[store.RestoreStatus](t, w)
	if st.Locked || st.AcknowledgedAt == nil {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, b.do(b.kasse, "POST", "/api/restore/ack", map[string]any{"restored_at": at, "confirm": true, "next_numbers": good}),
		http.StatusConflict, "restore_not_pending")
	if n := b.query(`SELECT count(*) FROM number_floors WHERE set_by_sub = 'sub-kasse'`); n != int64(2) {
		t.Fatalf("floors %v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'RESTORE_ACK'`); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	if got := b.book(b.income(b.bank.ID, "2026-11-25", 100))[0]; got.DocNo != "B1-2026-0007" {
		t.Fatalf("%+v", got)
	}
	w = b.do(b.kasse, "GET", "/api/years/2026/chain", nil)
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"state":"complete"`) || !strings.Contains(w.Body.String(), `"from":2,"to":6,"after_restore":true`) {
		t.Fatalf("%s", w.Body.String())
	}
}

// TestDrafts: drafts with finanzen.buchen, not with finanzen.lesen; form
// checks, limits, periods and booking from a draft (AK 7, 8).
func TestDrafts(t *testing.T) {
	b := newBooks(t)
	reader := b.signIn("sub-reader", RightRead)
	payload := map[string]any{"kind": "IN", "text": "Miete Vereinsheim Hilde Muster"}
	w := b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": payload})
	mustStatus(t, w, http.StatusCreated)
	d := decodeBody[store.Draft](t, w)
	if d.ExpiresOn != "2026-12-05" || d.Reminder {
		t.Fatalf("%s", w.Body.String())
	}
	for _, tc := range []struct {
		name, method, target string
		body                 any
	}{
		{"create", "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": payload}},
		{"list", "GET", "/api/drafts", nil},
		{"read", "GET", "/api/drafts/" + d.ID, nil},
		{"update", "PUT", "/api/drafts/" + d.ID, map[string]any{"account_id": b.bank.ID, "payload": payload}},
		{"delete", "DELETE", "/api/drafts/" + d.ID, nil},
	} {
		wantError(t, b.do(reader, tc.method, tc.target, tc.body), http.StatusForbidden, "forbidden")
	}
	for _, tc := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"unknown field in payload", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"text": "x", "note": "y"}}, 400, "invalid"},
		{"unknown field in a line", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"lines": []map[string]any{{"vat": 19}}}}, 400, "invalid"},
		{"draft_id in payload", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"draft_id": d.ID}}, 400, "invalid"},
		{"payload not an object", map[string]any{"account_id": b.bank.ID, "payload": []int{1}}, 400, "invalid"},
		{"without payload", map[string]any{"account_id": b.bank.ID}, 400, "invalid"},
		{"without account", map[string]any{"payload": payload}, 400, "invalid"},
		{"unknown account", map[string]any{"account_id": "99999999-9999-4999-8999-999999999999", "payload": payload}, 422, "unknown_account"},
	} {
		w := b.do(b.kasse, "POST", "/api/drafts", tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"error":"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	// An incomplete draft is fine.
	mustStatus(t, b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.cash.ID, "payload": map[string]any{}}), http.StatusCreated)

	b.setToday("2026-11-28")
	w = b.do(b.kasse, "PUT", "/api/drafts/"+d.ID, map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"text": "Miete"}})
	mustStatus(t, w, http.StatusOK)
	if u := decodeBody[store.Draft](t, w); u.ExpiresOn != "2026-12-05" || !u.Reminder || string(u.Payload) != `{"text":"Miete"}` {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(b.kasse, "GET", "/api/drafts", nil)
	mustStatus(t, w, http.StatusOK)
	if list := decodeBody[draftsView](t, w).Drafts; len(list) != 1 || list[0].ID != d.ID {
		t.Fatalf("cash draft of another day listed: %s", w.Body.String())
	}

	// Booking from the draft: a failed booking keeps it, a good one
	// deletes it.
	bad := b.income(b.bank.ID, "2026-11-29", 100)
	bad["draft_id"] = d.ID
	wantError(t, b.do(b.kasse, "POST", "/api/entries", bad), http.StatusBadRequest, "invalid")
	mustStatus(t, b.do(b.kasse, "GET", "/api/drafts/"+d.ID, nil), http.StatusOK)
	good := b.income(b.bank.ID, "2026-11-28", 100)
	good["draft_id"] = d.ID
	if got := b.book(good); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	wantError(t, b.do(b.kasse, "GET", "/api/drafts/"+d.ID, nil), http.StatusNotFound, "draft_not_found")
	wantError(t, b.do(b.kasse, "POST", "/api/entries", good), http.StatusNotFound, "draft_not_found")

	// Day 11 of a bank draft: gone for every route.
	w = b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": payload})
	mustStatus(t, w, http.StatusCreated)
	old := decodeBody[store.Draft](t, w)
	if old.ExpiresOn != "2026-12-08" {
		t.Fatalf("%+v", old)
	}
	b.setToday("2026-12-08")
	mustStatus(t, b.do(b.kasse, "GET", "/api/drafts/"+old.ID, nil), http.StatusOK)
	b.setToday("2026-12-09")
	good["draft_id"], good["booked_on"] = old.ID, "2026-12-09"
	for i, w := range []*http.Response{
		b.do(b.kasse, "GET", "/api/drafts/"+old.ID, nil).Result(),
		b.do(b.kasse, "PUT", "/api/drafts/"+old.ID, map[string]any{"account_id": b.bank.ID, "payload": payload}).Result(),
		b.do(b.kasse, "DELETE", "/api/drafts/"+old.ID, nil).Result(),
		b.do(b.kasse, "POST", "/api/entries", good).Result(),
	} {
		if w.StatusCode != http.StatusNotFound {
			t.Errorf("route %d: %d", i, w.StatusCode)
		}
	}

	w = b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": payload})
	mustStatus(t, w, http.StatusCreated)
	mustStatus(t, b.do(b.kasse, "DELETE", "/api/drafts/"+decodeBody[store.Draft](t, w).ID, nil), http.StatusNoContent)
	for range store.MaxDrafts {
		if _, err := b.store.CreateDraft(context.Background(), b.bank.ID, json.RawMessage(`{}`), "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	wantError(t, b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": payload}), http.StatusConflict, "too_many_drafts")
}

// TestF1b2Subjects: export names drafts and floors, erase deletes the
// drafts, clears set_by_sub and keeps entries; the logs hold no text,
// amount, document number or hash (AK 11).
func TestF1b2Subjects(t *testing.T) {
	b, marker := restoreBooks(t)
	entry := b.book(b.income(b.bank.ID, "2026-11-20", 4242))[0]
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/restore/ack", map[string]any{"restored_at": "2026-11-24T03:00:00Z", "confirm": true,
		"next_numbers": []map[string]any{{"account_id": b.bank.ID, "year": 2026, "next": 2}, {"account_id": b.cash.ID, "year": 2026, "next": 1}}}), http.StatusOK)
	w := b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"text": "Hilde Muster Rückzahlung"}})
	mustStatus(t, w, http.StatusCreated)
	draft := decodeBody[store.Draft](t, w)
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.income(b.cash.ID, "2026-11-25", 0)), http.StatusBadRequest, "invalid")

	w = b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	d := decodeBody[exportDoc[store.AccountExport]](t, w).Data
	if len(d.Drafts) != 1 || d.Drafts[0].ID != draft.ID || len(d.NumberFloorsSet) != 2 || strings.Contains(w.Body.String(), "Hilde") {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"retained":["audit_log","entries"]`) {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM drafts`); n != int64(0) {
		t.Fatalf("drafts %v", n)
	}
	if n := b.query(`SELECT count(*) FROM number_floors WHERE set_by_sub IS NOT NULL`); n != int64(0) {
		t.Fatalf("floors %v", n)
	}
	if n := b.query(`SELECT count(*) FROM entries WHERE created_by_sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("entries %v", n)
	}
	logs := b.logs.String()
	for _, secret := range []string{"Hilde", "Spende Sommerfest", "4242", entry.DocNo, entry.Hash, entry.PrevHash, "sub-kasse"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}
