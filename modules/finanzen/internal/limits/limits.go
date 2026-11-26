// Package limits holds the tax limits of a fiscal year and turns the sums
// of a year into traffic lights. The limits are constants here and only
// here; every value is a Prüfpunkt the maintainer approves before a merge
// (docs/finanzen-verfahren.md, section 10).
//
// Source of every value: Steueränderungsgesetz 2025 (StÄndG 2025, BGBl.
// I 2025 Nr. 363) and the laws as amended by it, web research of
// 2026-11-26. The values of 2027 assume that nothing changes, since no
// change was passed by then. New years come as a follow-up before
// January 1st.
package limits

// The keys of the lights, in the order Lights returns them.
const (
	WGB                  = "wgb"
	SportEvents          = "sport_events"
	SmallBusinessPrior   = "small_business_prior"
	SmallBusinessCurrent = "small_business_current"
	TimelyUse            = "timely_use"
)

// The states of a light.
const (
	Green  = "green"
	Yellow = "yellow"
	Red    = "red"
	Grey   = "grey"
	Off    = "off"
)

// The reasons of a light.
const (
	// ReasonNoLimits: no limits for the year in Table.
	ReasonNoLimits = "no_limits"
	// ReasonPriorYearMissing: the fiscal year before is not in the books.
	ReasonPriorYearMissing = "prior_year_missing"
	// ReasonNextYearNoSmallBusiness: the turnover of the year is above
	// the limit of the prior year, so the next year is no small business.
	ReasonNextYearNoSmallBusiness = "next_year_no_small_business"
)

// The legal basis of each light.
const (
	// LawWGB: § 64 Abs. 3 S. 1 AO, Freigrenze of the wirtschaftlicher
	// Geschäftsbetrieb (R6).
	LawWGB = "§ 64 Abs. 3 AO"
	// LawSportEvents: § 67a Abs. 1 S. 1 AO, sports events as
	// Zweckbetrieb (R15).
	LawSportEvents = "§ 67a Abs. 1 S. 1 AO"
	// LawSmallBusiness: § 19 Abs. 1 UStG, Kleinunternehmer (R10).
	LawSmallBusiness = "§ 19 Abs. 1 UStG"
	// LawTimelyUse: § 55 Abs. 1 Nr. 5 S. 4 AO, no duty of timely use of
	// funds (R7).
	LawTimelyUse = "§ 55 Abs. 1 Nr. 5 S. 4 AO"
	// LawVATAverage: § 23a UStG, average rate of 7 % (R11).
	LawVATAverage = "§ 23a UStG"
)

// YellowPercent: a light turns yellow from this share of its limit. A
// choice of the module, no rule of law.
const YellowPercent = 80

// Year are the limits of a fiscal year in cents.
type Year struct {
	// WGB: § 64 Abs. 3 S. 1 AO, income including VAT of every
	// wirtschaftlicher Geschäftsbetrieb in the year it is received (R6).
	WGB int64
	// SportEvents: § 67a Abs. 1 S. 1 AO, income including VAT of sports
	// events (R15).
	SportEvents int64
	// SmallBusinessPrior and SmallBusinessCurrent: § 19 Abs. 1 UStG,
	// turnover of the prior year and of the current year (R10).
	SmallBusinessPrior, SmallBusinessCurrent int64
	// TimelyUse: § 55 Abs. 1 Nr. 5 S. 4 AO, yearly income up to which
	// funds need no timely use (R7).
	TimelyUse int64
	// VATAverage: § 23a UStG, turnover of the prior year up to which the
	// average rate of 7 % may be used (R11, only a note of the report).
	VATAverage int64
}

// euro is n euros in cents.
const euro = 100

// Table are the limits per year (Prüfpunkte R6, R7, R10, R11, R15).
var Table = map[int]Year{
	2025: {WGB: 45_000 * euro, SportEvents: 45_000 * euro, SmallBusinessPrior: 25_000 * euro, SmallBusinessCurrent: 100_000 * euro,
		TimelyUse: 45_000 * euro, VATAverage: 45_000 * euro},
	// StÄndG 2025 raises WGB, SportEvents, TimelyUse and VATAverage from 2026.
	2026: {WGB: 50_000 * euro, SportEvents: 50_000 * euro, SmallBusinessPrior: 25_000 * euro, SmallBusinessCurrent: 100_000 * euro,
		TimelyUse: 100_000 * euro, VATAverage: 50_000 * euro},
	// [Annahme] unchanged from 2026.
	2027: {WGB: 50_000 * euro, SportEvents: 50_000 * euro, SmallBusinessPrior: 25_000 * euro, SmallBusinessCurrent: 100_000 * euro,
		TimelyUse: 100_000 * euro, VATAverage: 50_000 * euro},
}

// Sums are the bases of the lights of one year in cents.
type Sums struct {
	// WGBIn: income of the area WGB.
	WGBIn int64
	// SportIn: income of the categories marked sport_event in every area.
	SportIn int64
	// TaxableIn: income of the categories marked taxable_turnover.
	TaxableIn int64
	// In: every income of the Einnahmen-Überschuss-Rechnung.
	In int64
	// HasSport: the year has a line of a sport_event category.
	HasSport bool
}

// Settings are what the lights need of the settings of the module.
type Settings struct {
	SmallBusiness bool
	// Template is the template of categories applied last ("" without).
	Template string
}

// SportTemplate is the template that always shows the sport light.
const SportTemplate = "SPORT"

// Light is a traffic light of a year. LimitCents and LimitsYear are nil
// when the light is grey for want of limits or off.
type Light struct {
	Key        string  `json:"key"`
	State      string  `json:"state"`
	Reason     *string `json:"reason"`
	BasisCents int64   `json:"basis_cents"`
	LimitCents *int64  `json:"limit_cents"`
	Law        string  `json:"law"`
	LimitsYear *int    `json:"limits_year"`
}

// Lights returns the lights of year in the order WGB, SportEvents,
// SmallBusinessPrior, SmallBusinessCurrent, TimelyUse. prior are the sums
// of the year before, nil when it is no fiscal year. A light that does
// not apply is off first; then one without limits for year is grey.
func Lights(year int, sums Sums, st Settings, prior *Sums) []Light {
	lim, known := Table[year]
	light := func(key, law string, basis int64, off bool, limit int64) Light {
		l := Light{Key: key, Law: law, BasisCents: basis}
		switch {
		case off:
			l.State = Off
		case !known:
			l.State, l.Reason = Grey, ptr(ReasonNoLimits)
		default:
			l.State, l.LimitCents, l.LimitsYear = state(basis, limit), ptr(limit), ptr(year)
		}
		return l
	}
	sportOff := st.Template != SportTemplate && !sums.HasSport
	out := []Light{
		light(WGB, LawWGB, sums.WGBIn, false, lim.WGB),
		light(SportEvents, LawSportEvents, sums.SportIn, sportOff, lim.SportEvents),
	}

	var priorBasis int64
	if prior != nil {
		priorBasis = prior.TaxableIn
	}
	p := light(SmallBusinessPrior, LawSmallBusiness, priorBasis, !st.SmallBusiness, lim.SmallBusinessPrior)
	if p.State != Off && known && prior == nil {
		p.State, p.Reason, p.LimitCents, p.LimitsYear = Grey, ptr(ReasonPriorYearMissing), nil, nil
	}
	c := light(SmallBusinessCurrent, LawSmallBusiness, sums.TaxableIn, !st.SmallBusiness, lim.SmallBusinessCurrent)
	if c.State != Off && known {
		// § 19 Abs. 1 UStG has two limits: above the current one the
		// rule ends at once (red); above the one of the prior year it
		// still holds this year but not the next (yellow with reason).
		// Below both, the light warns from 80 % of the lower limit, since
		// that one is reached first.
		switch basis := sums.TaxableIn; {
		case basis > lim.SmallBusinessCurrent:
			c.State = Red
		case basis > lim.SmallBusinessPrior:
			c.State, c.Reason = Yellow, ptr(ReasonNextYearNoSmallBusiness)
		default:
			c.State = state(basis, lim.SmallBusinessPrior)
		}
	}
	out = append(out, p, c, light(TimelyUse, LawTimelyUse, sums.In, false, lim.TimelyUse))
	return out
}

// state is green below YellowPercent of limit, yellow from there up to
// and including limit, red above.
func state(basis, limit int64) string {
	switch {
	case basis > limit:
		return Red
	// basis lies in [0, limit] here, so basis*100 cannot overflow.
	case basis >= 0 && basis*100 >= limit*YellowPercent:
		return Yellow
	}
	return Green
}

func ptr[T any](v T) *T { return &v }
