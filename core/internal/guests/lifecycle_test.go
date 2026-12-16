package guests

import (
	"errors"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/members"
)

const (
	active = "guest  false"
	ended  = "guest member_left true"
)

// Acceptance 9 (docs/konzept-gastkonten.md, section 8): every way a
// relation ends keeps the rule "guest without relation ⇒ locked with
// member_left and guest_ended_at, sessions and links gone".
func TestLifecycle(t *testing.T) {
	admin := func(e *env) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: e.admin.account} }
	for _, tc := range []struct {
		name   string
		event  func(t *testing.T, e *env, erika person, g guest)
		state  string
		reason string
	}{
		{"guest leaves", func(t *testing.T, e *env, _ person, g guest) {
			want(t, e.do(req{method: "DELETE", path: HostsPrefix + "/" + g.relation, cookie: g.cookie}), http.StatusNoContent, "")
		}, ended, ReasonHelper},
		{"host removes", func(t *testing.T, e *env, erika person, g guest) {
			want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + g.relation, cookie: erika.cookie}), http.StatusNoContent, "")
		}, ended, ReasonHost},
		{"host leaves today", func(t *testing.T, e *env, erika person, _ guest) {
			if _, err := e.members.Leave(e.ctx, admin(e), erika.member, e.clock.now().Format(time.DateOnly)); err != nil {
				t.Fatal(err)
			}
		}, ended, ReasonHostLeft},
		{"host left, daily lock", func(t *testing.T, e *env, erika person, _ guest) {
			e.exec(`UPDATE members SET left_on = '2026-01-01' WHERE id = ?`, erika.member)
			if _, err := e.auth.LockLeftMembers(e.ctx); err != nil {
				t.Fatal(err)
			}
		}, ended, ReasonHostLeft},
		{"host left without account, daily run", func(t *testing.T, e *env, erika person, _ guest) {
			e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, erika.account)
			e.exec(`DELETE FROM accounts WHERE id = ?`, erika.account)
			e.exec(`UPDATE members SET left_on = '2026-01-01' WHERE id = ?`, erika.member)
			if _, err := e.svc.Purge(e.ctx); err != nil {
				t.Fatal(err)
			}
		}, ended, ReasonHostLeft},
		{"host erased on request", func(t *testing.T, e *env, erika person, _ guest) {
			if _, err := e.members.EraseNow(e.ctx, admin(e), erika.member, members.EraseReasonRequest); err != nil {
				t.Fatal(err)
			}
		}, ended, ReasonHostErased},
		{"host erased after its period", func(t *testing.T, e *env, erika person, _ guest) {
			e.exec(`UPDATE members SET left_on = '2020-01-01' WHERE id = ?`, erika.member)
			if _, err := e.auth.LockLeftMembers(e.ctx); err != nil {
				t.Fatal(err)
			}
			// The relation ended with the lock; the erasure finds none.
			if _, err := e.members.PurgeExpired(e.ctx); err != nil {
				t.Fatal(err)
			}
		}, ended, ReasonHostLeft},
		{"guest locked by the administration, then removed", func(t *testing.T, e *env, erika person, g guest) {
			want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + g.account + "/lock", body: map[string]string{}, cookie: e.admin.cookie}), http.StatusOK, "")
			want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + g.relation, cookie: erika.cookie}), http.StatusNoContent, "")
		}, ended, ReasonHost},
		{"guest account deleted", func(t *testing.T, e *env, _ person, g guest) {
			want(t, e.do(req{method: "DELETE", path: auth.AccountsPrefix + "/" + g.account, cookie: e.admin.cookie}), http.StatusNoContent, "")
		}, "gone", ReasonAccountDeleted},
		{"repair", func(t *testing.T, e *env, _ person, g guest) {
			// Bypassing endRelationTx, as a cascade would.
			e.exec(`DELETE FROM helper_relations WHERE id = ?`, g.relation)
			if _, err := e.svc.Purge(e.ctx); err != nil {
				t.Fatal(err)
			}
			if e.detail("account.lock", "detail", "repair") != 1 {
				t.Fatal("repair not recorded")
			}
		}, ended, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			erika := e.host("Erika")
			g := e.newGuest(erika, "Tom")
			want(t, e.signInLink(erika, g.relation), http.StatusCreated, "")
			tc.event(t, e, erika, g)
			if s := e.accountState(g.account); s != tc.state {
				t.Fatalf("guest %s, want %s", s, tc.state)
			}
			if n := e.count(`SELECT COUNT(*) FROM helper_relations`); n != 0 {
				t.Fatalf("%d relations left", n)
			}
			if tc.reason != "" && e.detail(ActionHelperRemove, "reason", tc.reason) != 1 {
				t.Fatalf("helper.remove with reason %s missing: %v", tc.reason, e.actions())
			}
			if e.count(`SELECT COUNT(*) FROM sessions WHERE account_id = ?`, g.account)+e.count(`SELECT COUNT(*) FROM guest_links`) != 0 {
				t.Fatal("sessions or links of the guest left")
			}
			want(t, e.do(req{method: "GET", path: auth.MePath, cookie: g.cookie}), http.StatusUnauthorized, "")
			if tc.state == ended {
				if e.detail("account.lock", "reason", ReasonGuestEnded) != 1 {
					t.Fatal("account.lock guest_ended missing")
				}
				// Unlocking a guest without host stays refused.
				want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + g.account + "/unlock", body: map[string]any{}, cookie: e.admin.cookie}), http.StatusConflict, "guest_without_host")
			}
		})
	}
}

// A guest with a further host stays; only the sign-in link of the host
// who left goes. A member as helper stays as it is.
func TestEndOneOfSeveral(t *testing.T) {
	e := newEnv(t)
	erika, hans, klaus := e.host("Erika"), e.host("Hans"), e.host("Klaus")
	g := e.newGuest(erika, "Tom")
	// The primary host is the oldest relation, to the second.
	e.clock.advance(time.Second)
	token, _ := e.invite(hans, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: g.cookie}), http.StatusCreated, "")
	token, _ = e.invite(erika, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: klaus.cookie}), http.StatusCreated, "")
	want(t, e.signInLink(erika, g.relation), http.StatusCreated, "")
	want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + g.relation, cookie: erika.cookie}), http.StatusNoContent, "")
	want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + e.relationOf(erika, klaus.account), cookie: erika.cookie}), http.StatusNoContent, "")
	if s := e.accountState(g.account); s != active {
		t.Fatalf("guest %s", s)
	}
	if n, m := e.count(`SELECT COUNT(*) FROM guest_links`), e.detail(ActionLinkRevoke, "reason", ReasonHost); n != 0 || m != 1 {
		t.Fatalf("the sign-in link of the host stayed: %d links, %d revoked", n, m)
	}
	want(t, e.do(req{method: "GET", path: auth.MePath, cookie: g.cookie}), http.StatusOK, "")
	want(t, e.do(req{method: "GET", path: HelpersPrefix, cookie: klaus.cookie}), http.StatusOK, "")
	if s := e.accountState(klaus.account); s != "regular  false" {
		t.Fatalf("member as helper: %s", s)
	}
}

// Acceptance 9: a guest without host goes 7 days after its last relation,
// like DELETE /api/v1/accounts/{id} with the erasure in the modules;
// expired links go with their label.
func TestPurge(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	g := e.newGuest(erika, "Tom")
	e.invite(erika, "Schwager Tom")
	want(t, e.do(req{method: "DELETE", path: HostsPrefix + "/" + g.relation, cookie: g.cookie}), http.StatusNoContent, "")
	// The purge of package auth leaves guests alone.
	if _, err := e.auth.PurgeExpired(e.ctx); err != nil {
		t.Fatal(err)
	}
	e.clock.advance(EndedRetention - time.Minute)
	res, err := e.svc.Purge(e.ctx)
	if err != nil || res.Deleted != 0 || e.accountState(g.account) != ended || res.Links != 0 {
		t.Fatalf("purge after 6 days: %+v %v %s", res, err, e.accountState(g.account))
	}
	e.clock.advance(time.Minute)
	if res, err = e.svc.Purge(e.ctx); err != nil || res.Deleted != 1 || res.Links != 1 {
		t.Fatalf("purge after 7 days: %+v %v", res, err)
	}
	if e.accountState(g.account) != "gone" || !slices.Contains(e.erased, g.account) || e.detail("account.delete", "reason", ReasonGuestEnded) != 1 {
		t.Fatal("guest not deleted like an account")
	}
	if e.count(`SELECT COUNT(*) FROM guest_links`)+e.count(`SELECT COUNT(*) FROM guest_link_issues`) != 0 {
		t.Fatal("expired link or issue kept")
	}
}

// The places that read disabled_reason or treat an account without
// member (docs/konzept-gastkonten.md, section 8, "Lesestellen").
func TestGuestReadingPlaces(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	g := e.newGuest(erika, "Tom")
	locked := e.newGuest(erika, "Lotte")
	want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + locked.relation, cookie: erika.cookie}), http.StatusNoContent, "")

	// LockLeftMembers and the purge of erased members' accounts skip guests.
	if n, err := e.auth.LockLeftMembers(e.ctx); err != nil || n != 0 {
		t.Fatalf("LockLeftMembers = %d, %v", n, err)
	}
	if _, err := e.auth.PurgeExpired(e.ctx); err != nil || e.accountState(locked.account) != ended || e.accountState(g.account) != active {
		t.Fatalf("PurgeExpired: %v", err)
	}
	// Account list: kind and number of hosts; member_left of a guest.
	r := e.do(req{method: "GET", path: auth.AccountsPrefix, cookie: e.admin.cookie})
	want(t, r, http.StatusOK, "")
	byID := map[string]map[string]any{}
	for _, a := range r.body["accounts"].([]any) {
		m := a.(map[string]any)
		byID[m["id"].(string)] = m
	}
	if a := byID[g.account]; a["kind"] != "guest" || a["host_count"] != float64(1) || a["status"] != "active" {
		t.Fatalf("guest in the list: %v", a)
	}
	if a := byID[locked.account]; a["kind"] != "guest" || a["host_count"] != float64(0) || a["disabled_reason"] != "member_left" {
		t.Fatalf("guest without host in the list: %v", a)
	}
	if a := byID[erika.account]; a["kind"] != "regular" || a["host_count"] != nil {
		t.Fatalf("member in the list: %v", a)
	}
	// Unlocking a guest with a host works; one without stays locked.
	want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + g.account + "/lock", body: map[string]string{}, cookie: e.admin.cookie}), http.StatusOK, "")
	want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + g.account + "/unlock", body: map[string]any{}, cookie: e.admin.cookie}), http.StatusOK, "")
	want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + locked.account + "/unlock", body: map[string]any{}, cookie: e.admin.cookie}), http.StatusConflict, "guest_without_host")
	// vos-core recover: no link for a guest; ListAccounts tells the kind.
	if _, err := auth.IssueRecovery(e.ctx, e.st, e.log, origin, g.account, e.clock.now()); err != auth.ErrGuestAccount {
		t.Fatalf("IssueRecovery for a guest = %v", err)
	}
	list, err := auth.ListAccounts(e.ctx, e.st)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range list {
		if (a.ID == g.account || a.ID == locked.account) != a.Guest() {
			t.Fatalf("ListAccounts: %s is %q", a.ID, a.Kind)
		}
	}
	// A guest never gets a member (POST /api/v1/members/self: 409, not a
	// CHECK failing with 500).
	if _, err := e.members.CreateSelf(e.ctx, audit.Actor{Type: audit.ActorUser, ID: g.account}, g.account, members.NewMember{GivenName: "Tom", FamilyName: "X", JoinedOn: "2026-01-01"}); !errors.Is(err, members.ErrAccountHasMember) {
		t.Fatalf("CreateSelf for a guest = %v", err)
	}
	if e.count(`SELECT COUNT(*) FROM members`) != 2 {
		t.Fatal("member created for a guest")
	}
}

// core/helpers.json of host and guest.
func TestExport(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	g := e.newGuest(erika, "Tom")
	e.invite(erika, "Nachbarin")
	host, err := ExportOf(e.ctx, e.st, erika.member, erika.account)
	if err != nil || host == nil || len(host.Helpers) != 1 || host.Helpers[0].Name != "Tom" || host.Helpers[0].Note != "Notiz Tom" ||
		host.Helpers[0].Kind != KindGuest || len(host.Helpers[0].Devices) != 1 || host.Helpers[0].Devices[0] != "Android · Chrome" ||
		len(host.OpenInvites) != 1 || host.OpenInvites[0].Label != "Nachbarin" || len(host.Hosts) != 0 {
		t.Fatalf("export of the host: %+v %v", host, err)
	}
	guest, err := ExportOf(e.ctx, e.st, "", g.account)
	if err != nil || guest == nil || len(guest.Hosts) != 1 || guest.Hosts[0].Name != "Erika" || len(guest.Helpers) != 0 {
		t.Fatalf("export of the guest: %+v %v", guest, err)
	}
	if none, err := ExportOf(e.ctx, e.st, e.admin.member, e.admin.account); err != nil || none != nil {
		t.Fatalf("export without helpers: %+v %v", none, err)
	}
}
