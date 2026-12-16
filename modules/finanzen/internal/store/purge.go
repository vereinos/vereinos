package store

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// A reserve goes with all its moves once its retain_until (raised to the
// latest of its moves) has passed and its moves add up to 0: a reserve
// still held is the proof of its earlier allocations, and a move purged
// alone would change the state of every later year. Its year in the
// purge run is that of its retain_until less RecordYears (?2), the latest
// of its creation and its moves; ?1 is today.
const (
	reserveExpired = `r.retain_until < min(?1, date('now')) AND coalesce((SELECT sum(CASE WHEN m.kind = 'ALLOCATE' THEN m.amount_cents ELSE -m.amount_cents END
		* CASE WHEN m.reverses_id IS NULL THEN 1 ELSE -1 END) FROM reserve_moves m WHERE m.reserve_id = r.id), 0) = 0`
	reservePurgeYear = `CAST(substr(r.retain_until, 1, 4) AS INTEGER) - ?2`
)

// PurgeResult counts what PurgeRecords deleted.
type PurgeResult struct {
	Years   int
	Entries int
	Lines   int
	Floors  int
	Counts  int
	// Closings are rows of year_closings.
	Closings int
	// Audits, AuditDrafts and AuditSignatures are rows of the audit (F4b).
	Audits          int
	AuditDrafts     int
	AuditSignatures int
	// AuditReconciliations are recorded states of the reconciliation
	// (F8-iv-b), purged before the closing they point to.
	AuditReconciliations int
	// Reopenings are rows of year_reopenings.
	Reopenings int
	// CarryCorrections are rows of carry_corrections, purged with their
	// entries.
	CarryCorrections int
	// CashBoxClosings are rows of cash_box_closings, purged with their
	// entries.
	CashBoxClosings int
	// Budgets and BudgetLines are rows of the budget (F5-i).
	Budgets     int
	BudgetLines int
	// Reserves and ReserveMoves are rows of the reserves (F6-i).
	Reserves     int
	ReserveMoves int
	// ReserveSubsCleared are moves of a reserve still held that lost
	// recorded_by_sub past their own retain_until.
	ReserveSubsCleared int
	// Imports are rows of imports (F1c), purged once no entry names them.
	Imports int
}

// PurgeRecords deletes the cash counts, the entries with their lines, the
// rows of imports no entry names any longer, the rows of number_floors, the audit (note, signatures, drafts, the
// recorded reconciliation) and the
// closings, the requests to reopen, the carry corrections, the marks
// of cash box closings whose entry lies in the year and the budgets with
// their lines past retain_until, and the reserves with their moves
// (reserveExpired); a move kept with its reserve past its own
// retain_until loses recorded_by_sub. All by the earlier of the day of the store and that of
// the database (the triggers count by the latter),
// each year whole in its own transaction, counts, marks and lines first
// (all point to entries), the requests to reopen and the audit before the
// closings. A request that did not take effect goes one year after its
// decision, with a RECORDS_PURGED of its year. A year that lost rows gets
// RECORDS_PURGED; fiscal_years stays.
func (s *Store) PurgeRecords(ctx context.Context) (PurgeResult, error) {
	var out PurgeResult
	cut := s.Today().Format(time.DateOnly)
	rows, err := s.db.QueryContext(ctx, `SELECT year FROM entries WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM number_floors WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM cash_counts WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM year_closings WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM audit_drafts WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM audits WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM audit_reconciliations WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM year_reopenings WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM budgets WHERE retain_until < min(?1, date('now'))
		UNION SELECT year FROM reserve_moves WHERE recorded_by_sub IS NOT NULL AND retain_until < min(?1, date('now'))
		UNION SELECT i.year FROM imports i WHERE i.retain_until < min(?1, date('now'))
			AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.import_id = i.id AND e.retain_until >= min(?1, date('now')))
		UNION SELECT `+reservePurgeYear+` FROM reserves r WHERE `+reserveExpired+` ORDER BY 1`, cut, retention.RecordYears)
	if err != nil {
		return out, fmt.Errorf("store: purge records: %w", err)
	}
	var years []int
	for rows.Next() {
		var y int
		if err := rows.Scan(&y); err != nil {
			rows.Close()
			return out, fmt.Errorf("store: purge records: %w", err)
		}
		years = append(years, y)
	}
	if err := rows.Close(); err != nil {
		return out, fmt.Errorf("store: purge records: %w", err)
	}
	for _, year := range years {
		err := inTx(ctx, s.db, func(tx *sql.Tx) error {
			counts, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM cash_counts WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			carry, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM carry_corrections WHERE retain_until < min(?2, date('now'))
				AND entry_id IN (SELECT id FROM entries WHERE year = ?1 AND retain_until < min(?2, date('now')))`, year, cut))
			if err != nil {
				return err
			}
			closed, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM cash_box_closings WHERE retain_until < min(?2, date('now'))
				AND entry_id IN (SELECT id FROM entries WHERE year = ?1 AND retain_until < min(?2, date('now')))`, year, cut))
			if err != nil {
				return err
			}
			lines, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM entry_lines WHERE entry_id IN
				(SELECT id FROM entries WHERE year = ?1 AND retain_until < min(?2, date('now')))`, year, cut))
			if err != nil {
				return err
			}
			entries, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM entries WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			imports, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM imports WHERE year = ?1 AND retain_until < min(?2, date('now'))
				AND NOT EXISTS (SELECT 1 FROM entries WHERE import_id = imports.id)`, year, cut))
			if err != nil {
				return err
			}
			floors, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM number_floors WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			reopenings, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM year_reopenings WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			audits, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM audits WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			signatures, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM audit_signatures WHERE audit_draft_id IN
				(SELECT id FROM audit_drafts WHERE year = ?1 AND retain_until < min(?2, date('now')))`, year, cut))
			if err != nil {
				return err
			}
			drafts, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM audit_drafts WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			reconciliations, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM audit_reconciliations WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			budgetLines, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM budget_lines WHERE budget_id IN
				(SELECT id FROM budgets WHERE year = ?1 AND retain_until < min(?2, date('now')))`, year, cut))
			if err != nil {
				return err
			}
			budgets, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM budgets WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			reserveMoves, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM reserve_moves WHERE reserve_id IN
				(SELECT id FROM reserves r WHERE `+reserveExpired+` AND `+reservePurgeYear+` = ?3)`, cut, retention.RecordYears, year))
			if err != nil {
				return err
			}
			reserves, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM reserves AS r WHERE `+reserveExpired+` AND `+reservePurgeYear+` = ?3`,
				cut, retention.RecordYears, year))
			if err != nil {
				return err
			}
			cleared, err := rowsAffected(tx.ExecContext(ctx, `UPDATE reserve_moves SET recorded_by_sub = NULL
				WHERE year = ?1 AND recorded_by_sub IS NOT NULL AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			closings, err := rowsAffected(tx.ExecContext(ctx, `DELETE FROM year_closings WHERE year = ?1 AND retain_until < min(?2, date('now'))`, year, cut))
			if err != nil {
				return err
			}
			if err := s.audit(ctx, tx, "", AuditRecordsPurged, strconv.Itoa(year), DetailDeleted); err != nil {
				return err
			}
			out.Years++
			out.Entries += entries
			out.Lines += lines
			out.Floors += floors
			out.Counts += counts
			out.Closings += closings
			out.Audits += audits
			out.AuditSignatures += signatures
			out.AuditDrafts += drafts
			out.AuditReconciliations += reconciliations
			out.Reopenings += reopenings
			out.CarryCorrections += carry
			out.CashBoxClosings += closed
			out.Budgets += budgets
			out.BudgetLines += budgetLines
			out.Reserves += reserves
			out.ReserveMoves += reserveMoves
			out.ReserveSubsCleared += cleared
			out.Imports += imports
			return nil
		})
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

// AnchorMonth is the month (YYYY-MM) anchored last, "" before the first.
func (s *Store) AnchorMonth(ctx context.Context) (string, error) {
	var m sql.NullString
	if err := s.db.QueryRowContext(ctx, `SELECT anchor_month FROM settings WHERE id = 1`).Scan(&m); err != nil {
		return "", fmt.Errorf("store: anchor month: %w", err)
	}
	return m.String, nil
}

// SetAnchorMonth remembers month as anchored; sent writes ANCHOR_SENT
// (the core took the notification) in the same transaction.
func (s *Store) SetAnchorMonth(ctx context.Context, month string, sent bool) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET anchor_month = ? WHERE id = 1`, month); err != nil {
			return fmt.Errorf("store: anchor month: %w", err)
		}
		if !sent {
			return nil
		}
		return s.audit(ctx, tx, "", AuditAnchorSent, month, DetailSent)
	})
}
