// Package login signs people in through the core (OpenID Connect,
// authorization code flow with PKCE S256, docs/module-anmeldung.md) and
// keeps their browser sessions.
//
// A session lives one hour, counted from the sign-in, never extended: a
// locked account keeps a running session at most that long. The web UI
// renews it silently with /login?silent=1 (prompt=none).
package login

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
	"codeberg.org/oerm/vereinos/modules/chat/internal/vostoken"
)

const (
	// SessionTTL is the absolute lifetime of a session.
	SessionTTL = time.Hour
	// StateTTL is how long a started sign-in may take.
	StateTTL = 10 * time.Minute

	exchangeTimeout = 10 * time.Second
	maxTokenResp    = 64 << 10

	// maxSessionCookieLen bounds the session cookie. Ours have 43
	// characters (random); a longer value is refused without hashing it
	// and without a database lookup.
	maxSessionCookieLen = 64
)

// Settings are the parts of the configuration the sign-in needs.
type Settings struct {
	ModuleURL    string
	Issuer       string
	ClientID     string
	ClientSecret string
	CoreURL      string
}

// Service is the sign-in of the module.
type Service struct {
	settings Settings
	store    *store.Store
	verifier *vostoken.Verifier
	client   *http.Client
	now      func() time.Time
	secure   bool
}

// New returns the sign-in; client calls the core's token endpoint (nil:
// a client with a time limit), now is the clock (nil: time.Now).
func New(s Settings, st *store.Store, v *vostoken.Verifier, client *http.Client, now func() time.Time) *Service {
	if client == nil {
		client = &http.Client{Timeout: exchangeTimeout}
	}
	if now == nil {
		now = time.Now
	}
	return &Service{settings: s, store: st, verifier: v, client: client, now: now, secure: strings.HasPrefix(s.ModuleURL, "https://")}
}

// Cookie names. With https they carry the __Host- prefix, so no other
// subdomain can set or overwrite them; plain http (local development)
// does not allow the prefix.
func (s *Service) sessionCookie() string { return s.prefix() + "chat_session" }
func (s *Service) bindingCookie() string { return s.prefix() + "chat_login" }
func (s *Service) prefix() string {
	if s.secure {
		return "__Host-"
	}
	return ""
}

// Register adds /login, /callback and /logout to mux.
func (s *Service) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /login", s.login)
	mux.HandleFunc("GET /callback", s.callback)
	mux.HandleFunc("POST /logout", s.logout)
}

// Subject returns the subject of the request's valid session.
func (s *Service) Subject(r *http.Request) (string, bool) {
	c, err := r.Cookie(s.sessionCookie())
	if err != nil || c.Value == "" || len(c.Value) > maxSessionCookieLen {
		return "", false
	}
	sub, err := s.store.SessionSubject(r.Context(), store.HashToken(c.Value), s.now())
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.ErrorContext(r.Context(), "login: session lookup", "err", err)
		}
		return "", false
	}
	return sub, true
}

// logout ends the session of the cookie in this browser, only on a
// request from the module's own pages (Origin), so no other site can sign
// people out. It answers 204 with or without a valid session; the
// session at the core stays.
func (s *Service) logout(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Origin") != s.settings.ModuleURL {
		writeError(w, http.StatusForbidden, "origin_not_allowed")
		return
	}
	if c, err := r.Cookie(s.sessionCookie()); err == nil && c.Value != "" && len(c.Value) <= maxSessionCookieLen {
		if err := s.store.DeleteSession(r.Context(), store.HashToken(c.Value)); err != nil {
			slog.ErrorContext(r.Context(), "login: delete session", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookie(), Value: "", Path: "/", MaxAge: -1,
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Service) login(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	silent := r.URL.Query().Get("silent") == "1"
	// The binding ties the sign-in to this browser (no login CSRF). Tabs
	// that sign in at the same time share it, so none of them fails.
	binding := ""
	if c, err := r.Cookie(s.bindingCookie()); err == nil && validRandom(c.Value) {
		binding = c.Value
	} else {
		binding = random()
	}
	state, nonce, verifier := random(), random(), random()
	now := s.now()
	err := s.store.CreateLoginState(r.Context(), store.LoginState{
		StateHash:    store.HashToken(state),
		BindingHash:  store.HashToken(binding),
		Nonce:        nonce,
		CodeVerifier: verifier,
		Silent:       silent,
		ExpiresAt:    now.Add(StateTTL),
	}, now)
	if err != nil {
		slog.ErrorContext(r.Context(), "login: store state", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.bindingCookie(), Value: binding, Path: "/", MaxAge: int(StateTTL / time.Second),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	sum := sha256.Sum256([]byte(verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {s.settings.ClientID},
		"redirect_uri":          {s.redirectURI()},
		"scope":                 {"openid"},
		"state":                 {state},
		"nonce":                 {nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	if silent {
		q.Set("prompt", "none")
	}
	http.Redirect(w, r, s.settings.Issuer+"/oidc/authorize?"+q.Encode(), http.StatusFound)
}

func (s *Service) redirectURI() string { return s.settings.ModuleURL + "/callback" }

// oauthErrors are the error codes of the core passed on to the browser;
// anything else becomes authorization_failed, so no input is reflected.
var oauthErrors = map[string]bool{
	"access_denied": true, "invalid_request": true, "invalid_scope": true, "unsupported_response_type": true,
	"server_error": true, "temporarily_unavailable": true, "login_required": true, "interaction_required": true,
}

func (s *Service) callback(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	q := r.URL.Query()
	refuse := func(code string) {
		slog.InfoContext(ctx, "sign-in refused", "reason", code)
		writeError(w, http.StatusBadRequest, code)
	}

	state := q.Get("state")
	if state == "" {
		refuse("invalid_state")
		return
	}
	st, err := s.store.ConsumeLoginState(ctx, store.HashToken(state), s.now())
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) {
			slog.ErrorContext(ctx, "login: consume state", "err", err)
			writeError(w, http.StatusInternalServerError, "internal")
			return
		}
		refuse("invalid_state")
		return
	}
	c, err := r.Cookie(s.bindingCookie())
	if err != nil || subtle.ConstantTimeCompare([]byte(store.HashToken(c.Value)), []byte(st.BindingHash)) != 1 {
		refuse("invalid_state")
		return
	}
	// RFC 9207: the answer must come from our issuer, errors included.
	if q.Get("iss") != s.settings.Issuer {
		refuse("invalid_issuer")
		return
	}
	if e := q.Get("error"); e != "" {
		if e == "login_required" && st.Silent {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		if !oauthErrors[e] {
			e = "authorization_failed"
		}
		refuse(e)
		return
	}
	code := q.Get("code")
	if code == "" {
		refuse("invalid_request")
		return
	}
	idToken, err := s.exchange(ctx, code, st.CodeVerifier)
	if err != nil {
		slog.WarnContext(ctx, "sign-in: token exchange failed", "err", err)
		writeError(w, http.StatusBadRequest, "token_exchange_failed")
		return
	}
	now := s.now()
	sub, err := s.verifier.VerifyIDToken(ctx, idToken, st.Nonce, now)
	if err != nil {
		slog.InfoContext(ctx, "sign-in refused", "reason", "invalid_id_token", "err", err)
		writeError(w, http.StatusBadRequest, "invalid_id_token")
		return
	}
	session := random()
	if err := s.store.SignIn(ctx, sub, store.HashToken(session), now, now.Add(SessionTTL)); err != nil {
		slog.ErrorContext(ctx, "login: sign in", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name: s.sessionCookie(), Value: session, Path: "/", MaxAge: int(SessionTTL / time.Second),
		HttpOnly: true, Secure: s.secure, SameSite: http.SameSiteLaxMode,
	})
	slog.InfoContext(ctx, "signed in")
	http.Redirect(w, r, "/", http.StatusFound)
}

// exchange redeems code at the core's token endpoint (client_secret_basic)
// and returns the ID token.
func (s *Service) exchange(ctx context.Context, code, verifier string) (string, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {s.redirectURI()},
		"code_verifier": {verifier},
	}
	ctx, cancel := context.WithTimeout(ctx, exchangeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.settings.CoreURL+"/oidc/token", strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// RFC 6749 §2.3.1: id and secret are form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(s.settings.ClientID), url.QueryEscape(s.settings.ClientSecret))
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("token request: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResp+1))
	if err != nil {
		return "", fmt.Errorf("token response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("token endpoint answered %d", resp.StatusCode)
	}
	if len(raw) > maxTokenResp {
		return "", errors.New("token response too large")
	}
	var body struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.IDToken == "" {
		return "", errors.New("token response without id_token")
	}
	return body.IDToken, nil
}

// random returns 32 random bytes in base64url (43 characters).
func random() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails (crypto/rand)
	return base64.RawURLEncoding.EncodeToString(b)
}

func validRandom(v string) bool {
	b, err := base64.RawURLEncoding.Strict().DecodeString(v)
	return err == nil && len(b) == 32
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_, _ = io.WriteString(w, `{"error":"`+code+`"}`+"\n")
}
