package counters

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
	for _, m := range []string{"chat", "talk"} {
		exec(`INSERT INTO oidc_clients (id, manifest, redirect_uris, secret_sha256, created_at, updated_at)
			VALUES (?, '{}', '["https://x.verein.example/callback"]', zeroblob(32), '2026-10-24T09:00:00Z', '2026-10-24T09:00:00Z')`, m)
	}
	counter := func(account, module string, unread int) {
		exec(`INSERT INTO module_counters (account_id, module_id, counter, unread, updated_at, expires_at)
			VALUES (?, ?, 'chat', ?, '2026-11-01T10:00:00Z', '2026-11-08T10:00:00Z')`, account, module, unread)
	}
	counter(anna, "talk", 4)
	counter(anna, "chat", 2)
	counter(bert, "chat", 9)

	tests := []struct {
		name    string
		account string
		want    []string
		unread  []int
	}{
		{"anna", anna, []string{"chat", "talk"}, []int{2, 4}},
		{"bert", bert, []string{"chat"}, []int{9}},
		{"nothing", empty, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExportOf(t.Context(), st, tc.account)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Counters) != len(tc.want) || got.Counters == nil || got.Counts()["counters"] != len(tc.want) {
				t.Fatalf("export = %+v", got)
			}
			for i, m := range tc.want {
				if c := got.Counters[i]; c.Module != m || c.Unread != tc.unread[i] || c.Counter != "chat" || c.ExpiresAt.IsZero() {
					t.Errorf("counter %d = %+v", i, c)
				}
			}
		})
	}
}
