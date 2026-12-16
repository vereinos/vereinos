// Package modmail sends mail of modules (core.mail.send, sdk/mail.md): a
// module names a member by its pseudonym, the core looks up the address
// only when it sends the mail, through the mailbox of the club at its pace
// (mail.Pacer), and tries temporary failures again (mail.Backoff). A
// module never sees an address; it learns only the status of its own
// messages. Subject and text stay only while a message is queued, the
// status row 90 days (docs/datenschutz/modulmail.md). Rundmail objections
// do not apply: these are single notices about a contract or the
// membership. The package imports no module and logs neither address,
// subject, text, pseudonym nor key.
package modmail

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/core/internal/store"
)

// ActionSend records the result of a module mail: module, member and
// status, never address, subject or text.
const ActionSend = "mail.module_send"

// Limits of a message and of a module.
const (
	MaxSubjectLen = 200
	MaxTextLen    = 20_000
	MaxKeyLen     = 128
	// MaxOpen messages of one module may wait at a time.
	MaxOpen = 2_000
	// MaxPerDay messages one module may queue within 24 hours.
	MaxPerDay = 5_000
	// Retention is how long the status of a message is kept; within it
	// the same key gives the same message.
	Retention = 90 * 24 * time.Hour
)

// Status of a message.
const (
	StatusQueued    = "queued"
	StatusSent      = "sent"
	StatusFailed    = "failed"
	StatusNoAddress = "no_address"
)

// CodeModuleRemoved is the code of a message whose module was removed, or
// lost core.mail.send, before the message went out.
const CodeModuleRemoved = "module_removed"

// The limits a RateLimitError names.
const (
	LimitOpen   = "open"
	LimitPerDay = "per_day"
)

var (
	// ErrNotFound is an unknown message or one of another module.
	ErrNotFound = errors.New("modmail: not found")
	// ErrUnknownMember means the pseudonym names no member of the register.
	ErrUnknownMember = errors.New("modmail: unknown member")
)

// RateLimitError names the limit a module reached.
type RateLimitError struct {
	Limit string
}

func (e *RateLimitError) Error() string { return "modmail: rate limited: " + e.Limit }

// Addresses reads the address stored with a member: "" if there is none or
// the field is turned off (members.Service.EmailOf).
type Addresses interface {
	EmailOf(ctx context.Context, memberID string) (string, error)
}

// Pseudonyms computes the pseudonym of a member at a module
// (oidc.Provider.MemberPseudonym).
type Pseudonyms interface {
	MemberPseudonym(moduleID, memberID string) string
}

// Options configures a Service.
type Options struct {
	Store      *store.Store
	Log        *audit.Log
	Pseudonyms Pseudonyms
	Addresses  Addresses
	Mailbox    mail.Sender
	// Pacer is the pace of the mailbox, shared with the club mail; nil
	// means one of its own at the default pace.
	Pacer *mail.Pacer
	// ClubName returns the name of the club, "" while it has none.
	ClubName func(ctx context.Context) (string, error)
	// ModuleName returns the name of a module in lang for the footer;
	// nil or "" means its ID.
	ModuleName func(ctx context.Context, moduleID, lang string) string
	// MaySend reports whether a module is still installed with the right
	// core.mail.send; the worker asks it before every mail.
	MaySend func(ctx context.Context, moduleID string) (bool, error)
	// Manifests returns the stored manifests of the registered modules;
	// the access report names the kinds of mail with them. Nil names
	// every kind by its key.
	Manifests func(ctx context.Context) ([]*manifest.Manifest, error)
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Sleep waits d or until ctx ends; nil means a timer.
	Sleep func(ctx context.Context, d time.Duration) error
	// Logger gets failures with codes only; nil means slog.Default().
	Logger *slog.Logger
}

// Service queues, sends and reports module mail. It is safe for
// concurrent use.
type Service struct {
	st         *store.Store
	log        *audit.Log
	pseudonyms Pseudonyms
	addresses  Addresses
	mailbox    mail.Sender
	pacer      *mail.Pacer
	clubName   func(ctx context.Context) (string, error)
	moduleName func(ctx context.Context, moduleID, lang string) string
	maySend    func(ctx context.Context, moduleID string) (bool, error)
	manifests  func(ctx context.Context) ([]*manifest.Manifest, error)
	now        func() time.Time
	sleep      func(ctx context.Context, d time.Duration) error
	logger     *slog.Logger
	kick       chan struct{}
	// run serialises the steps of the worker.
	run sync.Mutex
}

// New returns a Service.
func New(opts Options) (*Service, error) {
	if opts.Store == nil || opts.Log == nil || opts.Pseudonyms == nil || opts.Addresses == nil || opts.Mailbox == nil || opts.ClubName == nil || opts.MaySend == nil {
		return nil, errors.New("modmail: needs a store, an audit log, pseudonyms, addresses, a mailbox, the club name and the rights of modules")
	}
	s := &Service{st: opts.Store, log: opts.Log, pseudonyms: opts.Pseudonyms, addresses: opts.Addresses, mailbox: opts.Mailbox,
		pacer: opts.Pacer, clubName: opts.ClubName, moduleName: opts.ModuleName, maySend: opts.MaySend, manifests: opts.Manifests, now: opts.Now, sleep: opts.Sleep,
		logger: opts.Logger, kick: make(chan struct{}, 1)}
	if s.now == nil {
		s.now = time.Now
	}
	if s.sleep == nil {
		s.sleep = sleepTimer
	}
	if s.logger == nil {
		s.logger = slog.Default()
	}
	if s.pacer == nil {
		s.pacer = mail.NewPacer(nil, s.now)
	}
	return s, nil
}

func sleepTimer(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

func (s *Service) stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// Message is what a module sends: to a member by pseudonym, subject and
// text in "de" and/or "en", a key that makes sending idempotent and the
// kind of mail, one of provides.mail of the module or "" for none.
type Message struct {
	Member  string
	Subject map[string]string
	Text    map[string]string
	Key     string
	Kind    string
}

// ValidationError lists invalid fields with a code each, never the values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("modmail: invalid input in %d field(s)", len(e.Fields))
}

// Validate checks m: a pseudonym, subject and text in the same languages
// (de, en), a subject of one line of at most MaxSubjectLen characters, a
// plain text of at most MaxTextLen characters, a key of printable ASCII,
// and a kind of manifest.KindPattern if there is one. Whether the module
// declared the kind is up to the caller, which has the manifest.
func Validate(m Message) error {
	fields := map[string]string{}
	if !validPseudonym(m.Member) {
		fields["to"] = "invalid"
	}
	if code := byLang(m.Subject, MaxSubjectLen, forbiddenSubjectRune); code != "" {
		fields["subject"] = code
	}
	if code := byLang(m.Text, MaxTextLen, forbiddenTextRune); code != "" {
		fields["text"] = code
	}
	if fields["subject"] == "" && fields["text"] == "" && !sameLangs(m.Subject, m.Text) {
		fields["text"] = "invalid"
	}
	switch {
	case m.Key == "":
		fields["key"] = "required"
	case !validKey(m.Key):
		fields["key"] = "invalid"
	}
	if m.Kind != "" && !manifest.KindPattern.MatchString(m.Kind) {
		fields["kind"] = "invalid"
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func validPseudonym(p string) bool {
	if len(p) != 43 {
		return false
	}
	for _, r := range p {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func byLang(texts map[string]string, maxLen int, forbidden func(rune) bool) string {
	if len(texts) == 0 {
		return "required"
	}
	for lang, t := range texts {
		switch {
		case lang != "de" && lang != "en":
			return "invalid"
		case strings.TrimSpace(t) == "":
			return "required"
		case !utf8.ValidString(t) || strings.ContainsFunc(t, forbidden):
			return "invalid_chars"
		case utf8.RuneCountInString(t) > maxLen:
			return "too_long"
		}
	}
	return ""
}

func sameLangs(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k := range a {
		if _, ok := b[k]; !ok {
			return false
		}
	}
	return true
}

// forbiddenSubjectRune rejects control characters (line breaks among
// them), line and paragraph separators and invisible format characters;
// the joiners U+200C and U+200D stay allowed.
func forbiddenSubjectRune(r rune) bool {
	switch {
	case r == '‌', r == '‍':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

// forbiddenTextRune is forbiddenSubjectRune with line breaks and tabs
// allowed.
func forbiddenTextRune(r rune) bool {
	if r == '\n' || r == '\r' || r == '\t' {
		return false
	}
	return forbiddenSubjectRune(r)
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

// Queue validates m from module and queues it, or returns the ID of the
// message with the same key from within Retention without storing
// anything. It returns ErrUnknownMember for a pseudonym of no member and
// a *RateLimitError above the limits of the module.
func (s *Service) Queue(ctx context.Context, module string, m Message) (string, error) {
	if err := Validate(m); err != nil {
		return "", err
	}
	member, err := s.memberOf(ctx, module, m.Member)
	if err != nil {
		return "", err
	}
	lang, err := s.language(ctx, member, m.Subject)
	if err != nil {
		return "", err
	}
	now := s.now()
	id := newID()
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		var existing, created string
		err := tx.QueryRowContext(ctx, `SELECT id, created_at FROM mail_module_messages WHERE module_id = ? AND key = ?`, module, m.Key).Scan(&existing, &created)
		switch {
		case err == nil && created > s.stamp(now.Add(-Retention)):
			id = existing
			return nil
		case err == nil:
			// Past the retention the key is free again; the purge has not
			// come by yet.
			if _, err := tx.ExecContext(ctx, `DELETE FROM mail_module_messages WHERE id = ?`, existing); err != nil {
				return err
			}
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		var open, day int
		if err := tx.QueryRowContext(ctx, `SELECT
				(SELECT COUNT(*) FROM mail_module_messages WHERE module_id = ?1 AND status = 'queued'),
				(SELECT COUNT(*) FROM mail_module_messages WHERE module_id = ?1 AND created_at > ?2)`,
			module, s.stamp(now.Add(-24*time.Hour))).Scan(&open, &day); err != nil {
			return err
		}
		switch {
		case open >= MaxOpen:
			return &RateLimitError{Limit: LimitOpen}
		case day >= MaxPerDay:
			return &RateLimitError{Limit: LimitPerDay}
		}
		var kind any
		if m.Kind != "" {
			kind = m.Kind
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO mail_module_messages (id, module_id, member_id, key, lang, subject, text, status, created_at, kind)
			VALUES (?, ?, ?, ?, ?, ?, ?, 'queued', ?, ?)`, id, module, member, m.Key, lang, m.Subject[lang], m.Text[lang], s.stamp(now), kind)
		return err
	})
	var rerr *RateLimitError
	if errors.As(err, &rerr) {
		return "", err
	}
	if err != nil {
		return "", fmt.Errorf("modmail: queue: %w", err)
	}
	s.Kick()
	return id, nil
}

// memberOf returns the member whose pseudonym at module is pseudonym. It
// compares every member, so the time says nothing about where it is.
func (s *Service) memberOf(ctx context.Context, module, pseudonym string) (string, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT id FROM members`)
	if err != nil {
		return "", fmt.Errorf("modmail: members: %w", err)
	}
	defer rows.Close()
	found := ""
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return "", fmt.Errorf("modmail: members: %w", err)
		}
		if s.pseudonyms.MemberPseudonym(module, id) == pseudonym && found == "" {
			found = id
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("modmail: members: %w", err)
	}
	if found == "" {
		return "", ErrUnknownMember
	}
	return found, nil
}

// language is the language of the member's account if the message has
// it, else German, else the one there is.
func (s *Service) language(ctx context.Context, member string, texts map[string]string) (string, error) {
	var lang sql.NullString
	err := s.st.DB().QueryRowContext(ctx, `SELECT language FROM accounts WHERE member_id = ? AND language IS NOT NULL LIMIT 1`, member).Scan(&lang)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", fmt.Errorf("modmail: language: %w", err)
	}
	base, _, _ := strings.Cut(lang.String, "-")
	for _, l := range []string{base, "de", "en"} {
		if _, ok := texts[l]; ok {
			return l, nil
		}
	}
	return "", errors.New("modmail: message without language")
}

// Status is what a module learns of its message: the status and, for a
// failure, its code.
type Status struct {
	Status string
	Code   string
}

// StatusOf returns the status of message id of module, or ErrNotFound for
// an unknown one or one of another module.
func (s *Service) StatusOf(ctx context.Context, module, id string) (Status, error) {
	var st Status
	err := s.st.DB().QueryRowContext(ctx, `SELECT status, code FROM mail_module_messages WHERE id = ? AND module_id = ?`, id, module).Scan(&st.Status, &st.Code)
	if errors.Is(err, sql.ErrNoRows) {
		return Status{}, ErrNotFound
	}
	if err != nil {
		return Status{}, fmt.Errorf("modmail: status: %w", err)
	}
	return st, nil
}

// Purge deletes messages created more than Retention ago.
func (s *Service) Purge(ctx context.Context) (int, error) {
	res, err := s.st.DB().ExecContext(ctx, `DELETE FROM mail_module_messages WHERE created_at < ?`, s.stamp(s.now().Add(-Retention)))
	if err != nil {
		return 0, fmt.Errorf("modmail: purge: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Export is one message of a member for the access report: module, kind
// and its name, time and status, never the content.
type Export struct {
	Module string `json:"module"`
	// Kind is the kind the module named, nil for none.
	Kind *string `json:"kind"`
	// KindName is the name of the kind in the manifest of the module, its
	// key if the manifest no longer lists it, or NoKindName.
	KindName   records.Text `json:"kind_name"`
	CreatedAt  time.Time    `json:"created_at"`
	Status     string       `json:"status"`
	FinishedAt *time.Time   `json:"finished_at"`
}

// NoKindName names a message for which the module named no kind.
var NoKindName = records.Text{
	De: "Mitteilung des Moduls ohne angemeldete Art",
	En: "Notice of the module without a declared kind",
}

// ExportOf returns the messages of member, oldest first.
func (s *Service) ExportOf(ctx context.Context, member string) ([]Export, error) {
	byID := map[string]*manifest.Manifest{}
	if s.manifests != nil {
		ms, err := s.manifests(ctx)
		if err != nil {
			return nil, fmt.Errorf("modmail: export: %w", err)
		}
		for _, m := range ms {
			byID[m.ID] = m
		}
	}
	rows, err := s.st.DB().QueryContext(ctx, `SELECT module_id, kind, created_at, status, COALESCE(finished_at, '') FROM mail_module_messages
		WHERE member_id = ? ORDER BY created_at, id`, member)
	if err != nil {
		return nil, fmt.Errorf("modmail: export: %w", err)
	}
	defer rows.Close()
	out := []Export{}
	for rows.Next() {
		var e Export
		var created, finished string
		var kind sql.NullString
		if err := rows.Scan(&e.Module, &kind, &created, &e.Status, &finished); err != nil {
			return nil, fmt.Errorf("modmail: export: %w", err)
		}
		e.KindName = NoKindName
		if kind.Valid {
			e.Kind = &kind.String
			m := byID[e.Module]
			e.KindName = records.Text{De: m.MailKindName(kind.String, "de"), En: m.MailKindName(kind.String, "en")}
		}
		e.CreatedAt, _ = time.Parse(time.RFC3339, created)
		if finished != "" {
			t, _ := time.Parse(time.RFC3339, finished)
			e.FinishedAt = &t
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func newID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// Compose returns the mail of a module in lang: subject and text as the
// module wrote them, then the footer that names module and club. It has
// no unsubscribe link.
func Compose(lang, module, club, subject, text string) mail.Message {
	vars := map[string]string{"module": oneLine(module), "club": oneLine(club)}
	footer := "mail.module.footer"
	if vars["club"] == "" {
		footer = "mail.module.footerNoClub"
	}
	body := strings.TrimRight(strings.ReplaceAll(text, "\r\n", "\n"), "\n") + "\n\n-- \n" + i18n.T(lang, footer, vars) + "\n"
	return mail.Message{Subject: subject, Text: body}
}

// oneLine replaces control, line separator and invisible format characters
// by spaces and folds runs of white space.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf) {
			return ' '
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
