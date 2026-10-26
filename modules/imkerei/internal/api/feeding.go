package api

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// feedSpec is a built-in feed type (FeedTypeSpec of Stockkarte's
// feeding.ts): density in g/ml at about 20 °C, nil for solid feeds that
// are weighed, and sugar in % by weight.
type feedSpec struct {
	id, label string
	density   *float64
	sugar     float64
}

func ptr[T any](v T) *T { return &v }

// builtinFeedTypes are BUILTIN_FEED_TYPES of Stockkarte with their
// literature values. Feed types of one's own come later.
var builtinFeedTypes = []feedSpec{
	{"SYRUP_1_1", "Syrup 1:1", ptr(1.23), 50},
	{"SYRUP_3_2", "Syrup 3:2", ptr(1.31), 61.5},
	{"SYRUP_2_1", "Syrup 2:1", ptr(1.33), 66.7},
	{"APIINVERT", "Apiinvert", ptr(1.28), 72.7},
	{"FONDANT", "Fondant", nil, 88},
	{"CANDY", "Candy", nil, 100},
	{"DRY_SUGAR", "Dry sugar", nil, 100},
	{"HONEY", "Honey", ptr(1.42), 80},
	{"POLLEN_PATTY", "Pollen patty", nil, 0},
	{"PROTEIN_CANDY", "Protein candy", nil, 0},
}

func builtinFeedType(id string) (feedSpec, bool) {
	i := slices.IndexFunc(builtinFeedTypes, func(f feedSpec) bool { return f.id == id })
	if i < 0 {
		return feedSpec{}, false
	}
	return builtinFeedTypes[i], true
}

// feedUnit is a unit of FEED_ENTRY_UNITS with its grams, or millilitres
// for a volume, which needs the density.
type feedUnit struct {
	unit   string
	factor float64
	volume bool
}

var feedEntryUnits = []feedUnit{{"g", 1, false}, {"kg", 1000, false}, {"ml", 1, true}, {"l", 1000, true}}

func feedEntryUnit(unit string) (feedUnit, bool) {
	i := slices.IndexFunc(feedEntryUnits, func(u feedUnit) bool { return u.unit == unit })
	if i < 0 {
		return feedUnit{}, false
	}
	return feedEntryUnits[i], true
}

// toIDForm is "Syrup 2:1" → "SYRUP_2_1": runs of other characters split
// the name.
func toIDForm(name string) string {
	return strings.Join(strings.FieldsFunc(strings.ToUpper(name), func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < '0' || r > '9')
	}), "_")
}

// legacyFeedType is legacyFeedToBuiltinId of Stockkarte: an old feed
// type with its concentration.
func legacyFeedType(feedType string, concentration *string) string {
	switch strings.ToUpper(feedType) {
	case "SYRUP":
		switch {
		case concentration != nil && *concentration == "2:1":
			return "SYRUP_2_1"
		case concentration != nil && *concentration == "3:2":
			return "SYRUP_3_2"
		}
		return "SYRUP_1_1"
	case "HONEY", "CANDY", "POLLEN_PATTY", "PROTEIN_CANDY":
		return strings.ToUpper(feedType)
	}
	return ""
}

// builtinFeedTypeID is builtinFeedTypeId of Stockkarte: the built-in feed
// type a feeding names by feedTypeId, by feedType as an id (SYRUP_2_1) or
// a label ("Syrup 2:1", any case), or as an old type with its
// concentration (SYRUP + 3:2). "" for a feed of free text.
func builtinFeedTypeID(f store.Feeding) string {
	if f.FeedTypeID != nil {
		if spec, ok := builtinFeedType(*f.FeedTypeID); ok {
			return spec.id
		}
		return ""
	}
	if spec, ok := builtinFeedType(toIDForm(f.FeedType)); ok {
		return spec.id
	}
	name := strings.TrimSpace(f.FeedType)
	for _, spec := range builtinFeedTypes {
		if strings.EqualFold(spec.label, name) {
			return spec.id
		}
	}
	return legacyFeedType(f.FeedType, f.Concentration)
}

// deriveFeeding is deriveFeeding of Stockkarte: it fills the v2 fields
// from the feed type, unless the client sent density or sugar content.
// Unlike there, amountG and sugarG always come from the module: values of
// the client are dropped, also where they cannot be derived (a volume
// without density, a feed of free text), so reports add up only what the
// module computed.
func deriveFeeding(f store.Feeding) store.Feeding {
	id := builtinFeedTypeID(f)
	spec, known := builtinFeedType(id)
	if f.FeedTypeID == nil && known {
		f.FeedTypeID = &spec.id
	}
	if f.EnteredAmount == nil {
		f.EnteredAmount = ptr(f.Amount)
	}
	if f.EnteredUnit == nil {
		if u, ok := feedEntryUnit(strings.ToLower(strings.TrimSpace(f.Unit))); ok {
			f.EnteredUnit = &u.unit
		}
	}
	if f.Density == nil && known && spec.density != nil {
		f.Density = ptr(*spec.density)
	}
	if f.SugarContent == nil && known {
		f.SugarContent = ptr(spec.sugar)
	}
	f.AmountG, f.SugarG = nil, nil
	if f.EnteredUnit != nil {
		u, _ := feedEntryUnit(*f.EnteredUnit)
		switch {
		case !u.volume:
			f.AmountG = ptr(*f.EnteredAmount * u.factor)
		case f.Density != nil:
			f.AmountG = ptr(*f.EnteredAmount * u.factor * *f.Density)
		}
	}
	if f.AmountG != nil && f.SugarContent != nil {
		f.SugarG = ptr(*f.AmountG * *f.SugarContent / 100)
	}
	return f
}

// Limits of a feeding (the schema of Stockkarte has none).
const (
	maxFeedTypeLen = 100
	maxFeedUnitLen = 20
	maxFeedAmount  = 1e6
	maxDensity     = 2
	maxSugar       = 100
)

// feedingInput is feedingActionDetailsSchema of Stockkarte with the old
// and the v2 fields. amountG and sugarG are checked and then derived anew.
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
// concentration are free text.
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
		if _, ok := feedEntryUnit(*in.EnteredUnit); !ok {
			return store.Feeding{}, badRequest(p + "enteredUnit must be one of g, kg, ml, l")
		}
	}
	if in.FeedTypeID != nil {
		if store.IsUUID(strings.ToLower(*in.FeedTypeID)) {
			return store.Feeding{}, badRequest(p + "feedTypeId: custom feed types are not supported yet")
		}
		if _, ok := builtinFeedType(*in.FeedTypeID); !ok {
			return store.Feeding{}, badRequest(p + "feedTypeId must be a built-in feed type")
		}
	}
	return deriveFeeding(store.Feeding{
		FeedType: *in.FeedType, Amount: *in.Amount, Unit: *in.Unit, Concentration: in.Concentration, FeedTypeID: in.FeedTypeID,
		EnteredAmount: in.EnteredAmount, EnteredUnit: in.EnteredUnit, Density: in.Density, SugarContent: in.SugarContent,
		WaterAddedMl: in.WaterAddedMl,
	}), nil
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
