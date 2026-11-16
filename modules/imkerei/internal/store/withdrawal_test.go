package store

import (
	"testing"
	"time"
)

func TestWithdrawalConflicts(t *testing.T) {
	berlin, err := time.LoadLocation("Europe/Berlin")
	if err != nil {
		t.Fatal(err)
	}
	days := func(n int) *int { return &n }
	at := func(s string) time.Time {
		t.Helper()
		v, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	const hive, other = "hive-1", "hive-2"
	cases := []struct {
		name      string
		treatment TreatmentFact
		harvest   string
		// until is the expected end, "" for no conflict.
		until string
	}{
		{"harvest on the day of the treatment", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "AS 60", days(7)},
			"2026-07-01T06:00:00Z", "2026-07-07T22:00:00Z"},
		{"harvest on the last day", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "AS 60", days(7)},
			"2026-07-07T20:00:00Z", "2026-07-07T22:00:00Z"},
		{"harvest on treatment day + days", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "AS 60", days(7)},
			"2026-07-08T06:00:00Z", ""},
		{"harvest the day before", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "AS 60", days(7)},
			"2026-06-30T20:00:00Z", ""},
		{"withdrawal 0", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "Thymol", days(0)}, "2026-07-01T09:00:00Z", ""},
		{"withdrawal null", TreatmentFact{hive, at("2026-07-01T08:00:00Z"), "Thymol", nil}, "2026-07-01T09:00:00Z", ""},
		{"other hive", TreatmentFact{other, at("2026-07-01T08:00:00Z"), "AS 60", days(7)}, "2026-07-02T09:00:00Z", ""},
		// 23:30 in Berlin is 21:30 UTC on 1 July: the treatment day is
		// 1 July there, so the eighth day, 8 July, is free.
		{"treatment at 23:30 in Berlin, last day", TreatmentFact{hive, at("2026-07-01T21:30:00Z"), "AS 60", days(7)},
			"2026-07-07T21:59:00Z", "2026-07-07T22:00:00Z"},
		{"treatment at 23:30 in Berlin, day after", TreatmentFact{hive, at("2026-07-01T21:30:00Z"), "AS 60", days(7)},
			"2026-07-07T22:00:00Z", ""},
		// In UTC both are on 1 July; in Berlin the harvest is a day later.
		{"treatment at 23:30 in Berlin, harvest at 00:30 the next day", TreatmentFact{hive, at("2026-07-01T21:30:00Z"), "AS 60", days(1)},
			"2026-07-01T22:30:00Z", ""},
		{"treatment at 00:30 in Berlin, harvest the evening before in UTC", TreatmentFact{hive, at("2026-07-01T22:30:00Z"), "AS 60", days(1)},
			"2026-07-01T21:59:00Z", ""},
		{"treatment at 00:30 in Berlin, harvest that day", TreatmentFact{hive, at("2026-07-01T22:30:00Z"), "AS 60", days(1)},
			"2026-07-02T09:00:00Z", "2026-07-02T22:00:00Z"},
		{"across the end of summer time", TreatmentFact{hive, at("2026-10-20T10:00:00Z"), "AS 60", days(10)},
			"2026-10-29T22:59:00Z", "2026-10-29T23:00:00Z"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			harvest := at(tc.harvest)
			got := WithdrawalConflicts(harvest, map[string]string{hive: "Volk 1"}, []TreatmentFact{tc.treatment}, berlin)
			if tc.until == "" {
				if len(got) != 0 {
					t.Fatalf("conflicts %+v, want none", got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("conflicts %+v, want one", got)
			}
			c := got[0]
			if c.HiveID != hive || c.HiveName != "Volk 1" || c.Product != tc.treatment.Product || !c.TreatmentDate.Equal(tc.treatment.Date) ||
				!c.HarvestDate.Equal(harvest) || !c.Until.Equal(at(tc.until)) {
				t.Errorf("conflict %+v, until want %s", c, tc.until)
			}
		})
	}
}

func TestRateWaterContent(t *testing.T) {
	cases := []struct {
		percent   float64
		honeyType string
		want      string
	}{
		{17.5, "Rapshonig", WaterOK},
		{18, "Rapshonig", WaterOK},
		{18.1, "Rapshonig", WaterAboveQualityMark},
		{20, "", WaterAboveQualityMark},
		{20.1, "", WaterAboveLimit},
		{21.4, "Heidehonig", WaterOK},
		{21.5, "Besenheide", WaterAboveQualityMark},
		{23, "HEIDE", WaterAboveQualityMark},
		{23.1, "Heidehonig", WaterAboveLimit},
		{22, "Heather honey", WaterAboveQualityMark},
	}
	for _, tc := range cases {
		if got := RateWaterContent(tc.percent, tc.honeyType); got != tc.want {
			t.Errorf("RateWaterContent(%v, %q) = %s, want %s", tc.percent, tc.honeyType, got, tc.want)
		}
	}
}

func TestDistribute(t *testing.T) {
	cases := []struct {
		name        string
		frames      []int
		total       float64
		amounts     []float64
		percentages []float64
	}{
		{"3 and 1 frames, 20 kg", []int{3, 1}, 20, []float64{15, 5}, []float64{75, 25}},
		{"thirds", []int{1, 1, 1}, 10, []float64{3.3, 3.3, 3.3}, []float64{33.3, 33.3, 33.3}},
		{"one hive", []int{7}, 12.3, []float64{12.3}, []float64{100}},
		{"2 and 1 frames, 1000 g", []int{2, 1}, 1000, []float64{666.7, 333.3}, []float64{66.7, 33.3}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hives := make([]HarvestHive, len(tc.frames))
			for i, f := range tc.frames {
				hives[i].FramesTaken = f
			}
			Distribute(hives, tc.total, "kg")
			for i, hh := range hives {
				if hh.HoneyAmount == nil || *hh.HoneyAmount != tc.amounts[i] || hh.HoneyPercentage == nil ||
					*hh.HoneyPercentage != tc.percentages[i] || hh.HoneyAmountUnit != "kg" {
					t.Errorf("hive %d: %+v, want %v kg, %v %%", i, hh, tc.amounts[i], tc.percentages[i])
				}
			}
		})
	}
}
