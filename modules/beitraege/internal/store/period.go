package store

import (
	"fmt"
	"regexp"
	"strconv"
	"time"
)

// monthsOf is the length of each period kind in months.
var monthsOf = map[string]int{"YEAR": 12, "HALF": 6, "QUARTER": 3, "MONTH": 1}

// periodKinds are the kinds from long to short.
var periodKinds = []string{"YEAR", "HALF", "QUARTER", "MONTH"}

var periodPattern = regexp.MustCompile(`^([0-9]{4})(?:-H([12])|-Q([1-4])|-(0[1-9]|1[0-2]))?$`)

// Period is a calendar year, half, quarter or month: 2027, 2027-H1,
// 2027-Q2 or 2027-03.
type Period struct {
	Kind string
	// Start is the first day, at midnight UTC.
	Start time.Time
}

// ParsePeriod reads a period in one of its four forms.
func ParsePeriod(s string) (Period, error) {
	m := periodPattern.FindStringSubmatch(s)
	if m == nil {
		return Period{}, invalid("period")
	}
	year, _ := strconv.Atoi(m[1])
	if year < 1900 {
		return Period{}, invalid("period")
	}
	kind, month := "YEAR", 1
	switch {
	case m[2] != "":
		n, _ := strconv.Atoi(m[2])
		kind, month = "HALF", 1+(n-1)*6
	case m[3] != "":
		n, _ := strconv.Atoi(m[3])
		kind, month = "QUARTER", 1+(n-1)*3
	case m[4] != "":
		month, _ = strconv.Atoi(m[4])
		kind = "MONTH"
	}
	return Period{Kind: kind, Start: time.Date(year, time.Month(month), 1, 0, 0, 0, 0, time.UTC)}, nil
}

// Months is the length of the period in months.
func (p Period) Months() int { return monthsOf[p.Kind] }

// End is the last day of the period.
func (p Period) End() time.Time { return p.Start.AddDate(0, p.Months(), -1) }

// String is the form ParsePeriod reads.
func (p Period) String() string {
	y, m := p.Start.Year(), int(p.Start.Month())
	switch p.Kind {
	case "HALF":
		return fmt.Sprintf("%04d-H%d", y, (m-1)/6+1)
	case "QUARTER":
		return fmt.Sprintf("%04d-Q%d", y, (m-1)/3+1)
	case "MONTH":
		return fmt.Sprintf("%04d-%02d", y, m)
	}
	return fmt.Sprintf("%04d", y)
}

// Sub returns the periods of kind that lie wholly in p, in order; none
// if kind is longer than p.
func (p Period) Sub(kind string) []Period {
	step := monthsOf[kind]
	if step == 0 || step > p.Months() {
		return nil
	}
	var out []Period
	for i := 0; i < p.Months(); i += step {
		out = append(out, Period{Kind: kind, Start: p.Start.AddDate(0, i, 0)})
	}
	return out
}

// overlaps reports whether [from, to] (to zero: open) has a day in p.
func (p Period) overlaps(from, to time.Time) bool {
	return !from.After(p.End()) && (to.IsZero() || !to.Before(p.Start))
}
