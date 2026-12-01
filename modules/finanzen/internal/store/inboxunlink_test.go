package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// match links the row n with entryID as sub-kasse.
func (f fixture) match(t *testing.T, n int64, entryID string) {
	t.Helper()
	if err := f.matchErr(t, n, entryID); err != nil {
		t.Fatal(err)
	}
}

// matched pages entry 1 on day, books an income of its amount on the bank
// on day and links the two; it returns the row and the entry.
func (f fixture) matched(t *testing.T, day string) (int64, Entry) {
	t.Helper()
	f.page(t, ledgerEntry(1, 1, day))
	e := f.book(t, f.income(f.bank, day, 1000))[0]
	n := f.n(t, 1, 1)
	f.match(t, n, e.ID)
	return n, e
}

// entryRow is every column of the entry id and its lines, to compare
// byte for byte.
func (f fixture) entryRow(t *testing.T, id string) string {
	t.Helper()
	var out []string
	for _, q := range []string{`SELECT * FROM entries WHERE id = ?`, `SELECT * FROM entry_lines WHERE entry_id = ? ORDER BY line_no`} {
		rows, err := f.s.db.Query(q, id)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			out = append(out, fmt.Sprintf("%q", vals))
		}
		rows.Close()
	}
	if len(out) < 2 {
		t.Fatalf("entry %s: %v", id, out)
	}
	return strings.Join(out, "\n")
}

// TestUnlinkInbox: a MATCHED row becomes NEW without entry, reason,
// decision and sub, kept as a NEW row, with one INBOX_DECIDED/UNLINKED
// naming only the row; the entry stays byte for byte and can be linked
// again with this row or another (F8-ii-e AK 1).
func TestUnlinkInbox(t *testing.T) {
	ctx := context.Background()
	for _, again := range []string{"same row", "other row"} {
		t.Run(again, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			n, e := f.matched(t, "2026-03-02")
			entry := f.entryRow(t, e.ID)
			p, err := f.s.InboxProposal(ctx, n)
			if err != nil || p.Unlink == nil || *p.Unlink != UnlinkOK || p.Reopen != nil {
				t.Fatalf("%v %v", p.Unlink, err)
			}
			audits := f.count(t, `SELECT count(*) FROM audit_log`)
			got, err := f.s.UnlinkInbox(ctx, n, "sub-b")
			if err != nil {
				t.Fatal(err)
			}
			it := got.Item
			if it.State != InboxNew || it.Reason != nil || it.DecidedAt != nil || it.EntryID != nil || it.RetainUntil != "2036-12-31" || got.Entry != nil {
				t.Fatalf("%+v", it)
			}
			if f.count(t, `SELECT count(*) FROM ledger_inbox WHERE decided_by_sub IS NOT NULL`) != 0 {
				t.Fatal("sub kept")
			}
			if c := f.count(t, `SELECT count(*) FROM audit_log`); c != audits+1 {
				t.Fatalf("%d audits, was %d", c, audits)
			}
			if c := f.count(t, `SELECT count(*) FROM audit_log WHERE action = 'INBOX_DECIDED' AND detail = 'UNLINKED' AND sub = 'sub-b' AND object_id = ?`,
				"beitraege/"+uuidN(1)+"/1"); c != 1 {
				t.Fatalf("%d UNLINKED", c)
			}
			if c := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'UNLINKED' AND (object_id LIKE ? OR object_id LIKE ? OR object_id LIKE '%1000%')`,
				"%"+e.ID+"%", "%"+e.DocNo+"%"); c != 0 {
				t.Fatal("audit names the entry")
			}
			if p, _ := f.s.InboxProposal(ctx, n); p.Unlink != nil || p.Proposal.Locked != nil {
				t.Fatalf("%v %v", p.Unlink, p.Proposal.Locked)
			}
			if f.entryRow(t, e.ID) != entry {
				t.Fatal("entry changed")
			}
			if again == "same row" {
				f.match(t, n, e.ID)
				return
			}
			f.page(t, candidateRow(2, "2026-03-03", 1000, ""))
			f.match(t, f.n(t, 2, 1), e.ID)
		})
	}
}

// TestUnlinkRefused: each refusal answers its error and leaves the row,
// the audit log and the entries as they were; InboxProposal.Unlink names
// the same why (F8-ii-e AK 2).
func TestUnlinkRefused(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name  string
		setup func(fixture, *testing.T) int64
		want  error
		why   string
		// next is "<id>/<rev>:<state>" of InboxProposal.UnlinkNext, "" for nil.
		next string
	}{
		{"higher revision", func(f fixture, t *testing.T) int64 {
			n, _ := f.matched(t, "2026-03-02")
			f.page(t, ledgerEntry(1, 2, "2026-03-04"))
			return n
		}, ErrNotUnlinkable, UnlinkNewerRev, uuidN(1) + "/2:NEW"},
		{"reversal of the source", func(f fixture, t *testing.T) int64 {
			n, _ := f.matched(t, "2026-03-02")
			f.page(t, reversalOf(2, 1, "2026-03-05"))
			return n
		}, ErrNotUnlinkable, UnlinkReversed, uuidN(2) + "/1:NEW"},
		{"reversal of the source superseded", func(f fixture, t *testing.T) int64 {
			n, _ := f.matched(t, "2026-03-02")
			f.page(t, reversalOf(2, 1, "2026-03-05"))
			second := reversalOf(2, 1, "2026-03-06")
			second.Rev = 2
			f.page(t, second)
			if got := f.states(t, 2); got != "1:SUPERSEDED/new_rev 2:NEW" {
				t.Fatal(got)
			}
			return n
		}, ErrNotUnlinkable, UnlinkReversed, uuidN(2) + "/2:NEW"},
		{"booked", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			n := f.n(t, 1, 1)
			p, _ := f.s.InboxProposal(ctx, n)
			if _, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank, ConfirmDuplicate: true,
				Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			return n
		}, ErrNotMatched, "", ""},
		{"open", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			return f.n(t, 1, 1)
		}, ErrNotMatched, "", ""},
		{"ignored", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"))
			return f.ignore(t, 1, 1, IgnoreNotOurs)
		}, ErrNotMatched, "", ""},
		{"superseded", func(f fixture, t *testing.T) int64 {
			f.page(t, ledgerEntry(1, 1, "2026-03-02"), ledgerEntry(1, 2, "2026-03-02"))
			return f.n(t, 1, 1)
		}, ErrNotMatched, "", ""},
		{"unlinked already", func(f fixture, t *testing.T) int64 {
			n, _ := f.matched(t, "2026-03-02")
			if _, err := f.s.UnlinkInbox(ctx, n, "sub-b"); err != nil {
				t.Fatal(err)
			}
			return n
		}, ErrNotMatched, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			f.connect(t, "2026-02-01")
			n := tc.setup(f, t)
			before := f.rowsOf(t) + f.str(t, `SELECT count(*) FROM audit_log`) + f.str(t, `SELECT group_concat(entry_id) FROM ledger_inbox`)
			_, err := f.s.UnlinkInbox(ctx, n, "sub-b")
			var refused *UnlinkError
			if !errors.Is(err, tc.want) || !errors.As(err, &refused) || refused.Why != tc.why {
				t.Fatalf("%v, want %v %s", err, tc.want, tc.why)
			}
			if after := f.rowsOf(t) + f.str(t, `SELECT count(*) FROM audit_log`) + f.str(t, `SELECT group_concat(entry_id) FROM ledger_inbox`); after != before {
				t.Fatalf("changed: %s", after)
			}
			p, err := f.s.InboxProposal(ctx, n)
			switch {
			case err != nil:
				t.Fatal(err)
			case tc.want == ErrNotMatched && p.Unlink != nil:
				t.Fatalf("unlink %s", *p.Unlink)
			case tc.want == ErrNotUnlinkable && (p.Unlink == nil || *p.Unlink != tc.why):
				t.Fatalf("unlink %v", p.Unlink)
			}
			next := ""
			if p.UnlinkNext != nil {
				it, err := readInboxItem(ctx, f.s.db, p.UnlinkNext.N)
				if err != nil {
					t.Fatal(err)
				}
				next = fmt.Sprintf("%s/%d:%s", it.ID, it.Rev, p.UnlinkNext.State)
				if it.State != p.UnlinkNext.State {
					t.Fatalf("state %s, row %s", p.UnlinkNext.State, it.State)
				}
			}
			if next != tc.next {
				t.Fatalf("next %q, want %q", next, tc.next)
			}
		})
	}
	f := newFixture(t)
	if _, err := f.s.UnlinkInbox(ctx, 99, "sub-b"); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}

// TestUnlinkClosedYear: a closed year of the day of the row or of the
// entry refuses closed_year; taking back first and closing afterwards
// lists the row in inbox_clear again (F8-ii-e AK 2, 6).
func TestUnlinkClosedYear(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name          string
		rowDay, entry string
	}{
		{"year of the row", "2025-12-20", "2026-01-02"},
		{"year of the entry", "2026-01-02", "2025-12-29"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newClosingFixture(t)
			if _, err := f.s.OpenYear(ctx, 2026, "sub-setup"); err != nil {
				t.Fatal(err)
			}
			f.connect(t, "2025-06-01")
			f.page(t, ledgerEntry(1, 1, tc.rowDay))
			n := f.n(t, 1, 1)
			f.match(t, n, f.book(t, f.income(f.bank, tc.entry, 1000))[0].ID)
			f.closeYear(t, 2025, "sub-close")
			before := f.rowsOf(t)
			_, err := f.s.UnlinkInbox(ctx, n, "sub-b")
			var refused *UnlinkError
			if !errors.As(err, &refused) || !errors.Is(err, ErrNotUnlinkable) || refused.Why != UnlinkClosedYear {
				t.Fatalf("%v", err)
			}
			if f.rowsOf(t) != before {
				t.Fatal("changed")
			}
			if p, _ := f.s.InboxProposal(ctx, n); p.Unlink == nil || *p.Unlink != UnlinkClosedYear {
				t.Fatalf("%v", p.Unlink)
			}
		})
	}
	t.Run("taken back before the closing", func(t *testing.T) {
		f := newClosingFixture(t)
		f.connect(t, "2025-06-01")
		f.page(t, ledgerEntry(1, 1, "2025-12-20"))
		n := f.n(t, 1, 1)
		f.match(t, n, f.book(t, f.income(f.bank, "2025-12-20", 1000))[0].ID)
		if it := inboxClear(t, f.checklist(t, 2025)); !it.OK {
			t.Fatalf("%+v", it)
		}
		if _, err := f.s.UnlinkInbox(ctx, n, "sub-b"); err != nil {
			t.Fatal(err)
		}
		if it := inboxClear(t, f.checklist(t, 2025)); it.OK || !slices.Equal(it.IDs, []string{strconv.FormatInt(n, 10)}) {
			t.Fatalf("%+v", it)
		}
	})
}

// TestUnlinkRestore: an unconfirmed restore refuses taking back a link
// (F8-ii-e AK 2).
func TestUnlinkRestore(t *testing.T) {
	f := newClosingFixture(t)
	f.connect(t, "2025-06-01")
	f.page(t, ledgerEntry(1, 1, "2025-12-20"))
	n := f.n(t, 1, 1)
	f.match(t, n, f.book(t, f.income(f.bank, "2025-12-20", 1000))[0].ID)
	if err := os.WriteFile(f.marker, []byte("2026-01-01T03:00:00Z"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.UnlinkInbox(context.Background(), n, "sub-b"); !errors.Is(err, ErrRestoreUnconfirmed) {
		t.Fatal(err)
	}
	if got := f.states(t, 1); got != "1:MATCHED" {
		t.Fatal(got)
	}
}

// TestUnlinkReversal: a reversal of the source linked with the reversal
// of the entry (step 2 of the guided reversal) is an open proposal to
// reverse again: reverse names the same entry and its reversal,
// InboxCandidates lists exactly that reversal, and it can be linked
// again (F8-ii-e AK 3).
func TestUnlinkReversal(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	f.connect(t, "2026-02-01")
	f.page(t, ledgerEntry(1, 1, "2026-03-02"))
	booked := f.n(t, 1, 1)
	p, _ := f.s.InboxProposal(ctx, booked)
	got, err := f.s.BookInbox(ctx, booked, BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank, ConfirmDuplicate: true,
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	r, err := f.s.ReverseEntry(ctx, got.Entry.ID, "2026-03-05", "Irrtum", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	f.page(t, reversalOf(2, 1, "2026-03-05"))
	n := f.n(t, 2, 1)
	f.match(t, n, r[0].ID)
	if _, err := f.s.UnlinkInbox(ctx, n, "sub-b"); err != nil {
		t.Fatal(err)
	}
	p, err = f.s.InboxProposal(ctx, n)
	if err != nil || p.State != InboxNew || p.Proposal.Locked != nil || p.Proposal.Reverse == nil || p.Proposal.Reverse.EntryID != got.Entry.ID ||
		p.Proposal.Reverse.ReversedByID == nil || *p.Proposal.Reverse.ReversedByID != r[0].ID {
		t.Fatalf("%+v %v", p.Proposal.Reverse, err)
	}
	if ids, more := f.candidateIDs(t, n, CandidateQuery{Limit: CandidatesDefault}); !slices.Equal(ids, []string{r[0].ID}) || more {
		t.Fatalf("%v", ids)
	}
	if got := f.states(t, 1); got != "1:BOOKED" {
		t.Fatal(got)
	}
	f.match(t, n, r[0].ID)
}

// TestUnlinkCutoff: after taking back the only link of a source its
// cutoff is free again and a change treats the row as fetched fresh;
// another row booked or linked, or one booked and reversed, keeps it
// fixed (F8-ii-e AK 5).
func TestUnlinkCutoff(t *testing.T) {
	ctx := context.Background()
	fixed := func(f fixture) bool {
		t.Helper()
		list, err := f.s.LedgerSources(ctx)
		if err != nil || len(list) != 1 {
			t.Fatalf("%v %v", list, err)
		}
		return list[0].CutoffFixed
	}
	t.Run("only link", func(t *testing.T) {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		n, _ := f.matched(t, "2026-03-02")
		if !fixed(f) {
			t.Fatal("not fixed")
		}
		if _, err := f.s.UnlinkInbox(ctx, n, "sub-b"); err != nil {
			t.Fatal(err)
		}
		if fixed(f) {
			t.Fatal("still fixed")
		}
		if got := f.cutoff(t, "2026-04-01"); got != (CutoffChange{CutoffOn: "2026-04-01", Ignored: 1}) {
			t.Fatalf("%+v", got)
		}
		if got := f.rowsOf(t); got != "001/1:IGNORED/before_cutoff:2027-11-25" {
			t.Fatal(got)
		}
	})
	t.Run("another row linked", func(t *testing.T) {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		n, _ := f.matched(t, "2026-03-02")
		f.page(t, candidateRow(2, "2026-03-03", 2000, ""))
		f.match(t, f.n(t, 2, 1), f.book(t, f.income(f.bank, "2026-03-03", 2000))[0].ID)
		if _, err := f.s.UnlinkInbox(ctx, n, "sub-b"); err != nil {
			t.Fatal(err)
		}
		if !fixed(f) {
			t.Fatal("free")
		}
		if _, err := f.s.ChangeCutoff(ctx, "beitraege", "2026-04-01", "sub-kasse", true); !errors.Is(err, ErrSourceBooked) {
			t.Fatal(err)
		}
	})
	t.Run("booked and reversed", func(t *testing.T) {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		f.page(t, ledgerEntry(1, 1, "2026-03-02"))
		n := f.n(t, 1, 1)
		p, _ := f.s.InboxProposal(ctx, n)
		got, err := f.s.BookInbox(ctx, n, BookInboxInput{PayloadSHA256: p.PayloadSHA256, AccountID: f.bank, ConfirmDuplicate: true,
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1000}}}, "sub-kasse")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.s.ReverseEntry(ctx, got.Entry.ID, "2026-03-05", "Irrtum", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
		if !fixed(f) {
			t.Fatal("free after a reversal")
		}
	})
}

// TestUnlinkRaces: two at once, one wins and the other finds the row
// NEW; against a new revision either order ends with one of the two
// outcomes of AK 6; against a closing exactly one wins (F8-ii-e AK 6).
func TestUnlinkRaces(t *testing.T) {
	ctx := context.Background()
	for i := range 4 {
		f := newFixture(t)
		f.connect(t, "2026-02-01")
		n, _ := f.matched(t, "2026-03-02")
		errs := make([]error, 2)
		var wg sync.WaitGroup
		for j := range errs {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[j] = f.s.UnlinkInbox(ctx, n, "sub-b")
			}()
		}
		wg.Wait()
		if (errs[0] == nil) == (errs[1] == nil) || !errors.Is(errors.Join(errs...), ErrNotMatched) {
			t.Fatalf("%d: %v", i, errs)
		}
		if c := f.count(t, `SELECT count(*) FROM audit_log WHERE detail = 'UNLINKED'`); c != 1 {
			t.Fatalf("%d: %d UNLINKED", i, c)
		}

		g := newFixture(t)
		g.connect(t, "2026-02-01")
		m, _ := g.matched(t, "2026-03-02")
		var unlinkErr, pageErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, unlinkErr = g.s.UnlinkInbox(ctx, m, "sub-b")
		}()
		go func() {
			defer wg.Done()
			_, pageErr = g.s.StoreInboxPage(ctx, InboxPage{Module: "beitraege", Epoch: testEpoch, After: 1, Cursor: 2, Head: 2,
				Entries: []LedgerEntry{ledgerEntry(1, 2, "2026-03-04")}}, "", false)
		}()
		wg.Wait()
		got := g.states(t, 1)
		var refused *UnlinkError
		switch {
		case pageErr != nil:
			t.Fatalf("%d: %v", i, pageErr)
		case unlinkErr == nil && got == "1:SUPERSEDED/new_rev 2:NEW":
		case errors.As(unlinkErr, &refused) && refused.Why == UnlinkNewerRev && got == "1:MATCHED 2:NEW":
		default:
			t.Fatalf("%d: %s (%v)", i, got, unlinkErr)
		}
	}
}

// TestUnlinkRaceClosing: taking back a link and closing its year at once:
// either the closing fails its checklist and the row is NEW, or the year
// is closed and the row stays MATCHED with closed_year (F8-ii-e AK 6).
func TestUnlinkRaceClosing(t *testing.T) {
	ctx := context.Background()
	for i := range 4 {
		f := newClosingFixture(t)
		f.connect(t, "2025-06-01")
		f.page(t, ledgerEntry(1, 1, "2025-12-20"))
		n := f.n(t, 1, 1)
		f.match(t, n, f.book(t, f.income(f.bank, "2025-12-20", 1000))[0].ID)
		cl := f.checklist(t, 2025)
		var bank []BankStatement
		for _, b := range cl.Bank {
			bank = append(bank, BankStatement{AccountID: b.AccountID, StatementCents: b.ClosingCents})
		}
		var unlinkErr, closeErr error
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, unlinkErr = f.s.UnlinkInbox(ctx, n, "sub-b")
		}()
		go func() {
			defer wg.Done()
			_, closeErr = f.s.CloseYear(ctx, 2025, CloseInput{ChecklistSHA256: cl.ChecklistSHA256, Bank: bank}, "sub-close")
		}()
		wg.Wait()
		state := f.states(t, 1)
		var refused *UnlinkError
		var failed *ChecklistFailedError
		switch {
		case unlinkErr == nil && (errors.Is(closeErr, ErrChecklistChanged) || errors.As(closeErr, &failed)) && state == "1:NEW":
		case closeErr == nil && errors.As(unlinkErr, &refused) && refused.Why == UnlinkClosedYear && state == "1:MATCHED":
		default:
			t.Fatalf("%d: unlink %v, close %v, %s", i, unlinkErr, closeErr, state)
		}
	}
}
