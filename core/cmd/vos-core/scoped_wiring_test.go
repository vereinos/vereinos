package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/clubexport"
	"codeberg.org/oerm/vereinos/core/internal/dataexport"
	"codeberg.org/oerm/vereinos/core/internal/departments"
	"codeberg.org/oerm/vereinos/core/internal/groups"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/roles"
)

// scopeEnv is a leaveEnv with the departments Fußball, Fußball / Jugend
// and Tennis, the role leitung (members read and write) and the account
// lead holding leitung for Fußball only (part 4-i).
type scopeEnv struct {
	*leaveEnv
	lead                   *browser
	leadID                 string
	fb, jugend, tennis     string
	mFB, mJugend, mTennis  string // members in one department each
	mBoth, mEnded, mLeft   string // in FB and Tennis; FB ended; FB, left
	fbMembershipOfBoth     string
	tennisMembershipOfBoth string
}

func newScopeEnv(t *testing.T) *scopeEnv {
	t.Helper()
	e := &scopeEnv{leaveEnv: newLeaveEnv(t)}
	dept := func(name, parent string) string {
		body := map[string]any{"name": name}
		if parent != "" {
			body["parent_id"] = parent
		}
		return e.admin.want(e.admin.do("POST", departments.Prefix, body), http.StatusCreated).str("id")
	}
	e.fb = dept("Fußball", "")
	e.jugend = dept("Jugend", e.fb)
	e.tennis = dept("Tennis", "")
	e.role("leitung", access.MembersRead, access.MembersWrite)
	e.lead, e.leadID, _ = e.account("Lena")
	e.mFB = e.member("Fritz", e.fb, "2024-01-01")
	e.mJugend = e.member("Jule", e.jugend, day(30))
	e.mTennis = e.member("Tina", e.tennis, "2024-01-01")
	e.mBoth = e.member("Bodo", e.fb, "2024-01-01")
	e.tennisMembershipOfBoth = e.join(e.mBoth, e.tennis, "2024-01-01")
	e.mEnded = e.member("Enno", e.fb, "2024-01-01")
	ended := e.memberships(e.admin, e.mEnded)[0]["id"].(string)
	e.admin.want(e.admin.do("PATCH", e.membershipPath(e.mEnded)+"/"+ended, map[string]any{"ended_on": day(-1)}), http.StatusOK)
	e.mLeft = e.member("Lotte", e.fb, "2024-01-01")
	e.admin.want(e.leave(e.admin, e.mLeft, day(-1)), http.StatusOK)
	for _, m := range e.memberships(e.admin, e.mBoth) {
		if m["department_id"] == e.fb {
			e.fbMembershipOfBoth = m["id"].(string)
		}
	}
	e.admin.want(e.admin.do("PUT", e.scopedPath("leitung", e.leadID, e.fb), nil), http.StatusNoContent)
	return e
}

func (e *scopeEnv) scopedPath(role, principal, dept string) string {
	return roles.Prefix + "/" + role + "/scoped/" + principal + "/" + dept
}

func (e *scopeEnv) membershipPath(memberID string) string {
	return strings.Replace(departments.MemberPrefix, "{id}", memberID, 1)
}

// member creates a member without account with a membership in dept from
// start and returns its id.
func (e *scopeEnv) member(name, dept, start string) string {
	e.t.Helper()
	id := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": name, "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	e.join(id, dept, start)
	return id
}

func (e *scopeEnv) join(memberID, dept, start string) string {
	e.t.Helper()
	return e.admin.want(e.admin.do("POST", e.membershipPath(memberID), map[string]string{"department_id": dept, "started_on": start}), http.StatusCreated).str("id")
}

func (e *scopeEnv) memberships(b *browser, memberID string) []map[string]any {
	e.t.Helper()
	r := b.want(b.do("GET", e.membershipPath(memberID), nil), http.StatusOK)
	list, _ := r.body["memberships"].([]any)
	out := []map[string]any{}
	for _, m := range list {
		out = append(out, m.(map[string]any))
	}
	return out
}

func ids(r reply, key string) []string {
	list, _ := r.body[key].([]any)
	out := []string{}
	for _, v := range list {
		m, _ := v.(map[string]any)
		id, _ := m["id"].(string)
		out = append(out, id)
	}
	slices.Sort(out)
	return out
}

func sorted(v ...string) []string { slices.Sort(v); return v }

// A department leader reads exactly the members, memberships and
// departments of the scope; everything outside answers like something
// that does not exist (AC 6, 7, 8).
func TestScopedReadThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead

	r := lead.want(lead.do("GET", members.Prefix, nil), http.StatusOK)
	if got, want := ids(r, "members"), sorted(e.mFB, e.mJugend, e.mBoth); !slices.Equal(got, want) {
		t.Fatalf("members = %v, want %v (Fußball, Jugend from next month, both)", got, want)
	}
	lead.want(lead.do("GET", members.Prefix+"?department="+e.jugend+"&subtree=true", nil), http.StatusOK)
	r = lead.want(lead.do("GET", members.Prefix+"?department="+e.fb, nil), http.StatusOK)
	if got, want := ids(r, "members"), sorted(e.mFB, e.mBoth); !slices.Equal(got, want) {
		t.Fatalf("members of Fußball = %v, want %v", got, want)
	}
	for _, q := range []string{"?department=" + e.tennis, "?department=00000000-0000-4000-8000-0000000000ff"} {
		r = lead.want(lead.do("GET", members.Prefix+q, nil), http.StatusBadRequest)
		if fmt.Sprint(r.body["fields"]) != "map[department:unknown]" {
			t.Fatalf("%s = %v", q, r.body)
		}
	}
	for _, q := range []string{"?group=00000000-0000-4000-8000-0000000000ff", "?status=left", "?status=all"} {
		lead.want(lead.do("GET", members.Prefix+q, nil), http.StatusForbidden)
	}

	for _, id := range []string{e.mFB, e.mJugend, e.mBoth} {
		lead.want(lead.do("GET", members.Prefix+"/"+id, nil), http.StatusOK)
	}
	for _, id := range []string{e.mTennis, e.mEnded, e.mLeft, "00000000-0000-4000-8000-0000000000ff"} {
		if r := lead.do("GET", members.Prefix+"/"+id, nil); r.status != http.StatusNotFound || r.str("error") != "not_found" {
			t.Fatalf("member %s = %d %v", id, r.status, r.body)
		}
		if r := lead.do("GET", e.membershipPath(id), nil); r.status != http.StatusNotFound || r.str("error") != "not_found" {
			t.Fatalf("memberships of %s = %d %v", id, r.status, r.body)
		}
	}
	if ms := e.memberships(lead, e.mBoth); len(ms) != 1 || ms[0]["id"] != e.fbMembershipOfBoth {
		t.Fatalf("memberships of both = %v, want only the one in Fußball", ms)
	}
	if ms := e.memberships(e.admin, e.mBoth); len(ms) != 2 {
		t.Fatalf("admin sees %d memberships of both", len(ms))
	}

	r = lead.want(lead.do("GET", departments.Prefix, nil), http.StatusOK)
	if got := ids(r, "departments"); !slices.Equal(got, sorted(e.fb, e.jugend)) {
		t.Fatalf("departments = %v", got)
	}
	for _, d := range r.body["departments"].([]any) {
		d := d.(map[string]any)
		wantParent, wantCount := any(nil), 2.0
		if d["id"] == e.jugend {
			wantParent, wantCount = e.fb, 0.0
		}
		if d["parent_id"] != wantParent || d["current_members"] != wantCount {
			t.Fatalf("department %v, want parent %v and %v members", d, wantParent, wantCount)
		}
	}
	r = e.admin.want(e.admin.do("GET", departments.Prefix, nil), http.StatusOK)
	if got := ids(r, "departments"); len(got) != 3 {
		t.Fatalf("admin sees departments %v", got)
	}
}

// The account with leitung for Fußball holds no right club-wide: every
// other handler refuses it, writing included, until part 4-ii (AC 2, 9).
func TestScopedGivesNoClubWideRightThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	for _, c := range []struct{ method, path string }{
		{"POST", members.Prefix},
		{"PATCH", members.Prefix + "/" + e.mFB},
		{"POST", members.Prefix + "/" + e.mFB + "/leave"},
		{"DELETE", members.Prefix + "/" + e.mFB + "/leave"},
		{"GET", members.Prefix + "/" + e.mFB + "/erase-preview"},
		{"POST", e.membershipPath(e.mFB)},
		{"PATCH", e.membershipPath(e.mBoth) + "/" + e.fbMembershipOfBoth},
		{"DELETE", e.membershipPath(e.mBoth) + "/" + e.fbMembershipOfBoth},
		{"POST", departments.Prefix},
		{"PATCH", departments.Prefix + "/" + e.jugend},
		{"GET", groups.Prefix},
		{"GET", strings.Replace(groups.MemberPrefix, "{id}", e.mFB, 1)},
		{"GET", clubexport.Prefix + "/members"},
		{"GET", clubexport.Prefix + "/department-memberships"},
		{"GET", roles.Prefix},
		{"GET", auth.AccountsPrefix},
		{"POST", auth.AccountsPrefix + "/invites"},
		{"GET", dataexport.Prefix + "/members/" + e.mFB},
	} {
		body := map[string]string{"given_name": "X", "family_name": "Y", "joined_on": "2020-01-01", "left_on": day(30),
			"department_id": e.fb, "started_on": day(0), "name": "Z", "member_id": e.mFB}
		if c.method == "GET" || c.method == "DELETE" {
			body = nil
		}
		if r := lead.do(c.method, c.path, body); r.status != http.StatusForbidden {
			t.Errorf("%s %s = %d %v, want 403", c.method, c.path, r.status, r.body)
		}
	}
	r := lead.want(lead.do("GET", roles.MeRightsPath, nil), http.StatusOK)
	if fmt.Sprint(r.body["rights"]) != "[]" || r.body["admin"] != false {
		t.Fatalf("own rights = %v", r.body)
	}
	if ms := e.memberships(e.admin, e.mFB); len(ms) != 1 {
		t.Fatalf("memberships of Fritz after refused writes: %v", ms)
	}
}

// Assigning with a scope needs core.roles.write, a fresh session and every
// right of the role club-wide; admin and roles with a right that acts
// club-wide only are refused; giving and withdrawing are logged (AC 5).
func TestScopedAssignThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newScopeEnv(t)
	e.role("gruppen", access.MembersRead, access.GroupsRead)
	e.role("rollen", access.MembersRead, access.RolesRead, access.RolesWrite)
	chef, _, _ := e.account("Chris", "rollen")
	_, otherID, _ := e.account("Otto")
	entries := func(action string) int {
		t.Helper()
		es, err := e.c.audit.List(ctx, audit.Filter{Action: action, Limit: audit.MaxLimit})
		if err != nil {
			t.Fatal(err)
		}
		return len(es)
	}
	assigns, unassigns := entries(roles.ActionScopeAssign), entries(roles.ActionScopeUnassign)

	r := e.admin.want(e.admin.do("GET", roles.Prefix+"/leitung/scoped", nil), http.StatusOK)
	if fmt.Sprint(r.body["scoped"]) != fmt.Sprint([]any{map[string]any{"department": e.fb, "principal": e.leadID}}) {
		t.Fatalf("scoped = %v", r.body)
	}

	path := e.scopedPath("leitung", otherID, e.tennis)
	if r := chef.do("PUT", path, nil); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
		t.Fatalf("without members.write club-wide = %d %v", r.status, r.body)
	}
	if r := e.lead.do("PUT", path, nil); r.status != http.StatusForbidden {
		t.Fatalf("by the department leader = %d %v", r.status, r.body)
	}
	for _, c := range []struct {
		path, want string
	}{
		{e.scopedPath(roles.AdminRole, otherID, e.tennis), "admin_not_allowed"},
		{e.scopedPath("gruppen", otherID, e.tennis), "not_scopable"},
		{e.scopedPath("leitung", otherID, "00000000-0000-4000-8000-0000000000ff"), "invalid"},
	} {
		if r := e.admin.do("PUT", c.path, nil); r.status != http.StatusBadRequest || r.str("error") != c.want {
			t.Fatalf("PUT %s = %d %v, want 400 %s", c.path, r.status, r.body, c.want)
		}
	}

	if _, err := e.c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`,
		time.Now().Add(-auth.ReauthWindow-time.Minute).UTC().Format(time.RFC3339), e.adminID); err != nil {
		t.Fatal(err)
	}
	if r := e.admin.do("PUT", path, nil); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
		t.Fatalf("with a stale session = %d %v", r.status, r.body)
	}
	if n := entries(roles.ActionScopeAssign); n != assigns {
		t.Fatalf("refused assignments wrote %d entries", n-assigns)
	}
	e.admin.want(e.admin.ceremony("reauth", nil), http.StatusOK)
	e.admin.want(e.admin.do("PUT", path, nil), http.StatusNoContent)
	e.admin.want(e.admin.do("DELETE", path, nil), http.StatusNoContent)
	if a, u := entries(roles.ActionScopeAssign), entries(roles.ActionScopeUnassign); a != assigns+1 || u != unassigns+1 {
		t.Fatalf("entries assign %d → %d, unassign %d → %d", assigns, a, unassigns, u)
	}

	// The access report of the leader names the role and the department.
	data, _, err := scopedRolesSection(e.c.roles, e.c.departments).Collect(ctx, dataexport.Person{AccountID: e.leadID})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := data.(scopedRolesExport)
	if !ok || len(got) != 1 || got[0].Role != "leitung" || got[0].Department != e.fb || got[0].DepartmentName != "Fußball" || got.Counts()["scoped_roles"] != 1 {
		t.Fatalf("scoped_roles.json = %#v", data)
	}
	if data, _, err := scopedRolesSection(e.c.roles, e.c.departments).Collect(ctx, dataexport.Person{AccountID: otherID}); err != nil || data != nil {
		t.Fatalf("report of an account without = %v, %v", data, err)
	}
}

// Moving Tennis below Fußball widens the scope of leitung: only who may
// assign leitung may do it. A department with an assignment is not
// deleted (AC 10). Locking the account withdraws the assignment.
func TestScopedStructureThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newScopeEnv(t)
	e.role("struktur", access.MembersRead, access.DepartmentsWrite, access.RolesRead, access.RolesWrite)
	mover, _, _ := e.account("Max", "struktur")

	move := map[string]any{"parent_id": e.fb}
	r := mover.do("PATCH", departments.Prefix+"/"+e.tennis, move)
	if r.status != http.StatusForbidden || fmt.Sprint(r.body) != "map[error:forbidden]" {
		t.Fatalf("move by who may not assign leitung = %d %v", r.status, r.body)
	}
	ds, err := e.c.departments.List(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range ds {
		if d.ID == e.tennis && d.ParentID != "" {
			t.Fatal("Tennis moved after a refusal")
		}
	}
	// Moving Tennis below a department without an assignment widens nothing.
	other := e.admin.want(e.admin.do("POST", departments.Prefix, map[string]any{"name": "Leer"}), http.StatusCreated).str("id")
	mover.want(mover.do("PATCH", departments.Prefix+"/"+e.tennis, map[string]any{"parent_id": other}), http.StatusOK)
	mover.want(mover.do("PATCH", departments.Prefix+"/"+e.tennis, map[string]any{"parent_id": nil}), http.StatusOK)
	e.admin.want(e.admin.do("PATCH", departments.Prefix+"/"+e.tennis, move), http.StatusOK)
	r = e.lead.want(e.lead.do("GET", members.Prefix, nil), http.StatusOK)
	if got := ids(r, "members"); !slices.Contains(got, e.mTennis) {
		t.Fatalf("after the move the leader sees %v, want Tina too", got)
	}

	e.admin.want(e.admin.do("PUT", e.scopedPath("leitung", e.leadID, other), nil), http.StatusNoContent)
	r = e.admin.do("DELETE", departments.Prefix+"/"+other, nil)
	if r.status != http.StatusConflict || r.str("error") != "in_use" || r.str("reason") != departments.InUseScopedRoles {
		t.Fatalf("delete with an assignment = %d %v", r.status, r.body)
	}

	// Locking the account ends the assignments with a scope, logged.
	e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+e.leadID+"/lock", nil), http.StatusOK)
	if as, err := e.c.roles.ScopedOfPrincipal(ctx, e.leadID); err != nil || len(as) != 0 {
		t.Fatalf("assignments after the lock = %v, %v", as, err)
	}
	e.admin.want(e.admin.do("DELETE", departments.Prefix+"/"+other, nil), http.StatusNoContent)
}

// A scope opens no optional field beyond what members.read shows: the
// date of birth stays with core.members.birthdate club-wide, which no
// role with a scope can hold (merge with K4).
func TestScopedOpensNoBirthDateThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	e.admin.want(e.admin.do("PUT", members.Prefix+"/fields", map[string]any{"fields": []string{"email", "birth_date"}}), http.StatusOK)
	e.admin.want(e.admin.do("PATCH", members.Prefix+"/"+e.mFB, map[string]string{"email": "fritz@example.org", "birth_date": "2010-05-01"}), http.StatusOK)
	if r := e.admin.want(e.admin.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK); r.str("birth_date") != "2010-05-01" {
		t.Fatalf("admin reads %v", r.body)
	}

	r := lead.want(lead.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK)
	if _, ok := r.body["birth_date"]; ok || r.str("email") != "fritz@example.org" {
		t.Fatalf("lead reads %v, want the email without the date of birth", r.body)
	}
	r = lead.want(lead.do("GET", members.Prefix, nil), http.StatusOK)
	for _, m := range r.body["members"].([]any) {
		if _, ok := m.(map[string]any)["birth_date"]; ok {
			t.Fatalf("lead lists %v", m)
		}
	}
	if r := lead.want(lead.do("GET", members.Prefix+"/fields", nil), http.StatusOK); r.body["birth_date_allowed"] != false {
		t.Fatalf("lead fields = %v", r.body)
	}
	lead.want(lead.do("GET", members.Prefix+"/"+e.mTennis, nil), http.StatusNotFound)

	e.role("geburt", access.MembersRead, access.MembersBirthdate)
	if r := e.admin.do("PUT", e.scopedPath("geburt", e.leadID, e.fb), nil); r.status != http.StatusBadRequest || r.str("error") != "not_scopable" {
		t.Fatalf("assign geburt with a scope = %d %v", r.status, r.body)
	}
	r = e.admin.do("PUT", roles.Prefix+"/leitung/rights", map[string]any{"rights": []string{string(access.MembersRead), string(access.MembersWrite), string(access.MembersBirthdate)}})
	if r.status != http.StatusBadRequest || fmt.Sprint(r.body["fields"]) != "map[rights:not_scopable]" {
		t.Fatalf("give leitung the date of birth = %d %v", r.status, r.body)
	}
	if r := lead.want(lead.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK); r.body["birth_date"] != nil {
		t.Fatalf("lead reads %v after the refused changes", r.body)
	}
}

// An earlier joined_on does not tell the date of birth through
// after_joined to someone without core.members.birthdate club-wide, also
// not with a role assigned with a scope (merge with K4).
func TestScopedJoinedOnNoBirthDateOracleThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	e.admin.want(e.admin.do("PUT", members.Prefix+"/fields", map[string]any{"fields": []string{"birth_date"}}), http.StatusOK)
	e.admin.want(e.admin.do("PATCH", members.Prefix+"/"+e.mFB, map[string]string{"birth_date": "2010-05-01"}), http.StatusOK)
	e.role("schreiben", access.MembersRead, access.MembersWrite)
	writer, writerID, _ := e.account("Wilma", "schreiben")
	e.admin.want(e.admin.do("PUT", e.scopedPath("leitung", writerID, e.fb), nil), http.StatusNoContent)

	earlier := map[string]string{"joined_on": "2009-01-01"}
	for _, c := range []struct {
		name  string
		b     *browser
		right access.Right
	}{
		{"scope only", e.lead, access.MembersWrite},
		{"club-wide writer with a scope", writer, access.MembersBirthdate},
	} {
		r := c.b.do("PATCH", members.Prefix+"/"+e.mFB, earlier)
		if r.status != http.StatusForbidden || fmt.Sprint(r.body["rights"]) != "["+string(c.right)+"]" || strings.Contains(fmt.Sprint(r.body), "after_joined") {
			t.Errorf("%s: earlier joined_on = %d %v, want 403 naming %s", c.name, r.status, r.body, c.right)
		}
	}
	if r := e.admin.do("PATCH", members.Prefix+"/"+e.mFB, earlier); r.status != http.StatusBadRequest || fmt.Sprint(r.body["fields"]) != "map[birth_date:after_joined]" {
		t.Fatalf("admin: earlier joined_on = %d %v", r.status, r.body)
	}
	if r := e.admin.want(e.admin.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK); r.str("joined_on") != "2020-01-01" {
		t.Fatalf("joined_on changed: %v", r.body)
	}
}
