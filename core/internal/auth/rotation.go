package auth

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

// The token of a device session changes once a day (DeviceRotateInterval)
// and after every confirmation, as refresh tokens do in OAuth 2.1: the
// answer to an activity request carries the new cookie, and the old token
// keeps counting until the new one was used and prevTokenGrace after
// that, for requests already under way. If the old token comes again
// later, someone else holds a copy: the session ends, the audit log gets
// auth.session_reuse and the request gets 401.
//
// A new cookie can only go out on an answer that has not started yet;
// RotateCookies provides that hook. Without it (core.sock, tests calling
// Identify directly) the token stays as it is.

type rotationKey struct{}

// rotation is the per-request hook of RotateCookies.
type rotation struct {
	mu        sync.Mutex
	cookie    *http.Cookie
	committed bool
}

// offer stores c for the answer; false once the answer has started.
func (rot *rotation) offer(c *http.Cookie) bool {
	rot.mu.Lock()
	defer rot.mu.Unlock()
	if rot.committed {
		return false
	}
	rot.cookie = c
	return true
}

// open reports whether a cookie can still go out.
func (rot *rotation) open() bool {
	rot.mu.Lock()
	defer rot.mu.Unlock()
	return !rot.committed
}

// commit adds the stored cookie to h, once. A session cookie the handler
// set itself wins: after signing out the browser keeps the last
// Set-Cookie line, which must be the one deleting the cookie.
func (rot *rotation) commit(h http.Header) {
	rot.mu.Lock()
	defer rot.mu.Unlock()
	if rot.committed {
		return
	}
	rot.committed = true
	if rot.cookie == nil || setsCookie(h, rot.cookie.Name) {
		return
	}
	if v := rot.cookie.String(); v != "" {
		h.Add("Set-Cookie", v)
	}
}

// setsCookie reports whether h already has a Set-Cookie line for name.
func setsCookie(h http.Header, name string) bool {
	for _, line := range h.Values("Set-Cookie") {
		if c, err := http.ParseSetCookie(line); err == nil && c.Name == name {
			return true
		}
	}
	return false
}

// RotateCookies lets the sessions found while next serves a request hand
// out a new token of a device session (see rotate) with the answer.
func (s *Service) RotateCookies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rot := &rotation{}
		next.ServeHTTP(&rotationWriter{ResponseWriter: w, rot: rot}, r.WithContext(context.WithValue(r.Context(), rotationKey{}, rot)))
		// A handler that wrote nothing: the headers go out after this.
		rot.commit(w.Header())
	})
}

// rotationWriter adds the cookie of its rotation before the headers go
// out.
type rotationWriter struct {
	http.ResponseWriter
	rot *rotation
}

func (w *rotationWriter) WriteHeader(code int) {
	w.rot.commit(w.Header())
	w.ResponseWriter.WriteHeader(code)
}

func (w *rotationWriter) Write(b []byte) (int, error) {
	w.rot.commit(w.Header())
	return w.ResponseWriter.Write(b)
}

// Flush keeps the writer an http.Flusher.
func (w *rotationWriter) Flush() {
	w.rot.commit(w.Header())
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.ResponseController reach the connection (Hijack,
// deadlines).
func (w *rotationWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// checkPrevToken handles the token from before the last rotation. Used
// with the new token, it starts the grace of the old one. Used itself
// after that grace, it ends the session (reuse).
func (s *Service) checkPrevToken(ctx context.Context, sess *Session, now time.Time) error {
	switch {
	case sess.viaPrev && !sess.prevValidUntil.IsZero() && !now.Before(sess.prevValidUntil):
		return s.reused(ctx, *sess)
	case !sess.viaPrev && sess.hasPrev && sess.prevValidUntil.IsZero():
		until := now.Add(prevTokenGrace).UTC().Truncate(time.Second)
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET prev_valid_until = ? WHERE id = ? AND prev_valid_until = ''`,
			formatTime(until), sess.ID); err != nil {
			return fmt.Errorf("auth: identify: %w", err)
		}
		sess.prevValidUntil = until
	}
	return nil
}

// reused ends a session whose old token came after its grace and returns
// access.ErrUnauthenticated.
func (s *Service) reused(ctx context.Context, sess Session) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sess.ID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionSessionReuse, map[string]string{"session": sess.ID}))
		return err
	})
	if err != nil {
		return fmt.Errorf("auth: session reuse: %w", err)
	}
	return access.ErrUnauthenticated
}

// rotationDue reports whether the token of sess should change now: a
// device session whose token is older than DeviceRotateInterval or than
// its last confirmation, which also moved ExpiresAt and so the end of the
// cookie.
func (sess Session) rotationDue(now time.Time) bool {
	if !sess.Remember || sess.viaPrev && !sess.prevValidUntil.IsZero() {
		return false
	}
	return now.Sub(sess.rotatedAt) >= DeviceRotateInterval || sess.rotatedAt.Before(sess.VerifiedAt)
}

// rotate gives sess a new token if that is due and the answer of r can
// still carry the cookie. The token presented (hash) becomes the previous
// one. Of parallel requests only one rotates: the update checks
// rotated_at.
func (s *Service) rotate(r *http.Request, sess *Session, hash [32]byte, now time.Time) error {
	if !sess.rotationDue(now) {
		return nil
	}
	rot, _ := r.Context().Value(rotationKey{}).(*rotation)
	if rot == nil || !rot.open() {
		return nil
	}
	token, newHash := newToken()
	at := now.UTC().Truncate(time.Second)
	prev := ""
	if !sess.rotatedAt.IsZero() {
		prev = formatTime(sess.rotatedAt)
	}
	res, err := s.db.ExecContext(r.Context(),
		`UPDATE sessions SET token_hash = ?, prev_token_hash = ?, prev_valid_until = '', rotated_at = ? WHERE id = ? AND rotated_at = ?`,
		newHash[:], hash[:], formatTime(at), sess.ID, prev)
	if err != nil {
		return fmt.Errorf("auth: rotate session: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("auth: rotate session: %w", err)
	} else if n == 0 {
		return nil
	}
	sess.rotatedAt, sess.hasPrev, sess.prevValidUntil, sess.viaPrev = at, true, time.Time{}, false
	rot.offer(s.cookie(token, sess.cookieExpires()))
	return nil
}
