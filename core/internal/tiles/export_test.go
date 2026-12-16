package tiles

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
	tile := func(account, module, content, expires string) {
		exec(`INSERT INTO module_tiles (account_id, module_id, type, content, updated_at, expires_at) VALUES (?, ?, 'count', ?, '2026-11-01T10:00:00Z', ?)`,
			account, module, content, expires)
	}
	tile(anna, "imkerei", `{"count":3}`, "2026-11-02T10:00:00Z")
	// Expired, not purged yet: still stored, so still in the report.
	tile(anna, "chat", `{"count":1}`, "2026-01-01T10:00:00Z")
	tile(bert, "imkerei", `{"count":7}`, "2026-11-02T10:00:00Z")

	tests := []struct {
		name    string
		account string
		want    []string
	}{
		{"anna", anna, []string{`chat {"count":1}`, `imkerei {"count":3}`}},
		{"bert", bert, []string{`imkerei {"count":7}`}},
		{"nothing", empty, nil},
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
			for i, w := range tc.want {
				if g := got[i].Module + " " + string(got[i].Content); g != w || got[i].Type != "count" || got[i].UpdatedAt.IsZero() || got[i].ExpiresAt.IsZero() {
					t.Errorf("tile %d = %+v, want %s", i, got[i], w)
				}
			}
		})
	}
}
