package api

import (
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// TestFeedingOut: an amount in L or ml shows in ml below 1 L, else in L
// with two decimals; other units stay.
func TestFeedingOut(t *testing.T) {
	for _, tc := range []struct {
		amount     float64
		unit       string
		wantAmount float64
		wantUnit   string
	}{
		{0.5, "L", 500, "ml"},
		{2.345, "L", 2.35, "L"},
		{1, "L", 1, "L"},
		{750, "ml", 750, "ml"},
		{1500, "ml", 1.5, "L"},
		{0.3333, "L", 333, "ml"},
		{2, "l", 2, "l"},
		{3, "kg", 3, "kg"},
	} {
		got := feedingOut(store.Feeding{FeedType: "x", Amount: tc.amount, Unit: tc.unit}, true)
		if got.Amount != tc.wantAmount || got.Unit != tc.wantUnit {
			t.Errorf("%v %s: %v %s, want %v %s", tc.amount, tc.unit, got.Amount, got.Unit, tc.wantAmount, tc.wantUnit)
		}
		if raw := feedingOut(store.Feeding{Amount: tc.amount, Unit: tc.unit}, false); raw.Amount != tc.amount || raw.Unit != tc.unit {
			t.Errorf("%v %s unconverted: %v %s", tc.amount, tc.unit, raw.Amount, raw.Unit)
		}
	}
}

// TestFeedingInput: feedTypeId is a built-in id or a UUID (lower-cased);
// anything else is refused. Nothing is derived here: the store does.
func TestFeedingInput(t *testing.T) {
	s := func(v string) *string { return &v }
	f := func(v float64) *float64 { return &v }
	for _, tc := range []struct {
		name   string
		id     *string
		wantID *string
		err    bool
	}{
		{"built-in", s("SYRUP_2_1"), s("SYRUP_2_1"), false},
		{"uuid", s("0B5E6A3C-8F2D-4D7E-B1A9-2C4D6E8F0A1B"), s("0b5e6a3c-8f2d-4d7e-b1a9-2c4d6e8f0a1b"), false},
		{"none", nil, nil, false},
		{"unknown", s("SIRUP"), nil, true},
	} {
		got, err := feedingInput{FeedType: s("Sirup"), Amount: f(2), Unit: s("l"), FeedTypeID: tc.id}.feeding()
		if (err != nil) != tc.err {
			t.Errorf("%s: %v", tc.name, err)
			continue
		}
		if err == nil && ((got.FeedTypeID == nil) != (tc.wantID == nil) || got.FeedTypeID != nil && *got.FeedTypeID != *tc.wantID || got.AmountG != nil) {
			t.Errorf("%s: %+v", tc.name, got)
		}
	}
}

// TestActionDetailsOut: an action without the details of its type shows
// as OTHER, as mapPrismaToDto has it.
func TestActionDetailsOut(t *testing.T) {
	for _, typ := range []string{store.ActionFeeding, store.ActionFrame, store.ActionBoxConfiguration, store.ActionMaintenance} {
		got, details := actionDetailsOut(store.Action{Type: typ, Date: time.Now()}, true)
		if got != store.ActionOther || details != (otherJSON{Type: store.ActionOther}) {
			t.Errorf("%s without details: %s %v", typ, got, details)
		}
	}
	if got, details := actionDetailsOut(store.Action{Type: store.ActionNote}, true); got != store.ActionNote || details != (noteJSON{Type: store.ActionNote}) {
		t.Errorf("note without notes: %s %v", got, details)
	}
}
