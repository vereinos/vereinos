package session

import (
	"bytes"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/fakecore"
	"github.com/vereinos/vereinos/sdk/vosauth"
)

const (
	testIssuer    = "https://verein.example"
	testModuleURL = "https://spenden-k7m2qx9a.verein.example"
	testModuleID  = "spenden"
	testSecret    = "client-secret-for-tests"
)

// oidcSetup is a manager against a fake core and the buffer of its log.
func oidcSetup(t *testing.T) (*Manager, *fakecore.Core, *bytes.Buffer) {
	t.Helper()
	core := fakecore.New(t, testIssuer, testModuleID, testSecret)
	client := &http.Client{Timeout: 5 * time.Second}
	logs := &bytes.Buffer{}
	m := New(Config{
		Issuer: testIssuer, CoreURL: core.URL(), ModuleURL: testModuleURL, ClientID: testModuleID, ClientSecret: testSecret,
		Keys: vosauth.NewCache(core.URL()+"/oidc/jwks", client, nil, nil), Client: client,
		Logger: slog.New(slog.NewTextHandler(logs, &slog.HandlerOptions{Level: slog.LevelDebug})),
	})
	return m, core, logs
}

// started is a sign-in begun with /login: the cookie that binds it and
// the parameters it sent to the core.
type started struct {
	cookie *http.Cookie
	query  url.Values
}

func login(t *testing.T, m *Manager, target string) started {
	t.Helper()
	w := httptest.NewRecorder()
	m.Login(w, httptest.NewRequest("GET", target, nil))
	if w.Code != http.StatusFound {
		t.Fatalf("%s: %d", target, w.Code)
	}
	loc, err := url.Parse(w.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if err := onlySignInParams(loc.Query(), m.cfg.ClientID, m.redirectURI); err != nil {
		t.Fatalf("the target went to the core: %v: %s", err, loc)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == m.loginCookie {
			if strings.Contains(c.Value, "/") {
				t.Fatalf("the target is in the cookie: %q", c.Value)
			}
			return started{cookie: c, query: loc.Query()}
		}
	}
	t.Fatal("no sign-in cookie")
	return started{}
}

// secret is what vosauth.NewSecret gives: 32 random bytes, base64url.
var secret = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// onlySignInParams checks that the authorization request carries the fixed
// parameters and random secrets only, so nothing of a return target. A
// search for "next" or "evil" in the raw query would hit the random
// secrets now and then.
func onlySignInParams(q url.Values, clientID, redirectURI string) error {
	fixed := map[string]string{
		"response_type": "code", "scope": "openid", "client_id": clientID,
		"redirect_uri": redirectURI, "code_challenge_method": "S256",
	}
	random := map[string]bool{"state": true, "nonce": true, "code_challenge": true}
	for k, vs := range q {
		if len(vs) != 1 {
			return fmt.Errorf("parameter %q %d times", k, len(vs))
		}
		switch want, ok := fixed[k]; {
		case ok && vs[0] != want:
			return fmt.Errorf("%s=%q, want %q", k, vs[0], want)
		case !ok && !random[k]:
			return fmt.Errorf("unexpected parameter %q", k)
		case random[k] && !secret.MatchString(vs[0]):
			return fmt.Errorf("%s=%q is no secret", k, vs[0])
		}
	}
	return nil
}

// TestOnlySignInParams: the check of login catches a target in the request
// but not a secret that happens to spell "evil" or "next".
func TestOnlySignInParams(t *testing.T) {
	base := func() url.Values {
		return url.Values{
			"response_type": {"code"}, "scope": {"openid"}, "client_id": {"spenden"}, "redirect_uri": {"https://m.example/callback"},
			"code_challenge_method": {"S256"}, "state": {strings.Repeat("a", 43)}, "nonce": {"evil" + strings.Repeat("b", 35) + "next"},
			"code_challenge": {strings.Repeat("c", 43)},
		}
	}
	for _, tc := range []struct {
		name string
		edit func(url.Values)
		ok   bool
	}{
		{"secrets spelling evil and next", func(url.Values) {}, true},
		{"next as parameter", func(q url.Values) { q.Set("next", "/mine") }, false},
		{"target in state", func(q url.Values) { q.Set("state", "/mine") }, false},
		{"target in redirect_uri", func(q url.Values) { q.Set("redirect_uri", "https://m.example/callback?next=/mine") }, false},
		{"parameter twice", func(q url.Values) { q.Add("scope", "openid") }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			q := base()
			tc.edit(q)
			if err := onlySignInParams(q, "spenden", "https://m.example/callback"); (err == nil) != tc.ok {
				t.Fatalf("err %v, want ok %v", err, tc.ok)
			}
		})
	}
}

// finish runs the callback of s and returns where it sends the browser.
func finish(t *testing.T, m *Manager, core *fakecore.Core, s started) string {
	t.Helper()
	q := s.query
	code := core.IssueCode(q.Get("code_challenge"), q.Get("redirect_uri"), core.IDToken("sub-a", q.Get("nonce"), nil, time.Now()))
	r := httptest.NewRequest("GET", "/callback?"+url.Values{"code": {code}, "state": {q.Get("state")}, "iss": {testIssuer}}.Encode(), nil)
	r.AddCookie(s.cookie)
	w := httptest.NewRecorder()
	m.Callback(w, r)
	if w.Code != http.StatusSeeOther {
		t.Fatalf("callback: %d %s", w.Code, w.Body.String())
	}
	return w.Header().Get("Location")
}

// TestLoginNext: /login?next= returns to a page of the app after the
// callback (303), anything else goes to "/" (AK 1).
func TestLoginNext(t *testing.T) {
	long := "/run?q=" + strings.Repeat("a", maxNextQuery)
	for _, tc := range []struct {
		target string
		want   string
	}{
		{"/login?next=" + url.QueryEscape("/run?year=2025"), "/run?year=2025"},
		{"/login?next=/mine", "/mine"},
		{"/login?next=" + url.QueryEscape("/donor?id=x"), "/donor?id=x"},
		{"/login?next=" + url.QueryEscape("/receipts?year=2025&donor=a+b"), "/receipts?donor=a+b&year=2025"},
		{"/login?next=/settings", "/settings"},
		{"/login?next=/", "/"},
		{"/login", "/"},
		{"/login?next=", "/"},
		{"/login?next=" + url.QueryEscape("//evil.example"), "/"},
		{"/login?next=" + url.QueryEscape("//evil.example/mine"), "/"},
		{"/login?next=" + url.QueryEscape("https://evil.example"), "/"},
		{"/login?next=" + url.QueryEscape("https://evil.example/mine"), "/"},
		{"/login?next=" + url.QueryEscape("javascript:alert(1)"), "/"},
		{"/login?next=" + url.QueryEscape(`/\evil`), "/"},
		{"/login?next=" + url.QueryEscape(`\\evil.example`), "/"},
		{"/login?next=" + url.QueryEscape("/mine/../api/me"), "/"},
		{"/login?next=" + url.QueryEscape("/%2F%2Fevil.example"), "/"},
		{"/login?next=" + url.QueryEscape("mine"), "/"},
		{"/login?next=" + url.QueryEscape("/mine#x"), "/"},
		{"/login?next=" + url.QueryEscape("/MINE"), "/"},
		{"/login?next=" + url.QueryEscape("/mine/"), "/"},
		{"/login?next=/api/me", "/"},
		{"/login?next=/vos/health", "/"},
		{"/login?next=/login", "/"},
		{"/login?next=/callback", "/"},
		{"/login?next=/logout", "/"},
		{"/login?next=/foo", "/"},
		{"/login?next=" + url.QueryEscape(long), "/"},
		{"/login?next=" + url.QueryEscape("/mine\x00"), "/"},
		{"/login?next=" + url.QueryEscape("/mine\r\nSet-Cookie: x=y"), "/"},
		{"/login?next=" + url.QueryEscape("/run?year=2025\n"), "/"},
		{"/login?next=" + url.QueryEscape("/run?year=%0d%0a"), "/"},
		{"/login?next=" + url.QueryEscape("/run?year=‮2025"), "/"},
		{"/login?next=" + url.QueryEscape("/run?year=%E2%80%AE"), "/"},
		{"/login?next=" + url.QueryEscape("/run?a;b"), "/"},
		{"/login?next=/mine&next=/run", "/"},
	} {
		t.Run(tc.target, func(t *testing.T) {
			m, core, logs := oidcSetup(t)
			if got := finish(t, m, core, login(t, m, tc.target)); got != tc.want {
				t.Fatalf("Location %q, want %q", got, tc.want)
			}
			if strings.Contains(logs.String(), "next") || strings.Contains(logs.String(), "evil") {
				t.Fatalf("log names the target:\n%s", logs.String())
			}
		})
	}
}

// TestLoginNextPerSignIn: each sign-in keeps its own target; a second
// one does not overwrite that of the first.
func TestLoginNextPerSignIn(t *testing.T) {
	m, core, _ := oidcSetup(t)
	first := login(t, m, "/login?next=/mine")
	second := login(t, m, "/login?next="+url.QueryEscape("/run?year=2025"))
	third := login(t, m, "/login")
	if got := finish(t, m, core, first); got != "/mine" {
		t.Fatalf("first: %q", got)
	}
	if got := finish(t, m, core, third); got != "/" {
		t.Fatalf("third: %q", got)
	}
	if got := finish(t, m, core, second); got != "/run?year=2025" {
		t.Fatalf("second: %q", got)
	}
}

func TestReturnTarget(t *testing.T) {
	for _, tc := range []struct{ in, want string }{
		{"/", "/"},
		{"/numbers?year=2026", "/numbers?year=2026"},
		{"/setup?step=2", "/setup?step=2"},
		{"/import?", "/import"},
		{"/run?" + strings.Repeat("a", maxNextQuery-2) + "=b", "/run?" + strings.Repeat("a", maxNextQuery-2) + "=b"},
		{"/run?" + strings.Repeat("a", maxNextQuery-1) + "=b", ""},
		{"/donors?x=%ZZ", ""},
		{"", ""},
	} {
		if got := returnTarget(tc.in); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.in, got, tc.want)
		}
	}
}
