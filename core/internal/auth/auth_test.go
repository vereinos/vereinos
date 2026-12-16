package auth

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

func TestNewRejectsBadPublicURL(t *testing.T) {
	st := storetest.New(t)
	e := newEnvOn(t, st)
	for _, u := range []string{"", "http://192.168.1.5:8300", "ftp://verein.example", "http://verein.example"} {
		if _, err := New(st, e.log, Options{PublicURL: u}); err == nil {
			t.Errorf("New accepted public_url %q", u)
		}
	}
	if _, err := New(nil, e.log, Options{PublicURL: testOrigin}); err == nil {
		t.Error("New accepted a nil store")
	}
}

func TestSetupCodeOnlyWithoutAccount(t *testing.T) {
	st := storetest.New(t)
	e := newEnvOn(t, st)
	if n := strings.Count(e.logs.String(), "code="); n != 1 || e.code == "" {
		t.Fatalf("setup code logged %d times, want exactly once:\n%s", n, e.logs)
	}
	if !strings.Contains(e.logs.String(), "level=WARN") || !strings.Contains(e.logs.String(), testOrigin+"/einrichten") {
		t.Fatalf("setup code line is not a warning with the setup URL:\n%s", e.logs)
	}
	r := e.request("GET", "/status", nil)
	wantStatus(t, r, http.StatusOK, "")
	if r.body["setup_required"] != true || r.body["authenticated"] != false {
		t.Fatalf("status = %v, want setup_required and not authenticated", r.body)
	}
	if r.body["public_origin"] != testOrigin {
		t.Fatalf("public_origin = %v, want %q", r.body["public_origin"], testOrigin)
	}

	e.setup()

	// A restart with an account: no code, setup answers 409.
	again := newEnvOn(t, st)
	if again.code != "" || again.logs.Len() != 0 {
		t.Fatalf("restart with account logged:\n%s", again.logs)
	}
	r = again.request("GET", "/status", nil)
	if r.body["setup_required"] != false {
		t.Fatalf("status = %v, want setup_required false", r.body)
	}
	wantStatus(t, again.request("POST", "/setup/begin", map[string]string{"code": e.code, "display_name": "X"}), http.StatusConflict, "setup_done")
	wantStatus(t, again.request("POST", "/setup/finish", map[string]any{"ceremony": "x", "credential": map[string]any{}}), http.StatusConflict, "setup_done")
}

func TestSetupCodeFormat(t *testing.T) {
	_, code := newBootstrap(time.Now())
	if len(code) != 23 || strings.Count(code, "-") != 3 || !codePattern.MatchString("code="+code) {
		t.Fatalf("code %q is not four groups of five base32 characters", code)
	}
	b, code := newBootstrap(time.Now())
	for _, variant := range []string{code, strings.ToLower(code), strings.ReplaceAll(code, "-", ""), strings.ReplaceAll(code, "-", " ")} {
		if ok, _ := b.check(variant, time.Now()); !ok {
			t.Errorf("code variant %q rejected", variant)
		}
	}
}

func TestSetup(t *testing.T) {
	e := newEnv(t)
	begin := e.setupBegin("  Erika  ")
	var opts struct {
		RP struct {
			ID string `json:"id"`
		} `json:"rp"`
		User struct {
			ID          string `json:"id"`
			Name        string `json:"name"`
			DisplayName string `json:"displayName"`
		} `json:"user"`
		AuthenticatorSelection struct {
			ResidentKey      string `json:"residentKey"`
			UserVerification string `json:"userVerification"`
		} `json:"authenticatorSelection"`
		Attestation string `json:"attestation"`
	}
	if err := json.Unmarshal(options(t, begin), &opts); err != nil {
		t.Fatal(err)
	}
	if opts.RP.ID != "localhost" || opts.AuthenticatorSelection.ResidentKey != "required" ||
		opts.AuthenticatorSelection.UserVerification != "required" || opts.Attestation != "none" ||
		opts.User.DisplayName != "Erika" {
		t.Fatalf("creation options = %+v", opts)
	}
	handle, _ := base64.RawURLEncoding.DecodeString(opts.User.ID)

	r := e.finish("/setup/finish", begin, true)
	wantStatus(t, r, http.StatusOK, "")
	c := r.cookie(sessionCookie)
	if c == nil || !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
		t.Fatalf("session cookie = %+v, want HttpOnly, Secure, SameSite=Strict, Path=/, no Domain", c)
	}
	if c.MaxAge != int(AbsoluteTimeout/time.Second) {
		t.Errorf("cookie Max-Age = %d, want %d", c.MaxAge, int(AbsoluteTimeout/time.Second))
	}
	acc := r.body["account"].(map[string]any)
	id := acc["id"].(string)
	if acc["display_name"] != "Erika" || string(handle) != id {
		t.Fatalf("account = %v, user handle %q", acc, handle)
	}
	if got, err := e.identify(c); err != nil || got != id {
		t.Fatalf("Identify = %q, %v; want %q", got, err, id)
	}
	if e.count("accounts") != 1 || e.count("passkeys") != 1 || e.count("sessions") != 1 {
		t.Fatalf("accounts/passkeys/sessions = %d/%d/%d, want 1/1/1", e.count("accounts"), e.count("passkeys"), e.count("sessions"))
	}
	want := []string{"user/" + id + " auth.setup principal/" + id, "user/" + id + " auth.passkey_add principal/" + id}
	if got := e.actions(); !slices.Equal(got, want) {
		t.Fatalf("audit = %q, want %q", got, want)
	}

	// Only the hash of the token is stored.
	raw, _ := base64.RawURLEncoding.DecodeString(c.Value)
	sum := sha256.Sum256(raw)
	var stored []byte
	if err := e.st.DB().QueryRow(`SELECT token_hash FROM sessions`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if string(stored) != string(sum[:]) || strings.Contains(string(stored), c.Value) {
		t.Fatal("sessions.token_hash is not SHA-256 of the token")
	}

	r = e.request("GET", "/status", nil, withCookie(c))
	if r.body["setup_required"] != false || r.body["authenticated"] != true || r.str("expires_at") == "" {
		t.Fatalf("status after setup = %v", r.body)
	}
	// The code is used up.
	wantStatus(t, e.request("POST", "/setup/begin", map[string]string{"code": e.code, "display_name": "X"}), http.StatusConflict, "setup_done")
}

// Every allowed public_url is a secure context, so the session cookie
// always carries the __Host- prefix: a module host under the same parent
// domain cannot set or shadow it.
func TestSetupCookie(t *testing.T) {
	for _, pub := range []string{"https://verein.example", "http://localhost:8300", "http://verein.localhost:8300"} {
		t.Run(pub, func(t *testing.T) {
			e := newEnv(t, func(o *Options) { o.PublicURL = pub })
			c, _ := e.setup()
			if c == nil || c.Name != "__Host-vos_session" || !c.Secure || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode || c.Path != "/" || c.Domain != "" {
				t.Fatalf("cookie = %+v, want __Host-vos_session, Secure, HttpOnly, SameSite=Strict, Path=/, no Domain", c)
			}
		})
	}
}

// With public_url http://<name>.localhost the core binds passkeys to the
// host name; only its own origin may write.
func TestSetupLocalhostSubdomain(t *testing.T) {
	const pub = "http://verein.localhost:8300"
	e := newEnv(t, func(o *Options) { o.PublicURL = pub })
	var opts struct {
		RP struct {
			ID string `json:"id"`
		} `json:"rp"`
	}
	if err := json.Unmarshal(options(t, e.setupBegin("Erika")), &opts); err != nil {
		t.Fatal(err)
	}
	if opts.RP.ID != "verein.localhost" {
		t.Fatalf("RP ID = %q, want verein.localhost", opts.RP.ID)
	}
	c, _ := e.setup()
	if c == nil || c.Name != "__Host-vos_session" {
		t.Fatalf("cookie = %+v, want __Host-vos_session", c)
	}
	for origin, want := range map[string]bool{
		pub:                                      true,
		"http://localhost:8300":                  false,
		"http://imkerei-x.verein.localhost:8300": false,
		"http://verein.localhost":                false,
	} {
		r := httptest.NewRequest(http.MethodPost, "/", nil)
		r.Header.Set("Origin", origin)
		if got := e.svc.sameOrigin(r); got != want {
			t.Errorf("sameOrigin(%q) = %v, want %v", origin, got, want)
		}
	}
}

// A request with more than one session cookie counts as signed out, in
// either order: a planted cookie must neither replace nor shadow the real
// one. The pre-update name vos_session is ignored.
func TestSessionCookieDuplicate(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	if c == nil {
		t.Fatal("no session cookie")
	}
	other := &http.Cookie{Name: sessionCookie, Value: "x"}
	for _, tc := range []struct {
		name    string
		cookies []*http.Cookie
		want    bool
	}{
		{"one", []*http.Cookie{c}, true},
		{"real first", []*http.Cookie{c, other}, false},
		{"planted first", []*http.Cookie{other, c}, false},
		{"real twice", []*http.Cookie{c, c}, false},
		{"old name", []*http.Cookie{{Name: "vos_session", Value: c.Value}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mods := make([]func(*http.Request), 0, len(tc.cookies))
			for _, ck := range tc.cookies {
				mods = append(mods, withCookie(ck))
			}
			r := e.request("GET", "/status", nil, mods...)
			if got := r.body["authenticated"] == true; got != tc.want {
				t.Fatalf("authenticated = %v, want %v: %s", r.body["authenticated"], tc.want, r.Body)
			}
		})
	}
}

func TestSetupCodeRejected(t *testing.T) {
	cases := []struct {
		name string
		prep func(e *env) string // returns the code to send
	}{
		{"wrong", func(e *env) string { return "AAAAA-AAAAA-AAAAA-AAAAA" }},
		{"empty", func(e *env) string { return "" }},
		{"expired", func(e *env) string { e.clock.advance(bootstrapTTL); return e.code }},
		{"used up", func(e *env) string {
			_, id := e.setup()
			// Without an account the code would be asked for again.
			if _, err := e.st.DB().Exec(`DELETE FROM accounts WHERE id = ?`, id); err != nil {
				e.t.Fatal(err)
			}
			return e.code
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			code := tc.prep(e)
			r := e.request("POST", "/setup/begin", map[string]string{"code": code, "display_name": "Erika"})
			wantStatus(t, r, http.StatusUnauthorized, "invalid_code")
		})
	}
}

func TestSetupCodeExpiresWhileCeremonyOpen(t *testing.T) {
	e := newEnv(t)
	e.clock.advance(bootstrapTTL - 3*time.Minute)
	begin := e.setupBegin("Erika")
	e.clock.advance(3 * time.Minute) // the ceremony is still valid
	wantStatus(t, e.finish("/setup/finish", begin, true), http.StatusUnauthorized, "invalid_code")
	if e.count("accounts") != 0 {
		t.Fatal("account created with an expired code")
	}
}

func TestSetupCodeLocksAfterFiveFailures(t *testing.T) {
	e := newEnv(t)
	for i := range maxBootstrapFailures {
		r := e.request("POST", "/setup/begin", map[string]string{"code": "AAAAA-AAAAA-AAAAA-AAAAA", "display_name": "Erika"})
		wantStatus(t, r, http.StatusUnauthorized, "invalid_code")
		locked := slices.Contains(e.actions(), "system/auth auth.bootstrap_locked failures=5")
		if locked != (i == maxBootstrapFailures-1) {
			t.Fatalf("after %d failures: locked entry = %v", i+1, locked)
		}
	}
	wantStatus(t, e.request("POST", "/setup/begin", map[string]string{"code": e.code, "display_name": "Erika"}), http.StatusUnauthorized, "invalid_code")
	if got := e.actions(); len(got) != 1 {
		t.Fatalf("audit = %q, want only the lock entry", got)
	}
}

func TestSetupDisplayName(t *testing.T) {
	cases := []struct {
		name, in, code string
	}{
		{"empty", "", "required"},
		{"blank", "   ", "required"},
		{"too long", strings.Repeat("x", 65), "too_long"},
		{"control", "Eri\nka", "invalid_chars"},
		{"zero width", "Eri​ka", "invalid_chars"},
		{"no letter", "---", "invalid_chars"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			r := e.request("POST", "/setup/begin", map[string]string{"code": e.code, "display_name": tc.in})
			wantStatus(t, r, http.StatusBadRequest, "invalid")
			if f, _ := r.body["fields"].(map[string]any); f["display_name"] != tc.code {
				t.Fatalf("fields = %v, want display_name=%s", r.body["fields"], tc.code)
			}
		})
	}
	e := newEnv(t)
	e.setupBegin(strings.Repeat("ä", 64))
	e.setupBegin("R2")
}

func TestSetupConcurrentFinishCreatesOneAccount(t *testing.T) {
	for range 5 {
		e := newEnv(t)
		b1, b2 := e.setupBegin("Erika"), e.setupBegin("Max")
		c1, err := e.auth.Create(options(t, b1))
		if err != nil {
			t.Fatal(err)
		}
		c2, err := e.auth.Create(options(t, b2))
		if err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		codes := make([]int, 2)
		for i, p := range []struct {
			b response
			c []byte
		}{{b1, c1}, {b2, c2}} {
			wg.Go(func() {
				codes[i] = e.request("POST", "/setup/finish", map[string]any{"ceremony": p.b.str("ceremony"), "credential": json.RawMessage(p.c)}).Code
			})
		}
		wg.Wait()
		slices.Sort(codes)
		if !slices.Equal(codes, []int{http.StatusOK, http.StatusConflict}) {
			t.Fatalf("statuses = %v, want one 200 and one 409", codes)
		}
		if e.count("accounts") != 1 || e.count("passkeys") != 1 {
			t.Fatalf("accounts/passkeys = %d/%d, want 1/1", e.count("accounts"), e.count("passkeys"))
		}
	}
}

// A setup that loses the race against a parallel one learns that setup is
// done (409), not that its code is wrong (401). The parallel setup is
// simulated at the first clock reading after the initial account check.
func TestSetupLostRaceReportsDone(t *testing.T) {
	tests := []struct {
		name    string
		account bool // whether the parallel setup created an account
		call    func(e *env) error
		want    error
	}{
		{"begin", true, func(e *env) error {
			_, err := e.svc.SetupBegin(context.Background(), e.code, "Max")
			return err
		}, ErrSetupDone},
		{"begin with a wrong code", true, func(e *env) error {
			_, err := e.svc.SetupBegin(context.Background(), "AAAAA-AAAAA-AAAAA-AAAAA", "Max")
			return err
		}, ErrSetupDone},
		{"finish", true, nil, ErrSetupDone},
		{"begin, code gone without account", false, func(e *env) error {
			_, err := e.svc.SetupBegin(context.Background(), e.code, "Max")
			return err
		}, ErrInvalidCode},
		{"finish, code gone without account", false, nil, ErrInvalidCode},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var race atomic.Pointer[func()]
			e := newEnv(t, func(o *Options) {
				now := o.Now
				o.Now = func() time.Time {
					if f := race.Swap(nil); f != nil {
						(*f)()
					}
					return now()
				}
			})
			call := tt.call
			if call == nil {
				b := e.setupBegin("Max")
				cred, err := e.auth.Create(options(t, b))
				if err != nil {
					t.Fatal(err)
				}
				call = func(e *env) error {
					_, err := e.svc.SetupFinish(context.Background(), b.str("ceremony"), cred)
					return err
				}
			}
			won := func() {
				if tt.account {
					if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES ('33333333-3333-4333-8333-333333333333', 'Erika', '2026-10-22T09:00:00Z')`); err != nil {
						t.Error(err)
					}
				}
				e.svc.boot.consume()
			}
			race.Store(&won)
			if err := call(e); !errors.Is(err, tt.want) {
				t.Fatalf("err = %v, want %v", err, tt.want)
			}
			if race.Load() != nil {
				t.Fatal("the parallel setup was not simulated")
			}
		})
	}
}

func TestSetupHookFailureRevertsAccount(t *testing.T) {
	fail := true
	var hooked []string
	e := newEnv(t, func(o *Options) {
		o.FirstAccountHook = func(_ context.Context, id string) error {
			hooked = append(hooked, id)
			if fail {
				return errors.New("roles unavailable")
			}
			return nil
		}
	})
	r := e.finish("/setup/finish", e.setupBegin("Erika"), true)
	wantStatus(t, r, http.StatusInternalServerError, "internal")
	if r.cookie(sessionCookie) != nil || e.count("accounts") != 0 || e.count("passkeys") != 0 || e.count("sessions") != 0 {
		t.Fatal("a failed hook left an account, passkey, session or cookie behind")
	}
	if len(hooked) != 1 {
		t.Fatalf("hook ran %d times", len(hooked))
	}
	if got := e.actions(); len(got) != 3 || got[2] != "system/auth auth.setup_reverted principal/"+hooked[0]+" reason=first_account_hook" {
		t.Fatalf("audit = %q", got)
	}

	// The code still works.
	fail = false
	c, id := e.setup()
	if got, err := e.identify(c); err != nil || got != id || hooked[1] != id {
		t.Fatalf("setup after a failed hook: %q, %v", got, err)
	}
}

func TestLogin(t *testing.T) {
	e := newEnv(t)
	e.auth.Counting = true
	setupCookie, id := e.setup()
	e.clock.advance(time.Hour)

	begin := e.request("POST", "/login/begin", nil)
	wantStatus(t, begin, http.StatusOK, "")
	var opts struct {
		RPID             string `json:"rpId"`
		UserVerification string `json:"userVerification"`
		AllowCredentials []any  `json:"allowCredentials"`
	}
	if err := json.Unmarshal(options(t, begin), &opts); err != nil {
		t.Fatal(err)
	}
	if opts.RPID != "localhost" || opts.UserVerification != "required" || len(opts.AllowCredentials) != 0 {
		t.Fatalf("request options = %+v, want discoverable with user verification", opts)
	}
	r := e.finish("/login/finish", begin, false)
	wantStatus(t, r, http.StatusOK, "")
	c := r.cookie(sessionCookie)
	if c == nil || c.Value == setupCookie.Value {
		t.Fatal("login set no new session cookie")
	}
	if got, err := e.identify(c); err != nil || got != id {
		t.Fatalf("Identify = %q, %v", got, err)
	}
	if e.count("sessions") != 2 {
		t.Fatalf("sessions = %d, want 2", e.count("sessions"))
	}
	var signCount int
	var lastUsed string
	if err := e.st.DB().QueryRow(`SELECT sign_count, last_used_at FROM passkeys`).Scan(&signCount, &lastUsed); err != nil {
		t.Fatal(err)
	}
	if signCount != 1 || lastUsed != formatTime(e.clock.now()) {
		t.Fatalf("sign_count, last_used_at = %d, %q", signCount, lastUsed)
	}
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.login principal/"+id+" remember=false" {
		t.Fatalf("audit = %q", got)
	}
}

func TestLoginFailures(t *testing.T) {
	cases := []struct {
		name   string
		reason string
		run    func(e *env) response
	}{
		{"unknown credential", reasonUnknownCredential, func(e *env) response {
			other := authtest.New(e.origin)
			if _, err := other.Create(fakeCreation("localhost", "11111111-1111-4111-8111-111111111111")); err != nil {
				e.t.Fatal(err)
			}
			e.auth = other
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"credential of another user handle", reasonUnknownCredential, func(e *env) response {
			e.auth.Credentials()[0].UserHandle = []byte("22222222-2222-4222-8222-222222222222")
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"wrong signature", reasonVerification, func(e *env) response {
			e.auth.BadSignature = true
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"no user verification", reasonVerification, func(e *env) response {
			e.auth.UV = false
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"foreign origin", reasonVerification, func(e *env) response {
			e.auth.Origin = "https://evil.example"
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"foreign rp id", reasonVerification, func(e *env) response {
			e.auth.RPID = "evil.example"
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
		{"reused ceremony", reasonCeremony, func(e *env) response {
			begin := e.request("POST", "/login/begin", nil)
			wantStatus(e.t, e.finish("/login/finish", begin, false), http.StatusOK, "")
			return e.finish("/login/finish", begin, false)
		}},
		{"expired ceremony", reasonCeremony, func(e *env) response {
			begin := e.request("POST", "/login/begin", nil)
			e.clock.advance(ceremonyTTL)
			return e.finish("/login/finish", begin, false)
		}},
		{"setup ceremony", reasonCeremony, func(e *env) response {
			begin := e.request("POST", "/login/begin", nil)
			id, err := e.svc.ceremonies.add(ceremony{kind: kindSetup}, e.clock.now())
			if err != nil {
				e.t.Fatal(err)
			}
			begin.body["ceremony"] = id
			return e.finish("/login/finish", begin, false)
		}},
		{"malformed credential", reasonMalformed, func(e *env) response {
			begin := e.request("POST", "/login/begin", nil)
			return e.request("POST", "/login/finish", map[string]any{"ceremony": begin.str("ceremony"), "credential": map[string]any{"id": "x"}})
		}},
		{"counter went back", reasonSignCount, func(e *env) response {
			e.auth.Counting = true
			e.login()
			e.login()
			e.auth.Credentials()[0].SignCount = 0
			return e.finish("/login/finish", e.request("POST", "/login/begin", nil), false)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.setup()
			sessions := e.count("sessions")
			before := len(e.actions())
			r := tc.run(e)
			wantStatus(t, r, http.StatusUnauthorized, "login_failed")
			if r.cookie(sessionCookie) != nil {
				t.Fatal("failed login set a cookie")
			}
			got := e.actions()
			if last := got[len(got)-1]; last != "system/auth auth.login_failed count=1 reason="+tc.reason {
				t.Fatalf("last audit entry = %q, want login_failed reason=%s", last, tc.reason)
			}
			if logins := len(got) - before; tc.name != "reused ceremony" && tc.name != "counter went back" && logins != 1 {
				t.Fatalf("%d audit entries, want 1", logins)
			}
			if tc.name != "reused ceremony" && tc.name != "counter went back" && e.count("sessions") != sessions {
				t.Fatal("failed login created a session")
			}
		})
	}
}

// fakeCreation returns creation options for a credential the core never saw.
func fakeCreation(rpID, userID string) []byte {
	b, _ := json.Marshal(map[string]any{
		"challenge":        base64.RawURLEncoding.EncodeToString([]byte("0123456789abcdef")),
		"rp":               map[string]string{"id": rpID},
		"user":             map[string]string{"id": base64.RawURLEncoding.EncodeToString([]byte(userID))},
		"pubKeyCredParams": []map[string]any{{"type": "public-key", "alg": -7}},
	})
	return b
}

func TestIdentify(t *testing.T) {
	cases := []struct {
		name   string
		steps  []time.Duration // advance and touch the session after each step
		after  time.Duration   // final advance before the check
		cookie func(c *http.Cookie) *http.Cookie
		req    func(r *http.Request)
		ok     bool
	}{
		{name: "valid", ok: true},
		{name: "no cookie", cookie: func(*http.Cookie) *http.Cookie { return nil }},
		{name: "unknown token", cookie: func(c *http.Cookie) *http.Cookie {
			return &http.Cookie{Name: c.Name, Value: base64.RawURLEncoding.EncodeToString(make([]byte, 32))}
		}},
		{name: "malformed token", cookie: func(c *http.Cookie) *http.Cookie { return &http.Cookie{Name: c.Name, Value: "x"} }},
		{name: "token in other cookie", cookie: func(c *http.Cookie) *http.Cookie { return &http.Cookie{Name: "other", Value: c.Value} }},
		{name: "idle just under 2h", after: IdleTimeout - time.Second, ok: true},
		{name: "idle 2h", after: IdleTimeout},
		{name: "active for 11h59", steps: repeat(time.Hour, 11), after: 59 * time.Minute, ok: true},
		{name: "active for 12h", steps: repeat(time.Hour, 12)},
		{name: "unsafe method from foreign origin", req: func(r *http.Request) {
			r.Method = http.MethodPost
			r.Header.Set("Origin", "https://evil.example")
		}},
		{name: "unsafe method cross-site without origin", req: func(r *http.Request) {
			r.Method = http.MethodDelete
			r.Header.Set("Sec-Fetch-Site", "cross-site")
		}},
		{name: "unsafe method same origin", ok: true, req: func(r *http.Request) {
			r.Method = http.MethodPatch
			r.Header.Set("Origin", testOrigin)
		}},
		{name: "unsafe method same-origin fetch", ok: true, req: func(r *http.Request) {
			r.Method = http.MethodPut
			r.Header.Set("Sec-Fetch-Site", "same-origin")
		}},
		{name: "unsafe method without browser headers", ok: true, req: func(r *http.Request) { r.Method = http.MethodPost }},
		{name: "foreign origin on GET", ok: true, req: func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c, id := e.setup()
			for _, d := range tc.steps {
				e.clock.advance(d)
				_, _ = e.identify(c)
			}
			e.clock.advance(tc.after)
			if tc.cookie != nil {
				c = tc.cookie(c)
			}
			var mods []func(*http.Request)
			if tc.req != nil {
				mods = append(mods, tc.req)
			}
			got, err := e.identify(c, mods...)
			if tc.ok {
				if err != nil || got != id {
					t.Fatalf("Identify = %q, %v; want %q", got, err, id)
				}
				return
			}
			if !errors.Is(err, access.ErrUnauthenticated) || got != "" {
				t.Fatalf("Identify = %q, %v; want ErrUnauthenticated", got, err)
			}
		})
	}
}

// The principal carries the sign-in time of the session (auth_time for
// modules), not the time of the request.
func TestIdentifySignedInAt(t *testing.T) {
	e := newEnv(t)
	signedIn := e.clock.now()
	c, _ := e.setup()
	e.clock.advance(90 * time.Minute)
	req := httptest.NewRequest("GET", "/api/v1/members", nil)
	withCookie(c)(req)
	p, err := e.svc.Identify(req)
	if err != nil || !p.SignedInAt.Equal(signedIn) {
		t.Fatalf("SignedInAt = %v (%v), want %v", p.SignedInAt, err, signedIn)
	}
}

func repeat(d time.Duration, n int) []time.Duration {
	out := make([]time.Duration, n)
	for i := range out {
		out[i] = d
	}
	return out
}

func TestIdentifyWritesLastSeenAtMostOncePerMinute(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	lastSeen := func() string {
		var s string
		if err := e.st.DB().QueryRow(`SELECT last_seen_at FROM sessions`).Scan(&s); err != nil {
			t.Fatal(err)
		}
		return s
	}
	start := lastSeen()
	e.clock.advance(59 * time.Second)
	if _, err := e.identify(c); err != nil || lastSeen() != start {
		t.Fatalf("last_seen_at written within a minute (%v)", err)
	}
	e.clock.advance(time.Second)
	if _, err := e.identify(c); err != nil || lastSeen() != formatTime(e.clock.now()) {
		t.Fatalf("last_seen_at not written after a minute (%v)", err)
	}
}

// lastSeenOf returns last_seen_at of the session with the given token.
func (e *env) lastSeenOf(token string) string {
	e.t.Helper()
	hash, ok := hashToken(token)
	if !ok {
		e.t.Fatalf("bad token %q", token)
	}
	var s string
	if err := e.st.DB().QueryRow(`SELECT last_seen_at FROM sessions WHERE token_hash = ?`, hash[:]).Scan(&s); err != nil {
		e.t.Fatal(err)
	}
	return s
}

func header(name, value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(name, value) }
}

// Only requests of the person count as activity: the core's own pages
// (same-origin), the person's own navigation (none) and clients without
// fetch metadata unless a foreign Origin marks another page. Every
// request is identified all the same while the session is valid.
func TestIdentifyActivity(t *testing.T) {
	const foreign = "https://imkerei-k7m2qx9a.verein.example"
	for _, tc := range []struct {
		name   string
		cli    bool
		mods   []func(*http.Request)
		counts bool
	}{
		{name: "same-origin", mods: []func(*http.Request){header("Sec-Fetch-Site", "same-origin")}, counts: true},
		{name: "none", mods: []func(*http.Request){header("Sec-Fetch-Site", "none")}, counts: true},
		{name: "same-site", mods: []func(*http.Request){header("Sec-Fetch-Site", "same-site")}},
		{name: "cross-site", mods: []func(*http.Request){header("Sec-Fetch-Site", "cross-site")}},
		{name: "unknown value", mods: []func(*http.Request){header("Sec-Fetch-Site", "same-planet")}},
		{name: "missing", counts: true},
		{name: "missing, foreign origin", mods: []func(*http.Request){header("Origin", foreign)}},
		{name: "missing, own origin", mods: []func(*http.Request){header("Origin", testOrigin)}, counts: true},
		// The own Origin does not outweigh what Sec-Fetch-Site says.
		{name: "same-site, own origin", mods: []func(*http.Request){header("Sec-Fetch-Site", "same-site"), header("Origin", testOrigin)}},
		{name: "bearer without headers", cli: true, counts: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c, id := e.setup()
			token, mods := c.Value, append([]func(*http.Request){}, tc.mods...)
			if tc.cli {
				token = e.cliLogin(e.cliCode(c)).str("token")
				mods = append(mods, withBearer(token))
				c = nil
			}
			start := e.lastSeenOf(token)
			e.clock.advance(2 * time.Minute)
			if got, err := e.identify(c, mods...); err != nil || got != id {
				t.Fatalf("Identify = %q, %v; want %q", got, err, id)
			}
			got := e.lastSeenOf(token)
			if tc.counts && got != formatTime(e.clock.now()) {
				t.Fatalf("last_seen_at = %s, want %s", got, formatTime(e.clock.now()))
			}
			if !tc.counts && got != start {
				t.Fatalf("last_seen_at moved from %s to %s", start, got)
			}
		})
	}
}

// Requests that are no activity cannot hold off the idle timeout, however
// many there are; afterwards even the core's own request is turned away.
func TestForeignRequestsDoNotHoldOffIdleTimeout(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	start := e.lastSeenOf(c.Value)
	foreign := []func(*http.Request){
		header("Sec-Fetch-Site", "same-site"),
		header("Sec-Fetch-Site", "cross-site"),
		header("Sec-Fetch-Site", "same-planet"),
		header("Origin", "https://imkerei-k7m2qx9a.verein.example"),
	}
	for _, mod := range foreign {
		e.clock.advance(IdleTimeout/time.Duration(len(foreign)) - time.Second)
		if got, err := e.identify(c, mod); err != nil || got != id {
			t.Fatalf("Identify = %q, %v; want %q", got, err, id)
		}
	}
	if got := e.lastSeenOf(c.Value); got != start {
		t.Fatalf("last_seen_at moved from %s to %s", start, got)
	}
	e.clock.advance(time.Duration(len(foreign)) * time.Second)
	if _, err := e.identify(c, header("Sec-Fetch-Site", "same-origin")); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("Identify after IdleTimeout = %v; want ErrUnauthenticated", err)
	}
}

func TestIdentifyDatabaseError(t *testing.T) {
	st := storetest.New(t)
	e := newEnvOn(t, st)
	c, _ := e.setup()
	if err := st.DB().Close(); err != nil {
		t.Fatal(err)
	}
	_, err := e.identify(c)
	if err == nil || errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("Identify on a closed database = %v, want another error", err)
	}
}

func TestLogout(t *testing.T) {
	e := newEnv(t)
	c1, id := e.setup()
	c2 := e.login()

	r := e.request("POST", "/logout", nil, withCookie(c1))
	wantStatus(t, r, http.StatusOK, "")
	if cl := r.cookie(sessionCookie); cl == nil || cl.MaxAge >= 0 {
		t.Fatalf("logout did not clear the cookie: %+v", cl)
	}
	if _, err := e.identify(c1); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("logged out session still valid: %v", err)
	}
	if got, err := e.identify(c2); err != nil || got != id {
		t.Fatalf("other session lost: %q, %v", got, err)
	}
	wantStatus(t, e.request("POST", "/logout", nil, withCookie(c1)), http.StatusUnauthorized, "unauthenticated")

	c3 := e.login()
	r = e.request("POST", "/logout-all", nil, withCookie(c3))
	wantStatus(t, r, http.StatusOK, "")
	for _, c := range []*http.Cookie{c2, c3} {
		if _, err := e.identify(c); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("session valid after logout-all: %v", err)
		}
	}
	if e.count("sessions") != 0 {
		t.Fatalf("%d sessions left after logout-all", e.count("sessions"))
	}
	got := e.actions()
	if !slices.Contains(got, "user/"+id+" auth.logout principal/"+id) || got[len(got)-1] != "user/"+id+" auth.logout_all principal/"+id+" count=2" {
		t.Fatalf("audit = %q", got)
	}
}

// LoggedOutAllHook runs once, with the account, after its sessions are
// gone, and with a context that the request ending does not cancel.
func TestLogoutAllRunsHook(t *testing.T) {
	var e *env
	var hooked []string
	e = newEnv(t, func(o *Options) {
		o.LoggedOutAllHook = func(ctx context.Context, id string) error {
			if ctx.Done() != nil {
				t.Error("hook context can be cancelled")
			}
			if n := e.count("sessions"); n != 0 {
				t.Errorf("hook ran with %d sessions left", n)
			}
			hooked = append(hooked, id)
			return nil
		}
	})
	c, id := e.setup()
	wantStatus(t, e.request("POST", "/logout", nil, withCookie(e.login())), http.StatusOK, "")
	if len(hooked) != 0 {
		t.Fatalf("logout ran the logout-all hook: %q", hooked)
	}
	wantStatus(t, e.request("POST", "/logout-all", nil, withCookie(c)), http.StatusOK, "")
	if !slices.Equal(hooked, []string{id}) {
		t.Fatalf("hook ran for %q, want [%s]", hooked, id)
	}
}

// A failing LoggedOutAllHook neither fails nor undoes logout-all; the log
// line leaves out the account.
func TestLogoutAllHookFailure(t *testing.T) {
	var logs strings.Builder
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	e := newEnv(t, func(o *Options) {
		o.LoggedOutAllHook = func(context.Context, string) error { return errors.New("push down") }
	})
	c, id := e.setup()
	r := e.request("POST", "/logout-all", nil, withCookie(c))
	wantStatus(t, r, http.StatusOK, "")
	if cl := r.cookie(sessionCookie); cl == nil || cl.MaxAge >= 0 {
		t.Fatalf("logout-all did not clear the cookie: %+v", cl)
	}
	if e.count("sessions") != 0 {
		t.Fatalf("%d sessions left", e.count("sessions"))
	}
	if !strings.Contains(logs.String(), "level=WARN") || !strings.Contains(logs.String(), "push down") || strings.Contains(logs.String(), id) {
		t.Fatalf("log = %q", logs.String())
	}
}

func TestSessions(t *testing.T) {
	e := newEnv(t)
	c1, id := e.setup()
	e.clock.advance(time.Minute)
	c2 := e.login()

	r := e.request("GET", "/sessions", nil, withCookie(c2))
	wantStatus(t, r, http.StatusOK, "")
	list := r.body["sessions"].([]any)
	if len(list) != 2 {
		t.Fatalf("sessions = %v", list)
	}
	newest, oldest := list[0].(map[string]any), list[1].(map[string]any)
	if newest["current"] != true || oldest["current"] != false {
		t.Fatalf("current flags wrong: %v", list)
	}
	for _, k := range []string{"id", "created_at", "last_seen_at"} {
		if newest[k] == nil || newest[k] == "" {
			t.Fatalf("session lacks %s: %v", k, newest)
		}
	}

	// Another account's session counts as not found.
	other := "33333333-3333-4333-8333-333333333333"
	if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'Max', '2026-10-22T09:00:00Z')`, other); err != nil {
		t.Fatal(err)
	}
	if err := e.st.Tx(context.Background(), func(tx *sql.Tx) error {
		_, _, err := e.svc.issue(context.Background(), tx, other)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	var foreign string
	if err := e.st.DB().QueryRow(`SELECT id FROM sessions WHERE account_id = ?`, other).Scan(&foreign); err != nil {
		t.Fatal(err)
	}
	wantStatus(t, e.request("DELETE", "/sessions/"+foreign, nil, withCookie(c2)), http.StatusNotFound, "not_found")
	wantStatus(t, e.request("DELETE", "/sessions/unknown", nil, withCookie(c2)), http.StatusNotFound, "not_found")

	// Revoking an own session.
	oldID := oldest["id"].(string)
	r = e.request("DELETE", "/sessions/"+oldID, nil, withCookie(c2))
	wantStatus(t, r, http.StatusOK, "")
	if r.cookie(sessionCookie) != nil {
		t.Fatal("revoking another session cleared the current cookie")
	}
	if _, err := e.identify(c1); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("revoked session still valid: %v", err)
	}
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.session_revoke principal/"+id+" session="+oldID {
		t.Fatalf("audit = %q", got)
	}
	wantStatus(t, e.request("GET", "/sessions", nil), http.StatusUnauthorized, "unauthenticated")
}

func TestPurgeExpired(t *testing.T) {
	e := newEnv(t)
	idle, _ := e.setup() // goes idle
	e.clock.advance(time.Hour)
	active := e.login() // stays active
	e.clock.advance(time.Hour)
	if _, err := e.identify(active); err != nil {
		t.Fatal(err)
	}
	fresh := e.login()

	n, err := e.svc.PurgeExpired(context.Background())
	if err != nil || n != 1 {
		t.Fatalf("PurgeExpired = %d, %v; want 1 (the idle session)", n, err)
	}
	if _, err := e.identify(idle); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatal("idle session survived")
	}
	for _, c := range []*http.Cookie{active, fresh} {
		if _, err := e.identify(c); err != nil {
			t.Fatalf("valid session gone: %v", err)
		}
	}
	// Past the absolute timeout of "active", but "fresh" is younger.
	for range 11 {
		e.clock.advance(time.Hour)
		_, _ = e.identify(active)
		_, _ = e.identify(fresh)
	}
	n, err = e.svc.PurgeExpired(context.Background())
	if err != nil || n != 1 || e.count("sessions") != 1 {
		t.Fatalf("PurgeExpired = %d, %v, %d left; want 1 deleted and 1 left", n, err, e.count("sessions"))
	}
}

func TestCeremonies(t *testing.T) {
	cs := newCeremonies()
	now := time.Now()
	ids := map[string]bool{}
	for range maxCeremonies {
		id, err := cs.add(ceremony{kind: kindLogin}, now)
		if err != nil {
			t.Fatal(err)
		}
		if len(id) != 22 || ids[id] {
			t.Fatalf("ceremony id %q not 128 random bits or repeated", id)
		}
		ids[id] = true
	}
	if _, err := cs.add(ceremony{kind: kindLogin}, now); !errors.Is(err, ErrBusy) {
		t.Fatalf("ceremony %d: %v, want ErrBusy", maxCeremonies+1, err)
	}
	// Expired ones make room.
	id, err := cs.add(ceremony{kind: kindLogin}, now.Add(ceremonyTTL))
	if err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	if _, ok := cs.take(id, kindSetup, now); ok {
		t.Fatal("took a login ceremony as setup")
	}
	if _, ok := cs.take(id, kindLogin, now); ok {
		t.Fatal("ceremony usable after a failed take")
	}
}

func TestBusyCeremonyStore(t *testing.T) {
	e := newEnv(t)
	for range maxCeremonies {
		wantStatus(t, e.request("POST", "/login/begin", nil), http.StatusOK, "")
	}
	r := e.request("POST", "/login/begin", nil)
	wantStatus(t, r, http.StatusServiceUnavailable, "busy")
	if r.Header().Get("Retry-After") == "" {
		t.Fatal("503 without Retry-After")
	}
}

func TestHTTPGuards(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	cases := []struct {
		name   string
		method string
		path   string
		body   string
		mod    func(r *http.Request)
		status int
		code   string
	}{
		{"post without content type", "POST", "/login/begin", "{}", func(r *http.Request) { r.Header.Del("Content-Type") }, 415, "unsupported_media_type"},
		{"post as form", "POST", "/logout", "a=b", func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") }, 415, "unsupported_media_type"},
		{"post as text", "POST", "/setup/begin", "{}", func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }, 415, "unsupported_media_type"},
		{"json with charset", "POST", "/login/begin", "{}", func(r *http.Request) { r.Header.Set("Content-Type", "application/json; charset=utf-8") }, 200, ""},
		{"foreign origin post", "POST", "/logout", "{}", func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, 403, "forbidden_origin"},
		{"null origin post", "POST", "/login/begin", "{}", func(r *http.Request) { r.Header.Set("Origin", "null") }, 403, "forbidden_origin"},
		{"cross-site delete", "DELETE", "/sessions/x", "", func(r *http.Request) {
			r.Header.Del("Origin")
			r.Header.Set("Sec-Fetch-Site", "same-site")
		}, 403, "forbidden_origin"},
		{"body too large", "POST", "/setup/begin", `{"code":"` + strings.Repeat("x", 17<<10) + `"}`, nil, 413, "too_large"},
		{"unknown field", "POST", "/login/begin", `{"x":1}`, nil, 400, "invalid_body"},
		{"array body", "POST", "/logout", `[]`, nil, 400, "invalid_body"},
		{"trailing data", "POST", "/login/begin", `{} {}`, nil, 400, "invalid_body"},
		{"unknown path", "GET", "/nope", "", nil, 404, "not_found"},
		{"wrong method", "GET", "/logout", "", nil, 404, "not_found"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			mods := []func(*http.Request){withCookie(c)}
			if tc.mod != nil {
				mods = append(mods, tc.mod)
			}
			r := e.request(tc.method, tc.path, tc.body, mods...)
			wantStatus(t, r, tc.status, tc.code)
			if r.Header().Get("Cache-Control") != "no-store" || r.Header().Get("Content-Type") != "application/json" {
				t.Fatalf("headers = %v, want no-store JSON", r.Header())
			}
			if r.Header().Get("Access-Control-Allow-Origin") != "" {
				t.Fatal("CORS header set")
			}
		})
	}
	if _, err := e.identify(c); err != nil {
		t.Fatalf("guarded requests ended the session: %v", err)
	}
}

func TestRateLimitThroughHandler(t *testing.T) {
	e := newEnv(t)
	e.h.(*handler).limiter = newRateLimiter(e.clock.now)
	post := func(addr string) response {
		return e.request("POST", "/login/begin", nil, func(r *http.Request) { r.RemoteAddr = addr })
	}
	// Burst of 5, then one every 6 seconds: the 11th POST within a minute
	// is refused at the latest.
	for i := 1; i <= 11; i++ {
		r := post("198.51.100.7:5000")
		if i <= hostBurst {
			wantStatus(t, r, http.StatusOK, "")
			continue
		}
		wantStatus(t, r, http.StatusTooManyRequests, "too_many_requests")
		if ra := r.Header().Get("Retry-After"); ra != "6" {
			t.Fatalf("POST %d: Retry-After = %q, want 6", i, ra)
		}
	}
	wantStatus(t, post("198.51.100.8:5000"), http.StatusOK, "")
	// GET is not limited.
	wantStatus(t, e.request("GET", "/status", nil, func(r *http.Request) { r.RemoteAddr = "198.51.100.7:5000" }), http.StatusOK, "")
	e.clock.advance(6 * time.Second)
	wantStatus(t, post("198.51.100.7:5000"), http.StatusOK, "")
}

func TestRateLimitPerClientBehindTrustedProxy(t *testing.T) {
	const proxy = "10.0.0.5:4000"
	for _, tc := range []struct {
		name    string
		trusted []netip.Prefix
		shared  bool
	}{
		{"trusted proxy: limit per client", []netip.Prefix{netip.MustParsePrefix("10.0.0.5/32")}, false},
		{"no trusted proxies: one limit for all", nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.h.(*handler).limiter = newRateLimiter(e.clock.now)
			h := clientaddr.New(tc.trusted).Middleware(e.h)
			post := func(client string) response {
				return e.send(h, "POST", Prefix+"/login/begin", nil, func(r *http.Request) {
					r.RemoteAddr = proxy
					r.Header.Set("X-Forwarded-For", client)
				})
			}
			for i := 0; ; i++ {
				if post("198.51.100.1").Code == http.StatusTooManyRequests {
					break
				}
				if i > hostBurst {
					t.Fatalf("client A: no 429 after %d requests", i+1)
				}
			}
			r := post("198.51.100.2")
			if got := r.Code == http.StatusTooManyRequests; got != tc.shared {
				t.Fatalf("client B: status %d, shared limit = %v", r.Code, tc.shared)
			}
		})
	}
}

// exhaust uses up the sign-in attempts of addr with POST /login/begin.
func (e *env) exhaust(addr string) {
	e.t.Helper()
	for i := 0; ; i++ {
		r := e.request("POST", "/login/begin", nil, func(r *http.Request) { r.RemoteAddr = addr })
		if r.Code == http.StatusTooManyRequests {
			return
		}
		if i > hostBurst {
			e.t.Fatalf("POST %d from %s: status %d, want 429 by now", i+1, addr, r.Code)
		}
	}
}

func TestSignOutNotRateLimited(t *testing.T) {
	e := newEnv(t)
	c1, _ := e.setup()
	c2 := e.login()
	c3 := e.login()
	r := e.request("GET", "/sessions", nil, withCookie(c3))
	wantStatus(t, r, http.StatusOK, "")
	var id3 string
	for _, s := range r.body["sessions"].([]any) {
		if s := s.(map[string]any); s["current"] == true {
			id3 = s["id"].(string)
		}
	}

	e.h.(*handler).limiter = newRateLimiter(e.clock.now)
	const addr = "198.51.100.7:5000"
	from := func(c *http.Cookie) []func(*http.Request) {
		return []func(*http.Request){withCookie(c), func(r *http.Request) { r.RemoteAddr = addr }}
	}
	e.exhaust(addr)

	wantStatus(t, e.request("DELETE", "/sessions/"+id3, nil, from(c2)...), http.StatusOK, "")
	wantStatus(t, e.request("POST", "/logout", nil, from(c1)...), http.StatusOK, "")
	wantStatus(t, e.request("POST", "/logout-all", nil, from(c2)...), http.StatusOK, "")
	if n := e.count("sessions"); n != 0 {
		t.Fatalf("sessions = %d after signing out, want 0", n)
	}
	wantStatus(t, e.request("POST", "/login/begin", nil, from(nil)...), http.StatusTooManyRequests, "too_many_requests")
	// Only the exact paths are exempt.
	wantStatus(t, e.request("POST", "//logout", nil, from(c1)...), http.StatusTooManyRequests, "too_many_requests")
	// Origin and content type are still checked.
	wantStatus(t, e.request("POST", "/logout", "{}", append(from(c1), func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") })...), http.StatusForbidden, "forbidden_origin")
	wantStatus(t, e.request("POST", "/logout-all", "a=b", append(from(c1), func(r *http.Request) { r.Header.Set("Content-Type", "application/x-www-form-urlencoded") })...), http.StatusUnsupportedMediaType, "unsupported_media_type")
}

func TestSignOutTakesNoToken(t *testing.T) {
	e := newEnv(t)
	e.h.(*handler).limiter = newRateLimiter(e.clock.now)
	at := func(r *http.Request) { r.RemoteAddr = "198.51.100.9:5000" }
	for range 3 * globalBurst {
		wantStatus(t, e.request("POST", "/logout", nil, at), http.StatusUnauthorized, "unauthenticated")
		wantStatus(t, e.request("POST", "/logout-all", nil, at), http.StatusUnauthorized, "unauthenticated")
	}
	wantStatus(t, e.request("POST", "/login/begin", nil, at), http.StatusOK, "")
}

func TestStatusEndpoint(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	r := e.request("GET", "/status", nil, withCookie(c))
	acc := r.body["account"].(map[string]any)
	if acc["id"] != id || acc["display_name"] != "Erika" || r.str("expires_at") != formatTime(e.clock.now().Add(AbsoluteTimeout)) {
		t.Fatalf("status = %v", r.body)
	}
	r = e.request("GET", "/status", nil)
	if r.body["authenticated"] != false || r.body["account"] != nil || r.body["expires_at"] != nil {
		t.Fatalf("status without session = %v", r.body)
	}
}

// The request handler of the members API shows how Identify is used: an
// unsafe request from another site is not signed in.
func TestIdentifyWithHTTPRequest(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	req := httptest.NewRequest("POST", "/api/v1/members", nil)
	req.AddCookie(c)
	req.Header.Set("Origin", "https://evil.example")
	if _, err := e.svc.Identify(req); !errors.Is(err, access.ErrUnauthenticated) {
		t.Fatalf("Identify = %v", err)
	}
}

// External sign-ins begun without a session have a pool of their own:
// they cannot crowd out passkey sign-ins or links, and they expire after
// externalCeremonyTTL.
func TestAnonymousExternalCeremonies(t *testing.T) {
	cs := newCeremonies()
	now := time.Now()
	for range maxAnonymousExternal {
		if _, err := cs.add(ceremony{kind: kindExternal, purpose: PurposeLogin}, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := cs.add(ceremony{kind: kindExternal, purpose: PurposeInvite}, now); !errors.Is(err, ErrBusy) {
		t.Fatalf("anonymous external %d: %v, want ErrBusy", maxAnonymousExternal+1, err)
	}
	// Passkey sign-ins and links keep the whole other pool.
	for range maxCeremonies - 1 {
		if _, err := cs.add(ceremony{kind: kindLogin}, now); err != nil {
			t.Fatalf("passkey sign-in beside full external pool: %v", err)
		}
	}
	if _, err := cs.add(ceremony{kind: kindExternal, purpose: PurposeLink, accountID: "a", sessionID: "s"}, now); err != nil {
		t.Fatalf("link beside full external pool: %v", err)
	}
	if _, err := cs.add(ceremony{kind: kindLogin}, now); !errors.Is(err, ErrBusy) {
		t.Fatalf("passkey sign-in %d: %v, want ErrBusy", maxCeremonies+1, err)
	}
	// Anonymous external ones expire after externalCeremonyTTL, sooner
	// than before.
	if externalCeremonyTTL > ceremonyTTL {
		t.Fatalf("externalCeremonyTTL %v longer than %v", externalCeremonyTTL, ceremonyTTL)
	}
	if _, err := cs.add(ceremony{kind: kindExternal, purpose: PurposeLogin}, now.Add(externalCeremonyTTL-time.Second)); !errors.Is(err, ErrBusy) {
		t.Fatalf("before expiry: %v, want ErrBusy", err)
	}
	id, err := cs.add(ceremony{kind: kindExternal, purpose: PurposeLogin}, now.Add(externalCeremonyTTL))
	if err != nil {
		t.Fatalf("after expiry: %v", err)
	}
	if _, ok := cs.take(id, kindExternal, now.Add(externalCeremonyTTL+externalCeremonyTTL-time.Second)); !ok {
		t.Fatal("new external ceremony not usable within its TTL")
	}
}
