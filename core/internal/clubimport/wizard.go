package clubimport

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"

	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/sdk/vostable"
)

// Limits of the wizard state.
const (
	// MaxWizardState is the most bytes a stored state may take.
	MaxWizardState = 2 << 10
	// WizardSteps is the number of steps: file, mapping, questions,
	// preview. A state never holds the answers: they belong to rows of a
	// file that is chosen again.
	WizardSteps = 4
	// WizardTTL is how long a state lasts after its last save.
	WizardTTL = 90 * 24 * time.Hour
)

// WizardState is what "Later" remembers: the step, the separator ("" for
// automatic), the index of the sheet (0 for a state saved before there
// was one) and the mapping of target fields to column headers. Never the
// file and never the name of a sheet: after "Later" the file must be
// chosen again.
type WizardState struct {
	Step    int     `json:"step"`
	Sep     string  `json:"sep"`
	Sheet   int     `json:"sheet"`
	Mapping Mapping `json:"mapping"`
}

// Validate returns a ValidationError for every field out of its values.
// The headers of the mapping are not checked against a file, there is
// none.
func (w WizardState) Validate() error { return w.validate(MemberTargets, WizardSteps) }

func (w WizardState) validate(targets []Target, steps int) error {
	fields := map[string]string{}
	if w.Step < 0 || w.Step >= steps {
		fields["step"] = CodeUnknown
	}
	if !slices.Contains(Separators, w.Sep) {
		fields["sep"] = CodeUnknown
	}
	if w.Sheet < 0 || w.Sheet >= vostable.MaxSheets {
		fields["sheet"] = CodeUnknown
	}
	for f, code := range w.Mapping.check(targets, nil) {
		fields["mapping."+f] = code
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// ErrTooLarge means a wizard state takes more than MaxWizardState bytes.
var ErrTooLarge = errors.New("clubimport: wizard state too large")

// encode validates w and returns its stored form.
func (w WizardState) encode() (string, error) {
	return w.encodeFor(MemberTargets, WizardSteps, MaxWizardState)
}

func (w WizardState) encodeFor(targets []Target, steps, limit int) (string, error) {
	if err := w.validate(targets, steps); err != nil {
		return "", err
	}
	if w.Mapping == nil {
		w.Mapping = Mapping{}
	}
	b, err := json.Marshal(w)
	if err != nil {
		return "", err
	}
	if len(b) > limit {
		return "", ErrTooLarge
	}
	return string(b), nil
}

func (s *Service) cutoff() string { return s.now().Add(-WizardTTL).UTC().Format(time.RFC3339) }

// Wizard returns the state the account saved, or nil if there is none.
// A state older than WizardTTL, or one that no longer reads, is deleted
// on the way.
func (s *Service) Wizard(ctx context.Context, accountID string) (*WizardState, error) {
	var raw, updated string
	err := s.st.DB().QueryRowContext(ctx, `SELECT state, updated_at FROM import_wizard WHERE account_id = ?`, accountID).Scan(&raw, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clubimport: read wizard: %w", err)
	}
	w, ok := decodeState(raw)
	if updated < s.cutoff() || !ok {
		if !ok {
			s.log.WarnContext(ctx, "clubimport: dropped a wizard state that does not read")
		}
		return nil, s.DeleteWizard(ctx, accountID)
	}
	return w, nil
}

func decodeState(raw string) (*WizardState, bool) {
	var w WizardState
	if err := json.Unmarshal([]byte(raw), &w); err != nil || w.Validate() != nil {
		return nil, false
	}
	if w.Mapping == nil {
		w.Mapping = Mapping{}
	}
	return &w, true
}

// SaveWizard stores w for the account, replacing an earlier state.
func (s *Service) SaveWizard(ctx context.Context, accountID string, w WizardState) (WizardState, error) {
	raw, err := w.encode()
	if err != nil {
		return WizardState{}, err
	}
	if _, err := s.st.DB().ExecContext(ctx, `INSERT INTO import_wizard (account_id, state, updated_at) VALUES (?, ?, ?)
		ON CONFLICT (account_id) DO UPDATE SET state = excluded.state, updated_at = excluded.updated_at`,
		accountID, raw, s.now().UTC().Format(time.RFC3339)); err != nil {
		return WizardState{}, fmt.Errorf("clubimport: save wizard: %w", err)
	}
	stored, _ := decodeState(raw)
	return *stored, nil
}

// DeleteWizard deletes the state of the account; none is fine.
func (s *Service) DeleteWizard(ctx context.Context, accountID string) error {
	if _, err := s.st.DB().ExecContext(ctx, `DELETE FROM import_wizard WHERE account_id = ?`, accountID); err != nil {
		return fmt.Errorf("clubimport: delete wizard: %w", err)
	}
	return nil
}

// Purge deletes every state older than WizardTTL, of the member list and of
// lists of modules, and returns how many; and the locks that ran out.
func (s *Service) Purge(ctx context.Context) (int, error) {
	total := 0
	for _, q := range []string{`DELETE FROM import_wizard WHERE updated_at < ?`, `DELETE FROM import_list_wizard WHERE updated_at < ?`} {
		res, err := s.st.DB().ExecContext(ctx, q, s.cutoff())
		if err != nil {
			return total, fmt.Errorf("clubimport: purge: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return total, fmt.Errorf("clubimport: purge: %w", err)
		}
		total += int(n)
	}
	return total, importgate.PurgeLocks(ctx, s.st.DB(), s.now())
}

// ImportWizard is the stored state of an account for the access report
// (Art. 15 GDPR).
type ImportWizard struct {
	State     json.RawMessage `json:"state"`
	UpdatedAt string          `json:"updated_at"`
}

// ExportOf reads the stored wizard state of the account, nil without
// one. It only reads: it deletes nothing.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (*ImportWizard, error) {
	var e ImportWizard
	var raw string
	err := st.DB().QueryRowContext(ctx, `SELECT state, updated_at FROM import_wizard WHERE account_id = ?`, accountID).Scan(&raw, &e.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("clubimport: export: %w", err)
	}
	e.State = rawState(raw)
	return &e, nil
}

// rawState is a stored state as JSON, as a string if it is none.
func rawState(raw string) json.RawMessage {
	if json.Valid([]byte(raw)) {
		return json.RawMessage(raw)
	}
	b, _ := json.Marshal(raw)
	return b
}
