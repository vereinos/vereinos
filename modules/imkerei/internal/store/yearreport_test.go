package store

import (
	"context"
	"math"
	"path/filepath"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// yearFixture is a keeper with apiaries Garten (A) and Heide (B) and two
// hives at A:
//   - H1, installed 2025-04-01: harvests at A on 2026-07-31 (10 kg) and
//     2026-08-01 (5 kg), feedings in August and September 2026 (2 kg and
//     500 g of fondant, 2 l of syrup 3:2, 1 l of something unknown),
//     treatments on 2026-12-31 and 2027-01-01, completed inspections on
//     2026-07-31 and 2026-08-01, moved to B on 2026-12-15;
//   - H2, installed 2026-03-01, DEAD on 2027-02-10.
type yearFixture struct {
	s      *Store
	owner  Actor
	a, b   Apiary
	h1, h2 Hive
}

func at(y int, m time.Month, d int) time.Time { return time.Date(y, m, d, 10, 0, 0, 0, time.UTC) }

func newYearFixture(t *testing.T) yearFixture {
	t.Helper()
	ctx := context.Background()
	now := at(2027, 11, 15)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	f := yearFixture{s: s, owner: Owner("o")}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	f.a, err = s.CreateApiary(ctx, f.owner, Apiary{Name: "Garten"})
	must(err)
	f.b, err = s.CreateApiary(ctx, f.owner, Apiary{Name: "Heide"})
	must(err)
	f.h1, err = s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "H1", InstallationDate: ref(at(2025, 4, 1))})
	must(err)
	f.h2, err = s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "H2", InstallationDate: ref(at(2026, 3, 1))})
	must(err)
	// Another keeper's hive never counts.
	other, err := s.CreateApiary(ctx, Owner("x"), Apiary{Name: "Wald"})
	must(err)
	foreign, err := s.CreateHive(ctx, Owner("x"), Hive{ApiaryID: other.ID, Name: "Fremd"})
	must(err)
	_, err = s.CreateInspection(ctx, Owner("x"), Inspection{HiveID: foreign.ID, Date: at(2026, 9, 1)})
	must(err)

	for _, hv := range []struct {
		date time.Time
		kg   float64
	}{{at(2026, 7, 31), 10}, {at(2026, 8, 1), 5}} {
		h, err := s.CreateHarvest(ctx, f.owner, HarvestInput{ApiaryID: f.a.ID, Date: hv.date, Hives: []HarvestHiveInput{{HiveID: f.h1.ID, FramesTaken: 4}}})
		must(err)
		_, err = s.SetHarvestWeight(ctx, f.owner, h.ID, hv.kg, "kg")
		must(err)
		_, err = s.FinalizeHarvest(ctx, f.owner, h.ID)
		must(err)
	}
	// An unfinished harvest does not count.
	_, err = s.CreateHarvest(ctx, f.owner, HarvestInput{ApiaryID: f.a.ID, Date: at(2026, 9, 1), Hives: []HarvestHiveInput{{HiveID: f.h2.ID, FramesTaken: 2}}})
	must(err)
	for _, fd := range []struct {
		date       time.Time
		feed, unit string
		amount     float64
	}{
		{date: at(2026, 8, 10), feed: "Fondant", unit: "kg", amount: 2},
		{date: at(2026, 9, 1), feed: "Fondant", unit: "g", amount: 500},
		{date: at(2026, 9, 10), feed: "Syrup 3:2", unit: "l", amount: 2},
		{date: at(2026, 9, 15), feed: "Etwas", unit: "l", amount: 1},
	} {
		_, err := s.CreateAction(ctx, f.owner, Action{HiveID: f.h1.ID, Type: ActionFeeding, Date: fd.date,
			Feeding: &Feeding{FeedType: fd.feed, Amount: fd.amount, Unit: fd.unit}})
		must(err)
	}
	for _, d := range []time.Time{at(2026, 12, 31), at(2027, 1, 1)} {
		_, err := s.CreateAction(ctx, f.owner, Action{HiveID: f.h1.ID, Type: ActionTreatment, Date: d,
			Treatment: &Treatment{Product: "Oxalsäure", Quantity: ref(20.0), Unit: "ml"}})
		must(err)
	}
	for _, d := range []time.Time{at(2026, 7, 31), at(2026, 8, 1)} {
		_, err := s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.h1.ID, Date: d})
		must(err)
	}
	_, err = s.MoveHives(ctx, f.owner, []string{f.h1.ID}, f.b.ID, at(2026, 12, 15), nil)
	must(err)
	_, err = s.CreateAction(ctx, f.owner, Action{HiveID: f.h2.ID, Type: ActionStatusChange, Date: at(2027, 2, 10),
		StatusChange: &StatusChange{To: StatusDead}})
	must(err)
	return f
}

func TestYearReport(t *testing.T) {
	ctx := context.Background()
	f := newYearFixture(t)
	loc := f.s.Location()
	const feedKg = 2 + 0.5 + 2*1.31
	type counts map[string]int
	for _, tc := range []struct {
		name   string
		basis  string
		year   int
		cutoff time.Time
		from   time.Time
		total  YearFigures
		honey  map[string]float64
		active counts
		hives  int
	}{
		{
			name: "bee year 2026", basis: BasisBeeYear, year: 2026, from: time.Date(2026, 8, 1, 0, 0, 0, 0, loc),
			total: YearFigures{HoneyKg: 5, FeedKg: feedKg, FeedUnweighed: 1, Treatments: 2, Inspections: 1, Wintered: 2, Overwintered: 1,
				Losses: 1, Active: 1},
			honey: map[string]float64{"Garten": 5}, active: counts{"Garten": 1}, hives: 2,
		},
		{
			name: "bee year 2025", basis: BasisBeeYear, year: 2025, from: time.Date(2025, 8, 1, 0, 0, 0, 0, loc),
			total: YearFigures{HoneyKg: 10, Inspections: 1, Wintered: 1, Overwintered: 2},
			honey: map[string]float64{"Garten": 10}, active: counts{}, hives: 2,
		},
		{
			name: "calendar year 2026", basis: BasisCalendar, year: 2026, from: time.Date(2026, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{HoneyKg: 15, FeedKg: feedKg, FeedUnweighed: 1, Treatments: 1, Inspections: 2, Wintered: 1, Overwintered: 2,
				Active: 1},
			honey: map[string]float64{"Garten": 15}, active: counts{"Garten": 1}, hives: 2,
		},
		{
			name: "calendar year 2027", basis: BasisCalendar, year: 2027, from: time.Date(2027, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{Treatments: 1, Wintered: 2, Overwintered: 1, Losses: 1, Active: 2},
			honey: map[string]float64{}, active: counts{"Garten": 1, "Heide": 1}, hives: 2,
		},
		{
			name: "day before the move", basis: BasisCalendar, year: 2026, cutoff: time.Date(2026, 12, 14, 0, 0, 0, 0, loc),
			from:  time.Date(2026, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{HoneyKg: 15, FeedKg: feedKg, FeedUnweighed: 1, Treatments: 1, Inspections: 2, Wintered: 1, Overwintered: 2, Active: 2},
			honey: map[string]float64{"Garten": 15}, active: counts{"Garten": 2}, hives: 2,
		},
		{
			name: "day of the move", basis: BasisCalendar, year: 2026, cutoff: time.Date(2026, 12, 15, 0, 0, 0, 0, loc),
			from:  time.Date(2026, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{HoneyKg: 15, FeedKg: feedKg, FeedUnweighed: 1, Treatments: 1, Inspections: 2, Wintered: 1, Overwintered: 2, Active: 2},
			honey: map[string]float64{"Garten": 15}, active: counts{"Garten": 1, "Heide": 1}, hives: 2,
		},
		{
			name: "day before the loss", basis: BasisCalendar, year: 2027, cutoff: time.Date(2027, 2, 9, 0, 0, 0, 0, loc),
			from:  time.Date(2027, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{Treatments: 1, Wintered: 2, Overwintered: 1, Losses: 1, Active: 2},
			honey: map[string]float64{}, active: counts{"Garten": 1, "Heide": 1}, hives: 2,
		},
		{
			name: "day of the loss", basis: BasisCalendar, year: 2027, cutoff: time.Date(2027, 2, 10, 0, 0, 0, 0, loc),
			from:  time.Date(2027, 1, 1, 0, 0, 0, 0, loc),
			total: YearFigures{Treatments: 1, Wintered: 2, Overwintered: 1, Losses: 1, Active: 1},
			honey: map[string]float64{}, active: counts{"Heide": 1}, hives: 2,
		},
		{
			name: "before the hives", basis: BasisCalendar, year: 2024, from: time.Date(2024, 1, 1, 0, 0, 0, 0, loc),
			honey: map[string]float64{}, active: counts{}, hives: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, err := NewYearPeriod(tc.basis, tc.year, tc.cutoff, loc)
			if err != nil {
				t.Fatal(err)
			}
			if !p.From.Equal(tc.from) || !p.To.Equal(tc.from.AddDate(1, 0, -1)) {
				t.Errorf("period %v to %v", p.From, p.To)
			}
			r, err := f.s.YearReport(ctx, f.owner, p)
			if err != nil {
				t.Fatal(err)
			}
			got := r.Total
			if math.Abs(got.FeedKg-tc.total.FeedKg) < 1e-9 {
				got.FeedKg = tc.total.FeedKg
			}
			if got != tc.total {
				t.Errorf("total\n got %+v\nwant %+v", got, tc.total)
			}
			if len(r.Hives) != tc.hives {
				t.Errorf("hives: %+v", r.Hives)
			}
			var sum YearFigures
			for _, h := range r.Hives {
				sum.add(h.YearFigures)
			}
			if sum != r.Total {
				t.Errorf("hives add up to %+v, total %+v", sum, r.Total)
			}
			honey := map[string]float64{}
			for _, a := range r.HoneyByApiary {
				honey[a.Name] = a.Kg
			}
			if len(honey) != len(tc.honey) {
				t.Errorf("honey by apiary %v, want %v", honey, tc.honey)
			}
			for k, v := range tc.honey {
				if honey[k] != v {
					t.Errorf("honey by apiary %v, want %v", honey, tc.honey)
				}
			}
			active := counts{}
			for _, a := range r.ActiveByApiary {
				active[a.Name] = a.Count
			}
			if len(active) != len(tc.active) {
				t.Errorf("active by apiary %v, want %v", active, tc.active)
			}
			for k, v := range tc.active {
				if active[k] != v {
					t.Errorf("active by apiary %v, want %v", active, tc.active)
				}
			}
		})
	}
}

// TestYearReportWithoutHistory: without status changes and moves the
// status and apiary of today count from the installation date, else from
// creation.
func TestYearReportWithoutHistory(t *testing.T) {
	ctx := context.Background()
	now := at(2026, 6, 1)
	s, err := Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), Options{Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	owner := Owner("o")
	a, err := s.CreateApiary(ctx, owner, Apiary{Name: "Garten"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateHive(ctx, owner, Hive{ApiaryID: a.ID, Name: "Ohne Datum"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateHive(ctx, owner, Hive{ApiaryID: a.ID, Name: "Alt", InstallationDate: ref(at(2024, 5, 1))}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateHive(ctx, owner, Hive{ApiaryID: a.ID, Name: "Verkauft", Status: StatusSold, InstallationDate: ref(at(2024, 5, 1))}); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		cutoff time.Time
		want   int
	}{{at(2026, 5, 31), 1}, {at(2026, 6, 1), 2}} {
		p, err := NewYearPeriod(BasisCalendar, 2026, tc.cutoff, s.Location())
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.YearReport(ctx, owner, p)
		if err != nil {
			t.Fatal(err)
		}
		if r.Total.Active != tc.want || len(r.Hives) != 2 {
			t.Errorf("cutoff %v: active %d, want %d; hives %+v", tc.cutoff, r.Total.Active, tc.want, r.Hives)
		}
	}
}

func TestNewYearPeriod(t *testing.T) {
	loc, err := time.LoadLocation(DefaultZone)
	if err != nil {
		t.Fatal(err)
	}
	d := func(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, loc) }
	for _, tc := range []struct {
		basis                          string
		from, to, winterFrom, winterTo time.Time
	}{
		{BasisCalendar, d(2026, 1, 1), d(2026, 12, 31), d(2025, 11, 1), d(2026, 5, 1)},
		{BasisBeeYear, d(2026, 8, 1), d(2027, 7, 31), d(2026, 11, 1), d(2027, 5, 1)},
	} {
		p, err := NewYearPeriod(tc.basis, 2026, time.Time{}, loc)
		if err != nil {
			t.Fatal(err)
		}
		if !p.From.Equal(tc.from) || !p.To.Equal(tc.to) || !p.WinterStart.Equal(tc.winterFrom) || !p.WinterEnd.Equal(tc.winterTo) ||
			!p.Cutoff.Equal(d(2026, 1, 1)) {
			t.Errorf("%s: %+v", tc.basis, p)
		}
	}
	if _, err := NewYearPeriod("week", 2026, time.Time{}, loc); err == nil {
		t.Error("unknown basis accepted")
	}
}
