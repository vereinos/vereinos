package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/store"
)

// The kinds of provides.exports in module.json, served by
// GET /vos/club-export/{kind} (vos-club-export.v1, sdk/pflicht-endpunkte.md).
const kindHives = "hives"

// clubExportRows is the most rows of a page; clubExportBytes is about the
// most bytes of its rows, well below the 4 MiB of the contract, as long
// notes can make rows large.
const (
	clubExportRows  = 500
	clubExportBytes = 3 << 20
)

type clubExportJSON struct {
	Contract string  `json:"contract"`
	Module   string  `json:"module"`
	Kind     string  `json:"kind"`
	Total    int     `json:"total"`
	Rows     [][]any `json:"rows"`
	Next     *string `json:"next"`
}

// clubExport answers a page of the hive list of the account behind
// subject for the export wizard of the core: exactly the hives it sees in
// the surface, its own apiaries and, while the directory is fresh, those
// shared with it.
func (s *server) clubExport(w http.ResponseWriter, r *http.Request) {
	kind := r.PathValue("kind")
	if kind != kindHives {
		vosError(w, http.StatusNotFound, "not_found")
		return
	}
	sub, ok := subject(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	cols, cursors := q["columns"], q["cursor"]
	if len(cols) != 1 || len(cursors) > 1 || (len(cursors) == 1 && cursors[0] == "") {
		vosError(w, http.StatusBadRequest, "invalid")
		return
	}
	cursor := ""
	if len(cursors) == 1 {
		cursor = cursors[0]
	}
	_, fresh := s.Directory.Current(r.Context())
	page, err := s.Store.HiveExport(r.Context(), store.Actor{Sub: sub, Shares: fresh}, strings.Split(cols[0], ","), cursor, clubExportRows)
	if errors.Is(err, store.ErrInvalidColumns) || errors.Is(err, store.ErrInvalidCursor) {
		vosError(w, http.StatusBadRequest, "invalid")
		return
	}
	if err != nil {
		s.vosFail(w, r, err)
		return
	}
	out := clubExportJSON{Contract: "vos-club-export.v1", Module: s.ModuleID, Kind: kind, Total: page.Total, Rows: [][]any{}}
	size := 0
	for i, row := range page.Rows {
		b, err := json.Marshal(row.Cells)
		if err != nil {
			s.vosFail(w, r, err)
			return
		}
		// At least one row, so every page moves on.
		if size += len(b) + 1; i > 0 && size > clubExportBytes {
			out.Next = &page.Rows[i-1].Cursor
			break
		}
		out.Rows = append(out.Rows, row.Cells)
	}
	if out.Next == nil && page.More {
		out.Next = &page.Rows[len(page.Rows)-1].Cursor
	}
	writeJSON(w, http.StatusOK, out)
}
