package limits

import "testing"

// TestSmallBusinessCurrent: the light of the current year at every
// border, without the small business rule and without limits (F1d-ii,
// AK 7).
func TestSmallBusinessCurrent(t *testing.T) {
	sb := Settings{SmallBusiness: true}
	for _, tc := range []struct {
		name      string
		year      int
		st        Settings
		basis     int64
		state     string
		reason    string
		withLimit bool
	}{
		{"19.999,99 €", 2026, sb, 1_999_999, Green, "", true},
		{"20.000,00 €", 2026, sb, 2_000_000, Yellow, "", true},
		{"25.000,00 €", 2026, sb, 2_500_000, Yellow, "", true},
		{"25.000,01 €", 2026, sb, 2_500_001, Yellow, ReasonNextYearNoSmallBusiness, true},
		{"100.000,00 €", 2026, sb, 10_000_000, Yellow, ReasonNextYearNoSmallBusiness, true},
		{"100.000,01 €", 2026, sb, 10_000_001, Red, "", true},
		{"no small business", 2026, Settings{}, 10_000_001, Off, "", false},
		{"2028", 2028, sb, 10_000_001, Grey, ReasonNoLimits, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := light(t, Lights(tc.year, Sums{TaxableIn: tc.basis}, tc.st, &Sums{}), SmallBusinessCurrent)
			reason := ""
			if l.Reason != nil {
				reason = *l.Reason
			}
			if l.State != tc.state || reason != tc.reason || l.BasisCents != tc.basis || l.Law != LawSmallBusiness {
				t.Fatalf("%+v, want %s %q", l, tc.state, tc.reason)
			}
			if !tc.withLimit {
				if l.LimitCents != nil || l.LimitsYear != nil {
					t.Fatalf("limit %+v", l)
				}
				return
			}
			if l.LimitCents == nil || *l.LimitCents != 10_000_000 || l.LimitsYear == nil || *l.LimitsYear != tc.year {
				t.Fatalf("limit %+v", l)
			}
		})
	}
}
