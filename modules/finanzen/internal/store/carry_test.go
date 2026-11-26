package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

// closeWith closes 2025 as sub-close with every bank balance as the book
// has it and the corrections corr.
func (f closingFixture) closeWith(t *testing.T, corr ...CarryCorrectionInput) (YearClosing, error) {
	t.Helper()
	cl := f.checklist(t, 2025)
	var bank []BankStatement
	for _, b := range cl.Bank {
		bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
	}
	return f.s.CloseYear(context.Background(), 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank, Corrections: corr}, "sub-close")
}

// dayBalances is the balance of account at the end of every day of 2026
// up to today, as a count would see it.
func (f closingFixture) dayBalances(t *testing.T, account string) []int64 {
	t.Helper()
	var out []int64
	for d := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !d.After(f.s.Today()); d = d.AddDate(0, 0, 1) {
		p, err := f.s.CountPreview(context.Background(), account, d.Format(time.DateOnly))
		if err != nil {
			t.Fatal(err)
		}
		out = append(out, p.BookCents)
	}
	return out
}

// carryOf is the carry of account in the checklist of 2025.
func (f closingFixture) carryOf(t *testing.T, account string) ClosingCarry {
	t.Helper()
	for _, cr := range f.checklist(t, 2025).Carry {
		if cr.AccountID == account {
			return cr
		}
	}
	t.Fatalf("no carry of %s", account)
	return ClosingCarry{}
}

// openNext opens 2026 with the opening balance cents of the cash box K.
func (f closingFixture) openNext(t *testing.T, cents *int64) {
	t.Helper()
	if _, err := f.s.OpenYear(context.Background(), 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if cents != nil {
		f.opening(t, f.cash, 2026, *cents)
	}
}

// The conflicts of the cash box K (closing balance 40.00) in 2026.
var (
	// counted: opening 30.00, counted on 2026-01-02 (O − E = −10.00).
	conflictCounted = func(t *testing.T, f closingFixture) {
		f.openNext(t, ptr[int64](3_000))
		f.countCash(t, f.cash, "2026-01-02", 3_000)
	}
	// negative: opening 50.00, 45.00 spent on 2026-01-01 (O − E = 10.00).
	conflictNegative = func(t *testing.T, f closingFixture) {
		f.openNext(t, ptr[int64](5_000))
		f.book(t, f.expense(f.cash, "2026-01-01", 4_500))
	}
	// missing: no opening balance, counted with 0 (O − E = −40.00).
	conflictMissing = func(t *testing.T, f closingFixture) {
		f.openNext(t, nil)
		f.countCash(t, f.cash, "2026-01-02", 0)
	}
)

// TestCarryCorrectable: correctable and difference_cents of the carry of
// K (AK 2).
func TestCarryCorrectable(t *testing.T) {
	for _, tc := range []struct {
		name        string
		setup       func(*testing.T, closingFixture)
		conflict    bool
		correctable bool
		diff        int64
	}{
		{"counted", conflictCounted, true, true, -1_000},
		{"negative from January 1st", conflictNegative, true, true, 1_000},
		{"missing opening balance", conflictMissing, true, true, -4_000},
		{"negative closing balance", func(t *testing.T, f closingFixture) {
			f.exec(t, `UPDATE opening_balances SET amount_cents = -2000 WHERE year = 2025 AND account_id = '`+f.cash+`'`)
			f.openNext(t, ptr[int64](0))
		}, true, false, 3_000},
		{"no conflict", func(t *testing.T, f closingFixture) {
			f.openNext(t, ptr[int64](4_000))
			f.countCash(t, f.cash, "2026-01-02", 4_000)
		}, false, false, 0},
		{"differs without count", func(t *testing.T, f closingFixture) { f.openNext(t, ptr[int64](3_000)) }, false, false, -1_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			tc.setup(t, f)
			cr := f.carryOf(t, f.cash)
			if cr.Conflict != tc.conflict || cr.Correctable != tc.correctable || cr.DifferenceCents != tc.diff {
				t.Fatalf("%+v", cr)
			}
			if b := f.carryOf(t, f.bank); b.Correctable {
				t.Fatalf("bank %+v", b)
			}
		})
	}
}

// TestCloseWithCarryCorrection: the closing books the correction on
// January 1st in the direction of O − E; no balance of a day of 2026
// changes, every count still has its book_cents and report, the chain of
// 2026 is complete and every view marks the entry (AK 3, 8).
func TestCloseWithCarryCorrection(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		setup func(*testing.T, closingFixture)
		kind  string
		cents int64
	}{
		{"expense", conflictCounted, KindOut, 1_000},
		{"income", conflictNegative, KindIn, 1_000},
		{"missing opening balance", conflictMissing, KindOut, 4_000},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			tc.setup(t, f)
			f.clock.set(noon("2026-01-05"))
			before := f.dayBalances(t, f.cash)
			got, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Area: "WGB", Reason: "  Anfangsbestand geschätzt "})
			if err != nil {
				t.Fatal(err)
			}
			if after := f.dayBalances(t, f.cash); !slices.Equal(before, after) {
				t.Fatalf("day balances %v, then %v", before, after)
			}
			if len(got.CarryCorrections) != 1 {
				t.Fatalf("%+v", got.CarryCorrections)
			}
			cc := got.CarryCorrections[0]
			signed := tc.cents
			if tc.kind == KindOut {
				signed = -signed
			}
			if cc.AccountID != f.cash || cc.AmountCents != signed {
				t.Fatalf("%+v", cc)
			}
			e, err := f.s.Entry(ctx, cc.EntryID)
			if err != nil {
				t.Fatal(err)
			}
			if e.BookedOn != "2026-01-01" || e.Kind != tc.kind || e.AmountCents != tc.cents || e.Text != "Übertragskorrektur 2025" ||
				e.Source != SourceManual || e.DocNo != cc.DocNo || len(e.Lines) != 1 || e.Lines[0].Area != "WGB" || e.Lines[0].CategoryID != f.both ||
				e.RetainUntil != "2036-12-31" {
				t.Fatalf("%+v", e)
			}
			if e.CarryCorrection == nil || *e.CarryCorrection != (EntryCarry{ClosedYear: 2025, Reason: "Anfangsbestand geschätzt",
				FromCents: 4_000 + signed, ToCents: 4_000}) {
				t.Fatalf("%+v", e.CarryCorrection)
			}
			for q, want := range map[string]int{
				`SELECT count(*) FROM fiscal_years WHERE year = 2025 AND state = 'CLOSED'`:                                             1,
				`SELECT amount_cents FROM opening_balances WHERE year = 2026 AND source = 'CARRIED' AND account_id = '` + f.cash + `'`: 4_000,
				`SELECT count(*) FROM carry_corrections WHERE year = 2025 AND closing_id = '` + got.ID + `' AND created_by_sub = 'sub-close'
					AND retain_until = '2036-12-31'`: 1,
				`SELECT count(*) FROM audit_log WHERE action = 'ENTRY_BOOKED' AND detail = 'CARRY_CORRECTION' AND object_id = '` + e.ID + `'`: 1,
			} {
				if n := f.count(t, q); n != want {
					t.Errorf("%s: %d, want %d", q, n, want)
				}
			}
			if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.CountsState != ChainComplete {
				t.Fatalf("%+v %v", res, err)
			}
			counts, err := f.s.Counts(ctx, f.cash, 2026)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range counts {
				p, err := f.s.CountPreview(ctx, f.cash, c.CountedOn)
				if err != nil || p.BookCents != c.BookCents {
					t.Fatalf("count %+v, preview %+v %v", c, p, err)
				}
				if _, err := f.s.CountReportData(ctx, f.cash, c.ID); err != nil {
					t.Fatal(err)
				}
			}
			o, err := f.s.Overview(ctx, 2026)
			if err != nil || len(o.CarryCorrections) != 1 || o.CarryCorrections[0] != cc {
				t.Fatalf("%+v %v", o.CarryCorrections, err)
			}
			page, err := f.s.AuditPage(ctx, 2026)
			if err != nil || len(page.CarryCorrections) != 1 || page.CarryCorrections[0].Reason != "Anfangsbestand geschätzt" ||
				page.CarryCorrections[0].AmountCents != signed || page.CarryCorrections[0].DocNo != e.DocNo {
				t.Fatalf("%+v %v", page.CarryCorrections, err)
			}
			closed, err := f.s.AuditPage(ctx, 2025)
			if err != nil || closed.Closing == nil || !slices.Equal(closed.Closing.CarryDocNos, []string{e.DocNo}) || len(closed.CarryCorrections) != 0 {
				t.Fatalf("%+v %v", closed.Closing, err)
			}
			if _, err := f.s.ReverseEntry(ctx, e.ID, "2026-01-05", "Fehler", "sub-kasse"); !errors.Is(err, ErrCarryCorrection) {
				t.Fatal(err)
			}
		})
	}
}

// TestCarryCorrectionAccounts: two cash boxes in conflict need a
// correction each; a till counted later in 2026 and a deactivated
// category cash_difference do not stop it (AK 4).
func TestCarryCorrectionAccounts(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	f.clock.set(noon("2025-12-31"))
	till, err := f.s.CreateAccount(ctx, AccountInput{Code: "T", Name: "Theke", Kind: KindCash, CashMode: ptr(CashOpenTill)}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	f.opening(t, till.ID, 2025, 2_000)
	f.countCash(t, till.ID, "2025-12-31", 2_000)
	f.clock.set(noon("2026-01-05"))
	conflictCounted(t, f)
	f.opening(t, till.ID, 2026, 2_500)
	f.countCash(t, till.ID, "2026-01-03", 2_500)
	if _, err := f.s.PatchCategory(ctx, f.both, CategoryPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	beforeK, beforeT := f.dayBalances(t, f.cash), f.dayBalances(t, till.ID)
	if cr := f.carryOf(t, till.ID); !cr.Correctable || cr.DifferenceCents != 500 {
		t.Fatalf("%+v", cr)
	}
	k := CarryCorrectionInput{AccountID: f.cash, Reason: "Wechselgeld"}
	var failed *ChecklistFailedError
	if _, err := f.closeWith(t, k); !errors.As(err, &failed) || !slices.Equal(failed.Keys, []string{CheckCarryPossible}) {
		t.Fatal(err)
	}
	got, err := f.closeWith(t, k, CarryCorrectionInput{AccountID: till.ID, Reason: "Wechselgeld"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.CarryCorrections) != 2 {
		t.Fatalf("%+v", got.CarryCorrections)
	}
	if !slices.Equal(beforeK, f.dayBalances(t, f.cash)) || !slices.Equal(beforeT, f.dayBalances(t, till.ID)) {
		t.Fatal("day balances changed")
	}
	// The default area of the category (IDEELL) when the request has none.
	if n := f.count(t, `SELECT count(*) FROM entry_lines l JOIN carry_corrections c ON c.entry_id = l.entry_id
		WHERE l.area = 'IDEELL' AND l.category_id = ?`, f.both); n != 2 {
		t.Fatalf("%d lines", n)
	}
}

// TestCarryCorrectionRefused: every refusal changes nothing (AK 5).
func TestCarryCorrectionRefused(t *testing.T) {
	ctx := context.Background()
	reason := "Anfangsbestand geschätzt"
	for _, tc := range []struct {
		name string
		// do returns the corrections and may change f first.
		do   func(*testing.T, closingFixture) []CarryCorrectionInput
		want error
	}{
		{"missing correction", func(*testing.T, closingFixture) []CarryCorrectionInput { return nil }, ErrChecklistFailed},
		{"account without conflict", func(_ *testing.T, f closingFixture) []CarryCorrectionInput {
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: reason}, {AccountID: f.bank, Reason: reason}}
		}, ErrInvalid},
		{"empty reason", func(_ *testing.T, f closingFixture) []CarryCorrectionInput {
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: "  "}}
		}, ErrInvalid},
		{"long reason", func(_ *testing.T, f closingFixture) []CarryCorrectionInput {
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: strings.Repeat("ä", MaxEntryText+1)}}
		}, ErrInvalid},
		{"unknown area", func(_ *testing.T, f closingFixture) []CarryCorrectionInput {
			return []CarryCorrectionInput{{AccountID: f.cash, Area: "SPORT", Reason: reason}}
		}, ErrInvalid},
		{"account twice", func(_ *testing.T, f closingFixture) []CarryCorrectionInput {
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: reason}, {AccountID: f.cash, Reason: reason}}
		}, ErrInvalid},
		{"no category cash_difference", func(t *testing.T, f closingFixture) []CarryCorrectionInput {
			f.exec(t, `DROP TRIGGER categories_fixed`, `UPDATE categories SET key = 'kassendifferenz' WHERE key = 'cash_difference'`)
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: reason}}
		}, ErrCategoryMissing},
		{"category of the other direction", func(t *testing.T, f closingFixture) []CarryCorrectionInput {
			f.exec(t, `DROP TRIGGER categories_fixed`, `UPDATE categories SET direction = 'IN' WHERE key = 'cash_difference'`)
			return []CarryCorrectionInput{{AccountID: f.cash, Reason: reason}}
		}, ErrCategoryMissing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			conflictCounted(t, f)
			corr := tc.do(t, f)
			state := f.state(t) + fmt.Sprint(f.count(t, `SELECT count(*) FROM entries`), f.count(t, `SELECT count(*) FROM carry_corrections`))
			if _, err := f.closeWith(t, corr...); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			if again := f.state(t) + fmt.Sprint(f.count(t, `SELECT count(*) FROM entries`), f.count(t, `SELECT count(*) FROM carry_corrections`)); again != state {
				t.Fatalf("%s → %s", state, again)
			}
		})
	}
	// A correction against a checklist that changed since it was read.
	f := newClosingFixture(t)
	conflictCounted(t, f)
	cl := f.checklist(t, 2025)
	f.clock.set(noon("2025-12-31"))
	f.book(t, f.income(f.bank, "2025-12-31", 100))
	f.clock.set(noon("2026-01-02"))
	_, err := f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: []BankStatement{{f.bank, 30_100}},
		Corrections: []CarryCorrectionInput{{AccountID: f.cash, Reason: reason}}}, "sub-close")
	if !errors.Is(err, ErrChecklistChanged) {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM carry_corrections`); n != 0 {
		t.Fatal(n)
	}
}

// TestCarryCorrectionNeverNegative: the cash box is checked after the
// correction; data that already went below 0 stop the closing (fail
// closed).
func TestCarryCorrectionNeverNegative(t *testing.T) {
	f := newClosingFixture(t)
	f.openNext(t, ptr[int64](3_000))
	f.book(t, f.expense(f.cash, "2026-01-02", 2_500))
	f.countCash(t, f.cash, "2026-01-02", 500)
	// Changed outside the module: the opening balance drops below what
	// was spent.
	f.exec(t, `UPDATE opening_balances SET amount_cents = 2000 WHERE year = 2026 AND account_id = '`+f.cash+`'`)
	state := f.state(t)
	var neg *CashNegativeError
	if _, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "Fehler"}); !errors.As(err, &neg) || neg.Day != "2026-01-02" {
		t.Fatal(err)
	}
	if again := f.state(t); again != state {
		t.Fatalf("%s → %s", state, again)
	}
}

// TestCarryCorrectionReopen: the correction stays when 2025 is reopened;
// another closing balance gives a new correctable conflict over the new
// difference, the same one needs no correction (AK 6).
func TestCarryCorrectionReopen(t *testing.T) {
	ctx := context.Background()
	reopen := func(t *testing.T, f closingFixture, closed YearClosing) {
		t.Helper()
		r, err := f.s.RequestReopen(ctx, 2025, "Ausgabe fehlt", closed.ID, "sub-close")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.ConfirmReopen(ctx, r.ID, "sub-vorstand"); err != nil {
			t.Fatal(err)
		}
	}
	t.Run("other closing balance", func(t *testing.T) {
		// A count in 2026 would forbid the new count of 2025-12-31
		// (ErrCountOrder): the conflict here is a negative day.
		f := newClosingFixture(t)
		conflictNegative(t, f)
		before := f.dayBalances(t, f.cash)
		closed, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "erste"})
		if err != nil {
			t.Fatal(err)
		}
		reopen(t, f, closed)
		f.book(t, f.expense(f.cash, "2025-12-31", 1_500))
		f.countCash(t, f.cash, "2025-12-31", 2_500)
		cr := f.carryOf(t, f.cash)
		if !cr.Conflict || !cr.Correctable || cr.DifferenceCents != 1_500 || *cr.CurrentSource != OpeningCarried {
			t.Fatalf("%+v", cr)
		}
		var failed *ChecklistFailedError
		if _, err := f.closeWith(t); !errors.As(err, &failed) {
			t.Fatal(err)
		}
		again, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "zweite"})
		if err != nil {
			t.Fatal(err)
		}
		if len(again.CarryCorrections) != 1 || again.CarryCorrections[0].AmountCents != 1_500 {
			t.Fatalf("%+v", again.CarryCorrections)
		}
		if n := f.count(t, `SELECT count(*) FROM carry_corrections WHERE year = 2025`); n != 2 {
			t.Fatalf("%d corrections", n)
		}
		if n := f.count(t, `SELECT amount_cents FROM opening_balances WHERE year = 2026 AND account_id = ?`, f.cash); n != 2_500 {
			t.Fatalf("opening %d", n)
		}
		if after := f.dayBalances(t, f.cash); !slices.Equal(before, after) {
			t.Fatalf("day balances %v, then %v", before, after)
		}
		counts, err := f.s.Counts(ctx, f.cash, 2026)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range counts {
			if _, err := f.s.CountReportData(ctx, f.cash, c.ID); err != nil {
				t.Fatal(err)
			}
		}
		if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("three rounds with a count in between", func(t *testing.T) {
		// Round 1 (+10.00), round 2 (+15.00), a count on 2026-01-02, round 3
		// (+25.00, closing balance 0, so no count of 2025-12-31 is due): the
		// count between the rounds still adds up and no day changes.
		f := newClosingFixture(t)
		conflictNegative(t, f)
		before := f.dayBalances(t, f.cash)
		closed, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "erste"})
		if err != nil {
			t.Fatal(err)
		}
		reopen(t, f, closed)
		f.book(t, f.expense(f.cash, "2025-12-31", 1_500))
		f.countCash(t, f.cash, "2025-12-31", 2_500)
		if closed, err = f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "zweite"}); err != nil {
			t.Fatal(err)
		}
		between := f.countCash(t, f.cash, "2026-01-02", 500)
		reopen(t, f, closed)
		f.book(t, f.expense(f.cash, "2025-12-31", 2_500))
		cr := f.carryOf(t, f.cash)
		if !cr.Conflict || !cr.Correctable || cr.DifferenceCents != 2_500 || cr.CarriedCents != 0 {
			t.Fatalf("%+v", cr)
		}
		third, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "Ursache nicht mehr feststellbar"})
		if err != nil {
			t.Fatal(err)
		}
		if len(third.CarryCorrections) != 1 || third.CarryCorrections[0].AmountCents != 2_500 {
			t.Fatalf("%+v", third.CarryCorrections)
		}
		if n := f.count(t, `SELECT sum(to_cents - from_cents) FROM carry_corrections WHERE year = 2025`); n != -5_000 {
			t.Fatalf("sum %d", n)
		}
		if after := f.dayBalances(t, f.cash); !slices.Equal(before, after) {
			t.Fatalf("day balances %v, then %v", before, after)
		}
		if _, err := f.s.CountReportData(ctx, f.cash, between.ID); err != nil {
			t.Fatal(err)
		}
		if res, err := f.s.VerifyChain(ctx, 2026); err != nil || res.State != ChainComplete || res.CountsState != ChainComplete {
			t.Fatalf("%+v %v", res, err)
		}
	})
	t.Run("same closing balance", func(t *testing.T) {
		f := newClosingFixture(t)
		conflictCounted(t, f)
		closed, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "erste"})
		if err != nil {
			t.Fatal(err)
		}
		reopen(t, f, closed)
		f.book(t, f.income(f.bank, "2025-12-31", 100))
		if cr := f.carryOf(t, f.cash); cr.Conflict || cr.Correctable || cr.DifferenceCents != 0 {
			t.Fatalf("%+v", cr)
		}
		if _, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "zweite"}); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
		again, err := f.closeWith(t)
		if err != nil || len(again.CarryCorrections) != 0 {
			t.Fatalf("%+v %v", again, err)
		}
		if n := f.count(t, `SELECT count(*) FROM carry_corrections`); n != 1 {
			t.Fatalf("%d corrections", n)
		}
	})
}

// TestCarryCorrectionSubjects: export lists the corrections of the
// subject (year, time), erase keeps them, the purge run deletes them with
// the entries of 2026, not with the closing of 2025 (AK 9).
func TestCarryCorrectionSubjects(t *testing.T) {
	ctx := context.Background()
	f := newClosingFixture(t)
	conflictCounted(t, f)
	got, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "Anfangsbestand geschätzt"})
	if err != nil {
		t.Fatal(err)
	}
	exp, err := f.s.ExportAccount(ctx, "sub-close")
	if err != nil || len(exp.CarryCorrections) != 1 || exp.CarryCorrections[0] != (CarryCorrectionRef{Year: 2025, CreatedAt: got.ClosedAt}) {
		t.Fatalf("%+v %v", exp.CarryCorrections, err)
	}
	if _, _, err := f.s.EraseAccount(ctx, "sub-close"); err != nil {
		t.Fatal(err)
	}
	if by, err := f.s.CarryCorrectionsBy(ctx, "sub-close"); err != nil || !by {
		t.Fatalf("%v %v", by, err)
	}
	f.exec(t, `DROP TRIGGER year_closings_immutable`, `DROP TRIGGER entries_immutable`, `DROP TRIGGER cash_counts_immutable`,
		`UPDATE year_closings SET retain_until = '2020-12-31'`, `UPDATE entries SET retain_until = '2020-12-31' WHERE year = 2025`,
		`UPDATE cash_counts SET retain_until = '2020-12-31' WHERE year = 2025`)
	res, err := f.s.PurgeRecords(ctx)
	if err != nil || res.Closings != 1 || res.CarryCorrections != 0 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM carry_corrections`); n != 1 {
		t.Fatalf("%d", n)
	}
	f.exec(t, `DROP TRIGGER carry_corrections_immutable`, `UPDATE entries SET retain_until = '2021-12-31' WHERE year = 2026`,
		`UPDATE cash_counts SET retain_until = '2021-12-31' WHERE year = 2026`, `UPDATE carry_corrections SET retain_until = '2021-12-31'`)
	res, err = f.s.PurgeRecords(ctx)
	if err != nil || res.CarryCorrections != 1 || res.Entries != 1 {
		t.Fatalf("%+v %v", res, err)
	}
	if n := f.count(t, `SELECT count(*) FROM carry_corrections`); n != 0 {
		t.Fatalf("%d", n)
	}
}

// TestMigrateToCarryCorrections: a database at 0010 with data migrates to
// 0011; the triggers keep a correction as it is and refuse to reverse its
// entry (AK 1).
func TestMigrateToCarryCorrections(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	old := fstest.MapFS{}
	names, _ := fs.Glob(migrationFiles, "migrations/00*.sql")
	for _, name := range names {
		if name >= "migrations/0011" {
			continue
		}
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
		`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2026, 'OPEN', '2026-01-01T00:00:00.000000Z')`,
		`INSERT INTO accounts (id, code, name, kind, cash_mode, created_at) VALUES ('` + acct + `', 'K', 'Kasse', 'CASH', 'LEDGER', '2025-01-01T00:00:00.000000Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	db.Close()

	migrated := fixture{s: open(t, path, Options{Now: func() time.Time { return today }})}
	if n := migrated.count(t, `SELECT max(version) FROM schema_migrations`); n != latestVersion(t) || n < 11 {
		t.Fatalf("version %d", n)
	}
	if n := migrated.count(t, `SELECT count(*) FROM accounts`); n != 1 {
		t.Fatalf("%d accounts", n)
	}

	f := newClosingFixture(t)
	conflictCounted(t, f)
	got, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Reason: "Grund"})
	if err != nil {
		t.Fatal(err)
	}
	entry := got.CarryCorrections[0].EntryID
	hash := strings.Repeat("a", 64)
	for _, tc := range []struct {
		name string
		q    string
	}{
		{"update reason", `UPDATE carry_corrections SET reason = 'anders'`},
		{"update amount", `UPDATE carry_corrections SET from_cents = 1`},
		{"set sub", `UPDATE carry_corrections SET created_by_sub = 'other'`},
		{"delete", `DELETE FROM carry_corrections`},
		{"reverse", `INSERT INTO entries (id, account_id, year, number, doc_no, chain_seq, booked_on, kind, amount_cents, text, reverses_id,
			source, created_at, prev_hash, hash, retain_until) VALUES ('` + NewUUID() + `', '` + f.cash + `', 2026, 99, 'K-2026-0099', 99,
			'2026-01-02', 'IN', 1000, 'Storno', '` + entry + `', 'MANUAL', 'x', '` + hash + `', '` + hash + `', '2036-12-31')`},
		{"without entry", `INSERT INTO carry_corrections (id, year, closing_id, account_id, entry_id, from_cents, to_cents, reason, created_at,
			retain_until) VALUES ('` + NewUUID() + `', 2025, '` + got.ID + `', '` + f.cash + `', '` + entry + `', 1, 2, 'x', 'x', '2036-12-31')`},
	} {
		if _, err := f.s.db.Exec(tc.q); err == nil {
			t.Errorf("%s passed", tc.name)
		}
	}
	if _, err := f.s.db.Exec(`UPDATE carry_corrections SET created_by_sub = NULL`); err != nil {
		t.Fatal(err)
	}
}
