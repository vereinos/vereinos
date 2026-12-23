package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/clubexport"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/groups"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/roles"
)

// Part 4-iii: the department leader Lena holds core.members.read and
// core.members.write for Fußball (with Jugend) only.

func (e *scopeEnv) memberRows() int {
	e.t.Helper()
	var n int
	if err := e.c.st.DB().QueryRow(`SELECT COUNT(*) FROM members`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *scopeEnv) membershipRows() int {
	e.t.Helper()
	var n int
	if err := e.c.st.DB().QueryRow(`SELECT COUNT(*) FROM department_memberships`).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *scopeEnv) feeType(dept, name string) string {
	e.t.Helper()
	return e.admin.want(e.admin.do("POST", departments.Prefix+"/"+dept+"/fee-types", map[string]string{"name": name}), http.StatusCreated).str("id")
}

// fields is the fields of an error answer, printed.
func fields(r reply) string { return fmt.Sprint(r.body["fields"]) }

// Every write that stays club-wide refuses the leader, a new member needs
// a department, and a scope with only core.members.read writes nothing
// (AC 1).
func TestScopedWriteFailClosedThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	rows := e.memberRows()
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"POST", members.Prefix + "/" + e.mFB + "/leave", map[string]string{"left_on": day(30)}},
		{"DELETE", members.Prefix + "/" + e.mFB + "/leave", nil},
		{"POST", members.Prefix + "/self", map[string]string{"given_name": "X", "family_name": "Y", "joined_on": "2020-01-01"}},
		{"GET", members.Prefix + "/next-number", nil},
		{"PUT", members.Prefix + "/fields", map[string]any{"fields": []string{"email"}}},
		{"POST", members.Prefix + "/fields/enable", map[string]any{"fields": []string{"email"}}},
		{"GET", clubexport.Prefix + "/members?format=csv&columns=given_name,email", nil},
		{"GET", clubexport.Prefix + "/members/check?format=csv&columns=given_name,email", nil},
		{"POST", clubimport.Prefix + "/members/preview", nil},
		{"POST", clubimport.Prefix + "/members", map[string]string{"digest": "x"}},
		{"POST", members.Prefix + "/" + e.mFB + "/erase", nil},
		{"GET", members.Prefix + "/" + e.mFB + "/erase-preview", nil},
	} {
		if r := lead.do(c.method, c.path, c.body); r.status != http.StatusForbidden {
			t.Errorf("%s %s = %d %v, want 403", c.method, c.path, r.status, r.body)
		}
	}
	if e.leftOn(e.mFB) != "" {
		t.Fatal("the leader recorded a leaving")
	}
	r := lead.do("POST", members.Prefix, map[string]string{"given_name": "Neu", "family_name": "X", "joined_on": "2024-01-01"})
	if r.status != http.StatusBadRequest || fields(r) != "map[department_id:required]" {
		t.Fatalf("create without department = %d %v", r.status, r.body)
	}

	e.role("lesen", access.MembersRead)
	reader, readerID, _ := e.account("Rita")
	e.admin.want(e.admin.do("PUT", e.scopedPath("lesen", readerID, e.fb), nil), http.StatusNoContent)
	reader.want(reader.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK)
	fbOfFritz := e.memberships(e.admin, e.mFB)[0]["id"].(string)
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"POST", members.Prefix, map[string]string{"given_name": "X", "family_name": "Y", "joined_on": "2020-01-01", "department_id": e.fb}},
		{"PATCH", members.Prefix + "/" + e.mFB, map[string]string{"given_name": "Z"}},
		{"POST", e.membershipPath(e.mFB), map[string]string{"department_id": e.jugend, "started_on": day(0)}},
		{"PATCH", e.membershipPath(e.mFB) + "/" + fbOfFritz, map[string]string{"started_on": "2024-02-01"}},
		{"DELETE", e.membershipPath(e.mFB) + "/" + fbOfFritz, nil},
		{"POST", e.membershipPath(e.mFB) + "/" + fbOfFritz + "/fee-change", map[string]string{"fee_type_id": e.fb, "on": day(1)}},
		{"POST", members.Prefix + "/" + e.mFB + "/leave", map[string]string{"left_on": day(30)}},
	} {
		if r := reader.do(c.method, c.path, c.body); r.status != http.StatusForbidden {
			t.Errorf("read only: %s %s = %d %v, want 403", c.method, c.path, r.status, r.body)
		}
	}
	if n := e.memberRows(); n != rows+1 {
		t.Fatalf("members %d → %d, want only the account Rita", rows, n)
	}
	if ms := e.memberships(e.admin, e.mFB); len(ms) != 1 || ms[0]["started_on"] != "2024-01-01" {
		t.Fatalf("memberships of Fritz after refused writes: %v", ms)
	}
	if r := e.admin.want(e.admin.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK); r.str("given_name") != "Fritz" {
		t.Fatalf("Fritz changed: %v", r.body)
	}
}

// The leader creates a member only together with a membership in the
// scope, in one transaction; club-wide the department is optional (AC 2).
func TestScopedCreateThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newScopeEnv(t)
	lead := e.lead
	feeFB := e.feeType(e.fb, "Aktive")
	feeJugend := e.feeType(e.jugend, "Jugend")
	feeTennisCreate := e.feeType(e.tennis, "Tennis")
	body := func(dept, fee string) map[string]string {
		b := map[string]string{"given_name": "Neu", "family_name": "X", "joined_on": "2024-03-01", "department_id": dept}
		if fee != "" {
			b["fee_type_id"] = fee
		}
		return b
	}

	rows, memberships := e.memberRows(), e.membershipRows()
	for _, c := range []struct {
		name       string
		body       map[string]string
		wantFields string
	}{
		{"Tennis", body(e.tennis, ""), "map[department_id:unknown]"},
		{"no such department", body("00000000-0000-4000-8000-0000000000ff", ""), "map[department_id:unknown]"},
		{"fee type of another department", body(e.jugend, feeFB), "map[fee_type_id:other_department]"},
		{"fee type outside the scope", body(e.jugend, feeTennisCreate), "map[fee_type_id:unknown]"},
		{"invalid name", map[string]string{"given_name": "", "family_name": "X", "joined_on": "2024-03-01", "department_id": e.fb}, "map[given_name:required]"},
	} {
		r := lead.do("POST", members.Prefix, c.body)
		if r.status != http.StatusBadRequest || fields(r) != c.wantFields {
			t.Errorf("%s = %d %v, want 400 %s", c.name, r.status, r.body, c.wantFields)
		}
		if strings.Contains(fmt.Sprint(r.body), e.tennis) {
			t.Errorf("%s names Tennis: %v", c.name, r.body)
		}
	}
	if m, ms := e.memberRows(), e.membershipRows(); m != rows || ms != memberships {
		t.Fatalf("after refused creates: members %d → %d, memberships %d → %d", rows, m, memberships, ms)
	}

	r := lead.want(lead.do("POST", members.Prefix, body(e.jugend, feeJugend)), http.StatusCreated)
	id := r.str("id")
	list := lead.want(lead.do("GET", members.Prefix, nil), http.StatusOK)
	if !slices.Contains(ids(list, "members"), id) {
		t.Fatalf("the new member is not in the list of the leader: %v", ids(list, "members"))
	}
	ms := e.memberships(lead, id)
	if len(ms) != 1 || ms[0]["department_id"] != e.jugend || ms[0]["fee_type_id"] != feeJugend || ms[0]["started_on"] != "2024-03-01" {
		t.Fatalf("memberships of the new member = %v", ms)
	}
	for _, action := range []string{members.ActionCreate, departments.ActionMembershipAdd} {
		recs, err := e.c.audit.List(ctx, audit.Filter{Action: action, ActorID: e.leadID, TargetID: id, Limit: audit.MaxLimit})
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s entries by the leader = %d, %v", action, len(recs), err)
		}
	}

	// Club-wide with and without a department.
	r = e.admin.want(e.admin.do("POST", members.Prefix, body(e.tennis, "")), http.StatusCreated)
	if ms := e.memberships(e.admin, r.str("id")); len(ms) != 1 || ms[0]["department_id"] != e.tennis {
		t.Fatalf("club-wide with Tennis: %v", ms)
	}
	r = e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": "Ohne", "family_name": "X", "joined_on": "2024-03-01"}), http.StatusCreated)
	if ms := e.memberships(e.admin, r.str("id")); len(ms) != 0 {
		t.Fatalf("club-wide without a department: %v", ms)
	}
	if r := e.admin.do("POST", members.Prefix, map[string]string{"given_name": "Ohne", "family_name": "X", "joined_on": "2024-03-01", "fee_type_id": feeFB}); r.status != http.StatusBadRequest || fields(r) != "map[department_id:required]" {
		t.Fatalf("club-wide fee type without a department = %d %v", r.status, r.body)
	}
}

// The leader changes a member only if every membership of it, ended
// ones too, lies in the scope and it has no account (duty c, AC 3).
func TestScopedUpdateThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	mEndedTennis := e.member("Theo", e.fb, "2024-01-01")
	tennis := e.join(mEndedTennis, e.tennis, "2022-01-01")
	e.admin.want(e.admin.do("PATCH", e.membershipPath(mEndedTennis)+"/"+tennis, map[string]any{"ended_on": "2023-12-31"}), http.StatusOK)
	_, _, mAccount := e.account("Konrad")
	e.join(mAccount, e.fb, "2024-01-01")
	rename := map[string]string{"family_name": "Neu"}

	r := lead.want(lead.do("PATCH", members.Prefix+"/"+e.mFB, rename), http.StatusOK)
	if r.str("family_name") != "Neu" {
		t.Fatalf("patch = %v", r.body)
	}
	lead.want(lead.do("PATCH", members.Prefix+"/"+e.mJugend, map[string]string{"given_name": "Julia"}), http.StatusOK)

	for _, c := range []struct {
		name, id string
		status   int
	}{
		{"Fußball and Tennis", e.mBoth, http.StatusForbidden},
		{"Fußball and an ended Tennis", mEndedTennis, http.StatusForbidden},
		{"with an account", mAccount, http.StatusForbidden},
		{"Tennis only", e.mTennis, http.StatusNotFound},
		{"left", e.mLeft, http.StatusNotFound},
		{"ended in Fußball", e.mEnded, http.StatusNotFound},
		{"no such member", "00000000-0000-4000-8000-0000000000ff", http.StatusNotFound},
	} {
		for _, b := range []any{rename, map[string]string{}} {
			r := lead.do("PATCH", members.Prefix+"/"+c.id, b)
			want := map[int]string{http.StatusForbidden: "map[error:forbidden]", http.StatusNotFound: "map[error:not_found]"}[c.status]
			if r.status != c.status || fmt.Sprint(r.body) != want {
				t.Errorf("%s, body %v = %d %v, want %d %s", c.name, b, r.status, r.body, c.status, want)
			}
		}
		if r := e.admin.do("GET", members.Prefix+"/"+c.id, nil); r.status == http.StatusOK && r.str("family_name") != "X" {
			t.Errorf("%s changed: %v", c.name, r.body)
		}
	}
}

// Within a scope an earlier joined_on still needs core.members.birthdate
// club-wide while that field is on, stored date or not, and so does a
// date of birth in the body (K4, AC 4).
func TestScopedUpdateBirthDateThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	e.admin.want(e.admin.do("PUT", members.Prefix+"/fields", map[string]any{"fields": []string{"birth_date"}}), http.StatusOK)
	e.admin.want(e.admin.do("PATCH", members.Prefix+"/"+e.mFB, map[string]string{"birth_date": "2010-05-01"}), http.StatusOK)
	for _, id := range []string{e.mFB, e.mJugend} {
		r := lead.do("PATCH", members.Prefix+"/"+id, map[string]string{"joined_on": "2009-01-01"})
		if r.status != http.StatusForbidden || fmt.Sprint(r.body["rights"]) != "["+string(access.MembersBirthdate)+"]" {
			t.Errorf("earlier joined_on of %s = %d %v", id, r.status, r.body)
		}
	}
	lead.want(lead.do("PATCH", members.Prefix+"/"+e.mJugend, map[string]string{"joined_on": "2021-01-01"}), http.StatusOK)
	for _, c := range []struct{ method, path string }{
		{"PATCH", members.Prefix + "/" + e.mJugend},
		{"POST", members.Prefix},
	} {
		body := map[string]string{"birth_date": "2012-01-01"}
		if c.method == "POST" {
			body = map[string]string{"given_name": "Neu", "family_name": "X", "joined_on": "2024-01-01", "department_id": e.fb, "birth_date": "2012-01-01"}
		}
		if r := lead.do(c.method, c.path, body); r.status != http.StatusForbidden || fmt.Sprint(r.body["rights"]) != "["+string(access.MembersBirthdate)+"]" {
			t.Errorf("%s with birth_date = %d %v", c.method, r.status, r.body)
		}
	}
	if r := e.admin.want(e.admin.do("GET", members.Prefix+"/"+e.mFB, nil), http.StatusOK); r.str("joined_on") != "2020-01-01" {
		t.Fatalf("joined_on changed: %v", r.body)
	}
}

// The leader adds a membership only to a member already in the scope and
// only in the scope (duty a, AC 5); memberships outside it answer like
// missing ones and nothing names them (duty b, AC 6).
func TestScopedMembershipsThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	feeFB := e.feeType(e.fb, "Aktive")
	feeFB2 := e.feeType(e.fb, "Passive")
	feeTennis := e.feeType(e.tennis, "Tennis")
	add := func(member, dept string) reply {
		return lead.do("POST", e.membershipPath(member), map[string]string{"department_id": dept, "started_on": day(1)})
	}

	lead.want(add(e.mFB, e.jugend), http.StatusCreated)
	before := e.membershipRows()
	for _, c := range []struct {
		name, member, dept string
		status             int
		want               string
	}{
		{"member in Tennis only, Fußball", e.mTennis, e.fb, http.StatusNotFound, "map[error:not_found]"},
		{"member in Tennis only, Tennis", e.mTennis, e.tennis, http.StatusNotFound, "map[error:not_found]"},
		{"member who left", e.mLeft, e.fb, http.StatusNotFound, "map[error:not_found]"},
		{"member with an ended membership only", e.mEnded, e.fb, http.StatusNotFound, "map[error:not_found]"},
		{"Tennis for a member in the scope", e.mFB, e.tennis, http.StatusBadRequest, "map[error:invalid fields:map[department_id:unknown]]"},
		{"no such department", e.mFB, "00000000-0000-4000-8000-0000000000ff", http.StatusBadRequest, "map[error:invalid fields:map[department_id:unknown]]"},
	} {
		if r := add(c.member, c.dept); r.status != c.status || fmt.Sprint(r.body) != c.want {
			t.Errorf("%s = %d %v, want %d %s", c.name, r.status, r.body, c.status, c.want)
		}
	}
	if n := e.membershipRows(); n != before {
		t.Fatalf("memberships %d → %d after refused adds", before, n)
	}

	// The Tennis membership of Bodo is out of reach.
	tennisPath := e.membershipPath(e.mBoth) + "/" + e.tennisMembershipOfBoth
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"PATCH", tennisPath, map[string]any{"ended_on": day(5)}},
		{"PATCH", tennisPath, map[string]any{"fee_type_id": feeTennis}},
		{"DELETE", tennisPath, nil},
		{"POST", tennisPath + "/fee-change", map[string]string{"fee_type_id": feeTennis, "on": day(1)}},
		{"POST", tennisPath + "/fee-change", map[string]string{"fee_type_id": feeFB, "on": day(1)}},
		// A membership of another member.
		{"PATCH", e.membershipPath(e.mFB) + "/" + e.fbMembershipOfBoth, map[string]any{"ended_on": day(5)}},
		{"DELETE", e.membershipPath(e.mFB) + "/" + e.fbMembershipOfBoth, nil},
		{"POST", e.membershipPath(e.mFB) + "/" + e.fbMembershipOfBoth + "/fee-change", map[string]string{"fee_type_id": feeFB, "on": day(1)}},
	} {
		if r := lead.do(c.method, c.path, c.body); r.status != http.StatusNotFound || fmt.Sprint(r.body) != "map[error:not_found]" {
			t.Errorf("%s %s %v = %d %v, want 404", c.method, c.path, c.body, r.status, r.body)
		}
	}
	tennisOfBoth := func() map[string]any {
		for _, m := range e.memberships(e.admin, e.mBoth) {
			if m["id"] == e.tennisMembershipOfBoth {
				return m
			}
		}
		return nil
	}
	if m := tennisOfBoth(); m == nil || m["ended_on"] != nil || m["fee_type_id"] != nil {
		t.Fatalf("Tennis membership after refused writes: %v", m)
	}

	// The Fußball membership of Bodo is in reach; no answer names Tennis.
	fbPath := e.membershipPath(e.mBoth) + "/" + e.fbMembershipOfBoth
	noTennis := func(r reply) reply {
		t.Helper()
		if s := fmt.Sprint(r.body); strings.Contains(s, e.tennis) || strings.Contains(s, e.tennisMembershipOfBoth) {
			t.Fatalf("answer names Tennis: %v", r.body)
		}
		return r
	}
	noTennis(lead.want(lead.do("PATCH", fbPath, map[string]any{"fee_type_id": feeFB}), http.StatusOK))
	for _, c := range []struct {
		body any
		want string
	}{
		{map[string]any{"started_on": "2019-01-01"}, "map[started_on:before_joined]"},
		{map[string]any{"fee_type_id": feeTennis}, "map[fee_type_id:unknown]"},
		{map[string]any{"ended_on": "2023-01-01"}, "map[ended_on:before_start]"},
	} {
		if r := noTennis(lead.do("PATCH", fbPath, c.body)); r.status != http.StatusBadRequest || fields(r) != c.want {
			t.Errorf("PATCH %v = %d %v, want %s", c.body, r.status, r.body, c.want)
		}
	}
	succ := noTennis(lead.want(lead.do("POST", fbPath+"/fee-change", map[string]string{"fee_type_id": feeFB2, "on": day(1)}), http.StatusCreated)).str("id")
	lead.want(lead.do("DELETE", e.membershipPath(e.mBoth)+"/"+succ, nil), http.StatusNoContent)
	if m := tennisOfBoth(); m == nil || m["ended_on"] != nil {
		t.Fatalf("Tennis membership after the writes in Fußball: %v", m)
	}
	recs, err := e.c.audit.List(context.Background(), audit.Filter{ActorID: e.leadID, TargetID: e.mBoth, Limit: audit.MaxLimit})
	if err != nil || len(recs) != 3 {
		t.Fatalf("entries of the leader on Bodo = %d, %v", len(recs), err)
	}
}

// Writes in the scope bring no role the leader may not assign: a role
// bound to a rule group over Jugend or over a fee type of Fußball is
// refused with 403 and nothing is written (AC 8).
func TestScopedWritesReachNoRoleThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	lead := e.lead
	feeFB := e.feeType(e.fb, "Aktive")
	feeBoard := e.feeType(e.fb, "Vorstand")
	e.role("vorstand", access.ClubWrite)
	for i, rule := range []map[string]any{{"department_id": e.jugend}, {"department_id": e.fb, "fee_type_id": feeBoard}} {
		g := e.admin.want(e.admin.do("POST", groups.Prefix, map[string]any{"name": fmt.Sprintf("Regel %d", i), "kind": "rule",
			"rule": []map[string]any{rule}}), http.StatusCreated).str("id")
		e.admin.want(e.admin.do("PUT", roles.Prefix+"/vorstand/groups/"+g, nil), http.StatusNoContent)
	}
	_, accountID, mKonrad := e.account("Konrad")
	fbOfKonrad := e.admin.want(e.admin.do("POST", e.membershipPath(mKonrad), map[string]string{"department_id": e.fb, "fee_type_id": feeFB, "started_on": "2024-01-01"}), http.StatusCreated).str("id")
	pastJugend := e.join(mKonrad, e.jugend, "2022-01-01")
	e.admin.want(e.admin.do("PATCH", e.membershipPath(mKonrad)+"/"+pastJugend, map[string]any{"ended_on": "2022-12-31"}), http.StatusOK)
	before := e.membershipRows()

	for _, c := range []struct {
		name, method, path string
		body               any
	}{
		{"add Jugend", "POST", e.membershipPath(mKonrad), map[string]string{"department_id": e.jugend, "started_on": day(10)}},
		{"move the start of Jugend", "PATCH", e.membershipPath(mKonrad) + "/" + pastJugend, map[string]any{"started_on": day(10), "ended_on": nil}},
		{"change to the board fee", "POST", e.membershipPath(mKonrad) + "/" + fbOfKonrad + "/fee-change", map[string]string{"fee_type_id": feeBoard, "on": day(7)}},
		{"board fee by correction", "PATCH", e.membershipPath(mKonrad) + "/" + fbOfKonrad, map[string]any{"fee_type_id": feeBoard}},
	} {
		if r := lead.do(c.method, c.path, c.body); r.status != http.StatusForbidden || fmt.Sprint(r.body) != "map[error:forbidden]" {
			t.Errorf("%s = %d %v, want bare 403", c.name, r.status, r.body)
		}
	}
	if n := e.membershipRows(); n != before {
		t.Fatalf("memberships %d → %d after refused writes", before, n)
	}
	if got := e.rolesOf(accountID); slices.Contains(got, "vorstand") {
		t.Fatalf("Konrad holds %v", got)
	}
	// A change that reaches no bound role goes through.
	lead.want(lead.do("PATCH", e.membershipPath(mKonrad)+"/"+fbOfKonrad, map[string]any{"started_on": "2024-02-01"}), http.StatusOK)
	// The administrator may assign vorstand.
	e.admin.want(e.admin.do("POST", e.membershipPath(mKonrad)+"/"+fbOfKonrad+"/fee-change", map[string]string{"fee_type_id": feeBoard, "on": day(7)}), http.StatusCreated)
}
