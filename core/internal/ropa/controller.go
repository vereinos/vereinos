package ropa

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// ActionControllerUpdate is the audit action of changed details of the
// controller; its detail "fields" names the changed fields, never values.
const ActionControllerUpdate = "privacy.controller_update"

// Longest texts of the controller in characters, after trimming; the
// CHECKs of migration 0030 hold the same limits.
const (
	MaxAddressLen        = 300
	MaxRepresentationLen = 300
	MaxContactLen        = 200
	MaxDPOContactLen     = 300
)

// Field error codes of a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalidChars = "invalid_chars"
)

// Keys of Controller.Missing: what the head of the register lacks.
const (
	MissingClubName       = "club_name"
	MissingAddress        = "address"
	MissingRepresentation = "representation"
	MissingContact        = "contact"
	MissingDPO            = "dpo"
)

// ControllerSettings are the details of the controller (Art. 30(1)(a)
// GDPR) the core keeps besides the club name. An empty text is not given.
type ControllerSettings struct {
	Address        string
	Representation string
	Contact        string
	// DPOAppointed is nil until someone says whether the club has a data
	// protection officer.
	DPOAppointed *bool
	// DPOContact is only set while DPOAppointed is true.
	DPOContact string
}

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("ropa: invalid input in %d field(s)", len(e.Fields))
}

// ControllerService reads and changes the details of the controller. It is
// safe for concurrent use.
type ControllerService struct {
	st  *store.Store
	log *audit.Log
	now func() time.Time
}

// NewControllerService returns a ControllerService on st that records
// changes in log.
func NewControllerService(st *store.Store, log *audit.Log) (*ControllerService, error) {
	if st == nil || log == nil {
		return nil, errors.New("ropa: controller service needs a store and an audit log")
	}
	return &ControllerService{st: st, log: log, now: time.Now}, nil
}

// Get returns the stored details.
func (s *ControllerService) Get(ctx context.Context) (ControllerSettings, error) {
	return getController(ctx, s.st.DB())
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func getController(ctx context.Context, q queryRower) (ControllerSettings, error) {
	var c ControllerSettings
	var appointed sql.NullBool
	if err := q.QueryRowContext(ctx, `SELECT address, representation, contact, dpo_appointed, dpo_contact FROM privacy_controller WHERE id = 1`).
		Scan(&c.Address, &c.Representation, &c.Contact, &appointed, &c.DPOContact); err != nil {
		return ControllerSettings{}, fmt.Errorf("ropa: get controller: %w", err)
	}
	if appointed.Valid {
		c.DPOAppointed = &appointed.Bool
	}
	return c, nil
}

// Update validates c, stores it and returns what is stored: every text
// trimmed, the contact of the officer empty unless one is designated. A
// change writes one audit entry ActionControllerUpdate by by in the same
// transaction, naming the changed fields but never their values; an update
// that changes nothing writes none.
func (s *ControllerService) Update(ctx context.Context, by audit.Actor, c ControllerSettings) (ControllerSettings, error) {
	c, err := validateController(c)
	if err != nil {
		return ControllerSettings{}, err
	}
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		old, err := getController(ctx, tx)
		if err != nil {
			return err
		}
		changed := changedFields(old, c)
		if len(changed) == 0 {
			return nil
		}
		var appointed any
		if c.DPOAppointed != nil {
			appointed = *c.DPOAppointed
		}
		if _, err := tx.ExecContext(ctx, `UPDATE privacy_controller SET address = ?, representation = ?, contact = ?, dpo_appointed = ?, dpo_contact = ?, updated_at = ? WHERE id = 1`,
			c.Address, c.Representation, c.Contact, appointed, c.DPOContact, s.now().UTC().Truncate(time.Second).Format(time.RFC3339)); err != nil {
			return fmt.Errorf("ropa: update controller: %w", err)
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   by,
			Action:  ActionControllerUpdate,
			Target:  audit.Target{Type: "privacy_controller", ID: "privacy_controller"},
			Details: map[string]string{"fields": strings.Join(changed, ",")},
		})
		return err
	})
	if err != nil {
		return ControllerSettings{}, err
	}
	return c, nil
}

// validateController trims c and checks every field; the officer's
// contact is required while one is designated and dropped otherwise.
func validateController(c ControllerSettings) (ControllerSettings, error) {
	fields := map[string]string{}
	check := func(name string, v *string, max int, multiline bool) {
		*v = strings.TrimSpace(*v)
		if multiline {
			*v = lineBreaks.Replace(*v)
		}
		switch {
		case !utf8.ValidString(*v) || strings.ContainsFunc(*v, func(r rune) bool { return forbiddenRune(r, multiline) }):
			fields[name] = CodeInvalidChars
		case utf8.RuneCountInString(*v) > max:
			fields[name] = CodeTooLong
		}
	}
	if c.DPOAppointed == nil || !*c.DPOAppointed {
		c.DPOContact = ""
	}
	check("address", &c.Address, MaxAddressLen, true)
	check("representation", &c.Representation, MaxRepresentationLen, true)
	check("contact", &c.Contact, MaxContactLen, false)
	check("dpo_contact", &c.DPOContact, MaxDPOContactLen, true)
	if _, bad := fields["dpo_contact"]; !bad && c.DPOAppointed != nil && *c.DPOAppointed && c.DPOContact == "" {
		fields["dpo_contact"] = CodeRequired
	}
	if len(fields) > 0 {
		return ControllerSettings{}, &ValidationError{Fields: fields}
	}
	return c, nil
}

// lineBreaks stores every line break as a line feed, whatever the browser
// sent, before the length is counted.
var lineBreaks = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// changedFields names the fields that differ between old and c, in the
// order of the API.
func changedFields(old, c ControllerSettings) []string {
	var out []string
	for _, f := range []struct {
		name     string
		old, new string
	}{
		{"address", old.Address, c.Address},
		{"representation", old.Representation, c.Representation},
		{"contact", old.Contact, c.Contact},
	} {
		if f.old != f.new {
			out = append(out, f.name)
		}
	}
	if (old.DPOAppointed == nil) != (c.DPOAppointed == nil) || (old.DPOAppointed != nil && *old.DPOAppointed != *c.DPOAppointed) {
		out = append(out, "dpo_appointed")
	}
	if old.DPOContact != c.DPOContact {
		out = append(out, "dpo_contact")
	}
	return out
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters, as for the club name; a multiline
// field allows the line feed, and the joiners U+200C and U+200D stay
// allowed.
func forbiddenRune(r rune, multiline bool) bool {
	switch {
	case multiline && r == '\n':
		return false
	case r == '‌', r == '‍':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

// missingKeys lists what the head of the register lacks, in a fixed order.
func missingKeys(club string, c ControllerSettings) []string {
	out := []string{}
	for _, f := range []struct{ key, v string }{
		{MissingClubName, club}, {MissingAddress, c.Address}, {MissingRepresentation, c.Representation}, {MissingContact, c.Contact},
	} {
		if strings.TrimSpace(f.v) == "" {
			out = append(out, f.key)
		}
	}
	if c.DPOAppointed == nil {
		out = append(out, MissingDPO)
	}
	return out
}
