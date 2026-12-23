package members

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math/big"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/store"
)

// Optional fields of a member (docs/mitglieder.md, "Angaben zu
// Mitgliedern"). Each is off until the administration turns it on; a field
// that is off is neither stored nor shown.
const (
	FieldMemberNumber = "member_number"
	FieldEmail        = "email"
	FieldPhone        = "phone"
	FieldStreet       = "street"
	FieldPostalCode   = "postal_code"
	FieldCity         = "city"
	FieldCountry      = "country"
	FieldBirthDate    = "birth_date"
)

// OptionalFields are the optional fields in the order of forms and lists.
var OptionalFields = []string{FieldMemberNumber, FieldEmail, FieldPhone, FieldStreet, FieldPostalCode, FieldCity, FieldCountry, FieldBirthDate}

// Audit log action and target of the field configuration.
const (
	ActionFieldsSet  = "member.fields_set"
	FieldsTargetType = "club"
	FieldsTargetID   = "member_fields"
)

// More field error codes of the optional fields.
const (
	CodeInvalid     = "invalid"
	CodeTaken       = "taken"
	CodeDisabled    = "disabled"
	CodeAfterJoined = "after_joined"
)

// Limits of the optional fields.
const (
	maxMemberNumberLen = 20
	maxEmailLen        = 254
	maxPhoneLen        = 30
	maxPostalCodeLen   = 10
)

// isOptionalField reports whether name is one of OptionalFields.
func isOptionalField(name string) bool { return slices.Contains(OptionalFields, name) }

// checkOptional normalizes the value v of the optional field name and
// records a field code if it is invalid. "" means no value and is valid.
// today is YYYY-MM-DD; the comparison with the joining date is done by
// the caller, which knows it.
func checkOptional(fields map[string]string, name, v, today string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	code := ""
	switch name {
	case FieldMemberNumber:
		switch {
		case !onlyRunes(v, "-./", true):
			code = CodeInvalidChars
		case len(v) > maxMemberNumberLen:
			code = CodeTooLong
		}
	case FieldEmail:
		v, code = checkEmail(v)
	case FieldPhone:
		switch {
		case !onlyDigitsAnd(v, " +-/()"):
			code = CodeInvalidChars
		case utf8.RuneCountInString(v) > maxPhoneLen:
			code = CodeTooLong
		case !strings.ContainsFunc(v, isDigit):
			code = CodeInvalid
		}
	case FieldStreet, FieldCity:
		switch {
		case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune) || !strings.ContainsFunc(v, unicode.IsLetter):
			code = CodeInvalidChars
		case utf8.RuneCountInString(v) > maxNameLen:
			code = CodeTooLong
		}
	case FieldPostalCode:
		switch {
		case !onlyRunes(v, " -", true):
			code = CodeInvalidChars
		case len(v) > maxPostalCodeLen:
			code = CodeTooLong
		}
	case FieldCountry:
		v = strings.ToUpper(v)
		if !validCountry(v) {
			code = CodeInvalid
		}
	case FieldBirthDate:
		if !validDate(v) || v > today {
			code = CodeInvalidDate
		}
	default:
		code = CodeInvalid
	}
	if code != "" {
		fields[name] = code
	}
	return v
}

// checkEmail checks an e-mail address and returns it with the domain in
// lower case. It knows no more than the shape: exactly one "@" with
// something on either side, no white space or control characters.
func checkEmail(v string) (string, string) {
	if !utf8.ValidString(v) || strings.ContainsFunc(v, func(r rune) bool { return unicode.IsSpace(r) || forbiddenRune(r) }) {
		return v, CodeInvalidChars
	}
	if len(v) > maxEmailLen {
		return v, CodeTooLong
	}
	local, domain, ok := strings.Cut(v, "@")
	if !ok || local == "" || domain == "" || strings.Contains(domain, "@") {
		return v, CodeInvalid
	}
	return local + "@" + strings.ToLower(domain), ""
}

// onlyRunes reports whether v consists of ASCII letters (if letters),
// ASCII digits and the runes of extra.
func onlyRunes(v, extra string, letters bool) bool {
	for _, r := range v {
		switch {
		case isDigit(r), letters && ('a' <= r && r <= 'z' || 'A' <= r && r <= 'Z'), strings.ContainsRune(extra, r):
		default:
			return false
		}
	}
	return true
}

func onlyDigitsAnd(v, extra string) bool { return onlyRunes(v, extra, false) }

func isDigit(r rune) bool { return '0' <= r && r <= '9' }

// Details are the optional fields of a member; "" means no value.
type Details struct {
	MemberNumber string
	Email        string
	Phone        string
	Street       string
	PostalCode   string
	City         string
	Country      string
	BirthDate    string
}

// field returns the field name of d, nil for an unknown name.
func (d *Details) field(name string) *string {
	switch name {
	case FieldMemberNumber:
		return &d.MemberNumber
	case FieldEmail:
		return &d.Email
	case FieldPhone:
		return &d.Phone
	case FieldStreet:
		return &d.Street
	case FieldPostalCode:
		return &d.PostalCode
	case FieldCity:
		return &d.City
	case FieldCountry:
		return &d.Country
	case FieldBirthDate:
		return &d.BirthDate
	}
	return nil
}

// Get returns the value of the optional field name, "" for none.
func (d Details) Get(name string) string {
	if p := d.field(name); p != nil {
		return *p
	}
	return ""
}

// Put sets the optional field name to v; an unknown name changes nothing.
func (d *Details) Put(name, v string) {
	if p := d.field(name); p != nil {
		*p = v
	}
}

// Set returns the names of the fields with a value, in the order of
// OptionalFields.
func (d Details) Set() []string {
	out := []string{}
	for _, f := range OptionalFields {
		if d.Get(f) != "" {
			out = append(out, f)
		}
	}
	return out
}

// FieldConfig is which optional fields the club uses.
type FieldConfig struct {
	// Enabled are the turned-on fields in the order of OptionalFields.
	Enabled []string
}

// Has reports whether field is turned on.
func (c FieldConfig) Has(field string) bool { return slices.Contains(c.Enabled, field) }

// Fields returns the turned-on optional fields.
func (s *Service) Fields(ctx context.Context) (FieldConfig, error) {
	return readFields(ctx, s.st.DB())
}

type rowQuerier interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

func readFields(ctx context.Context, q rowQuerier) (FieldConfig, error) {
	var list string
	if err := q.QueryRowContext(ctx, `SELECT fields FROM member_field_config WHERE id = 1`).Scan(&list); err != nil {
		return FieldConfig{}, fmt.Errorf("members: fields: %w", err)
	}
	return FieldConfig{Enabled: orderFields(strings.Split(list, ","))}, nil
}

// orderFields keeps the known fields of names in the order of
// OptionalFields, once each, never nil.
func orderFields(names []string) []string {
	out := []string{}
	for _, f := range OptionalFields {
		if slices.Contains(names, f) {
			out = append(out, f)
		}
	}
	return out
}

// FieldsChange is what SetFields did or, in a dry run, would do.
type FieldsChange struct {
	// Fields are the turned-on fields afterwards.
	Fields []string
	// Enabled and Disabled are the fields turned on and off.
	Enabled, Disabled []string
	// Affected is the number of members with a value in a field turned
	// off: their values are (or would be) erased.
	Affected int
}

// EnableFields turns on the optional fields of add and leaves every other
// as it is, also one somebody else turned on meanwhile: SetFields sets the
// whole list, so a caller with an old state could turn fields off and erase
// their values. A change is recorded as member.fields_set, as by SetFields.
func (s *Service) EnableFields(ctx context.Context, by audit.Actor, add []string) (FieldsChange, error) {
	if err := checkActor(by); err != nil {
		return FieldsChange{}, err
	}
	if err := checkFieldNames(add); err != nil {
		return FieldsChange{}, err
	}
	var out FieldsChange
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		cur, err := readFields(ctx, tx)
		if err != nil {
			return err
		}
		out = FieldsChange{Fields: orderFields(slices.Concat(cur.Enabled, add)), Enabled: []string{}, Disabled: []string{}}
		for _, f := range out.Fields {
			if !cur.Has(f) {
				out.Enabled = append(out.Enabled, f)
			}
		}
		if len(out.Enabled) == 0 {
			return nil
		}
		return s.storeFields(ctx, tx, by, out)
	})
	if err != nil {
		return FieldsChange{}, fmt.Errorf("members: enable fields: %w", err)
	}
	return out, nil
}

// checkFieldNames refuses a name that is not one of OptionalFields.
func checkFieldNames(names []string) error {
	for i, f := range names {
		if !isOptionalField(f) {
			return &ValidationError{Fields: map[string]string{"fields." + strconv.Itoa(i): CodeInvalid}}
		}
	}
	return nil
}

// storeFields stores ch.Fields as the turned-on fields and records ch.
func (s *Service) storeFields(ctx context.Context, tx *sql.Tx, by audit.Actor, ch FieldsChange) error {
	if _, err := tx.ExecContext(ctx,
		`UPDATE member_field_config SET fields = ?, updated_at = ?,
		 wizard = CASE WHEN wizard = 'dismissed' THEN wizard ELSE 'done' END WHERE id = 1`,
		strings.Join(slices.Sorted(slices.Values(ch.Fields)), ","), s.timestamp()); err != nil {
		return err
	}
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{
		Actor:  by,
		Action: ActionFieldsSet,
		Target: audit.Target{Type: FieldsTargetType, ID: FieldsTargetID},
		Details: map[string]string{
			"enabled":  strings.Join(ch.Enabled, ","),
			"disabled": strings.Join(ch.Disabled, ","),
			"erased":   strconv.Itoa(ch.Affected),
		},
	})
	return err
}

// ErrReauthRequired means turning fields off needs a freshly confirmed
// session (HTTP 403 reauth_required).
var ErrReauthRequired = errors.New("members: turning fields off needs a fresh confirmation")

// SetFields turns on exactly the optional fields of want. Turning a field
// off empties its column for every member in the same transaction; that
// needs fresh (a freshly confirmed session), else ErrReauthRequired. With
// dryRun nothing is changed and fresh is not needed: the result says what
// would happen. A change is recorded as member.fields_set with the field
// names and the number of erased members, never values. The hint on the
// member list is done afterwards (wizard = done) unless it was dismissed.
func (s *Service) SetFields(ctx context.Context, by audit.Actor, want []string, dryRun, fresh bool) (FieldsChange, error) {
	if err := checkActor(by); err != nil {
		return FieldsChange{}, err
	}
	if err := checkFieldNames(want); err != nil {
		return FieldsChange{}, err
	}
	next := orderFields(want)
	var out FieldsChange
	run := func(tx *sql.Tx) error {
		cur, err := readFields(ctx, tx)
		if err != nil {
			return err
		}
		out = FieldsChange{Fields: next, Enabled: []string{}, Disabled: []string{}}
		for _, f := range next {
			if !cur.Has(f) {
				out.Enabled = append(out.Enabled, f)
			}
		}
		var conds []string
		for _, f := range cur.Enabled {
			if !slices.Contains(next, f) {
				out.Disabled = append(out.Disabled, f)
				conds = append(conds, f+` IS NOT NULL`)
			}
		}
		if len(conds) > 0 {
			// The names come from OptionalFields only.
			if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM members WHERE `+strings.Join(conds, ` OR `)).Scan(&out.Affected); err != nil {
				return err
			}
		}
		if dryRun || len(out.Enabled)+len(out.Disabled) == 0 {
			return nil
		}
		if len(out.Disabled) > 0 && !fresh {
			return ErrReauthRequired
		}
		if len(out.Disabled) > 0 {
			sets := make([]string, len(out.Disabled))
			for i, f := range out.Disabled {
				sets[i] = f + ` = NULL`
			}
			if _, err := tx.ExecContext(ctx, `UPDATE members SET `+strings.Join(sets, `, `)+` WHERE `+strings.Join(conds, ` OR `)); err != nil {
				return err
			}
		}
		return s.storeFields(ctx, tx, by, out)
	}
	var err error
	if dryRun {
		err = s.st.ReadTx(ctx, run)
	} else {
		err = s.st.Tx(ctx, run)
	}
	if err != nil {
		return FieldsChange{}, fmt.Errorf("members: set fields: %w", err)
	}
	if !dryRun && out.Affected > 0 {
		// secure_delete zeroes the old values in the database file; the
		// checkpoint takes them out of the WAL. If readers keep it busy, a
		// later checkpoint does it. The change itself is committed, so a
		// failed checkpoint is only logged.
		if err := s.st.Checkpoint(ctx); err != nil && !errors.Is(err, store.ErrCheckpointBusy) {
			slog.ErrorContext(ctx, "members: checkpoint after turning fields off failed", "err", err)
		}
	}
	return out, nil
}

// FieldsWizard is the state of the hint "Which details does your club
// need?" on the member list: one state of the club, not of an account.
type FieldsWizard string

const (
	FieldsWizardOpen      FieldsWizard = "open"
	FieldsWizardLater     FieldsWizard = "later"
	FieldsWizardDismissed FieldsWizard = "dismissed"
	FieldsWizardDone      FieldsWizard = "done"
)

// FieldsWizardState returns the state of the hint.
func (s *Service) FieldsWizardState(ctx context.Context) (FieldsWizard, error) {
	var st FieldsWizard
	if err := s.st.DB().QueryRowContext(ctx, `SELECT wizard FROM member_field_config WHERE id = 1`).Scan(&st); err != nil {
		return "", fmt.Errorf("members: fields wizard: %w", err)
	}
	return st, nil
}

// SetFieldsWizard stores the state of the hint. Like the other assistants
// it is not audited: it only says whether the hint is shown.
func (s *Service) SetFieldsWizard(ctx context.Context, st FieldsWizard) (FieldsWizard, error) {
	switch st {
	case FieldsWizardOpen, FieldsWizardLater, FieldsWizardDismissed, FieldsWizardDone:
	default:
		return "", &ValidationError{Fields: map[string]string{"state": CodeInvalid}}
	}
	if _, err := s.st.DB().ExecContext(ctx, `UPDATE member_field_config SET wizard = ? WHERE id = 1`, string(st)); err != nil {
		return "", fmt.Errorf("members: set fields wizard: %w", err)
	}
	return st, nil
}

// NextNumber suggests a membership number for a new member: the largest
// number made of digits only plus one, "1" without any. It returns "" if
// the next number would be too long.
func (s *Service) NextNumber(ctx context.Context) (string, error) {
	rows, err := s.st.DB().QueryContext(ctx,
		`SELECT member_number FROM members WHERE member_number IS NOT NULL AND member_number NOT GLOB '*[^0-9]*'`)
	if err != nil {
		return "", fmt.Errorf("members: next number: %w", err)
	}
	defer rows.Close()
	highest := new(big.Int)
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return "", fmt.Errorf("members: next number: %w", err)
		}
		n, ok := new(big.Int).SetString(v, 10)
		if ok && n.Cmp(highest) > 0 {
			highest = n
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("members: next number: %w", err)
	}
	next := highest.Add(highest, big.NewInt(1)).String()
	if len(next) > maxMemberNumberLen {
		return "", nil
	}
	return next, nil
}

// optionalColumns is the part of selectMember with the optional fields,
// in the order of OptionalFields.
var optionalColumns = strings.Join(OptionalFields, ", ")

// isMemberNumberTaken reports whether err is the unique index on the
// membership number.
func isMemberNumberTaken(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: members.member_number")
}

// checkOptionals checks the optional fields of in: a field that is not
// turned on gets CodeDisabled, an invalid value its code. It returns the
// normalized values; "" stays "" (no value).
func (s *Service) checkOptionals(ctx context.Context, fields map[string]string, in map[string]string) (map[string]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	cfg, err := s.Fields(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(in))
	for f, v := range in {
		switch {
		case !isOptionalField(f):
			fields[f] = CodeInvalid
		case !cfg.Has(f):
			fields[f] = CodeDisabled
		default:
			out[f] = checkOptional(fields, f, v, s.today())
		}
	}
	return out, nil
}

// checkEnabled checks again, in the transaction that writes, that every
// field of in is turned on: it may have been turned off since
// checkOptionals.
func checkEnabled(ctx context.Context, tx *sql.Tx, in map[string]string) error {
	if len(in) == 0 {
		return nil
	}
	cfg, err := readFields(ctx, tx)
	if err != nil {
		return err
	}
	fields := map[string]string{}
	for f := range in {
		if !cfg.Has(f) {
			fields[f] = CodeDisabled
		}
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

// checkBirthDate refuses a date of birth after the joining date.
func checkBirthDate(m Member) error {
	if b := m.Details.BirthDate; b != "" && b > m.JoinedOn {
		return &ValidationError{Fields: map[string]string{FieldBirthDate: CodeAfterJoined}}
	}
	return nil
}

// optionalArgs are the values of the optional fields of m in the order of
// OptionalFields, NULL for none.
func optionalArgs(m Member) []any {
	out := make([]any, len(OptionalFields))
	for i, f := range OptionalFields {
		if v := m.Details.Get(f); v != "" {
			out[i] = v
		}
	}
	return out
}

var (
	// optionalMarks are the placeholders of optionalArgs in an INSERT.
	optionalMarks = strings.TrimSuffix(strings.Repeat("?, ", len(OptionalFields)), ", ")
	// optionalSets sets every optional field from optionalArgs in an UPDATE.
	optionalSets = strings.Join(OptionalFields, " = ?, ") + " = ?"
)

// EmailOf returns the e-mail address of member id, or "" if the field
// email is turned off, the member has none or there is no such member. It
// reads nothing else of the member (invitations by mail, package
// invitemail).
func (s *Service) EmailOf(ctx context.Context, id string) (string, error) {
	if !validID(id) {
		return "", nil
	}
	cfg, err := s.Fields(ctx)
	if err != nil {
		return "", err
	}
	if !cfg.Has(FieldEmail) {
		return "", nil
	}
	var email sql.NullString
	err = s.st.DB().QueryRowContext(ctx, `SELECT email FROM members WHERE id = ?`, id).Scan(&email)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("members: email of %s: %w", id, err)
	}
	return email.String, nil
}
