package store

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
)

// overviewFixture is a store with the years 2025 and 2026, the bank
// account B and the cash box K, the categories of seedCatalog, a taxable
// category of the WGB (theke) and a sports event (startgeld).
type overviewFixture struct {
	fixture
	theke, sport string
}

func newOverviewFixture(t *testing.T) overviewFixture {
	t.Helper()
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return today }})
	for _, y := range []int{2025, 2026} {
		if _, err := s.OpenYear(ctx, y, "sub-setup"); err != nil {
			t.Fatal(err)
		}
	}
	f := overviewFixture{fixture: fixture{s: s}}
	for _, a := range []AccountInput{
		{Code: "B", Name: "Girokonto", Kind: KindBank},
		{Code: "K", Name: "Barkasse", Kind: KindCash, CashMode: ptr(CashLedger)},
	} {
		acc, err := s.CreateAccount(ctx, a, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		if a.Code == "B" {
			f.bank = acc.ID
		} else {
			f.cash = acc.ID
		}
	}
	f.in, f.out, f.both, f.cc = seedCatalog(t, s)
	for _, c := range []CategoryInput{
		{Key: "theke", NameDe: "Theke", Direction: DirIn, DefaultArea: "WGB", TaxableTurnover: true},
		{Key: "startgeld", NameDe: "Startgelder", Direction: DirIn, DefaultArea: "ZB", SportEvent: true},
	} {
		got, err := s.CreateCategory(ctx, c, "sub-setup")
		if err != nil {
			t.Fatal(err)
		}
		if c.Key == "theke" {
			f.theke = got.ID
		} else {
			f.sport = got.ID
		}
	}
	return f
}

// insert writes e through insertEntry, past the rules of BookEntries and
// ReverseEntry: a TAKINGS (F3a) or a reversal of another year.
func (f fixture) insert(t *testing.T, e Entry) Entry {
	t.Helper()
	e.Source = SourceManual
	err := inTx(context.Background(), f.s.db, func(tx *sql.Tx) error { return f.s.insertEntry(context.Background(), tx, &e, "sub-kasse") })
	if err != nil {
		t.Fatal(err)
	}
	return e
}

// TestOverview: income, expense, a split over two areas, the reversal of
// an income, reversals of an income and an expense of the year before, a
// transfer and takings give the sums (AK 1).
func TestOverview(t *testing.T) {
	f := newOverviewFixture(t)
	ctx := context.Background()
	f.opening(t, f.bank, 2026, 100_000)
	prevIn := f.book(t, NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2025-06-01", Text: "Spende",
		Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, CostCenterID: &f.cc, AmountCents: 10_000}}})[0]
	prevOut := f.book(t, f.expense(f.bank, "2025-07-01", 3_000))[0]

	f.insert(t, Entry{AccountID: f.cash, BookedOn: "2026-01-05", Kind: KindTakings, AmountCents: 2_500, Text: "Tageslosung",
		Lines: []Line{{LineNo: 1, Area: "WGB", CategoryID: f.theke, AmountCents: 2_500}}})
	f.book(t,
		NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-01-10", Text: "Spende",
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, CostCenterID: &f.cc, AmountCents: 50_000}}},
		f.expense(f.cash, "2026-02-01", 2_000),
		NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-03-01", Text: "Fest",
			Lines: []NewLine{{Area: "IDEELL", CategoryID: f.in, AmountCents: 1_000}, {Area: "WGB", CategoryID: f.theke, CostCenterID: &f.cc, AmountCents: 4_000}}},
	)
	wrong := f.book(t, f.income(f.bank, "2026-03-05", 700))[0]
	if _, err := f.s.ReverseEntry(ctx, wrong.ID, "2026-03-06", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	f.insert(t, Entry{AccountID: f.bank, BookedOn: "2026-04-01", Kind: KindOut, AmountCents: 10_000, Text: "Storno Vorjahr",
		ReversesID: &prevIn.ID, Lines: prevIn.Lines})
	f.insert(t, Entry{AccountID: f.bank, BookedOn: "2026-04-02", Kind: KindIn, AmountCents: 3_000, Text: "Storno Vorjahr",
		ReversesID: &prevOut.ID, Lines: prevOut.Lines})
	f.book(t, NewEntry{Kind: BookTransfer, AccountID: f.cash, ToAccountID: &f.bank, BookedOn: "2026-05-01", Text: "Einzahlung", AmountCents: 500},
		NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-06-01", Text: "Lauf",
			Lines: []NewLine{{Area: "ZB", CategoryID: f.sport, AmountCents: 800}}})

	o, err := f.s.Overview(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	chain, err := f.s.VerifyChain(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	none := (*string)(nil)
	for _, tc := range []struct {
		name      string
		got, want any
	}{
		{"head", o.Chain, OverviewChain{Head: chain.Head, Count: 11, BrokenAt: nil}},
		{"state", []any{o.Year, o.State, o.AsOf}, []any{2026, YearOpen, "2026-11-25"}},
		{"accounts", o.Accounts, []AccountBalance{
			{ID: f.bank, Code: "B", Name: "Girokonto", Kind: KindBank, OpeningCents: 100_000, InCents: 50_000 + 5_000 + 700 + 3_000 + 500 + 800,
				OutCents: 700 + 10_000, ClosingCents: 100_000 + 60_000 - 10_700},
			{ID: f.cash, Code: "K", Name: "Barkasse", Kind: KindCash, OpeningMissing: true, InCents: 2_500, OutCents: 2_500, ClosingCents: 0},
		}},
		{"areas", o.Areas, []AreaSum{
			{Area: "IDEELL", InCents: 41_000, OutCents: -1_000, SurplusCents: 42_000},
			{Area: "VV"},
			{Area: "ZB", InCents: 800, SurplusCents: 800},
			{Area: "WGB", InCents: 6_500, SurplusCents: 6_500},
		}},
		{"categories", o.Categories, []CategorySum{
			{Area: "IDEELL", CategoryID: f.in, Key: "donations", NameDe: "Spenden", InCents: 41_000},
			{Area: "IDEELL", CategoryID: f.out, Key: "insurance", NameDe: "Versicherungen", OutCents: -1_000},
			{Area: "ZB", CategoryID: f.sport, Key: "startgeld", NameDe: "Startgelder", InCents: 800},
			{Area: "WGB", CategoryID: f.theke, Key: "theke", NameDe: "Theke", InCents: 6_500},
		}},
		{"cost centres", o.CostCenters, []CostCenterSum{
			{CostCenterID: &f.cc, Name: ptr("Sommerfest"), InCents: 50_000 + 4_000 - 10_000},
			{CostCenterID: none, Name: none, InCents: 2_500 + 1_000 + 700 - 700 + 800, OutCents: 2_000 - 3_000},
		}},
		{"totals", o.Totals, Totals{InCents: 48_300, OutCents: -1_000, SurplusCents: 49_300}},
		{"transfers", o.TransfersCents, int64(500)},
		{"basis", o.Basis, limits.Sums{WGBIn: 6_500, SportIn: 800, TaxableIn: 6_500, In: 48_300, HasSport: true}},
		{"prior", o.Prior.Totals, Totals{InCents: 10_000, OutCents: 3_000, SurplusCents: 7_000}},
		{"prior areas", o.Prior.Areas[0], AreaSum{Area: "IDEELL", InCents: 10_000, OutCents: 3_000, SurplusCents: 7_000}},
		{"settings", o.Settings, limits.Settings{SmallBusiness: true}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, tc.got, tc.want)
		}
	}

	o25, err := f.s.Overview(ctx, 2025)
	if err != nil {
		t.Fatal(err)
	}
	if o25.Prior != nil || o25.TransfersCents != 0 || len(o25.Accounts) != 2 || !o25.Accounts[0].OpeningMissing || o25.Accounts[0].ClosingCents != 7_000 {
		t.Fatalf("2025 %+v", o25)
	}
	if _, err := f.s.Overview(ctx, 2030); !errors.Is(err, ErrYearNotFound) {
		t.Fatalf("%v", err)
	}
}

// TestOverviewEmpty: a year without entries has all four areas, empty
// lists and no transfers; a deactivated account without entries is left
// out.
func TestOverviewEmpty(t *testing.T) {
	f := newOverviewFixture(t)
	ctx := context.Background()
	if _, err := f.s.PatchAccount(ctx, f.cash, AccountPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	o, err := f.s.Overview(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	if len(o.Areas) != 4 || o.Categories == nil || len(o.Categories) != 0 || o.CostCenters == nil || len(o.CostCenters) != 0 ||
		len(o.Accounts) != 1 || o.Accounts[0].ID != f.bank || o.Chain.Count != 0 || o.Chain.Head != ChainStart(2026) {
		t.Fatalf("%+v", o)
	}
}

// TestOverviewBrokenChain: the overview shows where the chain breaks (AK 4).
func TestOverviewBrokenChain(t *testing.T) {
	f := newOverviewFixture(t)
	f.book(t, f.income(f.bank, "2026-02-01", 100), f.income(f.bank, "2026-02-02", 200))
	for _, q := range []string{`DROP TRIGGER entries_immutable`, `UPDATE entries SET amount_cents = 1 WHERE chain_seq = 2`} {
		if _, err := f.s.db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	o, err := f.s.Overview(context.Background(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	if o.Chain.BrokenAt == nil || *o.Chain.BrokenAt != 2 || o.Chain.Count != 2 {
		t.Fatalf("%+v", o.Chain)
	}
}

// TestOverflow: sums beyond int64 are ErrOverflow, never a wrong result
// (AK 3).
func TestOverflow(t *testing.T) {
	line := func(area string, in, out int64) lineSum {
		return lineSum{Area: area, CategoryID: "c", Key: "k", NameDe: "n", In: in, Out: out}
	}
	for _, tc := range []struct {
		name  string
		lines []lineSum
		err   bool
	}{
		{"several maxima of an entry", []lineSum{line("IDEELL", MaxEntryCents, 0), line("WGB", MaxEntryCents, MaxEntryCents), line("VV", 0, MaxEntryCents)}, false},
		{"income", []lineSum{line("IDEELL", math.MaxInt64, 0), line("WGB", math.MaxInt64, 0)}, true},
		{"income of an area", []lineSum{line("IDEELL", math.MaxInt64, 0), {Area: "IDEELL", CategoryID: "d", Key: "d", In: 1}}, true},
		{"expense", []lineSum{line("IDEELL", 0, math.MaxInt64), line("VV", 0, math.MaxInt64)}, true},
		{"negative income", []lineSum{line("IDEELL", math.MinInt64, 0), line("VV", -1, 0)}, true},
		{"surplus", []lineSum{line("IDEELL", math.MaxInt64, -1)}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := aggregate(tc.lines, 0)
			if tc.err {
				if !errors.Is(err, ErrOverflow) || got.Areas != nil {
					t.Fatalf("%+v %v", got, err)
				}
				return
			}
			if err != nil || got.Totals.InCents != 2*MaxEntryCents || got.Totals.OutCents != 2*MaxEntryCents {
				t.Fatalf("%+v %v", got.Totals, err)
			}
		})
	}
	var c checked
	if c.sub(math.MinInt64, 1); !errors.Is(c.err, ErrOverflow) {
		t.Fatal("sub")
	}
	f := newOverviewFixture(t)
	var n int64
	err := f.s.db.QueryRow(`SELECT sum(x) FROM (SELECT 9223372036854775807 AS x UNION ALL SELECT 1)`).Scan(&n)
	if err == nil || !errors.Is(sqlErr("sum", err), ErrOverflow) {
		t.Fatalf("%d %v", n, err)
	}
}
