// Package sepa writes the file of a SEPA direct debit collection
// (pain.008.001.08) and the rules around it: TARGET2 business days,
// the basic Latin character set and deterministic message IDs. It has
// pure functions only and uses only the standard library.
package sepa

import "time"

// IsBankDay reports whether the day d is a TARGET2 business day. This is
// the only place that knows the closing days: Saturday, Sunday, New
// Year's Day, Good Friday, Easter Monday, 1 May, 25 and 26 December. A
// new calendar of the ECB comes with an update of this function.
func IsBankDay(d time.Time) bool {
	switch d.Weekday() {
	case time.Saturday, time.Sunday:
		return false
	}
	y, m, day := d.Date()
	switch {
	case m == time.January && day == 1, m == time.May && day == 1,
		m == time.December && (day == 25 || day == 26):
		return false
	}
	easter := Easter(y)
	date := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	return !date.Equal(easter.AddDate(0, 0, -2)) && !date.Equal(easter.AddDate(0, 0, 1))
}

// Easter returns Easter Sunday of year in the Gregorian calendar
// (anonymous Gregorian algorithm), at midnight UTC.
func Easter(year int) time.Time {
	a := year % 19
	b, c := year/100, year%100
	d, e := b/4, b%4
	f := (b + 8) / 25
	g := (b - f + 1) / 3
	h := (19*a + b - d - g + 15) % 30
	i, k := c/4, c%4
	l := (32 + 2*e + 2*i - h - k) % 7
	m := (a + 11*h + 22*l) / 451
	month := (h + l - 7*m + 114) / 31
	day := (h+l-7*m+114)%31 + 1
	return time.Date(year, time.Month(month), day, 0, 0, 0, 0, time.UTC)
}

// EarliestCollection is the first day a collection may be due when it is
// created today: leadDays TARGET2 business days after today, the day
// itself a business day. today is a date at midnight UTC.
func EarliestCollection(today time.Time, leadDays int) time.Time {
	d := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.UTC)
	for n := 0; n < leadDays || !IsBankDay(d); {
		d = d.AddDate(0, 0, 1)
		if IsBankDay(d) {
			n++
		}
	}
	return d
}
