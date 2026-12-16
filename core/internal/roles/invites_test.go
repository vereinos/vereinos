package roles

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

func (f *fixture) mayGrant(by audit.Actor, gs ...InviteGrant) error {
	f.t.Helper()
	return f.st.Tx(f.ctx, func(tx *sql.Tx) error { return f.svc.MayGrantInviteTx(f.ctx, tx, by, gs) })
}

func (f *fixture) grant(by audit.Actor, principal string, gs ...InviteGrant) ([]SkippedGrant, error) {
	f.t.Helper()
	var out []SkippedGrant
	err := f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		var err error
		out, err = f.svc.GrantInviteTx(f.ctx, tx, by, principal, "inv-1", gs)
		return err
	})
	return out, err
}

// The roles of an invitation follow the rules of AssignAs and
// AssignScoped when it is created: kw (members and roles read/write) may
// give lesen and leitung, also for a department, but neither admin nor a
// role with a right it lacks; admin and roles with club-wide rights never
// with a department.
func TestMayGrantInvite(t *testing.T) {
	kw := user(acct("kw"))
	tests := []struct {
		name string
		by   audit.Actor
		gs   []InviteGrant
		want func(error) bool
	}{
		{"none", kw, nil, isNil},
		{"club-wide", kw, []InviteGrant{{RoleID: "lesen"}}, isNil},
		{"with a department", kw, []InviteGrant{{RoleID: "leitung", DepartmentID: depFB}}, isNil},
		{"admin by an administrator", root, []InviteGrant{{RoleID: AdminRole}}, isNil},
		{"admin by kw", kw, []InviteGrant{{RoleID: AdminRole}}, is(access.ErrForbidden)},
		{"role with a right kw lacks", kw, []InviteGrant{{RoleID: "lesen"}, {RoleID: "imker"}}, is(access.ErrForbidden)},
		{"no rights at all", user(acct("leser")), []InviteGrant{{RoleID: "lesen"}}, is(access.ErrForbidden)},
		{"unknown role", kw, []InviteGrant{{RoleID: "fehlt"}}, is(ErrNotFound)},
		{"admin with a department", root, []InviteGrant{{RoleID: AdminRole, DepartmentID: depFB}}, is(ErrAdminNotAllowed)},
		{"not scopable", root, []InviteGrant{{RoleID: "kassenwart", DepartmentID: depFB}}, is(ErrNotScopable)},
		{"unknown department", kw, []InviteGrant{{RoleID: "leitung", DepartmentID: noGroup}}, isValidation},
		// The rights come first: who may not give the role learns nothing
		// about the department.
		{"forbidden before the department", user(acct("leser")), []InviteGrant{{RoleID: "leitung", DepartmentID: noGroup}}, is(access.ErrForbidden)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newScopeFixture(t)
			before := len(f.entries())
			if err := f.mayGrant(tt.by, tt.gs...); !tt.want(err) {
				t.Fatalf("MayGrantInviteTx = %v", err)
			}
			if n := len(f.entries()); n != before {
				t.Fatalf("a check wrote %d audit entries", n-before)
			}
		})
	}
}

// Redeeming gives exactly the roles of the invitation, club-wide and with
// a department, records each with the invitation and leaves out what is
// gone; a role the inviting account may no longer give refuses all.
func TestGrantInvite(t *testing.T) {
	kw := user(acct("kw"))
	gs := []InviteGrant{{RoleID: "lesen"}, {RoleID: "leitung", DepartmentID: depFB}}
	tests := []struct {
		name    string
		by      audit.Actor
		gs      []InviteGrant
		before  func(f *fixture, member string)
		err     func(error) bool
		held    []string
		scoped  int
		skipped []string
	}{
		{"all", kw, gs, nil, isNil, []string{"lesen"}, 1, nil},
		{"role deleted", kw, gs, func(f *fixture, _ string) {
			f.must(f.svc.DeleteRole(f.ctx, root, "lesen"))
		}, isNil, []string{}, 1, []string{"lesen " + SkipRoleDeleted}},
		{"department deleted", kw, []InviteGrant{{RoleID: "lesen"}, {RoleID: "leitung", DepartmentID: depTennis}}, func(f *fixture, _ string) {
			f.exec(`DELETE FROM departments WHERE id = ?`, depTennis)
		}, isNil, []string{"lesen"}, 0, []string{"leitung " + SkipDepartmentDeleted}},
		{"no longer scopable", root, []InviteGrant{{RoleID: "leitung", DepartmentID: depFB}}, func(f *fixture, _ string) {
			_, err := f.svc.SetRights(f.ctx, root, "leitung", []access.Right{access.MembersRead, access.RolesRead})
			f.must(err)
		}, isNil, []string{}, 0, []string{"leitung " + SkipNotScopable}},
		{"member leaving", kw, gs, func(f *fixture, member string) {
			f.exec(`UPDATE members SET left_on = '2027-01-01' WHERE id = ?`, member)
		}, isNil, []string{}, 0, []string{"lesen " + SkipMemberLeaving, "leitung " + SkipMemberLeaving}},
		{"inviting account lost the right", kw, gs, func(f *fixture, _ string) {
			f.must(f.svc.UnassignAs(f.ctx, root, acct("kw"), "kassenwart"))
		}, is(access.ErrForbidden), []string{}, 0, nil},
		{"role got a right the inviting account lacks", kw, gs, func(f *fixture, _ string) {
			_, err := f.svc.SetRights(f.ctx, root, "lesen", []access.Right{access.MembersRead, rStaendeLesen})
			f.must(err)
		}, is(access.ErrForbidden), []string{}, 0, nil},
		{"inviting account gone", audit.Actor{Type: audit.ActorUser}, gs, nil, is(access.ErrForbidden), []string{}, 0, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newScopeFixture(t)
			member := f.add("neu", person{})
			if tt.before != nil {
				tt.before(f, member)
			}
			before := len(f.entries())
			skipped, err := f.grant(tt.by, acct("neu"), tt.gs...)
			if !tt.err(err) {
				t.Fatalf("GrantInviteTx = %v", err)
			}
			if got := f.held(acct("neu")); !slices.Equal(got, tt.held) {
				t.Fatalf("held = %v, want %v", got, tt.held)
			}
			sc, err := f.svc.ScopedOfPrincipal(f.ctx, acct("neu"))
			if err != nil {
				t.Fatal(err)
			}
			if len(sc) != tt.scoped {
				t.Fatalf("scoped = %v, want %d", sc, tt.scoped)
			}
			var got []string
			for _, s := range skipped {
				got = append(got, s.RoleID+" "+s.Reason)
			}
			if !slices.Equal(got, tt.skipped) {
				t.Fatalf("skipped = %v, want %v", got, tt.skipped)
			}
			for _, e := range f.entries()[before:] {
				if e.Details["invite"] != "inv-1" || e.Target.ID != acct("neu") || e.Actor != tt.by {
					t.Fatalf("entry %+v", e)
				}
			}
			if n := len(f.entries()) - before; n != len(tt.held)+tt.scoped {
				t.Fatalf("%d entries, want %d", n, len(tt.held)+tt.scoped)
			}
		})
	}
}

func isValidation(err error) bool {
	var verr *ValidationError
	return errors.As(err, &verr) && fmt.Sprint(verr.Fields) == "map[department:unknown]"
}
