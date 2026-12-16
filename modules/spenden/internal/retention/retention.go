// Package retention holds every retention period of the module
// (docs/konzept-spenden.md, sections 6 and 10; Prüfpunkt R13 in
// docs/datenschutz/spenden.md). The store, the daily purge and
// /vos/records read the periods from here; a change after the review is
// one constant. Days are time.Time at midnight UTC; a retain_until day is
// inclusive (Expired).
package retention

import (
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
)

const (
	// ReceiptYears: the copy of a receipt (Doppel) and a simplified proof
	// are kept until December 31st of the year of issue plus this many
	// years (decision E3; R13-b).
	ReceiptYears = 10
	// DonationYears: a donation without receipt is kept until December
	// 31st of the year it came in plus this many years (R13-c).
	DonationYears = 8
	// DonorYears: an external donor without donations is kept from the
	// day of entry this many years, to the day (R13-d).
	DonorYears = 1
	// AuditYears: a row of the audit log is kept from the day of its entry
	// this many years, to the day (R13-e).
	AuditYears = 2
)

// Expired reports whether data kept until retainUntil may go on today:
// retainUntil is the last day it is kept (R13-a).
func Expired(retainUntil, today time.Time) bool { return retainUntil.Before(today) }

func yearEnd(year int) time.Time { return time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC) }

// ReceiptRetainUntil is the last day of a receipt or simplified proof
// issued on issuedOn (R13-b).
func ReceiptRetainUntil(issuedOn time.Time) time.Time {
	return yearEnd(issuedOn.Year() + ReceiptYears)
}

// DonationRetainUntil is the last day of a donation received on
// receivedOn without a receipt (R13-c).
func DonationRetainUntil(receivedOn time.Time) time.Time {
	return yearEnd(receivedOn.Year() + DonationYears)
}

// LedgerRetainUntil is the last day of an entry of the feed for the cash
// book (S7) dated date: that of a donation without a receipt. The cash
// book keeps its own copy for its own period.
func LedgerRetainUntil(date time.Time) time.Time {
	return yearEnd(date.Year() + DonationYears)
}

// ReceiptedDonationRetainUntil is the last day of a donation in a receipt
// issued on receiptIssuedOn: the later of its own period and that of the
// receipt (R13-c).
func ReceiptedDonationRetainUntil(receivedOn, receiptIssuedOn time.Time) time.Time {
	return later(DonationRetainUntil(receivedOn), ReceiptRetainUntil(receiptIssuedOn))
}

// DonorRetainUntil is the last day of an external donor entered on
// createdOn: without donations DonorYears to the day (29 February to 28
// February), with donations the latest of their retain_until (R13-d).
func DonorRetainUntil(createdOn time.Time, donations []time.Time) time.Time {
	if len(donations) == 0 {
		return exemption.AddMonths(createdOn, 12*DonorYears)
	}
	out := donations[0]
	for _, d := range donations[1:] {
		out = later(out, d)
	}
	return out
}

// AuditRetainUntil is the last day of a row of the audit log written on
// the day at (R13-e).
func AuditRetainUntil(at time.Time) time.Time {
	return exemption.AddMonths(at, 12*AuditYears)
}

// AuditPurgeBefore is the first day whose audit rows are still kept on
// today: rows of earlier days are past AuditRetainUntil.
func AuditPurgeBefore(today time.Time) time.Time {
	d := exemption.AddMonths(today, -12*AuditYears)
	if Expired(AuditRetainUntil(d), today) {
		d = d.AddDate(0, 0, 1)
	}
	return d
}

func later(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}
