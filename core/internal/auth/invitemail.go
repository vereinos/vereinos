package auth

import (
	"context"
	"log/slog"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// Results of sending an invitation by mail, as the API names them. A
// failed delivery gives one of the codes of mail.SendError instead.
const (
	InviteMailSent            = "sent"
	InviteMailNoAddress       = "no_address"
	InviteMailNotConfigured   = "not_configured"
	InviteMailPasswordMissing = "password_missing"
	InviteMailRateLimited     = "rate_limited"
)

// actionInviteMail records that an invitation was sent by mail, with the
// result only: never address, subject or link.
const actionInviteMail = "invite.mail"

// InviteMailer sends invitation links by mail to the address stored with
// the member (wired in vos-core, see package invitemail). Auth itself
// reads no address.
type InviteMailer interface {
	// InviteMailStatus tells whether an invitation of memberID can go by
	// mail: "" if so, else InviteMailNotConfigured, InviteMailPasswordMissing
	// or InviteMailNoAddress.
	InviteMailStatus(ctx context.Context, memberID string) (string, error)
	// SendInvite sends link, valid until expiresAt, in lang to the member
	// for the account by and returns one of the InviteMail* results or a
	// code of mail.SendError. It logs nothing that names the member, the
	// address or the link.
	SendInvite(ctx context.Context, by, memberID, link string, expiresAt time.Time, lang string) string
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

// MailInvite sends the new invitation in by mail for the account by and
// records the result as invite.mail. Call it only after CreateInvite has
// committed: whatever happens here, the invitation stays valid and its
// link is shown as before.
func (s *Service) MailInvite(ctx context.Context, by string, in IssuedInvite, lang string) string {
	result := InviteMailNotConfigured
	if s.inviteMailer != nil {
		result = s.inviteMailer.SendInvite(ctx, by, in.MemberID, in.Link, in.ExpiresAt, lang)
	}
	if _, err := s.log.Append(ctx, audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: by},
		Action:  actionInviteMail,
		Target:  audit.Target{Type: memberTargetType, ID: in.MemberID},
		Details: map[string]string{"invite": in.ID, "result": result},
	}); err != nil {
		// The mail may be out already; the answer still says what happened.
		slog.ErrorContext(ctx, "auth: recording an invitation mail failed", "result", result, "err", err)
	}
	return result
}
