package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
)

const (
	memberA = "aaaaaaaa-0000-4000-8000-000000000001"
	memberB = "aaaaaaaa-0000-4000-8000-000000000002"
)

// rightsAuthz stands in for roles: it identifies the session with the
// service and grants the rights listed per account.
type rightsAuthz struct {
	s      *Service
	rights map[string][]access.Right
}

func (a rightsAuthz) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	p, err := a.s.Identify(r)
	if err != nil {
		return access.Principal{}, err
	}
	if !slices.Contains(a.rights[p.ID], right) {
		return access.Principal{}, access.ErrForbidden
	}
	return p, nil
}

// invEnv is an env with the account API, an administrator holding both
// account rights and two members.
type invEnv struct {
	*env
	api   http.Handler
	authz rightsAuthz
	admin *http.Cookie
	id    string
}

func newInvEnv(t *testing.T) *invEnv {
	t.Helper()
	return newInvEnvWith(t)
}

func newInvEnvWith(t *testing.T, mods ...func(*Options)) *invEnv {
	t.Helper()
	e := newEnv(t, mods...)
	c, id := e.setup()
	authz := rightsAuthz{s: e.svc, rights: map[string][]access.Right{id: {access.AccountsRead, access.AccountsInvite}}}
	api, err := NewAccountsHandler(e.svc, authz)
	if err != nil {
		t.Fatal(err)
	}
	ie := &invEnv{env: e, api: api, authz: authz, admin: c, id: id}
	ie.addMember(memberA, "")
	ie.addMember(memberB, "")
	return ie
}

// addMember inserts a member; leftOn "" means it has not left.
func (e *env) addMember(id, leftOn string) {
	e.t.Helper()
	var left any
	if leftOn != "" {
		left = leftOn
	}
	if _, err := e.st.DB().Exec(`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
		VALUES (?, 'Erika', 'Mustermann', '2000-01-01', ?, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, id, left); err != nil {
		e.t.Fatal(err)
	}
}

func (e *invEnv) accounts(method, path string, body any, c *http.Cookie, mods ...func(*http.Request)) response {
	e.t.Helper()
	return e.send(e.api, method, AccountsPrefix+path, body, append([]func(*http.Request){withCookie(c)}, mods...)...)
}

// invite creates an invitation for member and returns the response and
// the token from its link.
func (e *invEnv) invite(member string) (response, string) {
	e.t.Helper()
	r := e.accounts("POST", "/invites", map[string]string{"member_id": member}, e.admin)
	wantStatus(e.t, r, http.StatusCreated, "")
	prefix := testOrigin + InvitePath + "#"
	link := r.str("link")
	if !strings.HasPrefix(link, prefix) {
		e.t.Fatalf("link %q does not start with %q", link, prefix)
	}
	return r, strings.TrimPrefix(link, prefix)
}

func (e *invEnv) inviteBegin(token, name string) response {
	e.t.Helper()
	return e.request("POST", "/invite/begin", map[string]string{"token": token, "display_name": name})
}

// accept redeems token with a new authenticator.
func (e *invEnv) accept(token, name string) response {
	e.t.Helper()
	begin := e.inviteBegin(token, name)
	wantStatus(e.t, begin, http.StatusOK, "")
	return e.ceremonyWith(authtest.New(e.origin), "/invite/finish", begin, true, nil)
}

// entries returns the audit entries whose action starts with one of
// prefixes, oldest first.
func (e *env) entries(prefixes ...string) []audit.Entry {
	e.t.Helper()
	recs, err := e.log.List(context.Background(), audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []audit.Entry
	for i := len(recs) - 1; i >= 0; i-- {
		for _, p := range prefixes {
			if strings.HasPrefix(recs[i].Action, p) {
				out = append(out, recs[i].Entry)
				break
			}
		}
	}
	return out
}

func inviteEntry(by, action, member, invite, reason string) audit.Entry {
	d := map[string]string{"invite": invite}
	if reason != "" {
		d["reason"] = reason
	}
	return audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: by}, Action: action, Target: audit.Target{Type: "member", ID: member}, Details: d}
}

func wantEntries(t *testing.T, got, want []audit.Entry) {
	t.Helper()
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("audit entries:\n got %+v\nwant %+v", got, want)
	}
}

// captureSlog sends the default logger to a buffer for the test.
func captureSlog(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return &buf
}

func TestInviteCreateAndAccept(t *testing.T) {
	logs := captureSlog(t)
	e := newInvEnv(t)
	ctx := context.Background()

	r, token := e.invite(memberA)
	if r.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("invite answer may be cached")
	}
	inviteID := r.str("id")
	created := formatTime(e.clock.now())
	expires := formatTime(e.clock.now().Add(InviteTTL))
	if r.str("member_id") != memberA || r.str("created_at") != created || r.str("expires_at") != expires || len(inviteID) != 36 {
		t.Fatalf("invite = %v", r.body)
	}
	qr, _ := r.body["qr"].(map[string]any)
	if size, _ := qr["size"].(float64); size < 21 {
		t.Fatalf("qr = %v", qr)
	}
	modules, _ := qr["modules"].(string)
	mustDecodeModules(t, QR{Size: int(qr["size"].(float64)), Modules: modules})

	// Only the hash is stored.
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil || len(raw) != tokenBytes {
		t.Fatalf("token %q: %v", token, err)
	}
	sum := sha256.Sum256(raw)
	var stored []byte
	if err := e.st.DB().QueryRow(`SELECT token_hash FROM invitations WHERE id = ?`, inviteID).Scan(&stored); err != nil || !bytes.Equal(stored, sum[:]) {
		t.Fatalf("stored hash %x (%v), want %x", stored, err, sum)
	}

	list := e.accounts("GET", "/invites", nil, e.admin)
	wantStatus(t, list, http.StatusOK, "")
	want := []any{map[string]any{"id": inviteID, "member_id": memberA, "created_at": created, "expires_at": expires, "roles": []any{}}}
	if fmt.Sprint(list.body["invites"]) != fmt.Sprint(want) {
		t.Fatalf("invites = %v, want %v", list.body["invites"], want)
	}
	if strings.Contains(list.Body.String(), token) {
		t.Fatal("the list shows the token")
	}

	// Accept: account with member, passkey and session; invitation gone.
	e.clock.advance(time.Hour)
	res := e.accept(token, "Kassenwart")
	wantStatus(t, res, http.StatusOK, "")
	c := res.cookie(sessionCookie)
	if c == nil {
		t.Fatal("accepting set no session cookie")
	}
	acc, _ := res.body["account"].(map[string]any)
	newID, _ := acc["id"].(string)
	if acc["display_name"] != "Kassenwart" || newID == "" || newID == e.id {
		t.Fatalf("account = %v", acc)
	}
	if got, err := e.identify(c); err != nil || got != newID {
		t.Fatalf("new session: %q, %v", got, err)
	}
	a, err := e.svc.Account(ctx, newID)
	if err != nil || a.MemberID != memberA || a.DisplayName != "Kassenwart" {
		t.Fatalf("account %+v (%v), want member %s", a, err, memberA)
	}
	if f, err := e.svc.Factors(ctx, newID); err != nil || f.Passkeys != 1 {
		t.Fatalf("factors of the new account = %+v (%v)", f, err)
	}
	if e.count("invitations") != 0 {
		t.Fatal("the invitation is still there")
	}
	// The new session is fresh, like after any sign-in.
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusOK, "")

	// The same link again.
	wantStatus(t, e.inviteBegin(token, "Noch einmal"), http.StatusUnauthorized, "invalid_token")

	// The new account holds no right; the administrator sees both accounts.
	wantStatus(t, e.accounts("GET", "", nil, c), http.StatusForbidden, "forbidden")
	wantStatus(t, e.accounts("POST", "/invites", map[string]string{"member_id": memberB}, c), http.StatusForbidden, "forbidden")
	accounts := e.accounts("GET", "", nil, e.admin)
	wantStatus(t, accounts, http.StatusOK, "")
	wantAccounts := []any{
		map[string]any{"id": e.id, "display_name": "Erika", "created_at": created, "member_id": nil, "status": "active", "disabled_at": nil, "disabled_reason": nil, "locked_roles": []any{}, "member_left_on": nil, "kind": "regular", "host_count": nil},
		map[string]any{"id": newID, "display_name": "Kassenwart", "created_at": formatTime(e.clock.now()), "member_id": memberA, "status": "active", "disabled_at": nil, "disabled_reason": nil, "locked_roles": []any{}, "member_left_on": nil, "kind": "regular", "host_count": nil},
	}
	if fmt.Sprint(accounts.body["accounts"]) != fmt.Sprint(wantAccounts) {
		t.Fatalf("accounts = %v, want %v", accounts.body["accounts"], wantAccounts)
	}
	if !strings.Contains(accounts.Body.String(), `"member_id":null`) {
		t.Fatalf("the first account has no member_id null: %s", accounts.Body)
	}

	wantEntries(t, e.entries("invite.", "account.", "auth.passkey_add"), []audit.Entry{
		{Actor: audit.Actor{Type: audit.ActorUser, ID: e.id}, Action: actionPasskeyAdd, Target: audit.Target{Type: "principal", ID: e.id}},
		inviteEntry(e.id, "invite.create", memberA, inviteID, ""),
		{Actor: audit.Actor{Type: audit.ActorUser, ID: newID}, Action: "account.create", Target: audit.Target{Type: "principal", ID: newID},
			Details: map[string]string{"invite": inviteID, "member": memberA}},
		{Actor: audit.Actor{Type: audit.ActorUser, ID: newID}, Action: actionPasskeyAdd, Target: audit.Target{Type: "principal", ID: newID}},
	})

	// Neither the token nor a name reaches a log or the audit log.
	all, err := e.log.List(ctx, audit.Filter{Limit: audit.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}
	dump, _ := json.Marshal(all)
	for _, secret := range []string{token, fmt.Sprintf("%x", sum), "Kassenwart", "Erika", "Mustermann"} {
		if strings.Contains(string(dump), secret) {
			t.Errorf("audit log contains %q", secret)
		}
		if strings.Contains(logs.String(), secret) || strings.Contains(e.logs.String(), secret) {
			t.Errorf("log output contains %q", secret)
		}
	}
}

func TestInviteNeedsFreshConfirmation(t *testing.T) {
	e := newInvEnv(t)
	e.clock.advance(ReauthWindow + time.Minute)
	r := e.accounts("POST", "/invites", map[string]string{"member_id": memberA}, e.admin)
	wantStatus(t, r, http.StatusForbidden, "reauth_required")
	if e.count("invitations") != 0 || len(e.entries("invite.")) != 0 {
		t.Fatal("a refused invitation left a row or an audit entry")
	}
	e.reauth(e.admin)
	e.invite(memberA)
}

func TestInviteRefusals(t *testing.T) {
	e := newInvEnv(t)
	const (
		left     = "aaaaaaaa-0000-4000-8000-000000000003"
		leaving  = "aaaaaaaa-0000-4000-8000-000000000004"
		linked   = "aaaaaaaa-0000-4000-8000-000000000005"
		unknown  = "aaaaaaaa-0000-4000-8000-0000000000ff"
		tomorrow = "2026-10-23"
	)
	e.addMember(left, "2026-10-22")
	e.addMember(leaving, tomorrow)
	e.addMember(linked, "")
	if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'K', ?, ?)`,
		otherAccount, formatTime(e.clock.now()), linked); err != nil {
		t.Fatal(err)
	}
	ctype := func(v string) func(*http.Request) { return func(r *http.Request) { r.Header.Set("Content-Type", v) } }
	for _, tc := range []struct {
		name   string
		body   any
		mods   []func(*http.Request)
		status int
		code   string
		fields map[string]string
	}{
		{name: "no member", body: `{}`, status: 400, code: "invalid", fields: map[string]string{"member_id": "required"}},
		{name: "malformed member", body: map[string]string{"member_id": "Erika"}, status: 400, code: "invalid", fields: map[string]string{"member_id": "invalid"}},
		{name: "upper-case member", body: map[string]string{"member_id": strings.ToUpper(memberA)}, status: 400, code: "invalid", fields: map[string]string{"member_id": "invalid"}},
		{name: "unknown member", body: map[string]string{"member_id": unknown}, status: 400, code: "invalid", fields: map[string]string{"member_id": "unknown_member"}},
		{name: "member left", body: map[string]string{"member_id": left}, status: 409, code: "member_left"},
		{name: "member has an account", body: map[string]string{"member_id": linked}, status: 409, code: "has_account"},
		{name: "unknown field", body: `{"member_id":"` + memberA + `","role":"admin"}`, status: 400, code: "invalid_body"},
		{name: "not JSON", body: `member_id=` + memberA, mods: []func(*http.Request){ctype("application/x-www-form-urlencoded")}, status: 415, code: "unsupported_media_type"},
		{name: "too large", body: `{"member_id":"` + strings.Repeat("a", maxBody) + `"}`, status: 413, code: "too_large"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.accounts("POST", "/invites", tc.body, e.admin, tc.mods...)
			wantStatus(t, r, tc.status, tc.code)
			if tc.fields != nil && fmt.Sprint(r.body["fields"]) != fmt.Sprint(map[string]any{"member_id": tc.fields["member_id"]}) {
				t.Fatalf("fields = %v, want %v", r.body["fields"], tc.fields)
			}
		})
	}
	if e.count("invitations") != 0 || len(e.entries("invite.")) != 0 {
		t.Fatal("a refused invitation left a row or an audit entry")
	}
	// Notice to a date: still a member today.
	e.invite(leaving)
}

func TestInviteReplacesOpenInvitation(t *testing.T) {
	e := newInvEnv(t)
	first, firstToken := e.invite(memberA)
	second, secondToken := e.invite(memberA)
	wantStatus(t, e.inviteBegin(firstToken, "Kasse"), http.StatusUnauthorized, "invalid_token")
	if e.count("invitations") != 1 {
		t.Fatalf("%d invitations, want 1", e.count("invitations"))
	}
	wantEntries(t, e.entries("invite."), []audit.Entry{
		inviteEntry(e.id, "invite.create", memberA, first.str("id"), ""),
		inviteEntry(e.id, "invite.revoke", memberA, first.str("id"), "replaced"),
		inviteEntry(e.id, "invite.create", memberA, second.str("id"), ""),
	})
	wantStatus(t, e.inviteBegin(secondToken, "Kasse"), http.StatusOK, "")

	// An expired invitation is replaced without an entry.
	e.clock.advance(InviteTTL)
	e.admin = e.login()
	third, _ := e.invite(memberA)
	got := e.entries("invite.")
	wantEntries(t, got[3:], []audit.Entry{inviteEntry(e.id, "invite.create", memberA, third.str("id"), "")})
}

func TestInviteLifetime(t *testing.T) {
	e := newInvEnv(t)
	ctx := context.Background()
	_, token := e.invite(memberA)

	// Expired between begin and finish.
	e.clock.advance(InviteTTL - time.Minute)
	begin := e.inviteBegin(token, "Kasse")
	wantStatus(t, begin, http.StatusOK, "")
	e.clock.advance(time.Minute + time.Second)
	wantStatus(t, e.ceremonyWith(authtest.New(e.origin), "/invite/finish", begin, true, nil), http.StatusUnauthorized, "invalid_token")
	wantStatus(t, e.inviteBegin(token, "Kasse"), http.StatusUnauthorized, "invalid_token")
	if e.count("accounts") != 1 {
		t.Fatal("an expired invitation created an account")
	}
	r := e.accounts("GET", "/invites", nil, e.login())
	wantStatus(t, r, http.StatusOK, "")
	if list, _ := r.body["invites"].([]any); len(list) != 0 {
		t.Fatalf("invites = %v, want none", list)
	}

	// The purge deletes expired invitations only.
	e.admin = e.login()
	_, _ = e.invite(memberB)
	if _, err := e.svc.PurgeExpired(ctx); err != nil || e.count("invitations") != 1 {
		t.Fatalf("purge left %d invitations (%v), want the valid one", e.count("invitations"), err)
	}
	e.clock.advance(InviteTTL)
	if _, err := e.svc.PurgeExpired(ctx); err != nil || e.count("invitations") != 0 {
		t.Fatalf("purge left %d invitations (%v)", e.count("invitations"), err)
	}
}

func TestInviteRevoke(t *testing.T) {
	e := newInvEnv(t)
	r, token := e.invite(memberA)
	id := r.str("id")
	revoked := e.accounts("DELETE", "/invites/"+id, nil, e.admin)
	wantStatus(t, revoked, http.StatusNoContent, "")
	if revoked.Body.Len() != 0 {
		t.Fatalf("204 with a body: %s", revoked.Body)
	}
	wantStatus(t, e.inviteBegin(token, "Kasse"), http.StatusUnauthorized, "invalid_token")
	for _, path := range []string{"/invites/" + id, "/invites/" + otherAccount, "/invites/kaputt"} {
		wantStatus(t, e.accounts("DELETE", path, nil, e.admin), http.StatusNotFound, "not_found")
	}
	wantEntries(t, e.entries("invite."), []audit.Entry{
		inviteEntry(e.id, "invite.create", memberA, id, ""),
		inviteEntry(e.id, "invite.revoke", memberA, id, ""),
	})
	// An expired invitation cannot be revoked any more; the purge takes it.
	r, _ = e.invite(memberB)
	e.clock.advance(InviteTTL)
	wantStatus(t, e.accounts("DELETE", "/invites/"+r.str("id"), nil, e.login()), http.StatusNotFound, "not_found")
}

func TestInviteMemberGoneBeforeFinish(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change string
	}{
		{"left", `UPDATE members SET left_on = '2026-10-22' WHERE id = ?`},
		{"erased", `DELETE FROM members WHERE id = ?`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newInvEnv(t)
			_, token := e.invite(memberA)
			begin := e.inviteBegin(token, "Kasse")
			wantStatus(t, begin, http.StatusOK, "")
			if _, err := e.st.DB().Exec(tc.change, memberA); err != nil {
				t.Fatal(err)
			}
			wantStatus(t, e.ceremonyWith(authtest.New(e.origin), "/invite/finish", begin, true, nil), http.StatusUnauthorized, "invalid_token")
			wantStatus(t, e.inviteBegin(token, "Kasse"), http.StatusUnauthorized, "invalid_token")
			if e.count("accounts") != 1 || e.count("passkeys") != 1 || len(e.entries("account.")) != 0 {
				t.Fatal("an invitation of a member who is gone created an account")
			}
		})
	}
}

func TestInviteConcurrentFinishCreatesOneAccount(t *testing.T) {
	e := newInvEnv(t)
	_, token := e.invite(memberA)
	var bodies []map[string]any
	for range 4 {
		begin := e.inviteBegin(token, "Kasse")
		wantStatus(t, begin, http.StatusOK, "")
		cred, err := authtest.New(e.origin).Create(options(t, begin))
		if err != nil {
			t.Fatal(err)
		}
		bodies = append(bodies, map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred)})
	}
	codes := make([]int, len(bodies))
	var wg sync.WaitGroup
	for i, b := range bodies {
		wg.Go(func() { codes[i] = e.request("POST", "/invite/finish", b).Code })
	}
	wg.Wait()
	slices.Sort(codes)
	if !slices.Equal(codes, []int{200, 401, 401, 401}) {
		t.Fatalf("codes = %v, want one 200 and 401 for the rest", codes)
	}
	if e.count("accounts") != 2 || e.count("passkeys") != 2 || e.count("invitations") != 0 {
		t.Fatalf("accounts/passkeys/invitations = %d/%d/%d, want 2/2/0", e.count("accounts"), e.count("passkeys"), e.count("invitations"))
	}
}

func TestInviteBeginChecks(t *testing.T) {
	e := newInvEnv(t)
	_, token := e.invite(memberA)
	for _, tok := range []string{"", "x", base64.RawURLEncoding.EncodeToString(make([]byte, 32)), token + "A"} {
		wantStatus(t, e.inviteBegin(tok, "Kasse"), http.StatusUnauthorized, "invalid_token")
	}
	for name, code := range map[string]string{"": "required", " ": "required", strings.Repeat("x", 65): "too_long", "​": "invalid_chars"} {
		r := e.inviteBegin(token, name)
		wantStatus(t, r, http.StatusBadRequest, "invalid")
		if f, _ := r.body["fields"].(map[string]any); f["display_name"] != code {
			t.Fatalf("display name %q: fields %v, want %s", name, r.body["fields"], code)
		}
	}
	// A ceremony of another kind does not finish an invitation.
	login := e.request("POST", "/login/begin", nil)
	wantStatus(t, e.ceremonyWith(e.auth, "/invite/finish", login, false, nil), http.StatusUnauthorized, "ceremony_expired")
	// The begin and finish steps are behind the sign-in API's guards.
	wantStatus(t, e.request("POST", "/invite/begin", map[string]string{"token": token}, func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }),
		http.StatusForbidden, "forbidden_origin")
	wantStatus(t, e.request("POST", "/invite/begin", "token="+token, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }),
		http.StatusUnsupportedMediaType, "unsupported_media_type")
	if e.count("accounts") != 1 {
		t.Fatal("a refused begin created an account")
	}
}

func TestAccountsAPIAuthorization(t *testing.T) {
	e := newInvEnv(t)
	e.addAccount(otherAccount, "Leser")
	e.authz.rights[otherAccount] = []access.Right{access.AccountsRead}
	readOnly, err := e.signInAs(otherAccount)
	if err != nil {
		t.Fatal(err)
	}
	nobody := &http.Cookie{Name: sessionCookie, Value: "x"}
	for _, tc := range []struct {
		method, path string
		body         any
	}{
		{"GET", "", nil},
		{"GET", "/invites", nil},
		{"POST", "/invites", map[string]string{"member_id": memberA}},
		{"DELETE", "/invites/" + otherAccount, nil},
		{"GET", "/unknown", nil},
	} {
		wantStatus(t, e.accounts(tc.method, tc.path, tc.body, nil), http.StatusUnauthorized, "unauthenticated")
		wantStatus(t, e.accounts(tc.method, tc.path, tc.body, nobody), http.StatusUnauthorized, "unauthenticated")
		want := http.StatusForbidden
		if tc.method == "GET" {
			want = http.StatusOK
			if tc.path == "/unknown" {
				want = http.StatusNotFound
			}
		}
		r := e.accounts(tc.method, tc.path, tc.body, readOnly)
		wantStatus(t, r, want, "")
		if r.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s %s may be cached", tc.method, tc.path)
		}
	}
	// A foreign site cannot create an invitation with the admin's cookie.
	foreign := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	wantStatus(t, e.accounts("POST", "/invites", map[string]string{"member_id": memberA}, e.admin, foreign), http.StatusUnauthorized, "unauthenticated")
	if e.count("invitations") != 0 {
		t.Fatal("a denied request created an invitation")
	}
	if _, err := NewAccountsHandler(nil, e.authz); err == nil {
		t.Fatal("NewAccountsHandler accepted a nil service")
	}
	if _, err := NewAccountsHandler(e.svc, nil); err == nil {
		t.Fatal("NewAccountsHandler accepted a nil authorizer")
	}
}

// signInAs issues a session for an account directly and returns its cookie.
func (e *env) signInAs(accountID string) (*http.Cookie, error) {
	var token string
	err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		var err error
		token, _, err = e.svc.issue(context.Background(), tx, accountID)
		return err
	})
	if err != nil {
		return nil, fmt.Errorf("sign in: %w", err)
	}
	return &http.Cookie{Name: sessionCookie, Value: token}, nil
}
