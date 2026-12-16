package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// ErrRestoreNotPending means no restore waits for its confirmation.
var ErrRestoreNotPending = errors.New("store: no restore pending")

// NextNumber is the next number of an account in a year: proposed by
// RestoreStatus, set by AckRestore.
type NextNumber struct {
	AccountID string `json:"account_id"`
	Code      string `json:"code,omitempty"`
	Year      int    `json:"year"`
	Next      int    `json:"next"`
}

// RestoreStatus is GET /api/restore. RestoredAt is the time of the
// marker (nil without one or when it is broken), AcknowledgedAt the
// marker confirmed last. NextNumbers are the pairs AckRestore needs, with
// the current next number as proposal; empty without a marker.
type RestoreStatus struct {
	RestoredAt     *string      `json:"restored_at"`
	AcknowledgedAt *string      `json:"acknowledged_at"`
	Locked         bool         `json:"locked"`
	NextNumbers    []NextNumber `json:"next_numbers"`
}

// RestoreStatus returns the state of the restore lock.
func (s *Store) RestoreStatus(ctx context.Context) (RestoreStatus, error) {
	out := RestoreStatus{NextNumbers: []NextNumber{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT restore_ack FROM settings WHERE id = 1`).Scan(&out.AcknowledgedAt); err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		m := s.readMarker()
		out.Locked = m.pending(out.AcknowledgedAt)
		if !m.set {
			return nil
		}
		at := m.at.Format(time.RFC3339Nano)
		out.RestoredAt = &at
		var err error
		out.NextNumbers, err = s.restorePairs(ctx, tx, m.at)
		return err
	})
	if err != nil {
		return RestoreStatus{}, err
	}
	return out, nil
}

// restorePairs are every account (inactive ones too) × every fiscal year
// from the year of restoredAt (Europe/Berlin) to today, with their next
// number now.
func (s *Store) restorePairs(ctx context.Context, q querier, restoredAt time.Time) ([]NextNumber, error) {
	from, to := retention.Today(restoredAt).Year(), s.Today().Year()
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.code, f.year FROM accounts a CROSS JOIN fiscal_years f
		WHERE f.year BETWEEN ? AND ? ORDER BY a.code, f.year`, from, to)
	if err != nil {
		return nil, fmt.Errorf("store: restore pairs: %w", err)
	}
	out := []NextNumber{}
	for rows.Next() {
		var n NextNumber
		if err := rows.Scan(&n.AccountID, &n.Code, &n.Year); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: restore pairs: %w", err)
		}
		out = append(out, n)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: restore pairs: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: restore pairs: %w", err)
	}
	for i := range out {
		if out[i].Next, err = nextNumber(ctx, q, out[i].AccountID, out[i].Year); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// AckRestore confirms, by sub, the restore at restoredAt with the next
// number of every account and fiscal year from the year of the restore
// to today (restorePairs): the highest number on paper plus one.
// restoredAt must be the time of the marker now; next must name exactly
// those pairs, each between the next number now and MaxNumber (ErrInvalid
// otherwise). It writes a row of number_floors per pair,
// settings.restore_ack and RESTORE_ACK in one transaction, and sets the
// cursor of every source of the ledger inbox to 0 (INBOX_SOURCE/RESET):
// the rows fetched after the backup are gone, the next fetch reads them
// again. Without a
// restore waiting for confirmation it is ErrRestoreNotPending.
func (s *Store) AckRestore(ctx context.Context, restoredAt string, next []NextNumber, sub string) error {
	at, err := time.Parse(time.RFC3339, restoredAt)
	if err != nil {
		return invalid("restored_at")
	}
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		m := s.readMarker()
		if !m.set || !m.at.Equal(at) {
			return invalid("restored_at")
		}
		pending, err := s.restorePending(ctx, tx)
		if err != nil {
			return err
		}
		if !pending {
			return ErrRestoreNotPending
		}
		pairs, err := s.restorePairs(ctx, tx, m.at)
		if err != nil {
			return err
		}
		type key struct {
			account string
			year    int
		}
		want := map[key]int{}
		for _, p := range pairs {
			want[key{p.AccountID, p.Year}] = p.Next
		}
		if len(next) != len(want) {
			return invalid("next_numbers")
		}
		seen := map[key]bool{}
		now := formatTime(s.now())
		marker := m.at.Format(time.RFC3339Nano)
		for _, n := range next {
			k := key{n.AccountID, n.Year}
			prev, ok := want[k]
			if !ok || seen[k] || n.Next < prev || n.Next > MaxNumber {
				return invalid("next_numbers")
			}
			seen[k] = true
			until := retention.RecordRetainUntil(n.Year).Format(time.DateOnly)
			_, err := tx.ExecContext(ctx, `INSERT INTO number_floors (id, account_id, year, floor, prev_next, restored_at, set_by_sub, set_at, retain_until)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, s.newID(), n.AccountID, n.Year, n.Next, prev, marker, nullable(sub), now, until)
			if err != nil {
				return fmt.Errorf("store: number floor: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET restore_ack = ? WHERE id = 1`, marker); err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		if err := s.resetInboxCursors(ctx, tx, sub); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditRestoreAck, settingsObject, DetailConfirmed)
	})
}

// floorRange is the range [lo, hi) of numbers a row of number_floors
// skipped.
type floorRange struct{ lo, hi int }

// readFloors returns the rows of number_floors of year per account.
func readFloors(ctx context.Context, q querier, year int) (map[string][]floorRange, error) {
	rows, err := q.QueryContext(ctx, `SELECT account_id, prev_next, floor FROM number_floors WHERE year = ? ORDER BY prev_next`, year)
	if err != nil {
		return nil, fmt.Errorf("store: number floors: %w", err)
	}
	defer rows.Close()
	out := map[string][]floorRange{}
	for rows.Next() {
		var account string
		var r floorRange
		if err := rows.Scan(&account, &r.lo, &r.hi); err != nil {
			return nil, fmt.Errorf("store: number floors: %w", err)
		}
		out[account] = append(out[account], r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: number floors: %w", err)
	}
	return out, nil
}

// covered reports whether the ranges cover every number of [from, to].
func covered(from, to int, ranges []floorRange) bool {
	n := from
	for n <= to {
		next := n
		for _, r := range ranges {
			if r.lo <= n && n < r.hi && r.hi > next {
				next = r.hi
			}
		}
		if next == n {
			return false
		}
		n = next
	}
	return true
}
