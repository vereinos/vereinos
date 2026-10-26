package api

import (
	"math"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// TestBuiltinFeedTypeID: the cases of feeding-derivation.spec.ts.
func TestBuiltinFeedTypeID(t *testing.T) {
	s := func(v string) *string { return &v }
	for _, tc := range []struct {
		name string
		in   store.Feeding
		want string
	}{
		{"built-in feedTypeId", store.Feeding{FeedType: "SYRUP", FeedTypeID: s("APIINVERT")}, "APIINVERT"},
		{"id as feedType", store.Feeding{FeedType: "syrup_2_1"}, "SYRUP_2_1"},
		{"legacy type with concentration", store.Feeding{FeedType: "SYRUP", Concentration: s("3:2")}, "SYRUP_3_2"},
		{"legacy type without concentration", store.Feeding{FeedType: "syrup"}, "SYRUP_1_1"},
		{"legacy honey", store.Feeding{FeedType: "honey"}, "HONEY"},
		{"label", store.Feeding{FeedType: "Syrup 2:1"}, "SYRUP_2_1"},
		{"label 3:2", store.Feeding{FeedType: "Syrup 3:2"}, "SYRUP_3_2"},
		{"label with spaces and case", store.Feeding{FeedType: " dry sugar "}, "DRY_SUGAR"},
		{"label Apiinvert", store.Feeding{FeedType: "Apiinvert"}, "APIINVERT"},
		{"free text", store.Feeding{FeedType: "My mix"}, ""},
		{"long name", store.Feeding{FeedType: strings.Repeat("_", 50_000) + "x"}, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := builtinFeedTypeID(tc.in); got != tc.want {
				t.Errorf("builtinFeedTypeID = %q, want %q", got, tc.want)
			}
		})
	}
}

// TestDeriveFeeding: amountG and sugarG come from the module, from the
// feed type or the values the client sent for density and sugar.
func TestDeriveFeeding(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	s := func(v string) *string { return &v }
	near := func(got *float64, want float64) bool {
		return got != nil && math.Abs(*got-want) < 1e-6
	}
	for _, tc := range []struct {
		name            string
		in              store.Feeding
		amountG, sugarG *float64
		feedTypeID      *string
		enteredUnit     *string
	}{
		{"syrup 2:1, 2 l", store.Feeding{FeedType: "SYRUP_2_1", Amount: 2, Unit: "l"}, f(2660), f(1774.22), s("SYRUP_2_1"), s("l")},
		{"syrup 1:1, 2 L", store.Feeding{FeedType: "SYRUP_1_1", Amount: 2, Unit: "L"}, f(2460), f(1230), s("SYRUP_1_1"), s("l")},
		{"fondant by weight", store.Feeding{FeedType: "FONDANT", Amount: 1.5, Unit: "kg"}, f(1500), f(1320), s("FONDANT"), s("kg")},
		{"density of the client wins", store.Feeding{FeedType: "SYRUP_1_1", Amount: 2, Unit: "l", EnteredAmount: f(500),
			EnteredUnit: s("ml"), Density: f(1.3)}, f(650), f(325), s("SYRUP_1_1"), s("ml")},
		{"amountG of the client is replaced", store.Feeding{FeedType: "Candy", Amount: 400, Unit: "g", AmountG: f(1), SugarG: f(1)},
			f(400), f(400), s("CANDY"), s("g")},
		{"free text by weight", store.Feeding{FeedType: "My mix", Amount: 3, Unit: "kg"}, f(3000), nil, nil, s("kg")},
		{"free text by volume: no density", store.Feeding{FeedType: "My mix", Amount: 2, Unit: "l", AmountG: f(5)}, nil, nil, nil, s("l")},
		{"solid feed by volume", store.Feeding{FeedType: "FONDANT", Amount: 2, Unit: "l"}, nil, nil, s("FONDANT"), s("l")},
		{"unknown unit", store.Feeding{FeedType: "HONEY", Amount: 2, Unit: "jars"}, nil, nil, s("HONEY"), nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := deriveFeeding(tc.in)
			if (got.AmountG == nil) != (tc.amountG == nil) || tc.amountG != nil && !near(got.AmountG, *tc.amountG) {
				t.Errorf("amountG = %v, want %v", deref(got.AmountG), deref(tc.amountG))
			}
			if (got.SugarG == nil) != (tc.sugarG == nil) || tc.sugarG != nil && !near(got.SugarG, *tc.sugarG) {
				t.Errorf("sugarG = %v, want %v", deref(got.SugarG), deref(tc.sugarG))
			}
			if deref(got.FeedTypeID) != deref(tc.feedTypeID) || deref(got.EnteredUnit) != deref(tc.enteredUnit) {
				t.Errorf("feedTypeId %v, enteredUnit %v", deref(got.FeedTypeID), deref(got.EnteredUnit))
			}
			if got.EnteredAmount == nil {
				t.Error("enteredAmount not set")
			}
		})
	}
}

func deref[T any](p *T) any {
	if p == nil {
		return nil
	}
	return *p
}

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
