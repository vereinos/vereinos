package main

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// inviteWithRoles creates a member and invites it as b with roles; it
// returns the answer and the member ID.
func (e *leaveEnv) inviteWithRoles(b *browser, name string, rs ...map[string]string) (reply, string) {
	e.t.Helper()
	memberID := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": name, "family_name": "Neu", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	return b.do("POST", auth.AccountsPrefix+"/invites", map[string]any{"member_id": memberID, "roles": rs}), memberID
}

// redeem accepts the link of an invitation in a new browser and returns
// the answer.
func (e *leaveEnv) redeem(link, name string) reply {
	e.t.Helper()
	b := newBrowser(e.t, e.h)
	e.n++
	b.addr = 20 * e.n
	return b.ceremony("invite", map[string]string{"token": strings.TrimPrefix(link, config.Defaults().PublicURL+auth.InvitePath+"#"), "display_name": name})
}

func accountOf(r reply) string {
	acc, _ := r.body["account"].(map[string]any)
	id, _ := acc["id"].(string)
	return id
}

// With the real roles service: an invitation with roles gives the new
// account exactly these roles on redemption, club-wide and for a
// department, and the audit log names only ids (AC 1, 4).
func TestInviteWithRolesThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	e.role("kasse", access.MembersRead)
	e.role("leitung", access.MembersRead, access.MembersWrite)
	fb := e.admin.want(e.admin.do("POST", departments.Prefix, map[string]any{"name": "Fußball"}), http.StatusCreated).str("id")

	r, memberID := e.inviteWithRoles(e.admin, "Anna", map[string]string{"role": "kasse"}, map[string]string{"role": "leitung", "department": fb})
	e.admin.want(r, http.StatusCreated)
	list := e.admin.want(e.admin.do("GET", auth.AccountsPrefix+"/invites", nil), http.StatusOK)
	if got := fmt.Sprint(list.body["invites"]); !strings.Contains(got, "roles:[map[role:kasse] map[department:"+fb+" role:leitung]]") {
		t.Fatalf("invites = %s", got)
	}
	recs, err := e.c.audit.List(ctx, audit.Filter{Action: "invite.create", Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	if d := recs[0].Details; d["roles"] != "kasse,leitung@"+fb || recs[0].Target.ID != memberID {
		t.Fatalf("invite.create = %+v", recs[0])
	}

	accID := accountOf(e.admin.want(e.redeem(r.str("link"), "Anna"), http.StatusOK))
	if got := e.rolesOf(accID); fmt.Sprint(got) != "[kasse]" {
		t.Fatalf("roles = %v", got)
	}
	scoped, err := e.c.roles.ScopedOfPrincipal(ctx, accID)
	if err != nil || len(scoped) != 1 || scoped[0].RoleID != "leitung" || scoped[0].DepartmentID != fb {
		t.Fatalf("scoped = %v (%v)", scoped, err)
	}
	for _, a := range []string{roles.ActionAssign, roles.ActionScopeAssign} {
		recs, err := e.c.audit.List(ctx, audit.Filter{Action: a, Limit: audit.MaxLimit})
		if err != nil || len(recs) == 0 || recs[0].Details["invite"] != r.str("id") || recs[0].Actor.ID != e.adminID {
			t.Fatalf("%s = %+v (%v)", a, recs, err)
		}
	}
	all, err := e.c.audit.List(ctx, audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range all {
		if strings.Contains(fmt.Sprint(rec.Details), "Anna") {
			t.Fatalf("audit entry names the person: %+v", rec)
		}
	}
}

// A person with core.accounts.invite and core.roles.write gives only
// roles within its own reach, admin never; it needs core.roles.write for
// roles at all; and if it loses the reach before redemption, the link
// creates no account (AC 2, 3).
func TestInviteWithRolesEscalation(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("kasse", access.MembersRead)
	e.role("schatz", access.MembersRead, access.MembersWrite)
	e.role("einlader", access.MembersRead, access.AccountsRead, access.AccountsInvite, access.RolesRead, access.RolesWrite)
	e.role("nurladen", access.MembersRead, access.AccountsRead, access.AccountsInvite)
	kl, klID, _ := e.account("Klaus", "einlader")
	nl, _, _ := e.account("Nora", "nurladen")
	invites := func() int {
		var n int
		if err := e.c.st.DB().QueryRow(`SELECT COUNT(*) FROM invitations`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := invites()

	for _, tc := range []struct {
		name string
		b    *browser
		role string
	}{
		{"admin", kl, roles.AdminRole},
		{"role beyond reach", kl, "schatz"},
		{"without core.roles.write", nl, "kasse"},
	} {
		r, _ := e.inviteWithRoles(tc.b, "Paul", map[string]string{"role": tc.role})
		if r.status != http.StatusForbidden || r.str("error") != "forbidden" {
			t.Fatalf("%s: %d %v", tc.name, r.status, r.body)
		}
	}
	if n := invites(); n != before {
		t.Fatalf("refused invitations stored: %d", n-before)
	}

	r, _ := e.inviteWithRoles(kl, "Paula", map[string]string{"role": "kasse"})
	kl.want(r, http.StatusCreated)
	e.admin.want(e.admin.do("DELETE", roles.Prefix+"/einlader/principals/"+klID, nil), http.StatusNoContent)
	if res := e.redeem(r.str("link"), "Paula"); res.status != http.StatusConflict || res.str("error") != "invite_rights_changed" {
		t.Fatalf("redeem after the reach was lost = %d %v", res.status, res.body)
	}
	if n := invites(); n != before+1 {
		t.Fatalf("invitations = %d, want the refused one kept", n-before)
	}
}

// A role deleted before redemption is left out and recorded; the account
// is created with the other roles (AC 3).
func TestInviteWithDeletedRole(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	e.role("kasse", access.MembersRead)
	e.role("weg", access.MembersRead)
	r, _ := e.inviteWithRoles(e.admin, "Anna", map[string]string{"role": "kasse"}, map[string]string{"role": "weg"})
	e.admin.want(r, http.StatusCreated)
	e.admin.want(e.admin.do("DELETE", roles.Prefix+"/weg", nil), http.StatusNoContent)
	accID := accountOf(e.admin.want(e.redeem(r.str("link"), "Anna"), http.StatusOK))
	if got := e.rolesOf(accID); fmt.Sprint(got) != "[kasse]" {
		t.Fatalf("roles = %v", got)
	}
	recs, err := e.c.audit.List(ctx, audit.Filter{Action: "invite.role_skipped", Limit: audit.MaxLimit})
	if err != nil || len(recs) != 1 || recs[0].Details["role"] != "weg" || recs[0].Details["reason"] != roles.SkipRoleDeleted {
		t.Fatalf("skipped = %+v (%v)", recs, err)
	}
}
