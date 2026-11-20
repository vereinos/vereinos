package roles

import (
	"fmt"
	"reflect"
	"testing"
)

func TestListAssignments(t *testing.T) {
	f := newFixture(t)
	f.setup()
	// leser and leser2 get members; reader keeps an account without one,
	// "ghost" has no account at all.
	for _, m := range []struct{ id, given, family, account string }{
		{"m-zoe", "Zoe", "Abel", "leser"},
		{"m-anna", "Anna", "Abel", "leser2"},
	} {
		if _, err := f.st.DB().ExecContext(f.ctx, `INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at) VALUES (?, ?, ?, '2020-01-01', NULL, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, m.id, m.given, m.family); err != nil {
			t.Fatal(err)
		}
		if _, err := f.st.DB().ExecContext(f.ctx, `UPDATE accounts SET member_id = ? WHERE id = ?`, m.id, acct(m.account)); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{"leser", "reader", "leser2"} {
		f.must(f.svc.AssignAs(f.ctx, root, acct(p), "lesen"))
	}
	f.orphan("ghost", "lesen")

	want := []Assignment{
		{RoleID: "admin", RoleName: "Administration", PrincipalID: acct("root")},
		{RoleID: "kassenwart", RoleName: "KASSENWART", PrincipalID: acct("kw")},
		// No name sorts first, then by family and given name.
		{RoleID: "lesen", RoleName: "LESEN", PrincipalID: "ghost"},
		{RoleID: "lesen", RoleName: "LESEN", PrincipalID: acct("reader")},
		{RoleID: "lesen", RoleName: "LESEN", PrincipalID: acct("leser2"), MemberID: "m-anna", GivenName: "Anna", FamilyName: "Abel"},
		{RoleID: "lesen", RoleName: "LESEN", PrincipalID: acct("leser"), MemberID: "m-zoe", GivenName: "Zoe", FamilyName: "Abel"},
	}
	var adminName string
	if err := f.st.DB().QueryRowContext(f.ctx, `SELECT name FROM roles WHERE id = 'admin'`).Scan(&adminName); err != nil {
		t.Fatal(err)
	}
	want[0].RoleName = adminName

	for _, limit := range []int{1, 2, 4, MaxAssignments} {
		t.Run(fmt.Sprint(limit), func(t *testing.T) {
			var got []Assignment
			for offset := 0; ; offset += limit {
				page, err := f.svc.ListAssignments(f.ctx, limit, offset)
				if err != nil {
					t.Fatal(err)
				}
				got = append(got, page...)
				if len(page) < limit {
					break
				}
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("got  %+v\nwant %+v", got, want)
			}
		})
	}
	if n, err := f.svc.CountAssignments(f.ctx); err != nil || n != len(want) {
		t.Fatalf("count = %d %v", n, err)
	}
	for _, c := range []struct{ limit, offset int }{{0, 0}, {MaxAssignments + 1, 0}, {1, -1}} {
		if _, err := f.svc.ListAssignments(f.ctx, c.limit, c.offset); err == nil {
			t.Errorf("ListAssignments(%d, %d) accepted", c.limit, c.offset)
		}
	}
}
