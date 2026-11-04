package push

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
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
	p256dh, auth := bytes.Repeat([]byte{4}, 65), bytes.Repeat([]byte{9}, 16)
	device := func(id, account, endpoint, label, success string) {
		var s any
		if success != "" {
			s = success
		}
		exec(`INSERT INTO push_subscriptions (id, account_id, endpoint, p256dh, auth, lang, label, created_at, last_seen_at, last_success_at)
			VALUES (?, ?, ?, ?, ?, 'de', ?, '2026-11-01T10:00:00Z', '2026-11-03T10:00:00Z', ?)`, id, account, endpoint, p256dh, auth, label, s)
	}
	device("20000000-0000-4000-8000-000000000001", anna, "https://fcm.googleapis.com/fcm/send/SECRETPATH-anna", "Firefox auf Android", "2026-11-02T10:00:00Z")
	device("20000000-0000-4000-8000-000000000002", bert, "https://updates.push.services.mozilla.com/wpush/v2/SECRETPATH-bert", "Safari", "")
	exec(`INSERT INTO notifications (seq, id, account_id, source, kind, importance, title, url, created_at)
		VALUES (1, '10000000-0000-4000-8000-000000000001', ?, 'imkerei', 'feed', 'normal', '{"de":"x"}', '/', '2026-11-01T10:00:00Z')`, anna)
	exec(`INSERT INTO push_queue (notification_seq, subscription_id, next_at, created_at) VALUES (1, '20000000-0000-4000-8000-000000000001', '2026-11-01T10:00:00Z', '2026-11-01T10:00:00Z')`)

	tests := []struct {
		name, account, label, host string
		devices, queued            int
	}{
		{"anna", anna, "Firefox auf Android", "fcm.googleapis.com", 1, 1},
		{"bert", bert, "Safari", "updates.push.services.mozilla.com", 1, 0},
		{"nothing", empty, "", "", 0, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExportOf(t.Context(), st, tc.account)
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Devices) != tc.devices || got.Queued != tc.queued || got.Counts()["push_queued"] != tc.queued {
				t.Fatalf("export = %+v", got)
			}
			if tc.devices == 0 {
				return
			}
			if d := got.Devices[0]; d.Label != tc.label || d.PushService != tc.host || d.Lang != "de" || d.LastSeenAt.IsZero() {
				t.Fatalf("device = %+v", d)
			}
			raw, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{"SECRETPATH", "p256dh", "auth", "endpoint", "BAQEBAQE", "CQkJCQkJ"} {
				if strings.Contains(string(raw), secret) {
					t.Errorf("export holds %q: %s", secret, raw)
				}
			}
		})
	}
}
