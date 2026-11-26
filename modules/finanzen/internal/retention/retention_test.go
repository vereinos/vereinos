package retention

import (
	"testing"
	"time"
)

func d(s string) time.Time {
	t, err := time.Parse(time.DateOnly, s)
	if err != nil {
		panic(err)
	}
	return t
}

func ptr(t time.Time) *time.Time { return &t }

// TestConstants pins every period of the concept (sections 4 and 7);
// changing one is a decision after the review (R1-f).
func TestConstants(t *testing.T) {
	for _, tc := range []struct {
		name      string
		got, want int
	}{
		{"RecordYears", RecordYears, 10},
		{"AuditYears", AuditYears, 10},
		{"BankFieldsDays", BankFieldsDays, 90},
		{"BankFieldsMonths", BankFieldsMonths, 12},
		{"ApprovalYears", ApprovalYears, 1},
		{"IgnoredYears", IgnoredYears, 1},
		{"LateCashDays", LateCashDays, 1},
		{"LateBankDays", LateBankDays, 10},
		{"DraftDays", DraftDays, 10},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %d, want %d", tc.name, tc.got, tc.want)
		}
	}
}

func TestRetainUntil(t *testing.T) {
	for _, tc := range []struct {
		name      string
		got, want time.Time
	}{
		{"record of 2026", RecordRetainUntil(2026), d("2036-12-31")},
		{"record of 2000", RecordRetainUntil(2000), d("2010-12-31")},
		{"audit", AuditRetainUntil(d("2026-11-25")), d("2036-11-25")},
		{"audit at a time of day", AuditRetainUntil(time.Date(2026, 11, 25, 23, 59, 0, 0, time.UTC)), d("2036-11-25")},
		{"audit 29 February", AuditRetainUntil(d("2028-02-29")), d("2038-02-28")},
		{"audit 29 February to leap year", AuditRetainUntil(d("2020-02-29")), d("2030-02-28")},
		{"audit new year's eve", AuditRetainUntil(d("2026-12-31")), d("2036-12-31")},
		{"bank fields open", BankFieldsRetainUntil(d("2026-03-10"), nil), d("2027-03-10")},
		{"bank fields settled early", BankFieldsRetainUntil(d("2026-03-10"), ptr(d("2026-03-20"))), d("2026-06-18")},
		{"bank fields settled late", BankFieldsRetainUntil(d("2026-03-10"), ptr(d("2027-01-15"))), d("2027-03-10")},
		{"bank fields across the year", BankFieldsRetainUntil(d("2026-12-01"), ptr(d("2026-12-31"))), d("2027-03-31")},
		{"bank fields 29 February", BankFieldsRetainUntil(d("2028-02-29"), nil), d("2029-02-28")},
		{"approval", ApprovalRetainUntil(d("2026-11-25")), d("2027-11-25")},
		{"approval 29 February", ApprovalRetainUntil(d("2028-02-29")), d("2029-02-28")},
		{"ignored", IgnoredRetainUntil(d("2026-12-31")), d("2027-12-31")},
		{"ignored 29 February", IgnoredRetainUntil(d("2028-02-29")), d("2029-02-28")},
		{"reopening", ReopenRetainUntil(d("2026-01-09")), d("2027-01-09")},
		{"reopening 29 February", ReopenRetainUntil(d("2028-02-29")), d("2029-02-28")},
		{"draft of a cash box", DraftRetainUntil(d("2026-11-25"), true), d("2026-11-25")},
		{"draft of a bank account", DraftRetainUntil(d("2026-11-25"), false), d("2026-12-05")},
		{"draft over the new year", DraftRetainUntil(d("2026-12-28"), false), d("2027-01-07")},
		{"draft over 29 February", DraftRetainUntil(d("2028-02-25"), false), d("2028-03-06")},
	} {
		if !tc.got.Equal(tc.want) {
			t.Errorf("%s: %s, want %s", tc.name, tc.got.Format(time.DateOnly), tc.want.Format(time.DateOnly))
		}
	}
}

// TestExpired: retain_until is the last day kept.
func TestExpired(t *testing.T) {
	until := RecordRetainUntil(2026)
	for _, tc := range []struct {
		today string
		want  bool
	}{
		{"2036-12-30", false},
		{"2036-12-31", false},
		{"2037-01-01", true},
	} {
		if got := Expired(until, d(tc.today)); got != tc.want {
			t.Errorf("%s: %v", tc.today, got)
		}
	}
}

// TestToday: the day in Europe/Berlin, around midnight in winter and
// summer time.
func TestToday(t *testing.T) {
	for _, tc := range []struct {
		now  time.Time
		want string
	}{
		{time.Date(2026, 12, 31, 22, 59, 59, 0, time.UTC), "2026-12-31"},
		{time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), "2027-01-01"},
		{time.Date(2026, 6, 30, 21, 59, 59, 0, time.UTC), "2026-06-30"},
		{time.Date(2026, 6, 30, 22, 0, 0, 0, time.UTC), "2026-07-01"},
		{time.Date(2028, 2, 28, 23, 30, 0, 0, time.UTC), "2028-02-29"},
		{time.Date(2026, 3, 29, 0, 30, 0, 0, time.UTC), "2026-03-29"},
	} {
		if got := Today(tc.now).Format(time.DateOnly); got != tc.want {
			t.Errorf("%s: %s, want %s", tc.now, got, tc.want)
		}
	}
}

func TestLate(t *testing.T) {
	for _, tc := range []struct {
		booked, written string
		cash, want      bool
	}{
		{"2026-03-01", "2026-03-11", false, false},
		{"2026-03-01", "2026-03-12", false, true},
		{"2026-03-01", "2026-03-02", true, false},
		{"2026-03-01", "2026-03-03", true, true},
		{"2026-03-01", "2026-03-01", true, false},
	} {
		if got := Late(d(tc.booked), d(tc.written), tc.cash); got != tc.want {
			t.Errorf("%+v: %v", tc, got)
		}
	}
}

func TestAuditPurgeBefore(t *testing.T) {
	for _, tc := range []struct{ today, want string }{
		{"2036-01-02", "2026-01-02"},
		{"2038-02-28", "2028-02-28"},
		{"2038-03-01", "2028-03-01"},
	} {
		got := AuditPurgeBefore(d(tc.today))
		if got.Format(time.DateOnly) != tc.want {
			t.Errorf("%s: %s", tc.today, got.Format(time.DateOnly))
		}
		// The day before is past its period, the day itself is not.
		if !Expired(AuditRetainUntil(got.AddDate(0, 0, -1)), d(tc.today)) || Expired(AuditRetainUntil(got), d(tc.today)) {
			t.Errorf("%s: boundary", tc.today)
		}
	}
}

// TestYearStart: January 1st begins at 23:00 UTC of December 31st.
func TestYearStart(t *testing.T) {
	if got := YearStart(2026).UTC(); !got.Equal(time.Date(2025, 12, 31, 23, 0, 0, 0, time.UTC)) {
		t.Fatal(got)
	}
	if got := Local(time.Date(2026, 6, 1, 10, 0, 0, 0, time.UTC)).Hour(); got != 12 {
		t.Fatal(got)
	}
}
