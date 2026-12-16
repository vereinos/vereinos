package auth

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

// Terminal tokens let the shell of a web terminal use the API with the
// rights of the account that opened it (docs/supervisor.md, "Terminal").
// A token lives only in memory, as SHA-256, so every restart of the core
// ends it. It counts only on core.sock of its own terminal (WithTerminal),
// only as Bearer, only while the session that opened the terminal is
// valid, and it is never fresh.

var (
	// ErrSessionEnded means the session was signed out or expired.
	ErrSessionEnded = errors.New("auth: session ended")
	// ErrAccountLocked means the account was locked or deleted.
	ErrAccountLocked = errors.New("auth: account locked")
)

type terminalKey struct{}

// WithTerminal marks ctx as a request that came in on core.sock of
// terminal tid. There only the token of that terminal counts.
func WithTerminal(ctx context.Context, tid string) context.Context {
	return context.WithValue(ctx, terminalKey{}, tid)
}

// TerminalOf returns the terminal ID WithTerminal set on ctx: whether the
// request came in on core.sock of a terminal.
func TerminalOf(ctx context.Context) (string, bool) {
	tid, ok := ctx.Value(terminalKey{}).(string)
	return tid, ok
}

// terminalGrant is what a terminal token stands for.
type terminalGrant struct {
	accountID, sessionID, tid string
	expires                   time.Time
}

// terminalTokens holds the hashes of the terminal tokens.
type terminalTokens struct {
	mu     sync.Mutex
	byHash map[[32]byte]terminalGrant
}

func (t *terminalTokens) get(hash [32]byte) (terminalGrant, bool) {
	t.mu.Lock()
	defer t.mu.Unlock()
	g, ok := t.byHash[hash]
	return g, ok
}

// IssueTerminalToken returns a new token for terminal tid, bound to the
// account and the session that opens it and valid until expires at the
// latest. A terminal has one token; a second call replaces the first.
func (s *Service) IssueTerminalToken(accountID, sessionID, tid string, expires time.Time) (string, error) {
	if accountID == "" || sessionID == "" || tid == "" {
		return "", errors.New("auth: terminal token needs account, session and terminal")
	}
	var raw [tokenBytes]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("auth: terminal token: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(raw[:])
	hash, _ := hashToken(token)
	s.terms.mu.Lock()
	defer s.terms.mu.Unlock()
	if s.terms.byHash == nil {
		s.terms.byHash = map[[32]byte]terminalGrant{}
	}
	for h, g := range s.terms.byHash {
		if g.tid == tid {
			delete(s.terms.byHash, h)
		}
	}
	s.terms.byHash[hash] = terminalGrant{accountID: accountID, sessionID: sessionID, tid: tid, expires: expires}
	return token, nil
}

// RevokeTerminalToken ends the token of terminal tid at once.
func (s *Service) RevokeTerminalToken(tid string) {
	s.terms.mu.Lock()
	defer s.terms.mu.Unlock()
	for h, g := range s.terms.byHash {
		if g.tid == tid {
			delete(s.terms.byHash, h)
		}
	}
}

// terminalSession is findSession on core.sock of terminal tid: only a
// Bearer token of that terminal counts, never a cookie or a session
// token. The session that opened the terminal must still be valid; its
// last_seen_at stays as it is and it is never fresh.
func (s *Service) terminalSession(r *http.Request, tid string) (Session, error) {
	if len(r.Header.Values("Authorization")) == 0 {
		return Session{}, access.ErrUnauthenticated
	}
	token, ok := s.requestToken(r)
	if !ok {
		return Session{}, access.ErrUnauthenticated
	}
	hash, ok := hashToken(token)
	if !ok {
		return Session{}, access.ErrUnauthenticated
	}
	g, ok := s.terms.get(hash)
	if !ok || g.tid != tid || !s.now().Before(g.expires) {
		return Session{}, access.ErrUnauthenticated
	}
	sess, err := s.loadSession(r.Context(), regularOnly, `s.id = ? AND s.account_id = ?`, g.sessionID, g.accountID)
	if err != nil {
		return Session{}, err
	}
	sess.VerifiedAt = time.Time{}
	return sess, nil
}

// Origin is the public origin that browsers send in Origin.
func (s *Service) Origin() string { return s.origin }

// CurrentSession returns the session of r as Identify finds it: not for a
// session restricted to setting up a second factor or of a guest.
func (s *Service) CurrentSession(r *http.Request) (Session, error) {
	sess, err := s.findSession(r)
	if err != nil {
		return Session{}, err
	}
	if sess.factors.restricted() {
		return Session{}, access.ErrUnauthenticated
	}
	return sess, nil
}

// CheckSession reports whether session sessionID of account accountID
// still counts: ErrAccountLocked if the account is locked or gone,
// ErrSessionEnded if the session was signed out, expired, is restricted
// to setting up a second factor or belongs to a guest (a guest has no
// terminal and no module session). It moves nothing.
func (s *Service) CheckSession(ctx context.Context, accountID, sessionID string) error {
	var disabled bool
	err := s.db.QueryRowContext(ctx, `SELECT disabled_at IS NOT NULL FROM accounts WHERE id = ?`, accountID).Scan(&disabled)
	if errors.Is(err, sql.ErrNoRows) || err == nil && disabled {
		return ErrAccountLocked
	}
	if err != nil {
		return fmt.Errorf("auth: check session: %w", err)
	}
	sess, err := s.loadSession(ctx, regularOnly, `s.id = ? AND s.account_id = ?`, sessionID, accountID)
	if errors.Is(err, access.ErrUnauthenticated) || err == nil && sess.factors.restricted() {
		return ErrSessionEnded
	}
	return err
}
