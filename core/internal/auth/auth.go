// Package auth signs administrators in to the core: passkeys (WebAuthn)
// instead of passwords, server-side sessions in a cookie, and the one-time
// setup code that creates the first account. An account may hold several
// passkeys and an authenticator app (TOTP); sensitive changes need a fresh
// confirmation with one of them, and `vos-core recover` issues a link for
// a new passkey to whoever has local access to the server. Further
// accounts come from invitations (see invite.go): a one-time link for a
// member, created by the administration. The CLI signs in with a one-time
// code from a confirmed browser session and sends its session token as
// Bearer (see cli.go). An external OpenID provider the administration
// enabled can sign linked accounts in, but never replaces a factor of the
// account's own; accounts without one are restricted after a few sign-ins
// (see external.go).
//
// Secrets never reach a log or the database in plain form: the database
// holds only SHA-256 of session, recovery and invitation tokens, TOTP secrets
// and the client secrets of external providers encrypted with keys derived
// from core.key, the setup code and the tokens of web terminals (see
// terminal.go) live as hashes in memory and WebAuthn
// challenges, OAuth state, nonce and PKCE verifier only in the in-memory
// ceremony store. The single exception is the setup code line at startup, which is
// the only way to hand the code to the operator; it expires and works only
// once.
//
// The audit log records sign-ins and session changes with the account as
// actor ("user/<id>") and target ("principal/<id>"), so that an access
// request (GDPR Art. 15) finds them by account ID. Without a known account
// (failed sign-in, setup code locked) the actor is "system/auth".
package auth

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Session lifetimes. A session ends after IdleTimeout without activity
// (see Service.activity) or AbsoluteTimeout after sign-in, whichever
// comes first. A device session ("stay signed in on this device", only
// from a passkey sign-in) ends after DeviceIdleTimeout without activity
// or DeviceMaxSinceConfirm after the last confirmation; every
// confirmation moves that end.
const (
	IdleTimeout     = 2 * time.Hour
	AbsoluteTimeout = 12 * time.Hour

	DeviceIdleTimeout     = 90 * 24 * time.Hour
	DeviceMaxSinceConfirm = 180 * 24 * time.Hour
	// DeviceRotateInterval is how often the token of a device session
	// changes (see rotate).
	DeviceRotateInterval = 24 * time.Hour
	// prevTokenGrace is how long the token before a rotation still counts
	// after the new one was used, for requests that were already under way.
	prevTokenGrace = 2 * time.Minute

	// ReauthWindow is how long a confirmation with a passkey or code
	// allows sensitive changes such as adding or removing a factor.
	ReauthWindow = 10 * time.Minute

	// lastSeenInterval limits writes: last_seen_at moves at most this often.
	lastSeenInterval = time.Minute

	tokenBytes     = 32
	maxDisplayName = 64

	// sessionCookie is the name of the session cookie. The __Host- prefix
	// makes browsers insist on Secure, Path=/ and no Domain, so a module
	// host cannot set it for the parent domain. Every allowed public_url is
	// a secure context (https, localhost, <name>.localhost), where browsers
	// accept the prefix.
	sessionCookie = "__Host-vos_session"

	rpDisplayName = "VereinOS"
)

// Audit actions.
const (
	actionSetup           = "auth.setup"
	actionSetupReverted   = "auth.setup_reverted"
	actionPasskeyAdd      = "auth.passkey_add"
	actionPasskeyRemove   = "auth.passkey_remove"
	actionTOTPAdd         = "auth.totp_add"
	actionTOTPRemove      = "auth.totp_remove"
	actionReauth          = "auth.reauth"
	actionReauthFailed    = "auth.reauth_failed"
	actionRecoverIssued   = "auth.recover_issued"
	actionRecoverUsed     = "auth.recover_used"
	actionLogin           = "auth.login"
	actionLoginFailed     = "auth.login_failed"
	actionLogout          = "auth.logout"
	actionLogoutAll       = "auth.logout_all"
	actionSessionRevoke   = "auth.session_revoke"
	actionSessionReuse    = "auth.session_reuse"
	actionBootstrapLocked = "auth.bootstrap_locked"

	systemActorID = "auth"
	targetType    = "principal"
)

// Reasons recorded with auth.login_failed.
const (
	reasonCeremony          = "ceremony"
	reasonMalformed         = "malformed"
	reasonUnknownCredential = "unknown_credential"
	reasonVerification      = "verification"
	reasonSignCount         = "sign_count"
	reasonTOTPInvalid       = "totp_invalid"
	reasonTOTPReplay        = "totp_replay"
	reasonTOTPLocked        = "totp_locked"
)

var (
	// ErrSetupDone means an account exists, so setup is closed (HTTP 409).
	ErrSetupDone = errors.New("auth: setup is already done")
	// ErrInvalidCode means the setup code is wrong, expired, used up or
	// locked after too many failures (HTTP 401).
	ErrInvalidCode = errors.New("auth: invalid setup code")
	// ErrCeremony means the ceremony is unknown, expired, already used or
	// of the wrong kind (HTTP 401).
	ErrCeremony = errors.New("auth: unknown or expired ceremony")
	// ErrVerification means the passkey response did not verify (HTTP 401).
	ErrVerification = errors.New("auth: passkey verification failed")
	// ErrBusy means too many ceremonies are open (HTTP 503).
	ErrBusy = errors.New("auth: too many open ceremonies")
	// ErrNotFound means there is no such session, passkey or TOTP of the
	// account (HTTP 404).
	ErrNotFound = errors.New("auth: not found")
	// ErrReauthRequired means the session was not confirmed within
	// ReauthWindow (HTTP 403).
	ErrReauthRequired = errors.New("auth: fresh confirmation required")
	// ErrLastPasskey means the passkey is the account's last way to sign
	// in (HTTP 409).
	ErrLastPasskey = errors.New("auth: last passkey of the account")
	// ErrTooManyPasskeys means the account holds MaxPasskeys (HTTP 409).
	ErrTooManyPasskeys = errors.New("auth: too many passkeys")
	// ErrPasskeyExists means the passkey is registered already (HTTP 409).
	ErrPasskeyExists = errors.New("auth: passkey already registered")
	// ErrTOTPExists means the account has TOTP already (HTTP 409).
	ErrTOTPExists = errors.New("auth: totp already set up")
	// ErrNoTOTP means the account has no TOTP to confirm with (HTTP 409).
	ErrNoTOTP = errors.New("auth: totp not set up")
	// ErrNoPasskey means the account has no passkey to confirm with (HTTP
	// 409).
	ErrNoPasskey = errors.New("auth: no passkey")
	// ErrTOTPInvalid means the code is wrong (HTTP 401).
	ErrTOTPInvalid = errors.New("auth: invalid totp code")
	// ErrTOTPReplay means the code's time step was used already (HTTP 401).
	ErrTOTPReplay = errors.New("auth: totp code used already")
	// ErrTOTPLocked means too many wrong codes (HTTP 429).
	ErrTOTPLocked = errors.New("auth: totp locked after too many wrong codes")
	// ErrInvalidToken means the recovery or invitation token is unknown,
	// expired, used or revoked (HTTP 401).
	ErrInvalidToken = errors.New("auth: invalid or expired token")
)

// ValidationError lists invalid input fields with a code each, never the
// rejected values.
type ValidationError struct {
	Fields map[string]string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("auth: invalid input in %d field(s)", len(e.Fields))
}

// Options configures a Service.
type Options struct {
	// PublicURL is the address users open in the browser (see
	// config.ParsePublicURL). It sets WebAuthn origin, RP ID and cookie name.
	PublicURL string
	// Key is the core key (KeySize bytes, see LoadKey). The key for TOTP
	// secrets is derived from it.
	Key []byte
	// FirstAccountHook runs after the first account was created, e.g. to
	// make it an admin. If it fails, the account is deleted again.
	FirstAccountHook func(ctx context.Context, accountID string) error
	// RecoveredHook runs after an account got a new passkey through a
	// recovery link, e.g. to make it an admin when no account is one.
	RecoveredHook func(ctx context.Context, accountID string) error
	// LoggedOutAllHook runs after LogoutAll ended every session of an
	// account, e.g. to delete its push devices. It runs even when the
	// caller stopped waiting; an error is logged (without the account) and
	// neither undoes nor fails the logout.
	LoggedOutAllHook func(ctx context.Context, accountID string) error
	// Roles withdraws the roles of an account before it is locked or
	// deleted and gives remembered roles back on unlock. Without it, Lock,
	// Unlock, DeleteAccount and LockLeftMembers fail.
	Roles RoleManager
	// ExternalHTTPClient talks to external sign-in providers; nil (the
	// production setting) means the client of extoidc that connects to
	// public addresses only. Tests set it for their provider on 127.0.0.1.
	// Either way requests are https only, limited in time and size and
	// follow no redirects (see package extoidc).
	ExternalHTTPClient *http.Client
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger receives the setup code line; nil means slog.Default().
	Logger *slog.Logger
}

// Account is a sign-in account.
type Account struct {
	ID          string
	DisplayName string
	CreatedAt   time.Time
	// MemberID is the member the account belongs to, "" for none (the
	// first account and accounts from before invitations).
	MemberID string
	// DisabledAt is when the account was locked, zero while it is active.
	DisabledAt time.Time
	// DisabledReason is why it is locked (DisabledAdmin or
	// DisabledMemberLeft), "" while it is active.
	DisabledReason string
	// MemberLeftOn is the leaving date of the member (YYYY-MM-DD), also
	// one that lies ahead or long past; "" without a member or date. It is
	// read from members on every load, never stored with the account.
	MemberLeftOn string
	// Language is the language the holder chose (one of i18n.Codes), ""
	// until they choose one.
	Language string
	// LockedRoles are the roles remembered when the administration locked
	// the account, sorted; filled only by Accounts, AccountOfMember, Lock
	// and Unlock.
	LockedRoles []string
	// Kind is KindRegular or KindGuest (docs/konzept-gastkonten.md).
	Kind string
	// HostCount is the number of hosts of a guest; filled only by
	// Accounts.
	HostCount int
	// memberErased: the account is active and its member was erased
	// (accounts.member_erased_at); LockLeftMembers locks it once another
	// account holds admin.
	memberErased bool
}

// Session is a server-side session.
type Session struct {
	ID         string
	AccountID  string
	CreatedAt  time.Time
	LastSeenAt time.Time
	ExpiresAt  time.Time
	// VerifiedAt is the last confirmation with a passkey or code, or the
	// external sign-in of an account without a factor.
	VerifiedAt time.Time
	// Remember marks a device session (see DeviceIdleTimeout).
	Remember bool
	// DeviceName is the coarse label of the device (see deviceName), ""
	// for an unknown one or a normal session.
	DeviceName string
	// rotatedAt is the last rotation of the token of a device session.
	rotatedAt time.Time
	// hasPrev: a token from before the last rotation still exists.
	hasPrev bool
	// prevValidUntil ends the grace of that token; zero while the new
	// token has not been used.
	prevValidUntil time.Time
	// viaPrev: the request came with the token from before the rotation.
	viaPrev bool
	// guest: the session belongs to a guest account; read from the
	// database by loadSession, never from the request.
	guest bool
	// factors is filled by Service.session for the request's session.
	factors factorState
}

// factorState is what the duty of a second factor needs to know about the
// account of a session.
type factorState struct {
	// none: the account has neither passkey nor authenticator app.
	none bool
	// logins counts its external sign-ins without a factor.
	logins int
	// admin: the account holds the admin role (only looked up for none).
	admin bool
	// guest: the account is a guest, whose device session is its way in
	// and which never has to set up a factor.
	guest bool
}

// restricted reports whether the session may do nothing but set up a
// factor and sign out: an account without a factor that is admin or has
// signed in more than MaxFactorlessLogins times without one. A guest is
// never restricted (a guest is never admin either, migration 0042).
func (f factorState) restricted() bool {
	return f.none && !f.guest && (f.admin || f.logins > MaxFactorlessLogins)
}

// Service signs accounts in and keeps their sessions. It is safe for
// concurrent use.
type Service struct {
	st        *store.Store
	db        *sql.DB
	log       *audit.Log
	wa        *webauthn.WebAuthn
	origin    string
	host      string
	hook      func(ctx context.Context, accountID string) error
	recovered func(ctx context.Context, accountID string) error
	loggedOut func(ctx context.Context, accountID string) error
	// beforeDelete runs in the transaction of a final deletion, see
	// SetBeforeAccountDelete.
	beforeDelete func(ctx context.Context, tx *sql.Tx, accountID, reason string) error
	roles        RoleManager
	now          func() time.Time
	ceremonies   *ceremonies
	totpAEAD     cipher.AEAD
	totpLimit    *totpLimiter
	ext          *extProviders
	fails        *failCounter
	// undecryptable warns once if a TOTP secret does not decrypt.
	undecryptable sync.Once
	// boot is nil when an account existed at startup.
	boot *bootstrap
	// terms holds the tokens of open web terminals (terminal.go).
	terms terminalTokens
	// guests redeems guest links (SetGuests); nil without guests.
	guests Guests
	// groupRoles checks the roles a member reaches through groups, see
	// SetGroupRoleCheck.
	groupRoles GroupRoleCheck
	// inviteRoles checks and assigns the roles of invitations, see
	// SetInviteRoles.
	inviteRoles InviteRoles
	// inviteMailer sends invitations by mail, see SetInviteMailer.
	inviteMailer InviteMailer
	// addressFromScope backs AddressFromScope, see SetAddressFromScope.
	addressFromScope func(ctx context.Context, memberID string) (bool, error)
}

// New returns a Service. If no account exists yet, it creates a setup code
// and writes it once to the logger at warning level.
func New(st *store.Store, log *audit.Log, opts Options) (*Service, error) {
	if st == nil || log == nil {
		return nil, errors.New("auth: store and audit log are required")
	}
	u, err := config.ParsePublicURL(opts.PublicURL)
	if err != nil {
		return nil, fmt.Errorf("auth: public_url %q %w", opts.PublicURL, err)
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	aead, err := newTOTPCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	extAEAD, err := newExternalCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	origin := u.String()
	requireRK := true
	wa, err := webauthn.New(&webauthn.Config{
		RPID:                  u.Hostname(),
		RPDisplayName:         rpDisplayName,
		RPOrigins:             []string{origin},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			RequireResidentKey: &requireRK,
			ResidentKey:        protocol.ResidentKeyRequirementRequired,
			UserVerification:   protocol.VerificationRequired,
		},
	})
	if err != nil {
		return nil, fmt.Errorf("auth: webauthn: %w", err)
	}
	s := &Service{
		st:         st,
		db:         st.DB(),
		log:        log,
		wa:         wa,
		origin:     origin,
		host:       u.Hostname(),
		hook:       opts.FirstAccountHook,
		recovered:  opts.RecoveredHook,
		loggedOut:  opts.LoggedOutAllHook,
		roles:      opts.Roles,
		now:        now,
		ceremonies: newCeremonies(),
		totpAEAD:   aead,
		totpLimit:  newTOTPLimiter(),
		ext:        newExtProviders(extAEAD, opts.ExternalHTTPClient, now),
		fails:      newFailCounter(),
	}
	exists, err := s.hasAccount(context.Background())
	if err != nil {
		return nil, err
	}
	if !exists {
		var code string
		s.boot, code = newBootstrap(now())
		// The only place a secret is logged, see the package doc.
		logger.Warn("vos-core: no administrator account yet. Open the setup page and enter this one-time code; it is valid for 60 minutes and once. After expiry, restart vos-core for a new code.",
			"url", origin+"/einrichten", "code", code)
	}
	return s, nil
}

func (s *Service) hasAccount(ctx context.Context) (bool, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts)`).Scan(&n); err != nil {
		return false, fmt.Errorf("auth: count accounts: %w", err)
	}
	return n == 1, nil
}

// SetupRequired reports whether no account exists yet.
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	exists, err := s.hasAccount(ctx)
	return !exists, err
}

// Identify returns the account of the request's session as principal,
// Fresh while the session is within ReauthWindow (never for an account
// without a factor) and with the session's sign-in time. It returns
// access.ErrUnauthenticated without a valid session, for a session of a
// guest, for a session that is restricted to setting up a second factor
// and for an unsafe method from a foreign origin, and a wrapped error if
// the database fails.
func (s *Service) Identify(r *http.Request) (access.Principal, error) {
	return s.identify(r, regularOnly)
}

// IdentifyGuest is Identify that accepts a session of a guest as well
// (access.Principal.Guest). Only the handlers of the guest allowlist
// (GuestRoutes) call it; everything else stays closed to guests.
func (s *Service) IdentifyGuest(r *http.Request) (access.Principal, error) {
	return s.identify(r, withGuests)
}

func (s *Service) identify(r *http.Request, scope sessionScope) (access.Principal, error) {
	sess, err := s.findSessionScope(r, scope)
	if err != nil {
		return access.Principal{}, err
	}
	if sess.factors.restricted() {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: sess.AccountID, Fresh: s.fresh(sess), SignedInAt: sess.CreatedAt, Guest: sess.guest}, nil
}

// GuestIdentifier is the identifier of the handlers on the guest
// allowlist (GuestRoutes): it accepts guests (IdentifyGuest).
func (s *Service) GuestIdentifier() access.Identifier { return guestIdentifier{s} }

type guestIdentifier struct{ s *Service }

func (g guestIdentifier) Identify(r *http.Request) (access.Principal, error) {
	return g.s.IdentifyGuest(r)
}

// sessionScope says whether a session of a guest counts. The default of
// every way to a session is regularOnly: a guest reaches only what asks
// for withGuests (docs/konzept-gastkonten.md, "fail-closed").
type sessionScope int

const (
	regularOnly sessionScope = iota
	withGuests
)

// findSession finds the valid session of r, never one of a guest (see
// findSessionScope).
func (s *Service) findSession(r *http.Request) (Session, error) {
	return s.findSessionScope(r, regularOnly)
}

// findSessionScope finds the valid session of r, refreshes last_seen_at if r
// counts as activity (see activity) and fills its factor state: one query
// for factors and count, the roles only for an account without a factor.
// A request that is no activity is checked against both timeouts all the
// same; it only leaves last_seen_at alone. On core.sock of a terminal
// (see WithTerminal) only the terminal token counts (terminalSession). A
// session of a guest counts only with scope withGuests; otherwise it is
// access.ErrUnauthenticated before anything moves.
func (s *Service) findSessionScope(r *http.Request, scope sessionScope) (Session, error) {
	if unsafeMethod(r.Method) && !s.sameOrigin(r) {
		return Session{}, access.ErrUnauthenticated
	}
	if tid, ok := TerminalOf(r.Context()); ok {
		return s.terminalSession(r, tid)
	}
	token, ok := s.requestToken(r)
	if !ok {
		return Session{}, access.ErrUnauthenticated
	}
	hash, ok := hashToken(token)
	if !ok {
		return Session{}, access.ErrUnauthenticated
	}
	ctx := r.Context()
	sess, err := s.loadSession(ctx, scope, `s.token_hash = ?`, hash[:])
	if errors.Is(err, access.ErrUnauthenticated) {
		// Only a device session has a previous token; the index holds
		// just those rows.
		if sess, err = s.loadSession(ctx, scope, `s.prev_token_hash = ?`, hash[:]); err == nil {
			sess.viaPrev = true
		}
	}
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	if err := s.checkPrevToken(ctx, &sess, now); err != nil {
		return Session{}, err
	}
	active := s.activity(r, sess)
	if active && now.Sub(sess.LastSeenAt) >= lastSeenInterval {
		if _, err := s.db.ExecContext(ctx, `UPDATE sessions SET last_seen_at = ? WHERE id = ?`, formatTime(now), sess.ID); err != nil {
			return Session{}, fmt.Errorf("auth: identify: %w", err)
		}
		sess.LastSeenAt = now.UTC().Truncate(time.Second)
	}
	// A Bearer token (the CLI) never belongs to a device session; only a
	// cookie can be replaced in the answer.
	if active && len(r.Header.Values("Authorization")) == 0 {
		if err := s.rotate(r, &sess, hash, now); err != nil {
			return Session{}, err
		}
	}
	return sess, nil
}

// loadSession loads the session that matches where (a condition on
// sessions s) if it is valid and its account active, with its factor
// state. It returns access.ErrUnauthenticated if there is none and, unless
// scope is withGuests, for the session of a guest: this is the one place
// that keeps guests out of every way to a session (Identify,
// CurrentSession, CheckSession, the handlers of the sign-in API and the
// terminal).
func (s *Service) loadSession(ctx context.Context, scope sessionScope, where string, args ...any) (Session, error) {
	// Locking deletes the sessions as well; the condition holds even if a
	// session was left behind.
	var hasFactor bool
	var logins int
	var kind string
	sess, err := scanSession(s.db.QueryRowContext(ctx,
		`SELECT `+sessionColumns+`,
		        EXISTS (SELECT 1 FROM passkeys p WHERE p.account_id = s.account_id)
		        OR EXISTS (SELECT 1 FROM totp t WHERE t.account_id = s.account_id),
		        a.factorless_logins, a.kind
		 FROM sessions s JOIN accounts a ON a.id = s.account_id
		 WHERE `+where+` AND a.disabled_at IS NULL`, args...), &hasFactor, &logins, &kind)
	if errors.Is(err, sql.ErrNoRows) {
		return Session{}, access.ErrUnauthenticated
	}
	if err != nil {
		return Session{}, fmt.Errorf("auth: identify: %w", err)
	}
	sess.guest = kind != KindRegular
	if sess.guest && scope != withGuests {
		return Session{}, access.ErrUnauthenticated
	}
	if !s.valid(sess, s.now()) {
		return Session{}, access.ErrUnauthenticated
	}
	sess.factors = factorState{none: !hasFactor, logins: logins, guest: sess.guest}
	if sess.factors.none && !sess.guest {
		if sess.factors.admin, err = s.isAdmin(ctx, sess.AccountID); err != nil {
			return Session{}, fmt.Errorf("auth: identify: %w", err)
		}
	}
	return sess, nil
}

// requestToken returns the session token of r: from an Authorization
// header with the Bearer scheme (the CLI) or else from the cookie. With
// an Authorization header only that header counts, so a broken token is
// never covered by a cookie. Browsers do not add the header by themselves,
// so it is no way around the origin check.
func (s *Service) requestToken(r *http.Request) (string, bool) {
	if hs := r.Header.Values("Authorization"); len(hs) > 0 {
		const scheme = "Bearer "
		h := hs[0]
		if len(hs) != 1 || len(h) <= len(scheme) || !strings.EqualFold(h[:len(scheme)], scheme) {
			return "", false
		}
		return strings.TrimSpace(h[len(scheme):]), true
	}
	return singleCookie(r, sessionCookie)
}

// singleCookie returns the value of the one cookie called name. More than
// one counts as none: the browser sends them all and the order says
// nothing about who set which, so a planted cookie could otherwise shadow
// or replace the real one.
func singleCookie(r *http.Request, name string) (string, bool) {
	cs := r.CookiesNamed(name)
	if len(cs) != 1 {
		return "", false
	}
	return cs[0].Value, true
}

func (s *Service) valid(sess Session, now time.Time) bool {
	return now.Before(sess.End())
}

// idleTimeout is how long the session lasts without activity.
func (sess Session) idleTimeout() time.Duration {
	if sess.Remember {
		return DeviceIdleTimeout
	}
	return IdleTimeout
}

// End is when the session ends unless there is activity before: the
// earlier of the idle timeout from LastSeenAt and ExpiresAt.
func (sess Session) End() time.Time {
	if idle := sess.LastSeenAt.Add(sess.idleTimeout()); idle.Before(sess.ExpiresAt) {
		return idle
	}
	return sess.ExpiresAt
}

// cookieExpires is when the cookie of the session expires. A normal
// session keeps its cookie until ExpiresAt, as activity holds off its idle
// timeout without a new cookie. A device session gets a new cookie with
// every rotation, so its cookie ends with End.
func (sess Session) cookieExpires() time.Time {
	if sess.Remember {
		return sess.End()
	}
	return sess.ExpiresAt
}

// sameOrigin is the CSRF check for unsafe methods: the Origin header must
// be the public origin. Without Origin, Sec-Fetch-Site must say
// same-origin. Without both, the request does not come from a browser
// that could be abused cross-site and is allowed.
func (s *Service) sameOrigin(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" {
		return o == s.origin
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin"
	}
	return true
}

// activity reports whether r counts as activity of its session, that is
// whether it may move last_seen_at and so hold off IdleTimeout. Only the
// person counts: requests of the core's own pages (Sec-Fetch-Site
// same-origin), navigations the person started (none: address bar or
// bookmark, which no page can cause) and clients without a browser such
// as the CLI. Requests that another page causes (same-site, cross-site or
// any other value) do not, so an open module tab cannot keep the core
// session alive with fetch, <img> or a jump to /oidc/authorize. Without
// Sec-Fetch-Site (old browsers, the CLI) a foreign Origin still marks a
// request of another page.
//
// A device session also counts a top-level navigation of a module of the
// same site to /oidc/authorize (see moduleRenewal): whoever uses only a
// module from the home screen stays signed in. DeviceMaxSinceConfirm
// still ends such a session.
func (s *Service) activity(r *http.Request, sess Session) bool {
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" {
		return site == "same-origin" || site == "none" || sess.Remember && moduleRenewal(r)
	}
	o := r.Header.Get("Origin")
	return o == "" || o == s.origin
}

// moduleRenewal reports whether r is a top-level navigation from the same
// site to the authorization endpoint, as a module causes it to renew its
// own session. fetch, <img>, frames and other sites never match.
func moduleRenewal(r *http.Request) bool {
	h := r.Header
	site := h.Get("Sec-Fetch-Site")
	return r.Method == http.MethodGet && r.URL.Path == oidc.AuthorizePath &&
		h.Get("Sec-Fetch-Mode") == "navigate" && h.Get("Sec-Fetch-Dest") == "document" &&
		(site == "same-site" || site == "same-origin")
}

func unsafeMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return false
	}
	return true
}

// Account returns the account with id.
func (s *Service) Account(ctx context.Context, id string) (Account, error) {
	a, err := scanAccount(s.db.QueryRowContext(ctx, selectAccount+` WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("auth: account: %w", err)
	}
	return a, nil
}

// AccountOfMember returns the account of the member memberID with its
// remembered roles (LockedRoles), ErrNotFound if the member has none.
func (s *Service) AccountOfMember(ctx context.Context, memberID string) (Account, error) {
	a, err := scanAccount(s.db.QueryRowContext(ctx, selectAccount+` WHERE member_id = ?`, memberID))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("auth: account of member: %w", err)
	}
	if a.LockedRoles, err = s.lockedRoles(ctx, a.ID); err != nil {
		return Account{}, err
	}
	return a, nil
}

const selectAccount = `SELECT id, display_name, created_at, member_id, disabled_at, disabled_reason, member_erased_at IS NOT NULL,
	language, ` + selectMemberLeftOn + `, kind FROM accounts`

// selectMemberLeftOn is the leaving date of an account's member, as a
// column of a query on accounts. It reads only left_on of members.
const selectMemberLeftOn = `(SELECT m.left_on FROM members m WHERE m.id = accounts.member_id)`

func scanAccount(sc scanner) (Account, error) {
	var a Account
	var created string
	var member, disabledAt, reason, language, leftOn sql.NullString
	if err := sc.Scan(&a.ID, &a.DisplayName, &created, &member, &disabledAt, &reason, &a.memberErased, &language, &leftOn, &a.Kind); err != nil {
		return Account{}, err
	}
	a.Language = language.String
	a.MemberID = member.String
	a.MemberLeftOn = leftOn.String
	a.DisabledReason = reason.String
	var err error
	if a.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
		return Account{}, fmt.Errorf("account %s: created_at: %w", a.ID, err)
	}
	if disabledAt.Valid {
		if a.DisabledAt, err = time.Parse(time.RFC3339, disabledAt.String); err != nil {
			return Account{}, fmt.Errorf("account %s: disabled_at: %w", a.ID, err)
		}
	}
	return a, nil
}

// Disabled reports whether the account is locked.
func (a Account) Disabled() bool { return a.DisabledReason != "" }

// Guest reports whether the account is a guest.
func (a Account) Guest() bool { return a.Kind == KindGuest }

// Kinds of accounts (accounts.kind, migration 0042).
const (
	KindRegular = "regular"
	// KindGuest: an account from a guest link, without member, role or
	// duty of a factor, that exists only through its relations to members
	// (docs/konzept-gastkonten.md).
	KindGuest = "guest"
)

// MemberErased reports whether the member of the account was erased while
// the account stayed active (the last admin, see LockLeftMembers).
func (a Account) MemberErased() bool { return a.memberErased }

// PurgeExpired deletes sessions past their idle or absolute timeout,
// expired recovery tokens and expired invitations, and the accounts that
// were locked because their member left once the member is erased
// (account.delete with reason member_erased, actor system/accounts). It
// returns how many rows in all. vos-core runs it after the members purge,
// so an account goes in the same run as its member.
func (s *Service) PurgeExpired(ctx context.Context) (int, error) {
	now := s.now()
	var sessions, tokens, invites int64
	var accounts int
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE expires_at <= ?
			 OR remember = 0 AND last_seen_at <= ? OR remember = 1 AND last_seen_at <= ?`,
			formatTime(now), formatTime(now.Add(-IdleTimeout)), formatTime(now.Add(-DeviceIdleTimeout)))
		if err != nil {
			return err
		}
		if sessions, err = res.RowsAffected(); err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx, `DELETE FROM recovery_tokens WHERE expires_at <= ?`, formatTime(now))
		if err != nil {
			return err
		}
		if tokens, err = res.RowsAffected(); err != nil {
			return err
		}
		res, err = tx.ExecContext(ctx, `DELETE FROM invitations WHERE expires_at <= ?`, formatTime(now))
		if err != nil {
			return err
		}
		if invites, err = res.RowsAffected(); err != nil {
			return err
		}
		accounts, err = s.deleteErased(ctx, tx)
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("auth: purge sessions: %w", err)
	}
	slog.InfoContext(ctx, "auth: expired sessions, recovery tokens and invitations purged",
		"sessions", sessions, "recovery_tokens", tokens, "invitations", invites, "accounts", accounts)
	return int(sessions+tokens+invites) + accounts, nil
}

// deleteErased deletes the accounts locked because their member left whose
// member is gone (member_id set to NULL by the erasure), with reason
// member_erased and the hook of SetBeforeAccountDelete. They have had no
// roles since they were locked (trigger accounts_no_lock_with_roles). A
// guest without host is locked with member_left as well and never has a
// member; it is no erased member's account and goes only 7 days after its
// last relation (guests.Service.Purge).
func (s *Service) deleteErased(ctx context.Context, tx *sql.Tx) (int, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id FROM accounts WHERE disabled_reason = ? AND member_id IS NULL AND kind = ? ORDER BY id`,
		DisabledMemberLeft, KindRegular)
	if err != nil {
		return 0, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	for _, id := range ids {
		if err := s.beforeDeleteTx(ctx, tx, id, reasonMemberErased); err != nil {
			return 0, err
		}
		if err := s.deleteAccountTx(ctx, tx, systemAccounts, id, reasonMemberErased); err != nil {
			return 0, err
		}
	}
	return len(ids), nil
}

// ListSessions returns the valid sessions of an account, newest first.
func (s *Service) ListSessions(ctx context.Context, accountID string) ([]Session, error) {
	rows, err := s.db.QueryContext(ctx, selectSession+` WHERE s.account_id = ? ORDER BY s.created_at DESC, s.id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("auth: list sessions: %w", err)
	}
	defer rows.Close()
	now := s.now()
	var out []Session
	for rows.Next() {
		sess, err := scanSession(rows)
		if err != nil {
			return nil, fmt.Errorf("auth: list sessions: %w", err)
		}
		if s.valid(sess, now) {
			out = append(out, sess)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list sessions: %w", err)
	}
	return out, nil
}

// Logout ends one session.
func (s *Service) Logout(ctx context.Context, sess Session) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ?`, sess.ID); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionLogout, nil))
		return err
	})
	if err != nil {
		return fmt.Errorf("auth: logout: %w", err)
	}
	return nil
}

// LogoutAll ends every session of an account and returns how many. Then
// LoggedOutAllHook runs; its error is logged, not returned.
func (s *Service) LogoutAll(ctx context.Context, accountID string) (int, error) {
	var n int64
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE account_id = ?`, accountID)
		if err != nil {
			return err
		}
		if n, err = res.RowsAffected(); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(accountID, actionLogoutAll, map[string]string{"count": strconv.FormatInt(n, 10)}))
		return err
	})
	if err != nil {
		return 0, fmt.Errorf("auth: logout all: %w", err)
	}
	if s.loggedOut != nil {
		if err := s.loggedOut(context.WithoutCancel(ctx), accountID); err != nil {
			slog.WarnContext(ctx, "auth: the sessions are ended, but the logged-out-all hook failed", "err", err)
		}
	}
	return int(n), nil
}

// RevokeSession ends one session of an account. A session of another
// account counts as not found.
func (s *Service) RevokeSession(ctx context.Context, accountID, sessionID string) error {
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `DELETE FROM sessions WHERE id = ? AND account_id = ?`, sessionID, accountID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(accountID, actionSessionRevoke, map[string]string{"session": sessionID}))
		return err
	})
	if err != nil {
		return fmt.Errorf("auth: revoke session: %w", err)
	}
	return nil
}

// issue creates a session for accountID inside tx and returns its token.
// Every way to a session (setup, passkey sign-in, recovery) is a
// confirmation, so the session starts fresh.
func (s *Service) issue(ctx context.Context, tx *sql.Tx, accountID string) (string, Session, error) {
	return s.issueVerified(ctx, tx, accountID, s.now())
}

// issueVerified creates a session like issue whose last confirmation was
// at verified, which is never later than now.
func (s *Service) issueVerified(ctx context.Context, tx *sql.Tx, accountID string, verified time.Time) (string, Session, error) {
	return s.insertSession(ctx, tx, accountID, verified, false, "")
}

// issueDevice creates a device session (see DeviceIdleTimeout), confirmed
// now, for the device called device (see deviceName).
func (s *Service) issueDevice(ctx context.Context, tx *sql.Tx, accountID, device string) (string, Session, error) {
	return s.insertSession(ctx, tx, accountID, s.now(), true, device)
}

// createDeviceSessionTx is the second way to a device session besides a
// passkey sign-in (login/finish): redeeming a guest link
// (POST /api/v1/auth/guest-link/accept, its only caller). It always issues
// a new token, confirmed now, so DeviceMaxSinceConfirm counts from the
// redemption, without exception for guests.
func (s *Service) createDeviceSessionTx(ctx context.Context, tx *sql.Tx, accountID, userAgent string) (string, Session, error) {
	return s.issueDevice(ctx, tx, accountID, deviceName(userAgent))
}

func (s *Service) insertSession(ctx context.Context, tx *sql.Tx, accountID string, verified time.Time, remember bool, device string) (string, Session, error) {
	token, hash := newToken()
	now := s.now().UTC().Truncate(time.Second)
	if verified = verified.UTC().Truncate(time.Second); verified.After(now) {
		verified = now
	}
	sess := Session{ID: newID(), AccountID: accountID, CreatedAt: now, LastSeenAt: now, ExpiresAt: now.Add(AbsoluteTimeout), VerifiedAt: verified}
	rotated := ""
	if remember {
		sess.Remember, sess.DeviceName, sess.rotatedAt = true, device, now
		sess.ExpiresAt = verified.Add(DeviceMaxSinceConfirm)
		rotated = formatTime(now)
	}
	_, err := tx.ExecContext(ctx,
		`INSERT INTO sessions (id, token_hash, account_id, created_at, last_seen_at, expires_at, verified_at, remember, device_name, rotated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		sess.ID, hash[:], accountID, formatTime(now), formatTime(now), formatTime(sess.ExpiresAt), formatTime(verified),
		boolInt(remember), device, rotated)
	if err != nil {
		return "", Session{}, err
	}
	return token, sess, nil
}

// newToken returns a new session token and its SHA-256.
func newToken() (string, [32]byte) {
	var raw [tokenBytes]byte
	_, _ = rand.Read(raw[:]) // never fails; crashes the program if the OS has no randomness
	return base64.RawURLEncoding.EncodeToString(raw[:]), sha256.Sum256(raw[:])
}

// hashToken decodes a cookie value and returns the SHA-256 of the token.
func hashToken(v string) ([32]byte, bool) {
	if len(v) != base64.RawURLEncoding.EncodedLen(tokenBytes) {
		return [32]byte{}, false
	}
	raw, err := base64.RawURLEncoding.DecodeString(v)
	if err != nil || len(raw) != tokenBytes {
		return [32]byte{}, false
	}
	return sha256.Sum256(raw), true
}

// Cookie returns the session cookie for token.
func (s *Service) cookie(token string, expires time.Time) *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   max(1, int(expires.Sub(s.now()).Seconds())),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// clearCookie returns a cookie that deletes the session cookie.
func (s *Service) clearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     sessionCookie,
		Path:     "/",
		MaxAge:   -1,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// sessionColumns are the columns of a session s that scanSession reads.
const sessionColumns = `s.id, s.account_id, s.created_at, s.last_seen_at, s.expires_at, s.verified_at,
	s.remember, s.device_name, s.rotated_at, s.prev_token_hash IS NOT NULL, s.prev_valid_until`

const selectSession = `SELECT ` + sessionColumns + ` FROM sessions s`

type scanner interface{ Scan(dest ...any) error }

// scanSession reads sessionColumns and then extra.
func scanSession(sc scanner, extra ...any) (Session, error) {
	var sess Session
	var created, seen, expires, verified, rotated, prevUntil string
	if err := sc.Scan(append([]any{&sess.ID, &sess.AccountID, &created, &seen, &expires, &verified,
		&sess.Remember, &sess.DeviceName, &rotated, &sess.hasPrev, &prevUntil}, extra...)...); err != nil {
		return Session{}, err
	}
	var err error
	for _, f := range []struct {
		dst      *time.Time
		src      string
		optional bool
	}{{&sess.CreatedAt, created, false}, {&sess.LastSeenAt, seen, false}, {&sess.ExpiresAt, expires, false},
		{&sess.VerifiedAt, verified, false}, {&sess.rotatedAt, rotated, true}, {&sess.prevValidUntil, prevUntil, true}} {
		if f.optional && f.src == "" {
			continue
		}
		if *f.dst, err = time.Parse(time.RFC3339, f.src); err != nil {
			return Session{}, fmt.Errorf("session %s: %w", sess.ID, err)
		}
	}
	return sess, nil
}

// checkDisplayName trims v and checks it: 1–64 characters, at least one
// letter or digit, no control or invisible format characters.
func checkDisplayName(v string) (string, *ValidationError) {
	return checkName("display_name", v, true)
}

// checkPasskeyName checks a passkey name like a display name, but allows
// an empty one.
func checkPasskeyName(v string) (string, *ValidationError) {
	return checkName("name", v, false)
}

func checkName(field, v string, required bool) (string, *ValidationError) {
	v = strings.TrimSpace(v)
	var code string
	switch {
	case v == "" && !required:
		return "", nil
	case v == "":
		code = "required"
	case !utf8.ValidString(v) || strings.ContainsFunc(v, forbiddenRune) ||
		!strings.ContainsFunc(v, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }):
		code = "invalid_chars"
	case utf8.RuneCountInString(v) > maxDisplayName:
		code = "too_long"
	default:
		return v, nil
	}
	return "", &ValidationError{Fields: map[string]string{field: code}}
}

// forbiddenRune rejects control characters, line and paragraph separators
// and invisible format characters except the joiners some scripts need.
func forbiddenRune(r rune) bool {
	switch {
	case r == '‌', r == '‍':
		return false
	case unicode.IsControl(r), unicode.In(r, unicode.Zl, unicode.Zp, unicode.Cf):
		return true
	}
	return false
}

func userEntry(accountID, action string, details map[string]string) audit.Entry {
	return audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: accountID},
		Action:  action,
		Target:  audit.Target{Type: targetType, ID: accountID},
		Details: details,
	}
}

func systemEntry(action string, details map[string]string) audit.Entry {
	return audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorSystem, ID: systemActorID},
		Action:  action,
		Details: details,
	}
}

// newID returns a random UUID version 4.
func newID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func formatTime(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// transports encodes the transports of a credential for the database.
func transports(ts []protocol.AuthenticatorTransport) string {
	if len(ts) == 0 {
		return "[]"
	}
	b, _ := json.Marshal(ts) // strings only, cannot fail
	return string(b)
}
