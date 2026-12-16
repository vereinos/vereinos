package mcp

import (
	"context"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/oauthex"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

const maxState = 512

type oauthError struct {
	Error string `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// resourceMetadata is the protected resource metadata (RFC 9728).
func (s *Service) resourceMetadata() http.Handler {
	return auth.ProtectedResourceMetadataHandler(&oauthex.ProtectedResourceMetadata{
		Resource:               s.resource,
		AuthorizationServers:   []string{s.issuer},
		ScopesSupported:        []string{Scope},
		BearerMethodsSupported: []string{"header"},
		ResourceName:           "VereinOS",
	})
}

// authServerMetadata is the metadata of the authorization server (RFC 8414).
func (s *Service) authServerMetadata(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, oauthex.AuthServerMeta{
		Issuer:                                     s.issuer,
		AuthorizationEndpoint:                      s.origin + AuthorizePath,
		TokenEndpoint:                              s.origin + TokenPath,
		RevocationEndpoint:                         s.origin + RevokePath,
		ScopesSupported:                            []string{Scope},
		ResponseTypesSupported:                     []string{"code"},
		ResponseModesSupported:                     []string{"query"},
		GrantTypesSupported:                        []string{"authorization_code", "refresh_token"},
		TokenEndpointAuthMethodsSupported:          []string{"none"},
		RevocationEndpointAuthMethodsSupported:     []string{"none"},
		CodeChallengeMethodsSupported:              []string{"S256"},
		ClientIDMetadataDocumentSupported:          true,
		AuthorizationResponseIssParameterSupported: true,
	})
}

// authorize is the authorization endpoint: code flow with PKCE S256 and
// the parameter resource (RFC 8707). Until client and redirect URI are
// known, errors are answered here and never redirected, so the endpoint
// is no open redirector.
func (s *Service) authorize(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q, ok := oidc.SingleParams(r.URL.Query())
	if !ok {
		oidc.AuthorizeError(w, r, http.StatusBadRequest, "invalid_request")
		return
	}
	c, err := s.client(ctx, q["client_id"])
	if errors.Is(err, errClient) {
		s.logger.InfoContext(ctx, "mcp: client metadata refused", "err", err)
		oidc.AuthorizeError(w, r, http.StatusBadRequest, "invalid_client_metadata")
		return
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: authorize: client", "err", err)
		oidc.AuthorizeError(w, r, http.StatusInternalServerError, "server_error")
		return
	}
	redirectURI := q["redirect_uri"]
	if !slices.Contains(c.RedirectURIs, redirectURI) {
		oidc.AuthorizeError(w, r, http.StatusBadRequest, "invalid_client_metadata")
		return
	}
	state := q["state"]
	if len(state) > maxState {
		s.redirect(w, r, redirectURI, url.Values{"error": {"invalid_request"}}, "")
		return
	}
	fail := func(code string) { s.redirect(w, r, redirectURI, url.Values{"error": {code}}, state) }
	switch {
	case q["response_type"] != "code":
		fail("unsupported_response_type")
		return
	case q["code_challenge_method"] != "S256" || !oidc.ValidChallenge(q["code_challenge"]):
		fail("invalid_request")
		return
	case q["resource"] != s.resource:
		fail("invalid_target")
		return
	case q["scope"] != "" && q["scope"] != Scope:
		fail("invalid_scope")
		return
	case q["request"] != "" || q["request_uri"] != "":
		fail("request_not_supported")
		return
	}

	principal, err := s.opts.Sessions.Identify(r)
	if errors.Is(err, access.ErrUnauthenticated) {
		// The sign-in page comes back here; it follows only paths starting
		// with AuthorizePath+"?", see web/app/src/pages/sign-in.tsx.
		back := AuthorizePath + "?" + r.URL.RawQuery
		http.Redirect(w, r, s.signIn+"?"+url.Values{signInParameter: {back}}.Encode(), http.StatusFound)
		return
	}
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: authorize: identify", "err", err)
		fail("server_error")
		return
	}
	_, active, err := s.activeAccount(ctx, principal.ID)
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: authorize: account", "err", err)
		fail("server_error")
		return
	}
	if !active {
		fail("access_denied")
		return
	}

	// An existing connection needs no new consent while the account still
	// holds the right.
	grantID, err := s.grantOf(ctx, principal.ID, c.ID)
	if err != nil {
		s.logger.ErrorContext(ctx, "mcp: authorize: grant", "err", err)
		fail("server_error")
		return
	}
	if grantID != "" {
		ok, err := s.opts.Rights.HasRight(ctx, principal.ID, access.MCPUse)
		if err != nil {
			s.logger.ErrorContext(ctx, "mcp: authorize: right", "err", err)
			fail("server_error")
			return
		}
		if ok {
			code := oidc.NewSecret()
			if _, err := s.db.ExecContext(ctx, `INSERT INTO mcp_codes (code_hash, grant_id, redirect_uri, code_challenge, expires_at) VALUES (?, ?, ?, ?, ?)`,
				oidc.HashSecret(code), grantID, redirectURI, q["code_challenge"], formatTime(s.now().Add(CodeTTL))); err != nil {
				s.logger.ErrorContext(ctx, "mcp: authorize: store code", "err", err)
				fail("server_error")
				return
			}
			s.redirect(w, r, redirectURI, url.Values{"code": {code}}, state)
			return
		}
	}

	id := newID()
	if _, err := s.db.ExecContext(ctx, `INSERT INTO mcp_requests (id, account_id, client_id, client_name, redirect_uri, state, code_challenge, scope, expires_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, principal.ID, c.ID, c.Name, redirectURI, state, q["code_challenge"], Scope, formatTime(s.now().Add(RequestTTL))); err != nil {
		s.logger.ErrorContext(ctx, "mcp: authorize: store request", "err", err)
		fail("server_error")
		return
	}
	http.Redirect(w, r, ConsentPage+"?"+url.Values{consentParameter: {id}}.Encode(), http.StatusFound)
}

// grantOf returns the ID of the connection of account and client, "" if
// there is none.
func (s *Service) grantOf(ctx context.Context, accountID, clientID string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT id FROM mcp_grants WHERE account_id = ? AND client_id = ? AND scope = ? AND expires_at > ?`,
		accountID, clientID, Scope, formatTime(s.now())).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}

// redirectURL is redirectURI with params, state and iss (RFC 9207) added
// to its query.
func (s *Service) redirectURL(redirectURI string, params url.Values, state string) (string, error) {
	u, err := url.Parse(redirectURI)
	if err != nil {
		return "", err
	}
	q := u.Query()
	for k, vs := range params {
		q[k] = vs
	}
	if state != "" {
		q.Set("state", state)
	}
	q.Set("iss", s.issuer)
	u.RawQuery = q.Encode()
	return u.String(), nil
}

func (s *Service) redirect(w http.ResponseWriter, r *http.Request, redirectURI string, params url.Values, state string) {
	to, err := s.redirectURL(redirectURI, params, state)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
		return
	}
	http.Redirect(w, r, to, http.StatusFound)
}

// tokenResponse is the successful answer of the token endpoint.
type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	TokenType    string `json:"token_type"`
	ExpiresIn    int    `json:"expires_in"`
	RefreshToken string `json:"refresh_token"`
	Scope        string `json:"scope"`
}

// token is the token endpoint for public clients (token_endpoint_auth_method
// none): authorization_code with PKCE and refresh_token with rotation.
func (s *Service) token(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Pragma", "no-cache")
	form, ok := oidc.ReadForm(w, r)
	var rt *refreshRow
	if form["grant_type"] == "refresh_token" && form["refresh_token"] != "" {
		rt = s.lookupRefresh(r.Context(), form["refresh_token"])
	}
	if !s.limitToken(w, r, rt) {
		return
	}
	if !ok {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	if r.Header.Get("Authorization") != "" || form["client_secret"] != "" {
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "invalid_client"})
		return
	}
	if form["client_id"] == "" {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	if res, ok := form["resource"]; ok && res != s.resource {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_target"})
		return
	}
	switch form["grant_type"] {
	case "authorization_code":
		s.redeemCode(w, r, form)
	case "refresh_token":
		s.refresh(w, r, form, rt)
	default:
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "unsupported_grant_type"})
	}
}

// limitToken counts a refresh with a live refresh token against its
// connection, everything else against the client address. Otherwise a
// flood from other addresses could block the refreshes of all clients
// until their access tokens run out. It answers 429 and reports false
// when the request may not proceed.
func (s *Service) limitToken(w http.ResponseWriter, r *http.Request, rt *refreshRow) bool {
	l, key := s.oauth, addrKey(clientaddr.From(r))
	if rt.live(s.now()) {
		l, key = s.refreshes, rt.grantID
	}
	ok, wait := l.allow(key)
	if !ok {
		tooMany(w, wait)
	}
	return ok
}

// refreshRow is a refresh token as the token endpoint looks it up once,
// for the rate limit and for the refresh itself.
type refreshRow struct {
	hash                                               []byte
	grantID, clientID, accountID, expiresRaw, resource string
	replaced                                           sql.NullString
	err                                                error // sql.ErrNoRows: unknown or malformed
}

func (s *Service) lookupRefresh(ctx context.Context, token string) *refreshRow {
	rt := &refreshRow{err: sql.ErrNoRows}
	if !wellFormedSecret(token) {
		return rt
	}
	rt.hash = oidc.HashSecret(token)
	rt.err = s.db.QueryRowContext(ctx, `SELECT t.grant_id, g.client_id, g.account_id, t.expires_at, t.replaced_at, t.resource
		FROM mcp_tokens t JOIN mcp_grants g ON g.id = t.grant_id WHERE t.token_hash = ? AND t.kind = 'refresh'`, rt.hash).
		Scan(&rt.grantID, &rt.clientID, &rt.accountID, &rt.expiresRaw, &rt.replaced, &rt.resource)
	return rt
}

// live reports a refresh token that is neither replaced nor expired; a
// database error counts as not live, so the address limit applies.
func (rt *refreshRow) live(now time.Time) bool {
	if rt == nil || rt.err != nil || rt.replaced.Valid {
		return false
	}
	expires, err := parseTime(rt.expiresRaw)
	return err == nil && now.Before(expires)
}

// redeemCode exchanges a code. The code is deleted when it is looked up,
// so it counts only once even if a later check fails.
func (s *Service) redeemCode(w http.ResponseWriter, r *http.Request, form map[string]string) {
	ctx := r.Context()
	invalidGrant := func() { writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_grant"}) }
	if form["code"] == "" || form["resource"] == "" {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	var grantID, redirectURI, challenge, expiresRaw, clientID, accountID string
	err := s.db.QueryRowContext(ctx, `DELETE FROM mcp_codes WHERE code_hash = ? RETURNING grant_id, redirect_uri, code_challenge, expires_at`,
		oidc.HashSecret(form["code"])).Scan(&grantID, &redirectURI, &challenge, &expiresRaw)
	if err == nil {
		err = s.db.QueryRowContext(ctx, `SELECT client_id, account_id FROM mcp_grants WHERE id = ?`, grantID).Scan(&clientID, &accountID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		invalidGrant()
		return
	}
	if err != nil {
		s.serverError(w, r, "redeem code", err)
		return
	}
	expires, err := parseTime(expiresRaw)
	verifier := form["code_verifier"]
	switch {
	case err != nil || !s.now().Before(expires),
		clientID != form["client_id"],
		form["redirect_uri"] != redirectURI,
		!oidc.ValidVerifier(verifier),
		subtle.ConstantTimeCompare([]byte(oidc.S256(verifier)), []byte(challenge)) != 1:
		invalidGrant()
		return
	}
	if _, active, err := s.activeAccount(ctx, accountID); err != nil {
		s.serverError(w, r, "account", err)
		return
	} else if !active {
		invalidGrant()
		return
	}
	s.issue(w, r, grantID, nil)
}

// refresh exchanges a refresh token for new tokens. The old one is marked
// replaced; presenting it again ends the whole connection (OAuth 2.1
// §4.3.1), since either the client or a thief holds a copy.
func (s *Service) refresh(w http.ResponseWriter, r *http.Request, form map[string]string, rt *refreshRow) {
	ctx := r.Context()
	invalidGrant := func() { writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_grant"}) }
	if rt == nil {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	if errors.Is(rt.err, sql.ErrNoRows) {
		invalidGrant()
		return
	}
	if rt.err != nil {
		s.serverError(w, r, "refresh", rt.err)
		return
	}
	if rt.clientID != form["client_id"] {
		invalidGrant()
		return
	}
	if rt.replaced.Valid {
		if err := s.disconnect(ctx, rt.grantID, "refresh_reuse"); err != nil {
			s.serverError(w, r, "refresh reuse", err)
			return
		}
		invalidGrant()
		return
	}
	expires, err := parseTime(rt.expiresRaw)
	if err != nil || !s.now().Before(expires) || rt.resource != s.resource {
		invalidGrant()
		return
	}
	if _, active, err := s.activeAccount(ctx, rt.accountID); err != nil {
		s.serverError(w, r, "account", err)
		return
	} else if !active {
		invalidGrant()
		return
	}
	s.issue(w, r, rt.grantID, rt.hash)
}

// issue stores a new access and refresh token for grantID, marks the
// refresh token old as replaced (nil after a code) and answers with both.
// The connection then lasts RefreshTTL from now.
func (s *Service) issue(w http.ResponseWriter, r *http.Request, grantID string, old []byte) {
	ctx := r.Context()
	now := s.now()
	accessToken, refreshToken := oidc.NewSecret(), oidc.NewSecret()
	reused := false
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if old != nil {
			res, err := tx.ExecContext(ctx, `UPDATE mcp_tokens SET replaced_at = ? WHERE token_hash = ? AND replaced_at IS NULL`, formatTime(now), old)
			if err != nil {
				return err
			}
			// A parallel refresh with the same token was first.
			if n, _ := res.RowsAffected(); n != 1 {
				reused = true
				return nil
			}
			if _, err := tx.ExecContext(ctx, `UPDATE mcp_grants SET last_used_at = ? WHERE id = ?`, formatTime(now), grantID); err != nil {
				return err
			}
		}
		for _, t := range []struct {
			token, kind string
			expires     string
		}{{accessToken, "access", formatTime(now.Add(AccessTTL))}, {refreshToken, "refresh", formatTime(now.Add(RefreshTTL))}} {
			if _, err := tx.ExecContext(ctx, `INSERT INTO mcp_tokens (token_hash, grant_id, kind, resource, expires_at) VALUES (?, ?, ?, ?, ?)`,
				oidc.HashSecret(t.token), grantID, t.kind, s.resource, t.expires); err != nil {
				return err
			}
		}
		_, err := tx.ExecContext(ctx, `UPDATE mcp_grants SET expires_at = ? WHERE id = ?`, formatTime(now.Add(RefreshTTL)), grantID)
		return err
	})
	if err != nil {
		s.serverError(w, r, "issue", err)
		return
	}
	if reused {
		if err := s.disconnect(ctx, grantID, "refresh_reuse"); err != nil {
			s.serverError(w, r, "refresh reuse", err)
			return
		}
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_grant"})
		return
	}
	writeJSON(w, http.StatusOK, tokenResponse{
		AccessToken:  accessToken,
		TokenType:    "Bearer",
		ExpiresIn:    int(AccessTTL.Seconds()),
		RefreshToken: refreshToken,
		Scope:        Scope,
	})
}

// revoke is the revocation endpoint (RFC 7009) for public clients: an
// access or refresh token of the client ends its whole connection. Unknown
// tokens get 200 as well (§2.2).
func (s *Service) revoke(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	form, ok := oidc.ReadForm(w, r)
	if !ok || form["token"] == "" || form["client_id"] == "" {
		writeJSON(w, http.StatusBadRequest, oauthError{Error: "invalid_request"})
		return
	}
	if r.Header.Get("Authorization") != "" || form["client_secret"] != "" {
		writeJSON(w, http.StatusUnauthorized, oauthError{Error: "invalid_client"})
		return
	}
	var grantID, clientID string
	err := s.db.QueryRowContext(ctx, `SELECT t.grant_id, g.client_id FROM mcp_tokens t JOIN mcp_grants g ON g.id = t.grant_id WHERE t.token_hash = ?`,
		oidc.HashSecret(form["token"])).Scan(&grantID, &clientID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		s.serverError(w, r, "revoke", err)
		return
	case clientID != form["client_id"]:
		// Another client's token stays; the answer says nothing about it.
	default:
		if err := s.disconnect(ctx, grantID, "revoked"); err != nil {
			s.serverError(w, r, "revoke", err)
			return
		}
	}
	w.WriteHeader(http.StatusOK)
}

// disconnect deletes the connection grantID with all its codes and tokens
// and records why. It is no error if the connection is already gone.
func (s *Service) disconnect(ctx context.Context, grantID, reason string) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		var accountID, clientID string
		err := tx.QueryRowContext(ctx, `DELETE FROM mcp_grants WHERE id = ? RETURNING account_id, client_id`, grantID).Scan(&accountID, &clientID)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   audit.Actor{Type: audit.ActorUser, ID: accountID},
			Action:  ActionDisconnect,
			Target:  audit.Target{Type: TargetClient, ID: auditHost(clientID)},
			Details: map[string]string{"reason": reason},
		})
		return err
	})
}

func (s *Service) serverError(w http.ResponseWriter, r *http.Request, what string, err error) {
	s.logger.ErrorContext(r.Context(), "mcp: "+what, "err", err)
	writeJSON(w, http.StatusInternalServerError, oauthError{Error: "server_error"})
}
