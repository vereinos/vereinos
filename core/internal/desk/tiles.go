package desk

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strconv"
)

// Limits of PUT TilesPath.
const (
	MaxTiles     = 200
	maxTilesBody = 16 << 10
)

// Tile is the setting of one tile of an account. Its place is its index
// in the list.
type Tile struct {
	ID     string `json:"id"`
	Hidden bool   `json:"hidden"`
}

// Field error codes of PUT TilesPath.
const (
	CodeRequired  = "required"
	CodeInvalid   = "invalid"
	CodeDuplicate = "duplicate"
	CodeTooMany   = "too_many"
	CodeTooLarge  = "too_large"
)

// tiles returns the stored tiles of accountID in order.
func (h *Handler) tiles(ctx context.Context, accountID string) ([]Tile, error) {
	rows, err := h.st.DB().QueryContext(ctx,
		`SELECT tile_id, hidden FROM desk_tiles WHERE account_id = ? ORDER BY position`, accountID)
	if err != nil {
		return nil, fmt.Errorf("desk: tiles: %w", err)
	}
	defer rows.Close()
	out := []Tile{}
	for rows.Next() {
		var t Tile
		if err := rows.Scan(&t.ID, &t.Hidden); err != nil {
			return nil, fmt.Errorf("desk: tiles: %w", err)
		}
		out = append(out, t)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("desk: tiles: %w", err)
	}
	return out, nil
}

// setTiles replaces the tiles of accountID in one transaction.
func (h *Handler) setTiles(ctx context.Context, accountID string, tiles []Tile) error {
	return h.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM desk_tiles WHERE account_id = ?`, accountID); err != nil {
			return fmt.Errorf("desk: set tiles: %w", err)
		}
		for i, t := range tiles {
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO desk_tiles (account_id, tile_id, position, hidden) VALUES (?, ?, ?, ?)`,
				accountID, t.ID, i, t.Hidden); err != nil {
				return fmt.Errorf("desk: set tiles: %w", err)
			}
		}
		return nil
	})
}

// checkTiles returns the field errors of a tile list, keyed "tiles" or
// "tiles.<index>.id".
func checkTiles(tiles []Tile) map[string]string {
	fields := map[string]string{}
	if len(tiles) > MaxTiles {
		fields["tiles"] = CodeTooMany
		return fields
	}
	seen := map[string]bool{}
	for i, t := range tiles {
		key := "tiles." + strconv.Itoa(i) + ".id"
		switch {
		case t.ID == "":
			fields[key] = CodeRequired
		case !idPattern.MatchString(t.ID):
			fields[key] = CodeInvalid
		case seen[t.ID]:
			fields[key] = CodeDuplicate
		}
		seen[t.ID] = true
	}
	return fields
}

type tilesJSON struct {
	// A pointer, so a missing list is told apart from an empty one.
	Tiles *[]Tile `json:"tiles"`
}

// putTiles replaces the tile list of the signed-in account. It is a
// personal setting and not audited.
func (h *Handler) putTiles(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return
	}
	var body tilesJSON
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxTilesBody))
	dec.DisallowUnknownFields()
	err = dec.Decode(&body)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"tiles": CodeTooLarge})
		return
	}
	if err != nil {
		// The decoder's message may quote the input, so it is not passed on.
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return
	}
	if body.Tiles == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"tiles": CodeRequired})
		return
	}
	tiles := *body.Tiles
	if fields := checkTiles(tiles); len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	if err := h.setTiles(r.Context(), p.ID, tiles); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]Tile{"tiles": tiles})
}
