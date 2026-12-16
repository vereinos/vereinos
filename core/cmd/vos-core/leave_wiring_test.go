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

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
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
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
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

	// Without core.members.write the answer names that right, and comes
	// before the member is read: an admin's member and an unknown one look
	// the same, so nothing tells that the account holds admin.
	e.role("leser", access.MembersRead)
	reader, _, _ := e.account("Lea", "leser")
	for _, id := range []string{annaMember, "00000000-0000-4000-8000-0000000000aa"} {
		r := e.leave(reader, id, day(0))
		rights, _ := r.body["rights"].([]any)
		if r.status != http.StatusForbidden || r.str("error") != "forbidden" || len(r.body) != 2 ||
			len(rights) != 1 || rights[0] != string(access.MembersWrite) {
			t.Fatalf("leave of %s without core.members.write = %d %v, want 403 naming core.members.write", id, r.status, r.body)
		}
	}
	if got := e.leftOn(annaMember); got != "" {
		t.Fatalf("left_on after the leave without the right = %q", got)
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
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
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

// The last effective administrator cannot leave, whatever the date and
// whoever records it: the account itself, another admin (one leaving
// itself, or a principal without account from before migration 0007) and
// the system. Someone without the right still gets 403 first.
func TestLeaveOfLastAdmin(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	mgr, _, _ := e.account("Mara", "mitglieder")
	anna, annaID, annaMember := e.account("Anna", roles.AdminRole)
	bert, _, bertMember := e.account("Bert", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	// Bert leaves later and stays admin until then: Anna is the last
	// effective administrator.
	bert.want(e.leave(bert, bertMember, day(30)), http.StatusOK)
	entries := e.leaveEntries()

	refused := func(by string, err error) {
		t.Helper()
		if !errors.Is(err, members.ErrLastAdmin) {
			t.Fatalf("leave by %s = %v, want ErrLastAdmin", by, err)
		}
		if got := e.leftOn(annaMember); got != "" {
			t.Fatalf("left_on after the refused leave by %s = %q", by, got)
		}
		if n := e.leaveEntries(); n != entries {
			t.Fatalf("member.leave entries %d → %d after a refused leave", entries, n)
		}
		if !e.active(annaID) || !slices.Equal(e.rolesOf(annaID), []string{roles.AdminRole}) {
			t.Fatalf("last admin after the refused leave: active %v, roles %v", e.active(annaID), e.rolesOf(annaID))
		}
	}
	httpRefused := func(b *browser, by, on string) {
		t.Helper()
		r := e.leave(b, annaMember, on)
		if r.status != http.StatusConflict || r.str("error") != "last_admin" || len(r.body) != 1 {
			t.Fatalf("leave on %s by %s = %d %v, want 409 last_admin", on, by, r.status, r.body)
		}
		refused(by, members.ErrLastAdmin)
	}
	for _, on := range []string{day(0), day(30), "2024-01-01"} {
		httpRefused(anna, "the account itself", on)
		httpRefused(bert, "a leaving admin", on)
		_, err := e.c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, annaMember, on)
		refused("the system", err)
		if r := e.leave(mgr, annaMember, on); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
			t.Fatalf("leave by a member manager = %d %v, want 403 first", r.status, r.body)
		}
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
	_, err := e.c.members.Leave(ctx, audit.Actor{Type: audit.ActorUser, ID: legacy}, annaMember, day(-1))
	refused("a principal without account", err)

	// Bert may still cancel his own leaving; then Anna may leave.
	bert.want(bert.do("DELETE", members.Prefix+"/"+bertMember+"/leave", nil), http.StatusOK)
	anna.want(e.leave(anna, annaMember, day(30)), http.StatusOK)
}

// The guard checks before the transaction; the trigger of migration 0036
// catches a change in between and Leave still answers ErrLastAdmin.
func TestLeaveLastAdminInTransaction(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	_, annaID, annaMember := e.account("Anna", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	e.c.members.SetLeaveGuard(func(context.Context, audit.Actor, string, string) error { return nil })
	_, err := e.c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, annaMember, day(0))
	if !errors.Is(err, members.ErrLastAdmin) {
		t.Fatalf("leave without guard = %v, want ErrLastAdmin", err)
	}
	if e.leftOn(annaMember) != "" || e.leaveEntries() != 0 {
		t.Fatal("refused leave changed the member")
	}
}

// Leaving makes a lock by the administration final and drops the
// remembered roles: only for someone who may give them back.
func TestLeaveOfLockedAccount(t *testing.T) {
	e := newLeaveEnv(t)
	e.role("mitglieder", access.MembersRead, access.MembersWrite)
	e.role("kasse", access.MembersRead)
	e.role("verwaltung", access.MembersRead, access.MembersWrite, access.RolesRead, access.RolesWrite)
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

// Every way to take the last effective administrator away is refused,
// and works while a second one is there. Anna and Bert hold admin (the
// setup account does not); each way acts on Bert, as Anna, as Bert
// himself or as the system. With one effective administrator, Anna has
// recorded her own leaving next month first and still acts as admin.
func TestLastEffectiveAdminWays(t *testing.T) {
	sys := audit.Actor{Type: audit.ActorSystem, ID: "test"}
	type env struct {
		*leaveEnv
		anna, bert             *browser
		annaID, bertID, bertMb string
	}
	httpWay := func(by func(env) *browser, method string, path func(env) string) func(env) error {
		return func(v env) error {
			r := by(v).do(method, path(v), nil)
			switch {
			case r.status < 300:
				return nil
			case r.status == http.StatusConflict && r.str("error") == "last_admin":
				return roles.ErrLastAdmin
			default:
				return fmt.Errorf("%d %v", r.status, r.body)
			}
		}
	}
	asAnna := func(v env) *browser { return v.anna }
	asBert := func(v env) *browser { return v.bert }
	for _, tc := range []struct {
		name string
		do   func(env) error
		gone func(env) bool // the change took effect
	}{
		{"leave by an admin", func(v env) error {
			r := v.leave(v.anna, v.bertMb, day(0))
			if r.status == http.StatusConflict && r.str("error") == "last_admin" {
				return roles.ErrLastAdmin
			}
			if r.status != http.StatusOK {
				return fmt.Errorf("%d %v", r.status, r.body)
			}
			return nil
		}, func(v env) bool { return v.leftOn(v.bertMb) != "" }},
		{"leave by the account itself", func(v env) error {
			_, err := v.c.members.Leave(context.Background(), audit.Actor{Type: audit.ActorUser, ID: v.bertID}, v.bertMb, day(7))
			return err
		}, func(v env) bool { return v.leftOn(v.bertMb) != "" }},
		{"leave by the system", func(v env) error {
			_, err := v.c.members.Leave(context.Background(), sys, v.bertMb, "2024-01-01")
			return err
		}, func(v env) bool { return v.leftOn(v.bertMb) != "" }},
		{"withdraw admin", httpWay(asAnna, "DELETE", func(v env) string { return roles.Prefix + "/admin/principals/" + v.bertID }),
			func(v env) bool { return len(v.rolesOf(v.bertID)) == 0 }},
		{"withdraw own admin", httpWay(asBert, "DELETE", func(v env) string { return roles.Prefix + "/admin/principals/" + v.bertID }),
			func(v env) bool { return len(v.rolesOf(v.bertID)) == 0 }},
		{"lock", httpWay(asAnna, "POST", func(v env) string { return auth.AccountsPrefix + "/" + v.bertID + "/lock" }),
			func(v env) bool { return !v.active(v.bertID) }},
		{"delete account", httpWay(asAnna, "DELETE", func(v env) string { return auth.AccountsPrefix + "/" + v.bertID }),
			func(v env) bool { _, err := v.c.auth.Account(context.Background(), v.bertID); return err != nil }},
		{"delete account as the system", func(v env) error {
			return lastAdmin(v.c.auth.DeleteAccountAs(context.Background(), sys, v.bertID, "test"))
		}, func(v env) bool { _, err := v.c.auth.Account(context.Background(), v.bertID); return err != nil }},
		{"erase now (GDPR)", httpWay(asAnna, "POST", func(v env) string { return members.Prefix + "/" + v.bertMb + "/erase" }),
			func(v env) bool { _, err := v.c.members.Get(context.Background(), v.bertMb); return err != nil }},
	} {
		for _, effective := range []int{2, 1} {
			t.Run(fmt.Sprintf("%s, %d effective", tc.name, effective), func(t *testing.T) {
				ctx := context.Background()
				e := newLeaveEnv(t)
				anna, annaID, annaMember := e.account("Anna", roles.AdminRole)
				bert, bertID, bertMember := e.account("Bert", roles.AdminRole)
				if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
					t.Fatal(err)
				}
				if effective == 1 {
					anna.want(e.leave(anna, annaMember, day(30)), http.StatusOK)
				}
				v := env{e, anna, bert, annaID, bertID, bertMember}
				err := tc.do(v)
				if effective == 2 {
					if err != nil || !tc.gone(v) {
						t.Fatalf("with two effective admins: err %v, took effect %v", err, tc.gone(v))
					}
					return
				}
				if !errors.Is(err, roles.ErrLastAdmin) && !errors.Is(err, members.ErrLastAdmin) && !errors.Is(err, auth.ErrLastAdmin) {
					t.Fatalf("with one effective admin = %v, want last admin", err)
				}
				if tc.gone(v) || !e.active(bertID) || !slices.Equal(e.rolesOf(bertID), []string{roles.AdminRole}) {
					t.Fatalf("refused change took effect: active %v, roles %v, left_on %q", e.active(bertID), e.rolesOf(bertID), e.leftOn(bertMember))
				}
			})
		}
	}
}

// Locking or deleting the own account was refused before (ErrSelf) and
// stays so; the last effective administrator cannot leave that way either.
func TestLastAdminSelfLockAndDelete(t *testing.T) {
	e := newLeaveEnv(t)
	for _, r := range []reply{
		e.admin.do("POST", auth.AccountsPrefix+"/"+e.adminID+"/lock", nil),
		e.admin.do("DELETE", auth.AccountsPrefix+"/"+e.adminID, nil),
	} {
		if r.status != http.StatusConflict || r.str("error") != "self" {
			t.Fatalf("own account = %d %v, want 409 self", r.status, r.body)
		}
	}
	if !e.active(e.adminID) || !slices.Equal(e.rolesOf(e.adminID), []string{roles.AdminRole}) {
		t.Fatal("own account changed")
	}
}

// Two leavings recorded at the same time for the two effective
// administrators: exactly one passes.
func TestTwoAdminsLeaveAtOnce(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	_, annaID, annaMember := e.account("Anna", roles.AdminRole)
	_, bertID, bertMember := e.account("Bert", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 2)
	start := make(chan struct{})
	for _, p := range [][2]string{{annaID, annaMember}, {bertID, bertMember}} {
		go func() {
			<-start
			_, err := e.c.members.Leave(ctx, audit.Actor{Type: audit.ActorUser, ID: p[0]}, p[1], day(14))
			errs <- err
		}()
	}
	close(start)
	var ok, refused int
	for range 2 {
		switch err := <-errs; {
		case err == nil:
			ok++
		case errors.Is(err, members.ErrLastAdmin):
			refused++
		default:
			t.Fatalf("leave = %v", err)
		}
	}
	if ok != 1 || refused != 1 || (e.leftOn(annaMember) == "") == (e.leftOn(bertMember) == "") {
		t.Fatalf("passed %d, refused %d; left_on %q and %q", ok, refused, e.leftOn(annaMember), e.leftOn(bertMember))
	}
}

// Two admins withdraw their own admin role at the same time: one stays.
func TestTwoAdminsUnassignAtOnce(t *testing.T) {
	ctx := context.Background()
	e := newLeaveEnv(t)
	_, annaID, _ := e.account("Anna", roles.AdminRole)
	_, bertID, _ := e.account("Bert", roles.AdminRole)
	if err := e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: annaID}, e.adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	errs := make(chan error, 2)
	start := make(chan struct{})
	for _, id := range []string{annaID, bertID} {
		go func() {
			<-start
			errs <- e.c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: id}, id, roles.AdminRole)
		}()
	}
	close(start)
	var ok, refused int
	for range 2 {
		switch err := <-errs; {
		case err == nil:
			ok++
		case errors.Is(err, roles.ErrLastAdmin):
			refused++
		default:
			t.Fatalf("unassign = %v", err)
		}
	}
	if ok != 1 || refused != 1 || len(e.rolesOf(annaID))+len(e.rolesOf(bertID)) != 1 {
		t.Fatalf("passed %d, refused %d; roles %v and %v", ok, refused, e.rolesOf(annaID), e.rolesOf(bertID))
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
