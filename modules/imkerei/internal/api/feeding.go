package api

import (
	"math"
	"strings"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

func ptr[T any](v T) *T { return &v }

// Limits of a feeding (the schema of Stockkarte has none).
const (
	maxFeedTypeLen = 100
	maxFeedUnitLen = 20
	maxFeedAmount  = 1e6
	maxDensity     = 2
	maxSugar       = 100
)

// feedingInput is feedingActionDetailsSchema of Stockkarte with the old
// and the v2 fields. amountG and sugarG are checked and then derived anew
// by the store, which also takes the feed type of one's own.
type feedingInput struct {
	Type          string   `json:"type"`
	FeedType      *string  `json:"feedType"`
	Amount        *float64 `json:"amount"`
	Unit          *string  `json:"unit"`
	Concentration *string  `json:"concentration"`
	FeedTypeID    *string  `json:"feedTypeId"`
	EnteredAmount *float64 `json:"enteredAmount"`
	EnteredUnit   *string  `json:"enteredUnit"`
	AmountG       *float64 `json:"amountG"`
	Density       *float64 `json:"density"`
	SugarContent  *float64 `json:"sugarContent"`
	SugarG        *float64 `json:"sugarG"`
	WaterAddedMl  *float64 `json:"waterAddedMl"`
}

// feeding validates in. Errors name fields, never values: feedType and
// concentration are free text. feedTypeId is a built-in id or a UUID,
// which the store checks against the feed types of the keeper.
func (in feedingInput) feeding() (store.Feeding, error) {
	const p = "details."
	switch {
	case in.FeedType == nil:
		return store.Feeding{}, badRequest(p + "feedType is required")
	case in.Amount == nil:
		return store.Feeding{}, badRequest(p + "amount is required")
	case in.Unit == nil:
		return store.Feeding{}, badRequest(p + "unit is required")
	}
	if n := utf8.RuneCountInString(*in.FeedType); n < 1 || n > maxFeedTypeLen {
		return store.Feeding{}, badRequest(p + "feedType must have 1 to 100 characters")
	}
	for _, t := range []struct {
		field string
		v     *string
	}{{"unit", in.Unit}, {"concentration", in.Concentration}} {
		if t.v != nil && utf8.RuneCountInString(*t.v) > maxFeedUnitLen {
			return store.Feeding{}, badRequest(p + t.field + " is too long")
		}
	}
	for _, n := range []struct {
		field    string
		v        *float64
		min, max float64
		open     bool // min itself is not allowed
	}{
		{"amount", in.Amount, 0, maxFeedAmount, true},
		{"enteredAmount", in.EnteredAmount, 0, maxFeedAmount, true},
		{"amountG", in.AmountG, 0, math.MaxFloat64, true},
		{"density", in.Density, 0, maxDensity, true},
		{"sugarContent", in.SugarContent, 0, maxSugar, false},
		{"sugarG", in.SugarG, 0, math.MaxFloat64, false},
		{"waterAddedMl", in.WaterAddedMl, 0, maxFeedAmount, false},
	} {
		if n.v == nil {
			continue
		}
		if v := *n.v; v < n.min || v > n.max || n.open && v == n.min {
			return store.Feeding{}, badRequest(p + n.field + " is out of range")
		}
	}
	if in.EnteredUnit != nil {
		if _, ok := store.FeedEntryUnit(*in.EnteredUnit); !ok {
			return store.Feeding{}, badRequest(p + "enteredUnit must be one of g, kg, ml, l")
		}
	}
	feedTypeID := in.FeedTypeID
	if feedTypeID != nil {
		if id := strings.ToLower(*feedTypeID); store.IsUUID(id) {
			feedTypeID = &id
		} else if _, ok := store.BuiltinFeedType(*feedTypeID); !ok {
			return store.Feeding{}, badRequest(p + "feedTypeId must be a built-in feed type or the UUID of an own one")
		}
	}
	return store.Feeding{
		FeedType: *in.FeedType, Amount: *in.Amount, Unit: *in.Unit, Concentration: in.Concentration, FeedTypeID: feedTypeID,
		EnteredAmount: in.EnteredAmount, EnteredUnit: in.EnteredUnit, Density: in.Density, SugarContent: in.SugarContent,
		WaterAddedMl: in.WaterAddedMl,
	}, nil
}

// feedingJSON is a feeding in an answer; empty optional fields are left
// out, as mapPrismaToDto has it.
type feedingJSON struct {
	Type          string   `json:"type"`
	FeedType      string   `json:"feedType"`
	Amount        float64  `json:"amount"`
	Unit          string   `json:"unit"`
	Concentration *string  `json:"concentration,omitempty"`
	FeedTypeID    *string  `json:"feedTypeId,omitempty"`
	EnteredAmount *float64 `json:"enteredAmount,omitempty"`
	EnteredUnit   *string  `json:"enteredUnit,omitempty"`
	AmountG       *float64 `json:"amountG,omitempty"`
	Density       *float64 `json:"density,omitempty"`
	SugarContent  *float64 `json:"sugarContent,omitempty"`
	SugarG        *float64 `json:"sugarG,omitempty"`
	WaterAddedMl  *float64 `json:"waterAddedMl,omitempty"`
}

// feedingOut is the feeding as stored. With convert, an amount in L or ml
// is shown as convertVolumeForUser of Stockkarte does for metric units:
// below 1 L in whole ml, else in L with two decimals.
func feedingOut(f store.Feeding, convert bool) feedingJSON {
	amount, unit := f.Amount, f.Unit
	if convert && (unit == "L" || unit == "ml") {
		liters := amount
		if unit == "ml" {
			liters = amount / 1000
		}
		if liters < 1 {
			amount, unit = math.Round(liters*1000), "ml"
		} else {
			amount, unit = math.Round(liters*100)/100, "L"
		}
	}
	concentration := f.Concentration
	if concentration != nil && *concentration == "" {
		concentration = nil
	}
	return feedingJSON{
		Type: store.ActionFeeding, FeedType: f.FeedType, Amount: amount, Unit: unit, Concentration: concentration,
		FeedTypeID: f.FeedTypeID, EnteredAmount: f.EnteredAmount, EnteredUnit: f.EnteredUnit, AmountG: f.AmountG,
		Density: f.Density, SugarContent: f.SugarContent, SugarG: f.SugarG, WaterAddedMl: f.WaterAddedMl,
	}
}
