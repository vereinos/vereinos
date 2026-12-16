// Package session signs users in over the OIDC provider of the core
// (authorization code flow with PKCE S256 and client_secret_basic,
// docs/module-anmeldung.md) and keeps their sessions in memory only:
// a restart signs everybody out, and the next /login goes through without
// a click as long as the core session lasts. It is a copy of the session
// package of the module Beiträge (modules import no other module); moving
// it into sdk/ is a job of its own.
package session

import (
	"crypto/subtle"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/sdk/vosauth"
)

// Limits of the session store.
const (
	// TTL is the longest a session lasts.
	TTL = 60 * time.Minute
	// LoginTTL is how long a started sign-in may take.
	LoginTTL = 10 * time.Minute
	// DefaultMaxSessions bounds the sessions kept in memory.
	DefaultMaxSessions = 10000
	// maxPending bounds the sign-ins started and not finished.
	maxPending = 1000
	// sweepEvery is how often expired entries are cleared on a write.
	sweepEvery = time.Minute
)

// Config is what the manager needs from the environment.
type Config struct {
	// Issuer is VOS_OIDC_ISSUER, the public address of the core.
	Issuer string
	// CoreURL is VOS_CORE_URL; the module calls /oidc/token there only.
	CoreURL string
	// ModuleURL is VOS_MODULE_URL; the callback is <ModuleURL>/callback.
	ModuleURL    string
	ClientID     string
	ClientSecret string
	// Keys is the JWKS of the core.
	Keys vosauth.Keys
	// Client calls the token endpoint; it must have time limits.
	Client      *http.Client
	Now         func() time.Time
	Logger      *slog.Logger
	MaxSessions int
}

// Session is a signed-in account. Rights live here only, never in the
// database. The display name is not kept: no page shows it (the top bar
// of the core greets the person).
type Session struct {
	// Sub is the pairwise subject of the account for this module.
	Sub     string
	Rights  []string
	Expires time.Time
}

// Has reports whether the session has right.
func (s *Session) Has(right string) bool { return slices.Contains(s.Rights, right) }

type pending struct {
	state, nonce, verifier string
	// next is where Callback sends the browser, a page of returnPages;
	// "" is "/".
	next    string
	expires time.Time
}

// Manager keeps sessions and started sign-ins. It is safe for concurrent
// use.
type Manager struct {
	cfg                   Config
	cookie, loginCookie   string
	secure                bool
	maxSessions           int
	log                   *slog.Logger
	now                   func() time.Time
	tokenURL, redirectURI string
	authorizeURL          string
	moduleOrigin          string

	mu        sync.Mutex
	sessions  map[string]*Session
	logins    map[string]*pending
	lastSweep time.Time
}

// New returns a Manager for cfg.
func New(cfg Config) *Manager {
	m := &Manager{
		cfg:          cfg,
		secure:       strings.HasPrefix(cfg.ModuleURL, "https://"),
		sessions:     map[string]*Session{},
		logins:       map[string]*pending{},
		maxSessions:  cfg.MaxSessions,
		log:          cfg.Logger,
		now:          cfg.Now,
		tokenURL:     strings.TrimRight(cfg.CoreURL, "/") + "/oidc/token",
		redirectURI:  strings.TrimRight(cfg.ModuleURL, "/") + "/callback",
		authorizeURL: strings.TrimRight(cfg.Issuer, "/") + "/oidc/authorize",
		moduleOrigin: strings.TrimRight(cfg.ModuleURL, "/"),
	}
	// A __Host- cookie needs Secure, which browsers refuse over plain
	// http; local development without TLS uses the plain name.
	m.cookie, m.loginCookie = "spenden", "spenden-login"
	if m.secure {
		m.cookie, m.loginCookie = "__Host-spenden", "__Host-spenden-login"
	}
	if m.maxSessions <= 0 {
		m.maxSessions = DefaultMaxSessions
	}
	if m.log == nil {
		m.log = slog.New(slog.DiscardHandler)
	}
	if m.now == nil {
		m.now = time.Now
	}
	return m
}

// CookieName is the name of the session cookie.
func (m *Manager) CookieName() string { return m.cookie }

// SameOrigin reports whether r comes from a page of the module: its Origin
// header is exactly VOS_MODULE_URL. Writing requests need it (CSRF).
func (m *Manager) SameOrigin(r *http.Request) bool {
	values := r.Header.Values("Origin")
	return len(values) == 1 && values[0] == m.moduleOrigin
}

// Lookup returns the session of r, if it has a valid one.
func (m *Manager) Lookup(r *http.Request) (*Session, bool) {
	c, err := r.Cookie(m.cookie)
	if err != nil || c.Value == "" {
		return nil, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	s, ok := m.sessions[c.Value]
	if !ok {
		return nil, false
	}
	if !m.now().Before(s.Expires) {
		delete(m.sessions, c.Value)
		return nil, false
	}
	return s, true
}

// DropSubject ends every session of the subject sub. /vos/erase calls it
// first, so a member who left cannot go on writing with an open tab.
func (m *Manager) DropSubject(sub string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.sessions {
		if s.Sub == sub {
			delete(m.sessions, id)
		}
	}
}

// Len returns the number of sessions kept (for tests).
func (m *Manager) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.sessions)
}

// add keeps s under a new ID and returns the ID. It must be called with
// m.mu held.
func (m *Manager) add(s *Session) string {
	m.sweep()
	if len(m.sessions) >= m.maxSessions {
		evictOldest(m.sessions, func(s *Session) time.Time { return s.Expires })
	}
	id := vosauth.NewSecret()
	m.sessions[id] = s
	return id
}

func (m *Manager) addLogin(p *pending) string {
	m.sweep()
	if len(m.logins) >= maxPending {
		evictOldest(m.logins, func(p *pending) time.Time { return p.expires })
	}
	id := vosauth.NewSecret()
	m.logins[id] = p
	return id
}

// takeLogin removes and returns the sign-in id, if it has not expired.
func (m *Manager) takeLogin(id string) (*pending, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.logins[id]
	if !ok {
		return nil, false
	}
	delete(m.logins, id)
	return p, m.now().Before(p.expires)
}

// sweep clears expired sessions and sign-ins, at most once per
// sweepEvery. It must be called with m.mu held.
func (m *Manager) sweep() {
	now := m.now()
	if now.Sub(m.lastSweep) < sweepEvery {
		return
	}
	m.lastSweep = now
	for id, s := range m.sessions {
		if !now.Before(s.Expires) {
			delete(m.sessions, id)
		}
	}
	for id, p := range m.logins {
		if !now.Before(p.expires) {
			delete(m.logins, id)
		}
	}
}

func evictOldest[V any](m map[string]V, expires func(V) time.Time) {
	var oldest string
	var at time.Time
	for id, v := range m {
		if e := expires(v); oldest == "" || e.Before(at) {
			oldest, at = id, e
		}
	}
	delete(m, oldest)
}

func equal(a, b string) bool { return subtle.ConstantTimeCompare([]byte(a), []byte(b)) == 1 }
