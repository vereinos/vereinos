package guests

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

const (
	origin       = "https://verein.example"
	cookieName   = "__Host-vos_session"
	roleImker    = "imker"
	roleVerwalt  = "verwaltung"
	androidUA    = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36"
	iphoneUA     = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_0 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.0 Mobile/15E148 Safari/604.1"
	telegramUA   = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0 Mobile Safari/537.36 Telegram-Android/11.2"
	unknownPhone = "Something/1.0"
)

var testKey = bytes.Repeat([]byte{0x42}, auth.KeySize)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

// notes records the notifications.
type notes struct {
	mu   sync.Mutex
	list []notify.Notification
}

func (n *notes) Send(_ context.Context, x notify.Notification) error {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.list = append(n.list, x)
	return nil
}

// take returns the notifications so far and forgets them.
func (n *notes) take() []notify.Notification {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := n.list
	n.list = nil
	return out
}

// accountRoles adapts roles.Service to auth.RoleManager as vos-core does.
type accountRoles struct{ r *roles.Service }

func (a accountRoles) RemovePrincipal(ctx context.Context, by audit.Actor, id string) error {
	return lastAdmin(a.r.RemovePrincipal(ctx, by, id))
}
func (a accountRoles) MayRemove(ctx context.Context, by audit.Actor, id string) error {
	return lastAdmin(a.r.MayRemove(ctx, by, id))
}
func (a accountRoles) RolesOf(ctx context.Context, id string) ([]string, error) {
	rs, err := a.r.RolesOf(ctx, id)
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.ID)
	}
	return out, err
}
func (a accountRoles) MayAssign(ctx context.Context, by audit.Actor, ids []string) error {
	return a.r.MayAssign(ctx, by, ids)
}
func (a accountRoles) AssignAs(ctx context.Context, by audit.Actor, id, role string) error {
	return a.r.AssignAs(ctx, by, id, role)
}

func lastAdmin(err error) error {
	if err != nil && strings.Contains(err.Error(), roles.ErrLastAdmin.Error()) {
		return auth.ErrLastAdmin
	}
	return err
}

// env is the core of guests: store, roles, auth, members and the guests
// service wired as vos-core does it, with a clock and a handler for the
// sign-in API, the account API, MePath and the guests API.
type env struct {
	t       *testing.T
	ctx     context.Context
	st      *store.Store
	log     *audit.Log
	clock   *clock
	roles   *roles.Service
	auth    *auth.Service
	members *members.Service
	svc     *Service
	notes   *notes
	h       http.Handler
	addrs   atomic.Int32
	erased  []string
	admin   person
}

// person is a member with an account and a session.
type person struct {
	member, account, cookie string
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := storetest.New(t)
	log, err := audit.New(st, audit.Options{Key: testKey})
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, ctx: context.Background(), st: st, log: log, clock: &clock{t: time.Date(2026, 11, 16, 9, 0, 0, 0, time.UTC)}, notes: &notes{}}
	cat, err := roles.NewCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if e.roles, err = roles.New(st, log, cat); err != nil {
		t.Fatal(err)
	}
	if e.auth, err = auth.New(st, log, auth.Options{PublicURL: origin, Key: testKey, Now: e.clock.now, Roles: accountRoles{e.roles},
		Logger: slog.New(slog.DiscardHandler)}); err != nil {
		t.Fatal(err)
	}
	if e.members, err = members.New(st, log, 3); err != nil {
		t.Fatal(err)
	}
	if e.svc, err = New(Options{Store: st, Audit: log, Auth: e.auth, Rights: e.roles, Notify: e.notes, PublicURL: origin + "/", Now: e.clock.now,
		Logger: slog.New(slog.DiscardHandler)}); err != nil {
		t.Fatal(err)
	}
	e.wire()
	authz := roles.NewAuthorizer(e.auth, e.roles)
	accounts, err := auth.NewAccountsHandler(e.auth, authz)
	if err != nil {
		t.Fatal(err)
	}
	api, err := NewHandler(e.svc, e.auth, e.auth.GuestIdentifier(), authz)
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(auth.Prefix+"/", auth.NewHandler(e.auth))
	mux.Handle(auth.AccountsPrefix, accounts)
	mux.Handle(auth.AccountsPrefix+"/", accounts)
	mux.Handle(auth.MePath, auth.NewMeHandler(e.auth))
	for _, p := range []string{HelpersPrefix, HostsPrefix} {
		mux.Handle(p, api)
		mux.Handle(p+"/", api)
	}
	e.h = e.auth.RotateCookies(mux)
	e.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, 'Imker', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, roleImker)
	e.exec(`INSERT INTO role_rights (role_id, "right") VALUES (?, ?)`, roleImker, string(access.GuestsInvite))
	e.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES (?, 'Verwaltung', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`, roleVerwalt)
	e.exec(`INSERT INTO role_rights (role_id, "right") VALUES (?, ?)`, roleVerwalt, string(access.MembersRead))
	e.admin = e.person("Vorstand", roles.AdminRole)
	e.setGuests(true)
	return e
}

// wire sets the hooks of vos-core (main.go).
func (e *env) wire() {
	e.auth.SetGuests(e.svc)
	e.roles.SetAfterChange(e.svc.RightsChangedTx)
	e.members.SetLeaveTx(e.svc.MemberLeavingTx)
	e.members.SetLinkAccount(func(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, memberID string) error {
		err := e.auth.LinkMemberTx(ctx, tx, by, accountID, memberID)
		if errors.Is(err, auth.ErrMemberLinked) {
			return fmt.Errorf("%w: %w", members.ErrAccountHasMember, err)
		}
		return err
	})
	e.members.SetAfterLeave(func(ctx context.Context, _ string) error { _, err := e.auth.LockLeftMembers(ctx); return err })
	e.members.SetBeforeErase(func(ctx context.Context, tx *sql.Tx, id string) error {
		if err := e.svc.MemberErasedTx(ctx, tx, audit.Actor{Type: audit.ActorSystem, ID: "members"}, id); err != nil {
			return err
		}
		return e.auth.MemberErasedTx(ctx, tx, id)
	})
	e.members.SetPrepareEraseNow(func(ctx context.Context, by audit.Actor, id string) error {
		return e.auth.WithdrawMemberAccount(ctx, by, id)
	})
	e.members.SetBeforeEraseNow(func(ctx context.Context, tx *sql.Tx, by audit.Actor, id, reason string) (string, error) {
		if err := e.svc.MemberErasedTx(ctx, tx, by, id); err != nil {
			return "", err
		}
		return "", e.auth.DeleteMemberAccountTx(ctx, tx, by, id, reason)
	})
	e.auth.SetBeforeAccountDelete(func(ctx context.Context, tx *sql.Tx, id, _ string) error {
		e.erased = append(e.erased, id)
		return e.svc.AccountDeletedTx(ctx, tx, id)
	})
}

func (e *env) exec(q string, args ...any) {
	e.t.Helper()
	if _, err := e.st.DB().ExecContext(e.ctx, q, args...); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRowContext(e.ctx, q, args...).Scan(&n); err != nil {
		e.t.Fatalf("%s: %v", q, err)
	}
	return n
}

func (e *env) setGuests(on bool) {
	e.t.Helper()
	v := 0
	if on {
		v = 1
	}
	e.exec(`UPDATE club SET guests_enabled = ?, name = 'Imkerverein Musterstadt'`, v)
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// person adds a member with an account (with a passkey, so its session can
// be fresh), the given roles and a fresh session.
func (e *env) person(name string, roleIDs ...string) person {
	e.t.Helper()
	p := person{member: newUUID(), account: newUUID()}
	ts := e.clock.now().UTC().Format(time.RFC3339)
	e.exec(`INSERT INTO members (id, given_name, family_name, joined_on, created_at, updated_at) VALUES (?, ?, 'Muster', '2020-01-01', ?, ?)`, p.member, name, ts, ts)
	e.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, ?, ?, ?)`, p.account, name, ts, p.member)
	e.exec(`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, backup_eligible, created_at) VALUES (randomblob(16), ?, randomblob(64), 0, 0, ?)`, p.account, ts)
	for _, r := range roleIDs {
		if err := e.roles.Assign(e.ctx, p.account, r); err != nil {
			e.t.Fatal(err)
		}
	}
	p.cookie = e.session(p.account)
	return p
}

// host is a member holding core.guests.invite.
func (e *env) host(name string) person { return e.person(name, roleImker) }

// session inserts a fresh normal session of the account and returns its
// cookie value.
func (e *env) session(accountID string) string {
	e.t.Helper()
	var raw [32]byte
	_, _ = rand.Read(raw[:])
	h := sha256.Sum256(raw[:])
	now := e.clock.now().UTC()
	ts := now.Format(time.RFC3339)
	e.exec(`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at, verified_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		newUUID(), h[:], accountID, ts, ts, now.Add(12*time.Hour).Format(time.RFC3339), ts)
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

type response struct {
	status int
	body   map[string]any
	raw    string
	header http.Header
}

func (r response) str(key string) string { s, _ := r.body[key].(string); return s }

// cookie returns the session cookie the response set, "" for none.
func (r response) cookie() string {
	for _, c := range (&http.Response{Header: r.header}).Cookies() {
		if c.Name == cookieName && c.MaxAge >= 0 {
			return c.Value
		}
	}
	return ""
}

// req is one request: cookie "" goes without session.
type req struct {
	method, path string
	body         any
	cookie       string
	ua           string
}

func (e *env) do(r req) response {
	e.t.Helper()
	var body io.Reader = http.NoBody
	if r.body != nil {
		b, err := json.Marshal(r.body)
		if err != nil {
			e.t.Fatal(err)
		}
		body = bytes.NewReader(b)
	}
	hr := httptest.NewRequest(r.method, r.path, body)
	hr.RemoteAddr = fmt.Sprintf("192.0.2.%d:1234", e.addrs.Add(1)%250+1)
	hr.Header.Set("Origin", origin)
	hr.Header.Set("Sec-Fetch-Site", "same-origin")
	if r.method != http.MethodGet && r.method != http.MethodDelete {
		hr.Header.Set("Content-Type", "application/json")
	}
	if r.cookie != "" {
		hr.AddCookie(&http.Cookie{Name: cookieName, Value: r.cookie})
	}
	if r.ua != "" {
		hr.Header.Set("User-Agent", r.ua)
	}
	if r.method == http.MethodPost && strings.HasPrefix(r.path, auth.Prefix+"/") {
		// The rate limit of the sign-in API refills by the clock: one
		// second per request keeps it from running out in long tests.
		e.clock.advance(time.Second)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, hr)
	out := response{status: rec.Code, raw: rec.Body.String(), header: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &out.body)
	return out
}

// want fails unless r has status and, if code is set, the error code.
func want(t *testing.T, r response, status int, code string) {
	t.Helper()
	if r.status != status || code != "" && r.str("error") != code {
		t.Fatalf("status %d %s, want %d %s", r.status, r.raw, status, code)
	}
}

// invite creates an invitation of p and returns its token and id.
func (e *env) invite(p person, label string) (string, string) {
	e.t.Helper()
	r := e.do(req{method: "POST", path: HelpersPrefix + "/invites", body: map[string]string{"label": label}, cookie: p.cookie})
	want(e.t, r, http.StatusCreated, "")
	link := r.str("link")
	token, ok := strings.CutPrefix(link, origin+PagePath+"#")
	if !ok {
		e.t.Fatalf("link %q", link)
	}
	return token, r.str("id")
}

// guest has accepted an invitation of p.
type guest struct {
	account, cookie, relation string
}

// accept redeems token as a new guest on ua and returns it.
func (e *env) accept(token, name, ua string) guest {
	e.t.Helper()
	r := e.do(req{method: "POST", path: auth.Prefix + "/guest-link/accept", body: map[string]string{"token": token, "display_name": name}, ua: ua})
	want(e.t, r, http.StatusOK, "")
	acc, _ := r.body["account"].(map[string]any)
	g := guest{cookie: r.cookie()}
	g.account, _ = acc["id"].(string)
	if g.cookie == "" || g.account == "" || acc["kind"] != "guest" {
		e.t.Fatalf("accept: %s", r.raw)
	}
	return g
}

// newGuest invites and accepts: a guest of p called name.
func (e *env) newGuest(p person, name string) guest {
	e.t.Helper()
	token, _ := e.invite(p, "Notiz "+name)
	g := e.accept(token, name, androidUA)
	g.relation = e.relationOf(p, g.account)
	return g
}

// relationOf returns the relation of host p with the account.
func (e *env) relationOf(p person, accountID string) string {
	e.t.Helper()
	var id string
	if err := e.st.DB().QueryRow(`SELECT id FROM helper_relations WHERE host_member_id = ? AND helper_account_id = ?`, p.member, accountID).Scan(&id); err != nil {
		e.t.Fatalf("relation: %v", err)
	}
	return id
}

// signInLink creates a sign-in link for relation rel of p.
func (e *env) signInLink(p person, rel string) response {
	e.t.Helper()
	return e.do(req{method: "POST", path: HelpersPrefix + "/" + rel + "/link", body: map[string]string{}, cookie: p.cookie})
}

func tokenOf(t *testing.T, r response) string {
	t.Helper()
	token, ok := strings.CutPrefix(r.str("link"), origin+PagePath+"#")
	if !ok {
		t.Fatalf("no link: %s", r.raw)
	}
	return token
}

// accountState returns kind, disabled_reason and guest_ended_at of an
// account; "gone" if there is none.
func (e *env) accountState(id string) string {
	e.t.Helper()
	var kind string
	var reason, ended sql.NullString
	err := e.st.DB().QueryRow(`SELECT kind, disabled_reason, guest_ended_at FROM accounts WHERE id = ?`, id).Scan(&kind, &reason, &ended)
	if err == sql.ErrNoRows {
		return "gone"
	}
	if err != nil {
		e.t.Fatal(err)
	}
	return fmt.Sprintf("%s %s %v", kind, reason.String, ended.Valid)
}

// actions returns the audit actions so far, in order.
func (e *env) actions() []string {
	e.t.Helper()
	rows, err := e.st.DB().Query(`SELECT action FROM audit_log ORDER BY seq`)
	if err != nil {
		e.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a string
		if err := rows.Scan(&a); err != nil {
			e.t.Fatal(err)
		}
		out = append(out, a)
	}
	return out
}

// detail counts audit entries with action and the detail key=value.
func (e *env) detail(action, key, value string) int {
	e.t.Helper()
	return e.count(`SELECT COUNT(*) FROM audit_log WHERE action = ? AND json_extract(details, '$.'||?) = ?`, action, key, value)
}

// addPasskey registers a passkey for the session cookie with a; it
// returns the status of finish.
func (e *env) addPasskey(cookie string, a *authtest.Authenticator, ua string) response {
	e.t.Helper()
	begin := e.do(req{method: "POST", path: auth.Prefix + "/passkeys/begin", body: map[string]string{}, cookie: cookie, ua: ua})
	if begin.status != http.StatusOK {
		return begin
	}
	opts, err := json.Marshal(begin.body["options"])
	if err != nil {
		e.t.Fatal(err)
	}
	cred, err := a.Create(opts)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(req{method: "POST", path: auth.Prefix + "/passkeys/finish", body: map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred), "name": ""}, cookie: cookie, ua: ua})
}

// login signs in with the newest passkey of a.
func (e *env) login(a *authtest.Authenticator) response {
	e.t.Helper()
	begin := e.do(req{method: "POST", path: auth.Prefix + "/login/begin", body: map[string]string{}})
	want(e.t, begin, http.StatusOK, "")
	opts, err := json.Marshal(begin.body["options"])
	if err != nil {
		e.t.Fatal(err)
	}
	cred, err := a.Get(opts)
	if err != nil {
		e.t.Fatal(err)
	}
	return e.do(req{method: "POST", path: auth.Prefix + "/login/finish", body: map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred)}})
}
