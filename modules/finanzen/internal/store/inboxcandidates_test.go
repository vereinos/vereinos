package store

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
)

// candidateRow is entry n of beitraege on day over cents, IN, with
// lineKey ("" without bank_ref).
func candidateRow(n int, day string, cents int64, lineKey string) LedgerEntry {
	e := ledgerEntry(n, 1, day)
	e.AmountCents, e.BankRef = cents, nil
	if lineKey != "" {
		e.BankRef = &BankRef{MsgID: "VOS-1", LineKey: lineKey}
	}
	return e
}

// candidateIDs are the IDs InboxCandidates lists for the row n with q.
func (f fixture) candidateIDs(t *testing.T, n int64, q CandidateQuery) ([]string, bool) {
	t.Helper()
	got, err := f.s.InboxCandidates(context.Background(), n, q)
	if err != nil {
		t.Fatal(err)
	}
	ids := []string{}
	for _, c := range got.Entries {
		ids = append(ids, c.ID)
	}
	return ids, got.More
}

// matchErr is the answer of MatchInbox for the row n and entryID.
func (f fixture) matchErr(t *testing.T, n int64, entryID string) error {
	t.Helper()
	p, err := f.s.InboxProposal(context.Background(), n)
	if err != nil {
		t.Fatal(err)
	}
	_, err = f.s.MatchInbox(context.Background(), n, p.PayloadSHA256, entryID, "sub-kasse")
	return err
}

// incomeText is an income of cents on day on the bank with text.
func (f fixture) incomeText(day string, cents int64, text string) NewEntry {
	e := f.income(f.bank, day, cents)
	e.Text = text
	return e
}

// TestInboxCandidatesFit: every candidate InboxCandidates lists is one
// MatchInbox takes, and an entry MatchInbox takes within the range is
// listed – one case each: kind, amount, line_key, reversed, a reversal,
// a transfer, linked, the reversal of the source, a booked revision to
// reverse first (F8-iii-b AK 1).
func TestInboxCandidatesFit(t *testing.T) {
	ctx := context.Background()
	const day = "2026-03-02"
	// bookRow books the row n as proposed on the bank and returns its entry.
	bookRow := func(t *testing.T, f fixture, n int64) Entry {
		p, err := f.s.InboxProposal(ctx, n)
		if err != nil {
			t.Fatal(err)
		}
		got, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank,
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: p.AmountCents}}, ConfirmDuplicate: true}, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		return *got.Entry
	}
	reverse := func(t *testing.T, f fixture, id string) string {
		r, err := f.s.ReverseEntry(ctx, id, day, "Irrtum", "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		return r[0].ID
	}
	for _, tc := range []struct {
		name  string
		setup func(t *testing.T, f fixture) (n int64, entryID string)
		want  bool
		err   error
	}{
		{"an income of the amount", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			return f.n(t, 1, 1), f.book(t, f.income(f.bank, "2026-03-04", 1000))[0].ID
		}, true, nil},
		{"takings for an income", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			e := f.insert(t, Entry{AccountID: f.cash, BookedOn: "2026-02-20", Kind: KindTakings, AmountCents: 1000, Text: "Tageslosung",
				Lines: []Line{{LineNo: 1, Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}})
			return f.n(t, 1, 1), e.ID
		}, true, nil},
		{"the same line_key", func(t *testing.T, f fixture) (int64, string) {
			e := f.ledgerBooked(t, "2026-03-01", 1000, "k-7")
			f.page(t, candidateRow(1, day, 1000, "k-7"))
			return f.n(t, 1, 1), e.ID
		}, true, nil},
		{"another line_key", func(t *testing.T, f fixture) (int64, string) {
			e := f.ledgerBooked(t, "2026-03-01", 1000, "k-8")
			f.page(t, candidateRow(1, day, 1000, "k-7"))
			return f.n(t, 1, 1), e.ID
		}, false, ErrEntryMismatch},
		{"an expense", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			return f.n(t, 1, 1), f.book(t, f.expense(f.bank, day, 1000))[0].ID
		}, false, ErrEntryMismatch},
		{"another amount", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			return f.n(t, 1, 1), f.book(t, f.income(f.bank, day, 1001))[0].ID
		}, false, ErrEntryMismatch},
		{"reversed", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			e := f.book(t, f.income(f.bank, day, 1000))[0]
			reverse(t, f, e.ID)
			return f.n(t, 1, 1), e.ID
		}, false, ErrEntryMismatch},
		{"a reversal", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			e := f.book(t, f.expense(f.bank, day, 1000))[0]
			return f.n(t, 1, 1), reverse(t, f, e.ID)
		}, false, ErrEntryMismatch},
		{"a transfer", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			f.book(t, f.income(f.cash, "2026-03-01", 5000))
			list := f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: day, Text: "Einzahlung", AmountCents: 1000})
			for _, e := range list {
				if e.AccountID == f.bank {
					return f.n(t, 1, 1), e.ID
				}
			}
			t.Fatal("no half on the bank")
			return 0, ""
		}, false, ErrEntryMismatch},
		{"linked to another row", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""), candidateRow(2, day, 1000, ""))
			e := f.book(t, f.income(f.bank, day, 1000))[0]
			if err := f.matchErr(t, f.n(t, 2, 1), e.ID); err != nil {
				t.Fatal(err)
			}
			return f.n(t, 1, 1), e.ID
		}, false, ErrEntryLinked},
		{"the reversal of a booked revision for a reversal of the source", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			r := reverse(t, f, bookRow(t, f, f.n(t, 1, 1)).ID)
			storno := candidateRow(2, day, 1000, "")
			storno.Reverses = uuidN(1)
			f.page(t, storno)
			return f.n(t, 2, 1), r
		}, true, nil},
		{"an income for a reversal of the source", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			reverse(t, f, bookRow(t, f, f.n(t, 1, 1)).ID)
			storno := candidateRow(2, day, 1000, "")
			storno.Reverses = uuidN(1)
			f.page(t, storno)
			return f.n(t, 2, 1), f.book(t, f.income(f.bank, day, 1000))[0].ID
		}, false, ErrEntryMismatch},
		{"a booked revision not reversed yet", func(t *testing.T, f fixture) (int64, string) {
			f.page(t, candidateRow(1, day, 1000, ""))
			bookRow(t, f, f.n(t, 1, 1))
			rev := candidateRow(1, day, 2000, "")
			rev.Rev = 2
			f.page(t, rev)
			return f.n(t, 1, 2), f.book(t, f.income(f.bank, day, 2000))[0].ID
		}, false, ErrReverseFirst},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-01-01")
			n, id := tc.setup(t, f)
			ids, _ := f.candidateIDs(t, n, CandidateQuery{Limit: CandidatesMax})
			if listed := slices.Contains(ids, id); listed != tc.want {
				t.Errorf("listed %v, want %v (%v)", listed, tc.want, ids)
			}
			err := f.matchErr(t, n, id)
			if (err == nil) != tc.want || (tc.err != nil && !errors.Is(err, tc.err)) {
				t.Errorf("match: %v, want %v", err, tc.err)
			}
		})
	}
}

// TestInboxCandidatesCarry: the entry of a carry correction is never a
// candidate, and MatchInbox refuses it (F8-iii-b AK 1).
func TestInboxCandidatesCarry(t *testing.T) {
	f := newClosingFixture(t)
	conflictNegative(t, f)
	if _, err := f.closeWith(t, CarryCorrectionInput{AccountID: f.cash, Area: "IDEELL", Reason: "Anfangsbestand geschätzt"}); err != nil {
		t.Fatal(err)
	}
	var id, day string
	var cents int64
	if err := f.s.db.QueryRow(`SELECT e.id, e.booked_on, e.amount_cents FROM carry_corrections c JOIN entries e ON e.id = c.entry_id`).
		Scan(&id, &day, &cents); err != nil {
		t.Fatal(err)
	}
	f.connect(t, "2026-01-01")
	f.page(t, candidateRow(1, day, cents, ""))
	n := f.n(t, 1, 1)
	if ids, _ := f.candidateIDs(t, n, CandidateQuery{Limit: CandidatesMax}); slices.Contains(ids, id) {
		t.Fatalf("carry correction listed: %v", ids)
	}
	if err := f.matchErr(t, n, id); !errors.Is(err, ErrEntryMismatch) {
		t.Fatalf("match: %v", err)
	}
}

// TestInboxCandidatesFilters: the range around the day of the row, from
// and to, q in text or number with LIKE escaped and in any case, limit
// and more, the order by distance; invalid queries (F8-iii-b AK 1).
func TestInboxCandidatesFilters(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-01-01")
	f.page(t, candidateRow(1, "2026-03-02", 1000, ""))
	n := f.n(t, 1, 1)
	list := f.book(t,
		f.incomeText("2026-03-02", 1000, "Spende A"),
		f.incomeText("2026-03-05", 1000, "Spende B_x"),
		f.incomeText("2026-02-10", 1000, "Spende C 100%"),
		f.incomeText("2026-04-25", 1000, "Spende D"),
		f.incomeText("2026-05-10", 1000, "Spende E"),
		f.incomeText("2026-01-15", 1000, "Spende F"),
	)
	id := func(i ...int) []string {
		out := []string{}
		for _, k := range i {
			out = append(out, list[k].ID)
		}
		return out
	}
	for _, tc := range []struct {
		name string
		q    CandidateQuery
		want []string
		more bool
	}{
		{"around the day of the row", CandidateQuery{Limit: 20}, id(0, 1, 2, 3), false},
		{"limit", CandidateQuery{Limit: 2}, id(0, 1), true},
		{"limit just enough", CandidateQuery{Limit: 4}, id(0, 1, 2, 3), false},
		{"from and to", CandidateQuery{From: "2026-01-01", To: "2026-05-31", Limit: 20}, id(0, 1, 2, 5, 3, 4), false},
		{"only from", CandidateQuery{From: "2026-03-03", Limit: 20}, id(1, 3), false},
		{"q in any case", CandidateQuery{Q: "spende b", Limit: 20}, id(1), false},
		{"_ is no wildcard", CandidateQuery{Q: "_", Limit: 20}, id(1), false},
		{"% is no wildcard", CandidateQuery{Q: "0%", Limit: 20}, id(2), false},
		{"the document number", CandidateQuery{Q: list[3].DocNo, Limit: 20}, id(3), false},
		{"nothing", CandidateQuery{Q: "Beitrag", Limit: 20}, id(), false},
	} {
		ids, more := f.candidateIDs(t, n, tc.q)
		if !slices.Equal(ids, tc.want) || more != tc.more {
			t.Errorf("%s: %v %v, want %v %v", tc.name, ids, more, tc.want, tc.more)
		}
	}
	got, err := f.s.InboxCandidates(ctx, n, CandidateQuery{Limit: 1})
	if err != nil || len(got.Entries) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	if c, e := got.Entries[0], list[0]; c.DocNo != e.DocNo || c.AccountID != f.bank || c.BookedOn != e.BookedOn || c.Kind != KindIn ||
		c.AmountCents != 1000 || c.Text != "Spende A" {
		t.Fatalf("%+v", c)
	}
	for _, q := range []CandidateQuery{
		{Limit: 0}, {Limit: CandidatesMax + 1}, {Limit: 20, Q: strings.Repeat("ä", CandidateQueryMax+1)}, {Limit: 20, Q: "\xff"},
		{Limit: 20, From: "2026-13-01"}, {Limit: 20, To: "03.03.2026"}, {Limit: 20, From: "2026-03-05", To: "2026-03-04"},
		{Limit: 20, From: "2025-01-01", To: "2026-01-03"},
	} {
		if _, err := f.s.InboxCandidates(ctx, n, q); !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: %v", q, err)
		}
	}
	if _, err := f.s.InboxCandidates(ctx, n, CandidateQuery{Limit: 20, Q: strings.Repeat("ä", CandidateQueryMax), From: "2025-01-01", To: "2026-01-02"}); err != nil {
		t.Errorf("366 days, 60 characters: %v", err)
	}
	if _, err := f.s.InboxCandidates(ctx, 999, CandidateQuery{Limit: 20}); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown row: %v", err)
	}
	// A decided row has none.
	if err := f.matchErr(t, n, list[0].ID); err != nil {
		t.Fatal(err)
	}
	if ids, _ := f.candidateIDs(t, n, CandidateQuery{Limit: 20}); len(ids) != 0 {
		t.Errorf("decided: %v", ids)
	}
}
