package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"
)

// ErrRestoreUnconfirmed means the data were restored from a backup after
// the last confirmation (settings.restore_ack): collections may have been
// submitted since, so creating one, downloading a file and changing a
// state wait for RESTORE_ACK.
var ErrRestoreUnconfirmed = errors.New("store: restore unconfirmed")

// RestoreStatus is the restore marker as GET /api/settings shows it.
type RestoreStatus struct {
	// RestoredAt is the time of the data after the last restore; nil when
	// there was none or the marker is unreadable.
	RestoredAt *string `json:"restored_at"`
	// AcknowledgedAt is the marker last confirmed.
	AcknowledgedAt *string `json:"acknowledged_at"`
	Locked         bool    `json:"locked"`
}

// marker is the restore marker as read: set false without a restore;
// broken true when the file cannot be read or holds no time.
type marker struct {
	at          time.Time
	set, broken bool
}

// readMarker reads the restore marker afresh (sdk/datenschluessel.md):
// empty is no restore, a line RFC 3339 the time of the data (fractions
// of a second kept: the confirmation stores them too), anything
// else (missing file too) broken. Without a file configured there is no
// marker. The content never goes into an error.
func (s *Store) readMarker() marker {
	if s.restoredAtFile == "" {
		return marker{}
	}
	raw, err := os.ReadFile(s.restoredAtFile)
	if err != nil || len(raw) > 128 {
		return marker{broken: true}
	}
	text := strings.TrimSpace(string(raw))
	if text == "" {
		return marker{}
	}
	at, err := time.Parse(time.RFC3339, text)
	if err != nil {
		return marker{broken: true}
	}
	return marker{at: at.UTC(), set: true}
}

// locked reports whether m is newer than the confirmed time ack (nil:
// never confirmed); a broken marker always locks (fail closed).
func (m marker) locked(ack *string) bool {
	switch {
	case m.broken:
		return true
	case !m.set:
		return false
	case ack == nil:
		return true
	}
	confirmed, err := time.Parse(time.RFC3339, *ack)
	return err != nil || m.at.After(confirmed)
}

func restoreAck(ctx context.Context, q querier) (*string, error) {
	var ack *string
	err := q.QueryRowContext(ctx, `SELECT restore_ack FROM settings WHERE id = 1`).Scan(&ack)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("store: restore ack: %w", err)
	}
	return ack, nil
}

// checkRestore is ErrRestoreUnconfirmed while the marker is newer than
// the last confirmation.
func (s *Store) checkRestore(ctx context.Context, q querier) error {
	ack, err := restoreAck(ctx, q)
	if err != nil {
		return err
	}
	if s.readMarker().locked(ack) {
		return ErrRestoreUnconfirmed
	}
	return nil
}

// Restore returns the restore marker and its confirmation.
func (s *Store) Restore(ctx context.Context) (RestoreStatus, error) {
	return s.restoreStatus(ctx, s.db)
}

func (s *Store) restoreStatus(ctx context.Context, q querier) (RestoreStatus, error) {
	ack, err := restoreAck(ctx, q)
	if err != nil {
		return RestoreStatus{}, err
	}
	m := s.readMarker()
	out := RestoreStatus{AcknowledgedAt: ack, Locked: m.locked(ack)}
	if m.set {
		at := m.at.Format(time.RFC3339Nano)
		out.RestoredAt = &at
	}
	return out, nil
}

// AckRestore confirms, by sub, that the collections since the restore at
// restoredAt were checked against the bank statement, and writes
// RESTORE_ACK, with a new epoch of the feed for the cash book. restoredAt must be the time of the marker now (ErrInvalid
// otherwise, also without a marker or with a broken one).
func (s *Store) AckRestore(ctx context.Context, restoredAt, sub string) (RestoreStatus, error) {
	at, err := time.Parse(time.RFC3339, restoredAt)
	if err != nil {
		return RestoreStatus{}, invalid("restored_at")
	}
	var out RestoreStatus
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		m := s.readMarker()
		if !m.set || !m.at.Equal(at) {
			return invalid("restored_at")
		}
		d := DefaultSettings
		_, err := tx.ExecContext(ctx, `INSERT INTO settings (id, proration, lead_days, prenotice_days, restore_ack) VALUES (1, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET restore_ack = excluded.restore_ack`, d.Proration, d.LeadDays, d.PrenoticeDays, m.at.Format(time.RFC3339Nano))
		if err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		// The cash book may have read entries the backup lacks under the old
		// epoch: a new one makes it read the feed afresh.
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_state SET epoch = ? WHERE id = 1`, newEpoch()); err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		if err := s.audit(ctx, tx, &sub, AuditRestoreAck, "", ""); err != nil {
			return err
		}
		out, err = s.restoreStatus(ctx, tx)
		return err
	})
	return out, err
}
