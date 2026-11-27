package store

import (
	"context"
	"testing"
)

// TestPairAccount: each half of a transfer names the account of the
// other half, also the halves of its reversal (a new pair) and of a late
// transfer; any other entry has none. The field is not in the hash
// chain: the hashes stay and VerifyChain is complete (F3c-iv AK 1).
func TestPairAccount(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	booked := f.book(t, f.income(f.cash, "2026-11-24", 500),
		NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: "2026-11-24", Text: "Einzahlung", AmountCents: 300},
		NewEntry{Kind: BookTransfer, AccountID: f.bank, ToAccountID: &f.cash, BookedOn: "2026-11-01", Text: "Wechselgeld", AmountCents: 100})
	if len(booked) != 5 || !booked[3].Late || !booked[4].Late {
		t.Fatalf("booked %+v", booked)
	}
	rev, err := f.s.ReverseEntry(ctx, booked[2].ID, "2026-11-25", "Falsch gebucht", "sub-kasse")
	if err != nil || len(rev) != 2 {
		t.Fatalf("%v %+v", err, rev)
	}
	pairOf := func(e Entry) string {
		if e.PairAccountID == nil {
			return ""
		}
		return *e.PairAccountID
	}
	for _, tc := range []struct {
		name string
		e    Entry
		want string
	}{
		{"income", booked[0], ""},
		{"transfer out", booked[1], f.bank},
		{"transfer in", booked[2], f.cash},
		{"late out", booked[3], f.cash},
		{"late in", booked[4], f.bank},
		{"reversal of in", rev[0], otherOf(f, rev[0].AccountID)},
		{"reversal of out", rev[1], otherOf(f, rev[1].AccountID)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := pairOf(tc.e); got != tc.want {
				t.Fatalf("returned pair %q, want %q", got, tc.want)
			}
			read, err := f.s.Entry(ctx, tc.e.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got := pairOf(read); got != tc.want {
				t.Fatalf("read pair %q, want %q", got, tc.want)
			}
			if read.Hash != tc.e.Hash || entryHash(read) != read.Hash {
				t.Fatalf("hash %s, booked %s, computed %s", read.Hash, tc.e.Hash, entryHash(read))
			}
			read.PairAccountID = nil
			if entryHash(read) != tc.e.Hash {
				t.Fatal("pair_account_id changes the hash")
			}
		})
	}
	list, _, err := f.s.Entries(ctx, f.cash, 2026, 0, MaxListLimit)
	if err != nil || len(list) != 4 {
		t.Fatalf("%v %d", err, len(list))
	}
	for _, e := range list {
		if (e.TransferPairID != nil) != (pairOf(e) == f.bank) {
			t.Fatalf("list %s %s pair %q", e.DocNo, e.Kind, pairOf(e))
		}
	}
	res, err := f.s.VerifyChain(ctx, 2026)
	if err != nil || res.State != ChainComplete || res.Count != 7 {
		t.Fatalf("%+v %v", res, err)
	}
}

// otherOf is the account of the fixture that is not id.
func otherOf(f fixture, id string) string {
	if id == f.cash {
		return f.bank
	}
	return f.cash
}
