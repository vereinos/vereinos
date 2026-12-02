package store

import (
	"context"
	"reflect"
	"testing"
)

// lateClosing opens the cash box F1 with 200.00 on day, counts 500.00 on
// it and closes it to the bank twelve days later, so that both halves of
// the return are late. It returns the box and the return.
func (f festFixture) lateClosing(t *testing.T, day, closeOn string) (Account, CashBoxResult) {
	t.Helper()
	f.clock.set(noon(day))
	box := f.open(t, "F1", 20_000, day).Account
	f.countAt(t, box.ID, day, 50_000)
	f.clock.set(noon(closeOn))
	got, err := f.s.CloseCashBox(context.Background(), box.ID, f.bank, day, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Entries) != 2 || !got.Entries[0].Late || !got.Entries[1].Late {
		t.Fatalf("%+v", got.Entries)
	}
	return box, got
}

// closingMarks returns the doc numbers of the late items of p with the
// mark of a closing.
func closingMarks(p AuditPage) []string {
	var out []string
	for _, l := range p.Late.Items {
		if l.Closing {
			out = append(out, l.DocNo)
		}
	}
	return out
}

// closedYearWithClosing is 2025 with the cash box F1 closed late on
// 2025-12-10, closed on 2026-01-02 (today) by sub-close; 2026 has one
// late income on the bank and no closing of a cash box.
func closedYearWithClosing(t *testing.T) (festFixture, Account, CashBoxResult) {
	t.Helper()
	ctx := context.Background()
	base, c := clockFixture(t, noon("2025-12-10"), Options{})
	f := festFixture{fixture: base, clock: c}
	f.opening(t, f.bank, 2025, 100_000)
	f.opening(t, f.cash, 2025, 0)
	box, got := f.lateClosing(t, "2025-12-10", "2025-12-22")
	c.set(noon("2026-01-02"))
	cl, err := f.s.YearChecklist(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	var bank []BankStatement
	for _, b := range cl.Bank {
		bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank}, "sub-close"); err != nil {
		t.Fatalf("%v %+v", err, cl.Checks)
	}
	c.set(noon("2026-01-05"))
	f.book(t, f.income(f.bank, "2026-01-02", 1_000))
	return f, box, got
}

// TestCashBoxClosingStable: renaming and reactivating the closed cash box
// keep the mark on both halves; in the closed year facts_sha256 stays
// and an open draft takes its signature, in the open year everything
// but the list of changes (which shows the ACCOUNT_CHANGED itself)
// stays (AK 1).
func TestCashBoxClosingStable(t *testing.T) {
	patches := []AccountPatch{
		{Name: Opt[string]{Set: true, Value: ptr("Sommerfest 2026")}},
		{Active: Opt[bool]{Set: true, Value: ptr(true)}},
	}
	t.Run("open year", func(t *testing.T) {
		ctx := context.Background()
		f := newFestFixture(t)
		_, got := f.lateClosing(t, "2026-06-13", "2026-06-25")
		before, err := f.s.AuditPage(ctx, 2026)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{got.Entries[0].DocNo, got.Entries[1].DocNo}
		if marks := closingMarks(before); !reflect.DeepEqual(marks, want) {
			t.Fatalf("marks %v, want %v", marks, want)
		}
		box := got.Account.ID
		for _, p := range patches {
			if _, err := f.s.PatchAccount(ctx, box, p, "sub-admin"); err != nil {
				t.Fatal(err)
			}
			after, err := f.s.AuditPage(ctx, 2026)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(after.Late, before.Late) {
				t.Fatalf("late %+v, was %+v", after.Late, before.Late)
			}
			facts := after.AuditFacts
			facts.Changes = before.Changes
			if facts.digest() != before.FactsSHA256 {
				t.Fatal("facts changed beyond the list of changes")
			}
		}
	})
	t.Run("closed year", func(t *testing.T) {
		ctx := context.Background()
		f, box, got := closedYearWithClosing(t)
		before, err := f.s.AuditPage(ctx, 2025)
		if err != nil {
			t.Fatal(err)
		}
		want := []string{got.Entries[0].DocNo, got.Entries[1].DocNo}
		if marks := closingMarks(before); !reflect.DeepEqual(marks, want) {
			t.Fatalf("marks %v, want %v", marks, want)
		}
		d, err := f.s.CreateAuditDraft(ctx, 2025, AuditDraftInput{FactsSHA256: before.FactsSHA256, AuditedOn: "2026-01-05", Result: AuditClean,
			Discharge: DischargeYes, AuditorsExpected: 2}, "sub-pruefer")
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range patches {
			if _, err := f.s.PatchAccount(ctx, box.ID, p, "sub-admin"); err != nil {
				t.Fatal(err)
			}
			after, err := f.s.AuditPage(ctx, 2025)
			if err != nil || after.FactsSHA256 != before.FactsSHA256 {
				t.Fatalf("facts changed: %+v %v", after.Late, err)
			}
		}
		if _, _, err := f.s.SignAuditDraft(ctx, d.ID, "Erika Muster", nil, "sub-pruefer"); err != nil {
			t.Fatal(err)
		}
	})
}

// TestCashBoxClosingByHand: a late transfer booked by hand from a cash
// box with the text of a return gets no mark, also after the box was
// deactivated (AK 2).
func TestCashBoxClosingByHand(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	box := f.open(t, "F1", 20_000, "2026-06-13").Account
	f.clock.set(noon("2026-06-25"))
	moved := f.book(t, NewEntry{Kind: BookTransfer, AccountID: box.ID, ToAccountID: &f.bank, BookedOn: "2026-06-13",
		Text: CloseReturnText + " " + box.Name, AmountCents: 20_000})
	if _, err := f.s.PatchAccount(ctx, box.ID, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-admin"); err != nil {
		t.Fatal(err)
	}
	page, err := f.s.AuditPage(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	late := 0
	for _, l := range page.Late.Items {
		if l.DocNo == moved[0].DocNo || l.DocNo == moved[1].DocNo {
			late++
		}
	}
	if late != 2 || len(closingMarks(page)) != 0 {
		t.Fatalf("%+v", page.Late)
	}
	if n := f.count(t, `SELECT count(*) FROM cash_box_closings`); n != 0 {
		t.Fatalf("%d marks", n)
	}
}

// TestCashBoxClosingReversed: a return may be reversed once the box is
// active again (F3a-v); the mark stays with the return, the reversal
// (late here) has none and is a reversal.
func TestCashBoxClosingReversed(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	box, got := f.lateClosing(t, "2026-06-13", "2026-06-25")
	f.setActive(t, box.ID, true)
	rev, err := f.s.ReverseEntry(ctx, got.Entries[0].ID, "2026-06-14", "Falsch geschlossen", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	page, err := f.s.AuditPage(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{got.Entries[0].DocNo, got.Entries[1].DocNo}
	if marks := closingMarks(page); !reflect.DeepEqual(marks, want) {
		t.Fatalf("marks %v, want %v", marks, want)
	}
	lateReversals, reversals := 0, 0
	for _, l := range page.Late.Items {
		if l.DocNo == rev[0].DocNo || l.DocNo == rev[1].DocNo {
			lateReversals++
		}
	}
	for _, r := range page.Reversals.Items {
		if r.DocNo == rev[0].DocNo || r.DocNo == rev[1].DocNo {
			reversals++
		}
	}
	if lateReversals == 0 || reversals != 2 {
		t.Fatalf("late %+v reversals %+v", page.Late, page.Reversals)
	}
	if n := f.count(t, `SELECT count(*) FROM cash_box_closings`); n != 1 {
		t.Fatalf("%d marks", n)
	}
}

// TestCashBoxClosingTriggers: a mark is the TRANSFER_OUT half of the
// return and nothing else, never changed, not deleted before
// retain_until; a closing at 0 marks nothing (AK 3).
func TestCashBoxClosingTriggers(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	_, got := f.lateClosing(t, "2026-06-13", "2026-06-25")
	out := got.Entries[0]
	var row struct{ account, closedOn, createdAt, retain string }
	if err := f.s.db.QueryRow(`SELECT account_id, closed_on, created_at, retain_until FROM cash_box_closings WHERE entry_id = ?`, out.ID).
		Scan(&row.account, &row.closedOn, &row.createdAt, &row.retain); err != nil {
		t.Fatal(err)
	}
	if row.account != out.AccountID || row.closedOn != "2026-06-13" || row.createdAt != out.CreatedAt || row.retain != out.RetainUntil {
		t.Fatalf("%+v", row)
	}

	// Candidates: a transfer by hand from K (a valid shape), the transfer
	// back reversed (its TRANSFER_OUT on K is a reversal), an income.
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-25", Text: "Wechselgeld", AmountCents: 3_000})
	hand := f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: "2026-06-25", Text: "Zur Bank", AmountCents: 1_000})
	back := f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-06-25", Text: "Nachschub", AmountCents: 500})
	rev, err := f.s.ReverseEntry(ctx, back[0].ID, "2026-06-25", "Doppelt", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	revOut := rev[0]
	if revOut.Kind != KindTransferOut || revOut.AccountID != f.cash {
		t.Fatalf("%+v", rev)
	}
	income := f.book(t, f.income(f.bank, "2026-06-25", 100))[0]
	insert := func(entry, account, day, retain string) string {
		return `INSERT INTO cash_box_closings (entry_id, account_id, closed_on, created_at, retain_until) VALUES ('` + entry + `', '` +
			account + `', '` + day + `', 'x', '` + retain + `')`
	}
	h := hand[0]
	for _, tc := range []struct {
		name string
		q    string
	}{
		{"unknown entry", insert(NewUUID(), f.cash, h.BookedOn, h.RetainUntil)},
		{"other account", insert(h.ID, f.bank, h.BookedOn, h.RetainUntil)},
		{"foreign entry", insert(income.ID, f.bank, income.BookedOn, income.RetainUntil)},
		{"in half", insert(back[1].ID, f.cash, back[1].BookedOn, back[1].RetainUntil)},
		{"reversal", insert(revOut.ID, f.cash, revOut.BookedOn, revOut.RetainUntil)},
		{"other day", insert(h.ID, f.cash, "2026-06-24", h.RetainUntil)},
		{"other retain_until", insert(h.ID, f.cash, h.BookedOn, "2037-12-31")},
		{"no cash box", insert(back[0].ID, f.bank, back[0].BookedOn, back[0].RetainUntil)},
		{"second mark", insert(out.ID, out.AccountID, out.BookedOn, out.RetainUntil)},
		{"update day", `UPDATE cash_box_closings SET closed_on = '2026-06-14'`},
		{"update nothing", `UPDATE cash_box_closings SET retain_until = retain_until`},
		{"delete", `DELETE FROM cash_box_closings`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := f.s.db.Exec(tc.q); err == nil {
				t.Errorf("%s passed", tc.name)
			}
		})
	}
	if n := f.count(t, `SELECT count(*) FROM cash_box_closings`); n != 1 {
		t.Fatalf("%d marks", n)
	}
	// The shape the trigger wants passes: the cases above differ in one
	// point each.
	if _, err := f.s.db.Exec(insert(h.ID, f.cash, h.BookedOn, h.RetainUntil)); err != nil {
		t.Fatal(err)
	}

	t.Run("closing at 0", func(t *testing.T) {
		f := newFestFixture(t)
		box := f.open(t, "F2", 0, "2026-06-13").Account
		f.countAt(t, box.ID, "2026-06-13", 0)
		got, err := f.s.CloseCashBox(ctx, box.ID, f.bank, "2026-06-13", "sub-kasse")
		if err != nil || len(got.Entries) != 0 || got.Account.Active {
			t.Fatalf("%+v %v", got, err)
		}
		if n := f.count(t, `SELECT count(*) FROM cash_box_closings`); n != 0 {
			t.Fatalf("%d marks", n)
		}
	})
}

// TestMigrateToCashBoxClosings: a database at 0012 with a late closing
// of a cash box in 2025 (box inactive) and a year 2026 without one
// migrates to 0013; the migration marks the closing by the old rule and
// facts_sha256 of both years stays; the chain stays complete (AK 4).
func TestMigrateToCashBoxClosings(t *testing.T) {
	ctx := context.Background()
	f, _, got := closedYearWithClosing(t)
	var path string
	if err := f.s.db.QueryRow(`SELECT file FROM pragma_database_list WHERE name = 'main'`).Scan(&path); err != nil {
		t.Fatal(err)
	}
	hashes := func(s *Store) map[int]string {
		t.Helper()
		out := map[int]string{}
		for _, y := range []int{2025, 2026} {
			p, err := s.AuditPage(ctx, y)
			if err != nil {
				t.Fatal(err)
			}
			out[y] = p.FactsSHA256
			if y == 2025 && len(closingMarks(p)) != 2 {
				t.Fatalf("marks %+v", p.Late)
			}
			if chain, err := s.VerifyChain(ctx, y); err != nil || chain.State != ChainComplete {
				t.Fatalf("%d: %+v %v", y, chain, err)
			}
		}
		return out
	}
	// Before 0013 the rule was: TRANSFER_OUT of an inactive cash box
	// with the text of the return and its name; it marks this closing,
	// as the table does now.
	before := hashes(f.s)
	f.s.Close()

	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	// Back to 0012: the tables of later migrations go too.
	for _, q := range append(undoApprovals, `DROP TABLE cash_box_closings`, `DROP TABLE reserve_moves`, `DROP TABLE reserves`, `DROP TABLE budget_lines`,
		`DROP TABLE budgets`, `DELETE FROM schema_migrations WHERE version >= 13`) {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	var old int
	if err := db.QueryRow(`SELECT count(*) FROM entries e JOIN accounts a ON a.id = e.account_id WHERE e.kind = 'TRANSFER_OUT'
		AND e.source = 'MANUAL' AND a.kind = 'CASH' AND a.active = 0 AND e.text = ? || ' ' || a.name`, CloseReturnText).Scan(&old); err != nil || old != 1 {
		t.Fatalf("%d %v", old, err)
	}
	db.Close()

	s := open(t, path, Options{Now: f.clock.Now})
	if after := hashes(s); !reflect.DeepEqual(after, before) {
		t.Fatalf("facts %v, were %v", after, before)
	}
	var entry string
	if err := s.db.QueryRow(`SELECT entry_id FROM cash_box_closings`).Scan(&entry); err != nil || entry != got.Entries[0].ID {
		t.Fatalf("%s %v", entry, err)
	}
}

// TestPurgeCashBoxClosings: the purge run deletes a mark with its entry
// once both are past retain_until, before the entry, and not earlier
// (AK 5).
func TestPurgeCashBoxClosings(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	f.lateClosing(t, "2026-06-13", "2026-06-25")
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.CashBoxClosings != 0 || res.Entries != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	cf := closingFixture{fixture: f.fixture}
	cf.exec(t, `DROP TRIGGER cash_box_closings_immutable`, `UPDATE cash_box_closings SET retain_until = '2021-12-31'`)
	res, err = f.s.PurgeRecords(ctx)
	if err != nil || res.CashBoxClosings != 0 || res.Entries != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	entries := f.count(t, `SELECT count(*) FROM entries WHERE year = 2026`)
	cf.exec(t, `DROP TRIGGER entries_immutable`, `DROP TRIGGER cash_counts_immutable`,
		`UPDATE entries SET retain_until = '2021-12-31' WHERE year = 2026`, `UPDATE cash_counts SET retain_until = '2021-12-31' WHERE year = 2026`)
	res, err = f.s.PurgeRecords(ctx)
	if err != nil || res.CashBoxClosings != 1 || res.Entries != entries {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM cash_box_closings`); n != 0 {
		t.Fatalf("%d marks", n)
	}
}
