package store

import (
	"context"
	"errors"
	"testing"
)

// emptyLinesSHA256 is SHA-256 of [], the lines_sha256 of a draft without
// lines.
const emptyLinesSHA256 = "4f53cda18c2baa0c0354bb5f9a3ecbe5ed12ab4d8e11ba873c2f11161202b945"

// TestSetBudgetLinesSeen: an empty draft takes lines on the hash of [];
// a hash other than the stored one is ErrBudgetChanged before every
// check of the categories and leaves lines and audit log as they were;
// a missing or adopted budget goes first (AK 2, 3).
func TestSetBudgetLinesSeen(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	if got := linesDigest(nil); got != emptyLinesSHA256 {
		t.Fatalf("digest of no lines %s", got)
	}
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil || draft.LinesSHA256 != emptyLinesSHA256 {
		t.Fatalf("%+v %v", draft, err)
	}
	cur, err := f.s.SetBudgetLines(ctx, draft.ID, []BudgetLineInput{{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 100}}, emptyLinesSHA256, "sub-kasse")
	if err != nil || len(cur.Lines) != 1 || cur.LinesSHA256 == emptyLinesSHA256 {
		t.Fatalf("%+v %v", cur, err)
	}
	if _, err := f.s.OpenYear(ctx, 2027, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	adopted := f.adoptedBudget(t, 2027, "2026-01-10")
	ok := []BudgetLineInput{{CategoryID: f.out, Area: "VV", Direction: DirOut, AmountCents: 200}}
	unknown := []BudgetLineInput{{CategoryID: NewUUID(), Area: "VV", Direction: DirOut, AmountCents: 200}}
	for _, tc := range []struct {
		name  string
		id    string
		lines []BudgetLineInput
		seen  string
		want  error
	}{
		{"hash of the empty draft", draft.ID, ok, emptyLinesSHA256, ErrBudgetChanged},
		{"hash of no form", draft.ID, ok, "kaputt", ErrBudgetChanged},
		{"blank hash", draft.ID, ok, "", ErrBudgetChanged},
		{"stale hash and unknown category", draft.ID, unknown, emptyLinesSHA256, ErrBudgetChanged},
		{"current hash and unknown category", draft.ID, unknown, cur.LinesSHA256, ErrUnknownCategory},
		{"unknown budget", NewUUID(), ok, "kaputt", ErrNotFound},
		{"adopted budget", adopted.ID, ok, "kaputt", ErrBudgetAdopted},
		{"invalid lines", draft.ID, []BudgetLineInput{{CategoryID: f.out, Area: "XX", Direction: DirOut, AmountCents: 1}}, "kaputt", ErrInvalid},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audit := f.count(t, `SELECT count(*) FROM audit_log`)
			if _, err := f.s.SetBudgetLines(ctx, tc.id, tc.lines, tc.seen, "sub-kasse"); !errors.Is(err, tc.want) {
				t.Fatalf("%v, want %v", err, tc.want)
			}
			got, err := f.s.Budget(ctx, draft.ID)
			if err != nil || got.LinesSHA256 != cur.LinesSHA256 || len(got.Lines) != 1 {
				t.Fatalf("lines changed: %+v %v", got, err)
			}
			if n := f.count(t, `SELECT count(*) FROM audit_log`); n != audit {
				t.Fatalf("audit %d, was %d", n, audit)
			}
		})
	}
	next, err := f.s.SetBudgetLines(ctx, draft.ID, ok, cur.LinesSHA256, "sub-kasse")
	if err != nil || next.LinesSHA256 == cur.LinesSHA256 || len(next.Lines) != 1 || next.Lines[0].CategoryID != f.out {
		t.Fatalf("%+v %v", next, err)
	}
}

// TestSetBudgetLinesRace: two writers send other lines on the same hash
// at once; exactly one passes, the other gets ErrBudgetChanged, the
// stored lines are wholly those of the winner and there is exactly one
// LINES_SET (AK 4, run with -race -count=20).
func TestSetBudgetLinesRace(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	writers := [2][]BudgetLineInput{
		{{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 100}},
		{{CategoryID: f.out, Area: "VV", Direction: DirOut, AmountCents: 200}, {CategoryID: f.both, Area: "ZB", Direction: DirIn, AmountCents: 300}},
	}
	start := make(chan struct{})
	type result struct {
		d   BudgetDetail
		err error
	}
	results := make(chan result, len(writers))
	for _, lines := range writers {
		go func() {
			<-start
			d, err := f.s.SetBudgetLines(ctx, draft.ID, lines, draft.LinesSHA256, "sub-kasse")
			results <- result{d, err}
		}()
	}
	close(start)
	var won []BudgetDetail
	for range writers {
		r := <-results
		switch {
		case r.err == nil:
			won = append(won, r.d)
		case !errors.Is(r.err, ErrBudgetChanged):
			t.Fatal(r.err)
		}
	}
	if len(won) != 1 {
		t.Fatalf("%d writers passed", len(won))
	}
	got, err := f.s.Budget(ctx, draft.ID)
	if err != nil || got.LinesSHA256 != won[0].LinesSHA256 || len(got.Lines) != len(won[0].Lines) {
		t.Fatalf("stored %+v %v, winner %+v", got, err, won[0])
	}
	if n := f.count(t, `SELECT count(*) FROM audit_log WHERE object_id = ? AND detail = ?`, draft.ID, DetailLinesSet); n != 1 {
		t.Fatalf("%d LINES_SET", n)
	}
}
