package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

// The states of receipt_mails.
const (
	MailPending = "PENDING"
	MailQueued  = "QUEUED"
	MailFailed  = "FAILED"
	MailSkipped = "SKIPPED"
)

// The codes of a mail that is FAILED or SKIPPED.
const (
	MailRevoked     = "revoked"
	MailNoAccount   = "no_account"
	MailUnavailable = "unavailable"
)

// PendingMail is a row of receipt_mails due for the worker, with what it
// needs: the state of the receipt and the pseudonym of its donor.
type PendingMail struct {
	ReceiptID    string
	ReceiptState string
	Member       string
	Attempts     int
}

// queueMail writes a PENDING row for the receipt id in tx when the club
// has member_mail on and member is a pseudonym (a member donor).
func (s *Store) queueMail(ctx context.Context, tx *sql.Tx, id string, on bool, member *string) error {
	if !on || member == nil {
		return nil
	}
	now := formatTime(s.now())
	if _, err := tx.ExecContext(ctx, `INSERT INTO receipt_mails (receipt_id, state, not_before, updated_at) VALUES (?, ?, ?, ?)`,
		id, MailPending, now, now); err != nil {
		return fmt.Errorf("store: member mail: %w", err)
	}
	return nil
}

// PendingMails returns at most limit PENDING mails with not_before up to
// now, the oldest first.
func (s *Store) PendingMails(ctx context.Context, limit int) ([]PendingMail, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT m.receipt_id, r.state, coalesce(d.member, ''), m.attempts FROM receipt_mails m
		JOIN receipts r ON r.id = m.receipt_id JOIN donors d ON d.id = r.donor_id
		WHERE m.state = ? AND m.not_before <= ? ORDER BY m.not_before, m.receipt_id LIMIT ?`, MailPending, formatTime(s.now()), limit)
	if err != nil {
		return nil, fmt.Errorf("store: pending mails: %w", err)
	}
	defer rows.Close()
	var out []PendingMail
	for rows.Next() {
		var p PendingMail
		if err := rows.Scan(&p.ReceiptID, &p.ReceiptState, &p.Member, &p.Attempts); err != nil {
			return nil, fmt.Errorf("store: pending mails: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: pending mails: %w", err)
	}
	return out, nil
}

// MailQueued records that the core took the mail of the receipt id as
// messageID and writes RECEIPT_MAIL_QUEUED (no account, no detail). A row
// no longer PENDING stays as it is.
func (s *Store) MailQueued(ctx context.Context, id, messageID string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		n, err := rowsAffected(tx.ExecContext(ctx, `UPDATE receipt_mails SET state = ?, message_id = ?, updated_at = ? WHERE receipt_id = ? AND state = ?`,
			MailQueued, messageID, formatTime(s.now()), id, MailPending))
		if err != nil {
			return fmt.Errorf("store: mail queued: %w", err)
		}
		if n == 0 {
			return nil
		}
		return s.audit(ctx, tx, "", AuditReceiptMailQueued, id, "")
	})
}

// MailDone ends the PENDING mail of the receipt id as state (MailFailed
// or MailSkipped) with code.
func (s *Store) MailDone(ctx context.Context, id, state, code string) error {
	if state != MailFailed && state != MailSkipped {
		return invalid("state")
	}
	_, err := s.db.ExecContext(ctx, `UPDATE receipt_mails SET state = ?, code = ?, updated_at = ? WHERE receipt_id = ? AND state = ?`,
		state, code, formatTime(s.now()), id, MailPending)
	if err != nil {
		return fmt.Errorf("store: mail done: %w", err)
	}
	return nil
}

// MailRetry keeps the mail of the receipt id PENDING with attempts tries
// so far and the next one after wait.
func (s *Store) MailRetry(ctx context.Context, id string, attempts int, wait time.Duration) error {
	now := s.now()
	_, err := s.db.ExecContext(ctx, `UPDATE receipt_mails SET attempts = ?, not_before = ?, updated_at = ? WHERE receipt_id = ? AND state = ?`,
		attempts, formatTime(now.Add(wait)), formatTime(now), id, MailPending)
	if err != nil {
		return fmt.Errorf("store: mail retry: %w", err)
	}
	return nil
}

// MailCounts are the rows of receipt_mails per state, nothing else: how
// many wait (PENDING), went to the core (QUEUED), were left out
// (SKIPPED) or failed (FAILED).
type MailCounts struct {
	Pending int `json:"pending"`
	Queued  int `json:"queued"`
	Skipped int `json:"skipped"`
	Failed  int `json:"failed"`
}

// MailCounts counts the rows of receipt_mails by state.
func (s *Store) MailCounts(ctx context.Context) (MailCounts, error) {
	var c MailCounts
	err := s.db.QueryRowContext(ctx, `SELECT
		count(*) FILTER (WHERE state = ?), count(*) FILTER (WHERE state = ?),
		count(*) FILTER (WHERE state = ?), count(*) FILTER (WHERE state = ?) FROM receipt_mails`,
		MailPending, MailQueued, MailSkipped, MailFailed).Scan(&c.Pending, &c.Queued, &c.Skipped, &c.Failed)
	if err != nil {
		return MailCounts{}, fmt.Errorf("store: mail counts: %w", err)
	}
	return c, nil
}
