package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/vereinos/vereinos/core/internal/audit"
)

// Guests (docs/konzept-gastkonten.md): a member sends a one-time link, and
// whoever accepts it gets a guest account, signed in on that device with a
// device session. Package guests keeps links and relations; auth signs the
// guest in and keeps every other way to a session closed to guests (see
// loadSession). Auth does not import package guests: vos-core sets it
// with SetGuests.

// GuestRoutes is the allowlist of the core endpoints a guest reaches, by
// method and pattern, never by prefix. Only their handlers ask for a
// session withGuests (IdentifyGuest, GuestIdentifier, currentGuest); a
// route that is not listed answers a guest as if it had no session.
var GuestRoutes = []string{
	"POST " + Prefix + "/logout",
	"POST " + Prefix + "/logout-all",
	"GET " + Prefix + "/sessions",
	"DELETE " + Prefix + "/sessions/{id}",
	"GET " + Prefix + "/passkeys",
	"POST " + Prefix + "/passkeys/begin",
	"POST " + Prefix + "/passkeys/finish",
	"PATCH " + Prefix + "/passkeys/{id}",
	"DELETE " + Prefix + "/passkeys/{id}",
	"POST " + Prefix + "/reauth/begin",
	"POST " + Prefix + "/reauth/finish",
	"GET " + MePath,
	"PATCH " + MePath,
	"GET " + LanguagePath,
	"PUT " + LanguagePath,
	// Access report (dataexport.Prefix), own report only.
	"POST /api/v1/data-export",
	"GET /api/v1/data-export",
	"DELETE /api/v1/data-export",
	"GET /api/v1/data-export/download",
	// My hosts (guests.HostsPrefix).
	"GET /api/v1/me/hosts",
	"POST /api/v1/me/hosts",
	"DELETE /api/v1/me/hosts/{id}",
	// The top bar (topbar.Prefix).
	"GET /api/v1/topbar",
}

// Kinds of guest links (GuestLinkInfo.Kind).
const (
	GuestLinkInvite = "invite"
	GuestLinkSignIn = "signin"
)

var (
	// ErrGuestsDisabled means the administration has not allowed guests
	// (club.guests_enabled), so no guest link is created or redeemed
	// (HTTP 409).
	ErrGuestsDisabled = errors.New("auth: guests are not allowed")
	// ErrGuestWithoutHost means the guest has no host left, so it stays
	// locked (HTTP 409).
	ErrGuestWithoutHost = errors.New("auth: guest without host")
	// ErrGuestAccount means the account is a guest, which gets no
	// recovery link: its primary host sends a new sign-in link.
	ErrGuestAccount = errors.New("auth: guest account")
)

// GuestLinkInfo is what POST guest-link/peek tells about a valid link.
type GuestLinkInfo struct {
	// Kind is GuestLinkInvite or GuestLinkSignIn.
	Kind string
	// Club is the name of the club.
	Club string
	// Host is the display name of the host's account.
	Host string
	// Guest is the display name of the guest, for a sign-in link only.
	Guest string
}

// GuestAcceptance is what Guests.AcceptTx redeemed.
type GuestAcceptance struct {
	// AccountID is the guest (new for an invitation).
	AccountID string
	// Event is handed back to Guests.Accepted unchanged.
	Event any
}

// Guests is what auth needs from package guests (wired in vos-core).
type Guests interface {
	// Peek checks a guest link without using it up. It returns
	// ErrGuestsDisabled while guests are not allowed and ErrInvalidToken
	// for every link that is unknown, expired or whose host or guest no
	// longer qualifies.
	Peek(ctx context.Context, tokenHash [32]byte) (GuestLinkInfo, error)
	// AcceptTx redeems a guest link in tx, the transaction that then
	// creates the device session: it uses the link up atomically, creates
	// guest and relation for an invitation (displayName is required then)
	// or deletes every session and passkey of the guest for a sign-in
	// link. It returns the errors of Peek and a *ValidationError.
	AcceptTx(ctx context.Context, tx *sql.Tx, tokenHash [32]byte, displayName string) (GuestAcceptance, error)
	// Accepted runs after the transaction of AcceptTx committed, with the
	// label of the new device session (notifications).
	Accepted(ctx context.Context, a GuestAcceptance, device string)
	// PasskeyAdded runs after a guest added a passkey on the device of its
	// session (notifications to its hosts).
	PasskeyAdded(ctx context.Context, accountID, device string)
	// RevokeHostLinks revokes the open links of the member of the account
	// accountID with reason before its roles go (lock of the account). An
	// account without member has none.
	RevokeHostLinks(ctx context.Context, by audit.Actor, accountID, reason string) error
	// AccountLockedTx runs in the transaction that locks the account with
	// reason (DisabledAdmin or DisabledMemberLeft): for a member who left
	// it ends every relation as host and revokes the open links.
	AccountLockedTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, reason string) error
}

// SetGuests wires package guests. Without it the guest-link endpoints
// answer 404 and nothing else changes. Call it before the service is
// used.
func (s *Service) SetGuests(g Guests) { s.guests = g }

// CheckDisplayName trims v and checks it as a display name: 1–64
// characters, at least one letter or digit, no control, format or bidi
// characters. The field of the ValidationError is display_name.
func CheckDisplayName(v string) (string, *ValidationError) { return checkDisplayName(v) }

// AcceptGuestLink redeems a guest link (POST guest-link/accept): in one
// transaction it ends the session of previousToken (any account's, so a
// planted cookie never becomes a session), redeems the link
// (Guests.AcceptTx) and creates a device session for the guest with a new
// token (createDeviceSessionTx). Then Guests.Accepted runs.
func (s *Service) AcceptGuestLink(ctx context.Context, token, displayName, userAgent, previousToken string) (SignIn, error) {
	if s.guests == nil {
		return SignIn{}, ErrNotFound
	}
	hash, ok := hashToken(token)
	if !ok {
		return SignIn{}, ErrInvalidToken
	}
	var a GuestAcceptance
	var in SignIn
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := s.endPrevious(ctx, tx, previousToken); err != nil {
			return err
		}
		var err error
		if a, err = s.guests.AcceptTx(ctx, tx, hash, displayName); err != nil {
			return err
		}
		token, sess, err := s.createDeviceSessionTx(ctx, tx, a.AccountID, userAgent)
		if err != nil {
			return err
		}
		acc, err := scanAccount(tx.QueryRowContext(ctx, selectAccount+` WHERE id = ?`, a.AccountID))
		if err != nil {
			return err
		}
		in = SignIn{Account: acc, Session: sess, Token: token}
		return nil
	})
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		return SignIn{}, verr
	case errors.Is(err, ErrInvalidToken), errors.Is(err, ErrGuestsDisabled), errors.Is(err, ErrGuestLimit):
		return SignIn{}, err
	case err != nil:
		return SignIn{}, fmt.Errorf("auth: accept guest link: %w", err)
	}
	s.guests.Accepted(ctx, a, in.Session.DeviceName)
	return in, nil
}

// PeekGuestLink checks a guest link without using it up (POST
// guest-link/peek).
func (s *Service) PeekGuestLink(ctx context.Context, token string) (GuestLinkInfo, error) {
	if s.guests == nil {
		return GuestLinkInfo{}, ErrNotFound
	}
	hash, ok := hashToken(token)
	if !ok {
		return GuestLinkInfo{}, ErrInvalidToken
	}
	return s.guests.Peek(ctx, hash)
}

// inAppMarkers are the User-Agent markers of the browsers built into
// messengers and social apps, which keep cookies in the app's own store
// (docs/konzept-gastkonten.md, section 4). Only true or false comes out;
// the User-Agent is never stored.
var inAppMarkers = []string{
	"Telegram", "Instagram", "FBAN/", "FBAV/", "FB_IAB", "WhatsApp", "Line/", "Snapchat", "LinkedInApp", "TikTok", "musical_ly", "Signal",
}

// inAppBrowser reports whether ua belongs to a browser built into a
// messenger (allowlist inAppMarkers).
func inAppBrowser(ua string) bool {
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	for _, m := range inAppMarkers {
		if strings.Contains(ua, m) {
			return true
		}
	}
	return false
}

// NewQR returns text as QR code, for the links of package guests.
func NewQR(text string) (QR, error) { return qrCode(text) }

// DeviceName derives the coarse device label such as "Android · Chrome"
// from a User-Agent (allowlist, see deviceName); "" for an unknown device.
func DeviceName(userAgent string) string { return deviceName(userAgent) }

// ErrGuestLimit means a limit of guests and relations is reached
// (package guests; HTTP 409 limit).
var ErrGuestLimit = errors.New("auth: guest limit reached")
