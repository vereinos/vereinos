package main

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// groupEnv is a leaveEnv with a department "Fußball", a rule group of it
// to which the role vorstand (club write) is bound, and an account
// verwaltung that may manage members, accounts, departments, groups and
// roles, but cannot assign vorstand.
type groupEnv struct {
	*leaveEnv
	mgr     *browser
	dept    string
	group   string
	logs    *bytes.Buffer
	secrets []string // names and ids that must never appear in a log
}

func newGroupEnv(t *testing.T) *groupEnv {
	t.Helper()
	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	e := &groupEnv{leaveEnv: newLeaveEnv(t), logs: &logs}
	e.role("vorstand", access.ClubWrite)
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite,
		access.AccountsRead, access.AccountsInvite, access.AccountsManage, access.DepartmentsWrite, access.GroupsRead, access.GroupsWrite)
	e.mgr, _, _ = e.account("Vera", "verwaltung")
	e.dept = e.admin.want(e.admin.do("POST", departments.Prefix, map[string]string{"name": "Fußball"}), http.StatusCreated).str("id")
	e.group = e.admin.want(e.admin.do("POST", groups.Prefix, map[string]any{"name": "Vorstand Fußball", "kind": "rule",
		"rule": []map[string]any{{"department_id": e.dept}}}), http.StatusCreated).str("id")
	e.admin.want(e.admin.do("PUT", roles.Prefix+"/vorstand/groups/"+e.group, nil), http.StatusNoContent)
	e.secrets = []string{"Fußball", "Vorstand Fußball", e.dept, e.group}
	return e
}

// member creates a member without account and returns its id.
func (e *groupEnv) member(name string) string {
	e.t.Helper()
	id := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": name, "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	e.secrets = append(e.secrets, name, id)
	return id
}

func (e *groupEnv) join(b *browser, memberID string) reply {
	e.t.Helper()
	return b.do("POST", strings.Replace(departments.MemberPrefix, "{id}", memberID, 1), map[string]string{"department_id": e.dept, "started_on": day(0)})
}

// forbidden checks the bare refusal of the guards: 403 without rights.
func (e *groupEnv) forbidden(r reply) {
	e.t.Helper()
	if r.status != http.StatusForbidden || fmt.Sprint(r.body) != "map[error:forbidden]" {
		e.t.Fatalf("got %d %v, want 403 {error: forbidden}", r.status, r.body)
	}
}

func (e *groupEnv) inviteLink(b *browser, memberID string) reply {
	e.t.Helper()
	return b.do("POST", auth.AccountsPrefix+"/invites", map[string]string{"member_id": memberID})
}

func (e *groupEnv) redeem(link, name string) reply {
	e.t.Helper()
	token := strings.TrimPrefix(link, config.Defaults().PublicURL+auth.InvitePath+"#")
	b := newBrowser(e.t, e.h)
	e.n++
	b.addr = 20 * e.n
	return b.ceremony("invite", map[string]string{"token": token, "display_name": name})
}

func (e *groupEnv) noSecretsLogged() {
	e.t.Helper()
	for _, s := range e.secrets {
		if strings.Contains(e.logs.String(), s) {
			e.t.Fatalf("log names %q:\n%s", s, e.logs)
		}
	}
}

// The ways of section 6 through the real handler and the real services:
// whoever may not assign vorstand cannot hand it out by data; the refusal
// is a bare 403 and nothing is written or logged (AC 3, 5, 7, 9, 11).
func TestRoleGroupsThroughHandler(t *testing.T) {
	ctx := context.Background()
	e := newGroupEnv(t)
	xaver, xID, xMember := e.account("Xaver")
	e.secrets = append(e.secrets, "Xaver", xMember)

	r := e.admin.want(e.admin.do("GET", groups.Prefix+"/"+e.group, nil), http.StatusOK)
	if fmt.Sprint(r.body["role_ids"]) != "[vorstand]" {
		t.Fatalf("group = %v", r.body)
	}

	// Way 1: the membership that would give Xaver vorstand.
	e.forbidden(e.join(e.mgr, xMember))
	if ms, _ := e.c.departments.Memberships(ctx, xMember); len(ms) != 0 {
		t.Fatalf("refused membership stored: %v", ms)
	}
	xaver.want(xaver.do("GET", "/api/v1/me/rights", nil), http.StatusOK)
	if ok, _ := e.c.roles.HasRight(ctx, xID, access.ClubWrite); ok {
		t.Fatal("club write before the membership")
	}
	e.admin.want(e.join(e.admin, xMember), http.StatusCreated)

	// Read paths: me/rights, roles?principal=, the access report.
	me := xaver.want(xaver.do("GET", "/api/v1/me/rights", nil), http.StatusOK)
	if fmt.Sprint(me.body["rights"]) != "[core.club.write]" || fmt.Sprint(me.body["roles"]) != "[map[id:vorstand origins:[group:"+e.group+"]]]" {
		t.Fatalf("me rights = %v", me.body)
	}
	of := e.admin.want(e.admin.do("GET", roles.Prefix+"?principal="+xID, nil), http.StatusOK)
	if list, _ := of.body["roles"].([]any); len(list) != 1 || fmt.Sprint(list[0].(map[string]any)["origins"]) != "[group:"+e.group+"]" {
		t.Fatalf("roles of xaver = %v", of.body)
	}
	data, err := exportDirectory{a: e.c.auth, m: e.c.members, r: e.c.roles}.CoreData(ctx, dataexport.Person{AccountID: xID, MemberID: xMember})
	if err != nil {
		t.Fatal(err)
	}
	if want := []dataexport.Role{{ID: "vorstand", Name: "vorstand", Origins: []string{"group:" + e.group}}}; fmt.Sprint(data.Roles) != fmt.Sprint(want) {
		t.Fatalf("access report roles = %+v", data.Roles)
	}

	// Way 3: recording the leaving ends vorstand on that day.
	e.forbidden(e.leave(e.mgr, xMember, day(5)))
	if got := e.leftOn(xMember); got != "" {
		t.Fatalf("left_on after a refused leaving = %q", got)
	}
	// A change of the joining date changes nothing reached.
	e.mgr.want(e.mgr.do("PATCH", members.Prefix+"/"+xMember, map[string]string{"joined_on": "2019-06-01"}), http.StatusOK)

	// Way 6: unlocking, deleting and inviting again.
	e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+xID+"/lock", nil), http.StatusOK)
	if ok, _ := e.c.roles.HasRight(ctx, xID, access.ClubWrite); ok {
		t.Fatal("a locked account holds a role through a group")
	}
	e.forbidden(e.mgr.do("POST", auth.AccountsPrefix+"/"+xID+"/unlock", nil))
	if !e.accountLocked(xID) {
		t.Fatal("a refused unlock unlocked")
	}
	e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+xID+"/unlock", nil), http.StatusOK)
	// Deleting the account takes vorstand away: only who may manage it.
	e.forbidden(e.mgr.do("DELETE", auth.AccountsPrefix+"/"+xID, nil))
	e.admin.want(e.admin.do("DELETE", auth.AccountsPrefix+"/"+xID, nil), http.StatusNoContent)
	e.forbidden(e.inviteLink(e.mgr, xMember))
	link := e.admin.want(e.inviteLink(e.admin, xMember), http.StatusCreated).str("link")
	e.redeem(link, "Xaver")

	// Groups change between inviting and redeeming: no account.
	zMember := e.member("Zora")
	link = e.mgr.want(e.inviteLink(e.mgr, zMember), http.StatusCreated).str("link")
	e.admin.want(e.join(e.admin, zMember), http.StatusCreated)
	accountsBefore := len(accountsOf(t, e.admin))
	r = e.redeem(link, "Zora")
	if r.status != http.StatusConflict || r.str("error") != "invite_rights_changed" {
		t.Fatalf("redeem = %d %v", r.status, r.body)
	}
	if n := len(accountsOf(t, e.admin)); n != accountsBefore {
		t.Fatalf("accounts %d → %d after a refused redeem", accountsBefore, n)
	}

	// Way 5: a manual group with vorstand; Vera may not add to it.
	manual := e.admin.want(e.admin.do("POST", groups.Prefix, map[string]any{"name": "Kasse", "kind": "manual"}), http.StatusCreated).str("id")
	e.admin.want(e.admin.do("PUT", roles.Prefix+"/vorstand/groups/"+manual, nil), http.StatusNoContent)
	_, _, wMember := e.account("Wilma")
	e.secrets = append(e.secrets, "Wilma", wMember, "Kasse")
	e.forbidden(e.mgr.do("POST", groups.Prefix+"/"+manual+"/members", map[string]string{"member_id": wMember}))
	e.forbidden(e.mgr.do("DELETE", groups.Prefix+"/"+manual, nil))
	// Way 2: moving a department below Fußball.
	tennis := e.admin.want(e.admin.do("POST", departments.Prefix, map[string]string{"name": "Tennis"}), http.StatusCreated).str("id")
	e.forbidden(e.mgr.do("PATCH", departments.Prefix+"/"+tennis, map[string]string{"parent_id": e.dept}))
	// Way 7: Vera cannot widen vorstand, nor bind or unbind it.
	e.forbidden(e.mgr.do("PUT", roles.Prefix+"/vorstand/rights", map[string]any{"rights": []string{"core.club.write", "core.members.read"}}))
	e.forbidden(e.mgr.do("PUT", roles.Prefix+"/vorstand/groups/"+manual, nil))
	e.forbidden(e.mgr.do("DELETE", roles.Prefix+"/vorstand/groups/"+manual, nil))

	recs, err := e.c.audit.List(ctx, audit.Filter{Action: roles.ActionGroupBind, Limit: audit.MaxLimit})
	if err != nil || len(recs) != 2 {
		t.Fatalf("role.group_bind entries = %d (%v)", len(recs), err)
	}
	e.noSecretsLogged()
}

func (e *groupEnv) accountLocked(id string) bool {
	e.t.Helper()
	return !e.active(id)
}

// An invitation whose inviting account is gone gives no group role: it
// is refused once the member reaches one (AC 9).
func TestInviteWithoutInviterAndGroupRole(t *testing.T) {
	e := newGroupEnv(t)
	m := e.member("Paul")
	link := e.admin.want(e.inviteLink(e.admin, m), http.StatusCreated).str("link")
	if _, err := e.c.st.DB().Exec(`UPDATE invitations SET invited_by = NULL WHERE member_id = ?`, m); err != nil {
		t.Fatal(err)
	}
	e.admin.want(e.join(e.admin, m), http.StatusCreated)
	if r := e.redeem(link, "Paul"); r.status != http.StatusConflict || r.str("error") != "invite_rights_changed" {
		t.Fatalf("redeem = %d %v", r.status, r.body)
	}
	// Without a group role it works as before.
	q := e.member("Quinn")
	link = e.admin.want(e.inviteLink(e.admin, q), http.StatusCreated).str("link")
	if _, err := e.c.st.DB().Exec(`UPDATE invitations SET invited_by = NULL WHERE member_id = ?`, q); err != nil {
		t.Fatal(err)
	}
	if r := e.redeem(link, "Quinn"); r.status != http.StatusOK {
		t.Fatalf("redeem without group roles = %d %v", r.status, r.body)
	}
}

// Taking back a leaving that would bring vorstand needs the right to
// assign it; a group role holds up to the day before the leaving (AC 7).
func TestLeaveAndGroupRoles(t *testing.T) {
	ctx := context.Background()
	e := newGroupEnv(t)
	_, id, member := e.account("Lena")
	e.admin.want(e.join(e.admin, member), http.StatusCreated)
	e.admin.want(e.leave(e.admin, member, day(3)), http.StatusOK)
	if ok, _ := e.c.roles.HasRight(ctx, id, access.ClubWrite); !ok {
		t.Fatal("the group role ended before the leaving day")
	}
	e.forbidden(e.mgr.do("DELETE", members.Prefix+"/"+member+"/leave", nil))
	e.forbidden(e.leave(e.mgr, member, day(10)))
	if got := e.leftOn(member); got != day(3) {
		t.Fatalf("left_on = %q after refused changes", got)
	}
	e.admin.want(e.admin.do("DELETE", members.Prefix+"/"+member+"/leave", nil), http.StatusOK)
}

// The race of way 3: a leaving date is recorded, moved or taken back while
// a membership that brings vorstand is written. Roles through groups end
// on the leaving day, so whoever changes the date must be able to manage
// them. In either order the step of verwaltung is refused; when the
// membership commits between the leave guard and the transaction of the
// leaving, the check in that transaction sees it and refuses as well
// (AC 7). A membership from the leaving day on cannot be written at all
// (after_left), so it cannot hide behind the old date.
func TestLeaveRaceWithMembership(t *testing.T) {
	ctx := context.Background()
	e := newGroupEnv(t)
	root := audit.Actor{Type: audit.ActorUser, ID: e.adminID}
	path := func(member string) string { return strings.Replace(departments.MemberPrefix, "{id}", member, 1) }
	joinOn := func(b *browser, member, on string) reply {
		return b.do("POST", path(member), map[string]string{"department_id": e.dept, "started_on": on})
	}
	memberships := func(member string) int {
		ms, err := departments.MembershipsIn(ctx, e.c.st.DB(), member)
		if err != nil {
			t.Fatal(err)
		}
		return len(ms)
	}
	leaving := func(name string) string {
		_, _, member := e.account(name)
		e.secrets = append(e.secrets, name, member)
		e.admin.want(e.leave(e.admin, member, day(10)), http.StatusOK)
		return member
	}
	cancel := func(member string) reply { return e.mgr.do("DELETE", members.Prefix+"/"+member+"/leave", nil) }
	later := func(member string) reply { return e.leave(e.mgr, member, day(30)) }
	earlier := func(member string) reply { return e.leave(e.mgr, member, day(5)) }

	// The membership first, then the leaving date.
	a := leaving("Anton")
	if r := joinOn(e.mgr, a, day(10)); r.status != http.StatusBadRequest {
		t.Fatalf("membership from the leaving day = %d %v, want 400", r.status, r.body)
	}
	e.admin.want(joinOn(e.admin, a, day(5)), http.StatusCreated)
	for _, change := range []func(string) reply{cancel, later, earlier} {
		e.forbidden(change(a))
	}
	if got := e.leftOn(a); got != day(10) {
		t.Fatalf("left_on = %q after refused changes", got)
	}

	// The leaving date first, then the membership.
	b := leaving("Berta")
	e.mgr.want(cancel(b), http.StatusOK)
	e.forbidden(joinOn(e.mgr, b, day(5)))
	if n := memberships(b); n != 0 {
		t.Fatalf("%d memberships after a refused join", n)
	}

	// The membership commits between the leave guard and the transaction.
	guard := leaveGuard(e.c.auth, e.c.roles)
	var between string
	e.c.members.SetLeaveGuard(func(ctx context.Context, by audit.Actor, member, leftOn string) error {
		if err := guard(ctx, by, member, leftOn); err != nil {
			return err
		}
		if member == between {
			between = ""
			if _, err := e.c.departments.Add(ctx, root, access.Scope{All: true}, member, departments.NewMembership{DepartmentID: e.dept, StartedOn: day(5)}); err != nil {
				t.Errorf("membership between guard and leaving: %v", err)
			}
		}
		return nil
	})
	for _, tc := range []struct {
		name   string
		change func(string) reply
	}{
		{"Carla", cancel},
		{"Dora", later},
		{"Emil", earlier},
	} {
		member := leaving(tc.name)
		between = member
		e.forbidden(tc.change(member))
		if between != "" {
			t.Fatalf("%s: the membership was not written in between", tc.name)
		}
		if got, n := e.leftOn(member), memberships(member); got != day(10) || n != 1 {
			t.Fatalf("%s: left_on = %q, %d memberships; want %q and the membership", tc.name, got, n, day(10))
		}
	}
	e.noSecretsLogged()
}

// The module learns the rights of roles through groups in the ID token
// and UserInfo (AC 3).
func TestOIDCRightsThroughGroup(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := oidc.SetClient(ctx, st, log, cliActor, imkereiManifest(), []string{wiredRedirect}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	_, h, code := newWiredCore(t, st)
	admin := newBrowser(t, h)
	admin.setup(code)
	admin.want(admin.do("POST", roles.Prefix, map[string]any{"id": "imker", "name": "Imker", "rights": []string{"imkerei.staende.lesen"}}), http.StatusCreated)
	group := admin.want(admin.do("POST", groups.Prefix, map[string]any{"name": "Imker", "kind": "manual"}), http.StatusCreated).str("id")
	admin.want(admin.do("PUT", roles.Prefix+"/imker/groups/"+group, nil), http.StatusNoContent)
	klaus, _, member := invited(t, h, admin, "Klaus")
	if claims := signInModule(t, h, klaus, secret); fmt.Sprint(claims["vos_rights"]) != "[]" {
		t.Fatalf("rights before the group = %v", claims["vos_rights"])
	}
	admin.want(admin.do("POST", groups.Prefix+"/"+group+"/members", map[string]string{"member_id": member}), http.StatusNoContent)
	userinfo, idToken := signInModuleTokens(t, h, klaus, secret, wiredRedirect)
	for where, claims := range map[string]map[string]any{"userinfo": userinfo, "id_token": idToken} {
		if got := fmt.Sprint(claims["vos_rights"]); got != "[imkerei.staende.lesen]" {
			t.Fatalf("%s rights = %s", where, got)
		}
		if _, ok := claims["groups"]; ok || slices.ContainsFunc(mapKeys(claims), func(k string) bool { return strings.Contains(k, "origin") }) {
			t.Fatalf("%s names groups or origins: %v", where, claims)
		}
	}
}

func mapKeys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	return out
}
