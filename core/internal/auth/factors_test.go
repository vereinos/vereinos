package auth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth/authtest"
)

// ceremonyWith answers a begin response with authenticator a and sends
// extra fields along to path.
func (e *env) ceremonyWith(a *authtest.Authenticator, path string, begin response, create bool, extra map[string]any, mods ...func(*http.Request)) response {
	e.t.Helper()
	wantStatus(e.t, begin, http.StatusOK, "")
	var cred []byte
	var err error
	if create {
		cred, err = a.Create(options(e.t, begin))
	} else {
		cred, err = a.Get(options(e.t, begin))
	}
	if err != nil {
		e.t.Fatal(err)
	}
	body := map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred)}
	for k, v := range extra {
		body[k] = v
	}
	return e.request("POST", path, body, mods...)
}

// reauth confirms the session c with the env's passkey.
func (e *env) reauth(c *http.Cookie) {
	e.t.Helper()
	begin := e.request("POST", "/reauth/begin", nil, withCookie(c))
	wantStatus(e.t, e.ceremonyWith(e.auth, "/reauth/finish", begin, false, nil, withCookie(c)), http.StatusOK, "")
}

// addPasskey registers a passkey of a with the session c.
func (e *env) addPasskey(c *http.Cookie, a *authtest.Authenticator, name string) response {
	e.t.Helper()
	begin := e.request("POST", "/passkeys/begin", nil, withCookie(c))
	return e.ceremonyWith(a, "/passkeys/finish", begin, true, map[string]any{"name": name}, withCookie(c))
}

// setupTOTP sets up TOTP for the session c and returns the secret.
func (e *env) setupTOTP(c *http.Cookie) []byte {
	e.t.Helper()
	r := e.request("POST", "/totp/begin", nil, withCookie(c))
	wantStatus(e.t, r, http.StatusOK, "")
	secret, err := totpBase32.DecodeString(r.str("secret"))
	if err != nil {
		e.t.Fatal(err)
	}
	wantStatus(e.t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": e.code6(secret, 0)}, withCookie(c)), http.StatusOK, "")
	return secret
}

// code6 is the TOTP code of secret delta steps from the env's clock.
func (e *env) code6(secret []byte, delta int64) string {
	return hotp(secret, uint64(totpStep(e.clock.now())+delta), totpDigits)
}

// stale lets the confirmation of every session run out.
func (e *env) stale() { e.clock.advance(ReauthWindow) }

// addAccount inserts another account directly.
func (e *env) addAccount(id, name string) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, ?, ?)`, id, name, formatTime(e.clock.now())); err != nil {
		e.t.Fatal(err)
	}
}

// insertPasskeyRow stores a passkey without key material, enough for
// listing, counting and deleting.
func (e *env) insertPasskeyRow(accountID string, id []byte) {
	e.t.Helper()
	if _, err := e.st.DB().Exec(`INSERT INTO passkeys (credential_id, account_id, public_key, sign_count, backup_eligible, created_at) VALUES (?, ?, x'01', 0, 0, ?)`,
		id, accountID, formatTime(e.clock.now())); err != nil {
		e.t.Fatal(err)
	}
}

func mustDecodeModules(t *testing.T, q QR) func(x, y int) bool {
	t.Helper()
	b, err := base64.StdEncoding.DecodeString(q.Modules)
	if err != nil || len(b) != (q.Size*q.Size+7)/8 {
		t.Fatalf("modules: %d bytes (%v) for size %d", len(b), err, q.Size)
	}
	return func(x, y int) bool { i := y*q.Size + x; return b[i/8]&(0x80>>(i%8)) != 0 }
}

const otherAccount = "44444444-4444-4444-8444-444444444444"

func TestTOTPSetup(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	e.stale()
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
	e.reauth(c)
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.reauth principal/"+id+" method=passkey" {
		t.Fatalf("audit = %q", got)
	}

	r := e.request("POST", "/totp/begin", nil, withCookie(c))
	wantStatus(t, r, http.StatusOK, "")
	secret, err := totpBase32.DecodeString(r.str("secret"))
	if err != nil || len(secret) != totpSecretBytes {
		t.Fatalf("secret %q decodes to %d bytes (%v), want 20", r.str("secret"), len(secret), err)
	}
	u, err := url.Parse(r.str("uri"))
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "otpauth" || u.Host != "totp" || u.Path != "/VereinOS (localhost):Erika" {
		t.Fatalf("uri %q: wrong scheme, type or label", r.str("uri"))
	}
	q := u.Query()
	want := url.Values{"secret": {r.str("secret")}, "issuer": {"VereinOS (localhost)"}, "algorithm": {"SHA1"}, "digits": {"6"}, "period": {"30"}}
	if len(q) != len(want) {
		t.Fatalf("uri parameters %v, want exactly %v", q, want)
	}
	for k, v := range want {
		if !slices.Equal(q[k], v) {
			t.Fatalf("uri parameter %s = %q, want %q", k, q[k], v)
		}
	}
	var qrJSON QR
	raw, _ := json.Marshal(r.body["qr"])
	if err := json.Unmarshal(raw, &qrJSON); err != nil || qrJSON.Size < 21 {
		t.Fatalf("qr = %s (%v)", raw, err)
	}
	mustDecodeModules(t, qrJSON)

	// A wrong code stores nothing and keeps the ceremony.
	wrong := e.code6(secret, 5)
	wantStatus(t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": wrong}, withCookie(c)), http.StatusUnauthorized, "totp_invalid")
	if e.count("totp") != 0 {
		t.Fatal("wrong code stored a secret")
	}
	wantStatus(t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": e.code6(secret, 0)}, withCookie(c)), http.StatusOK, "")
	var sealed []byte
	var lastStep int64
	if err := e.st.DB().QueryRow(`SELECT secret_enc, last_step FROM totp WHERE account_id = ?`, id).Scan(&sealed, &lastStep); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, secret) || strings.Contains(string(sealed), r.str("secret")) {
		t.Fatal("secret_enc holds the plain secret")
	}
	if lastStep != totpStep(e.clock.now()) {
		t.Fatalf("last_step = %d, want the step of the setup code", lastStep)
	}
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.totp_add principal/"+id {
		t.Fatalf("audit = %q", got)
	}
	// The ceremony is used up, a second setup is refused.
	wantStatus(t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": e.code6(secret, 0)}, withCookie(c)), http.StatusUnauthorized, "ceremony_expired")
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusConflict, "totp_exists")

	// Removing needs a fresh confirmation.
	e.stale()
	wantStatus(t, e.request("DELETE", "/totp", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
	e.clock.advance(totpPeriod * time.Second)
	wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(c)), http.StatusOK, "")
	wantStatus(t, e.request("DELETE", "/totp", nil, withCookie(c)), http.StatusOK, "")
	if e.count("totp") != 0 {
		t.Fatal("DELETE /totp left the secret")
	}
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.totp_remove principal/"+id {
		t.Fatalf("audit = %q", got)
	}
	wantStatus(t, e.request("DELETE", "/totp", nil, withCookie(c)), http.StatusNotFound, "not_found")
	wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": "123456"}, withCookie(c)), http.StatusConflict, "no_totp")
}

func TestTOTPSetupCeremonyBelongsToAccount(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	r := e.request("POST", "/totp/begin", nil, withCookie(c))
	wantStatus(t, r, http.StatusOK, "")
	e.clock.advance(totpCeremonyTTL)
	secret, _ := totpBase32.DecodeString(r.str("secret"))
	wantStatus(t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": e.code6(secret, 0)}, withCookie(c)), http.StatusUnauthorized, "ceremony_expired")
	wantStatus(t, e.request("POST", "/totp/finish", map[string]string{"ceremony": r.str("ceremony"), "code": "123456"}), http.StatusUnauthorized, "unauthenticated")
}

func TestTOTPReplay(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	secret := e.setupTOTP(c)
	reauth := func(code string) response {
		return e.request("POST", "/reauth/totp", map[string]string{"code": code}, withCookie(c))
	}
	// The setup code's step is used.
	wantStatus(t, reauth(e.code6(secret, 0)), http.StatusUnauthorized, "totp_replay")
	e.clock.advance(totpPeriod * time.Second)
	wantStatus(t, reauth(e.code6(secret, 0)), http.StatusOK, "")
	wantStatus(t, reauth(e.code6(secret, 0)), http.StatusUnauthorized, "totp_replay")
	// An older step than the last one counts as used, too.
	wantStatus(t, reauth(e.code6(secret, -1)), http.StatusUnauthorized, "totp_replay")
	got := e.actions()
	if !slices.Contains(got, "user/"+id+" auth.reauth principal/"+id+" method=totp") ||
		got[len(got)-1] != "user/"+id+" auth.reauth_failed principal/"+id+" reason=totp_replay" {
		t.Fatalf("audit = %q", got)
	}

	// Of two requests with the same code exactly one wins.
	for range 5 {
		e.clock.advance(totpPeriod * time.Second)
		code := e.code6(secret, 0)
		statuses := make([]int, 2)
		var wg sync.WaitGroup
		for i := range statuses {
			wg.Go(func() { statuses[i] = reauth(code).Code })
		}
		wg.Wait()
		slices.Sort(statuses)
		if !slices.Equal(statuses, []int{http.StatusOK, http.StatusUnauthorized}) {
			t.Fatalf("statuses = %v, want one 200 and one 401", statuses)
		}
	}
}

func TestTOTPLockout(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	secret := e.setupTOTP(c)
	e.clock.advance(totpPeriod * time.Second)
	wrong := e.code6(secret, 3)
	for i := range totpMaxFailures {
		wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": wrong}, withCookie(c)), http.StatusUnauthorized, "totp_invalid")
		if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.reauth_failed principal/"+id+" reason=totp_invalid" {
			t.Fatalf("failure %d: audit = %q", i+1, got)
		}
	}
	// The 6th attempt is refused even with the right code.
	r := e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(c))
	wantStatus(t, r, http.StatusTooManyRequests, "totp_locked")
	if r.Header().Get("Retry-After") == "" {
		t.Fatal("429 without Retry-After")
	}
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.reauth_failed principal/"+id+" reason=totp_locked" {
		t.Fatalf("audit = %q", got)
	}
	e.clock.advance(totpLockDuration - time.Second)
	wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(c)), http.StatusTooManyRequests, "totp_locked")
	e.clock.advance(time.Second)
	wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(c)), http.StatusOK, "")
}

// burst sends all requests at once and returns the status codes and error
// codes in order.
func (e *env) burst(reqs []func() response) ([]int, []string) {
	statuses := make([]int, len(reqs))
	codes := make([]string, len(reqs))
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i, req := range reqs {
		wg.Go(func() {
			<-start
			r := req()
			statuses[i], codes[i] = r.Code, r.str("error")
		})
	}
	close(start)
	wg.Wait()
	return statuses, codes
}

// Concurrent requests cannot check more than totpMaxFailures codes, also
// not spread over several sessions of the account.
func TestTOTPLockoutConcurrent(t *testing.T) {
	const n = 24
	t.Run("wrong codes", func(t *testing.T) {
		e := newEnv(t)
		c, _ := e.setup()
		secret := e.setupTOTP(c)
		cookies := []*http.Cookie{c, e.login(), e.login()}
		e.clock.advance(totpPeriod * time.Second)
		wrong := e.code6(secret, 3)
		reqs := make([]func() response, n)
		for i := range reqs {
			reqs[i] = func() response {
				return e.request("POST", "/reauth/totp", map[string]string{"code": wrong}, withCookie(cookies[i%len(cookies)]))
			}
		}
		statuses, codes := e.burst(reqs)
		invalid, locked := 0, 0
		for i := range statuses {
			switch {
			case statuses[i] == http.StatusUnauthorized && codes[i] == "totp_invalid":
				invalid++
			case statuses[i] == http.StatusTooManyRequests && codes[i] == "totp_locked":
				locked++
			default:
				t.Fatalf("request %d: %d %q", i, statuses[i], codes[i])
			}
		}
		if invalid != totpMaxFailures || locked != n-totpMaxFailures {
			t.Fatalf("%d totp_invalid and %d totp_locked, want %d and %d", invalid, locked, totpMaxFailures, n-totpMaxFailures)
		}
		// The right code is refused now, from every session.
		for _, ck := range cookies {
			wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(ck)), http.StatusTooManyRequests, "totp_locked")
		}
	})

	t.Run("right code among wrong ones", func(t *testing.T) {
		for round := range 5 {
			e := newEnv(t)
			c, _ := e.setup()
			secret := e.setupTOTP(c)
			cookies := []*http.Cookie{c, e.login()}
			e.clock.advance(totpPeriod * time.Second)
			right := round * (n / 5) // the right code at different places
			reqs := make([]func() response, n)
			for i := range reqs {
				code := e.code6(secret, 3)
				if i == right {
					code = e.code6(secret, 0)
				}
				reqs[i] = func() response {
					return e.request("POST", "/reauth/totp", map[string]string{"code": code}, withCookie(cookies[i%len(cookies)]))
				}
			}
			statuses, codes := e.burst(reqs)
			invalid := 0
			for i := range statuses {
				switch {
				case i == right:
				case codes[i] == "totp_invalid":
					invalid++
				case statuses[i] != http.StatusTooManyRequests:
					t.Fatalf("wrong code %d: %d %q", i, statuses[i], codes[i])
				}
			}
			switch statuses[right] {
			case http.StatusTooManyRequests:
				// Refused: the lock was reached by exactly 5 wrong codes.
				if invalid != totpMaxFailures {
					t.Fatalf("round %d: right code refused after %d wrong codes", round, invalid)
				}
			case http.StatusOK:
				// Accepted: it held one of the 5 places, so at most 4
				// wrong codes came before it; the success resets the
				// counter, after which at most 5 more may be checked.
				if invalid > 2*totpMaxFailures-1 {
					t.Fatalf("round %d: %d wrong codes checked around a right one", round, invalid)
				}
			default:
				t.Fatalf("round %d: right code got %d %q", round, statuses[right], codes[right])
			}
		}
	})

	t.Run("setup", func(t *testing.T) {
		e := newEnv(t)
		c, _ := e.setup()
		other := e.login()
		begins := []response{
			e.request("POST", "/totp/begin", nil, withCookie(c)),
			e.request("POST", "/totp/begin", nil, withCookie(other)),
		}
		reqs := make([]func() response, n)
		for i := range reqs {
			b := begins[i%2]
			ck := []*http.Cookie{c, other}[i%2]
			reqs[i] = func() response {
				return e.request("POST", "/totp/finish", map[string]string{"ceremony": b.str("ceremony"), "code": "000000"}, withCookie(ck))
			}
		}
		statuses, codes := e.burst(reqs)
		invalid := 0
		for i := range statuses {
			switch {
			case codes[i] == "totp_invalid":
				invalid++
			case statuses[i] != http.StatusTooManyRequests:
				t.Fatalf("request %d: %d %q", i, statuses[i], codes[i])
			}
		}
		if invalid != totpMaxFailures {
			t.Fatalf("%d codes checked at setup, want %d", invalid, totpMaxFailures)
		}
	})

	// Deterministic: while 5 tries are in flight, even the right code is
	// not checked; once they fail, the account is locked.
	t.Run("in flight", func(t *testing.T) {
		e := newEnv(t)
		c, id := e.setup()
		secret := e.setupTOTP(c)
		e.clock.advance(totpPeriod * time.Second)
		now := e.clock.now()
		for range totpMaxFailures {
			if !e.svc.totpLimit.attempt(id, now) {
				t.Fatal("try refused")
			}
		}
		right := map[string]string{"code": e.code6(secret, 0)}
		wantStatus(t, e.request("POST", "/reauth/totp", right, withCookie(c)), http.StatusTooManyRequests, "totp_locked")
		e.svc.totpLimit.done(id, now, totpReleased)
		wantStatus(t, e.request("POST", "/reauth/totp", right, withCookie(c)), http.StatusOK, "")
		for range totpMaxFailures - 1 {
			e.svc.totpLimit.done(id, now, totpFailed)
		}
		e.svc.totpLimit.attempt(id, now)
		e.svc.totpLimit.done(id, now, totpFailed)
		e.clock.advance(totpPeriod * time.Second)
		right["code"] = e.code6(secret, 0)
		wantStatus(t, e.request("POST", "/reauth/totp", right, withCookie(c)), http.StatusTooManyRequests, "totp_locked")
	})
}

func TestTOTPWithOtherCoreKey(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	secret := e.setupTOTP(c)
	e.clock.advance(totpPeriod * time.Second)

	var logs bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&logs, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })

	other := newEnvOn(t, e.st, func(o *Options) { o.Key = bytes.Repeat([]byte{0x99}, KeySize) })
	other.svc.now = e.clock.now
	code := e.code6(secret, 0)
	for range 2 {
		r := other.request("POST", "/reauth/totp", map[string]string{"code": code}, withCookie(c))
		wantStatus(t, r, http.StatusUnauthorized, "totp_invalid")
	}
	if n := strings.Count(logs.String(), "cannot be decrypted"); n != 1 || strings.Contains(logs.String(), code) {
		t.Fatalf("decrypt warning logged %d times, want once without the code:\n%s", n, logs.String())
	}
}

func TestReauthWindow(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	fresh := []struct {
		method, path string
		body         any
	}{
		{"POST", "/passkeys/begin", nil},
		{"POST", "/passkeys/finish", map[string]any{"ceremony": "x", "credential": map[string]any{}}},
		{"DELETE", "/passkeys/AAAA", nil},
		{"POST", "/totp/begin", nil},
		{"DELETE", "/totp", nil},
	}
	notFresh := []struct {
		method, path string
		body         any
	}{
		{"GET", "/status", nil},
		{"GET", "/sessions", nil},
		{"GET", "/passkeys", nil},
		{"PATCH", "/passkeys/AAAA", map[string]string{"name": "x"}},
		{"POST", "/reauth/begin", nil},
	}
	e.clock.advance(ReauthWindow - time.Second)
	wantStatus(t, e.request("DELETE", "/totp", nil, withCookie(c)), http.StatusNotFound, "not_found")
	e.clock.advance(time.Second)
	for _, f := range fresh {
		wantStatus(t, e.request(f.method, f.path, f.body, withCookie(c)), http.StatusForbidden, "reauth_required")
	}
	for _, n := range notFresh {
		if r := e.request(n.method, n.path, n.body, withCookie(c)); r.Code == http.StatusForbidden {
			t.Errorf("%s %s answered 403 without a fresh confirmation", n.method, n.path)
		}
	}
	e.reauth(c)
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusOK, "")
	// A sign-in counts as a confirmation.
	e.stale()
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(e.login())), http.StatusOK, "")
}

func TestReauthWithPasskeyOfAnotherAccount(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	e.addAccount(otherAccount, "Max")
	link, err := IssueRecovery(context.Background(), e.st, e.log, testOrigin, otherAccount, e.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	stranger := authtest.New(e.origin)
	begin := e.request("POST", "/recover/begin", map[string]string{"token": link[strings.Index(link, "#")+1:]})
	wantStatus(t, e.ceremonyWith(stranger, "/recover/finish", begin, true, nil), http.StatusOK, "")

	e.stale()
	begin = e.request("POST", "/reauth/begin", nil, withCookie(c))
	wantStatus(t, begin, http.StatusOK, "")
	var opts struct {
		AllowCredentials []struct {
			ID string `json:"id"`
		} `json:"allowCredentials"`
		UserVerification string `json:"userVerification"`
	}
	if err := json.Unmarshal(options(t, begin), &opts); err != nil {
		t.Fatal(err)
	}
	own := base64.RawURLEncoding.EncodeToString(e.auth.Credentials()[0].ID)
	if len(opts.AllowCredentials) != 1 || opts.AllowCredentials[0].ID != own || opts.UserVerification != "required" {
		t.Fatalf("reauth options = %+v, want only the own passkey", opts)
	}
	cred, err := stranger.Assert(stranger.Credentials()[0], begin.body["options"].(map[string]any)["challenge"].(string))
	if err != nil {
		t.Fatal(err)
	}
	r := e.request("POST", "/reauth/finish", map[string]any{"ceremony": begin.str("ceremony"), "credential": json.RawMessage(cred)}, withCookie(c))
	wantStatus(t, r, http.StatusUnauthorized, "verification_failed")
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.reauth_failed principal/"+id+" reason=verification" {
		t.Fatalf("audit = %q", got)
	}
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusForbidden, "reauth_required")
}

func TestPasskeys(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()

	r := e.request("GET", "/passkeys", nil, withCookie(c))
	wantStatus(t, r, http.StatusOK, "")
	list := r.body["passkeys"].([]any)
	first := list[0].(map[string]any)
	if len(list) != 1 || first["name"] != "" || first["synced"] != false || first["last_used_at"] != nil || first["created_at"] != formatTime(e.clock.now()) {
		t.Fatalf("passkeys = %v", list)
	}
	firstID := base64.RawURLEncoding.EncodeToString(e.auth.Credentials()[0].ID)
	if first["id"] != firstID {
		t.Fatalf("passkey id = %v, want base64url of the credential id %s", first["id"], firstID)
	}

	// Adding a second passkey excludes the first.
	second := authtest.New(e.origin)
	second.BackupEligible = true
	begin := e.request("POST", "/passkeys/begin", nil, withCookie(c))
	wantStatus(t, begin, http.StatusOK, "")
	var opts struct {
		ExcludeCredentials []struct {
			ID string `json:"id"`
		} `json:"excludeCredentials"`
	}
	if err := json.Unmarshal(options(t, begin), &opts); err != nil {
		t.Fatal(err)
	}
	if len(opts.ExcludeCredentials) != 1 || opts.ExcludeCredentials[0].ID != firstID {
		t.Fatalf("excludeCredentials = %+v, want the first passkey", opts.ExcludeCredentials)
	}
	wantStatus(t, e.ceremonyWith(second, "/passkeys/finish", begin, true, map[string]any{"name": " Laptop "}, withCookie(c)), http.StatusOK, "")
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.passkey_add principal/"+id {
		t.Fatalf("audit = %q", got)
	}
	list = e.request("GET", "/passkeys", nil, withCookie(c)).body["passkeys"].([]any)
	secondJSON := list[1].(map[string]any)
	if len(list) != 2 || secondJSON["name"] != "Laptop" || secondJSON["synced"] != true {
		t.Fatalf("passkeys = %v", list)
	}
	secondID := secondJSON["id"].(string)

	// Signing in with the second passkey works.
	e.auth = second
	sc := e.login()
	if got, err := e.identify(sc); err != nil || got != id {
		t.Fatalf("sign-in with the second passkey: %q, %v", got, err)
	}

	// Renaming checks the name; empty is allowed.
	for _, tc := range []struct {
		name   string
		status int
		field  string
	}{
		{"Handy", 200, ""},
		{"", 200, ""},
		{"Eri\nka", 400, "invalid_chars"},
		{strings.Repeat("x", 65), 400, "too_long"},
		{"---", 400, "invalid_chars"},
	} {
		r := e.request("PATCH", "/passkeys/"+secondID, map[string]string{"name": tc.name}, withCookie(c))
		if r.Code != tc.status {
			t.Fatalf("rename to %q: %d %s", tc.name, r.Code, r.Body)
		}
		if tc.field != "" {
			if f, _ := r.body["fields"].(map[string]any); f["name"] != tc.field {
				t.Fatalf("rename to %q: fields = %v", tc.name, r.body["fields"])
			}
		}
	}
	wantStatus(t, e.request("PATCH", "/passkeys/"+secondID, `{}`, withCookie(c)), http.StatusBadRequest, "invalid")
	wantStatus(t, e.request("PATCH", "/passkeys/"+secondID, `{"name":"x"}`, withCookie(c), func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }), http.StatusUnsupportedMediaType, "unsupported_media_type")

	// Passkeys of another account do not exist for this one.
	e.addAccount(otherAccount, "Max")
	foreign := []byte("foreign-credential")
	e.insertPasskeyRow(otherAccount, foreign)
	foreignID := base64.RawURLEncoding.EncodeToString(foreign)
	for _, path := range []string{"/passkeys/" + foreignID, "/passkeys/unknown", "/passkeys/!!"} {
		wantStatus(t, e.request("PATCH", path, map[string]string{"name": "x"}, withCookie(c)), http.StatusNotFound, "not_found")
		wantStatus(t, e.request("DELETE", path, nil, withCookie(c)), http.StatusNotFound, "not_found")
	}
	if n := len(e.request("GET", "/passkeys", nil, withCookie(c)).body["passkeys"].([]any)); n != 2 {
		t.Fatalf("listed %d passkeys, want only the 2 own", n)
	}

	// Removing: one goes, the last stays.
	wantStatus(t, e.request("DELETE", "/passkeys/"+firstID, nil, withCookie(c)), http.StatusOK, "")
	if got := e.actions(); got[len(got)-1] != "user/"+id+" auth.passkey_remove principal/"+id {
		t.Fatalf("audit = %q", got)
	}
	wantStatus(t, e.request("DELETE", "/passkeys/"+secondID, nil, withCookie(c)), http.StatusConflict, "last_passkey")
	if f, err := e.svc.Factors(context.Background(), id); err != nil || f.Passkeys != 1 {
		t.Fatalf("Factors = %+v, %v", f, err)
	}
}

func TestRemoveLastTwoPasskeysConcurrently(t *testing.T) {
	for range 5 {
		e := newEnv(t)
		c, id := e.setup()
		wantStatus(t, e.addPasskey(c, authtest.New(e.origin), ""), http.StatusOK, "")
		keys, err := e.svc.ListPasskeys(context.Background(), id)
		if err != nil || len(keys) != 2 {
			t.Fatalf("passkeys = %d, %v", len(keys), err)
		}
		statuses := make([]int, 2)
		var wg sync.WaitGroup
		for i, k := range keys {
			wg.Go(func() {
				statuses[i] = e.request("DELETE", "/passkeys/"+base64.RawURLEncoding.EncodeToString(k.ID), nil, withCookie(c)).Code
			})
		}
		wg.Wait()
		slices.Sort(statuses)
		if !slices.Equal(statuses, []int{http.StatusOK, http.StatusConflict}) || e.count("passkeys") != 1 {
			t.Fatalf("statuses = %v, %d passkeys left; want one 200, one 409 and 1 left", statuses, e.count("passkeys"))
		}
	}
}

func TestPasskeyLimit(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	for i := 1; i < MaxPasskeys-1; i++ {
		e.insertPasskeyRow(id, []byte{byte(i), 0xee})
	}
	// The 20th is still allowed; its finish races with another one.
	begin := e.request("POST", "/passkeys/begin", nil, withCookie(c))
	wantStatus(t, begin, http.StatusOK, "")
	e.insertPasskeyRow(id, []byte{0xff, 0xee})
	wantStatus(t, e.ceremonyWith(authtest.New(e.origin), "/passkeys/finish", begin, true, nil, withCookie(c)), http.StatusConflict, "too_many_passkeys")
	wantStatus(t, e.request("POST", "/passkeys/begin", nil, withCookie(c)), http.StatusConflict, "too_many_passkeys")
	if e.count("passkeys") != MaxPasskeys {
		t.Fatalf("%d passkeys, want %d", e.count("passkeys"), MaxPasskeys)
	}
}

func TestPasskeyFinishChecks(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	begin := e.request("POST", "/passkeys/begin", nil, withCookie(c))
	wantStatus(t, begin, http.StatusOK, "")
	cred, err := authtest.New(e.origin).Create(options(t, begin))
	if err != nil {
		t.Fatal(err)
	}
	finish := func(ceremony string, name string) response {
		return e.request("POST", "/passkeys/finish", map[string]any{"ceremony": ceremony, "credential": json.RawMessage(cred), "name": name}, withCookie(c))
	}
	// An invalid name is refused before the ceremony is used.
	r := finish(begin.str("ceremony"), "x\x00")
	wantStatus(t, r, http.StatusBadRequest, "invalid")
	if f, _ := r.body["fields"].(map[string]any); f["name"] != "invalid_chars" {
		t.Fatalf("fields = %v", r.body["fields"])
	}
	wantStatus(t, finish(begin.str("ceremony"), ""), http.StatusOK, "")
	// The same response does not verify for another ceremony.
	begin = e.request("POST", "/passkeys/begin", nil, withCookie(c))
	wantStatus(t, finish(begin.str("ceremony"), ""), http.StatusUnauthorized, "verification_failed")
	// A ceremony of another kind does not count.
	wantStatus(t, finish(e.request("POST", "/login/begin", nil).str("ceremony"), ""), http.StatusUnauthorized, "ceremony_expired")
	// An authenticator that ignores excludeCredentials cannot store a
	// credential ID twice.
	again := authtest.New(e.origin)
	again.FixedID = e.auth.Credentials()[0].ID
	wantStatus(t, e.addPasskey(c, again, ""), http.StatusConflict, "passkey_exists")
	if e.count("passkeys") != 2 {
		t.Fatalf("%d passkeys, want 2", e.count("passkeys"))
	}
}

func recoveryToken(t *testing.T, link string) string {
	t.Helper()
	prefix := testOrigin + RecoveryPath + "#"
	if !strings.HasPrefix(link, prefix) {
		t.Fatalf("link %q does not start with %q", link, prefix)
	}
	return strings.TrimPrefix(link, prefix)
}

func TestRecover(t *testing.T) {
	var hooked []string
	e := newEnv(t, func(o *Options) {
		o.RecoveredHook = func(_ context.Context, id string) error { hooked = append(hooked, id); return nil }
	})
	old, id := e.setup()
	other := e.login()
	ctx := context.Background()

	link, err := IssueRecovery(ctx, e.st, e.log, testOrigin, id, e.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	token := recoveryToken(t, link)
	raw, _ := base64.RawURLEncoding.DecodeString(token)
	sum := sha256.Sum256(raw)
	var stored []byte
	var expires string
	if err := e.st.DB().QueryRow(`SELECT token_hash, expires_at FROM recovery_tokens WHERE account_id = ?`, id).Scan(&stored, &expires); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(stored, sum[:]) || expires != formatTime(e.clock.now().Add(RecoveryTTL)) {
		t.Fatalf("stored hash/expiry wrong: %x %s", stored, expires)
	}
	if got := e.actions(); got[len(got)-1] != "system/cli auth.recover_issued principal/"+id {
		t.Fatalf("audit = %q", got)
	}

	// Wrong and malformed tokens.
	for _, tok := range []string{"", "x", base64.RawURLEncoding.EncodeToString(make([]byte, 32))} {
		wantStatus(t, e.request("POST", "/recover/begin", map[string]string{"token": tok}), http.StatusUnauthorized, "invalid_token")
	}

	newKey := authtest.New(e.origin)
	begin := e.request("POST", "/recover/begin", map[string]string{"token": token})
	r := e.ceremonyWith(newKey, "/recover/finish", begin, true, map[string]any{"name": "Neu"})
	wantStatus(t, r, http.StatusOK, "")
	c := r.cookie(sessionCookie)
	if c == nil {
		t.Fatal("recovery set no session cookie")
	}
	for _, s := range []*http.Cookie{old, other} {
		if _, err := e.identify(s); !errors.Is(err, access.ErrUnauthenticated) {
			t.Fatalf("old session survived the recovery: %v", err)
		}
	}
	if got, err := e.identify(c); err != nil || got != id {
		t.Fatalf("new session: %q, %v", got, err)
	}
	if e.count("recovery_tokens") != 0 || e.count("sessions") != 1 || e.count("passkeys") != 2 {
		t.Fatalf("tokens/sessions/passkeys = %d/%d/%d, want 0/1/2", e.count("recovery_tokens"), e.count("sessions"), e.count("passkeys"))
	}
	// The new session is fresh.
	wantStatus(t, e.request("POST", "/totp/begin", nil, withCookie(c)), http.StatusOK, "")
	got := e.actions()
	if !slices.Contains(got, "user/"+id+" auth.recover_used principal/"+id+" sessions_ended=2") {
		t.Fatalf("audit = %q", got)
	}
	if !slices.Equal(hooked, []string{id}) {
		t.Fatalf("recovered hook ran for %q", hooked)
	}
	list := e.request("GET", "/passkeys", nil, withCookie(c)).body["passkeys"].([]any)
	if list[1].(map[string]any)["name"] != "Neu" {
		t.Fatalf("passkeys = %v", list)
	}
	e.auth = newKey
	e.login()

	// Used up.
	wantStatus(t, e.request("POST", "/recover/begin", map[string]string{"token": token}), http.StatusUnauthorized, "invalid_token")
}

func TestRecoverTokenLifetime(t *testing.T) {
	e := newEnv(t)
	_, id := e.setup()
	ctx := context.Background()
	issue := func() string {
		link, err := IssueRecovery(ctx, e.st, e.log, testOrigin, id, e.clock.now())
		if err != nil {
			t.Fatal(err)
		}
		return recoveryToken(t, link)
	}

	// A new link replaces the old one.
	first := issue()
	second := issue()
	wantStatus(t, e.request("POST", "/recover/begin", map[string]string{"token": first}), http.StatusUnauthorized, "invalid_token")
	if e.count("recovery_tokens") != 1 {
		t.Fatalf("%d tokens, want 1", e.count("recovery_tokens"))
	}

	// Expired between begin and finish.
	e.clock.advance(RecoveryTTL - time.Minute)
	begin := e.request("POST", "/recover/begin", map[string]string{"token": second})
	wantStatus(t, begin, http.StatusOK, "")
	e.clock.advance(time.Minute)
	wantStatus(t, e.ceremonyWith(authtest.New(e.origin), "/recover/finish", begin, true, nil), http.StatusUnauthorized, "invalid_token")
	wantStatus(t, e.request("POST", "/recover/begin", map[string]string{"token": second}), http.StatusUnauthorized, "invalid_token")
	if e.count("passkeys") != 1 {
		t.Fatal("expired token created a passkey")
	}

	// The purge deletes expired tokens only.
	issue()
	e.clock.advance(time.Minute)
	if _, err := e.svc.PurgeExpired(ctx); err != nil || e.count("recovery_tokens") != 1 {
		t.Fatalf("purge removed a valid token (%v)", err)
	}
	e.clock.advance(RecoveryTTL)
	if _, err := e.svc.PurgeExpired(ctx); err != nil || e.count("recovery_tokens") != 0 {
		t.Fatalf("purge left %d expired tokens (%v)", e.count("recovery_tokens"), err)
	}

	if _, err := IssueRecovery(ctx, e.st, e.log, testOrigin, otherAccount, e.clock.now()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("IssueRecovery for an unknown account = %v", err)
	}
}

func TestRecoverHookFailure(t *testing.T) {
	e := newEnv(t, func(o *Options) {
		o.RecoveredHook = func(context.Context, string) error { return errors.New("roles down") }
	})
	_, id := e.setup()
	link, err := IssueRecovery(context.Background(), e.st, e.log, testOrigin, id, e.clock.now())
	if err != nil {
		t.Fatal(err)
	}
	begin := e.request("POST", "/recover/begin", map[string]string{"token": recoveryToken(t, link)})
	r := e.ceremonyWith(authtest.New(e.origin), "/recover/finish", begin, true, nil)
	wantStatus(t, r, http.StatusInternalServerError, "internal")
	if r.cookie(sessionCookie) != nil {
		t.Fatal("failed hook still set a cookie")
	}
}

func TestStatusFactors(t *testing.T) {
	e := newEnv(t)
	c, _ := e.setup()
	factors := func() map[string]any {
		r := e.request("GET", "/status", nil, withCookie(c))
		wantStatus(t, r, http.StatusOK, "")
		return r.body["account"].(map[string]any)["factors"].(map[string]any)
	}
	if f := factors(); f["passkeys"] != float64(1) || f["totp"] != false {
		t.Fatalf("factors = %v, want 1 passkey without TOTP", f)
	}
	wantStatus(t, e.addPasskey(c, authtest.New(e.origin), ""), http.StatusOK, "")
	e.setupTOTP(c)
	if f := factors(); f["passkeys"] != float64(2) || f["totp"] != true {
		t.Fatalf("factors = %v, want 2 passkeys with TOTP", f)
	}
}

// Identify reports whether the session is within ReauthWindow, so other
// packages can require a fresh confirmation without knowing sessions.
func TestIdentifyFresh(t *testing.T) {
	e := newEnv(t)
	c, id := e.setup()
	fresh := func() bool {
		t.Helper()
		req := httptest.NewRequest("GET", "/api/v1/roles", nil)
		withCookie(c)(req)
		p, err := e.svc.Identify(req)
		if err != nil || p.ID != id {
			t.Fatalf("Identify = %+v, %v", p, err)
		}
		return p.Fresh
	}
	if !fresh() {
		t.Fatal("not fresh right after setup")
	}
	e.clock.advance(ReauthWindow - time.Second)
	if !fresh() {
		t.Fatal("not fresh within ReauthWindow")
	}
	e.clock.advance(time.Second)
	if fresh() {
		t.Fatal("fresh after ReauthWindow")
	}
	e.reauth(c)
	if !fresh() {
		t.Fatal("not fresh after reauth/finish")
	}
	secret := e.setupTOTP(c)
	e.stale()
	if fresh() {
		t.Fatal("fresh after ReauthWindow")
	}
	e.clock.advance(totpPeriod * time.Second) // the setup code is used up
	wantStatus(t, e.request("POST", "/reauth/totp", map[string]string{"code": e.code6(secret, 0)}, withCookie(c)), http.StatusOK, "")
	if !fresh() {
		t.Fatal("not fresh after reauth/totp")
	}
}

// TestAddPasskeyFinishSessionEnded ends the session between the checks of
// the handler and the transaction (a reset of the access or a new sign-in
// link): no passkey may outlive it.
func TestAddPasskeyFinishSessionEnded(t *testing.T) {
	for _, tc := range []struct {
		name    string
		session func(e *env) (*http.Cookie, string)
	}{
		{"regular", func(e *env) (*http.Cookie, string) { return e.setup() }},
		{"guest", func(e *env) (*http.Cookie, string) { return e.guestSession("Firefox") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			c, id := tc.session(e)
			req := httptest.NewRequest("GET", "/api/v1/me", nil)
			withCookie(c)(req)
			sess, err := e.svc.findSessionScope(req, withGuests)
			if err != nil {
				t.Fatal(err)
			}
			var before int
			if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM passkeys WHERE account_id = ?`, id).Scan(&before); err != nil {
				t.Fatal(err)
			}
			begin := e.request("POST", "/passkeys/begin", nil, withCookie(c))
			wantStatus(t, begin, http.StatusOK, "")
			cred, err := authtest.New(e.origin).Create(options(t, begin))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := e.st.DB().Exec(`DELETE FROM sessions WHERE account_id = ?`, id); err != nil {
				t.Fatal(err)
			}
			err = e.svc.AddPasskeyFinish(context.Background(), sess, begin.str("ceremony"), cred, "Laptop")
			if !errors.Is(err, ErrSessionEnded) {
				t.Fatalf("AddPasskeyFinish = %v, want ErrSessionEnded", err)
			}
			var after int
			if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM passkeys WHERE account_id = ?`, id).Scan(&after); err != nil {
				t.Fatal(err)
			}
			if after != before {
				t.Fatalf("passkeys = %d, want %d", after, before)
			}
		})
	}
}
