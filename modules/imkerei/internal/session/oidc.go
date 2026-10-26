package session

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/imkerei/internal/ui"
	"codeberg.org/oerm/vereinos/modules/imkerei/internal/vosauth"
)

const (
	// maxTokenResponse bounds the answer of the token endpoint.
	maxTokenResponse = 64 << 10
	// tokenTimeout bounds the call of the token endpoint.
	tokenTimeout = 10 * time.Second
	maxCodeLen   = 512
)

// errorCode is the form of an OAuth error code worth showing.
var errorCode = regexp.MustCompile(`^[a-z_]{1,64}$`)

// Login starts the sign-in: it keeps state, nonce and PKCE verifier under
// a fresh cookie and sends the browser to the authorization endpoint of
// the core.
func (m *Manager) Login(w http.ResponseWriter, r *http.Request) {
	p := &pending{state: newSecret(), nonce: newSecret(), verifier: newSecret(), expires: m.now().Add(LoginTTL)}
	m.mu.Lock()
	id := m.addLogin(p)
	m.mu.Unlock()
	http.SetCookie(w, m.newCookie(m.loginCookie, id, LoginTTL))
	sum := sha256.Sum256([]byte(p.verifier))
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {m.cfg.ClientID},
		"redirect_uri":          {m.redirectURI},
		"scope":                 {"openid"},
		"state":                 {p.state},
		"nonce":                 {p.nonce},
		"code_challenge":        {base64.RawURLEncoding.EncodeToString(sum[:])},
		"code_challenge_method": {"S256"},
	}
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, m.authorizeURL+"?"+q.Encode(), http.StatusFound)
}

// Callback finishes the sign-in at <VOS_MODULE_URL>/callback: same browser
// (cookie), same state, then the code goes to the token endpoint of the
// core with HTTP Basic, and only a valid ID token with the right nonce
// makes a session.
func (m *Manager) Callback(w http.ResponseWriter, r *http.Request) {
	fail := func(reason, code string) {
		m.log.WarnContext(r.Context(), "session: sign-in failed", "reason", reason)
		ui.Render(w, r, http.StatusBadRequest, ui.PageSignInFailed, "", code)
	}
	c, err := r.Cookie(m.loginCookie)
	http.SetCookie(w, m.newCookie(m.loginCookie, "", -1))
	if err != nil {
		fail("no sign-in cookie", "")
		return
	}
	p, ok := m.takeLogin(c.Value)
	if !ok {
		fail("unknown or expired sign-in", "")
		return
	}
	q := r.URL.Query()
	if len(q["state"]) != 1 || !equal(q.Get("state"), p.state) {
		fail("state", "")
		return
	}
	if iss, ok := q["iss"]; ok && (len(iss) != 1 || iss[0] != m.cfg.Issuer) {
		fail("iss of the answer", "")
		return
	}
	if e := q.Get("error"); e != "" {
		if !errorCode.MatchString(e) {
			e = ""
		}
		fail("error from the core", e)
		return
	}
	code := q.Get("code")
	if len(q["code"]) != 1 || code == "" || len(code) > maxCodeLen {
		fail("code", "")
		return
	}
	idToken, err := m.redeem(r.Context(), code, p.verifier)
	if err != nil {
		// err names no token and no code, see redeem.
		m.log.WarnContext(r.Context(), "session: token endpoint", "err", err)
		fail("token endpoint", "")
		return
	}
	id, err := vosauth.VerifyIDToken(r.Context(), idToken, vosauth.IDTokenCheck{
		Keys: m.cfg.Keys, Issuer: m.cfg.Issuer, ClientID: m.cfg.ClientID, Nonce: p.nonce, Now: m.now(),
	})
	if err != nil {
		fail("id token", "")
		return
	}
	s := &Session{Sub: id.Sub, Name: id.Name, Rights: id.Rights, Expires: m.now().Add(TTL)}
	m.mu.Lock()
	sid := m.add(s)
	m.mu.Unlock()
	http.SetCookie(w, m.newCookie(m.cookie, sid, TTL))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// redeem exchanges code at <VOS_CORE_URL>/oidc/token and returns the ID
// token. Its errors carry status codes and fixed texts only.
func (m *Manager) redeem(ctx context.Context, code, verifier string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {m.redirectURI},
		"code_verifier": {verifier},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return "", errors.New("build request")
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	// client_secret_basic form-encodes both parts (RFC 6749 §2.3.1).
	req.SetBasicAuth(url.QueryEscape(m.cfg.ClientID), url.QueryEscape(m.cfg.ClientSecret))
	resp, err := m.cfg.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return "", fmt.Errorf("call: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxTokenResponse+1))
	if err != nil {
		return "", errors.New("read answer")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("status %d", resp.StatusCode)
	}
	if len(body) > maxTokenResponse {
		return "", errors.New("answer too large")
	}
	var tr struct {
		IDToken string `json:"id_token"`
	}
	if err := json.Unmarshal(body, &tr); err != nil || tr.IDToken == "" {
		return "", errors.New("answer has no id_token")
	}
	return tr.IDToken, nil
}

// Logout ends the session of r. Only a page of the module may do so
// (Origin), so other sites cannot sign people out.
func (m *Manager) Logout(w http.ResponseWriter, r *http.Request) {
	if !m.SameOrigin(r) {
		http.Error(w, "forbidden", http.StatusForbidden)
		return
	}
	if c, err := r.Cookie(m.cookie); err == nil {
		m.mu.Lock()
		delete(m.sessions, c.Value)
		m.mu.Unlock()
	}
	http.SetCookie(w, m.newCookie(m.cookie, "", -1))
	ui.Render(w, r, http.StatusOK, ui.PageSignedOut, "", "")
}

// newCookie returns a cookie for the whole module; maxAge < 0 deletes it.
func (m *Manager) newCookie(name, value string, maxAge time.Duration) *http.Cookie {
	c := &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		HttpOnly: true,
		Secure:   m.secure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   int(maxAge / time.Second),
	}
	if maxAge < 0 {
		c.MaxAge = -1
	}
	return c
}
