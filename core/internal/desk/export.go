package desk

import (
	"context"
	"fmt"

	"github.com/vereinos/vereinos/core/internal/store"
)

// ExportTile is one tile of the account's desk layout, for the access
// report (Art. 15 GDPR, docs/datenschutz/auskunft.md).
type ExportTile struct {
	Tile     string `json:"tile"`
	Position int    `json:"position"`
	Hidden   bool   `json:"hidden"`
}

// ExportOf reads the desk layout of the account in its order. It only
// reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) ([]ExportTile, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT tile_id, position, hidden FROM desk_tiles WHERE account_id = ? ORDER BY position`, accountID)
	if err != nil {
		return nil, fmt.Errorf("desk: export: %w", err)
	}
	defer rows.Close()
	out := []ExportTile{}
	for rows.Next() {
		var t ExportTile
		if err := rows.Scan(&t.Tile, &t.Position, &t.Hidden); err != nil {
			return nil, fmt.Errorf("desk: export: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("desk: export: %w", err)
	}
	return out, nil
}
