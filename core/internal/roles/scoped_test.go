package roles

import (
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Departments of the scope tests below FB of newGroupFixture: Jugend under
// FB, Tennis at the top.
const (
	depJugend = "00000000-0000-4000-8000-0000000000d2"
	depTennis = "00000000-0000-4000-8000-0000000000d3"
)

// newScopeFixture is newGroupFixture with Jugend and Tennis and the role
// "leitung" (members read and write), which can be assigned with a scope.
func newScopeFixture(t *testing.T) *fixture {
	t.Helper()
	f := newGroupFixture(t)
	f.exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, 'jugend', ?, 'Jugend', ?, ?)`, depJugend, depFB, stamp, stamp)
	f.exec(`INSERT INTO departments (id, key, parent_id, name, created_at, updated_at) VALUES (?, 'tennis', NULL, 'Tennis', ?, ?)`, depTennis, stamp, stamp)
	f.create("leitung", access.MembersRead, access.MembersWrite)
	return f
}

func (f *fixture) scope(principal string, right access.Right) access.Scope {
	f.t.Helper()
	sc, err := f.svc.Scope(f.ctx, principal, right)
	if err != nil {
		f.t.Fatal(err)
	}
	return sc
}

// Scope gives the subtree of every assignment whose role has the right,
// only for an eligible account and a scopable right; a club-wide role
// gives All (AC 4).
func TestScope(t *testing.T) {
	fbTree := []string{depFB, depJugend}
	tests := []struct {
		name  string
		p     person
		after func(f *fixture, id string)
		right access.Right
		want  access.Scope
	}{
		{"read on FB", person{}, nil, access.MembersRead, access.Scope{Departments: fbTree}},
		{"write on FB", person{}, nil, access.MembersWrite, access.Scope{Departments: fbTree}},
		{"right the role lacks", person{}, nil, access.GroupsRead, access.Scope{}},
		{"explicit right", person{}, nil, access.MCPUse, access.Scope{}},
		{"right outside the catalog", person{}, nil, "core.unknown", access.Scope{}},
		{"also on Tennis", person{}, func(f *fixture, id string) {
			f.must(f.svc.AssignScoped(f.ctx, root, id, "leitung", depTennis))
		}, access.MembersRead, access.Scope{Departments: []string{depFB, depJugend, depTennis}}},
		{"club-wide role", person{direct: "lesen"}, nil, access.MembersRead, access.Scope{All: true}},
		{"leaving tomorrow", person{}, func(f *fixture, id string) {
			f.exec(`UPDATE members SET left_on = '2026-10-23' WHERE id = (SELECT member_id FROM accounts WHERE id = ?)`, id)
		}, access.MembersRead, access.Scope{Departments: fbTree}},
		{"left today", person{}, func(f *fixture, id string) {
			f.exec(`UPDATE members SET left_on = '2026-10-22' WHERE id = (SELECT member_id FROM accounts WHERE id = ?)`, id)
		}, access.MembersRead, access.Scope{}},
		{"locked", person{}, func(f *fixture, id string) {
			// The triggers of 0046 rule this out; dropped to test the filter.
			f.exec(`DROP TRIGGER accounts_no_lock_with_scoped_roles`)
			f.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, stamp, id)
		}, access.MembersRead, access.Scope{}},
		{"member erased", person{}, func(f *fixture, id string) {
			f.exec(`UPDATE accounts SET member_erased_at = ? WHERE id = ?`, stamp, id)
		}, access.MembersRead, access.Scope{}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newScopeFixture(t)
			f.add("x", tt.p)
			id := acct("x")
			if tt.p.direct == "" {
				f.must(f.svc.AssignScoped(f.ctx, root, id, "leitung", depFB))
			}
			if tt.after != nil {
				tt.after(f, id)
			}
			got := f.scope(id, tt.right)
			if got.All != tt.want.All || !slices.Equal(got.Departments, tt.want.Departments) {
				t.Fatalf("Scope = %+v, want %+v", got, tt.want)
			}
		})
	}

	t.Run("guest and account without member", func(t *testing.T) {
		f := newScopeFixture(t)
		f.add("g", person{guest: true})
		f.add("n", person{noMember: true})
		// Written past the service and the guest trigger, to test the filter.
		f.exec(`DROP TRIGGER scoped_role_assignments_no_guest`)
		for _, id := range []string{acct("g"), acct("n")} {
			f.exec(`INSERT INTO scoped_role_assignments (principal_id, role_id, department_id, created_at) VALUES (?, 'leitung', ?, ?)`, id, depFB, stamp)
			if sc := f.scope(id, access.MembersRead); !sc.Empty() {
				t.Fatalf("Scope of %s = %+v", id, sc)
			}
		}
	})
	t.Run("admin holds it club-wide", func(t *testing.T) {
		f := newScopeFixture(t)
		if sc := f.scope(acct("root"), access.MembersRead); !sc.All {
			t.Fatalf("Scope of admin = %+v", sc)
		}
		if sc := f.scope(acct("root"), access.MCPUse); !sc.Empty() {
			t.Fatalf("Scope of admin for an explicit right = %+v", sc)
		}
	})
}

// idOnly identifies every request as one account.
type idOnly string

func (i idOnly) Identify(*http.Request) (access.Principal, error) {
	return access.Principal{ID: string(i), Fresh: true}, nil
}

// An account with "leitung" for FB only holds no right club-wide on any
// path that reads rights: rights checks, authorizer, holders, module
// visibility, own core rights, the escalation rules and effective_admins
// (AC 2). Only AuthorizeScope sees the scope.
func TestScopedGivesNoClubWideRight(t *testing.T) {
	f := newScopeFixture(t)
	f.add("x", person{start: "2026-01-01"})
	f.add("y", person{})
	x := acct("x")
	f.must(f.svc.AssignScoped(f.ctx, root, x, "leitung", depFB))
	// x is in FB, so it holds trainer through the rule group; take the
	// binding away so that only the scope remains.
	f.must(f.svc.UnbindGroup(f.ctx, root, "trainer", ruleGroup))
	if held := f.held(x); len(held) != 0 {
		t.Fatalf("roles of x = %v, want none", held)
	}

	for _, r := range access.CoreRights() {
		t.Run("HasRight "+string(r), func(t *testing.T) {
			if f.has(x, r) {
				t.Fatal("HasRight = true")
			}
			tx, err := f.st.DB().BeginTx(f.ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if ok, err := f.svc.HasRightTx(f.ctx, tx, x, r); ok || err != nil {
				t.Fatalf("HasRightTx = %v, %v", ok, err)
			}
		})
	}
	authz := NewAuthorizer(idOnly(x), f.svc)
	req := httptest.NewRequest("GET", "/", nil)
	for _, r := range []access.Right{access.MembersRead, access.MembersWrite} {
		if _, err := authz.Authorize(req, r); !errors.Is(err, access.ErrForbidden) {
			t.Errorf("Authorize(%s) = %v, want forbidden", r, err)
		}
		_, sc, err := access.AuthorizeScope(authz, req, r)
		if err != nil || sc.All || !slices.Equal(sc.Departments, []string{depFB, depJugend}) {
			t.Errorf("AuthorizeScope(%s) = %+v, %v", r, sc, err)
		}
	}
	if _, _, err := access.AuthorizeScope(authz, req, access.GroupsRead); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("AuthorizeScope(groups.read) = %v, want forbidden", err)
	}

	holders, err := f.svc.HoldersOfAny(f.ctx, access.CoreRights())
	if err != nil || holders[x] {
		t.Errorf("HoldersOfAny holds x: %v, %v", holders, err)
	}
	visible, err := access.ModuleVisible(f.ctx, f.svc, x, access.Module{ID: "kasse", Rights: []string{string(access.MembersRead), string(access.MembersWrite)}})
	if err != nil || visible {
		t.Errorf("ModuleVisible = %v, %v", visible, err)
	}
	admin, rights, err := f.svc.CoreGrants(f.ctx, x)
	if err != nil || admin || len(rights) != 0 {
		t.Errorf("CoreGrants = %v %v %v", admin, rights, err)
	}
	for _, r := range access.AdminRights() {
		if slices.Contains(rights, r) {
			t.Errorf("x opens the administration with %s", r)
		}
	}
	if ps, err := f.svc.Principals(f.ctx, "leitung"); err != nil || len(ps) != 0 {
		t.Errorf("Principals(leitung) = %v, %v", ps, err)
	}
	if counts, err := f.svc.HolderCounts(f.ctx); err != nil || counts["leitung"] != 0 {
		t.Errorf("HolderCounts = %v, %v", counts, err)
	}
	if gh, err := f.svc.GroupHolders(f.ctx); err != nil || slices.ContainsFunc(slices.Collect(maps.Values(gh)), func(ps []string) bool { return slices.Contains(ps, x) }) {
		t.Errorf("GroupHolders = %v, %v", gh, err)
	}
	var effective bool
	if err := f.st.DB().QueryRow(`SELECT EXISTS (SELECT 1 FROM effective_admins WHERE account_id = ?)`, x).Scan(&effective); err != nil || effective {
		t.Errorf("effective_admins holds x: %v, %v", effective, err)
	}

	// Escalation rules: x may neither create, assign nor bind "lesen",
	// though "leitung" for FB holds its right.
	by := user(x)
	g, err := f.svc.Grants(f.ctx, by)
	if err != nil || g.MayManage(Role{ID: "lesen", Rights: []access.Right{access.MembersRead}}) {
		t.Errorf("Grants.MayManage(lesen) = true, %v", err)
	}
	if err := f.svc.MayAssign(f.ctx, by, []string{"lesen"}); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("MayAssign = %v", err)
	}
	if err := f.svc.AssignAs(f.ctx, by, acct("y"), "lesen"); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("AssignAs = %v", err)
	}
	if err := f.svc.AssignScoped(f.ctx, by, acct("y"), "leitung", depJugend); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("AssignScoped = %v", err)
	}
	if _, err := f.svc.CreateRole(f.ctx, by, "neu", "Neu", []access.Right{access.MembersRead}); !errors.Is(err, access.ErrForbidden) {
		t.Errorf("CreateRole = %v", err)
	}
}

// held returns the ids of the roles principal holds club-wide.
func (f *fixture) held(principal string) []string {
	f.t.Helper()
	rs, err := f.svc.RolesOf(f.ctx, principal)
	if err != nil {
		f.t.Fatal(err)
	}
	out := []string{}
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out
}

// AssignScoped follows the rules of role.assign and refuses admin, roles
// with a right that acts club-wide only and unknown departments; giving
// and withdrawing are in the audit log (AC 5).
func TestAssignScoped(t *testing.T) {
	f := newScopeFixture(t)
	f.add("x", person{})
	f.add("leaving", person{leftOn: "2026-12-31"})
	f.add("g", person{guest: true})
	f.create("gruppen", access.MembersRead, access.GroupsRead)
	f.create("modul", rStaendeLesen)
	f.create("chef", access.RolesRead, access.RolesWrite, access.MembersRead)
	f.add("chef", person{direct: "chef"})
	x := acct("x")
	validation := func(field, code string) func(error) bool {
		return func(err error) bool {
			var verr *ValidationError
			return errors.As(err, &verr) && verr.Fields[field] == code
		}
	}
	is := func(target error) func(error) bool { return func(err error) bool { return errors.Is(err, target) } }
	for _, tc := range []struct {
		name                  string
		by                    audit.Actor
		principal, role, dept string
		check                 func(error) bool
	}{
		{"admin", root, x, AdminRole, depFB, is(ErrAdminNotAllowed)},
		{"role with groups.read", root, x, "gruppen", depFB, is(ErrNotScopable)},
		{"role with a module right", root, x, "modul", depFB, is(ErrNotScopable)},
		{"role with roles.write", root, x, "kassenwart", depFB, is(ErrNotScopable)},
		{"actor without roles.write", user(acct("kw2")), x, "leitung", depFB, is(access.ErrForbidden)},
		{"actor without members.write club-wide", user(acct("chef")), x, "leitung", depFB, is(access.ErrForbidden)},
		{"unknown department", root, x, "leitung", "00000000-0000-4000-8000-0000000000ff", validation("department", "unknown")},
		{"unknown role", root, x, "missing", depFB, is(ErrNotFound)},
		{"unknown account", root, acct("nobody"), "leitung", depFB, validation("principal", CodeUnknownAccount)},
		{"member leaving", root, acct("leaving"), "leitung", depFB, validation("principal", CodeMemberLeaving)},
		{"guest", root, acct("g"), "leitung", depFB, validation("principal", CodeGuest)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := f.svc.AssignScoped(f.ctx, tc.by, tc.principal, tc.role, tc.dept); !tc.check(err) {
				t.Fatalf("err = %v", err)
			}
		})
	}
	if as, err := f.svc.ScopedOf(f.ctx, "leitung"); err != nil || len(as) != 0 {
		t.Fatalf("refused assignments stored: %v, %v", as, err)
	}

	before := len(f.entries())
	// kw holds members read/write and roles read/write club-wide.
	kw := user(acct("kw"))
	f.must(f.svc.AssignScoped(f.ctx, kw, x, "leitung", depFB))
	f.must(f.svc.AssignScoped(f.ctx, kw, x, "leitung", depFB))
	as, err := f.svc.ScopedOf(f.ctx, "leitung")
	if err != nil || len(as) != 1 || as[0].Principal != x || as[0].DepartmentID != depFB || as[0].RoleName != "LEITUNG" {
		t.Fatalf("ScopedOf = %+v, %v", as, err)
	}
	f.must(f.svc.UnassignScoped(f.ctx, kw, x, "leitung", depFB))
	f.must(f.svc.UnassignScoped(f.ctx, kw, x, "leitung", depFB))
	entries := f.entries()[before:]
	if len(entries) != 2 {
		t.Fatalf("entries = %+v, want assign and unassign once each", entries)
	}
	for i, action := range []string{ActionScopeAssign, ActionScopeUnassign} {
		e := entries[i]
		if e.Action != action || e.Actor != kw || e.Target != principalTarget(x) ||
			e.Details["role"] != "leitung" || e.Details["department"] != depFB || len(e.Details) != 2 {
			t.Errorf("entry %d = %+v", i, e)
		}
	}
	if _, err := f.svc.ScopedOf(f.ctx, "missing"); !errors.Is(err, ErrNotFound) {
		t.Errorf("ScopedOf(missing) = %v", err)
	}
}

// A role assigned with a scope gets no right that acts club-wide only;
// deleting it, locking or deleting the account withdraws its assignments
// with an entry each, and only who may manage the role withdraws them.
func TestScopedAssignmentLifecycle(t *testing.T) {
	f := newScopeFixture(t)
	f.add("x", person{})
	f.add("y", person{})
	x, y := acct("x"), acct("y")
	f.must(f.svc.AssignScoped(f.ctx, root, x, "leitung", depFB))
	f.must(f.svc.AssignScoped(f.ctx, root, y, "leitung", depTennis))

	_, err := f.svc.SetRights(f.ctx, root, "leitung", []access.Right{access.MembersRead, access.MembersWrite, access.GroupsRead})
	var verr *ValidationError
	if !errors.As(err, &verr) || verr.Fields["rights"] != CodeNotScopable {
		t.Fatalf("SetRights with groups.read = %v", err)
	}
	if _, err := f.svc.SetRights(f.ctx, root, "leitung", []access.Right{access.MembersRead}); err != nil {
		t.Fatalf("SetRights to members.read only = %v", err)
	}

	used, err := f.svc.DepartmentHasScopedRoles(f.ctx, f.st.DB(), depFB)
	if err != nil || !used {
		t.Fatalf("DepartmentHasScopedRoles(FB) = %v, %v", used, err)
	}
	if used, _ := f.svc.DepartmentHasScopedRoles(f.ctx, f.st.DB(), depJugend); used {
		t.Fatal("Jugend has scoped roles")
	}
	if rs, err := f.svc.ScopedRolesOn(f.ctx, f.st.DB(), []string{depFB, depJugend}); err != nil || !slices.Equal(rs, []string{"leitung"}) {
		t.Fatalf("ScopedRolesOn = %v, %v", rs, err)
	}
	if rs, err := f.svc.ScopedRolesOn(f.ctx, f.st.DB(), nil); err != nil || len(rs) != 0 {
		t.Fatalf("ScopedRolesOn(nil) = %v, %v", rs, err)
	}

	// kw2 holds nothing: it may not withdraw them by locking.
	if err := f.svc.MayRemove(f.ctx, user(acct("kw2")), x); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("MayRemove by kw2 = %v", err)
	}
	if err := f.svc.RemovePrincipal(f.ctx, user(acct("kw2")), x); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("RemovePrincipal by kw2 = %v", err)
	}
	before := len(f.entries())
	f.must(f.svc.RemovePrincipal(f.ctx, root, x))
	if as, _ := f.svc.ScopedOfPrincipal(f.ctx, x); len(as) != 0 {
		t.Fatalf("assignments after RemovePrincipal = %v", as)
	}
	e := f.entries()[before]
	if e.Action != ActionScopeUnassign || e.Target != principalTarget(x) || e.Details["department"] != depFB {
		t.Fatalf("entry = %+v", e)
	}
	f.exec(`DELETE FROM accounts WHERE id = ?`, x)

	before = len(f.entries())
	f.must(f.svc.DeleteRole(f.ctx, root, "leitung"))
	found := false
	for _, e := range f.entries()[before:] {
		if e.Action == ActionScopeUnassign && e.Target == principalTarget(y) && e.Details["reason"] == ReasonRoleDeleted && e.Details["department"] == depTennis {
			found = true
		}
	}
	if !found {
		t.Fatalf("no role.scope_unassign for the deleted role: %+v", f.entries()[before:])
	}
	if as, _ := f.svc.ScopedOfPrincipal(f.ctx, y); len(as) != 0 {
		t.Fatalf("assignments after DeleteRole = %v", as)
	}
}

// Only the files of scopes name the table of assignments with a scope:
// every other reader of rights stays club-wide (AC 3). Migrations and
// the tests of the store may name it.
func TestScopedTableHasOneReader(t *testing.T) {
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test")
		}
		dir = parent
	}
	allowed := func(rel string) bool {
		rel = filepath.ToSlash(rel)
		base := filepath.Base(rel)
		switch {
		case strings.HasPrefix(rel, "core/internal/roles/") && strings.HasPrefix(base, "scoped") && strings.Count(rel, "/") == 3:
			return true
		case strings.HasPrefix(rel, "core/internal/store/migrations/"):
			return true
		case strings.HasPrefix(rel, "core/internal/store/") && strings.HasSuffix(base, "_test.go") && strings.Count(rel, "/") == 3:
			return true
		}
		return false
	}
	checked := 0
	for _, root := range []string{"core", "sdk", "modules", "packaging", "scripts"} {
		err := filepath.WalkDir(filepath.Join(dir, root), func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				if name := d.Name(); name == "node_modules" || name == "testdata" || name == "static" {
					return filepath.SkipDir
				}
				return nil
			}
			ext := filepath.Ext(path)
			if ext != ".go" && ext != ".sql" && ext != ".sh" {
				return nil
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			data, err := os.ReadFile(path)
			if err != nil {
				return err
			}
			checked++
			if strings.Contains(string(data), "scoped_role_"+"assignments") && !allowed(rel) {
				t.Errorf("%s names the table of assignments with a scope; only roles/scoped*.go reads it", rel)
			}
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	if checked < 100 {
		t.Fatalf("checked only %d files", checked)
	}
}
