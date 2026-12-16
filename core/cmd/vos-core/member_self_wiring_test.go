package main

import (
	"context"
	"net/http"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/members"
)

// The first person after the setup has an account but no member: POST
// /api/v1/members/self creates the member and binds the account in one
// transaction, and /api/v1/auth/status then says so.
func TestCreateSelfBindsTheSetupAccount(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	status := func() map[string]any {
		r := e.admin.want(e.admin.do("GET", auth.Prefix+"/status", nil), http.StatusOK)
		acc, _ := r.body["account"].(map[string]any)
		return acc
	}
	if m, ok := status()["member"].(bool); !ok || m {
		t.Fatalf("status before: member = %v", status()["member"])
	}
	body := map[string]string{"given_name": "Erika", "family_name": "Vorstand", "joined_on": "2020-01-01"}

	// Bad input and a bearer token change nothing.
	r := e.admin.want(e.admin.do("POST", members.Prefix+"/self", map[string]string{"given_name": "Erika", "family_name": "Vorstand", "joined_on": "2020-13-01"}), http.StatusBadRequest)
	if f, _ := r.body["fields"].(map[string]any); f["joined_on"] == nil {
		t.Errorf("invalid date: %v", r.body)
	}
	token := e.admin.cookie.Value
	r = e.admin.want(e.admin.do("POST", members.Prefix+"/self", body, func(req *http.Request) {
		req.Header.Set("Authorization", "Bearer "+token)
	}), http.StatusForbidden)
	if r.str("error") != "session_required" {
		t.Errorf("bearer: %v", r.body)
	}

	memberID := e.admin.want(e.admin.do("POST", members.Prefix+"/self", body), http.StatusCreated).str("id")
	acc, err := e.c.auth.Account(ctx, e.adminID)
	if err != nil {
		t.Fatal(err)
	}
	if acc.MemberID != memberID {
		t.Fatalf("account member = %q, want %q", acc.MemberID, memberID)
	}
	if m, _ := status()["member"].(bool); !m {
		t.Errorf("status after: member = %v", status()["member"])
	}
	for _, action := range []string{members.ActionCreate, "account.member_link"} {
		recs, err := e.c.audit.List(ctx, audit.Filter{Action: action})
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 || recs[0].Actor.ID != e.adminID {
			t.Fatalf("%s: %+v", action, recs)
		}
		if action == "account.member_link" && (recs[0].Target.ID != e.adminID || recs[0].Details["member"] != memberID || len(recs[0].Details) != 1) {
			t.Errorf("member_link = %+v", recs[0])
		}
	}

	// A second call: 409, and the member it began is rolled back.
	r = e.admin.want(e.admin.do("POST", members.Prefix+"/self", body), http.StatusConflict)
	if r.str("error") != "account_has_member" {
		t.Errorf("second: %v", r.body)
	}
	var n int
	if err := e.c.st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM members`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("members = %d, want 1", n)
	}
	if recs, _ := e.c.audit.List(ctx, audit.Filter{Action: members.ActionCreate}); len(recs) != 1 {
		t.Errorf("member.create recorded %d times", len(recs))
	}
}

func TestCreateSelfNeedsMembersWrite(t *testing.T) {
	e := newLeaveEnv(t)
	b, _, _ := e.account("Ohne")
	r := b.want(b.do("POST", members.Prefix+"/self", map[string]string{"given_name": "O", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusForbidden)
	if r.str("error") == "account_has_member" {
		t.Errorf("the right is checked first: %v", r.body)
	}
}
