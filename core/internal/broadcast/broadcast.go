// Package broadcast sends club mail ("Rundmail") to the members of a
// department with its sub-departments or of a group, one mail per member
// through the mailbox of the club (docs/e-mail.md, "Rundmail"). It reads
// each address from the member only when it sends that mail, honours
// objections (Art. 21 GDPR) set through the link in every mail or by the
// member itself, keeps subject and text only while a run is open and keeps
// runs with their counters for a year. A mandatory notice under the
// statutes goes to every member of its target, objection or not: to any
// target with core.mail.broadcast club-wide, else only to a department
// that core.mail.broadcast and core.mail.mandatory both cover.
// Temporary failures are tried again later (mail.Backoff), at the pace of
// the mailbox (mail.Pacer). It never logs or audits an address, a subject,
// a text or a token.
package broadcast

import (
	"cmp"
	"context"
	"crypto/hkdf"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Audit actions.
const (
	ActionBroadcast = "mail.broadcast"
	ActionDone      = "mail.broadcast_done"
	ActionCancel    = "mail.broadcast_cancel"
	ActionPause     = "mail.broadcast_pause"
	ActionResume    = "mail.broadcast_resume"
	ActionObjection = "mail.objection"
	// ActionObjectionWithdrawn: the member took its objection back.
	ActionObjectionWithdrawn = "mail.objection_withdrawn"
)

// Limits of a run.
const (
	MaxSubjectLen = 200
	// MaxBasisLen is the longest basis of a mandatory notice ("§ 9
	// Abteilungsordnung").
	MaxBasisLen   = 120
	MaxTextLen    = 20_000
	MaxRecipients = 2_000
	// MaxPerDay runs one account may create within 24 hours.
	MaxPerDay = 5
	// MaxQueued runs may wait for the worker at a time, of all accounts.
	MaxQueued = 3
	// MaxFailuresInRow final failures in a row end a run as aborted;
	// temporary ones are tried again and do not count.
	MaxFailuresInRow = 5
	// Retention is how long a run with its counters is kept.
	Retention = 365 * 24 * time.Hour
	// MaxPause is how long a run may stay paused; then the daily purge
	// cancels it and deletes its content.
	MaxPause = 30 * 24 * time.Hour
)

// Kinds of a target.
const (
	TargetDepartment = "department"
	TargetGroup      = "group"
	// TargetClub is every active member, for a mandatory notice only.
	TargetClub = "club"
)

// Status of a run.
const (
	StatusQueued    = "queued"
	StatusSending   = "sending"
	StatusDone      = "done"
	StatusCancelled = "cancelled"
	StatusAborted   = "aborted"
)

// Sources of an objection.
const (
	SourceLink  = "link"
	SourceAdmin = "admin"
	// SourceSelf: the member through its own account; it alone withdraws.
	SourceSelf = "self"
)

// Field error codes of a ValidationError.
const (
	CodeRequired     = "required"
	CodeTooLong      = "too_long"
	CodeInvalid      = "invalid"
	CodeInvalidChars = "invalid_chars"
)

var (
	// ErrNotAdminSource means an objection the member set itself (link or
	// self), which the club cannot withdraw (HTTP 409).
	ErrNotAdminSource = errors.New("broadcast: objection not recorded by the club")
	// ErrNotFound is an unknown target or run, or one outside the scope of
	// the caller (HTTP 404).
	ErrNotFound = errors.New("broadcast: not found")
	// ErrRateLimited means a limit of runs or recipients is reached
	// (HTTP 429).
	ErrRateLimited = errors.New("broadcast: rate limited")
	// ErrNoRecipients means nobody of the target would get the mail
	// (HTTP 409).
	ErrNoRecipients = errors.New("broadcast: no recipients")
	// ErrFinished means the run has already ended (HTTP 409).
	ErrFinished = errors.New("broadcast: run has ended")
	// ErrMandatoryScoped means a mandatory notice the caller may not send:
	// core.mail.broadcast is not club-wide, and the target is no department
	// that core.mail.broadcast and core.mail.mandatory both cover (HTTP 403).
	ErrMandatoryScoped = errors.New("broadcast: a mandatory notice to this target is not allowed")
	// ErrNoMember means the account is linked to no member (HTTP 404).
	ErrNoMember = errors.New("broadcast: account without member")
)

// ValidationError lists invalid fields with a code each, never the values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("broadcast: invalid input in %d field(s)", len(e.Fields))
}

// The limits a RateLimitError names.
const (
	LimitRecipients = "recipients"
	LimitPerDay     = "per_day"
	LimitQueued     = "queued"
)

// RateLimitError names the limit that was reached and its value; it is
// ErrRateLimited.
type RateLimitError struct {
	Limit string
	Max   int
}

func (e *RateLimitError) Error() string { return "broadcast: rate limited: " + e.Limit }

func (e *RateLimitError) Is(target error) bool { return target == ErrRateLimited }

// Addresses reads the address stored with a member: "" if there is none or
// the field is turned off (members.Service.EmailOf).
type Addresses interface {
	EmailOf(ctx context.Context, memberID string) (string, error)
}

// Mailbox is the mailbox of the club (mail.Service).
type Mailbox interface {
	Get(ctx context.Context) (mail.Settings, error)
	mail.Sender
}

// Options configures a Service.
type Options struct {
	Addresses Addresses
	Mailbox   Mailbox
	// ClubName returns the name of the club, "" while it has none.
	ClubName func(ctx context.Context) (string, error)
	// Key is the core key (mail.KeySize bytes); the key of the
	// unsubscribe links is derived from it.
	Key []byte
	// PublicURL is public_url of the core, for the unsubscribe links.
	PublicURL string
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Sleep waits d or until ctx ends; nil means a timer. Tests advance
	// their clock with it.
	Sleep func(ctx context.Context, d time.Duration) error
	// Pacer is the pace of the mailbox, shared with every other sender of
	// the core; nil means one of its own at the default pace.
	Pacer *mail.Pacer
	// Logger gets failures with codes only; nil means slog.Default().
	Logger *slog.Logger
}

// Service creates, lists and cancels runs, sends them (Run) and records
// objections. It is safe for concurrent use.
type Service struct {
	st        *store.Store
	log       *audit.Log
	addresses Addresses
	mailbox   Mailbox
	clubName  func(ctx context.Context) (string, error)
	tokenKey  []byte
	publicURL string
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration) error
	logger    *slog.Logger
	kick      chan struct{}
	pacer     *mail.Pacer

	// run serialises the steps of the worker; the fields below belong to it.
	run      sync.Mutex
	failsRow map[string]int
	names    map[string]string
}

const tokenKeyInfo = "vereinos mail unsubscribe v1"

// New returns a Service.
func New(st *store.Store, log *audit.Log, opts Options) (*Service, error) {
	if st == nil || log == nil || opts.Addresses == nil || opts.Mailbox == nil || opts.ClubName == nil {
		return nil, errors.New("broadcast: needs a store, an audit log, addresses, a mailbox and the club name")
	}
	if len(opts.Key) != mail.KeySize {
		return nil, fmt.Errorf("broadcast: core key must be %d bytes", mail.KeySize)
	}
	k, err := hkdf.Key(sha256.New, opts.Key, nil, tokenKeyInfo, 32)
	if err != nil {
		return nil, fmt.Errorf("broadcast: derive key: %w", err)
	}
	s := &Service{st: st, log: log, addresses: opts.Addresses, mailbox: opts.Mailbox, clubName: opts.ClubName,
		tokenKey: k, publicURL: strings.TrimSuffix(opts.PublicURL, "/"), now: opts.Now, sleep: opts.Sleep, logger: opts.Logger,
		kick: make(chan struct{}, 1), pacer: opts.Pacer, failsRow: map[string]int{}, names: map[string]string{}}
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

func (s *Service) today() string { return s.now().Format(time.DateOnly) }

func (s *Service) timestamp() string { return s.now().UTC().Format(time.RFC3339) }

// Target is a department (with its sub-departments), a group or, for a
// mandatory notice, the club (ID "").
type Target struct {
	Kind string
	ID   string
}

// Option is a target the caller may choose, with its name; for a
// department the path from the top ("Fußball / Jugend"). Mandatory says
// whether the caller may send a mandatory notice to it (MandatoryAllowed).
type Option struct {
	ID        string
	Name      string
	Mandatory bool
}

// MandatoryAllowed reports whether a caller who holds core.mail.broadcast
// in sc and core.mail.mandatory in msc may send a mandatory notice to t:
// with sc club-wide to any target, the club among them; else only to a
// department that both scopes cover, never to a group or the club.
func MandatoryAllowed(sc, msc access.Scope, t Target) bool {
	if sc.All {
		return true
	}
	return t.Kind == TargetDepartment && t.ID != "" && sc.Has(t.ID) && msc.Has(t.ID)
}

// basisRequired reports whether a mandatory notice of a caller with
// core.mail.broadcast in sc needs a basis: whenever it is allowed only
// through core.mail.mandatory.
func basisRequired(sc access.Scope) bool { return !sc.All }

// Targets returns the departments within sc, and the groups if sc is
// club-wide (groups reach across departments). msc is where the caller
// holds core.mail.mandatory; it only sets Option.Mandatory.
func (s *Service) Targets(ctx context.Context, sc, msc access.Scope) (depts, grps []Option, err error) {
	paths, err := s.departmentPaths(ctx)
	if err != nil {
		return nil, nil, err
	}
	depts = []Option{}
	for id, path := range paths {
		if sc.Has(id) {
			depts = append(depts, Option{ID: id, Name: path, Mandatory: MandatoryAllowed(sc, msc, Target{Kind: TargetDepartment, ID: id})})
		}
	}
	slices.SortFunc(depts, func(a, b Option) int {
		return cmp.Or(cmp.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), cmp.Compare(a.ID, b.ID))
	})
	grps = []Option{}
	if sc.All {
		gs, err := groups.ListIn(ctx, s.st.DB())
		if err != nil {
			return nil, nil, fmt.Errorf("broadcast: targets: %w", err)
		}
		for _, g := range gs {
			grps = append(grps, Option{ID: g.ID, Name: g.Name})
		}
	}
	return depts, grps, nil
}

// departmentPaths returns the path of every department from the top,
// "Fußball / Jugend", by ID.
func (s *Service) departmentPaths(ctx context.Context) (map[string]string, error) {
	list, err := departments.ListIn(ctx, s.st.DB())
	if err != nil {
		return nil, fmt.Errorf("broadcast: departments: %w", err)
	}
	byID := make(map[string]departments.Department, len(list))
	for _, d := range list {
		byID[d.ID] = d
	}
	out := make(map[string]string, len(list))
	for _, d := range list {
		var names []string
		for cur, ok := d, true; ok && len(names) <= len(list); cur, ok = byID[cur.ParentID] {
			names = append(names, cur.Name)
		}
		slices.Reverse(names)
		out[d.ID] = strings.Join(names, departments.PathSep)
	}
	return out, nil
}

// candidates returns the members of t today who have not left, or
// ErrNotFound if t is unknown or outside sc.
func (s *Service) candidates(ctx context.Context, q departments.Querier, sc access.Scope, t Target) ([]string, error) {
	switch {
	case t.Kind == TargetDepartment && sc.Has(t.ID):
		ids, err := departments.Subtree(ctx, q, t.ID)
		if errors.Is(err, departments.ErrNotFound) {
			return nil, ErrNotFound
		}
		if err != nil {
			return nil, err
		}
		return departments.MembersInScope(ctx, q, ids, s.today())
	case t.Kind == TargetGroup && sc.All:
		ids, err := groups.MembersOf(ctx, q, t.ID, s.today())
		if errors.Is(err, groups.ErrNotFound) {
			return nil, ErrNotFound
		}
		return ids, err
	case t.Kind == TargetClub && t.ID == "" && sc.All:
		return activeMembers(ctx, q, s.today())
	}
	return nil, ErrNotFound
}

// activeMembers returns every member who has not left on day.
func activeMembers(ctx context.Context, q departments.Querier, day string) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id FROM members WHERE left_on IS NULL OR left_on > ? ORDER BY id`, day)
	if err != nil {
		return nil, fmt.Errorf("broadcast: members: %w", err)
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("broadcast: members: %w", err)
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// Counts is what a run would reach now: members who get the mail, and
// those left out for want of an address or for their objection. For a
// mandatory notice Objected counts the members who objected, and they are
// among Recipients or NoAddress all the same.
type Counts struct {
	Recipients int
	NoAddress  int
	Objected   int
}

// Preview counts the members of t as a run would treat them now; with
// mandatory as a mandatory notice (MandatoryAllowed with sc and msc). It
// needs no basis yet; Create does.
func (s *Service) Preview(ctx context.Context, sc, msc access.Scope, t Target, mandatory bool) (Counts, error) {
	if mandatory && !MandatoryAllowed(sc, msc, t) {
		return Counts{}, ErrMandatoryScoped
	}
	if t.Kind == TargetClub && !mandatory {
		return Counts{}, &ValidationError{Fields: map[string]string{"target": CodeInvalid}}
	}
	ids, err := s.candidates(ctx, s.st.DB(), sc, t)
	if err != nil {
		return Counts{}, err
	}
	return s.count(ctx, ids, mandatory)
}

func (s *Service) count(ctx context.Context, ids []string, mandatory bool) (Counts, error) {
	objected, err := s.objections(ctx)
	if err != nil {
		return Counts{}, err
	}
	var c Counts
	for _, id := range ids {
		if objected[id] {
			c.Objected++
			if !mandatory {
				continue
			}
		}
		addr, err := s.addresses.EmailOf(ctx, id)
		if err != nil {
			return Counts{}, fmt.Errorf("broadcast: address: %w", err)
		}
		if addr == "" {
			c.NoAddress++
		} else {
			c.Recipients++
		}
	}
	return c, nil
}

func (s *Service) objections(ctx context.Context) (map[string]bool, error) {
	rows, err := s.st.DB().QueryContext(ctx, `SELECT member_id FROM mail_objections`)
	if err != nil {
		return nil, fmt.Errorf("broadcast: objections: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("broadcast: objections: %w", err)
		}
		out[id] = true
	}
	return out, rows.Err()
}

// NewRun is what Create sends.
type NewRun struct {
	Target  Target
	Subject string
	Text    string
	Lang    string
	// Mandatory sends a notice under the statutes: no objection filter,
	// no unsubscribe link; see MandatoryAllowed.
	Mandatory bool
	// Basis names the rule a mandatory notice rests on ("§ 9
	// Abteilungsordnung"), for the audit log only. It is required when
	// the notice is allowed through core.mail.mandatory, else optional.
	Basis string
}

// Validate checks subject, text, language and basis: a subject of one
// line and at most MaxSubjectLen characters, a plain text of at most
// MaxTextLen characters, "de" or "en", a basis, if any, of one line and
// at most MaxBasisLen characters.
func Validate(in NewRun) error { return validate(in, false) }

// validate is Validate; needBasis makes the basis of a mandatory notice
// required.
func validate(in NewRun, needBasis bool) error {
	fields := map[string]string{}
	switch {
	case strings.TrimSpace(in.Subject) == "":
		fields["subject"] = CodeRequired
	case !utf8.ValidString(in.Subject) || strings.ContainsFunc(in.Subject, forbiddenSubjectRune):
		fields["subject"] = CodeInvalidChars
	case utf8.RuneCountInString(in.Subject) > MaxSubjectLen:
		fields["subject"] = CodeTooLong
	}
	switch {
	case strings.TrimSpace(in.Text) == "":
		fields["text"] = CodeRequired
	case !utf8.ValidString(in.Text) || strings.ContainsFunc(in.Text, forbiddenTextRune):
		fields["text"] = CodeInvalidChars
	case utf8.RuneCountInString(in.Text) > MaxTextLen:
		fields["text"] = CodeTooLong
	}
	if in.Lang != "de" && in.Lang != "en" {
		fields["lang"] = CodeInvalid
	}
	switch {
	case strings.TrimSpace(in.Basis) == "":
		if needBasis && in.Mandatory {
			fields["basis"] = CodeRequired
		}
	case !utf8.ValidString(in.Basis) || strings.ContainsFunc(in.Basis, forbiddenSubjectRune):
		fields["basis"] = CodeInvalidChars
	case utf8.RuneCountInString(in.Basis) > MaxBasisLen:
		fields["basis"] = CodeTooLong
	}
	switch {
	case in.Target.Kind == TargetClub:
		// The whole club only for a mandatory notice.
		if !in.Mandatory || in.Target.ID != "" {
			fields["target"] = CodeInvalid
		}
	case in.Target.Kind != TargetDepartment && in.Target.Kind != TargetGroup:
		fields["target"] = CodeInvalid
	case in.Target.ID == "" || len(in.Target.ID) > 64:
		fields["target"] = CodeInvalid
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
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

// Create checks in, the scope sc of the account by, the mailbox and the
// limits, queues the members of the target and wakes the worker. msc is
// where by holds core.mail.mandatory (MandatoryAllowed). It returns the
// ID of the run. The audit entry names target, number of recipients,
// whether it is a mandatory notice and its basis only.
func (s *Service) Create(ctx context.Context, by audit.Actor, sc, msc access.Scope, in NewRun) (string, error) {
	if in.Mandatory && !MandatoryAllowed(sc, msc, in.Target) {
		return "", ErrMandatoryScoped
	}
	if err := validate(in, basisRequired(sc)); err != nil {
		return "", err
	}
	if err := s.mailboxReady(ctx); err != nil {
		return "", err
	}
	ids, err := s.candidates(ctx, s.st.DB(), sc, in.Target)
	if err != nil {
		return "", err
	}
	c, err := s.count(ctx, ids, in.Mandatory)
	if err != nil {
		return "", err
	}
	switch {
	case c.Recipients > MaxRecipients:
		return "", &RateLimitError{Limit: LimitRecipients, Max: MaxRecipients}
	case c.Recipients == 0:
		return "", ErrNoRecipients
	}
	id := departments.NewID()
	now := s.now()
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		var mine, queued int
		if err := tx.QueryRowContext(ctx, `SELECT
				(SELECT COUNT(*) FROM mail_broadcasts WHERE created_by = ? AND created_at > ?),
				(SELECT COUNT(*) FROM mail_broadcasts WHERE status = 'queued' OR (status = 'sending' AND paused_at IS NOT NULL))`,
			by.ID, now.Add(-24*time.Hour).UTC().Format(time.RFC3339)).Scan(&mine, &queued); err != nil {
			return fmt.Errorf("broadcast: limits: %w", err)
		}
		if mine >= MaxPerDay {
			return &RateLimitError{Limit: LimitPerDay, Max: MaxPerDay}
		}
		if queued >= MaxQueued {
			return &RateLimitError{Limit: LimitQueued, Max: MaxQueued}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO mail_broadcasts
			(id, created_by, target_kind, target_id, mandatory, lang, subject, text, status, recipients, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'queued', ?, ?)`,
			id, by.ID, in.Target.Kind, in.Target.ID, in.Mandatory, in.Lang, in.Subject, in.Text, c.Recipients, now.UTC().Format(time.RFC3339)); err != nil {
			return fmt.Errorf("broadcast: create: %w", err)
		}
		for _, m := range ids {
			if _, err := tx.ExecContext(ctx, `INSERT INTO mail_broadcast_recipients (broadcast_id, member_id) VALUES (?, ?)`, id, m); err != nil {
				return fmt.Errorf("broadcast: queue: %w", err)
			}
		}
		details := map[string]string{"target_kind": in.Target.Kind, "target_id": in.Target.ID, "recipients": fmt.Sprint(c.Recipients),
			"mandatory": strconv.FormatBool(in.Mandatory)}
		if in.Mandatory && strings.TrimSpace(in.Basis) != "" {
			details["basis"] = strings.TrimSpace(in.Basis)
		}
		_, err := s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionBroadcast, Target: runTarget(id), Details: details})
		return err
	})
	if err != nil {
		return "", err
	}
	s.Kick()
	return id, nil
}

func runTarget(id string) audit.Target { return audit.Target{Type: "mail_broadcast", ID: id} }

// mailboxReady returns mail.ErrNotConfigured or mail.ErrPasswordMissing
// if the mailbox cannot send.
func (s *Service) mailboxReady(ctx context.Context) error {
	m, err := s.mailbox.Get(ctx)
	if err != nil {
		return err
	}
	if m.Username != "" && !m.PasswordSet {
		return mail.ErrPasswordMissing
	}
	return nil
}

// Run is a run as listed: never subject or text. RetryAt is the earliest
// time a member waits for after a temporary failure, zero if none waits.
type Run struct {
	ID         string
	CreatedBy  string
	Target     Target
	TargetName string
	Mandatory  bool
	RetryAt    time.Time
	// PausedAt is when the run was paused, zero unless it is.
	PausedAt         time.Time
	Lang             string
	Status           string
	Recipients       int
	Sent             int
	Failed           int
	SkippedObjection int
	SkippedNoAddress int
	CreatedAt        time.Time
	FinishedAt       time.Time
}

// List returns the runs newest first: all of them for a club-wide scope,
// else those of principal.
func (s *Service) List(ctx context.Context, sc access.Scope, principal string) ([]Run, error) {
	q := `SELECT id, created_by, target_kind, target_id, mandatory, lang, status, recipients, sent, failed,
		skipped_objection, skipped_no_address, created_at, COALESCE(finished_at, ''), COALESCE(paused_at, ''),
		COALESCE((SELECT MIN(not_before) FROM mail_broadcast_recipients r WHERE r.broadcast_id = mail_broadcasts.id), '')
		FROM mail_broadcasts`
	var args []any
	if !sc.All {
		q += ` WHERE created_by = ?`
		args = append(args, principal)
	}
	rows, err := s.st.DB().QueryContext(ctx, q+` ORDER BY created_at DESC, id LIMIT 200`, args...)
	if err != nil {
		return nil, fmt.Errorf("broadcast: list: %w", err)
	}
	defer rows.Close()
	out := []Run{}
	for rows.Next() {
		var r Run
		var created, finished, paused, retry string
		if err := rows.Scan(&r.ID, &r.CreatedBy, &r.Target.Kind, &r.Target.ID, &r.Mandatory, &r.Lang, &r.Status, &r.Recipients, &r.Sent, &r.Failed,
			&r.SkippedObjection, &r.SkippedNoAddress, &created, &finished, &paused, &retry); err != nil {
			return nil, fmt.Errorf("broadcast: list: %w", err)
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339, created)
		if finished != "" {
			r.FinishedAt, _ = time.Parse(time.RFC3339, finished)
		}
		if paused != "" {
			r.PausedAt, _ = time.Parse(time.RFC3339, paused)
		}
		if retry != "" {
			r.RetryAt, _ = time.Parse(time.RFC3339, retry)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("broadcast: list: %w", err)
	}
	names, err := s.targetNames(ctx)
	if err != nil {
		return nil, err
	}
	for i := range out {
		out[i].TargetName = names[out[i].Target]
	}
	return out, nil
}

// targetNames returns the path of every department and the name of
// every group by target; a deleted target is missing.
func (s *Service) targetNames(ctx context.Context) (map[Target]string, error) {
	paths, err := s.departmentPaths(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[Target]string, len(paths))
	for id, p := range paths {
		out[Target{Kind: TargetDepartment, ID: id}] = p
	}
	gs, err := groups.ListIn(ctx, s.st.DB())
	if err != nil {
		return nil, fmt.Errorf("broadcast: groups: %w", err)
	}
	for _, g := range gs {
		out[Target{Kind: TargetGroup, ID: g.ID}] = g.Name
	}
	return out, nil
}

// Cancel ends the open run id at once, paused or not: its queue is
// emptied and its content deleted. Only the creator or a club-wide scope
// may cancel; anything else is ErrNotFound. A run that has ended is
// ErrFinished.
func (s *Service) Cancel(ctx context.Context, by audit.Actor, sc access.Scope, id string) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := openRunOf(ctx, tx, by, sc, id); err != nil {
			return err
		}
		return s.cancelTx(ctx, tx, by, id)
	})
}

// cancelTx ends the open run id as cancelled and records it for by.
func (s *Service) cancelTx(ctx context.Context, tx *sql.Tx, by audit.Actor, id string) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM mail_broadcast_recipients WHERE broadcast_id = ?`, id); err != nil {
		return fmt.Errorf("broadcast: cancel: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE mail_broadcasts SET status = 'cancelled', subject = '', text = '', finished_at = ?, paused_at = NULL
		WHERE id = ?`, s.timestamp(), id); err != nil {
		return fmt.Errorf("broadcast: cancel: %w", err)
	}
	_, err := s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionCancel, Target: runTarget(id)})
	return err
}

// openRunOf returns whether the run id is paused, if by may act on it in
// sc (its creator, or a club-wide scope) and it is open. Anything else
// is ErrNotFound, a run that has ended ErrFinished.
func openRunOf(ctx context.Context, tx *sql.Tx, by audit.Actor, sc access.Scope, id string) (paused bool, err error) {
	var createdBy, status string
	err = tx.QueryRowContext(ctx, `SELECT created_by, status, paused_at IS NOT NULL FROM mail_broadcasts WHERE id = ?`, id).Scan(&createdBy, &status, &paused)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !sc.All && createdBy != by.ID) {
		return false, ErrNotFound
	}
	if err != nil {
		return false, fmt.Errorf("broadcast: run: %w", err)
	}
	if status != StatusQueued && status != StatusSending {
		return false, ErrFinished
	}
	return paused, nil
}

// Pause stops the open run id after the mail going out now, with the
// rights of Cancel; a paused run stays as it is. The worker leaves it
// alone until Resume; after MaxPause the daily purge cancels it.
func (s *Service) Pause(ctx context.Context, by audit.Actor, sc access.Scope, id string) error {
	return s.st.Tx(ctx, func(tx *sql.Tx) error {
		paused, err := openRunOf(ctx, tx, by, sc, id)
		if err != nil || paused {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE mail_broadcasts SET paused_at = ? WHERE id = ?`, s.timestamp(), id); err != nil {
			return fmt.Errorf("broadcast: pause: %w", err)
		}
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionPause, Target: runTarget(id)})
		return err
	})
}

// Resume lets the worker go on with the paused run id, with the rights of
// Cancel; a run that is not paused stays as it is.
func (s *Service) Resume(ctx context.Context, by audit.Actor, sc access.Scope, id string) error {
	resumed := false
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		paused, err := openRunOf(ctx, tx, by, sc, id)
		if err != nil || !paused {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE mail_broadcasts SET paused_at = NULL WHERE id = ?`, id); err != nil {
			return fmt.Errorf("broadcast: resume: %w", err)
		}
		resumed = true
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionResume, Target: runTarget(id)})
		return err
	})
	if err == nil && resumed {
		s.Kick()
	}
	return err
}

// Purge cancels runs paused for longer than MaxPause, with their content,
// and deletes runs that ended more than Retention ago, and open runs older
// than that, which cannot happen unless the worker never ran. It returns
// the number of runs deleted.
func (s *Service) Purge(ctx context.Context) (int, error) {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM mail_broadcasts WHERE paused_at IS NOT NULL AND paused_at < ?`,
			s.now().Add(-MaxPause).UTC().Format(time.RFC3339))
		if err != nil {
			return err
		}
		var ids []string
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			ids = append(ids, id)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		for _, id := range ids {
			if err := s.cancelTx(ctx, tx, worker, id); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("broadcast: purge paused runs: %w", err)
	}
	res, err := s.st.DB().ExecContext(ctx, `DELETE FROM mail_broadcasts WHERE created_at < ?`,
		s.now().Add(-Retention).UTC().Format(time.RFC3339))
	if err != nil {
		return 0, fmt.Errorf("broadcast: purge: %w", err)
	}
	n, _ := res.RowsAffected()
	return int(n), nil
}

// Object records the objection of member memberID to club mail from
// source, on behalf of by. It reports whether it was new; an unknown
// member or one who objected before changes nothing and writes no audit
// entry.
func (s *Service) Object(ctx context.Context, by audit.Actor, memberID, source string) (bool, error) {
	if source != SourceLink && source != SourceAdmin && source != SourceSelf {
		return false, fmt.Errorf("broadcast: unknown source %q", source)
	}
	added := false
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO mail_objections (member_id, created_at, source)
			SELECT ?, ?, ? WHERE EXISTS (SELECT 1 FROM members WHERE id = ?)
			ON CONFLICT (member_id) DO NOTHING`, memberID, s.timestamp(), source, memberID)
		if err != nil {
			return fmt.Errorf("broadcast: objection: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		added = true
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionObjection,
			Target: audit.Target{Type: "member", ID: memberID}, Details: map[string]string{"source": source}})
		return err
	})
	return added, err
}

// Withdraw deletes the objection of member memberID on behalf of by and
// reports whether there was one; only then it writes the audit entry
// ActionObjectionWithdrawn.
func (s *Service) Withdraw(ctx context.Context, by audit.Actor, memberID string) (bool, error) {
	removed := false
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM mail_objections WHERE member_id = ?`, memberID)
		if err != nil {
			return fmt.Errorf("broadcast: withdraw objection: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return nil
		}
		removed = true
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionObjectionWithdrawn,
			Target: audit.Target{Type: "member", ID: memberID}})
		return err
	})
	return removed, err
}

// WithdrawAdmin deletes the objection of member memberID that the club
// recorded (SourceAdmin) on behalf of by and reports whether there was
// one. One the member set itself (link, self) is ErrNotAdminSource and
// stays: only the member takes it back (Art. 21 GDPR). The audit entry
// ActionObjectionWithdrawn says by=admin.
func (s *Service) WithdrawAdmin(ctx context.Context, by audit.Actor, memberID string) (bool, error) {
	removed := false
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var source string
		err := tx.QueryRowContext(ctx, `SELECT source FROM mail_objections WHERE member_id = ?`, memberID).Scan(&source)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("broadcast: withdraw objection: %w", err)
		}
		if source != SourceAdmin {
			return ErrNotAdminSource
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM mail_objections WHERE member_id = ? AND source = 'admin'`, memberID); err != nil {
			return fmt.Errorf("broadcast: withdraw objection: %w", err)
		}
		removed = true
		_, err = s.log.AppendTx(ctx, tx, audit.Entry{Actor: by, Action: ActionObjectionWithdrawn,
			Target: audit.Target{Type: "member", ID: memberID}, Details: map[string]string{"by": SourceAdmin}})
		return err
	})
	return removed, err
}

// MemberOfAccount returns the member the account accountID is linked to,
// or ErrNoMember.
func (s *Service) MemberOfAccount(ctx context.Context, accountID string) (string, error) {
	var member sql.NullString
	err := s.st.DB().QueryRowContext(ctx, `SELECT member_id FROM accounts WHERE id = ?`, accountID).Scan(&member)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && !member.Valid) {
		return "", ErrNoMember
	}
	if err != nil {
		return "", fmt.Errorf("broadcast: member of account: %w", err)
	}
	return member.String, nil
}

// HasAccount reports whether an account is linked to the member memberID.
func (s *Service) HasAccount(ctx context.Context, memberID string) (bool, error) {
	var ok bool
	err := s.st.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE member_id = ?)`, memberID).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("broadcast: account of member: %w", err)
	}
	return ok, nil
}

// InScope reports whether the member memberID lies within sc today, as
// the member register sees it; a member that does not exist does not.
func (s *Service) InScope(ctx context.Context, sc access.Scope, memberID string) (bool, error) {
	if sc.All {
		var ok bool
		err := s.st.DB().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM members WHERE id = ?)`, memberID).Scan(&ok)
		return ok, err
	}
	in, _, err := departments.MemberScope(ctx, s.st.DB(), memberID, sc.Departments, s.today())
	return in, err
}

// Objection is the objection of a member, for the access report.
type Objection struct {
	CreatedAt time.Time `json:"created_at"`
	Source    string    `json:"source"`
}

// ObjectionOf returns the objection of memberID, or nil without one.
func (s *Service) ObjectionOf(ctx context.Context, memberID string) (*Objection, error) {
	var created, source string
	err := s.st.DB().QueryRowContext(ctx, `SELECT created_at, source FROM mail_objections WHERE member_id = ?`, memberID).Scan(&created, &source)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("broadcast: objection of member: %w", err)
	}
	t, _ := time.Parse(time.RFC3339, created)
	return &Objection{CreatedAt: t, Source: source}, nil
}
