package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
)

// TestPresenceEndpoint: POST /presence, reading and writing are signs of
// life; the write rules apply to /presence.
func TestPresenceEndpoint(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.setNow(t0)
	e.account("a", "b", "c")
	g := e.group("a", "b", "c")
	later := t0.Add(2 * time.Minute) // the group's creation is long ago
	e.setNow(later)
	if e.hub.Present("a") || e.hub.Present("b") || e.hub.Present("c") {
		t.Fatal("present before any sign of life")
	}

	for _, tc := range []struct {
		name, subject string
		body          any
		headers       []string
		status        int
		code          string
	}{
		{"no session", "", map[string]any{}, nil, 401, "not_signed_in"},
		{"other Origin", "a", map[string]any{}, []string{"Origin", "https://evil.example"}, 403, "origin_not_allowed"},
		{"no JSON", "a", map[string]any{}, []string{"Content-Type", "text/plain"}, 403, "json_required"},
		{"unknown field", "a", map[string]any{"away": true}, nil, 400, "invalid_json"},
	} {
		r := e.call(tc.subject, "POST", "/api/v1/presence", tc.body, tc.headers...)
		if r.status != tc.status || r.errCode() != tc.code {
			t.Fatalf("%s: %d %s", tc.name, r.status, r.body)
		}
	}
	if e.hub.Present("a") {
		t.Fatal("present after refused requests")
	}
	if r := e.call("a", "POST", "/api/v1/presence", "{}"); r.status != 204 || len(r.body) != 0 {
		t.Fatalf("presence: %d %s", r.status, r.body)
	}
	if !e.hub.Present("a") {
		t.Fatal("not present after POST /presence")
	}

	m := e.post("b", g.ID, "hallo")
	if !e.hub.Present("b") {
		t.Fatal("not present after POST /messages")
	}
	r := e.call("c", "POST", fmt.Sprintf("/api/v1/conversations/%d/read", g.ID), map[string]int64{"message_id": m.ID})
	if r.status != 200 || !e.hub.Present("c") {
		t.Fatalf("read: %d, present %v", r.status, e.hub.Present("c"))
	}
	e.setNow(later.Add(61 * time.Second))
	if e.hub.Present("a") || e.hub.Present("b") || e.hub.Present("c") {
		t.Fatal("present 61 s after the last sign of life")
	}
}
