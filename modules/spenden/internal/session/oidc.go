package session

import (
	"cmp"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/vereinos/vereinos/sdk/vosauth"
)

const maxCodeLen = 512

// maxNextQuery bounds the query of a return target.
const maxNextQuery = 256

// returnPages are the pages of the app a sign-in may return to; nothing
// under /api, /vos or the sign-in routes, nothing of another host.
var returnPages = map[string]bool{
	"/": true, "/donors": true, "/donor": true, "/import": true, "/receipts": true,
	"/run": true, "/numbers": true, "/settings": true, "/setup": true, "/mine": true,
}

// returnTarget returns next as a path of returnPages with its query read
// and encoded anew, or "" if it is anything else.
func returnTarget(next string) string {
	path, query, _ := strings.Cut(next, "?")
	if !returnPages[path] || len(query) > maxNextQuery || strings.IndexFunc(next, unsafeRune) >= 0 {
		return ""
	}
	if query == "" {
		return path
	}
	values, err := url.ParseQuery(query)
	if err != nil {
		return ""
	}
	for k, vs := range values {
		for _, v := range append(vs, k) {
			if strings.IndexFunc(v, unsafeRune) >= 0 {
				return ""
			}
		}
	}
	if q := values.Encode(); q != "" && len(q) <= maxNextQuery {
		return path + "?" + q
	}
	return path
}

func unsafeRune(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// errorCode is the form of an OAuth error code worth showing.
var errorCode = regexp.MustCompile(`^[a-z_]{1,64}$`)

// Login starts the sign-in: it keeps state, nonce, PKCE verifier and the
// page to return to (?next=, see returnTarget) under a fresh cookie and
// sends the browser to the authorization endpoint of the core. The target
// stays on the server only and is never logged.
func (m *Manager) Login(w http.ResponseWriter, r *http.Request) {
	p := &pending{state: vosauth.NewSecret(), nonce: vosauth.NewSecret(), verifier: vosauth.NewSecret(), expires: m.now().Add(LoginTTL)}
	if next := r.URL.Query()["next"]; len(next) == 1 {
		p.next = returnTarget(next[0])
	}
	m.mu.Lock()
	id := m.addLogin(p)
	m.mu.Unlock()
	http.SetCookie(w, m.newCookie(m.loginCookie, id, LoginTTL))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, vosauth.AuthorizeURL(m.authorizeURL, vosauth.AuthRequest{
		ClientID: m.cfg.ClientID, RedirectURI: m.redirectURI, State: p.state, Nonce: p.nonce, Verifier: p.verifier,
	}), http.StatusFound)
}

// Callback finishes the sign-in at <VOS_MODULE_URL>/callback: same browser
// (cookie), same state, then the code goes to the token endpoint of the
// core with HTTP Basic, and only a valid ID token with the right nonce
// makes a session.
func (m *Manager) Callback(w http.ResponseWriter, r *http.Request) {
	// The app cannot show this: the sign-in failed before it has a
	// session. The browser gets the code of the failure as plain text;
	// a page as in Imkerei comes with the shared session package.
	fail := func(reason, code string) {
		m.log.WarnContext(r.Context(), "session: sign-in failed", "reason", reason)
		if code == "" {
			code = "sign_in_failed"
		}
		w.Header().Set("Cache-Control", "no-store")
		http.Error(w, code, http.StatusBadRequest)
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
	idToken, err := vosauth.ExchangeCode(r.Context(), m.cfg.Client, m.tokenURL,
		vosauth.ClientCredentials{ID: m.cfg.ClientID, Secret: m.cfg.ClientSecret}, code, m.redirectURI, p.verifier)
	if err != nil {
		// err names no token and no code, see vosauth.ExchangeCode.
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
	s := &Session{Sub: id.Sub, Rights: id.Rights, Expires: m.now().Add(TTL)}
	m.mu.Lock()
	sid := m.add(s)
	m.mu.Unlock()
	http.SetCookie(w, m.newCookie(m.cookie, sid, TTL))
	w.Header().Set("Cache-Control", "no-store")
	http.Redirect(w, r, cmp.Or(p.next, "/"), http.StatusSeeOther)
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
	w.WriteHeader(http.StatusNoContent)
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
