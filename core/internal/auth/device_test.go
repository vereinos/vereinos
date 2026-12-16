package auth

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

const day = 24 * time.Hour

const androidChrome = "Mozilla/5.0 (Linux; Android 14; Pixel 8) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Mobile Safari/537.36"

// loginWith signs in with the env's passkey, remember as given; mods
// change the finish request (cookie, User-Agent).
func (e *env) loginWith(remember bool, mods ...func(*http.Request)) response {
	e.t.Helper()
	begin := e.request("POST", "/login/begin", nil)
	wantStatus(e.t, begin, http.StatusOK, "")
	cred, err := e.auth.Get(options(e.t, begin))
	if err != nil {
		e.t.Fatal(err)
	}
	body := map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred), "remember": remember}
	return e.request("POST", "/login/finish", body, mods...)
}

// device signs in with a device session and returns its cookie.
func (e *env) device() *http.Cookie {
	e.t.Helper()
	r := e.loginWith(true, header("User-Agent", androidChrome))
	wantStatus(e.t, r, http.StatusOK, "")
	return r.cookie(sessionCookie)
}

// sessionRow returns remember, device_name and expires_at of the session
// with token.
func (e *env) sessionRow(token string) (remember bool, device, expires string) {
	e.t.Helper()
	hash, ok := hashToken(token)
	if !ok {
		e.t.Fatalf("bad token %q", token)
	}
	if err := e.st.DB().QueryRow(`SELECT remember, device_name, expires_at FROM sessions WHERE token_hash = ?`, hash[:]).
		Scan(&remember, &device, &expires); err != nil {
		e.t.Fatal(err)
	}
	return remember, device, expires
}

func TestLoginRemember(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	start := e.clock.now()

	r := e.loginWith(true, header("User-Agent", androidChrome))
	wantStatus(t, r, http.StatusOK, "")
	c := r.cookie(sessionCookie)
	if c == nil || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("cookie = %+v", c)
	}
	// The cookie lasts until the earlier end: 90 days idle.
	if c.MaxAge != int(DeviceIdleTimeout/time.Second) {
		t.Fatalf("Max-Age = %d, want %d", c.MaxAge, int(DeviceIdleTimeout/time.Second))
	}
	remember, device, expires := e.sessionRow(c.Value)
	if !remember || device != "Android · Chrome" || expires != formatTime(start.Add(DeviceMaxSinceConfirm)) {
		t.Fatalf("session = %v %q %s", remember, device, expires)
	}

	plain := e.loginWith(false, header("User-Agent", androidChrome))
	wantStatus(t, plain, http.StatusOK, "")
	pc := plain.cookie(sessionCookie)
	if pc.MaxAge != int(AbsoluteTimeout/time.Second) {
		t.Fatalf("normal Max-Age = %d", pc.MaxAge)
	}
	if remember, device, _ := e.sessionRow(pc.Value); remember || device != "" {
		t.Fatalf("normal session = %v %q", remember, device)
	}

	got := e.actions()
	want := []string{"user/" + id + " auth.login principal/" + id + " remember=true", "user/" + id + " auth.login principal/" + id + " remember=false"}
	if !slices.Equal(got[len(got)-2:], want) {
		t.Fatalf("audit = %q", got)
	}
	for _, en := range e.entries("auth.") {
		for k, v := range en.Details {
			if strings.Contains(v, "Pixel") || strings.Contains(v, c.Value) || strings.Contains(k, "agent") {
				t.Fatalf("audit entry %s holds %s=%s", en.Action, k, v)
			}
		}
	}
}

// Acceptance 3: 90 days from the last use, at most 180 days from the last
// confirmation; a confirmation moves that end.
func TestDeviceSessionLifetime(t *testing.T) {
	type step struct {
		after  time.Duration // since the previous step
		reauth bool          // confirm with the passkey before identifying
		valid  bool
	}
	for _, tc := range []struct {
		name  string
		steps []step
	}{
		{"89 days without use", []step{{after: 89 * day, valid: true}}},
		{"90 days without use", []step{{after: 90 * day}}},
		{"use moves the end", []step{{after: 60 * day, valid: true}, {after: 89 * day, valid: true}, {after: 90 * day}}},
		{"180 days since the sign-in", []step{{after: 80 * day, valid: true}, {after: 80 * day, valid: true}, {after: 20*day - time.Second, valid: true}, {after: time.Second}}},
		{"confirmation moves the cap", []step{{after: 80 * day, valid: true}, {after: 80 * day, reauth: true, valid: true}, {after: 80 * day, valid: true},
			{after: 80 * day, valid: true}, {after: 20*day - time.Second, valid: true}, {after: time.Second}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			_, id := e.setup()
			c := e.device()
			for i, s := range tc.steps {
				e.clock.advance(s.after)
				if s.reauth {
					e.reauth(c)
				}
				got, err := e.identify(c)
				if s.valid && (err != nil || got != id) {
					t.Fatalf("step %d: Identify = %q, %v; want valid", i, got, err)
				}
				if !s.valid && !errors.Is(err, access.ErrUnauthenticated) {
					t.Fatalf("step %d: Identify = %q, %v; want ErrUnauthenticated", i, got, err)
				}
			}
		})
	}
}

// E2 of the maintainer: 90 days for every account, admins too.
func TestDeviceSessionSameForAdmins(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	e.exec(`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, 'admin', '2026-10-22T09:00:00Z')`, id)
	c := e.device()
	e.clock.advance(89 * day)
	if got, err := e.identify(c); err != nil || got != id {
		t.Fatalf("admin after 89 days: %q, %v", got, err)
	}
}

// Acceptance 1 and 2 at the level of the service: a session from before
// 0041 (remember 0, no rotation) keeps 2 h idle and 12 h at most.
func TestOldSessionKeepsNormalTimeouts(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	e.exec(`UPDATE sessions SET remember = 0, device_name = '', rotated_at = '', prev_token_hash = NULL, prev_valid_until = ''`)
	for range 6 {
		e.clock.advance(IdleTimeout - time.Minute)
		if got, err := e.identify(c); err != nil || got != id {
			t.Fatalf("Identify = %q, %v", got, err)
		}
	}
	e.clock.advance(AbsoluteTimeout - 6*(IdleTimeout-time.Minute))
	if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("after 12 h: %v", err)
	}
}

// Acceptance 5 inside the package: a device session is fresh for
// ReauthWindow only; locking and deleting an account need a new
// confirmation, after which they work.
func TestDeviceSessionNeedsFreshConfirmation(t *testing.T) {
	e := newLockEnv(t)
	e.addAccount(accK, memberA)
	e.addAccount(accL, memberB)
	c := e.device()
	identify := func() access.Principal {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/members", nil)
		withCookie(c)(req)
		p, err := e.svc.Identify(req)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	if !identify().Fresh {
		t.Fatal("new device session not fresh")
	}
	e.clock.advance(ReauthWindow)
	if identify().Fresh {
		t.Fatal("device session fresh after ReauthWindow")
	}
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, c), http.StatusForbidden, "reauth_required")
	wantStatus(t, e.accounts("DELETE", "/"+accL, nil, c), http.StatusForbidden, "reauth_required")
	e.reauth(c)
	wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, c), http.StatusOK, "")
	wantStatus(t, e.accounts("DELETE", "/"+accL, nil, c), http.StatusNoContent, "")
}

// Acceptance 7: a sign-in never takes over a cookie it came with.
func TestLoginEndsPreviousSession(t *testing.T) {
	for _, remember := range []bool{false, true} {
		e := newEnv(t)
		c, id := e.setup()
		r := e.loginWith(remember, withCookie(c))
		wantStatus(t, r, http.StatusOK, "")
		nc := r.cookie(sessionCookie)
		if nc == nil || nc.Value == c.Value {
			t.Fatalf("remember %v: sign-in kept the token", remember)
		}
		if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("remember %v: old session survived: %v", remember, err)
		}
		if e.count("sessions") != 1 {
			t.Fatalf("remember %v: sessions = %d", remember, e.count("sessions"))
		}
		if got := e.actions(); !slices.Contains(got, "user/"+id+" auth.logout principal/"+id+" reason=new_sign_in") {
			t.Fatalf("audit = %q", got)
		}
	}

	// A cookie of another account or an unknown one changes nothing else.
	e := newEnv(t)
	e.setup()
	wantStatus(t, e.loginWith(true, withCookie(&http.Cookie{Name: sessionCookie, Value: strings.Repeat("A", 43)})), http.StatusOK, "")
	if e.count("sessions") != 2 {
		t.Fatalf("sessions = %d, want setup and sign-in", e.count("sessions"))
	}
}

// Only the passkey sign-in makes a device session; the other ways ignore
// remember or refuse it as an unknown field.
func TestRememberOnlyOnPasskeySignIn(t *testing.T) {
	e := newEnv(t)
	begin := e.setupBegin("Erika")
	cred, err := e.auth.Create(options(t, begin))
	if err != nil {
		t.Fatal(err)
	}
	r := e.request("POST", "/setup/finish", map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred), "remember": true})
	wantStatus(t, r, http.StatusBadRequest, "invalid_body")
	c, _ := e.setup()
	if remember, _, _ := e.sessionRow(c.Value); remember {
		t.Fatal("setup made a device session")
	}
}

func TestDeviceName(t *testing.T) {
	for _, tc := range []struct{ ua, want string }{
		{androidChrome, "Android · Chrome"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Mobile/15E148 Safari/604.1", "iPhone · Safari"},
		{"Mozilla/5.0 (iPhone; CPU iPhone OS 18_1 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) CriOS/130.0 Mobile/15E148 Safari/604.1", "iPhone · Chrome"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64; rv:132.0) Gecko/20100101 Firefox/132.0", "Windows · Firefox"},
		{"Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/130.0.0.0 Safari/537.36 Edg/130.0.0.0", "Windows · Edge"},
		{"Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.1 Safari/605.1.15", "macOS · Safari"},
		{"Mozilla/5.0 (Linux; Android 14; SAMSUNG SM-S918B) AppleWebKit/537.36 (KHTML, like Gecko) SamsungBrowser/26.0 Chrome/122.0.0.0 Mobile Safari/537.36", "Android · Samsung Internet"},
		{"Mozilla/5.0 (X11; Linux x86_64; rv:132.0) Gecko/20100101 Firefox/132.0", "Linux · Firefox"},
		{"curl/8.5.0", ""},
		{"", ""},
		{"Windows", "Windows"},
	} {
		if got := deviceName(tc.ua); got != tc.want {
			t.Errorf("deviceName(%q) = %q, want %q", tc.ua, got, tc.want)
		}
	}
}

// Acceptance 10: a long, odd User-Agent reaches neither the database nor
// the log, only a label of the allowlist.
func TestUserAgentNotStored(t *testing.T) {
	e := newEnv(t)
	e.setup()
	const marker = "Zq9xMarker"
	ua := "Mozilla/5.0 (Linux; Android 14; " + marker + " Build/\x01'; DROP TABLE sessions;--) " + strings.Repeat("Ä"+marker, 2000) + " Chrome/1.0"
	r := e.loginWith(true, header("User-Agent", ua))
	wantStatus(t, r, http.StatusOK, "")
	if _, device, _ := e.sessionRow(r.cookie(sessionCookie).Value); device != "Android" {
		t.Fatalf("device_name = %q", device)
	}
	if strings.Contains(e.logs.String(), marker) {
		t.Fatal("User-Agent in the log")
	}
	for _, table := range []string{"sessions", "audit_log"} {
		rows, err := e.st.DB().Query(`SELECT * FROM ` + table)
		if err != nil {
			t.Fatal(err)
		}
		cols, _ := rows.Columns()
		for rows.Next() {
			vals := make([]any, len(cols))
			ptrs := make([]any, len(cols))
			for i := range vals {
				ptrs[i] = &vals[i]
			}
			if err := rows.Scan(ptrs...); err != nil {
				t.Fatal(err)
			}
			for i, v := range vals {
				var b []byte
				switch x := v.(type) {
				case string:
					b = []byte(x)
				case []byte:
					b = x
				}
				if bytes.Contains(b, []byte(marker)) {
					t.Fatalf("%s.%s holds the User-Agent", table, cols[i])
				}
			}
		}
		rows.Close()
	}
}

// rotated sends GET /sessions through RotateCookies like vos-core does.
func (e *env) rotated(c *http.Cookie, mods ...func(*http.Request)) response {
	e.t.Helper()
	return e.send(e.svc.RotateCookies(e.h), "GET", Prefix+"/sessions", nil, append([]func(*http.Request){withCookie(c)}, mods...)...)
}

// Acceptance 6: after a day an activity request gets a new cookie; both
// tokens count until the new one was used and prevTokenGrace after that;
// then the old one ends the session as reuse.
func TestTokenRotation(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	old := e.device()

	r := e.rotated(old)
	wantStatus(t, r, http.StatusOK, "")
	if r.cookie(sessionCookie) != nil {
		t.Fatal("rotated before a day")
	}
	e.clock.advance(DeviceRotateInterval)
	// Not activity: no rotation.
	if r := e.rotated(old, header("Sec-Fetch-Site", "same-site")); r.cookie(sessionCookie) != nil {
		t.Fatal("a request that is no activity rotated")
	}
	r = e.rotated(old)
	wantStatus(t, r, http.StatusOK, "")
	nc := r.cookie(sessionCookie)
	if nc == nil || nc.Value == old.Value || !nc.HttpOnly || !nc.Secure || nc.SameSite != http.SameSiteStrictMode {
		t.Fatalf("rotation cookie = %+v", nc)
	}
	// Parallel requests with the old token: still valid, no second rotation.
	for range 2 {
		r := e.rotated(old)
		wantStatus(t, r, http.StatusOK, "")
		if r.cookie(sessionCookie) != nil {
			t.Fatal("rotated twice")
		}
	}
	e.clock.advance(time.Hour)
	if got, err := e.identify(old); err != nil || got != id {
		t.Fatalf("old token before the new one was used: %q, %v", got, err)
	}
	// First use of the new token starts the grace.
	if got, err := e.identify(nc); err != nil || got != id {
		t.Fatalf("new token: %q, %v", got, err)
	}
	e.clock.advance(prevTokenGrace - time.Second)
	if got, err := e.identify(old); err != nil || got != id {
		t.Fatalf("old token within the grace: %q, %v", got, err)
	}
	e.clock.advance(time.Second)
	wantStatus(t, e.rotated(old), http.StatusUnauthorized, "")
	if _, err := e.identify(nc); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("new token after reuse: %v", err)
	}
	if e.count("sessions") != 1 { // the setup session
		t.Fatalf("sessions = %d", e.count("sessions"))
	}
	reuse := e.entries(actionSessionReuse)
	if len(reuse) != 1 || len(reuse[0].Details) != 1 || reuse[0].Details["session"] == "" || reuse[0].Target.ID != id {
		t.Fatalf("reuse entries = %+v", reuse)
	}
}

// A lost answer: the new token never arrives, so the old one keeps
// working and rotates again a day later.
func TestRotationAfterLostCookie(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	old := e.device()
	e.clock.advance(DeviceRotateInterval)
	if e.rotated(old).cookie(sessionCookie) == nil {
		t.Fatal("no rotation")
	}
	e.clock.advance(DeviceRotateInterval)
	r := e.rotated(old)
	nc := r.cookie(sessionCookie)
	if nc == nil {
		t.Fatal("old token did not rotate again")
	}
	if got, err := e.identify(nc); err != nil || got != id {
		t.Fatalf("second new token: %q, %v", got, err)
	}
}

// A confirmation moves ExpiresAt; the next activity request hands out a
// cookie that lasts as long.
func TestRotationAfterConfirmation(t *testing.T) {
	e := newEnv(t)
	e.setup()
	c := e.device()
	e.clock.advance(time.Hour)
	e.reauth(c)
	e.clock.advance(time.Second)
	if e.rotated(c).cookie(sessionCookie) == nil {
		t.Fatal("no new cookie after the confirmation")
	}
}

// A normal session and a Bearer token never rotate; without
// RotateCookies nothing rotates either.
func TestNoRotation(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	e.clock.advance(DeviceRotateInterval)
	if e.rotated(c).cookie(sessionCookie) != nil {
		t.Fatal("normal session rotated")
	}
	d := e.device()
	e.clock.advance(DeviceRotateInterval)
	wantStatus(t, e.request("GET", "/sessions", nil, withCookie(d)), http.StatusOK, "")
	if hash, _ := hashToken(d.Value); !e.hasToken(hash) {
		t.Fatal("rotated without the hook")
	}
	if e.rotated(&http.Cookie{Name: sessionCookie, Value: d.Value}, withBearer(d.Value)).cookie(sessionCookie) != nil {
		t.Fatal("Bearer request rotated")
	}
}

func (e *env) hasToken(hash [32]byte) bool {
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM sessions WHERE token_hash = ?`, hash[:]).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n == 1
}

// The hook adds the cookie before the first byte and also when the
// handler writes nothing; once the answer started, no rotation happens.
func TestRotateCookiesWriter(t *testing.T) {
	e := newEnv(t)
	e.setup()
	c := e.device()
	e.clock.advance(DeviceRotateInterval)
	for _, tc := range []struct {
		name   string
		before func(http.ResponseWriter)
		want   bool
	}{
		{"nothing written", nil, true},
		{"after the answer started", func(w http.ResponseWriter) { w.WriteHeader(http.StatusOK) }, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := e.svc.RotateCookies(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if tc.before != nil {
					tc.before(w)
				}
				if _, err := e.svc.Identify(r); err != nil {
					t.Fatal(err)
				}
				if _, ok := w.(http.Flusher); !ok {
					t.Fatal("writer is no Flusher")
				}
			}))
			req := httptest.NewRequest("GET", "/", nil)
			withCookie(c)(req)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			var got *http.Cookie
			for _, rc := range rec.Result().Cookies() {
				if rc.Name == sessionCookie {
					got = rc
				}
			}
			if (got != nil) != tc.want {
				t.Fatalf("cookie = %v, want %v", got, tc.want)
			}
			if got != nil {
				c = got
				e.clock.advance(DeviceRotateInterval)
			}
		})
	}
}

// Signing out when a rotation is due: the answer carries only the cookie
// that deletes the session, not a new token on top of it.
func TestSignOutAfterRotationIntervalOnlyClears(t *testing.T) {
	for _, tc := range []struct {
		name   string
		method string
		path   func(e *env, c *http.Cookie) string
	}{
		{"logout", "POST", func(*env, *http.Cookie) string { return "/logout" }},
		{"logout-all", "POST", func(*env, *http.Cookie) string { return "/logout-all" }},
		{"revoke own session", "DELETE", func(e *env, c *http.Cookie) string {
			r := e.request("GET", "/sessions", nil, withCookie(c))
			list, _ := r.body["sessions"].([]any)
			for _, it := range list {
				if m := it.(map[string]any); m["current"] == true {
					return "/sessions/" + m["id"].(string)
				}
			}
			e.t.Fatalf("no current session in %v", r.body)
			return ""
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.setup()
			c := e.device()
			e.clock.advance(DeviceRotateInterval)
			path := tc.path(e, c)
			r := e.send(e.svc.RotateCookies(e.h), tc.method, Prefix+path, nil, withCookie(c))
			wantStatus(t, r, http.StatusOK, "")
			var got []*http.Cookie
			for _, rc := range r.Result().Cookies() {
				if rc.Name == sessionCookie {
					got = append(got, rc)
				}
			}
			if len(got) != 1 || got[0].Value != "" || got[0].MaxAge >= 0 {
				t.Fatalf("session cookies = %+v, want only the deleting one", got)
			}
		})
	}
}

// Acceptance 9 for the service: a top-level navigation of a module of the
// same site to /oidc/authorize is activity of a device session only;
// fetch, <img>, other sites and normal sessions stay as they were.
func TestModuleRenewalActivity(t *testing.T) {
	nav := func(site, mode, dest string) []func(*http.Request) {
		return []func(*http.Request){
			func(r *http.Request) { r.URL.Path = oidc.AuthorizePath },
			header("Sec-Fetch-Site", site), header("Sec-Fetch-Mode", mode), header("Sec-Fetch-Dest", dest),
		}
	}
	for _, tc := range []struct {
		name     string
		remember bool
		mods     []func(*http.Request)
		counts   bool
	}{
		{"device, navigation same-site", true, nav("same-site", "navigate", "document"), true},
		{"device, navigation same-origin", true, nav("same-origin", "navigate", "document"), true},
		{"device, fetch same-site", true, nav("same-site", "cors", "empty"), false},
		{"device, img same-site", true, nav("same-site", "no-cors", "image"), false},
		{"device, iframe same-site", true, nav("same-site", "navigate", "iframe"), false},
		{"device, navigation cross-site", true, nav("cross-site", "navigate", "document"), false},
		{"device, navigation same-site to another path", true, append(nav("same-site", "navigate", "document"),
			func(r *http.Request) { r.URL.Path = "/api/v1/auth/status" }), false},
		{"normal, navigation same-site", false, nav("same-site", "navigate", "document"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			_, id := e.setup()
			r := e.loginWith(tc.remember)
			wantStatus(t, r, http.StatusOK, "")
			c := r.cookie(sessionCookie)
			start := e.lastSeenOf(c.Value)
			e.clock.advance(2 * time.Minute)
			if got, err := e.identify(c, tc.mods...); err != nil || got != id {
				t.Fatalf("Identify = %q, %v", got, err)
			}
			moved := e.lastSeenOf(c.Value) != start
			if moved != tc.counts {
				t.Fatalf("last_seen_at moved = %v, want %v", moved, tc.counts)
			}
		})
	}
}

func TestSessionsListDevices(t *testing.T) {
	e := newEnv(t)
	e.setup()
	d := e.device()
	r := e.request("GET", "/sessions", nil, withCookie(d))
	wantStatus(t, r, http.StatusOK, "")
	list, _ := r.body["sessions"].([]any)
	if len(list) != 2 {
		t.Fatalf("sessions = %v", r.body)
	}
	now := e.clock.now()
	byCurrent := map[bool]map[string]any{}
	for _, it := range list {
		m := it.(map[string]any)
		byCurrent[m["current"].(bool)] = m
	}
	dev, normal := byCurrent[true], byCurrent[false]
	if dev["device_name"] != "Android · Chrome" || dev["remember"] != true || dev["expires_at"] != formatTime(now.Add(DeviceIdleTimeout)) {
		t.Fatalf("device entry = %v", dev)
	}
	if normal["device_name"] != "" || normal["remember"] != false || normal["expires_at"] != formatTime(now.Add(IdleTimeout)) {
		t.Fatalf("normal entry = %v", normal)
	}
}

// Acceptance 8: locking, leaving and recovery end device sessions at
// once.
func TestDeviceSessionsEndOnLockLeaveRecover(t *testing.T) {
	ctx := context.Background()
	t.Run("lock", func(t *testing.T) {
		e := newLockEnv(t)
		e.addAccount(accK, memberA)
		c := e.deviceOf(accK)
		e.reauth(e.admin)
		wantStatus(t, e.accounts("POST", "/"+accK+"/lock", nil, e.admin), http.StatusOK, "")
		if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("device session after lock: %v", err)
		}
		e.wantNoSessions(accK)
	})
	t.Run("leave", func(t *testing.T) {
		e := newLockEnv(t)
		e.addAccount(accK, memberA)
		c := e.deviceOf(accK)
		e.exec(`UPDATE members SET left_on = '2026-10-22' WHERE id = ?`, memberA)
		if n, err := e.svc.LockLeftMembers(ctx); err != nil || n != 1 {
			t.Fatalf("LockLeftMembers = %d, %v", n, err)
		}
		if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("device session after leaving: %v", err)
		}
		e.wantNoSessions(accK)
	})
	t.Run("recover", func(t *testing.T) {
		e := newEnv(t)
		_, id := e.setup()
		c := e.device()
		link, err := IssueRecovery(ctx, e.st, e.log, testOrigin, id, e.clock.now())
		if err != nil {
			t.Fatal(err)
		}
		begin := e.request("POST", "/recover/begin", map[string]string{"token": recoveryToken(t, link)})
		wantStatus(t, e.ceremonyWith(e.auth, "/recover/finish", begin, true, map[string]any{"name": "Neu"}), http.StatusOK, "")
		if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("device session after recovery: %v", err)
		}
	})
}

// deviceOf issues a device session for accountID directly.
func (e *env) deviceOf(accountID string) *http.Cookie {
	e.t.Helper()
	var token string
	err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		var err error
		token, _, err = e.svc.issueDevice(context.Background(), tx, accountID, "iPhone · Safari")
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return &http.Cookie{Name: sessionCookie, Value: token}
}

func (e *env) wantNoSessions(accountID string) {
	e.t.Helper()
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM sessions WHERE account_id = ?`, accountID).Scan(&n); err != nil || n != 0 {
		e.t.Fatalf("sessions of %s = %d, %v", accountID, n, err)
	}
}

func TestPurgeExpiredDeviceSessions(t *testing.T) {
	e := newEnv(t)
	e.setup() // normal session, idle after 2 h
	d := e.device()
	e.clock.advance(89 * day)
	if n, err := e.svc.PurgeExpired(context.Background()); err != nil || n != 1 {
		t.Fatalf("PurgeExpired after 89 days = %d, %v; want the normal session", n, err)
	}
	if hash, _ := hashToken(d.Value); !e.hasToken(hash) {
		t.Fatal("device session purged before 90 days")
	}
	e.clock.advance(day)
	if n, err := e.svc.PurgeExpired(context.Background()); err != nil || n != 1 {
		t.Fatalf("PurgeExpired after 90 days = %d, %v", n, err)
	}
}
