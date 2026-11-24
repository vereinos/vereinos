package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// ExemptionRef is a notice an account entered, as /vos/export shows it:
// no contents.
type ExemptionRef struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	IssuedOn string `json:"issued_on"`
}

// AccountExport is what the module holds about an account
// (/vos/export): the notices it entered, when it last saved the club data
// (if it was the last to do so) and its rows of the audit log.
type AccountExport struct {
	ExemptionsCreated []ExemptionRef `json:"exemptions_created"`
	SettingsUpdatedAt *string        `json:"settings_updated_at"`
	Audit             []AuditEntry   `json:"audit"`
}

// ExportAccount returns the data of the account sub; an unknown sub gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{ExemptionsCreated: []ExemptionRef{}, Audit: []AuditEntry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, kind, issued_on FROM exemptions WHERE created_by_sub = ? ORDER BY created_at, id`, sub)
		if err != nil {
			return fmt.Errorf("store: export exemptions: %w", err)
		}
		for rows.Next() {
			var e ExemptionRef
			if err := rows.Scan(&e.ID, &e.Kind, &e.IssuedOn); err != nil {
				rows.Close()
				return fmt.Errorf("store: export exemptions: %w", err)
			}
			out.ExemptionsCreated = append(out.ExemptionsCreated, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: export exemptions: %w", err)
		}
		err = tx.QueryRowContext(ctx, `SELECT updated_at FROM settings WHERE id = 1 AND updated_by_sub = ?`, sub).Scan(&out.SettingsUpdatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: export settings: %w", err)
		}
		rows, err = tx.QueryContext(ctx, `SELECT at, action, object_id, detail FROM audit WHERE sub = ? ORDER BY at, id`, sub)
		if err != nil {
			return fmt.Errorf("store: export audit: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var a AuditEntry
			if err := rows.Scan(&a.At, &a.Action, &a.ObjectID, &a.Detail); err != nil {
				return fmt.Errorf("store: export audit: %w", err)
			}
			out.Audit = append(out.Audit, a)
		}
		return rows.Err()
	})
	if err != nil {
		return AccountExport{}, err
	}
	return out, nil
}

// EraseAccount clears sub as created_by_sub of notices and updated_by_sub
// of the settings and returns the rows changed. Its rows of the audit log
// stay until retention.AuditYears (audit true when there are any).
func (s *Store) EraseAccount(ctx context.Context, sub string) (rows int64, audit bool, err error) {
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, q := range []string{
			`UPDATE exemptions SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE settings SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
		} {
			res, err := tx.ExecContext(ctx, q, sub)
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			rows += n
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM audit WHERE sub = ? LIMIT 1`, sub).Scan(&one)
		switch {
		case err == nil:
			audit = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase account: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return rows, audit, nil
}
