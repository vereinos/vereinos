package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// AccountRef is an account an account of the core created, as
// /vos/export shows it.
type AccountRef struct {
	ID   string `json:"id"`
	Code string `json:"code"`
}

// OpeningRef is an opening balance an account of the core set, without
// the amount: balances belong to the club.
type OpeningRef struct {
	AccountID string `json:"account_id"`
	Year      int    `json:"year"`
	SetAt     string `json:"set_at"`
}

// CategoryRef is a category an account of the core created.
type CategoryRef struct {
	ID  string `json:"id"`
	Key string `json:"key"`
}

// CostCenterRef is a cost centre an account of the core created, without
// its name.
type CostCenterRef struct {
	ID string `json:"id"`
}

// AccountExport is what the module holds about an account of the core
// (/vos/export): its *_by_sub references and its rows of audit_log.
type AccountExport struct {
	SettingsUpdatedAt  *string         `json:"settings_updated_at"`
	YearsOpened        []int           `json:"years_opened"`
	AccountsCreated    []AccountRef    `json:"accounts_created"`
	OpeningsSet        []OpeningRef    `json:"openings_set"`
	CategoriesCreated  []CategoryRef   `json:"categories_created"`
	CostCentersCreated []CostCenterRef `json:"cost_centers_created"`
	AuditLog           []AuditEntry    `json:"audit_log"`
}

// collect appends every row of q with args, scanned by scan, to out.
func collect[T any](ctx context.Context, tx *sql.Tx, out *[]T, q string, scan func(*sql.Rows) (T, error), args ...any) error {
	rows, err := tx.QueryContext(ctx, q, args...)
	if err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return fmt.Errorf("store: read: %w", err)
		}
		*out = append(*out, v)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read: %w", err)
	}
	return nil
}

// ExportAccount returns the data of the account sub; an unknown sub gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{YearsOpened: []int{}, AccountsCreated: []AccountRef{}, OpeningsSet: []OpeningRef{},
		CategoriesCreated: []CategoryRef{}, CostCentersCreated: []CostCenterRef{}, AuditLog: []AuditEntry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT updated_at FROM settings WHERE id = 1 AND updated_by_sub = ?`, sub).Scan(&out.SettingsUpdatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: export settings: %w", err)
		}
		if err := collect(ctx, tx, &out.YearsOpened, `SELECT year FROM fiscal_years WHERE opened_by_sub = ? ORDER BY year`,
			func(r *sql.Rows) (y int, err error) { err = r.Scan(&y); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.AccountsCreated, `SELECT id, code FROM accounts WHERE created_by_sub = ? ORDER BY code`,
			func(r *sql.Rows) (a AccountRef, err error) { err = r.Scan(&a.ID, &a.Code); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.OpeningsSet, `SELECT account_id, year, set_at FROM opening_balances WHERE set_by_sub = ? ORDER BY year, account_id`,
			func(r *sql.Rows) (o OpeningRef, err error) { err = r.Scan(&o.AccountID, &o.Year, &o.SetAt); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CategoriesCreated, `SELECT id, key FROM categories WHERE created_by_sub = ? ORDER BY key`,
			func(r *sql.Rows) (c CategoryRef, err error) { err = r.Scan(&c.ID, &c.Key); return }, sub); err != nil {
			return err
		}
		if err := collect(ctx, tx, &out.CostCentersCreated, `SELECT id FROM cost_centers WHERE created_by_sub = ? ORDER BY id`,
			func(r *sql.Rows) (c CostCenterRef, err error) { err = r.Scan(&c.ID); return }, sub); err != nil {
			return err
		}
		return collect(ctx, tx, &out.AuditLog, `SELECT at, action, object_id, detail FROM audit_log WHERE sub = ? ORDER BY at, id`,
			func(r *sql.Rows) (a AuditEntry, err error) {
				err = r.Scan(&a.At, &a.Action, &a.ObjectID, &a.Detail)
				return
			}, sub)
	})
	if err != nil {
		return AccountExport{}, err
	}
	return out, nil
}

// EraseAccount clears sub in every *_by_sub column outside audit_log and
// returns the rows changed. Its rows of audit_log stay until
// retention.AuditYears (audit true when there are any).
func (s *Store) EraseAccount(ctx context.Context, sub string) (rows int64, audit bool, err error) {
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, q := range []string{
			`UPDATE settings SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
			`UPDATE fiscal_years SET opened_by_sub = NULL WHERE opened_by_sub = ?`,
			`UPDATE accounts SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE opening_balances SET set_by_sub = NULL WHERE set_by_sub = ?`,
			`UPDATE categories SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE cost_centers SET created_by_sub = NULL WHERE created_by_sub = ?`,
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
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM audit_log WHERE sub = ? LIMIT 1`, sub).Scan(&one)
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
