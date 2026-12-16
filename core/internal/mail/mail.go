// Package mail keeps the mailbox of the club: the SMTP server the core
// sends through, the login and the sender (docs/e-mail.md). It has no mail
// server of its own; package invitemail sends invitations through Sender,
// later jobs build on it too. The password is stored only encrypted with a
// key derived from core.key and never leaves the package. Modules do not
// see this package.
package mail

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/mail"
	"net/netip"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Audit actions.
const (
	ActionUpdate = "mail.update"
	ActionDelete = "mail.delete"
	ActionTest   = "mail.test"
)

// Limits of the fields, as in the migration 0024_mail.sql.
const (
	MaxHostLen     = 253
	MaxUsernameLen = 254
	MaxAddressLen  = 254
	MaxNameLen     = 100
	MaxPasswordLen = 1024
)

// Pace of the mailbox, as in the migration 0049_mail_delivery.sql: mails
// per minute and per hour (0 = no hourly limit).
const (
	DefaultPerMinute = 20
	DefaultPerHour   = 0
	MaxPerMinute     = 60
	MaxPerHour       = 3600
)

// KeySize is the length of the core key in bytes (auth.KeySize).
const KeySize = 32

const (
	passwordKeyInfo = "vereinos smtp password v1"
	passwordAAD     = "mail_settings"
)

// Field error codes, returned per field in a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalid      = "invalid"
	CodeInvalidChars = "invalid_chars"
)

// Security is how the connection to the server is encrypted. There is no
// unencrypted mode.
type Security string

const (
	// StartTLS connects in plain text and requires STARTTLS before anything
	// else is sent (usually port 587).
	StartTLS Security = "starttls"
	// TLS speaks TLS from the start (usually port 465).
	TLS Security = "tls"
)

// Valid reports whether s is StartTLS or TLS.
func (s Security) Valid() bool { return s == StartTLS || s == TLS }

// Settings are the stored settings without the password. PasswordSet is
// false if none is stored or it cannot be decrypted (core.key replaced).
type Settings struct {
	Host          string
	Port          int
	Security      Security
	Username      string
	SenderAddress string
	SenderName    string
	PasswordSet   bool
	// PerMinute and PerHour pace all mail of the core (Pacer).
	PerMinute int
	PerHour   int
	UpdatedAt time.Time
}

// Input is what Update stores. Password nil keeps the stored password; a
// string replaces it and must not be empty.
type Input struct {
	Host          string
	Port          int
	Security      Security
	Username      string
	SenderAddress string
	SenderName    string
	Password      *string
	// PerMinute and PerHour nil keep the stored values, or the defaults
	// for a new mailbox.
	PerMinute *int
	PerHour   *int
}

var (
	// ErrNotConfigured means no mailbox is set up.
	ErrNotConfigured = errors.New("mail: not configured")
	// ErrInvalidMessage means a message cannot be sent as given, e.g. a line
	// break in the subject or an invalid recipient. Nothing was sent.
	ErrInvalidMessage = errors.New("mail: invalid message")
	// ErrPasswordMissing means a user name is set but the stored password
	// cannot be used (none stored, or core.key was replaced). Nothing
	// connected; the admin enters the password again.
	ErrPasswordMissing = errors.New("mail: password missing")
)

// ValidationError lists the invalid fields with a code each. It never
// carries the rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("mail: invalid input in %d field(s)", len(e.Fields))
}

// Options configures a Service.
type Options struct {
	// Key is the core key (KeySize bytes, core.key). Required.
	Key []byte
	// Logger receives warnings; nil means slog.Default(). It never gets a
	// password or a recipient.
	Logger *slog.Logger
	// Now is the clock; nil means time.Now.
	Now func() time.Time
}

// Service reads and changes the settings and sends mail. It is safe for
// concurrent use.
type Service struct {
	st     *store.Store
	log    *audit.Log
	aead   cipher.AEAD
	logger *slog.Logger
	now    func() time.Time
	limit  *testLimiter

	// Limits of one SMTP session; tests shorten them.
	dialTimeout    time.Duration
	sessionTimeout time.Duration
	// rootCAs replaces the system roots in tests only. The certificate is
	// always verified; there is no way to turn that off.
	rootCAs *x509.CertPool
}

var _ Sender = (*Service)(nil)

// New returns a Service on st that records changes in log.
func New(st *store.Store, log *audit.Log, opts Options) (*Service, error) {
	if st == nil || log == nil {
		return nil, errors.New("mail: service needs a store and an audit log")
	}
	aead, err := deriveCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	s := &Service{st: st, log: log, aead: aead, logger: opts.Logger, now: opts.Now,
		dialTimeout: DialTimeout, sessionTimeout: SessionTimeout}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.now == nil {
		s.now = time.Now
	}
	s.limit = newTestLimiter(s.now)
	return s, nil
}

func deriveCipher(coreKey []byte) (cipher.AEAD, error) {
	if len(coreKey) != KeySize {
		return nil, fmt.Errorf("mail: core key must be %d bytes", KeySize)
	}
	k, err := hkdf.Key(sha256.New, coreKey, nil, passwordKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("mail: derive key: %w", err)
	}
	block, err := aes.NewCipher(k)
	if err != nil {
		return nil, fmt.Errorf("mail: key: %w", err)
	}
	return cipher.NewGCM(block)
}

func (s *Service) seal(password string) []byte {
	nonce := make([]byte, s.aead.NonceSize(), s.aead.NonceSize()+len(password)+s.aead.Overhead())
	_, _ = rand.Read(nonce) // never fails; crashes the program if the OS has no randomness
	return s.aead.Seal(nonce, nonce, []byte(password), []byte(passwordAAD))
}

func (s *Service) open(sealed []byte) (string, error) {
	n := s.aead.NonceSize()
	if len(sealed) < n+s.aead.Overhead() {
		return "", errors.New("sealed password too short")
	}
	p, err := s.aead.Open(nil, sealed[:n], sealed[n:], []byte(passwordAAD))
	return string(p), err
}

type queryRower interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// stored is the row with the sealed password.
type stored struct {
	Settings
	sealed []byte
}

func load(ctx context.Context, q queryRower) (stored, error) {
	var r stored
	var updated string
	err := q.QueryRowContext(ctx, `SELECT host, port, security, username, sender_address, sender_name, password_enc, per_minute, per_hour, updated_at
		FROM mail_settings WHERE id = 1`).Scan(&r.Host, &r.Port, &r.Security, &r.Username, &r.SenderAddress, &r.SenderName, &r.sealed,
		&r.PerMinute, &r.PerHour, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return stored{}, ErrNotConfigured
	}
	if err != nil {
		return stored{}, fmt.Errorf("mail: load: %w", err)
	}
	r.UpdatedAt, _ = time.Parse(time.RFC3339, updated)
	return r, nil
}

// password decrypts the stored password. ok is false if none is stored or
// it cannot be decrypted; the latter is logged without any content.
func (s *Service) password(ctx context.Context, r stored) (string, bool) {
	if r.sealed == nil {
		return "", false
	}
	p, err := s.open(r.sealed)
	if err != nil {
		s.logger.WarnContext(ctx, "mail: the SMTP password cannot be decrypted, so it counts as not set; was core.key replaced? Enter the password again under Verwaltung → Verein → E-Mail")
		return "", false
	}
	return p, true
}

// Get returns the settings without the password, or ErrNotConfigured.
func (s *Service) Get(ctx context.Context) (Settings, error) {
	r, err := load(ctx, s.st.DB())
	if err != nil {
		return Settings{}, err
	}
	_, r.PasswordSet = s.password(ctx, r)
	return r.Settings, nil
}

// Update validates in, stores it and returns what is stored. A change
// writes one audit entry ActionUpdate by by naming the changed fields
// (a new password as "password"), never their values; an update that
// changes nothing writes none.
func (s *Service) Update(ctx context.Context, by audit.Actor, in Input) (Settings, error) {
	in, err := validate(in)
	if err != nil {
		return Settings{}, err
	}
	var out Settings
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		old, err := load(ctx, tx)
		configured := err == nil
		if err != nil && !errors.Is(err, ErrNotConfigured) {
			return err
		}
		sealed := old.sealed
		passwordChanged := in.Password != nil
		switch {
		case in.Password != nil:
			sealed = s.seal(*in.Password)
		case in.Username == "":
			// Without a login the password is of no use; it is not kept.
			passwordChanged = sealed != nil
			sealed = nil
		case sealed == nil:
			return &ValidationError{Fields: map[string]string{"password": CodeRequired}}
		}
		perMinute, perHour := DefaultPerMinute, DefaultPerHour
		if configured {
			perMinute, perHour = old.PerMinute, old.PerHour
		}
		if in.PerMinute != nil {
			perMinute = *in.PerMinute
		}
		if in.PerHour != nil {
			perHour = *in.PerHour
		}
		var changed []string
		for _, f := range []struct {
			name string
			diff bool
		}{
			{"host", !configured || old.Host != in.Host},
			{"port", !configured || old.Port != in.Port},
			{"security", !configured || old.Security != in.Security},
			{"username", old.Username != in.Username},
			{"sender_address", !configured || old.SenderAddress != in.SenderAddress},
			{"sender_name", old.SenderName != in.SenderName},
			{"password", passwordChanged},
			{"per_minute", configured && old.PerMinute != perMinute},
			{"per_hour", configured && old.PerHour != perHour},
		} {
			if f.diff {
				changed = append(changed, f.name)
			}
		}
		now := s.now().UTC().Truncate(time.Second)
		out = Settings{Host: in.Host, Port: in.Port, Security: in.Security, Username: in.Username,
			SenderAddress: in.SenderAddress, SenderName: in.SenderName, PerMinute: perMinute, PerHour: perHour, UpdatedAt: now}
		if len(changed) == 0 {
			out.UpdatedAt = old.UpdatedAt
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mail_settings
			(id, host, port, security, username, sender_address, sender_name, password_enc, per_minute, per_hour, updated_at)
			VALUES (1, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (id) DO UPDATE SET host = excluded.host, port = excluded.port, security = excluded.security,
				username = excluded.username, sender_address = excluded.sender_address, sender_name = excluded.sender_name,
				password_enc = excluded.password_enc, per_minute = excluded.per_minute, per_hour = excluded.per_hour,
				updated_at = excluded.updated_at`,
			in.Host, in.Port, string(in.Security), in.Username, in.SenderAddress, in.SenderName, sealed, perMinute, perHour, now.Format(time.RFC3339)); err != nil {
			return fmt.Errorf("mail: update: %w", err)
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{
			Actor:   by,
			Action:  ActionUpdate,
			Target:  target,
			Details: map[string]string{"fields": strings.Join(changed, ",")},
		})
		return err
	})
	if err != nil {
		return Settings{}, err
	}
	// The stored password may not decrypt (core.key replaced).
	out.PasswordSet = in.Password != nil
	if !out.PasswordSet {
		if cur, err := s.Get(ctx); err == nil {
			out.PasswordSet = cur.PasswordSet
		}
	}
	return out, nil
}

var target = audit.Target{Type: "mail", ID: "mail"}

// Delete removes the settings with the password at once. Without settings
// it does nothing and writes no audit entry.
func (s *Service) Delete(ctx context.Context, by audit.Actor) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM mail_settings WHERE id = 1`)
		if err != nil {
			return fmt.Errorf("mail: delete: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionDelete, Target: target})
		return err
	})
}

// dnsName is a host name of letters, digits and hyphens per label.
var dnsName = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?(\.[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?)*$`)

func validate(in Input) (Input, error) {
	fields := map[string]string{}
	in.Host = strings.ToLower(strings.TrimSpace(in.Host))
	switch {
	case in.Host == "":
		fields["host"] = CodeRequired
	case len(in.Host) > MaxHostLen:
		fields["host"] = CodeTooLong
	case !validHost(in.Host):
		fields["host"] = CodeInvalid
	}
	if in.Port < 1 || in.Port > 65535 {
		fields["port"] = CodeInvalid
	}
	switch {
	case in.Security == "":
		fields["security"] = CodeRequired
	case !in.Security.Valid():
		fields["security"] = CodeInvalid
	}
	switch {
	case utf8.RuneCountInString(in.Username) > MaxUsernameLen:
		fields["username"] = CodeTooLong
	case !utf8.ValidString(in.Username) || strings.ContainsFunc(in.Username, unicode.IsControl):
		fields["username"] = CodeInvalidChars
	}
	in.SenderAddress = strings.TrimSpace(in.SenderAddress)
	if code := addressCode(in.SenderAddress); code != "" {
		fields["sender_address"] = code
	}
	in.SenderName = strings.TrimSpace(in.SenderName)
	switch {
	case !utf8.ValidString(in.SenderName) || strings.ContainsFunc(in.SenderName, forbiddenRune):
		fields["sender_name"] = CodeInvalidChars
	case utf8.RuneCountInString(in.SenderName) > MaxNameLen:
		fields["sender_name"] = CodeTooLong
	}
	if in.Password != nil {
		p := *in.Password
		switch {
		case p == "":
			fields["password"] = CodeRequired
		case in.Username == "":
			// A password without a login would never be sent.
			fields["password"] = CodeInvalid
		case len(p) > MaxPasswordLen:
			fields["password"] = CodeTooLong
		// NUL separates the parts of AUTH PLAIN; CR and LF end a command.
		case !utf8.ValidString(p) || strings.ContainsAny(p, "\x00\r\n"):
			fields["password"] = CodeInvalidChars
		}
	}
	if in.PerMinute != nil && (*in.PerMinute < 1 || *in.PerMinute > MaxPerMinute) {
		fields["per_minute"] = CodeInvalid
	}
	if in.PerHour != nil && (*in.PerHour < 0 || *in.PerHour > MaxPerHour) {
		fields["per_hour"] = CodeInvalid
	}
	if len(fields) > 0 {
		return Input{}, &ValidationError{Fields: fields}
	}
	return in, nil
}

func validHost(h string) bool {
	if a, err := netip.ParseAddr(h); err == nil {
		return a.Zone() == ""
	}
	return dnsName.MatchString(h)
}

// addressCode checks a plain address like "verein@example.org": no display
// name, ASCII only (no SMTPUTF8), no line breaks. "" means valid.
func addressCode(a string) string {
	switch {
	case a == "":
		return CodeRequired
	case len(a) > MaxAddressLen:
		return CodeTooLong
	case strings.ContainsAny(a, "\r\n"):
		return CodeInvalidChars
	}
	for _, r := range a {
		if r <= ' ' || r > '~' {
			return CodeInvalidChars
		}
	}
	p, err := mail.ParseAddress(a)
	if err != nil || p.Name != "" || p.Address != a || strings.Count(a, "@") != 1 {
		return CodeInvalid
	}
	domain := a[strings.IndexByte(a, '@')+1:]
	if !dnsName.MatchString(strings.ToLower(domain)) {
		return CodeInvalid
	}
	return ""
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters, as for the club name; the joiners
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
