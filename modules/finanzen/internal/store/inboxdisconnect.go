package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Disconnecting a source of the ledger inbox and connecting it again
// (F8-ii-d, docs/finanzen-verfahren.md section 17).

var (
	// ErrSourceDisconnected means the source is disconnected: it is not
	// fetched, its cutoff stays, and disconnecting it again changes
	// nothing.
	ErrSourceDisconnected = errors.New("store: source disconnected")
	// ErrSourceChanged means the number of open proposals the question
	// named is no longer the one of the source (*SourceChangedError holds
	// the current one).
	ErrSourceChanged = errors.New("store: source changed")
)

// SourceChangedError is ErrSourceChanged with the current number of open
// proposals.
type SourceChangedError struct {
	Open int
}

func (e *SourceChangedError) Error() string {
	return ErrSourceChanged.Error() + ": " + strconv.Itoa(e.Open)
}

// Unwrap makes errors.Is(err, ErrSourceChanged) true.
func (e *SourceChangedError) Unwrap() error { return ErrSourceChanged }

const (
	// ReasonDisconnected is the reason of an open proposal that became
	// IGNORED when its source was disconnected.
	ReasonDisconnected = "disconnected"
	// ReopenDisconnected is why such a row cannot be taken back: only
	// connecting the source again brings it back.
	ReopenDisconnected = "disconnected"
	// DetailDisconnected is INBOX_SOURCE of disconnecting (object the
	// module, without numbers).
	DetailDisconnected = "DISCONNECTED"
)

// Disconnected is what disconnecting did: the open proposals it ignored.
type Disconnected struct {
	Ignored int `json:"ignored"`
}

// DisconnectSource disconnects module as sub in one immediate
// transaction, as long as no row of the source is BOOKED or MATCHED (also
// one whose entry was reversed since). open is the number of open
// proposals the question named; every NEW row becomes IGNORED with reason
// disconnected, kept one year from today, without an account. Every other
// row and every open conflict stays as it is. The source keeps its rows
// and cutoff, is no longer fetched and loses its disturbance (failures,
// last error, notification): a disconnected source is not disturbed.
// INBOX_SOURCE/DISCONNECTED. Errors: ErrInvalid (open), ErrNotFound,
// ErrRestoreUnconfirmed, ErrSourceDisconnected, ErrSourceBooked,
// *SourceChangedError; none changes anything.
func (s *Store) DisconnectSource(ctx context.Context, module string, open int, sub string) (Disconnected, error) {
	if !ValidSourceID(module) {
		return Disconnected{}, ErrNotFound
	}
	if open < 0 {
		return Disconnected{}, invalid("open")
	}
	var out Disconnected
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		if err := sourceConnected(ctx, tx, module); err != nil {
			return err
		}
		booked, err := sourceBooked(ctx, tx, module)
		switch {
		case err != nil:
			return err
		case booked:
			return ErrSourceBooked
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ledger_inbox WHERE source = ? AND state = 'NEW'`, module).Scan(&n); err != nil {
			return fmt.Errorf("store: open proposals: %w", err)
		}
		if n != open {
			return &SourceChangedError{Open: n}
		}
		now := formatTime(s.now())
		r, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = 'IGNORED', reason = ?, decided_at = ?, decided_by_sub = NULL, retain_until = ?
			WHERE source = ? AND state = 'NEW'`, ReasonDisconnected, now, retention.IgnoredRetainUntil(s.Today()).Format(time.DateOnly), module)
		if err != nil {
			return fmt.Errorf("store: disconnect rows: %w", err)
		}
		ignored, err := r.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: disconnect rows: %w", err)
		}
		out.Ignored = int(ignored)
		_, err = tx.ExecContext(ctx, `UPDATE ledger_sources SET disconnected_at = ?, disconnected_by_sub = ?, failures = 0, last_error = NULL,
			failing_since = NULL, notified_at = NULL WHERE module = ?`, now, nullable(sub), module)
		switch {
		case err != nil && strings.Contains(err.Error(), fixedMessage):
			return ErrSourceBooked
		case err != nil:
			return fmt.Errorf("store: disconnect source: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditInboxSource, module, DetailDisconnected)
	})
	if err != nil {
		return Disconnected{}, err
	}
	return out, nil
}

// reconnect connects the disconnected source module again with cutoffOn
// as sub, in tx of ConnectSource: as connected afresh (cursor 0, no epoch,
// connected_at and connected_by_sub anew, disconnected_by_sub cleared),
// and every row disconnecting or the cutoff ignored (mutable) gets the
// state the fetch gives it under cutoffOn (classify, as an earlier
// cutoff does). Rows a person ignored and SUPERSEDED rows stay. The next
// fetch reads the feed again: known entries change nothing, entries the
// purge deleted come anew.
func (s *Store) reconnect(ctx context.Context, tx *sql.Tx, module, cutoffOn, sub string) error {
	now := formatTime(s.now())
	if _, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET disconnected_at = NULL, disconnected_by_sub = NULL, cutoff_on = ?, connected_at = ?,
		connected_by_sub = ?, cursor = 0, epoch = NULL, head = 0, reset_at = ? WHERE module = ?`, cutoffOn, now, nullable(sub), now, module); err != nil {
		return fmt.Errorf("store: reconnect source: %w", err)
	}
	var changed CutoffChange
	return s.reclassify(ctx, tx, module, cutoffOn, now, &changed)
}

// LedgerSourceDisconnectedRef is a source an account disconnected, in
// /vos/export: kept while the source stays disconnected.
type LedgerSourceDisconnectedRef struct {
	Module         string `json:"module"`
	DisconnectedAt string `json:"disconnected_at"`
}

// ledgerSourcesDisconnectedBy returns the sources sub disconnected, for
// /vos/export.
func ledgerSourcesDisconnectedBy(ctx context.Context, tx *sql.Tx, sub string) ([]LedgerSourceDisconnectedRef, error) {
	out := []LedgerSourceDisconnectedRef{}
	err := collect(ctx, tx, &out, `SELECT module, disconnected_at FROM ledger_sources WHERE disconnected_by_sub = ? ORDER BY module`,
		func(r *sql.Rows) (v LedgerSourceDisconnectedRef, err error) {
			err = r.Scan(&v.Module, &v.DisconnectedAt)
			return
		}, sub)
	return out, err
}
