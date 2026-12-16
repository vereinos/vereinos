package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/members"
)

// Part 4-iv: what the interface learns for the department leader Lena
// (core.members.read and write for Fußball with Jugend).

// editable is the field editable of GET /members/{id} for b: "true",
// "false" or "absent".
func editable(t *testing.T, b *browser, id string) string {
	t.Helper()
	r := b.want(b.do("GET", members.Prefix+"/"+id, nil), http.StatusOK)
	switch v, ok := r.body["editable"]; {
	case !ok:
		return "absent"
	case v == true:
		return "true"
	case v == false:
		return "false"
	default:
		t.Fatalf("editable = %v", v)
		return ""
	}
}

// GET /members/{id} tells the leader whether it may change the member,
// with the check of the writes, and nobody else (AC 1).
func TestScopedEditableThroughHandler(t *testing.T) {
	e := newScopeEnv(t)
	withTennisEnded := e.member("Edi", e.fb, "2024-01-01")
	tennis := e.join(withTennisEnded, e.tennis, "2024-01-01")
	e.admin.want(e.admin.do("PATCH", e.membershipPath(withTennisEnded)+"/"+tennis, map[string]any{"ended_on": day(-1)}), http.StatusOK)
	_, _, withAccount := e.account("Anke")
	e.join(withAccount, e.fb, "2024-01-01")

	for _, c := range []struct {
		name, id, want string
	}{
		{"only in Fußball", e.mFB, "true"},
		{"in Jugend", e.mJugend, "true"},
		{"ended membership in Tennis", withTennisEnded, "false"},
		{"in Fußball and Tennis", e.mBoth, "false"},
		{"with an account", withAccount, "false"},
	} {
		if got := editable(t, e.lead, c.id); got != c.want {
			t.Errorf("%s: editable %s, want %s", c.name, got, c.want)
		}
		if got := editable(t, e.admin, c.id); got != "absent" {
			t.Errorf("%s: club-wide editable %s, want absent", c.name, got)
		}
	}
	// The answer matches the write.
	e.lead.want(e.lead.do("PATCH", members.Prefix+"/"+e.mFB, map[string]string{"given_name": "Fred"}), http.StatusOK)
	e.lead.want(e.lead.do("PATCH", members.Prefix+"/"+withTennisEnded, map[string]string{"given_name": "Ed"}), http.StatusForbidden)

	e.role("lesen", access.MembersRead)
	reader, readerID, _ := e.account("Rita")
	e.admin.want(e.admin.do("PUT", e.scopedPath("lesen", readerID, e.fb), nil), http.StatusNoContent)
	if got := editable(t, reader, e.mFB); got != "absent" {
		t.Errorf("read only with a scope: editable %s, want absent", got)
	}
}

// Writes with a scope carry scope=department in the audit log, and the
// advance query of an invitation mail tells whether such a write set the
// address last (AC 2).
func TestScopedAddressFromScopeThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newScopeEnv(t)
	e.admin.want(e.admin.do("PUT", members.Prefix+"/fields", map[string]any{"fields": []string{"email", "phone"}}), http.StatusOK)
	scopeOf := func(action, id string) string {
		t.Helper()
		recs, err := e.c.audit.List(ctx, audit.Filter{Action: action, TargetID: id, Limit: 1})
		if err != nil || len(recs) != 1 {
			t.Fatalf("%s of %s: %v %v", action, id, recs, err)
		}
		return recs[0].Details[members.DetailScope]
	}
	fromScope := func(id string) bool {
		t.Helper()
		r := e.admin.want(e.admin.do("GET", auth.AccountsPrefix+"/invites/mail?member_id="+id, nil), http.StatusOK)
		v, ok := r.body["address_from_scope"].(bool)
		if !ok {
			t.Fatalf("address_from_scope missing: %v", r.body)
		}
		return v
	}
	patch := func(b *browser, id string, body map[string]string) {
		t.Helper()
		b.want(b.do("PATCH", members.Prefix+"/"+id, body), http.StatusOK)
	}

	id := e.lead.want(e.lead.do("POST", members.Prefix, map[string]string{"given_name": "Neu", "family_name": "X",
		"joined_on": "2024-03-01", "department_id": e.fb, "email": "neu.test@example.net"}), http.StatusCreated).str("id")
	if got := scopeOf(members.ActionCreate, id); got != members.ScopeDepartment {
		t.Fatalf("create by the leader: scope %q", got)
	}
	if !fromScope(id) {
		t.Fatal("address set by the leader on create: want true")
	}
	patch(e.lead, id, map[string]string{"phone": "0123"})
	if got := scopeOf(members.ActionUpdate, id); got != members.ScopeDepartment {
		t.Fatalf("update by the leader: scope %q", got)
	}
	if !fromScope(id) {
		t.Fatal("leader changed only the phone: want still true")
	}
	patch(e.admin, id, map[string]string{"email": "neu2.test@example.net"})
	if got := scopeOf(members.ActionUpdate, id); got != "" {
		t.Fatalf("club-wide update: scope %q", got)
	}
	if fromScope(id) {
		t.Fatal("admin set the address last: want false")
	}
	patch(e.lead, id, map[string]string{"given_name": "Neo"})
	if fromScope(id) {
		t.Fatal("leader changed only the name: want still false")
	}
	patch(e.lead, id, map[string]string{"email": "neu3.test@example.net"})
	if !fromScope(id) {
		t.Fatal("leader set the address last: want true")
	}

	club := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": "Vereins", "family_name": "X",
		"joined_on": "2024-03-01", "email": "verein.test@example.net"}), http.StatusCreated).str("id")
	if got := scopeOf(members.ActionCreate, club); got != "" {
		t.Fatalf("club-wide create: scope %q", got)
	}
	if fromScope(club) || fromScope(e.mFB) {
		t.Fatal("club-wide address or none: want false")
	}
}
