package tiles

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// ExportTile is the tile data a module stored for the account, for the
// access report (Art. 15 GDPR, docs/datenschutz/auskunft.md); expired rows
// the purge has not deleted yet included.
type ExportTile struct {
	Module    string          `json:"module"`
	Type      string          `json:"type"`
	Content   json.RawMessage `json:"content"`
	UpdatedAt time.Time       `json:"updated_at"`
	ExpiresAt time.Time       `json:"expires_at"`
}

// ExportOf reads every tile data row of the account. It only reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) ([]ExportTile, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT module_id, type, content, updated_at, expires_at FROM module_tiles
		WHERE account_id = ? ORDER BY module_id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("tiles: export: %w", err)
	}
	defer rows.Close()
	out := []ExportTile{}
	for rows.Next() {
		var t ExportTile
		var content, updated, expires string
		if err := rows.Scan(&t.Module, &t.Type, &content, &updated, &expires); err != nil {
			return nil, fmt.Errorf("tiles: export: %w", err)
		}
		t.Content = json.RawMessage(content)
		if t.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
			return nil, fmt.Errorf("tiles: export: %w", err)
		}
		if t.ExpiresAt, err = time.Parse(time.RFC3339, expires); err != nil {
			return nil, fmt.Errorf("tiles: export: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("tiles: export: %w", err)
	}
	return out, nil
}
