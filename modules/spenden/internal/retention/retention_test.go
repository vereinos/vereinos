package retention

import (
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

func TestPeriods(t *testing.T) {
	for _, tc := range []struct {
		name string
		got  time.Time
		want string
	}{
		// R13-b: receipts and simplified proofs.
		{"b: last day of year", ReceiptRetainUntil(day("2026-12-31")), "2036-12-31"},
		{"b: first day of year", ReceiptRetainUntil(day("2027-01-01")), "2037-12-31"},
		{"b: leap day", ReceiptRetainUntil(day("2028-02-29")), "2038-12-31"},
		// R13-c: donations without and with receipt.
		{"c: early in the year", DonationRetainUntil(day("2027-01-02")), "2035-12-31"},
		{"c: year end", DonationRetainUntil(day("2026-12-31")), "2034-12-31"},
		{"c: receipted, receipt wins", ReceiptedDonationRetainUntil(day("2027-01-02"), day("2028-01-15")), "2038-12-31"},
		{"c: receipted, same year", ReceiptedDonationRetainUntil(day("2027-12-30"), day("2027-12-31")), "2037-12-31"},
		// R13-d: external donors.
		{"d: leap day", DonorRetainUntil(day("2028-02-29"), nil), "2029-02-28"},
		{"d: to the day", DonorRetainUntil(day("2027-06-15"), nil), "2028-06-15"},
		{"d: year end", DonorRetainUntil(day("2027-12-31"), nil), "2028-12-31"},
		{"d: max of donations", DonorRetainUntil(day("2027-06-15"), []time.Time{day("2035-12-31"), day("2037-12-31"), day("2036-12-31")}), "2037-12-31"},
		// R13-e: audit.
		{"e: audit", AuditRetainUntil(day("2026-11-24")), "2028-11-24"},
		{"e: audit leap day", AuditRetainUntil(day("2028-02-29")), "2030-02-28"},
	} {
		if got := tc.got.Format(time.DateOnly); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.name, got, tc.want)
		}
	}
}

// TestExpired: R13-a, retain_until is the last day kept.
func TestExpired(t *testing.T) {
	for _, tc := range []struct {
		until, today string
		want         bool
	}{
		{"2035-12-31", "2035-12-30", false},
		{"2035-12-31", "2035-12-31", false},
		{"2035-12-31", "2036-01-01", true},
	} {
		if got := Expired(day(tc.until), day(tc.today)); got != tc.want {
			t.Errorf("%s on %s: %v", tc.until, tc.today, got)
		}
	}
}

// TestAuditPurgeBefore: a row goes exactly when it is past
// AuditRetainUntil, on every day of eight years (four leap days).
func TestAuditPurgeBefore(t *testing.T) {
	for today := day("2027-01-01"); today.Before(day("2035-01-01")); today = today.AddDate(0, 0, 1) {
		cut := AuditPurgeBefore(today)
		for d := cut.AddDate(0, 0, -3); d.Before(cut.AddDate(0, 0, 3)); d = d.AddDate(0, 0, 1) {
			if purged := d.Before(cut); purged != Expired(AuditRetainUntil(d), today) {
				t.Fatalf("today %s: row of %s purged %v, retained until %s", today.Format(time.DateOnly), d.Format(time.DateOnly), purged,
					AuditRetainUntil(d).Format(time.DateOnly))
			}
		}
	}
	if got := AuditPurgeBefore(day("2028-02-29")).Format(time.DateOnly); got != "2026-03-01" {
		t.Fatalf("leap day: %s", got)
	}
}
