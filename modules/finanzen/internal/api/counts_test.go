package api

import (
	"net/http"
	"os"
	"strings"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// tillOpening is the opening balance of the till of withTill.
const tillOpening = 5_000

// withTill adds the open till T1 with tillOpening in 2026.
func (b books) withTill() store.Account {
	b.t.Helper()
	a := b.createAccount(b.kasse, map[string]any{"code": "T1", "name": "Theke", "kind": "CASH", "cash_mode": "OPEN_TILL"})
	mustStatus(b.t, b.do(b.kasse, "PUT", "/api/accounts/"+a.ID+"/opening/2026", map[string]any{"amount_cents": tillOpening}), http.StatusOK)
	return a
}

// preview is GET …/count?day= as b.kasse.
func (b books) preview(account, day string) store.CountPreview {
	b.t.Helper()
	w := b.do(b.kasse, "GET", "/api/accounts/"+account+"/count?day="+day, nil)
	mustStatus(b.t, w, http.StatusOK)
	return decodeBody[store.CountPreview](b.t, w)
}

// countBody is a count of cents in 1-euro coins and cents on day with
// book_cents and, when takings > 0, one line of the IN category.
func (b books) countBody(day string, book, cents, takings int64) map[string]any {
	body := map[string]any{"counted_on": day, "book_cents": book, "denominations": map[string]int64{"100": cents / 100, "1": cents % 100}}
	if takings > 0 {
		body["lines"] = []map[string]any{{"area": "WGB", "category_id": b.cat.in, "amount_cents": takings}}
	}
	return body
}

// count posts a count of cents after a preview and returns the answer
// 201.
func (b books) count(account, day string, cents int64) store.Count {
	b.t.Helper()
	book := b.preview(account, day).BookCents
	w := b.do(b.kasse, "POST", "/api/accounts/"+account+"/counts", b.countBody(day, book, cents, cents-book))
	mustStatus(b.t, w, http.StatusCreated)
	return decodeBody[store.Count](b.t, w)
}

// TestCountFlow: preview, count with takings, list, single count and
// report; the chain stays complete and the overview counts the takings;
// the answer has no sub and the log no amounts, texts or numbers
// (AK 3, 10, 11).
func TestCountFlow(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	expense := b.book(map[string]any{"kind": "OUT", "account_id": till.ID, "booked_on": "2026-11-24", "text": "Eiswürfel Großmarkt",
		"lines": []map[string]any{{"area": "WGB", "category_id": b.cat.out, "amount_cents": 1_234}}})[0]
	p := b.preview(till.ID, "2026-11-24")
	if p.BookCents != tillOpening-1_234 || p.OutCents != 1_234 || p.Mode != store.CashOpenTill || len(p.Denominations) != 15 || p.LastCountedOn != nil {
		t.Fatalf("%+v", p)
	}
	c := b.count(till.ID, "2026-11-24", 98_765)
	if c.Entry == nil || c.Entry.DocNo != "T1-2026-0002" || c.Entry.Kind != store.KindTakings || c.DiffCents != 98_765-p.BookCents {
		t.Fatalf("%+v", c)
	}
	chain := decodeBody[store.ChainResult](t, b.do(b.kasse, "GET", "/api/years/2026/chain", nil))
	if chain.State != store.ChainComplete {
		t.Fatalf("%+v", chain)
	}
	o := decodeBody[overviewView](t, b.do(b.kasse, "GET", "/api/years/2026/overview", nil))
	if o.Totals.InCents != c.DiffCents {
		t.Fatalf("overview %+v", o.Totals)
	}
	w := b.do(b.kasse, "GET", "/api/accounts/"+till.ID+"/counts?year=2026", nil)
	mustStatus(t, w, http.StatusOK)
	if list := decodeBody[countsView](t, w).Counts; len(list) != 1 || list[0].ID != c.ID {
		t.Fatalf("%s", w.Body.String())
	}
	w = b.do(b.kasse, "GET", "/api/accounts/"+till.ID+"/counts/"+c.ID, nil)
	mustStatus(t, w, http.StatusOK)
	for _, bad := range []string{"sub-kasse", "counted_by", "retain_until", "after_seq"} {
		if strings.Contains(w.Body.String(), bad) {
			t.Errorf("count has %q: %s", bad, w.Body.String())
		}
	}
	w = b.do(b.kasse, "GET", "/api/accounts/"+till.ID+"/counts/"+c.ID+"/report", nil)
	mustStatus(t, w, http.StatusOK)
	h := w.Header()
	if h.Get("Content-Security-Policy") != printout.CSP || !strings.HasPrefix(printout.CSP, "default-src 'none'") ||
		h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" || !strings.HasPrefix(h.Get("Content-Type"), "text/html") {
		t.Fatalf("headers %v", h)
	}
	page := w.Body.String()
	for _, want := range []string{printout.DayTitle, expense.DocNo, "Eiswürfel Großmarkt", "12,34 €", c.Entry.DocNo, c.Hash, printout.NoTill} {
		if !strings.Contains(page, want) {
			t.Errorf("report lacks %q", want)
		}
	}
	if strings.Contains(page, "sub-kasse") {
		t.Error("report names the sub")
	}
	if n := b.query(`SELECT count(*) FROM audit_log WHERE action = 'COUNT_SAVED' AND object_id = ? AND detail = 'TAKINGS'`, c.ID); n != int64(1) {
		t.Fatalf("audit %v", n)
	}
	logs := b.logs.String()
	for _, bad := range []string{"98765", "987,65", "1234", "Eiswürfel", "Tageslosung", c.Entry.DocNo, expense.DocNo, "T1-2026", "sub-kasse"} {
		if strings.Contains(logs, bad) {
			t.Errorf("log holds %q", bad)
		}
	}
	if !strings.Contains(logs, `"route":"/api/accounts/{id}/counts"`) {
		t.Errorf("no log line of the count: %s", logs)
	}
}

// TestCountErrors: the answers of preview and count (AK 2, 4, 5, 6).
func TestCountErrors(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	b.count(till.ID, "2026-11-10", tillOpening)
	path := "/api/accounts/" + till.ID + "/counts"
	for _, tc := range []struct {
		name   string
		target string
		body   map[string]any
		status int
		code   string
	}{
		{"unknown denomination", path, map[string]any{"counted_on": "2026-11-11", "book_cents": tillOpening, "denominations": map[string]int64{"300": 1}}, 400, "invalid"},
		{"negative pieces", path, map[string]any{"counted_on": "2026-11-11", "book_cents": tillOpening, "denominations": map[string]int64{"100": -1}}, 400, "invalid"},
		{"no book_cents", path, map[string]any{"counted_on": "2026-11-11", "denominations": map[string]int64{"100": 50}}, 400, "invalid"},
		{"unknown field", path, map[string]any{"counted_on": "2026-11-11", "book_cents": tillOpening, "denominations": map[string]int64{"100": 50}, "witness_sub": "x"}, 400, "invalid"},
		{"lines not the difference", path, b.countBody("2026-11-11", tillOpening, 6_000, 999), 400, "invalid"},
		{"takings negative", path, b.countBody("2026-11-11", tillOpening, 4_000, 0), 409, "takings_negative"},
		{"future", path, b.countBody("2026-11-26", tillOpening, tillOpening, 0), 400, "invalid"},
		{"before the last count", path, b.countBody("2026-11-09", tillOpening, tillOpening, 0), 409, "count_order"},
		{"bank", "/api/accounts/" + b.bank.ID + "/counts", b.countBody("2026-11-11", 0, 0, 0), 409, "not_cash"},
		{"unknown account", "/api/accounts/" + store.NewUUID() + "/counts", b.countBody("2026-11-11", 0, 0, 0), 404, "not_found"},
		{"no fiscal year", path, b.countBody("2025-12-31", tillOpening, tillOpening, 0), 422, "year_not_open"},
	} {
		w := b.do(b.kasse, "POST", tc.target, tc.body)
		if w.Code != tc.status || !strings.Contains(w.Body.String(), `"error":"`+tc.code+`"`) {
			t.Errorf("%s: %d %s, want %d %s", tc.name, w.Code, w.Body.String(), tc.status, tc.code)
		}
	}
	w := b.do(b.kasse, "POST", path, b.countBody("2026-11-11", 1, tillOpening, 0))
	if w.Code != http.StatusConflict || w.Body.String() != `{"book_cents":5000,"error":"count_changed"}`+"\n" {
		t.Fatalf("changed: %d %s", w.Code, w.Body.String())
	}
	for _, tc := range []struct {
		name, target string
		status       int
		code         string
	}{
		{"preview bank", "/api/accounts/" + b.bank.ID + "/count?day=2026-11-11", 409, "not_cash"},
		{"preview unknown", "/api/accounts/" + store.NewUUID() + "/count?day=2026-11-11", 404, "not_found"},
		{"preview no day", "/api/accounts/" + till.ID + "/count", 400, "invalid"},
		{"preview two days", "/api/accounts/" + till.ID + "/count?day=2026-11-11&day=2026-11-12", 400, "invalid"},
		{"list no year", "/api/accounts/" + till.ID + "/counts", 400, "invalid"},
		{"list unknown year", "/api/accounts/" + till.ID + "/counts?year=2030", 404, "year_not_found"},
		{"count unknown", "/api/accounts/" + till.ID + "/counts/" + store.NewUUID(), 404, "not_found"},
	} {
		wantError(t, b.do(b.kasse, "GET", tc.target, nil), tc.status, tc.code)
	}

	// LEDGER: a difference without reason is invalid, with one it books.
	ledger := "/api/accounts/" + b.cash.ID + "/counts"
	body := b.countBody("2026-11-11", cashOpening, cashOpening+100, 0)
	wantError(t, b.do(b.kasse, "POST", ledger, body), http.StatusBadRequest, "invalid")
	body["reason"] = "Wechselgeld"
	body["lines"] = []map[string]any{{"area": "IDEELL", "category_id": b.cat.out, "amount_cents": 100}}
	wantError(t, b.do(b.kasse, "POST", ledger, body), http.StatusUnprocessableEntity, "category_direction")
	body["lines"] = []map[string]any{{"area": "IDEELL", "category_id": b.cat.both, "amount_cents": 100}}
	w = b.do(b.kasse, "POST", ledger, body)
	mustStatus(t, w, http.StatusCreated)
	if c := decodeBody[store.Count](t, w); c.Entry == nil || c.Entry.Kind != store.KindIn || c.Reason == nil || *c.Reason != "Wechselgeld" {
		t.Fatalf("%s", w.Body.String())
	}
	// The till inactive: account_inactive.
	b.setActive(b.kasse, "/api/accounts/"+till.ID, false)
	wantError(t, b.do(b.kasse, "POST", path, b.countBody("2026-11-11", tillOpening, tillOpening, 0)), http.StatusConflict, "account_inactive")
}

// TestCountClosedYear: a count into a closed year is year_closed (AK 6).
func TestCountClosedYear(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	b.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2026`)
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+till.ID+"/counts", b.countBody("2026-11-11", tillOpening, tillOpening, 0)),
		http.StatusConflict, "year_closed")
}

// TestCountRestoreLock: a count waits for the confirmation of a restore
// (AK 6).
func TestCountRestoreLock(t *testing.T) {
	b, marker := restoreBooks(t)
	till := b.withTill()
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantError(t, b.do(b.kasse, "POST", "/api/accounts/"+till.ID+"/counts", b.countBody("2026-11-11", tillOpening, tillOpening, 0)),
		http.StatusConflict, "restore_unconfirmed")
}

// TestDayCountedRoutes: after a count of the till on D, booking, booking
// a draft and reversing before D answer day_counted, also for a half of a
// transfer; on D and on other accounts it works; reversing the takings on
// D and counting again books the right takings (AK 7).
func TestDayCountedRoutes(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	early := b.book(b.income(till.ID, "2026-11-01", 100))[0]
	first := b.count(till.ID, "2026-11-10", 6_100)
	before := b.income(till.ID, "2026-11-09", 100)
	wantError(t, b.do(b.kasse, "POST", "/api/entries", before), http.StatusConflict, "day_counted")
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.transfer(b.bank.ID, till.ID, "2026-11-09", 100)), http.StatusConflict, "day_counted")
	wantError(t, b.do(b.kasse, "POST", "/api/entries", b.transfer(till.ID, b.bank.ID, "2026-11-09", 100)), http.StatusConflict, "day_counted")
	w := b.do(b.kasse, "POST", "/api/drafts", map[string]any{"account_id": till.ID, "payload": map[string]any{"text": "Spende"}})
	mustStatus(t, w, http.StatusCreated)
	before["draft_id"] = decodeBody[store.Draft](t, w).ID
	wantError(t, b.do(b.kasse, "POST", "/api/entries", before), http.StatusConflict, "day_counted")
	wantError(t, b.reverse(early.ID, map[string]any{"booked_on": "2026-11-09", "reason": "Irrtum"}), http.StatusConflict, "day_counted")
	b.book(b.income(till.ID, "2026-11-10", 100))
	b.book(b.income(b.cash.ID, "2026-11-09", 100))
	b.book(b.transfer(b.bank.ID, b.cash.ID, "2026-11-09", 100))

	w = b.reverse(first.Entry.ID, map[string]any{"booked_on": "2026-11-10", "reason": "Losung falsch gezählt"})
	mustStatus(t, w, http.StatusCreated)
	second := b.count(till.ID, "2026-11-10", 6_000)
	// 5.000 + 100 + 100 at D: the takings are 6.000 − 5.200.
	if second.DiffCents != 800 || second.Entry == nil {
		t.Fatalf("%+v", second)
	}
	o := decodeBody[overviewView](t, b.do(b.kasse, "GET", "/api/years/2026/overview", nil))
	if o.Totals.InCents != 100+100+100+800 {
		t.Fatalf("overview %+v", o.Totals)
	}
}

// TestConcurrentCounts: two counts with the same book_cents at once give
// one 201 and one count_changed (AK 8).
func TestConcurrentCounts(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	body := b.countBody("2026-11-24", tillOpening, tillOpening+1_000, 1_000)
	codes := make([]int, 2)
	var wg sync.WaitGroup
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = b.do(b.kasse, "POST", "/api/accounts/"+till.ID+"/counts", body).Code
		}()
	}
	wg.Wait()
	if codes[0]+codes[1] != http.StatusCreated+http.StatusConflict {
		t.Fatalf("codes %v", codes)
	}
	if n := b.query(`SELECT count(*) FROM cash_counts`); n != int64(1) {
		t.Fatalf("%v counts", n)
	}
}

// TestCountRights: reading needs finanzen.lesen, preview and counting
// finanzen.buchen; a count under another account is 404 (AK 9).
func TestCountRights(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	c := b.count(till.ID, "2026-11-20", tillOpening)
	reader := b.signIn("sub-vorstand", RightRead)
	booker := b.signIn("sub-buchen", RightBook)
	setup := b.signIn("sub-setup", RightSetup)
	base := "/api/accounts/" + till.ID
	for _, tc := range []struct {
		method, target string
		body           map[string]any
		right          string
		ok             int
	}{
		{"GET", base + "/count?day=2026-11-21", nil, RightBook, 200},
		{"POST", base + "/counts", b.countBody("2026-11-21", tillOpening, tillOpening, 0), RightBook, 201},
		{"GET", base + "/counts?year=2026", nil, RightRead, 200},
		{"GET", base + "/counts/" + c.ID, nil, RightRead, 200},
		{"GET", base + "/counts/" + c.ID + "/report", nil, RightRead, 200},
	} {
		for _, who := range []struct {
			cookie *http.Cookie
			right  string
		}{{reader, RightRead}, {booker, RightBook}, {setup, RightSetup}} {
			w := b.do(who.cookie, tc.method, tc.target, tc.body)
			want := http.StatusForbidden
			if who.right == tc.right {
				want = tc.ok
			}
			if w.Code != want {
				t.Errorf("%s %s as %s: %d, want %d", tc.method, tc.target, who.right, w.Code, want)
			}
		}
		wantError(t, b.do(nil, tc.method, tc.target, tc.body), http.StatusUnauthorized, "unauthorized")
	}
	for _, target := range []string{"/api/accounts/" + b.cash.ID + "/counts/" + c.ID, "/api/accounts/" + b.cash.ID + "/counts/" + c.ID + "/report"} {
		wantError(t, b.do(reader, "GET", target, nil), http.StatusNotFound, "not_found")
	}
}

// TestCountExportErase: export lists the counts of the account without
// amounts; erase keeps counted_by_sub and names cash_counts (AK 11).
func TestCountExportErase(t *testing.T) {
	b := newBooks(t)
	till := b.withTill()
	c := b.count(till.ID, "2026-11-20", 7_777)
	w := b.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	d := decodeBody[exportDoc[store.AccountExport]](t, w).Data
	if len(d.CashCounts) != 1 || d.CashCounts[0] != (store.CountRef{ID: c.ID, AccountID: till.ID, CountedOn: "2026-11-20"}) {
		t.Fatalf("%s", w.Body.String())
	}
	// No amount anywhere in the export: no key ends in _cents.
	var walk func(v any)
	walk = func(v any) {
		switch v := v.(type) {
		case map[string]any:
			for k, x := range v {
				if strings.HasSuffix(k, "_cents") || k == "denominations" {
					t.Errorf("export holds %s", k)
				}
				walk(x)
			}
		case []any:
			for _, x := range v {
				walk(x)
			}
		}
	}
	walk(decodeBody[any](t, w))
	w = b.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"cash_counts"`) {
		t.Fatalf("erase %s", w.Body.String())
	}
	if n := b.query(`SELECT count(*) FROM cash_counts WHERE counted_by_sub = 'sub-kasse'`); n != int64(1) {
		t.Fatalf("counted_by_sub %v", n)
	}
}
