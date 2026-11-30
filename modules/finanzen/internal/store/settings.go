package store

import (
	"context"
	"database/sql"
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

// Settings are the settings as GET /api/settings shows them.
type Settings struct {
	NotifyRole string `json:"notify_role"`
	// SmallBusiness: the club is a small business (§ 19 UStG), so the
	// books have no VAT fields (R1-e).
	SmallBusiness bool `json:"small_business"`
	// FourEyes: a reversal takes effect only when another account
	// confirms it (F4d, docs/finanzen-verfahren.md section 16).
	FourEyes bool `json:"four_eyes"`
	// Template is the template of categories applied last, nil before
	// the first.
	Template  *string `json:"template"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt *string `json:"updated_at"`
}

// SettingsInput is a PUT /api/settings: small_business is required,
// notify_role nil is the default role, four_eyes nil keeps the switch.
type SettingsInput struct {
	NotifyRole    *string `json:"notify_role"`
	SmallBusiness *bool   `json:"small_business"`
	FourEyes      *bool   `json:"four_eyes"`
}

// text trims s and checks it: valid UTF-8, no control characters, no
// format characters (Cf: bidi overrides, zero-width characters, which
// would change how a name reads), between lo and hi characters.
func text(s string, lo, hi int) (string, bool) {
	s = strings.TrimSpace(s)
	n := utf8.RuneCountInString(s)
	if !utf8.ValidString(s) || n < lo || n > hi || strings.IndexFunc(s, unsafeRune) >= 0 {
		return "", false
	}
	return s, true
}

func unsafeRune(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }

// Validate checks in, or returns ErrInvalid naming the first field that
// breaks a rule.
func (in SettingsInput) Validate() error {
	if in.SmallBusiness == nil {
		return invalid("small_business")
	}
	if in.NotifyRole != nil && !rolePattern.MatchString(*in.NotifyRole) {
		return invalid("notify_role")
	}
	return nil
}

// Settings returns the settings.
func (s *Store) Settings(ctx context.Context) (Settings, error) {
	return readSettings(ctx, s.db)
}

func readSettings(ctx context.Context, q querier) (Settings, error) {
	var out Settings
	var role sql.NullString
	err := q.QueryRowContext(ctx, `SELECT notify_role, small_business, four_eyes, template, created_at, updated_at FROM settings WHERE id = 1`).
		Scan(&role, &out.SmallBusiness, &out.FourEyes, &out.Template, &out.CreatedAt, &out.UpdatedAt)
	if err != nil {
		return Settings{}, fmt.Errorf("store: settings: %w", err)
	}
	out.NotifyRole = DefaultNotifyRole
	if role.Valid {
		out.NotifyRole = role.String
	}
	return out, nil
}

// fourEyes reports whether four eyes is on, in the transaction q.
func fourEyes(ctx context.Context, q querier) (bool, error) {
	var on bool
	if err := q.QueryRowContext(ctx, `SELECT four_eyes FROM settings WHERE id = 1`).Scan(&on); err != nil {
		return false, fmt.Errorf("store: four eyes: %w", err)
	}
	return on, nil
}

// PutSettings saves in (checked by Validate here too) as sub and writes
// SETTINGS_CHANGED/UPDATED; a change of four_eyes adds
// SETTINGS_CHANGED/FOUR_EYES_ON or FOUR_EYES_OFF. Approvals still open
// when four eyes goes off stay as they are.
func (s *Store) PutSettings(ctx context.Context, in SettingsInput, sub string) (Settings, error) {
	if err := in.Validate(); err != nil {
		return Settings{}, err
	}
	var out Settings
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		was, err := fourEyes(ctx, tx)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE settings SET notify_role = ?, small_business = ?, four_eyes = coalesce(?, four_eyes), updated_by_sub = ?,
			updated_at = ? WHERE id = 1`, in.NotifyRole, *in.SmallBusiness, in.FourEyes, nullable(sub), formatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: put settings: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditSettingsChanged, settingsObject, DetailUpdated); err != nil {
			return err
		}
		if in.FourEyes != nil && *in.FourEyes != was {
			detail := DetailFourEyesOff
			if *in.FourEyes {
				detail = DetailFourEyesOn
			}
			if err := s.audit(ctx, tx, sub, AuditSettingsChanged, settingsObject, detail); err != nil {
				return err
			}
		}
		out, err = readSettings(ctx, tx)
		return err
	})
	return out, err
}
