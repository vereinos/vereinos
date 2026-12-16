package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
)

// groupCheck stands in for rolereach.Checker.CheckMember: it records each
// call as "<actor id> <member>" and refuses for the members in refuse.
type groupCheck struct {
	calls  []string
	refuse map[string]bool
}

func (g *groupCheck) check(_ context.Context, tx *sql.Tx, by audit.Actor, memberID string) error {
	if tx == nil {
		return errors.New("group check outside a transaction")
	}
	g.calls = append(g.calls, by.ID+" "+memberID)
	if g.refuse[memberID] {
		return access.ErrForbidden
	}
	return nil
}

// Creating an invitation checks the roles the member reaches through
// groups against the inviting session, refuses with the bare 403 and
// stores who invited (AC 9).
func TestInviteChecksGroupRoles(t *testing.T) {
	e := newInvEnv(t)
	g := &groupCheck{refuse: map[string]bool{memberB: true}}
	e.svc.SetGroupRoleCheck(g.check)

	_, _ = e.invite(memberA)
	r := e.accounts("POST", "/invites", map[string]string{"member_id": memberB}, e.admin)
	if r.Code != http.StatusForbidden || fmt.Sprint(r.body) != "map[error:forbidden]" {
		t.Fatalf("invite of a member with roles the session may not assign = %d %v", r.Code, r.body)
	}
	if want := []string{e.id + " " + memberA, e.id + " " + memberB}; !slices.Equal(g.calls, want) {
		t.Fatalf("checks = %v, want %v", g.calls, want)
	}
	var invitedBy sql.NullString
	if err := e.st.DB().QueryRow(`SELECT invited_by FROM invitations WHERE member_id = ?`, memberA).Scan(&invitedBy); err != nil || invitedBy.String != e.id {
		t.Fatalf("invited_by = %v (%v), want %s", invitedBy, err, e.id)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM invitations WHERE member_id = ?`, memberB).Scan(&n); err != nil || n != 0 {
		t.Fatalf("a refused invitation was stored: %d %v", n, err)
	}
	if got := e.entries("invite."); len(got) != 1 {
		t.Fatalf("invite entries = %v", got)
	}
}

// Redeeming checks again, against the inviting account: when groups
// changed in between or that account is gone, it fails with
// invite_rights_changed and creates no account; without roles reached
// nothing changes (AC 9).
func TestInviteFinishChecksGroupRolesAgain(t *testing.T) {
	for _, tc := range []struct {
		name      string
		change    func(e *invEnv, g *groupCheck)
		status    int
		code      string
		wantCheck string // actor id the check got
	}{
		{"groups unchanged", func(*invEnv, *groupCheck) {}, http.StatusOK, "", "admin"},
		{"groups changed", func(_ *invEnv, g *groupCheck) { g.refuse[memberA] = true }, http.StatusConflict, "invite_rights_changed", "admin"},
		{"inviting account gone, roles reached", func(e *invEnv, g *groupCheck) {
			e.exec(`UPDATE invitations SET invited_by = NULL`)
			g.refuse[memberA] = true
		}, http.StatusConflict, "invite_rights_changed", ""},
		{"inviting account gone, no roles reached", func(e *invEnv, _ *groupCheck) {
			e.exec(`UPDATE invitations SET invited_by = NULL`)
		}, http.StatusOK, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newInvEnv(t)
			g := &groupCheck{refuse: map[string]bool{}}
			e.svc.SetGroupRoleCheck(g.check)
			_, token := e.invite(memberA)
			begin := e.inviteBegin(token, "Kasse")
			wantStatus(t, begin, http.StatusOK, "")
			tc.change(e, g)
			g.calls = nil
			r := e.ceremonyWith(authtest.New(e.origin), "/invite/finish", begin, true, nil)
			wantStatus(t, r, tc.status, tc.code)
			want := tc.wantCheck
			if want == "admin" {
				want = e.id
			}
			if !slices.Equal(g.calls, []string{want + " " + memberA}) {
				t.Fatalf("checks = %v, want by %q", g.calls, want)
			}
			accounts, invitations := e.count("accounts"), e.count("invitations")
			if tc.status != http.StatusOK && (accounts != 1 || invitations != 1 || len(e.entries("account.")) != 0) {
				t.Fatalf("refused: accounts %d, invitations %d, entries %v", accounts, invitations, e.entries("account."))
			}
			if tc.status == http.StatusOK && (accounts != 2 || invitations != 0) {
				t.Fatalf("redeemed: accounts %d, invitations %d", accounts, invitations)
			}
		})
	}
}

// Unlocking checks the roles of the member's groups against the actor; a
// refusal leaves the account locked (AC 9).
func TestUnlockChecksGroupRoles(t *testing.T) {
	e := newLockEnv(t)
	g := &groupCheck{refuse: map[string]bool{memberA: true}}
	e.svc.SetGroupRoleCheck(g.check)
	e.addAccount(accK, memberA)
	e.addAccount(accL, "")
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
	wantStatus(t, e.accounts("POST", "/"+accL+"/lock", nil, e.admin), http.StatusOK, "")

	r := e.accounts("POST", "/"+accK+"/unlock", map[string]any{}, e.admin)
	if r.Code != http.StatusForbidden || fmt.Sprint(r.body) != "map[error:forbidden]" {
		t.Fatalf("unlock = %d %v", r.Code, r.body)
	}
	if !e.account(accK).Disabled() {
		t.Fatal("a refused unlock unlocked")
	}
	// An account without a member has no group roles: no check.
	wantStatus(t, e.accounts("POST", "/"+accL+"/unlock", map[string]any{}, e.admin), http.StatusOK, "")
	if want := []string{e.id + " " + memberA}; !slices.Equal(g.calls, want) {
		t.Fatalf("checks = %v, want %v", g.calls, want)
	}
	g.refuse[memberA] = false
	wantStatus(t, e.accounts("POST", "/"+accK+"/unlock", map[string]any{}, e.admin), http.StatusOK, "")
	if e.account(accK).Disabled() {
		t.Fatal("still locked")
	}
}

// Binding an account to a member checks the member's group roles against
// the actor in the transaction of the caller (AC 9).
func TestLinkMemberChecksGroupRoles(t *testing.T) {
	e := newLockEnv(t)
	g := &groupCheck{refuse: map[string]bool{memberB: true}}
	e.svc.SetGroupRoleCheck(g.check)
	e.addAccount(accK, "")
	by := audit.Actor{Type: audit.ActorUser, ID: accK}
	link := func(member string) error {
		return e.st.Tx(context.Background(), func(tx *sql.Tx) error { return e.svc.LinkMemberTx(context.Background(), tx, by, accK, member) })
	}
	if err := link(memberB); !errors.Is(err, access.ErrForbidden) {
		t.Fatalf("link to a member with roles = %v", err)
	}
	if e.account(accK).MemberID != "" {
		t.Fatal("a refused link was stored")
	}
	if err := link(memberA); err != nil {
		t.Fatalf("link = %v", err)
	}
	if want := []string{accK + " " + memberB, accK + " " + memberA}; !slices.Equal(g.calls, want) {
		t.Fatalf("checks = %v, want %v", g.calls, want)
	}
}

// Redeeming over an external provider checks the same as with a passkey:
// a member who reaches roles the inviting account may not assign (here:
// an invitation without inviting account) gets no account.
func TestExternalInviteChecksGroupRoles(t *testing.T) {
	x := newExtEnv(t)
	g := &groupCheck{refuse: map[string]bool{}}
	x.svc.SetGroupRoleCheck(g.check)
	const member = "00000000-0000-4000-8000-000000000001"
	x.addMember(member, "")
	g.refuse[member] = true
	accounts := x.count("accounts")
	r := x.external("sub-new", map[string]any{"purpose": "invite", "invite_token": x.inviteToken(member), "display_name": "Erika M."})
	if location(r) != "/anmelden?fehler=invite_rights_changed" || x.session(r) != nil || x.count("accounts") != accounts || x.count("invitations") != 1 {
		t.Fatalf("Location %q, accounts %d, invitations %d", location(r), x.count("accounts"), x.count("invitations"))
	}
	if !slices.Equal(g.calls, []string{" " + member}) {
		t.Fatalf("checks = %v, want the actor without id", g.calls)
	}
	g.refuse[member] = false
	if r := x.external("sub-new", map[string]any{"purpose": "invite", "invite_token": x.inviteToken2(member), "display_name": "Erika M."}); location(r) != "/" {
		t.Fatalf("without roles reached: Location %q", location(r))
	}
}

// inviteToken2 replaces the open invitation of member with a new one and
// returns its token.
func (x *extEnv) inviteToken2(member string) string {
	x.t.Helper()
	x.exec(`DELETE FROM invitations WHERE member_id = ?`, member)
	return x.inviteToken(member)
}
