package store

import (
	"context"
	"database/sql"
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
	// Settings: PUT /api/settings saved them once.
	Settings bool `json:"settings"`
	// Rates: there is at least one fee rate.
	Rates bool `json:"rates"`
	// Creditor: the creditor data are saved.
	Creditor bool `json:"creditor"`
	// Prefix: mandate_prefix is set.
	Prefix bool `json:"prefix"`
}

// SetupTotal is the number of steps of SetupSteps.
const SetupTotal = 4

// Done counts the steps done.
func (s SetupSteps) Done() int {
	n := 0
	for _, ok := range []bool{s.Settings, s.Rates, s.Creditor, s.Prefix} {
		if ok {
			n++
		}
	}
	return n
}

// Setup is the state of the wizard and its steps.
type Setup struct {
	State string     `json:"state"`
	Steps SetupSteps `json:"steps"`
}

// Setup reads the state of the wizard (open without a row) and its steps,
// in one query and without the core.
func (s *Store) Setup(ctx context.Context) (Setup, error) {
	return setupOf(ctx, s.db)
}

func setupOf(ctx context.Context, q querier) (Setup, error) {
	var out Setup
	err := q.QueryRowContext(ctx, `SELECT
		coalesce((SELECT state FROM setup WHERE id = 1), 'open'),
		EXISTS (SELECT 1 FROM settings WHERE id = 1 AND saved_at IS NOT NULL),
		EXISTS (SELECT 1 FROM fee_rates),
		EXISTS (SELECT 1 FROM settings WHERE id = 1 AND creditor_id IS NOT NULL),
		EXISTS (SELECT 1 FROM settings WHERE id = 1 AND mandate_prefix IS NOT NULL)`).
		Scan(&out.State, &out.Steps.Settings, &out.Steps.Rates, &out.Steps.Creditor, &out.Steps.Prefix)
	if err != nil {
		return Setup{}, fmt.Errorf("store: setup: %w", err)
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
