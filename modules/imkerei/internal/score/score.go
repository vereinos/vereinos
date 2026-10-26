// Package score rates an inspection from its observations, as
// score-calculator.ts of Stockkarte does: population, stores and queen
// from 0 to 10, an overall score, warnings and a confidence.
package score

import (
	"math"
	"math/big"
)

// Warnings, in the order Calculate reports them (WARNING_CHECKS).
const (
	NoBrood          = "no_brood"
	SwarmPreparation = "swarm_preparation"
	Supersedure      = "supersedure"
)

// Metrics are the observations the scores are made of, nil where not
// observed (the fields of observationSchema that count).
type Metrics struct {
	Strength      *float64
	CappedBrood   *float64
	UncappedBrood *float64
	HoneyStores   *float64
	PollenStores  *float64
	QueenCells    *float64

	SwarmCells       *bool
	SupersedureCells *bool
	QueenSeen        *bool

	TotalFrames         *float64
	EggsFrames          *float64
	UncappedBroodFrames *float64
	CappedBroodFrames   *float64
	PollenFrames        *float64
	NectarFrames        *float64
	HoneyFrames         *float64
}

// Result is ScoreResult of Stockkarte. The scores are rounded to two
// decimals, nil where nothing they are made of was observed. Warnings is
// never nil.
type Result struct {
	Overall, Population, Stores, Queen *float64
	Warnings                           []string
	// Confidence is the share of population, stores and queen that are
	// not nil: 0, 1/3, 2/3 or 1.
	Confidence float64
}

type weighted struct {
	value  *float64
	weight float64
}

// weightedScore is calculateWeightedScore: the weighted mean of the
// values given, nil if there is none.
func weightedScore(values ...weighted) *float64 {
	sum, total := 0.0, 0.0
	for _, v := range values {
		if v.value != nil {
			sum += *v.value * v.weight
			total += v.weight
		}
	}
	if total == 0 {
		return nil
	}
	s := sum / total
	return &s
}

// framePercentage is framePercentageToScore.
func framePercentage(frames, total float64) *float64 {
	s := 0.0
	if total > 0 {
		s = math.Min(10, frames/total*10)
	}
	return &s
}

// flag is booleanToNumber.
func flag(b *bool, yes, no float64) *float64 {
	if b == nil {
		return nil
	}
	if *b {
		return &yes
	}
	return &no
}

func anySet(values ...*float64) bool {
	for _, v := range values {
		if v != nil {
			return true
		}
	}
	return false
}

func sum(values ...*float64) float64 {
	s := 0.0
	for _, v := range values {
		if v != nil {
			s += *v
		}
	}
	return s
}

// round is roundToTwoDecimals, parseFloat(v.toFixed(2)): the exact value
// of the float decides and halves round away from zero. 2.675 is a bit
// less than it shows and gives 2.67, 0.125 is exact and gives 0.13.
// math.Round(v*100) would not do: 2.675*100 rounds to 267.5 in float64.
func round(v *float64) *float64 {
	if v == nil {
		return nil
	}
	// 128 bits hold v*100 + 0.5 exactly for every v that is not far below
	// 0.01, and those round to 0 either way.
	x := new(big.Float).SetPrec(128).SetFloat64(math.Abs(*v))
	x.Mul(x, big.NewFloat(100))
	x.Add(x, big.NewFloat(0.5))
	n, _ := x.Int(nil) // truncates, which is floor for x >= 0
	r := math.Copysign(float64(n.Int64())/100, *v)
	return &r
}

// Calculate is calculateScores of Stockkarte. Frame counts count before
// the scales when the total of frames is above 0 and brood or stores
// frames are given. Strength is not capped at 10, as in Stockkarte.
func Calculate(m Metrics) Result {
	frames := m.TotalFrames != nil && *m.TotalFrames > 0
	broodFrames := anySet(m.EggsFrames, m.UncappedBroodFrames, m.CappedBroodFrames)
	storesFrames := anySet(m.HoneyFrames, m.NectarFrames, m.PollenFrames)

	var population, stores *float64
	if frames && broodFrames {
		population = framePercentage(sum(m.EggsFrames, m.UncappedBroodFrames, m.CappedBroodFrames), *m.TotalFrames)
	} else {
		population = weightedScore(weighted{m.Strength, 2}, weighted{m.CappedBrood, 1}, weighted{m.UncappedBrood, 1})
	}
	if frames && storesFrames {
		stores = framePercentage(sum(m.HoneyFrames, m.NectarFrames, m.PollenFrames), *m.TotalFrames)
	} else {
		stores = weightedScore(weighted{m.HoneyStores, 2}, weighted{m.PollenStores, 1})
	}
	var cells *float64
	if m.QueenCells != nil {
		c := 10 - math.Min(*m.QueenCells, 10)
		cells = &c
	}
	queen := weightedScore(
		weighted{cells, 2},
		weighted{m.CappedBrood, 2},
		weighted{m.UncappedBrood, 2},
		weighted{flag(m.SwarmCells, 0, 10), 1},
		weighted{flag(m.SupersedureCells, 0, 10), 1},
		weighted{flag(m.QueenSeen, 10, 0), 1},
	)
	overall := weightedScore(weighted{population, 2}, weighted{stores, 1}, weighted{queen, 1})

	known := 0
	for _, s := range []*float64{population, queen, stores} {
		if s != nil {
			known++
		}
	}
	return Result{
		Overall: round(overall), Population: round(population), Stores: round(stores), Queen: round(queen),
		Warnings: warnings(m, broodFrames), Confidence: float64(known) / 3,
	}
}

// warnings are WARNING_CHECKS of Stockkarte.
func warnings(m Metrics, broodFrames bool) []string {
	out := []string{}
	if broodFrames {
		if sum(m.EggsFrames, m.UncappedBroodFrames, m.CappedBroodFrames) == 0 {
			out = append(out, NoBrood)
		}
	} else if isZero(m.CappedBrood) && isZero(m.UncappedBrood) {
		out = append(out, NoBrood)
	}
	cells := m.QueenCells != nil && *m.QueenCells > 0
	if isTrue(m.SwarmCells) && cells {
		out = append(out, SwarmPreparation)
	}
	if isTrue(m.SupersedureCells) && cells {
		out = append(out, Supersedure)
	}
	return out
}

func isZero(v *float64) bool { return v != nil && *v == 0 }
func isTrue(b *bool) bool    { return b != nil && *b }

// Effective is getStoredOrCalculatedScore of Stockkarte: each of the
// stored scores (overall, population, stores, queen; nil if not stored)
// counts before the calculated one. Warnings and confidence are always
// calculated.
func Effective(stored [4]*float64, m Metrics) Result {
	r := Calculate(m)
	for i, dst := range []**float64{&r.Overall, &r.Population, &r.Stores, &r.Queen} {
		if stored[i] != nil {
			v := *stored[i]
			*dst = &v
		}
	}
	return r
}
