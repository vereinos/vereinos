package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ErrNotFound means the row does not exist or the caller may not see it.
var ErrNotFound = errors.New("store: not found")

// LoginState is a started sign-in.
type LoginState struct {
	StateHash    string
	BindingHash  string
	Nonce        string
	CodeVerifier string
	Silent       bool
	ExpiresAt    time.Time
}

// CreateLoginState stores st and drops expired ones, so unfinished
// sign-ins cannot pile up between two runs of the retention.
func (s *Store) CreateLoginState(ctx context.Context, st LoginState, now time.Time) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM login_states WHERE expires_at <= ?`, FormatTime(now)); err != nil {
			return fmt.Errorf("store: login state: %w", err)
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO login_states (state_hash, binding_hash, nonce, code_verifier, silent, expires_at)
			VALUES (?, ?, ?, ?, ?, ?)`, st.StateHash, st.BindingHash, st.Nonce, st.CodeVerifier, st.Silent, FormatTime(st.ExpiresAt))
		if err != nil {
			return fmt.Errorf("store: login state: %w", err)
		}
		return nil
	})
}

// ConsumeLoginState deletes the state with stateHash and returns it, so it
// counts only once. An expired state is deleted too and gives ErrNotFound.
func (s *Store) ConsumeLoginState(ctx context.Context, stateHash string, now time.Time) (LoginState, error) {
	var st LoginState
	var expires string
	err := s.tx(ctx, func(tx *sql.Tx) error {
		return tx.QueryRowContext(ctx, `DELETE FROM login_states WHERE state_hash = ?
			RETURNING state_hash, binding_hash, nonce, code_verifier, silent, expires_at`, stateHash).
			Scan(&st.StateHash, &st.BindingHash, &st.Nonce, &st.CodeVerifier, &st.Silent, &expires)
	})
	if errors.Is(err, sql.ErrNoRows) {
		return LoginState{}, ErrNotFound
	}
	if err != nil {
		return LoginState{}, fmt.Errorf("store: consume login state: %w", err)
	}
	if st.ExpiresAt, err = ParseTime(expires); err != nil || !now.Before(st.ExpiresAt) {
		return LoginState{}, ErrNotFound
	}
	return st, nil
}

// SignIn records the account of subject (first or repeated sign-in) and
// opens a session whose cookie value hashes to tokenHash.
func (s *Store) SignIn(ctx context.Context, subject, tokenHash string, now, expires time.Time) error {
	n := FormatTime(now)
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (subject, first_seen, last_seen) VALUES (?, ?, ?)
			ON CONFLICT (subject) DO UPDATE SET last_seen = excluded.last_seen`, subject, n, n); err != nil {
			return fmt.Errorf("store: account: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions (token_hash, subject, created_at, expires_at) VALUES (?, ?, ?, ?)`,
			tokenHash, subject, n, FormatTime(expires)); err != nil {
			return fmt.Errorf("store: session: %w", err)
		}
		return nil
	})
}

// SessionSubject returns the subject of the valid session with tokenHash.
func (s *Store) SessionSubject(ctx context.Context, tokenHash string, now time.Time) (string, error) {
	var subject string
	err := s.r.QueryRowContext(ctx, `SELECT subject FROM sessions WHERE token_hash = ? AND expires_at > ?`,
		tokenHash, FormatTime(now)).Scan(&subject)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: session: %w", err)
	}
	return subject, nil
}

// DeleteSession removes the session with tokenHash (sign-out). An unknown
// hash changes nothing.
func (s *Store) DeleteSession(ctx context.Context, tokenHash string) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE token_hash = ?`, tokenHash); err != nil {
			return fmt.Errorf("store: delete session: %w", err)
		}
		return nil
	})
}
