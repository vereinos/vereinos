package clubimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"vereinos.org/vereinos/core/internal/manifest"
	"vereinos.org/vereinos/core/internal/store"
)

const (
	// MaxListWizardState is the most bytes a stored state of a list may take.
	MaxListWizardState = 8 << 10
	// ListWizardSteps is the number of steps for a list: file, mapping,
	// what goes out, preview.
	ListWizardSteps = 4
)

// ListWizard returns the state account saved for the list k of module, or
// nil. One older than WizardTTL or that no longer fits the list is deleted
// on the way.
func (s *Service) ListWizard(ctx context.Context, account, module string, k manifest.ImportKind) (*WizardState, error) {
	var raw, updated string
	err := s.st.DB().QueryRowContext(ctx, `SELECT state, updated_at FROM import_list_wizard WHERE account_id = ? AND module_id = ? AND kind = ?`,
		account, module, k.Kind).Scan(&raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clubimport: read list wizard: %w", err)
	}
	var w WizardState
	if updated < s.cutoff() || json.Unmarshal([]byte(raw), &w) != nil || w.validate(listTargets(k), ListWizardSteps) != nil {
		return nil, s.DeleteListWizard(ctx, account, module, k.Kind)
	}
	return &w, nil
}

// SaveListWizard stores w for account and the list k of module, replacing
// an earlier state.
func (s *Service) SaveListWizard(ctx context.Context, account, module string, k manifest.ImportKind, w WizardState) (WizardState, error) {
	raw, err := w.encodeFor(listTargets(k), ListWizardSteps, MaxListWizardState)
	if err != nil {
		return WizardState{}, err
	}
	if _, err := s.st.DB().ExecContext(ctx, `INSERT INTO import_list_wizard (account_id, module_id, kind, state, updated_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (account_id, module_id, kind) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		account, module, k.Kind, raw, s.now().UTC().Format(time.RFC3339)); err != nil {
		return WizardState{}, fmt.Errorf("clubimport: save list wizard: %w", err)
	}
	if w.Mapping == nil {
		w.Mapping = Mapping{}
	}
	return w, nil
}

// DeleteListWizard deletes the state of account for a list; none is fine.
func (s *Service) DeleteListWizard(ctx context.Context, account, module, kind string) error {
	if _, err := s.st.DB().ExecContext(ctx, `DELETE FROM import_list_wizard WHERE account_id = ? AND module_id = ? AND kind = ?`, account, module, kind); err != nil {
		return fmt.Errorf("clubimport: delete list wizard: %w", err)
	}
	return nil
}

// ListWizardExport is a stored state for a list for the access report.
type ListWizardExport struct {
	Module string `json:"module"`
	Kind   string `json:"kind"`
	ImportWizard
}

// ExportListsOf reads the stored states of the account for lists of
// modules, empty without one. It only reads.
func ExportListsOf(ctx context.Context, st *store.Store, account string) ([]ListWizardExport, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT module_id, kind, state, updated_at FROM import_list_wizard WHERE account_id = ? ORDER BY module_id, kind`, account)
	if err != nil {
		return nil, fmt.Errorf("clubimport: export lists: %w", err)
	}
	defer rows.Close()
	out := []ListWizardExport{}
	for rows.Next() {
		var e ListWizardExport
		var raw string
		if err := rows.Scan(&e.Module, &e.Kind, &raw, &e.UpdatedAt); err != nil {
			return nil, fmt.Errorf("clubimport: export lists: %w", err)
		}
		e.State = rawState(raw)
		out = append(out, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("clubimport: export lists: %w", err)
	}
	return out, nil
}
