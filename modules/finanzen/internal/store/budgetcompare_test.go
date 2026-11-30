package store

import (
	"context"
	"errors"
	"math"
	"reflect"
	"testing"
)

// adopt opens a budget of year with lines, adopts it on adoptedOn by body
// and returns it.
func (f fixture) adopt(t *testing.T, year int, adoptedOn, body string, lines []BudgetLineInput) BudgetDetail {
	t.Helper()
	ctx := context.Background()
	d, err := f.s.CreateBudget(ctx, year, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	if d, err = f.s.SetBudgetLines(ctx, d.ID, lines, d.LinesSHA256, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if d, err = f.s.AdoptBudget(ctx, d.ID, AdoptInput{AdoptedOn: adoptedOn, AdoptedBody: body, LinesSHA256: d.LinesSHA256}, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	return d
}

// TestBudgetComparison: a budget over three areas with an inactive
// category and a category planned in both directions against income,
// takings, expenses, a reversal and an unplanned category: planned,
// actual and actual − planned of every line, area and the year agree to
// the cent, and the differences of the lines add up to the total (AK 1, 2).
func TestBudgetComparison(t *testing.T) {
	f := newOverviewFixture(t)
	ctx := context.Background()
	old, err := f.s.CreateCategory(ctx, CategoryInput{Key: "alt", NameDe: "Alte Ausgaben", Direction: DirOut, DefaultArea: "IDEELL"}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	b := f.adopt(t, 2026, "2026-03-01", BodyMembersMeeting, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 50_000},
		{CategoryID: f.out, Area: "IDEELL", Direction: DirOut, AmountCents: 20_000},
		{CategoryID: old.ID, Area: "IDEELL", Direction: DirOut, AmountCents: 1_000},
		{CategoryID: f.both, Area: "VV", Direction: DirIn, AmountCents: 3_000},
		{CategoryID: f.both, Area: "VV", Direction: DirOut, AmountCents: 1_200},
		{CategoryID: f.theke, Area: "WGB", Direction: DirIn, AmountCents: 10_000},
	})
	if _, err := f.s.PatchCategory(ctx, old.ID, CategoryPatch{Active: Opt[bool]{Set: true, Value: ptr(false)}}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	f.insert(t, Entry{AccountID: f.cash, BookedOn: "2026-01-05", Kind: KindTakings, AmountCents: 2_500, Text: "Tageslosung",
		Lines: []Line{{LineNo: 1, Area: "WGB", CategoryID: f.theke, AmountCents: 2_500}}})
	f.book(t, f.income(f.bank, "2026-02-01", 40_000), f.expense(f.bank, "2026-02-02", 2_000),
		NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-06-01", Text: "Lauf",
			Lines: []NewLine{{Area: "ZB", CategoryID: f.sport, AmountCents: 800}}},
		NewEntry{Kind: BookOut, AccountID: f.bank, BookedOn: "2026-06-02", Text: "Differenz",
			Lines: []NewLine{{Area: "VV", CategoryID: f.both, AmountCents: 1_500}}})
	wrong := f.book(t, f.income(f.bank, "2026-03-05", 700))[0]
	if _, err := f.s.ReverseEntry(ctx, wrong.ID, "2026-03-06", "Irrtum", "sub-kasse"); err != nil {
		t.Fatal(err)
	}

	o, err := f.s.Overview(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	got := o.Budget
	if got == nil {
		t.Fatal("no comparison")
	}
	figures := func(pIn, pOut, in, out int64) BudgetFigures {
		return BudgetFigures{PlannedInCents: pIn, PlannedOutCents: pOut, PlannedSurplusCents: pIn - pOut,
			InCents: in, OutCents: out, SurplusCents: in - out,
			DiffInCents: in - pIn, DiffOutCents: out - pOut, DiffSurplusCents: (in - out) - (pIn - pOut)}
	}
	for _, tc := range []struct {
		name      string
		got, want any
	}{
		{"head", []any{got.BudgetID, got.Version, got.AdoptedOn, got.AdoptedBody}, []any{b.ID, 1, "2026-03-01", BodyMembersMeeting}},
		{"lines", got.Lines, []BudgetCompareLine{
			{Area: "IDEELL", CategoryID: old.ID, Key: "alt", NameDe: "Alte Ausgaben", PlannedOutCents: 1_000, DiffOutCents: -1_000, PlannedOut: true},
			{Area: "IDEELL", CategoryID: f.in, Key: "donations", NameDe: "Spenden", PlannedInCents: 50_000, InCents: 40_000, DiffInCents: -10_000, PlannedIn: true},
			{Area: "IDEELL", CategoryID: f.out, Key: "insurance", NameDe: "Versicherungen", PlannedOutCents: 20_000, OutCents: 2_000, DiffOutCents: -18_000, PlannedOut: true},
			// IN and OUT of one category in one area are one line with both directions.
			{Area: "VV", CategoryID: f.both, Key: "cash_difference", NameDe: "Kassendifferenz", PlannedInCents: 3_000, PlannedOutCents: 1_200,
				OutCents: 1_500, DiffInCents: -3_000, DiffOutCents: 300, PlannedIn: true, PlannedOut: true},
			{Area: "ZB", CategoryID: f.sport, Key: "startgeld", NameDe: "Startgelder", InCents: 800, DiffInCents: 800},
			{Area: "WGB", CategoryID: f.theke, Key: "theke", NameDe: "Theke", PlannedInCents: 10_000, InCents: 2_500, DiffInCents: -7_500, PlannedIn: true},
		}},
		{"areas", got.Areas, []BudgetAreaFigures{
			{Area: "IDEELL", BudgetFigures: figures(50_000, 21_000, 40_000, 2_000)},
			{Area: "VV", BudgetFigures: figures(3_000, 1_200, 0, 1_500)},
			{Area: "ZB", BudgetFigures: figures(0, 0, 800, 0)},
			{Area: "WGB", BudgetFigures: figures(10_000, 0, 2_500, 0)},
		}},
		{"totals", got.Totals, figures(63_000, 22_200, 43_300, 3_500)},
		{"totals are the actual sums", []int64{got.Totals.InCents, got.Totals.OutCents, got.Totals.SurplusCents},
			[]int64{o.Totals.InCents, o.Totals.OutCents, o.Totals.SurplusCents}},
	} {
		if !reflect.DeepEqual(tc.got, tc.want) {
			t.Errorf("%s:\n got %+v\nwant %+v", tc.name, tc.got, tc.want)
		}
	}
	var diffIn, diffOut int64
	for _, l := range got.Lines {
		diffIn, diffOut = diffIn+l.DiffInCents, diffOut+l.DiffOutCents
	}
	if diffIn != got.Totals.DiffInCents || diffOut != got.Totals.DiffOutCents || diffIn-diffOut != got.Totals.DiffSurplusCents {
		t.Fatalf("lines %d/%d, totals %+v", diffIn, diffOut, got.Totals)
	}
}

// TestBudgetComparisonOtherArea: planned in IDEELL, booked in ZB with the
// same category gives two lines, each with its own planned, actual and
// difference.
func TestBudgetComparisonOtherArea(t *testing.T) {
	f := newOverviewFixture(t)
	f.adopt(t, 2026, "2026-03-01", BodyBoard, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 30_000},
	})
	f.book(t, NewEntry{Kind: BookIn, AccountID: f.bank, BookedOn: "2026-04-01", Text: "Spende",
		Lines: []NewLine{{Area: "ZB", CategoryID: f.in, AmountCents: 12_345}}})
	o, err := f.s.Overview(context.Background(), 2026)
	if err != nil || o.Budget == nil {
		t.Fatalf("%+v %v", o.Budget, err)
	}
	want := []BudgetCompareLine{
		{Area: "IDEELL", CategoryID: f.in, Key: "donations", NameDe: "Spenden", PlannedInCents: 30_000, DiffInCents: -30_000, PlannedIn: true},
		{Area: "ZB", CategoryID: f.in, Key: "donations", NameDe: "Spenden", InCents: 12_345, DiffInCents: 12_345},
	}
	if !reflect.DeepEqual(o.Budget.Lines, want) {
		t.Fatalf("\n got %+v\nwant %+v", o.Budget.Lines, want)
	}
	if tot := o.Budget.Totals; tot.PlannedInCents != 30_000 || tot.InCents != 12_345 || tot.DiffInCents != -17_655 {
		t.Fatalf("%+v", tot)
	}
}

// TestBudgetComparisonVersion: of two adopted versions and a younger
// draft only the highest adopted one is compared, and only its lines are
// read; a year with only a draft or without a budget has none (AK 3, 7).
func TestBudgetComparisonVersion(t *testing.T) {
	f := newOverviewFixture(t)
	ctx := context.Background()
	f.adopt(t, 2026, "2026-01-15", BodyBoard, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 10_000},
		{CategoryID: f.sport, Area: "ZB", Direction: DirIn, AmountCents: 900},
	})
	v2 := f.adopt(t, 2026, "2026-06-30", BodyMembersMeeting, []BudgetLineInput{
		{CategoryID: f.in, Area: "IDEELL", Direction: DirIn, AmountCents: 20_000},
	})
	draft, err := f.s.CreateBudget(ctx, 2026, "sub-kasse", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.SetBudgetLines(ctx, draft.ID, []BudgetLineInput{{CategoryID: f.out, Area: "VV", Direction: DirOut, AmountCents: 5}}, draft.LinesSHA256, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.s.CreateBudget(ctx, 2025, "sub-kasse", ""); err != nil {
		t.Fatal(err)
	}

	o, err := f.s.Overview(ctx, 2026)
	if err != nil {
		t.Fatal(err)
	}
	want := []BudgetCompareLine{{Area: "IDEELL", CategoryID: f.in, Key: "donations", NameDe: "Spenden", PlannedInCents: 20_000, DiffInCents: -20_000, PlannedIn: true}}
	if b := o.Budget; b == nil || b.BudgetID != v2.ID || b.Version != 2 || b.AdoptedOn != "2026-06-30" || b.AdoptedBody != BodyMembersMeeting ||
		!reflect.DeepEqual(b.Lines, want) || b.Totals.PlannedInCents != 20_000 || b.Totals.PlannedOutCents != 0 {
		t.Fatalf("%+v", b)
	}
	if o, err := f.s.Overview(ctx, 2025); err != nil || o.Budget != nil {
		t.Fatalf("draft only: %+v %v", o.Budget, err)
	}
	g := newOverviewFixture(t)
	if o, err := g.s.Overview(ctx, 2026); err != nil || o.Budget != nil {
		t.Fatalf("no budget: %+v %v", o.Budget, err)
	}
}

// TestBudgetComparisonOverflow: a difference beyond int64 is ErrOverflow,
// never a wrong result.
func TestBudgetComparisonOverflow(t *testing.T) {
	sums := func(in int64) YearSums {
		areas := make([]AreaSum, len(Areas))
		for i, a := range Areas {
			areas[i].Area = a
		}
		areas[0].InCents = in
		return YearSums{Areas: areas, Categories: []CategorySum{{Area: "IDEELL", CategoryID: "c", Key: "k", NameDe: "n", InCents: in}},
			Totals: Totals{InCents: in, SurplusCents: in}}
	}
	planned := []BudgetLine{{CategoryID: "c", Key: "k", NameDe: "n", Area: "IDEELL", Direction: DirIn, AmountCents: 1}}
	for _, tc := range []struct {
		name string
		in   int64
		err  bool
	}{
		{"in range", 5, false},
		{"below int64", math.MinInt64, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var b BudgetComparison
			err := b.compare(planned, sums(tc.in))
			if tc.err != errors.Is(err, ErrOverflow) || (!tc.err && err != nil) {
				t.Fatalf("%v", err)
			}
			if !tc.err && b.Totals.DiffInCents != tc.in-1 {
				t.Fatalf("%+v", b.Totals)
			}
		})
	}
}
