package guests

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
)

// Acceptance 2: creating a link needs the switch, the right, a fresh
// session, a member without leaving date and room under the limits; only
// the hash is stored.
func TestCreateInvite(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	noRight := e.person("Klaus", roleVerwalt)
	leaving := e.host("Lena")
	e.exec(`UPDATE members SET left_on = '2027-12-31' WHERE id = ?`, leaving.member)
	stale := e.host("Stefan")
	e.exec(`UPDATE sessions SET verified_at = '2026-11-16T08:00:00Z' WHERE account_id = ?`, stale.account)
	// The first account of a core has no member.
	nomember := person{account: newUUID()}
	e.exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Ohne Mitglied', '2026-01-01T00:00:00Z')`, nomember.account)
	e.exec(`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, backup_eligible, created_at) VALUES (randomblob(16), ?, randomblob(64), 0, 0, '2026-01-01T00:00:00Z')`, nomember.account)
	if err := e.roles.Assign(e.ctx, nomember.account, roleImker); err != nil {
		t.Fatal(err)
	}
	nomember.cookie = e.session(nomember.account)

	for _, tc := range []struct {
		name   string
		p      person
		off    bool
		label  string
		status int
		code   string
	}{
		{"switch off", erika, true, "", http.StatusConflict, "guests_disabled"},
		{"without right", noRight, false, "", http.StatusForbidden, "forbidden"},
		{"not fresh", stale, false, "", http.StatusForbidden, "reauth_required"},
		{"without member", nomember, false, "", http.StatusConflict, "no_member"},
		{"leaving date", leaving, false, "", http.StatusConflict, "member_leaving"},
		{"bidi label", erika, false, "Tom‮", http.StatusBadRequest, "invalid"},
		{"long label", erika, false, strings.Repeat("x", 65), http.StatusBadRequest, "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.setGuests(!tc.off)
			defer e.setGuests(true)
			r := e.do(req{method: "POST", path: HelpersPrefix + "/invites", body: map[string]string{"label": tc.label}, cookie: tc.p.cookie})
			want(t, r, tc.status, tc.code)
		})
	}
	if n := e.count(`SELECT COUNT(*) FROM guest_links`); n != 0 {
		t.Fatalf("%d links after refusals", n)
	}

	// Five open invitations, the sixth is over the limit.
	var tokens []string
	for range MaxOpenInvites {
		token, _ := e.invite(erika, "Schwager Tom")
		tokens = append(tokens, token)
	}
	want(t, e.do(req{method: "POST", path: HelpersPrefix + "/invites", body: map[string]string{}, cookie: erika.cookie}), http.StatusConflict, "limit")
	// Only the hash is stored, never the token.
	for _, token := range tokens {
		raw, err := base64.RawURLEncoding.DecodeString(token)
		if err != nil || len(raw) != 32 {
			t.Fatalf("token %q", token)
		}
		h := sha256.Sum256(raw)
		if e.count(`SELECT COUNT(*) FROM guest_links WHERE token_hash = ?`, h[:]) != 1 {
			t.Fatal("hash of the token not stored")
		}
		if e.count(`SELECT COUNT(*) FROM guest_links WHERE CAST(token_hash AS TEXT) LIKE '%'||?||'%' OR label LIKE '%'||?||'%'`, token, token) != 0 {
			t.Fatal("token stored")
		}
	}
	r := e.do(req{method: "GET", path: HelpersPrefix, cookie: erika.cookie})
	want(t, r, http.StatusOK, "")
	if invites, _ := r.body["invites"].([]any); len(invites) != MaxOpenInvites || strings.Contains(r.raw, tokens[0]) {
		t.Fatalf("helpers: %s", r.raw)
	}
	if e.detail(ActionLinkCreate, "kind", auth.GuestLinkInvite) != MaxOpenInvites {
		t.Fatal("guest.link_create missing")
	}
}

// Acceptance 2: ten links in 24 hours, also revoked ones; twenty relations.
func TestLimits(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	for i := range MaxLinksPerDay {
		_, id := e.invite(erika, "")
		if i < MaxOpenInvites {
			// Revoked links count as well.
			want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/invites/" + id, cookie: erika.cookie}), http.StatusNoContent, "")
		}
	}
	want(t, e.do(req{method: "POST", path: HelpersPrefix + "/invites", body: map[string]string{}, cookie: erika.cookie}), http.StatusConflict, "limit")
	e.clock.advance(LinkWindow)
	erika.cookie = e.session(erika.account)
	e.exec(`DELETE FROM guest_links`)
	e.invite(erika, "")

	// Twenty relations.
	for range MaxRelations {
		id := newUUID()
		e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES (?, 'Gast', '2026-01-01T00:00:00Z', 'guest')`, id)
		e.exec(`INSERT INTO helper_relations (id, host_member_id, helper_account_id, created_at) VALUES (?, ?, ?, '2026-01-01T00:00:00Z')`, newUUID(), erika.member, id)
	}
	e.exec(`DELETE FROM guest_links`)
	e.exec(`DELETE FROM guest_link_issues`)
	want(t, e.do(req{method: "POST", path: HelpersPrefix + "/invites", body: map[string]string{}, cookie: erika.cookie}), http.StatusConflict, "limit")
}

// Acceptance 3: peek uses nothing; accept creates a guest without role or
// factor with one relation, a device session and a notification with the
// device; the link works once.
func TestAcceptInvite(t *testing.T) {
	e := newEnv(t)
	erika := e.host("Erika")
	token, _ := e.invite(erika, "Schwager Tom")
	for range 2 {
		r := e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": token}, ua: androidUA})
		want(t, r, http.StatusOK, "")
		if r.str("kind") != "invite" || r.str("club") != "Imkerverein Musterstadt" || r.str("host") != "Erika" || r.body["in_app"] != false || r.str("guest") != "" {
			t.Fatalf("peek: %s", r.raw)
		}
	}
	if r := e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": token}, ua: telegramUA}); r.body["in_app"] != true {
		t.Fatalf("peek in Telegram: %s", r.raw)
	}
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": token, "display_name": "Tom‮"}}), http.StatusBadRequest, "invalid")
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": token}}), http.StatusBadRequest, "invalid")
	e.notes.take()
	g := e.accept(token, "Tom", androidUA)
	if s := e.accountState(g.account); s != "guest  false" {
		t.Fatalf("guest %s", s)
	}
	if e.count(`SELECT COUNT(*) FROM role_assignments WHERE principal_id = ?`, g.account) != 0 ||
		e.count(`SELECT COUNT(*) FROM passkeys WHERE account_id = ?`, g.account) != 0 ||
		e.count(`SELECT COUNT(*) FROM totp WHERE account_id = ?`, g.account) != 0 {
		t.Fatal("guest with role or factor")
	}
	if e.count(`SELECT COUNT(*) FROM helper_relations WHERE helper_account_id = ? AND host_member_id = ? AND note = 'Schwager Tom'`, g.account, erika.member) != 1 {
		t.Fatal("relation missing")
	}
	if e.count(`SELECT COUNT(*) FROM sessions WHERE account_id = ? AND remember = 1 AND device_name = 'Android · Chrome'`, g.account) != 1 {
		t.Fatal("device session missing")
	}
	ns := e.notes.take()
	if len(ns) != 1 || ns[0].To.MemberID != erika.member || !strings.Contains(ns[0].Text["de"], "Android · Chrome") ||
		!strings.Contains(ns[0].Text["de"], "Schwager Tom") || !strings.Contains(ns[0].Text["en"], "Tom") {
		t.Fatalf("notifications %+v", ns)
	}
	r := e.do(req{method: "GET", path: auth.MePath, cookie: g.cookie})
	if r.status != http.StatusOK || r.str("kind") != "guest" || r.str("display_name") != "Tom" || r.body["member"] != false {
		t.Fatalf("me: %s", r.raw)
	}
	for _, action := range []string{"account.create", ActionHelperAdd, ActionAccept} {
		if e.count(`SELECT COUNT(*) FROM audit_log WHERE action = ?`, action) != 1 {
			t.Fatalf("audit %s missing", action)
		}
	}
	if e.count(`SELECT COUNT(*) FROM audit_log WHERE details LIKE '%Tom%' OR details LIKE '%Android%'`) != 0 {
		t.Fatal("name or device in the audit log")
	}
	// Used up.
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": token}}), http.StatusUnauthorized, "invalid_token")
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": token, "display_name": "Tom"}}), http.StatusUnauthorized, "invalid_token")
	// Expired after 7 days, revoked.
	old, _ := e.invite(erika, "")
	revoked, id := e.invite(erika, "")
	want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/invites/" + id, cookie: erika.cookie}), http.StatusNoContent, "")
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": revoked}}), http.StatusUnauthorized, "invalid_token")
	e.clock.advance(InviteTTL)
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": old}}), http.StatusUnauthorized, "invalid_token")
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": "kurz"}}), http.StatusUnauthorized, "invalid_token")
}

// Acceptance 3: of two parallel redemptions exactly one creates a guest.
func TestAcceptParallel(t *testing.T) {
	e := newEnv(t)
	token, _ := e.invite(e.host("Erika"), "")
	var wg sync.WaitGroup
	results := make([]error, 4)
	for i := range results {
		wg.Go(func() {
			_, results[i] = e.auth.AcceptGuestLink(e.ctx, token, "Tom", androidUA, "")
		})
	}
	wg.Wait()
	ok := 0
	for _, err := range results {
		if err == nil {
			ok++
		}
	}
	if ok != 1 || e.count(`SELECT COUNT(*) FROM accounts WHERE kind = 'guest'`) != 1 {
		t.Fatalf("%d redemptions succeeded: %v", ok, results)
	}
}

// Acceptance 4: a sign-in link replaces every session and passkey of the
// guest, ends a session that came along and tells every host.
func TestSignInLink(t *testing.T) {
	e := newEnv(t)
	erika, hans := e.host("Erika"), e.host("Hans")
	g := e.newGuest(erika, "Tom")
	e.clock.advance(time.Minute)
	token, _ := e.invite(hans, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: g.cookie}), http.StatusCreated, "")
	// A passkey from the first device (or from someone with an
	// intercepted link).
	a := authtest.New(origin)
	want(t, e.addPasskey(g.cookie, a, androidUA), http.StatusOK, "")
	want(t, e.login(a), http.StatusOK, "")
	e.notes.take()

	link := e.signInLink(erika, g.relation)
	want(t, link, http.StatusCreated, "")
	if ns := e.notes.take(); len(ns) != 1 || ns[0].To.MemberID != hans.member || ns[0].Kind != kindLinkCreated || !strings.Contains(ns[0].Text["de"], "Erika") {
		t.Fatalf("link notifications %+v", ns)
	}
	tokenA := tokenOf(t, link)
	// A second link replaces the first.
	link = e.signInLink(erika, g.relation)
	want(t, link, http.StatusCreated, "")
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": tokenA}}), http.StatusUnauthorized, "invalid_token")
	if e.detail(ActionLinkRevoke, "reason", ReasonReplaced) != 1 {
		t.Fatal("replaced link not recorded")
	}
	tokenB := tokenOf(t, link)
	r := e.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": tokenB}})
	if r.str("kind") != "signin" || r.str("guest") != "Tom" || r.str("host") != "Erika" {
		t.Fatalf("peek: %s", r.raw)
	}
	// Redeemed on a phone where Hans was signed in.
	e.notes.take()
	r = e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": tokenB}, cookie: hans.cookie, ua: iphoneUA})
	want(t, r, http.StatusOK, "")
	fresh := r.cookie()
	if fresh == "" || fresh == hans.cookie || fresh == g.cookie {
		t.Fatal("no new token")
	}
	want(t, e.do(req{method: "GET", path: HelpersPrefix, cookie: hans.cookie}), http.StatusUnauthorized, "")
	want(t, e.do(req{method: "GET", path: auth.MePath, cookie: g.cookie}), http.StatusUnauthorized, "")
	want(t, e.do(req{method: "GET", path: auth.MePath, cookie: fresh}), http.StatusOK, "")
	if e.count(`SELECT COUNT(*) FROM passkeys WHERE account_id = ?`, g.account) != 0 {
		t.Fatal("passkey kept")
	}
	want(t, e.login(a), http.StatusUnauthorized, "login_failed")
	if e.detail(ActionSignIn, "passkeys", "1") != 1 {
		t.Fatal("guest.signin without counts")
	}
	ns := e.notes.take()
	if len(ns) != 2 || !strings.Contains(ns[0].Text["de"], "iPhone · Safari") || !strings.Contains(ns[0].Text["de"], "Erika") {
		t.Fatalf("sign-in notifications %+v", ns)
	}

	// Only the primary host; the next takes over when its relation ends.
	hans.cookie = e.session(hans.account)
	want(t, e.signInLink(hans, e.relationOf(hans, g.account)), http.StatusConflict, "not_primary")
	r = e.do(req{method: "GET", path: HelpersPrefix, cookie: hans.cookie})
	if h := r.body["helpers"].([]any)[0].(map[string]any); h["primary"] != false || h["primary_host"] != "Erika" {
		t.Fatalf("helpers of Hans: %s", r.raw)
	}
	want(t, e.do(req{method: "DELETE", path: HelpersPrefix + "/" + g.relation, cookie: erika.cookie}), http.StatusNoContent, "")
	link = e.signInLink(hans, e.relationOf(hans, g.account))
	want(t, link, http.StatusCreated, "")
	// Expired after 24 hours.
	e.clock.advance(SignInTTL)
	want(t, e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": tokenOf(t, link)}}), http.StatusUnauthorized, "invalid_token")

	// Not for a member as helper.
	klaus := e.host("Klaus")
	hans.cookie = e.session(hans.account)
	token, _ = e.invite(hans, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: klaus.cookie}), http.StatusCreated, "")
	want(t, e.signInLink(hans, e.relationOf(hans, klaus.account)), http.StatusNotFound, "not_found")
}

// Acceptance 4: a locked guest or an ended relation makes the link
// invalid.
func TestSignInLinkInvalid(t *testing.T) {
	for _, tc := range []struct {
		name   string
		break_ func(e *env, erika person, g guest)
	}{
		{"guest locked", func(e *env, _ person, g guest) {
			e.exec(`UPDATE accounts SET disabled_at = '2026-11-16T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, g.account)
		}},
		{"relation ended", func(e *env, erika person, g guest) {
			// Bypassing the service, which would revoke the link.
			e.exec(`DELETE FROM helper_relations WHERE id = ?`, g.relation)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			erika := e.host("Erika")
			g := e.newGuest(erika, "Tom")
			token := tokenOf(t, e.signInLink(erika, g.relation))
			tc.break_(e, erika, g)
			for _, path := range []string{"/guest-link/peek", "/guest-link/accept"} {
				want(t, e.do(req{method: "POST", path: auth.Prefix + path, body: map[string]string{"token": token}}), http.StatusUnauthorized, "invalid_token")
			}
		})
	}
}

// Acceptance 5: a guest without passkey is never restricted and its
// factorless sign-ins stay 0; a passkey only in the window after the
// redemption, which neither POST /me/hosts nor a rotation opens again;
// the hosts learn of it.
func TestGuestFactors(t *testing.T) {
	e := newEnv(t)
	erika, hans := e.host("Erika"), e.host("Hans")
	g := e.newGuest(erika, "Tom")
	cookie := g.cookie
	for range 20 {
		// Not the daily limit of links under test here.
		e.exec(`DELETE FROM guest_link_issues`)
		in, err := e.auth.AcceptGuestLink(e.ctx, tokenOf(t, e.signInLink(erika, g.relation)), "", androidUA, cookie)
		if err != nil {
			t.Fatal(err)
		}
		cookie = in.Token
	}
	if e.count(`SELECT factorless_logins FROM accounts WHERE id = ?`, g.account) != 0 {
		t.Fatal("factorless sign-ins counted for a guest")
	}
	want(t, e.do(req{method: "GET", path: auth.Prefix + "/sessions", cookie: cookie}), http.StatusOK, "")

	// Minute 9: accepting a further invitation does not open the window.
	e.clock.advance(9 * time.Minute)
	token, _ := e.invite(hans, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: cookie}), http.StatusCreated, "")
	e.clock.advance(2 * time.Minute)
	want(t, e.addPasskey(cookie, authtest.New(origin), androidUA), http.StatusForbidden, "reauth_required")
	// A day later the token rotates; the window stays shut.
	e.clock.advance(25 * time.Hour)
	r := e.do(req{method: "GET", path: auth.MePath, cookie: cookie})
	want(t, r, http.StatusOK, "")
	if next := r.cookie(); next == "" || next == cookie {
		t.Fatal("no rotation")
	} else {
		cookie = next
	}
	want(t, e.addPasskey(cookie, authtest.New(origin), androidUA), http.StatusForbidden, "reauth_required")

	// Within 10 minutes of a redemption.
	erika.cookie = e.session(erika.account)
	e.exec(`DELETE FROM guest_link_issues`)
	in, err := e.auth.AcceptGuestLink(e.ctx, tokenOf(t, e.signInLink(erika, g.relation)), "", androidUA, cookie)
	if err != nil {
		t.Fatal(err)
	}
	e.notes.take()
	want(t, e.addPasskey(in.Token, authtest.New(origin), androidUA), http.StatusOK, "")
	ns := e.notes.take()
	if len(ns) != 2 || ns[0].Kind != kindPasskey || !strings.Contains(ns[0].Text["de"], "Android · Chrome") {
		t.Fatalf("passkey notifications %+v", ns)
	}
	r = e.do(req{method: "GET", path: HelpersPrefix, cookie: erika.cookie})
	if h := r.body["helpers"].([]any)[0].(map[string]any); h["passkey"] != true || h["primary"] != true {
		t.Fatalf("helpers: %s", r.raw)
	}
	// The guest may remove its last passkey after confirming with it.
	r = e.do(req{method: "GET", path: auth.Prefix + "/passkeys", cookie: in.Token})
	want(t, r, http.StatusOK, "")
	id := r.body["passkeys"].([]any)[0].(map[string]any)["id"].(string)
	want(t, e.do(req{method: "DELETE", path: auth.Prefix + "/passkeys/" + id, cookie: in.Token}), http.StatusOK, "")
}

// Acceptance 6: after the right is withdrawn, the host's account locked
// or a leaving date entered, its links are revoked in the same
// transaction (recorded), and the check at redemption refuses links of
// such a host even if a link was left.
func TestHostNoLongerQualifies(t *testing.T) {
	type tc struct {
		name   string
		event  func(e *env, p person)
		bypass func(e *env, p person)
		reason string
	}
	for _, c := range []tc{
		{"right withdrawn", func(e *env, p person) {
			if err := e.roles.UnassignAs(e.ctx, audit.Actor{Type: audit.ActorUser, ID: e.admin.account}, p.account, roleImker); err != nil {
				t.Fatal(err)
			}
		}, func(e *env, p person) {
			e.exec(`DELETE FROM role_rights WHERE role_id = ?`, roleImker)
		}, ReasonRightRevoked},
		{"account locked", func(e *env, p person) {
			want(t, e.do(req{method: "POST", path: auth.AccountsPrefix + "/" + p.account + "/lock", body: map[string]string{}, cookie: e.admin.cookie}), http.StatusOK, "")
		}, func(e *env, p person) {
			e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, p.account)
			e.exec(`UPDATE accounts SET disabled_at = '2026-11-16T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, p.account)
		}, ReasonHostLocked},
		{"leaving entered", func(e *env, p person) {
			if _, err := e.members.Leave(e.ctx, audit.Actor{Type: audit.ActorUser, ID: e.admin.account}, p.member, "2027-06-30"); err != nil {
				t.Fatal(err)
			}
		}, func(e *env, p person) {
			e.exec(`UPDATE members SET left_on = '2027-06-30' WHERE id = ?`, p.member)
		}, ReasonHostLeaving},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := newEnv(t)
			erika := e.host("Erika")
			g := e.newGuest(erika, "Tom")
			e.invite(erika, "")
			want(t, e.signInLink(erika, g.relation), http.StatusCreated, "")
			c.event(e, erika)
			if e.count(`SELECT COUNT(*) FROM guest_links`) != 0 || e.detail(ActionLinkRevoke, "reason", c.reason) != 2 {
				t.Fatalf("links %d, revoked %d", e.count(`SELECT COUNT(*) FROM guest_links`), e.detail(ActionLinkRevoke, "reason", c.reason))
			}
			if e.count(`SELECT COUNT(*) FROM helper_relations`) != 1 {
				t.Fatal("relation ended")
			}

			// The check at redemption, for a link left behind.
			e2 := newEnv(t)
			erika = e2.host("Erika")
			g = e2.newGuest(erika, "Tom")
			klaus := e2.host("Klaus")
			invite, _ := e2.invite(erika, "")
			signin := tokenOf(t, e2.signInLink(erika, g.relation))
			c.bypass(e2, erika)
			for _, token := range []string{invite, signin} {
				want(t, e2.do(req{method: "POST", path: auth.Prefix + "/guest-link/peek", body: map[string]string{"token": token}}), http.StatusUnauthorized, "invalid_token")
				want(t, e2.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": token, "display_name": "X"}}), http.StatusUnauthorized, "invalid_token")
			}
			want(t, e2.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": invite}, cookie: klaus.cookie}), http.StatusUnauthorized, "invalid_token")
		})
	}
}

// Acceptance 7: accepting while signed in adds only the relation; a member
// confirms freshly, a guest without passkey by the button.
func TestAcceptSignedIn(t *testing.T) {
	e := newEnv(t)
	erika, hans := e.host("Erika"), e.host("Hans")
	token, _ := e.invite(erika, "Nachbar")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: erika.cookie}), http.StatusConflict, "self")
	e.exec(`UPDATE sessions SET verified_at = '2026-11-16T08:00:00Z' WHERE account_id = ?`, hans.account)
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: hans.cookie}), http.StatusForbidden, "reauth_required")
	hans.cookie = e.session(hans.account)
	r := e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: hans.cookie})
	want(t, r, http.StatusCreated, "")
	if r.str("name") != "Erika" || e.count(`SELECT COUNT(*) FROM accounts`) != 3 || e.count(`SELECT kind = 'regular' FROM accounts WHERE id = ?`, hans.account) != 1 {
		t.Fatalf("accept: %s", r.raw)
	}
	token, _ = e.invite(erika, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: hans.cookie}), http.StatusConflict, "exists")
	r = e.do(req{method: "GET", path: HostsPrefix, cookie: hans.cookie})
	if hs, _ := r.body["hosts"].([]any); len(hs) != 1 {
		t.Fatalf("hosts: %s", r.raw)
	}
	// A guest without passkey, minutes after its redemption.
	g := e.newGuest(hans, "Tom")
	e.clock.advance(30 * time.Minute)
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: g.cookie}), http.StatusCreated, "")
	// A sign-in link is no invitation.
	hans.cookie, erika.cookie = e.session(hans.account), e.session(erika.account)
	link := tokenOf(t, e.signInLink(hans, e.relationOf(hans, g.account)))
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": link}, cookie: erika.cookie}), http.StatusUnauthorized, "invalid_token")
}

// Acceptance 8: every {id} is bound to the member or account of the
// session; a foreign one is 404 and changes and records nothing. Reset by
// a co-host ends sessions, passkeys and the open link, not the relation.
func TestIDOR(t *testing.T) {
	e := newEnv(t)
	erika, hans, eve := e.host("Erika"), e.host("Hans"), e.host("Eve")
	g := e.newGuest(erika, "Tom")
	e.clock.advance(time.Second)
	token, _ := e.invite(hans, "")
	want(t, e.do(req{method: "POST", path: HostsPrefix, body: map[string]string{"token": token}, cookie: g.cookie}), http.StatusCreated, "")
	_, invite := e.invite(erika, "")
	other := e.newGuest(eve, "Mallory")
	before := len(e.actions())
	for _, r := range []req{
		{method: "DELETE", path: HelpersPrefix + "/" + g.relation, cookie: eve.cookie},
		{method: "POST", path: HelpersPrefix + "/" + g.relation + "/reset", body: map[string]string{}, cookie: eve.cookie},
		{method: "POST", path: HelpersPrefix + "/" + g.relation + "/link", body: map[string]string{}, cookie: eve.cookie},
		{method: "DELETE", path: HelpersPrefix + "/invites/" + invite, cookie: eve.cookie},
		{method: "DELETE", path: HostsPrefix + "/" + g.relation, cookie: other.cookie},
		{method: "DELETE", path: HelpersPrefix + "/kein-uuid", cookie: eve.cookie},
	} {
		want(t, e.do(r), http.StatusNotFound, "not_found")
	}
	if len(e.actions()) != before || e.count(`SELECT COUNT(*) FROM helper_relations`) != 3 || e.count(`SELECT COUNT(*) FROM guest_links`) != 1 {
		t.Fatal("a foreign id changed something")
	}
	// A guest reaches neither the helpers nor the account API.
	want(t, e.do(req{method: "GET", path: HelpersPrefix, cookie: g.cookie}), http.StatusUnauthorized, "")

	a := authtest.New(origin)
	want(t, e.addPasskey(g.cookie, a, androidUA), http.StatusOK, "")
	want(t, e.signInLink(erika, g.relation), http.StatusCreated, "")
	r := e.do(req{method: "POST", path: HelpersPrefix + "/" + e.relationOf(hans, g.account) + "/reset", body: map[string]string{}, cookie: hans.cookie})
	want(t, r, http.StatusOK, "")
	if r.body["sessions"] != float64(1) || r.body["passkeys"] != float64(1) {
		t.Fatalf("reset: %s", r.raw)
	}
	want(t, e.do(req{method: "GET", path: auth.MePath, cookie: g.cookie}), http.StatusUnauthorized, "")
	want(t, e.login(a), http.StatusUnauthorized, "login_failed")
	if e.count(`SELECT COUNT(*) FROM guest_links WHERE account_id = ?`, g.account) != 0 || e.count(`SELECT COUNT(*) FROM helper_relations WHERE helper_account_id = ?`, g.account) != 2 {
		t.Fatal("reset left the link or ended a relation")
	}
	if e.detail(ActionAccessReset, "passkeys", "1") != 1 {
		t.Fatal("helper.access_reset missing")
	}
	if s := e.accountState(g.account); s != "guest  false" {
		t.Fatalf("guest after reset: %s", s)
	}
}

// Acceptance 11: the device session of a guest without passkey ends 180
// days after the redemption, even with daily use.
func TestDeviceSessionCap(t *testing.T) {
	e := newEnv(t)
	g := e.newGuest(e.host("Erika"), "Tom")
	cookie := g.cookie
	for day := 1; day <= 180; day++ {
		e.clock.advance(24 * time.Hour)
		r := e.do(req{method: "GET", path: auth.MePath, cookie: cookie})
		if day < 180 && r.status != http.StatusOK {
			t.Fatalf("day %d: %d", day, r.status)
		}
		if day == 180 {
			want(t, r, http.StatusUnauthorized, "")
		}
		if next := r.cookie(); next != "" {
			cookie = next
		}
	}
}

// The display name of the own account changes through MePath, checked
// like at sign-up.
func TestDisplayName(t *testing.T) {
	e := newEnv(t)
	g := e.newGuest(e.host("Erika"), "Tom")
	want(t, e.do(req{method: "PATCH", path: auth.MePath, body: map[string]string{"display_name": "Tom‏"}, cookie: g.cookie}), http.StatusBadRequest, "invalid")
	r := e.do(req{method: "PATCH", path: auth.MePath, body: map[string]string{"display_name": " Thomas "}, cookie: g.cookie})
	if r.status != http.StatusOK || r.str("display_name") != "Thomas" {
		t.Fatalf("rename: %s", r.raw)
	}
	if e.count(`SELECT COUNT(*) FROM audit_log WHERE action = 'account.rename' AND details NOT LIKE '%Thomas%'`) != 1 {
		t.Fatal("rename not recorded or with the name")
	}
}
