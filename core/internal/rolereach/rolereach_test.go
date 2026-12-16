package rolereach

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// resolver is the resolver vos-core wires.
type resolver struct{}

func (resolver) GroupsOfMember(ctx context.Context, q roles.Querier, memberID, day string) ([]string, error) {
	return groups.GroupsOfMember(ctx, q, memberID, day)
}

func (resolver) MembersOf(ctx context.Context, q roles.Querier, groupID, day string) ([]string, error) {
	return groups.MembersOf(ctx, q, groupID, day)
}

func (resolver) MembersReached(ctx context.Context, q roles.Querier, groupID, day string) ([]string, error) {
	return groups.MembersReached(ctx, q, groupID, day)
}

// env is the core with roles, departments, groups and the guards of this
// package, as vos-core wires them. Accounts: root (admin) and kw with the
// role kassenwart (members and roles, read and write). Roles: "lesen"
// (members read, kw may assign it) and "vorstand" (club write, kw may
// not).
type env struct {
	t      *testing.T
	ctx    context.Context
	st     *store.Store
	roles  *roles.Service
	depts  *departments.Service
	groups *groups.Service
	reach  *Checker
	root   audit.Actor
	kw     audit.Actor
	n      int
}

func newEnv(t *testing.T) *env {
	t.Helper()
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: make([]byte, audit.KeySize)})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	r, err := roles.New(st, log, cat)
	if err != nil {
		t.Fatal(err)
	}
	r.SetGroupRoles(resolver{})
	d, err := departments.New(st, log, 3)
	if err != nil {
		t.Fatal(err)
	}
	g, err := groups.New(st, log)
	if err != nil {
		t.Fatal(err)
	}
	c, err := New(r)
	if err != nil {
		t.Fatal(err)
	}
	d.SetMembershipGuard(c.MembershipGuard())
	d.SetStructureGuard(c.StructureGuard())
	g.SetGroupGuard(c.GroupGuard())
	e := &env{t: t, ctx: ctx, st: st, roles: r, depts: d, groups: g, reach: c}
	e.root = audit.Actor{Type: audit.ActorUser, ID: e.account("")}
	e.kw = audit.Actor{Type: audit.ActorUser, ID: e.account("")}
	e.must(r.Assign(ctx, e.root.ID, roles.AdminRole))
	e.role("kassenwart", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
	e.must(r.AssignAs(ctx, e.root, e.kw.ID, "kassenwart"))
	e.role("lesen", access.MembersRead)
	e.role("vorstand", access.ClubWrite)
	return e
}

func (e *env) must(err error) {
	e.t.Helper()
	if err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().ExecContext(e.ctx, q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) id() string {
	e.n++
	return fmt.Sprintf("00000000-0000-4000-8000-%012x", e.n)
}

const stamp = "2026-01-01T08:00:00Z"

// account adds a regular account of the member ("" for none) and returns
// its id.
func (e *env) account(member string) string {
	e.t.Helper()
	id := e.id()
	var m any
	if member != "" {
		m = member
	}
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'X', ?, ?)`, id, stamp, m)
	return id
}

// member adds a member who joined in 2020, leaving on leftOn ("" never),
// with an account if withAccount; it returns member and account id.
func (e *env) member(withAccount bool, leftOn string) (string, string) {
	e.t.Helper()
	id := e.id()
	var left any
	if leftOn != "" {
		left = leftOn
	}
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, 'Erika', 'Mustermann', '2020-01-01', ?, ?, ?)`,
		id, left, stamp, stamp)
	if !withAccount {
		return id, ""
	}
	return id, e.account(id)
}

func (e *env) role(id string, rights ...access.Right) {
	e.t.Helper()
	if _, err := e.roles.CreateRole(e.ctx, e.root, id, id, rights); err != nil {
		e.t.Fatal(err)
	}
}

func (e *env) dept(name, parent string) string {
	e.t.Helper()
	d, err := e.depts.Create(e.ctx, e.root, departments.NewDepartment{Name: name, ParentID: parent})
	e.must(err)
	return d.ID
}

func (e *env) fee(dept, name string) string {
	e.t.Helper()
	f, err := e.depts.CreateFeeType(e.ctx, e.root, dept, departments.NewFeeType{Name: name})
	e.must(err)
	return f.ID
}

func (e *env) ruleGroup(name string, rule ...groups.RuleLine) string {
	e.t.Helper()
	g, err := e.groups.Create(e.ctx, e.root, groups.NewGroup{Name: name, Kind: groups.KindRule, Rule: rule})
	e.must(err)
	return g.ID
}

func (e *env) manualGroup(name string) string {
	e.t.Helper()
	g, err := e.groups.Create(e.ctx, e.root, groups.NewGroup{Name: name, Kind: groups.KindManual})
	e.must(err)
	return g.ID
}

// bind binds role to group as root, confirming the reach if asked.
func (e *env) bind(role, group string) {
	e.t.Helper()
	err := e.roles.BindGroup(e.ctx, e.root, role, group, nil)
	var cerr *roles.ConfirmationError
	if errors.As(err, &cerr) {
		err = e.roles.BindGroup(e.ctx, e.root, role, group, &cerr.Reach)
	}
	e.must(err)
}

func (e *env) join(member, dept, fee, start string) string {
	e.t.Helper()
	m, err := e.depts.Add(e.ctx, e.root, access.Scope{All: true}, member, departments.NewMembership{DepartmentID: dept, FeeTypeID: fee, StartedOn: start})
	e.must(err)
	return m.ID
}

// snapshot is every row of the tables a refused change must leave as they
// were, and the number of audit entries.
func (e *env) snapshot() string {
	e.t.Helper()
	var b strings.Builder
	for _, table := range []string{"members", "accounts", "departments", "fee_types", "department_memberships", "groups", "group_rules", "group_members", "role_group_assignments", "role_assignments", "audit_log"} {
		rows, err := e.st.DB().QueryContext(e.ctx, `SELECT * FROM `+table+` ORDER BY 1`)
		e.must(err)
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			e.must(rows.Scan(ptrs...))
			fmt.Fprintln(&b, table, vals)
		}
		rows.Close()
	}
	return b.String()
}

func day(offset int) string { return time.Now().AddDate(0, 0, offset).Format(time.DateOnly) }

// refused runs fn and checks that it fails with the bare access.ErrForbidden
// and changes nothing at all.
func (e *env) refused(fn func() error) {
	e.t.Helper()
	before := e.snapshot()
	err := fn()
	if !errors.Is(err, access.ErrForbidden) {
		e.t.Fatalf("err = %v, want ErrForbidden", err)
	}
	var fe *access.ForbiddenError
	if errors.As(err, &fe) {
		e.t.Fatalf("refusal names rights: %v", fe.Rights)
	}
	if after := e.snapshot(); after != before {
		e.t.Fatalf("a refused change was written:\nbefore\n%s\nafter\n%s", before, after)
	}
}

type outcome int

const (
	allowed outcome = iota
	forbidden
)

func (e *env) expect(want outcome, fn func() error) {
	e.t.Helper()
	if want == forbidden {
		e.refused(fn)
		return
	}
	e.must(fn())
}

// Way 1 and 4: every write of memberships compares the roles the member's
// account reaches before and after, on any day from today on (AC 5).
func TestMembershipGuard(t *testing.T) {
	type setup struct {
		e               *env
		member, acc     string
		fb, sub, other  string
		jugend, aktive  string
		vorstandGroup   string
		otherMembership string
		memberNoAccount string
		tennisVorstand  string
		past            string // membership of member in FB, 2021
		leaving         string // member with account, leaving on day 40
	}
	prepare := func(t *testing.T) *setup {
		e := newEnv(t)
		s := &setup{e: e}
		s.fb = e.dept("Fußball", "")
		s.sub = e.dept("Jugend", s.fb)
		s.other = e.dept("Tennis", "")
		s.jugend = e.fee(s.fb, "Jugend")
		s.aktive = e.fee(s.fb, "Aktive")
		// vorstand comes to everyone in FB and its sub-departments, and to
		// the active players of FB.
		s.vorstandGroup = e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: s.fb, Subtree: true})
		e.bind("vorstand", s.vorstandGroup)
		aktiveGroup := e.ruleGroup("Aktive", groups.RuleLine{DepartmentID: s.fb, FeeTypeID: s.aktive})
		e.bind("lesen", aktiveGroup)
		// Tennis players with the fee type "Vorstand" get vorstand too.
		s.tennisVorstand = e.fee(s.other, "Vorstand")
		e.bind("vorstand", e.ruleGroup("Tennis-Vorstand", groups.RuleLine{DepartmentID: s.other, FeeTypeID: s.tennisVorstand}))
		s.member, s.acc = e.member(true, "")
		s.otherMembership = e.join(s.member, s.other, "", "2024-01-01")
		s.past = e.joinAsRoot(s.member, s.fb, "", "2021-01-01", "2021-12-31")
		s.leaving, _ = e.member(true, day(40))
		s.memberNoAccount, _ = e.member(false, "")
		return s
	}
	tests := []struct {
		name string
		run  func(s *setup, by audit.Actor) error
		kw   outcome // by kw, who may assign lesen but not vorstand
		root outcome
	}{
		{"add a current membership", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.member, departments.NewMembership{DepartmentID: s.fb, StartedOn: "2025-01-01"})
			return err
		}, forbidden, allowed},
		{"add a membership in a sub-department (subtree)", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.member, departments.NewMembership{DepartmentID: s.sub, StartedOn: day(0)})
			return err
		}, forbidden, allowed},
		{"add a membership that starts next month", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.member, departments.NewMembership{DepartmentID: s.fb, StartedOn: day(30)})
			return err
		}, forbidden, allowed},
		{"reopen a past membership (PATCH ended_on)", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.UpdateMembership(s.e.ctx, by, access.Scope{All: true}, s.member, s.past, departments.MembershipChanges{EndedOn: ptr("")})
			return err
		}, forbidden, allowed},
		{"move a past membership into the future (PATCH started_on)", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.UpdateMembership(s.e.ctx, by, access.Scope{All: true}, s.member, s.past, departments.MembershipChanges{StartedOn: ptr(day(20)), EndedOn: ptr("")})
			return err
		}, forbidden, allowed},
		{"end a membership in another department", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.UpdateMembership(s.e.ctx, by, access.Scope{All: true}, s.member, s.otherMembership, departments.MembershipChanges{EndedOn: ptr(day(5))})
			return err
		}, allowed, allowed},
		{"fee change to a fee type of vorstand from next week", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.ChangeFee(s.e.ctx, by, access.Scope{All: true}, s.member, s.otherMembership, s.tennisVorstand, day(7))
			return err
		}, forbidden, allowed},
		{"fee change to Aktive from next week (lesen, kw may assign it)", func(s *setup, by audit.Actor) error {
			// The membership in FB reaches vorstand already; Aktive adds lesen.
			id := s.e.join(s.member, s.fb, s.jugend, "2024-01-01")
			_, err := s.e.depts.ChangeFee(s.e.ctx, by, access.Scope{All: true}, s.member, id, s.aktive, day(7))
			return err
		}, allowed, allowed},
		{"remove a membership", func(s *setup, by audit.Actor) error {
			id := s.e.join(s.member, s.fb, "", "2024-01-01")
			return s.e.depts.RemoveMembership(s.e.ctx, by, access.Scope{All: true}, s.member, id)
		}, allowed, allowed},
		{"member without account", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.memberNoAccount, departments.NewMembership{DepartmentID: s.fb, StartedOn: day(0)})
			return err
		}, allowed, allowed},
		{"role reached before already", func(s *setup, by audit.Actor) error {
			s.e.join(s.member, s.fb, "", "2024-01-01")
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.member, departments.NewMembership{DepartmentID: s.sub, StartedOn: day(0)})
			return err
		}, allowed, allowed},
		{"locked account (unlocking checks)", func(s *setup, by audit.Actor) error {
			s.e.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, stamp, s.acc)
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.member, departments.NewMembership{DepartmentID: s.fb, StartedOn: day(0)})
			return err
		}, allowed, allowed},
		{"member leaving later: reached until then", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Add(s.e.ctx, by, access.Scope{All: true}, s.leaving, departments.NewMembership{DepartmentID: s.fb, StartedOn: day(10)})
			return err
		}, forbidden, allowed},
		{"in the transaction of an import (AddTx)", func(s *setup, by audit.Actor) error {
			return s.e.st.Tx(s.e.ctx, func(tx *sql.Tx) error {
				// Only if the member has none yet, as the import of a club does.
				_, err := s.e.depts.AddTx(s.e.ctx, tx, by, s.leaving, departments.NewMembership{DepartmentID: s.fb, StartedOn: "2025-01-01"}, true)
				return err
			})
		}, forbidden, allowed},
	}
	for _, tt := range tests {
		for _, who := range []string{"kw", "root"} {
			t.Run(tt.name+" by "+who, func(t *testing.T) {
				s := prepare(t)
				by, want := s.e.kw, tt.kw
				if who == "root" {
					by, want = s.e.root, tt.root
				}
				s.e.expect(want, func() error { return tt.run(s, by) })
			})
		}
	}
}

// joinAsRoot adds a membership with an end, as root.
func (e *env) joinAsRoot(member, dept, fee, start, end string) string {
	e.t.Helper()
	id := e.join(member, dept, fee, start)
	_, err := e.depts.UpdateMembership(e.ctx, e.root, access.Scope{All: true}, member, id, departments.MembershipChanges{EndedOn: &end})
	e.must(err)
	return id
}

func ptr(s string) *string { return &s }

// Way 2: moving or deleting a department and deleting a fee type ask for
// every role bound to a rule group whose rule names a department on the
// path to the top, before or after (AC 6).
func TestStructureGuard(t *testing.T) {
	type setup struct {
		e                   *env
		fb, tennis, emptyFB string
		fee                 string
	}
	prepare := func(t *testing.T, role string) *setup {
		e := newEnv(t)
		s := &setup{e: e}
		s.fb = e.dept("Fußball", "")
		s.tennis = e.dept("Tennis", "")
		s.emptyFB = e.dept("Alte Herren", s.fb)
		s.fee = e.fee(s.fb, "Passiv")
		if role != "" {
			e.bind(role, e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: s.fb, Subtree: true}))
		}
		m, _ := e.member(true, "")
		e.join(m, s.tennis, "", "2024-01-01")
		return s
	}
	ops := []struct {
		name string
		run  func(s *setup, by audit.Actor) error
	}{
		{"move Tennis below Fußball", func(s *setup, by audit.Actor) error {
			_, err := s.e.depts.Update(s.e.ctx, by, s.tennis, departments.DepartmentChanges{ParentID: &s.fb})
			return err
		}},
		{"move Alte Herren to the top", func(s *setup, by audit.Actor) error {
			top := ""
			_, err := s.e.depts.Update(s.e.ctx, by, s.emptyFB, departments.DepartmentChanges{ParentID: &top})
			return err
		}},
		{"delete Alte Herren", func(s *setup, by audit.Actor) error { return s.e.depts.Delete(s.e.ctx, by, s.emptyFB) }},
		{"delete the fee type of Fußball", func(s *setup, by audit.Actor) error { return s.e.depts.DeleteFeeType(s.e.ctx, by, s.fee) }},
	}
	for _, op := range ops {
		for _, tc := range []struct {
			name string
			role string
			by   func(s *setup) audit.Actor
			want outcome
		}{
			{"kw, vorstand bound", "vorstand", func(s *setup) audit.Actor { return s.e.kw }, forbidden},
			{"root, vorstand bound", "vorstand", func(s *setup) audit.Actor { return s.e.root }, allowed},
			{"kw, lesen bound", "lesen", func(s *setup) audit.Actor { return s.e.kw }, allowed},
			{"kw, nothing bound", "", func(s *setup) audit.Actor { return s.e.kw }, allowed},
		} {
			t.Run(op.name+": "+tc.name, func(t *testing.T) {
				s := prepare(t, tc.role)
				s.e.expect(tc.want, func() error { return op.run(s, tc.by(s)) })
			})
		}
	}
	// Renaming moves nothing and is not checked.
	s := prepare(t, "vorstand")
	name := "Soccer"
	if _, err := s.e.depts.Update(s.e.ctx, s.e.kw, s.fb, departments.DepartmentChanges{Name: &name}); err != nil {
		t.Fatalf("rename = %v", err)
	}
}

// Way 5: adding to a manual group and changing a rule compare before and
// after per account; deleting a group with roles needs the right to
// manage each (AC 8, and AC 7 for a member leaving later).
func TestGroupGuard(t *testing.T) {
	type setup struct {
		e                          *env
		manual, rule, unbound      string
		fb, tennis, empty          string
		member, noAccount, leaving string
		in                         string // member already in the manual group
	}
	prepare := func(t *testing.T) *setup {
		e := newEnv(t)
		s := &setup{e: e}
		s.fb = e.dept("Fußball", "")
		s.tennis = e.dept("Tennis", "")
		s.empty = e.dept("Schach", "")
		s.manual = e.manualGroup("Vorstand")
		e.bind("vorstand", s.manual)
		s.rule = e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: s.fb})
		e.bind("vorstand", s.rule)
		s.unbound = e.manualGroup("Helfer")
		s.member, _ = e.member(true, "")
		e.join(s.member, s.tennis, "", "2024-01-01")
		s.noAccount, _ = e.member(false, "")
		e.join(s.noAccount, s.tennis, "", "2024-01-01")
		s.leaving, _ = e.member(true, day(30))
		s.in, _ = e.member(true, "")
		e.must(e.groups.AddMember(e.ctx, e.root, s.manual, s.in))
		return s
	}
	rule := func(lines ...string) *[]groups.RuleLine {
		out := []groups.RuleLine{}
		for _, d := range lines {
			out = append(out, groups.RuleLine{DepartmentID: d})
		}
		return &out
	}
	tests := []struct {
		name     string
		run      func(s *setup, by audit.Actor) error
		kw, root outcome
	}{
		{"add a member with account", func(s *setup, by audit.Actor) error {
			return s.e.groups.AddMember(s.e.ctx, by, s.manual, s.member)
		}, forbidden, allowed},
		{"add a member leaving later", func(s *setup, by audit.Actor) error {
			return s.e.groups.AddMember(s.e.ctx, by, s.manual, s.leaving)
		}, forbidden, allowed},
		{"add a member without account", func(s *setup, by audit.Actor) error {
			return s.e.groups.AddMember(s.e.ctx, by, s.manual, s.noAccount)
		}, allowed, allowed},
		{"add to a group without role", func(s *setup, by audit.Actor) error {
			return s.e.groups.AddMember(s.e.ctx, by, s.unbound, s.member)
		}, allowed, allowed},
		{"remove a member", func(s *setup, by audit.Actor) error {
			return s.e.groups.RemoveMember(s.e.ctx, by, s.manual, s.in)
		}, allowed, allowed},
		{"rule reaches new accounts", func(s *setup, by audit.Actor) error {
			_, err := s.e.groups.Update(s.e.ctx, by, s.rule, groups.Changes{Rule: rule(s.fb, s.tennis)})
			return err
		}, forbidden, allowed},
		{"rule reaches only members without account or nobody", func(s *setup, by audit.Actor) error {
			_, err := s.e.groups.Update(s.e.ctx, by, s.rule, groups.Changes{Rule: rule(s.fb, s.empty)})
			return err
		}, allowed, allowed},
		{"rename a group", func(s *setup, by audit.Actor) error {
			name := "Leitung"
			_, err := s.e.groups.Update(s.e.ctx, by, s.manual, groups.Changes{Name: &name})
			return err
		}, allowed, allowed},
		{"delete a group with a role", func(s *setup, by audit.Actor) error {
			return s.e.groups.Delete(s.e.ctx, by, s.manual)
		}, forbidden, allowed},
		{"delete a group without role", func(s *setup, by audit.Actor) error {
			return s.e.groups.Delete(s.e.ctx, by, s.unbound)
		}, allowed, allowed},
		{"create a group", func(s *setup, by audit.Actor) error {
			_, err := s.e.groups.Create(s.e.ctx, by, groups.NewGroup{Name: "Neu", Kind: groups.KindRule, Rule: *rule(s.tennis)})
			return err
		}, allowed, allowed},
	}
	for _, tt := range tests {
		for _, who := range []string{"kw", "root"} {
			t.Run(tt.name+" by "+who, func(t *testing.T) {
				s := prepare(t)
				by, want := s.e.kw, tt.kw
				if who == "root" {
					by, want = s.e.root, tt.root
				}
				s.e.expect(want, func() error { return tt.run(s, by) })
			})
		}
	}
}

// Deleting a group records the roles bound to it in group.delete.
func TestGroupDeleteRecordsRoles(t *testing.T) {
	e := newEnv(t)
	g := e.manualGroup("Vorstand")
	e.bind("vorstand", g)
	e.bind("lesen", g)
	e.must(e.groups.Delete(e.ctx, e.root, g))
	var details string
	e.must(e.st.DB().QueryRow(`SELECT details FROM audit_log WHERE action = 'group.delete'`).Scan(&details))
	if details != `{"role_ids":"lesen,vorstand"}` {
		t.Fatalf("details = %s", details)
	}
}

// Way 6: the roles a member reaches through groups, against the actor of
// an invitation, an unlock or a link (AC 9).
func TestCheckMember(t *testing.T) {
	e := newEnv(t)
	fb := e.dept("Fußball", "")
	e.bind("vorstand", e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: fb}))
	e.bind("lesen", e.manualGroup("Helfer"))
	later, _ := e.member(false, "")
	e.join(later, fb, "", day(60))
	none, _ := e.member(false, "")
	gone, _ := e.member(false, day(10))
	// A membership that starts after the leaving date, as left by moving
	// the date earlier.
	e.exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?)`,
		e.id(), gone, fb, day(20), stamp, stamp)
	for _, tc := range []struct {
		name   string
		member string
		by     audit.Actor
		want   outcome
	}{
		{"reaches vorstand later, kw", later, e.kw, forbidden},
		{"reaches vorstand later, root", later, e.root, allowed},
		{"reaches vorstand later, inviting account gone", later, audit.Actor{Type: audit.ActorUser}, forbidden},
		{"reaches nothing, inviting account gone", none, audit.Actor{Type: audit.ActorUser}, allowed},
		{"reaches nothing, kw", none, e.kw, allowed},
		{"membership only after leaving", gone, e.kw, allowed},
		{"unknown member", "00000000-0000-4000-8000-ffffffffffff", e.kw, allowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := e.st.Tx(e.ctx, func(tx *sql.Tx) error { return e.reach.CheckMember(e.ctx, tx, tc.by, tc.member) })
			if got := errors.Is(err, access.ErrForbidden); got != (tc.want == forbidden) || (!got && err != nil) {
				t.Fatalf("CheckMember = %v", err)
			}
		})
	}
}

// Way 3: recording, moving or taking back a leaving date (AC 7). Roles
// through groups end on the leaving day without a further check, so the
// actor must be able to manage them; a later date or taking it back can
// bring roles that need the right to assign them.
func TestCheckLeave(t *testing.T) {
	e := newEnv(t)
	fb := e.dept("Fußball", "")
	e.bind("vorstand", e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: fb}))
	// in: in FB now. later: in FB from day 20, leaving on day 10, so it
	// reaches vorstand only if the date moves past day 20 or goes.
	in, inAcc := e.member(true, "")
	e.join(in, fb, "", "2024-01-01")
	later, laterAcc := e.member(true, "")
	e.join(later, fb, "", day(20))
	e.exec(`UPDATE members SET left_on = ? WHERE id = ?`, day(10), later)
	plain, _ := e.member(true, "")
	noAccount, _ := e.member(false, "")
	e.join(noAccount, fb, "", "2024-01-01")
	self := func(acc string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: acc} }
	system := audit.Actor{Type: audit.ActorSystem, ID: "members"}
	for _, tc := range []struct {
		name   string
		member string
		by     audit.Actor
		leftOn string
		want   outcome
	}{
		{"leaving of a member with a group role, kw", in, e.kw, day(5), forbidden},
		{"leaving of a member with a group role, root", in, e.root, day(5), allowed},
		{"leaving of a member with a group role, the account itself", in, self(inAcc), day(5), allowed},
		{"leaving of a member with a group role, the system", in, system, day(0), allowed},
		{"leaving of a member without group role, kw", plain, e.kw, day(5), allowed},
		{"leaving of a member without account, kw", noAccount, e.kw, day(5), allowed},
		{"taking back a leaving that would bring vorstand, root", later, e.root, "", allowed},
		{"taking back a leaving that would bring vorstand, kw", later, e.kw, "", forbidden},
		{"taking back a leaving that would bring vorstand, the account itself", later, self(laterAcc), "", forbidden},
		{"moving the date past the start, the account itself", later, self(laterAcc), day(30), forbidden},
		{"moving the date earlier, the account itself", later, self(laterAcc), day(5), allowed},
		{"moving the date earlier, kw", later, e.kw, day(5), allowed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := e.leave(tc.by, tc.member, tc.leftOn)
			if got := errors.Is(err, access.ErrForbidden); got != (tc.want == forbidden) || (!got && err != nil) {
				t.Fatalf("CheckLeave = %v", err)
			}
		})
	}
}

// errRollback undoes a change that a test only checks.
var errRollback = errors.New("rollback")

// leave stores the leaving date leftOn ("" for none) of the member and
// runs CheckLeave in the same transaction, as members does; the change is
// rolled back in any case.
func (e *env) leave(by audit.Actor, member, leftOn string) error {
	e.t.Helper()
	err := e.st.Tx(e.ctx, func(tx *sql.Tx) error {
		var old sql.NullString
		if err := tx.QueryRowContext(e.ctx, `SELECT left_on FROM members WHERE id = ?`, member).Scan(&old); err != nil {
			return err
		}
		var left any
		if leftOn != "" {
			left = leftOn
		}
		if _, err := tx.ExecContext(e.ctx, `UPDATE members SET left_on = ? WHERE id = ?`, left, member); err != nil {
			return err
		}
		if err := e.reach.CheckLeave(e.ctx, tx, by, member, old.String); err != nil {
			return err
		}
		return errRollback
	})
	if errors.Is(err, errRollback) {
		return nil
	}
	return err
}

// The days that matter: today, later starts, the day after each end, none
// from the leaving date on.
func TestDays(t *testing.T) {
	ms := []departments.Membership{
		{StartedOn: "2026-01-01", EndedOn: "2026-11-30"},
		{StartedOn: "2026-12-15"},
		{StartedOn: "2025-01-01", EndedOn: "2025-12-31"},
	}
	for _, tc := range []struct {
		leftOn string
		want   string
	}{
		{"", "[2026-11-19 2026-12-01 2026-12-15]"},
		{"2026-12-15", "[2026-11-19 2026-12-01]"},
		{"2026-11-19", "[]"},
	} {
		if got := fmt.Sprint(days("2026-11-19", tc.leftOn, ms)); got != tc.want {
			t.Errorf("days(left %q) = %s, want %s", tc.leftOn, got, tc.want)
		}
	}
}

// A guard that cannot read refuses: the error rolls the write back.
func TestGuardErrorRollsBack(t *testing.T) {
	e := newEnv(t)
	fb := e.dept("Fußball", "")
	e.bind("vorstand", e.ruleGroup("Fußball", groups.RuleLine{DepartmentID: fb}))
	m, _ := e.member(true, "")
	before := e.snapshot()
	e.exec(`ALTER TABLE role_group_assignments RENAME TO role_group_assignments_gone`)
	_, err := e.depts.Add(e.ctx, e.root, access.Scope{All: true}, m, departments.NewMembership{DepartmentID: fb, StartedOn: day(0)})
	e.exec(`ALTER TABLE role_group_assignments_gone RENAME TO role_group_assignments`)
	if err == nil {
		t.Fatal("a failing guard let the write pass")
	}
	if after := e.snapshot(); after != before {
		t.Fatal("a failing guard left the write")
	}
}
