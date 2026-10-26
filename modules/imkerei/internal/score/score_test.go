package score

import (
	"reflect"
	"testing"
)

func f(v float64) *float64 { return &v }
func b(v bool) *bool       { return &v }

// show makes a Result readable in a failure.
func show(r Result) map[string]any {
	val := func(p *float64) any {
		if p == nil {
			return nil
		}
		return *p
	}
	return map[string]any{
		"overall": val(r.Overall), "population": val(r.Population), "stores": val(r.Stores), "queen": val(r.Queen),
		"warnings": r.Warnings, "confidence": r.Confidence,
	}
}

func TestCalculate(t *testing.T) {
	for _, tc := range []struct {
		name string
		m    Metrics
		want Result
	}{
		{
			name: "scales",
			m: Metrics{Strength: f(8), CappedBrood: f(6), UncappedBrood: f(4), HoneyStores: f(7), PollenStores: f(5),
				QueenCells: f(0), SwarmCells: b(false), SupersedureCells: b(false), QueenSeen: b(true)},
			want: Result{Overall: f(6.78), Population: f(6.5), Stores: f(6.33), Queen: f(7.78), Warnings: []string{}, Confidence: 1},
		},
		{
			name: "frames",
			m: Metrics{TotalFrames: f(10), EggsFrames: f(2), UncappedBroodFrames: f(2), CappedBroodFrames: f(3),
				HoneyFrames: f(2), PollenFrames: f(1)},
			want: Result{Overall: f(5.67), Population: f(7), Stores: f(3), Warnings: []string{}, Confidence: 0.6666666666666666},
		},
		{
			name: "frames count before the scales",
			m: Metrics{Strength: f(2), CappedBrood: f(1), UncappedBrood: f(1), HoneyStores: f(1),
				TotalFrames: f(10), EggsFrames: f(5), NectarFrames: f(4)},
			want: Result{Overall: f(3.75), Population: f(5), Stores: f(4), Queen: f(1), Warnings: []string{}, Confidence: 1},
		},
		{
			name: "frames without a total use the scales",
			m:    Metrics{Strength: f(6), TotalFrames: f(0), EggsFrames: f(5), HoneyFrames: f(4)},
			want: Result{Overall: f(6), Population: f(6), Warnings: []string{}, Confidence: 0.3333333333333333},
		},
		{
			name: "frames above the total stop at 10",
			m:    Metrics{TotalFrames: f(4), CappedBroodFrames: f(9)},
			want: Result{Overall: f(10), Population: f(10), Warnings: []string{}, Confidence: 0.3333333333333333},
		},
		{
			name: "no brood frames",
			m:    Metrics{TotalFrames: f(10), EggsFrames: f(0), UncappedBroodFrames: f(0), CappedBroodFrames: f(0)},
			want: Result{Overall: f(0), Population: f(0), Warnings: []string{NoBrood}, Confidence: 0.3333333333333333},
		},
		{
			name: "brood frames count before the scales for no_brood",
			m:    Metrics{CappedBrood: f(0), UncappedBrood: f(0), EggsFrames: f(1)},
			want: Result{Overall: f(0), Population: f(0), Queen: f(0), Warnings: []string{}, Confidence: 0.6666666666666666},
		},
		{
			name: "swarm preparation and supersedure",
			m:    Metrics{QueenCells: f(3), SwarmCells: b(true), SupersedureCells: b(true)},
			want: Result{Overall: f(3.5), Queen: f(3.5), Warnings: []string{SwarmPreparation, Supersedure}, Confidence: 0.3333333333333333},
		},
		{
			name: "swarm cells without queen cells",
			m:    Metrics{QueenCells: f(0), SwarmCells: b(true)},
			want: Result{Overall: f(6.67), Queen: f(6.67), Warnings: []string{}, Confidence: 0.3333333333333333},
		},
		{
			name: "queen cells above 10",
			m:    Metrics{QueenCells: f(40)},
			want: Result{Overall: f(0), Queen: f(0), Warnings: []string{}, Confidence: 0.3333333333333333},
		},
		{
			name: "no brood on the scales",
			m:    Metrics{CappedBrood: f(0), UncappedBrood: f(0)},
			want: Result{Overall: f(0), Population: f(0), Queen: f(0), Warnings: []string{NoBrood}, Confidence: 0.6666666666666666},
		},
		{
			name: "capped brood 0 alone is no warning",
			m:    Metrics{CappedBrood: f(0)},
			want: Result{Overall: f(0), Population: f(0), Queen: f(0), Warnings: []string{}, Confidence: 0.6666666666666666},
		},
		{
			name: "strength is not capped",
			m:    Metrics{Strength: f(25)},
			want: Result{Overall: f(25), Population: f(25), Warnings: []string{}, Confidence: 0.3333333333333333},
		},
		{
			name: "nothing observed",
			want: Result{Warnings: []string{}},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Calculate(tc.m)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v\nwant %v", show(got), show(tc.want))
			}
		})
	}
}

func TestRound(t *testing.T) {
	for _, tc := range []struct{ in, want float64 }{
		{0.125, 0.13}, {2.675, 2.67}, {1.005, 1}, {0.375, 0.38}, {1.115, 1.11}, {-0.125, -0.13}, {999.995, 1000}, {6.333333333333333, 6.33}, {7.777777777777778, 7.78}, {0, 0}, {10, 10},
	} {
		if got := round(&tc.in); *got != tc.want {
			t.Errorf("round(%v) = %v, want %v", tc.in, *got, tc.want)
		}
	}
	if round(nil) != nil {
		t.Error("round(nil) is not nil")
	}
}

// TestOverallUsesUnroundedParts: the overall score is made of the parts
// before they are rounded.
func TestOverallUsesUnroundedParts(t *testing.T) {
	// Stores 2/3, queen (1*2 + 10) / 3 = 4: overall (2/3 + 4) / 2 =
	// 2.333…; with the rounded stores 0.67 it would be 2.335.
	m := Metrics{HoneyStores: f(1), PollenStores: f(0), QueenCells: f(9), SwarmCells: b(false)}
	if got := Calculate(m); got.Overall == nil || *got.Overall != 2.33 || *got.Stores != 0.67 {
		t.Errorf("got %v", show(got))
	}
}

func TestEffective(t *testing.T) {
	m := Metrics{Strength: f(8), CappedBrood: f(6), UncappedBrood: f(4), HoneyStores: f(7), PollenStores: f(5),
		QueenCells: f(0), SwarmCells: b(false), SupersedureCells: b(false), QueenSeen: b(true)}
	for _, tc := range []struct {
		name   string
		stored [4]*float64
		m      Metrics
		want   Result
	}{
		{
			name:   "stored overall",
			stored: [4]*float64{f(9), nil, nil, nil},
			m:      m,
			want:   Result{Overall: f(9), Population: f(6.5), Stores: f(6.33), Queen: f(7.78), Warnings: []string{}, Confidence: 1},
		},
		{
			name:   "all stored",
			stored: [4]*float64{f(1), f(2), f(3), f(4)},
			m:      Metrics{CappedBrood: f(0), UncappedBrood: f(0)},
			want:   Result{Overall: f(1), Population: f(2), Stores: f(3), Queen: f(4), Warnings: []string{NoBrood}, Confidence: 0.6666666666666666},
		},
		{
			name:   "stored without observations",
			stored: [4]*float64{nil, nil, f(7.5), nil},
			want:   Result{Stores: f(7.5), Warnings: []string{}},
		},
		{
			name: "nothing stored",
			m:    m,
			want: Calculate(m),
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := Effective(tc.stored, tc.m)
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %v\nwant %v", show(got), show(tc.want))
			}
		})
	}
	// The result does not point into stored.
	stored := [4]*float64{f(9), nil, nil, nil}
	got := Effective(stored, m)
	*got.Overall = 1
	if *stored[0] != 9 {
		t.Error("Effective shares the stored value")
	}
}
