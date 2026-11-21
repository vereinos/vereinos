// Package invitemail sends invitation links of package auth by mail
// (auth.InviteMailer): to the address stored with the member, through the
// mailbox of the club (docs/e-mail.md, "Einladungen"). It never sends to an
// address given in a request, so the core cannot serve as a relay, and it
// logs neither address nor link.
package invitemail

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"
	"unicode"

	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/i18n"
	"codeberg.org/oerm/vereinos/core/internal/mail"
)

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

// Options configures a Mailer.
type Options struct {
	Addresses Addresses
	Mailbox   Mailbox
	// ClubName returns the name of the club, "" while it has none.
	ClubName func(ctx context.Context) (string, error)
	// Now is the clock of the rate limit; nil means time.Now.
	Now func() time.Time
	// Location is the time zone of the expiry in the text; nil means
	// time.Local, the zone of the server.
	Location *time.Location
	// Logger gets failures with their code only; nil means slog.Default().
	Logger *slog.Logger
}

// Mailer implements auth.InviteMailer. It is safe for concurrent use.
type Mailer struct {
	addresses Addresses
	mailbox   Mailbox
	clubName  func(ctx context.Context) (string, error)
	loc       *time.Location
	logger    *slog.Logger
	limit     *limiter
}

var _ auth.InviteMailer = (*Mailer)(nil)

// New returns a Mailer.
func New(opts Options) (*Mailer, error) {
	if opts.Addresses == nil || opts.Mailbox == nil || opts.ClubName == nil {
		return nil, errors.New("invitemail: needs addresses, a mailbox and the club name")
	}
	m := &Mailer{addresses: opts.Addresses, mailbox: opts.Mailbox, clubName: opts.ClubName,
		loc: opts.Location, logger: opts.Logger}
	if m.loc == nil {
		m.loc = time.Local
	}
	if m.logger == nil {
		m.logger = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	m.limit = newLimiter(now)
	return m, nil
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
	if reason != "" {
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
func (m *Mailer) InviteRetryAfter(by string) time.Duration { return m.limit.wait(by) }

// SendInvite implements auth.InviteMailer.
func (m *Mailer) SendInvite(ctx context.Context, by, memberID, link string, expiresAt time.Time, lang string) string {
	result := m.send(ctx, by, memberID, link, expiresAt, lang)
	switch result {
	case auth.InviteMailSent, auth.InviteMailNoAddress, auth.InviteMailNotConfigured:
	default:
		m.logger.WarnContext(ctx, "invitemail: the invitation was created, but its mail did not go out; the link is shown for copying", "code", result)
	}
	return result
}

func (m *Mailer) send(ctx context.Context, by, memberID, link string, expiresAt time.Time, lang string) string {
	reason, err := m.mailboxReady(ctx)
	if err != nil {
		m.logger.ErrorContext(ctx, "invitemail: reading the mailbox failed", "err", err)
		return mail.CodeFailed
	}
	if reason != "" {
		return reason
	}
	to, err := m.addresses.EmailOf(ctx, memberID)
	if err != nil {
		// The error names the member's id at most, never the address.
		m.logger.ErrorContext(ctx, "invitemail: reading the address failed", "err", err)
		return mail.CodeFailed
	}
	if to == "" {
		return auth.InviteMailNoAddress
	}
	if !m.limit.allow(by) {
		return auth.InviteMailRateLimited
	}
	club, err := m.clubName(ctx)
	if err != nil {
		// The mail goes out without the name rather than not at all.
		m.logger.WarnContext(ctx, "invitemail: reading the club name failed", "err", err)
		club = ""
	}
	msg := Message(lang, club, link, expiresAt.In(m.loc))
	msg.To = to
	err = m.mailbox.Send(ctx, msg)
	var se *mail.SendError
	switch {
	case err == nil:
		return auth.InviteMailSent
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
