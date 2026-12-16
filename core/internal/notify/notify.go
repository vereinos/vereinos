// Package notify keeps the notifications of the accounts
// (docs/benachrichtigungen.md): the core sends them with Service.Send,
// modules through POST /api/v1/module/notifications (NewModuleHandler),
// and every account reads its own through the session API (NewHandler),
// the bell of the top bar and the section "new" of the desk.
//
// Recipients are resolved when a notification is sent: one row per
// account that exists, is not locked and has not muted the source or the
// kind. Nothing is kept for later, so an account that gets a role later
// does not see older notifications. Logs name source, kind, reason and
// counts only, never texts, links, subjects or account IDs.
package notify

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Limits and retention (docs/datenschutz/benachrichtigungen.md).
const (
	// MaxRecipients is how many accounts one notification may reach.
	MaxRecipients = 2000
	// MaxPerAccount is how many notifications an account keeps; the
	// oldest go first.
	MaxPerAccount = 500
	// Retention is how long a notification is kept, read or not.
	Retention = 90 * 24 * time.Hour
	// KeyTTL is how long an idempotency key counts.
	KeyTTL = 7 * 24 * time.Hour
	// MaxKeyLen is the length limit of an idempotency key.
	MaxKeyLen = 128
)

type Importance string

const (
	Low    Importance = "low"
	Normal Importance = "normal"
	High   Importance = "high"
)

// Recipient names exactly one of an account, a member (its account) or a
// role (all accounts holding it).
type Recipient struct {
	AccountID string
	MemberID  string
	Role      string
}

// Notification is what Send stores for every recipient.
type Notification struct {
	To Recipient
	// Source is "core.<name>" or a module ID.
	Source string
	// Kind matches ^[a-z0-9][a-z0-9.-]{0,63}$.
	Kind string
	// Importance is low, normal or high; "" means normal.
	Importance Importance
	// Title by language, required, at most 120 characters each.
	Title map[string]string
	// Text by language, optional, at most 300 characters each.
	Text map[string]string
	// URL is optional: a core path or an absolute http(s) URL (the rules of
	// desk.Item); for a module only its own address.
	URL string
	// Key makes sending idempotent: the same source, key and recipient
	// within KeyTTL stores nothing. 1–128 printable ASCII characters, no
	// personal data.
	Key string
}

var (
	// ErrTooManyRecipients means the recipient resolves to more than
	// MaxRecipients accounts; nothing was stored.
	ErrTooManyRecipients = errors.New("notify: too many recipients")
	// ErrNotFound means the account has no notification with that ID.
	ErrNotFound = errors.New("notify: not found")
)

// ValidationError lists the invalid fields of a notification or a request
// with a reason each ("required", "invalid", "unknown", …).
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return "notify: invalid " + strings.Join(keys, ", ")
}

// Rights tells whether an account holds a right and whether it is a
// guest (roles.Service).
type Rights interface {
	access.ModuleViewer
}

// Options configures New.
type Options struct {
	Store  *store.Store
	Rights Rights
	// Modules returns the manifests of the registered modules: the senders
	// the settings page offers and the names in the list.
	Modules func(ctx context.Context) ([]*manifest.Manifest, error)
	// ModuleURLs returns the addresses of the module surfaces by module
	// ID (ingress.ModuleURL), read at every call; a module may link only
	// there or to the core. A value that is no absolute http(s) URL is
	// left out; nil means none.
	ModuleURLs func() map[string]string
	// Push, if set, gets every stored notification for the devices of its
	// account (package push).
	Push Push
	// Now replaces time.Now; tests move the clock.
	Now    func() time.Time
	Logger *slog.Logger
}

// Push hands stored notifications on as web push.
type Push interface {
	// Enqueue queues the notification seq of accountID in tx, the
	// transaction that stored it; importance is low, normal or high.
	Enqueue(ctx context.Context, tx *sql.Tx, accountID string, seq int64, importance string) error
	// Wake starts sending after the transaction committed; it never blocks.
	Wake()
}

// Service stores, lists and purges notifications. It is safe for
// concurrent use.
type Service struct {
	st         *store.Store
	db         *sql.DB
	rights     Rights
	modules    func(ctx context.Context) ([]*manifest.Manifest, error)
	moduleURLs func() map[string]string
	push       Push
	now        func() time.Time
	log        *slog.Logger
}

// New builds the service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Rights == nil {
		return nil, errors.New("notify: store and rights are required")
	}
	s := &Service{st: opts.Store, db: opts.Store.DB(), rights: opts.Rights, modules: opts.Modules, push: opts.Push, now: opts.Now, log: opts.Logger,
		moduleURLs: opts.ModuleURLs}
	if s.moduleURLs == nil {
		s.moduleURLs = func() map[string]string { return nil }
	}
	if s.modules == nil {
		s.modules = func(context.Context) ([]*manifest.Manifest, error) { return nil, nil }
	}
	if s.now == nil {
		s.now = time.Now
	}
	if s.log == nil {
		s.log = slog.Default()
	}
	return s, nil
}

// sourcePattern: "core.<name>" or a module ID (as the keys of the desk).
var sourcePattern = regexp.MustCompile(`^(core\.[a-z][a-z0-9-]{0,31}|[a-z][a-z0-9-]{1,31})$`)

func isCore(source string) bool { return strings.HasPrefix(source, "core.") }

// Send stores n for every account its recipient resolves to now. A member
// without an account, a locked account, an unknown role and an account
// that muted the source or kind get nothing, without an error. It returns
// a *ValidationError for an invalid n and ErrTooManyRecipients.
func (s *Service) Send(ctx context.Context, n Notification) error {
	fields := s.check(&n, nil)
	set := 0
	for _, v := range []string{n.To.AccountID, n.To.MemberID, n.To.Role} {
		if v != "" {
			set++
		}
	}
	if set != 1 {
		fields["to"] = "invalid"
	}
	if len(fields) > 0 {
		s.log.WarnContext(ctx, "notify: notification refused", "source", logSafe(n.Source), "reason", "invalid", "fields", len(fields))
		return &ValidationError{Fields: fields}
	}
	accounts, err := s.resolve(ctx, n.To)
	if err != nil {
		return err
	}
	return s.deliver(ctx, n, StoredKey(n.Key, n.To), accounts)
}

// StoredKey is what notification_keys holds for the key of a notification
// the core sends to r (recipientKey).
func StoredKey(key string, r Recipient) string {
	switch {
	case r.AccountID != "":
		return recipientKey(key, "account", r.AccountID)
	case r.MemberID != "":
		return recipientKey(key, "member", r.MemberID)
	default:
		return recipientKey(key, "role", r.Role)
	}
}

// recipientKey is what notification_keys holds for the key of a sender
// and one recipient (kind "account", "member", "subject" or "role" and its
// value): hex SHA-256 over all three, separated by NUL, which a valid key
// never holds. So a key counts per recipient, and whether one call reached
// anybody tells nothing about another recipient; the table holds neither
// the key nor the recipient in clear text.
func recipientKey(key, kind, value string) string {
	sum := sha256.Sum256([]byte(key + "\x00" + kind + "\x00" + value))
	return hex.EncodeToString(sum[:])
}

// logSafe returns v if it is a valid source or kind, so a log line never
// carries what a caller made up.
func logSafe(v string) string {
	if sourcePattern.MatchString(v) || manifest.KindPattern.MatchString(v) {
		return v
	}
	return "invalid"
}

// check validates n and fills in defaults; m is the manifest of the
// sending module, or nil for the core. It returns the invalid fields.
func (s *Service) check(n *Notification, m *manifest.Manifest) map[string]string {
	fields := map[string]string{}
	if !sourcePattern.MatchString(n.Source) {
		fields["source"] = "invalid"
	}
	switch {
	case n.Kind == "":
		fields["kind"] = "required"
	case !manifest.KindPattern.MatchString(n.Kind):
		fields["kind"] = "invalid"
	case m != nil && !m.HasNotificationKind(n.Kind):
		fields["kind"] = "unknown"
	}
	if n.Importance == "" {
		n.Importance = Normal
	}
	if !slices.Contains([]Importance{Low, Normal, High}, n.Importance) {
		fields["importance"] = "invalid"
	}
	switch {
	case len(n.Title) == 0:
		fields["title"] = "required"
	case !desk.ValidText(desk.Text{ByLang: n.Title}, desk.MaxTitleLen):
		fields["title"] = "invalid"
	}
	if len(n.Text) == 0 {
		n.Text = nil
	} else if !desk.ValidText(desk.Text{ByLang: n.Text}, desk.MaxTextLen) {
		fields["text"] = "invalid"
	}
	if n.URL != "" && !s.validURL(n.Source, n.URL) {
		fields["url"] = "invalid"
	}
	switch {
	case n.Key == "":
		fields["key"] = "required"
	case !validKey(n.Key):
		fields["key"] = "invalid"
	}
	return fields
}

// validURL applies the rules of desk.Item; a module may in addition link
// only to a core path or to its own address.
func (s *Service) validURL(source, raw string) bool {
	if !desk.ValidURL(raw) {
		return false
	}
	if isCore(source) || strings.HasPrefix(raw, "/") {
		return true
	}
	own, ok := origin(s.moduleURLs()[source])
	if !ok {
		return false
	}
	o, ok := origin(raw)
	return ok && o == own
}

// origin returns scheme://host[:port] of an absolute http(s) URL,
// lowercased, without a trailing dot and without the default port.
func origin(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	if strings.Contains(host, ":") {
		host = "[" + host + "]"
	}
	if port != "" {
		host += ":" + port
	}
	return scheme + "://" + host, true
}

func validKey(k string) bool {
	if len(k) > MaxKeyLen {
		return false
	}
	for i := 0; i < len(k); i++ {
		if k[i] < 0x20 || k[i] > 0x7e {
			return false
		}
	}
	return true
}

// resolve returns the active accounts of r, without duplicates.
func (s *Service) resolve(ctx context.Context, r Recipient) ([]string, error) {
	switch {
	case r.AccountID != "":
		return s.accounts(ctx, `SELECT id FROM accounts WHERE id = ? AND disabled_at IS NULL`, r.AccountID)
	case r.MemberID != "":
		return s.accounts(ctx, `SELECT id FROM accounts WHERE member_id = ? AND disabled_at IS NULL`, r.MemberID)
	default:
		return s.roleAccounts(ctx, r.Role)
	}
}

func (s *Service) roleAccounts(ctx context.Context, role string) ([]string, error) {
	return s.accounts(ctx, `SELECT a.id FROM accounts a JOIN role_assignments r ON r.principal_id = a.id
		WHERE r.role_id = ? AND a.disabled_at IS NULL ORDER BY a.id`, role)
}

func (s *Service) activeAccounts(ctx context.Context) ([]string, error) {
	return s.accounts(ctx, `SELECT id FROM accounts WHERE disabled_at IS NULL ORDER BY id`)
}

func (s *Service) accounts(ctx context.Context, query string, args ...any) ([]string, error) {
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("notify: recipients: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("notify: recipients: %w", err)
		}
		out = append(out, id)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notify: recipients: %w", err)
	}
	return out, nil
}

// visible reports whether accountID may see module m
// (access.ModuleVisible).
func (s *Service) visible(ctx context.Context, accountID string, m *manifest.Manifest) (bool, error) {
	// No GuestRights on purpose: guests have no desk, calendar or bell
	// (docs/konzept-gastkonten.md, section 5), so a guest sees no module
	// here.
	ok, err := access.ModuleVisible(ctx, s.rights, accountID, access.Module{ID: m.ID, Rights: m.Provides.Rights})
	if err != nil {
		return false, fmt.Errorf("notify: rights: %w", err)
	}
	return ok, nil
}

// deliver stores the valid notification n for accounts in one
// transaction: nothing if source and key, the recipientKey of n.Key and
// its recipient, were used within KeyTTL, nothing
// at all if there are too many accounts, otherwise one row per active
// account that has not muted it, each handed to Push in the same
// transaction, and the oldest rows beyond MaxPerAccount go. The key is
// remembered only if at least one row was stored.
func (s *Service) deliver(ctx context.Context, n Notification, key string, accounts []string) error {
	accounts = slices.Compact(slices.Sorted(slices.Values(accounts)))
	if len(accounts) > MaxRecipients {
		s.log.WarnContext(ctx, "notify: notification refused", "source", n.Source, "kind", n.Kind, "reason", "too_many_recipients", "count", len(accounts))
		return ErrTooManyRecipients
	}
	title, err := json.Marshal(n.Title)
	if err != nil {
		return fmt.Errorf("notify: encode title: %w", err)
	}
	var text sql.NullString
	if n.Text != nil {
		b, err := json.Marshal(n.Text)
		if err != nil {
			return fmt.Errorf("notify: encode text: %w", err)
		}
		text = sql.NullString{String: string(b), Valid: true}
	}
	now := s.now()
	ts := formatTime(now)
	duplicate := false
	stored := 0
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO notification_keys (source, key, created_at) VALUES (?, ?, ?)
			ON CONFLICT (source, key) DO UPDATE SET created_at = excluded.created_at
			WHERE notification_keys.created_at <= ?`, n.Source, key, ts, formatTime(now.Add(-KeyTTL)))
		if err != nil {
			return err
		}
		if k, err := res.RowsAffected(); err != nil {
			return err
		} else if k == 0 {
			duplicate = true
			return nil
		}
		for _, acc := range accounts {
			res, err := tx.ExecContext(ctx, `INSERT INTO notifications (id, account_id, source, kind, importance, title, text, url, created_at)
				SELECT ?, a.id, ?, ?, ?, ?, ?, ?, ? FROM accounts a
				WHERE a.id = ? AND a.disabled_at IS NULL AND NOT EXISTS (
					SELECT 1 FROM notification_mutes m WHERE m.account_id = a.id AND m.source = ? AND m.kind IN ('*', ?))`,
				newID(), n.Source, n.Kind, string(n.Importance), string(title), text, n.URL, ts, acc, n.Source, n.Kind)
			if err != nil {
				return err
			}
			if k, err := res.RowsAffected(); err != nil {
				return err
			} else if k == 0 {
				continue
			}
			stored++
			if s.push != nil {
				seq, err := res.LastInsertId()
				if err != nil {
					return err
				}
				if err := s.push.Enqueue(ctx, tx, acc, seq, string(n.Importance)); err != nil {
					return err
				}
			}
			if _, err := tx.ExecContext(ctx, `DELETE FROM notifications WHERE account_id = ? AND seq <= (
				SELECT seq FROM notifications WHERE account_id = ? ORDER BY seq DESC LIMIT 1 OFFSET ?)`, acc, acc, MaxPerAccount); err != nil {
				return err
			}
		}
		if stored == 0 {
			// Nobody reached (unknown, invisible, locked or muted): do not
			// remember the key, so a module cannot fill notification_keys
			// with calls that store nothing, and a later call with the same
			// key may deliver once there are recipients. The caller's
			// answer stays the same.
			if _, err := tx.ExecContext(ctx, `DELETE FROM notification_keys WHERE source = ? AND key = ?`, n.Source, key); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("notify: send: %w", err)
	}
	if duplicate {
		s.log.DebugContext(ctx, "notify: key used already", "source", n.Source, "kind", n.Kind)
		return nil
	}
	if s.push != nil && stored > 0 {
		s.push.Wake()
	}
	s.log.DebugContext(ctx, "notify: sent", "source", n.Source, "kind", n.Kind, "count", stored)
	return nil
}

// Purge deletes notifications older than Retention, idempotency keys older
// than KeyTTL and the oldest notifications of an account beyond
// MaxPerAccount. It returns how many rows went.
func (s *Service) Purge(ctx context.Context) (int, error) {
	now := s.now()
	var total int64
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`DELETE FROM notifications WHERE created_at < ?`, []any{formatTime(now.Add(-Retention))}},
		{`DELETE FROM notification_keys WHERE created_at <= ?`, []any{formatTime(now.Add(-KeyTTL))}},
		{`DELETE FROM notifications WHERE seq IN (SELECT seq FROM (
			SELECT seq, row_number() OVER (PARTITION BY account_id ORDER BY seq DESC) AS n FROM notifications) WHERE n > ?)`, []any{MaxPerAccount}},
	} {
		res, err := s.db.ExecContext(ctx, q.sql, q.args...)
		if err != nil {
			return int(total), fmt.Errorf("notify: purge: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return int(total), nil
}

// newID returns a random UUIDv4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	h := hex.EncodeToString(b[:])
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

func parseTime(s string) (time.Time, error) { return time.Parse(time.RFC3339, s) }
