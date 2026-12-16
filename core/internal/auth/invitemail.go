package auth

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// Results of sending an invitation by mail, as the API names them. A
// failed delivery gives one of the codes of mail.SendError instead.
const (
	InviteMailSent            = "sent"
	InviteMailNoAddress       = "no_address"
	InviteMailNotConfigured   = "not_configured"
	InviteMailPasswordMissing = "password_missing"
	InviteMailRateLimited     = "rate_limited"
	// InviteMailQueued: the mail waits in the queue of the mailer, which
	// sends it in the background.
	InviteMailQueued = "queued"
	// InviteMailRetrying: it failed for now and is tried again later.
	InviteMailRetrying = "retrying"
	// InviteMailRevoked: the invitation was revoked, replaced, redeemed or
	// expired before the mail went out; none went.
	InviteMailRevoked = "revoked"
	// InviteMailInterrupted: the core stopped before the mail went out.
	InviteMailInterrupted = "interrupted"
	// InviteMailUnknown: the core knows nothing of the mail of an open
	// invitation any more, e.g. after a restart.
	InviteMailUnknown = "unknown"
)

// actionInviteMail records the end result of an invitation mail: never
// address, subject or link.
const actionInviteMail = "invite.mail"

// InviteMail is an invitation to send by mail. Link holds the token; the
// mailer keeps it in memory only and never logs or stores it.
type InviteMail struct {
	InviteID  string
	By        string
	MemberID  string
	Link      string
	ExpiresAt time.Time
	Lang      string
}

// InviteMailer sends invitation links by mail to the address stored with
// the member, in the background (wired in vos-core, see package
// invitemail). Auth itself reads no address.
type InviteMailer interface {
	// InviteMailStatus tells whether an invitation of memberID can go by
	// mail: "" if so, else InviteMailNotConfigured, InviteMailPasswordMissing
	// or InviteMailNoAddress. With memberID "" it checks the mailbox only.
	InviteMailStatus(ctx context.Context, memberID string) (string, error)
	// QueueInvite checks mailbox, address and limits at once and queues
	// the mail: InviteMailQueued, else the reason it does not go
	// (InviteMailNotConfigured, InviteMailPasswordMissing,
	// InviteMailNoAddress, InviteMailRateLimited or a code of a failure).
	// The end result of a queued mail goes to Service.RecordInviteMail.
	QueueInvite(ctx context.Context, m InviteMail) string
	// InviteMailState returns the state of the mail of invitation id while
	// the mailer remembers it: InviteMailQueued, InviteMailRetrying (with
	// the time of the next try) or the end result; ok false if it does not.
	InviteMailState(id string) (status string, retryAt time.Time, ok bool)
}

// InviteRetrier is an InviteMailer that also tells how long an account
// waits after InviteMailRateLimited (invitemail.Mailer).
type InviteRetrier interface {
	InviteRetryAfter(by string) time.Duration
}

// InviteMailRetryAfter returns how long the account by waits until its
// next invitation mail may go; 0 if unknown.
func (s *Service) InviteMailRetryAfter(by string) time.Duration {
	if r, ok := s.inviteMailer.(InviteRetrier); ok {
		return r.InviteRetryAfter(by)
	}
	return 0
}

// SetInviteMailer sets the mailer of invitations. Without one, every
// invitation mail is InviteMailNotConfigured. Call it before the service
// is used.
func (s *Service) SetInviteMailer(m InviteMailer) { s.inviteMailer = m }

// InviteMailStatus tells whether an invitation of memberID can go by mail,
// see InviteMailer.
func (s *Service) InviteMailStatus(ctx context.Context, memberID string) (string, error) {
	if s.inviteMailer == nil {
		return InviteMailNotConfigured, nil
	}
	return s.inviteMailer.InviteMailStatus(ctx, memberID)
}

// SetAddressFromScope sets how AddressFromScope learns whether someone
// who writes members only in departments set the address of a member last
// (vos-core: members.Service.AddressFromScope). Without it the answer is
// false. Call it before the service is used.
func (s *Service) SetAddressFromScope(f func(ctx context.Context, memberID string) (bool, error)) {
	s.addressFromScope = f
}

// AddressFromScope reports whether someone who writes members only in
// departments set the email address of memberID last, see
// SetAddressFromScope.
func (s *Service) AddressFromScope(ctx context.Context, memberID string) (bool, error) {
	if s.addressFromScope == nil {
		return false, nil
	}
	return s.addressFromScope(ctx, memberID)
}

// MailInvite queues the new invitation in for its mail on behalf of the
// account by. Call it only after CreateInvite has committed: whatever
// happens here, the invitation stays valid and its link is shown as
// before. A mail that does not go at once is recorded as invite.mail now;
// a queued one when the mailer is done with it.
func (s *Service) MailInvite(ctx context.Context, by string, in IssuedInvite, lang string) string {
	result := InviteMailNotConfigured
	if s.inviteMailer != nil {
		result = s.inviteMailer.QueueInvite(ctx, InviteMail{InviteID: in.ID, By: by, MemberID: in.MemberID, Link: in.Link,
			ExpiresAt: in.ExpiresAt, Lang: lang})
	}
	if result != InviteMailQueued {
		s.RecordInviteMail(ctx, by, in.MemberID, in.ID, result)
	}
	return result
}

// RecordInviteMail writes the one entry invite.mail with the end result
// of the mail of invitation inviteID, sent for the account by. A failure
// is logged: the mail may be out already.
func (s *Service) RecordInviteMail(ctx context.Context, by, memberID, inviteID, result string) {
	if _, err := s.log.Append(ctx, audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: by},
		Action:  actionInviteMail,
		Target:  audit.Target{Type: memberTargetType, ID: memberID},
		Details: map[string]string{"invite": inviteID, "result": result},
	}); err != nil {
		slog.ErrorContext(ctx, "auth: recording an invitation mail failed", "result", result, "err", err)
	}
}

// InviteOpen reports whether the invitation id with the token in link can
// still be redeemed: not revoked, replaced, redeemed or expired.
func (s *Service) InviteOpen(ctx context.Context, id, link string) (bool, error) {
	_, token, ok := strings.Cut(link, "#")
	if !ok {
		return false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(token)
	if err != nil {
		return false, nil
	}
	want := sha256.Sum256(raw)
	var hash []byte
	err = s.db.QueryRowContext(ctx, `SELECT token_hash FROM invitations WHERE id = ? AND expires_at > ?`, id, formatTime(s.now())).Scan(&hash)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("auth: invite open: %w", err)
	}
	return subtle.ConstantTimeCompare(hash, want[:]) == 1, nil
}

// inviteExists reports whether the invitation id is open, whatever its
// token.
func (s *Service) inviteExists(ctx context.Context, id string) (bool, error) {
	var ok bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM invitations WHERE id = ? AND expires_at > ?)`, id, formatTime(s.now())).Scan(&ok)
	if err != nil {
		return false, fmt.Errorf("auth: invite exists: %w", err)
	}
	return ok, nil
}

// InviteMailResult returns the state of the mail of invitation id (see
// InviteMailer.InviteMailState), InviteMailUnknown for an open invitation
// whose mail the mailer does not remember, and ErrNotFound for any other.
func (s *Service) InviteMailResult(ctx context.Context, id string) (string, time.Time, error) {
	if s.inviteMailer != nil {
		if status, retryAt, ok := s.inviteMailer.InviteMailState(id); ok {
			return status, retryAt, nil
		}
	}
	ok, err := s.inviteExists(ctx, id)
	if err != nil {
		return "", time.Time{}, err
	}
	if !ok {
		return "", time.Time{}, ErrNotFound
	}
	return InviteMailUnknown, time.Time{}, nil
}
