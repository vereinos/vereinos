// Package invitemail sends invitation links of package auth by mail
// (auth.InviteMailer): to the address stored with the member, through the
// mailbox of the club (docs/e-mail.md, "Einladungen"). It never sends to an
// address given in a request, so the core cannot serve as a relay, and it
// logs neither address nor link.
//
// The mail goes out in the background, at the pace of the mailbox
// (mail.Pacer) and with the retries of club mail (mail.Retry). Its queue
// lives in memory only: the link holds the token, and the token is never
// stored (migration 0008), so a copy of the database creates no account.
// After a crash a queued mail is lost without an entry; a stop records it
// as interrupted.
package invitemail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/i18n"
	"github.com/vereinos/vereinos/core/internal/mail"
)

// MaxQueued is how many invitation mails may wait at a time; beyond that
// a new one is auth.InviteMailRateLimited.
const MaxQueued = 200

// Keep is how long the end result of a mail stays in memory.
const Keep = 24 * time.Hour

// queueFullWait is the wait an account is told when the queue is full.
const queueFullWait = time.Minute

// idleWait is how long the worker waits without a kick before it looks
// at the queue again.
const idleWait = time.Minute

// checkRetry is how long a mail waits when asking whether its invitation
// is still open failed.
const checkRetry = 30 * time.Second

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

// Invites is what the worker asks of package auth (auth.Service): whether
// an invitation is still open, and where the end result goes.
type Invites interface {
	InviteOpen(ctx context.Context, id, link string) (bool, error)
	RecordInviteMail(ctx context.Context, by, memberID, inviteID, result string)
}

// Options configures a Mailer.
type Options struct {
	Addresses Addresses
	Mailbox   Mailbox
	Invites   Invites
	// ClubName returns the name of the club, "" while it has none.
	ClubName func(ctx context.Context) (string, error)
	// Pacer is the pace of the mailbox, shared with every other sender of
	// the core; nil means one of its own at the default pace.
	Pacer *mail.Pacer
	// Now is the clock; nil means time.Now.
	Now func() time.Time
	// Sleep waits d or until ctx ends; nil means a timer. Tests advance
	// their clock with it.
	Sleep func(ctx context.Context, d time.Duration) error
	// Location is the time zone of the expiry in the text; nil means
	// time.Local, the zone of the server.
	Location *time.Location
	// Logger gets failures with their code only; nil means slog.Default().
	Logger *slog.Logger
}

// entry is one invitation mail. link is "" once the mail has ended.
type entry struct {
	seq       uint64
	m         auth.InviteMail
	status    string
	attempts  int
	notBefore time.Time
	ended     time.Time
	busy      bool
}

func (e *entry) final() bool { return !e.ended.IsZero() }

// Mailer implements auth.InviteMailer. It is safe for concurrent use;
// Run sends the queue.
type Mailer struct {
	addresses Addresses
	mailbox   Mailbox
	invites   Invites
	clubName  func(ctx context.Context) (string, error)
	pacer     *mail.Pacer
	now       func() time.Time
	sleep     func(ctx context.Context, d time.Duration) error
	loc       *time.Location
	logger    *slog.Logger
	limit     *limiter
	kick      chan struct{}

	mu      sync.Mutex
	seq     uint64
	entries map[string]*entry
	full    bool
}

var _ auth.InviteMailer = (*Mailer)(nil)

// New returns a Mailer.
func New(opts Options) (*Mailer, error) {
	if opts.Addresses == nil || opts.Mailbox == nil || opts.ClubName == nil || opts.Invites == nil {
		return nil, errors.New("invitemail: needs addresses, a mailbox, the invitations and the club name")
	}
	m := &Mailer{addresses: opts.Addresses, mailbox: opts.Mailbox, invites: opts.Invites, clubName: opts.ClubName,
		pacer: opts.Pacer, now: opts.Now, sleep: opts.Sleep, loc: opts.Location, logger: opts.Logger,
		kick: make(chan struct{}, 1), entries: map[string]*entry{}}
	if m.loc == nil {
		m.loc = time.Local
	}
	if m.logger == nil {
		m.logger = slog.Default()
	}
	if m.now == nil {
		m.now = time.Now
	}
	if m.sleep == nil {
		m.sleep = sleepTimer
	}
	if m.pacer == nil {
		m.pacer = mail.NewPacer(nil, m.now)
	}
	m.limit = newLimiter(m.now)
	return m, nil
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

// mailboxReady returns "" if the mailbox can send, else the result that
// says why not.
func (m *Mailer) mailboxReady(ctx context.Context) (string, error) {
	s, err := m.mailbox.Get(ctx)
	switch {
	case errors.Is(err, mail.ErrNotConfigured):
		return auth.InviteMailNotConfigured, nil
	case err != nil:
		return "", fmt.Errorf("invitemail: mailbox: %w", err)
	case s.Username != "" && !s.PasswordSet:
		return auth.InviteMailPasswordMissing, nil
	}
	return "", nil
}

// InviteMailStatus implements auth.InviteMailer. A mailbox whose password
// cannot be used is InviteMailPasswordMissing, so the page can say what
// to do.
func (m *Mailer) InviteMailStatus(ctx context.Context, memberID string) (string, error) {
	reason, err := m.mailboxReady(ctx)
	if err != nil {
		return "", err
	}
	if reason != "" || memberID == "" {
		return reason, nil
	}
	to, err := m.addresses.EmailOf(ctx, memberID)
	if err != nil {
		return "", fmt.Errorf("invitemail: address: %w", err)
	}
	if to == "" {
		return auth.InviteMailNoAddress, nil
	}
	return "", nil
}

// InviteRetryAfter implements auth.InviteRetrier: how long the account by
// waits until its next invitation mail may go.
func (m *Mailer) InviteRetryAfter(by string) time.Duration {
	wait := m.limit.wait(by)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.full {
		wait = max(wait, queueFullWait)
	}
	return wait
}

// QueueInvite implements auth.InviteMailer: mailbox, address and limits
// are checked now, the mail goes out in the background (Run).
func (m *Mailer) QueueInvite(ctx context.Context, in auth.InviteMail) string {
	result := m.queue(ctx, in)
	switch result {
	case auth.InviteMailQueued, auth.InviteMailNoAddress, auth.InviteMailNotConfigured:
	default:
		m.logger.WarnContext(ctx, "invitemail: the invitation was created, but its mail does not go out; the link is shown for copying", "code", result)
	}
	return result
}

func (m *Mailer) queue(ctx context.Context, in auth.InviteMail) string {
	reason, err := m.mailboxReady(ctx)
	if err != nil {
		m.logger.ErrorContext(ctx, "invitemail: reading the mailbox failed", "err", err)
		return mail.CodeFailed
	}
	if reason != "" {
		return reason
	}
	to, err := m.addresses.EmailOf(ctx, in.MemberID)
	if err != nil {
		// The error names the member's id at most, never the address.
		m.logger.ErrorContext(ctx, "invitemail: reading the address failed", "err", err)
		return mail.CodeFailed
	}
	if to == "" {
		return auth.InviteMailNoAddress
	}
	m.mu.Lock()
	m.sweep()
	m.full = m.open() >= MaxQueued
	full := m.full
	m.mu.Unlock()
	if full || !m.limit.allow(in.By) {
		return auth.InviteMailRateLimited
	}
	m.mu.Lock()
	m.seq++
	m.entries[in.InviteID] = &entry{seq: m.seq, m: in, status: auth.InviteMailQueued}
	m.mu.Unlock()
	m.Kick()
	return auth.InviteMailQueued
}

// open counts the mails not yet ended; m.mu is held.
func (m *Mailer) open() int {
	n := 0
	for _, e := range m.entries {
		if !e.final() {
			n++
		}
	}
	return n
}

// sweep forgets end results older than Keep; m.mu is held.
func (m *Mailer) sweep() {
	cut := m.now().Add(-Keep)
	for id, e := range m.entries {
		if e.final() && e.ended.Before(cut) {
			delete(m.entries, id)
		}
	}
}

// InviteMailState implements auth.InviteMailer.
func (m *Mailer) InviteMailState(id string) (string, time.Time, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sweep()
	e, ok := m.entries[id]
	if !ok {
		return "", time.Time{}, false
	}
	if e.status == auth.InviteMailRetrying {
		return e.status, e.notBefore, true
	}
	return e.status, time.Time{}, true
}

// Kick wakes the worker. It never blocks.
func (m *Mailer) Kick() {
	select {
	case m.kick <- struct{}{}:
	default:
	}
}

// Run sends the queue until ctx ends; then every mail not yet out ends as
// auth.InviteMailInterrupted.
func (m *Mailer) Run(ctx context.Context) {
	for ctx.Err() == nil {
		busy, wait := m.safeStep(ctx)
		if busy {
			continue
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
		case <-m.kick:
		case <-t.C:
		}
		t.Stop()
	}
	m.Interrupt(context.WithoutCancel(ctx))
}

func (m *Mailer) safeStep(ctx context.Context) (busy bool, wait time.Duration) {
	defer func() {
		if p := recover(); p != nil {
			// The type only: a value might carry an address or a link.
			m.logger.ErrorContext(ctx, "invitemail: worker panicked; it tries again later", "type", fmt.Sprintf("%T", p))
			busy, wait = false, idleWait
		}
	}()
	return m.Step(ctx)
}

// Interrupt ends every mail not yet out as auth.InviteMailInterrupted.
func (m *Mailer) Interrupt(ctx context.Context) {
	m.mu.Lock()
	var open []*entry
	for _, e := range m.entries {
		if !e.final() {
			open = append(open, e)
		}
	}
	m.mu.Unlock()
	for _, e := range open {
		m.finish(ctx, e, auth.InviteMailInterrupted)
	}
}

// next takes the oldest mail that is due and returns it, else how long
// until the first one is. It also returns the mails whose invitation has
// expired; the caller ends them outside m.mu. Those are not marked busy:
// finish is idempotent, so a second caller (Interrupt, say) cannot double
// the invite.mail.
func (m *Mailer) next() (*entry, time.Duration, []*entry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	var pick *entry
	var expired []*entry
	wait := idleWait
	for _, e := range m.entries {
		if e.final() || e.busy {
			continue
		}
		if !e.m.ExpiresAt.IsZero() && !e.m.ExpiresAt.After(now) {
			expired = append(expired, e)
			continue
		}
		if d := e.notBefore.Sub(now); d > 0 {
			wait = min(wait, d)
			continue
		}
		if pick == nil || e.seq < pick.seq {
			pick = e
		}
	}
	if pick != nil {
		pick.busy = true
	}
	return pick, wait, expired
}

// Step ends the mails whose invitation has expired and tries the oldest
// mail that is due. It reports false and how long to wait when there was
// nothing to do.
func (m *Mailer) Step(ctx context.Context) (bool, time.Duration) {
	e, wait, expired := m.next()
	for _, x := range expired {
		// The link leaves memory no later than the invitation expires.
		m.finish(context.WithoutCancel(ctx), x, auth.InviteMailRevoked)
	}
	if e == nil {
		return len(expired) > 0, wait
	}
	defer func() {
		m.mu.Lock()
		e.busy = false
		m.mu.Unlock()
	}()
	if !m.stillOpen(ctx, e) {
		return true, 0
	}
	if _, err := m.pacer.Wait(ctx, m.sleep); err != nil {
		// Stopped: Run ends it as interrupted.
		return true, 0
	}
	// Revoked during the wait: nothing goes out. A failed check gives up
	// the slot of the pacer.
	if !m.stillOpen(ctx, e) {
		return true, 0
	}
	to, err := m.addresses.EmailOf(ctx, e.m.MemberID)
	if err != nil {
		m.logger.ErrorContext(ctx, "invitemail: reading the address failed", "err", err)
		m.finish(ctx, e, mail.CodeFailed)
		return true, 0
	}
	if to == "" {
		m.finish(ctx, e, auth.InviteMailNoAddress)
		return true, 0
	}
	club, err := m.clubName(ctx)
	if err != nil {
		// The mail goes out without the name rather than not at all.
		m.logger.WarnContext(ctx, "invitemail: reading the club name failed", "err", err)
		club = ""
	}
	msg := Message(e.m.Lang, club, e.m.Link, e.m.ExpiresAt.In(m.loc))
	msg.To = to
	sendErr := m.mailbox.Send(ctx, msg)
	stopped := ctx.Err() != nil
	ctx = context.WithoutCancel(ctx)
	if sendErr == nil {
		m.finish(ctx, e, auth.InviteMailSent)
		return true, 0
	}
	code := sendCode(sendErr)
	attempts := e.attempts + 1
	if mail.Retry(sendErr, attempts, stopped) {
		if stopped {
			m.finish(ctx, e, auth.InviteMailInterrupted)
			return true, 0
		}
		m.logger.WarnContext(ctx, "invitemail: an invitation mail failed for now; it is tried again later", "code", code, "attempt", attempts)
		now := m.now()
		if hold := mail.HoldFor(sendErr, attempts); hold > 0 {
			m.pacer.Hold(now.Add(hold))
		}
		m.mu.Lock()
		e.attempts, e.status, e.notBefore = attempts, auth.InviteMailRetrying, capExpiry(e, now.Add(mail.Backoff(attempts)))
		m.mu.Unlock()
		return true, 0
	}
	m.logger.WarnContext(ctx, "invitemail: the invitation was created, but its mail did not go out; the link is shown for copying", "code", code)
	m.finish(ctx, e, code)
	return true, 0
}

// capExpiry returns t, but no later than the invitation of e expires, so
// next ends the mail then.
func capExpiry(e *entry, t time.Time) time.Time {
	if !e.m.ExpiresAt.IsZero() && t.After(e.m.ExpiresAt) {
		return e.m.ExpiresAt
	}
	return t
}

// stillOpen reports whether e may be sent now. It ends e as
// auth.InviteMailRevoked if its invitation cannot be redeemed any more.
// If asking fails, nothing goes out (fail-closed): e keeps its status and
// is asked again after checkRetry.
func (m *Mailer) stillOpen(ctx context.Context, e *entry) bool {
	ok, err := m.invites.InviteOpen(ctx, e.m.InviteID, e.m.Link)
	if err != nil {
		if ctx.Err() != nil {
			// Stopped: Run ends it as interrupted.
			return false
		}
		m.logger.ErrorContext(ctx, "invitemail: checking the invitation failed; the mail is not sent and stays queued", "err", err)
		m.mu.Lock()
		e.notBefore = capExpiry(e, m.now().Add(checkRetry))
		m.mu.Unlock()
		return false
	}
	if !ok {
		m.finish(ctx, e, auth.InviteMailRevoked)
	}
	return ok
}

// finish ends e with result: the link leaves memory, the result stays
// for Keep, and it is recorded once.
func (m *Mailer) finish(ctx context.Context, e *entry, result string) {
	m.mu.Lock()
	if e.final() {
		m.mu.Unlock()
		return
	}
	e.status, e.ended, e.notBefore = result, m.now(), time.Time{}
	in := e.m
	e.m.Link = ""
	m.mu.Unlock()
	m.invites.RecordInviteMail(ctx, in.By, in.MemberID, in.InviteID, result)
}

// sendCode is the result of a failed mail, never its text.
func sendCode(err error) string {
	var se *mail.SendError
	switch {
	case errors.Is(err, mail.ErrNotConfigured):
		return auth.InviteMailNotConfigured
	case errors.Is(err, mail.ErrPasswordMissing):
		return auth.InviteMailPasswordMissing
	case errors.As(err, &se):
		return se.Code
	case errors.Is(err, mail.ErrInvalidMessage):
		// The member's address passed the looser check of members but not
		// the one of mail (e.g. non-ASCII); the server never saw it.
		return mail.CodeRecipientRejected
	}
	return mail.CodeFailed
}

// Message returns subject and text of the invitation in lang, without a
// recipient. club may be ""; it is reduced to one line, so it cannot add a
// header. Nothing else of the member or the inviting person is in it.
func Message(lang, club, link string, expiresAt time.Time) mail.Message {
	lang = language(lang)
	club = oneLine(club)
	date, clock := "2006-01-02", "15:04"
	if lang == "de" {
		date = "02.01.2006"
	}
	vars := map[string]string{"club": club, "link": link, "date": expiresAt.Format(date), "time": expiresAt.Format(clock)}
	subject, intro := "mail.invite.subjectNoClub", "mail.invite.introNoClub"
	if club != "" {
		subject, intro = "mail.invite.subject", "mail.invite.intro"
	}
	vars["intro"] = i18n.T(lang, intro, vars)
	return mail.Message{Subject: i18n.T(lang, subject, vars), Text: i18n.T(lang, "mail.invite.body", vars)}
}

// language maps a BCP 47 code like "de-AT" to a language of the core; an
// unknown one gives "", for which i18n.T falls back to English.
func language(lang string) string {
	if i18n.Valid(lang) {
		return lang
	}
	if base, _, ok := strings.Cut(lang, "-"); ok && i18n.Valid(base) {
		return base
	}
	return ""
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
