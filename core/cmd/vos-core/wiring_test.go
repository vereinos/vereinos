package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

var setupCodePattern = regexp.MustCompile(`code=([A-Z2-7-]{23})`)

// browser drives the handler of vos-core like the web UI does: same
// origin, JSON bodies, the session cookie, a virtual passkey. Each request
// comes from its own address, so the sign-in rate limit stays out of the way.
type browser struct {
	t      *testing.T
	h      http.Handler
	origin string
	cookie *http.Cookie
	key    *authtest.Authenticator
	addr   int
}

func newBrowser(t *testing.T, h http.Handler) *browser {
	origin := config.Defaults().PublicURL
	return &browser{t: t, h: h, origin: origin, key: authtest.New(origin)}
}

type reply struct {
	status int
	body   map[string]any
	header http.Header
}

func (r reply) str(key string) string { s, _ := r.body[key].(string); return s }

// do sends a request; mods may change it before it is served.
func (b *browser) do(method, path string, body any, mods ...func(*http.Request)) reply {
	b.t.Helper()
	var data []byte
	if body != nil {
		var err error
		if data, err = json.Marshal(body); err != nil {
			b.t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	b.addr++
	req.RemoteAddr = fmt.Sprintf("192.0.2.%d:50000", b.addr%250+1)
	req.Header.Set("Origin", b.origin)
	if method == http.MethodPost || body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if b.cookie != nil {
		req.AddCookie(&http.Cookie{Name: b.cookie.Name, Value: b.cookie.Value})
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	b.h.ServeHTTP(rec, req)
	for _, c := range rec.Result().Cookies() {
		if c.Name == "__Host-vos_session" {
			b.cookie = c
			if c.MaxAge < 0 {
				b.cookie = nil
			}
		}
	}
	r := reply{status: rec.Code, header: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

func (b *browser) want(r reply, status int) reply {
	b.t.Helper()
	if r.status != status {
		b.t.Fatalf("status %d, want %d: %v", r.status, status, r.body)
	}
	return r
}

// ceremony runs begin and finish of a passkey ceremony.
func (b *browser) ceremony(kind string, begin any) reply {
	b.t.Helper()
	r := b.want(b.do("POST", auth.Prefix+"/"+kind+"/begin", begin), http.StatusOK)
	opts, err := json.Marshal(r.body["options"])
	if err != nil {
		b.t.Fatal(err)
	}
	var cred []byte
	if kind == "setup" || kind == "invite" {
		cred, err = b.key.Create(opts)
	} else {
		cred, err = b.key.Get(opts)
	}
	if err != nil {
		b.t.Fatal(err)
	}
	return b.do("POST", auth.Prefix+"/"+kind+"/finish", map[string]any{"ceremony": r.str("ceremony"), "credential": json.RawMessage(cred)})
}

// setup sets up the first account with code and returns its ID.
func (b *browser) setup(code string) string {
	b.t.Helper()
	r := b.want(b.ceremony("setup", map[string]string{"code": code, "display_name": "Vorstand"}), http.StatusOK)
	if b.cookie == nil {
		b.t.Fatal("setup set no session cookie")
	}
	acc, _ := r.body["account"].(map[string]any)
	id, _ := acc["id"].(string)
	return id
}

// newWiredCore returns the services of vos-core, its handler and the
// logged setup code.
func newWiredCore(t *testing.T, st *store.Store) (*core, http.Handler, string) {
	t.Helper()
	var logs bytes.Buffer
	c := newTestCore(t, st, &logs)
	m := setupCodePattern.FindStringSubmatch(logs.String())
	if m == nil {
		t.Fatalf("no setup code logged:\n%s", logs.String())
	}
	h, _, err := newHandler(c)
	if err != nil {
		t.Fatal(err)
	}
	return c, h, m[1]
}

// The whole way through the real handler: set up the first account, which
// becomes admin and may use the member and role API; an account without a
// role gets 403; after logout everything is 401 again.
func TestSignedInAdminUsesMemberAndRoleAPI(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	b := newBrowser(t, h)

	b.want(b.do("GET", members.Prefix, nil), http.StatusUnauthorized)
	b.want(b.do("GET", roles.Prefix, nil), http.StatusUnauthorized)

	id := b.setup(code)
	if ok, err := c.roles.HasRight(ctx, id, access.MembersWrite); err != nil || !ok {
		t.Fatalf("HasRight(first account, members.write) = %v, %v; want true", ok, err)
	}
	recs, err := c.audit.ListBySubject(ctx, id, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	var assigned bool
	for _, r := range recs {
		if r.Action == roles.ActionAssign && r.Actor.Type == "system" && r.Actor.ID == "roles" && r.Details["role"] == roles.AdminRole {
			assigned = true
		}
	}
	if !assigned {
		t.Fatalf("no role.assign admin by system/roles for the first account: %+v", recs)
	}

	// Members: create and read.
	r := b.want(b.do("POST", members.Prefix, map[string]string{"given_name": "Erika", "family_name": "Mustermann", "joined_on": "2020-01-01"}), http.StatusCreated)
	memberID := r.str("id")
	if memberID == "" {
		t.Fatalf("created member without id: %v", r.body)
	}
	b.want(b.do("GET", members.Prefix, nil), http.StatusOK)
	if r := b.want(b.do("GET", members.Prefix+"/"+memberID, nil), http.StatusOK); r.str("given_name") != "Erika" {
		t.Fatalf("GET member = %v", r.body)
	}

	// Roles: list, create, assign, read back.
	b.want(b.do("GET", roles.Prefix, nil), http.StatusOK)
	b.want(b.do("GET", roles.Prefix+"/rights", nil), http.StatusOK)
	b.want(b.do("POST", roles.Prefix, map[string]any{"id": "kasse", "name": "Kasse", "rights": []string{string(access.MembersRead)}}), http.StatusCreated)
	b.want(b.do("PUT", roles.Prefix+"/kasse/principals/"+id, nil), http.StatusNoContent)
	r = b.want(b.do("GET", roles.Prefix+"?principal="+id, nil), http.StatusOK)
	if got, _ := r.body["roles"].([]any); len(got) != 2 {
		t.Fatalf("roles of the first account = %v, want admin and kasse", r.body)
	}

	// Hand admin to someone else and drop own roles: signed in, but no right.
	// Roles go to existing accounts only (issue #40).
	const other = "00000000-0000-4000-8000-0000000000aa"
	if r := b.do("PUT", roles.Prefix+"/admin/principals/"+other, nil); r.status != http.StatusBadRequest || r.str("error") != "invalid" {
		t.Fatalf("PUT admin to a principal without an account: %d %v, want 400 invalid", r.status, r.body)
	}
	if _, err := c.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Kasse', '2026-10-01T08:00:00Z')`, other); err != nil {
		t.Fatal(err)
	}
	b.want(b.do("PUT", roles.Prefix+"/admin/principals/"+other, nil), http.StatusNoContent)
	b.want(b.do("DELETE", roles.Prefix+"/kasse/principals/"+id, nil), http.StatusNoContent)
	b.want(b.do("DELETE", roles.Prefix+"/admin/principals/"+id, nil), http.StatusNoContent)
	for _, req := range []struct{ method, path string }{
		{"GET", members.Prefix},
		{"GET", members.Prefix + "/" + memberID},
		{"GET", roles.Prefix},
		{"PUT", roles.Prefix + "/admin/principals/" + id},
	} {
		if r := b.do(req.method, req.path, nil); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
			t.Errorf("%s %s without a role: %d %v, want 403 forbidden", req.method, req.path, r.status, r.body)
		}
	}
	if r := b.do("POST", members.Prefix, map[string]string{"given_name": "X", "family_name": "Y", "joined_on": "2020-01-01"}); r.status != http.StatusForbidden {
		t.Errorf("POST member without a role: %d, want 403", r.status)
	}

	// Signing out ends access.
	b.want(b.do("POST", auth.Prefix+"/logout", nil), http.StatusOK)
	if b.cookie != nil {
		t.Fatal("logout left the session cookie in place")
	}
	b.want(b.do("GET", members.Prefix, nil), http.StatusUnauthorized)
	b.want(b.do("GET", roles.Prefix, nil), http.StatusUnauthorized)
}

// A signed-in admin is still safe from other sites: unsafe requests with
// a foreign Origin change nothing.
func TestForeignOriginIsRejected(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	b := newBrowser(t, h)
	b.setup(code)
	foreign := func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }
	crossSite := func(r *http.Request) { r.Header.Del("Origin"); r.Header.Set("Sec-Fetch-Site", "cross-site") }

	for _, mod := range []func(*http.Request){foreign, crossSite} {
		if r := b.do("POST", members.Prefix, map[string]string{"given_name": "Eve", "family_name": "X", "joined_on": "2020-01-01"}, mod); r.status != http.StatusUnauthorized {
			t.Errorf("POST member from another site: %d, want 401", r.status)
		}
		if r := b.do("POST", roles.Prefix, map[string]any{"id": "eve", "name": "Eve", "rights": []string{}}, mod); r.status != http.StatusUnauthorized {
			t.Errorf("POST role from another site: %d, want 401", r.status)
		}
		if r := b.do("POST", auth.Prefix+"/logout-all", nil, mod); r.status != http.StatusForbidden {
			t.Errorf("POST logout-all from another site: %d, want 403", r.status)
		}
	}
	if list, err := c.members.List(ctx, members.ListOptions{Status: members.StatusAll}); err != nil || len(list) != 0 {
		t.Fatalf("members after foreign requests: %+v (%v), want none", list, err)
	}
	if _, err := c.roles.GetRole(ctx, "eve"); err == nil {
		t.Fatal("foreign request created a role")
	}
	// Reading stays possible, and the session survived logout-all.
	b.want(b.do("GET", members.Prefix, nil, foreign), http.StatusOK)
	b.want(b.do("GET", members.Prefix, nil), http.StatusOK)
}

// If the admin role cannot be assigned, setup leaves no account behind and
// the code still works once the cause is gone.
func TestSetupWithoutAdminRoleLeavesNoAccount(t *testing.T) {
	ctx := context.Background()
	st := storetest.New(t)
	db := st.DB()
	c, h, code := newWiredCore(t, st)
	if _, err := db.Exec(`CREATE TRIGGER test_fail_assign BEFORE INSERT ON role_assignments BEGIN SELECT RAISE(ABORT, 'test: assign fails'); END`); err != nil {
		t.Fatal(err)
	}
	b := newBrowser(t, h)
	if r := b.ceremony("setup", map[string]string{"code": code, "display_name": "Vorstand"}); r.status != http.StatusInternalServerError {
		t.Fatalf("setup with failing Assign: %d %v, want 500", r.status, r.body)
	}
	if b.cookie != nil {
		t.Fatal("failed setup set a session cookie")
	}
	for _, table := range []string{"accounts", "passkeys", "sessions", "role_assignments"} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM ` + table).Scan(&n); err != nil || n != 0 {
			t.Fatalf("%s: %d rows (%v), want 0", table, n, err)
		}
	}
	if r := b.want(b.do("GET", auth.Prefix+"/status", nil), http.StatusOK); r.body["setup_required"] != true {
		t.Fatalf("status after failed setup = %v, want setup_required", r.body)
	}

	if _, err := db.Exec(`DROP TRIGGER test_fail_assign`); err != nil {
		t.Fatal(err)
	}
	id := b.setup(code)
	if ok, err := c.roles.HasRight(ctx, id, access.RolesWrite); err != nil || !ok {
		t.Fatalf("HasRight(account, roles.write) = %v, %v; want true", ok, err)
	}
	b.want(b.do("GET", members.Prefix, nil), http.StatusOK)
}

// An invitation through the real handler (issue #41): the admin invites a
// member, a second browser accepts and is signed in, linked to the member,
// but holds no role, so the member, role and account APIs answer 403.
func TestInvitedAccountHasNoRole(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	memberID := admin.want(admin.do("POST", members.Prefix, map[string]string{"given_name": "Klaus", "family_name": "Kasse", "joined_on": "2020-01-01"}), http.StatusCreated).str("id")

	r := admin.want(admin.do("POST", auth.AccountsPrefix+"/invites", map[string]string{"member_id": memberID}), http.StatusCreated)
	prefix := config.Defaults().PublicURL + auth.InvitePath + "#"
	link := r.str("link")
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link %q, want prefix %q", link, prefix)
	}
	token := strings.TrimPrefix(link, prefix)

	invitee := newBrowser(t, h)
	r = invitee.want(invitee.ceremony("invite", map[string]string{"token": token, "display_name": "Kassenwart"}), http.StatusOK)
	if invitee.cookie == nil {
		t.Fatal("accepting the invitation set no session cookie")
	}
	acc, _ := r.body["account"].(map[string]any)
	id, _ := acc["id"].(string)
	if id == "" || id == adminID {
		t.Fatalf("new account = %v", acc)
	}
	if got := invitee.want(invitee.do("GET", auth.Prefix+"/status", nil), http.StatusOK); got.body["authenticated"] != true {
		t.Fatalf("status of the invitee = %v", got.body)
	}
	if held, err := c.roles.RolesOf(ctx, id); err != nil || len(held) != 0 {
		t.Fatalf("RolesOf(new account) = %v, %v; want none", held, err)
	}
	for _, req := range []struct{ method, path string }{
		{"GET", members.Prefix},
		{"GET", roles.Prefix},
		{"GET", auth.AccountsPrefix},
		{"GET", auth.AccountsPrefix + "/invites"},
	} {
		if r := invitee.do(req.method, req.path, nil); r.status != http.StatusForbidden || r.str("error") != "forbidden" {
			t.Errorf("%s %s as invitee: %d %v, want 403 forbidden", req.method, req.path, r.status, r.body)
		}
	}

	// The admin sees the new account with its member; the link is used up.
	list := admin.want(admin.do("GET", auth.AccountsPrefix, nil), http.StatusOK)
	accounts, _ := list.body["accounts"].([]any)
	if len(accounts) != 2 || accounts[1].(map[string]any)["member_id"] != memberID {
		t.Fatalf("accounts = %v", list.body)
	}
	if r := newBrowser(t, h).do("POST", auth.Prefix+"/invite/begin", map[string]string{"token": token, "display_name": "X"}); r.status != http.StatusUnauthorized || r.str("error") != "invalid_token" {
		t.Fatalf("used link: %d %v, want 401 invalid_token", r.status, r.body)
	}

	// Roles come afterwards through the role API, for an account the admin
	// can now tell apart by its member.
	admin.want(admin.do("PUT", roles.Prefix+"/admin/principals/"+id, nil), http.StatusNoContent)
	invitee.want(invitee.do("GET", members.Prefix, nil), http.StatusOK)
}
