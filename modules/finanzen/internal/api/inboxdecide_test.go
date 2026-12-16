package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// korbText is the text of the source in these tests; it must never reach
// a log.
const korbText = "Beitragseinzug Quartal Hilde"

// korb is a set-up for the decisions of the ledger inbox: years 2025 and
// 2026 open, the cash box K1 and the bank account B1, the catalog, the
// source beitraege connected from 2025-01-01 and its feed.
type korb struct {
	books
	seq  int64
	feed []fakecore.LedgerEntry
}

func newKorb(t *testing.T) *korb {
	t.Helper()
	return newKorbOn(t, newEnv(t, "2026-11-25"))
}

func newKorbOn(t *testing.T, e *env) *korb {
	t.Helper()
	k := &korb{books: books{env: e, kasse: e.signIn("sub-kasse", allRights...)}}
	e.openYears(k.kasse, 2025, 2026)
	k.cash = e.createAccount(k.kasse, map[string]any{"code": "K1", "name": "Barkasse", "kind": "CASH", "cash_mode": "LEDGER"})
	k.bank = e.createAccount(k.kasse, map[string]any{"code": "B1", "name": "Girokonto", "kind": "BANK"})
	mustStatus(t, e.do(k.kasse, "PUT", "/api/accounts/"+k.cash.ID+"/opening/2026", map[string]any{"amount_cents": cashOpening}), http.StatusOK)
	k.cat = e.seedCatalog(k.kasse)
	e.core.SetLedgerSources(ledgerSource("beitraege", true))
	mustStatus(t, e.do(k.kasse, "POST", "/api/inbox/sources", map[string]any{"module": "beitraege", "cutoff_on": "2025-01-01"}), http.StatusCreated)
	return k
}

func korbID(n int) string { return fmt.Sprintf("10000000-0000-4000-8000-%012d", n) }

// item is entry n of the source in revision rev: an income of cents on
// day for the bank, category donations.
func item(n, rev int, day string, cents int64) fakecore.LedgerEntry {
	return fakecore.LedgerEntry{ID: korbID(n), Rev: rev, Kind: "fees.collection", Date: day, Direction: "IN", AmountCents: cents,
		AccountHint: "BANK", CategoryHint: "donations", Text: korbText, Count: 3}
}

// deliver appends entries to the feed and fetches it.
func (k *korb) deliver(entries ...fakecore.LedgerEntry) {
	k.t.Helper()
	for _, e := range entries {
		k.seq++
		e.Seq = k.seq
		k.feed = append(k.feed, e)
	}
	k.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: inboxEpoch, Entries: k.feed})
	w := k.do(k.kasse, "POST", "/api/inbox/fetch", map[string]any{"module": "beitraege"})
	mustStatus(k.t, w, http.StatusOK)
	if strings.Contains(w.Body.String(), `"error"`) {
		k.t.Fatalf("%s", w.Body.String())
	}
}

// n is the row of entry n in revision rev.
func (k *korb) n(n, rev int) int64 {
	k.t.Helper()
	return k.query(`SELECT n FROM ledger_inbox WHERE id = ? AND rev = ?`, korbID(n), rev).(int64)
}

func (k *korb) proposal(n int64) store.InboxProposal {
	k.t.Helper()
	w := k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", n), nil)
	mustStatus(k.t, w, http.StatusOK)
	return decodeBody[store.InboxProposal](k.t, w)
}

// bookBody books the row p on account with one line of cents.
func (k *korb) bookBody(p store.InboxProposal, account string, cents int64) map[string]any {
	return map[string]any{"payload_sha256": p.PayloadSHA256, "account_id": account,
		"lines": []map[string]any{{"area": "IDEELL", "category_id": k.cat.in, "amount_cents": cents}}}
}

func (k *korb) decide(n int64, action string, body map[string]any) *httptest.ResponseRecorder {
	k.t.Helper()
	return k.do(k.kasse, "POST", fmt.Sprintf("/api/inbox/%d/%s", n, action), body)
}

// bookRow books the row n as proposed on the bank and returns the entry.
func (k *korb) bookRow(n int64) store.Entry {
	k.t.Helper()
	p := k.proposal(n)
	w := k.decide(n, "book", k.bookBody(p, k.bank.ID, p.AmountCents))
	mustStatus(k.t, w, http.StatusCreated)
	return *decodeBody[store.InboxDecision](k.t, w).Entry
}

// TestInboxDecisionRoutes: the table of routes holds the rights of F8-ii,
// F8-ii-b, F8-ii-d and F8-ii-e, no route of the inbox opens to a sub cash box; reading needs lesen,
// deciding lesen and buchen (AK 2, 4).
func TestInboxDecisionRoutes(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100))
	n := k.n(1, 1)
	readBook := []string{RightRead, RightBook}
	want := map[string][]string{
		"GET /api/inbox/sources": {RightRead}, "GET /api/inbox/summary": {RightRead}, "POST /api/inbox/sources": readBook, "POST /api/inbox/fetch": readBook, "GET /api/inbox": {RightRead},
		"GET /api/inbox/{n}": {RightRead}, "GET /api/inbox/{n}/candidates": {RightRead}, "POST /api/inbox/{n}/book": readBook, "POST /api/inbox/{n}/match": readBook,
		"POST /api/inbox/{n}/ignore": readBook, "POST /api/inbox/{n}/conflict": readBook,
		"POST /api/inbox/sources/{module}/cutoff": readBook, "POST /api/inbox/{n}/reopen": readBook,
		"POST /api/inbox/{n}/unlink": readBook, "POST /api/inbox/sources/{module}/disconnect": readBook,
	}
	for _, rt := range k.srv.routes() {
		if !strings.Contains(rt.pattern, "/api/inbox") {
			continue
		}
		rights, ok := want[rt.pattern]
		if !ok {
			t.Errorf("route %s not in the table of the test", rt.pattern)
			continue
		}
		delete(want, rt.pattern)
		got := rt.allRights
		if len(got) == 0 {
			got = []string{rt.right}
		}
		if !slices.Equal(got, rights) || len(rt.anyRight) > 0 || rt.partial != partialDeny {
			t.Errorf("%s: %+v", rt.pattern, rt)
		}
	}
	for p := range want {
		t.Errorf("route %s missing", p)
	}
	reader := k.signIn("sub-reader", RightRead)
	booker := k.signIn("sub-booker", RightBook)
	partial := k.signIn("sub-partial", RightSubCash, RightBook, RightRead)
	partialOnly := k.signIn("sub-teilkasse", RightSubCash, RightBook)
	for _, path := range []string{fmt.Sprintf("/api/inbox/%d", n), fmt.Sprintf("/api/inbox/%d/candidates", n)} {
		mustStatus(t, k.do(reader, "GET", path, nil), http.StatusOK)
		wantError(t, k.do(partialOnly, "GET", path, nil), http.StatusForbidden, "forbidden")
		wantError(t, k.do(booker, "GET", path, nil), http.StatusForbidden, "forbidden")
	}
	for _, action := range []string{"book", "match", "ignore", "conflict", "reopen", "unlink", "cutoff", "disconnect"} {
		target := fmt.Sprintf("/api/inbox/%d/%s", n, action)
		if action == "cutoff" || action == "disconnect" {
			target = "/api/inbox/sources/beitraege/" + action
		}
		for _, c := range []*http.Cookie{reader, booker, partialOnly} {
			wantError(t, k.do(c, "POST", target, map[string]any{}), http.StatusForbidden, "forbidden")
		}
		// With lesen and buchen beside teilkasse the rights decide.
		if w := k.do(partial, "POST", target, map[string]any{"x": 1}); w.Code == http.StatusForbidden {
			t.Errorf("%s: %d", target, w.Code)
		}
	}
	if s := k.query(`SELECT state FROM ledger_inbox WHERE n = ?`, n); s != "NEW" {
		t.Fatalf("state %v", s)
	}
	wantError(t, k.do(reader, "GET", "/api/inbox/999", nil), http.StatusNotFound, "not_found")
	wantError(t, k.do(reader, "GET", "/api/inbox/abc", nil), http.StatusNotFound, "not_found")
	wantError(t, k.do(reader, "GET", "/api/inbox/0", nil), http.StatusNotFound, "not_found")
	wantError(t, k.decide(999, "ignore", map[string]any{"payload_sha256": "x", "reason": "not_ours"}), http.StatusNotFound, "not_found")
}

// TestInboxProposalAPI: the proposal of GET /api/inbox/{n} by its rules,
// one case each (AK 2).
func TestInboxProposalAPI(t *testing.T) {
	type check func(k *korb, p store.InboxProposal) string
	str := func(v *string) string {
		if v == nil {
			return "<nil>"
		}
		return *v
	}
	for _, tc := range []struct {
		name  string
		setup func(k *korb) int64
		check check
	}{
		{"the only bank account, category and area from the catalog", func(k *korb) int64 {
			k.deliver(item(1, 1, "2026-03-02", 100))
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			l := p.Proposal.Lines
			if str(p.Proposal.AccountID) != k.bank.ID || p.Proposal.Kind != "IN" || str(p.Proposal.BookedOn) != "2026-03-02" || p.Proposal.Text != korbText ||
				len(l) != 1 || str(l[0].CategoryID) != k.cat.in || str(l[0].Area) != "IDEELL" || l[0].AmountCents != 100 || l[0].CostCenterID != nil ||
				p.Proposal.ClosedYear || p.Proposal.Future || p.Proposal.LineKeyEntry != nil || len(p.Proposal.Duplicates) != 0 ||
				p.Proposal.Reverse != nil || p.Proposal.Locked != nil {
				return "proposal"
			}
			return ""
		}},
		{"area from the hint, cash account", func(k *korb) int64 {
			e := item(1, 1, "2026-03-02", 100)
			e.AreaHint, e.AccountHint = "VV", "CASH"
			k.deliver(e)
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.AccountID) != k.cash.ID || str(p.Proposal.Lines[0].Area) != "VV" {
				return "account or area"
			}
			return ""
		}},
		{"unknown, inactive or other direction of category", func(k *korb) int64 {
			a, b, c := item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 100), item(3, 1, "2026-03-02", 100)
			a.CategoryHint, b.CategoryHint, c.CategoryHint = "unknown", "bar_sales", "insurance"
			k.deliver(a, b, c)
			for _, n := range []int{1, 2} {
				if p := k.proposal(k.n(n, 1)); p.Proposal.Lines[0].CategoryID != nil || p.Proposal.Lines[0].Area != nil {
					k.t.Errorf("id %d: %+v", n, p.Proposal.Lines)
				}
			}
			return k.n(3, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if p.Proposal.Lines[0].CategoryID != nil || p.Proposal.Lines[0].Area != nil {
				return "category"
			}
			return ""
		}},
		{"two bank accounts: none", func(k *korb) int64 {
			k.createAccount(k.kasse, map[string]any{"code": "B2", "name": "Sparkonto", "kind": "BANK"})
			k.deliver(item(1, 1, "2026-03-02", 100))
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if p.Proposal.AccountID != nil {
				return "account"
			}
			return ""
		}},
		{"two bank accounts: the last booked of the source and kind", func(k *korb) int64 {
			b2 := k.createAccount(k.kasse, map[string]any{"code": "B2", "name": "Sparkonto", "kind": "BANK"})
			k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-03", 200))
			p := k.proposal(k.n(1, 1))
			mustStatus(k.t, k.decide(p.N, "book", k.bookBody(p, b2.ID, 100)), http.StatusCreated)
			return k.n(2, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.AccountID) == k.bank.ID || p.Proposal.AccountID == nil {
				return "account " + str(p.Proposal.AccountID)
			}
			return ""
		}},
		{"last booked account inactive: none", func(k *korb) int64 {
			b2 := k.createAccount(k.kasse, map[string]any{"code": "B2", "name": "Sparkonto", "kind": "BANK"})
			k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-03", 200))
			p := k.proposal(k.n(1, 1))
			mustStatus(k.t, k.decide(p.N, "book", k.bookBody(p, b2.ID, 100)), http.StatusCreated)
			mustStatus(k.t, k.do(k.kasse, "PATCH", "/api/accounts/"+b2.ID, map[string]any{"active": false}), http.StatusOK)
			return k.n(2, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.AccountID) != k.bank.ID {
				return "account " + str(p.Proposal.AccountID)
			}
			return ""
		}},
		{"closed year", func(k *korb) int64 {
			k.deliver(item(1, 1, "2025-12-30", 100))
			k.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`)
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if p.Proposal.BookedOn != nil || !p.Proposal.ClosedYear || p.Proposal.Future {
				return "closed year"
			}
			return ""
		}},
		{"future day", func(k *korb) int64 {
			k.deliver(item(1, 1, "2026-12-01", 100))
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if p.Proposal.BookedOn != nil || p.Proposal.ClosedYear || !p.Proposal.Future {
				return "future"
			}
			return ""
		}},
		{"duplicates and line_key", func(k *korb) int64 {
			a, b := item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-04", 100)
			a.BankRef, b.BankRef = map[string]string{"line_key": "bank-7"}, map[string]string{"line_key": "bank-7"}
			k.deliver(a, b)
			k.bookRow(k.n(1, 1))
			for _, day := range []string{"2026-03-01", "2026-03-07", "2026-03-08"} {
				k.book(k.income(k.bank.ID, day, 100))
			}
			return k.n(2, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if p.Proposal.LineKeyEntry == nil || p.Proposal.LineKeyEntry.DocNo != "B1-2026-0001" || len(p.Proposal.Duplicates) != 2 ||
				p.Proposal.Duplicates[0].BookedOn != "2026-03-01" || p.Proposal.Duplicates[1].BookedOn != "2026-03-07" ||
				p.Proposal.Duplicates[0].AccountID != k.bank.ID || p.Proposal.Duplicates[0].ID == "" {
				return fmt.Sprintf("%+v %+v", p.Proposal.LineKeyEntry, p.Proposal.Duplicates)
			}
			return ""
		}},
		{"locked: decided", func(k *korb) int64 {
			k.deliver(item(1, 1, "2026-03-02", 100))
			k.bookRow(k.n(1, 1))
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.Locked) != "decided" || p.State != "BOOKED" || p.EntryID == nil || p.Proposal.Reverse != nil {
				return "locked " + str(p.Proposal.Locked)
			}
			return ""
		}},
		{"locked: conflict", func(k *korb) int64 {
			k.deliver(item(1, 1, "2026-03-02", 100))
			other := item(1, 1, "2026-03-02", 100)
			other.Count = 4
			k.deliver(other)
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.Locked) != "conflict" || p.ConflictSHA256 == nil || p.ConflictDecidedAt != nil {
				return "locked " + str(p.Proposal.Locked)
			}
			return ""
		}},
		{"locked: old revision", func(k *korb) int64 {
			k.deliver(item(1, 1, "2026-03-02", 100), item(1, 2, "2026-03-02", 120))
			return k.n(1, 1)
		}, func(k *korb, p store.InboxProposal) string {
			if str(p.Proposal.Locked) != "old_rev" {
				return "locked " + str(p.Proposal.Locked)
			}
			return ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := newKorb(t)
			n := tc.setup(k)
			if msg := tc.check(k, k.proposal(n)); msg != "" {
				t.Errorf("%s: %s", msg, k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d", n), nil).Body.String())
			}
		})
	}
}

// TestInboxBookAPI: a booking from the inbox has source LEDGER,
// ledger_ref and line_key, keeps the chain whole, sets the row BOOKED
// and writes ENTRY_BOOKED/LEDGER and INBOX_DECIDED/BOOKED; every refusal
// leaves nothing behind and uses no number (AK 3, 4).
func TestInboxBookAPI(t *testing.T) {
	k := newKorb(t)
	e := item(1, 1, "2026-03-02", 12345)
	e.BankRef = map[string]string{"msg_id": "VOS-1", "line_key": "bank-1"}
	k.deliver(e, item(2, 1, "2025-12-30", 500))
	k.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`)
	n := k.n(1, 1)
	p := k.proposal(n)
	lines := func(ls ...map[string]any) map[string]any {
		b := k.bookBody(p, k.bank.ID, 0)
		b["lines"] = ls
		return b
	}
	with := func(key string, v any) map[string]any {
		b := k.bookBody(p, k.bank.ID, 12345)
		b[key] = v
		return b
	}
	for _, tc := range []struct {
		name   string
		body   map[string]any
		status int
		code   string
	}{
		{"no area", lines(map[string]any{"category_id": k.cat.in, "amount_cents": 12345}), 400, "invalid"},
		{"no category", lines(map[string]any{"area": "IDEELL", "amount_cents": 12345}), 400, "invalid"},
		{"no lines", lines(), 400, "invalid"},
		{"sum", lines(map[string]any{"area": "IDEELL", "category_id": k.cat.in, "amount_cents": 12344}), 400, "amount_mismatch"},
		{"sum of two lines", lines(map[string]any{"area": "IDEELL", "category_id": k.cat.in, "amount_cents": 12000},
			map[string]any{"area": "VV", "category_id": k.cat.in, "amount_cents": 346}), 400, "amount_mismatch"},
		{"day before the entry", with("booked_on", "2026-03-01"), 400, "invalid"},
		{"empty day", with("booked_on", ""), 400, "invalid"},
		{"empty text", with("text", ""), 400, "invalid"},
		{"no account", with("account_id", ""), 400, "invalid"},
		{"unknown field", with("x", 1), 400, "invalid"},
		{"hash", with("payload_sha256", strings.Repeat("0", 64)), 409, "payload_mismatch"},
		{"category of the other direction", lines(map[string]any{"area": "IDEELL", "category_id": k.cat.out, "amount_cents": 12345}), 422, "category_direction"},
		{"unknown account", with("account_id", store.NewUUID()), 422, "unknown_account"},
		{"day after today", with("booked_on", "2026-11-26"), 400, "invalid"},
	} {
		if w := k.decide(n, "book", tc.body); w.Code != tc.status || !strings.Contains(w.Body.String(), `"`+tc.code+`"`) {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body.String())
		}
	}
	closed := k.n(2, 1)
	pc := k.proposal(closed)
	wantError(t, k.decide(closed, "book", k.bookBody(pc, k.bank.ID, 500)), http.StatusConflict, "year_closed")
	if n := k.query(`SELECT count(*) FROM entries`); n != int64(0) {
		t.Fatalf("%v entries after refusals", n)
	}
	reader := k.signIn("sub-reader", RightRead)
	wantError(t, k.do(reader, "POST", fmt.Sprintf("/api/inbox/%d/book", n), k.bookBody(p, k.bank.ID, 12345)), http.StatusForbidden, "forbidden")

	w := k.decide(n, "book", with("text", "Beiträge März"))
	mustStatus(t, w, http.StatusCreated)
	got := decodeBody[store.InboxDecision](t, w)
	en := got.Entry
	if en == nil || en.Source != "LEDGER" || en.LedgerRef == nil || *en.LedgerRef != "beitraege/"+korbID(1)+"/1" || en.LineKey == nil ||
		*en.LineKey != "bank-1" || en.DocNo != "B1-2026-0001" || en.Text != "Beiträge März" || en.BookedOn != "2026-03-02" || !en.Late ||
		got.Item.State != "BOOKED" || got.Item.EntryID == nil || *got.Item.EntryID != en.ID || got.Item.DecidedAt == nil ||
		got.Item.RetainUntil != "2036-12-31" {
		t.Fatalf("%s", w.Body.String())
	}
	if strings.Contains(w.Body.String(), "sub-kasse") {
		t.Fatal("sub in the answer")
	}
	// The year closed: a day in the open year books.
	b := k.bookBody(pc, k.bank.ID, 500)
	b["booked_on"] = "2026-01-02"
	w = k.decide(closed, "book", b)
	mustStatus(t, w, http.StatusCreated)
	if en := decodeBody[store.InboxDecision](t, w).Entry; en.DocNo != "B1-2026-0002" || en.BookedOn != "2026-01-02" {
		t.Fatalf("%s", w.Body.String())
	}
	for q, want := range map[string]int64{
		`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'LEDGER' AND sub = 'sub-kasse'`:                                       2,
		`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'BOOKED' AND object_id = 'beitraege/` + korbID(1) + `/1'`:            1,
		`SELECT count(*) FROM ledger_inbox WHERE state = 'BOOKED' AND decided_by_sub = 'sub-kasse'`:                                                      2,
		`SELECT count(*) FROM audit_log WHERE detail LIKE '%12345%' OR object_id LIKE '%12345%' OR detail LIKE '%Beitrag%' OR object_id LIKE '%bank-1%'`: 0,
	} {
		if got := k.query(q); got != want {
			t.Errorf("%s: %v", q, got)
		}
	}
	res := decodeBody[store.ChainResult](t, k.do(k.kasse, "GET", "/api/years/2026/chain", nil))
	if res.State != "complete" || res.Count != 2 {
		t.Fatalf("chain %+v", res)
	}
	wantError(t, k.decide(n, "book", k.bookBody(p, k.bank.ID, 12345)), http.StatusConflict, "inbox_decided")
	wantError(t, k.decide(n, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": "not_ours"}), http.StatusConflict, "inbox_decided")
	wantError(t, k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": en.ID}), http.StatusConflict, "inbox_decided")
	for _, secret := range []string{"12345", "123,45", korbText, "bank-1", "VOS-1", "Beiträge"} {
		if strings.Contains(k.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestInboxBookParallel: two bookings of the same row at once give one
// entry, the other answers 409 inbox_decided (AK 3).
func TestInboxBookParallel(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100))
	n := k.n(1, 1)
	p := k.proposal(n)
	var wg sync.WaitGroup
	results := make(chan *httptest.ResponseRecorder, 2)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results <- k.decide(n, "book", k.bookBody(p, k.bank.ID, 100))
		}()
	}
	wg.Wait()
	close(results)
	var codes []int
	for w := range results {
		codes = append(codes, w.Code)
		if w.Code == http.StatusConflict && !strings.Contains(w.Body.String(), `"inbox_decided"`) {
			t.Errorf("%s", w.Body.String())
		}
	}
	slices.Sort(codes)
	if !slices.Equal(codes, []int{http.StatusCreated, http.StatusConflict}) {
		t.Fatalf("%v", codes)
	}
	if got := k.query(`SELECT count(*) || '-' || max(number) FROM entries`); got != "1-1" {
		t.Fatalf("%v", got)
	}
}

// TestInboxRestoreLock: no decision while a restore is unconfirmed (AK 4).
func TestInboxRestoreLock(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	k := newKorbOn(t, newEnvAt(t, filepath.Join(t.TempDir(), "finanzen.db"), "2026-11-25", store.Options{Key: dataKey(t, 1), RestoredAtFile: marker}))
	k.deliver(item(1, 1, "2026-03-02", 100))
	other := item(1, 1, "2026-03-02", 100)
	other.Count = 9
	k.deliver(item(2, 1, "2026-03-02", 100), other)
	n, c := k.n(2, 1), k.n(1, 1)
	p, pc := k.proposal(n), k.proposal(c)
	if err := os.WriteFile(marker, []byte("2026-11-24T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	for action, body := range map[string]map[string]any{
		"book":     k.bookBody(p, k.bank.ID, 100),
		"match":    {"payload_sha256": p.PayloadSHA256, "entry_id": store.NewUUID()},
		"ignore":   {"payload_sha256": p.PayloadSHA256, "reason": "not_ours"},
		"conflict": {"conflict_sha256": *pc.ConflictSHA256, "decision": "keep"},
	} {
		target := n
		if action == "conflict" {
			target = c
		}
		wantError(t, k.decide(target, action, body), http.StatusConflict, "restore_unconfirmed")
	}
	if got := k.query(`SELECT count(*) FROM ledger_inbox WHERE state <> 'NEW' OR conflict_decided_at IS NOT NULL`); got != int64(0) {
		t.Fatalf("%v decided", got)
	}
}

// TestInboxDuplicates: an entry of the same direction and amount within
// three days asks for confirm_duplicate; four days, a reversed, a linked
// entry or another amount or direction do not (AK 6).
func TestInboxDuplicates(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(k *korb)
		warn  bool
	}{
		{"three days before", func(k *korb) { k.book(k.income(k.bank.ID, "2026-03-02", 100)) }, true},
		{"three days after on another account", func(k *korb) { k.book(k.income(k.cash.ID, "2026-03-08", 100)) }, true},
		{"four days before", func(k *korb) { k.book(k.income(k.bank.ID, "2026-03-01", 100)) }, false},
		{"four days after", func(k *korb) { k.book(k.income(k.bank.ID, "2026-03-09", 100)) }, false},
		{"other amount", func(k *korb) { k.book(k.income(k.bank.ID, "2026-03-05", 101)) }, false},
		{"other direction", func(k *korb) {
			k.book(map[string]any{"kind": "OUT", "account_id": k.bank.ID, "booked_on": "2026-03-05", "text": "Versicherung",
				"lines": []map[string]any{{"area": "IDEELL", "category_id": k.cat.out, "amount_cents": 100}}})
		}, false},
		{"reversed", func(k *korb) {
			e := k.book(k.income(k.bank.ID, "2026-03-05", 100))[0]
			mustStatus(k.t, k.reverse(e.ID, map[string]any{"booked_on": "2026-03-06", "reason": "Irrtum"}), http.StatusCreated)
		}, false},
		{"linked", func(k *korb) {
			e := k.book(k.income(k.bank.ID, "2026-03-05", 100))[0]
			k.deliver(item(2, 1, "2026-03-05", 100))
			p := k.proposal(k.n(2, 1))
			mustStatus(k.t, k.decide(p.N, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": e.ID}), http.StatusOK)
		}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			k := newKorb(t)
			tc.setup(k)
			k.deliver(item(1, 1, "2026-03-05", 100))
			n := k.n(1, 1)
			p := k.proposal(n)
			entries := k.query(`SELECT count(*) FROM entries`)
			w := k.decide(n, "book", k.bookBody(p, k.bank.ID, 100))
			if !tc.warn {
				mustStatus(t, w, http.StatusCreated)
				return
			}
			wantError(t, w, http.StatusConflict, "possible_duplicate")
			got := decodeBody[struct {
				Duplicates []store.EntryMatch `json:"duplicates"`
			}](t, w)
			if len(got.Duplicates) != 1 || len(p.Proposal.Duplicates) != 1 || got.Duplicates[0] != p.Proposal.Duplicates[0] {
				t.Fatalf("%s", w.Body.String())
			}
			if k.query(`SELECT count(*) FROM entries`) != entries {
				t.Fatal("refused booking left an entry")
			}
			b := k.bookBody(p, k.bank.ID, 100)
			b["confirm_duplicate"] = true
			mustStatus(t, k.decide(n, "book", b), http.StatusCreated)
		})
	}
}

// TestInboxMatchAPI: match links a fitting entry, also in a closed year,
// and refuses others with entry_mismatch, a second link with
// entry_linked (AK 7).
func TestInboxMatchAPI(t *testing.T) {
	k := newKorb(t)
	old := k.book(k.income(k.bank.ID, "2025-12-30", 700))[0]
	fits := k.book(k.income(k.bank.ID, "2026-03-02", 100))[0]
	other := k.book(k.income(k.bank.ID, "2026-03-02", 101))[0]
	out := k.book(map[string]any{"kind": "OUT", "account_id": k.bank.ID, "booked_on": "2026-03-02", "text": "Versicherung",
		"lines": []map[string]any{{"area": "IDEELL", "category_id": k.cat.out, "amount_cents": 100}}})[0]
	transfer := k.book(k.transfer(k.cash.ID, k.bank.ID, "2026-03-02", 100))
	reversed := k.book(k.income(k.bank.ID, "2026-03-02", 100))[0]
	w := k.reverse(reversed.ID, map[string]any{"booked_on": "2026-03-03", "reason": "Irrtum"})
	mustStatus(t, w, http.StatusCreated)
	reversal := decodeBody[entriesView](t, w).Entries[0]
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 100), item(3, 1, "2025-12-30", 700))
	k.exec(`UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`)
	n := k.n(1, 1)
	p := k.proposal(n)
	match := func(n int64, sum, entry string) *httptest.ResponseRecorder {
		return k.decide(n, "match", map[string]any{"payload_sha256": sum, "entry_id": entry})
	}
	for name, id := range map[string]string{"amount": other.ID, "kind": out.ID, "transfer in": transfer[1].ID, "transfer out": transfer[0].ID,
		"reversed": reversed.ID, "reversal": reversal.ID, "unknown": store.NewUUID(), "not an id": "x"} {
		if w := match(n, p.PayloadSHA256, id); w.Code != http.StatusConflict || !strings.Contains(w.Body.String(), `"entry_mismatch"`) {
			t.Errorf("%s: %d %s", name, w.Code, w.Body.String())
		}
	}
	wantError(t, match(n, strings.Repeat("0", 64), fits.ID), http.StatusConflict, "payload_mismatch")
	w = match(n, p.PayloadSHA256, fits.ID)
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.InboxDecision](t, w); got.Item.State != "MATCHED" || *got.Item.EntryID != fits.ID || got.Entry != nil {
		t.Fatalf("%s", w.Body.String())
	}
	p2 := k.proposal(k.n(2, 1))
	wantError(t, match(p2.N, p2.PayloadSHA256, fits.ID), http.StatusConflict, "entry_linked")
	p3 := k.proposal(k.n(3, 1))
	mustStatus(t, match(p3.N, p3.PayloadSHA256, old.ID), http.StatusOK)
	if got := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'MATCHED'`); got != int64(2) {
		t.Fatalf("%v", got)
	}
	if got := k.query(`SELECT count(*) FROM entries`); got != int64(8) {
		t.Fatalf("match booked: %v", got)
	}
}

// TestInboxIgnoreAPI: the four reasons ignore, kept one year from the
// decision; before_cutoff or another reason is 400 (AK 8).
func TestInboxIgnoreAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 100), item(3, 1, "2026-03-02", 100),
		item(4, 1, "2026-03-02", 100), item(5, 1, "2026-03-02", 100))
	p := k.proposal(k.n(5, 1))
	for _, reason := range []string{"before_cutoff", "conflict", "other", "", "NOT_OURS"} {
		wantError(t, k.decide(p.N, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": reason}), http.StatusBadRequest, "invalid")
	}
	for i, reason := range store.IgnoreReasons {
		k.setToday(fmt.Sprintf("2026-11-%02d", 25+i))
		p := k.proposal(k.n(i+1, 1))
		w := k.decide(p.N, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": reason})
		mustStatus(t, w, http.StatusOK)
		got := decodeBody[store.InboxDecision](t, w).Item
		if got.State != "IGNORED" || *got.Reason != reason || got.RetainUntil != fmt.Sprintf("2027-11-%02d", 25+i) || got.EntryID != nil {
			t.Fatalf("%s", w.Body.String())
		}
		wantError(t, k.decide(p.N, "ignore", map[string]any{"payload_sha256": p.PayloadSHA256, "reason": reason}), http.StatusConflict, "inbox_decided")
	}
	if got := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'IGNORED'`); got != int64(4) {
		t.Fatalf("%v", got)
	}
}

// TestInboxConflictAPI: keep unlocks a NEW row and leaves a booked one
// booked, ignore sets a NEW row IGNORED/conflict; the same differing
// version again locks nothing; a wrong hash is 409 (AK 9).
func TestInboxConflictAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 200), item(3, 1, "2026-03-02", 300), item(4, 1, "2026-03-02", 400))
	booked := k.bookRow(k.n(3, 1))
	differ := func(n int, cents int64) fakecore.LedgerEntry {
		e := item(n, 1, "2026-03-02", cents)
		e.Count = 7
		return e
	}
	k.deliver(differ(1, 100), differ(2, 200), differ(3, 300))
	p1, p2, p3, p4 := k.proposal(k.n(1, 1)), k.proposal(k.n(2, 1)), k.proposal(k.n(3, 1)), k.proposal(k.n(4, 1))
	conflict := func(p store.InboxProposal, sum, decision string) *httptest.ResponseRecorder {
		return k.decide(p.N, "conflict", map[string]any{"conflict_sha256": sum, "decision": decision})
	}
	wantError(t, k.decide(p1.N, "book", k.bookBody(p1, k.bank.ID, 100)), http.StatusConflict, "inbox_conflict")
	wantError(t, k.decide(p1.N, "ignore", map[string]any{"payload_sha256": p1.PayloadSHA256, "reason": "not_ours"}), http.StatusConflict, "inbox_conflict")
	wantError(t, conflict(p1, strings.Repeat("0", 64), "keep"), http.StatusConflict, "conflict_mismatch")
	wantError(t, conflict(p1, p1.PayloadSHA256, "keep"), http.StatusConflict, "conflict_mismatch")
	wantError(t, conflict(p4, strings.Repeat("0", 64), "keep"), http.StatusConflict, "conflict_mismatch")
	wantError(t, conflict(p1, *p1.ConflictSHA256, "book"), http.StatusBadRequest, "invalid")
	wantError(t, conflict(p3, *p3.ConflictSHA256, "ignore"), http.StatusConflict, "inbox_decided")

	w := conflict(p1, *p1.ConflictSHA256, "keep")
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.InboxDecision](t, w).Item; got.State != "NEW" || got.ConflictDecidedAt == nil || got.ConflictSHA256 == nil {
		t.Fatalf("%s", w.Body.String())
	}
	wantError(t, conflict(p1, *p1.ConflictSHA256, "keep"), http.StatusConflict, "inbox_decided")
	mustStatus(t, k.decide(p1.N, "book", k.bookBody(p1, k.bank.ID, 100)), http.StatusCreated)

	w = conflict(p2, *p2.ConflictSHA256, "ignore")
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.InboxDecision](t, w).Item; got.State != "IGNORED" || *got.Reason != "conflict" || got.RetainUntil != "2027-11-25" {
		t.Fatalf("%s", w.Body.String())
	}

	mustStatus(t, conflict(p3, *p3.ConflictSHA256, "keep"), http.StatusOK)
	if got := k.proposal(p3.N); got.State != "BOOKED" || *got.EntryID != booked.ID || got.ConflictDecidedAt == nil {
		t.Fatalf("%+v", got.InboxItem)
	}
	if got := k.get(booked.ID); got.ReversedByID != nil {
		t.Fatal("keep reversed the entry")
	}
	// The same differing versions again: nothing locks anew.
	k.deliver(differ(1, 100), differ(2, 200), differ(3, 300))
	w = k.do(k.kasse, "GET", "/api/inbox?conflict=true", nil)
	if got := decodeBody[inboxView](t, w); len(got.Entries) != 0 {
		t.Fatalf("%s", w.Body.String())
	}
	if got := decodeBody[inboxSources](t, k.do(k.kasse, "GET", "/api/inbox/sources", nil)); got.Sources[0].Conflicts != 0 {
		t.Fatalf("%+v", got)
	}
	for detail, want := range map[string]int64{"CONFLICT_KEPT": 2, "CONFLICT_IGNORED": 1} {
		if got := k.query(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = ?`, detail); got != want {
			t.Errorf("%s: %v", detail, got)
		}
	}
	if got := k.query(`SELECT count(*) FROM ledger_inbox WHERE conflict_payload IS NOT NULL AND conflict_decided_by_sub = 'sub-kasse'`); got != int64(3) {
		t.Fatalf("%v", got)
	}
}

// TestInboxNewRevision: a revision after the booking asks to reverse the
// entry first; with four eyes the reversal waits for a second person, its
// approval shows in the proposal; once it is booked the revision books
// (AK 10).
func TestInboxNewRevision(t *testing.T) {
	for _, fourEyes := range []bool{false, true} {
		t.Run(fmt.Sprintf("four eyes %v", fourEyes), func(t *testing.T) {
			k := newKorb(t)
			k.deliver(item(1, 1, "2026-03-02", 100))
			first := k.bookRow(k.n(1, 1))
			k.deliver(item(1, 2, "2026-03-02", 150))
			n := k.n(1, 2)
			p := k.proposal(n)
			if r := p.Proposal.Reverse; p.State != "NEW" || r == nil || r.EntryID != first.ID || r.ReversedByID != nil || r.ApprovalID != nil {
				t.Fatalf("%+v", p.Proposal.Reverse)
			}
			w := k.decide(n, "book", k.bookBody(p, k.bank.ID, 150))
			wantError(t, w, http.StatusConflict, "reverse_first")
			if body := w.Body.String(); !strings.Contains(body, `"entry_id":"`+first.ID+`"`) || strings.Contains(body, "approval_id") {
				t.Fatalf("%s", body)
			}
			if fourEyes {
				k.fourEyes(true)
				a := k.requestReverse(k.kasse, first.ID)
				if got := k.proposal(n).Proposal.Reverse; got.ApprovalID == nil || *got.ApprovalID != a.ID || got.ReversedByID != nil {
					t.Fatalf("%+v", got)
				}
				w := k.decide(n, "book", k.bookBody(p, k.bank.ID, 150))
				wantError(t, w, http.StatusConflict, "reverse_first")
				if !strings.Contains(w.Body.String(), `"approval_id":"`+a.ID+`"`) {
					t.Fatalf("%s", w.Body.String())
				}
				second := k.signIn("sub-zweite", RightRead, RightConfirm)
				mustStatus(t, k.do(second, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusOK)
			} else {
				mustStatus(t, k.reverse(first.ID, map[string]any{"booked_on": "2026-11-25", "reason": "Neue Fassung"}), http.StatusCreated)
			}
			got := k.proposal(n).Proposal.Reverse
			if got == nil || got.ReversedByID == nil || got.ApprovalID != nil {
				t.Fatalf("%+v", got)
			}
			w = k.decide(n, "book", k.bookBody(p, k.bank.ID, 150))
			mustStatus(t, w, http.StatusCreated)
			if k.proposal(k.n(1, 1)).State != "BOOKED" {
				t.Fatal("revision 1 changed")
			}
		})
	}
}

// TestInboxReverseApprovalID: GET /api/inbox/{n} answers the id of an
// open approval REVERSE only to a session that may decide it (buchen or
// bestaetigen), approval_pending to every reader; without an approval,
// with an expired one and once the reversal is booked approval_pending is
// false for all; a sub cash box still has no access.
func TestInboxReverseApprovalID(t *testing.T) {
	type want struct {
		status  int
		id      bool
		pending bool
	}
	k := newKorb(t)
	sessions := []struct {
		name   string
		rights []string
	}{
		{"lesen", []string{RightRead}},
		{"lesen buchen", []string{RightRead, RightBook}},
		{"lesen bestaetigen", []string{RightRead, RightConfirm}},
		{"all", allRights},
		{"teilkasse", []string{RightSubCash}},
		{"lesen teilkasse", []string{RightRead, RightSubCash}},
	}
	check := func(stage string, n int64, approval string, wants map[string]want) {
		t.Helper()
		for i, sn := range sessions {
			w := wants[sn.name]
			cookie := k.signIn(fmt.Sprintf("sub-leser-%d", i), sn.rights...)
			res := k.do(cookie, "GET", fmt.Sprintf("/api/inbox/%d", n), nil)
			mustStatus(t, res, w.status)
			if w.status != http.StatusOK {
				continue
			}
			r := decodeBody[store.InboxProposal](t, res).Proposal.Reverse
			if r == nil || r.ApprovalPending != w.pending || (r.ApprovalID != nil) != w.id || (w.id && *r.ApprovalID != approval) {
				t.Errorf("%s, %s: %+v, want %+v", stage, sn.name, r, w)
			}
			if !w.id && !strings.Contains(res.Body.String(), `"approval_id":null`) {
				t.Errorf("%s, %s: %s", stage, sn.name, res.Body.String())
			}
		}
	}
	all := func(id, pending bool) map[string]want {
		ok := want{http.StatusOK, id, pending}
		return map[string]want{"lesen": {http.StatusOK, false, pending}, "lesen buchen": ok, "lesen bestaetigen": ok, "all": ok,
			"teilkasse": {status: http.StatusForbidden}, "lesen teilkasse": {http.StatusOK, false, pending}}
	}

	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-03", 200))
	first := k.bookRow(k.n(1, 1))
	other := k.bookRow(k.n(2, 1))
	k.deliver(item(1, 2, "2026-03-02", 150), item(2, 2, "2026-03-03", 250))
	n, m := k.n(1, 2), k.n(2, 2)
	check("no approval", n, "", all(false, false))

	k.fourEyes(true)
	a := k.requestReverse(k.kasse, first.ID)
	b := k.requestReverse(k.kasse, other.ID)
	check("pending", n, a.ID, all(true, true))
	check("pending other", m, b.ID, all(true, true))

	second := k.signIn("sub-zweite", RightRead, RightConfirm)
	mustStatus(t, k.do(second, "POST", "/api/approvals/"+a.ID+"/confirm", confirmBody(a.PayloadSHA256)), http.StatusOK)
	check("booked", n, "", all(false, false))

	k.now = k.now.AddDate(0, 0, retention.ApprovalDays).Add(time.Second)
	check("expired", m, "", all(false, false))
}

// TestInboxSourceReversal: a reversal of the source on a booked entry is
// matched with the reversal of that entry, never booked (AK 11).
func TestInboxSourceReversal(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100))
	first := k.bookRow(k.n(1, 1))
	other := k.book(k.income(k.bank.ID, "2026-01-10", 100))[0]
	w := k.reverse(other.ID, map[string]any{"booked_on": "2026-01-11", "reason": "Irrtum"})
	mustStatus(t, w, http.StatusCreated)
	otherReversal := decodeBody[entriesView](t, w).Entries[0]
	s := item(2, 1, "2026-03-02", 100)
	s.Direction, s.Reverses = "OUT", korbID(1)
	k.deliver(s)
	n := k.n(2, 1)
	p := k.proposal(n)
	if r := p.Proposal.Reverse; p.State != "NEW" || r == nil || r.EntryID != first.ID {
		t.Fatalf("%+v", p)
	}
	wantError(t, k.decide(n, "book", k.bookBody(p, k.bank.ID, 100)), http.StatusConflict, "use_match")
	w = k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": otherReversal.ID})
	wantError(t, w, http.StatusConflict, "reverse_first")
	w = k.reverse(first.ID, map[string]any{"booked_on": "2026-11-25", "reason": "Storno der Quelle"})
	mustStatus(t, w, http.StatusCreated)
	reversal := decodeBody[entriesView](t, w).Entries[0]
	wantError(t, k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": otherReversal.ID}), http.StatusConflict, "entry_mismatch")
	wantError(t, k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": first.ID}), http.StatusConflict, "entry_linked")
	w = k.decide(n, "match", map[string]any{"payload_sha256": p.PayloadSHA256, "entry_id": reversal.ID})
	mustStatus(t, w, http.StatusOK)
	if got := decodeBody[store.InboxDecision](t, w).Item; got.State != "MATCHED" || *got.EntryID != reversal.ID {
		t.Fatalf("%s", w.Body.String())
	}
	// A revision after the reversal cancels out at once.
	k.deliver(item(1, 3, "2026-03-02", 100))
	if got := k.query(`SELECT state || '/' || reason FROM ledger_inbox WHERE id = ? AND rev = 3`, korbID(1)); got != "SUPERSEDED/reversed" {
		t.Fatalf("%v", got)
	}
}

// TestInboxDecisionSubject: /vos/export names the decisions of an
// account, /vos/erase clears its sub but on booked and matched rows and
// names ledger_inbox_decided_by in retained (AK 12).
func TestInboxDecisionSubject(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 200), item(3, 1, "2026-03-02", 300))
	k.bookRow(k.n(1, 1))
	p2 := k.proposal(k.n(2, 1))
	mustStatus(t, k.decide(p2.N, "ignore", map[string]any{"payload_sha256": p2.PayloadSHA256, "reason": "no_change"}), http.StatusOK)
	other := item(3, 1, "2026-03-02", 300)
	other.Count = 8
	k.deliver(other)
	p3 := k.proposal(k.n(3, 1))
	mustStatus(t, k.decide(p3.N, "conflict", map[string]any{"conflict_sha256": *p3.ConflictSHA256, "decision": "keep"}), http.StatusOK)
	w := k.vosCall("GET", "/vos/export?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	body := w.Body.String()
	for _, want := range []string{`"inbox_decisions":[{"object":"beitraege/` + korbID(1) + `/1","state":"BOOKED","decided_at":"2026-11-25T11:00:00.000000Z"},{"object":"beitraege/` + korbID(2) + `/1","state":"IGNORED"`,
		`"inbox_conflict_decisions":[{"object":"beitraege/` + korbID(3) + `/1","decided_at":"2026-11-25T11:00:00.000000Z"}]`} {
		if !strings.Contains(body, want) {
			t.Errorf("export lacks %s: %s", want, body)
		}
	}
	w = k.vosCall("POST", "/vos/erase?subject=sub-kasse")
	mustStatus(t, w, http.StatusOK)
	if !strings.Contains(w.Body.String(), `"ledger_inbox_decided_by"`) {
		t.Fatalf("%s", w.Body.String())
	}
	if got := k.query(`SELECT group_concat(state || ':' || coalesce(decided_by_sub, '-') || ':' || coalesce(conflict_decided_by_sub, '-'), ' ')
		FROM (SELECT * FROM ledger_inbox ORDER BY n)`); got != "BOOKED:sub-kasse:- IGNORED:-:- NEW:-:-" {
		t.Fatalf("%v", got)
	}
	w = k.vosCall("GET", "/vos/export?subject=sub-kasse")
	if body := w.Body.String(); !strings.Contains(body, `"inbox_conflict_decisions":[]`) || strings.Contains(body, korbID(2)+`/1","state"`) {
		t.Fatalf("%s", body)
	}
	w = k.vosCall("POST", "/vos/erase?subject=sub-other")
	if strings.Contains(w.Body.String(), `"ledger_inbox_decided_by"`) {
		t.Fatalf("%s", w.Body.String())
	}
}

// TestDecideFail: every refusal of a decision answers its code, never 500.
func TestDecideFail(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	approval := "a1"
	for _, tc := range []struct {
		err    error
		status int
		body   string
	}{
		{store.ErrInboxDecided, 409, `{"error":"inbox_decided"}`},
		{store.ErrInboxConflict, 409, `{"error":"inbox_conflict"}`},
		{store.ErrConflictMismatch, 409, `{"error":"conflict_mismatch"}`},
		{store.ErrUseMatch, 409, `{"error":"use_match"}`},
		{store.ErrAmountMismatch, 400, `{"error":"amount_mismatch"}`},
		{store.ErrEntryMismatch, 409, `{"error":"entry_mismatch"}`},
		{store.ErrEntryLinked, 409, `{"error":"entry_linked"}`},
		{store.ErrPayloadMismatch, 409, `{"error":"payload_mismatch"}`},
		{store.ErrRestoreUnconfirmed, 409, `{"error":"restore_unconfirmed"}`},
		{fmt.Errorf("wrapped: %w", &store.ReverseFirstError{EntryID: "e1"}), 409, `{"entry_id":"e1","error":"reverse_first"}`},
		{&store.ReverseFirstError{EntryID: "e1", ApprovalID: &approval}, 409, `{"approval_id":"a1","entry_id":"e1","error":"reverse_first"}`},
		{&store.LineKeyKnownError{EntryID: "e2"}, 409, `{"entry_id":"e2","error":"line_key_known"}`},
		{&store.DuplicateError{Entries: []store.EntryMatch{{ID: "e3", DocNo: "B1-2026-0001", AccountID: "a", BookedOn: "2026-03-02"}}}, 409,
			`{"duplicates":[{"id":"e3","doc_no":"B1-2026-0001","account_id":"a","booked_on":"2026-03-02"}],"error":"possible_duplicate"}`},
		{store.ErrYearClosed, 409, `{"error":"year_closed"}`},
		{store.ErrNotFound, 404, `{"error":"not_found"}`},
		{errors.New("other"), 500, `{"error":"internal"}`},
	} {
		w := httptest.NewRecorder()
		e.srv.decideFail(w, httptest.NewRequest("POST", "/api/inbox/1/book", nil), tc.err)
		if w.Code != tc.status || strings.TrimSpace(w.Body.String()) != tc.body {
			t.Errorf("%v: %d %s", tc.err, w.Code, w.Body.String())
		}
	}
}

// TestInboxSummaryAPI: open proposals and undecided conflicts over every
// source, for the hint on the overview and the cash book; reading is
// enough, a sub cash box alone gets 403.
func TestInboxSummaryAPI(t *testing.T) {
	k := newKorb(t)
	summary := func() store.InboxSummary {
		t.Helper()
		w := k.do(k.kasse, "GET", "/api/inbox/summary", nil)
		mustStatus(t, w, http.StatusOK)
		return decodeBody[store.InboxSummary](t, w)
	}
	if got := summary(); got != (store.InboxSummary{}) {
		t.Fatalf("empty: %+v", got)
	}
	k.deliver(item(1, 1, "2026-03-02", 100), item(2, 1, "2026-03-02", 200), item(3, 1, "2026-03-02", 300))
	k.bookRow(k.n(3, 1))
	differ := item(1, 1, "2026-03-02", 100)
	differ.Count = 7
	k.deliver(differ)
	if got := summary(); got != (store.InboxSummary{Open: 2, Conflicts: 1}) {
		t.Fatalf("%+v", got)
	}
	p := k.proposal(k.n(1, 1))
	mustStatus(t, k.decide(p.N, "conflict", map[string]any{"conflict_sha256": *p.ConflictSHA256, "decision": "ignore"}), http.StatusOK)
	if got := summary(); got != (store.InboxSummary{Open: 1, Conflicts: 0}) {
		t.Fatalf("after ignore: %+v", got)
	}
	reader := k.signIn("sub-reader", RightRead)
	mustStatus(t, k.do(reader, "GET", "/api/inbox/summary", nil), http.StatusOK)
	only := k.signIn("sub-teilkasse", RightSubCash, RightBook)
	wantError(t, k.do(only, "GET", "/api/inbox/summary", nil), http.StatusForbidden, "forbidden")
}

// TestInboxCandidatesAPI: GET /api/inbox/{n}/candidates lists what
// MatchInbox takes, each with number, account, day, kind, amount and
// text; from, to, q and limit, more; anything invalid is 400 invalid,
// an unknown row 404; neither q nor a text reaches the log (F8-iii-b
// AK 1).
func TestInboxCandidatesAPI(t *testing.T) {
	k := newKorb(t)
	k.deliver(item(1, 1, "2026-03-02", 700))
	n := k.n(1, 1)
	near := k.book(k.income(k.bank.ID, "2026-03-03", 700))[0]
	far := k.book(k.income(k.bank.ID, "2026-02-01", 700))[0]
	k.book(k.income(k.bank.ID, "2026-03-03", 701))
	k.book(k.income(k.bank.ID, "2026-06-03", 700))
	get := func(query string) *httptest.ResponseRecorder {
		return k.do(k.kasse, "GET", fmt.Sprintf("/api/inbox/%d/candidates%s", n, query), nil)
	}
	w := get("")
	mustStatus(t, w, http.StatusOK)
	got := decodeBody[store.Candidates](t, w)
	if len(got.Entries) != 2 || got.More || got.Entries[0].ID != near.ID || got.Entries[1].ID != far.ID {
		t.Fatalf("%+v", got)
	}
	if c := got.Entries[0]; c.DocNo != near.DocNo || c.AccountID != k.bank.ID || c.BookedOn != "2026-03-03" || c.Kind != "IN" || c.AmountCents != 700 ||
		c.Text != "Spende Sommerfest" {
		t.Fatalf("%+v", c)
	}
	for query, want := range map[string]int{"?limit=1": 1, "?from=2026-03-01&to=2026-12-31": 2, "?q=SOMMERFEST": 2, "?q=Hilde": 0, "?q=%25": 0} {
		w := get(query)
		mustStatus(t, w, http.StatusOK)
		if got := decodeBody[store.Candidates](t, w); len(got.Entries) != want || got.More != (query == "?limit=1") {
			t.Errorf("%s: %+v", query, got)
		}
	}
	for _, query := range []string{"?limit=0", "?limit=51", "?limit=x", "?from=2026-02-30", "?to=x", "?from=2026-03-05&to=2026-03-01",
		"?from=2025-01-01&to=2026-12-31", "?q=" + strings.Repeat("a", 61), "?q=a&q=b", "?sort=day"} {
		wantError(t, get(query), http.StatusBadRequest, "invalid")
	}
	wantError(t, k.do(k.kasse, "GET", "/api/inbox/999/candidates", nil), http.StatusNotFound, "not_found")
	if logs := k.logs.String(); strings.Contains(logs, "Sommerfest") || strings.Contains(logs, "SOMMERFEST") || strings.Contains(logs, korbText) {
		t.Fatalf("log: %s", logs)
	}
}
