package oidc

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// The whole flow authorize → token → userinfo: the ID token verifies
// against the JWKS, and ID token and UserInfo agree on sub, name and
// vos_rights.
func TestFlow(t *testing.T) {
	for _, tc := range []struct {
		name    string
		account string
		client  string
		post    bool // client_secret_post instead of client_secret_basic
		wantNm  string
		rights  []string
	}{
		{"admin gets every right of the module", accAdmin, "imkerei", false, "Vorstand", []string{"imkerei.staende.lesen", "imkerei.staende.schreiben"}},
		{"member gets only its module rights", accMember, "imkerei", true, "Erika", []string{"imkerei.staende.lesen"}},
		{"member at another module", accMember, "kasse", false, "Erika", []string{"kasse.buchen"}},
		{"account without rights", accNone, "imkerei", true, "Max", []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			code := e.code(tc.account, tc.client)
			form := tokenForm(tc.client, code)
			user, pass := tc.client, e.secrets[tc.client]
			if tc.post {
				form.Set("client_id", user)
				form.Set("client_secret", pass)
				user, pass = "", ""
			}
			rec := e.postToken(form, user, pass)
			if rec.Code != http.StatusOK {
				t.Fatalf("token: %d %s", rec.Code, rec.Body)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("token Cache-Control = %q", rec.Header().Get("Cache-Control"))
			}
			var tr tokenResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &tr); err != nil {
				t.Fatal(err)
			}
			if tr.TokenType != "Bearer" || tr.ExpiresIn != 600 || len(tr.AccessToken) != 43 || tr.Scope != "openid" {
				t.Fatalf("token response = %+v", tr)
			}

			header, idt := e.verifyIDToken(tr.IDToken)
			if header["typ"] != "JWT" {
				t.Fatalf("header = %v", header)
			}
			now := float64(e.now.Unix())
			for k, want := range map[string]any{
				"iss": issuer, "aud": tc.client, "nonce": "n-1", "name": tc.wantNm,
				"iat": now, "exp": now + 300, "auth_time": float64(signedIn.Unix()),
			} {
				if idt[k] != want {
					t.Errorf("id_token %s = %v, want %v", k, idt[k], want)
				}
			}
			if _, ok := idt["email"]; ok {
				t.Error("id_token carries an e-mail claim")
			}

			for _, method := range []string{"GET", "POST"} {
				rec = e.userinfo(method, tr.AccessToken)
				if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
					t.Fatalf("%s userinfo: %d %s", method, rec.Code, rec.Body)
				}
				ui := decodeJSON(t, rec.Body)
				if len(ui) != 3 || ui["sub"] != idt["sub"] || ui["name"] != idt["name"] {
					t.Fatalf("userinfo = %v, id_token = %v", ui, idt)
				}
				if got, want := fmt.Sprint(ui["vos_rights"]), fmt.Sprint(idt["vos_rights"]); got != want {
					t.Fatalf("vos_rights: userinfo %s, id_token %s", got, want)
				}
				var got []string
				for _, r := range ui["vos_rights"].([]any) {
					got = append(got, r.(string))
				}
				if !slices.Equal(got, tc.rights) && !(len(got) == 0 && len(tc.rights) == 0) {
					t.Fatalf("vos_rights = %v, want %v", got, tc.rights)
				}
			}
			if sub := idt["sub"].(string); len(sub) != 43 || strings.Contains(sub, tc.account) {
				t.Fatalf("sub %q is not a pairwise pseudonym", sub)
			}

			recs, err := e.log.List(context.Background(), audit.Filter{Action: ActionLogin})
			want := audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: tc.account}, Action: ActionLogin, Target: audit.Target{Type: TargetClient, ID: tc.client}}
			if err != nil || len(recs) != 1 || recs[0].Actor != want.Actor || recs[0].Target != want.Target || len(recs[0].Details) != 0 {
				t.Fatalf("audit = %+v (%v), want one %+v", recs, err, want)
			}
		})
	}
}

// Every faulty token request gets no token, with the error of RFC 6749 §5.2.
func TestTokenRejects(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mod    func(e *env, form url.Values) (user, pass string)
		status int
		err    string
	}{
		{"wrong code_verifier", func(e *env, f url.Values) (string, string) {
			f.Set("code_verifier", strings.Repeat("a", 43))
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"no code_verifier", func(e *env, f url.Values) (string, string) {
			f.Del("code_verifier")
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"verifier sent as plain challenge", func(e *env, f url.Values) (string, string) {
			f.Set("code_verifier", S256(verifier))
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"code redeemed twice", func(e *env, f url.Values) (string, string) {
			if rec := e.postToken(f, "imkerei", e.secrets["imkerei"]); rec.Code != http.StatusOK {
				e.t.Fatalf("first redemption: %d %s", rec.Code, rec.Body)
			}
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"code older than 60 s", func(e *env, f url.Values) (string, string) {
			e.now = e.now.Add(CodeTTL)
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"code of another client", func(e *env, f url.Values) (string, string) {
			f.Set("redirect_uri", kasseRedirect)
			return "kasse", e.secrets["kasse"]
		}, 400, "invalid_grant"},
		{"other redirect_uri", func(e *env, f url.Values) (string, string) {
			f.Set("redirect_uri", imkereiRedirect+"/")
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"unknown code", func(e *env, f url.Values) (string, string) {
			f.Set("code", NewSecret())
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_grant"},
		{"wrong secret", func(e *env, f url.Values) (string, string) {
			return "imkerei", e.secrets["kasse"]
		}, 401, "invalid_client"},
		{"wrong secret per post", func(e *env, f url.Values) (string, string) {
			f.Set("client_id", "imkerei")
			f.Set("client_secret", NewSecret())
			return "", ""
		}, 401, "invalid_client"},
		{"unknown client", func(e *env, f url.Values) (string, string) {
			return "fremd", e.secrets["imkerei"]
		}, 401, "invalid_client"},
		{"no client authentication", func(e *env, f url.Values) (string, string) {
			f.Set("client_id", "imkerei")
			return "", ""
		}, 401, "invalid_client"},
		{"basic and post at once", func(e *env, f url.Values) (string, string) {
			f.Set("client_secret", e.secrets["imkerei"])
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_request"},
		{"other grant type", func(e *env, f url.Values) (string, string) {
			f.Set("grant_type", "refresh_token")
			return "imkerei", e.secrets["imkerei"]
		}, 400, "unsupported_grant_type"},
		{"parameter twice", func(e *env, f url.Values) (string, string) {
			f.Add("code", "x")
			return "imkerei", e.secrets["imkerei"]
		}, 400, "invalid_request"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			form := tokenForm("imkerei", e.code(accMember, "imkerei"))
			user, pass := tc.mod(e, form)
			rec := e.postToken(form, user, pass)
			body := decodeJSON(t, rec.Body)
			if rec.Code != tc.status || body["error"] != tc.err || len(body) != 1 {
				t.Fatalf("token: %d %v, want %d %s", rec.Code, body, tc.status, tc.err)
			}
			if tc.status == 401 && user != "" && rec.Header().Get("WWW-Authenticate") == "" {
				t.Fatal("401 without WWW-Authenticate for HTTP Basic")
			}
			if n := e.count("oidc_tokens"); n > 1 || (n == 1 && tc.name != "code redeemed twice") {
				t.Fatalf("%d access tokens issued", n)
			}
		})
	}
}

// The code is gone once a redemption was tried, even a failed one.
func TestCodeIsSingleUseEvenAfterAFailedRedemption(t *testing.T) {
	e := newEnv(t)
	form := tokenForm("imkerei", e.code(accMember, "imkerei"))
	good := form.Get("code_verifier")
	form.Set("code_verifier", strings.Repeat("b", 43))
	if rec := e.postToken(form, "imkerei", e.secrets["imkerei"]); rec.Code != http.StatusBadRequest {
		t.Fatalf("wrong verifier: %d", rec.Code)
	}
	form.Set("code_verifier", good)
	if rec := e.postToken(form, "imkerei", e.secrets["imkerei"]); rec.Code != http.StatusBadRequest {
		t.Fatalf("second try: %d, want 400", rec.Code)
	}
	if n := e.count("oidc_codes"); n != 0 {
		t.Fatalf("%d codes left", n)
	}
}

// Faulty authorize requests: unknown client and foreign redirect URI get
// 400 here, the others go back to the client with an error and no code.
func TestAuthorizeRejects(t *testing.T) {
	for _, tc := range []struct {
		name     string
		mod      func(q url.Values)
		redirect bool
		err      string
	}{
		{"unknown client_id", func(q url.Values) { q.Set("client_id", "fremd") }, false, "invalid_client"},
		{"no client_id", func(q url.Values) { q.Del("client_id") }, false, "invalid_client"},
		{"foreign redirect_uri", func(q url.Values) { q.Set("redirect_uri", "https://evil.example/cb") }, false, "invalid_redirect_uri"},
		{"redirect_uri of another client", func(q url.Values) { q.Set("redirect_uri", kasseRedirect) }, false, "invalid_redirect_uri"},
		{"redirect_uri with extra path", func(q url.Values) { q.Set("redirect_uri", imkereiRedirect+"/x") }, false, "invalid_redirect_uri"},
		{"no redirect_uri", func(q url.Values) { q.Del("redirect_uri") }, false, "invalid_redirect_uri"},
		{"parameter twice", func(q url.Values) { q.Add("redirect_uri", "https://evil.example/cb") }, false, "invalid_request"},
		{"plain challenge method", func(q url.Values) { q.Set("code_challenge_method", "plain") }, true, "invalid_request"},
		{"no challenge method", func(q url.Values) { q.Del("code_challenge_method") }, true, "invalid_request"},
		{"no code_challenge", func(q url.Values) { q.Del("code_challenge") }, true, "invalid_request"},
		{"malformed code_challenge", func(q url.Values) { q.Set("code_challenge", "short") }, true, "invalid_request"},
		{"no openid scope", func(q url.Values) { q.Set("scope", "profile") }, true, "invalid_scope"},
		{"implicit flow", func(q url.Values) { q.Set("response_type", "id_token") }, true, "unsupported_response_type"},
		{"hybrid flow", func(q url.Values) { q.Set("response_type", "code id_token") }, true, "unsupported_response_type"},
		{"nonce too long", func(q url.Values) { q.Set("nonce", strings.Repeat("n", 257)) }, true, "invalid_request"},
		{"request object", func(q url.Values) { q.Set("request", "eyJ") }, true, "request_not_supported"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			q := authParams("imkerei")
			tc.mod(q)
			rec := e.authorize(accMember, q)
			if tc.redirect {
				got := e.redirected(rec, imkereiRedirect)
				if got.Get("error") != tc.err || got.Get("state") != "st-1" || got.Has("code") {
					t.Fatalf("redirect query = %v, want error %s", got, tc.err)
				}
			} else {
				if rec.Code != http.StatusBadRequest || rec.Header().Get("Location") != "" {
					t.Fatalf("authorize: %d, Location %q; want 400 without redirect", rec.Code, rec.Header().Get("Location"))
				}
				if body := decodeJSON(t, rec.Body); body["error"] != tc.err {
					t.Fatalf("error = %v, want %s", body["error"], tc.err)
				}
			}
			if n := e.count("oidc_codes"); n != 0 {
				t.Fatalf("%d codes issued", n)
			}
		})
	}
}

// Without a session authorize sends the browser to sign in and back; with
// prompt=none it answers login_required.
func TestAuthorizeWithoutSession(t *testing.T) {
	e := newEnv(t)
	q := authParams("imkerei")
	rec := e.authorize("", q)
	loc, err := url.Parse(rec.Header().Get("Location"))
	if rec.Code != http.StatusFound || err != nil || loc.Path != "/anmelden" || loc.Host != "" {
		t.Fatalf("authorize: %d, Location %q", rec.Code, rec.Header().Get("Location"))
	}
	back := loc.Query().Get("weiter")
	if !strings.HasPrefix(back, AuthorizePath+"?") {
		t.Fatalf("weiter = %q", back)
	}
	// Following weiter after sign-in gives the code.
	r := httptest.NewRequest("GET", back, nil)
	r.Header.Set("X-Test-Account", accMember)
	if got := e.redirected(e.serve(r), imkereiRedirect); got.Get("code") == "" || got.Get("state") != "st-1" {
		t.Fatalf("after sign-in: %v", got)
	}

	q.Set("prompt", "none")
	got := e.redirected(e.authorize("", q), imkereiRedirect)
	if got.Get("error") != "login_required" || got.Get("state") != "st-1" || got.Has("code") {
		t.Fatalf("prompt=none: %v", got)
	}
	// With a session prompt=none signs in silently.
	if got := e.redirected(e.authorize(accMember, q), imkereiRedirect); got.Get("code") == "" {
		t.Fatalf("prompt=none with session: %v", got)
	}
}

// A locked account gets no code; its token stops working at once, and a
// deleted account takes codes and tokens with it.
func TestLockedAndDeletedAccounts(t *testing.T) {
	e := newEnv(t)
	tr := e.exchange(accMember, "imkerei")
	code := e.code(accMember, "imkerei")
	if _, err := e.st.DB().Exec(`UPDATE accounts SET disabled_at = '2026-10-23T09:00:00Z', disabled_reason = 'admin' WHERE id = ?`, accMember); err != nil {
		t.Fatal(err)
	}
	if rec := e.userinfo("GET", tr.AccessToken); rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Header().Get("WWW-Authenticate"), "invalid_token") {
		t.Fatalf("userinfo after lock: %d %s", rec.Code, rec.Body)
	}
	if rec := e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"]); rec.Code != http.StatusBadRequest {
		t.Fatalf("token after lock: %d %s", rec.Code, rec.Body)
	}
	got := e.redirected(e.authorize(accMember, authParams("imkerei")), imkereiRedirect)
	if got.Get("error") != "access_denied" || got.Has("code") {
		t.Fatalf("authorize for locked account: %v", got)
	}

	e.code(accNone, "imkerei")
	e.exchange(accNone, "imkerei")
	if _, err := e.st.DB().Exec(`DELETE FROM accounts WHERE id = ?`, accNone); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT (SELECT COUNT(*) FROM oidc_codes WHERE account_id = ?) + (SELECT COUNT(*) FROM oidc_tokens WHERE account_id = ?)`, accNone, accNone).Scan(&n); err != nil || n != 0 {
		t.Fatalf("%d codes and tokens of the deleted account left (%v)", n, err)
	}
}

func TestUserInfoRejects(t *testing.T) {
	e := newEnv(t)
	tr := e.exchange(accMember, "imkerei")
	for _, tc := range []struct {
		name string
		req  func() *http.Request
	}{
		{"no token", func() *http.Request { return httptest.NewRequest("GET", UserInfoPath, nil) }},
		{"unknown token", func() *http.Request {
			r := httptest.NewRequest("GET", UserInfoPath, nil)
			r.Header.Set("Authorization", "Bearer "+NewSecret())
			return r
		}},
		{"other scheme", func() *http.Request {
			r := httptest.NewRequest("GET", UserInfoPath, nil)
			r.Header.Set("Authorization", "Basic "+tr.AccessToken)
			return r
		}},
		{"token in the query", func() *http.Request {
			return httptest.NewRequest("GET", UserInfoPath+"?access_token="+tr.AccessToken, nil)
		}},
		{"token as cookie", func() *http.Request {
			r := httptest.NewRequest("GET", UserInfoPath, nil)
			r.AddCookie(&http.Cookie{Name: "access_token", Value: tr.AccessToken})
			return r
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if rec := e.serve(tc.req()); rec.Code != http.StatusUnauthorized {
				t.Fatalf("userinfo: %d %s", rec.Code, rec.Body)
			}
		})
	}
	t.Run("expired token", func(t *testing.T) {
		e.now = e.now.Add(TokenTTL)
		if rec := e.userinfo("GET", tr.AccessToken); rec.Code != http.StatusUnauthorized {
			t.Fatalf("userinfo: %d %s", rec.Code, rec.Body)
		}
	})
}

// Two clients see different subjects for one account; one client sees the
// same subject after a restart.
func TestPairwiseSubject(t *testing.T) {
	e := newEnv(t)
	sub := func(account, client string) string {
		_, c := e.verifyIDToken(e.exchange(account, client).IDToken)
		return c["sub"].(string)
	}
	imkerei, kasse := sub(accMember, "imkerei"), sub(accMember, "kasse")
	if imkerei == kasse {
		t.Fatal("two clients got the same sub")
	}
	if sub(accNone, "imkerei") == imkerei {
		t.Fatal("two accounts got the same sub")
	}
	e.restart(testKey)
	if again := sub(accMember, "imkerei"); again != imkerei {
		t.Fatalf("sub after restart = %q, want %q", again, imkerei)
	}
}

// The account language goes out as locale in ID token and UserInfo, and
// only when the account chose one.
func TestLocaleClaim(t *testing.T) {
	e := newEnv(t)
	if _, err := e.st.DB().Exec(`UPDATE accounts SET language = 'en' WHERE id = ?`, accMember); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		account string
		locale  any
	}{{accMember, "en"}, {accNone, nil}} {
		rec := e.postToken(tokenForm("imkerei", e.code(tc.account, "imkerei")), "imkerei", e.secrets["imkerei"])
		var tr tokenResponse
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &tr) != nil {
			t.Fatalf("token: %d %s", rec.Code, rec.Body)
		}
		_, idt := e.verifyIDToken(tr.IDToken)
		ui := decodeJSON(t, e.userinfo("GET", tr.AccessToken).Body)
		for where, m := range map[string]map[string]any{"id_token": idt, "userinfo": ui} {
			if got, ok := m["locale"]; got != tc.locale || (tc.locale == nil && ok) {
				t.Errorf("%s: %s locale = %v (present %v), want %v", tc.account, where, got, ok, tc.locale)
			}
		}
	}
}

func TestDiscovery(t *testing.T) {
	e := newEnv(t)
	rec := e.serve(httptest.NewRequest("GET", DiscoveryPath, nil))
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("discovery: %d %s", rec.Code, rec.Body)
	}
	d := decodeJSON(t, rec.Body)
	for k, want := range map[string]string{
		"issuer":                                issuer,
		"authorization_endpoint":                issuer + "/oidc/authorize",
		"token_endpoint":                        issuer + "/oidc/token",
		"userinfo_endpoint":                     issuer + "/oidc/userinfo",
		"jwks_uri":                              issuer + "/oidc/jwks",
		"code_challenge_methods_supported":      "[S256]",
		"id_token_signing_alg_values_supported": "[ES256]",
		"subject_types_supported":               "[pairwise]",
		"response_types_supported":              "[code]",
		"grant_types_supported":                 "[authorization_code]",
		"token_endpoint_auth_methods_supported": "[client_secret_basic client_secret_post]",
		"claims_supported":                      "[iss sub aud exp iat auth_time nonce name locale vos_rights vos_guest]",
	} {
		if got := fmt.Sprint(d[k]); got != want {
			t.Errorf("%s = %s, want %s", k, got, want)
		}
	}
}

// The issuer drops a trailing slash of public_url.
func TestIssuerWithoutTrailingSlash(t *testing.T) {
	e := newEnv(t)
	p, err := New(context.Background(), e.st, e.log, Options{Issuer: "https://verein.example/", Key: testKey, Sessions: sessions{}, Accounts: dbAccounts{e.st}, Rights: testRights})
	if err != nil {
		t.Fatal(err)
	}
	if p.Issuer() != "https://verein.example" {
		t.Fatalf("issuer = %q", p.Issuer())
	}
}

// The signing key survives a restart; with another core key it cannot be
// read, so the provider makes a new one and warns.
func TestSigningKey(t *testing.T) {
	e := newEnv(t)
	kid := e.p.key.kid
	var sealed []byte
	if err := e.st.DB().QueryRow(`SELECT private_enc FROM oidc_signing_keys`).Scan(&sealed); err != nil {
		t.Fatal(err)
	}
	raw, _ := e.p.key.priv.Bytes()
	if bytes.Contains(sealed, raw) {
		t.Fatal("private key stored in plain text")
	}
	e.restart(testKey)
	if e.p.key.kid != kid || e.count("oidc_signing_keys") != 1 {
		t.Fatalf("kid after restart = %s, want %s", e.p.key.kid, kid)
	}
	if strings.Contains(e.logs.String(), "WARN") {
		t.Fatalf("warning with the right key: %s", e.logs)
	}
	e.restart(bytes.Repeat([]byte{0x43}, keySize))
	if e.p.key.kid == kid || e.count("oidc_signing_keys") != 1 || !strings.Contains(e.logs.String(), "does not decrypt") {
		t.Fatalf("kid %s (old %s), logs %s", e.p.key.kid, kid, e.logs)
	}
}

func TestPurgeExpired(t *testing.T) {
	e := newEnv(t)
	e.code(accMember, "imkerei")
	e.exchange(accMember, "imkerei")
	e.now = e.now.Add(CodeTTL)
	e.code(accMember, "kasse") // still valid at purge time
	if n, err := e.p.PurgeExpired(context.Background()); err != nil || n != 1 {
		t.Fatalf("purge = %d, %v; want the expired code", n, err)
	}
	e.now = e.now.Add(TokenTTL)
	if n, err := e.p.PurgeExpired(context.Background()); err != nil || n != 2 {
		t.Fatalf("purge = %d, %v; want the second code and the token", n, err)
	}
	if e.count("oidc_codes")+e.count("oidc_tokens") != 0 {
		t.Fatal("rows left")
	}
}

// Logs never carry codes, tokens or secrets, not even on errors.
func TestNothingSecretInLogs(t *testing.T) {
	var buf bytes.Buffer
	prev := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(prev) })

	e := newEnv(t)
	code := e.code(accMember, "imkerei")
	rec := e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
	var tr tokenResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &tr)
	e.userinfo("GET", tr.AccessToken)
	e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
	// A database failure makes the handlers log.
	_ = e.st.Close()
	e.postToken(tokenForm("imkerei", code), "imkerei", e.secrets["imkerei"])
	e.userinfo("GET", tr.AccessToken)
	e.authorize(accMember, authParams("imkerei"))
	logs := buf.String() + e.logs.String()
	if !strings.Contains(logs, "oidc:") {
		t.Fatalf("expected error lines, got %q", logs)
	}
	for _, s := range []string{code, tr.AccessToken, tr.IDToken, e.secrets["imkerei"], e.secrets["kasse"]} {
		if s == "" || strings.Contains(logs, s) {
			t.Fatalf("a secret reached the logs (or is empty): %q", s)
		}
	}
}

// A guest gets an error page, never a code, the sign-in page or a
// redirect to the module, with prompt=none as well (access.ModuleVisible:
// no module for guests yet).
func TestAuthorizeGuest(t *testing.T) {
	e := newEnv(t)
	for _, prompt := range []string{"", "none"} {
		q := authParams("imkerei")
		if prompt != "" {
			q.Set("prompt", prompt)
		}
		r := httptest.NewRequest("GET", AuthorizePath+"?"+q.Encode(), nil)
		r.Header.Set("X-Test-Guest", "1")
		r.Header.Set("Accept", "text/html")
		rec := e.serve(r)
		if rec.Code != http.StatusForbidden || rec.Header().Get("Location") != "" || !strings.Contains(rec.Body.String(), "guest_not_allowed") {
			t.Fatalf("prompt %q: %d %q %s", prompt, rec.Code, rec.Header().Get("Location"), rec.Body)
		}
	}
	var n int
	if err := e.st.DB().QueryRow(`SELECT COUNT(*) FROM oidc_codes`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("codes %d, %v", n, err)
	}
}
