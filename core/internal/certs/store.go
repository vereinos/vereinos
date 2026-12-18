package certs

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"time"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store"
)

// keySize is the length of the core key (auth.KeySize).
const keySize = 32

// HKDF labels for the keys derived from core.key. They must never change:
// another label makes the stored account and certificate keys unreadable.
const (
	accountKeyInfo = "vereinos acme account key v1"
	certKeyInfo    = "vereinos tls key v1"
)

// ActionRetry is the audit action of Retry.
const ActionRetry = "tls.retry"

// ErrUnknownHost is returned by Retry for a host without a row.
var ErrUnknownHost = errors.New("certs: unknown host")

func newCipher(coreKey []byte, info string) (cipher.AEAD, error) {
	if len(coreKey) != keySize {
		return nil, fmt.Errorf("certs: core key must be %d bytes", keySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, info, 32)
	if err != nil {
		return nil, fmt.Errorf("certs: derive key: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("certs: cipher: %w", err)
	}
	return cipher.NewGCM(block)
}

// sealKey encrypts the raw P-256 scalar of priv; ad (directory URL or
// host) is bound as additional data, so a sealed key cannot be moved to
// another row.
func sealKey(aead cipher.AEAD, priv *ecdsa.PrivateKey, ad string) ([]byte, error) {
	raw, err := priv.Bytes()
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, aead.NonceSize(), aead.NonceSize()+len(raw)+aead.Overhead())
	_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
	return aead.Seal(nonce, nonce, raw, []byte(ad)), nil
}

func openKey(aead cipher.AEAD, sealed []byte, ad string) (*ecdsa.PrivateKey, error) {
	n := aead.NonceSize()
	if len(sealed) < n+aead.Overhead() {
		return nil, errors.New("sealed key too short")
	}
	raw, err := aead.Open(nil, sealed[:n], sealed[n:], []byte(ad))
	if err != nil {
		return nil, err
	}
	return ecdsa.ParseRawPrivateKey(elliptic.P256(), raw)
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }

func nullTime(t time.Time) sql.NullString {
	if t.IsZero() {
		return sql.NullString{}
	}
	return sql.NullString{String: formatTime(t), Valid: true}
}

func fromNull(s sql.NullString) (time.Time, error) {
	if !s.Valid {
		return time.Time{}, nil
	}
	return parseTime(s.String)
}

// hostRow is a row of tls_hosts.
type hostRow struct {
	host          string
	state         string
	reason        string
	checkFailures int
	acmeFailures  int
	// next is the next automatic attempt, zero for none.
	next time.Time
	last time.Time
}

const hostColumns = `host, state, reason, check_failures, acme_failures, next_attempt, last_attempt`

type scanner interface{ Scan(dest ...any) error }

func scanHost(s scanner) (hostRow, error) {
	var h hostRow
	var next, last sql.NullString
	if err := s.Scan(&h.host, &h.state, &h.reason, &h.checkFailures, &h.acmeFailures, &next, &last); err != nil {
		return hostRow{}, err
	}
	var err error
	if h.next, err = fromNull(next); err != nil {
		return hostRow{}, err
	}
	if h.last, err = fromNull(last); err != nil {
		return hostRow{}, err
	}
	return h, nil
}

func saveHost(ctx context.Context, db interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}, h hostRow) error {
	_, err := db.ExecContext(ctx, `UPDATE tls_hosts SET state = ?, reason = ?, check_failures = ?, acme_failures = ?, next_attempt = ?, last_attempt = ? WHERE host = ?`,
		h.state, h.reason, h.checkFailures, h.acmeFailures, nullTime(h.next), nullTime(h.last), h.host)
	return err
}

// HostStatus is what `vos-core tls status` shows of a host.
type HostStatus struct {
	Host   string
	State  string
	Reason string
	// NotAfter is the end of the stored certificate, zero without one.
	NotAfter time.Time
	// NextAttempt is the next automatic attempt, zero for none.
	NextAttempt time.Time
}

// Status lists the hosts the running core knows, sorted by host.
func Status(ctx context.Context, st *store.Store) ([]HostStatus, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT h.host, h.state, h.reason, h.next_attempt, c.not_after
		FROM tls_hosts h LEFT JOIN tls_certs c ON c.host = h.host ORDER BY h.host`)
	if err != nil {
		return nil, fmt.Errorf("certs: status: %w", err)
	}
	defer rows.Close()
	var out []HostStatus
	for rows.Next() {
		var s HostStatus
		var next, notAfter sql.NullString
		if err := rows.Scan(&s.Host, &s.State, &s.Reason, &next, &notAfter); err != nil {
			return nil, fmt.Errorf("certs: status: %w", err)
		}
		if s.NextAttempt, err = fromNull(next); err != nil {
			return nil, fmt.Errorf("certs: status: %w", err)
		}
		if s.NotAfter, err = fromNull(notAfter); err != nil {
			return nil, fmt.Errorf("certs: status: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("certs: status: %w", err)
	}
	return out, nil
}

// StatePaused is the State of a host whose orders wait for `vos-core tls
// retry` or the long hold (docs/tls.md).
const StatePaused = statePaused

// HostState returns the status of host; false if the running core does not
// know it (yet).
func HostState(ctx context.Context, st *store.Store, host string) (HostStatus, bool, error) {
	s := HostStatus{Host: host}
	var next, notAfter sql.NullString
	err := st.DB().QueryRowContext(ctx, `SELECT h.state, h.reason, h.next_attempt, c.not_after
		FROM tls_hosts h LEFT JOIN tls_certs c ON c.host = h.host WHERE h.host = ?`, host).Scan(&s.State, &s.Reason, &next, &notAfter)
	if errors.Is(err, sql.ErrNoRows) {
		return HostStatus{}, false, nil
	}
	if err != nil {
		return HostStatus{}, false, fmt.Errorf("certs: host state: %w", err)
	}
	if s.NextAttempt, err = fromNull(next); err != nil {
		return HostStatus{}, false, fmt.Errorf("certs: host state: %w", err)
	}
	if s.NotAfter, err = fromNull(notAfter); err != nil {
		return HostStatus{}, false, fmt.Errorf("certs: host state: %w", err)
	}
	return s, true, nil
}

// RetryResult tells what Retry did.
type RetryResult struct {
	// Due are the hosts the running core tries at its next tick: without
	// a valid certificate or with one due for renewal.
	Due []string
	// Valid are the hosts with a valid certificate not yet due for
	// renewal; nothing is ordered for them now.
	Valid []string
}

// Retry clears backoff and pause of host, or of all hosts if host is "",
// and records ActionRetry. A host without a valid certificate (or with one
// due for renewal) is tried at the next tick of the running core; others
// wait for the renewal check.
func Retry(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, host string, now time.Time) (RetryResult, error) {
	var res RetryResult
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		res = RetryResult{}
		q := `SELECT h.host, c.issued_at, c.not_after FROM tls_hosts h LEFT JOIN tls_certs c ON c.host = h.host`
		var args []any
		if host != "" {
			q += ` WHERE h.host = ?`
			args = append(args, host)
		}
		rows, err := tx.QueryContext(ctx, q+` ORDER BY h.host`, args...)
		if err != nil {
			return err
		}
		type target struct {
			host            string
			issued, expires sql.NullString
		}
		var targets []target
		for rows.Next() {
			var t target
			if err := rows.Scan(&t.host, &t.issued, &t.expires); err != nil {
				rows.Close()
				return err
			}
			targets = append(targets, t)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if host != "" && len(targets) == 0 {
			return ErrUnknownHost
		}
		for _, t := range targets {
			state, next := statePending, now
			if t.issued.Valid && t.expires.Valid {
				issued, err1 := parseTime(t.issued.String)
				expires, err2 := parseTime(t.expires.String)
				if err := errors.Join(err1, err2); err != nil {
					return err
				}
				if now.Before(expires) {
					state = stateValid
					if !renewalDue(issued, expires, now) {
						next = time.Time{}
					}
				}
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tls_hosts SET state = ?, reason = '', check_failures = 0, acme_failures = 0, next_attempt = ? WHERE host = ?`,
				state, nullTime(next), t.host); err != nil {
				return err
			}
			if next.IsZero() {
				res.Valid = append(res.Valid, t.host)
			} else {
				res.Due = append(res.Due, t.host)
			}
		}
		details := map[string]string{"hosts": strconv.Itoa(len(targets))}
		if host != "" && utf8.RuneCountInString(host) <= 128 {
			details["host"] = host
		}
		_, err = log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionRetry, Details: details})
		return err
	})
	if errors.Is(err, ErrUnknownHost) {
		return RetryResult{}, ErrUnknownHost
	}
	if err != nil {
		return RetryResult{}, fmt.Errorf("certs: retry: %w", err)
	}
	return res, nil
}

// renewalDue reports whether less than a third of the lifetime of a
// certificate issued at issued and valid until notAfter is left at now.
func renewalDue(issued, notAfter, now time.Time) bool {
	return notAfter.Sub(now) < notAfter.Sub(issued)/3
}
