package store

import (
	"context"
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

// NextNumbers returns the next number (seq) of every year with receipts
// or rows of number_floors: max(MAX(seq)+1, MAX(floor)).
func (s *Store) NextNumbers(ctx context.Context) (map[int]int, error) {
	return nextNumbers(ctx, s.db)
}

func nextNumbers(ctx context.Context, q querier) (map[int]int, error) {
	rows, err := q.QueryContext(ctx, `SELECT year, max(next) FROM (
		SELECT year, max(seq) + 1 AS next FROM receipts GROUP BY year
		UNION ALL SELECT year, max(floor) FROM number_floors GROUP BY year) GROUP BY year`)
	if err != nil {
		return nil, fmt.Errorf("store: next numbers: %w", err)
	}
	defer rows.Close()
	out := map[int]int{}
	for rows.Next() {
		var year, next int
		if err := rows.Scan(&year, &next); err != nil {
			return nil, fmt.Errorf("store: next numbers: %w", err)
		}
		out[year] = next
	}
	return out, rows.Err()
}

// AckRestore confirms, by sub, the restore at restoredAt with the next
// number of every year from the year of the restore (Europe/Berlin) to
// today: the highest number on paper plus one. restoredAt must be the
// time of the marker now; next must name exactly those years, each at
// least MAX(seq)+1 and at most MaxSeq (ErrInvalid otherwise). It writes a
// row of number_floors per year, settings.restore_ack and RESTORE_ACK in
// one transaction, with a new epoch of the feed for the cash book.
// Without a restore waiting for confirmation it is ErrRestoreNotPending.
func (s *Store) AckRestore(ctx context.Context, restoredAt string, next map[int]int, sub string) error {
	at, err := time.Parse(time.RFC3339, restoredAt)
	if err != nil {
		return invalid("restored_at")
	}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		m := s.readMarker()
		if !m.set || !m.at.Equal(at) {
			return invalid("restored_at")
		}
		locked, err := s.restoreLocked(ctx, tx)
		if err != nil {
			return err
		}
		if !locked {
			return ErrRestoreNotPending
		}
		from, to := exemption.Today(m.at).Year(), s.Today().Year()
		if from > to || len(next) != to-from+1 {
			return invalid("next_numbers")
		}
		have, err := nextNumbers(ctx, tx)
		if err != nil {
			return err
		}
		now := formatTime(s.now())
		for _, year := range slices.Sorted(maps.Keys(next)) {
			floor := next[year]
			if year < from || year > to || floor < 1 || floor > MaxSeq {
				return invalid("next_numbers")
			}
			var maxSeq int
			if err := tx.QueryRowContext(ctx, `SELECT coalesce(max(seq), 0) FROM receipts WHERE year = ?`, year).Scan(&maxSeq); err != nil {
				return fmt.Errorf("store: restore ack: %w", err)
			}
			if floor < maxSeq+1 {
				return invalid("next_numbers")
			}
			prev := have[year]
			if prev == 0 {
				prev = 1
			}
			until := retention.ReceiptRetainUntil(time.Date(year, time.December, 31, 0, 0, 0, 0, time.UTC)).Format(time.DateOnly)
			_, err := tx.ExecContext(ctx, `INSERT INTO number_floors (id, year, floor, prev_next, restored_at, set_by_sub, set_at, retain_until)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, s.newID(), year, floor, prev, m.at.Format(time.RFC3339Nano), nullable(sub), now, until)
			if err != nil {
				return fmt.Errorf("store: number floor: %w", err)
			}
		}
		if err := ensureSettings(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET restore_ack = ? WHERE id = 1`, m.at.Format(time.RFC3339Nano)); err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		// The cash book may have read entries the backup lacks under the old
		// epoch: a new one makes it read the feed afresh.
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_state SET epoch = ? WHERE id = 1`, newEpoch()); err != nil {
			return fmt.Errorf("store: restore ack: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditRestoreAck, settingsObject, "")
	})
	if busy(err) {
		return fmt.Errorf("%w: %w", ErrBusy, err)
	}
	return err
}
