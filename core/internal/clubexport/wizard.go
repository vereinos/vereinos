package clubexport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits of the wizard state.
const (
	// MaxWizardState is the most bytes a stored state may take.
	MaxWizardState = 2 << 10
	// WizardSteps is the number of steps: kind, columns and filter, format.
	WizardSteps = 3
	// WizardTTL is how long a state lasts after its last save.
	WizardTTL = 90 * 24 * time.Hour
)

// WizardState is what "Later" remembers: only keys, never names or IDs of
// persons. Columns may be empty while the wizard is open. Status and Sep
// are kept for every kind, so switching back to members keeps them.
type WizardState struct {
	Kind    string   `json:"kind"`
	Step    int      `json:"step"`
	Columns []string `json:"columns"`
	Status  string   `json:"status"`
	Format  string   `json:"format"`
	Sep     string   `json:"sep"`
}

// Validate returns a ValidationError for every field out of its values;
// columns and format are checked against the kind, which resolve finds
// (nil: the kinds of the core only).
func (w WizardState) Validate(resolve Resolver) error {
	if resolve == nil {
		resolve = KindOf
	}
	fields := map[string]string{}
	kind, ok := resolve(w.Kind)
	if !ok {
		fields["kind"] = CodeUnknown
	}
	if w.Step < 0 || w.Step >= WizardSteps {
		fields["step"] = CodeUnknown
	}
	if ok {
		if code := checkColumns(kind, w.Columns); code != "" {
			fields["columns"] = code
		}
		if !slices.Contains(kind.Formats, Format(w.Format)) {
			fields["format"] = CodeUnknown
		}
	}
	if !slices.Contains(Statuses, members.Status(w.Status)) {
		fields["status"] = CodeUnknown
	}
	if !slices.Contains(Separators, w.Sep) {
		fields["sep"] = CodeUnknown
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// ErrTooLarge means a wizard state takes more than MaxWizardState bytes.
var ErrTooLarge = errors.New("clubexport: wizard state too large")

// encode validates w and returns its stored form.
func (w WizardState) encode(resolve Resolver) (string, error) {
	if err := w.Validate(resolve); err != nil {
		return "", err
	}
	if w.Columns == nil {
		w.Columns = []string{}
	}
	b, err := json.Marshal(w)
	if err != nil {
		return "", err
	}
	if len(b) > MaxWizardState {
		return "", ErrTooLarge
	}
	return string(b), nil
}

func (s *Service) cutoff() string { return s.now().Add(-WizardTTL).UTC().Format(time.RFC3339) }

// Wizard returns the state the account saved, or nil if there is none.
// A state older than WizardTTL, or one that no longer reads, such as one
// of a module kind whose module is gone, is deleted on the way.
func (s *Service) Wizard(ctx context.Context, accountID string) (*WizardState, error) {
	w, _, err := s.wizard(ctx, accountID)
	return w, err
}

// wizard is Wizard with the kind of the state.
func (s *Service) wizard(ctx context.Context, accountID string) (*WizardState, Kind, error) {
	var raw, updated string
	err := s.st.DB().QueryRowContext(ctx, `SELECT state, updated_at FROM export_wizard WHERE account_id = ?`, accountID).Scan(&raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, Kind{}, nil
	}
	if err != nil {
		return nil, Kind{}, fmt.Errorf("clubexport: read wizard: %w", err)
	}
	resolve, err := s.resolver(ctx)
	if err != nil {
		return nil, Kind{}, fmt.Errorf("clubexport: read wizard: %w", err)
	}
	w, ok := decodeState(raw, resolve)
	if updated < s.cutoff() || !ok {
		if !ok {
			s.log.WarnContext(ctx, "clubexport: dropped a wizard state that does not read")
		}
		return nil, Kind{}, s.DeleteWizard(ctx, accountID)
	}
	kind, _ := resolve(w.Kind)
	return w, kind, nil
}

func decodeState(raw string, resolve Resolver) (*WizardState, bool) {
	var w WizardState
	if err := json.Unmarshal([]byte(raw), &w); err != nil || w.Validate(resolve) != nil {
		return nil, false
	}
	return &w, true
}

// SaveWizard stores w for the account, replacing an earlier state.
func (s *Service) SaveWizard(ctx context.Context, accountID string, w WizardState) (WizardState, error) {
	resolve, err := s.resolver(ctx)
	if err != nil {
		return WizardState{}, fmt.Errorf("clubexport: save wizard: %w", err)
	}
	raw, err := w.encode(resolve)
	if err != nil {
		return WizardState{}, err
	}
	if _, err := s.st.DB().ExecContext(ctx, `INSERT INTO export_wizard (account_id, state, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (account_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		accountID, raw, s.now().UTC().Format(time.RFC3339)); err != nil {
		return WizardState{}, fmt.Errorf("clubexport: save wizard: %w", err)
	}
	stored, _ := decodeState(raw, resolve)
	return *stored, nil
}

// DeleteWizard deletes the state of the account; none is fine.
func (s *Service) DeleteWizard(ctx context.Context, accountID string) error {
	if _, err := s.st.DB().ExecContext(ctx, `DELETE FROM export_wizard WHERE account_id = ?`, accountID); err != nil {
		return fmt.Errorf("clubexport: delete wizard: %w", err)
	}
	return nil
}

// Purge deletes every state older than WizardTTL and returns how many.
func (s *Service) Purge(ctx context.Context) (int, error) {
	res, err := s.st.DB().ExecContext(ctx, `DELETE FROM export_wizard WHERE updated_at < ?`, s.cutoff())
	if err != nil {
		return 0, fmt.Errorf("clubexport: purge: %w", err)
	}
	n, err := res.RowsAffected()
	return int(n), err
}

// ExportWizard is the stored state of an account for the access report
// (Art. 15 GDPR).
type ExportWizard struct {
	State     json.RawMessage `json:"state"`
	UpdatedAt string          `json:"updated_at"`
}

// ExportOf reads the stored wizard state of the account, nil without
// one. It only reads: it deletes nothing.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (*ExportWizard, error) {
	var e ExportWizard
	var raw string
	err := st.DB().QueryRowContext(ctx, `SELECT state, updated_at FROM export_wizard WHERE account_id = ?`, accountID).Scan(&raw, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clubexport: export: %w", err)
	}
	if json.Valid([]byte(raw)) {
		e.State = json.RawMessage(raw)
	} else {
		e.State, _ = json.Marshal(raw)
	}
	return &e, nil
}
