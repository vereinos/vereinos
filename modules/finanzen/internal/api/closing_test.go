package api

import (
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// closingBooks is books in 2025 with a restore marker (empty): B1 opens
// with 100.00 and gets 200.00 on 2025-12-30, K1 opens with 50.00, spends
// 10.00 on 2025-12-31 and is counted that day with 40.00. Today is
// 2026-01-02.
type closingBooks struct {
	books
	marker string
	entry  store.Entry
}

func newClosingBooks(t *testing.T) closingBooks {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2025-12-31", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker})
	b := closingBooks{books: books{env: e, kasse: e.signIn("sub-kasse", allRights...)}, marker: marker}
	e.openYears(b.kasse, 2025, 2025)
	b.cash = e.createAccount(b.kasse, map[string]any{"code": "K1", "name": "Barkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	b.bank = e.createAccount(b.kasse, map[string]any{"code": "B1", "name": "Girokonto", "kind": "BANK"})
	mustStatus(t, e.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/opening/2025", map[string]any{"amount_cents": 5_000}), http.StatusOK)
	mustStatus(t, e.do(b.kasse, "PUT", "/api/accounts/"+b.bank.ID+"/opening/2025", map[string]any{"amount_cents": 10_000}), http.StatusOK)
	b.cat = e.seedCatalog(b.kasse)
	b.entry = b.book(b.income(b.bank.ID, "2025-12-30", 20_000))[0]
	b.book(b.expense(b.cash.ID, "2025-12-31", 1_000))
	b.count(b.cash.ID, "2025-12-31", 4_000)
	e.setToday("2026-01-02")
	return b
}

func (b closingBooks) expense(account, day string, cents int64) map[string]any {
	return map[string]any{"kind": "OUT", "account_id": account, "booked_on": day, "text": "Einkauf Getränke",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": cents}}}
}

func (b closingBooks) checklist() store.YearChecklist {
	b.t.Helper()
	w := b.do(b.kasse, "GET", "/api/years/2025/closing", nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.YearChecklist](b.t, w)
}

func (b closingBooks) closeBody(hash string, statement int64) map[string]any {
	return map[string]any{"confirm": true, "checklist_sha256": hash,
		"bank": []map[string]any{{"account_id": b.bank.ID, "statement_cents": statement}}}
}

// TestCloseFlow: checklist, refusals that change nothing, the closing
// and the locks after it (AK 3, 5, 6, 7, 8).
func TestCloseFlow(t *testing.T) {
	b := newClosingBooks(t)
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2025/chain", nil))
	if chain.CountsState != "complete" || chain.CountCount != 1 || len(chain.CountsSHA256) != 64 || chain.CountsBroken == nil {
		t.Fatalf("%+v", chain)
	}
	c := b.checklist()
	for _, it := range c.Checks {
		if !it.OK {
			t.Fatalf("%+v", c.Checks)
		}
	}
	if len(c.Bank) != 1 || c.Bank[0].AccountID != b.bank.ID || c.Bank[0].ClosingCents != 30_000 || !c.NextYearCreated {
		t.Fatalf("%+v", c)
	}
	unchanged := func() {
		t.Helper()
		if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
			t.Fatalf("closings %v", n)
		}
		if s := b.query(`SELECT state FROM fiscal_years WHERE year = 2025`); s != "OPEN" {
			t.Fatalf("state %v", s)
		}
	}
	for _, tc := range []struct {
		name   string
		body   any
		status int
		code   string
	}{
		{"without confirm", map[string]any{"checklist_sha256": c.ChecklistSHA256, "bank": []any{}}, 400, "unconfirmed"},
		{"confirm false", map[string]any{"confirm": false, "checklist_sha256": c.ChecklistSHA256, "bank": []any{}}, 400, "unconfirmed"},
		{"without hash", map[string]any{"confirm": true, "bank": []any{}}, 400, "invalid"},
		{"without bank", map[string]any{"confirm": true, "checklist_sha256": c.ChecklistSHA256}, 400, "invalid"},
		{"statement missing", map[string]any{"confirm": true, "checklist_sha256": c.ChecklistSHA256,
			"bank": []map[string]any{{"account_id": b.bank.ID}}}, 400, "invalid"},
		{"unknown field", map[string]any{"confirm": true, "checklist_sha256": c.ChecklistSHA256, "bank": []any{}, "force": true}, 400, "invalid"},
		{"other hash", b.closeBody(strings.Repeat("0", 64), 30_000), 409, "checklist_changed"},
	} {
		w := b.do(b.kasse, "POST", "/api/years/2025/close", tc.body)
		if w.Code != tc.status {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, tc.status, tc.code)
		unchanged()
	}
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 29_999))
	mismatch := decodeBody[struct {
		Error    string   `json:"error"`
		Accounts []string `json:"accounts"`
	}](t, w)
	if w.Code != http.StatusConflict || mismatch.Error != "bank_mismatch" || !slices.Equal(mismatch.Accounts, []string{b.bank.ID}) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	unchanged()
	w = b.do(b.kasse, "POST", "/api/years/2025/close", map[string]any{"confirm": true, "checklist_sha256": c.ChecklistSHA256, "bank": []any{}})
	wantError(t, w, http.StatusConflict, "bank_mismatch")
	// A booking between GET and POST.
	b.book(b.income(b.bank.ID, "2025-12-30", 1))
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_001)), http.StatusConflict, "checklist_changed")
	unchanged()

	c = b.checklist()
	w = b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_001))
	mustStatus(t, w, http.StatusOK)
	closing := decodeBody[store.YearClosing](t, w)
	if closing.Year != 2025 || closing.EntryCount != 3 || closing.CountCount != 1 || closing.ChainHead != c.ChainHead || strings.Contains(w.Body.String(), "sub-kasse") {
		t.Fatalf("%s", w.Body.String())
	}
	years := decodeBody[[]store.Year](t, b.do(b.kasse, "GET", "/api/years", nil))
	if len(years) != 2 || years[0].State != "CLOSED" || years[1].Year != 2026 || years[1].State != "OPEN" {
		t.Fatalf("%+v", years)
	}
	if c := b.checklist(); c.State != "CLOSED" || len(c.Closings) != 1 {
		t.Fatalf("%+v", c)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_001)), http.StatusConflict, "year_closed")

	// The locks (AK 7).
	preview := b.preview(b.cash.ID, "2025-12-31")
	for _, tc := range []struct {
		name, method, target string
		body                 any
		code                 string
	}{
		{"book", "POST", "/api/entries", b.income(b.bank.ID, "2025-12-30", 5), "year_closed"},
		{"reverse", "POST", "/api/entries/" + b.entry.ID + "/reverse", map[string]any{"booked_on": "2025-12-31", "reason": "Fehler"}, "year_closed"},
		{"count", "POST", "/api/accounts/" + b.cash.ID + "/counts", b.countBody("2025-12-31", preview.BookCents, 4_000, 0), "year_closed"},
		{"draft", "POST", "/api/drafts", map[string]any{"account_id": b.bank.ID, "payload": map[string]any{"booked_on": "2025-12-30"}}, "year_closed"},
		{"opening of the year", "PUT", "/api/accounts/" + b.bank.ID + "/opening/2025", map[string]any{"amount_cents": 1}, "year_closed"},
		{"carried opening", "PUT", "/api/accounts/" + b.cash.ID + "/opening/2026", map[string]any{"amount_cents": 4_000}, "opening_carried"},
	} {
		w := b.do(b.kasse, tc.method, tc.target, tc.body)
		if w.Code != http.StatusConflict {
			t.Fatalf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
		wantError(t, w, http.StatusConflict, tc.code)
	}
	// 2026 counts on the carried balance (AK 8).
	if p := b.preview(b.cash.ID, "2026-01-02"); p.OpeningCents != 4_000 || p.BookCents != 4_000 {
		t.Fatalf("%+v", p)
	}
	for _, target := range []string{"/api/years/2030/closing", "/api/years/x/closing"} {
		wantError(t, b.do(b.kasse, "GET", target, nil), http.StatusNotFound, "year_not_found")
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2030/close", b.closeBody(c.ChecklistSHA256, 1)), http.StatusNotFound, "year_not_found")

	// No amounts, document numbers or persons in the log (AK 11).
	logs := b.logs.String()
	for _, s := range []string{"sub-kasse", "30001", "29999", "4000", "B1-2025", "K1-2025", b.bank.ID, c.ChecklistSHA256, "Spende", "Girokonto"} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestCloseLocksZeroBalance: a cash box that is empty on December 31st
// (no count needed) gets a CARRIED 0 as well, so its opening balance of
// 2026 cannot be set by hand afterwards; an account created after the
// year stays free (R4-l, review security round 1).
func TestCloseLocksZeroBalance(t *testing.T) {
	b := newClosingBooks(t)
	b.setToday("2025-12-31")
	empty := b.createAccount(b.kasse, map[string]any{"code": "K2", "name": "Handkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	b.setToday("2026-01-02")
	c := b.checklist()
	for _, it := range c.Checks {
		if !it.OK {
			t.Fatalf("%+v", c.Checks)
		}
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusOK)
	later := b.createAccount(b.kasse, map[string]any{"code": "K3", "name": "Kasse Sommerfest", "kind": "CASH", "cash_mode": "LEDGER"})

	wantError(t, b.do(b.kasse, "PUT", "/api/accounts/"+empty.ID+"/opening/2026", map[string]any{"amount_cents": 50_000}),
		http.StatusConflict, "opening_carried")
	if n := b.query(`SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND amount_cents = 0 AND account_id = ?`, empty.ID); n != int64(1) {
		t.Fatalf("carried %v", n)
	}
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+later.ID+"/opening/2026", map[string]any{"amount_cents": 2_000}), http.StatusOK)

	w := b.do(b.kasse, "GET", "/api/accounts?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	for _, a := range decodeBody[accountsBody](t, w).Accounts {
		if want := a.ID != later.ID; a.OpeningLocked != want || a.OpeningCents == nil {
			t.Errorf("%s: locked %v, opening %v", a.Code, a.OpeningLocked, a.OpeningCents)
		}
	}
}

// TestCloseRefusedChecklist: a red list and an open restore refuse the
// closing (AK 6); the keys name what is missing.
func TestCloseRefusedChecklist(t *testing.T) {
	b := newClosingBooks(t)
	b.setToday("2025-12-31")
	c := b.checklist()
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000))
	failed := decodeBody[struct {
		Error string   `json:"error"`
		Keys  []string `json:"keys"`
	}](t, w)
	if w.Code != http.StatusConflict || failed.Error != "checklist_failed" || !slices.Equal(failed.Keys, []string{"year_ended"}) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	b.setToday("2026-01-02")
	c = b.checklist()
	if err := os.WriteFile(b.marker, []byte("2026-01-01T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusConflict, "restore_unconfirmed")
	if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
		t.Fatalf("%v", n)
	}
	logs := b.logs.String()
	for _, s := range []string{"sub-kasse", "30000", b.bank.ID} {
		if strings.Contains(logs, s) {
			t.Errorf("log holds %q", s)
		}
	}
}

// TestClosingRights: reading needs finanzen.lesen, closing
// finanzen.abschliessen; finanzen.teilkasse alone gets neither (AK 9).
func TestClosingRights(t *testing.T) {
	b := newClosingBooks(t)
	for _, tc := range []struct {
		rights      []string
		get, closes bool
	}{
		{[]string{RightRead}, true, false},
		{[]string{RightRead, RightBook}, true, false},
		{[]string{RightRead, RightSetup}, true, false},
		{[]string{RightRead, RightConfirm}, true, false},
		{[]string{RightRead, RightAudit}, true, false},
		{[]string{RightRead, RightClose}, true, true},
		{[]string{RightClose}, false, true},
		{[]string{RightBook, RightSetup, RightConfirm}, false, false},
		{[]string{RightSubCash}, false, false},
	} {
		cookie := b.signIn("sub-"+strings.Join(tc.rights, "-"), tc.rights...)
		w := b.do(cookie, "GET", "/api/years/2025/closing", nil)
		if (w.Code == http.StatusOK) != tc.get || (!tc.get && w.Code != http.StatusForbidden) {
			t.Errorf("%v GET: %d", tc.rights, w.Code)
		}
		// An invalid body: a right that passes gets 400, none 403.
		w = b.do(cookie, "POST", "/api/years/2025/close", map[string]any{"confirm": true})
		if want := map[bool]int{true: http.StatusBadRequest, false: http.StatusForbidden}[tc.closes]; w.Code != want {
			t.Errorf("%v POST: %d, want %d", tc.rights, w.Code, want)
		}
	}
	if n := b.query(`SELECT count(*) FROM year_closings`); n != int64(0) {
		t.Fatalf("%v", n)
	}
}

// TestClosingExportErase: /vos/export lists the closings of the subject,
// /vos/erase keeps them and names them in retained (AK 10).
func TestClosingExportErase(t *testing.T) {
	b := newClosingBooks(t)
	c := b.checklist()
	mustStatus(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusOK)
	w := b.vosCall("GET", "/vos/export?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	exp := decodeBody[struct {
		Data store.AccountExport `json:"data"`
	}](t, w)
	if len(exp.Data.YearClosings) != 1 || exp.Data.YearClosings[0].Year != 2025 || exp.Data.YearClosings[0].ClosedAt == "" {
		t.Fatalf("%s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "30000") {
		t.Fatal("export holds an amount")
	}
	w = b.vosCall("POST", "/vos/erase?"+url.Values{"subject": {"sub-kasse"}}.Encode())
	mustStatus(t, w, http.StatusOK)
	erased := decodeBody[struct {
		Retained []string `json:"retained"`
	}](t, w)
	if !slices.Contains(erased.Retained, "year_closings") {
		t.Fatalf("%s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM year_closings WHERE closed_by_sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("%v", n)
	}
}

// TestOpeningCarriedField: GET /api/accounts?year= tells a carried
// opening balance apart from one locked by entries and from a free one;
// a sub cash box sees the field only for its own accounts (F4c-i AK 9).
func TestOpeningCarriedField(t *testing.T) {
	b := newClosingBooks(t)
	c := b.checklist()
	mustStatus(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusOK)
	manual := b.createAccount(b.kasse, map[string]any{"code": "K2", "name": "Handkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+manual.ID+"/opening/2026", map[string]any{"amount_cents": 2_000}), http.StatusOK)
	booked := b.createAccount(b.kasse, map[string]any{"code": "B2", "name": "Sparkonto", "kind": "BANK"})
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+booked.ID+"/opening/2026", map[string]any{"amount_cents": 1_000}), http.StatusOK)
	b.book(b.income(booked.ID, "2026-01-02", 500))

	type flags struct{ locked, carried bool }
	read := func(cookie *http.Cookie) map[string]flags {
		w := b.do(cookie, "GET", "/api/accounts?year=2026", nil)
		mustStatus(t, w, http.StatusOK)
		out := map[string]flags{}
		for _, a := range decodeBody[accountsBody](t, w).Accounts {
			out[a.Code] = flags{a.OpeningLocked, a.OpeningCarried}
		}
		return out
	}
	got := read(b.kasse)
	for _, tc := range []struct {
		name, code string
		want       flags
	}{
		{"manual", "K2", flags{false, false}},
		{"booked", "B2", flags{true, false}},
		{"carried cash", "K1", flags{true, true}},
		{"carried bank", "B1", flags{true, true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got[tc.code] != tc.want {
				t.Errorf("%s: %+v, want %+v", tc.code, got[tc.code], tc.want)
			}
		})
	}

	b.core.SetRoles("festkasse", "kassenwart", "vorstand")
	b.core.SetMembers("festkasse", "sub-teil")
	mustStatus(t, b.do(b.kasse, "PUT", "/api/accounts/"+b.cash.ID+"/sub-cash", map[string]any{"role_ids": []string{"festkasse"}}), http.StatusOK)
	teil := read(b.signIn("sub-teil", RightSubCash))
	if len(teil) != 1 || teil["K1"] != (flags{true, true}) {
		t.Fatalf("sub cash %+v", teil)
	}
}

// TestCloseInboxOpen: a NEW entry of the year in the ledger inbox refuses
// the closing with checklist_failed and inbox_clear; once it is ignored
// and the checklist read again, the year closes (F8-v AK 2).
func TestCloseInboxOpen(t *testing.T) {
	b := newClosingBooks(t)
	k := &korb{books: b.books}
	b.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, b.do(b.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2025-01-01"}), http.StatusCreated)
	k.deliver(item(1, 1, "2025-12-20", 2_500), item(2, 1, "2026-01-02", 1_000))
	c := b.checklist()
	n := k.n(1, 1)
	for _, it := range c.Checks {
		if it.Key == "inbox_clear" && (it.OK || !slices.Equal(it.IDs, []string{strconv.FormatInt(n, 10)})) {
			t.Fatalf("%+v", it)
		}
	}
	w := b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000))
	failed := decodeBody[struct {
		Error string   `json:"error"`
		Keys  []string `json:"keys"`
	}](t, w)
	if w.Code != http.StatusConflict || failed.Error != "checklist_failed" || !slices.Equal(failed.Keys, []string{"inbox_clear"}) {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	if want := []string{strconv.FormatInt(n, 10)}; !slices.Equal(c.Inbox.New, want) || len(c.Inbox.Conflicts) != 0 || len(c.DisturbedSources) != 0 {
		t.Fatalf("inbox %+v, disturbed %v", c.Inbox, c.DisturbedSources)
	}
	p := k.proposal(n)
	mustStatus(t, k.decide(n, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": "not_ours"}), http.StatusOK)
	c = b.checklist()
	// A fetch that fails now names the source, but changes neither the
	// hash nor whether the year can be closed.
	b.core.UpdateLedgerFeed("beitraege", func(f *fakecore.LedgerFeed) { f.Status = http.StatusServiceUnavailable })
	mustStatus(t, b.do(b.kasse, "POST", "/api/inbox/fetch", map[string]any{"module": "beitraege"}), http.StatusOK)
	if d := b.checklist(); !slices.Equal(d.DisturbedSources, []string{"beitraege"}) || d.ChecklistSHA256 != c.ChecklistSHA256 {
		t.Fatalf("disturbed %v, hash changed %v", d.DisturbedSources, d.ChecklistSHA256 != c.ChecklistSHA256)
	}
	mustStatus(t, b.do(b.kasse, "POST", "/api/years/2025/close", b.closeBody(c.ChecklistSHA256, 30_000)), http.StatusOK)
}
