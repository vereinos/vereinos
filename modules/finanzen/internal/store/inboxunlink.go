package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Taking back a link of the ledger inbox (F8-ii-e,
// docs/finanzen-verfahren.md section 17).

var (
	// ErrNotMatched means the row is not MATCHED.
	ErrNotMatched = errors.New("store: inbox row not matched")
	// ErrNotUnlinkable means something builds on the link (*UnlinkError
	// names why).
	ErrNotUnlinkable = errors.New("store: inbox row not unlinkable")
)

// Why a link cannot be taken back, and "ok" for one that can.
const (
	UnlinkOK         = "ok"
	UnlinkNewerRev   = "newer_rev"
	UnlinkReversed   = "reversed"
	UnlinkClosedYear = "closed_year"
)

// DetailUnlinked is INBOX_DECIDED of taking back a link (object
// <source>/<id>/<rev>, without entry, amount or text).
const DetailUnlinked = "UNLINKED"

// UnlinkError is ErrNotMatched or ErrNotUnlinkable with why.
type UnlinkError struct {
	Err error
	Why string
}

func (e *UnlinkError) Error() string {
	if e.Why == "" {
		return e.Err.Error()
	}
	return e.Err.Error() + ": " + e.Why
}

// Unwrap makes errors.Is(err, e.Err) true.
func (e *UnlinkError) Unwrap() error { return e.Err }

// unlinkWhy is why the link of the MATCHED row it cannot be taken back,
// in this order: a higher revision of its id, a reversal of its id (in
// any state; the two are the condition of trigger ledger_inbox_decided),
// a closed year of its day or of the entry; UnlinkOK if it can.
func unlinkWhy(ctx context.Context, q querier, it InboxItem) (string, error) {
	var newer, reversed, closed bool
	err := q.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND id = ?2 AND rev > ?3),
			EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND reverses = ?2),
			EXISTS (SELECT 1 FROM fiscal_years WHERE state = ?4
				AND (year = ?5 OR year = (SELECT year FROM entries WHERE id = ?6)))`,
		it.Source, it.ID, it.Rev, YearClosed, mustYear(it.Date), it.EntryID).Scan(&newer, &reversed, &closed)
	switch {
	case err != nil:
		return "", fmt.Errorf("store: unlink: %w", err)
	case newer:
		return UnlinkNewerRev, nil
	case reversed:
		return UnlinkReversed, nil
	case closed:
		return UnlinkClosedYear, nil
	}
	return UnlinkOK, nil
}

// proposalUnlink is InboxProposal.Unlink of it: nil unless it is MATCHED,
// else UnlinkOK or why not.
func proposalUnlink(ctx context.Context, q querier, it InboxItem) (*string, error) {
	if it.State != InboxMatched {
		return nil, nil
	}
	why, err := unlinkWhy(ctx, q, it)
	if err != nil {
		return nil, err
	}
	return &why, nil
}

// InboxNext is the row that took over from a MATCHED row which cannot be
// unlinked: its number and state, so the page can lead there.
type InboxNext struct {
	N     int64  `json:"n"`
	State string `json:"state"`
}

// unlinkNext is InboxProposal.UnlinkNext for why: the highest revision of
// the id of it (newer_rev) or of its reversal (reversed); nil otherwise.
func unlinkNext(ctx context.Context, q querier, it InboxItem, why string) (*InboxNext, error) {
	var row *sql.Row
	switch why {
	case UnlinkNewerRev:
		row = q.QueryRowContext(ctx, `SELECT n, state FROM ledger_inbox WHERE source = ? AND id = ? AND rev > ? ORDER BY rev DESC, n DESC LIMIT 1`,
			it.Source, it.ID, it.Rev)
	case UnlinkReversed:
		row = q.QueryRowContext(ctx, `SELECT n, state FROM ledger_inbox WHERE source = ? AND reverses = ? ORDER BY rev DESC, n DESC LIMIT 1`,
			it.Source, it.ID)
	default:
		return nil, nil
	}
	var next InboxNext
	err := row.Scan(&next.N, &next.State)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("store: unlink next: %w", err)
	}
	return &next, nil
}

// UnlinkInbox takes back the link of the row n as sub: the row is NEW
// again, without entry, reason, decision and the account that linked it,
// kept as a NEW row; the entry stays as it is and may be linked again. A
// conflict stays as it is. INBOX_DECIDED/UNLINKED. Errors:
// ErrRestoreUnconfirmed, ErrNotFound, *UnlinkError (ErrNotMatched,
// ErrNotUnlinkable with why).
func (s *Store) UnlinkInbox(ctx context.Context, n int64, sub string) (InboxDecision, error) {
	var out InboxDecision
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		it, err := readInboxItem(ctx, tx, n)
		switch {
		case err != nil:
			return err
		case it.State != InboxMatched:
			return &UnlinkError{Err: ErrNotMatched}
		}
		why, err := unlinkWhy(ctx, tx, it)
		switch {
		case err != nil:
			return err
		case why != UnlinkOK:
			return &UnlinkError{Err: ErrNotUnlinkable, Why: why}
		}
		_, err = tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = 'NEW', entry_id = NULL, reason = NULL, decided_at = NULL, decided_by_sub = NULL,
			retain_until = ? WHERE n = ?`, retention.RecordRetainUntil(mustYear(it.Date)).Format(time.DateOnly), it.N)
		if err != nil {
			return fmt.Errorf("store: unlink: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditInboxDecided, it.object(), DetailUnlinked); err != nil {
			return err
		}
		out.Item, err = readInboxItem(ctx, tx, it.N)
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}
