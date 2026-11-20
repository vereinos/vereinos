package departments

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"testing"
)

func TestStructure(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	turnen := f.dept("Turnen", "")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	f.fee(foot.ID, "Kinder")
	f.fee(foot.ID, "Erwachsene")
	nodes, err := f.svc.Structure(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, n := range nodes {
		var fees []string
		for _, ft := range n.FeeTypes {
			fees = append(fees, ft.Name)
		}
		got = append(got, n.ID+"="+n.Path+":"+strings.Join(fees, ","))
	}
	want := []string{foot.ID + "=Fußball:Erwachsene,Kinder", youth.ID + "=Fußball / Jugend:", turnen.ID + "=Turnen:"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("structure %v, want %v", got, want)
	}
}

func TestMembershipRows(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot.ID)
	kids := f.fee(youth.ID, "Kinder")
	a := f.member("2020-01-01", "")
	left := f.member("2020-01-01", "2026-06-30")
	for _, in := range []struct {
		member string
		nm     NewMembership
	}{
		{a, NewMembership{DepartmentID: youth.ID, FeeTypeID: kids.ID, StartedOn: "2021-01-01"}},
		{a, NewMembership{DepartmentID: foot.ID, StartedOn: "2027-01-01"}},
		{left, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"}},
	} {
		if _, err := f.svc.Add(f.ctx, testActor, everywhere, in.member, in.nm); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		scope Scope
		want  []string
	}{
		{ScopeCurrent, []string{"Jugend|Fußball / Jugend|Kinder|2021-01-01||current"}},
		{ScopePast, []string{"Fußball|Fußball||2020-01-01||past"}},
		{ScopeAll, []string{"Jugend|Fußball / Jugend|Kinder|2021-01-01||current", "Fußball|Fußball||2027-01-01||future", "Fußball|Fußball||2020-01-01||past"}},
	} {
		rows, err := f.svc.MembershipRows(f.ctx, tc.scope, 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, r := range rows {
			got = append(got, strings.Join([]string{r.Department, r.Path, r.FeeType, r.StartedOn, r.EndedOn, string(r.Status)}, "|"))
			if r.GivenName != "Erika" || r.FamilyName != "Mustermann" || (r.MemberID != a && r.MemberID != left) {
				t.Errorf("row %+v", r)
			}
		}
		// Same names: the member id orders, so compare as sets per member.
		if len(got) != len(tc.want) || !sameItems(got, tc.want) {
			t.Errorf("%s: %v, want %v", tc.scope, got, tc.want)
		}
		n, err := f.svc.CountMemberships(f.ctx, tc.scope)
		if err != nil || n != len(tc.want) {
			t.Errorf("%s: count %d %v", tc.scope, n, err)
		}
	}
	page, err := f.svc.MembershipRows(f.ctx, ScopeAll, 2, 2)
	if err != nil || len(page) != 1 {
		t.Errorf("last page %v %v", page, err)
	}

	paths, err := f.svc.CurrentPaths(f.ctx, []string{a, left, NewID()})
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(paths) != fmt.Sprint(map[string][]string{a: {"Fußball / Jugend"}}) {
		t.Errorf("current paths %v", paths)
	}
	if paths, err := f.svc.CurrentPaths(f.ctx, nil); err != nil || len(paths) != 0 {
		t.Errorf("no members: %v %v", paths, err)
	}
}

func sameItems(a, b []string) bool {
	count := map[string]int{}
	for _, s := range a {
		count[s]++
	}
	for _, s := range b {
		count[s]--
	}
	for _, n := range count {
		if n != 0 {
			return false
		}
	}
	return true
}

func TestImportView(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	footYouth := f.dept("Jugend", foot.ID)
	gym := f.dept("Turnen", "")
	gymYouth := f.dept("Jugend", gym.ID)
	slash := f.dept("Kinder/Eltern", gym.ID)
	adults := f.fee(foot.ID, "Erwachsene")
	m := f.member("2020-01-01", "")
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: gym.ID, StartedOn: "2021-03-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.svc.Add(f.ctx, testActor, everywhere, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-05-01"}); err != nil {
		t.Fatal(err)
	}
	v, err := f.svc.ImportView(f.ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		text string
		id   string
		err  error
	}{
		{"Fußball", foot.ID, nil},
		{" fußBALL ", foot.ID, nil},
		{"Fußball / Jugend", footYouth.ID, nil},
		{"fußball/jugend", footYouth.ID, nil},
		{"Turnen /  Jugend", gymYouth.ID, nil},
		{"Jugend", "", ErrAmbiguousDepartment},
		{"Kinder/Eltern", slash.ID, nil},
		{"Turnen / Kinder/Eltern", slash.ID, nil},
		{"Fussball", "", ErrUnknownDepartment},
		{"", "", ErrUnknownDepartment},
	} {
		id, err := v.Resolve(tc.text)
		if id != tc.id || !errors.Is(err, tc.err) {
			t.Errorf("Resolve(%q) = %q, %v", tc.text, id, err)
		}
	}
	for _, tc := range []struct {
		dept, text, id string
	}{
		{foot.ID, "erwachsene", adults.ID},
		{foot.ID, adults.Key, adults.ID},
		{gym.ID, "Erwachsene", ""},
	} {
		if id, err := v.FeeType(tc.dept, tc.text); id != tc.id || (tc.id == "") != errors.Is(err, ErrUnknownFeeType) {
			t.Errorf("FeeType(%q) = %q, %v", tc.text, id, err)
		}
	}
	if !v.HasAny(m, gym.ID) || v.HasAny(m, gymYouth.ID) || v.FirstStart(m) != "2020-05-01" || v.FirstStart(NewID()) != "" {
		t.Error("memberships of the view")
	}
}

func TestAddTx(t *testing.T) {
	f := newFixture(t, "2026-11-16")
	foot := f.dept("Fußball", "")
	m := f.member("2020-01-01", "")
	var guarded int
	f.svc.SetMembershipGuard(func(_ context.Context, _ *sql.Tx, _, _ string, _, _ []Membership) error {
		guarded++
		return nil
	})
	add := func(onlyIfNone bool) (bool, error) {
		var added bool
		err := f.st.Tx(f.ctx, func(tx *sql.Tx) error {
			var err error
			added, err = f.svc.AddTx(f.ctx, tx, testActor, m, NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"}, onlyIfNone)
			return err
		})
		return added, err
	}
	if added, err := add(true); !added || err != nil {
		t.Fatalf("first: %v %v", added, err)
	}
	// The member is in the department: nothing to add, nothing recorded.
	n := f.countRecords()
	if added, err := add(true); added || err != nil || f.countRecords() != n {
		t.Fatalf("again: %v %v", added, err)
	}
	// Without onlyIfNone the overlap is an error.
	var verr *ValidationError
	if _, err := add(false); !errors.As(err, &verr) || verr.Fields["started_on"] != CodeOverlap {
		t.Fatalf("overlap: %v", err)
	}
	if guarded != 1 {
		t.Errorf("guard ran %d times", guarded)
	}
	err := f.st.Tx(f.ctx, func(tx *sql.Tx) error {
		_, err := f.svc.AddTx(f.ctx, tx, testActor, NewID(), NewMembership{DepartmentID: foot.ID, StartedOn: "2020-01-01"}, true)
		return err
	})
	if !errors.Is(err, ErrMemberNotFound) {
		t.Errorf("unknown member: %v", err)
	}
}
