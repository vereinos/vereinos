package departments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

// scopeFixture has Fußball with Jugend below it and Tennis; the scope
// covers Fußball and Jugend.
type scopeFixture struct {
	*fixture
	fb, jugend, tennis Department
	scope              access.Scope
}

func newScopeFixture(t *testing.T) *scopeFixture {
	f := &scopeFixture{fixture: newFixture(t, "2026-11-16")}
	f.fb = f.dept("Fußball", "")
	f.jugend = f.dept("Jugend", f.fb.ID)
	f.tennis = f.dept("Tennis", "")
	f.scope = access.Scope{Departments: []string{f.fb.ID, f.jugend.ID}}
	return f
}

func (f *scopeFixture) join(member string, d Department, start, end string) string {
	f.t.Helper()
	ms, err := f.svc.Add(f.ctx, testActor, everywhere, member, NewMembership{DepartmentID: d.ID, StartedOn: start})
	if err != nil {
		f.t.Fatal(err)
	}
	if end != "" {
		if _, err := f.svc.UpdateMembership(f.ctx, testActor, everywhere, member, ms.ID, MembershipChanges{EndedOn: &end}); err != nil {
			f.t.Fatal(err)
		}
	}
	return ms.ID
}

// state is every membership row and the number of audit entries, to show
// that a refused write changed nothing.
func (f *scopeFixture) state() string {
	f.t.Helper()
	rows, err := f.st.DB().Query(`SELECT id, department_id, coalesce(fee_type_id, ''), started_on, coalesce(ended_on, '') FROM department_memberships ORDER BY id`)
	if err != nil {
		f.t.Fatal(err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var a, c, d, e, g string
		if err := rows.Scan(&a, &c, &d, &e, &g); err != nil {
			f.t.Fatal(err)
		}
		fmt.Fprintln(&b, a, c, d, e, g)
	}
	return b.String() + fmt.Sprint(f.countRecords())
}

// MemberScope answers in one query, in the database or a transaction:
// in like MembersInScope, outside for any membership elsewhere, ended
// ones too.
func TestMemberScope(t *testing.T) {
	f := newScopeFixture(t)
	only := f.member("2020-01-01", "")
	f.join(only, f.fb, "2021-01-01", "")
	future := f.member("2020-01-01", "")
	f.join(future, f.jugend, "2027-01-01", "")
	both := f.member("2020-01-01", "")
	f.join(both, f.fb, "2021-01-01", "")
	f.join(both, f.tennis, "2021-01-01", "")
	endedOutside := f.member("2020-01-01", "")
	f.join(endedOutside, f.fb, "2021-01-01", "")
	f.join(endedOutside, f.tennis, "2021-01-01", "2022-12-31")
	tennis := f.member("2020-01-01", "")
	f.join(tennis, f.tennis, "2021-01-01", "")
	ended := f.member("2020-01-01", "")
	f.join(ended, f.fb, "2021-01-01", "2025-12-31")
	left := f.member("2020-01-01", "2026-01-01")
	f.join(left, f.fb, "2021-01-01", "")
	leaving := f.member("2020-01-01", "2026-12-31")
	f.join(leaving, f.fb, "2021-01-01", "")
	none := f.member("2020-01-01", "")

	for _, c := range []struct {
		name, id    string
		in, outside bool
	}{
		{"only in the scope", only, true, false},
		{"from next year", future, true, false},
		{"also in Tennis", both, true, true},
		{"ended in Tennis", endedOutside, true, true},
		{"Tennis only", tennis, false, true},
		{"ended in Fußball", ended, false, false},
		{"left", left, false, false},
		{"leaving later", leaving, true, false},
		{"no membership", none, false, false},
		{"no such member", NewID(), false, false},
	} {
		in, outside, err := f.svc.MemberScope(f.ctx, c.id, f.scope.Departments)
		if err != nil || in != c.in || outside != c.outside {
			t.Errorf("%s = %v, %v, %v; want %v, %v", c.name, in, outside, err, c.in, c.outside)
		}
	}
	if in, outside, err := f.svc.MemberScope(f.ctx, both, nil); err != nil || in || !outside {
		t.Errorf("without departments = %v, %v, %v", in, outside, err)
	}
	err := f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		in, outside, err := MemberScope(f.ctx, tx, both, f.scope.Departments, "2026-11-16")
		if err != nil || !in || !outside {
			return fmt.Errorf("in a transaction = %v, %v, %v", in, outside, err)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// The service functions check the scope in the writing transaction, with
// no handler before them: a member outside it is ErrMemberNotFound (duty
// a), a membership outside it ErrNotFound (duty b), a department outside
// it unknown; nothing is written (AC 7).
func TestMembershipWritesInScope(t *testing.T) {
	f := newScopeFixture(t)
	feeFB := f.fee(f.fb.ID, "Aktive")
	feeTennis := f.fee(f.tennis.ID, "Tennis")
	both := f.member("2020-01-01", "")
	fbOfBoth := f.join(both, f.fb, "2021-01-01", "")
	tennisOfBoth := f.join(both, f.tennis, "2021-01-01", "")
	tennis := f.member("2020-01-01", "")
	tennisOnly := f.join(tennis, f.tennis, "2021-01-01", "")
	other := f.member("2020-01-01", "")
	f.join(other, f.fb, "2021-01-01", "")
	sc := f.scope

	refusals := []struct {
		name string
		do   func() error
		want string
	}{
		{"add to a member outside", func() error {
			_, err := f.svc.Add(f.ctx, testActor, sc, tennis, NewMembership{DepartmentID: f.fb.ID, StartedOn: "2026-12-01"})
			return err
		}, "member"},
		{"add Tennis", func() error {
			_, err := f.svc.Add(f.ctx, testActor, sc, both, NewMembership{DepartmentID: f.tennis.ID, StartedOn: "2026-12-01"})
			return err
		}, "department_id:unknown"},
		{"update the Tennis membership", func() error {
			_, err := f.svc.UpdateMembership(f.ctx, testActor, sc, both, tennisOfBoth, MembershipChanges{EndedOn: ptr("2026-12-31")})
			return err
		}, "membership"},
		{"remove the Tennis membership", func() error {
			return f.svc.RemoveMembership(f.ctx, testActor, sc, both, tennisOfBoth)
		}, "membership"},
		{"change the fee of the Tennis membership", func() error {
			_, err := f.svc.ChangeFee(f.ctx, testActor, sc, both, tennisOfBoth, feeTennis.ID, "2026-12-01")
			return err
		}, "membership"},
		{"update a membership of a member outside", func() error {
			_, err := f.svc.UpdateMembership(f.ctx, testActor, sc, tennis, tennisOnly, MembershipChanges{EndedOn: ptr("2026-12-31")})
			return err
		}, "member"},
		{"remove a membership of another member", func() error {
			return f.svc.RemoveMembership(f.ctx, testActor, sc, other, fbOfBoth)
		}, "membership"},
		{"change the fee of a member outside", func() error {
			_, err := f.svc.ChangeFee(f.ctx, testActor, sc, tennis, tennisOnly, feeTennis.ID, "2026-12-01")
			return err
		}, "member"},
		{"empty scope", func() error {
			return f.svc.RemoveMembership(f.ctx, testActor, access.Scope{}, both, fbOfBoth)
		}, "member"},
		// A fee type of a department outside answers like one that does
		// not exist, never other_department.
		{"add with the Tennis fee", func() error {
			_, err := f.svc.Add(f.ctx, testActor, sc, both, NewMembership{DepartmentID: f.jugend.ID, FeeTypeID: feeTennis.ID, StartedOn: "2026-12-01"})
			return err
		}, "fee_type_id:unknown"},
		{"set the Tennis fee", func() error {
			_, err := f.svc.UpdateMembership(f.ctx, testActor, sc, both, fbOfBoth, MembershipChanges{FeeTypeID: ptr(feeTennis.ID)})
			return err
		}, "fee_type_id:unknown"},
		{"change to the Tennis fee", func() error {
			_, err := f.svc.ChangeFee(f.ctx, testActor, sc, both, fbOfBoth, feeTennis.ID, "2026-12-01")
			return err
		}, "fee_type_id:unknown"},
		{"a fee type that does not exist", func() error {
			_, err := f.svc.ChangeFee(f.ctx, testActor, sc, both, fbOfBoth, NewID(), "2026-12-01")
			return err
		}, "fee_type_id:unknown"},
	}
	before := f.state()
	for _, c := range refusals {
		err := c.do()
		var ok bool
		switch c.want {
		case "member":
			ok = errors.Is(err, ErrMemberNotFound)
		case "membership":
			ok = errors.Is(err, ErrNotFound) && !errors.Is(err, ErrMemberNotFound)
		default:
			var verr *ValidationError
			ok = errors.As(err, &verr) && fmt.Sprint(verr.Fields) == "map["+c.want+"]"
		}
		if !ok {
			t.Errorf("%s = %v, want %s", c.name, err, c.want)
		}
		if f.state() != before {
			t.Fatalf("%s changed something", c.name)
		}
	}

	// Within the scope it works, and nothing names Tennis.
	if _, err := f.svc.Add(f.ctx, testActor, sc, both, NewMembership{DepartmentID: f.jugend.ID, StartedOn: "2026-12-01"}); err != nil {
		t.Fatal(err)
	}
	feeJugend := f.fee(f.jugend.ID, "Jugend")
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, sc, both, fbOfBoth, MembershipChanges{FeeTypeID: ptr(feeJugend.ID)}); fieldCode(err, "fee_type_id") != CodeOtherDepartment {
		t.Fatalf("Jugend fee for Fußball = %v", err)
	}
	// Club-wide, a fee type of any other department is other_department.
	if _, err := f.svc.UpdateMembership(f.ctx, testActor, access.Scope{All: true}, both, fbOfBoth, MembershipChanges{FeeTypeID: ptr(feeTennis.ID)}); fieldCode(err, "fee_type_id") != CodeOtherDepartment {
		t.Fatalf("club-wide Tennis fee for Fußball = %v", err)
	}
	next, err := f.svc.ChangeFee(f.ctx, testActor, sc, both, fbOfBoth, feeFB.ID, "2026-12-01")
	if err != nil || next.DepartmentID != f.fb.ID {
		t.Fatalf("fee change = %+v, %v", next, err)
	}
	if err := f.svc.RemoveMembership(f.ctx, testActor, sc, both, next.ID); err != nil {
		t.Fatal(err)
	}
	ms, err := f.svc.Memberships(f.ctx, both)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range ms {
		if m.ID == tennisOfBoth && (m.EndedOn != "" || m.FeeTypeID != "") {
			t.Fatalf("Tennis membership changed: %+v", m)
		}
	}
}

// AddNewTx gives a member created in the transaction its first
// membership: with a scope only in it, never to a member that has one.
func TestAddNewTx(t *testing.T) {
	f := newScopeFixture(t)
	add := func(member string, d Department, sc access.Scope) error {
		return f.st.Tx(f.ctx, func(tx *sql.Tx) error {
			_, err := f.svc.AddNewTx(f.ctx, tx, testActor, sc, member, NewMembership{DepartmentID: d.ID, StartedOn: "2024-01-01"})
			return err
		})
	}
	fresh := f.member("2024-01-01", "")
	before := f.state()
	if err := add(fresh, f.tennis, f.scope); fieldCode(err, "department_id") != CodeUnknown {
		t.Fatalf("Tennis = %v", err)
	}
	if err := add(fresh, f.fb, access.Scope{}); fieldCode(err, "department_id") != CodeUnknown {
		t.Fatalf("empty scope = %v", err)
	}
	if f.state() != before {
		t.Fatal("refused adds changed something")
	}
	if err := add(fresh, f.jugend, f.scope); err != nil {
		t.Fatal(err)
	}
	// A member with a membership is no new member, in a scope or not.
	for _, sc := range []access.Scope{f.scope, everywhere} {
		if err := add(fresh, f.fb, sc); !errors.Is(err, ErrMemberNotFound) {
			t.Fatalf("second membership with %+v = %v", sc, err)
		}
	}
	tennis := f.member("2024-01-01", "")
	if err := add(tennis, f.tennis, everywhere); err != nil {
		t.Fatalf("club-wide = %v", err)
	}
}

// An unused fee type of a department with a role assigned with a scope
// can be deleted: assignments name departments, not fee types, so
// deleting it does not ask (AC 9).
func TestDeleteFeeTypeIgnoresScopedRoles(t *testing.T) {
	f := newScopeFixture(t)
	asked := 0
	f.svc.SetScopedRolesCheck(func(context.Context, Querier, string) (bool, error) {
		asked++
		return true, nil
	})
	fee := f.fee(f.fb.ID, "Aktive")
	if err := f.svc.DeleteFeeType(f.ctx, testActor, fee.ID); err != nil {
		t.Fatal(err)
	}
	if asked != 0 {
		t.Fatalf("delete asked the check %d times", asked)
	}
	if err := f.svc.Delete(f.ctx, testActor, f.jugend.ID); err == nil || asked == 0 {
		t.Fatalf("delete of a department with an assignment = %v, asked %d", err, asked)
	}
}

// The handler of the memberships and DeleteFeeType no longer go through
// MembersInScope or the scoped roles check (AC 9).
func TestScopeChecksInSource(t *testing.T) {
	for _, c := range []struct{ file, fn, banned string }{
		{"http.go", "func (h *handler) memberships(", "MembersInScope"},
		{"departments.go", "func (s *Service) DeleteFeeType(", "scopedRoles"},
	} {
		src, err := os.ReadFile(c.file)
		if err != nil {
			t.Fatal(err)
		}
		body := string(src)
		i := strings.Index(body, c.fn)
		if i < 0 {
			t.Fatalf("%s: %s not found", c.file, c.fn)
		}
		body = body[i:]
		if j := strings.Index(body[1:], "\nfunc "); j >= 0 {
			body = body[:j+1]
		}
		if strings.Contains(body, c.banned) {
			t.Errorf("%s calls %s", c.fn, c.banned)
		}
	}
}
