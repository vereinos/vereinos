package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// closingFixture is clockFixture in 2025 with a restore marker (empty):
// B opens 2025 with 100.00 and gets 200.00 on 2025-12-30, K opens with
// 50.00, spends 10.00 on 2025-12-31 and is counted that day with 40.00.
// The clock then stands on 2026-01-02, so 2025 can be closed.
type closingFixture struct {
	fixture
	clock  *clock
	marker string
	saved  Count
}

func newClosingFixture(t *testing.T) closingFixture {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, c := clockFixture(t, noon("2025-12-31"), Options{RestoredAtFile: marker})
	f.opening(t, f.bank, 2025, 10_000)
	f.opening(t, f.cash, 2025, 5_000)
	f.book(t, f.income(f.bank, "2025-12-30", 20_000), f.expense(f.cash, "2025-12-31", 1_000))
	cf := closingFixture{fixture: f, clock: c, marker: marker}
	cf.saved = cf.countCash(t, f.cash, "2025-12-31", 4_000)
	c.set(noon("2026-01-02"))
	return cf
}

// countCash saves a count of cents without difference on day.
func (f closingFixture) countCash(t *testing.T, account, day string, cents int64) Count {
	t.Helper()
	ctx := context.Background()
	p, err := f.s.CountPreview(ctx, account, day)
	if err != nil {
		t.Fatal(err)
	}
	c, err := f.s.SaveCount(ctx, account, CountInput{CountedOn: day, Denominations: coins(cents), BookCents: p.BookCents}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func (f closingFixture) exec(t *testing.T, qs ...string) {
	t.Helper()
	for _, q := range qs {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
}

func (f closingFixture) checklist(t *testing.T, year int) YearChecklist {
	t.Helper()
	c, err := f.s.YearChecklist(context.Background(), year)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

// state is what a refused closing must not change.
func (f closingFixture) state(t *testing.T) string {
	t.Helper()
	return fmt.Sprint(f.count(t, `SELECT count(*) FROM fiscal_years WHERE state = 'CLOSED'`), f.count(t, `SELECT count(*) FROM fiscal_years`),
		f.count(t, `SELECT count(*) FROM year_closings`), f.count(t, `SELECT count(*) FROM opening_balances`),
		f.count(t, `SELECT count(*) FROM opening_balances WHERE source = 'CARRIED'`), f.count(t, `SELECT count(*) FROM audit_log`))
}

// TestMigrateToClosing: a database at 0007 with data migrates to 0008;
// the triggers keep closings and the opening balances of a closed year
// and let a year go only from OPEN to CLOSED (AK 1).
func TestMigrateToClosing(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/000[1-7]_*.sql")
	for _, name := range names {
		body, err := fs.ReadFile(migrationFiles, name)
		if err != nil {
			t.Fatal(err)
		}
		old[name] = &fstest.MapFile{Data: body}
	}
	if err := migrate(ctx, db, old); err != nil {
		t.Fatal(err)
	}
	acct := NewUUID()
	for _, q := range []string{
		`INSERT INTO settings (id, created_at) VALUES (1, '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'OPEN', '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, created_at) VALUES ('` + acct + `', 'B', 'Giro', 'BANK', '2025-01-01T00:00:00.000000Z')`,
		`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_by_sub, set_at) VALUES ('` + acct + `', 2025, 100, 'MANUAL', 'sub', 'x')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	s := open(t, path, Options{Now: func() time.Time { return today }})
	f := fixture{s: s}
	if n := f.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 8 {
		t.Fatalf("version %d", n)
	}
	hash := strings.Repeat("a", 64)
	closing := NewUUID()
	for _, tc := range []struct {
		name string
		q    string
		ok   bool
	}{
		{"open to closed", `UPDATE fiscal_years SET state = 'CLOSED' WHERE year = 2025`, true},
		{"closed to open", `UPDATE fiscal_years SET state = 'OPEN' WHERE year = 2025`, false},
		{"other column of a closed year", `UPDATE fiscal_years SET opened_by_sub = NULL WHERE year = 2025`, true},
		{"opening amount", `UPDATE opening_balances SET amount_cents = 200 WHERE year = 2025`, false},
		{"opening source", `UPDATE opening_balances SET source = 'CARRIED' WHERE year = 2025`, false},
		{"opening set sub", `UPDATE opening_balances SET set_by_sub = 'other' WHERE year = 2025`, false},
		{"opening clear sub", `UPDATE opening_balances SET set_by_sub = NULL WHERE year = 2025`, true},
		{"opening delete", `DELETE FROM opening_balances WHERE year = 2025`, false},
		{"opening insert open", `INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES ('` + acct + `', 2026, 1, 'CARRIED', 'x')`, true},
		{"opening update open", `UPDATE opening_balances SET amount_cents = 5 WHERE year = 2026`, true},
		{"closing insert", `INSERT INTO year_closings (id, year, closed_by_sub, closed_at, chain_head, entry_count, counts_sha256, count_count, balances,
			checklist_sha256, retain_until, closing_no) VALUES ('` + closing + `', 2025, 'sub', 'x', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31', 1)`, true},
		{"closing balances not an array", `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances,
			checklist_sha256, retain_until) VALUES ('` + NewUUID() + `', 2025, 'x', '` + hash + `', 0, '` + hash + `', 0, '{}', '` + hash + `', '2035-12-31')`, false},
		{"closing update", `UPDATE year_closings SET entry_count = 1`, false},
		{"closing update head", `UPDATE year_closings SET chain_head = '` + strings.Repeat("b", 64) + `'`, false},
		{"closing set sub", `UPDATE year_closings SET closed_by_sub = 'other'`, false},
		{"closing renumber", `UPDATE year_closings SET closing_no = 2`, false},
		{"closing without number", `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances,
			checklist_sha256, retain_until) VALUES ('` + NewUUID() + `', 2025, 'x', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31')`, false},
		{"closing number taken", `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances,
			checklist_sha256, retain_until, closing_no) VALUES ('` + NewUUID() + `', 2025, 'x', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31', 1)`, false},
		{"closing number skipped", `INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances,
			checklist_sha256, retain_until, closing_no) VALUES ('` + NewUUID() + `', 2025, 'x', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31', 3)`, false},
		{"closing clear sub", `UPDATE year_closings SET closed_by_sub = NULL`, true},
		{"closing delete", `DELETE FROM year_closings`, false},
	} {
		_, err := s.db.Exec(tc.q)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	// A new opening balance in the closed year fails.
	other := NewUUID()
	if _, err := s.db.Exec(`INSERT INTO accounts (id, code, name, kind, created_at) VALUES (?, 'C', 'Giro 2', 'BANK', 'x')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`INSERT INTO opening_balances (account_id, year, amount_cents, source, set_at) VALUES (?, 2025, 1, 'MANUAL', 'x')`, other); err == nil {
		t.Error("insert into a closed year")
	}
}

// TestChainCounts: the chain recomputes the counts of the year; a changed
// count and a missing COUNT_SAVED break them, counts_sha256 stays the
// same for the same data (AK 3).
func TestChainCounts(t *testing.T) {
	ctx := context.Background()
	verify := func(f closingFixture) ChainResult {
		t.Helper()
		res, err := f.s.VerifyChain(ctx, 2025)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	t.Run("complete", func(t *testing.T) {
		f := newClosingFixture(t)
		a, b := verify(f), verify(f)
		if a.CountsState != ChainComplete || a.CountCount != 1 || len(a.CountsBroken) != 0 || a.State != ChainComplete {
			t.Fatalf("%+v", a)
		}
		if a.CountsSHA256 != b.CountsSHA256 || a.CountsSHA256 != countsDigest([]string{f.saved.Hash}) || a.CountsSHA256 == countsDigest(nil) {
			t.Fatalf("%s %s", a.CountsSHA256, b.CountsSHA256)
		}
	})
	t.Run("changed count", func(t *testing.T) {
		f := newClosingFixture(t)
		f.exec(t, `DROP TRIGGER cash_counts_immutable`, `UPDATE cash_counts SET denominations = '{"1":4000}'`)
		res := verify(f)
		if res.CountsState != ChainBroken || !slices.Equal(res.CountsBroken, []string{f.saved.ID}) || res.State != ChainComplete {
			t.Fatalf("%+v", res)
		}
	})
	t.Run("missing COUNT_SAVED", func(t *testing.T) {
		f := newClosingFixture(t)
		f.exec(t, `DROP TRIGGER audit_log_retained`, `DELETE FROM audit_log WHERE action = 'COUNT_SAVED'`)
		res := verify(f)
		if res.CountsState != ChainBroken || !slices.Equal(res.CountsBroken, []string{f.saved.ID}) {
			t.Fatalf("%+v", res)
		}
	})
}

// TestYearChecklist: the base is green; each case turns exactly one key
// red, naming the accounts or IDs it concerns (AK 2).
func TestYearChecklist(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name     string
		mutate   func(t *testing.T, f closingFixture) (accounts, ids []string)
		key      string
		accounts func(f closingFixture) []string
	}{
		{name: "green"},
		{name: "year not ended", key: CheckYearEnded, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(noon("2025-12-31"))
			return nil, nil
		}},
		{name: "23:30 in Berlin is still the year", key: CheckYearEnded, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(time.Date(2025, 12, 31, 22, 30, 0, 0, time.UTC))
			return nil, nil
		}},
		{name: "23:30 UTC is January 1st in Berlin", mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(time.Date(2025, 12, 31, 23, 30, 0, 0, time.UTC))
			return nil, nil
		}},
		{name: "previous year open", key: CheckPreviousClosed, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.exec(t, `INSERT INTO fiscal_years (year, state, opened_at) VALUES (2024, 'OPEN', '2024-01-01T00:00:00.000000Z')`)
			return nil, nil
		}},
		{name: "restore open", key: CheckRestoreConfirmed, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			if err := os.WriteFile(f.marker, []byte("2026-01-01T03:00:00Z"), 0o600); err != nil {
				t.Fatal(err)
			}
			return nil, nil
		}},
		{name: "chain broken", key: CheckChainComplete, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.exec(t, `DROP TRIGGER entries_immutable`, `UPDATE entries SET text = 'anders' WHERE account_id = '`+f.bank+`'`)
			return nil, nil
		}},
		{name: "number gap", key: CheckChainComplete, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.exec(t, `DROP TRIGGER entries_immutable`, `UPDATE entries SET number = 5, doc_no = 'B-2025-0005' WHERE account_id = '`+f.bank+`'`)
			return []string{f.bank}, nil
		}},
		{name: "count changed", key: CheckCountsIntact, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.exec(t, `DROP TRIGGER cash_counts_immutable`, `UPDATE cash_counts SET reason = 'x'`)
			return nil, []string{f.saved.ID}
		}},
		{name: "cash box not counted", key: CheckCashCounted, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			a, err := f.s.CreateAccount(ctx, AccountInput{Code: "K2", Name: "Handkasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-setup")
			if err != nil {
				t.Fatal(err)
			}
			f.opening(t, a.ID, 2025, 700)
			return []string{a.ID}, nil
		}},
		{name: "last of two counts matches", mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(time.Date(2025, 12, 31, 14, 0, 0, 0, time.UTC))
			f.book(t, f.expense(f.cash, "2025-12-31", 100))
			f.countCash(t, f.cash, "2025-12-31", 3_900)
			f.clock.set(noon("2026-01-02"))
			return nil, nil
		}},
		{name: "empty cash box without a count", mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(noon("2025-12-31"))
			a, err := f.s.CreateAccount(ctx, AccountInput{Code: "K2", Name: "Handkasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-setup")
			if err != nil {
				t.Fatal(err)
			}
			f.opening(t, a.ID, 2025, 700)
			f.book(t, f.expense(a.ID, "2025-12-20", 700))
			f.clock.set(noon("2026-01-02"))
			return nil, nil
		}},
		{name: "count differs from the book", key: CheckCashCounted, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(noon("2025-12-31"))
			f.book(t, f.expense(f.cash, "2025-12-31", 100))
			f.clock.set(noon("2026-01-02"))
			return []string{f.cash}, nil
		}},
		{name: "draft of the year", key: CheckNoDrafts, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			d, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"booked_on":"2025-12-30","text":"Miete"}`), "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"booked_on":"2026-01-02"}`), "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{}`), "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			return []string{f.bank}, []string{d.ID}
		}},
		{name: "draft saved in the year", key: CheckNoDrafts, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(noon("2025-12-31"))
			d, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"booked_on":"2026-01-05"}`), "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			f.clock.set(noon("2026-01-02"))
			return []string{f.bank}, []string{d.ID}
		}},
		{name: "draft without a day saved in the year", key: CheckNoDrafts, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			f.clock.set(time.Date(2025, 12, 31, 22, 59, 0, 0, time.UTC))
			d, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"text":"Kuchen"}`), "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			f.clock.set(time.Date(2025, 12, 31, 23, 1, 0, 0, time.UTC))
			if _, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"text":"Kaffee"}`), "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			f.clock.set(noon("2026-01-02"))
			return []string{f.bank}, []string{d.ID}
		}},
		{name: "carry conflict with a count", key: CheckCarryPossible, mutate: func(t *testing.T, f closingFixture) ([]string, []string) {
			if _, err := f.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			f.opening(t, f.cash, 2026, 3_000)
			f.countCash(t, f.cash, "2026-01-02", 3_000)
			return []string{f.cash}, nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			var accounts, ids []string
			if tc.mutate != nil {
				accounts, ids = tc.mutate(t, f)
			}
			c := f.checklist(t, 2025)
			keys := []string{CheckYearEnded, CheckPreviousClosed, CheckRestoreConfirmed, CheckChainComplete, CheckCountsIntact,
				CheckCashCounted, CheckNoDrafts, CheckInboxClear, CheckCarryPossible}
			if len(c.Checks) != len(keys) {
				t.Fatalf("%+v", c.Checks)
			}
			for i, it := range c.Checks {
				if it.Key != keys[i] {
					t.Fatalf("key %d: %s", i, it.Key)
				}
				if it.OK != (it.Key != tc.key) {
					t.Errorf("%s: ok %v", it.Key, it.OK)
				}
				wantAccounts, wantIDs := []string{}, []string{}
				if it.Key == tc.key {
					wantAccounts, wantIDs = sortedSet(accounts), sortedSet(ids)
				}
				if !slices.Equal(it.Accounts, wantAccounts) || !slices.Equal(it.IDs, wantIDs) {
					t.Errorf("%s: %v %v, want %v %v", it.Key, it.Accounts, it.IDs, wantAccounts, wantIDs)
				}
			}
			if tc.mutate == nil {
				if len(c.Bank) != 1 || c.Bank[0] != (BankBalance{AccountID: f.bank, ClosingCents: 30_000}) {
					t.Errorf("bank %+v", c.Bank)
				}
				if !c.NextYearCreated || c.State != YearOpen || c.EntryCount != 2 || c.CountCount != 1 || len(c.Closings) != 0 ||
					!slices.Equal(c.Locks, []string{"entries", "reversals", "counts", "drafts", "openings"}) || len(c.ChecklistSHA256) != 64 {
					t.Errorf("%+v", c)
				}
				if again := f.checklist(t, 2025); again.ChecklistSHA256 != c.ChecklistSHA256 {
					t.Error("checklist_sha256 not stable")
				}
			}
		})
	}
	f := newClosingFixture(t)
	if _, err := f.s.YearChecklist(ctx, 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatal(err)
	}
}

// TestClosingInbox: rows of the ledger inbox with a day in the year that
// are NEW or have an open conflict fail inbox_clear with their numbers;
// decided rows, rows before the cutoff and rows of another year do not
// (F8-v AK 1).
func TestClosingInbox(t *testing.T) {
	conflict := func(e LedgerEntry) LedgerEntry { e.AmountCents++; return e }
	decide := func(state, reason string) func(closingFixture, *testing.T) {
		return func(f closingFixture, t *testing.T) {
			var entry any
			if state == "BOOKED" || state == "MATCHED" {
				entry = NewUUID()
			}
			f.exec(t, fmt.Sprintf(`UPDATE ledger_inbox SET state = '%s', reason = %s, decided_at = 'x', entry_id = %s WHERE id = '%s'`,
				state, sqlText(reason), sqlText(entry), uuidN(1)))
		}
	}
	for _, tc := range []struct {
		name  string
		pages [][]LedgerEntry
		after func(closingFixture, *testing.T)
		// want are the ids (uuidN) whose rows fail the check.
		want []int
	}{
		{name: "no source"},
		{name: "new on December 31st", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-12-31")}}, want: []int{1}},
		{name: "new on January 1st of the next year", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2026-01-01")}}},
		{name: "new in the year before", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2024-12-31")}}},
		{name: "open conflict", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}, {conflict(ledgerEntry(1, 1, "2025-07-01"))}},
			after: decide("BOOKED", ""), want: []int{1}},
		{name: "decided conflict", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}, {conflict(ledgerEntry(1, 1, "2025-07-01"))}},
			after: func(f closingFixture, t *testing.T) {
				decide("BOOKED", "")(f, t)
				f.exec(t, `UPDATE ledger_inbox SET conflict_decided_at = 'x'`)
			}},
		{name: "before the cutoff", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-03-01")}}},
		{name: "booked", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}}, after: decide("BOOKED", "")},
		{name: "matched", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}}, after: decide("MATCHED", "")},
		{name: "ignored", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}}, after: decide("IGNORED", "not_ours")},
		{name: "superseded", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}, {ledgerEntry(1, 2, "2026-01-05")}}},
		// However a row became NEW again, it counts (F8-ii-b takes an
		// ignore back this way).
		{name: "new again after an ignore", pages: [][]LedgerEntry{{ledgerEntry(1, 1, "2025-07-01")}},
			after: func(f closingFixture, t *testing.T) {
				decide("IGNORED", "not_ours")(f, t)
				f.exec(t, `UPDATE ledger_inbox SET state = 'NEW', reason = NULL, decided_at = NULL`)
			}, want: []int{1}},
		{name: "new and open conflict", pages: [][]LedgerEntry{
			{ledgerEntry(1, 1, "2025-07-01"), ledgerEntry(2, 1, "2025-08-01"), ledgerEntry(3, 1, "2025-09-01"), ledgerEntry(4, 1, "2026-01-01")},
			{conflict(ledgerEntry(1, 1, "2025-07-01"))}},
			after: func(f closingFixture, t *testing.T) {
				decide("BOOKED", "")(f, t)
				f.exec(t, `UPDATE ledger_inbox SET state = 'IGNORED', reason = 'not_ours', decided_at = 'x' WHERE id = '`+uuidN(3)+`'`)
			}, want: []int{1, 2}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			if tc.pages != nil {
				f.connect(t, "2025-06-01")
			}
			for _, p := range tc.pages {
				f.page(t, p...)
			}
			if tc.after != nil {
				tc.after(f, t)
			}
			want := []string{}
			for _, id := range tc.want {
				want = append(want, fmt.Sprint(f.count(t, `SELECT n FROM ledger_inbox WHERE id = ? AND rev = 1`, uuidN(id))))
			}
			want = sortedSet(want)
			c := f.checklist(t, 2025)
			for _, it := range c.Checks {
				if it.Key != CheckInboxClear {
					if !it.OK {
						t.Errorf("%s fails", it.Key)
					}
					continue
				}
				if it.OK != (len(want) == 0) || !slices.Equal(it.IDs, want) || len(it.Accounts) != 0 {
					t.Errorf("%+v, want %v", it, want)
				}
			}
		})
	}
}

// TestClosingInboxDigest: the numbers of inbox_clear are part of
// checklist_sha256. A new entry of the year refuses a closing with the
// hash seen before; once it is ignored the hash is the old one again, and
// a closing with the hash seen while it waited is checklist_changed
// (F8-v AK 3).
func TestClosingInboxDigest(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.connect(t, "2025-06-01")
	before := f.checklist(t, 2025)
	f.page(t, ledgerEntry(1, 1, "2025-12-20"))
	waiting := f.checklist(t, 2025)
	if waiting.ChecklistSHA256 == before.ChecklistSHA256 {
		t.Fatal("new entry left checklist_sha256 as it was")
	}
	var failed *ChecklistFailedError
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: before.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}},
		"sub-close"); !errors.As(err, &failed) || !slices.Equal(failed.Keys, []string{CheckInboxClear}) {
		t.Fatalf("%v", err)
	}
	n := int64(f.count(t, `SELECT n FROM ledger_inbox`))
	if _, err := f.s.IgnoreInbox(ctx, n, f.str(t, `SELECT payload_sha256 FROM ledger_inbox`), IgnoreNotOurs, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if again := f.checklist(t, 2025); again.ChecklistSHA256 != before.ChecklistSHA256 {
		t.Fatal("ignored entry changed checklist_sha256")
	}
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: waiting.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}},
		"sub-close"); !errors.Is(err, ErrChecklistChanged) {
		t.Fatalf("%v", err)
	}
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: before.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}},
		"sub-close"); err != nil {
		t.Fatal(err)
	}
}

// TestClosingInboxOldApproval: a CLOSE_YEAR approval requested before
// the update holds the hash of a checklist without inbox_clear; its
// confirmation fails with ErrChecklistChanged and leaves it PENDING, a
// new request goes through (F8-v, "Nach dem Update").
func TestClosingInboxOldApproval(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.setFourEyes(t, true)
	c := f.checklist(t, 2025)
	old := c.ClosingCheck
	old.Checks = slices.DeleteFunc(slices.Clone(old.Checks), func(it CheckItem) bool { return it.Key == CheckInboxClear })
	if len(old.Checks) != len(c.Checks)-1 || old.digest() == c.ChecklistSHA256 {
		t.Fatal("old checklist")
	}
	var a Approval
	err := inTx(ctx, f.s.db, func(tx *sql.Tx) error {
		var err error
		a, err = f.s.insertApproval(ctx, tx, ActionCloseYear, "2025", closeYearPayload{Action: ActionCloseYear, Year: 2025,
			ChecklistSHA256: old.digest(), Bank: []closeBankPayload{{f.bank, 30_000}}, Corrections: []closeCorrectionPayload{}}, "sub-close")
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); !errors.Is(err, ErrChecklistChanged) {
		t.Fatalf("%v", err)
	}
	if f.str(t, `SELECT state FROM approvals WHERE id = ?`, a.ID) != ApprovalPending || f.count(t, `SELECT count(*) FROM year_closings`) != 0 {
		t.Fatal("approval decided")
	}
	if _, err := f.s.CancelApproval(ctx, a.ID, "sub-close"); err != nil {
		t.Fatal(err)
	}
	again, err := f.s.RequestClose(ctx, 2025, f.closeInput(t), "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.ConfirmApproval(ctx, again.ID, again.PayloadSHA256, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
}

// inboxN is the number n of revision 1 of the entry uuidN(id).
func (f closingFixture) inboxN(t *testing.T, id int) string {
	t.Helper()
	return fmt.Sprint(f.count(t, `SELECT n FROM ledger_inbox WHERE id = ? AND rev = 1`, uuidN(id)))
}

// inboxClear is the item inbox_clear of c.
func inboxClear(t *testing.T, c YearChecklist) CheckItem {
	t.Helper()
	for _, it := range c.Checks {
		if it.Key == CheckInboxClear {
			return it
		}
	}
	t.Fatal("no inbox_clear")
	return CheckItem{}
}

// TestClosingInboxSplit: inbox.new are the NEW rows of the year (the list
// /inbox?year=), inbox.conflicts the rows with an open conflict in any
// state (?state=all&conflict=true); together they are exactly the IDs of
// inbox_clear. An ignore taken back counts again (F8-ii-b).
func TestClosingInboxSplit(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.connect(t, "2025-06-01")
	conflict := func(e LedgerEntry) LedgerEntry { e.AmountCents++; return e }
	f.page(t, ledgerEntry(1, 1, "2025-07-01"), ledgerEntry(2, 1, "2025-08-01"), ledgerEntry(3, 1, "2025-09-01"), ledgerEntry(4, 1, "2026-01-01"))
	f.page(t, conflict(ledgerEntry(1, 1, "2025-07-01")), conflict(ledgerEntry(2, 1, "2025-08-01")))
	f.exec(t, `UPDATE ledger_inbox SET state = 'BOOKED', decided_at = 'x', entry_id = '`+NewUUID()+`' WHERE id = '`+uuidN(1)+`'`)
	n1, n2, n3 := f.inboxN(t, 1), f.inboxN(t, 2), f.inboxN(t, 3)

	c := f.checklist(t, 2025)
	if got := inboxClear(t, c).IDs; !slices.Equal(got, sortedSet([]string{n1, n2, n3})) {
		t.Errorf("ids %v", got)
	}
	if want := sortedSet([]string{n2, n3}); !slices.Equal(c.Inbox.New, want) {
		t.Errorf("new %v, want %v", c.Inbox.New, want)
	}
	if want := sortedSet([]string{n1, n2}); !slices.Equal(c.Inbox.Conflicts, want) {
		t.Errorf("conflicts %v, want %v", c.Inbox.Conflicts, want)
	}
	// The lists of the inbox show the same rows.
	year := 2025
	for _, tc := range []struct {
		f    InboxFilter
		want []string
	}{
		{InboxFilter{State: InboxNew, Year: year, Limit: MaxInboxPage}, c.Inbox.New},
		{InboxFilter{Year: year, Conflict: ptr(true), Limit: MaxInboxPage}, c.Inbox.Conflicts},
	} {
		items, _, err := f.s.InboxEntries(ctx, tc.f)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range items {
			got = append(got, fmt.Sprint(it.N))
		}
		if !slices.Equal(sortedSet(got), tc.want) {
			t.Errorf("list %+v: %v, want %v", tc.f, got, tc.want)
		}
	}

	n, _ := strconv.ParseInt(n3, 10, 64)
	if _, err := f.s.IgnoreInbox(ctx, n, f.str(t, `SELECT payload_sha256 FROM ledger_inbox WHERE n = ?`, n), IgnoreNotOurs, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if got := inboxClear(t, f.checklist(t, 2025)).IDs; slices.Contains(got, n3) {
		t.Errorf("ignored row counts: %v", got)
	}
	if _, err := f.s.ReopenInbox(ctx, n, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if c := f.checklist(t, 2025); !slices.Contains(inboxClear(t, c).IDs, n3) || !slices.Contains(c.Inbox.New, n3) {
		t.Errorf("reopened row does not count: %+v", c.Inbox)
	}
}

// TestClosingInboxCutoff: rows the new cutoff of a source puts before it
// (IGNORED/before_cutoff) no longer count; a row moved after it counts.
func TestClosingInboxCutoff(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.connect(t, "2025-06-01")
	f.page(t, ledgerEntry(1, 1, "2025-07-01"), ledgerEntry(2, 1, "2025-11-01"))
	if got := inboxClear(t, f.checklist(t, 2025)).IDs; len(got) != 2 {
		t.Fatalf("ids %v", got)
	}
	if _, err := f.s.ChangeCutoff(ctx, "beitraege", "2025-09-01", "sub-kasse", false); err != nil {
		t.Fatal(err)
	}
	if got := f.str(t, `SELECT state || '/' || reason FROM ledger_inbox WHERE id = ?`, uuidN(1)); got != "IGNORED/before_cutoff" {
		t.Fatalf("row 1 %s", got)
	}
	if got, want := inboxClear(t, f.checklist(t, 2025)).IDs, []string{f.inboxN(t, 2)}; !slices.Equal(got, want) {
		t.Errorf("ids %v, want %v", got, want)
	}
	if _, err := f.s.ChangeCutoff(ctx, "beitraege", "2025-06-15", "sub-kasse", false); err != nil {
		t.Fatal(err)
	}
	if got := inboxClear(t, f.checklist(t, 2025)).IDs; len(got) != 2 {
		t.Errorf("ids after an earlier cutoff %v", got)
	}
}

// TestClosingDisturbedSource: a source whose last fetch failed is named
// in disturbed_sources, from the own database only. It is no check, does
// not change checklist_sha256, refuses no closing and voids no waiting
// approval.
func TestClosingDisturbedSource(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.connect(t, "2025-06-01")
	f.setFourEyes(t, true)
	before := f.checklist(t, 2025)
	if len(before.DisturbedSources) != 0 {
		t.Fatalf("disturbed %v", before.DisturbedSources)
	}
	a, err := f.s.RequestClose(ctx, 2025, f.closeInput(t), "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.InboxSourceFailed(ctx, "beitraege", SourceUnavailable); err != nil {
		t.Fatal(err)
	}
	c := f.checklist(t, 2025)
	if !slices.Equal(c.DisturbedSources, []string{"beitraege"}) {
		t.Errorf("disturbed %v", c.DisturbedSources)
	}
	if c.ChecklistSHA256 != before.ChecklistSHA256 || !inboxClear(t, c).OK || len(c.failed()) != 0 {
		t.Errorf("disturbed source changed the checklist: %+v", c.Checks)
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-vorstand"); err != nil {
		t.Fatal(err)
	}
	if f.count(t, `SELECT count(*) FROM year_closings`) != 1 {
		t.Fatal("not closed")
	}
}

// sqlText is v as an SQL literal: NULL for nil and "".
func sqlText(v any) string {
	if v == nil || v == "" {
		return "NULL"
	}
	return "'" + fmt.Sprint(v) + "'"
}

// TestCarryPreview: missing, equal, different and conflicting opening
// balances of the next year (AK 4).
func TestCarryPreview(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	// K3 closes 2025 with 5.00 and spends 8.00 on 2026-01-01 from an
	// opening of 10.00: with 5.00 carried it would be negative.
	f.clock.set(noon("2025-12-31"))
	k3, err := f.s.CreateAccount(ctx, AccountInput{Code: "K3", Name: "Kasse 3", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.opening(t, k3.ID, 2025, 500)
	f.countCash(t, k3.ID, "2025-12-31", 500)
	// G has an opening balance in 2026 but none and nothing in 2025.
	g, err := f.s.CreateAccount(ctx, AccountInput{Code: "G", Name: "Sparbuch", Kind: KindBank}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.clock.set(noon("2026-01-02"))
	if _, err := f.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	// H is created after 2025: the closing leaves its opening balance.
	h, err := f.s.CreateAccount(ctx, AccountInput{Code: "H", Name: "Festkonto", Kind: KindBank}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.opening(t, h.ID, 2026, 900)
	f.opening(t, f.cash, 2026, 3_000)
	f.opening(t, k3.ID, 2026, 1_000)
	f.opening(t, g.ID, 2026, 250)
	f.book(t, f.expense(k3.ID, "2026-01-01", 800))
	c := f.checklist(t, 2025)
	manual := OpeningManual
	want := map[string]ClosingCarry{
		f.bank: {AccountID: f.bank, CarriedCents: 30_000, DifferenceCents: -30_000},
		f.cash: {AccountID: f.cash, CurrentCents: ptr[int64](3_000), CurrentSource: &manual, CarriedCents: 4_000, DifferenceCents: -1_000},
		k3.ID: {AccountID: k3.ID, CurrentCents: ptr[int64](1_000), CurrentSource: &manual, CarriedCents: 500, Conflict: true,
			DifferenceCents: 500, Correctable: true},
		g.ID: {AccountID: g.ID, CurrentCents: ptr[int64](250), CurrentSource: &manual, CarriedCents: 0, DifferenceCents: 250},
	}
	if len(c.Carry) != len(want) {
		t.Fatalf("%+v", c.Carry)
	}
	for _, got := range c.Carry {
		w := want[got.AccountID]
		gj, _ := json.Marshal(got)
		wj, _ := json.Marshal(w)
		if string(gj) != string(wj) {
			t.Errorf("carry %s, want %s", gj, wj)
		}
	}
	if c.NextYearCreated {
		t.Error("next year exists")
	}
	for _, it := range c.Checks {
		if it.OK != (it.Key != CheckCarryPossible) {
			t.Errorf("%+v", it)
		}
	}
	// The same opening balance is no conflict even with a count.
	f2 := newClosingFixture(t)
	if _, err := f2.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f2.opening(t, f2.cash, 2026, 4_000)
	f2.countCash(t, f2.cash, "2026-01-02", 4_000)
	for _, cr := range f2.checklist(t, 2025).Carry {
		if cr.Conflict {
			t.Errorf("%+v", cr)
		}
	}
}

// TestCarryZero: the closing carries a balance of 0 as well, so no
// opening balance of 2026 of an account in the closing can be set by
// hand afterwards, also of a deactivated one; an account created after
// 2025 or deactivated without anything in 2025 stays free (R4-l). The
// wizard sees the carried balances as set.
func TestCarryZero(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.clock.set(noon("2025-12-31"))
	create := func(code, kind string) string {
		t.Helper()
		in := AccountInput{Code: code, Name: "Konto " + code, Kind: kind}
		if kind == KindCash {
			in.CashMode = ptr(CashLedger)
		}
		a, err := f.s.CreateAccount(ctx, in, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		return a.ID
	}
	deactivate := func(id string) {
		t.Helper()
		if _, err := f.s.PatchAccount(ctx, id, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
			t.Fatal(err)
		}
	}
	empty, unset, gone, unused := create("K2", KindCash), create("K3", KindCash), create("D", KindBank), create("E", KindBank)
	f.opening(t, empty, 2025, 700)
	f.book(t, f.expense(empty, "2025-12-20", 700))
	f.opening(t, gone, 2025, 0)
	deactivate(gone)
	deactivate(unused)
	f.clock.set(noon("2026-01-02"))

	c := f.checklist(t, 2025)
	carried := map[string]int64{}
	for _, cr := range c.Carry {
		if cr.Conflict || cr.CurrentCents != nil {
			t.Errorf("%+v", cr)
		}
		carried[cr.AccountID] = cr.CarriedCents
	}
	want := map[string]int64{f.bank: 30_000, f.cash: 4_000, empty: 0, unset: 0, gone: 0}
	if fmt.Sprint(carried) != fmt.Sprint(want) {
		t.Fatalf("carry %v, want %v", carried, want)
	}
	got, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	closed := map[string]int64{}
	for _, b := range got.Balances {
		closed[b.AccountID] = b.ClosingCents
	}
	if fmt.Sprint(closed) != fmt.Sprint(want) {
		t.Fatalf("balances %v, want %v", closed, want)
	}
	if n := f.count(t, `SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED'`); n != len(want) {
		t.Fatalf("carried %d", n)
	}

	later := create("L", KindBank)
	for _, id := range []string{empty, unset, gone} {
		if _, err := f.s.SetOpening(ctx, id, 2026, 50_000, "sub-setup"); !errors.Is(err, ErrOpeningCarried) {
			t.Errorf("%s: %v", id, err)
		}
	}
	setup, err := f.s.Setup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if setup.Steps.Accounts {
		t.Error("L has no opening balance yet")
	}
	for _, id := range []string{later, unused} {
		if _, err := f.s.SetOpening(ctx, id, 2026, 500, "sub-setup"); err != nil {
			t.Errorf("%s: %v", id, err)
		}
	}
	if setup, err = f.s.Setup(ctx); err != nil || !setup.Steps.Accounts {
		t.Fatalf("%+v %v", setup, err)
	}
	accounts, err := f.s.Accounts(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range accounts {
		if want := a.ID != later && a.ID != unused; a.OpeningLocked != want {
			t.Errorf("%s: locked %v", a.Code, a.OpeningLocked)
		}
	}
}

// TestCloseYear: a green closing closes the year, writes the closing,
// opens 2026, carries the balances and audits without amounts (AK 5);
// bookings of 2026 made before stay and count on the carried balance
// (AK 8).
func TestCloseYear(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	c := f.checklist(t, 2025)
	got, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	if got.ChainHead != c.ChainHead || got.EntryCount != 2 || got.CountCount != 1 || got.CountsSHA256 != c.CountsSHA256 ||
		got.ChecklistSHA256 != c.ChecklistSHA256 || len(got.Balances) != 2 {
		t.Fatalf("%+v", got)
	}
	for _, b := range got.Balances {
		switch b.AccountID {
		case f.bank:
			if b.ClosingCents != 30_000 || b.StatementCents == nil || *b.StatementCents != 30_000 {
				t.Errorf("%+v", b)
			}
		case f.cash:
			if b.ClosingCents != 4_000 || b.StatementCents != nil {
				t.Errorf("%+v", b)
			}
		}
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM fiscal_years WHERE year = 2025 AND state = 'CLOSED'`:                                                       1,
		`SELECT count(*) FROM fiscal_years WHERE year = 2026 AND state = 'OPEN' AND opened_by_sub = 'sub-close'`:                         1,
		`SELECT count(*) FROM year_closings WHERE year = 2025 AND closed_by_sub = 'sub-close' AND retain_until = '2035-12-31'`:           1,
		`SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND set_by_sub = 'sub-close'`:                    2,
		`SELECT amount_cents FROM opening_balances WHERE year = 2026 AND account_id = '` + f.bank + `'`:                                  30_000,
		`SELECT amount_cents FROM opening_balances WHERE year = 2026 AND account_id = '` + f.cash + `'`:                                  4_000,
		`SELECT count(*) FROM audit_log WHERE action = 'YEAR_CLOSED' AND object_id = '2025' AND detail = 'CLOSED' AND sub = 'sub-close'`: 1,
		`SELECT count(*) FROM audit_log WHERE action = 'OPENING_SET' AND detail = 'CARRIED' AND object_id LIKE '%:2026'`:                 2,
		`SELECT count(*) FROM audit_log WHERE action = 'YEAR_OPENED' AND object_id = '2026' AND sub = 'sub-close'`:                       1,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	if c2 := f.checklist(t, 2025); c2.State != YearClosed || len(c2.Closings) != 1 || c2.Closings[0].ID != got.ID {
		t.Fatalf("%+v", c2)
	}
}

// TestCarriedIntoBookedYear: an entry of 2026 made before the closing
// stays; preview and overview of 2026 count on the carried balance, and
// that balance overrides a missing one although 2026 is booked (AK 8).
func TestCarriedIntoBookedYear(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	if _, err := f.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f.book(t, f.income(f.cash, "2026-01-02", 200))
	c := f.checklist(t, 2025)
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close"); err != nil {
		t.Fatal(err)
	}
	p, err := f.s.CountPreview(ctx, f.cash, "2026-01-02")
	if err != nil || p.OpeningCents != 4_000 || p.BookCents != 4_200 {
		t.Fatalf("%+v %v", p, err)
	}
	o, err := f.s.Overview(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range o.Accounts {
		if a.ID == f.cash && (a.OpeningCents != 4_000 || a.ClosingCents != 4_200 || a.OpeningMissing) {
			t.Errorf("%+v", a)
		}
	}
	if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.Count != 1 {
		t.Fatalf("%+v %v", res, err)
	}
}

// TestCloseYearRefused: every refusal changes nothing (AK 6).
func TestCloseYearRefused(t *testing.T) {
	ctx := context.Background()
	good := func(f closingFixture) CloseInput {
		return CloseInput{ChecklistSHA256: f.checklist(t, 2025).ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, f closingFixture) CloseInput
		check func(f closingFixture, err error) bool
	}{
		{"checklist failed", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			f.clock.set(noon("2025-12-31"))
			return in
		}, func(f closingFixture, err error) bool {
			var e *ChecklistFailedError
			return errors.As(err, &e) && slices.Equal(e.Keys, []string{CheckYearEnded})
		}},
		{"checklist changed by a booking", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			f.book(t, f.income(f.bank, "2025-12-30", 1))
			in.Bank[0].StatementCents = 30_001
			return in
		}, func(f closingFixture, err error) bool { return errors.Is(err, ErrChecklistChanged) }},
		{"other hash", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			in.ChecklistSHA256 = strings.Repeat("0", 64)
			return in
		}, func(f closingFixture, err error) bool { return errors.Is(err, ErrChecklistChanged) }},
		{"bank amount", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			in.Bank[0].StatementCents = 29_999
			return in
		}, func(f closingFixture, err error) bool {
			var e *BankMismatchError
			return errors.As(err, &e) && slices.Equal(e.Accounts, []string{f.bank})
		}},
		{"bank missing", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			in.Bank = nil
			return in
		}, func(f closingFixture, err error) bool {
			var e *BankMismatchError
			return errors.As(err, &e) && slices.Equal(e.Accounts, []string{f.bank})
		}},
		{"bank extra account", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			in.Bank = append(in.Bank, BankStatement{f.cash, 4_000})
			return in
		}, func(f closingFixture, err error) bool {
			var e *BankMismatchError
			return errors.As(err, &e) && slices.Equal(e.Accounts, []string{f.cash})
		}},
		{"bank twice", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			in.Bank = append(in.Bank, in.Bank[0])
			return in
		}, func(f closingFixture, err error) bool { return errors.Is(err, ErrInvalid) }},
		{"restore open", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			if err := os.WriteFile(f.marker, []byte("2026-01-01T03:00:00Z"), 0o600); err != nil {
				t.Fatal(err)
			}
			return in
		}, func(f closingFixture, err error) bool { return errors.Is(err, ErrRestoreUnconfirmed) }},
		{"closed already", func(t *testing.T, f closingFixture) CloseInput {
			in := good(f)
			if _, err := f.s.CloseYear(ctx, 2025, in, "sub-close"); err != nil {
				t.Fatal(err)
			}
			return in
		}, func(f closingFixture, err error) bool { return errors.Is(err, ErrYearClosed) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			in := tc.setup(t, f)
			before := f.state(t)
			_, err := f.s.CloseYear(ctx, 2025, in, "sub-close")
			if !tc.check(f, err) {
				t.Fatalf("%v", err)
			}
			if after := f.state(t); after != before {
				t.Fatalf("changed: %s → %s", before, after)
			}
		})
	}
	f := newClosingFixture(t)
	if _, err := f.s.CloseYear(ctx, 2030, CloseInput{}, "sub-close"); !errors.Is(err, ErrYearNotFound) {
		t.Fatal(err)
	}
}

// TestClosedYearLocked: after the closing nothing is booked, reversed,
// counted, drafted or opened in the year, and a carried balance stays
// (AK 7).
func TestClosedYearLocked(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	entries, _, err := f.s.Entries(ctx, f.bank, 2025, 0, 10)
	if err != nil {
		t.Fatal(err)
	}
	c := f.checklist(t, 2025)
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close"); err != nil {
		t.Fatal(err)
	}
	draft, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{}`), "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.s.CountPreview(ctx, f.cash, "2025-12-31")
	if err != nil {
		t.Fatal(err)
	}
	for name, err := range map[string]error{
		"book": func() error {
			_, err := f.s.BookEntries(ctx, []NewEntry{f.income(f.bank, "2025-12-30", 1)}, Source{Kind: SourceManual}, "sub-kasse")
			return err
		}(),
		"reverse": func() error {
			_, err := f.s.ReverseEntry(ctx, entries[0].ID, "2025-12-31", "Fehler", "sub-kasse")
			return err
		}(),
		"count": func() error {
			_, err := f.s.SaveCount(ctx, f.cash, CountInput{CountedOn: "2025-12-31", Denominations: coins(4_000), BookCents: p.BookCents}, "sub-kasse")
			return err
		}(),
		"create draft": func() error {
			_, err := f.s.CreateDraft(ctx, f.bank, json.RawMessage(`{"booked_on":"2025-12-30"}`), "sub-kasse")
			return err
		}(),
		"update draft": func() error {
			_, err := f.s.UpdateDraft(ctx, draft.ID, f.bank, json.RawMessage(`{"booked_on":"2025-12-30"}`), AnyAccount)
			return err
		}(),
		"opening": func() error { _, err := f.s.SetOpening(ctx, f.bank, 2025, 1, "sub-setup"); return err }(),
	} {
		if !errors.Is(err, ErrYearClosed) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := f.s.SetOpening(ctx, f.cash, 2026, 4_000, "sub-setup"); !errors.Is(err, ErrOpeningCarried) {
		t.Errorf("carried: %v", err)
	}
	if _, err := f.s.UpdateDraft(ctx, draft.ID, f.bank, json.RawMessage(`{"booked_on":"2026-01-02"}`), AnyAccount); err != nil {
		t.Errorf("draft of 2026: %v", err)
	}
	// /vos/erase may clear set_by_sub in the closed year.
	if _, _, err := f.s.EraseAccount(ctx, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM opening_balances WHERE year = 2025 AND set_by_sub IS NULL`); n != 2 {
		t.Fatalf("%d", n)
	}
}

// TestPurgeClosings: the purge run deletes the closing with the records
// of its year, not earlier (AK 10).
func TestPurgeClosings(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	c := f.checklist(t, 2025)
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close"); err != nil {
		t.Fatal(err)
	}
	if res, err := f.s.PurgeRecords(ctx); err != nil || res != (PurgeResult{}) {
		t.Fatalf("%+v %v", res, err)
	}
	f.exec(t, `DROP TRIGGER year_closings_immutable`, `DROP TRIGGER entries_immutable`, `DROP TRIGGER cash_counts_immutable`,
		`UPDATE year_closings SET retain_until = '2020-12-31'`, `UPDATE entries SET retain_until = '2020-12-31'`,
		`UPDATE cash_counts SET retain_until = '2020-12-31'`)
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Years != 1 || res.Closings != 1 || res.Entries != 2 || res.Counts != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM year_closings`); n != 0 {
		t.Fatalf("%d", n)
	}
}

// TestClosingSubjects: export lists the closings of the subject, erase
// keeps them.
func TestClosingSubjects(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	c := f.checklist(t, 2025)
	got, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: c.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_000}}}, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-close")
	if err != nil || len(exp.YearClosings) != 1 || exp.YearClosings[0] != (ClosingRef{Year: 2025, ClosedAt: got.ClosedAt}) {
		t.Fatalf("%+v %v", exp.YearClosings, err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-close"); err != nil {
		t.Fatal(err)
	}
	if by, err := f.s.ClosingsBy(ctx, "sub-close"); err != nil || !by {
		t.Fatalf("%v %v", by, err)
	}
}
