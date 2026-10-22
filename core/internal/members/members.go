// Package members is the core's member register: create, change, list and
// leave, plus the purge that enforces the retention period after leaving.
//
// Names and dates are personal data. They never appear in logs or error
// messages; the id is pseudonymous and may.
package members

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"codeberg.org/oerm/vereinos/core/internal/store"
)

const (
	maxNameLen = 100

	DefaultLimit = 100
	MaxLimit     = 500

	MaxRetentionYears = 10
)

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalidChars = "invalid_chars"
	CodeInvalidDate  = "invalid_date"
	CodeBeforeJoined = "before_joined"
	CodeAfterLeft    = "after_left"
)

// ErrNotFound means there is no member with the given id.
var ErrNotFound = errors.New("members: not found")

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("members: invalid input in %d field(s)", len(e.Fields))
}

// Status is derived from left_on and today's date.
type Status string

const (
	StatusActive Status = "active"
	StatusLeft   Status = "left"
	// StatusAll is only a list filter.
	StatusAll Status = "all"
)

// Member is one row of the register. Dates are YYYY-MM-DD; LeftOn is ""
// while the member has not left.
type Member struct {
	ID         string
	GivenName  string
	FamilyName string
	JoinedOn   string
	LeftOn     string
	CreatedAt  time.Time
	UpdatedAt  time.Time
}

// NewMember holds the fields for Create.
type NewMember struct {
	GivenName  string
	FamilyName string
	JoinedOn   string
}

// Changes holds the fields for Update; nil leaves a field as it is.
type Changes struct {
	GivenName  *string
	FamilyName *string
	JoinedOn   *string
}

// ListOptions filter and page List. A zero Limit means DefaultLimit; larger
// values than MaxLimit are capped.
type ListOptions struct {
	Status Status
	Limit  int
	Offset int
}

// Service works on the members table of the core store.
type Service struct {
	st        *store.Store
	retention int
	now       func() time.Time
}

// New returns a service that erases members retentionYears full calendar
// years after the year of leaving.
func New(st *store.Store, retentionYears int) (*Service, error) {
	if st == nil {
		return nil, errors.New("members: store is nil")
	}
	if retentionYears < 0 || retentionYears > MaxRetentionYears {
		return nil, fmt.Errorf("members: retention of %d years is outside 0–%d", retentionYears, MaxRetentionYears)
	}
	return &Service{st: st, retention: retentionYears, now: time.Now}, nil
}

// today is the current date in the server's time zone.
func (s *Service) today() string { return s.now().Format(time.DateOnly) }

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// Status reports whether m is a member today. A leaving date after today
// (notice to a date) keeps the member active; from that day on m has left.
func (s *Service) Status(m Member) Status {
	if m.LeftOn == "" || m.LeftOn > s.today() {
		return StatusActive
	}
	return StatusLeft
}

// EraseAfter returns the last day m is kept (YYYY-MM-DD), or "" while m has
// not left. The purge deletes the row on the first run after that day. It
// follows the current retention setting.
func (s *Service) EraseAfter(m Member) string {
	if m.LeftOn == "" {
		return ""
	}
	left, _ := time.Parse(time.DateOnly, m.LeftOn)
	return fmt.Sprintf("%04d-12-31", left.Year()+s.retention)
}

// Create validates nm and stores a new member with a random id.
func (s *Service) Create(ctx context.Context, nm NewMember) (Member, error) {
	fields := map[string]string{}
	given := checkName(fields, "given_name", nm.GivenName)
	family := checkName(fields, "family_name", nm.FamilyName)
	checkDate(fields, "joined_on", nm.JoinedOn)
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	ts := s.timestamp()
	m := Member{ID: newID(), GivenName: given, FamilyName: family, JoinedOn: nm.JoinedOn}
	m.CreatedAt, _ = time.Parse(time.RFC3339, ts)
	m.UpdatedAt = m.CreatedAt
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx,
			`INSERT INTO members (id, given_name, family_name, joined_on, left_on, created_at, updated_at)
			 VALUES (?, ?, ?, ?, NULL, ?, ?)`,
			m.ID, m.GivenName, m.FamilyName, m.JoinedOn, ts, ts)
		return err
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: create: %w", err)
	}
	return m, nil
}

// Get returns the member with id or ErrNotFound.
func (s *Service) Get(ctx context.Context, id string) (Member, error) {
	if !validID(id) {
		return Member{}, ErrNotFound
	}
	m, err := scanMember(s.st.DB().QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
	if err != nil {
		return Member{}, fmt.Errorf("members: get %s: %w", id, err)
	}
	return m, nil
}

// List returns members sorted by family name, given name and id.
func (s *Service) List(ctx context.Context, opt ListOptions) ([]Member, error) {
	limit := opt.Limit
	switch {
	case limit <= 0:
		limit = DefaultLimit
	case limit > MaxLimit:
		limit = MaxLimit
	}
	offset := max(opt.Offset, 0)

	query := selectMember
	args := []any{}
	switch opt.Status {
	case StatusActive, "":
		query += ` WHERE left_on IS NULL OR left_on > ?`
		args = append(args, s.today())
	case StatusLeft:
		query += ` WHERE left_on <= ?`
		args = append(args, s.today())
	case StatusAll:
	default:
		return nil, &ValidationError{Fields: map[string]string{"status": "invalid"}}
	}
	query += ` ORDER BY family_name, given_name, id LIMIT ? OFFSET ?`
	args = append(args, limit, offset)

	rows, err := s.st.DB().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("members: list: %w", err)
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		m, err := scanMember(rows)
		if err != nil {
			return nil, fmt.Errorf("members: list: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("members: list: %w", err)
	}
	return out, nil
}

// Update changes the given fields and updated_at. Without any field it
// returns the member unchanged.
func (s *Service) Update(ctx context.Context, id string, c Changes) (Member, error) {
	fields := map[string]string{}
	var given, family string
	if c.GivenName != nil {
		given = checkName(fields, "given_name", *c.GivenName)
	}
	if c.FamilyName != nil {
		family = checkName(fields, "family_name", *c.FamilyName)
	}
	if c.JoinedOn != nil {
		checkDate(fields, "joined_on", *c.JoinedOn)
	}
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	if c.GivenName == nil && c.FamilyName == nil && c.JoinedOn == nil {
		return s.Get(ctx, id)
	}
	if !validID(id) {
		return Member{}, ErrNotFound
	}

	var m Member
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if c.GivenName != nil {
			m.GivenName = given
		}
		if c.FamilyName != nil {
			m.FamilyName = family
		}
		if c.JoinedOn != nil {
			m.JoinedOn = *c.JoinedOn
		}
		if m.LeftOn != "" && m.LeftOn < m.JoinedOn {
			return &ValidationError{Fields: map[string]string{"joined_on": CodeAfterLeft}}
		}
		ts := s.timestamp()
		m.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		_, err = tx.ExecContext(ctx,
			`UPDATE members SET given_name = ?, family_name = ?, joined_on = ?, updated_at = ? WHERE id = ?`,
			m.GivenName, m.FamilyName, m.JoinedOn, ts, id)
		return err
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: update %s: %w", id, err)
	}
	return m, nil
}

// Leave sets the leaving date; a second call replaces it. leftOn may lie in
// the future but not before the joining date.
func (s *Service) Leave(ctx context.Context, id, leftOn string) (Member, error) {
	fields := map[string]string{}
	checkDate(fields, "left_on", leftOn)
	if len(fields) > 0 {
		return Member{}, &ValidationError{Fields: fields}
	}
	if !validID(id) {
		return Member{}, ErrNotFound
	}
	var m Member
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var err error
		m, err = scanMember(tx.QueryRowContext(ctx, selectMember+` WHERE id = ?`, id))
		if err != nil {
			return err
		}
		if leftOn < m.JoinedOn {
			return &ValidationError{Fields: map[string]string{"left_on": CodeBeforeJoined}}
		}
		m.LeftOn = leftOn
		ts := s.timestamp()
		m.UpdatedAt, _ = time.Parse(time.RFC3339, ts)
		_, err = tx.ExecContext(ctx, `UPDATE members SET left_on = ?, updated_at = ? WHERE id = ?`, leftOn, ts, id)
		return err
	})
	if err != nil {
		return Member{}, fmt.Errorf("members: leave %s: %w", id, err)
	}
	return m, nil
}

// PurgeExpired erases every member whose retention period has run out:
// year(left_on) + retention < current year. It then checkpoints the WAL
// (TRUNCATE) so the erased rows do not linger there (see store/doc.go). It
// logs only the number of erased rows.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	// year(left_on) + N < Y  ⇔  left_on < "(Y-N)-01-01"
	cutoff := fmt.Sprintf("%04d-01-01", s.now().Year()-s.retention)
	var n int64
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM members WHERE left_on < ?`, cutoff)
		if err != nil {
			return err
		}
		n, err = res.RowsAffected()
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("members: purge: %w", err)
	}
	var busy, logFrames, done int
	if err := s.st.DB().QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &done); err != nil {
		return int(n), fmt.Errorf("members: purge: checkpoint: %w", err)
	}
	if busy != 0 {
		slog.WarnContext(ctx, "members purge: WAL checkpoint incomplete, erased rows leave the WAL with a later checkpoint")
	}
	slog.InfoContext(ctx, "members purge", "erased", n)
	return int(n), nil
}

const selectMember = `SELECT id, given_name, family_name, joined_on, left_on, created_at, updated_at FROM members`

type scanner interface{ Scan(dest ...any) error }

func scanMember(sc scanner) (Member, error) {
	var m Member
	var left sql.NullString
	var created, updated string
	if err := sc.Scan(&m.ID, &m.GivenName, &m.FamilyName, &m.JoinedOn, &left, &created, &updated); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return Member{}, ErrNotFound
		}
		return Member{}, err
	}
	m.LeftOn = left.String
	var err error
	if m.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
		return Member{}, fmt.Errorf("member %s: created_at: %w", m.ID, err)
	}
	if m.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
		return Member{}, fmt.Errorf("member %s: updated_at: %w", m.ID, err)
	}
	return m, nil
}

// checkName trims v and records a field code if it is invalid.
func checkName(fields map[string]string, field, v string) string {
	v = strings.TrimSpace(v)
	switch {
	case v == "":
		fields[field] = CodeRequired
	case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune) || !strings.ContainsFunc(v, unicode.IsLetter):
		fields[field] = CodeInvalidChars
	case utf8.RuneCountInString(v) > maxNameLen:
		fields[field] = CodeTooLong
	}
	return v
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters (category Cf: zero width space, word
// joiner, byte order mark, soft hyphen, bidirectional controls, ...), which
// could break lists or make a name look empty or like someone else's.
// Joiners (U+200C, U+200D) stay allowed; some scripts need them.
func forbiddenRune(r rune) bool {
	switch {
	case r == '\u200c', r == '\u200d':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

func checkDate(fields map[string]string, field, v string) {
	switch {
	case v == "":
		fields[field] = CodeRequired
	case !validDate(v):
		fields[field] = CodeInvalidDate
	}
}

// validDate accepts exactly YYYY-MM-DD with a real calendar day.
func validDate(v string) bool {
	t, err := time.Parse(time.DateOnly, v)
	return err == nil && t.Format(time.DateOnly) == v
}

// newID returns a random UUID version 4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// validID checks the shape of a UUID (lower-case hex) so malformed ids are
// answered without a query.
func validID(id string) bool {
	if len(id) != 36 {
		return false
	}
	for i, c := range id {
		switch i {
		case 8, 13, 18, 23:
			if c != '-' {
				return false
			}
		default:
			if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f') {
				return false
			}
		}
	}
	return true
}
