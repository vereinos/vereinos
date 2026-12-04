package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

// DefaultNotifyRole is the role notified when settings.notify_role is
// NULL.
const DefaultNotifyRole = "vorstand"

// rolePattern is the form of a role ID of the core (sdk/kern-erreichen.md).
var rolePattern = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

// ClubAddress is the address of the club.
type ClubAddress struct {
	Street   string `json:"street"`
	Postcode string `json:"postcode"`
	City     string `json:"city"`
}

// Settings are the club data as GET /api/settings shows them; fields not
// saved yet are nil.
type Settings struct {
	ClubName    *string      `json:"club_name"`
	ClubAddress *ClubAddress `json:"club_address"`
	TaxOffice   *string      `json:"tax_office"`
	TaxNumber   *string      `json:"tax_number"`
	SignerName  *string      `json:"signer_name"`
	NotifyRole  string       `json:"notify_role"`
	// FeeClause: receipts carry the sentence that the donation is no
	// membership fee; nil is not answered yet.
	FeeClause *bool `json:"fee_clause"`
	// MemberMail: members with an account get the mail "receipt ready"
	// for receipts issued while it is on (S5-ii); off from the start.
	MemberMail bool `json:"member_mail"`
	// BackupConfirmedAt is when the setup confirmed a backup of the core
	// with core.key (E13); nil never.
	BackupConfirmedAt *string `json:"backup_confirmed_at"`
	UpdatedAt         *string `json:"updated_at"`
}

// SettingsInput is a PUT /api/settings. Nil pointers are fields left out;
// club_name, club_address and tax_office are required, notify_role nil is
// the default role.
type SettingsInput struct {
	ClubName    *string      `json:"club_name"`
	ClubAddress *ClubAddress `json:"club_address"`
	TaxOffice   *string      `json:"tax_office"`
	TaxNumber   *string      `json:"tax_number"`
	SignerName  *string      `json:"signer_name"`
	NotifyRole  *string      `json:"notify_role"`
	FeeClause   *bool        `json:"fee_clause"`
	// MemberMail nil keeps the saved value.
	MemberMail *bool `json:"member_mail"`
}

// text trims s and checks it: valid UTF-8, no control characters, no
// format characters (Cf: bidi overrides, zero-width characters, which
// would change how a receipt reads), between lo and hi characters.
func text(s string, lo, hi int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if !utf8.ValidString(s) || n < lo || n > hi || strings.IndexFunc(s, unsafeRune) >= 0 {
		return "", false
	}
	return s, true
}

func unsafeRune(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// optText is text for a field that may be nil.
func optText(p *string, lo, hi int) (*string, bool) {
	if p == nil {
		return nil, true
	}
	s, ok := text(*p, lo, hi)
	return &s, ok
}

// fieldInvalid is ErrInvalid at field, so that a 400 names the field.
func fieldInvalid(field string) error { return &RowError{Field: field, Err: ErrInvalid} }

// Validate checks in and returns it trimmed, or a *RowError with
// ErrInvalid naming the first field that breaks a rule.
func (in SettingsInput) Validate() (SettingsInput, error) {
	var out SettingsInput
	var ok bool
	if in.ClubName == nil {
		return out, fieldInvalid("club_name")
	}
	if out.ClubName, ok = optText(in.ClubName, 1, 200); !ok {
		return out, fieldInvalid("club_name")
	}
	if in.ClubAddress == nil {
		return out, fieldInvalid("club_address")
	}
	var a ClubAddress
	for _, f := range []struct {
		name     string
		from     string
		to       *string
		min, max int
	}{
		{"club_address.street", in.ClubAddress.Street, &a.Street, 1, 100},
		{"club_address.postcode", in.ClubAddress.Postcode, &a.Postcode, 1, 100},
		{"club_address.city", in.ClubAddress.City, &a.City, 1, 100},
	} {
		if *f.to, ok = text(f.from, f.min, f.max); !ok {
			return out, fieldInvalid(f.name)
		}
	}
	out.ClubAddress = &a
	if in.TaxOffice == nil {
		return out, fieldInvalid("tax_office")
	}
	if out.TaxOffice, ok = optText(in.TaxOffice, 1, 100); !ok {
		return out, fieldInvalid("tax_office")
	}
	if out.TaxNumber, ok = optText(in.TaxNumber, 1, 30); !ok {
		return out, fieldInvalid("tax_number")
	}
	if out.SignerName, ok = optText(in.SignerName, 1, 100); !ok {
		return out, fieldInvalid("signer_name")
	}
	if in.NotifyRole != nil && !rolePattern.MatchString(*in.NotifyRole) {
		return out, fieldInvalid("notify_role")
	}
	out.NotifyRole = in.NotifyRole
	out.FeeClause = in.FeeClause
	out.MemberMail = in.MemberMail
	return out, nil
}

// Settings returns the club data; without a saved row the defaults.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	return readSettings(ctx, s.db)
}

func readSettings(ctx context.Context, q querier) (Settings, error) {
	out := Settings{NotifyRole: DefaultNotifyRole}
	var address, role sql.NullString
	err := q.QueryRowContext(ctx, `SELECT club_name, club_address, tax_office, tax_number, signer_name, notify_role, fee_clause,
		member_mail, backup_confirmed_at, updated_at FROM settings WHERE id = 1`).Scan(&out.ClubName, &address, &out.TaxOffice, &out.TaxNumber,
		&out.SignerName, &role, &out.FeeClause, &out.MemberMail, &out.BackupConfirmedAt, &out.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return Settings{}, fmt.Errorf("store: settings: %w", err)
	}
	if address.Valid {
		var a ClubAddress
		if err := json.Unmarshal([]byte(address.String), &a); err != nil {
			return Settings{}, fmt.Errorf("store: settings address: %w", err)
		}
		out.ClubAddress = &a
	}
	if role.Valid {
		out.NotifyRole = role.String
	}
	return out, nil
}

// PutSettings saves the club data of in (checked by Validate here too)
// as sub and writes SETTINGS_CHANGED.
func (s *Store) PutSettings(ctx context.Context, in SettingsInput, sub string) (Settings, error) {
	in, err := in.Validate()
	if err != nil {
		return Settings{}, err
	}
	address, err := json.Marshal(in.ClubAddress)
	if err != nil {
		return Settings{}, fmt.Errorf("store: settings address: %w", err)
	}
	var out Settings
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := ensureSettings(ctx, tx); err != nil {
			return err
		}
		var before sql.NullString
		if err := tx.QueryRowContext(ctx, `SELECT club_name FROM settings WHERE id = 1`).Scan(&before); err != nil {
			return fmt.Errorf("store: settings: %w", err)
		}
		var by *string
		if sub != "" {
			by = &sub
		}
		_, err := tx.ExecContext(ctx, `UPDATE settings SET club_name = ?, club_address = ?, tax_office = ?, tax_number = ?, signer_name = ?,
			notify_role = ?, fee_clause = ?, member_mail = coalesce(?, member_mail), updated_by_sub = ?, updated_at = ? WHERE id = 1`,
			in.ClubName, string(address), in.TaxOffice, in.TaxNumber, in.SignerName, in.NotifyRole, in.FeeClause, in.MemberMail, by, formatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: put settings: %w", err)
		}
		detail := detailChanged
		if !before.Valid {
			detail = detailCreated
		}
		if err := s.audit(ctx, tx, sub, AuditSettingsChanged, settingsObject, detail); err != nil {
			return err
		}
		out, err = readSettings(ctx, tx)
		return err
	})
	return out, err
}

// ConfirmBackup records, by sub, that a backup of the core with core.key
// is set up (backup_confirmed_at) and writes SETTINGS_CHANGED
// (BACKUP_CONFIRMED). Receipts wait for it: without core.key their
// copies are lost (E13).
func (s *Store) ConfirmBackup(ctx context.Context, sub string) (Settings, error) {
	var out Settings
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := ensureSettings(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET backup_confirmed_at = ? WHERE id = 1`, formatTime(s.now())); err != nil {
			return fmt.Errorf("store: confirm backup: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditSettingsChanged, settingsObject, detailBackupConfirmed); err != nil {
			return err
		}
		var err error
		out, err = readSettings(ctx, tx)
		return err
	})
	return out, err
}

// NoticeKey is the key of the last notification sent, "" if none.
func (s *Store) NoticeKey(ctx context.Context) (string, error) {
	var key sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT notice_key FROM settings WHERE id = 1`).Scan(&key)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("store: notice key: %w", err)
	}
	return key.String, nil
}

// SetNoticeKey remembers key as the last notification sent.
func (s *Store) SetNoticeKey(ctx context.Context, key string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := ensureSettings(ctx, tx); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE settings SET notice_key = ? WHERE id = 1`, key); err != nil {
			return fmt.Errorf("store: notice key: %w", err)
		}
		return nil
	})
}
