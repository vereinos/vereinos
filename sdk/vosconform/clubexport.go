package vosconform

import (
	"encoding/json"
	"fmt"
)

// ClubExport is the contract of a page of the optional endpoint
// GET /vos/club-export/{kind} of a module with provides.exports.
const ClubExport = "vos-club-export.v1"

// Limits of a page of vos-club-export.v1 beyond its schema.
const (
	// MaxClubExportPage is the most bytes of one page.
	MaxClubExportPage = 4 << 20
	// MaxClubExportRows is the most rows of one page.
	MaxClubExportRows = 1000
)

// ValidateClubExport checks a page of GET /vos/club-export/{kind}: at most
// MaxClubExportPage bytes, the schema of ClubExport, module and kind as
// asked for and exactly columns cells in every row. Like Validate, its
// errors never hold a value of body.
func ValidateClubExport(body []byte, module, kind string, columns int) error {
	if len(body) > MaxClubExportPage {
		return fmt.Errorf("%s: more than %d bytes", ClubExport, MaxClubExportPage)
	}
	if err := Validate(ClubExport, body); err != nil {
		return err
	}
	var page struct {
		Module string              `json:"module"`
		Kind   string              `json:"kind"`
		Rows   [][]json.RawMessage `json:"rows"`
	}
	if err := json.Unmarshal(body, &page); err != nil {
		return fmt.Errorf("%s: %w", ClubExport, err)
	}
	switch {
	case page.Module != module:
		return fmt.Errorf("%s: $.module: not the module asked", ClubExport)
	case page.Kind != kind:
		return fmt.Errorf("%s: $.kind: not the kind asked", ClubExport)
	}
	for i, row := range page.Rows {
		if len(row) != columns {
			return fmt.Errorf("%s: $.rows[%d]: %d cells, want %d", ClubExport, i, len(row), columns)
		}
	}
	return nil
}
