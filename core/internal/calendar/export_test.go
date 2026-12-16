package calendar

import (
	"bytes"
	"encoding/json"
	"strings"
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
	n := 0
	event := func(key, audience string, account, role any, allDay bool) {
		n++
		id := strings.Replace("30000000-0000-4000-8000-00000000000x", "x", string(rune('0'+n)), 1)
		if allDay {
			exec(`INSERT INTO calendar_events (id, source, key, title, location, url, all_day, start_date, end_date, audience, account_id, role_id, updated_at)
				VALUES (?, 'imkerei', ?, '{"de":"Tag"}', '', '', 1, '2026-12-01', '2026-12-02', ?, ?, ?, '2026-11-01T10:00:00Z')`, id, key, audience, account, role)
			return
		}
		exec(`INSERT INTO calendar_events (id, source, key, title, text, location, url, all_day, starts_at, ends_at, audience, account_id, role_id, updated_at)
			VALUES (?, 'imkerei', ?, '{"de":"Gespräch"}', '{"de":"Mit dem Vorstand"}', 'Vereinsheim', '/imkerei/t', 0, '2026-12-01T10:00:00Z', '2026-12-01T11:00:00Z', ?, ?, ?, '2026-11-01T10:00:00Z')`,
			id, key, audience, account, role)
	}
	event("anna-1", "account", anna, nil, false)
	event("anna-2", "account", anna, nil, true)
	event("bert-1", "account", bert, nil, false)
	event("role-1", "role", nil, "kasse", false)
	event("all-1", "all", nil, nil, true)
	exec(`INSERT INTO calendar_feeds (account_id, token_hash, created_at) VALUES (?, ?, '2026-11-02T10:00:00Z')`, anna, bytes.Repeat([]byte{0xab}, 32))

	tests := []struct {
		name    string
		account string
		keys    []string
		feed    bool
	}{
		{"anna", anna, []string{"anna-1", "anna-2"}, true},
		{"bert", bert, []string{"bert-1"}, false},
		{"nothing", empty, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ExportOf(t.Context(), st, tc.account)
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, e := range got.Events {
				keys = append(keys, e.Key)
				if e.Audience != "account" || e.AccountID != tc.account {
					t.Errorf("event = %+v", e)
				}
			}
			if strings.Join(keys, ",") != strings.Join(tc.keys, ",") || (got.Feed != nil) != tc.feed || got.Counts()["events"] != len(tc.keys) {
				t.Fatalf("export = %+v", got)
			}
			raw, _ := json.Marshal(got)
			if strings.Contains(string(raw), "token") || strings.Contains(string(raw), "q6ur") || strings.Contains(string(raw), `"id"`) {
				t.Fatalf("export holds a secret or an id: %s", raw)
			}
		})
	}
	got, _ := ExportOf(t.Context(), st, anna)
	timed, day := got.Events[0], got.Events[1]
	if timed.StartsAt == nil || timed.EndsAt == nil || timed.Text["de"] != "Mit dem Vorstand" || timed.Location != "Vereinsheim" || timed.AllDay ||
		!day.AllDay || day.StartDate != "2026-12-01" || day.EndDate != "2026-12-02" || day.StartsAt != nil {
		t.Fatalf("events = %+v", got.Events)
	}
}
