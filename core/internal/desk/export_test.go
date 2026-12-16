package desk

import (
	"testing"

	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func TestExportOf(t *testing.T) {
	st := storetest.New(t)
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := st.DB().Exec(q, args...); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	const anna, bert, empty = "00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "00000000-0000-4000-8000-000000000003"
	for _, id := range []string{anna, bert, empty} {
		exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`, id)
	}
	exec(`INSERT INTO desk_tiles (account_id, tile_id, position, hidden) VALUES (?, 'core.calendar', 1, 1), (?, 'core.inbox', 0, 0), (?, 'core.notifications', 0, 0)`, anna, anna, bert)

	tests := []struct {
		name    string
		account string
		want    []ExportTile
	}{
		{"anna", anna, []ExportTile{{Tile: "core.inbox", Position: 0}, {Tile: "core.calendar", Position: 1, Hidden: true}}},
		{"bert", bert, []ExportTile{{Tile: "core.notifications"}}},
		{"nothing", empty, []ExportTile{}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExportOf(t.Context(), st, tc.account)
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != len(tc.want) || got == nil {
				t.Fatalf("tiles = %+v", got)
			}
			for i := range got {
				if got[i] != tc.want[i] {
					t.Errorf("tile %d = %+v, want %+v", i, got[i], tc.want[i])
				}
			}
		})
	}
}
