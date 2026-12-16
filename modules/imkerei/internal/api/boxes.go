package api

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/imkerei/internal/session"
	"github.com/vereinos/vereinos/modules/imkerei/internal/store"
)

// Limits of the boxes of a hive.
const (
	maxBoxes      = 20
	maxBoxNumber  = 1000 // position, frameCount, maxFrameCount
	boxTypeList   = "BROOD, HONEY, FEEDER"
	variantCustom = "CUSTOM"
)

var boxTypes = []string{store.BoxBrood, store.BoxHoney, store.BoxFeeder}

// hiveSystems are HIVE_SYSTEM_VARIANTS of Stockkarte (box.schema.ts): the
// variants of one system share the frame width and combine in one hive.
var hiveSystems = [][]string{
	{"LANGSTROTH_DEEP", "LANGSTROTH_MEDIUM", "LANGSTROTH_SHALLOW"},
	{"NATIONAL_DEEP", "NATIONAL_SHALLOW"},
	{"B_DEEP", "B_SHALLOW"},
	{"DADANT"},
	{"WARRE"},
	{"TOP_BAR"},
	{"DEUTSCH_NORMAL", "DEUTSCH_NORMAL_1_5", "DEUTSCH_NORMAL_FLAT", "DEUTSCH_NORMAL_HALF"},
	{"ZANDER", "ZANDER_1_5", "ZANDER_FLAT", "ZANDER_HALF"},
	{variantCustom},
}

// boxVariants are the 19 values of BoxVariantEnum.
var boxVariants = slices.Concat(hiveSystems...)

// systemOf returns the variants of the system of variant.
func systemOf(variant string) []string {
	for _, sys := range hiveSystems {
		if slices.Contains(sys, variant) {
			return sys
		}
	}
	return []string{variantCustom}
}

// isVariantCompatible is the function of Stockkarte: a box fits the main
// box (position 0) if both belong to one system; CUSTOM fits everything.
func isVariantCompatible(main, variant string) bool {
	if main == variantCustom || variant == variantCustom {
		return true
	}
	return slices.Contains(systemOf(main), variant)
}

var hexColor = regexp.MustCompile(`^#([A-Fa-f0-9]{6}|[A-Fa-f0-9]{3})$`)

// boxJSON is boxSchema of Stockkarte; frameSize is the built-in size of
// frameSizeId.
type boxJSON struct {
	ID            string         `json:"id"`
	Position      int            `json:"position"`
	FrameCount    int            `json:"frameCount"`
	MaxFrameCount int            `json:"maxFrameCount"`
	HasExcluder   bool           `json:"hasExcluder"`
	Color         *string        `json:"color,omitempty"`
	AddedAt       string         `json:"addedAt"`
	Type          string         `json:"type"`
	Variant       *string        `json:"variant,omitempty"`
	FrameSizeID   *string        `json:"frameSizeId,omitempty"`
	FrameSize     *frameSizeJSON `json:"frameSize,omitempty"`
	Winterized    bool           `json:"winterized"`
}

func boxOut(b store.Box, withSize bool) boxJSON {
	out := boxJSON{
		ID: b.ID, Position: b.Position, FrameCount: b.FrameCount, MaxFrameCount: b.MaxFrameCount, HasExcluder: b.HasExcluder,
		Color: b.Color, AddedAt: store.FormatTime(b.AddedAt), Type: b.Type, Variant: b.Variant, FrameSizeID: b.FrameSizeID,
		Winterized: b.Winterized,
	}
	if withSize && b.FrameSizeID != nil {
		if f, ok := frameSize(*b.FrameSizeID); ok {
			out.FrameSize = &f
		}
	}
	return out
}

func boxesOut(list []store.Box, withSize bool) []boxJSON {
	out := make([]boxJSON, 0, len(list))
	for _, b := range list {
		out = append(out, boxOut(b, withSize))
	}
	return out
}

// boxInput is boxSchema of Stockkarte.
type boxInput struct {
	ID            *string `json:"id"`
	Position      *int    `json:"position"`
	FrameCount    *int    `json:"frameCount"`
	HasExcluder   *bool   `json:"hasExcluder"`
	Type          *string `json:"type"`
	MaxFrameCount *int    `json:"maxFrameCount"`
	Variant       *string `json:"variant"`
	FrameSizeID   *string `json:"frameSizeId"`
	Color         *string `json:"color"`
	AddedAt       *string `json:"addedAt"`
	Winterized    *bool   `json:"winterized"`
}

// parseBoxes validates the boxes of a hive: at most maxBoxes, each
// position once, every variant compatible with the one at position 0
// (updateBoxes of Stockkarte), frameSizeId a built-in size. Errors name
// fields, never values.
func parseBoxes(in []boxInput) ([]store.Box, error) {
	if len(in) > maxBoxes {
		return nil, badRequest(fmt.Sprintf("a hive has at most %d boxes", maxBoxes))
	}
	out := make([]store.Box, 0, len(in))
	positions := map[int]bool{}
	for i, b := range in {
		field := "boxes[" + strconv.Itoa(i) + "]."
		box, err := b.box(field)
		if err != nil {
			return nil, err
		}
		if positions[box.Position] {
			return nil, badRequest(field + "position is taken by another box")
		}
		positions[box.Position] = true
		out = append(out, box)
	}
	main := slices.IndexFunc(out, func(b store.Box) bool { return b.Position == 0 && b.Variant != nil })
	if main >= 0 {
		var wrong []string
		for _, b := range out {
			if b.Position != 0 && b.Variant != nil && !isVariantCompatible(*out[main].Variant, *b.Variant) {
				wrong = append(wrong, strconv.Itoa(b.Position))
			}
		}
		if wrong != nil {
			return nil, badRequest("Boxes at positions " + strings.Join(wrong, ", ") +
				" are not compatible with the main box variant (" + *out[main].Variant + ")")
		}
	}
	return out, nil
}

func (b boxInput) box(field string) (store.Box, error) {
	out := store.Box{MaxFrameCount: store.DefaultMaxFrameCount}
	switch {
	case b.Position == nil:
		return out, badRequest(field + "position is required")
	case b.FrameCount == nil:
		return out, badRequest(field + "frameCount is required")
	case b.HasExcluder == nil:
		return out, badRequest(field + "hasExcluder is required")
	case b.Type == nil:
		return out, badRequest(field + "type is required")
	}
	if b.ID != nil {
		out.ID = strings.ToLower(*b.ID)
		if !store.IsUUID(out.ID) {
			return out, badRequest(field + "id must be a UUID")
		}
	}
	out.Position, out.FrameCount, out.HasExcluder = *b.Position, *b.FrameCount, *b.HasExcluder
	if out.Position < 0 || out.Position > maxBoxNumber {
		return out, badRequest(field + "position is out of range")
	}
	if out.FrameCount < 0 || out.FrameCount > maxBoxNumber {
		return out, badRequest(field + "frameCount is out of range")
	}
	if b.MaxFrameCount != nil {
		if *b.MaxFrameCount < 1 || *b.MaxFrameCount > maxBoxNumber {
			return out, badRequest(field + "maxFrameCount is out of range")
		}
		out.MaxFrameCount = *b.MaxFrameCount
	}
	if !slices.Contains(boxTypes, *b.Type) {
		return out, badRequest(field + "type must be one of " + boxTypeList)
	}
	out.Type = *b.Type
	if b.Variant != nil {
		if !slices.Contains(boxVariants, *b.Variant) {
			return out, badRequest(field + "variant is not a known box variant")
		}
		out.Variant = b.Variant
	}
	if b.FrameSizeID != nil {
		id := strings.ToLower(*b.FrameSizeID)
		if _, ok := frameSize(id); !ok {
			return out, badRequest(field + "frameSizeId is not a known frame size")
		}
		out.FrameSizeID = &id
	}
	if b.Color != nil {
		if !hexColor.MatchString(*b.Color) {
			return out, badRequest(field + "color must be a hex color")
		}
		out.Color = b.Color
	}
	if b.AddedAt != nil {
		t, err := parseDate(*b.AddedAt)
		if err != nil {
			return out, badRequest(field + "addedAt must be an ISO 8601 date-time")
		}
		out.AddedAt = t
	}
	if b.Winterized != nil {
		out.Winterized = *b.Winterized
	}
	return out, nil
}

// parseDate reads an ISO 8601 date-time with Z or an offset, from 1900 to
// 2200.
func parseDate(s string) (time.Time, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return time.Time{}, err
	}
	if t.Year() < 1900 || t.Year() > 2200 {
		return time.Time{}, fmt.Errorf("year %d out of range", t.Year())
	}
	return t.UTC(), nil
}

// replaceBoxes is PUT /api/hives/{id}/boxes: all boxes of the hive are
// replaced. The answer is the hive as GET /api/hives/{id} has it.
func (s *server) replaceBoxes(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Boxes *[]boxInput `json:"boxes"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Boxes == nil {
		s.fail(w, r, badRequest("boxes is required"))
		return
	}
	boxes, err := parseBoxes(*in.Boxes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h, err := s.Store.ReplaceBoxes(r.Context(), s.actor(r, sess), r.PathValue("id"), boxes)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, hiveOut(h))
}
