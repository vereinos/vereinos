package roles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/groups"
)

// Club structure for the tests of roles through groups: department FB, a
// rule group "all of FB" and a manual group. The fixture's today is
// 2026-10-22.
const (
	depFB     = "00000000-0000-4000-8000-0000000000d1"
	ruleGroup = "00000000-0000-4000-8000-0000000000b1"
	manGroup  = "00000000-0000-4000-8000-0000000000b2"
	noGroup   = "00000000-0000-4000-8000-0000000000b9"
	stamp     = "2026-10-01T08:00:00Z"
)

// testResolver is the resolver vos-core wires, on package groups.
type testResolver struct{}

func (testResolver) GroupsOfMember(ctx context.Context, q Querier, memberID, day string) ([]string, error) {
	return groups.GroupsOfMember(ctx, q, memberID, day)
}

func (testResolver) MembersOf(ctx context.Context, q Querier, groupID, day string) ([]string, error) {
	return groups.MembersOf(ctx, q, groupID, day)
}

func (testResolver) MembersReached(ctx context.Context, q Querier, groupID, day string) ([]string, error) {
	return groups.MembersReached(ctx, q, groupID, day)
}

// newGroupFixture is the fixture of setup with the club structure above,
// the role "trainer" (members read, roles read and write: a sensitive
// right) bound to the rule group and "lesen" bound to the manual group.
func newGroupFixture(t *testing.T) *fixture {
	t.Helper()
	f := newFixture(t)
	f.setup()
	f.svc.SetGroupRoles(testResolver{})
	f.exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, 'fb', NULL, 'Fußball', ?, ?)`, depFB, stamp, stamp)
	f.exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, 'fb', 'Fußball', 'rule', ?, ?)`, ruleGroup, stamp, stamp)
	f.exec(`INSERT INTO group_rules (group_id, position, department_id, subtree) VALUES (?, 0, ?, 0)`, ruleGroup, depFB)
	f.exec(`INSERT INTO groups (id, key, name, kind, created_at, updated_at) VALUES (?, 'helfer', 'Helfer', 'manual', ?, ?)`, manGroup, stamp, stamp)
	f.create("trainer", access.MembersRead, access.RolesRead, access.RolesWrite)
	f.bindConfirmed("trainer", ruleGroup)
	f.must(f.svc.BindGroup(f.ctx, root, "lesen", manGroup, nil))
	return f
}

// bindConfirmed binds role to group as root, with the reach the service
// asks for.
func (f *fixture) bindConfirmed(role, group string) {
	f.t.Helper()
	err := f.svc.BindGroup(f.ctx, root, role, group, nil)
	var cerr *ConfirmationError
	if errors.As(err, &cerr) {
		err = f.svc.BindGroup(f.ctx, root, role, group, &cerr.Reach)
	}
	f.must(err)
}

// person describes a member and its account for the tests below.
type person struct {
	start, end string // membership in FB; none if start is ""
	manual     bool   // entry in the manual group
	leftOn     string
	disabled   bool
	noMember   bool // account without a member
	guest      bool
	erased     bool // member erased, account kept (last admin)
	direct     string
}

var personN int

// add creates the account acct(name) and, unless p says otherwise, its
// member; it returns the member id.
func (f *fixture) add(name string, p person) string {
	f.t.Helper()
	personN++
	member := fmt.Sprintf("00000000-0000-4000-8000-%012x", 0x1000+personN)
	id := acct(name)
	switch {
	case p.guest:
		f.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Gast', ?, 'guest')`, id, stamp)
		return ""
	case p.noMember:
		f.account(id)
	default:
		var left any
		if p.leftOn != "" {
			left = p.leftOn
		}
		f.exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, 'Erika', 'Muster', '2020-01-01', ?, ?, ?)`,
			member, left, stamp, stamp)
		f.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', ?, ?)`, id, stamp, member)
	}
	if p.direct != "" {
		f.must(f.svc.AssignAs(f.ctx, root, id, p.direct))
	}
	if p.start != "" {
		var end any
		if p.end != "" {
			end = p.end
		}
		f.exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, ended_on, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			fmt.Sprintf("00000000-0000-4000-8000-%012x", 0x2000+personN), member, depFB, p.start, end, stamp, stamp)
	}
	if p.manual {
		f.exec(`INSERT INTO group_members (group_id, member_id, added_at) VALUES (?, ?, ?)`, manGroup, member, stamp)
	}
	if p.disabled {
		f.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, stamp, id)
	}
	if p.erased {
		f.exec(`UPDATE accounts SET member_erased_at = ? WHERE id = ?`, stamp, id)
		f.exec(`DELETE FROM members WHERE id = ?`, member)
	}
	return member
}

// Every reader of the roles of an account sees the roles through groups,
// with their origin, and only for an eligible account on the days its
// member is in the group (AC 2).
func TestEffectiveRoles(t *testing.T) {
	group, manual := OriginGroupPrefix+ruleGroup, OriginGroupPrefix+manGroup
	trainerRights := []access.Right{access.MembersRead, access.RolesRead, access.RolesWrite}
	tests := []struct {
		name   string
		p      person
		roles  map[string][]string // role → origins
		rights []access.Right      // core rights (CoreGrants)
	}{
		{"direct only", person{noMember: true, direct: "trainer"}, map[string][]string{"trainer": {OriginDirect}}, trainerRights},
		{"through the rule group", person{start: "2026-01-01"}, map[string][]string{"trainer": {group}}, trainerRights},
		{"through the manual group", person{manual: true}, map[string][]string{"lesen": {manual}}, []access.Right{access.MembersRead}},
		{"direct and through a group", person{start: "2026-01-01", direct: "trainer"}, map[string][]string{"trainer": {OriginDirect, group}}, trainerRights},
		{"two roles from two groups", person{start: "2026-01-01", manual: true}, map[string][]string{"lesen": {manual}, "trainer": {group}}, trainerRights},
		{"group only from next month", person{start: "2026-11-01"}, nil, nil},
		{"membership ended yesterday", person{start: "2026-01-01", end: "2026-10-21"}, nil, nil},
		{"membership ends today", person{start: "2026-01-01", end: "2026-10-22"}, map[string][]string{"trainer": {group}}, trainerRights},
		{"locked account", person{start: "2026-01-01", manual: true, disabled: true}, nil, nil},
		{"guest", person{guest: true}, nil, nil},
		{"account without member", person{noMember: true}, nil, nil},
		{"leaving tomorrow: still holds it", person{start: "2026-01-01", leftOn: "2026-10-23"}, map[string][]string{"trainer": {group}}, trainerRights},
		{"leaving today: holds none", person{start: "2026-01-01", manual: true, leftOn: "2026-10-22"}, nil, nil},
		{"member erased", person{start: "2026-01-01", erased: true}, nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newGroupFixture(t)
			f.add("x", tt.p)
			id := acct("x")

			held, err := f.svc.RolesWithOrigins(f.ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string][]string{}
			for _, h := range held {
				got[h.ID] = h.Origins
			}
			if want := tt.roles; !(len(got) == 0 && len(want) == 0) && !reflect.DeepEqual(got, want) {
				t.Fatalf("roles = %v, want %v", got, want)
			}
			rs, err := f.svc.RolesOf(f.ctx, id)
			if err != nil || len(rs) != len(tt.roles) {
				t.Fatalf("RolesOf = %v (%v), want %d roles", rs, err, len(tt.roles))
			}

			if has := f.has(id, access.MembersRead); has != (len(tt.rights) > 0) {
				t.Errorf("HasRight(members.read) = %v", has)
			}
			admin, rights, err := f.svc.CoreGrants(f.ctx, id)
			if err != nil || admin || !(len(rights) == 0 && len(tt.rights) == 0) && !slices.Equal(rights, tt.rights) {
				t.Errorf("CoreGrants = %v %v (%v), want %v", admin, rights, err, tt.rights)
			}

			// The escalation rules count the roles of the actor through
			// groups: trainer may manage a role with members.read.
			g, err := f.svc.Grants(f.ctx, user(id))
			if err != nil {
				t.Fatal(err)
			}
			_, viaTrainer := tt.roles["trainer"]
			if may := g.MayManage(Role{ID: "lesen", Rights: []access.Right{access.MembersRead}}); may != viaTrainer {
				t.Errorf("MayManage(lesen) = %v, want %v", may, viaTrainer)
			}

			holders, err := f.svc.HoldersOfAny(f.ctx, []access.Right{access.RolesWrite})
			if err != nil {
				t.Fatal(err)
			}
			if holders[id] != viaTrainer {
				t.Errorf("HoldersOfAny(roles.write)[x] = %v, want %v", holders[id], viaTrainer)
			}
		})
	}
}

// A role through a group holds up to the day before the leaving date and
// ends on the leaving day, without anyone acting (decision 2026-11-19).
func TestGroupRoleEndsOnLeavingDay(t *testing.T) {
	f := newGroupFixture(t)
	f.add("x", person{start: "2026-01-01", leftOn: "2026-10-25"})
	for _, tc := range []struct {
		day  int
		want bool
	}{{22, true}, {24, true}, {25, false}, {26, false}} {
		f.svc.now = func() time.Time { return time.Date(2026, 10, tc.day, 12, 0, 0, 0, time.UTC) }
		if got := f.has(acct("x"), access.RolesWrite); got != tc.want {
			t.Fatalf("on 2026-10-%d HasRight = %v, want %v", tc.day, got, tc.want)
		}
	}
}

// Without a binding the roles are the direct ones, and without a resolver
// groups give nothing, even with bindings.
func TestEffectiveRolesWithoutGroups(t *testing.T) {
	f := newGroupFixture(t)
	f.add("x", person{start: "2026-01-01", manual: true})
	f.svc.SetGroupRoles(nil)
	if f.has(acct("x"), access.MembersRead) {
		t.Fatal("a role through a group without a resolver")
	}
	f.svc.SetGroupRoles(testResolver{})
	f.exec(`DELETE FROM role_group_assignments`)
	if f.has(acct("x"), access.MembersRead) {
		t.Fatal("a role through a group without a binding")
	}
}

// failingResolver fails every lookup.
type failingResolver struct{}

var errResolver = errors.New("resolver down")

func (failingResolver) GroupsOfMember(context.Context, Querier, string, string) ([]string, error) {
	return nil, errResolver
}

func (failingResolver) MembersOf(context.Context, Querier, string, string) ([]string, error) {
	return nil, errResolver
}

func (failingResolver) MembersReached(context.Context, Querier, string, string) ([]string, error) {
	return nil, errResolver
}

// A failing resolver grants nothing: the check fails, also for a right a
// direct role would give.
func TestResolverErrorFailsClosed(t *testing.T) {
	f := newGroupFixture(t)
	f.add("x", person{start: "2026-01-01", direct: "lesen"})
	f.svc.SetGroupRoles(failingResolver{})
	if ok, err := f.svc.HasRight(f.ctx, acct("x"), access.MembersRead); ok || !errors.Is(err, errResolver) {
		t.Fatalf("HasRight = %v, %v; want false and the error", ok, err)
	}
	if err := f.svc.MayAssign(f.ctx, user(acct("x")), []string{"leer"}); !errors.Is(err, errResolver) {
		t.Fatalf("MayAssign = %v, want the error", err)
	}
	if _, err := f.svc.HoldersOfAny(f.ctx, []access.Right{access.MembersRead}); !errors.Is(err, errResolver) {
		t.Fatalf("HoldersOfAny = %v, want the error", err)
	}
}

// A group never makes an administrator: a role with every right through a
// group adds no row to effective_admins and leaves the last effective
// administrator the last one (AC 1).
func TestGroupRoleNeverAdmin(t *testing.T) {
	f := newGroupFixture(t)
	f.create("alles", access.CoreRights()...)
	f.bindConfirmed("alles", ruleGroup)
	f.add("x", person{start: "2026-01-01"})
	if !f.has(acct("x"), access.ModulesManage) || !f.has(acct("x"), access.MCPUse) {
		t.Fatal("the role through the group gives no right")
	}
	var n int
	if err := f.st.DB().QueryRow(`SELECT COUNT(*) FROM effective_admins`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("effective_admins = %d (%v), want only root", n, err)
	}
	if last, err := f.svc.LastEffectiveAdmin(f.ctx, acct("root")); err != nil || !last {
		t.Fatalf("LastEffectiveAdmin(root) = %v, %v", last, err)
	}
	if admin, _, _ := f.svc.CoreGrants(f.ctx, acct("x")); admin {
		t.Fatal("admin through a group")
	}
	if err := f.svc.BindGroup(f.ctx, root, AdminRole, ruleGroup, nil); !errors.Is(err, ErrAdminNotAllowed) {
		t.Fatalf("binding admin = %v", err)
	}
}

// BindGroup and UnbindGroup apply the rules of AssignAs and UnassignAs,
// refuse admin, and ask for the reach of a rule group for a sensitive
// right.
func TestBindGroup(t *testing.T) {
	kw := user(acct("kw"))
	two := 2
	one := 1
	tests := []struct {
		name    string
		by      audit.Actor
		role    string
		group   string
		confirm *int
		check   func(error) bool
		bound   bool
	}{
		{"admin binds lesen to the rule group", root, "lesen", ruleGroup, nil, isNil, true},
		{"kw binds lesen (members.read it holds)", kw, "lesen", ruleGroup, nil, isNil, true},
		{"kw cannot bind imker (a right it lacks)", kw, "imker", ruleGroup, nil, isForbidden, false},
		{"admin is never bound", root, AdminRole, ruleGroup, nil, is(ErrAdminNotAllowed), false},
		{"unknown role", root, "missing", ruleGroup, nil, is(ErrNotFound), false},
		{"unknown group", root, "lesen", noGroup, nil, is(ErrGroupNotFound), false},
		{"malformed group", root, "lesen", "x", nil, is(ErrGroupNotFound), false},
		{"sensitive role, rule group, no confirmation", root, "kassenwart", ruleGroup, nil, isConfirmation(2), false},
		{"sensitive role, rule group, wrong reach", root, "kassenwart", ruleGroup, &one, isConfirmation(2), false},
		{"sensitive role, rule group, right reach", root, "kassenwart", ruleGroup, &two, isNil, true},
		{"sensitive role, manual group: no confirmation", root, "kassenwart", manGroup, nil, isNil, true},
		{"module actor", audit.Actor{Type: audit.ActorModule, ID: "kasse"}, "leer", ruleGroup, nil, isForbidden, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newGroupFixture(t)
			// Reach of the rule group: two eligible accounts, today and
			// from next month; not the locked one, not the one leaving
			// before its membership starts.
			f.add("a", person{start: "2026-01-01"})
			f.add("b", person{start: "2026-11-01"})
			f.add("c", person{start: "2026-01-01", disabled: true})
			f.add("d", person{start: "2026-11-01", leftOn: "2026-10-30"})
			n := len(f.entries())
			err := f.svc.BindGroup(f.ctx, tt.by, tt.role, tt.group, tt.confirm)
			if !tt.check(err) {
				t.Fatalf("BindGroup = %v", err)
			}
			var bound bool
			f.must(f.st.DB().QueryRow(`SELECT EXISTS (SELECT 1 FROM role_group_assignments WHERE role_id = ? AND group_id = ?)`, tt.role, tt.group).Scan(&bound))
			if bound != tt.bound {
				t.Fatalf("bound = %v, want %v", bound, tt.bound)
			}
			got := f.entries()[n:]
			if !tt.bound {
				if len(got) != 0 {
					t.Fatalf("refused binding wrote %v", got)
				}
				return
			}
			want := []audit.Entry{roleEntry(tt.by, ActionGroupBind, tt.role, map[string]string{"group": tt.group})}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("entries = %v", fmtEntries(got))
			}
			// Binding again changes nothing; unbinding records once.
			f.must(f.svc.BindGroup(f.ctx, tt.by, tt.role, tt.group, tt.confirm))
			f.must(f.svc.UnbindGroup(f.ctx, tt.by, tt.role, tt.group))
			f.must(f.svc.UnbindGroup(f.ctx, tt.by, tt.role, tt.group))
			want = append(want, roleEntry(tt.by, ActionGroupUnbind, tt.role, map[string]string{"group": tt.group}))
			if got := f.entries()[n:]; !reflect.DeepEqual(got, want) {
				t.Fatalf("entries = %v", fmtEntries(got))
			}
		})
	}
}

func TestUnbindGroupRules(t *testing.T) {
	f := newGroupFixture(t)
	kw := user(acct("kw"))
	f.must(f.svc.BindGroup(f.ctx, root, "imker", manGroup, nil))
	n := len(f.entries())
	for _, tc := range []struct {
		name        string
		role, group string
		check       func(error) bool
	}{
		{"kw cannot unbind a role with a right it lacks", "imker", manGroup, isForbidden},
		{"unknown group", "lesen", noGroup, is(ErrGroupNotFound)},
		{"unknown role", "missing", manGroup, is(ErrNotFound)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.svc.UnbindGroup(f.ctx, kw, tc.role, tc.group); !tc.check(err) {
				t.Fatalf("UnbindGroup = %v", err)
			}
		})
	}
	if len(f.entries()) != n {
		t.Fatal("refused unbinding wrote entries")
	}
	f.must(f.svc.UnbindGroup(f.ctx, kw, "lesen", manGroup))
}

// A group gives at most MaxGroupRoles roles.
func TestBindGroupLimit(t *testing.T) {
	f := newGroupFixture(t)
	for i := 1; i < MaxGroupRoles; i++ {
		f.create(fmt.Sprintf("r%02d", i))
		f.must(f.svc.BindGroup(f.ctx, root, fmt.Sprintf("r%02d", i), manGroup, nil))
	}
	f.create("zu-viel")
	var verr *ValidationError
	if err := f.svc.BindGroup(f.ctx, root, "zu-viel", manGroup, nil); !errors.As(err, &verr) || verr.Fields["group"] != CodeTooMany {
		t.Fatalf("BindGroup over the limit = %v", err)
	}
}

// GroupsOfRole lists the groups with kind and reach, never members.
func TestGroupsOfRole(t *testing.T) {
	f := newGroupFixture(t)
	f.must(f.svc.BindGroup(f.ctx, root, "trainer", manGroup, nil))
	f.add("a", person{start: "2026-01-01", manual: true})
	f.add("b", person{start: "2026-12-01"})
	f.add("c", person{manual: true, disabled: true})
	got, err := f.svc.GroupsOfRole(f.ctx, "trainer")
	if err != nil {
		t.Fatal(err)
	}
	want := []GroupBinding{{GroupID: ruleGroup, Kind: "rule", Reach: 2}, {GroupID: manGroup, Kind: "manual", Reach: 1}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("GroupsOfRole = %+v, want %+v", got, want)
	}
	if _, err := f.svc.GroupsOfRole(f.ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown role: %v", err)
	}
	if bs, err := f.svc.GroupsOfRole(f.ctx, "leer"); err != nil || len(bs) != 0 {
		t.Fatalf("role without groups: %v %v", bs, err)
	}
}

// HolderCounts and GroupHolders count the holders through groups, each
// account once; locked accounts and guests never (AC 3, AC 10).
func TestHoldersThroughGroups(t *testing.T) {
	f := newGroupFixture(t)
	f.add("a", person{start: "2026-01-01", direct: "trainer"})
	f.add("b", person{start: "2026-01-01", manual: true})
	f.add("c", person{start: "2026-01-01", disabled: true})
	f.add("d", person{guest: true})
	f.add("e", person{start: "2026-11-01"})
	counts, err := f.svc.HolderCounts(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{AdminRole: 1, "kassenwart": 1, "trainer": 2, "lesen": 1}; !reflect.DeepEqual(counts, want) {
		t.Fatalf("HolderCounts = %v, want %v", counts, want)
	}
	gh, err := f.svc.GroupHolders(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string][]string{"trainer": {acct("a"), acct("b")}, "lesen": {acct("b")}}; !reflect.DeepEqual(gh, want) {
		t.Fatalf("GroupHolders = %v, want %v", gh, want)
	}
}

// Only the direct roles are what a lock remembers; RemovePrincipal by
// someone else needs the right to manage the roles through groups too, as
// locking ends them.
func TestDirectRolesAndRemoval(t *testing.T) {
	f := newGroupFixture(t)
	f.add("x", person{start: "2026-01-01", direct: "lesen"})
	direct, err := f.svc.DirectRolesOf(f.ctx, acct("x"))
	if err != nil || len(direct) != 1 || direct[0].ID != "lesen" {
		t.Fatalf("DirectRolesOf = %v %v", direct, err)
	}
	f.create("mitglieder", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
	f.add("m", person{noMember: true, direct: "mitglieder"})
	// m holds every right of lesen and trainer, but not of imker, which x
	// gets through the manual group.
	f.must(f.svc.BindGroup(f.ctx, root, "imker", manGroup, nil))
	f.exec(`INSERT INTO group_members (group_id, member_id, added_at) SELECT ?, member_id, ? FROM accounts WHERE id = ?`, manGroup, stamp, acct("x"))
	if err := f.svc.MayRemove(f.ctx, user(acct("m")), acct("x")); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("MayRemove with a group role m may not manage = %v", err)
	}
	if err := f.svc.MayRemove(f.ctx, user(acct("x")), acct("x")); err != nil {
		t.Fatalf("MayRemove by the account itself = %v", err)
	}
	n := len(f.entries())
	f.must(f.svc.RemovePrincipal(f.ctx, root, acct("x")))
	want := []audit.Entry{assignEntry(root, ActionUnassign, acct("x"), "lesen")}
	if got := f.entries()[n:]; !reflect.DeepEqual(got, want) {
		t.Fatalf("RemovePrincipal entries = %v", fmtEntries(got))
	}
	held, _ := f.svc.RolesWithOrigins(f.ctx, acct("x"))
	origins := map[string][]string{}
	for _, h := range held {
		origins[h.ID] = h.Origins
	}
	// The roles through groups stay until the account is locked.
	want2 := map[string][]string{"imker": {OriginGroupPrefix + manGroup}, "lesen": {OriginGroupPrefix + manGroup}, "trainer": {OriginGroupPrefix + ruleGroup}}
	if !reflect.DeepEqual(origins, want2) {
		t.Fatalf("roles after RemovePrincipal = %v, want %v", origins, want2)
	}
}

// A new sensitive right on a role bound to a rule group needs the reach as
// confirmation in SetRightsConfirmed; ApplyDefinitions only with
// Change.ConfirmReach (AC 10, transport).
func TestSensitiveRightOnRuleBoundRole(t *testing.T) {
	f := newGroupFixture(t)
	f.add("a", person{start: "2026-01-01"})
	f.add("b", person{manual: true})
	f.must(f.svc.BindGroup(f.ctx, root, "trainer", manGroup, nil))
	withAccounts := []access.Right{access.AccountsRead, access.MembersRead, access.RolesRead, access.RolesWrite}
	if _, err := f.svc.SetRights(f.ctx, root, "trainer", withAccounts); !isConfirmation(2)(err) {
		t.Fatalf("SetRights without confirmation = %v, want reach 2 (rule and manual group)", err)
	}
	wrong := 1
	if _, err := f.svc.SetRightsConfirmed(f.ctx, root, "trainer", withAccounts, &wrong); !isConfirmation(2)(err) {
		t.Fatalf("SetRights with a wrong reach = %v", err)
	}
	// A right that is not sensitive needs none.
	plus := []access.Right{access.GroupsRead, access.MembersRead, access.RolesRead, access.RolesWrite}
	if _, err := f.svc.SetRights(f.ctx, root, "trainer", plus); err != nil {
		t.Fatalf("SetRights with a plain right = %v", err)
	}
	// Changing a definition by transport or a suggestion cannot confirm.
	trainer, err := f.svc.GetRole(f.ctx, "trainer")
	f.must(err)
	err = f.svc.ApplyDefinitions(f.ctx, root, []Change{{ID: "trainer", Name: trainer.Name, Rights: append(slices.Clone(plus), access.AccountsRead),
		FromName: trainer.Name, FromRights: trainer.Rights}})
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields["rights"] != CodeConfirmationRequired {
		t.Fatalf("ApplyDefinitions = %v", err)
	}
	// A transport confirms with ConfirmReach, in the caller's transaction.
	wrongChange := Change{ID: "trainer", Name: trainer.Name, Rights: append(slices.Clone(plus), access.AccountsRead),
		FromName: trainer.Name, FromRights: trainer.Rights, ConfirmReach: &wrong}
	err = f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		return f.svc.ApplyDefinitionsTx(f.ctx, tx, root, Origin{Source: "transport"}, []Change{wrongChange})
	})
	if !isConfirmation(2)(err) {
		t.Fatalf("ApplyDefinitionsTx with a wrong reach = %v", err)
	}
	if n, err := f.svc.ReachIn(f.ctx, f.st.DB(), []string{ruleGroup, manGroup}); err != nil || n != 2 {
		t.Fatalf("ReachIn = %d %v", n, err)
	}
	two := 2
	if _, err := f.svc.SetRightsConfirmed(f.ctx, root, "trainer", append(slices.Clone(plus), access.AccountsRead), &two); err != nil {
		t.Fatalf("SetRights with the reach = %v", err)
	}
	// Only bound to a manual group: no confirmation.
	f.must(f.svc.UnbindGroup(f.ctx, root, "lesen", manGroup))
	f.must(f.svc.BindGroup(f.ctx, root, "lesen", manGroup, nil))
	if _, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{access.AccountsRead, access.MembersRead}); err != nil {
		t.Fatalf("SetRights on a role of a manual group = %v", err)
	}
	// Widening still needs every right of the role after the change.
	if _, err := f.svc.SetRights(f.ctx, user(acct("kw")), "lesen", []access.Right{access.AccountsRead, access.ClubWrite, access.MembersRead}); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("kw widening beyond its rights = %v", err)
	}
}

// Deleting a role or a group removes its bindings (cascade).
func TestBindingsCascade(t *testing.T) {
	f := newGroupFixture(t)
	f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
	f.exec(`DELETE FROM groups WHERE id = ?`, ruleGroup)
	var n int
	f.must(f.st.DB().QueryRow(`SELECT COUNT(*) FROM role_group_assignments`).Scan(&n))
	if n != 0 {
		t.Fatalf("%d bindings left", n)
	}
}

func isNil(err error) bool       { return err == nil }
func isForbidden(err error) bool { return errors.Is(err, access.ErrForbidden) }

func is(target error) func(error) bool {
	return func(err error) bool { return errors.Is(err, target) }
}

func isConfirmation(reach int) func(error) bool {
	return func(err error) bool {
		var cerr *ConfirmationError
		return errors.As(err, &cerr) && cerr.Reach == reach
	}
}

// ReachOfMembers counts as ReachIn: distinct eligible accounts, a member
// named twice or without an eligible account counts once or not at all.
func TestReachOfMembersCountsLikeReachIn(t *testing.T) {
	f := newGroupFixture(t)
	a := f.add("a", person{start: "2026-01-01"})
	b := f.add("b", person{start: "2026-01-01", manual: true})
	c := f.add("c", person{start: "2026-01-01", disabled: true})
	want, err := f.svc.ReachIn(f.ctx, f.st.DB(), []string{ruleGroup, manGroup})
	f.must(err)
	got, err := f.svc.ReachOfMembers(f.ctx, f.st.DB(), []string{a, b, b, c, noGroup})
	f.must(err)
	if want != 2 || got != want {
		t.Fatalf("ReachOfMembers = %d, ReachIn = %d, want 2 each", got, want)
	}
}
