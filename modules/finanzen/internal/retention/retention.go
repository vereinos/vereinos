// Package retention holds every retention period of the module
// (docs/konzept-finanzen.md, sections 4 and 7; Prüfpunkt R1-f in
// docs/datenschutz/finanzen.md). The store, the later purge run (F1b-ii)
// and /vos/records read the periods from here; a change after the review
// is one constant. Days are time.Time at midnight UTC; a retain_until day
// is inclusive (Expired). "Today" is the day in Europe/Berlin (Today).
package retention

import (
	"time"
	_ "time/tzdata" // Europe/Berlin without the zone files of the host
)

const (
	// RecordYears: entries with their lines, cash counts, the closing of
	// a year, the audit note and the budget (F5-i, every version) are
	// kept until December 31st of their fiscal year plus this many years
	// (decision E4, R1-f).
	RecordYears = 10
	// AuditYears: a row of audit_log is kept from the day of its entry
	// this many years, to the day.
	AuditYears = 10
	// BankFieldsDays: the fields of a bank statement line (counterparty,
	// purpose) are cleared this many days after the line was settled
	// (booked or ignored) ...
	BankFieldsDays = 90
	// BankFieldsMonths: ... but at the latest this many months after the
	// import, to the day.
	BankFieldsMonths = 12
	// ApprovalYears: an approval (four eyes) is kept from the day it was
	// requested this many years, to the day.
	ApprovalYears = 1
	// ApprovalDays: an approval expires this many days after it was
	// requested, unless another account confirmed it (F4d).
	ApprovalDays = 7
	// IgnoredYears: an entry of the ledger inbox that was ignored is kept
	// from the day of that decision this many years, to the day.
	IgnoredYears = 1
	// ReopenYears: a request to reopen a fiscal year that did not take
	// effect (declined, withdrawn, expired) is kept from the day of that
	// decision this many years, to the day; a confirmed one as long as
	// the closing (RecordRetainUntil, R4-v).
	ReopenYears = 1
	// ReopenDays: a request to reopen expires this many days after it was
	// made, unless another account confirmed it (R4-q).
	ReopenDays = 7
	// DraftDays: a draft of a bank account is kept this many days after
	// the day it was saved; a draft of a cash box only until the end of
	// that day.
	DraftDays = 10
	// LateCashDays, LateBankDays: an entry booked more than this many
	// days after its day (by the day it was written, Europe/Berlin) is
	// late (Nachbuchung): cash at once, bank within ten days (GoBD
	// Rz. 47 ff., Prüfpunkt R4-g).
	LateCashDays = 1
	LateBankDays = 10
)

// Zone is the time zone of "today".
const Zone = "Europe/Berlin"

var berlin = mustZone()

func mustZone() *time.Location {
	loc, err := time.LoadLocation(Zone)
	if err != nil {
		panic("retention: " + err.Error()) // time/tzdata is linked in
	}
	return loc
}

// Today is the day of now in Europe/Berlin, at midnight UTC.
func Today(now time.Time) time.Time {
	y, m, d := now.In(berlin).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Local is t in Europe/Berlin.
func Local(t time.Time) time.Time { return t.In(berlin) }

// YearStart is midnight of January 1st of year in Europe/Berlin.
func YearStart(year int) time.Time { return time.Date(year, time.January, 1, 0, 0, 0, 0, berlin) }

// Expired reports whether data kept until retainUntil may go on today:
// retainUntil is the last day it is kept.
func Expired(retainUntil, today time.Time) bool { return retainUntil.Before(today) }

// AddMonths adds n months to the day d; a day the target month lacks
// becomes its last day (2028-02-29 + 12 months is 2029-02-28).
func AddMonths(d time.Time, n int) time.Time {
	y, m, day := d.Date()
	first := time.Date(y, m+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	last := first.AddDate(0, 1, -1).Day()
	return time.Date(first.Year(), first.Month(), min(day, last), 0, 0, 0, 0, time.UTC)
}

func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// RecordRetainUntil is the last day of an entry, a cash count, the
// closing, the audit note or the budget of the fiscal year (R1-f).
func RecordRetainUntil(year int) time.Time {
	return time.Date(year+RecordYears, time.December, 31, 0, 0, 0, 0, time.UTC)
}

// AuditRetainUntil is the last day of a row of audit_log written on the
// day at.
func AuditRetainUntil(at time.Time) time.Time { return AddMonths(day(at), 12*AuditYears) }

// BankFieldsRetainUntil is the last day of the fields of a bank statement
// line imported on importedOn and settled on settledOn (nil: still open):
// BankFieldsDays after settling, never past BankFieldsMonths after the
// import.
func BankFieldsRetainUntil(importedOn time.Time, settledOn *time.Time) time.Time {
	limit := AddMonths(day(importedOn), BankFieldsMonths)
	if settledOn == nil {
		return limit
	}
	if d := day(*settledOn).AddDate(0, 0, BankFieldsDays); d.Before(limit) {
		return d
	}
	return limit
}

// ApprovalRetainUntil is the last day of an approval requested on
// requestedOn.
func ApprovalRetainUntil(requestedOn time.Time) time.Time {
	return AddMonths(day(requestedOn), 12*ApprovalYears)
}

// IgnoredRetainUntil is the last day of an entry of the ledger inbox
// ignored on decidedOn.
func IgnoredRetainUntil(decidedOn time.Time) time.Time {
	return AddMonths(day(decidedOn), 12*IgnoredYears)
}

// ReopenRetainUntil is the last day of a request to reopen that did not
// take effect, decided on decidedOn.
func ReopenRetainUntil(decidedOn time.Time) time.Time {
	return AddMonths(day(decidedOn), 12*ReopenYears)
}

// Late reports whether an entry of bookedOn written on writtenOn is
// late: more than LateCashDays (cash) or LateBankDays days after it.
func Late(bookedOn, writtenOn time.Time, cash bool) bool {
	limit := LateBankDays
	if cash {
		limit = LateCashDays
	}
	return day(writtenOn).After(day(bookedOn).AddDate(0, 0, limit))
}

// AuditPurgeBefore is the first day whose rows of audit_log are still
// kept on today: rows of earlier days are past AuditRetainUntil.
func AuditPurgeBefore(today time.Time) time.Time {
	d := AddMonths(today, -12*AuditYears)
	if Expired(AuditRetainUntil(d), today) {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

// DraftRetainUntil is the last day of a draft saved on savedOn: the same
// day for a cash box, DraftDays later otherwise.
func DraftRetainUntil(savedOn time.Time, cash bool) time.Time {
	if cash {
		return day(savedOn)
	}
	return day(savedOn).AddDate(0, 0, DraftDays)
}
