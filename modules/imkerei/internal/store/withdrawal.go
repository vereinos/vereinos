package store

import (
	"strings"
	"time"
)

// TreatmentFact is what the withdrawal rule needs of a treatment.
type TreatmentFact struct {
	HiveID  string
	Date    time.Time
	Product string
	// WithdrawalPeriodDays is the one copied when the treatment was
	// written; nil or 0 is none.
	WithdrawalPeriodDays *int
}

// WithdrawalConflict is a hive of a harvest that was harvested while the
// withdrawal period of a treatment ran (withdrawalConflicts of
// Stockkarte).
type WithdrawalConflict struct {
	HiveID   string
	HiveName string
	Product  string
	// TreatmentDate is the time of the treatment, HarvestDate that of the
	// harvest.
	TreatmentDate time.Time
	// Until is the start of the first day without withdrawal period in
	// the time zone of the club: the day of the treatment plus its days.
	Until       time.Time
	HarvestDate time.Time
}

// civilDay is the calendar day of t in loc, as midnight UTC, so days
// compare and add without daylight saving time.
func civilDay(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// withdrawalEnd is the start of the first day without the withdrawal
// period of days after a treatment on day (a civilDay), in loc; false
// without a period.
func withdrawalEnd(day time.Time, days *int, loc *time.Location) (time.Time, bool) {
	if days == nil || *days <= 0 {
		return time.Time{}, false
	}
	end := day.AddDate(0, 0, *days)
	return time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, loc), true
}

// WithdrawalConflicts returns the conflicts of a harvest on date with the
// hives hives (ID to name): a treatment of one of them with a withdrawal
// period of n > 0 days conflicts if its day ≤ the day of the harvest <
// its day + n, in calendar days in loc. Unlike Stockkarte, the day of the
// treatment counts: honey taken that day may hold the medicine. The
// order is that of treatments.
func WithdrawalConflicts(date time.Time, hives map[string]string, treatments []TreatmentFact, loc *time.Location) []WithdrawalConflict {
	out := []WithdrawalConflict{}
	harvestDay := civilDay(date, loc)
	for _, t := range treatments {
		name, ok := hives[t.HiveID]
		if !ok || t.WithdrawalPeriodDays == nil || *t.WithdrawalPeriodDays <= 0 {
			continue
		}
		day := civilDay(t.Date, loc)
		until, _ := withdrawalEnd(day, t.WithdrawalPeriodDays, loc)
		if harvestDay.Before(day) || !harvestDay.Before(civilDay(until, loc)) {
			continue
		}
		out = append(out, WithdrawalConflict{
			HiveID: t.HiveID, HiveName: name, Product: t.Product, TreatmentDate: t.Date, Until: until, HarvestDate: date,
		})
	}
	return out
}

// Water content ratings of RateWaterContent.
const (
	WaterOK               = "ok"
	WaterAboveQualityMark = "aboveQualityMark"
	WaterAboveLimit       = "aboveLimit"
)

// RateWaterContent rates percent of water against the Honigverordnung (at
// most 20 %, heather honey 23 %) and the stricter rule of the DIB quality
// jar (18 %, heather 21.4 %), as rateWaterContent of Stockkarte. A honey
// type that names "heide" (or "heather") is heather honey.
func RateWaterContent(percent float64, honeyType string) string {
	t := strings.ToLower(honeyType)
	heather := strings.Contains(t, "heide") || strings.Contains(t, "heather")
	limit, mark := 20.0, 18.0
	if heather {
		limit, mark = 23, 21.4
	}
	switch {
	case percent > limit:
		return WaterAboveLimit
	case percent > mark:
		return WaterAboveQualityMark
	}
	return WaterOK
}
