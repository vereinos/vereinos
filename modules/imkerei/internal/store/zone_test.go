package store

import (
	"context"
	"slices"
	"testing"
	"time"
)

func inspectionIDs(list []Inspection) []string {
	out := make([]string, 0, len(list))
	for _, in := range list {
		out = append(out, in.ID)
	}
	return out
}

// TestDayInClubZone: at 00:30 summer time on 15 July (22:30 UTC on 14
// July) the inspection planned for 14 July is overdue and the one for 15
// July is due today in Berlin; in UTC it is still 14 July.
func TestDayInClubZone(t *testing.T) {
	ctx := context.Background()
	for _, tc := range []struct {
		name            string
		loc             *time.Location
		yesterdayStatus string
		dueToday        func(yesterday, today string) []string
	}{
		{"Berlin", berlin(t), InspectionOverdue, func(_, today string) []string { return []string{today} }},
		{"UTC", time.UTC, InspectionScheduled, func(yesterday, _ string) []string { return []string{yesterday} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newShareFixtureIn(t, tc.loc)
			*f.now = time.Date(2026, 7, 14, 22, 30, 0, 0, time.UTC)
			plan := func(d int) string {
				t.Helper()
				in, err := f.s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: time.Date(2026, 7, d, 12, 0, 0, 0, tc.loc),
					IsAllDay: true, Status: InspectionScheduled})
				if err != nil {
					t.Fatal(err)
				}
				return in.ID
			}
			yesterday, today := plan(14), plan(15)
			got, err := f.s.Inspection(ctx, f.owner, yesterday)
			if err != nil || got.Status != tc.yesterdayStatus {
				t.Errorf("14 July: %q, %v; want %q", got.Status, err, tc.yesterdayStatus)
			}
			due, err := f.s.Inspections(ctx, f.owner, InspectionFilter{Due: DueToday})
			if want := tc.dueToday(yesterday, today); err != nil || !slices.Equal(inspectionIDs(due), want) {
				t.Errorf("due today: %v, %v; want %v", inspectionIDs(due), err, want)
			}
		})
	}
}

// TestStartOfDayDST: the days of the change to and from summer time have
// 23 and 25 hours; an inspection at 23:30 belongs to the day, one at 00:30
// of the next day does not.
func TestStartOfDayDST(t *testing.T) {
	ctx := context.Background()
	loc := berlin(t)
	for _, tc := range []struct {
		name        string
		now         time.Time
		start, next string
		in, out     time.Time
	}{
		{"25 hours", time.Date(2026, 10, 25, 12, 0, 0, 0, loc), "2026-10-24T22:00:00.000Z", "2026-10-25T23:00:00.000Z",
			time.Date(2026, 10, 25, 23, 30, 0, 0, loc), time.Date(2026, 10, 26, 0, 30, 0, 0, loc)},
		{"23 hours", time.Date(2027, 3, 28, 12, 0, 0, 0, loc), "2027-03-27T23:00:00.000Z", "2027-03-28T22:00:00.000Z",
			time.Date(2027, 3, 28, 23, 30, 0, 0, loc), time.Date(2027, 3, 29, 0, 30, 0, 0, loc)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, at := range []time.Time{tc.now, tc.in, time.Date(tc.now.Year(), tc.now.Month(), tc.now.Day(), 0, 0, 0, 0, loc)} {
				day := startOfDay(at, loc)
				if got := FormatTime(day); got != tc.start {
					t.Errorf("startOfDay(%v) = %s, want %s", at, got, tc.start)
				}
				if got := FormatTime(day.AddDate(0, 0, 1)); got != tc.next {
					t.Errorf("next day of %v = %s, want %s", at, got, tc.next)
				}
			}

			f := newShareFixtureIn(t, loc)
			*f.now = tc.now.Add(-time.Hour)
			var created []string
			for _, d := range []time.Time{tc.in, tc.out} {
				in, err := f.s.CreateInspection(ctx, f.owner, Inspection{HiveID: f.hive.ID, Date: d, Status: InspectionScheduled})
				if err != nil {
					t.Fatal(err)
				}
				created = append(created, in.ID)
			}
			want := created[:1]
			due, err := f.s.Inspections(ctx, f.owner, InspectionFilter{Due: DueToday})
			if err != nil || !slices.Equal(inspectionIDs(due), want) {
				t.Errorf("due today: %v, %v; want %v", inspectionIDs(due), err, want)
			}
		})
	}
}

// TestRoundInClubZone: at 00:30 local time the round knows the inspection
// planned for today and the one done after midnight; one done before
// midnight is the last inspection.
func TestRoundInClubZone(t *testing.T) {
	ctx := context.Background()
	loc := berlin(t)
	f := newShareFixtureIn(t, loc)
	*f.now = time.Date(2026, 7, 15, 0, 30, 0, 0, loc)
	create := func(hive string, d time.Time, status string) string {
		t.Helper()
		in, err := f.s.CreateInspection(ctx, f.owner, Inspection{HiveID: hive, Date: d, Status: status})
		if err != nil {
			t.Fatal(err)
		}
		return in.ID
	}
	other, err := f.s.CreateHive(ctx, f.owner, Hive{ApiaryID: f.a.ID, Name: "Volk 2"})
	if err != nil {
		t.Fatal(err)
	}
	open := create(f.hive.ID, time.Date(2026, 7, 15, 12, 0, 0, 0, loc), InspectionScheduled)
	done := create(f.hive.ID, time.Date(2026, 7, 15, 0, 10, 0, 0, loc), InspectionCompleted)
	create(other.ID, time.Date(2026, 7, 14, 23, 50, 0, 0, loc), InspectionCompleted)

	r, err := f.s.Round(ctx, f.owner, f.a.ID)
	if err != nil || len(r.Hives) != 2 {
		t.Fatalf("round: %+v, %v", r, err)
	}
	byID := map[string]RoundHive{}
	for _, h := range r.Hives {
		byID[h.ID] = h
	}
	h := byID[f.hive.ID]
	if h.OpenInspection == nil || *h.OpenInspection != open || h.DoneInspection == nil || *h.DoneInspection != done {
		t.Errorf("hive with today's inspections: open %v, done %v; want %s, %s", h.OpenInspection, h.DoneInspection, open, done)
	}
	if h.Last != nil {
		t.Errorf("hive with today's inspections: last %+v", h.Last)
	}
	o := byID[other.ID]
	if o.DoneInspection != nil || o.OpenInspection != nil {
		t.Errorf("hive done before midnight: open %v, done %v", o.OpenInspection, o.DoneInspection)
	}
	if want := time.Date(2026, 7, 14, 23, 50, 0, 0, loc); o.Last == nil || !o.Last.Date.Equal(want) {
		t.Errorf("hive done before midnight: last %+v, want %v", o.Last, want)
	}
}
