package notify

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
	add := func(id, account, title, text, read string) {
		var tx, rd any
		if text != "" {
			tx = text
		}
		if read != "" {
			rd = read
		}
		exec(`INSERT INTO notifications (id, account_id, source, kind, importance, title, text, url, created_at, read_at)
			VALUES (?, ?, 'imkerei', 'feed', 'high', ?, ?, '/imkerei', '2026-11-01T10:00:00Z', ?)`, id, account, title, tx, rd)
	}
	add("10000000-0000-4000-8000-000000000001", anna, `{"de":"Füttern","en":"Feed"}`, `{"de":"Heute","en":"Today"}`, "2026-11-02T10:00:00Z")
	add("10000000-0000-4000-8000-000000000002", anna, `{"de":"Zweite"}`, "", "")
	add("10000000-0000-4000-8000-000000000003", bert, `{"de":"Fremd"}`, "", "")
	exec(`INSERT INTO notification_mutes (account_id, source, kind) VALUES (?, 'imkerei', '*'), (?, 'chat', 'mention')`, anna, bert)
	exec(`INSERT INTO notification_keys (source, key, created_at) VALUES ('imkerei', 'k1', '2026-11-01T10:00:00Z')`)

	tests := []struct {
		name          string
		account       string
		notifications []string
		mutes         []ExportMute
	}{
		{"anna", anna, []string{"Füttern", "Zweite"}, []ExportMute{{Source: "imkerei", Kind: "*"}}},
		{"bert", bert, []string{"Fremd"}, []ExportMute{{Source: "chat", Kind: "mention"}}},
		{"nothing", empty, nil, nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExportOf(t.Context(), st, tc.account)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Notifications) != len(tc.notifications) || len(got.Mutes) != len(tc.mutes) {
				t.Fatalf("export = %+v", got)
			}
			for i, title := range tc.notifications {
				if got.Notifications[i].Title["de"] != title {
					t.Errorf("notification %d = %+v", i, got.Notifications[i])
				}
			}
			for i, m := range tc.mutes {
				if got.Mutes[i] != m {
					t.Errorf("mute %d = %+v", i, got.Mutes[i])
				}
			}
			if c := got.Counts(); c["notifications"] != len(tc.notifications) || c["mutes"] != len(tc.mutes) {
				t.Errorf("counts = %v", c)
			}
		})
	}
	got, _ := ExportOf(t.Context(), st, anna)
	first := got.Notifications[0]
	if first.Text["en"] != "Today" || first.ReadAt == nil || first.Importance != "high" || first.URL != "/imkerei" || first.CreatedAt.IsZero() ||
		got.Notifications[1].ReadAt != nil || got.Notifications[1].Text != nil {
		t.Fatalf("notifications = %+v", got.Notifications)
	}
}
