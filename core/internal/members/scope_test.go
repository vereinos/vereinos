package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
)

// A scope lists only the members its filter names, fails closed without a
// filter or departments and passes an error on, never all members.
func TestListScoped(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-10-22")
	var ids []string
	for _, n := range []string{"Anna", "Bert", "Cora"} {
		m, err := svc.Create(ctx, testActor, NewMember{GivenName: n, FamilyName: "X", JoinedOn: "2020-01-01"})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, m.ID)
	}
	list := func(opt ListOptions) ([]string, error) {
		ms, err := svc.List(ctx, opt)
		out := []string{}
		for _, m := range ms {
			out = append(out, m.ID)
		}
		slices.Sort(out)
		return out, err
	}
	scoped := ListOptions{Scoped: true, ScopeDepartments: []string{"d1"}}
	if got, err := list(scoped); err != nil || len(got) != 0 {
		t.Fatalf("without a filter = %v, %v", got, err)
	}
	failure := errors.New("database down")
	var asked [][]string
	svc.SetScopeFilter(func(_ context.Context, _ Querier, depts []string, _ string) ([]string, error) {
		asked = append(asked, depts)
		if slices.Contains(depts, "down") {
			return nil, failure
		}
		return []string{ids[0], ids[2]}, nil
	})
	want := []string{ids[0], ids[2]}
	slices.Sort(want)
	if got, err := list(scoped); err != nil || !slices.Equal(got, want) {
		t.Fatalf("scoped = %v, %v", got, err)
	}
	if got, err := list(ListOptions{Scoped: true}); err != nil || len(got) != 0 {
		t.Fatalf("scope without departments = %v, %v", got, err)
	}
	if _, err := list(ListOptions{Scoped: true, ScopeDepartments: []string{"down"}}); !errors.Is(err, failure) {
		t.Fatalf("failing filter = %v", err)
	}
	if got, err := list(ListOptions{}); err != nil || len(got) != 3 {
		t.Fatalf("club-wide = %v, %v", got, err)
	}
	if len(asked) != 2 {
		t.Errorf("filter asked %d times: %v", len(asked), asked)
	}
	// ActiveIn asks once for all members, not once per member.
	asked = nil
	active, err := svc.ActiveIn(ctx, svc.st.DB(), access.Scope{Departments: []string{"d1"}})
	if err != nil || len(active) != 2 || len(asked) != 1 {
		t.Errorf("active in scope = %v, %v; asked %d times", active, err, len(asked))
	}
}

// fakeScope is a MemberScopeFunc over a fixed table: member id to in and
// outside. It records whether it was asked in a transaction.
type fakeScope struct {
	members map[string][2]bool
	err     error
	inTx    []bool
}

func (f *fakeScope) check(_ context.Context, q Querier, id string, deptIDs []string, day string) (bool, bool, error) {
	_, tx := q.(*sql.Tx)
	f.inTx = append(f.inTx, tx)
	if f.err != nil {
		return false, false, f.err
	}
	if !slices.Equal(deptIDs, []string{"fb", "jugend"}) || day != "2026-10-22" {
		return false, false, fmt.Errorf("asked for %v on %s", deptIDs, day)
	}
	v := f.members[id]
	return v[0], v[1], nil
}

var fbScope = access.Scope{Departments: []string{"fb", "jugend"}}

// InScope asks the check of SetMemberScope, never the list filter
// (MembersInScope), and fails closed without it (AC 9).
func TestInScopeUsesMemberScope(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 3, "2026-10-22")
	svc.SetScopeFilter(func(context.Context, Querier, []string, string) ([]string, error) {
		t.Fatal("InScope asked the list filter")
		return nil, nil
	})
	if ok, err := svc.InScope(ctx, "a", fbScope.Departments); ok || err != nil {
		t.Fatalf("without a check = %v, %v", ok, err)
	}
	f := &fakeScope{members: map[string][2]bool{"a": {true, false}, "b": {false, false}, "c": {true, true}}}
	svc.SetMemberScope(f.check)
	for _, c := range []struct {
		id   string
		want bool
	}{{"a", true}, {"b", false}, {"c", true}, {"x", false}} {
		if ok, err := svc.InScope(ctx, c.id, fbScope.Departments); err != nil || ok != c.want {
			t.Errorf("InScope(%s) = %v, %v", c.id, ok, err)
		}
	}
	if ok, err := svc.InScope(ctx, "a", nil); ok || err != nil {
		t.Errorf("without departments = %v, %v", ok, err)
	}
	f.err = errors.New("database down")
	if ok, err := svc.InScope(ctx, "a", fbScope.Departments); ok || !errors.Is(err, f.err) {
		t.Errorf("failing check = %v, %v", ok, err)
	}
}

// UpdateIn with a scope checks in its transaction that the member is in
// the scope (else ErrNotFound), only there and without an account (else
// the bare ErrForbidden); any refusal changes nothing (AC 3, 7).
func TestUpdateInScope(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-10-22")
	ids := map[string]string{}
	for _, n := range []string{"only", "both", "outside", "account", "left"} {
		m, err := svc.Create(ctx, testActor, NewMember{GivenName: n, FamilyName: "X", JoinedOn: "2020-01-01"})
		if err != nil {
			t.Fatal(err)
		}
		ids[n] = m.ID
	}
	if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES ('00000000-0000-4000-8000-0000000000ac', 'A', '2026-01-01T00:00:00Z', ?)`, ids["account"]); err != nil {
		t.Fatal(err)
	}
	f := &fakeScope{members: map[string][2]bool{ids["only"]: {true, false}, ids["both"]: {true, true}, ids["account"]: {true, false}}}
	rename := Changes{FamilyName: ptr("Neu")}

	if _, err := svc.UpdateIn(ctx, testActor, ids["only"], rename, fbScope); !errors.Is(err, ErrNotFound) {
		t.Fatalf("without a check = %v, want ErrNotFound", err)
	}
	svc.SetMemberScope(f.check)
	for _, c := range []struct {
		name string
		c    Changes
		sc   access.Scope
		want error
	}{
		{"in and only in", rename, fbScope, nil},
		{"also outside", rename, fbScope, access.ErrForbidden},
		{"with an account", rename, fbScope, access.ErrForbidden},
		{"outside", rename, fbScope, ErrNotFound},
		{"outside, no change", Changes{}, fbScope, ErrNotFound},
		{"left", rename, fbScope, ErrNotFound},
		{"empty scope", rename, access.Scope{}, access.ErrForbidden},
	} {
		id := map[string]string{"in and only in": ids["only"], "also outside": ids["both"], "with an account": ids["account"],
			"outside": ids["outside"], "outside, no change": ids["outside"], "left": ids["left"], "empty scope": ids["both"]}[c.name]
		before := len(records(t, svc))
		m, err := svc.UpdateIn(ctx, testActor, id, c.c, c.sc)
		switch {
		case c.want == nil && (err != nil || m.FamilyName != "Neu"):
			t.Errorf("%s = %+v, %v", c.name, m, err)
		case c.want != nil && (!errors.Is(err, c.want) || m.ID != ""):
			t.Errorf("%s = %+v, %v, want %v", c.name, m, err, c.want)
		case c.want != nil:
			got, err := svc.Get(ctx, id)
			if err != nil || got.FamilyName != "X" || len(records(t, svc)) != before {
				t.Errorf("%s changed the member: %+v, %v", c.name, got, err)
			}
		}
	}
	if slices.Contains(f.inTx, false) {
		t.Errorf("the check ran outside the transaction: %v", f.inTx)
	}
	f.err = errors.New("database down")
	if _, err := svc.UpdateIn(ctx, testActor, ids["only"], Changes{GivenName: ptr("Z")}, fbScope); !errors.Is(err, f.err) {
		t.Errorf("failing check = %v", err)
	}
	if m, err := svc.UpdateIn(ctx, testActor, ids["outside"], rename, access.Scope{All: true}); err != nil || m.FamilyName != "Neu" {
		t.Errorf("club-wide = %+v, %v", m, err)
	}
}

// CreateIn writes the member and its membership in one transaction: with
// a scope a department is required, a failing membership stores nothing,
// club-wide the department is optional (AC 2, 7, 8).
func TestCreateInScope(t *testing.T) {
	ctx := context.Background()
	svc, _, st := newService(t, 3, "2026-10-22")
	count := func() int {
		var n int
		if err := st.DB().QueryRow(`SELECT COUNT(*) FROM members`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	nm := func(dept, fee string) NewMember {
		return NewMember{GivenName: "Neu", FamilyName: "X", JoinedOn: "2024-03-01", DepartmentID: dept, FeeTypeID: fee}
	}
	if _, err := svc.CreateIn(ctx, testActor, nm("fb", ""), fbScope); err == nil {
		t.Fatal("a department without a membership hook was accepted")
	}
	type call struct {
		sc                     access.Scope
		member, dept, fee, day string
	}
	var calls []call
	var refuse error
	svc.SetAddMembership(func(ctx context.Context, tx *sql.Tx, by audit.Actor, sc access.Scope, memberID, dept, fee, start string) error {
		if by != testActor {
			return errors.New("wrong actor")
		}
		var exists bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE id = ?)`, memberID).Scan(&exists); err != nil || !exists {
			return fmt.Errorf("member not in the transaction: %v", err)
		}
		calls = append(calls, call{sc, memberID, dept, fee, start})
		return refuse
	})

	for _, c := range []struct {
		name   string
		nm     NewMember
		sc     access.Scope
		refuse error
		want   string
	}{
		{"scope without department", nm("", ""), fbScope, nil, "map[department_id:required]"},
		{"fee type without department", nm("", "fee"), access.Scope{All: true}, nil, "map[department_id:required]"},
		{"department refused", nm("tennis", ""), fbScope, &ValidationError{Fields: map[string]string{"department_id": "unknown"}}, "map[department_id:unknown]"},
		{"role refused", nm("fb", ""), fbScope, access.ErrForbidden, "forbidden"},
		{"empty scope", nm("fb", ""), access.Scope{}, nil, "forbidden"},
	} {
		refuse = c.refuse
		before := count()
		_, err := svc.CreateIn(ctx, testActor, c.nm, c.sc)
		var verr *ValidationError
		switch {
		case c.want == "forbidden" && !errors.Is(err, access.ErrForbidden),
			c.want != "forbidden" && (!errors.As(err, &verr) || fmt.Sprint(verr.Fields) != c.want):
			t.Errorf("%s = %v, want %s", c.name, err, c.want)
		}
		if n := count(); n != before {
			t.Errorf("%s stored a member", c.name)
		}
	}
	refuse = nil
	calls = nil
	m, err := svc.CreateIn(ctx, testActor, nm("jugend", "fee"), fbScope)
	if err != nil || len(calls) != 1 || !slices.Equal(calls[0].sc.Departments, fbScope.Departments) || calls[0].sc.All ||
		calls[0].member != m.ID || calls[0].dept != "jugend" || calls[0].fee != "fee" || calls[0].day != "2024-03-01" {
		t.Fatalf("create in the scope = %+v, %v, calls %+v", m, err, calls)
	}
	if got := records(t, svc); !strings.Contains(got[len(got)-1], ActionCreate) {
		t.Fatalf("records = %v", got)
	}
	calls = nil
	if _, err := svc.Create(ctx, testActor, nm("", "")); err != nil || len(calls) != 0 {
		t.Fatalf("club-wide without department = %v, calls %v", err, calls)
	}
	if _, err := svc.Create(ctx, testActor, nm("tennis", "")); err != nil || len(calls) != 1 || !calls[0].sc.All {
		t.Fatalf("club-wide with department = %v, calls %v", err, calls)
	}
}

// Only creating and changing a member take a scope; every other write
// stays club-wide (duty c).
func TestScopedWrite(t *testing.T) {
	for _, c := range []struct {
		method, path string
		want         bool
	}{
		{"POST", Prefix, true},
		{"PATCH", Prefix + "/abc", true},
		{"POST", Prefix + "/self", false},
		{"POST", Prefix + "/abc/leave", false},
		{"DELETE", Prefix + "/abc/leave", false},
		{"POST", Prefix + "/abc/erase", false},
		{"PATCH", Prefix + "/", false},
		{"PATCH", Prefix, false},
		{"DELETE", Prefix + "/abc", false},
		{"PUT", Prefix + "/fields", false},
		{"GET", Prefix + "/next-number", false},
	} {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := scopedWrite(r); got != c.want {
			t.Errorf("%s %s = %v", c.method, c.path, got)
		}
	}
}

// AddressFromScope follows the newest record that set the address, past a
// full page of other records, and reads false without one (part 4-iv).
func TestAddressFromScope(t *testing.T) {
	ctx := context.Background()
	svc, _, _ := newService(t, 1, "2026-11-21")
	const id = "aaaaaaaa-0000-4000-8000-000000000001"
	by := audit.Actor{Type: audit.ActorUser, ID: "lead"}
	add := func(action string, details map[string]string) {
		t.Helper()
		if _, err := svc.log.Append(ctx, audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: TargetType, ID: id}, Details: details}); err != nil {
			t.Fatal(err)
		}
	}
	want := func(name string, w bool) {
		t.Helper()
		got, err := svc.AddressFromScope(ctx, id)
		if err != nil || got != w {
			t.Fatalf("%s: %v %v, want %v", name, got, err, w)
		}
	}
	want("no record", false)
	add(ActionCreate, map[string]string{"fields": "email,phone", DetailScope: ScopeDepartment})
	want("created with a scope", true)
	add(ActionUpdate, map[string]string{"fields": "phone"})
	add(ActionLeave, nil)
	want("other fields club-wide", true)
	for range audit.MaxLimit {
		add(ActionUpdate, map[string]string{"fields": "city", DetailScope: ScopeDepartment})
	}
	want("past a full page", true)
	add(ActionUpdate, map[string]string{"fields": "email"})
	want("club-wide address", false)
	add(ActionUpdate, map[string]string{"fields": "email_x", DetailScope: ScopeDepartment})
	want("a field that only starts like email", false)
}
