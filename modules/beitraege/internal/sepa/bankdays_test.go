package sepa

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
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

func TestEaster(t *testing.T) {
	for year, want := range map[int]string{2026: "2026-04-05", 2027: "2027-03-28", 2028: "2028-04-16", 2029: "2029-04-01", 2030: "2030-04-21",
		2038: "2038-04-25", 2285: "2285-03-22"} {
		if got := Easter(year).Format(time.DateOnly); got != want {
			t.Errorf("Easter %d: %s, want %s", year, got, want)
		}
	}
}

// TestBankDays: TARGET2 closing days 2026–2030.
func TestBankDays(t *testing.T) {
	closed := []string{
		// Good Friday and Easter Monday.
		"2026-04-03", "2026-04-06", "2027-03-26", "2027-03-29", "2028-04-14", "2028-04-17",
		"2029-03-30", "2029-04-02", "2030-04-19", "2030-04-22",
		// 1 May (2027 a Saturday anyway), Christmas, New Year.
		"2026-05-01", "2027-05-01", "2028-05-01", "2029-05-01", "2030-05-01",
		"2026-12-25", "2026-12-26", "2027-12-25", "2027-12-26", "2028-12-25", "2028-12-26",
		"2029-12-25", "2029-12-26", "2030-12-25", "2030-12-26",
		"2026-01-01", "2027-01-01", "2028-01-01", "2029-01-01", "2030-01-01",
		// Weekends.
		"2026-11-28", "2026-11-29", "2028-12-24",
	}
	open := []string{
		// Christmas Eve and New Year's Eve on weekdays, Maundy Thursday,
		// the Tuesday after Easter, Whit Monday, 3 October.
		"2026-12-24", "2027-12-24", "2029-12-24", "2030-12-24",
		"2026-12-31", "2027-12-31", "2029-12-31", "2030-12-31",
		"2026-04-02", "2026-04-07", "2027-03-25", "2027-03-30", "2026-05-25", "2026-10-02", "2028-10-03",
		"2028-05-02", "2026-11-23",
	}
	for _, d := range closed {
		if IsBankDay(day(d)) {
			t.Errorf("%s should be closed", d)
		}
	}
	for _, d := range open {
		if !IsBankDay(day(d)) {
			t.Errorf("%s should be open", d)
		}
	}
}

func TestEarliestCollection(t *testing.T) {
	for _, tc := range []struct {
		today string
		lead  int
		want  string
	}{
		{"2026-11-23", 1, "2026-11-24"},
		{"2026-11-23", 2, "2026-11-25"},
		{"2026-11-27", 2, "2026-12-01"}, // Friday, over the weekend
		{"2026-11-22", 1, "2026-11-23"}, // from a Sunday
		{"2027-03-24", 2, "2027-03-30"}, // over Easter
		{"2027-03-25", 1, "2027-03-30"},
		{"2029-12-28", 2, "2030-01-02"}, // over the turn of the year
		{"2029-12-31", 1, "2030-01-02"},
		{"2026-12-31", 1, "2027-01-04"},
		{"2026-12-23", 2, "2026-12-28"}, // over Christmas
		{"2026-11-23", 10, "2026-12-07"},
	} {
		if got := EarliestCollection(day(tc.today), tc.lead).Format(time.DateOnly); got != tc.want {
			t.Errorf("EarliestCollection(%s, %d) = %s, want %s", tc.today, tc.lead, got, tc.want)
		}
	}
}

// TestClosingDaysOnlyHere: only bankdays.go knows the closing days; a
// change of the TARGET2 calendar is one place.
func TestClosingDaysOnlyHere(t *testing.T) {
	pattern := regexp.MustCompile(`(?i)easter|ostern|karfreitag|good ?friday|time\.(saturday|sunday|january|may|december)\b|"(12-2[56]|01-01|05-01)"`)
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if filepath.ToSlash(path) == "../../internal/sepa/bankdays.go" {
			return nil
		}
		body, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if loc := pattern.FindIndex(body); loc != nil {
			t.Errorf("%s names a closing day: %q", path, body[loc[0]:loc[1]])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
