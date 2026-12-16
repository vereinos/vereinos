package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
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
	// Club: name, address, tax office and tax number are saved (what a
	// receipt needs besides fee_clause, ErrSettingsIncomplete).
	Club bool `json:"club"`
	// Fee: fee_clause is answered, yes or no.
	Fee bool `json:"fee"`
	// Backup: the backup with the key file is confirmed.
	Backup bool `json:"backup"`
	// Exemption: a notice is valid today (ok or expiring).
	Exemption bool `json:"exemption"`
}

// SetupTotal is the number of steps of SetupSteps.
const SetupTotal = 4

// Done counts the steps done.
func (s SetupSteps) Done() int {
	n := 0
	for _, ok := range []bool{s.Club, s.Fee, s.Backup, s.Exemption} {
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

// Setup reads the state of the wizard (open without a row) and its steps
// from the data, without the core.
func (s *Store) Setup(ctx context.Context) (Setup, error) {
	return s.setupOf(ctx, s.db)
}

func (s *Store) setupOf(ctx context.Context, q querier) (Setup, error) {
	out := Setup{State: SetupOpen}
	err := q.QueryRowContext(ctx, `SELECT state FROM setup WHERE id = 1`).Scan(&out.State)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return Setup{}, fmt.Errorf("store: setup: %w", err)
	}
	st, err := readSettings(ctx, q)
	if err != nil {
		return Setup{}, err
	}
	list, err := readExemptions(ctx, q)
	if err != nil {
		return Setup{}, err
	}
	notices, err := asNotices(list)
	if err != nil {
		return Setup{}, err
	}
	status := exemption.Status(notices, s.Today()).State
	out.Steps = SetupSteps{
		Club:      st.ClubName != nil && st.ClubAddress != nil && st.TaxOffice != nil && st.TaxNumber != nil,
		Fee:       st.FeeClause != nil,
		Backup:    st.BackupConfirmedAt != nil,
		Exemption: status != exemption.Missing && status != exemption.Expired,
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
		out, err = s.setupOf(ctx, tx)
		return err
	})
	return out, err
}
