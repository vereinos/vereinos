package store

import (
	"context"
	"math/rand/v2"
	"testing"
)

func reason(r string) *string { return &r }

// row is a row of the cash book for id n in revision rev.
func row(n, rev int, state string, why *string, dir string, cents int64) ReconcileRow {
	return ReconcileRow{N: int64(n*10 + rev), ID: uuidN(n), Rev: rev, Kind: "fees.collection", Date: "2026-03-02", Direction: dir,
		AmountCents: cents, State: state, Reason: why}
}

func sid(seq int64, n, rev int) SourceID { return SourceID{Seq: seq, ID: uuidN(n), Rev: rev} }

// TestReconcile: every group from its case, the cutoff apart from other
// reasons, gone, not_fetched above the cursor, missing_in_cash up to it,
// another epoch, and the amounts only from rows of the cash book (AK 1).
func TestReconcile(t *testing.T) {
	ep := testEpoch
	for _, tc := range []struct {
		name     string
		rows     []ReconcileRow
		cursor   int64
		epoch    *string
		ids      []SourceID
		idsEpoch string
		want     ReconcileGroups
		gone     []int64
		missing  []string
	}{
		{name: "nothing", epoch: &ep, idsEpoch: ep},
		{
			name:  "every state of a row in both",
			epoch: &ep, idsEpoch: ep, cursor: 6,
			rows: []ReconcileRow{
				row(1, 1, InboxBooked, nil, "IN", 100), row(2, 1, InboxMatched, nil, "OUT", 200),
				row(3, 1, InboxIgnored, reason(ReasonBeforeCutoff), "IN", 300), row(4, 1, InboxIgnored, reason("booked_by_hand"), "IN", 400),
				row(5, 1, InboxNew, nil, "OUT", 500), row(5, 2, InboxSuperseded, reason(ReasonOldRev), "IN", 600),
			},
			ids: []SourceID{sid(1, 1, 1), sid(2, 2, 1), sid(3, 3, 1), sid(4, 4, 1), sid(5, 5, 1), sid(6, 5, 2)},
			want: ReconcileGroups{Booked: CashGroup{1, 100, 0}, Matched: CashGroup{1, 0, 200}, IgnoredCutoff: CashGroup{1, 300, 0},
				Ignored: CashGroup{1, 400, 0}, Open: CashGroup{1, 0, 500}, Superseded: CashGroup{1, 600, 0}},
		},
		{
			name:  "only in the cash book is gone",
			epoch: &ep, idsEpoch: ep, cursor: 2,
			rows: []ReconcileRow{row(1, 1, InboxBooked, nil, "IN", 100), row(2, 1, InboxNew, nil, "OUT", 70)},
			ids:  []SourceID{sid(1, 1, 1)},
			want: ReconcileGroups{Booked: CashGroup{1, 100, 0}, Gone: CashGroup{1, 0, 70}},
			gone: []int64{21},
		},
		{
			name:  "only in the source: above the cursor not fetched, up to it missing",
			epoch: &ep, idsEpoch: ep, cursor: 5,
			ids:     []SourceID{sid(4, 1, 1), sid(5, 2, 1), sid(6, 3, 1), sid(9, 4, 1)},
			want:    ReconcileGroups{NotFetched: SourceGroup{2}, MissingInCash: SourceGroup{2}},
			missing: []string{uuidN(1), uuidN(2)},
		},
		{
			name:  "another revision of a known id counts by itself",
			epoch: &ep, idsEpoch: ep, cursor: 3,
			rows:    []ReconcileRow{row(1, 1, InboxNew, nil, "IN", 100)},
			ids:     []SourceID{sid(1, 1, 1), sid(2, 1, 2)},
			want:    ReconcileGroups{Open: CashGroup{1, 100, 0}, MissingInCash: SourceGroup{1}},
			missing: []string{uuidN(1)},
		},
		{
			name:  "another epoch: every id only in the source is not fetched",
			epoch: &ep, idsEpoch: "epoch-bbbbbbbbbbbbbbbb", cursor: 50,
			rows: []ReconcileRow{row(1, 1, InboxBooked, nil, "IN", 100)},
			ids:  []SourceID{sid(1, 1, 1), sid(2, 2, 1), sid(3, 3, 1)},
			want: ReconcileGroups{Booked: CashGroup{1, 100, 0}, NotFetched: SourceGroup{2}},
		},
		{
			name:     "never fetched: no epoch, nothing missing",
			idsEpoch: ep,
			ids:      []SourceID{sid(1, 1, 1)},
			want:     ReconcileGroups{NotFetched: SourceGroup{1}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Reconcile(tc.rows, tc.cursor, tc.epoch, tc.ids, tc.idsEpoch)
			if got.Groups != tc.want {
				t.Errorf("groups %+v, want %+v", got.Groups, tc.want)
			}
			var gone []int64
			for _, g := range got.GoneItems.Items {
				gone = append(gone, g.N)
			}
			var missing []string
			for _, m := range got.MissingItems.Items {
				missing = append(missing, m.ID)
			}
			if !equal(gone, tc.gone) || !equal(missing, tc.missing) || got.GoneItems.Count != len(tc.gone) || got.MissingItems.Count != len(tc.missing) {
				t.Errorf("gone %v missing %v, want %v %v", gone, missing, tc.gone, tc.missing)
			}
			if got.GoneItems.Items == nil || got.MissingItems.Items == nil {
				t.Error("lists must encode as []")
			}
		})
	}
}

func equal[T comparable](a, b []T) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestReconcileProperty: on random input every (id, rev) lands in exactly
// one group, the groups add up to the union of both sets, and the amounts
// add up to the amounts of the rows.
func TestReconcileProperty(t *testing.T) {
	states := []string{InboxNew, InboxBooked, InboxMatched, InboxIgnored, InboxSuperseded}
	for round := range 300 {
		r := rand.New(rand.NewPCG(uint64(round), 7))
		ep := testEpoch
		idsEpoch := ep
		if r.IntN(5) == 0 {
			idsEpoch = "epoch-bbbbbbbbbbbbbbbb"
		}
		type key struct{ n, rev int }
		union := map[key]bool{}
		var rows []ReconcileRow
		var in, out int64
		for n := 1; n <= 30; n++ {
			for rev := 1; rev <= 2; rev++ {
				if r.IntN(3) == 0 {
					continue
				}
				dir := "IN"
				if r.IntN(2) == 0 {
					dir = "OUT"
				}
				st := states[r.IntN(len(states))]
				var why *string
				if st == InboxIgnored {
					why = reason([]string{ReasonBeforeCutoff, "not_ours"}[r.IntN(2)])
				}
				cents := int64(r.IntN(10_000) + 1)
				rows = append(rows, row(n, rev, st, why, dir, cents))
				union[key{n, rev}] = true
				if dir == "IN" {
					in += cents
				} else {
					out += cents
				}
			}
		}
		var ids []SourceID
		seq := int64(0)
		for n := 1; n <= 30; n++ {
			for rev := 1; rev <= 2; rev++ {
				if r.IntN(3) == 0 {
					continue
				}
				seq += int64(r.IntN(3) + 1)
				ids = append(ids, sid(seq, n, rev))
				union[key{n, rev}] = true
			}
		}
		r.Shuffle(len(ids), func(i, j int) { ids[i], ids[j] = ids[j], ids[i] })
		got := Reconcile(rows, seq/2, &ep, ids, idsEpoch)
		total := 0
		for _, c := range got.Groups.Counts() {
			total += c
		}
		if total != len(union) {
			t.Fatalf("round %d: groups sum %d, union %d: %+v", round, total, len(union), got.Groups)
		}
		g := got.Groups
		cash := []CashGroup{g.Booked, g.Matched, g.IgnoredCutoff, g.Ignored, g.Open, g.Superseded, g.Gone}
		var gotIn, gotOut int64
		rowsInGroups := 0
		for _, c := range cash {
			gotIn += c.InCents
			gotOut += c.OutCents
			rowsInGroups += c.Count
		}
		if gotIn != in || gotOut != out || rowsInGroups != len(rows) {
			t.Fatalf("round %d: amounts %d/%d, want %d/%d; rows %d of %d", round, gotIn, gotOut, in, out, rowsInGroups, len(rows))
		}
		if g.NotFetched.Count+g.MissingInCash.Count+rowsInGroups-g.Gone.Count != len(ids) {
			t.Fatalf("round %d: ids of the source in more or fewer than one group: %+v", round, g)
		}
		if idsEpoch != ep && g.MissingInCash.Count != 0 {
			t.Fatalf("round %d: another epoch has missing", round)
		}
	}
}

// TestReconcileRows: only rows of the source and the year, with cursor
// and epoch of the source; nothing is written (AK 1).
func TestReconcileRows(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.connect(t, "2026-02-01")
	if _, err := f.s.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.page(t, ledgerEntry(1, 1, "2026-01-15"), ledgerEntry(2, 1, "2026-03-02"), ledgerEntry(3, 1, "2027-01-04"))
	other := InboxPage{Module: "spenden", Epoch: testEpoch, After: 0, Cursor: 1, Head: 1, Entries: []LedgerEntry{ledgerEntry(4, 1, "2026-05-05")}}
	if _, err := f.s.StoreInboxPage(ctx, other, "sub-kasse", false); err != nil {
		t.Fatal(err)
	}
	audits := f.str(t, `SELECT count(*) FROM audit_log`)
	in, err := f.s.ReconcileRows(ctx, "beitraege", 2026)
	if err != nil {
		t.Fatal(err)
	}
	if in.Cursor != 3 || in.Epoch == nil || *in.Epoch != testEpoch || len(in.Rows) != 2 {
		t.Fatalf("input %+v", in)
	}
	if r := in.Rows[0]; r.ID != uuidN(1) || r.State != InboxIgnored || r.Reason == nil || *r.Reason != ReasonBeforeCutoff || r.AmountCents != 1000 {
		t.Errorf("row 1 %+v", r)
	}
	if r := in.Rows[1]; r.ID != uuidN(2) || r.State != InboxNew || r.Direction != "IN" || r.Date != "2026-03-02" {
		t.Errorf("row 2 %+v", r)
	}
	got := Reconcile(in.Rows, in.Cursor, in.Epoch, []SourceID{sid(1, 1, 1), sid(2, 2, 1)}, testEpoch)
	if got.Groups.IgnoredCutoff.Count != 1 || got.Groups.Open.Count != 1 || got.Groups.Gone.Count != 0 {
		t.Errorf("groups %+v", got.Groups)
	}
	if _, err := f.s.ReconcileRows(ctx, "ehrenamt", 2026); err != ErrNotFound {
		t.Errorf("unknown source: %v", err)
	}
	if f.str(t, `SELECT count(*) FROM audit_log`) != audits {
		t.Error("reading wrote the audit log")
	}
}
