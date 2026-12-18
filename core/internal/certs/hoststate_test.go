package certs

import (
	"context"
	"testing"
	"time"

	"vereinos.org/vereinos/core/internal/store/storetest"
)

func TestHostState(t *testing.T) {
	st := storetest.New(t)
	notAfter := time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO tls_hosts (host, state, next_attempt) VALUES (?, ?, ?)`, []any{"pending.example", statePending, "2026-12-18T10:00:00Z"}},
		{`INSERT INTO tls_hosts (host, state, reason) VALUES (?, ?, ?)`, []any{"paused.example", statePaused, "dns"}},
		{`INSERT INTO tls_hosts (host, state) VALUES (?, ?)`, []any{"valid.example", stateValid}},
		{`INSERT INTO tls_certs (host, chain_pem, key_enc, not_after, issued_at) VALUES (?, '', X'00', ?, ?)`, []any{"valid.example", formatTime(notAfter), "2026-12-01T00:00:00Z"}},
	} {
		if _, err := st.DB().Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		host     string
		known    bool
		state    string
		reason   string
		notAfter time.Time
	}{
		{"pending.example", true, statePending, "", time.Time{}},
		{"paused.example", true, StatePaused, "dns", time.Time{}},
		{"valid.example", true, stateValid, "", notAfter},
		{"unknown.example", false, "", "", time.Time{}},
	} {
		t.Run(tc.host, func(t *testing.T) {
			s, ok, err := HostState(context.Background(), st, tc.host)
			if err != nil || ok != tc.known {
				t.Fatalf("HostState = %v, %v; want known %v", ok, err, tc.known)
			}
			if s.State != tc.state || s.Reason != tc.reason || !s.NotAfter.Equal(tc.notAfter) {
				t.Fatalf("HostState = %+v", s)
			}
		})
	}
}
