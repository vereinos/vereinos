package groups

import (
	"net/http"
	"slices"
	"strings"
	"testing"
)

// MembersReached counts a member once it is in the group on any day from
// the day on, as long as it has not left by then: today, by a later start,
// not after an end or after leaving (part 3, reach of a bound role).
func TestMembersReached(t *testing.T) {
	f := newFixture(t)
	foot := f.dept("Fußball", "")
	youth := f.dept("Jugend", foot)
	fee := f.fee(foot, "Aktive")
	now := f.member("Anna", "")
	f.join(now, foot, "", "2025-01-01", "")
	later := f.member("Bert", "")
	f.join(later, youth, "", "2027-01-01", "")
	ended := f.member("Carla", "")
	f.join(ended, foot, "", "2025-01-01", "2026-11-15")
	endsToday := f.member("Dora", "")
	f.join(endsToday, foot, "", "2025-01-01", today)
	gone := f.member("Emil", "2026-12-01")
	f.join(gone, foot, "", "2025-01-01", "")
	tooLate := f.member("Fritz", "2026-12-01")
	if _, err := f.st.DB().Exec(`INSERT INTO department_memberships (id, member_id, department_id, started_on, created_at, updated_at)
		VALUES ('00000000-0000-4000-8000-00000000f001', ?, ?, '2027-01-01', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, tooLate, foot); err != nil {
		t.Fatal(err)
	}
	left := f.member("Gerd", "2026-11-16")
	f.join(left, foot, "", "2025-01-01", "")
	withFee := f.member("Hanna", "")
	f.join(withFee, foot, fee, "2026-12-01", "")

	rule := f.group("Fußball", KindRule, RuleLine{DepartmentID: foot, Subtree: true})
	got, err := MembersReached(f.ctx, f.st.DB(), rule.ID, today)
	if err != nil {
		t.Fatal(err)
	}
	if want := sorted(now, later, endsToday, gone, withFee); !slices.Equal(got, want) {
		t.Fatalf("reached = %v, want %v", got, want)
	}
	byFee, err := MembersReachedByRule(f.ctx, f.st.DB(), []RuleLine{{DepartmentID: foot, FeeTypeID: fee}}, today)
	if err != nil || !slices.Equal(byFee, []string{withFee}) {
		t.Fatalf("reached by fee = %v %v", byFee, err)
	}

	manual := f.group("Helfer", KindManual)
	for _, m := range []string{now, gone} {
		if err := f.svc.AddMember(f.ctx, testActor, manual.ID, m); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.st.DB().Exec(`UPDATE members SET left_on = ? WHERE id = ?`, today, gone); err != nil {
		t.Fatal(err)
	}
	if got, err := MembersReached(f.ctx, f.st.DB(), manual.ID, today); err != nil || !slices.Equal(got, []string{now}) {
		t.Fatalf("manual reached = %v %v", got, err)
	}
	if _, err := MembersReached(f.ctx, f.st.DB(), "00000000-0000-4000-8000-00000000ffff", today); err == nil {
		t.Fatal("unknown group without error")
	}
}

// GET /groups/{id} answers one group with its count and the roles bound
// to it, ids only.
func TestAPIGetGroup(t *testing.T) {
	a := newAPI(t)
	g := a.group("Vorstand", KindManual)
	a.member("Anna", "")
	got := a.want("GET", Prefix+"/"+g.ID, "", http.StatusOK)
	if got.str("id") != g.ID || got.body["count"] != float64(0) || got.body["role_ids"] == nil || len(got.body["role_ids"].([]any)) != 0 {
		t.Fatalf("group %s", got.raw)
	}
	for _, q := range []string{
		`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('vorstand', 'Vorstand', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO role_group_assignments (role_id, group_id, created_at) VALUES ('vorstand', '` + g.ID + `', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := a.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	got = a.want("GET", Prefix+"/"+g.ID, "", http.StatusOK)
	if ids := got.body["role_ids"].([]any); len(ids) != 1 || ids[0] != "vorstand" {
		t.Fatalf("group %s", got.raw)
	}
	a.want("GET", Prefix+"/00000000-0000-4000-8000-00000000ffff", "", http.StatusNotFound)
	a.want("GET", Prefix+"/x", "", http.StatusNotFound)
	if list := a.want("GET", Prefix, "", http.StatusOK); strings.Contains(list.raw, "role_ids") {
		t.Fatalf("list names roles: %s", list.raw)
	}
}
