package store

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// closedBox is newFestFixture with the ledger box K: 5.00 from the bank,
// an income of 1.00 and an expense of 0.50 on 2026-06-13, counted and
// closed to the bank that day. It returns the return (TRANSFER_OUT on K
// first), the income and the expense; today is 2026-06-20.
func closedBox(t *testing.T) (festFixture, []Entry, Entry, Entry) {
	t.Helper()
	f := newFestFixture(t)
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-13", Text: "Wechselgeld", AmountCents: 500})
	income := f.book(t, f.income(f.cash, "2026-06-13", 100))[0]
	expense := f.book(t, f.expense(f.cash, "2026-06-13", 50))[0]
	f.countAt(t, f.cash, "2026-06-13", 550)
	got, err := f.s.CloseCashBox(context.Background(), f.cash, f.bank, "2026-06-13", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || got.Entries[0].AccountID != f.cash || got.Entries[0].Kind != KindTransferOut || got.Account.Active {
		t.Fatalf("%+v", got)
	}
	f.clock.set(noon("2026-06-20"))
	return f, got.Entries, income, expense
}

// setActive switches account as sub-admin (four eyes off).
func (f festFixture) setActive(t *testing.T, account string, active bool) {
	t.Helper()
	if _, err := f.s.PatchAccount(context.Background(), account, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(active)}}, "sub-admin"); err != nil {
		t.Fatal(err)
	}
}

// TestReverseClosedCashBox: a reversal of an entry on a closed cash box,
// or of a transfer with one half there, is ErrCashBoxClosed and books
// nothing – no entry, no number, no line in the audit log; once the box
// is active again the same reversal goes through. An inactive bank
// account still takes a reversal (F3a-v AK 1).
func TestReverseClosedCashBox(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name string
		// setup returns the entry to reverse; before runs after
		// reactivating, ahead of the reversal.
		setup  func(*testing.T, festFixture, []Entry, Entry, Entry) string
		before func(*testing.T, festFixture)
	}{
		{name: "return, half on the box", setup: func(_ *testing.T, _ festFixture, ret []Entry, _, _ Entry) string { return ret[0].ID }},
		{name: "return, half on the target", setup: func(_ *testing.T, _ festFixture, ret []Entry, _, _ Entry) string { return ret[1].ID }},
		{name: "expense before the closing", setup: func(_ *testing.T, _ festFixture, _ []Entry, _, expense Entry) string { return expense.ID }},
		{name: "income before the closing", setup: func(_ *testing.T, _ festFixture, _ []Entry, income, _ Entry) string { return income.ID },
			// The box is empty after the closing: the reversal of the
			// income needs the money back first.
			before: func(t *testing.T, f festFixture) {
				f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-20", Text: "Wechselgeld", AmountCents: 100})
			}},
		{name: "deactivated by hand", setup: func(t *testing.T, f festFixture, _ []Entry, _, _ Entry) string {
			box, err := f.s.CreateAccount(context.Background(), AccountInput{Code: "K2", Name: "Handkasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-setup")
			if err != nil {
				t.Fatal(err)
			}
			f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &box.ID, BookedOn: "2026-06-20", Text: "Wechselgeld", AmountCents: 300})
			e := f.book(t, f.expense(box.ID, "2026-06-20", 100))[0]
			f.setActive(t, box.ID, false)
			return e.ID
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, ret, income, expense := closedBox(t)
			id := tc.setup(t, f, ret, income, expense)
			e, err := f.s.Entry(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			before := f.state(t)
			if _, err := f.s.ReverseEntry(ctx, id, "2026-06-20", "Falsch gebucht", "sub-kasse"); !errors.Is(err, ErrCashBoxClosed) {
				t.Fatalf("%v, want ErrCashBoxClosed", err)
			}
			if after := f.state(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
			box := e.AccountID
			if box == f.bank {
				box = *e.PairAccountID
			}
			f.setActive(t, box, true)
			if tc.before != nil {
				tc.before(t, f)
			}
			rev, err := f.s.ReverseEntry(ctx, id, "2026-06-20", "Falsch gebucht", "sub-kasse")
			if err != nil {
				t.Fatal(err)
			}
			if want := 1 + btoi(e.TransferPairID != nil); len(rev) != want {
				t.Fatalf("%d reversals, want %d", len(rev), want)
			}
		})
	}

	t.Run("inactive bank account", func(t *testing.T) {
		f := newFestFixture(t)
		e := f.book(t, f.income(f.bank, "2026-06-13", 100))[0]
		f.setActive(t, f.bank, false)
		if _, err := f.s.ReverseEntry(ctx, e.ID, "2026-06-13", "Falsch gebucht", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	})
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// TestReverseClosedCashBoxFourEyes: with four eyes a request on a closed
// cash box is ErrCashBoxClosed and writes no approval; an approval
// requested before the box was closed fails on confirming with
// ErrCashBoxClosed and stays PENDING, books nothing, and is confirmed once
// the box is active again (F3a-v AK 2).
func TestReverseClosedCashBoxFourEyes(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	transfer := f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-13", Text: "Wechselgeld", AmountCents: 500})
	expense := f.book(t, f.expense(f.cash, "2026-06-13", 50))[0]
	f.setFourEyes(t, true)
	a, err := f.s.RequestReverse(ctx, expense.ID, "2026-06-13", "Falsch gebucht", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f.countAt(t, f.cash, "2026-06-13", 450)
	f.withoutFourEyes(t, func() error {
		_, err := f.s.CloseCashBox(ctx, f.cash, f.bank, "2026-06-13", "sub-kasse")
		return err
	})
	f.clock.set(noon("2026-06-14"))

	before := f.state(t)
	approvals := f.count(t, `SELECT count(*) FROM approvals`)
	for _, id := range []string{transfer[0].ID, transfer[1].ID} {
		if _, err := f.s.RequestReverse(ctx, id, "2026-06-14", "Falsch gebucht", "sub-kasse"); !errors.Is(err, ErrCashBoxClosed) {
			t.Fatalf("%v, want ErrCashBoxClosed", err)
		}
	}
	if _, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite"); !errors.Is(err, ErrCashBoxClosed) {
		t.Fatalf("%v, want ErrCashBoxClosed", err)
	}
	if n := f.count(t, `SELECT count(*) FROM approvals`); n != approvals {
		t.Fatalf("%d approvals, were %d", n, approvals)
	}
	if n := f.count(t, `SELECT count(*) FROM approvals WHERE id = ? AND state = ?`, a.ID, ApprovalPending); n != 1 {
		t.Fatal("approval no longer pending")
	}
	if after := f.state(t); after != before {
		t.Fatalf("state %s, was %s", after, before)
	}

	f.withoutFourEyes(t, func() error {
		_, err := f.s.PatchAccount(ctx, f.cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(true)}}, "sub-admin")
		return err
	})
	got, err := f.s.ConfirmApproval(ctx, a.ID, a.PayloadSHA256, "sub-zweite")
	if err != nil || got.State != ApprovalConfirmed {
		t.Fatalf("%+v %v", got, err)
	}
	if n := f.count(t, `SELECT count(*) FROM entries WHERE reverses_id = ?`, expense.ID); n != 1 {
		t.Fatalf("%d reversals", n)
	}
}

// TestTriggerNoReverseClosedCash: the database refuses a reversal on an
// inactive cash box written past the Go check; an ordinary entry on an
// active box and a reversal on an inactive bank account pass (F3a-v
// AK 3).
func TestTriggerNoReverseClosedCash(t *testing.T) {
	ctx := context.Background()
	f, ret, income, _ := closedBox(t)
	bankIncome := f.book(t, f.income(f.bank, "2026-06-20", 100))[0]
	other, err := f.s.CreateAccount(ctx, AccountInput{Code: "K2", Name: "Handkasse", Kind: KindCash, CashMode: ptr(CashLedger)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.setActive(t, f.bank, false)
	// insert writes e as the store writes any entry, without checkReverse,
	// and rolls back.
	insert := func(e Entry) error {
		tx, err := f.s.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		return f.s.insertEntry(ctx, tx, &e, "sub-kasse")
	}
	reversal := func(o Entry) Entry {
		return Entry{AccountID: o.AccountID, BookedOn: "2026-06-20", Kind: counterKind(o.Kind), AmountCents: o.AmountCents, Text: "Falsch gebucht",
			ReversesID: &o.ID, Source: SourceManual, Lines: o.Lines}
	}
	for _, tc := range []struct {
		name    string
		e       Entry
		refused bool
	}{
		{"reversal on the closed box", reversal(income), true},
		{"reversal of the return on the closed box", reversal(ret[0]), true},
		{"entry on an active box", Entry{AccountID: other.ID, BookedOn: "2026-06-20", Kind: KindIn, AmountCents: 100, Text: "Spende", Source: SourceManual,
			Lines: []Line{{LineNo: 1, Area: "IDEELL", CategoryID: f.in, AmountCents: 100}}}, false},
		{"reversal on an inactive bank account", reversal(bankIncome), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := insert(tc.e)
			if tc.refused && (err == nil || !strings.Contains(err.Error(), "closed cash box")) {
				t.Fatalf("%v, want the trigger", err)
			}
			if !tc.refused && err != nil {
				t.Fatal(err)
			}
		})
	}
}

// migrationsBefore0030 returns every migration before
// *_entries_no_reverse_closed_cash.sql, chosen by name (the last of them
// 0029_ledger_sources_disconnect.sql).
func migrationsBefore0030(t *testing.T) fstest.MapFS {
	t.Helper()
	names, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	found := false
	for _, n := range names {
		if strings.HasSuffix(n, "_entries_no_reverse_closed_cash.sql") {
			found = true
			break
		}
		body, err := fs.ReadFile(migrationFiles, n)
		if err != nil {
			t.Fatal(err)
		}
		old[n] = &fstest.MapFile{Data: body}
	}
	if !found || len(old) != 29 || old["migrations/0029_ledger_sources_disconnect.sql"] == nil {
		t.Fatalf("migration found %v after %d others", found, len(old))
	}
	return old
}

// reverseAsBefore reverses id as the module did before F3a-v, when a
// closed cash box took a reversal: the box is active for the moment of
// the reversal only, set by SQL, so that no ACCOUNT_CHANGED is written.
func reverseAsBefore(t *testing.T, s *Store, box, id, day string) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE accounts SET active = 1 WHERE id = ?`, box); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReverseEntry(context.Background(), id, day, "Falsch geschlossen", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE accounts SET active = 0 WHERE id = ?`, box); err != nil {
		t.Fatal(err)
	}
}

// TestMigrateToNoReverseClosedCash: a database of 2026.11.71 (every
// migration before *_entries_no_reverse_closed_cash.sql) with a closed
// cash box that took the reversal of its return and of an expense after
// the closing – a closed box with a balance – migrates to 0030; the rows
// stay as they were and the chain complete, the trigger refuses the next
// reversal there (F3a-v AK 4).
func TestMigrateToNoReverseClosedCash(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "finanzen.db")
	c := &clock{now: noon("2026-06-13")}
	before, err := openFS(ctx, p, Options{Now: c.Now}, migrationsBefore0030(t))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := before.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f := fixture{s: before}
	for _, a := range []AccountInput{{Code: "B", Name: "Girokonto", Kind: KindBank}, {Code: "K", Name: "Barkasse", Kind: KindCash, CashMode: ptr(CashLedger)}} {
		acc, err := before.CreateAccount(ctx, a, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		if a.Kind == KindBank {
			f.bank = acc.ID
		} else {
			f.cash = acc.ID
		}
	}
	f.in, f.out, f.both, f.cc = seedCatalog(t, before)
	ff := festFixture{fixture: f, clock: c}
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-13", Text: "Wechselgeld", AmountCents: 500})
	expense := f.book(t, f.expense(f.cash, "2026-06-13", 50))[0]
	ff.countAt(t, f.cash, "2026-06-13", 450)
	got, err := before.CloseCashBox(ctx, f.cash, f.bank, "2026-06-13", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	c.set(noon("2026-06-20"))
	reverseAsBefore(t, before, f.cash, got.Entries[0].ID, "2026-06-20")
	reverseAsBefore(t, before, f.cash, expense.ID, "2026-06-20")
	rows := func(s *Store) string {
		t.Helper()
		var out string
		if err := s.db.QueryRow(`SELECT group_concat(r, '|') FROM (SELECT concat_ws(',', id, account_id, number, doc_no, kind, amount_cents,
			coalesce(reverses_id, '-'), hash) AS r FROM entries ORDER BY id)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		var active int
		if err := s.db.QueryRow(`SELECT active FROM accounts WHERE id = ?`, f.cash).Scan(&active); err != nil || active != 0 {
			t.Fatalf("box active %d %v", active, err)
		}
		if chain, err := s.VerifyChain(ctx, 2026); err != nil || chain.State != ChainComplete {
			t.Fatalf("%+v %v", chain, err)
		}
		return out
	}
	was := rows(before)
	if balance := f.count(t, `SELECT sum(CASE WHEN kind IN ('IN', 'TRANSFER_IN', 'TAKINGS') THEN amount_cents ELSE -amount_cents END)
		FROM entries WHERE account_id = ?`, f.cash); balance != 500 {
		t.Fatalf("balance %d", balance)
	}
	before.Close()

	s := open(t, p, Options{Now: c.Now})
	if now := rows(s); now != was {
		t.Fatalf("rows\n%s\nwere\n%s", now, was)
	}
	var version int
	if err := s.db.QueryRow(`SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil || version != latestVersion(t) {
		t.Fatalf("version %d %v", version, err)
	}
	if !strings.Contains(schema(t, s.db), "trigger entries_no_reverse_closed_cash") {
		t.Fatal("no trigger")
	}
	// The reversal of the transfer that filled the box is refused, by Go and
	// by the trigger.
	list, err := queryEntries(ctx, s.db, `WHERE e.account_id = ? AND e.text = 'Wechselgeld'`, f.cash)
	if err != nil || len(list) != 1 {
		t.Fatalf("%+v %v", list, err)
	}
	fill := list[0]
	if _, err := s.ReverseEntry(ctx, fill.ID, "2026-06-20", "Falsch gebucht", "sub-kasse"); !errors.Is(err, ErrCashBoxClosed) {
		t.Fatalf("%v, want ErrCashBoxClosed", err)
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		r := Entry{AccountID: fill.AccountID, BookedOn: "2026-06-20", Kind: counterKind(fill.Kind), AmountCents: fill.AmountCents, Text: "x",
			ReversesID: &fill.ID, Source: SourceManual, Lines: fill.Lines}
		return s.insertEntry(ctx, tx, &r, "sub-kasse")
	})
	if err == nil || !strings.Contains(err.Error(), "closed cash box") {
		t.Fatalf("%v, want the trigger", err)
	}
}

// TestCarryCorrectionClosedCashBox: the carry correction of a closing
// still books on a cash box deactivated since: it is no reversal, the
// trigger of 0030 leaves it alone (F3a-v, out of scope stays as it is).
func TestCarryCorrectionClosedCashBox(t *testing.T) {
	f := newClosingFixture(t)
	conflictCounted(t, f)
	f.exec(t, `UPDATE accounts SET active = 0 WHERE id = '`+f.cash+`'`)
	f.clock.set(noon("2026-01-05"))
	got, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "Anfangsbestand geschätzt"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CarryCorrections) != 1 || got.CarryCorrections[0].AccountID != f.cash {
		t.Fatalf("%+v", got.CarryCorrections)
	}
}

// yearEndBox is 2025 open on 2026-01-05 with the cash box F1 opened with
// 200.00 from the bank, counted and closed on 2025-12-02.
func yearEndBox(t *testing.T) (festFixture, Account, CashBoxResult) {
	t.Helper()
	f, c := clockFixture(t, noon("2025-12-02"), Options{})
	f.opening(t, f.bank, 2025, 100_000)
	f.opening(t, f.cash, 2025, 0)
	ff := festFixture{fixture: f, clock: c}
	box := ff.open(t, "F1", 20_000, "2025-12-02").Account
	ff.countAt(t, box.ID, "2025-12-02", 20_000)
	got, err := f.s.CloseCashBox(context.Background(), box.ID, f.bank, "2025-12-02", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	c.set(noon("2026-01-05"))
	return ff, box, got
}

// closeYear2025 closes 2025 with the bank as the book has it.
func (f festFixture) closeYear2025(t *testing.T) (YearChecklist, error) {
	t.Helper()
	ctx := context.Background()
	cl, err := f.s.YearChecklist(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	var bank []BankStatement
	for _, b := range cl.Bank {
		bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	_, err = f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank}, "sub-close")
	return cl, err
}

// cashCounted is the check cash_counted of cl.
func cashCounted(t *testing.T, cl YearChecklist) CheckItem {
	t.Helper()
	for _, c := range cl.Checks {
		if c.Key == CheckCashCounted {
			return c
		}
	}
	t.Fatal("no cash_counted")
	return CheckItem{}
}

// TestReverseClosedCashBoxYearEnd: today in 2026, 2025 open, the box
// closed on 2025-12-02; the reversal of its return is ErrCashBoxClosed,
// the closing of 2025 goes through with cash_counted met and carries
// the box with 0. A box closed with a balance (a reversal from before
// F3a-v) is named by cash_counted and keeps the closing back until it is
// active again, counted on December 31st and closed (F3a-v AK 5).
func TestReverseClosedCashBoxYearEnd(t *testing.T) {
	ctx := context.Background()
	t.Run("refused", func(t *testing.T) {
		f, box, got := yearEndBox(t)
		for _, e := range got.Entries {
			if _, err := f.s.ReverseEntry(ctx, e.ID, "2025-12-31", "Falsch geschlossen", "sub-kasse"); !errors.Is(err, ErrCashBoxClosed) {
				t.Fatalf("%v, want ErrCashBoxClosed", err)
			}
		}
		cl, err := f.closeYear2025(t)
		if err != nil {
			t.Fatalf("%v %+v", err, cl.Checks)
		}
		if c := cashCounted(t, cl); !c.OK {
			t.Fatalf("%+v", c)
		}
		if n := f.count(t, `SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND amount_cents = 0 AND account_id = ?`, box.ID); n != 1 {
			t.Fatal("box not carried with 0")
		}
	})
	t.Run("closed with a balance", func(t *testing.T) {
		f, box, got := yearEndBox(t)
		reverseAsBefore(t, f.s, box.ID, got.Entries[0].ID, "2025-12-31")
		cl, err := f.closeYear2025(t)
		var failed *ChecklistFailedError
		if !errors.As(err, &failed) || !slices.Equal(failed.Keys, []string{CheckCashCounted}) {
			t.Fatalf("%v", err)
		}
		if c := cashCounted(t, cl); c.OK || !slices.Equal(c.Accounts, []string{box.ID}) {
			t.Fatalf("%+v", c)
		}
		// The way out the checklist names: activate, count on
		// December 31st, close.
		f.setActive(t, box.ID, true)
		f.countAt(t, box.ID, "2025-12-31", 20_000)
		if _, err := f.s.CloseCashBox(ctx, box.ID, f.bank, "2025-12-31", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
		if cl, err := f.closeYear2025(t); err != nil {
			t.Fatalf("%v %+v", err, cl.Checks)
		}
		if n := f.count(t, `SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND amount_cents = 0 AND account_id = ?`, box.ID); n != 1 {
			t.Fatal("box not carried with 0")
		}
	})
}
