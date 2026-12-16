package oidc

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// maxForm limits the body of token and userinfo requests.
const maxForm = 8 << 10

const maxNonce = 256

var (
	// challengePattern is base64url of a SHA-256 hash (RFC 7636 §4.2).
	challengePattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	// verifierPattern is the code_verifier of RFC 7636 §4.1.
	verifierPattern = regexp.MustCompile(`^[A-Za-z0-9._~-]{43,128}$`)
)

// Handler serves DiscoveryPath and everything below Prefix.
func (p *Provider) Handler() http.Handler {
	mux := routes.NewMux()
	mux.HandleFunc("GET "+DiscoveryPath, p.discovery)
	mux.HandleFunc("GET "+JWKSPath, p.jwks)
	mux.HandleFunc("GET "+AuthorizePath, p.authorize)
	mux.HandleFunc("POST "+TokenPath, p.token)
	mux.HandleFunc("GET "+UserInfoPath, p.userinfo)
	mux.HandleFunc("POST "+UserInfoPath, p.userinfo)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		mux.ServeHTTP(w, r)
	})
}

// discovery is the provider configuration. Over the back channel the
// endpoints a module calls itself lie under manifest.CoreURL, as with the
// backchannel hostname of Keycloak; issuer and authorization endpoint,
// which the browser sees, stay public.
func (p *Provider) discovery(w http.ResponseWriter, r *http.Request) {
	back := p.issuer
	if _, ok := ModuleFrom(r.Context()); ok {
		back = manifest.CoreURL
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                         p.issuer,
		"authorization_endpoint":                         p.issuer + AuthorizePath,
		"token_endpoint":                                 back + TokenPath,
		"userinfo_endpoint":                              back + UserInfoPath,
		"jwks_uri":                                       back + JWKSPath,
		"scopes_supported":                               []string{"openid"},
		"response_types_supported":                       []string{"code"},
		"response_modes_supported":                       []string{"query"},
		"grant_types_supported":                          []string{"authorization_code"},
		"subject_types_supported":                        []string{"pairwise"},
		"id_token_signing_alg_values_supported":          []string{"ES256"},
		"token_endpoint_auth_methods_supported":          []string{"client_secret_basic", "client_secret_post"},
		"code_challenge_methods_supported":               []string{"S256"},
		"claims_supported":                               []string{"iss", "sub", "aud", "exp", "iat", "auth_time", "nonce", "name", "locale", "vos_rights", "vos_guest"},
		"prompt_values_supported":                        []string{"none"},
		"authorization_response_iss_parameter_supported": true,
	})
}

func (p *Provider) jwks(w http.ResponseWriter, _ *http.Request) {
	k, err := p.key.jwk()
	if err != nil {
		slog.Error("oidc: jwks", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, jwks{Keys: []jwk{k}})
}

type oauthError struct {
	Error string `json:"error"`
}

// SingleParams returns the parameters of v, refusing any that appears
// more than once (RFC 6749 §3.1 and §3.2).
func SingleParams(v url.Values) (map[string]string, bool) {
	out := make(map[string]string, len(v))
	for k, vs := range v {
		if len(vs) != 1 {
			return nil, false
		}
		out[k] = vs[0]
	}
	return out, true
}

// authorize is the authorization endpoint (OIDC Core §3.1.2). Until
// client and redirect URI are known, errors are answered here with 400
// and never redirected, so the endpoint is no open redirector.
func (p *Provider) authorize(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q, ok := SingleParams(r.URL.Query())
	if !ok {
		AuthorizeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	c, err := getClient(ctx, p.db, q["client_id"])
	if errors.Is(err, ErrUnknownClient) {
		AuthorizeError(w, r, http.StatusBadRequest, "invalid_client")
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: authorize", "err", err)
		AuthorizeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	redirectURI := q["redirect_uri"]
	if !slices.Contains(c.RedirectURIs, redirectURI) {
		AuthorizeError(w, r, http.StatusBadRequest, "invalid_redirect_uri")
		return
	}

	state := q["state"]
	fail := func(code string) { p.redirect(w, r, redirectURI, url.Values{"error": {code}}, state) }
	switch {
	case q["response_type"] != "code":
		fail("unsupported_response_type")
		return
	case !slices.Contains(strings.Fields(q["scope"]), "openid"):
		fail("invalid_scope")
		return
	case q["code_challenge_method"] != "S256" || !challengePattern.MatchString(q["code_challenge"]):
		fail("invalid_request")
		return
	case len(q["nonce"]) > maxNonce:
		fail("invalid_request")
		return
	case q["request"] != "" || q["request_uri"] != "":
		fail("request_not_supported")
		return
	}

	prompt := strings.Fields(q["prompt"])
	none := slices.Contains(prompt, "none")
	if none && len(prompt) > 1 {
		fail("invalid_request")
		return
	}
	principal, err := p.sessions.Identify(r)
	if errors.Is(err, access.ErrUnauthenticated) {
		if gp, ok := p.guest(r); ok {
			// A guest signs in only to a module where it has an effective
			// guest right; otherwise an error page, never the sign-in page
			// or a redirect. auth_time is the start of its device session.
			if !p.guestVisible(r, c, gp) {
				AuthorizeError(w, r, http.StatusForbidden, "guest_not_allowed")
				return
			}
			principal, err = gp, nil
		}
	}
	if errors.Is(err, access.ErrUnauthenticated) {
		if none {
			fail("login_required")
			return
		}
		// The sign-in page comes back here; it follows only paths starting
		// with AuthorizePath+"?", see web/app/src/pages/sign-in.tsx.
		back := AuthorizePath + "?" + r.URL.RawQuery
		http.Redirect(w, r, p.signIn+"?"+url.Values{signInParameter: {back}}.Encode(), http.StatusFound)
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: authorize: identify", "err", err)
		fail("server_error")
		return
	}
	acc, err := p.accounts.Account(ctx, principal.ID)
	if errors.Is(err, ErrNoAccount) || (err == nil && !acc.Active) {
		fail("access_denied")
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: authorize: account", "err", err)
		fail("server_error")
		return
	}

	now := p.now()
	authTime := principal.SignedInAt
	if authTime.IsZero() {
		authTime = now
	}
	code := NewSecret()
	if _, err := p.db.ExecContext(ctx, `INSERT INTO oidc_codes (code_hash, client_id, account_id, redirect_uri, code_challenge, nonce, auth_time, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		HashSecret(code), c.ID, principal.ID, redirectURI, q["code_challenge"], q["nonce"], formatTime(authTime), formatTime(now.Add(CodeTTL))); err != nil {
		slog.ErrorContext(ctx, "oidc: authorize: store code", "err", err)
		fail("server_error")
		return
	}
	p.redirect(w, r, redirectURI, url.Values{"code": {code}}, state)
}

// guest returns the principal of a guest if r comes from one.
func (p *Provider) guest(r *http.Request) (access.Principal, bool) {
	if p.guests == nil {
		return access.Principal{}, false
	}
	gp, err := p.guests.Identify(r)
	if err != nil || !gp.Guest {
		return access.Principal{}, false
	}
	return gp, true
}

// guestVisible reports whether the guest gp may sign in to c: only with an
// effective guest right from the stored manifest (access.ModuleVisible). A
// failed check refuses.
func (p *Provider) guestVisible(r *http.Request, c Client, gp access.Principal) bool {
	ok, err := access.ModuleVisible(r.Context(), p.rights, gp.ID, moduleOf(c))
	if err != nil {
		slog.ErrorContext(r.Context(), "oidc: authorize: guest rights", "module", c.ID, "err", err)
		return false
	}
	if !ok {
		slog.InfoContext(r.Context(), "oidc: authorize: guest not allowed", "module", c.ID)
	}
	return ok
}

// moduleOf is c as access sees it: the rights and guest rights of the
// stored manifest, the one the administration agreed to.
func moduleOf(c Client) access.Module {
	return access.Module{ID: c.ID, Rights: c.Manifest.Provides.Rights, GuestRights: c.Manifest.Provides.GuestRights}
}

// redirect sends the browser back to the client with params, state and
// iss (RFC 9207) added to the query of the registered redirect URI.
func (p *Provider) redirect(w http.ResponseWriter, r *http.Request, redirectURI string, params url.Values, state string) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	q := u.Query()
	for k, vs := range params {
		q[k] = vs
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", p.issuer)
	u.RawQuery = q.Encode()
	http.Redirect(w, r, u.String(), http.StatusFound)
}

// tokenResponse is the successful answer of the token endpoint.
type tokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int    `json:"expires_in"`
	IDToken     string `json:"id_token"`
	Scope       string `json:"scope"`
}

// idToken holds the claims of an ID token (OIDC Core §2).
type idToken struct {
	Iss      string `json:"iss"`
	Aud      string `json:"aud"`
	Exp      int64  `json:"exp"`
	Iat      int64  `json:"iat"`
	AuthTime int64  `json:"auth_time"`
	Nonce    string `json:"nonce,omitempty"`
	claims
}

// token is the token endpoint (OIDC Core §3.1.3). The client always
// authenticates first; the code is deleted when it is looked up, so it
// counts only once even if a later check fails.
func (p *Provider) token(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Pragma", "no-cache")
	form, ok := ReadForm(w, r)
	if !ok {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	c, basic, err := p.authenticateClient(ctx, r, form)
	if err != nil {
		if errors.Is(err, errInvalidRequest) {
			writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
			return
		}
		if !errors.Is(err, ErrInvalidClient) {
			slog.ErrorContext(ctx, "oidc: token: client", "err", err)
			writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
			return
		}
		if basic {
			w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		}
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "invalid_client"})
		return
	}
	if form["grant_type"] != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "unsupported_grant_type"})
		return
	}
	invalidGrant := func() { writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_grant"}) }
	code := form["code"]
	if code == "" {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	var clientID, accountID, redirectURI, challenge, nonce, authTimeRaw, expiresRaw string
	err = p.db.QueryRowContext(ctx, `DELETE FROM oidc_codes WHERE code_hash = ?
		RETURNING client_id, account_id, redirect_uri, code_challenge, nonce, auth_time, expires_at`, HashSecret(code)).
		Scan(&clientID, &accountID, &redirectURI, &challenge, &nonce, &authTimeRaw, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		invalidGrant()
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: token: redeem code", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	now := p.now()
	expires, err1 := parseTime(expiresRaw)
	authTime, err2 := parseTime(authTimeRaw)
	verifier := form["code_verifier"]
	switch {
	case err1 != nil || err2 != nil || !now.Before(expires),
		clientID != c.ID,
		form["redirect_uri"] != redirectURI,
		!verifierPattern.MatchString(verifier),
		subtle.ConstantTimeCompare([]byte(S256(verifier)), []byte(challenge)) != 1:
		invalidGrant()
		return
	}
	cl, err := p.userClaims(ctx, c, accountID)
	if errors.Is(err, ErrNoAccount) {
		invalidGrant()
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: token: claims", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	idt, err := p.key.sign(idToken{
		Iss:      p.issuer,
		Aud:      c.ID,
		Exp:      now.Add(IDTokenTTL).Unix(),
		Iat:      now.Unix(),
		AuthTime: authTime.Unix(),
		Nonce:    nonce,
		claims:   cl,
	})
	if err != nil {
		slog.ErrorContext(ctx, "oidc: token: sign", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	accessToken := NewSecret()
	err = p.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO oidc_tokens (token_hash, client_id, account_id, expires_at) VALUES (?, ?, ?, ?)`,
			HashSecret(accessToken), c.ID, accountID, formatTime(now.Add(TokenTTL))); err != nil {
			return err
		}
		_, err := p.log.AppendTx(ctx, tx, audit.Entry{
			Actor:  audit.Actor{Type: audit.ActorUser, ID: accountID},
			Action: ActionLogin,
			Target: audit.Target{Type: TargetClient, ID: c.ID},
		})
		return err
	})
	if err != nil {
		slog.ErrorContext(ctx, "oidc: token: store token", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken: accessToken,
		TokenType:   "Bearer",
		ExpiresIn:   int(TokenTTL.Seconds()),
		IDToken:     idt,
		Scope:       "openid",
	})
}

var (
	// ErrInvalidClient means the client is unknown, its stored manifest is
	// invalid or the secret does not match (OAuth "invalid_client").
	ErrInvalidClient  = errors.New("oidc: invalid client")
	errInvalidRequest = errors.New("invalid request")
)

// BasicCredentials returns client_id and client_secret of the
// Authorization header with the Basic scheme, both form-decoded as
// client_secret_basic requires (RFC 6749 §2.3.1). ok is false without the
// header or if a part does not decode.
func BasicCredentials(r *http.Request) (id, secret string, ok bool) {
	id, secret, ok = r.BasicAuth()
	if !ok {
		return "", "", false
	}
	var err1, err2 error
	id, err1 = url.QueryUnescape(id)
	secret, err2 = url.QueryUnescape(secret)
	if err1 != nil || err2 != nil {
		return "", "", false
	}
	return id, secret, true
}

// VerifyClient returns the client id if secret is its client secret, and
// ErrInvalidClient otherwise. The secret is compared as SHA-256 in
// constant time; an unknown client costs the same comparison, so the
// answer time says little about whether the ID exists. Other modules of
// the core (POST /api/v1/module/notifications) authenticate modules with it.
//
// Over the back channel of a module (WithModule) only that module's
// client counts: the credentials of another module are invalid there,
// after the same lookup and comparison, so a module that learnt a foreign
// secret cannot use it.
func (p *Provider) VerifyClient(ctx context.Context, id, secret string) (Client, error) {
	if id == "" || secret == "" {
		return Client{}, ErrInvalidClient
	}
	c, err := getClient(ctx, p.db, id)
	if errors.Is(err, ErrUnknownClient) {
		subtle.ConstantTimeCompare(HashSecret(secret), make([]byte, sha256.Size))
		return Client{}, ErrInvalidClient
	}
	if err != nil {
		return Client{}, err
	}
	match := subtle.ConstantTimeCompare(HashSecret(secret), c.secretHash) == 1
	if mod, ok := ModuleFrom(ctx); ok && mod != id {
		match = false
	}
	if !match {
		return Client{}, ErrInvalidClient
	}
	return c, nil
}

// Subject returns the pairwise subject (claim "sub") of accountID for the
// module clientID, the same the module gets at sign-in.
func (p *Provider) Subject(clientID, accountID string) string {
	return pairwise(p.subKey, clientID, accountID)
}

// authenticateClient checks client_secret_basic or client_secret_post
// (RFC 6749 §2.3.1); using both at once is an invalid request. basic
// reports whether the client tried the Authorization header.
func (p *Provider) authenticateClient(ctx context.Context, r *http.Request, form map[string]string) (c Client, basic bool, err error) {
	_, _, basic = r.BasicAuth()
	var id, secret string
	if basic {
		if _, posted := form["client_secret"]; posted {
			return Client{}, true, errInvalidRequest
		}
		var ok bool
		if id, secret, ok = BasicCredentials(r); !ok {
			return Client{}, true, ErrInvalidClient
		}
		if formID, ok := form["client_id"]; ok && formID != id {
			return Client{}, true, errInvalidRequest
		}
	} else {
		if r.Header.Get("Authorization") != "" {
			return Client{}, false, ErrInvalidClient
		}
		id, secret = form["client_id"], form["client_secret"]
	}
	c, err = p.VerifyClient(ctx, id, secret)
	return c, basic, err
}

// ReadForm parses an application/x-www-form-urlencoded body of at most
// maxForm bytes with every parameter at most once. Query parameters do not
// count: secrets in the URL end up in logs.
func ReadForm(w http.ResponseWriter, r *http.Request) (map[string]string, bool) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/x-www-form-urlencoded" {
		return nil, false
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		return nil, false
	}
	return SingleParams(r.PostForm)
}

// userinfo is the UserInfo endpoint (OIDC Core §5.3). Only the bearer
// token in the Authorization header counts, never a cookie.
func (p *Provider) userinfo(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	unauthorized := func() {
		w.Header().Set("WWW-Authenticate", `Bearer error="invalid_token"`)
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "invalid_token"})
	}
	hs := r.Header.Values("Authorization")
	const scheme = "Bearer "
	if len(hs) != 1 || len(hs[0]) <= len(scheme) || !strings.EqualFold(hs[0][:len(scheme)], scheme) {
		unauthorized()
		return
	}
	token := strings.TrimSpace(hs[0][len(scheme):])
	var clientID, accountID, expiresRaw string
	err := p.db.QueryRowContext(ctx, `SELECT client_id, account_id, expires_at FROM oidc_tokens WHERE token_hash = ?`, HashSecret(token)).
		Scan(&clientID, &accountID, &expiresRaw)
	if errors.Is(err, sql.ErrNoRows) {
		unauthorized()
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: userinfo", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	if expires, err := parseTime(expiresRaw); err != nil || !p.now().Before(expires) {
		unauthorized()
		return
	}
	// Over the back channel only tokens of the own client.
	if mod, ok := ModuleFrom(ctx); ok && mod != clientID {
		unauthorized()
		return
	}
	c, err := getClient(ctx, p.db, clientID)
	if errors.Is(err, ErrUnknownClient) {
		unauthorized()
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: userinfo: client", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	cl, err := p.userClaims(ctx, c, accountID)
	if errors.Is(err, ErrNoAccount) {
		unauthorized()
		return
	}
	if err != nil {
		slog.ErrorContext(ctx, "oidc: userinfo: claims", "err", err)
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, cl)
}

// ValidChallenge reports whether s is a code_challenge of the method S256:
// base64url of a SHA-256 hash (RFC 7636 §4.2).
func ValidChallenge(s string) bool { return challengePattern.MatchString(s) }

// ValidVerifier reports whether s is a code_verifier (RFC 7636 §4.1).
func ValidVerifier(s string) bool { return verifierPattern.MatchString(s) }

// S256 is the PKCE S256 transformation (RFC 7636 §4.2).
func S256(verifier string) string {
	return b64.EncodeToString(HashSecret(verifier))
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
