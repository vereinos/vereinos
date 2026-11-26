package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// The states of the setup wizard (vos-setup.v1).
const (
	SetupOpen      = "open"
	SetupLater     = "later"
	SetupDismissed = "dismissed"
	SetupDone      = "done"
)

// SetupSteps say which steps of the wizard are done, read from the data.
type SetupSteps struct {
	// FiscalYear: a fiscal year is open.
	FiscalYear bool `json:"fiscal_year"`
	// Accounts: an account is active, and every active account has an
	// opening balance in the latest open year or is booked there already
	// (ErrOpeningLocked), so that it cannot hold the step open forever.
	Accounts bool `json:"accounts"`
	// Categories: a category is active; cost centres do not count.
	Categories bool `json:"categories"`
	// Settings: the settings were saved once. small_business has a
	// default, only a saved form answers the question.
	Settings bool `json:"settings"`
}

// SetupTotal is the number of steps of SetupSteps.
const SetupTotal = 4

// Done counts the steps done.
func (s SetupSteps) Done() int {
	n := 0
	for _, ok := range []bool{s.FiscalYear, s.Accounts, s.Categories, s.Settings} {
		if ok {
			n++
		}
	}
	return n
}

// Setup is the state of the wizard, its steps and the latest open fiscal
// year (nil without one).
type Setup struct {
	State string     `json:"state"`
	Steps SetupSteps `json:"steps"`
	Year  *int       `json:"year"`
}

// Setup reads the state of the wizard (open without a row) and its steps
// from the data, without the core.
func (s *Store) Setup(ctx context.Context) (Setup, error) {
	return setupOf(ctx, s.db)
}

func setupOf(ctx context.Context, q querier) (Setup, error) {
	out := Setup{State: SetupOpen}
	err := q.QueryRowContext(ctx, `SELECT state FROM setup WHERE id = 1`).Scan(&out.State)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Setup{}, fmt.Errorf("store: setup: %w", err)
	}
	var year sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT
			(SELECT max(year) FROM fiscal_years WHERE state = ?),
			EXISTS (SELECT 1 FROM accounts WHERE active = 1),
			EXISTS (SELECT 1 FROM categories WHERE active = 1),
			EXISTS (SELECT 1 FROM settings WHERE id = 1 AND updated_at IS NOT NULL)`, YearOpen).
		Scan(&year, &out.Steps.Accounts, &out.Steps.Categories, &out.Steps.Settings)
	if err != nil {
		return Setup{}, fmt.Errorf("store: setup: %w", err)
	}
	if !year.Valid {
		out.Steps.Accounts = false
		return out, nil
	}
	y := int(year.Int64)
	out.Year, out.Steps.FiscalYear = &y, true
	if out.Steps.Accounts {
		var missing bool
		err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts a WHERE a.active = 1
				AND NOT EXISTS (SELECT 1 FROM opening_balances o WHERE o.account_id = a.id AND o.year = ?)
				AND NOT EXISTS (SELECT 1 FROM entries e WHERE e.account_id = a.id AND e.year = ?1)
				AND NOT EXISTS (SELECT 1 FROM cash_counts c WHERE c.account_id = a.id AND c.year = ?1))`, y).Scan(&missing)
		if err != nil {
			return Setup{}, fmt.Errorf("store: setup: %w", err)
		}
		out.Steps.Accounts = !missing
	}
	return out, nil
}

// PutSetupState sets the state of the wizard to later, dismissed or done
// (anything else is ErrInvalid; open is what a new module has). The same
// state again changes nothing.
func (s *Store) PutSetupState(ctx context.Context, state string) (Setup, error) {
	if state != SetupLater && state != SetupDismissed && state != SetupDone {
		return Setup{}, invalid("state")
	}
	var out Setup
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO setup (id, state, updated_at) VALUES (1, ?, ?)
			ON CONFLICT (id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at
			WHERE setup.state <> excluded.state`, state, formatTime(s.now())); err != nil {
			return fmt.Errorf("store: put setup: %w", err)
		}
		var err error
		out, err = setupOf(ctx, tx)
		return err
	})
	return out, err
}
