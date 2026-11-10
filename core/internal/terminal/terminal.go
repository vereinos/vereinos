// Package terminal connects the web terminal of an account to a terminal
// container of vos-supervisor (docs/supervisor.md, "Terminal"): it serves
// GET /api/v1/terminal as WebSocket, starts the container through the
// supervisor, passes input and output as frames on pty.sock (package
// termframe) and serves the API for the shell on core.sock with a token
// that lives only in memory. The core enforces the limits the agent
// cannot hold against its own shell: idle time, maximum duration, sign-out,
// lock and loss of the right, and it always revokes the token, removes
// core.sock and deletes the container at the end.
package terminal

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
)

// Path is where the WebSocket of the terminal is served.
const Path = "/api/v1/terminal"

// CheckPath answers whether a start could succeed now, without starting
// anything: a browser cannot read the status of a failed upgrade.
const CheckPath = Path + "/check"

// Reasons a session ends, in terminal.ended and in the end message.
const (
	EndExit          = "exit"
	EndClosed        = "closed"
	EndClientGone    = "client_gone"
	EndIdle          = "idle"
	EndMaxDuration   = "max_duration"
	EndSessionEnded  = "session_ended"
	EndAccountLocked = "account_locked"
	EndRightRevoked  = "right_revoked"
	EndInvalid       = "invalid"
	EndShutdown      = "shutdown"
	// EndStartFailed: the terminal did not start; the client got an error
	// answer instead of a WebSocket.
	EndStartFailed = "start_failed"
)

// Audit actions; the actor is the account, the target terminal/<id> with
// the ID the core gives the session (see session.id).
const (
	ActionStarted = "terminal.started"
	ActionEnded   = "terminal.ended"
	targetType    = "terminal"
)

// Limits are the time limits of a session. Zero values take the
// defaults; tests shorten them.
type Limits struct {
	// Idle ends a session without input (sizes do not count).
	Idle time.Duration
	// MaxDuration ends every session, also the lifetime of its token.
	MaxDuration time.Duration
	// Ping is how often the core pings the browser; Pong how long it
	// waits for the answer.
	Ping, Pong time.Duration
	// Write bounds one write to the browser or to pty.sock.
	Write time.Duration
	// Check is how often the session, the account and the right are
	// checked again.
	Check time.Duration
	// CheckTimeout is how long one such check may take at most.
	CheckTimeout time.Duration
}

func (l Limits) withDefaults() Limits {
	def := Limits{Idle: 15 * time.Minute, MaxDuration: 60 * time.Minute, Ping: 30 * time.Second, Pong: 30 * time.Second,
		Write: 10 * time.Second, Check: 15 * time.Second, CheckTimeout: 5 * time.Second}
	for _, f := range []struct{ v, d *time.Duration }{
		{&l.Idle, &def.Idle}, {&l.MaxDuration, &def.MaxDuration}, {&l.Ping, &def.Ping},
		{&l.Pong, &def.Pong}, {&l.Write, &def.Write}, {&l.Check, &def.Check},
		{&l.CheckTimeout, &def.CheckTimeout},
	} {
		if *f.v <= 0 {
			*f.v = *f.d
		}
	}
	return l
}

// deleteBudget bounds the DELETE at the end of a session, retries
// included; it runs detached from the request.
const deleteBudget = 10 * time.Second

// Sessions is what the terminal needs from the sign-in (auth.Service).
type Sessions interface {
	CurrentSession(r *http.Request) (auth.Session, error)
	CheckSession(ctx context.Context, accountID, sessionID string) error
	IssueTerminalToken(accountID, sessionID, tid string, expires time.Time) (string, error)
	RevokeTerminalToken(tid string)
}

// Rights says whether an account still holds a right (roles.Service).
type Rights interface {
	HasRight(ctx context.Context, principalID string, right access.Right) (bool, error)
}

// Auditor writes the audit log (audit.Log).
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// Options configure a Manager.
type Options struct {
	// Origin is the public origin of the core (scheme, host and port as
	// the browser sends it in Origin).
	Origin     string
	Authorizer access.Authorizer
	Sessions   Sessions
	Rights     Rights
	Audit      Auditor
	// Supervisor is nil without supervisor_socket: then every start
	// answers 503 supervisor_off.
	Supervisor Supervisor
	// Dir is the directory of supervisor_socket; the terminals live in
	// Dir/terminal/<id>.
	Dir string
	// NewServer returns the server for core.sock with h, with the time
	// limits of vos-core.
	NewServer func(h http.Handler) *http.Server
	Limits    Limits
	// Now nil means time.Now; tests set the clock of the confirmations.
	Now func() time.Time
	// Logger nil means slog.Default().
	Logger *slog.Logger
}

// Manager serves the WebSocket and keeps the open sessions, at most one
// per account.
type Manager struct {
	opts   Options
	limits Limits
	log    *slog.Logger

	core   http.Handler
	coreMu sync.RWMutex

	mu      sync.Mutex
	active  map[string]*session // by account
	run     RunFunc
	stopped bool
	down    chan struct{}
	wg      sync.WaitGroup

	// pumping counts the goroutines of pump that still run, for tests.
	pumping atomic.Int64
}

// NewManager returns a Manager. Without Supervisor it only answers
// errors.
func NewManager(opts Options) (*Manager, error) {
	if opts.Origin == "" || opts.Authorizer == nil || opts.Sessions == nil || opts.Rights == nil || opts.Audit == nil {
		return nil, errors.New("terminal: origin, authorizer, sessions, rights and audit log are required")
	}
	if opts.Supervisor != nil && (opts.Dir == "" || opts.NewServer == nil) {
		return nil, errors.New("terminal: a supervisor needs its directory and a server for core.sock")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Manager{opts: opts, limits: opts.Limits.withDefaults(), log: log, active: map[string]*session{}, down: make(chan struct{})}, nil
}

// SetCoreHandler sets the API the shell reaches on core.sock; until then
// core.sock answers 503.
func (m *Manager) SetCoreHandler(h http.Handler) {
	m.coreMu.Lock()
	m.core = h
	m.coreMu.Unlock()
}

func (m *Manager) coreHandler() http.Handler {
	m.coreMu.RLock()
	defer m.coreMu.RUnlock()
	if m.core == nil {
		return http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			writeError(w, http.StatusServiceUnavailable, "unavailable")
		})
	}
	return m.core
}

// Shutdown ends every session with reason shutdown and refuses new
// ones. http.Server.Shutdown does not know hijacked connections, so the
// core registers it with RegisterOnShutdown.
func (m *Manager) Shutdown() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.stopped {
		m.stopped = true
		close(m.down)
	}
}

// CleanupBudget is the longest a session takes to clean up after its end:
// the DELETE with retries, terminal.ended and the end message, which goes
// out meanwhile. A shutdown waits at least this long for the sessions.
func (m *Manager) CleanupBudget() time.Duration {
	return deleteBudget + auditTimeout + m.limits.Write
}

// Wait waits until every session has ended and cleaned up, or ctx ends.
func (m *Manager) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// RemoveOrphans deletes every terminal the supervisor reports that no
// session of this core holds: terminals left from before a crash. It
// writes one log line at most.
func (m *Manager) RemoveOrphans(ctx context.Context) {
	if m.opts.Supervisor == nil {
		return
	}
	ids, err := m.opts.Supervisor.List(ctx)
	if err != nil {
		m.log.WarnContext(ctx, "vos-core: listing the terminals of the supervisor failed; old terminals stay until the supervisor removes them", "err", err)
		return
	}
	removed, failed := 0, 0
	for _, tid := range ids {
		if m.holds(tid) {
			continue
		}
		if err := m.opts.Supervisor.Delete(ctx, tid); err != nil {
			failed++
			continue
		}
		removed++
	}
	if removed+failed > 0 {
		m.log.InfoContext(ctx, "vos-core: removed terminals left from before the start", "removed", removed, "failed", failed)
	}
}

// holds reports whether a session of this core runs terminal tid.
func (m *Manager) holds(tid string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, s := range m.active {
		if s.tid == tid {
			return true
		}
	}
	return false
}

// reserve takes the place of the account; false if it holds one or the
// core shuts down.
func (m *Manager) reserve(accountID string) (*session, string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.stopped {
		return nil, "terminal_unavailable"
	}
	if _, ok := m.active[accountID]; ok {
		return nil, "terminal_open"
	}
	s := &session{m: m, id: newID(), account: accountID, notes: make(chan []byte, noteQueue)}
	m.active[accountID] = s
	m.wg.Add(1)
	return s, ""
}

func (m *Manager) release(s *session) {
	m.mu.Lock()
	if m.active[s.account] == s {
		delete(m.active, s.account)
	}
	m.mu.Unlock()
	m.wg.Done()
}

// ServeHTTP answers GET /api/v1/terminal, GET /api/v1/terminal/check and
// the confirmations (confirm.go). The checks of the WebSocket run in this
// order, errors as JSON before the upgrade: origin, session, right, fresh
// confirmation, one session per account, supervisor.
func (m *Manager) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if strings.HasPrefix(r.URL.Path, ConfirmPath) {
		m.serveConfirmation(w, r)
		return
	}
	if r.URL.Path != Path && r.URL.Path != CheckPath {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed")
		return
	}
	if r.URL.Path == CheckPath {
		m.serveCheck(w, r)
		return
	}
	if !m.sameOrigin(r) {
		writeError(w, http.StatusForbidden, "origin_mismatch")
		return
	}
	sess, p, ok := m.principal(w, r)
	if !ok {
		return
	}
	if !p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required")
		return
	}
	if !upgradeRequest(r) {
		w.Header().Set("Upgrade", "websocket")
		writeError(w, http.StatusUpgradeRequired, "upgrade_required")
		return
	}
	s, code := m.reserve(sess.AccountID)
	if s == nil {
		status := http.StatusConflict
		if code != "terminal_open" {
			status = http.StatusServiceUnavailable
		}
		writeError(w, status, code)
		return
	}
	defer m.release(s)
	if m.opts.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "supervisor_off")
		return
	}
	s.parent = sess.ID
	s.run(w, r)
}

// serveCheck answers GET /api/v1/terminal/check with 204 if a start could
// succeed now. It has no effect and never calls the supervisor. Order:
// 401 unauthenticated, 403 forbidden, 503 supervisor_off, 503
// terminal_unavailable (shutting down), 409 terminal_open, 403
// reauth_required, 204. The fresh confirmation comes last, so the browser
// asks for one only when a start is possible at all; without the right it
// tells nothing about the supervisor.
func (m *Manager) serveCheck(w http.ResponseWriter, r *http.Request) {
	sess, p, ok := m.principal(w, r)
	if !ok {
		return
	}
	if m.opts.Supervisor == nil {
		writeError(w, http.StatusServiceUnavailable, "supervisor_off")
		return
	}
	m.mu.Lock()
	stopped := m.stopped
	_, open := m.active[sess.AccountID]
	m.mu.Unlock()
	switch {
	case stopped:
		writeError(w, http.StatusServiceUnavailable, "terminal_unavailable")
	case open:
		writeError(w, http.StatusConflict, "terminal_open")
	case !p.Fresh:
		writeError(w, http.StatusForbidden, "reauth_required")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

// principal reads the session and checks the right core.terminal.use. On
// false it has answered already.
func (m *Manager) principal(w http.ResponseWriter, r *http.Request) (auth.Session, access.Principal, bool) {
	sess, err := m.opts.Sessions.CurrentSession(r)
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return auth.Session{}, access.Principal{}, false
	case err != nil:
		m.log.ErrorContext(r.Context(), "terminal: reading the session failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return auth.Session{}, access.Principal{}, false
	}
	p, err := m.opts.Authorizer.Authorize(r, access.TerminalUse)
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return auth.Session{}, access.Principal{}, false
	case errors.Is(err, access.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden")
		return auth.Session{}, access.Principal{}, false
	case err != nil:
		m.log.ErrorContext(r.Context(), "terminal: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return auth.Session{}, access.Principal{}, false
	}
	if p.ID != sess.AccountID {
		writeError(w, http.StatusUnauthorized, "unauthenticated")
		return auth.Session{}, access.Principal{}, false
	}
	return sess, p, true
}

// sameOrigin is the CSRF check of the upgrade: Origin must be exactly the
// public origin, and Sec-Fetch-Site same-origin if the browser sends it.
// Browsers send Origin with every WebSocket, so a missing one is refused.
func (m *Manager) sameOrigin(r *http.Request) bool {
	o := r.Header.Values("Origin")
	if len(o) != 1 || o[0] != m.opts.Origin {
		return false
	}
	site := r.Header.Values("Sec-Fetch-Site")
	return len(site) == 0 || len(site) == 1 && site[0] == "same-origin"
}

// upgradeRequest reports whether r asks for a WebSocket over HTTP/1.1.
func upgradeRequest(r *http.Request) bool {
	if r.ProtoMajor != 1 || !strings.EqualFold(r.Header.Get("Upgrade"), "websocket") {
		return false
	}
	for _, v := range r.Header.Values("Connection") {
		for _, t := range strings.Split(v, ",") {
			if strings.EqualFold(strings.TrimSpace(t), "upgrade") {
				return true
			}
		}
	}
	return false
}

// terminalDir is the directory of terminal tid, derived from the
// supervisor socket, never from an answer.
func (m *Manager) terminalDir(tid string) string {
	return filepath.Join(m.opts.Dir, "terminal", tid)
}

// newID is the ID of a session in the audit log: 16 hex characters.
func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

type errorJSON struct {
	Error string `json:"error"`
}

func writeError(w http.ResponseWriter, status int, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(errorJSON{Error: code})
}
