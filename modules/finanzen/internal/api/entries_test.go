package api

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// exec runs SQL beside the store.
func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(q, args...); err != nil {
		e.t.Fatal(err)
	}
}

// catalog are categories and cost centres created through the API of
// F1a-ii.
type catalog struct {
	in, out, both, inactive, cc, ccInactive string
}

func (e *env) seedCatalog(cookie *http.Cookie) catalog {
	e.t.Helper()
	create := func(target string, body map[string]any) string {
		w := e.do(cookie, "POST", target, body)
		mustStatus(e.t, w, http.StatusCreated)
		return decodeBody[struct {
			ID string `json:"id"`
		}](e.t, w).ID
	}
	category := func(key, dir string) string {
		return create("/api/categories", map[string]any{"key": key, "name_de": "Kategorie " + key, "direction": dir, "default_area": "IDEELL"})
	}
	c := catalog{in: category("donations", "IN"), out: category("insurance", "OUT"), both: category("cash_difference", "BOTH"),
		inactive: category("bar_sales", "IN"), cc: create("/api/cost-centers", map[string]any{"name": "Sommerfest"}),
		ccInactive: create("/api/cost-centers", map[string]any{"name": "Vereinsheim"})}
	e.setActive(cookie, "/api/categories/"+c.inactive, false)
	e.setActive(cookie, "/api/cost-centers/"+c.ccInactive, false)
	return c
}

// setActive patches active of the category or cost centre at target.
func (e *env) setActive(cookie *http.Cookie, target string, active bool) {
	e.t.Helper()
	mustStatus(e.t, e.do(cookie, "PATCH", target, map[string]any{"active": active}), http.StatusOK)
}

// cashOpening is the opening balance of the cash box of newBooks.
const cashOpening = 10_000_000

// books is a set-up for booking: year 2026 open, the cash box K1 and the
// bank account B1, the catalog and a session with every right.
type books struct {
	*env
	kasse      *http.Cookie
	cash, bank store.Account
	cat        catalog
}

func newBooks(t *testing.T) books {
	t.Helper()
	e := newEnv(t, "2026-11-25")
	b := books{env: e, kasse: e.signIn("sub-kasse", allRights...)}
	e.openYears(b.kasse, 2026, 2026)
	b.cash = e.createAccount(b.kasse, map[string]any{"code": "K1", "name": "Barkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	b.bank = e.createAccount(b.kasse, map[string]any{"code": "B1", "name": "Girokonto", "kind": "BANK"})
	// Enough cash for every expense of these tests: the cash box never
	// ends a day below 0 (F1b-ii).
	mustStatus(t, e.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2026", map[string]any{"amount_cents": cashOpening}), http.StatusOK)
	b.cat = e.seedCatalog(b.kasse)
	return b
}

// income is the body of an income on account with one line of cents.
func (b books) income(account, day string, cents int64) map[string]any {
	return map[string]any{"kind": "IN", "account_id": account, "booked_on": day, "text": "Spende Sommerfest",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": cents}}}
}

func (b books) transfer(from, to, day string, cents int64) map[string]any {
	return map[string]any{"kind": "TRANSFER", "account_id": from, "to_account_id": to, "booked_on": day, "text": "Bareinzahlung", "amount_cents": cents}
}

// book posts body and returns the entries of the answer 201.
func (b books) book(body map[string]any) []store.Entry {
	b.t.Helper()
	w := b.do(b.kasse, "POST", "/api/entries", body)
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[entriesView](b.t, w).Entries
}

func (b books) reverse(id string, body map[string]any) *httptest.ResponseRecorder {
	b.t.Helper()
	return b.do(b.kasse, "POST", "/api/entries/"+id+"/reverse", body)
}

func (b books) get(id string) store.Entry {
	b.t.Helper()
	w := b.do(b.kasse, "GET", "/api/entries/"+id, nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.Entry](b.t, w)
}

// TestBookIncome: an income with two lines gets K1-2026-0001, the sum of
// its lines and retain_until 2036-12-31 (AK 2).
func TestBookIncome(t *testing.T) {
	b := newBooks(t)
	got := b.book(map[string]any{"kind": "IN", "account_id": b.cash.ID, "booked_on": "2026-11-25", "text": "  Kuchenverkauf  ",
		"lines": []map[string]any{
			{"area": "WGB", "category_id": b.cat.in, "amount_cents": 10050},
			{"area": "IDEELL", "category_id": b.cat.both, "cost_center_id": b.cat.cc, "amount_cents": 2500},
		}})
	if len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	e := got[0]
	if e.DocNo != "K1-2026-0001" || e.Number != 1 || e.AmountCents != 12550 || e.RetainUntil != "2036-12-31" || e.Kind != "IN" ||
		e.Text != "Kuchenverkauf" || e.Source != "MANUAL" || e.ImportID != nil || e.ReversedByID != nil || len(e.Lines) != 2 ||
		!reflect.DeepEqual(e.Lines[1], store.Line{LineNo: 2, Area: "IDEELL", CategoryID: b.cat.both, CostCenterID: &b.cat.cc, AmountCents: 2500}) || len(e.Hash) != 64 {
		t.Fatalf("%+v", e)
	}
	if again := b.get(e.ID); again.Hash != e.Hash || again.DocNo != e.DocNo || len(again.Lines) != 2 {
		t.Fatalf("%+v", again)
	}
	out := b.book(map[string]any{"kind": "OUT", "account_id": b.cash.ID, "booked_on": "2026-11-24", "text": "Versicherung",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": 700}}})
	if out[0].DocNo != "K1-2026-0002" || out[0].Kind != "OUT" {
		t.Fatalf("%+v", out[0])
	}
	if n := b.query(`SELECT created_by_sub FROM entries WHERE id = ?`, e.ID); n != "sub-kasse" {
		t.Fatalf("created_by_sub %v", n)
	}
	wantError(t, b.do(b.kasse, "GET", "/api/entries/"+store.NewUUID(), nil), http.StatusNotFound, "not_found")
}

// TestBookRules: every rule of a booking, each with its code; nothing is
// written (AK 2).
func TestBookRules(t *testing.T) {
	b := newBooks(t)
	inactive := b.createAccount(b.kasse, map[string]any{"code": "X", "name": "Alt", "kind": "BANK"})
	mustStatus(t, b.do(b.kasse, "PATCH", "/api/accounts/"+inactive.ID, map[string]any{"active": false}), http.StatusOK)
	line := func(m map[string]any) []map[string]any {
		l := map[string]any{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": 100}
		for k, v := range m {
			if v == nil {
				delete(l, k)
			} else {
				l[k] = v
			}
		}
		return []map[string]any{l}
	}
	with := func(m map[string]any) map[string]any {
		body := b.income(b.cash.ID, "2026-11-25", 100)
		for k, v := range m {
			if v == nil {
				delete(body, k)
			} else {
				body[k] = v
			}
		}
		return body
	}
	many := make([]map[string]any, 21)
	for i := range many {
		many[i] = line(nil)[0]
	}
	for _, tc := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"no lines", with(map[string]any{"lines": []map[string]any{}}), 400, "invalid"},
		{"lines null", with(map[string]any{"lines": nil}), 400, "invalid"},
		{"21 lines", with(map[string]any{"lines": many}), 400, "invalid"},
		{"area missing", with(map[string]any{"lines": line(map[string]any{"area": nil})}), 400, "invalid"},
		{"area invalid", with(map[string]any{"lines": line(map[string]any{"area": "SPORT"})}), 400, "invalid"},
		{"category missing", with(map[string]any{"lines": line(map[string]any{"category_id": nil})}), 400, "invalid"},
		{"amount 0", with(map[string]any{"lines": line(map[string]any{"amount_cents": 0})}), 400, "invalid"},
		{"amount negative", with(map[string]any{"lines": line(map[string]any{"amount_cents": -5})}), 400, "invalid"},
		{"amount too large", with(map[string]any{"lines": line(map[string]any{"amount_cents": store.MaxEntryCents + 1})}), 400, "invalid"},
		{"sum too large", with(map[string]any{"lines": []map[string]any{line(map[string]any{"amount_cents": store.MaxEntryCents})[0], line(nil)[0]}}), 400, "invalid"},
		{"amount_cents on an income", with(map[string]any{"amount_cents": 100}), 400, "invalid"},
		{"to_account_id on an income", with(map[string]any{"to_account_id": b.bank.ID}), 400, "invalid"},
		{"text empty", with(map[string]any{"text": "   "}), 400, "invalid"},
		{"text too long", with(map[string]any{"text": strings.Repeat("ä", 141)}), 400, "invalid"},
		{"text with control", with(map[string]any{"text": "a\nb"}), 400, "invalid"},
		{"text with format", with(map[string]any{"text": "a‮b"}), 400, "invalid"},
		{"date in the future", with(map[string]any{"booked_on": "2026-11-26"}), 400, "invalid"},
		{"date not ISO", with(map[string]any{"booked_on": "25.11.2026"}), 400, "invalid"},
		{"date impossible", with(map[string]any{"booked_on": "2026-02-30"}), 400, "invalid"},
		{"kind TAKINGS", with(map[string]any{"kind": "TAKINGS"}), 400, "invalid"},
		{"kind TRANSFER_IN", with(map[string]any{"kind": "TRANSFER_IN"}), 400, "invalid"},
		{"unknown field", with(map[string]any{"late": true}), 400, "invalid"},
		{"unknown field in a line", with(map[string]any{"lines": line(map[string]any{"note": "x"})}), 400, "invalid"},
		{"not JSON", "{", 400, "invalid"},
		{"unknown account", with(map[string]any{"account_id": store.NewUUID()}), 422, "unknown_account"},
		{"inactive account", with(map[string]any{"account_id": inactive.ID}), 409, "account_inactive"},
		{"unknown category", with(map[string]any{"lines": line(map[string]any{"category_id": store.NewUUID()})}), 422, "unknown_category"},
		{"inactive category", with(map[string]any{"lines": line(map[string]any{"category_id": b.cat.inactive})}), 422, "category_inactive"},
		{"category of the other direction", with(map[string]any{"lines": line(map[string]any{"category_id": b.cat.out})}), 422, "category_direction"},
		{"unknown cost centre", with(map[string]any{"lines": line(map[string]any{"cost_center_id": store.NewUUID()})}), 422, "unknown_cost_center"},
		{"inactive cost centre", with(map[string]any{"lines": line(map[string]any{"cost_center_id": b.cat.ccInactive})}), 422, "cost_center_inactive"},
		{"transfer without amount", b.transfer(b.cash.ID, b.bank.ID, "2026-11-25", 0), 400, "invalid"},
		{"transfer too large", b.transfer(b.cash.ID, b.bank.ID, "2026-11-25", store.MaxEntryCents+1), 400, "invalid"},
		{"transfer to the same account", b.transfer(b.cash.ID, b.cash.ID, "2026-11-25", 100), 400, "invalid"},
		{"transfer with lines", func() map[string]any {
			m := b.transfer(b.cash.ID, b.bank.ID, "2026-11-25", 100)
			m["lines"] = line(nil)
			return m
		}(), 400, "invalid"},
		{"transfer to an unknown account", b.transfer(b.cash.ID, store.NewUUID(), "2026-11-25", 100), 422, "unknown_account"},
		{"transfer to an inactive account", b.transfer(b.cash.ID, inactive.ID, "2026-11-25", 100), 409, "account_inactive"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, b.do(b.kasse, "POST", "/api/entries", tc.body), tc.status, tc.code)
		})
	}
	// BOTH fits an expense as well as an income.
	b.book(with(map[string]any{"kind": "OUT", "lines": line(map[string]any{"category_id": b.cat.both})}))
	if n := b.query(`SELECT count(*) FROM entries`); n != int64(1) {
		t.Fatalf("%v entries", n)
	}
	wantError(t, b.doOrigin(b.kasse, moduleURL, "POST", "/api/entries", nil), http.StatusUnsupportedMediaType, "unsupported_media_type")
}

// TestYearRules: an income, a transfer and a reversal on a day of a year
// that is not open answer 422 year_not_open, in a closed year 409
// year_closed (AK 3).
func TestYearRules(t *testing.T) {
	b := newBooks(t)
	orig := b.book(b.income(b.cash.ID, "2026-03-01", 500))[0]
	b.setToday("2027-01-10")
	for _, body := range []map[string]any{b.income(b.cash.ID, "2027-01-02", 100), b.transfer(b.cash.ID, b.bank.ID, "2027-01-02", 100), b.income(b.cash.ID, "2025-12-31", 100)} {
		wantError(t, b.do(b.kasse, "POST", "/api/entries", body), http.StatusUnprocessableEntity, "year_not_open")
	}
	wantError(t, b.reverse(orig.ID, map[string]any{"booked_on": "2027-01-02", "reason": "Falsch"}), http.StatusUnprocessableEntity, "year_not_open")
	b.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`)
	for _, body := range []map[string]any{b.income(b.cash.ID, "2026-12-30", 100), b.transfer(b.cash.ID, b.bank.ID, "2026-12-30", 100)} {
		wantError(t, b.do(b.kasse, "POST", "/api/entries", body), http.StatusConflict, "year_closed")
	}
	wantError(t, b.reverse(orig.ID, map[string]any{"booked_on": "2026-12-30", "reason": "Falsch"}), http.StatusConflict, "year_closed")
	if n := b.query(`SELECT count(*) FROM entries`); n != int64(1) {
		t.Fatalf("%v entries", n)
	}
}

// TestTransfer: a transfer is two entries with numbers of their own on
// both accounts, one transfer_pair_id and no lines (AK 4, 5).
func TestTransfer(t *testing.T) {
	b := newBooks(t)
	b.book(b.income(b.bank.ID, "2026-04-01", 100))
	got := b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-04-02", 5000))
	if len(got) != 2 {
		t.Fatalf("%+v", got)
	}
	out, in := got[0], got[1]
	if out.Kind != "TRANSFER_OUT" || out.AccountID != b.cash.ID || out.DocNo != "K1-2026-0001" ||
		in.Kind != "TRANSFER_IN" || in.AccountID != b.bank.ID || in.DocNo != "B1-2026-0002" ||
		out.TransferPairID == nil || in.TransferPairID == nil || *out.TransferPairID != *in.TransferPairID ||
		out.AmountCents != 5000 || in.AmountCents != 5000 || len(out.Lines)+len(in.Lines) != 0 || in.PrevHash != out.Hash {
		t.Fatalf("%+v", got)
	}
}

// TestReverse: a reversal has the counter kind, copies the lines (also of
// a category deactivated since) and sets reversed_by_id; a reversal or a
// reversed entry cannot be reversed; the day lies in the year of the
// original, not before it and not in the future; a half of a transfer
// reverses the pair (AK 5, 6).
func TestReverse(t *testing.T) {
	b := newBooks(t)
	b.openYears(b.kasse, 2027, 2027)
	orig := b.book(map[string]any{"kind": "IN", "account_id": b.cash.ID, "booked_on": "2026-06-01", "text": "Spende",
		"lines": []map[string]any{
			{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": 300},
			{"area": "ZB", "category_id": b.cat.in, "cost_center_id": b.cat.cc, "amount_cents": 200},
		}})[0]
	b.setActive(b.kasse, "/api/categories/"+b.cat.in, false)
	b.setActive(b.kasse, "/api/cost-centers/"+b.cat.cc, false)
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"before the original", map[string]any{"booked_on": "2026-05-31", "reason": "Falsch"}},
		{"in the future", map[string]any{"booked_on": "2026-11-26", "reason": "Falsch"}},
		{"in another open year", map[string]any{"booked_on": "2027-01-01", "reason": "Falsch"}},
		{"without reason", map[string]any{"booked_on": "2026-06-02"}},
		{"empty reason", map[string]any{"booked_on": "2026-06-02", "reason": " "}},
		{"reason too long", map[string]any{"booked_on": "2026-06-02", "reason": strings.Repeat("x", 141)}},
		{"without day", map[string]any{"reason": "Falsch"}},
		{"unknown field", map[string]any{"booked_on": "2026-06-02", "reason": "Falsch", "text": "x"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, b.reverse(orig.ID, tc.body), http.StatusBadRequest, "invalid")
		})
	}
	wantError(t, b.reverse(store.NewUUID(), map[string]any{"booked_on": "2026-06-02", "reason": "Falsch"}), http.StatusNotFound, "not_found")
	w := b.reverse(orig.ID, map[string]any{"booked_on": "2026-06-01", "reason": "Doppelt gebucht"})
	mustStatus(t, w, http.StatusCreated)
	rev := decodeBody[entriesView](t, w).Entries
	if len(rev) != 1 || rev[0].Kind != "OUT" || rev[0].DocNo != "K1-2026-0002" || rev[0].ReversesID == nil || *rev[0].ReversesID != orig.ID ||
		rev[0].Text != "Doppelt gebucht" || rev[0].AmountCents != 500 || len(rev[0].Lines) != 2 ||
		!reflect.DeepEqual(rev[0].Lines, orig.Lines) {
		t.Fatalf("%+v", rev)
	}
	if got := b.get(orig.ID); got.ReversedByID == nil || *got.ReversedByID != rev[0].ID {
		t.Fatalf("%+v", got)
	}
	wantError(t, b.reverse(orig.ID, map[string]any{"booked_on": "2026-06-02", "reason": "Nochmal"}), http.StatusConflict, "already_reversed")
	wantError(t, b.reverse(rev[0].ID, map[string]any{"booked_on": "2026-06-02", "reason": "Zurück"}), http.StatusConflict, "is_reversal")

	// An expense becomes an income; the account may be inactive by now.
	b.setActive(b.kasse, "/api/categories/"+b.cat.in, true)
	exp := b.book(map[string]any{"kind": "OUT", "account_id": b.bank.ID, "booked_on": "2026-07-01", "text": "Versicherung",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": 900}}})[0]
	mustStatus(t, b.do(b.kasse, "PATCH", "/api/accounts/"+b.bank.ID, map[string]any{"active": false}), http.StatusOK)
	w = b.reverse(exp.ID, map[string]any{"booked_on": "2026-07-02", "reason": "Erstattet"})
	mustStatus(t, w, http.StatusCreated)
	if r := decodeBody[entriesView](t, w).Entries; r[0].Kind != "IN" || r[0].DocNo != "B1-2026-0002" {
		t.Fatalf("%+v", r)
	}
	mustStatus(t, b.do(b.kasse, "PATCH", "/api/accounts/"+b.bank.ID, map[string]any{"active": true}), http.StatusOK)

	// The second half of a transfer reverses the pair.
	pair := b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-08-01", 4000))
	w = b.reverse(pair[1].ID, map[string]any{"booked_on": "2026-08-01", "reason": "Falsches Konto"})
	mustStatus(t, w, http.StatusCreated)
	rp := decodeBody[entriesView](t, w).Entries
	if len(rp) != 2 || rp[0].Kind != "TRANSFER_OUT" || rp[0].AccountID != b.bank.ID || *rp[0].ReversesID != pair[1].ID ||
		rp[1].Kind != "TRANSFER_IN" || rp[1].AccountID != b.cash.ID || *rp[1].ReversesID != pair[0].ID ||
		rp[0].TransferPairID == nil || *rp[0].TransferPairID != *rp[1].TransferPairID || *rp[0].TransferPairID == *pair[0].TransferPairID ||
		rp[0].DocNo != "B1-2026-0004" || rp[1].DocNo != "K1-2026-0004" {
		t.Fatalf("%+v", rp)
	}
	wantError(t, b.reverse(pair[0].ID, map[string]any{"booked_on": "2026-08-02", "reason": "Nochmal"}), http.StatusConflict, "already_reversed")
	wantError(t, b.reverse(rp[1].ID, map[string]any{"booked_on": "2026-08-02", "reason": "Zurück"}), http.StatusConflict, "is_reversal")

	// Numbers per account and year are 1…n without gaps, reversals and
	// transfers included.
	for _, a := range []store.Account{b.cash, b.bank} {
		w := b.do(b.kasse, "GET", fmt.Sprintf("/api/entries?account_id=%s&year=2026", a.ID), nil)
		mustStatus(t, w, http.StatusOK)
		for i, e := range decodeBody[listView](t, w).Entries {
			if e.Number != i+1 || e.DocNo != fmt.Sprintf("%s-2026-%04d", a.Code, i+1) {
				t.Fatalf("%s %d: %+v", a.Code, i, e)
			}
		}
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_REVERSED' AND detail = 'REVERSED'`); n != int64(4) {
		t.Fatalf("audit %v", n)
	}
}

// TestEntriesList: the list needs account_id and year, filters by both and
// pages with after and limit; reading needs finanzen.lesen, booking
// finanzen.buchen (AK 9).
func TestEntriesList(t *testing.T) {
	b := newBooks(t)
	b.openYears(b.kasse, 2027, 2027)
	for i := range 5 {
		b.book(b.income(b.cash.ID, fmt.Sprintf("2026-01-%02d", i+1), int64(100+i)))
	}
	b.book(b.income(b.bank.ID, "2026-01-01", 1))
	list := func(q string) listView {
		w := b.do(b.kasse, "GET", "/api/entries?"+q, nil)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[listView](t, w)
	}
	all := list("account_id=" + b.cash.ID + "&year=2026")
	if len(all.Entries) != 5 || all.More || all.Entries[4].Number != 5 {
		t.Fatalf("%+v", all)
	}
	page := list("account_id=" + b.cash.ID + "&year=2026&after=2&limit=2")
	if len(page.Entries) != 2 || !page.More || page.Entries[0].Number != 3 || page.Entries[1].Number != 4 {
		t.Fatalf("%+v", page)
	}
	if last := list("account_id=" + b.cash.ID + "&year=2026&after=4&limit=2"); len(last.Entries) != 1 || last.More {
		t.Fatalf("%+v", last)
	}
	if other := list("account_id=" + b.cash.ID + "&year=2027"); len(other.Entries) != 0 {
		t.Fatalf("%+v", other)
	}
	for _, q := range []string{"", "year=2026", "account_id=" + b.cash.ID, "account_id=" + b.cash.ID + "&year=26",
		"account_id=" + b.cash.ID + "&year=2026&limit=501", "account_id=" + b.cash.ID + "&year=2026&limit=0",
		"account_id=" + b.cash.ID + "&year=2026&after=-1", "account_id=" + b.cash.ID + "&year=2026&year=2027",
		"account_id=" + b.cash.ID + "&year=2026&limit=x"} {
		wantError(t, b.do(b.kasse, "GET", "/api/entries?"+q, nil), http.StatusBadRequest, "invalid")
	}

	reader := b.signIn("sub-reader", RightRead)
	mustStatus(t, b.do(reader, "GET", "/api/entries?account_id="+b.cash.ID+"&year=2026", nil), http.StatusOK)
	mustStatus(t, b.do(reader, "GET", "/api/entries/"+all.Entries[0].ID, nil), http.StatusOK)
	mustStatus(t, b.do(reader, "GET", "/api/years/2026/chain", nil), http.StatusOK)
	wantError(t, b.do(reader, "POST", "/api/entries", b.income(b.cash.ID, "2026-02-01", 1)), http.StatusForbidden, "forbidden")
	wantError(t, b.do(reader, "POST", "/api/entries/"+all.Entries[0].ID+"/reverse", map[string]any{"booked_on": "2026-02-01", "reason": "x"}),
		http.StatusForbidden, "forbidden")
	setup := b.signIn("sub-setup", RightRead, RightSetup)
	wantError(t, b.do(setup, "POST", "/api/entries", b.income(b.cash.ID, "2026-02-01", 1)), http.StatusForbidden, "forbidden")
	booker := b.signIn("sub-booker", RightBook)
	wantError(t, b.do(booker, "GET", "/api/entries?account_id="+b.cash.ID+"&year=2026", nil), http.StatusForbidden, "forbidden")
	mustStatus(t, b.do(booker, "POST", "/api/entries", b.income(b.cash.ID, "2026-02-01", 1)), http.StatusCreated)
	wantError(t, b.do(nil, "GET", "/api/entries?account_id="+b.cash.ID+"&year=2026", nil), http.StatusUnauthorized, "unauthorized")
	wantError(t, b.do(booker, "POST", "/api/entries", `{"text":"`+strings.Repeat("a", MaxBody)+`"}`), http.StatusRequestEntityTooLarge, "too_large")
	wantError(t, b.doOrigin(booker, "https://evil.example", "POST", "/api/entries", b.income(b.cash.ID, "2026-02-01", 1)), http.StatusForbidden, "forbidden")
}

// TestChainRoute: GET /api/years/{year}/chain answers VerifyChain; a
// changed amount shows (AK 7).
func TestChainRoute(t *testing.T) {
	b := newBooks(t)
	b.book(b.income(b.cash.ID, "2026-01-01", 100))
	// A booking from the ledger inbox (F8-ii) is a link of the chain too.
	k := &korb{books: b}
	b.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, b.do(b.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2026-01-01"}), http.StatusCreated)
	k.deliver(item(1, 1, "2026-01-01", 120))
	if e := k.bookRow(k.n(1, 1)); e.Source != "LEDGER" || e.LedgerRef == nil {
		t.Fatalf("%+v", e)
	}
	last := b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-01-02", 50))
	w := b.do(b.kasse, "GET", "/api/years/2026/chain", nil)
	mustStatus(t, w, http.StatusOK)
	res := decodeBody[store.ChainResult](t, w)
	if res.State != "complete" || res.Count != 4 || res.Head != last[1].Hash || res.BrokenAt != nil || !strings.Contains(w.Body.String(), `"broken_at":null`) {
		t.Fatalf("%s", w.Body.String())
	}
	b.exec(`DROP TRIGGER entries_immutable`)
	b.exec(`UPDATE entries SET amount_cents = 99 WHERE chain_seq = 1`)
	res = decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2026/chain", nil))
	if res.State != "broken" || res.BrokenAt == nil || *res.BrokenAt != 1 {
		t.Fatalf("%+v", res)
	}
	wantError(t, b.do(b.kasse, "GET", "/api/years/2030/chain", nil), http.StatusNotFound, "year_not_found")
	wantError(t, b.do(b.kasse, "GET", "/api/years/30/chain", nil), http.StatusNotFound, "year_not_found")
}

// TestEntriesAuditAndLogs: one audit row per entry and reversal, without
// text, amount or document number; the log holds none of them (AK 10).
func TestEntriesAuditAndLogs(t *testing.T) {
	b := newBooks(t)
	orig := b.book(map[string]any{"kind": "IN", "account_id": b.cash.ID, "booked_on": "2026-11-20", "text": "Max Mustermann Beitrag",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.in, "amount_cents": 734591}}})[0]
	pair := b.book(b.transfer(b.cash.ID, b.bank.ID, "2026-11-21", 618273))
	mustStatus(t, b.reverse(orig.ID, map[string]any{"booked_on": "2026-11-22", "reason": "Erika Musterfrau Irrtum"}), http.StatusCreated)
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.income(b.cash.ID, "2026-11-30", 555444)), http.StatusBadRequest, "invalid")
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'MANUAL' AND sub = 'sub-kasse' AND object_id IN (?, ?, ?)`,
		orig.ID, pair[0].ID, pair[1].ID); n != int64(3) {
		t.Fatalf("booked rows %v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action LIKE 'ENTRY_%'`); n != int64(4) {
		t.Fatalf("entry rows %v", n)
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE object_id LIKE '%2026-%' OR detail LIKE '%7345%'`); n != int64(0) {
		t.Fatalf("audit holds values")
	}
	b.exec(`DROP TRIGGER entries_immutable`)
	b.exec(`UPDATE entries SET text = 'kaputt' WHERE id = ?`, orig.ID)
	mustStatus(t, b.do(b.kasse, "GET", "/api/years/2026/chain", nil), http.StatusOK)
	logs := b.logs.String()
	for _, secret := range []string{"Mustermann", "Musterfrau", "Beitrag", "Irrtum", "7345", "6182", "5554", "K1-2026", "B1-2026", "sub-kasse", orig.ID} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	if !strings.Contains(logs, `"route":"/api/entries/{id}/reverse"`) {
		t.Errorf("log lacks the route:\n%s", logs)
	}
}

// TestEntriesExportErase: export names the entries of the account (id,
// doc_no), erase keeps them unchanged and names entries in retained (AK
// 11).
func TestEntriesExportErase(t *testing.T) {
	b := newBooks(t)
	e1 := b.book(b.income(b.cash.ID, "2026-03-01", 4242))[0]
	other := b.signIn("sub-other", allRights...)
	w := b.do(other, "POST", "/api/entries", b.income(b.bank.ID, "2026-03-02", 1))
	mustStatus(t, w, http.StatusCreated)
	w = b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	doc := decodeBody[exportDoc[store.AccountExport]](t, w)
	if len(doc.Data.EntriesBooked) != 1 || doc.Data.EntriesBooked[0] != (store.EntryRef{ID: e1.ID, DocNo: "K1-2026-0001"}) {
		t.Fatalf("%s", w.Body.String())
	}
	var raw any
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if !jsonHasKey(raw, "doc_no") {
		t.Fatalf("walker misses doc_no: %s", w.Body.String())
	}
	if leak := amountLeak(raw, 4242); leak != "" {
		t.Errorf("export holds an amount at %s: %s", leak, w.Body.String())
	}
	if strings.Contains(w.Body.String(), "Spende") {
		t.Errorf("export holds the entry text")
	}
	before := b.query(`SELECT group_concat(id || hash || coalesce(created_by_sub, ''), ',') FROM entries`)
	w = b.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"retained":["audit_log","entries"]`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	if after := b.query(`SELECT group_concat(id || hash || coalesce(created_by_sub, ''), ',') FROM entries`); after != before {
		t.Fatalf("entries changed: %v → %v", before, after)
	}
	w = b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	after := decodeBody[exportDoc[store.AccountExport]](t, w)
	if len(after.Data.EntriesBooked) != 1 {
		t.Fatalf("%+v", after.Data)
	}
	raw = nil
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if leak := amountLeak(raw, 4242); leak != "" {
		t.Errorf("export after erase holds an amount at %s: %s", leak, w.Body.String())
	}
}

// jsonHasKey reports whether key appears in any object of the decoded JSON
// value v. Digits alone would also match inside random UUIDs.
func jsonHasKey(v any, key string) bool {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if k == key || jsonHasKey(x, key) {
				return true
			}
		}
	case []any:
		for _, x := range v {
			if jsonHasKey(x, key) {
				return true
			}
		}
	}
	return false
}

// amountLeak returns the path of the first place in the decoded JSON value v
// that looks like an amount: a key ending in "_cents" or containing "amount",
// or the number amount itself. It returns "" if there is none. Unlike a text
// search for the digits, it cannot match inside random UUIDs.
func amountLeak(v any, amount float64) string {
	switch v := v.(type) {
	case map[string]any:
		for k, x := range v {
			if strings.HasSuffix(k, "_cents") || strings.Contains(k, "amount") {
				return k
			}
			if p := amountLeak(x, amount); p != "" {
				return k + "." + p
			}
		}
	case []any:
		for i, x := range v {
			if p := amountLeak(x, amount); p != "" {
				return fmt.Sprint(i) + "." + p
			}
		}
	case float64:
		if v == amount {
			return "(value)"
		}
	}
	return ""
}

func TestAmountLeak(t *testing.T) {
	for _, tc := range []struct {
		body string
		leak bool
	}{
		{`{"entries_booked":[{"id":"0d4242aa-4242-4242-8242-424242424242","doc_no":"K1-2026-4242"}],"years_opened":[2026]}`, false},
		{`{"entries_booked":[{"id":"x","in_cents":1}]}`, true},
		{`{"entries_booked":[{"id":"x","out_cents":0}]}`, true},
		{`{"total_amount":"42,42"}`, true},
		{`{"a":[{"b":{"value":4242}}]}`, true},
		{`[4242]`, true},
		{`{"n":4243}`, false},
	} {
		var v any
		if err := json.Unmarshal([]byte(tc.body), &v); err != nil {
			t.Fatal(err)
		}
		if got := amountLeak(v, 4242) != ""; got != tc.leak {
			t.Errorf("%s: leak %v, want %v", tc.body, got, tc.leak)
		}
	}
}

// TestBookParallel: 20 bookings at once over HTTP get the numbers 1 to 20
// (AK 5).
func TestBookParallel(t *testing.T) {
	b := newBooks(t)
	var wg sync.WaitGroup
	codes := make(chan int, 20)
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes <- b.do(b.kasse, "POST", "/api/entries", b.income(b.bank.ID, "2026-09-09", 10)).Code
		}()
	}
	wg.Wait()
	close(codes)
	for c := range codes {
		if c != http.StatusCreated {
			t.Fatalf("status %d", c)
		}
	}
	if n := b.query(`SELECT count(DISTINCT number) || '-' || min(number) || '-' || max(number) FROM entries`); n != "20-1-20" {
		t.Fatalf("%v", n)
	}
}
