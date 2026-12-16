package api

import (
	"fmt"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
	"github.com/vereinos/vereinos/modules/chat/internal/roles"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// newRolesEnv is an API with the role directory of a fake core: trainer
// held by ada and bob, kassenwart by bob alone.
func newRolesEnv(t *testing.T) (*env, *fakecore.Core) {
	t.Helper()
	e := newEnv(t, events.Options{})
	core := fakecore.New(t, "https://verein.example", "chat", coreSecret)
	core.SetRoles(
		fakecore.Role{ID: "kassenwart", Name: "Kassenwart", Members: []string{"bob"}},
		fakecore.Role{ID: "trainer", Name: "Trainer", Members: []string{"ada", "bob"}},
	)
	e.account("ada", "cem")
	opts := e.opts
	opts.Roles = roles.New(roles.Options{CoreURL: core.URL(), ClientID: "chat", ClientSecret: coreSecret, Client: core.Server.Client(), Now: e.peek})
	e.restart(opts)
	return e, core
}

func roleGroup(name, role string) map[string]any {
	return map[string]any{"name": name, "role": role}
}

// Acceptance 5: only a holder creates a role group; its members are all
// holders, the creator leads.
func TestCreateRoleGroup(t *testing.T) {
	e, _ := newRolesEnv(t)
	stop := e.listen("bob", "")
	e.waitStreams(1)
	r := e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer"))
	if r.status != http.StatusCreated {
		t.Fatalf("create: %d %s", r.status, r.body)
	}
	var c store.Conversation
	r.decode(t, &c)
	// bob never signed in: the role brings him in all the same.
	if c.Role == nil || *c.Role != "trainer" || len(c.Members) != 2 ||
		c.Members[0] != (store.Member{Subject: "ada", Role: store.RoleLead}) || c.Members[1] != (store.Member{Subject: "bob", Role: store.RoleMember}) {
		t.Fatalf("group %s", r.body)
	}
	e.hub.Close()
	if _, evs := stop(); types(evs) != "conversation.updated" {
		t.Errorf("bob got %s", types(evs))
	}

	var list struct {
		Conversations []store.Summary `json:"conversations"`
	}
	e.call("ada", "GET", "/api/v1/conversations", nil).decode(t, &list)
	if len(list.Conversations) != 1 || list.Conversations[0].Role == nil || *list.Conversations[0].Role != "trainer" {
		t.Fatalf("list %+v", list)
	}
	// A normal group says role null.
	g := e.group("ada", "cem")
	if g.Role != nil {
		t.Fatalf("normal group role %v", *g.Role)
	}
}

func TestCreateRoleGroupRefused(t *testing.T) {
	e, core := newRolesEnv(t)
	first := e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer"))
	var c store.Conversation
	first.decode(t, &c)
	for _, tc := range []struct {
		name    string
		subject string
		body    any
		status  int
		code    string
	}{
		{"not a holder", "ada", roleGroup("Kasse", "kassenwart"), 403, "not_in_role"},
		{"stranger", "cem", roleGroup("Trainer", "trainer"), 403, "not_in_role"},
		{"unknown role", "ada", roleGroup("X", "gibt-es-nicht"), 400, "invalid_role"},
		{"malformed role", "ada", roleGroup("X", "Trainer!"), 400, "invalid_role"},
		{"empty role", "ada", roleGroup("X", ""), 400, "invalid_role"},
		{"members with role", "ada", map[string]any{"name": "X", "role": "trainer", "members": []string{"cem"}}, 400, "members_with_role"},
		{"no name", "ada", map[string]any{"name": "", "role": "trainer"}, 400, "invalid_name"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.call(tc.subject, "POST", "/api/v1/conversations/groups", tc.body)
			if r.status != tc.status || r.errCode() != tc.code {
				t.Fatalf("%d %s, want %d %s", r.status, r.body, tc.status, tc.code)
			}
		})
	}
	// Taken: a member learns the group, someone else does not.
	r := e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Nochmal", "trainer"))
	if r.status != http.StatusConflict || string(r.body) != fmt.Sprintf(`{"conversation":%d,"error":"role_taken"}`+"\n", c.ID) {
		t.Fatalf("taken for a member: %d %s", r.status, r.body)
	}
	core.SetRoles(fakecore.Role{ID: "trainer", Name: "Trainer", Members: []string{"ada", "bob", "cem"}})
	// cem forced a fetch above; the next one is allowed after ForceInterval.
	e.setNow(e.peek().Add(roles.ForceInterval))
	r = e.call("cem", "POST", "/api/v1/conversations/groups", roleGroup("Nochmal", "trainer"))
	if r.status != http.StatusConflict || string(r.body) != `{"error":"role_taken"}`+"\n" {
		t.Fatalf("taken for a non-member: %d %s", r.status, r.body)
	}
}

// Acceptance 5: without the role directory (none, 403 or an outage of the
// core) a role group cannot be created; normal groups still can.
func TestCreateRoleGroupUnavailable(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*env, *fakecore.Core)
	}{
		{"no directory", func(e *env, _ *fakecore.Core) { opts := e.opts; opts.Roles = nil; e.restart(opts) }},
		{"403", func(_ *env, c *fakecore.Core) { c.RemoveRoles() }},
		{"500", func(_ *env, c *fakecore.Core) { c.SetRolesStatus(http.StatusInternalServerError) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, core := newRolesEnv(t)
			tc.setup(e, core)
			if r := e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer")); r.status != http.StatusServiceUnavailable || r.errCode() != "roles_unavailable" {
				t.Fatalf("create: %d %s", r.status, r.body)
			}
			if r := e.call("ada", "GET", "/api/v1/roles", nil); r.status != http.StatusServiceUnavailable || r.errCode() != "roles_unavailable" {
				t.Fatalf("roles: %d %s", r.status, r.body)
			}
			e.group("ada", "cem")
		})
	}
}

// Acceptance 5: adding, removing and leaving by hand give 409 role_bound;
// muting and renaming by the lead stay.
func TestRoleGroupBound(t *testing.T) {
	e, _ := newRolesEnv(t)
	var c store.Conversation
	e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer")).decode(t, &c)
	base := fmt.Sprintf("/api/v1/conversations/%d", c.ID)
	for _, tc := range []struct {
		name, subject, method, path string
		body                        any
		status                      int
		code                        string
	}{
		{"lead adds", "ada", "POST", base + "/members", map[string]string{"subject": "cem"}, 409, "role_bound"},
		{"lead removes", "ada", "DELETE", base + "/members/bob", nil, 409, "role_bound"},
		{"lead leaves", "ada", "DELETE", base + "/members/ada", nil, 409, "role_bound"},
		{"member leaves", "bob", "DELETE", base + "/members/bob", nil, 409, "role_bound"},
		{"member adds", "bob", "POST", base + "/members", map[string]string{"subject": "cem"}, 403, "forbidden"},
		{"stranger leaves", "cem", "DELETE", base + "/members/cem", nil, 404, "not_found"},
		{"member renames", "bob", "PATCH", base, map[string]string{"name": "Neu"}, 403, "forbidden"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.call(tc.subject, tc.method, tc.path, tc.body)
			if r.status != tc.status || r.errCode() != tc.code {
				t.Fatalf("%d %s, want %d %s", r.status, r.body, tc.status, tc.code)
			}
		})
	}
	if r := e.call("ada", "PATCH", base, map[string]string{"name": "Trainerteam"}); r.status != http.StatusOK {
		t.Errorf("lead renames: %d %s", r.status, r.body)
	}
	if r := e.call("bob", "PUT", base+"/mute", map[string]bool{"muted": true}); r.status != http.StatusOK {
		t.Errorf("member mutes: %d %s", r.status, r.body)
	}
}

// GET /api/v1/roles: the roles of the person, with the bound group.
func TestRolesOfPerson(t *testing.T) {
	e, _ := newRolesEnv(t)
	if r := e.call("ada", "GET", "/api/v1/roles", nil); r.status != 200 || string(r.body) != `{"roles":[{"id":"trainer","name":"Trainer","conversation":null}]}`+"\n" {
		t.Fatalf("before: %d %s", r.status, r.body)
	}
	var c store.Conversation
	e.call("ada", "POST", "/api/v1/conversations/groups", roleGroup("Alle Trainer", "trainer")).decode(t, &c)
	want := fmt.Sprintf(`{"roles":[{"id":"kassenwart","name":"Kassenwart","conversation":null},{"id":"trainer","name":"Trainer","conversation":%d}]}`+"\n", c.ID)
	if r := e.call("bob", "GET", "/api/v1/roles", nil); r.status != 200 || string(r.body) != want {
		t.Fatalf("bob: %d %s", r.status, r.body)
	}
	if r := e.call("cem", "GET", "/api/v1/roles", nil); r.status != 200 || string(r.body) != `{"roles":[]}`+"\n" {
		t.Fatalf("cem: %d %s", r.status, r.body)
	}
	if r := e.call("", "GET", "/api/v1/roles", nil); r.status != http.StatusUnauthorized {
		t.Fatalf("no session: %d", r.status)
	}
}
