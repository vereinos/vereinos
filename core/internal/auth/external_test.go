package auth

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
	"github.com/vereinos/vereinos/core/internal/auth/extoidc/extoidctest"
)

var cliActor = audit.Actor{Type: audit.ActorSystem, ID: "cli"}

// extEnv is an env with a test provider "idp", registered and enabled,
// and a fake role manager.
type extEnv struct {
	*env
	idp   *extoidctest.IdP
	roles *fakeRoles
}

func newExtEnv(t *testing.T) *extEnv {
	t.Helper()
	idp := extoidctest.New(t)
	fr := &fakeRoles{}
	e := newEnv(t, func(o *Options) { o.ExternalHTTPClient = idp.Client(); o.Roles = fr })
	fr.db = e.st.DB()
	idp.Now = e.clock.now
	x := &extEnv{env: e, idp: idp, roles: fr}
	x.register("idp", true)
	return x
}

func (x *extEnv) register(id string, enable bool) {
	x.t.Helper()
	ctx := context.Background()
	if _, err := SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, ExternalProviderInput{
		ID: id, Name: "Test-IdP", Issuer: x.idp.Issuer, ClientID: x.idp.ClientID, ClientSecret: x.idp.ClientSecret,
	}, x.clock.now()); err != nil {
		x.t.Fatal(err)
	}
	if enable {
		if err := SetExternalProviderEnabled(ctx, x.st, x.log, cliActor, id, true, x.clock.now()); err != nil {
			x.t.Fatal(err)
		}
	}
}

// begin starts an external sign-in and returns the provider URL and the
// binding cookie.
func (x *extEnv) begin(body map[string]any, mods ...func(*http.Request)) (string, *http.Cookie) {
	x.t.Helper()
	if body["provider"] == nil {
		body["provider"] = "idp"
	}
	r := x.request("POST", "/external/begin", body, mods...)
	wantStatus(x.t, r, http.StatusOK, "")
	c := r.cookie(bindCookieName)
	if c == nil || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode || c.MaxAge != 300 {
		x.t.Fatalf("binding cookie %+v", c)
	}
	return r.str("url"), c
}

// callback sends the browser back to the core and returns the response.
func (x *extEnv) callback(state, code string, mods ...func(*http.Request)) response {
	x.t.Helper()
	q := url.Values{"state": {state}, "code": {code}}
	r := x.request("GET", "/external/callback?"+q.Encode(), nil, mods...)
	if r.Code != http.StatusSeeOther {
		x.t.Fatalf("callback status %d: %s", r.Code, r.Body)
	}
	return r
}

// external runs a whole external sign-in as sub and returns the callback
// response; mods apply to begin and callback.
func (x *extEnv) external(sub string, body map[string]any, mods ...func(*http.Request)) response {
	x.t.Helper()
	u, bind := x.begin(body, mods...)
	code, state := x.idp.Login(x.t, u, sub)
	return x.callback(state, code, append(mods, withCookie(bind))...)
}

func (x *extEnv) login(sub string) response {
	x.t.Helper()
	return x.external(sub, map[string]any{"purpose": "login"})
}

// session returns the session cookie a callback set, or nil.
func (x *extEnv) session(r response) *http.Cookie { return r.cookie(sessionCookie) }

// link inserts an identity of provider idp for an account.
func (x *extEnv) link(accountID, sub string) {
	x.t.Helper()
	x.exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('idp', ?, ?, ?)`, sub, accountID, formatTime(x.clock.now()))
}

func (x *extEnv) principal(c *http.Cookie) (access.Principal, error) {
	req := httptest.NewRequest("GET", "/api/v1/members", nil)
	withCookie(c)(req)
	return x.svc.Identify(req)
}

func location(r response) string { return r.Header().Get("Location") }

const (
	acctA = "00000000-0000-4000-8000-0000000000aa"
	acctB = "00000000-0000-4000-8000-0000000000bb"
)

// Acceptance criterion 1.
func TestExternalProvidersOffByDefault(t *testing.T) {
	idp := extoidctest.New(t)
	e := newEnv(t, func(o *Options) { o.ExternalHTTPClient = idp.Client() })
	x := &extEnv{env: e, idp: idp}
	r := e.request("GET", "/external/providers", nil)
	wantStatus(t, r, http.StatusOK, "")
	if strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatalf("providers = %s", r.Body)
	}
	wantStatus(t, e.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "login"}), http.StatusNotFound, "not_found")

	x.register("idp", false)
	if r := e.request("GET", "/external/providers", nil); strings.TrimSpace(r.Body.String()) != "[]" {
		t.Fatalf("switched-off provider listed: %s", r.Body)
	}
	wantStatus(t, e.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "login"}), http.StatusNotFound, "not_found")

	if err := SetExternalProviderEnabled(context.Background(), e.st, e.log, cliActor, "idp", true, e.clock.now()); err != nil {
		t.Fatal(err)
	}
	r = e.request("GET", "/external/providers", nil)
	if strings.TrimSpace(r.Body.String()) != `[{"id":"idp","name":"Test-IdP"}]` {
		t.Fatalf("providers = %s", r.Body)
	}
	u, _ := x.begin(map[string]any{"purpose": "login"})
	if !strings.HasPrefix(u, idp.Issuer+"/authorize?") || !strings.Contains(u, url.QueryEscape(testOrigin+ExternalCallbackPath)) {
		t.Fatalf("url = %s", u)
	}
	for _, tc := range []struct{ body, code string }{
		{`{"provider":"idp"}`, "invalid"},
		{`{"provider":"idp","purpose":"evil"}`, "invalid"},
		{`{"provider":"IDP!","purpose":"login"}`, "not_found"},
		{`{"provider":"idp","purpose":"invite"}`, "invalid_token"},
		{`{"provider":"idp","purpose":"link"}`, "unauthenticated"},
		{`{"provider":"idp","purpose":"login","x":1}`, "invalid_body"},
	} {
		if r := e.request("POST", "/external/begin", tc.body); r.str("error") != tc.code {
			t.Errorf("%s: %d %s, want %s", tc.body, r.Code, r.Body, tc.code)
		}
	}
}

// Acceptance criterion 2: the secret is encrypted and never listed, logged
// or recorded; neither is the subject.
func TestExternalSecretStoredEncrypted(t *testing.T) {
	x := newExtEnv(t)
	var sealed []byte
	if err := x.st.DB().QueryRow(`SELECT client_secret_enc FROM external_providers WHERE id = 'idp'`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	secret := []byte(x.idp.ClientSecret)
	if bytes.Contains(sealed, secret) || len(sealed) != 12+len(secret)+16 {
		t.Fatalf("stored secret is not sealed: %d bytes", len(sealed))
	}
	// A full sign-in runs with it.
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	if x.session(x.login("sub-a")) == nil {
		t.Fatal("no session")
	}
	for _, a := range x.actions() {
		if strings.Contains(a, x.idp.ClientSecret) || strings.Contains(a, "sub-a") {
			t.Fatalf("audit entry leaks: %s", a)
		}
	}
	if strings.Contains(x.logs.String(), x.idp.ClientSecret) {
		t.Fatal("log leaks the secret")
	}
	list, err := ListExternalProviders(context.Background(), x.st)
	if err != nil || len(list) != 1 || list[0].Identities != 1 || !list[0].Enabled || list[0].Issuer != x.idp.Issuer {
		t.Fatalf("list = %+v, %v", list, err)
	}
	// Another core key cannot open it: the provider is unavailable.
	aead, err := newExternalCipher(bytes.Repeat([]byte{0x43}, KeySize))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := newExtProviders(aead, x.idp.Client(), x.clock.now).load(context.Background(), x.st.DB(), "idp"); !errors.Is(err, ErrProviderUnavailable) {
		t.Fatalf("other key: %v", err)
	}
}

func TestSetExternalProviderRules(t *testing.T) {
	x := newExtEnv(t)
	ctx := context.Background()
	in := ExternalProviderInput{ID: "idp", Name: "Neu", Issuer: x.idp.Issuer, ClientID: "c2", ClientSecret: "s2"}
	created, err := SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, in, x.clock.now())
	if err != nil || created {
		t.Fatalf("update: created %v, %v", created, err)
	}
	// An update keeps the provider switched on.
	if l, _ := ListExternalProviders(ctx, x.st); !l[0].Enabled || l[0].Name != "Neu" || l[0].ClientID != "c2" {
		t.Fatalf("after update: %+v", l[0])
	}
	in.Issuer = "https://other.example"
	if _, err := SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, in, x.clock.now()); !errors.Is(err, ErrIssuerChanged) {
		t.Fatalf("issuer change: %v", err)
	}
	for _, bad := range []ExternalProviderInput{
		{ID: "x", Name: "n", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: "s"},
		{ID: "Google", Name: "n", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: "s"},
		{ID: "ok", Name: "", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: "s"},
		{ID: "ok", Name: "n", Issuer: "http://idp.example", ClientID: "c", ClientSecret: "s"},
		{ID: "ok", Name: "n", Issuer: x.idp.Issuer, ClientID: "", ClientSecret: "s"},
		{ID: "ok", Name: "n", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: ""},
		{ID: "ok", Name: "n", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: "s\n"},
	} {
		var verr *ValidationError
		if _, err := SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, bad, x.clock.now()); !errors.As(err, &verr) {
			t.Errorf("%+v accepted: %v", bad, err)
		}
	}
	for _, id := range []string{"idp2", "idp3", "idp4", "idp5"} {
		x.register(id, false)
	}
	_, err = SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, ExternalProviderInput{ID: "sixth", Name: "n", Issuer: x.idp.Issuer, ClientID: "c", ClientSecret: "s"}, x.clock.now())
	if !errors.Is(err, ErrTooManyProviders) {
		t.Fatalf("sixth provider: %v", err)
	}
	if err := SetExternalProviderEnabled(ctx, x.st, x.log, cliActor, "nope", true, x.clock.now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("enable unknown: %v", err)
	}
}

// Acceptance criterion 4: wrong state, missing or foreign binding cookie,
// a used state and a doubled binding cookie give no session.
func TestExternalCallbackRejects(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")

	u, bind := x.begin(map[string]any{"purpose": "login"})
	code, state := x.idp.Login(t, u, "sub-a")
	u2, _ := x.begin(map[string]any{"purpose": "login"})
	code2, state2 := x.idp.Login(t, u2, "sub-a")
	for _, tc := range []struct {
		name string
		r    func() response
	}{
		{"wrong state", func() response { return x.callback("nope", code, withCookie(bind)) }},
		{"foreign cookie", func() response { return x.callback(state2, code2, withCookie(bind)) }},
		{"no cookie", func() response { return x.callback(state, code) }},
		// The try without cookie used the state up.
		{"used state", func() response { return x.callback(state, code, withCookie(bind)) }},
		// A second binding cookie, planted or not, counts as none.
		{"two cookies", func() response {
			u, b := x.begin(map[string]any{"purpose": "login"})
			c, s := x.idp.Login(t, u, "sub-a")
			return x.callback(s, c, withCookie(&http.Cookie{Name: bindCookieName, Value: "x"}), withCookie(b))
		}},
		{"provider error", func() response {
			u, b := x.begin(map[string]any{"purpose": "login"})
			_, s := x.idp.Login(t, u, "sub-a")
			q := url.Values{"state": {s}, "error": {"access_denied"}}
			return x.request("GET", "/external/callback?"+q.Encode(), nil, withCookie(b))
		}},
		{"unknown code", func() response {
			u, b := x.begin(map[string]any{"purpose": "login"})
			_, s := x.idp.Login(t, u, "sub-a")
			return x.callback(s, "made-up", withCookie(b))
		}},
	} {
		res := tc.r()
		if location(res) != "/anmelden?fehler=external_failed" || x.session(res) != nil {
			t.Errorf("%s: Location %q, session %v", tc.name, location(res), x.session(res))
		}
	}
	if n := x.count("sessions"); n != 0 {
		t.Fatalf("%d sessions", n)
	}
	if f := x.failures(); f[reasonExternalState] != 5 || f[reasonExternalToken] != 1 {
		t.Fatalf("failures = %v", f)
	}
}

// A valid pair of state and cookie works once.
func TestExternalCallbackOnce(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	u, bind := x.begin(map[string]any{"purpose": "login"})
	code, state := x.idp.Login(t, u, "sub-a")
	first := x.callback(state, code, withCookie(bind))
	if location(first) != "/" || x.session(first) == nil {
		t.Fatalf("first: %q", location(first))
	}
	if c := first.cookie(bindCookieName); c == nil || c.MaxAge >= 0 {
		t.Fatal("binding cookie not cleared")
	}
	if first.Header().Get("Referrer-Policy") != "no-referrer" {
		t.Fatal("no Referrer-Policy on the callback")
	}
	second := x.callback(state, code, withCookie(bind))
	if location(second) != "/anmelden?fehler=external_failed" || x.session(second) != nil {
		t.Fatalf("second: %q", location(second))
	}
}

// Acceptance criterion 5: no account by e-mail, no session.
func TestExternalUnknownSubject(t *testing.T) {
	x := newExtEnv(t)
	const member = "00000000-0000-4000-8000-000000000001"
	x.addMember(member, "")
	x.exec(`INSERT INTO accounts (id, display_name, created_at, member_id) VALUES (?, 'Erika', ?, ?)`, acctA, formatTime(x.clock.now()), member)
	x.link(acctA, "sub-a")
	r := x.login("sub-other") // same e-mail claim, another subject
	if location(r) != "/anmelden?fehler=external_unknown" || x.session(r) != nil {
		t.Fatalf("Location %q", location(r))
	}
	if x.count("accounts") != 1 || x.count("sessions") != 0 || x.count("external_identities") != 1 {
		t.Fatal("something was created")
	}
	if f := x.failures(); f[reasonExternalUnknown] != 1 {
		t.Fatalf("failures = %v", f)
	}
	// A locked account answers the same.
	x.exec(`UPDATE accounts SET disabled_at = ?, disabled_reason = 'admin' WHERE id = ?`, formatTime(x.clock.now()), acctA)
	if r := x.login("sub-a"); location(r) != "/anmelden?fehler=external_unknown" || x.session(r) != nil {
		t.Fatalf("locked: %q", location(r))
	}
	if f := x.failures(); f[reasonAccountDisabled] != 1 {
		t.Fatalf("failures = %v", f)
	}
}

// inviteToken stores an invitation for member and returns its token.
func (x *extEnv) inviteToken(member string) string {
	x.t.Helper()
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:])
	hash := sha256.Sum256(raw[:])
	x.exec(`INSERT INTO invitations (id, token_hash, member_id, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
		newID(), hash[:], member, formatTime(x.clock.now()), formatTime(x.clock.now().Add(InviteTTL)))
	return base64.RawURLEncoding.EncodeToString(raw[:])
}

// Acceptance criterion 6.
func TestExternalInvite(t *testing.T) {
	x := newExtEnv(t)
	const member = "00000000-0000-4000-8000-000000000001"
	x.addMember(member, "")
	token := x.inviteToken(member)
	wantStatus(t, x.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "invite", "invite_token": token, "display_name": " "}), http.StatusBadRequest, "invalid")
	r := x.external("sub-new", map[string]any{"purpose": "invite", "invite_token": token, "display_name": "Erika M."})
	c := x.session(r)
	if location(r) != "/" || c == nil {
		t.Fatalf("Location %q", location(r))
	}
	p, err := x.principal(c)
	if err != nil || p.Fresh {
		t.Fatalf("principal %+v, %v", p, err)
	}
	acc, err := x.svc.Account(context.Background(), p.ID)
	if err != nil || acc.MemberID != member || acc.DisplayName != "Erika M." {
		t.Fatalf("account %+v, %v", acc, err)
	}
	var sub string
	if err := x.st.DB().QueryRow(`SELECT subject FROM external_identities WHERE account_id = ? AND provider_id = 'idp'`, p.ID).Scan(&sub); err != nil || sub != "sub-new" {
		t.Fatalf("identity %q, %v", sub, err)
	}
	if x.count("passkeys") != 0 || x.count("invitations") != 0 {
		t.Fatal("passkey created or invitation left")
	}
	if sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c))); sf["logins_left"] != float64(MaxFactorlessLogins-1) {
		t.Fatalf("second_factor = %v", sf)
	}
	found := false
	for _, a := range x.actions() {
		if strings.HasPrefix(a, "user/"+p.ID+" account.create principal/"+p.ID+" invite=") && strings.HasSuffix(a, " member="+member+" provider=idp") {
			found = true
		}
	}
	if !found {
		t.Fatalf("no account.create with provider: %v", x.actions())
	}
	// The invitation is used up.
	wantStatus(t, x.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "invite", "invite_token": token, "display_name": "X"}), http.StatusUnauthorized, "invalid_token")
	// An identity linked already cannot take another invitation.
	const other = "00000000-0000-4000-8000-000000000002"
	x.addMember(other, "")
	r = x.external("sub-new", map[string]any{"purpose": "invite", "invite_token": x.inviteToken(other), "display_name": "Zweit"})
	if location(r) != "/anmelden?fehler=external_in_use" || x.session(r) != nil || x.count("accounts") != 1 {
		t.Fatalf("Location %q", location(r))
	}
}

// totpAccount gives an account a TOTP secret and returns it.
func (x *extEnv) totpAccount(accountID string) []byte {
	x.t.Helper()
	secret := newTOTPSecret()
	x.exec(`INSERT INTO totp (account_id, secret_enc, last_step, created_at) VALUES (?, ?, 0, ?)`,
		accountID, sealSecret(x.svc.totpAEAD, accountID, secret), formatTime(x.clock.now()))
	return secret
}

// secondCeremony returns the ceremony of a second-step redirect.
func secondCeremony(t *testing.T, r response) string {
	t.Helper()
	loc := location(r)
	prefix := "/anmelden?schritt=zweiter-faktor#"
	if !strings.HasPrefix(loc, prefix) || len(loc) == len(prefix) {
		t.Fatalf("Location %q, want the second step", loc)
	}
	return strings.TrimPrefix(loc, prefix)
}

// Acceptance criterion 7.
func TestExternalSecondStepTOTP(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	secret := x.totpAccount(acctA)

	r := x.login("sub-a")
	if x.session(r) != nil {
		t.Fatal("session before the second factor")
	}
	cer := secondCeremony(t, r)
	b := x.request("POST", "/external/second/begin", map[string]string{"ceremony": cer})
	wantStatus(t, b, http.StatusOK, "")
	if b.body["totp"] != true || b.body["options"] != nil {
		t.Fatalf("second/begin = %s", b.Body)
	}
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]string{"ceremony": cer, "code": x.code6(secret, 5)}), http.StatusUnauthorized, "totp_invalid")
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]any{"ceremony": cer}), http.StatusBadRequest, "invalid")
	if x.count("sessions") != 0 {
		t.Fatal("session after a wrong code")
	}
	good := x.code6(secret, 0)
	ok := x.request("POST", "/external/second/finish", map[string]string{"ceremony": cer, "code": good})
	wantStatus(t, ok, http.StatusOK, "")
	if p, err := x.principal(ok.cookie(sessionCookie)); err != nil || p.ID != acctA || !p.Fresh {
		t.Fatalf("principal %+v, %v", p, err)
	}
	// The ceremony is gone, and the same code again is a replay.
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]string{"ceremony": cer, "code": good}), http.StatusUnauthorized, "login_failed")
	cer2 := secondCeremony(t, x.login("sub-a"))
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]string{"ceremony": cer2, "code": good}), http.StatusUnauthorized, "totp_replay")
	if n := x.count("sessions"); n != 1 {
		t.Fatalf("%d sessions", n)
	}
	var logins int
	if err := x.st.DB().QueryRow(`SELECT factorless_logins FROM accounts WHERE id = ?`, acctA).Scan(&logins); err != nil || logins != 0 {
		t.Fatalf("factorless_logins = %d (%v)", logins, err)
	}
	if f := x.failures(); f[reasonTOTPInvalid] != 1 || f[reasonTOTPReplay] != 1 {
		t.Fatalf("failures = %v", f)
	}
}

// An account with a passkey confirms the second step with it; existing
// passkey accounts are not restricted.
func TestExternalSecondStepPasskey(t *testing.T) {
	x := newExtEnv(t)
	c, id := x.setup()
	x.link(id, "sub-p")
	cer := secondCeremony(t, x.login("sub-p"))
	b := x.request("POST", "/external/second/begin", map[string]string{"ceremony": cer})
	if b.body["totp"] != false || b.body["options"] == nil {
		t.Fatalf("second/begin = %s", b.Body)
	}
	r := x.ceremonyWith(x.auth, "/external/second/finish", b, false, nil)
	wantStatus(t, r, http.StatusOK, "")
	if p, err := x.principal(r.cookie(sessionCookie)); err != nil || p.ID != id || !p.Fresh {
		t.Fatalf("principal %+v, %v", p, err)
	}
	if p, err := x.principal(c); err != nil || p.ID != id || !p.Fresh {
		t.Fatalf("setup session: %+v, %v", p, err)
	}
	if sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c))); sf["required"] != false || sf["enforced"] != false {
		t.Fatalf("second_factor = %v", sf)
	}
	// An answer to another ceremony's challenge does not pass, and uses
	// the ceremony up.
	cer = secondCeremony(t, x.login("sub-p"))
	b = x.request("POST", "/external/second/begin", map[string]string{"ceremony": cer})
	cred, err := x.auth.Get(options(t, b))
	if err != nil {
		t.Fatal(err)
	}
	cer2 := secondCeremony(t, x.login("sub-p"))
	wantStatus(t, x.request("POST", "/external/second/begin", map[string]string{"ceremony": cer2}), http.StatusOK, "")
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]any{"ceremony": cer2, "credential": json.RawMessage(cred)}), http.StatusUnauthorized, "login_failed")
	wantStatus(t, x.request("POST", "/external/second/begin", map[string]string{"ceremony": cer2}), http.StatusUnauthorized, "ceremony_expired")
	// Without second/begin there is no challenge to answer.
	cer3 := secondCeremony(t, x.login("sub-p"))
	wantStatus(t, x.request("POST", "/external/second/finish", map[string]any{"ceremony": cer3, "credential": json.RawMessage(cred)}), http.StatusUnauthorized, "login_failed")
}

func secondFactor(t *testing.T, r response) map[string]any {
	t.Helper()
	sf, ok := r.body["second_factor"].(map[string]any)
	if !ok {
		t.Fatalf("status without second_factor: %s", r.Body)
	}
	return sf
}

// Acceptance criteria 8 and 9 (Fresh).
func TestFactorlessLogins(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	var c *http.Cookie
	for n := 1; n <= MaxFactorlessLogins; n++ {
		c = x.session(x.login("sub-a"))
		p, err := x.principal(c)
		if err != nil || p.ID != acctA || p.Fresh {
			t.Fatalf("login %d: principal %+v, %v", n, p, err)
		}
		sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c)))
		if sf["required"] != true || sf["enforced"] != false || sf["logins_left"] != float64(MaxFactorlessLogins-n) || sf["notice"] != (n >= 6) {
			t.Fatalf("login %d: second_factor = %v", n, sf)
		}
		wantStatus(t, x.request("GET", "/sessions", nil, withCookie(c)), http.StatusOK, "")
	}
	// Never fresh, so nothing that needs a confirmation works.
	wantStatus(t, x.request("POST", "/cli/code", nil, withCookie(c)), http.StatusForbidden, "reauth_required")

	c = x.session(x.login("sub-a")) // the 11th
	if c == nil {
		t.Fatal("no session at the 11th sign-in")
	}
	if _, err := x.principal(c); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("11th: Identify = %v", err)
	}
	sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c)))
	if sf["enforced"] != true || sf["logins_left"] != float64(0) || sf["notice"] != true {
		t.Fatalf("11th: second_factor = %v", sf)
	}
	for _, path := range []string{"/sessions", "/passkeys", "/external/identities"} {
		wantStatus(t, x.request("GET", path, nil, withCookie(c)), http.StatusForbidden, "second_factor_required")
	}
	wantStatus(t, x.request("POST", "/cli/code", nil, withCookie(c)), http.StatusForbidden, "second_factor_required")
	// Setting up the authenticator app works and lifts the restriction at
	// once.
	x.setupTOTP(c)
	if p, err := x.principal(c); err != nil || p.ID != acctA {
		t.Fatalf("after TOTP: %+v, %v", p, err)
	}
	wantStatus(t, x.request("GET", "/sessions", nil, withCookie(c)), http.StatusOK, "")
	if sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c))); sf["required"] != false || sf["enforced"] != false {
		t.Fatalf("after TOTP: %v", sf)
	}
	// From now on the sign-in needs the second step.
	secondCeremony(t, x.login("sub-a"))
}

// The external sign-in counts as fresh for setting up the first factor,
// within ReauthWindow only.
func TestFactorlessSetupWindow(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	c := x.session(x.login("sub-a"))
	x.stale()
	wantStatus(t, x.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
	wantStatus(t, x.request("POST", "/passkeys/begin", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
	c = x.session(x.login("sub-a"))
	wantStatus(t, x.addPasskey(c, authtest.New(x.origin), "Laptop"), http.StatusOK, "")
	if p, err := x.principal(c); err != nil || p.ID != acctA {
		t.Fatalf("after passkey: %+v, %v", p, err)
	}
}

// Acceptance criterion 9: an admin without a factor is restricted from the
// first sign-in.
func TestFactorlessAdmin(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	x.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', ?)`, acctA, formatTime(x.clock.now()))
	c := x.session(x.login("sub-a"))
	if _, err := x.principal(c); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("Identify = %v", err)
	}
	sf := secondFactor(t, x.request("GET", "/status", nil, withCookie(c)))
	if sf["enforced"] != true || sf["logins_left"] != float64(0) {
		t.Fatalf("second_factor = %v", sf)
	}
	wantStatus(t, x.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusOK, "")
	wantStatus(t, x.request("POST", "/logout", nil, withCookie(c)), http.StatusOK, "")
}

// Acceptance criterion 10.
func TestExternalLinkAndUnlink(t *testing.T) {
	x := newExtEnv(t)
	c, id := x.setup()
	if r := x.external("sub-me", map[string]any{"purpose": "link"}, withCookie(c)); location(r) != "/sicherheit" {
		t.Fatalf("Location %q", location(r))
	}
	ids := x.request("GET", "/external/identities", nil, withCookie(c))
	if !strings.Contains(ids.Body.String(), `"provider":"idp","name":"Test-IdP"`) || strings.Contains(ids.Body.String(), "sub-me") {
		t.Fatalf("identities = %s", ids.Body)
	}
	// Linking again changes nothing.
	if r := x.external("sub-me", map[string]any{"purpose": "link"}, withCookie(c)); location(r) != "/sicherheit" {
		t.Fatalf("again: %q", location(r))
	}
	// Another identity of the same provider is refused.
	if r := x.external("sub-me-2", map[string]any{"purpose": "link"}, withCookie(c)); location(r) != "/sicherheit?fehler=external_exists" {
		t.Fatalf("second identity: %q", location(r))
	}
	// The subject of another account is in use.
	x.addAccount(acctB, "Kasse")
	x.link(acctB, "sub-b")
	x.exec(`DELETE FROM external_identities WHERE account_id = ?`, id)
	if r := x.external("sub-b", map[string]any{"purpose": "link"}, withCookie(c)); location(r) != "/sicherheit?fehler=external_in_use" {
		t.Fatalf("in use: %q", location(r))
	}
	// Without a fresh session there is no link.
	x.stale()
	wantStatus(t, x.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "link"}, withCookie(c)), http.StatusForbidden, "reauth_required")

	// Unlink with a passkey left works.
	x.reauth(c)
	_ = x.external("sub-me", map[string]any{"purpose": "link"}, withCookie(c))
	wantStatus(t, x.request("DELETE", "/external/identities/idp", nil, withCookie(c)), http.StatusOK, "")
	wantStatus(t, x.request("DELETE", "/external/identities/idp", nil, withCookie(c)), http.StatusNotFound, "not_found")

	// An account with TOTP and one identity would have no way to sign in.
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	secret := x.totpAccount(acctA)
	cer := secondCeremony(t, x.login("sub-a"))
	ok := x.request("POST", "/external/second/finish", map[string]string{"ceremony": cer, "code": x.code6(secret, 0)})
	wantStatus(t, ok, http.StatusOK, "")
	ca := ok.cookie(sessionCookie)
	wantStatus(t, x.request("DELETE", "/external/identities/idp", nil, withCookie(ca)), http.StatusConflict, "last_sign_in")
	x.stale()
	wantStatus(t, x.request("DELETE", "/external/identities/idp", nil, withCookie(ca)), http.StatusForbidden, "reauth_required")

	joined := strings.Join(x.actions(), "\n")
	for _, want := range []string{
		"user/" + id + " auth.external_link principal/" + id + " provider=idp",
		"user/" + id + " auth.external_unlink principal/" + id + " provider=idp",
		"user/" + acctA + " auth.external_login principal/" + acctA + " provider=idp second_factor=totp",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("audit lacks %q:\n%s", want, joined)
		}
	}
}

// A factorless account is never fresh, so it can neither link nor unlink.
func TestFactorlessCannotLink(t *testing.T) {
	x := newExtEnv(t)
	x.addAccount(acctA, "Erika")
	x.link(acctA, "sub-a")
	c := x.session(x.login("sub-a"))
	wantStatus(t, x.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "link"}, withCookie(c)), http.StatusForbidden, "reauth_required")
	wantStatus(t, x.request("DELETE", "/external/identities/idp", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
}

// Acceptance criterion 11.
func TestLastFactorRules(t *testing.T) {
	x := newExtEnv(t)
	c, id := x.setup()
	var pk string
	if ps, _ := x.request("GET", "/passkeys", nil, withCookie(c)).body["passkeys"].([]any); len(ps) == 1 {
		pk, _ = ps[0].(map[string]any)["id"].(string)
	}
	// Without an external identity the last passkey stays, TOTP or not.
	wantStatus(t, x.request("DELETE", "/passkeys/"+pk, nil, withCookie(c)), http.StatusConflict, "last_passkey")
	x.setupTOTP(c)
	wantStatus(t, x.request("DELETE", "/passkeys/"+pk, nil, withCookie(c)), http.StatusConflict, "last_passkey")
	// With an identity and TOTP the passkey may go; then TOTP is the last
	// factor and stays.
	x.link(id, "sub-x")
	wantStatus(t, x.request("DELETE", "/passkeys/"+pk, nil, withCookie(c)), http.StatusOK, "")
	wantStatus(t, x.request("DELETE", "/totp", nil, withCookie(c)), http.StatusConflict, "last_factor")
	if p, err := x.principal(c); err != nil || p.ID != id {
		t.Fatalf("principal %+v, %v", p, err)
	}
}

// Acceptance criterion 12.
func TestExternalIdentitiesDeleted(t *testing.T) {
	x := newExtEnv(t)
	x.register("other", true)
	x.addAccount(acctA, "Erika")
	x.addAccount(acctB, "Kasse")
	x.link(acctA, "sub-a")
	x.link(acctB, "sub-b")
	x.exec(`INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES ('other', 'sub-a', ?, ?)`, acctA, formatTime(x.clock.now()))
	n, err := RemoveExternalProvider(context.Background(), x.st, x.log, cliActor, "idp")
	if err != nil || n != 2 {
		t.Fatalf("remove: %d, %v", n, err)
	}
	if x.count("external_identities") != 1 {
		t.Fatalf("%d identities left", x.count("external_identities"))
	}
	if _, err := RemoveExternalProvider(context.Background(), x.st, x.log, cliActor, "idp"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("second remove: %v", err)
	}
	x.exec(`DELETE FROM accounts WHERE id = ?`, acctA)
	if x.count("external_identities") != 0 {
		t.Fatal("identity outlived its account")
	}
	recs, err := x.log.List(context.Background(), audit.Filter{Action: ActionProviderRemove})
	if err != nil || len(recs) != 1 || recs[0].Details["identities"] != "2" || recs[0].Target.ID != "idp" {
		t.Fatalf("audit = %+v, %v", recs, err)
	}
}

// The callback is rate-limited like the sign-in.
func TestExternalCallbackRateLimited(t *testing.T) {
	x := newExtEnv(t)
	h := x.h.(*handler)
	h.limiter.global.tokens = 0
	h.limiter.all = limit{perSec: 1e-9, burst: 0}
	wantStatus(t, x.request("GET", "/external/callback?state=x&code=y", nil), http.StatusTooManyRequests, "too_many_requests")
	h.limiter.all = limit{perSec: 1000, burst: math.MaxInt32}
	h.limiter.global.tokens = math.MaxInt32
}

// A provider that cannot be reached gives 502 at begin.
func TestExternalProviderUnavailable(t *testing.T) {
	x := newExtEnv(t)
	x.idp.Server.Close()
	wantStatus(t, x.request("POST", "/external/begin", map[string]string{"provider": "idp", "purpose": "login"}), http.StatusBadGateway, "provider_unavailable")
}

// The client of a provider is cached until set changes it, also twice
// within one second: the version follows the sealed secret, not
// updated_at.
func TestExternalProviderCacheVersion(t *testing.T) {
	x := newExtEnv(t)
	ctx := context.Background()
	load := func() *enabledProvider {
		t.Helper()
		p, err := x.svc.ext.load(ctx, x.st.DB(), "idp")
		if err != nil {
			t.Fatal(err)
		}
		return &p
	}
	first := load()
	if again := load(); again.client != first.client {
		t.Fatal("unchanged provider got a new client")
	}
	for i, secret := range []string{"second-secret", "third-secret"} {
		if _, err := SetExternalProvider(ctx, x.st, x.log, testKey, cliActor, ExternalProviderInput{
			ID: "idp", Name: "Test-IdP", Issuer: x.idp.Issuer, ClientID: x.idp.ClientID, ClientSecret: secret,
		}, x.clock.now()); err != nil {
			t.Fatal(err)
		}
		next := load()
		if next.client == first.client {
			t.Fatalf("set %d in the same second kept the old client", i+1)
		}
		first = next
	}
}

// Redeeming an invitation with roles through a provider assigns them in
// the transaction that creates the account; when the inviting account may
// no longer give them, neither the account nor the identity is created
// and the invitation stays.
func TestExternalInviteWithRoles(t *testing.T) {
	tests := []struct {
		name     string
		refuse   bool
		location string
		accounts int
	}{
		{"granted", false, "/", 2},
		{"rights changed", true, "/anmelden?fehler=" + codeInviteRightsChanged, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			x := newExtEnv(t)
			f := &fakeInviteRoles{refuse: map[string]bool{"kasse": tt.refuse}, skip: map[string]string{}}
			x.svc.SetInviteRoles(f)
			const member = "00000000-0000-4000-8000-000000000001"
			x.addMember(member, "")
			x.addAccount(acctA, "Erika")
			token := x.inviteToken(member)
			x.exec(`UPDATE invitations SET invited_by = ?`, acctA)
			x.exec(`INSERT INTO invite_roles (invite_id, role_id) SELECT id, 'kasse' FROM invitations`)
			x.exec(`INSERT INTO roles (id, name, builtin, created_at, updated_at) VALUES ('kasse', 'kasse', 0, '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`)

			r := x.external("sub-new", map[string]any{"purpose": "invite", "invite_token": token, "display_name": "Anna"})
			if location(r) != tt.location {
				t.Fatalf("Location %q, want %q", location(r), tt.location)
			}
			if want := []string{acctA + " kasse"}; !slices.Equal(f.grants, want) {
				t.Fatalf("grants = %v, want %v", f.grants, want)
			}
			if n := x.count("accounts"); n != tt.accounts {
				t.Fatalf("accounts = %d, want %d", n, tt.accounts)
			}
			if tt.refuse {
				if x.session(r) != nil || x.count("external_identities") != 0 || x.count("role_assignments") != 0 ||
					x.count("invitations") != 1 || x.count("invite_roles") != 1 {
					t.Fatal("refused, but something was created or used up")
				}
				return
			}
			var held int
			if err := x.st.DB().QueryRow(`SELECT COUNT(*) FROM role_assignments r JOIN external_identities e ON e.account_id = r.principal_id
				WHERE e.subject = 'sub-new' AND r.role_id = 'kasse'`).Scan(&held); err != nil || held != 1 {
				t.Fatalf("assignments %d (%v)", held, err)
			}
			if x.count("invitations") != 0 || x.count("invite_roles") != 0 {
				t.Fatal("the invitation or its roles are left")
			}
		})
	}
}
