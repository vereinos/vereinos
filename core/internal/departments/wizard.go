package departments

import (
	"context"
	"fmt"
)

// WizardState says whether the assistant "Set up departments" is still
// offered: one state of the club (club.structure_wizard), not of an
// account.
type WizardState string

const (
	WizardOpen      WizardState = "open"
	WizardLater     WizardState = "later"
	WizardDismissed WizardState = "dismissed"
	WizardDone      WizardState = "done"
)

func (w WizardState) valid() bool {
	switch w {
	case WizardOpen, WizardLater, WizardDismissed, WizardDone:
		return true
	}
	return false
}

// Wizard returns the state of the assistant.
func (s *Service) Wizard(ctx context.Context) (WizardState, error) {
	var st WizardState
	if err := s.st.DB().QueryRowContext(ctx, `SELECT structure_wizard FROM club WHERE id = 1`).Scan(&st); err != nil {
		return "", fmt.Errorf("departments: wizard: %w", err)
	}
	return st, nil
}

// SetWizard stores the state of the assistant. Like the setup wizard it is
// not audited: it only says whether the assistant is offered.
func (s *Service) SetWizard(ctx context.Context, st WizardState) (WizardState, error) {
	if !st.valid() {
		return "", &ValidationError{Fields: map[string]string{"state": CodeInvalid}}
	}
	if _, err := s.st.DB().ExecContext(ctx, `UPDATE club SET structure_wizard = ? WHERE id = 1`, string(st)); err != nil {
		return "", fmt.Errorf("departments: set wizard: %w", err)
	}
	return st, nil
}
