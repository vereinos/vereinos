package store

import (
	"reflect"
	"testing"
)

// TestRoundObservations: roundObservations of Stockkarte's
// today.service.ts.
func TestRoundObservations(t *testing.T) {
	num := func(typ string, v float64) Observation { return Observation{Type: typ, Number: &v} }
	flag := func(typ string, v bool) Observation { return Observation{Type: typ, Flag: &v} }
	yes, no := true, false
	calm, defensive := TemperamentCalm, TemperamentDefensive
	ptr := func(n int) *int { return &n }
	for _, tc := range []struct {
		name string
		rows []Observation
		want RoundObservations
	}{
		{"nothing", nil, RoundObservations{}},
		{"queen seen, eggs", []Observation{flag("queen_seen", true), num("eggs_frames", 2)}, RoundObservations{QueenSeen: &yes, Eggs: &yes}},
		{"no eggs", []Observation{flag("queen_seen", false), num("eggs_frames", 0)}, RoundObservations{QueenSeen: &no, Eggs: &no}},
		{"queen cells counted", []Observation{num("queen_cells", 3)}, RoundObservations{QueenCells: &yes}},
		{"no queen cells counted", []Observation{num("queen_cells", 0)}, RoundObservations{QueenCells: &no}},
		{"swarm cells before queen cells", []Observation{flag("swarm_cells", false), num("queen_cells", 3)}, RoundObservations{QueenCells: &no}},
		{"swarm cells alone", []Observation{flag("swarm_cells", true), num("queen_cells", 0)}, RoundObservations{QueenCells: &yes}},
		{"calm", []Observation{flag("additional_calm", true)}, RoundObservations{Temperament: &calm}},
		{"defensive", []Observation{flag("additional_defensive", true)}, RoundObservations{Temperament: &defensive}},
		{"aggressive is defensive", []Observation{flag("additional_aggressive", true)}, RoundObservations{Temperament: &defensive}},
		{"defensive before calm", []Observation{flag("additional_calm", true), flag("additional_aggressive", true)},
			RoundObservations{Temperament: &defensive}},
		{"other badges", []Observation{flag("additional_nervous", true), flag("additional_healthy", true)}, RoundObservations{}},
		{"brood frames summed", []Observation{num("uncapped_brood_frames", 3), num("capped_brood_frames", 4)}, RoundObservations{BroodFrames: ptr(7)}},
		{"brood frames, one given", []Observation{num("capped_brood_frames", 0)}, RoundObservations{BroodFrames: ptr(0)}},
		{"stores frames", []Observation{num("honey_frames", 5), num("pollen_frames", 2)}, RoundObservations{StoresFrames: ptr(5)}},
		{"others ignored", []Observation{num("strength", 9), num("total_frames", 20)}, RoundObservations{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := roundObservations(tc.rows); !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got %+v, want %+v", got, tc.want)
			}
		})
	}
}
