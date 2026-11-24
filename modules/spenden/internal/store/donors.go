package store

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/exemption"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/retention"
)

var (
	// ErrDonorBlocked means the donor is restricted (Art. 18 GDPR) after
	// the core erased the member: nothing new is entered for them.
	ErrDonorBlocked = errors.New("store: donor blocked")
	// ErrIsMember means the operation is for external donors only.
	ErrIsMember = errors.New("store: donor is a member")
	// ErrInUse means the donor still has donations.
	ErrInUse = errors.New("store: in use")
	// ErrAddressConflict means rows of one group of AddDonations name
	// different addresses for the one external donor they share.
	ErrAddressConflict = errors.New("store: address conflict")
)

// The kinds of donor of the API.
const (
	DonorMember   = "member"
	DonorExternal = "external"
)

// Address is the address of an external donor. Country is ISO 3166-1
// alpha-2; nil is DE.
type Address struct {
	Street   string  `json:"street"`
	Postcode string  `json:"postcode"`
	City     string  `json:"city"`
	Country  *string `json:"country"`
}

// MaskedAddress is what spenden.lesen sees of an address: Street is always
// nil.
type MaskedAddress struct {
	Street   *string `json:"street"`
	Postcode string  `json:"postcode"`
	City     string  `json:"city"`
}

// ExternalDonor is a new external donor. Rows of one AddDonations call
// with the same non-empty Group share one donor (S1c sets it to
// NormalizeMatch of name and postcode); their addresses must be equal
// (ErrAddressConflict).
type ExternalDonor = struct {
	Name    string
	Address *Address
	Group   string
}

// DonorInput names the donor of a donation; exactly one field is set.
type DonorInput struct {
	// ID is a donor that exists.
	ID string
	// Member is a pseudonym: the donor is found or created. The caller
	// checks it against the register of the core.
	Member string
	// External is always created anew (but see ExternalDonor.Group).
	External *ExternalDonor
}

// Donor is a donor as the API shows it.
type Donor struct {
	ID            string         `json:"id"`
	Kind          string         `json:"kind"`
	Member        *string        `json:"member"`
	Name          *string        `json:"name"`
	Address       *MaskedAddress `json:"address"`
	Blocked       bool           `json:"blocked"`
	CreatedAt     string         `json:"created_at"`
	DonationCount int            `json:"donation_count"`
}

// DonorAddress is GET /api/donors/{id}/address.
type DonorAddress struct {
	ID      string   `json:"id"`
	Name    string   `json:"name"`
	Address *Address `json:"address"`
}

var (
	pseudonymPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	countryPattern   = regexp.MustCompile(`^[A-Z]{2}$`)
	uuidPattern      = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
)

// ValidMember reports whether member has the form of a pseudonym of the
// core (43 characters base64url).
func ValidMember(member string) bool { return pseudonymPattern.MatchString(member) }

// NormalizeMatch is the text donors.match_hmac signs: the name in lower
// case with ä, ö, ü, ß as ae, oe, ue, ss, letters and digits only, white
// space as one space; the postcode without white space in upper case;
// both joined by a zero byte. A missing address is an empty postcode.
func NormalizeMatch(name, postcode string) string {
	var b strings.Builder
	space := false
	var last rune
	for _, r := range strings.ToLower(name) {
		switch {
		case unicode.IsSpace(r):
			space = b.Len() > 0
			continue
		case r == '̈' && (last == 'a' || last == 'o' || last == 'u'):
			// A decomposed umlaut: the vowel is written, the diaeresis
			// becomes the e.
			b.WriteByte('e')
			continue
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			continue
		}
		if space {
			b.WriteByte(' ')
			space = false
		}
		switch r {
		case 'ä':
			b.WriteString("ae")
		case 'ö':
			b.WriteString("oe")
		case 'ü':
			b.WriteString("ue")
		case 'ß':
			b.WriteString("ss")
		default:
			b.WriteRune(r)
		}
		last = r
	}
	b.WriteByte(0)
	for _, r := range strings.ToUpper(postcode) {
		if !unicode.IsSpace(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// matchHMAC is match_hmac of name and postcode; the key is KeyOK.
func (s *Store) matchHMAC(name, postcode string) string {
	return hex.EncodeToString(s.key.HMAC(MatchKeyInfo, []byte(NormalizeMatch(name, postcode))))
}

// validateExternal returns name and address trimmed, or the field that
// breaks a rule.
func validateExternal(name string, a *Address) (string, *Address, string) {
	n, ok := text(name, 1, 100)
	if !ok {
		return "", nil, "name"
	}
	if a == nil {
		return n, nil, ""
	}
	var out Address
	for _, f := range []struct {
		field    string
		from     string
		to       *string
		min, max int
	}{
		{"address.street", a.Street, &out.Street, 1, 100},
		{"address.postcode", a.Postcode, &out.Postcode, 1, 10},
		{"address.city", a.City, &out.City, 1, 100},
	} {
		if *f.to, ok = text(f.from, f.min, f.max); !ok {
			return "", nil, f.field
		}
	}
	if a.Country != nil {
		if !countryPattern.MatchString(*a.Country) {
			return "", nil, "address.country"
		}
		c := *a.Country
		out.Country = &c
	}
	return n, &out, ""
}

func postcodeOf(a *Address) string {
	if a == nil {
		return ""
	}
	return a.Postcode
}

func addressAD(id string) []byte { return []byte("donors.ext_address:" + id) }

// sealAddress seals a for the donor id; nil stays nil. The key is KeyOK.
func (s *Store) sealAddress(id string, a *Address) ([]byte, error) {
	if a == nil {
		return nil, nil
	}
	plain, err := json.Marshal(a)
	if err != nil {
		return nil, fmt.Errorf("store: address: %w", err)
	}
	sealed, err := s.addressKey.Seal(plain, addressAD(id))
	if err != nil {
		return nil, fmt.Errorf("store: seal address: %w", err)
	}
	return sealed, nil
}

// openAddress opens the address of the donor id: ErrKeyUnavailable or
// ErrKeyChanged without a usable key, ErrKeyChanged when it does not open
// (another key, or the value of another row).
func (s *Store) openAddress(id string, sealed []byte) (*Address, error) {
	if sealed == nil {
		return nil, nil
	}
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	s.opened.Add(1)
	plain, err := s.addressKey.Open(sealed, addressAD(id))
	if err != nil {
		return nil, ErrKeyChanged
	}
	var a Address
	if err := json.Unmarshal(plain, &a); err != nil {
		return nil, fmt.Errorf("store: address: %w", err)
	}
	return &a, nil
}

// donorRow is a row of donors as read.
type donorRow struct {
	id          string
	member      *string
	name        *string
	sealed      []byte
	blockedAt   *string
	createdAt   string
	donations   int
	retainUntil string
}

const donorColumns = `id, member, ext_name, ext_address_enc, blocked_at, created_at, retain_until,
	(SELECT count(*) FROM donations WHERE donor_id = donors.id AND cancels_id IS NULL)`

func scanDonor(sc interface{ Scan(...any) error }) (donorRow, error) {
	var r donorRow
	err := sc.Scan(&r.id, &r.member, &r.name, &r.sealed, &r.blockedAt, &r.createdAt, &r.retainUntil, &r.donations)
	return r, err
}

// view is the donor as the API shows it; the address is masked, and nil
// when it is missing or the key does not open it.
func (s *Store) view(r donorRow) Donor {
	d := Donor{ID: r.id, Kind: DonorExternal, Member: r.member, Name: r.name, Blocked: r.blockedAt != nil,
		CreatedAt: r.createdAt, DonationCount: r.donations}
	if r.member != nil {
		d.Kind = DonorMember
	}
	if a, err := s.openAddress(r.id, r.sealed); err == nil && a != nil {
		d.Address = &MaskedAddress{Postcode: a.Postcode, City: a.City}
	}
	return d
}

func readDonor(ctx context.Context, q querier, id string) (donorRow, error) {
	r, err := scanDonor(q.QueryRowContext(ctx, `SELECT `+donorColumns+` FROM donors WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return donorRow{}, ErrNotFound
	}
	if err != nil {
		return donorRow{}, fmt.Errorf("store: donor: %w", err)
	}
	return r, nil
}

// Donors returns every donor, oldest first.
func (s *Store) Donors(ctx context.Context) ([]Donor, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+donorColumns+` FROM donors ORDER BY created_at, id`)
	if err != nil {
		return nil, fmt.Errorf("store: donors: %w", err)
	}
	defer rows.Close()
	out := []Donor{}
	for rows.Next() {
		r, err := scanDonor(rows)
		if err != nil {
			return nil, fmt.Errorf("store: donors: %w", err)
		}
		out = append(out, s.view(r))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: donors: %w", err)
	}
	return out, nil
}

// Donor returns one donor; ErrNotFound if there is none.
func (s *Store) Donor(ctx context.Context, id string) (Donor, error) {
	r, err := readDonor(ctx, s.db, id)
	if err != nil {
		return Donor{}, err
	}
	return s.view(r), nil
}

func nullable(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// insertMemberDonor writes a new donor for member and DONOR_CHANGED
// (CREATED).
func (s *Store) insertMemberDonor(ctx context.Context, tx *sql.Tx, member, sub string) (string, error) {
	id := s.newID()
	_, err := tx.ExecContext(ctx, `INSERT INTO donors (id, member, created_by_sub, created_at, retain_until) VALUES (?, ?, ?, ?, ?)`,
		id, member, nullable(sub), formatTime(s.now()), retention.DonorRetainUntil(s.Today(), nil).Format(time.DateOnly))
	if err != nil {
		return "", fmt.Errorf("store: create donor: %w", err)
	}
	return id, s.audit(ctx, tx, sub, AuditDonorChanged, id, detailCreated)
}

// insertExternalDonor writes a new external donor (name and address
// valid, key KeyOK) and DONOR_CHANGED (CREATED).
func (s *Store) insertExternalDonor(ctx context.Context, tx *sql.Tx, name string, a *Address, sub string) (string, error) {
	id := s.newID()
	sealed, err := s.sealAddress(id, a)
	if err != nil {
		return "", err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO donors (id, ext_name, ext_address_enc, match_hmac, created_by_sub, created_at, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?)`,
		id, name, sealed, s.matchHMAC(name, postcodeOf(a)), nullable(sub), formatTime(s.now()), retention.DonorRetainUntil(s.Today(), nil).Format(time.DateOnly))
	if err != nil {
		return "", fmt.Errorf("store: create donor: %w", err)
	}
	return id, s.audit(ctx, tx, sub, AuditDonorChanged, id, detailCreated)
}

// memberDonor finds the donor of member: id "" when there is none,
// ErrDonorBlocked when it is blocked.
func memberDonor(ctx context.Context, q querier, member string) (string, error) {
	var id string
	var blocked *string
	err := q.QueryRowContext(ctx, `SELECT id, blocked_at FROM donors WHERE member = ?`, member).Scan(&id, &blocked)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", nil
	case err != nil:
		return "", fmt.Errorf("store: donor: %w", err)
	case blocked != nil:
		return id, ErrDonorBlocked
	}
	return id, nil
}

// EnsureMemberDonor returns the donor of member, created if there is none
// (created true). The caller checks member against the register.
func (s *Store) EnsureMemberDonor(ctx context.Context, member, sub string) (Donor, bool, error) {
	if !ValidMember(member) {
		return Donor{}, false, invalid("member")
	}
	var r donorRow
	created := false
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		id, err := memberDonor(ctx, tx, member)
		if err != nil {
			return err
		}
		if id == "" {
			if id, err = s.insertMemberDonor(ctx, tx, member, sub); err != nil {
				return err
			}
			created = true
		}
		r, err = readDonor(ctx, tx, id)
		return err
	})
	if err != nil {
		return Donor{}, false, err
	}
	return s.view(r), created, nil
}

// findMatches returns the external donors with match_hmac h, but not
// except.
func findMatches(ctx context.Context, q querier, h, except string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM donors WHERE match_hmac = ? AND id <> ? ORDER BY created_at, id`, h, except)
	if err != nil {
		return nil, fmt.Errorf("store: duplicates: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: duplicates: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// FindExternalDonors returns the IDs of the external donors whose name and
// postcode normalize alike (NormalizeMatch), by match_hmac only: no
// address is opened.
func (s *Store) FindExternalDonors(ctx context.Context, name, postcode string) ([]string, error) {
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	return findMatches(ctx, s.db, s.matchHMAC(name, postcode), "")
}

// CreateExternalDonor saves an external donor entered by sub and returns
// it with the IDs of the donors that may be the same person
// (possible_duplicates); it is saved all the same.
func (s *Store) CreateExternalDonor(ctx context.Context, name string, a *Address, sub string) (Donor, []string, error) {
	name, a, field := validateExternal(name, a)
	if field != "" {
		return Donor{}, nil, invalid(field)
	}
	if err := s.CheckKey(); err != nil {
		return Donor{}, nil, err
	}
	var r donorRow
	var dups []string
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		id, err := s.insertExternalDonor(ctx, tx, name, a, sub)
		if err != nil {
			return err
		}
		if dups, err = findMatches(ctx, tx, s.matchHMAC(name, postcodeOf(a)), id); err != nil {
			return err
		}
		r, err = readDonor(ctx, tx, id)
		return err
	})
	if err != nil {
		return Donor{}, nil, err
	}
	return s.view(r), dups, nil
}

// UpdateExternalDonor replaces name and address of an external donor and
// writes DONOR_CHANGED (CHANGED): ErrNotFound, ErrIsMember, ErrDonorBlocked,
// or an error of the key.
func (s *Store) UpdateExternalDonor(ctx context.Context, id, name string, a *Address, sub string) (Donor, error) {
	name, a, field := validateExternal(name, a)
	if field != "" {
		return Donor{}, invalid(field)
	}
	var r donorRow
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		old, err := readDonor(ctx, tx, id)
		switch {
		case err != nil:
			return err
		case old.member != nil:
			return ErrIsMember
		case old.blockedAt != nil:
			return ErrDonorBlocked
		}
		if err := s.CheckKey(); err != nil {
			return err
		}
		sealed, err := s.sealAddress(id, a)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE donors SET ext_name = ?, ext_address_enc = ?, match_hmac = ? WHERE id = ?`,
			name, sealed, s.matchHMAC(name, postcodeOf(a)), id); err != nil {
			return fmt.Errorf("store: update donor: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditDonorChanged, id, detailChanged); err != nil {
			return err
		}
		r, err = readDonor(ctx, tx, id)
		return err
	})
	if err != nil {
		return Donor{}, err
	}
	return s.view(r), nil
}

// DeleteDonor deletes a donor without donations and writes DONOR_CHANGED
// (DELETED); ErrInUse while it has donations.
func (s *Store) DeleteDonor(ctx context.Context, id, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		r, err := readDonor(ctx, tx, id)
		if err != nil {
			return err
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM donations WHERE donor_id = ? LIMIT 1`, r.id).Scan(&one)
		switch {
		case err == nil:
			return ErrInUse
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: delete donor: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM donors WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: delete donor: %w", err)
		}
		return s.audit(ctx, tx, sub, AuditDonorChanged, id, detailDeleted)
	})
}

// ShowAddress returns name and full address of an external donor and
// writes ADDRESS_SHOWN: ErrNotFound, ErrIsMember, or an error of the key.
func (s *Store) ShowAddress(ctx context.Context, id, sub string) (DonorAddress, error) {
	var out DonorAddress
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		r, err := readDonor(ctx, tx, id)
		switch {
		case err != nil:
			return err
		case r.member != nil:
			return ErrIsMember
		}
		if err := s.CheckKey(); err != nil {
			return err
		}
		a, err := s.openAddress(id, r.sealed)
		if err != nil {
			return err
		}
		out = DonorAddress{ID: id, Name: *r.name, Address: a}
		return s.audit(ctx, tx, sub, AuditAddressShown, id, "")
	})
	if err != nil {
		return DonorAddress{}, err
	}
	return out, nil
}

// setDonorRetention sets retain_until of the donor id from the day of its
// entry and the periods of its donations (retention.DonorRetainUntil).
func setDonorRetention(ctx context.Context, tx *sql.Tx, id string) error {
	var createdAt string
	if err := tx.QueryRowContext(ctx, `SELECT created_at FROM donors WHERE id = ?`, id).Scan(&createdAt); err != nil {
		return fmt.Errorf("store: donor retention: %w", err)
	}
	created, err := time.Parse(time.RFC3339Nano, createdAt)
	if err != nil {
		return fmt.Errorf("store: donor retention: %w", err)
	}
	rows, err := tx.QueryContext(ctx, `SELECT retain_until FROM donations WHERE donor_id = ?`, id)
	if err != nil {
		return fmt.Errorf("store: donor retention: %w", err)
	}
	var periods []time.Time
	for rows.Next() {
		var day string
		if err := rows.Scan(&day); err != nil {
			rows.Close()
			return fmt.Errorf("store: donor retention: %w", err)
		}
		d, err := time.Parse(time.DateOnly, day)
		if err != nil {
			rows.Close()
			return fmt.Errorf("store: donor retention: %w", err)
		}
		periods = append(periods, d)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: donor retention: %w", err)
	}
	until := retention.DonorRetainUntil(exemption.Today(created), periods).Format(time.DateOnly)
	if _, err := tx.ExecContext(ctx, `UPDATE donors SET retain_until = ? WHERE id = ?`, until, id); err != nil {
		return fmt.Errorf("store: donor retention: %w", err)
	}
	return nil
}
