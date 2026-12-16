package transport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

const stamp = "2026-01-01T00:00:00Z"

// clubEnv is env with a club in production: the department fussball
// (fee type jugend) with three members whose accounts are active, the
// rule group aktive (fussball, fee type jugend: nobody) bound to the role
// vorstand (core.system.read), and the role planer (acc-3) with
// core.transport.apply and the write rights of the structure, but not
// core.system.read.
type clubEnv struct {
	*env
	fussball, jugend, aktive string
	members                  []string
}

var root = audit.Actor{Type: audit.ActorUser, ID: acc1}

func newClubEnv(t *testing.T) *clubEnv {
	t.Helper()
	ctx := context.Background()
	c := &clubEnv{env: newEnv(t)}
	d, err := c.depts.Create(ctx, root, departments.NewDepartment{Name: "Fußball", Key: "fussball"})
	if err != nil {
		t.Fatal(err)
	}
	c.fussball = d.ID
	f, err := c.depts.CreateFeeType(ctx, root, d.ID, departments.NewFeeType{Name: "Jugend", Key: "jugend"})
	if err != nil {
		t.Fatal(err)
	}
	c.jugend = f.ID
	for i := range 3 {
		c.member(t, i)
	}
	g, err := c.groups.Create(ctx, root, groups.NewGroup{Name: "Aktive", Key: "aktive", Kind: groups.KindRule,
		Rule: []groups.RuleLine{{DepartmentID: d.ID, FeeTypeID: f.ID}}})
	if err != nil {
		t.Fatal(err)
	}
	c.aktive = g.ID
	for _, err := range []error{
		c.roles.ApplyDefinitions(ctx, root, []roles.Change{
			{ID: "vorstand", Create: true, Name: "Vorstand", Rights: []access.Right{access.SystemRead}},
			{ID: "planer", Create: true, Name: "Planer", Rights: []access.Right{access.TransportApply, access.MembersRead, access.RolesRead,
				access.RolesWrite, access.GroupsRead, access.GroupsWrite, access.DepartmentsWrite}},
		}),
		c.roles.AssignAs(ctx, root, acc3, "planer"),
		c.roles.BindGroup(ctx, root, "vorstand", g.ID, nil),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	return c
}

// member adds member i with an active account and a membership in
// fussball since 2024.
func (c *clubEnv) member(t *testing.T, i int) string {
	t.Helper()
	m := fmt.Sprintf("00000000-0000-4000-8000-0000000000%02d", i)
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, 'M', 'M', '2020-01-01', ?, ?)`, []any{m, stamp, stamp}},
		{`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'M', ?, ?)`, []any{fmt.Sprintf("00000000-0000-4000-8000-0000000001%02d", i), stamp, m}},
		{`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES (?, ?, ?, '2024-01-01', ?, ?)`,
			[]any{fmt.Sprintf("00000000-0000-4000-8000-0000000002%02d", i), m, c.fussball, stamp, stamp}},
	} {
		if _, err := c.st.DB().Exec(q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	c.members = append(c.members, m)
	return m
}

// prodStand is the stand of production with its club.
func (c *clubEnv) prodStand(t *testing.T) stand.Stand {
	t.Helper()
	s := prod()
	var err error
	if s.Roles, err = c.standRoles(context.Background()); err != nil {
		t.Fatal(err)
	}
	if s.Departments, s.Groups, err = Structure(context.Background(), c.st.DB()); err != nil {
		t.Fatal(err)
	}
	return s
}

// withGroup is production with the new rule group fb-alle (all of
// fussball) bound to imker.
func (c *clubEnv) withGroup(t *testing.T) stand.Stand {
	s := c.prodStand(t)
	s.Groups = append(s.Groups, stand.Group{Key: "fb-alle", Name: "Fußball alle", Kind: stand.KindRule,
		Rule: []stand.RuleLine{{Department: "fussball"}}, Roles: []string{"imker"}})
	return s
}

// snapshot is everything a plan or a refused apply must leave as it is.
func (c *clubEnv) snapshot(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	for _, q := range []string{
		`SELECT count(*) FROM audit_log`, `SELECT count(*) FROM departments`, `SELECT count(*) FROM fee_types`,
		`SELECT count(*) FROM groups`, `SELECT count(*) FROM group_rules`, `SELECT count(*) FROM role_group_assignments`,
		`SELECT count(*) FROM roles`, `SELECT count(*) FROM role_rights`, `SELECT group_concat(name) FROM (SELECT name FROM departments ORDER BY id)`,
		`SELECT group_concat(name) FROM (SELECT name FROM groups ORDER BY id)`, `SELECT group_concat(account_id) FROM effective_admins`,
	} {
		var v sql.NullString
		if err := c.st.DB().QueryRow(q).Scan(&v); err != nil {
			t.Fatal(err)
		}
		b.WriteString(v.String + "|")
	}
	return b.String()
}

func planBody(s stand.Stand, withDepartments bool) string {
	return fmt.Sprintf(`{"stand":%s,"with_departments":%v}`, stand.Encode(s), withDepartments)
}

func planWith(t *testing.T, e *env, s stand.Stand, withDepartments bool) planJSON {
	t.Helper()
	rec := e.do("admin", PlanPath, planBody(s, withDepartments))
	if rec.Code != http.StatusOK {
		t.Fatalf("plan: %d %s", rec.Code, rec.Body)
	}
	var p planJSON
	if err := json.Unmarshal(rec.Body.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	return p
}

func confirmAll(p planJSON) string {
	reach := map[string]int{}
	for _, s := range p.Steps {
		if s.Reach != nil {
			reach[s.Confirm] = *s.Reach
		}
	}
	b, _ := json.Marshal(reach)
	return `,"confirm_structure":true,"confirm_reach":` + string(b)
}

func apply(e *env, who string, s stand.Stand, id, extra string) (int, string) {
	rec := e.do(who, ApplyPath, `{"stand":`+string(stand.Encode(s))+`,"plan_id":"`+id+`"`+extra+`}`)
	return rec.Code, strings.TrimSpace(rec.Body.String())
}

func intp(n int) *int { return &n }

// The reach of a binding counts the steps before it: a new rule group on
// fussball reaches its three members with active accounts. Planning
// changes nothing.
func TestPlanStructureReach(t *testing.T) {
	c := newClubEnv(t)
	before := c.snapshot(t)
	p := planWith(t, c.env, c.withGroup(t), false)
	want := steps(
		stepJSON{Kind: "group_create", Group: "fb-alle", Name: "Fußball alle", GroupKind: "rule", Rule: []ruleJSON{{Department: "fussball"}}},
		stepJSON{Kind: "role_group_bind", Role: "imker", Group: "fb-alle", Reach: intp(3), Confirm: "imker@fb-alle"},
		stepJSON{Kind: "verify"})
	if !p.Applicable || !reflect.DeepEqual(p.Steps, want) {
		t.Fatalf("plan %+v", p.Steps)
	}
	if c.snapshot(t) != before || len(c.audit.all()) != 0 {
		t.Fatal("the plan changed something")
	}
	// The plan names no member and no account.
	rec := c.do("admin", PlanPath, planBody(c.withGroup(t), false))
	if strings.Contains(rec.Body.String(), "-4000-8000-") {
		t.Fatalf("plan names a member or an account: %s", rec.Body)
	}

	// A group_update of a bound group and a binding after it count the
	// new rule; a binding to a new manual group reaches nobody.
	s := c.prodStand(t)
	s.Groups[0].Rule = []stand.RuleLine{{Department: "fussball"}}
	s.Groups[0].Roles = []string{"imker", "vorstand"}
	s.Groups = append(s.Groups, stand.Group{Key: "helfer", Name: "Helfer", Kind: stand.KindManual, Rule: []stand.RuleLine{}, Roles: []string{"imker"}})
	p = planWith(t, c.env, s, false)
	want = steps(
		stepJSON{Kind: "group_create", Group: "helfer", Name: "Helfer", GroupKind: "manual"},
		stepJSON{Kind: "group_update", Group: "aktive", Rule: []ruleJSON{{Department: "fussball"}}, Reach: intp(3), Confirm: "group:aktive"},
		stepJSON{Kind: "role_group_bind", Role: "imker", Group: "aktive", Reach: intp(3), Confirm: "imker@aktive"},
		stepJSON{Kind: "role_group_bind", Role: "imker", Group: "helfer", Reach: intp(0), Confirm: "imker@helfer"},
		stepJSON{Kind: "verify"})
	if !reflect.DeepEqual(p.Steps, want) {
		t.Fatalf("plan %+v", p.Steps)
	}
	// The reach is part of the plan ID.
	if id := Compute(s, c.prodStand(t), nil, stand.Options{}).ID; id == p.PlanID {
		t.Fatal("the plan ID does not cover the reach")
	}
}

// A plan that tells about the departments and groups of production needs
// core.groups.read as well, as GET /api/v1/stand: its keys, notes and
// reach. A plan without them does not.
func TestPlanStructureNeedsGroupsRead(t *testing.T) {
	c := newClubEnv(t)
	target := c.withGroup(t)
	p := planWith(t, c.env, target, false)
	if rec := c.do("nogroups", PlanPath, planBody(target, false)); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "reach") {
		t.Fatalf("plan without core.groups.read: %d %s", rec.Code, rec.Body)
	}
	if code, body := apply(c.env, "nogroups", target, p.PlanID, confirmAll(p)); code != http.StatusForbidden || strings.Contains(body, "reach") {
		t.Fatalf("apply without core.groups.read: %d %s", code, body)
	}
	// A note on a group alone tells about production too.
	kind := c.prodStand(t)
	kind.Groups[0].Kind, kind.Groups[0].Rule = stand.KindManual, []stand.RuleLine{}
	if rec := c.do("nogroups", PlanPath, planBody(kind, false)); rec.Code != http.StatusForbidden {
		t.Fatalf("plan with a note on a group without core.groups.read: %d %s", rec.Code, rec.Body)
	}
	if rec := c.do("nogroups", PlanPath, planBody(c.prodStand(t), false)); rec.Code != http.StatusOK {
		t.Fatalf("plan without structure without core.groups.read: %d %s", rec.Code, rec.Body)
	}
}

// Without confirm_structure or with a wrong confirm_reach the core names
// the reach; a reach that changes since the plan changes the plan.
// Nothing changes in either case.
func TestApplyStructureConfirmation(t *testing.T) {
	c := newClubEnv(t)
	target := c.withGroup(t)
	p := planWith(t, c.env, target, false)
	before := c.snapshot(t)
	const reach = `{"error":"confirmation_required","reach":{"imker@fb-alle":3}}`
	for name, extra := range map[string]string{
		"nothing":            ``,
		"no structure":       `,"confirm_reach":{"imker@fb-alle":3}`,
		"no reach":           `,"confirm_structure":true`,
		"wrong reach":        `,"confirm_structure":true,"confirm_reach":{"imker@fb-alle":2}`,
		"reach of another":   `,"confirm_structure":true,"confirm_reach":{"imker@aktive":3}`,
		"structure is false": `,"confirm_structure":false,"confirm_reach":{"imker@fb-alle":3}`,
	} {
		if code, body := apply(c.env, "admin", target, p.PlanID, extra); code != http.StatusConflict || body != reach {
			t.Fatalf("%s: %d %s", name, code, body)
		}
	}
	if c.snapshot(t) != before || len(c.audit.all()) != 0 {
		t.Fatal("something changed")
	}

	c.member(t, 3)
	if code, body := apply(c.env, "admin", target, p.PlanID, confirmAll(p)); code != http.StatusConflict || body != `{"error":"plan_changed"}` {
		t.Fatalf("changed reach: %d %s", code, body)
	}
	if again := planWith(t, c.env, target, false); *again.Steps[1].Reach != 4 {
		t.Fatalf("plan afterwards %+v", again.Steps)
	}
}

// A confirmed plan brings roles, departments, fee types, groups and
// bindings into production in one transaction; a new plan is empty and
// every entry of the services names the transport.
func TestApplyStructure(t *testing.T) {
	c := newClubEnv(t)
	target := c.withGroup(t)
	target.Roles = append(target.Roles, stand.Role{ID: "trainer", Name: "Trainer", Rights: []string{"core.members.read"}})
	target.Departments[0].Name = "Fußball e.V."
	target.Departments[0].FeeTypes = append(target.Departments[0].FeeTypes, stand.FeeType{Key: "erwachsene", Name: "Erwachsene"})
	target.Departments = append(target.Departments,
		stand.Department{Key: "tennis", Name: "Tennis", FeeTypes: []stand.FeeType{{Key: "voll", Name: "Voll"}}},
		stand.Department{Key: "tennis-jugend", Name: "Jugend", Parent: "tennis"})
	target.Groups = append(target.Groups, stand.Group{Key: "tennis", Name: "Tennis", Kind: stand.KindRule,
		Rule: []stand.RuleLine{{Department: "tennis", Subtree: true}, {Department: "fussball", FeeType: "erwachsene"}}, Roles: []string{"trainer"}})
	target.Groups[0].Name = "Aktive Jugend"

	p := planWith(t, c.env, target, true)
	var kinds []string
	for _, s := range p.Steps {
		kinds = append(kinds, s.Kind)
	}
	if want := []string{"role_create", "department_create", "department_create", "department_update", "fee_type_create", "fee_type_create",
		"group_create", "group_create", "group_update", "role_group_bind", "role_group_bind", "verify"}; !reflect.DeepEqual(kinds, want) || !p.Applicable {
		t.Fatalf("plan %v %+v", kinds, p)
	}
	before := len(c.roleEntries(t))
	code, body := apply(c.env, "admin", target, p.PlanID, `,"with_departments":true`+confirmAll(p))
	if code != http.StatusOK || body != `{"roles_applied":true,"verified":true}` {
		t.Fatalf("%d %s", code, body)
	}
	if again := planWith(t, c.env, target, true); again.Refusal != RefusalNothing {
		t.Fatalf("plan afterwards %+v", again)
	}
	got := c.prodStand(t)
	if !reflect.DeepEqual(stand.Encode(got), stand.Encode(target)) {
		t.Fatalf("production:\n%s\nwant:\n%s", stand.Encode(got), stand.Encode(target))
	}
	var actions []string
	for _, re := range c.roleEntries(t)[before:] {
		if re.Details["source"] != Source {
			t.Fatalf("entry without source: %+v", re)
		}
		actions = append(actions, re.Action)
	}
	want := []string{"role.create", "role.right_grant", "department.create", "department.create", "department.update", "fee_type.create",
		"fee_type.create", "group.create", "group.create", "group.update", "role.group_bind", "role.group_bind"}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("entries %v", actions)
	}
	a := c.audit.all()[0]
	for k, v := range map[string]string{"roles": "1", "departments": "3", "fee_types": "2", "groups": "3", "bindings": "2"} {
		if a.Details[k] != v {
			t.Fatalf("transport.apply %s=%q: %+v", k, a.Details[k], a.Details)
		}
	}
	if strings.Contains(fmt.Sprint(a.Details), "Tennis") || !strings.Contains(a.Details["steps"]+","+a.Details["steps_2"], "bind trainer@tennis") {
		t.Fatalf("transport.apply %+v", a.Details)
	}
	assertDetails(t, a)
}

// Alles oder nichts: a step that fails at the end leaves no role, no
// structure and no entry of the services.
func TestApplyStructureAllOrNothing(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	// aktive gives the most roles a group may give.
	var changes []roles.Change
	for i := range roles.MaxGroupRoles - 1 {
		changes = append(changes, roles.Change{ID: fmt.Sprintf("r%d", i), Create: true, Name: "R"})
	}
	if err := c.roles.ApplyDefinitions(ctx, root, changes); err != nil {
		t.Fatal(err)
	}
	for _, ch := range changes {
		if err := c.roles.BindGroup(ctx, root, ch.ID, c.aktive, nil); err != nil {
			t.Fatal(err)
		}
	}
	target := c.prodStand(t)
	target.Roles = append(target.Roles, stand.Role{ID: "trainer", Name: "Trainer"})
	target.Departments = append(target.Departments, stand.Department{Key: "tennis", Name: "Tennis"})
	target.Groups[0].Roles = []string{"trainer"} // the last step: one role too many
	target.Groups = append(target.Groups, stand.Group{Key: "aa", Name: "AA", Kind: stand.KindRule,
		Rule: []stand.RuleLine{{Department: "tennis"}}, Roles: []string{"imker"}})
	p := planWith(t, c.env, target, true)
	if last := p.Steps[len(p.Steps)-2]; last.Kind != stand.StepRoleGroupBind || last.Group != "aktive" {
		t.Fatalf("plan %+v", p.Steps)
	}
	before := c.snapshot(t)
	var refused []string
	c.h.opts.Refused = func(code string) { refused = append(refused, code) }
	if code, body := apply(c.env, "admin", target, p.PlanID, `,"with_departments":true`+confirmAll(p)); code != http.StatusConflict ||
		body != `{"error":"structure_invalid"}` {
		t.Fatalf("%d %s", code, body)
	}
	// The error list of the system state gets the code.
	if !slices.Equal(refused, []string{CodeStructureInvalid}) {
		t.Fatalf("refused %v", refused)
	}
	// The log names the refused step by its keys, never by a name.
	if logs := c.logs.String(); !strings.Contains(logs, "bind trainer@aktive") || strings.Contains(logs, "Tennis") {
		t.Fatalf("log: %s", logs)
	}
	// Only the two entries of the transport itself, in the fake log.
	if c.snapshot(t) != before || len(c.audit.all()) != 2 || c.audit.all()[1].Details["roles_applied"] != "false" {
		t.Fatalf("something changed: %+v", c.audit.all())
	}
}

// The guards run in the transaction with the person who releases as
// actor: binding a role they may not assign, a rule that brings a bound
// role to new members, and a structure step without its write right are
// refused, and nothing changes.
func TestApplyStructureGuards(t *testing.T) {
	c := newClubEnv(t)
	bind := c.prodStand(t)
	bind.Groups[0].Roles = []string{"vorstand", "transport"}
	bind.Groups = append(bind.Groups, stand.Group{Key: "neu", Name: "Neu", Kind: stand.KindManual, Rule: []stand.RuleLine{}, Roles: []string{"vorstand"}})
	widen := c.prodStand(t)
	widen.Groups[0].Rule = []stand.RuleLine{{Department: "fussball"}}
	newGroup := c.prodStand(t)
	newGroup.Groups = append(newGroup.Groups, stand.Group{Key: "neu", Name: "Neu", Kind: stand.KindManual, Rule: []stand.RuleLine{}, Roles: []string{}})
	newDept := c.prodStand(t)
	newDept.Departments = append(newDept.Departments, stand.Department{Key: "tennis", Name: "Tennis", FeeTypes: []stand.FeeType{}})
	for _, tc := range []struct {
		name, who string
		target    stand.Stand
		with      bool
		want      string
	}{
		{"binding a role the person may not assign", "planer", bind, false, `{"error":"roles_forbidden"}`},
		{"a rule that reaches new members", "planer", widen, false, `{"error":"roles_forbidden"}`},
		{"a group without core.groups.write", "limited", newGroup, false, `{"error":"roles_forbidden","rights":["core.groups.write"]}`},
		{"a department without core.departments.write", "limited", newDept, true, `{"error":"roles_forbidden","rights":["core.departments.write"]}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := planWith(t, c.env, tc.target, tc.with)
			if !p.Applicable {
				t.Fatalf("plan %+v", p)
			}
			before := c.snapshot(t)
			n := len(c.audit.all())
			extra := fmt.Sprintf(`,"with_departments":%v`, tc.with) + confirmAll(p)
			if code, body := apply(c.env, tc.who, tc.target, p.PlanID, extra); code != http.StatusForbidden || body != tc.want {
				t.Fatalf("%d %s", code, body)
			}
			if c.snapshot(t) != before || len(c.audit.all()) != n+2 {
				t.Fatal("something changed")
			}
		})
	}
	// The same plan of a rule is fine for the administration.
	p := planWith(t, c.env, widen, false)
	if code, body := apply(c.env, "admin", widen, p.PlanID, confirmAll(p)); code != http.StatusOK {
		t.Fatalf("admin: %d %s", code, body)
	}
}

// admin never comes through a group: the plan skips the binding, a forged
// step fails, and the trigger of migration 0044 backs it.
func TestApplyStructureAdmin(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	target := c.prodStand(t)
	target.Groups[0].Roles = []string{"admin", "vorstand"}
	p := planWith(t, c.env, target, false)
	if p.Refusal != RefusalNothing || len(p.Notes) == 0 || p.Notes[0] != (noteJSON{stand.NoteBindingAdmin, "groups.aktive.roles.admin"}) {
		t.Fatalf("plan %+v", p)
	}
	before := c.snapshot(t)
	forged, err := c.h.planned(ctx, target, stand.Options{})
	if err != nil {
		t.Fatal(err)
	}
	forged.Steps = []stand.Step{{Kind: stand.StepRoleGroupBind, Role: roles.AdminRole, Group: "aktive", Reach: intp(0)}}
	err = c.st.Tx(ctx, func(tx *sql.Tx) error { return c.h.applyIn(ctx, tx, root, forged) })
	if !errors.Is(err, roles.ErrAdminNotAllowed) {
		t.Fatalf("forged step: %v", err)
	}
	if _, err := c.st.DB().Exec(`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('admin', ?, ?)`, c.aktive, stamp); err == nil ||
		!strings.Contains(err.Error(), "admin cannot be bound") {
		t.Fatalf("trigger: %v", err)
	}
	if c.snapshot(t) != before {
		t.Fatal("something changed")
	}
}

// A plan with with_departments in the body of plan: departments come only
// with it.
func TestPlanWithDepartments(t *testing.T) {
	c := newClubEnv(t)
	s := c.prodStand(t)
	s.Departments = append(s.Departments, stand.Department{Key: "tennis", Name: "Tennis", FeeTypes: []stand.FeeType{}})
	if p := planWith(t, c.env, s, false); p.Refusal != RefusalNothing {
		t.Fatalf("without %+v", p)
	}
	if p := planWith(t, c.env, s, true); len(p.Steps) != 2 || p.Steps[0].Kind != stand.StepDepartmentCreate || p.Steps[0].Reach != nil {
		t.Fatalf("with %+v", p)
	}
	for _, bad := range []string{`{"stand":{},"with_departments":true}`, `{"stand":` + string(stand.Encode(s)) + `,"other":1}`} {
		if rec := c.do("admin", PlanPath, bad); rec.Code != http.StatusBadRequest {
			t.Fatalf("%s: %d", bad, rec.Code)
		}
	}
}

// From the web terminal apply asks for a confirmation in the browser with
// the structure steps and their reach, never a person; RunConfirmed plans
// once more with the departments and applies only what the browser
// confirmed with the numbers of that plan.
func TestApplyStructureTerminal(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	who := access.Principal{ID: acc1, Fresh: true}
	target := c.withGroup(t)
	target.Departments = append(target.Departments, stand.Department{Key: "tennis", Name: "Tennis", FeeTypes: []stand.FeeType{}})
	p := planWith(t, c.env, target, true)
	body := `{"stand":` + string(stand.Encode(target)) + `,"plan_id":"` + p.PlanID + `","with_departments":true}`
	before := c.snapshot(t)
	rec := c.do("stale", ApplyPath, body, "t1")
	if rec.Code != http.StatusAccepted || len(c.conf.requested) != 1 {
		t.Fatalf("terminal: %d %s", rec.Code, rec.Body)
	}
	a := c.conf.requested[0]
	want := []terminal.StructureStep{
		{Kind: "department_create", Department: "tennis", Name: "Tennis"},
		{Kind: "group_create", Group: "fb-alle", Name: "Fußball alle", GroupKind: "rule", Rule: []terminal.RuleLine{{Department: "fussball"}}},
		{Kind: "role_group_bind", Role: "imker", Group: "fb-alle", Reach: intp(3), Confirm: "imker@fb-alle"},
	}
	if !a.WithDepartments || a.PlanID != p.PlanID || !reflect.DeepEqual(a.Structure, want) {
		t.Fatalf("action %+v", a)
	}
	if msg, _ := json.Marshal(a); strings.Contains(string(msg), "-4000-8000-") {
		t.Fatalf("the confirmation names a member or an account: %s", msg)
	}

	for name, conf := range map[string]struct {
		structure bool
		reach     map[string]int
	}{
		"nothing":       {},
		"no structure":  {false, map[string]int{"imker@fb-alle": 3}},
		"no reach":      {true, nil},
		"wrong reach":   {true, map[string]int{"imker@fb-alle": 2}},
		"another's key": {true, map[string]int{"imker@aktive": 3}},
	} {
		run := a
		run.ConfirmStructure, run.ConfirmReach = conf.structure, conf.reach
		if _, _, status, code := c.h.RunConfirmed(ctx, who, "sess-t", run); status != http.StatusConflict || code != RefusalConfirmationRequired {
			t.Fatalf("%s: %d %s", name, status, code)
		}
	}
	if c.snapshot(t) != before || len(c.audit.all()) != 0 {
		t.Fatal("something changed")
	}

	// A plan without departments is another plan.
	run := a
	run.WithDepartments, run.ConfirmStructure, run.ConfirmReach = false, true, map[string]int{"imker@fb-alle": 3}
	if _, _, status, code := c.h.RunConfirmed(ctx, who, "sess-t", run); status != http.StatusConflict || code != "plan_changed" {
		t.Fatalf("without departments: %d %s", status, code)
	}
	run.WithDepartments = true
	id, ans, status, code := c.h.RunConfirmed(ctx, who, "sess-t", run)
	if code != "" || id != "" || ans != (rolesOnlyJSON{RolesApplied: true, Verified: true}) {
		t.Fatalf("confirmed: %q %v %d %s", id, ans, status, code)
	}
	if e := c.audit.all()[0]; e.Details["via"] != ViaTerminal || e.Details["bindings"] != "1" || e.Details["departments"] != "1" {
		t.Fatalf("transport.apply %+v", e.Details)
	}
	var sources []string
	for _, re := range c.roleEntries(t) {
		if re.Action == "department.create" || re.Action == "group.create" || re.Action == "role.group_bind" {
			sources = append(sources, re.Action+"="+re.Details["source"])
		}
	}
	// Two of the club env, three of the transport.
	if want := []string{"department.create=", "group.create=", "department.create=transport", "group.create=transport", "role.group_bind=transport"}; !reflect.DeepEqual(sources[len(sources)-3:], want[2:]) {
		t.Fatalf("entries %v", sources)
	}
}

// From the web terminal a reach that changes between the request and the
// confirmation changes the plan: nothing is applied.
func TestApplyStructureTerminalReachChanged(t *testing.T) {
	c := newClubEnv(t)
	target := c.withGroup(t)
	p := planWith(t, c.env, target, false)
	if rec := c.do("stale", ApplyPath, applyBody(target, p.PlanID), "t1"); rec.Code != http.StatusAccepted {
		t.Fatalf("terminal: %d %s", rec.Code, rec.Body)
	}
	a := c.conf.requested[0]
	a.ConfirmStructure, a.ConfirmReach = true, map[string]int{"imker@fb-alle": 3}
	c.member(t, 3)
	before := c.snapshot(t)
	if _, _, status, code := c.h.RunConfirmed(context.Background(), access.Principal{ID: acc1, Fresh: true}, "sess-t", a); status != http.StatusConflict || code != "plan_changed" {
		t.Fatalf("%d %s", status, code)
	}
	if c.snapshot(t) != before || len(c.audit.all()) != 0 {
		t.Fatal("something changed")
	}
}

// release checks the confirmation once more against the plan of its
// write transaction: without it nothing is applied.
func TestReleaseChecksConfirmationInTx(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	target := c.withGroup(t)
	plan, err := c.h.planned(ctx, target, stand.Options{})
	if err != nil {
		t.Fatal(err)
	}
	before := c.snapshot(t)
	rq := requester{p: access.Principal{ID: acc1, Fresh: true}, via: ViaWeb, confirm: confirmation{structure: true, reach: map[string]int{"imker@fb-alle": 2}}}
	out := c.h.release(ctx, rq, target, plan)
	if out.status != http.StatusConflict || out.code != RefusalConfirmationRequired || !reflect.DeepEqual(out.reach, map[string]int{"imker@fb-alle": 3}) {
		t.Fatalf("%+v", out)
	}
	// Only the two entries of the transport itself, in the fake log.
	if c.snapshot(t) != before || len(c.audit.all()) != 2 {
		t.Fatal("something changed")
	}
}

// More structure steps than the confirmation next to a terminal shows are
// refused there before anything is asked for.
func TestApplyStructureTerminalTooMany(t *testing.T) {
	c := newClubEnv(t)
	target := c.withGroup(t)
	for i := range stand.MaxDepartments - 1 {
		target.Departments = append(target.Departments, stand.Department{Key: fmt.Sprintf("d%03d", i), Name: "D", FeeTypes: []stand.FeeType{}})
	}
	p := planWith(t, c.env, target, true)
	if !p.Applicable || len(p.Steps) <= terminal.MaxStructureSteps {
		t.Fatalf("plan with %d steps: %s", len(p.Steps), p.Refusal)
	}
	body := `{"stand":` + string(stand.Encode(target)) + `,"plan_id":"` + p.PlanID + `","with_departments":true}`
	var refused []string
	c.h.opts.Refused = func(code string) { refused = append(refused, code) }
	if rec := c.do("stale", ApplyPath, body, "t1"); rec.Code != http.StatusConflict || errorOf(rec) != CodeTooManyStructureSteps || len(c.conf.requested) != 0 {
		t.Fatalf("terminal: %d %s", rec.Code, rec.Body)
	}
	if !slices.Equal(refused, []string{CodeTooManyStructureSteps}) {
		t.Fatalf("refused %v", refused)
	}
}

// The warning next to a binding names the sensitive rights of its role as
// the file defines it, else as production does.
func TestSensitiveOf(t *testing.T) {
	target := stand.Stand{Roles: []stand.Role{{ID: "kasse", Rights: []string{"core.members.read", "core.roles.write", "core.accounts.lock"}}}}
	current := stand.Stand{Roles: []stand.Role{{ID: "kasse", Rights: []string{"core.roles.write"}}, {ID: "vorstand", Rights: []string{"core.accounts.lock"}}}}
	for _, tc := range []struct {
		role string
		want []string
	}{
		{"kasse", []string{"core.roles.write", "core.accounts.lock"}},
		{"vorstand", []string{"core.accounts.lock"}},
		{"imker", nil},
	} {
		if got := sensitiveOf(tc.role, target, current); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.role, got, tc.want)
		}
	}
}

// A transport never moves a department, so it cannot widen the scope of
// a role assigned with a scope for the new parent: the plan only notes the
// move and changes nothing (part 4-i, AC 10; moving by hand goes through
// the StructureGuard of rolereach).
func TestPlanScopedMoveNotTransported(t *testing.T) {
	c := newClubEnv(t)
	ctx := context.Background()
	tennis, err := c.depts.Create(ctx, root, departments.NewDepartment{Name: "Tennis", Key: "tennis"})
	if err != nil {
		t.Fatal(err)
	}
	for _, err := range []error{
		c.roles.ApplyDefinitions(ctx, root, []roles.Change{{ID: "leitung", Create: true, Name: "Leitung", Rights: []access.Right{access.MembersRead, access.MembersWrite}}}),
		c.roles.AssignScoped(ctx, root, "00000000-0000-4000-8000-000000000100", "leitung", c.fussball),
	} {
		if err != nil {
			t.Fatal(err)
		}
	}
	target := c.prodStand(t)
	for i := range target.Departments {
		if target.Departments[i].Key == "tennis" {
			target.Departments[i].Parent = "fussball"
		}
	}
	before := c.snapshot(t)
	p := planWith(t, c.env, target, true)
	if p.Applicable || len(p.Steps) != 0 || len(p.Notes) != 1 || p.Notes[0].Code != stand.NoteDepartmentMoved {
		t.Fatalf("plan %+v", p)
	}
	var parent sql.NullString
	if err := c.st.DB().QueryRow(`SELECT parent_id FROM departments WHERE id = ?`, tennis.ID).Scan(&parent); err != nil || parent.Valid {
		t.Fatalf("parent of Tennis = %v, %v", parent, err)
	}
	if c.snapshot(t) != before {
		t.Fatal("the plan changed something")
	}
}
