package main

import (
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// The made-up OIDC provider: the endpoints of the core (docs/
// module-anmeldung.md) for one client, the module, and the test person
// (Anna, or a guest by PersonCookie), who is signed in without asking.
const (
	codeTTL    = 60 * time.Second
	idTokenTTL = 5 * time.Minute
	callTTL    = 60 * time.Second
	// backChannel is how the module reaches the test core (VOS_CORE_URL).
	backChannel = "http://" + Addr
)

// grant is a code handed out by authorize.
type grant struct {
	challenge, nonce, redirectURI string
	// language is the account language from the browser's cookie at
	// authorize; the token request comes from the module without it.
	language string
	// person is who PersonCookie named at authorize, guest whether it is
	// one of the guests.
	person            Person
	guest             bool
	authTime, expires time.Time
}

func (tc *TestCore) redirectURI() string { return tc.moduleURL + "/callback" }

// discovery is the provider configuration; like the core, it names the
// back channel for the endpoints the module calls itself when asked over
// the back channel.
func (tc *TestCore) discovery(w http.ResponseWriter, r *http.Request) {
	back := PublicURL
	if r.Host == Addr {
		back = backChannel
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         PublicURL,
		"authorization_endpoint":                         PublicURL + "/oidc/authorize",
		"token_endpoint":                                 back + "/oidc/token",
		"jwks_uri":                                       back + "/oidc/jwks",
		"scopes_supported":                               []string{"openid"},
		"response_types_supported":                       []string{"code"},
		"grant_types_supported":                          []string{"authorization_code"},
		"subject_types_supported":                        []string{"pairwise"},
		"id_token_signing_alg_values_supported":          []string{"ES256"},
		"token_endpoint_auth_methods_supported":          []string{"client_secret_basic"},
		"code_challenge_methods_supported":               []string{"S256"},
		"claims_supported":                               []string{"iss", "sub", "aud", "exp", "iat", "auth_time", "nonce", "name", "locale", "vos_rights", "vos_guest"},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (tc *TestCore) jwks(w http.ResponseWriter, _ *http.Request) {
	b, err := tc.key.PublicKey.Bytes()
	if err != nil {
		http.Error(w, "key", http.StatusInternalServerError)
		return
	}
	enc := base64.RawURLEncoding
	w.Header().Set("Cache-Control", "public, max-age=300")
	writeJSON(w, http.StatusOK, map[string]any{"keys": []map[string]string{{
		"kty": "EC", "crv": "P-256", "x": enc.EncodeToString(b[1:33]), "y": enc.EncodeToString(b[33:65]),
		"use": "sig", "alg": "ES256", "kid": tc.kid,
	}}})
}

// authorize signs the test person in without asking. A wrong client or
// redirect URI gets a plain 400 and never a redirect; every other mistake
// goes back to the module as an OAuth error.
func (tc *TestCore) authorize(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	q := r.URL.Query()
	for _, k := range []string{"client_id", "redirect_uri", "response_type", "scope", "state", "nonce", "code_challenge", "code_challenge_method"} {
		if len(q[k]) > 1 {
			http.Error(w, "parameter "+k+" more than once", http.StatusBadRequest)
			return
		}
	}
	if q.Get("client_id") != tc.moduleID {
		http.Error(w, "unknown client", http.StatusBadRequest)
		return
	}
	redirect := q.Get("redirect_uri")
	if redirect != tc.redirectURI() {
		http.Error(w, "redirect_uri is not the one of the module", http.StatusBadRequest)
		return
	}
	back := func(params url.Values) {
		params.Set("iss", PublicURL)
		if s := q.Get("state"); s != "" {
			params.Set("state", s)
		}
		w.Header().Set("Location", redirect+"?"+params.Encode())
		w.WriteHeader(http.StatusFound)
	}
	fail := func(code string) { back(url.Values{"error": {code}}) }
	switch {
	case q.Get("response_type") != "code":
		fail("unsupported_response_type")
		return
	case !slices.Contains(strings.Fields(q.Get("scope")), "openid"):
		fail("invalid_scope")
		return
	case q.Get("nonce") == "", q.Get("state") == "":
		fail("invalid_request")
		return
	case q.Get("code_challenge_method") != "S256" || len(q.Get("code_challenge")) != 43:
		fail("invalid_request")
		return
	}
	code := randomString(32)
	now := tc.now()
	tc.mu.Lock()
	for c, g := range tc.codes {
		if now.After(g.expires) {
			delete(tc.codes, c)
		}
	}
	who, guest := cookiePerson(r)
	tc.codes[code] = grant{
		challenge: q.Get("code_challenge"), nonce: q.Get("nonce"), redirectURI: redirect, language: cookieLanguage(r),
		person: who, guest: guest, authTime: now, expires: now.Add(codeTTL),
	}
	tc.mu.Unlock()
	back(url.Values{"code": {code}})
}

func tokenError(w http.ResponseWriter, status int, code string) {
	if status == http.StatusUnauthorized {
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
	}
	writeJSON(w, status, map[string]string{"error": code})
}

// token redeems a code once: client_secret_basic, the same redirect URI
// and the PKCE verifier of the challenge.
func (tc *TestCore) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Pragma", "no-cache")
	if !tc.clientOK(r) {
		tokenError(w, http.StatusUnauthorized, "invalid_client")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	if err := r.ParseForm(); err != nil {
		tokenError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	f := r.PostForm
	if f.Get("grant_type") != "authorization_code" {
		tokenError(w, http.StatusBadRequest, "unsupported_grant_type")
		return
	}
	code := f.Get("code")
	tc.mu.Lock()
	g, ok := tc.codes[code]
	delete(tc.codes, code)
	tc.mu.Unlock()
	now := tc.now()
	switch {
	case !ok || now.After(g.expires):
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	case f.Get("redirect_uri") != g.redirectURI:
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	case subtle.ConstantTimeCompare([]byte(s256(f.Get("code_verifier"))), []byte(g.challenge)) != 1:
		tokenError(w, http.StatusBadRequest, "invalid_grant")
		return
	}
	rights := tc.rights
	switch {
	case g.guest:
		rights = tc.guestRights
	case g.person == ida:
		rights = []string{}
	case g.person == kai:
		rights = tc.partial
	case g.person == lea:
		rights = tc.mixed
	case g.person == ina:
		rights = tc.auditor
	case g.person == ole:
		rights = tc.coAuditor
	case g.person == vera:
		rights = tc.confirm
	}
	if rights == nil {
		rights = []string{}
	}
	claims := map[string]any{
		"iss": PublicURL, "sub": g.person.Sub, "aud": tc.moduleID,
		"exp": now.Add(idTokenTTL).Unix(), "iat": now.Unix(), "auth_time": g.authTime.Unix(),
		"nonce": g.nonce, "name": g.person.Name, "vos_rights": rights,
	}
	if g.guest {
		claims["vos_guest"] = true
	}
	if g.language != "" {
		claims["locale"] = g.language
	}
	idToken, err := tc.sign("JWT", claims)
	if err != nil {
		tokenError(w, http.StatusInternalServerError, "server_error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": randomString(32), "token_type": "Bearer", "expires_in": int(idTokenTTL / time.Second), "id_token": idToken,
	})
}

// callToken is a token for one call of the test core to /vos/* of the
// module, as the core signs them (core/internal/oidc/calltoken.go).
func (tc *TestCore) callToken(method, target string) (string, error) {
	now := tc.now()
	return tc.sign("vos-call+jwt", map[string]any{
		"iss": PublicURL, "aud": tc.moduleID, "iat": now.Unix(), "exp": now.Add(callTTL).Unix(),
		"jti": randomString(16), "htm": method, "vos_path": target,
	})
}

func s256(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
