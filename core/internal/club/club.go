// Package club holds the data of the club itself: its name, its colour
// (the seed of the Material 3 colours of the UI) and how far the first
// administrator got in the setup wizard. It is organisation data without
// personal reference (docs/verein.md). Modules do not see this package.
package club

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// MaxNameLen is the longest club name in characters, after trimming.
const MaxNameLen = 100

// ActionUpdate is the audit action of a changed name or colour.
const ActionUpdate = "club.update"

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalidChars = "invalid_chars"
	CodeInvalid      = "invalid"
)

// Steps of the wizard: language, club, the person in the club, domain,
// security.
const (
	FirstStep = 0
	LastStep  = 4
	// stepPerson is the step "You in the club". The column wizard_step
	// holds 0 to 3 (CHECK of migration 0018: language, club, domain,
	// security) and is not rebuilt for it: storedStep keeps the person step
	// as the club step, so the wizard resumes one step earlier there, and
	// steps stored before it came keep their meaning.
	stepPerson = 2
)

// storedStep is the value of wizard_step for the step of the API.
func storedStep(step int) int {
	if step >= stepPerson {
		return step - 1
	}
	return step
}

// apiStep is the step of the API for a value of wizard_step.
func apiStep(stored int) int {
	if stored >= stepPerson {
		return stored + 1
	}
	return stored
}

// WizardState says whether the setup wizard is still offered.
type WizardState string

const (
	// WizardOpen: not finished; the home page offers to continue.
	WizardOpen WizardState = "open"
	// WizardLater: left with "Später"; the home page reminds.
	WizardLater WizardState = "later"
	// WizardDismissed: left with "Jetzt nicht"; only the menu starts it.
	WizardDismissed WizardState = "dismissed"
	// WizardDone: finished.
	WizardDone WizardState = "done"
)

// Valid reports whether s is one of the four states.
func (s WizardState) Valid() bool {
	switch s {
	case WizardOpen, WizardLater, WizardDismissed, WizardDone:
		return true
	}
	return false
}

// Club is the public data of the club. Color is "#rrggbb" in lower case,
// or "" for the default colour of the UI.
type Club struct {
	Name  string
	Color string
	// GuestsEnabled: members with core.guests.invite may invite guests
	// (docs/datenschutz/gaeste.md); off by default. Update leaves it alone,
	// SetGuestsEnabled changes it.
	GuestsEnabled bool
}

// ActionGuests is the audit action of the switch GuestsEnabled.
const ActionGuests = "club.guests"

// Wizard is the state of the setup wizard.
type Wizard struct {
	State WizardState
	Step  int
}

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("club: invalid input in %d field(s)", len(e.Fields))
}

var colorPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Service reads and changes the club row. It is safe for concurrent use.
type Service struct {
	st  *store.Store
	log *audit.Log
	now func() time.Time
}

// New returns a Service on st that records changes of name and colour in log.
func New(st *store.Store, log *audit.Log) (*Service, error) {
	if st == nil || log == nil {
		return nil, errors.New("club: service needs a store and an audit log")
	}
	return &Service{st: st, log: log, now: time.Now}, nil
}

// Get returns name and colour.
func (s *Service) Get(ctx context.Context) (Club, error) {
	return get(ctx, s.st.DB())
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func get(ctx context.Context, q queryRower) (Club, error) {
	var c Club
	var color sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT name, color, guests_enabled = 1 FROM club WHERE id = 1`).Scan(&c.Name, &color, &c.GuestsEnabled); err != nil {
		return Club{}, fmt.Errorf("club: get: %w", err)
	}
	c.Color = color.String
	return c, nil
}

// Update validates c, stores it and returns what is stored: the name
// trimmed, the colour in lower case ("" for the default). A change writes
// one audit entry ActionUpdate by by, naming the changed fields but never
// their values; an update that changes nothing writes none.
func (s *Service) Update(ctx context.Context, by audit.Actor, c Club) (Club, error) {
	fields := map[string]string{}
	c.Name = strings.TrimSpace(c.Name)
	switch {
	case c.Name == "":
		fields["name"] = CodeRequired
	case !utf8.ValidString(c.Name) || strings.ContainsFunc(c.Name, forbiddenRune):
		fields["name"] = CodeInvalidChars
	case utf8.RuneCountInString(c.Name) > MaxNameLen:
		fields["name"] = CodeTooLong
	}
	if c.Color != "" && !colorPattern.MatchString(c.Color) {
		fields["color"] = CodeInvalid
	}
	if len(fields) > 0 {
		return Club{}, &ValidationError{Fields: fields}
	}
	c.Color = strings.ToLower(c.Color)

	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		old, err := get(ctx, tx)
		if err != nil {
			return err
		}
		c.GuestsEnabled = old.GuestsEnabled
		var changed []string
		if old.Name != c.Name {
			changed = append(changed, "name")
		}
		if old.Color != c.Color {
			changed = append(changed, "color")
		}
		if len(changed) == 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE club SET name = ?, color = ?, updated_at = ? WHERE id = 1`,
			c.Name, nullable(c.Color), s.stamp()); err != nil {
			return fmt.Errorf("club: update: %w", err)
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   by,
			Action:  ActionUpdate,
			Target:  audit.Target{Type: "club", ID: "club"},
			Details: map[string]string{"fields": strings.Join(changed, ",")},
		})
		return err
	})
	if err != nil {
		return Club{}, err
	}
	return c, nil
}

// SetGuestsEnabled turns guests on or off and records ActionGuests with the
// new state; setting the state it has changes and records nothing. While
// off, the core neither creates nor redeems guest links.
func (s *Service) SetGuestsEnabled(ctx context.Context, by audit.Actor, on bool) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		v := 0
		if on {
			v = 1
		}
		res, err := tx.ExecContext(ctx, `UPDATE club SET guests_enabled = ?, updated_at = ? WHERE id = 1 AND guests_enabled <> ?`, v, s.stamp(), v)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   by,
			Action:  ActionGuests,
			Target:  audit.Target{Type: "club", ID: "club"},
			Details: map[string]string{"enabled": strconv.FormatBool(on)},
		})
		return err
	})
	if err != nil {
		return fmt.Errorf("club: set guests: %w", err)
	}
	return nil
}

// Wizard returns the state of the setup wizard.
func (s *Service) Wizard(ctx context.Context) (Wizard, error) {
	var w Wizard
	if err := s.st.DB().QueryRowContext(ctx, `SELECT wizard, wizard_step FROM club WHERE id = 1`).Scan(&w.State, &w.Step); err != nil {
		return Wizard{}, fmt.Errorf("club: wizard: %w", err)
	}
	w.Step = apiStep(w.Step)
	return w, nil
}

// SetWizard validates and stores w and returns it as Wizard will: the
// person step comes back as the club step (stepPerson). It is not audited:
// it only says where the wizard stands, nothing about the club.
func (s *Service) SetWizard(ctx context.Context, w Wizard) (Wizard, error) {
	fields := map[string]string{}
	if !w.State.Valid() {
		fields["state"] = CodeInvalid
	}
	if w.Step < FirstStep || w.Step > LastStep {
		fields["step"] = CodeInvalid
	}
	if len(fields) > 0 {
		return Wizard{}, &ValidationError{Fields: fields}
	}
	if _, err := s.st.DB().ExecContext(ctx, `UPDATE club SET wizard = ?, wizard_step = ?, updated_at = ? WHERE id = 1`,
		string(w.State), storedStep(w.Step), s.stamp()); err != nil {
		return Wizard{}, fmt.Errorf("club: set wizard: %w", err)
	}
	w.Step = apiStep(storedStep(w.Step))
	return w, nil
}

func (s *Service) stamp() string { return s.now().UTC().Truncate(time.Second).Format(time.RFC3339) }

func nullable(v string) any {
	if v == "" {
		return nil
	}
	return v
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters, as for member names; the joiners
// U+200C and U+200D stay allowed.
func forbiddenRune(r rune) bool {
	switch {
	case r == '‌', r == '‍':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}
