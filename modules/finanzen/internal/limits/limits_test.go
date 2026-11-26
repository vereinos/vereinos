package limits

import (
	"math"
	"reflect"
	"testing"
)

// TestTable: every value of 2025–2027 and every legal basis (AK 5).
func TestTable(t *testing.T) {
	want := map[int]Year{
		2025: {WGB: 4_500_000, SportEvents: 4_500_000, SmallBusinessPrior: 2_500_000, SmallBusinessCurrent: 10_000_000, TimelyUse: 4_500_000, VATAverage: 4_500_000},
		2026: {WGB: 5_000_000, SportEvents: 5_000_000, SmallBusinessPrior: 2_500_000, SmallBusinessCurrent: 10_000_000, TimelyUse: 10_000_000, VATAverage: 5_000_000},
		2027: {WGB: 5_000_000, SportEvents: 5_000_000, SmallBusinessPrior: 2_500_000, SmallBusinessCurrent: 10_000_000, TimelyUse: 10_000_000, VATAverage: 5_000_000},
	}
	if !reflect.DeepEqual(Table, want) {
		t.Fatalf("table %+v", Table)
	}
	laws := map[string]string{
		WGB: "§ 64 Abs. 3 AO", SportEvents: "§ 67a Abs. 1 S. 1 AO", SmallBusinessPrior: "§ 19 Abs. 1 UStG",
		SmallBusinessCurrent: "§ 19 Abs. 1 UStG", TimelyUse: "§ 55 Abs. 1 Nr. 5 S. 4 AO",
	}
	if LawVATAverage != "§ 23a UStG" {
		t.Errorf("vat average %q", LawVATAverage)
	}
	all := Settings{SmallBusiness: true, Template: SportTemplate}
	for year, lim := range want {
		lights := Lights(year, Sums{}, all, &Sums{})
		limit := map[string]int64{WGB: lim.WGB, SportEvents: lim.SportEvents, SmallBusinessPrior: lim.SmallBusinessPrior,
			SmallBusinessCurrent: lim.SmallBusinessCurrent, TimelyUse: lim.TimelyUse}
		keys := []string{}
		for _, l := range lights {
			keys = append(keys, l.Key)
			if l.Law != laws[l.Key] || l.LimitCents == nil || *l.LimitCents != limit[l.Key] || l.LimitsYear == nil || *l.LimitsYear != year ||
				l.State != Green || l.Reason != nil {
				t.Errorf("%d %+v", year, l)
			}
		}
		if !reflect.DeepEqual(keys, []string{WGB, SportEvents, SmallBusinessPrior, SmallBusinessCurrent, TimelyUse}) {
			t.Errorf("keys %v", keys)
		}
	}
	for _, year := range []int{2024, 2028} {
		for _, l := range Lights(year, Sums{WGBIn: 99_999_999}, all, &Sums{}) {
			if l.State != Grey || l.Reason == nil || *l.Reason != ReasonNoLimits || l.LimitCents != nil || l.LimitsYear != nil || l.Law != laws[l.Key] {
				t.Errorf("%d %+v", year, l)
			}
		}
	}
}

func light(t *testing.T, lights []Light, key string) Light {
	t.Helper()
	for _, l := range lights {
		if l.Key == key {
			return l
		}
	}
	t.Fatalf("no light %s", key)
	return Light{}
}

func TestLights(t *testing.T) {
	sb := Settings{SmallBusiness: true}
	for _, tc := range []struct {
		name   string
		year   int
		sums   Sums
		st     Settings
		prior  *Sums
		key    string
		state  string
		reason string
	}{
		// AK 6
		{"wgb green", 2026, Sums{WGBIn: 3_999_999}, sb, nil, WGB, Green, ""},
		{"wgb yellow from 80 %", 2026, Sums{WGBIn: 4_000_000}, sb, nil, WGB, Yellow, ""},
		{"wgb yellow at the limit", 2026, Sums{WGBIn: 5_000_000}, sb, nil, WGB, Yellow, ""},
		{"wgb red above", 2026, Sums{WGBIn: 5_000_001}, sb, nil, WGB, Red, ""},
		{"wgb 2025 red above 45.000", 2025, Sums{WGBIn: 4_500_001}, sb, nil, WGB, Red, ""},
		{"wgb negative", 2026, Sums{WGBIn: math.MinInt64}, sb, nil, WGB, Green, ""},
		// AK 7
		{"sport off without template and lines", 2026, Sums{SportIn: 0}, sb, nil, SportEvents, Off, ""},
		{"sport off with another template", 2026, Sums{}, Settings{Template: "CULTURE"}, nil, SportEvents, Off, ""},
		{"sport on with template", 2026, Sums{}, Settings{Template: SportTemplate}, nil, SportEvents, Green, ""},
		{"sport on with a line", 2026, Sums{SportIn: 4_000_000, HasSport: true}, Settings{Template: "CULTURE"}, nil, SportEvents, Yellow, ""},
		{"sport red", 2026, Sums{SportIn: 5_000_001, HasSport: true}, sb, nil, SportEvents, Red, ""},
		{"sport off wins over no limits", 2024, Sums{}, sb, nil, SportEvents, Off, ""},
		// AK 8
		{"prior off", 2026, Sums{}, Settings{}, &Sums{TaxableIn: 9_999_999_999}, SmallBusinessPrior, Off, ""},
		{"current off", 2026, Sums{TaxableIn: 9_999_999_999}, Settings{}, nil, SmallBusinessCurrent, Off, ""},
		{"prior missing", 2026, Sums{}, sb, nil, SmallBusinessPrior, Grey, ReasonPriorYearMissing},
		{"prior missing without limits", 2028, Sums{}, sb, nil, SmallBusinessPrior, Grey, ReasonNoLimits},
		{"prior green", 2026, Sums{}, sb, &Sums{TaxableIn: 1_999_999}, SmallBusinessPrior, Green, ""},
		{"prior yellow", 2026, Sums{}, sb, &Sums{TaxableIn: 2_500_000}, SmallBusinessPrior, Yellow, ""},
		{"prior red", 2026, Sums{}, sb, &Sums{TaxableIn: 2_500_001}, SmallBusinessPrior, Red, ""},
		{"prior uses only taxable", 2026, Sums{}, sb, &Sums{In: 99_000_000, WGBIn: 99_000_000}, SmallBusinessPrior, Green, ""},
		{"current green", 2026, Sums{TaxableIn: 1_999_999}, sb, nil, SmallBusinessCurrent, Green, ""},
		{"current yellow from 80 % of the prior limit", 2026, Sums{TaxableIn: 2_000_000}, sb, nil, SmallBusinessCurrent, Yellow, ""},
		{"current yellow at the prior limit", 2026, Sums{TaxableIn: 2_500_000}, sb, nil, SmallBusinessCurrent, Yellow, ""},
		{"current yellow above the prior limit", 2026, Sums{TaxableIn: 2_500_001}, sb, nil, SmallBusinessCurrent, Yellow, ReasonNextYearNoSmallBusiness},
		{"current yellow at the current limit", 2026, Sums{TaxableIn: 10_000_000}, sb, nil, SmallBusinessCurrent, Yellow, ReasonNextYearNoSmallBusiness},
		{"current red", 2026, Sums{TaxableIn: 10_000_001}, sb, nil, SmallBusinessCurrent, Red, ""},
		{"current uses only taxable", 2026, Sums{In: 99_000_000, WGBIn: 99_000_000}, sb, nil, SmallBusinessCurrent, Green, ""},
		// AK 9
		{"timely use yellow 2026", 2026, Sums{In: 10_000_000}, sb, nil, TimelyUse, Yellow, ""},
		{"timely use red 2026", 2026, Sums{In: 10_000_001}, sb, nil, TimelyUse, Red, ""},
		{"timely use red 2025", 2025, Sums{In: 4_500_001}, sb, nil, TimelyUse, Red, ""},
		{"timely use yellow 2025", 2025, Sums{In: 4_500_000}, sb, nil, TimelyUse, Yellow, ""},
		{"timely use green 2025", 2025, Sums{In: 3_599_999}, sb, nil, TimelyUse, Green, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			l := light(t, Lights(tc.year, tc.sums, tc.st, tc.prior), tc.key)
			reason := ""
			if l.Reason != nil {
				reason = *l.Reason
			}
			if l.State != tc.state || reason != tc.reason {
				t.Fatalf("%+v, want %s %q", l, tc.state, tc.reason)
			}
			if (l.State == Off || l.State == Grey) != (l.LimitCents == nil) {
				t.Fatalf("limit %+v", l)
			}
		})
	}
}
