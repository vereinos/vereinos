package api

import (
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

func leadPath(id int64) string { return fmt.Sprintf("/api/v1/conversations/%d/lead", id) }

// TestTransferLead: only the lead hands over, to another member; refusals
// change nothing, success swaps the roles and tells every member.
func TestTransferLead(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b", "c", "x")
	g := e.group("a", "b", "c")
	r := e.call("a", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "b"})
	var d store.Conversation
	r.decode(t, &d)

	for _, tc := range []struct {
		name, actor string
		path        string
		body        any
		status      int
		code        string
	}{
		{"not the lead", "b", leadPath(g.ID), map[string]string{"subject": "c"}, 403, "forbidden"},
		{"not a member", "a", leadPath(g.ID), map[string]string{"subject": "x"}, 400, "not_member"},
		{"self", "a", leadPath(g.ID), map[string]string{"subject": "a"}, 400, "self"},
		{"direct", "a", leadPath(d.ID), map[string]string{"subject": "b"}, 400, "not_a_group"},
		{"unknown conversation", "a", leadPath(g.ID + 100), map[string]string{"subject": "b"}, 404, "not_found"},
		{"stranger", "x", leadPath(g.ID), map[string]string{"subject": "b"}, 404, "not_found"},
		{"invalid subject", "a", leadPath(g.ID), map[string]string{"subject": ""}, 400, "invalid_subject"},
		{"bad id", "a", "/api/v1/conversations/abc/lead", map[string]string{"subject": "b"}, 404, "not_found"},
		{"other Origin", "a", leadPath(g.ID), map[string]string{"subject": "b"}, 403, "origin_not_allowed"},
	} {
		var headers []string
		if tc.name == "other Origin" {
			headers = []string{"Origin", "https://evil.example"}
		}
		r := e.call(tc.actor, "PUT", tc.path, tc.body, headers...)
		if r.status != tc.status || r.errCode() != tc.code {
			t.Fatalf("%s: %d %s", tc.name, r.status, r.body)
		}
		if l := leadsOf(t, e, g.ID); !slices.Equal(l, []string{"a"}) {
			t.Fatalf("%s changed the lead: %v", tc.name, l)
		}
	}

	stop := e.listen("c", "")
	e.waitStreams(1)
	r = e.call("a", "PUT", leadPath(g.ID), map[string]string{"subject": "b"})
	if r.status != http.StatusOK {
		t.Fatalf("transfer: %d %s", r.status, r.body)
	}
	var c store.Conversation
	r.decode(t, &c)
	if c.ID != g.ID || len(c.Members) != 3 || c.Members[0] != (store.Member{Subject: "a", Role: store.RoleMember}) ||
		c.Members[1] != (store.Member{Subject: "b", Role: store.RoleLead}) {
		t.Fatalf("answer %s", r.body)
	}
	e.hub.Disconnect("c")
	if _, evs := stop(); types(evs) != events.ConversationUpdated {
		t.Fatalf("c got %s", types(evs))
	}
	if r := e.call("a", "PATCH", fmt.Sprintf("/api/v1/conversations/%d", g.ID), map[string]string{"name": "x"}); r.status != 403 {
		t.Fatalf("former lead edits: %d", r.status)
	}
}

// TestTransferLeadRoleGroup: the lead of a role group may hand over too.
func TestTransferLeadRoleGroup(t *testing.T) {
	e, _ := newRolesEnv(t)
	r := e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer"))
	var c store.Conversation
	r.decode(t, &c)
	r = e.call("ada", "PUT", leadPath(c.ID), map[string]string{"subject": "bob"})
	if r.status != 200 {
		t.Fatalf("transfer: %d %s", r.status, r.body)
	}
	if l := leadsOf(t, e, c.ID); !slices.Equal(l, []string{"bob"}) {
		t.Fatalf("leads %v", l)
	}
}

// leadsOf reads the leads of conversation id from the list of its first
// member.
func leadsOf(t *testing.T, e *env, id int64) []string {
	t.Helper()
	for _, sub := range []string{"a", "ada"} {
		for _, s := range e.list(sub) {
			if s.ID != id {
				continue
			}
			var out []string
			for _, m := range s.Members {
				if m.Role == store.RoleLead {
					out = append(out, m.Subject)
				}
			}
			return out
		}
	}
	t.Fatalf("conversation %d not found", id)
	return nil
}
