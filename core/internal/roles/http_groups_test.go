package roles

import (
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// newGroupAPI is newAPI with the club structure of newGroupFixture and one
// eligible account (p1) whose member is in FB.
func newGroupAPI(t *testing.T) *apiTest {
	t.Helper()
	a := newAPI(t)
	a.svc.SetGroupRoles(testResolver{})
	a.exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, 'fb', NULL, 'Fußball', ?, ?)`, depFB, stamp, stamp)
	a.exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, 'fb', 'Fußball', 'rule', ?, ?)`, ruleGroup, stamp, stamp)
	a.exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES (?, 0, ?, 0)`, ruleGroup, depFB)
	a.exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, 'helfer', 'Helfer', 'manual', ?, ?)`, manGroup, stamp, stamp)
	const member = "00000000-0000-4000-8000-0000000000a1"
	a.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'Erika', 'Muster', '2020-01-01', ?, ?)`, member, stamp, stamp)
	a.exec(`UPDATE accounts SET member_id = ? WHERE id = ?`, member, acct("p1"))
	a.exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES ('00000000-0000-4000-8000-0000000000c1', ?, ?, '2026-01-01', ?, ?)`, member, depFB, stamp, stamp)
	return a
}

// Binding and unbinding over HTTP: the rights of the role API, the
// escalation rules, admin refused, the confirmation of the reach of a rule
// group for a sensitive role, and the audit entries (AC 4).
func TestAPIGroupBindings(t *testing.T) {
	a := newGroupAPI(t)
	a.must(a.svc.BindGroup(a.ctx, root, "imker", manGroup, nil))
	n := len(a.entries())
	bind := Prefix + "/kassenwart/groups/" + ruleGroup
	tests := []struct {
		name, principal, method, path, body string
		stale                               bool
		status                              int
		want                                string
	}{
		{"no login", "", "PUT", bind, "", false, 401, `{"error":"unauthenticated"}`},
		{"no right", acct("reader"), "PUT", bind, "", false, 403, `{"error":"forbidden","rights":["core.roles.write"]}`},
		{"not fresh", acct("root"), "PUT", bind, "", true, 403, `{"error":"reauth_required"}`},
		{"may not assign the role", acct("kw"), "PUT", Prefix + "/imker/groups/" + ruleGroup, "", false, 403, `{"error":"forbidden"}`},
		{"unknown role", acct("root"), "PUT", Prefix + "/missing/groups/" + ruleGroup, "", false, 404, `{"error":"not_found"}`},
		{"unknown group", acct("root"), "PUT", Prefix + "/lesen/groups/" + noGroup, "", false, 404, `{"error":"not_found"}`},
		{"admin", acct("root"), "PUT", Prefix + "/admin/groups/" + ruleGroup, "", false, 400, `{"error":"admin_not_allowed"}`},
		{"sensitive role without confirmation", acct("kw"), "PUT", bind, "", false, 409, `{"error":"confirmation_required","reach":1,"rights":["core.roles.write"]}`},
		{"sensitive role with a wrong reach", acct("kw"), "PUT", bind, `{"confirm_reach":2}`, false, 409, `{"error":"confirmation_required","reach":1,"rights":["core.roles.write"]}`},
		{"invalid body", acct("kw"), "PUT", bind, `{"confirm_reach":"1"}`, false, 400, `{"error":"invalid_body"}`},
		{"unknown field", acct("kw"), "PUT", bind, `{"reach":1}`, false, 400, `{"error":"invalid_body"}`},
		{"unbind a role it may not withdraw", acct("kw"), "DELETE", Prefix + "/imker/groups/" + manGroup, "", false, 403, `{"error":"forbidden"}`},
		{"unbind, unknown group", acct("kw"), "DELETE", Prefix + "/lesen/groups/" + noGroup, "", false, 404, `{"error":"not_found"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			do := a.do
			if tt.stale {
				do = a.doStale
			}
			rec := do(tt.principal, tt.method, tt.path, tt.body)
			if rec.Code != tt.status || strings.TrimSpace(rec.Body.String()) != tt.want {
				t.Fatalf("%s %s = %d %s, want %d %s", tt.method, tt.path, rec.Code, rec.Body, tt.status, tt.want)
			}
		})
	}
	if got := a.entries()[n:]; len(got) != 0 {
		t.Fatalf("refused requests wrote %v", fmtEntries(got))
	}

	if rec := a.do(acct("kw"), "PUT", bind, `{"confirm_reach":1}`); rec.Code != http.StatusNoContent {
		t.Fatalf("bind with the reach = %d %s", rec.Code, rec.Body)
	}
	if rec := a.do(acct("kw"), "PUT", Prefix+"/lesen/groups/"+manGroup, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("bind without body = %d %s", rec.Code, rec.Body)
	}
	rec := a.do(acct("reader"), "GET", Prefix+"/kassenwart/groups", "")
	if want := `{"groups":[{"group_id":"` + ruleGroup + `","kind":"rule","reach":1}]}`; rec.Code != 200 || strings.TrimSpace(rec.Body.String()) != want {
		t.Fatalf("groups = %d %s, want %s", rec.Code, rec.Body, want)
	}
	if rec := a.do(acct("kw"), "DELETE", bind, ""); rec.Code != http.StatusNoContent {
		t.Fatalf("unbind = %d %s", rec.Code, rec.Body)
	}
	kw := user(acct("kw"))
	want := []audit.Entry{
		roleEntry(kw, ActionGroupBind, "kassenwart", map[string]string{"group": ruleGroup}),
		roleEntry(kw, ActionGroupBind, "lesen", map[string]string{"group": manGroup}),
		roleEntry(kw, ActionGroupUnbind, "kassenwart", map[string]string{"group": ruleGroup}),
	}
	if got := a.entries()[n:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("entries = %v", fmtEntries(got))
	}
}

// GET /roles?principal= names where each role comes from (AC 3).
func TestAPIRolesOfPrincipalWithOrigins(t *testing.T) {
	a := newGroupAPI(t)
	a.must(a.svc.BindGroup(a.ctx, root, "lesen", ruleGroup, nil))
	a.must(a.svc.AssignAs(a.ctx, root, acct("p1"), "lesen"))
	a.must(a.svc.BindGroup(a.ctx, root, "imker", ruleGroup, nil))
	rec := a.do(acct("reader"), "GET", Prefix+"?principal="+acct("p1"), "")
	type withOrigins struct {
		ID      string   `json:"id"`
		Origins []string `json:"origins"`
	}
	got := decodeBody[struct {
		Roles []withOrigins `json:"roles"`
	}](t, rec)
	want := []withOrigins{
		{"imker", []string{OriginGroupPrefix + ruleGroup}},
		{"lesen", []string{OriginDirect, OriginGroupPrefix + ruleGroup}},
	}
	if !reflect.DeepEqual(got.Roles, want) {
		t.Fatalf("roles = %s", rec.Body)
	}
	// The list of all roles has no origins.
	if rec := a.do(acct("reader"), "GET", Prefix, ""); strings.Contains(rec.Body.String(), "origins") {
		t.Fatalf("origins in the list of roles: %s", rec.Body)
	}
}

// PUT …/rights asks for the reach before a sensitive right comes to a role
// bound to a rule group (AC 10).
func TestAPISetRightsConfirmation(t *testing.T) {
	a := newGroupAPI(t)
	a.must(a.svc.BindGroup(a.ctx, root, "lesen", ruleGroup, nil))
	path := Prefix + "/lesen/rights"
	// Only the new sensitive rights, sorted: core.roles.read is not one.
	const rights = `"rights":["core.roles.write","core.members.read","core.roles.read","core.accounts.read"]`
	rec := a.do(acct("root"), "PUT", path, `{`+rights+`}`)
	if rec.Code != http.StatusConflict || strings.TrimSpace(rec.Body.String()) != `{"error":"confirmation_required","reach":1,"rights":["core.accounts.read","core.roles.write"]}` {
		t.Fatalf("without confirmation = %d %s", rec.Code, rec.Body)
	}
	rec = a.do(acct("root"), "PUT", path, `{`+rights+`,"confirm_reach":1}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("with confirmation = %d %s", rec.Code, rec.Body)
	}
	if !a.has(acct("p1"), access.AccountsRead) {
		t.Fatal("the right does not reach the group")
	}
}
