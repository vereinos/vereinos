package api

import (
	"fmt"
	"maps"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

type accountsBody struct {
	Year     *int                       `json:"year"`
	Accounts []store.AccountWithOpening `json:"accounts"`
}

// TestCreateAccount: valid accounts and every invalid field of R1-c
// (AK 8).
func TestCreateAccount(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	b := e.createAccount(setup, map[string]any{"code": "B1", "name": "  Girokonto  ", "kind": "BANK", "default_area": "IDEELL", "iban_last4": "0815"})
	if b.Code != "B1" || b.Name != "Girokonto" || b.Kind != "BANK" || b.CashMode != nil || *b.DefaultArea != "IDEELL" || *b.IBANLast4 != "0815" || !b.Active || len(b.ID) != 36 {
		t.Fatalf("bank %+v", b)
	}
	for _, area := range store.Areas {
		e.createAccount(setup, map[string]any{"code": "A" + area[:1] + area[len(area)-1:], "name": "Bereich " + area, "kind": "BANK", "default_area": area})
	}
	k := e.createAccount(setup, map[string]any{"code": "T", "name": "Theke", "kind": "CASH", "cash_mode": "OPEN_TILL", "default_area": "WGB"})
	if *k.CashMode != "OPEN_TILL" || k.IBANLast4 != nil {
		t.Fatalf("till %+v", k)
	}
	e.createAccount(setup, cash())
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'CREATED' AND object_id = ?`, b.ID); n != int64(1) {
		t.Fatalf("audit rows %v", n)
	}
	accounts := e.query(`SELECT count(*) FROM accounts`)
	for _, tc := range []struct {
		name  string
		field string
		value any
	}{
		{"code lower case", "code", "b2"},
		{"code empty", "code", ""},
		{"code too long", "code", "ABCDEF"},
		{"code starts with digit", "code", "1B"},
		{"code with dash", "code", "B-1"},
		{"code missing", "code", "<delete>"},
		{"kind unknown", "kind", "SAFE"},
		{"kind missing", "kind", "<delete>"},
		{"bank with mode", "cash_mode", "LEDGER"},
		{"area unknown", "default_area", "SPORT"},
		{"area lower case", "default_area", "wgb"},
		{"name empty", "name", ""},
		{"name blank", "name", "   "},
		{"name 61 characters", "name", strings.Repeat("ä", 61)},
		{"name control", "name", "Giro\nkonto"},
		{"name tab", "name", "Giro\tkonto"},
		{"name bidi override", "name", "Giro ‮konto"},
		{"name zero width", "name", "Giro​konto"},
		{"name missing", "name", "<delete>"},
		{"iban three digits", "iban_last4", "081"},
		{"iban five digits", "iban_last4", "08150"},
		{"iban letters", "iban_last4", "DE12"},
		{"iban number", "iban_last4", 815},
		{"active on create", "active", false},
		{"unknown field", "department_id", "x"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := maps.Clone(bank())
			body["code"] = "N"
			if tc.value == "<delete>" {
				delete(body, tc.field)
			} else {
				body[tc.field] = tc.value
			}
			wantError(t, e.do(setup, "POST", "/api/accounts", body), http.StatusBadRequest, "invalid")
		})
	}
	for name, body := range map[string]map[string]any{
		"cash without mode":   {"code": "N", "name": "Kasse", "kind": "CASH"},
		"cash with null mode": {"code": "N", "name": "Kasse", "kind": "CASH", "cash_mode": nil},
		"cash unknown mode":   {"code": "N", "name": "Kasse", "kind": "CASH", "cash_mode": "TILL"},
		"cash with iban":      {"code": "N", "name": "Kasse", "kind": "CASH", "cash_mode": "LEDGER", "iban_last4": "1234"},
	} {
		t.Run(name, func(t *testing.T) {
			wantError(t, e.do(setup, "POST", "/api/accounts", body), http.StatusBadRequest, "invalid")
		})
	}
	if n := e.query(`SELECT count(*) FROM accounts`); n != accounts {
		t.Fatalf("an invalid POST created an account: %v", n)
	}
	// 60 characters (not bytes) pass.
	e.createAccount(setup, map[string]any{"code": "L", "name": strings.Repeat("ä", 60), "kind": "BANK"})
	dup := cash()
	dup["kind"], dup["cash_mode"], dup["code"] = "BANK", nil, "B1"
	wantError(t, e.do(setup, "POST", "/api/accounts", dup), http.StatusConflict, "code_exists")
}

// TestTooManyAccounts: account 51 is 409 too_many_accounts, also when
// some are inactive (AK 8).
func TestTooManyAccounts(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	var first store.Account
	for i := range store.MaxAccounts {
		a := e.createAccount(setup, map[string]any{"code": fmt.Sprintf("K%d", i), "name": "Kasse", "kind": "CASH", "cash_mode": "LEDGER"})
		if i == 0 {
			first = a
		}
	}
	mustStatus(t, e.do(setup, "PATCH", "/api/accounts/"+first.ID, map[string]any{"active": false}), http.StatusOK)
	wantError(t, e.do(setup, "POST", "/api/accounts", bank()), http.StatusConflict, "too_many_accounts")
	if n := e.query(`SELECT count(*) FROM accounts`); n != int64(store.MaxAccounts) {
		t.Fatalf("%v accounts", n)
	}
}

// TestPatchAccount: what may change, what never does, and the audit
// rows (AK 8).
func TestPatchAccount(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	b := e.createAccount(setup, bank())
	k := e.createAccount(setup, cash())
	audit := func(id, detail string) int64 {
		t.Helper()
		return e.query(`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND object_id = ? AND detail = ?`, id, detail).(int64)
	}
	patch := func(id string, body any) *store.Account {
		t.Helper()
		w := e.do(setup, "PATCH", "/api/accounts/"+id, body)
		mustStatus(t, w, http.StatusOK)
		a := decodeBody[store.Account](t, w)
		return &a
	}
	a := patch(b.ID, map[string]any{"name": " Girokonto VR ", "default_area": nil, "iban_last4": "1234"})
	if a.Name != "Girokonto VR" || a.DefaultArea != nil || *a.IBANLast4 != "1234" || a.Code != "B" || a.Kind != "BANK" || !a.Active {
		t.Fatalf("patched %+v", a)
	}
	if audit(b.ID, "UPDATED") != 1 {
		t.Fatal("no UPDATED")
	}
	// The same values again change nothing and write nothing.
	patch(b.ID, map[string]any{"name": "Girokonto VR", "iban_last4": "1234"})
	if audit(b.ID, "UPDATED") != 1 {
		t.Fatal("a patch without change wrote UPDATED")
	}
	a = patch(k.ID, map[string]any{"cash_mode": "OPEN_TILL", "default_area": "WGB"})
	if *a.CashMode != "OPEN_TILL" || *a.DefaultArea != "WGB" {
		t.Fatalf("cash %+v", a)
	}
	a = patch(k.ID, map[string]any{"active": false})
	if a.Active || audit(k.ID, "DEACTIVATED") != 1 {
		t.Fatalf("deactivated %+v", a)
	}
	a = patch(k.ID, map[string]any{"active": true})
	if !a.Active || audit(k.ID, "REACTIVATED") != 1 {
		t.Fatalf("reactivated %+v", a)
	}
	before := e.do(setup, "GET", "/api/accounts", nil).Body.String()
	rows := e.query(`SELECT count(*) FROM audit_log`)
	for _, tc := range []struct {
		name string
		id   string
		body any
	}{
		{"code", b.ID, map[string]any{"code": "G"}},
		{"code unchanged", b.ID, map[string]any{"code": "B"}},
		{"kind", b.ID, map[string]any{"kind": "CASH"}},
		{"kind with name", k.ID, map[string]any{"kind": "BANK", "name": "Konto"}},
		{"id", b.ID, map[string]any{"id": "x"}},
		{"empty", b.ID, map[string]any{}},
		{"name null", b.ID, map[string]any{"name": nil}},
		{"name control", b.ID, map[string]any{"name": "a\u0007b"}},
		{"name too long", b.ID, map[string]any{"name": strings.Repeat("x", 61)}},
		{"active null", b.ID, map[string]any{"active": nil}},
		{"active text", b.ID, map[string]any{"active": "no"}},
		{"area unknown", b.ID, map[string]any{"default_area": "ZWECK"}},
		{"mode on bank", b.ID, map[string]any{"cash_mode": "LEDGER"}},
		{"mode of cash cleared", k.ID, map[string]any{"cash_mode": nil}},
		{"mode unknown", k.ID, map[string]any{"cash_mode": "OPEN"}},
		{"iban on cash", k.ID, map[string]any{"iban_last4": "1234"}},
		{"iban too short", b.ID, map[string]any{"iban_last4": "12"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			wantError(t, e.do(setup, "PATCH", "/api/accounts/"+tc.id, tc.body), http.StatusBadRequest, "invalid")
		})
	}
	if after := e.do(setup, "GET", "/api/accounts", nil).Body.String(); after != before {
		t.Fatalf("an invalid PATCH changed accounts:\n%s\n%s", before, after)
	}
	if n := e.query(`SELECT count(*) FROM audit_log`); n != rows {
		t.Fatalf("audit rows %v → %v", rows, n)
	}
	wantError(t, e.do(setup, "PATCH", "/api/accounts/no-such-id", map[string]any{"name": "x"}), http.StatusNotFound, "not_found")
	// Clearing iban_last4 of a bank account is fine.
	if a := patch(b.ID, map[string]any{"iban_last4": nil}); a.IBANLast4 != nil {
		t.Fatalf("%+v", a)
	}
}

// TestOpening: R1-d (AK 9).
func TestOpening(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	setup := e.signIn("sub-setup", RightRead, RightSetup)
	e.openYears(setup, 2025, 2026)
	b := e.createAccount(setup, bank())
	k := e.createAccount(setup, cash())
	put := func(id, year string, body any) int {
		t.Helper()
		return e.do(setup, "PUT", "/api/accounts/"+id+"/opening/"+year, body).Code
	}
	amount := func(n any) map[string]any { return map[string]any{"amount_cents": n} }
	for _, tc := range []struct {
		name   string
		id     string
		year   string
		body   any
		status int
		code   string
	}{
		{"bank", b.ID, "2026", amount(123456), 200, ""},
		{"bank negative", b.ID, "2025", amount(-50000), 200, ""},
		{"bank at the limit", b.ID, "2025", amount(-100_000_000_000), 200, ""},
		{"bank over the limit", b.ID, "2025", amount(100_000_000_001), 400, "invalid"},
		{"bank under the limit", b.ID, "2025", amount(-100_000_000_001), 400, "invalid"},
		{"cash", k.ID, "2026", amount(15000), 200, ""},
		{"cash zero", k.ID, "2025", amount(0), 200, ""},
		{"cash negative", k.ID, "2025", amount(-1), 400, "invalid"},
		{"cash at the limit", k.ID, "2025", amount(100_000_000_000), 200, ""},
		{"year not opened", b.ID, "2027", amount(1), 404, "year_not_found"},
		{"year before the first", b.ID, "2024", amount(1), 404, "year_not_found"},
		{"year not a year", b.ID, "20x6", amount(1), 404, "year_not_found"},
		{"year with sign", b.ID, "+2026", amount(1), 404, "year_not_found"},
		{"unknown account", "no-such-id", "2026", amount(1), 404, "not_found"},
		{"amount missing", b.ID, "2026", map[string]any{}, 400, "invalid"},
		{"amount null", b.ID, "2026", amount(nil), 400, "invalid"},
		{"amount with fraction", b.ID, "2026", `{"amount_cents":12.5}`, 400, "invalid"},
		{"amount as text", b.ID, "2026", amount("100"), 400, "invalid"},
		{"amount over int64", b.ID, "2026", `{"amount_cents":99999999999999999999}`, 400, "invalid"},
		{"source", b.ID, "2026", map[string]any{"amount_cents": 1, "source": "CARRIED"}, 400, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := e.do(setup, "PUT", "/api/accounts/"+tc.id+"/opening/"+tc.year, tc.body)
			if tc.code != "" {
				wantError(t, w, tc.status, tc.code)
				return
			}
			mustStatus(t, w, tc.status)
			o := decodeBody[store.Opening](t, w)
			if o.AccountID != tc.id || fmt.Sprint(o.Year) != tc.year || o.Source != "MANUAL" || o.SetAt == "" {
				t.Fatalf("%+v", o)
			}
		})
	}
	got := decodeBody[accountsBody](t, e.do(setup, "GET", "/api/accounts?year=2026", nil))
	if *got.Year != 2026 || len(got.Accounts) != 2 || got.Accounts[0].Code != "B" || *got.Accounts[0].OpeningCents != 123456 || *got.Accounts[1].OpeningCents != 15000 {
		t.Fatalf("2026 %+v", got)
	}
	got = decodeBody[accountsBody](t, e.do(setup, "GET", "/api/accounts?year=2025", nil))
	if *got.Accounts[0].OpeningCents != -100_000_000_000 || *got.Accounts[1].OpeningCents != 100_000_000_000 {
		t.Fatalf("2025 %+v", got)
	}
	// Without a year, and for an account without a balance, null.
	t3 := e.createAccount(setup, map[string]any{"code": "T", "name": "Theke", "kind": "CASH", "cash_mode": "OPEN_TILL"})
	got = decodeBody[accountsBody](t, e.do(setup, "GET", "/api/accounts?year=2026", nil))
	if got.Accounts[2].ID != t3.ID || got.Accounts[2].OpeningCents != nil {
		t.Fatalf("no balance %+v", got.Accounts[2])
	}
	w := e.do(setup, "GET", "/api/accounts", nil)
	got = decodeBody[accountsBody](t, w)
	if got.Year != nil || got.Accounts[0].OpeningCents != nil || !strings.Contains(w.Body.String(), `"year":null`) {
		t.Fatalf("without year %s", w.Body.String())
	}
	for _, q := range []string{"?year=2027", "?year=1999"} {
		wantError(t, e.do(setup, "GET", "/api/accounts"+q, nil), http.StatusNotFound, "year_not_found")
	}
	for _, q := range []string{"?year=", "?year=26", "?year=2026&year=2025", "?year=-2026", "?year=abcd"} {
		wantError(t, e.do(setup, "GET", "/api/accounts"+q, nil), http.StatusBadRequest, "invalid")
	}
	// Idempotent: the same amount again changes nothing and writes nothing.
	rows := e.query(`SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET'`)
	setAt := e.query(`SELECT set_at FROM opening_balances WHERE account_id = ? AND year = 2026`, b.ID)
	e.now = e.now.Add(1)
	if put(b.ID, "2026", amount(123456)) != 200 {
		t.Fatal("same amount refused")
	}
	if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET'`); n != rows {
		t.Fatalf("same amount wrote audit rows %v → %v", rows, n)
	}
	if again := e.query(`SELECT set_at FROM opening_balances WHERE account_id = ? AND year = 2026`, b.ID); again != setAt {
		t.Fatal("same amount moved set_at")
	}
	// Every change writes OPENING_SET: CREATED once, then UPDATED.
	if put(b.ID, "2026", amount(1)) != 200 {
		t.Fatal("change refused")
	}
	object := b.ID + ":2026"
	for detail, want := range map[string]int64{"CREATED": 1, "UPDATED": 1} {
		if n := e.query(`SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET' AND object_id = ? AND detail = ?`, object, detail); n != want {
			t.Errorf("%s: %v", detail, n)
		}
	}
	// An inactive account keeps its balance and may still get one.
	mustStatus(t, e.do(setup, "PATCH", "/api/accounts/"+k.ID, map[string]any{"active": false}), http.StatusOK)
	if put(k.ID, "2026", amount(200)) != 200 {
		t.Fatal("inactive account refused")
	}
}
