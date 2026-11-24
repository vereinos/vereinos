package exemption

import (
	"errors"
	"testing"
	"time"
)

func day(s string) time.Time {
	d, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return d
}

func notice(id, kind, issued string) Notice {
	return Notice{ID: id, Kind: kind, IssuedOn: day(issued), CreatedAt: day("2020-01-01")}
}

func TestAddMonths(t *testing.T) {
	for _, tc := range []struct {
		from string
		n    int
		want string
	}{
		{"2021-03-15", 60, "2026-03-15"},
		{"2024-02-29", 60, "2029-02-28"},
		{"2024-02-29", 48, "2028-02-29"},
		{"2026-08-31", -6, "2026-02-28"},
		{"2028-08-31", -6, "2028-02-29"},
		{"2026-12-31", -6, "2026-06-30"},
		{"2026-03-31", -1, "2026-02-28"},
		{"2026-01-31", 1, "2026-02-28"},
		{"2026-07-15", -6, "2026-01-15"},
		{"2026-05-31", -6, "2025-11-30"},
	} {
		if got := AddMonths(day(tc.from), tc.n).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s %+d: %s, want %s", tc.from, tc.n, got, tc.want)
		}
	}
}

// TestStatus covers R3-a to R3-e, each with the day before, the day itself
// and the day after.
func TestStatus(t *testing.T) {
	f2021 := notice("f-2021", Freistellung, "2021-03-15")
	leap := notice("f-leap", AnlageKSt, "2024-02-29")
	g2023 := notice("g-2023", Feststellung60a, "2023-05-10")
	g2024 := notice("g-2024", Feststellung60a, "2024-01-02")
	old := notice("f-old", Freistellung, "2019-06-01")
	sameDayA := Notice{ID: "z-first", Kind: Freistellung, IssuedOn: day("2022-04-01"), CreatedAt: day("2022-04-05")}
	sameDayB := Notice{ID: "a-second", Kind: AnlageKSt, IssuedOn: day("2022-04-01"), CreatedAt: day("2022-04-06")}
	for _, tc := range []struct {
		name               string
		list               []Notice
		today              string
		state, until, warn string
		basis              string
	}{
		// R3-a: five years to the calendar day.
		{"a: before warning", []Notice{f2021}, "2025-09-14", OK, "2026-03-15", "2025-09-15", "f-2021"},
		{"a: warning starts", []Notice{f2021}, "2025-09-15", Expiring, "2026-03-15", "2025-09-15", "f-2021"},
		{"a: day before end", []Notice{f2021}, "2026-03-14", Expiring, "2026-03-15", "2025-09-15", "f-2021"},
		{"a: last day", []Notice{f2021}, "2026-03-15", Expiring, "2026-03-15", "2025-09-15", "f-2021"},
		{"a: day after", []Notice{f2021}, "2026-03-16", Expired, "2026-03-15", "2025-09-15", "f-2021"},
		// R3-a: only the newest counts, also when an older one is listed
		// later; on the same day the one entered later.
		{"a: several", []Notice{f2021, old}, "2026-03-16", Expired, "2026-03-15", "2025-09-15", "f-2021"},
		{"a: newer first", []Notice{old, f2021, leap}, "2026-03-16", OK, "2029-02-28", "2028-08-28", "f-leap"},
		{"a: same day", []Notice{sameDayB, sameDayA}, "2026-01-01", OK, "2027-04-01", "2026-10-01", "a-second"},
		// R3-b: 29 February.
		{"b: leap last day", []Notice{leap}, "2029-02-28", Expiring, "2029-02-28", "2028-08-28", "f-leap"},
		{"b: leap day after", []Notice{leap}, "2029-03-01", Expired, "2029-02-28", "2028-08-28", "f-leap"},
		{"b: leap before warning", []Notice{leap}, "2028-08-27", OK, "2029-02-28", "2028-08-28", "f-leap"},
		// R3-e: a last day on the 31st warns from the end of a shorter
		// month (2026-08-31 - 6 months = 2026-02-28).
		{"e: warning at month end, day before", []Notice{notice("f-aug", Freistellung, "2021-08-31")}, "2026-02-27", OK, "2026-08-31", "2026-02-28", "f-aug"},
		{"e: warning at month end", []Notice{notice("f-aug", Freistellung, "2021-08-31")}, "2026-02-28", Expiring, "2026-08-31", "2026-02-28", "f-aug"},
		{"e: warning at month end, day after", []Notice{notice("f-aug", Freistellung, "2021-08-31")}, "2026-03-01", Expiring, "2026-08-31", "2026-02-28", "f-aug"},
		// R3-c: only a Feststellung, until December 31st of the third year.
		{"c: before warning", []Notice{g2023}, "2026-06-29", OK, "2026-12-31", "2026-06-30", "g-2023"},
		{"c: warning", []Notice{g2023}, "2026-06-30", Expiring, "2026-12-31", "2026-06-30", "g-2023"},
		{"c: last day", []Notice{g2023}, "2026-12-31", Expiring, "2026-12-31", "2026-06-30", "g-2023"},
		{"c: day after", []Notice{g2023}, "2027-01-01", Expired, "2026-12-31", "2026-06-30", "g-2023"},
		{"c: newest Feststellung", []Notice{g2024, g2023}, "2027-01-01", OK, "2027-12-31", "2027-06-30", "g-2024"},
		// R3-c/d: beside a Freistellung a Feststellung never counts, even a
		// younger one after the Freistellung has expired.
		{"d: Freistellung wins", []Notice{g2024, f2021}, "2026-03-15", Expiring, "2026-03-15", "2025-09-15", "f-2021"},
		{"d: no revival", []Notice{g2024, f2021}, "2026-03-16", Expired, "2026-03-15", "2025-09-15", "f-2021"},
		{"d: old Freistellung, young Feststellung", []Notice{old, g2023}, "2025-01-01", Expired, "2024-06-01", "2023-12-01", "f-old"},
		// R3-e: without a notice.
		{"e: missing", nil, "2026-01-01", Missing, "", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Status(tc.list, day(tc.today))
			got := [4]string{r.State, date(r.ValidUntil), date(r.WarnFrom), r.BasisID}
			want := [4]string{tc.state, tc.until, tc.warn, tc.basis}
			if got != want {
				t.Fatalf("%v, want %v", got, want)
			}
			err := Allow(tc.list, day(tc.today))
			if blocked := tc.state == Expired || tc.state == Missing; blocked != errors.Is(err, ErrExemptionExpired) || (!blocked && err != nil) {
				t.Fatalf("Allow: %v", err)
			}
		})
	}
}

func date(d time.Time) string {
	if d.IsZero() {
		return ""
	}
	return d.Format(time.DateOnly)
}

func TestValidUntil(t *testing.T) {
	if _, _, ok := ValidUntil(nil); ok {
		t.Fatal("ok without notice")
	}
	until, id, ok := ValidUntil([]Notice{notice("x", Freistellung, "2021-03-15")})
	if !ok || id != "x" || date(until) != "2026-03-15" {
		t.Fatalf("%v %s %v", until, id, ok)
	}
}

// TestToday: R3-f, today is the day in Europe/Berlin.
func TestToday(t *testing.T) {
	for _, tc := range []struct {
		now  string
		want string
	}{
		{"2026-03-15T22:59:59Z", "2026-03-15"},
		{"2026-03-15T23:00:00Z", "2026-03-16"},
		{"2026-07-15T21:59:59Z", "2026-07-15"},
		{"2026-07-15T22:00:00Z", "2026-07-16"},
		// New year in Berlin.
		{"2025-12-31T22:59:59Z", "2025-12-31"},
		{"2025-12-31T23:00:00Z", "2026-01-01"},
		// Clocks change: summer time starts 2026-03-29, ends 2026-10-25.
		{"2026-03-28T22:59:59Z", "2026-03-28"},
		{"2026-03-28T23:00:00Z", "2026-03-29"},
		{"2026-03-29T21:59:59Z", "2026-03-29"},
		{"2026-03-29T22:00:00Z", "2026-03-30"},
		{"2026-10-24T21:59:59Z", "2026-10-24"},
		{"2026-10-24T22:00:00Z", "2026-10-25"},
		{"2026-10-25T22:59:59Z", "2026-10-25"},
		{"2026-10-25T23:00:00Z", "2026-10-26"},
	} {
		now, _ := time.Parse(time.RFC3339, tc.now)
		if got := date(Today(now)); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.now, got, tc.want)
		}
	}
}
