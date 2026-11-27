package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// festFixture is clockFixture on 2026-06-13 with a restore marker (empty
// until a case writes it) and the year 2025 closed by SQL.
type festFixture struct {
	fixture
	clock  *clock
	marker string
}

func newFestFixture(t *testing.T) festFixture {
	t.Helper()
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	f, c := clockFixture(t, noon("2026-06-13"), Options{RestoredAtFile: marker})
	if _, err := f.s.db.Exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'CLOSED', '2025-01-01T00:00:00.000000Z')`); err != nil {
		t.Fatal(err)
	}
	return festFixture{fixture: f, clock: c, marker: marker}
}

// restored makes a restore wait for its confirmation.
func (f festFixture) restored(t *testing.T) {
	t.Helper()
	if err := os.WriteFile(f.marker, []byte("2026-06-01T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
}

// state is what a refused opening or closing must not change.
func (f festFixture) state(t *testing.T) string {
	t.Helper()
	return fmt.Sprint(f.count(t, `SELECT count(*) FROM accounts`), f.count(t, `SELECT count(*) FROM accounts WHERE active = 1`),
		f.count(t, `SELECT count(*) FROM entries`), f.count(t, `SELECT count(*) FROM audit_log`))
}

func (f festFixture) open(t *testing.T, code string, cents int64, day string) CashBoxResult {
	t.Helper()
	got, err := f.s.OpenFestkasse(context.Background(), FestkasseInput{Code: code, Name: "Sommerfest", FromAccountID: f.bank, AmountCents: cents, BookedOn: day}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// countAt counts account on day with cents; an open till books the
// difference as takings.
func (f festFixture) countAt(t *testing.T, account, day string, cents int64) {
	t.Helper()
	ctx := context.Background()
	p, err := f.s.CountPreview(ctx, account, day)
	if err != nil {
		t.Fatal(err)
	}
	in := CountInput{CountedOn: day, Denominations: coins(cents), BookCents: p.BookCents}
	if cents > p.BookCents {
		in.Lines = []NewLine{{Area: "WGB", CategoryID: f.in, AmountCents: cents - p.BookCents}}
	}
	if _, err := f.s.SaveCount(ctx, account, in, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
}

// TestOpenFestkasse: one call creates the open till and books the change
// money as a transfer with a document number on each side; the chain
// stays complete and the preview shows it as a deposit; 0 creates the
// account only (AK 1, 2).
func TestOpenFestkasse(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	got := f.open(t, "F1", 20_000, "2026-06-13")
	a := got.Account
	if a.Code != "F1" || a.Kind != KindCash || a.CashMode == nil || *a.CashMode != CashOpenTill || a.DefaultArea == nil || *a.DefaultArea != "WGB" || !a.Active {
		t.Fatalf("%+v", a)
	}
	if len(got.Entries) != 2 || got.Entries[0].Kind != KindTransferOut || got.Entries[0].DocNo != "B-2026-0001" ||
		got.Entries[1].Kind != KindTransferIn || got.Entries[1].DocNo != "F1-2026-0001" || got.Entries[1].Text != "Wechselgeld Sommerfest" ||
		*got.Entries[0].PairAccountID != a.ID || *got.Entries[1].PairAccountID != f.bank {
		t.Fatalf("%+v", got.Entries)
	}
	chain, err := f.s.VerifyChain(ctx, 2026)
	if err != nil || chain.State != ChainComplete || chain.Count != 2 {
		t.Fatalf("%+v %v", chain, err)
	}
	p, err := f.s.CountPreview(ctx, a.ID, "2026-06-13")
	if err != nil || p.TransferInCents != 20_000 || p.BookCents != 20_000 || p.OpeningCents != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'CREATED' AND object_id = '` + a.ID + `' AND sub = 'sub-kasse'`: 1,
		`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND sub = 'sub-kasse'`:                                                          2,
		`SELECT count(*) FROM opening_balances WHERE account_id = '` + a.ID + `'`:                                                                     0,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
	area := "ZB"
	empty, err := f.s.OpenFestkasse(ctx, FestkasseInput{Code: "F2", Name: "Turnier", DefaultArea: &area, BookedOn: "2026-06-13"}, "sub-kasse")
	if err != nil || len(empty.Entries) != 0 || *empty.Account.DefaultArea != "ZB" || f.count(t, `SELECT count(*) FROM entries`) != 2 {
		t.Fatalf("%+v %v", empty, err)
	}
}

// TestOpenFestkasseRefused: a source without the money, a closed year, a
// code taken, an inactive source, a restore not confirmed and bad input
// create neither account nor entry (AK 1).
func TestOpenFestkasseRefused(t *testing.T) {
	for _, tc := range []struct {
		name string
		prep func(t *testing.T, f festFixture) FestkasseInput
		want error
	}{
		{"cash negative", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.cash, AmountCents: 1, BookedOn: "2026-06-13"}
		}, ErrCashNegative},
		{"year closed", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2025-12-31"}
		}, ErrYearClosed},
		{"code taken", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "K", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrCodeExists},
		{"source inactive", func(t *testing.T, f festFixture) FestkasseInput {
			off := false
			if _, err := f.s.PatchAccount(context.Background(), f.bank, AccountPatch{Active: Opt[bool]{Set: true, Value: &off}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrAccountInactive},
		{"source unknown", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: NewUUID(), AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrUnknownAccount},
		{"restore unconfirmed", func(t *testing.T, f festFixture) FestkasseInput {
			f.restored(t)
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrRestoreUnconfirmed},
		{"bad code", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "f1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrInvalid},
		{"day in the future", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-14"}
		}, ErrInvalid},
		{"negative amount", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", FromAccountID: f.bank, AmountCents: -1, BookedOn: "2026-06-13"}
		}, ErrInvalid},
		{"amount without source", func(t *testing.T, f festFixture) FestkasseInput {
			return FestkasseInput{Code: "F1", Name: "Fest", AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrInvalid},
		{"bad area", func(t *testing.T, f festFixture) FestkasseInput {
			area := "XX"
			return FestkasseInput{Code: "F1", Name: "Fest", DefaultArea: &area, FromAccountID: f.bank, AmountCents: 100, BookedOn: "2026-06-13"}
		}, ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFestFixture(t)
			in := tc.prep(t, f)
			before := f.state(t)
			_, err := f.s.OpenFestkasse(context.Background(), in, "sub-kasse")
			if !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.state(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// TestCloseCashBox: after a count on the day the counted balance goes
// back and the box is deactivated; its balance is 0 then, and a new
// entry or count is account_inactive (AK 3).
func TestCloseCashBox(t *testing.T) {
	ctx := context.Background()
	f := newFestFixture(t)
	box := f.open(t, "F1", 20_000, "2026-06-13").Account
	f.countAt(t, box.ID, "2026-06-13", 50_000)
	got, err := f.s.CloseCashBox(ctx, box.ID, f.bank, "2026-06-13", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	if got.Account.Active || len(got.Entries) != 2 || got.Entries[0].AccountID != box.ID || got.Entries[0].Kind != KindTransferOut ||
		got.Entries[0].AmountCents != 50_000 || got.Entries[0].DocNo != "F1-2026-0003" || got.Entries[1].AccountID != f.bank ||
		got.Entries[0].Text != "Kassenbestand bei Schließung Sommerfest" || got.Entries[0].BookedOn != "2026-06-13" {
		t.Fatalf("%+v", got)
	}
	p, err := f.s.CountPreview(ctx, box.ID, "2026-06-13")
	if err != nil || p.BookCents != 0 {
		t.Fatalf("%+v %v", p, err)
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'ACCOUNT_CHANGED' AND detail = 'DEACTIVATED' AND object_id = '`+box.ID+`' AND sub = 'sub-kasse'`); n != 1 {
		t.Fatal(n)
	}
	if _, err := f.s.BookEntries(ctx, []NewEntry{f.income(box.ID, "2026-06-13", 100)}, Source{Kind: SourceManual}, "sub-kasse"); !errors.Is(err, ErrAccountInactive) {
		t.Fatal(err)
	}
	if _, err := f.s.SaveCount(ctx, box.ID, CountInput{CountedOn: "2026-06-13", Denominations: coins(0)}, "sub-kasse"); !errors.Is(err, ErrAccountInactive) {
		t.Fatal(err)
	}
	if chain, err := f.s.VerifyChain(ctx, 2026); err != nil || chain.State != ChainComplete {
		t.Fatalf("%+v %v", chain, err)
	}

	// Balance 0: nothing to book, the box is deactivated all the same.
	empty := f.open(t, "F2", 0, "2026-06-13").Account
	f.countAt(t, empty.ID, "2026-06-13", 0)
	entries := f.count(t, `SELECT count(*) FROM entries`)
	got, err = f.s.CloseCashBox(ctx, empty.ID, box.ID, "2026-06-13", "sub-kasse")
	if !errors.Is(err, ErrAccountInactive) {
		t.Fatalf("to an inactive account: %v", err)
	}
	got, err = f.s.CloseCashBox(ctx, empty.ID, f.cash, "2026-06-13", "sub-kasse")
	if err != nil || got.Account.Active || len(got.Entries) != 0 || f.count(t, `SELECT count(*) FROM entries`) != entries {
		t.Fatalf("%+v %v", got, err)
	}
}

// TestCloseCashBoxRefused: no count on the day, an entry after the count
// or after the day, a wrong target, a bank account, an inactive box, a
// closed year and a restore not confirmed change nothing (AK 4).
func TestCloseCashBoxRefused(t *testing.T) {
	type call struct{ id, to, day string }
	for _, tc := range []struct {
		name string
		prep func(t *testing.T, f festFixture, box string) call
		want error
	}{
		{"never counted", func(t *testing.T, f festFixture, box string) call {
			return call{box, f.bank, "2026-06-13"}
		}, ErrNotCounted},
		{"counted on another day", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			f.clock.set(noon("2026-06-14"))
			return call{box, f.bank, "2026-06-14"}
		}, ErrNotCounted},
		{"entry after the count", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			f.book(t, f.income(box, "2026-06-13", 500))
			return call{box, f.bank, "2026-06-13"}
		}, ErrCountStale},
		{"entry after the day", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			f.clock.set(noon("2026-06-14"))
			f.book(t, f.income(box, "2026-06-14", 500))
			return call{box, f.bank, "2026-06-13"}
		}, ErrCountStale},
		{"target is the box", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			return call{box, box, "2026-06-13"}
		}, ErrInvalid},
		{"target unknown", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			return call{box, NewUUID(), "2026-06-13"}
		}, ErrInvalid},
		{"no target", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			return call{box, "", "2026-06-13"}
		}, ErrInvalid},
		{"bad day", func(t *testing.T, f festFixture, box string) call {
			return call{box, f.bank, "13.06.2026"}
		}, ErrInvalid},
		{"bank account", func(t *testing.T, f festFixture, box string) call {
			return call{f.bank, f.cash, "2026-06-13"}
		}, ErrNotCash},
		{"unknown box", func(t *testing.T, f festFixture, box string) call {
			return call{NewUUID(), f.bank, "2026-06-13"}
		}, ErrNotFound},
		{"inactive box", func(t *testing.T, f festFixture, box string) call {
			off := false
			if _, err := f.s.PatchAccount(context.Background(), box, AccountPatch{Active: Opt[bool]{Set: true, Value: &off}}, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			return call{box, f.bank, "2026-06-13"}
		}, ErrAccountInactive},
		{"year closed", func(t *testing.T, f festFixture, box string) call {
			return call{box, f.bank, "2025-12-31"}
		}, ErrYearClosed},
		{"restore unconfirmed", func(t *testing.T, f festFixture, box string) call {
			f.countAt(t, box, "2026-06-13", 20_000)
			f.restored(t)
			return call{box, f.bank, "2026-06-13"}
		}, ErrRestoreUnconfirmed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFestFixture(t)
			box := f.open(t, "F1", 20_000, "2026-06-13").Account.ID
			c := tc.prep(t, f, box)
			before := f.state(t)
			_, err := f.s.CloseCashBox(context.Background(), c.id, c.to, c.day, "sub-kasse")
			if !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if after := f.state(t); after != before {
				t.Fatalf("state %s, was %s", after, before)
			}
		})
	}
}

// TestFestkasseYearEnd: an open box with a balance and no count on
// December 31st keeps cash_counted red; a closed one (balance 0,
// inactive, entries in the year) goes into the closing and is carried
// with 0 (AK 6).
func TestFestkasseYearEnd(t *testing.T) {
	ctx := context.Background()
	f, c := clockFixture(t, noon("2025-06-13"), Options{})
	f.opening(t, f.bank, 2025, 100_000)
	f.opening(t, f.cash, 2025, 0)
	ff := festFixture{fixture: f, clock: c}
	closed := ff.open(t, "F1", 20_000, "2025-06-13").Account
	open := ff.open(t, "F2", 10_000, "2025-06-13").Account
	ff.countAt(t, closed.ID, "2025-06-13", 20_000)
	if _, err := f.s.CloseCashBox(ctx, closed.ID, f.bank, "2025-06-13", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	c.set(noon("2026-01-02"))
	cl, err := f.s.YearChecklist(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range cl.Checks {
		if check.Key == CheckCashCounted && (check.OK || len(check.Accounts) != 1 || check.Accounts[0] != open.ID) {
			t.Fatalf("%+v", check)
		}
	}
	ff.countAt(t, open.ID, "2025-12-31", 10_000)
	cl, err = f.s.YearChecklist(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: []BankStatement{{f.bank, 90_000}}}, "sub-close"); err != nil {
		t.Fatalf("%v %+v", err, cl.Checks)
	}
	for q, want := range map[string]int{
		`SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND amount_cents = 0 AND account_id = '` + closed.ID + `'`:   1,
		`SELECT count(*) FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND amount_cents = 10000 AND account_id = '` + open.ID + `'`: 1,
		`SELECT count(*) FROM accounts WHERE active = 0 AND id = '` + closed.ID + `'`:                                                                1,
	} {
		if n := f.count(t, q); n != want {
			t.Errorf("%s: %d, want %d", q, n, want)
		}
	}
}
