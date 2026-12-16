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

// invited creates a member, invites it as admin and accepts the link in a
// new browser. It returns the browser, the account ID and the member ID.
func invited(t *testing.T, h http.Handler, admin *browser, name string) (*browser, string, string) {
	t.Helper()
	memberID := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": name, "family_name": "X", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")
	link := admin.want(admin.do("POST", auth.AccountsPrefix+"/invites", map[string]string{"member_id": memberID}), http.StatusCreated).str("link")
	token := strings.TrimPrefix(link, config.Defaults().PublicURL+auth.InvitePath+"#")
	b := newBrowser(t, h)
	r := b.want(b.ceremony("invite", map[string]string{"token": token, "display_name": name}), http.StatusOK)
	acc, _ := r.body["account"].(map[string]any)
	id, _ := acc["id"].(string)
	return b, id, memberID
}

func accountsOf(t *testing.T, b *browser) map[string]map[string]any {
	t.Helper()
	r := b.want(b.do("GET", auth.AccountsPrefix, nil), http.StatusOK)
	out := map[string]map[string]any{}
	list, _ := r.body["accounts"].([]any)
	for _, a := range list {
		m := a.(map[string]any)
		out[m["id"].(string)] = m
	}
	return out
}

// Lock, unlock with remembered roles and delete through the real handler
// and the real roles service (issue #42).
func TestAccountLockThroughHandler(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	admin.want(admin.do("POST", roles.Prefix, map[string]any{"id": "kasse", "name": "Kasse", "rights": []string{string(access.MembersRead)}}), http.StatusCreated)
	kasse, kID, kMember := invited(t, h, admin, "Klaus")
	admin.want(admin.do("PUT", roles.Prefix+"/kasse/principals/"+kID, nil), http.StatusNoContent)
	kasse.want(kasse.do("GET", members.Prefix, nil), http.StatusOK)

	// Lock: roles first, then sessions; the old session gets 401.
	r := admin.want(admin.do("POST", auth.AccountsPrefix+"/"+kID+"/lock", nil), http.StatusOK)
	if r.str("status") != "disabled" || r.str("disabled_reason") != "admin" || fmt.Sprint(r.body["locked_roles"]) != "[kasse]" {
		t.Fatalf("lock = %v", r.body)
	}
	kasse.want(kasse.do("GET", members.Prefix, nil), http.StatusUnauthorized)
	if held, _ := c.roles.RolesOf(ctx, kID); len(held) != 0 {
		t.Fatalf("roles of the locked account = %v", held)
	}
	recs, err := c.audit.ListBySubject(ctx, kID, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for i := len(recs) - 1; i >= 0; i-- {
		if rec := recs[i]; rec.Action == roles.ActionUnassign || rec.Action == "account.lock" {
			got = append(got, rec.Action+" "+rec.Target.Type+"/"+rec.Target.ID+" "+rec.Details["reason"])
		}
	}
	if want := []string{"role.unassign principal/" + kID + " ", "account.lock principal/" + kID + " admin"}; !slices.Equal(got, want) {
		t.Fatalf("entries = %q, want %q", got, want)
	}
	// Roles cannot be given to it; sign-in fails; the GET shows the list.
	if r := admin.do("PUT", roles.Prefix+"/kasse/principals/"+kID, nil); r.status != http.StatusBadRequest || fmt.Sprint(r.body["fields"]) != "map[principal:account_disabled]" {
		t.Fatalf("assign to a locked account = %d %v", r.status, r.body)
	}
	if r := kasse.ceremony("login", nil); r.status != http.StatusUnauthorized || r.str("error") != "login_failed" {
		t.Fatalf("login of a locked account = %d %v", r.status, r.body)
	}
	if a := accountsOf(t, admin)[kID]; fmt.Sprint(a["locked_roles"]) != "[kasse]" || a["status"] != "disabled" {
		t.Fatalf("GET account = %v", a)
	}
	if a := accountsOf(t, admin)[adminID]; fmt.Sprint(a["locked_roles"]) != "[]" || a["status"] != "active" || a["disabled_at"] != nil {
		t.Fatalf("GET own account = %v", a)
	}

	// Unlock with the remembered role: signed in again, with that role.
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+kID+"/unlock", map[string]any{"restore_roles": []string{"kasse"}}), http.StatusOK)
	kasse.want(kasse.ceremony("login", nil), http.StatusOK)
	kasse.want(kasse.do("GET", members.Prefix, nil), http.StatusOK)
	if a := accountsOf(t, admin)[kID]; fmt.Sprint(a["locked_roles"]) != "[]" {
		t.Fatalf("locked_roles after unlock = %v", a["locked_roles"])
	}

	// A deleted role drops out of the list.
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+kID+"/lock", nil), http.StatusOK)
	admin.want(admin.do("DELETE", roles.Prefix+"/kasse", nil), http.StatusNoContent)
	if a := accountsOf(t, admin)[kID]; fmt.Sprint(a["locked_roles"]) != "[]" {
		t.Fatalf("locked_roles after deleting the role = %v", a["locked_roles"])
	}
	// Unlock without roles: signed in, but no right.
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+kID+"/unlock", nil), http.StatusOK)
	kasse.want(kasse.ceremony("login", nil), http.StatusOK)
	kasse.want(kasse.do("GET", members.Prefix, nil), http.StatusForbidden)

	// Delete: account, passkeys, sessions gone; the member can be invited again.
	admin.want(admin.do("DELETE", auth.AccountsPrefix+"/"+kID, nil), http.StatusNoContent)
	for _, table := range []string{"accounts", "passkeys", "sessions", "totp"} {
		var n int
		col := "account_id"
		if table == "accounts" {
			col = "id"
		}
		if err := c.st.DB().QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE `+col+` = ?`, kID).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s of the deleted account: %d (%v)", table, n, err)
		}
	}
	kasse.want(kasse.do("GET", auth.Prefix+"/status", nil), http.StatusOK)
	admin.want(admin.do("POST", auth.AccountsPrefix+"/invites", map[string]string{"member_id": kMember}), http.StatusCreated)
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+adminID+"/lock", nil), http.StatusConflict)
}

// The escalation rules of RemovePrincipal and AssignAs apply to account
// administration by a non-admin.
func TestAccountLockRules(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	admin.setup(code)
	admin.want(admin.do("POST", roles.Prefix, map[string]any{"id": "konten", "name": "Konten", "rights": []string{
		string(access.AccountsRead), string(access.AccountsManage), string(access.RolesRead), string(access.RolesWrite), string(access.MembersRead)}}), http.StatusCreated)
	admin.want(admin.do("POST", roles.Prefix, map[string]any{"id": "kasse", "name": "Kasse", "rights": []string{string(access.MembersRead), string(access.MembersWrite)}}), http.StatusCreated)
	mgr, mgrID, _ := invited(t, h, admin, "Mara")
	other, otherID, _ := invited(t, h, admin, "Olaf")
	plain, _, _ := invited(t, h, admin, "Paul")
	admin.want(admin.do("PUT", roles.Prefix+"/konten/principals/"+mgrID, nil), http.StatusNoContent)
	admin.want(admin.do("PUT", roles.Prefix+"/admin/principals/"+otherID, nil), http.StatusNoContent)

	// A role the manager may not withdraw: 403, nothing changes.
	// The answer names no right: it must not tell that the account holds admin.
	if r := mgr.do("POST", auth.AccountsPrefix+"/"+otherID+"/lock", nil); r.status != http.StatusForbidden || r.str("error") != "forbidden" || len(r.body) != 1 {
		t.Fatalf("lock of an admin by a non-admin = %d %v", r.status, r.body)
	}
	if held, _ := c.roles.RolesOf(ctx, otherID); len(held) != 1 {
		t.Fatalf("roles after the refused lock = %v", held)
	}
	var remembered int
	if err := c.st.DB().QueryRow(`SELECT COUNT(*) FROM account_locked_roles`).Scan(&remembered); err != nil || remembered != 0 {
		t.Fatalf("remembered roles after the refused lock = %d, %v", remembered, err)
	}
	if a := accountsOf(t, admin)[otherID]; a["status"] != "active" || fmt.Sprint(a["locked_roles"]) != "[]" {
		t.Fatalf("account after the refused lock = %v", a)
	}
	other.want(other.do("GET", members.Prefix, nil), http.StatusOK)
	mgr.want(mgr.do("DELETE", auth.AccountsPrefix+"/"+otherID, nil), http.StatusForbidden)

	// Without the right, without a session.
	plain.want(plain.do("POST", auth.AccountsPrefix+"/"+otherID+"/lock", nil), http.StatusForbidden)
	newBrowser(t, h).want(newBrowser(t, h).do("POST", auth.AccountsPrefix+"/"+otherID+"/lock", nil), http.StatusUnauthorized)

	// Unlocking with a role the manager may not give: 403, stays locked.
	admin.want(admin.do("POST", auth.AccountsPrefix+"/"+otherID+"/lock", nil), http.StatusOK)
	if r := mgr.do("POST", auth.AccountsPrefix+"/"+otherID+"/unlock", map[string]any{"restore_roles": []string{"admin"}}); r.status != http.StatusForbidden {
		t.Fatalf("unlock with admin by a non-admin = %d %v", r.status, r.body)
	}
	if a := accountsOf(t, admin)[otherID]; a["status"] != "disabled" || fmt.Sprint(a["locked_roles"]) != "[admin]" {
		t.Fatalf("account after the refused unlock = %v", a)
	}
	mgr.want(mgr.do("POST", auth.AccountsPrefix+"/"+otherID+"/unlock", nil), http.StatusOK)

	// Without a fresh confirmation.
	if _, err := c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`,
		time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), mgrID); err != nil {
		t.Fatal(err)
	}
	if r := mgr.do("POST", auth.AccountsPrefix+"/"+otherID+"/lock", nil); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
		t.Fatalf("lock without fresh confirmation = %d %v", r.status, r.body)
	}
}

// Leaving today through the member API locks the account at once, as
// system/accounts and without remembering roles; it cannot be unlocked.
// The last admin account stays active.
func TestLeaveLocksAccount(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	admin.want(admin.do("POST", roles.Prefix, map[string]any{"id": "kasse", "name": "Kasse", "rights": []string{string(access.MembersRead)}}), http.StatusCreated)
	kasse, kID, kMember := invited(t, h, admin, "Klaus")
	admin.want(admin.do("PUT", roles.Prefix+"/kasse/principals/"+kID, nil), http.StatusNoContent)
	_, fID, fMember := invited(t, h, admin, "Frida")

	today := time.Now().Format(time.DateOnly)
	admin.want(admin.do("POST", members.Prefix+"/"+kMember+"/leave", map[string]string{"left_on": today}), http.StatusOK)
	admin.want(admin.do("POST", members.Prefix+"/"+fMember+"/leave", map[string]string{"left_on": time.Now().AddDate(0, 0, 7).Format(time.DateOnly)}), http.StatusOK)
	kasse.want(kasse.do("GET", members.Prefix, nil), http.StatusUnauthorized)
	accs := accountsOf(t, admin)
	if a := accs[kID]; a["disabled_reason"] != "member_left" || fmt.Sprint(a["locked_roles"]) != "[]" {
		t.Fatalf("account after leaving = %v", a)
	}
	if a := accs[fID]; a["status"] != "active" {
		t.Fatalf("account of a member leaving next week = %v", a)
	}
	locks, err := c.audit.List(ctx, audit.Filter{Action: "account.lock"})
	if err != nil || len(locks) != 1 || locks[0].Actor.ID != "accounts" || locks[0].Details["reason"] != "member_left" {
		t.Fatalf("account.lock entries = %+v (%v)", locks, err)
	}
	if r := admin.do("POST", auth.AccountsPrefix+"/"+kID+"/unlock", nil); r.status != http.StatusConflict || r.str("error") != "member_left" {
		t.Fatalf("unlock after leaving = %d %v", r.status, r.body)
	}

	// The last admin account belongs to a member who leaves: refused
	// (migration 0036). A database from before keeps the account active.
	_, aID, aMember := invited(t, h, admin, "Anna")
	admin.want(admin.do("PUT", roles.Prefix+"/admin/principals/"+aID, nil), http.StatusNoContent)
	if err := c.roles.UnassignAs(ctx, audit.Actor{Type: audit.ActorUser, ID: aID}, adminID, roles.AdminRole); err != nil {
		t.Fatal(err)
	}
	if _, err := c.members.Leave(ctx, audit.Actor{Type: audit.ActorSystem, ID: "test"}, aMember, today); !errors.Is(err, members.ErrLastAdmin) {
		t.Fatalf("leave of the last admin = %v, want ErrLastAdmin", err)
	}
	storetest.ExecWithoutTrigger(t, c.st, "members_leave_keeps_admin", `UPDATE members SET left_on = ? WHERE id = ?`, today, aMember)
	if _, err := c.auth.LockLeftMembers(ctx); err != nil {
		t.Fatal(err)
	}
	if held, _ := c.roles.RolesOf(ctx, aID); len(held) != 1 {
		t.Fatalf("last admin lost its role: %v", held)
	}
	if acc, err := c.auth.Account(ctx, aID); err != nil || acc.Disabled() {
		t.Fatalf("last admin account = %+v (%v), want active", acc, err)
	}
	skipped, err := c.audit.List(ctx, audit.Filter{Action: "account.lock_skipped"})
	if err != nil || len(skipped) != 1 || skipped[0].Details["reason"] != "last_admin" {
		t.Fatalf("lock_skipped entries = %+v (%v)", skipped, err)
	}
}
