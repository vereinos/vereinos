package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/config"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/store/storetest"
)

// leaveEnv is a wired core with the setup account (admin, no member) and
// helpers for the leave guard tests.
type leaveEnv struct {
	t       *testing.T
	c       *core
	h       http.Handler
	admin   *browser
	adminID string
	n       int // accounts invited so far
}

func newLeaveEnv(t *testing.T) *leaveEnv {
	t.Helper()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	id := admin.setup(code)
	return &leaveEnv{t: t, c: c, h: h, admin: admin, adminID: id}
}

// role creates a role with the rights.
func (e *leaveEnv) role(id string, rights ...access.Right) {
	e.t.Helper()
	rs := make([]string, len(rights))
	for i, r := range rights {
		rs[i] = string(r)
	}
	e.admin.want(e.admin.do("POST", roles.Prefix, map[string]any{"id": id, "name": id, "rights": rs}), http.StatusCreated)
}

// account invites a new member and gives its account the roles. It
// returns the browser of the account, the account ID and the member ID.
func (e *leaveEnv) account(name string, roleIDs ...string) (*browser, string, string) {
	e.t.Helper()
	memberID := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": name, "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	link := e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/invites", map[string]string{"member_id": memberID}), http.StatusCreated).str("link")
	b := newBrowser(e.t, e.h)
	// Each account signs up from its own addresses, so the sign-in rate
	// limit per address stays out of the way.
	e.n++
	b.addr = 20 * e.n
	r := b.want(b.ceremony("invite", map[string]string{"token": strings.TrimPrefix(link, config.Defaults().PublicURL+auth.InvitePath+"#"), "display_name": name}), http.StatusOK)
	acc, _ := r.body["account"].(map[string]any)
	accID, _ := acc["id"].(string)
	for _, r := range roleIDs {
		e.admin.want(e.admin.do("PUT", roles.Prefix+"/"+r+"/principals/"+accID, nil), http.StatusNoContent)
	}
	return b, accID, memberID
}

func (e *leaveEnv) leave(b *browser, memberID, on string) reply {
	e.t.Helper()
	return b.do("POST", members.Prefix+"/"+memberID+"/leave", map[string]string{"left_on": on})
}

func (e *leaveEnv) leftOn(memberID string) string {
	e.t.Helper()
	m, err := e.c.members.Get(context.Background(), memberID)
	if err != nil {
		e.t.Fatal(err)
	}
	return m.LeftOn
}

func (e *leaveEnv) leaveEntries() int {
	e.t.Helper()
	recs, err := e.c.audit.List(context.Background(), audit.Filter{Action: members.ActionLeave, Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	return len(recs)
}

func (e *leaveEnv) rolesOf(accountID string) []string {
	e.t.Helper()
	held, err := e.c.roles.RolesOf(context.Background(), accountID)
	if err != nil {
		e.t.Fatal(err)
	}
	ids := []string{}
	for _, r := range held {
		ids = append(ids, r.ID)
	}
	return ids
}

func (e *leaveEnv) active(accountID string) bool {
	e.t.Helper()
	acc, err := e.c.auth.Account(context.Background(), accountID)
	if err != nil {
		e.t.Fatal(err)
	}
	return !acc.Disabled()
}

func day(offset int) string { return time.Now().AddDate(0, 0, offset).Format(time.DateOnly) }

// Someone with only core.members.write cannot lock an admin account by
// recording the leaving of its member, whatever the date (issue #42);
// nor can a non-admin with core.roles.write.
func TestLeaveOfAdminNeedsAdmin(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesWrite)
	mgr, _, _ := e.account("Mara", "mitglieder")
	vera, _, _ := e.account("Vera", "verwaltung")
	anna, annaID, annaMember := e.account("Anna", roles.AdminRole)

	refused := func(b *browser, on, wantLeftOn string) {
		t.Helper()
		before := e.leaveEntries()
		if r := e.leave(b, annaMember, on); r.status != http.StatusForbidden || r.str("error") != "forbidden" || len(r.body) != 1 {
			t.Fatalf("leave on %s = %d %v, want 403 forbidden", on, r.status, r.body)
		}
		if got := e.leftOn(annaMember); got != wantLeftOn {
			t.Fatalf("left_on after the refused leave on %s = %q, want %q", on, got, wantLeftOn)
		}
		if n := e.leaveEntries(); n != before {
			t.Fatalf("member.leave entries %d → %d after a refused leave", before, n)
		}
		if !e.active(annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole}) {
			t.Fatalf("admin account after the refused leave: active %v, roles %v", e.active(annaID), e.rolesOf(annaID))
		}
		anna.want(anna.do("GET", members.Prefix, nil), http.StatusOK)
	}
	for _, on := range []string{day(0), day(30), "2024-01-01"} {
		refused(mgr, on, "")
		refused(vera, on, "")
	}

	// A date set by an admin cannot be replaced either.
	future := day(60)
	e.admin.want(e.leave(e.admin, annaMember, future), http.StatusOK)
	refused(mgr, day(0), future)
	refused(vera, day(90), future)
	if n := e.leaveEntries(); n != 1 {
		t.Fatalf("member.leave entries = %d, want 1", n)
	}
}

// Leaving is allowed where withdrawing the account's roles would be.
func TestLeaveAllowed(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("kasse", access.MembersRead)
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesWrite)
	mgr, _, mgrMember := e.account("Mara", "mitglieder")
	vera, _, _ := e.account("Vera", "verwaltung")
	_, paulID, paulMember := e.account("Paul")
	_, klausID, klausMember := e.account("Klaus", "kasse")
	_, olafID, olafMember := e.account("Olaf", "mitglieder")
	noAccount := e.admin.want(e.admin.do("POST", members.Prefix, map[string]string{"given_name": "Nina", "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")

	for _, tc := range []struct {
		name     string
		by       *browser
		memberID string
		on       string
		locked   string // account locked at once, "" for none
	}{
		{"member without account", mgr, noAccount, day(0), ""},
		{"account without roles", mgr, paulMember, day(0), paulID},
		{"own member", mgr, mgrMember, day(30), ""},
		{"admin", e.admin, olafMember, day(0), olafID},
		{"core.roles.write and every right of the role", vera, klausMember, day(0), klausID},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.leave(tc.by, tc.memberID, tc.on)
			if r.status != http.StatusOK || r.str("left_on") != tc.on {
				t.Fatalf("leave = %d %v", r.status, r.body)
			}
			if tc.locked != "" && (e.active(tc.locked) || len(e.rolesOf(tc.locked)) != 0) {
				t.Fatalf("account after leaving today: active %v, roles %v", e.active(tc.locked), e.rolesOf(tc.locked))
			}
		})
	}
	mgr.want(mgr.do("GET", members.Prefix, nil), http.StatusOK)
}

// Variant A: an admin records the leaving of the last admin account (here
// the own one, through the API, and by an admin principal without an
// account, the only way MayRemove answers ErrLastAdmin to someone else).
// Leaving is stored, the account stays active with admin.
func TestLeaveOfLastAdmin(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	anna, annaID, annaMember := e.account("Anna", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	anna.want(e.leave(anna, annaMember, day(0)), http.StatusOK)
	if !e.active(annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole}) {
		t.Fatalf("last admin account after leaving: active %v, roles %v", e.active(annaID), e.rolesOf(annaID))
	}

	// An assignment to a principal without account, as databases from
	// before migration 0007 may hold.
	legacy := "cccccccc-0000-4000-8000-000000000001"
	for _, q := range []string{
		`DROP TRIGGER role_assignments_need_account`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + legacy + `', 'admin', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := e.c.st.DB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	if err := e.c.roles.MayRemove(ctx, audit.Actor{Type: audit.ActorUser, ID: legacy}, annaID); !errors.Is(err, roles.ErrLastAdmin) {
		t.Fatalf("MayRemove = %v, want ErrLastAdmin", err)
	}
	if _, err := e.c.members.Leave(ctx, audit.Actor{Type: audit.ActorUser, ID: legacy}, annaMember, day(-1)); err != nil {
		t.Fatalf("leave of the last admin by an admin = %v", err)
	}
	if e.leftOn(annaMember) != day(-1) || !e.active(annaID) {
		t.Fatalf("left_on %q, active %v", e.leftOn(annaMember), e.active(annaID))
	}
}

// Leaving makes a lock by the administration final and drops the
// remembered roles: only for someone who may give them back.
func TestLeaveOfLockedAccount(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("kasse", access.MembersRead)
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesWrite)
	mgr, _, _ := e.account("Mara", "mitglieder")
	vera, _, _ := e.account("Vera", "verwaltung")
	_, ottoID, ottoMember := e.account("Otto", roles.AdminRole)
	_, klausID, klausMember := e.account("Klaus", "kasse")
	for _, id := range []string{ottoID, klausID} {
		e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+id+"/lock", nil), http.StatusOK)
	}

	for _, b := range []*browser{mgr, vera} {
		if r := e.leave(b, ottoMember, day(0)); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
			t.Fatalf("leave of a locked admin = %d %v", r.status, r.body)
		}
	}
	mgr.want(e.leave(mgr, klausMember, day(0)), http.StatusForbidden)
	if a := accountsOf(t, e.admin)[ottoID]; e.leftOn(ottoMember) != "" || a["disabled_reason"] != "admin" || fmt.Sprint(a["locked_roles"]) != "[admin]" {
		t.Fatalf("after the refused leave: left_on %q, account %v", e.leftOn(ottoMember), a)
	}
	if a := accountsOf(t, e.admin)[klausID]; fmt.Sprint(a["locked_roles"]) != "[kasse]" {
		t.Fatalf("after the refused leave: account %v", a)
	}

	// Who may manage the remembered roles may record the leaving.
	vera.want(e.leave(vera, klausMember, day(0)), http.StatusOK)
	e.admin.want(e.leave(e.admin, ottoMember, day(0)), http.StatusOK)
	accs := accountsOf(t, e.admin)
	for _, id := range []string{ottoID, klausID} {
		if a := accs[id]; a["disabled_reason"] != "member_left" || fmt.Sprint(a["locked_roles"]) != "[]" {
			t.Fatalf("account after leaving = %v", a)
		}
	}
}

// Variant A regression: two admin accounts leave on the same future day,
// recorded one after the other by an admin. On that day the sweep locks
// one of them and leaves the last admin account active.
func TestTwoAdminsLeaveSameDay(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	anna, annaID, annaMember := e.account("Anna", roles.AdminRole)
	_, bertID, bertMember := e.account("Bert", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	future := day(14)
	anna.want(e.leave(anna, bertMember, future), http.StatusOK)
	anna.want(e.leave(anna, annaMember, future), http.StatusOK)
	if !e.active(annaID) || !e.active(bertID) {
		t.Fatal("an account was locked before its leaving day")
	}

	// The day comes.
	if _, err := e.c.st.DB().Exec(`UPDATE members SET left_on = ? WHERE id IN (?, ?)`, day(0), annaMember, bertMember); err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.auth.LockLeftMembers(ctx); err != nil {
		t.Fatal(err)
	}
	var activeAdmins int
	for _, id := range []string{annaID, bertID} {
		if e.active(id) && slices.Equal(e.rolesOf(id), []string{roles.AdminRole}) {
			activeAdmins++
		}
	}
	if activeAdmins != 1 {
		t.Fatalf("active admin accounts after the sweep = %d, want 1", activeAdmins)
	}
	skipped, err := e.c.audit.List(ctx, audit.Filter{Action: "account.lock_skipped"})
	if err != nil || len(skipped) != 1 || skipped[0].Details["reason"] != "last_admin" {
		t.Fatalf("lock_skipped entries = %+v (%v)", skipped, err)
	}
}

// The leave guard checks the roles an account holds when the date is
// recorded; the sweep on the day withdraws them as the system. So an
// account whose member has a leaving date gets no new role (security
// review, round 1): otherwise someone with core.members.write could have
// an admin account locked by recording a future leaving before it became
// one. Nor does unlocking give remembered roles back.
func TestNoRoleForLeavingMember(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("kasse", access.MembersRead)
	mgr, _, _ := e.account("Mara", "mitglieder")
	_, bertID, bertMember := e.account("Bert")
	_, klausID, klausMember := e.account("Klaus", "kasse")

	// Bert holds no role yet, so Mara may record his leaving.
	mgr.want(e.leave(mgr, bertMember, day(30)), http.StatusOK)
	r := e.admin.do("PUT", roles.Prefix+"/"+roles.AdminRole+"/principals/"+bertID, nil)
	if fields, _ := r.body["fields"].(map[string]any); r.status != http.StatusBadRequest || r.str("error") != "invalid" || fields["principal"] != "member_leaving" {
		t.Fatalf("assign admin to a leaving member = %d %v", r.status, r.body)
	}
	if got := e.rolesOf(bertID); len(got) != 0 {
		t.Fatalf("roles of a leaving member = %v", got)
	}

	// The day comes: Bert is locked, and no admin assignment ends unchecked.
	if _, err := e.c.st.DB().Exec(`UPDATE members SET left_on = ? WHERE id = ?`, day(0), bertMember); err != nil {
		t.Fatal(err)
	}
	if _, err := e.c.auth.LockLeftMembers(ctx); err != nil {
		t.Fatal(err)
	}
	if e.active(bertID) {
		t.Fatal("account of a member who left today is active")
	}
	unassigned, err := e.c.audit.List(ctx, audit.Filter{Action: roles.ActionUnassign, Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	for _, rec := range unassigned {
		if rec.Target.ID == bertID {
			t.Fatalf("a role of the leaving member was withdrawn: %+v", rec)
		}
	}

	// Locked by the administration, then a leaving date: unlocking works,
	// but without the remembered roles.
	e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+klausID+"/lock", nil), http.StatusOK)
	e.admin.want(e.leave(e.admin, klausMember, day(30)), http.StatusOK)
	r = e.admin.do("POST", auth.AccountsPrefix+"/"+klausID+"/unlock", map[string]any{"restore_roles": []string{"kasse"}})
	if fields, _ := r.body["fields"].(map[string]any); r.status != http.StatusBadRequest || fields["restore_roles"] != "member_leaving" {
		t.Fatalf("unlock with roles of a leaving member = %d %v", r.status, r.body)
	}
	if e.active(klausID) || fmt.Sprint(accountsOf(t, e.admin)[klausID]["locked_roles"]) != "[kasse]" {
		t.Fatal("refused unlock changed the account")
	}
	e.admin.want(e.admin.do("POST", auth.AccountsPrefix+"/"+klausID+"/unlock", nil), http.StatusOK)
	if !e.active(klausID) || len(e.rolesOf(klausID)) != 0 {
		t.Fatalf("after unlock without roles: active %v, roles %v", e.active(klausID), e.rolesOf(klausID))
	}
}

func (e *leaveEnv) cancelEntries() int {
	e.t.Helper()
	recs, err := e.c.audit.List(context.Background(), audit.Filter{Action: members.ActionLeaveCancel, Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	return len(recs)
}

// Cancelling a leaving keeps the account's roles from ending, so it runs
// the same guard as recording it. Afterwards the account can get roles
// again. A leaving that has taken effect stays.
func TestCancelLeave(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("kasse", access.MembersRead)
	mgr, _, _ := e.account("Mara", "mitglieder")
	_, annaID, annaMember := e.account("Anna", roles.AdminRole)
	_, paulID, paulMember := e.account("Paul")
	_, klausID, klausMember := e.account("Klaus")
	cancel := func(b *browser, memberID string) reply {
		t.Helper()
		return b.do("DELETE", members.Prefix+"/"+memberID+"/leave", nil)
	}
	assignKasse := func(accountID string) reply {
		t.Helper()
		return e.admin.do("PUT", roles.Prefix+"/kasse/principals/"+accountID, nil)
	}

	future := day(30)
	e.admin.want(e.leave(e.admin, annaMember, future), http.StatusOK)
	if r := assignKasse(annaID); r.status != http.StatusBadRequest {
		t.Fatalf("assign to a leaving member = %d %v", r.status, r.body)
	}

	// Only core.members.read/write: refused, nothing changes.
	if r := cancel(mgr, annaMember); r.status != http.StatusForbidden || r.str("error") != "forbidden" || len(r.body) != 1 {
		t.Fatalf("cancel by a member manager = %d %v, want 403 forbidden", r.status, r.body)
	}
	if got := e.leftOn(annaMember); got != future || e.cancelEntries() != 0 {
		t.Fatalf("after the refused cancel: left_on %q, member.leave_cancel entries %d", got, e.cancelEntries())
	}

	r := e.admin.want(cancel(e.admin, annaMember), http.StatusOK)
	if v, ok := r.body["left_on"]; !ok || v != nil || r.str("status") != "active" {
		t.Fatalf("cancel by the admin = %v, want left_on null", r.body)
	}
	if e.leftOn(annaMember) != "" || e.cancelEntries() != 1 {
		t.Fatalf("after the cancel: left_on %q, member.leave_cancel entries %d", e.leftOn(annaMember), e.cancelEntries())
	}
	e.admin.want(assignKasse(annaID), http.StatusNoContent)
	if !e.active(annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole, "kasse"}) {
		t.Fatalf("account after the cancel: active %v, roles %v", e.active(annaID), e.rolesOf(annaID))
	}

	// An account without roles: core.members.write is enough.
	mgr.want(e.leave(mgr, paulMember, future), http.StatusOK)
	mgr.want(cancel(mgr, paulMember), http.StatusOK)
	if e.leftOn(paulMember) != "" {
		t.Fatalf("left_on after the cancel = %q", e.leftOn(paulMember))
	}
	e.admin.want(assignKasse(paulID), http.StatusNoContent)

	// Leaving today has taken effect: 409, the account stays locked.
	e.admin.want(e.leave(e.admin, klausMember, day(0)), http.StatusOK)
	if r := cancel(e.admin, klausMember); r.status != http.StatusConflict || r.str("error") != "member_left" {
		t.Fatalf("cancel of an effective leaving = %d %v, want 409 member_left", r.status, r.body)
	}
	if e.leftOn(klausMember) != day(0) || e.active(klausID) || e.cancelEntries() != 2 {
		t.Fatalf("after the refused cancel: left_on %q, active %v, entries %d", e.leftOn(klausMember), e.active(klausID), e.cancelEntries())
	}
}
