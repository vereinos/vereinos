package auth

import (
	"context"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth/extoidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Sign-in through an external OpenID provider (Google, Microsoft, any OIDC
// provider the administration enabled with `vos-core external-login`).
// The provider only says "this is subject X of issuer Y"; the core finds
// the account linked to that subject and never creates or links accounts
// by e-mail. An account with a factor of its own still has to use it (the
// second step), an account without one gets a session but is counted: see
// MaxFactorlessLogins.

const (
	// MaxFactorlessLogins is how many external sign-ins an account without
	// passkey or authenticator app may make before it is restricted to
	// setting one up. Admins are restricted from the first.
	MaxFactorlessLogins = 10
	// factorlessNotice is the count from which the status asks for a factor.
	factorlessNotice = 6
	// MaxExternalProviders is how many providers can be registered.
	MaxExternalProviders = 5

	// ExternalCallbackPath is the redirect URI path at the core; the
	// redirect URI to register at a provider is public_url + this path.
	ExternalCallbackPath = Prefix + "/external/callback"

	// Purposes of an external sign-in.
	PurposeLogin  = "login"
	PurposeInvite = "invite"
	PurposeLink   = "link"

	// bindCookieName carries the __Host- prefix for the reason given at
	// sessionCookie.
	bindCookieName = "__Host-vos_external"

	maxProviderName = 64
	maxIssuer       = 512
	maxClientID     = 512
	maxClientSecret = 1024

	// TargetExternalProvider is the audit target type of providers.
	TargetExternalProvider = "external_provider"

	// Paths the callback redirects to; no other target is possible.
	pathHome     = "/"
	pathSecurity = "/sicherheit"
	pathSignIn   = "/anmelden"
	stepSecond   = "zweiter-faktor"
)

// Audit actions of external sign-in.
const (
	actionExternalLogin  = "auth.external_login"
	actionExternalLink   = "auth.external_link"
	actionExternalUnlink = "auth.external_unlink"

	ActionProviderSet     = "external.provider_set"
	ActionProviderEnable  = "external.provider_enable"
	ActionProviderDisable = "external.provider_disable"
	ActionProviderRemove  = "external.provider_remove"
)

// Reasons recorded with auth.login_failed.
const (
	reasonExternalUnknown = "external_unknown"
	reasonExternalState   = "external_state"
	reasonExternalToken   = "external_token"
)

// Error codes of the callback, as ?fehler= on the sign-in or security page.
const (
	codeExternalFailed  = "external_failed"
	codeExternalUnknown = "external_unknown"
	codeExternalInUse   = "external_in_use"
	codeExternalExists  = "external_exists"
	codeInvalidToken    = "invalid_token"
	// codeInviteRightsChanged: as ErrInviteRightsChanged.
	codeInviteRightsChanged = "invite_rights_changed"
)

var (
	// ErrExternalInUse means the external identity belongs to another
	// account (HTTP 409).
	ErrExternalInUse = errors.New("auth: external identity belongs to another account")
	// ErrExternalExists means the account is linked with another identity
	// of the same provider (HTTP 409).
	ErrExternalExists = errors.New("auth: account is linked with this provider already")
	// ErrLastFactor means the factor is the account's last one (HTTP 409).
	ErrLastFactor = errors.New("auth: last factor of the account")
	// ErrLastSignIn means unlinking would leave the account without a way
	// to sign in (HTTP 409).
	ErrLastSignIn = errors.New("auth: last way to sign in")
	// ErrProviderUnavailable means the external provider could not be
	// reached or answered something unusable (HTTP 502).
	ErrProviderUnavailable = errors.New("auth: external provider unavailable")
	// ErrTooManyProviders means MaxExternalProviders are registered.
	ErrTooManyProviders = errors.New("auth: too many external providers")
	// ErrIssuerChanged means set tried to give a provider another issuer;
	// its identities belong to the old one, so it must be removed first.
	ErrIssuerChanged = errors.New("auth: the issuer of a provider cannot change; remove it and set it again")
)

// ExternalProvider is a registered provider, without its secret.
type ExternalProvider struct {
	ID        string
	Name      string
	Issuer    string
	ClientID  string
	Enabled   bool
	CreatedAt time.Time
	UpdatedAt time.Time
	// Identities is the number of linked accounts.
	Identities int
}

// ExternalProviderInput is what `vos-core external-login set` stores.
type ExternalProviderInput struct {
	ID, Name, Issuer, ClientID, ClientSecret string
}

// ExternalRedirectURI is the redirect URI to register at a provider.
func ExternalRedirectURI(publicURL string) string {
	return strings.TrimSuffix(publicURL, "/") + ExternalCallbackPath
}

// ValidProviderID reports whether id has 2–32 of a–z, 0–9 and "-".
func ValidProviderID(id string) bool {
	if len(id) < 2 || len(id) > 32 {
		return false
	}
	for _, c := range id {
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

func printable(v string, maxLen int) bool {
	return v != "" && len(v) <= maxLen && utf8.ValidString(v) && !strings.ContainsFunc(v, forbiddenRune) && strings.TrimSpace(v) == v
}

func (in ExternalProviderInput) check() *ValidationError {
	fields := map[string]string{}
	if !ValidProviderID(in.ID) {
		fields["id"] = "invalid"
	}
	if _, verr := checkName("name", in.Name, true); verr != nil || utf8.RuneCountInString(in.Name) > maxProviderName {
		fields["name"] = "invalid"
	}
	if len(in.Issuer) > maxIssuer || extoidc.CheckIssuer(in.Issuer) != nil {
		fields["issuer"] = "invalid"
	}
	if !printable(in.ClientID, maxClientID) {
		fields["client_id"] = "invalid"
	}
	if !printable(in.ClientSecret, maxClientSecret) {
		fields["client_secret"] = "invalid"
	}
	if len(fields) > 0 {
		return &ValidationError{Fields: fields}
	}
	return nil
}

func providerEntry(by audit.Actor, action, id string, details map[string]string) audit.Entry {
	return audit.Entry{Actor: by, Action: action, Target: audit.Target{Type: TargetExternalProvider, ID: id}, Details: details}
}

// SetExternalProvider registers a provider switched off, or changes name,
// client ID and secret of a registered one (which keeps its state). The
// secret is stored encrypted under a key derived from coreKey and never
// reaches the audit log. It records external.provider_set and reports
// whether the provider is new. It fails with a ValidationError,
// ErrTooManyProviders and ErrIssuerChanged.
func SetExternalProvider(ctx context.Context, st *store.Store, log *audit.Log, coreKey []byte, by audit.Actor, in ExternalProviderInput, now time.Time) (bool, error) {
	in.Name = strings.TrimSpace(in.Name)
	if verr := in.check(); verr != nil {
		return false, verr
	}
	aead, err := newExternalCipher(coreKey)
	if err != nil {
		return false, err
	}
	sealed := sealSecret(aead, in.ID, []byte(in.ClientSecret))
	ts := formatTime(now)
	var created bool
	err = st.Tx(ctx, func(tx *sql.Tx) error {
		var issuer string
		err := tx.QueryRowContext(ctx, `SELECT issuer FROM external_providers WHERE id = ?`, in.ID).Scan(&issuer)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			created = true
			var n int
			if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_providers`).Scan(&n); err != nil {
				return err
			}
			if n >= MaxExternalProviders {
				return ErrTooManyProviders
			}
			if _, err := tx.ExecContext(ctx,
				`INSERT INTO external_providers (id, name, issuer, client_id, client_secret_enc, enabled, created_at, updated_at)
				 VALUES (?, ?, ?, ?, ?, 0, ?, ?)`, in.ID, in.Name, in.Issuer, in.ClientID, sealed, ts, ts); err != nil {
				return err
			}
		case err != nil:
			return err
		case issuer != in.Issuer:
			return ErrIssuerChanged
		default:
			if _, err := tx.ExecContext(ctx,
				`UPDATE external_providers SET name = ?, client_id = ?, client_secret_enc = ?, updated_at = ? WHERE id = ?`,
				in.Name, in.ClientID, sealed, ts, in.ID); err != nil {
				return err
			}
		}
		_, err = log.AppendTx(ctx, tx, providerEntry(by, ActionProviderSet, in.ID, map[string]string{"created": strconv.FormatBool(created)}))
		return err
	})
	for _, e := range []error{ErrTooManyProviders, ErrIssuerChanged} {
		if errors.Is(err, e) {
			return false, e
		}
	}
	if err != nil {
		return false, fmt.Errorf("auth: set external provider: %w", err)
	}
	return created, nil
}

// ListExternalProviders returns the registered providers with the number
// of linked identities, by ID.
func ListExternalProviders(ctx context.Context, st *store.Store) ([]ExternalProvider, error) {
	rows, err := st.DB().QueryContext(ctx,
		`SELECT p.id, p.name, p.issuer, p.client_id, p.enabled, p.created_at, p.updated_at,
		        (SELECT COUNT(*) FROM external_identities i WHERE i.provider_id = p.id)
		 FROM external_providers p ORDER BY p.id`)
	if err != nil {
		return nil, fmt.Errorf("auth: list external providers: %w", err)
	}
	defer rows.Close()
	out := []ExternalProvider{}
	for rows.Next() {
		var p ExternalProvider
		var created, updated string
		if err := rows.Scan(&p.ID, &p.Name, &p.Issuer, &p.ClientID, &p.Enabled, &created, &updated, &p.Identities); err != nil {
			return nil, fmt.Errorf("auth: list external providers: %w", err)
		}
		if p.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("auth: list external providers: %w", err)
		}
		if p.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
			return nil, fmt.Errorf("auth: list external providers: %w", err)
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("auth: list external providers: %w", err)
	}
	return out, nil
}

// SetExternalProviderEnabled switches a provider on or off and records
// external.provider_enable or _disable. An unknown provider is ErrNotFound.
func SetExternalProviderEnabled(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id string, enabled bool, now time.Time) error {
	action := ActionProviderDisable
	if enabled {
		action = ActionProviderEnable
	}
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE external_providers SET enabled = ?, updated_at = ? WHERE id = ?`, boolInt(enabled), formatTime(now), id)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}
		_, err = log.AppendTx(ctx, tx, providerEntry(by, action, id, nil))
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("auth: switch external provider: %w", err)
	}
	return nil
}

// RemoveExternalProvider deletes a provider with its linked identities
// (cascade), records external.provider_remove with their number and
// returns it. An unknown provider is ErrNotFound.
func RemoveExternalProvider(ctx context.Context, st *store.Store, log *audit.Log, by audit.Actor, id string) (int, error) {
	var n int
	err := st.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_identities WHERE provider_id = ?`, id).Scan(&n); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM external_providers WHERE id = ?`, id)
		if err != nil {
			return err
		}
		if k, err := res.RowsAffected(); err != nil {
			return err
		} else if k == 0 {
			return ErrNotFound
		}
		_, err = log.AppendTx(ctx, tx, providerEntry(by, ActionProviderRemove, id, map[string]string{"identities": strconv.Itoa(n)}))
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("auth: remove external provider: %w", err)
	}
	if n > 0 {
		// The subjects are personal data: let them leave the WAL as well. A
		// busy checkpoint is fine; the next one takes them.
		_ = st.Checkpoint(ctx)
	}
	return n, nil
}

// extProviders keeps one extoidc.Provider per registered provider, so
// discovery and keys stay in memory. The row is read again for every
// sign-in, and a provider changed by the CLI gets a new client.
type extProviders struct {
	aead cipher.AEAD
	http *http.Client
	now  func() time.Time

	mu sync.Mutex
	m  map[string]cachedProvider
}

type cachedProvider struct {
	version string
	p       *extoidc.Provider
}

func newExtProviders(aead cipher.AEAD, client *http.Client, now func() time.Time) *extProviders {
	return &extProviders{aead: aead, http: client, now: now, m: map[string]cachedProvider{}}
}

// enabledProvider is a switched-on provider with its client.
type enabledProvider struct {
	id, name string
	client   *extoidc.Provider
}

// load returns the enabled provider id, or ErrNotFound.
func (e *extProviders) load(ctx context.Context, db *sql.DB, id string) (enabledProvider, error) {
	if !ValidProviderID(id) {
		return enabledProvider{}, ErrNotFound
	}
	var name, issuer, clientID string
	var sealed []byte
	err := db.QueryRowContext(ctx,
		`SELECT name, issuer, client_id, client_secret_enc FROM external_providers WHERE id = ? AND enabled = 1`, id).
		Scan(&name, &issuer, &clientID, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return enabledProvider{}, ErrNotFound
	}
	if err != nil {
		return enabledProvider{}, fmt.Errorf("auth: external provider: %w", err)
	}
	// Every set seals the secret with a new random nonce, so the hash of
	// the sealed secret changes with each set, also within one second.
	sum := sha256.Sum256(sealed)
	version := issuer + "\x00" + clientID + "\x00" + string(sum[:])
	e.mu.Lock()
	defer e.mu.Unlock()
	if c, ok := e.m[id]; ok && c.version == version {
		return enabledProvider{id: id, name: name, client: c.p}, nil
	}
	secret, err := openSecret(e.aead, id, sealed)
	if err != nil {
		slog.WarnContext(ctx, "auth: the client secret of an external provider cannot be decrypted; was core.key replaced? Run `vos-core external-login set` for it again", "provider", id)
		return enabledProvider{}, ErrProviderUnavailable
	}
	p, err := extoidc.New(issuer, clientID, string(secret), extoidc.Options{HTTPClient: e.http, Now: e.now})
	if err != nil {
		return enabledProvider{}, fmt.Errorf("auth: external provider %s: %w", id, err)
	}
	e.m[id] = cachedProvider{version: version, p: p}
	return enabledProvider{id: id, name: name, client: p}, nil
}

// ExternalProviderInfo is an enabled provider as the sign-in page shows it.
type ExternalProviderInfo struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// ExternalProviders returns the enabled providers, by name.
func (s *Service) ExternalProviders(ctx context.Context) ([]ExternalProviderInfo, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, name FROM external_providers WHERE enabled = 1 ORDER BY name, id`)
	if err != nil {
		return nil, fmt.Errorf("auth: external providers: %w", err)
	}
	defer rows.Close()
	out := []ExternalProviderInfo{}
	for rows.Next() {
		var p ExternalProviderInfo
		if err := rows.Scan(&p.ID, &p.Name); err != nil {
			return nil, fmt.Errorf("auth: external providers: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ExternalBeginInput starts an external sign-in. Purpose is PurposeLogin,
// PurposeInvite (with InviteToken and DisplayName, checked as by
// InviteBegin) or PurposeLink (with a fresh session).
type ExternalBeginInput struct {
	Provider    string
	Purpose     string
	InviteToken string
	DisplayName string
}

// ExternalStart is the result of ExternalBegin: the address of the
// provider for the browser and the value of the binding cookie.
type ExternalStart struct {
	URL  string
	Bind string
}

func (s *Service) redirectURI() string { return ExternalRedirectURI(s.origin) }

// ExternalBegin checks the input and starts a sign-in at the provider.
// sess is the current session, needed (fresh) for PurposeLink only. State
// (the ceremony ID), nonce and PKCE verifier stay in memory for
// externalCeremonyTTL, with the hash of a binding value the handler puts
// into a cookie: the callback must bring both, so nobody can slip their
// own sign-in into another browser. It fails with a ValidationError,
// ErrNotFound (provider unknown or switched off), ErrInvalidToken,
// ErrReauthRequired, ErrBusy and ErrProviderUnavailable.
func (s *Service) ExternalBegin(ctx context.Context, in ExternalBeginInput, sess *Session) (ExternalStart, error) {
	c := ceremony{kind: kindExternal, purpose: in.Purpose}
	switch in.Purpose {
	case PurposeLogin, PurposeInvite:
	case PurposeLink:
		if sess == nil {
			return ExternalStart{}, ErrReauthRequired
		}
		if err := s.requireFresh(*sess); err != nil {
			return ExternalStart{}, err
		}
		c.accountID, c.sessionID = sess.AccountID, sess.ID
	case "":
		return ExternalStart{}, &ValidationError{Fields: map[string]string{"purpose": "required"}}
	default:
		return ExternalStart{}, &ValidationError{Fields: map[string]string{"purpose": "invalid"}}
	}
	p, err := s.ext.load(ctx, s.db, in.Provider)
	if err != nil {
		return ExternalStart{}, err
	}
	c.provider = p.id
	if in.Purpose == PurposeInvite {
		hash, name, err := s.checkInvite(ctx, in.InviteToken, in.DisplayName)
		if err != nil {
			return ExternalStart{}, err
		}
		c.tokenHash, c.displayName, c.accountID = hash, name, newID()
	}
	var bind [tokenBytes]byte
	_, _ = rand.Read(bind[:]) // never fails; crashes the program if the OS has no randomness
	c.bindHash = sha256.Sum256(bind[:])
	c.nonce, c.verifier = extoidc.Random(), extoidc.Random()
	state, err := s.ceremonies.add(c, s.now())
	if err != nil {
		return ExternalStart{}, err
	}
	u, err := p.client.AuthURL(ctx, s.redirectURI(), state, c.nonce, extoidc.Challenge(c.verifier))
	if err != nil {
		s.ceremonies.remove(state)
		slog.WarnContext(ctx, "auth: external provider unavailable", "provider", p.id, "err", err)
		return ExternalStart{}, ErrProviderUnavailable
	}
	return ExternalStart{URL: u, Bind: base64.RawURLEncoding.EncodeToString(bind[:])}, nil
}

// checkInvite is the check of InviteBegin: a valid invitation of a member
// who has not left and has no account, and a valid display name.
func (s *Service) checkInvite(ctx context.Context, token, displayName string) ([32]byte, string, error) {
	hash, ok := hashToken(token)
	if !ok {
		return hash, "", ErrInvalidToken
	}
	var leftOn sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT m.left_on FROM invitations i JOIN members m ON m.id = i.member_id
		 WHERE i.token_hash = ? AND i.expires_at > ?
		   AND NOT EXISTS (SELECT 1 FROM accounts a WHERE a.member_id = i.member_id)`,
		hash[:], formatTime(s.now())).Scan(&leftOn)
	if errors.Is(err, sql.ErrNoRows) {
		return hash, "", ErrInvalidToken
	}
	if err != nil {
		return hash, "", fmt.Errorf("auth: invite: %w", err)
	}
	if s.hasLeft(leftOn) {
		return hash, "", ErrInvalidToken
	}
	name, verr := checkDisplayName(displayName)
	if verr != nil {
		return hash, "", verr
	}
	return hash, name, nil
}

// ExternalResult is what the callback does: redirect to Path (one of a
// few fixed paths of the web UI), with a new session if SignIn is set.
type ExternalResult struct {
	Path   string
	SignIn *SignIn
}

func signInError(code string) ExternalResult {
	return ExternalResult{Path: pathSignIn + "?fehler=" + code}
}

func securityError(code string) ExternalResult {
	return ExternalResult{Path: pathSecurity + "?fehler=" + code}
}

// ExternalCallback finishes an external sign-in with state, the binding
// cookie bind and the code from the provider (or its error, idpError).
// Every failure ends on the sign-in page (the security page for a link)
// with an error code and never with a session. Any attempt uses the
// ceremony up.
func (s *Service) ExternalCallback(ctx context.Context, state, code, idpError, bind string) ExternalResult {
	c, ok := s.ceremonies.take(state, kindExternal, s.now())
	if !ok {
		_ = s.loginFailed(ctx, reasonExternalState, nil)
		return signInError(codeExternalFailed)
	}
	fail := signInError
	if c.purpose == PurposeLink {
		fail = securityError
	}
	raw, err := base64.RawURLEncoding.DecodeString(bind)
	sum := sha256.Sum256(raw)
	if err != nil || len(raw) != tokenBytes || subtle.ConstantTimeCompare(sum[:], c.bindHash[:]) != 1 {
		_ = s.loginFailed(ctx, reasonExternalState, nil)
		return fail(codeExternalFailed)
	}
	if idpError != "" || code == "" {
		// Cancelled at the provider, or refused by it.
		return fail(codeExternalFailed)
	}
	p, err := s.ext.load(ctx, s.db, c.provider)
	if err != nil {
		if !errors.Is(err, ErrNotFound) && !errors.Is(err, ErrProviderUnavailable) {
			slog.ErrorContext(ctx, "auth: external callback failed", "err", err)
		}
		return fail(codeExternalFailed)
	}
	sub, err := p.client.Redeem(ctx, code, s.redirectURI(), c.verifier, c.nonce)
	if err != nil {
		// The error names hosts and failed checks, never code, token or secret.
		slog.WarnContext(ctx, "auth: external sign-in rejected", "provider", p.id, "err", err)
		_ = s.loginFailed(ctx, reasonExternalToken, nil)
		return fail(codeExternalFailed)
	}
	switch c.purpose {
	case PurposeLogin:
		return s.externalLogin(ctx, p.id, sub)
	case PurposeInvite:
		return s.externalInvite(ctx, c, sub)
	default:
		return s.externalLink(ctx, c, sub)
	}
}

func (s *Service) externalLogin(ctx context.Context, provider, sub string) ExternalResult {
	var accountID string
	var disabled, hasFactor bool
	err := s.db.QueryRowContext(ctx,
		`SELECT a.id, a.disabled_at IS NOT NULL,
		        EXISTS (SELECT 1 FROM passkeys p WHERE p.account_id = a.id) OR EXISTS (SELECT 1 FROM totp t WHERE t.account_id = a.id)
		 FROM external_identities i JOIN accounts a ON a.id = i.account_id
		 WHERE i.provider_id = ? AND i.subject = ?`, provider, sub).Scan(&accountID, &disabled, &hasFactor)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		_ = s.loginFailed(ctx, reasonExternalUnknown, nil)
		return signInError(codeExternalUnknown)
	case err != nil:
		slog.ErrorContext(ctx, "auth: external sign-in failed", "err", err)
		return signInError(codeExternalFailed)
	case disabled:
		// The same answer as for an unknown identity.
		_ = s.loginFailed(ctx, reasonAccountDisabled, nil)
		return signInError(codeExternalUnknown)
	case hasFactor:
		id, err := s.ceremonies.add(ceremony{kind: kindSecond, accountID: accountID, provider: provider}, s.now())
		if err != nil {
			return signInError(codeExternalFailed)
		}
		return ExternalResult{Path: pathSignIn + "?schritt=" + stepSecond + "#" + id}
	}
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// Counted only while the account still has no factor, never for a
		// guest (which links no provider anyway).
		res, err := tx.ExecContext(ctx,
			`UPDATE accounts SET factorless_logins = factorless_logins + 1 WHERE id = ?1 AND disabled_at IS NULL AND kind = 'regular'
			   AND NOT EXISTS (SELECT 1 FROM passkeys WHERE account_id = ?1) AND NOT EXISTS (SELECT 1 FROM totp WHERE account_id = ?1)`,
			accountID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrCeremony // a factor appeared or the account was locked meanwhile
		}
		in, err = s.externalSession(ctx, tx, accountID, provider, sub, "none")
		return err
	})
	if err != nil {
		if !errors.Is(err, ErrCeremony) {
			slog.ErrorContext(ctx, "auth: external sign-in failed", "err", err)
		}
		return signInError(codeExternalFailed)
	}
	return ExternalResult{Path: pathHome, SignIn: &in}
}

// externalSession marks the identity used, issues a session (confirmed
// now) and records auth.external_login with the second factor used. The
// subject goes nowhere but into the WHERE clause.
func (s *Service) externalSession(ctx context.Context, tx *sql.Tx, accountID, provider, sub, second string) (SignIn, error) {
	acc, err := scanAccount(tx.QueryRowContext(ctx, selectAccount+` WHERE id = ? AND disabled_at IS NULL`, accountID))
	if err != nil {
		return SignIn{}, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE external_identities SET last_used_at = ? WHERE provider_id = ? AND subject = ?`,
		formatTime(s.now()), provider, sub); err != nil {
		return SignIn{}, err
	}
	token, sess, err := s.issue(ctx, tx, accountID)
	if err != nil {
		return SignIn{}, err
	}
	if _, err := s.log.AppendTx(ctx, tx, userEntry(accountID, actionExternalLogin, map[string]string{"provider": provider, "second_factor": second})); err != nil {
		return SignIn{}, err
	}
	return SignIn{Account: acc, Session: sess, Token: token}, nil
}

// externalInvite redeems the invitation of the ceremony like InviteFinish,
// with the same check of the roles the member reaches through groups and
// the same roles of the invitation, but the new account gets the external
// identity instead of a passkey and the display name from the invitation
// page, not from the provider. Its first sign-in counts as one without a
// factor.
func (s *Service) externalInvite(ctx context.Context, c ceremony, sub string) ExternalResult {
	now := s.now().UTC().Truncate(time.Second)
	acc := Account{ID: c.accountID, DisplayName: c.displayName, CreatedAt: now, Kind: KindRegular}
	var in SignIn
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var inviteID string
		var invitedBy sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT id, member_id, invited_by FROM invitations WHERE token_hash = ? AND expires_at > ?`,
			c.tokenHash[:], formatTime(now)).Scan(&inviteID, &acc.MemberID, &invitedBy)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInvalidToken
		}
		if err != nil {
			return err
		}
		roles, err := inviteRolesOf(ctx, tx, inviteID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM invitations WHERE id = ?`, inviteID); err != nil {
			return err
		}
		var verr *ValidationError
		if err := s.checkMember(ctx, tx, acc.MemberID); errors.As(err, &verr) || errors.Is(err, ErrMemberLeft) || errors.Is(err, ErrHasAccount) {
			return ErrInvalidToken
		} else if err != nil {
			return err
		}
		inviter := audit.Actor{Type: audit.ActorUser, ID: invitedBy.String}
		if err := s.checkGroupRoles(ctx, tx, inviter, acc.MemberID); errors.Is(err, access.ErrForbidden) {
			return ErrInviteRightsChanged
		} else if err != nil {
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_identities WHERE provider_id = ? AND subject = ?`, c.provider, sub).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrExternalInUse
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, display_name, created_at, member_id, factorless_logins) VALUES (?, ?, ?, ?, 1)`,
			acc.ID, acc.DisplayName, formatTime(now), acc.MemberID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO external_identities (provider_id, subject, account_id, created_at, last_used_at) VALUES (?, ?, ?, ?, ?)`,
			c.provider, sub, acc.ID, formatTime(now), formatTime(now)); err != nil {
			return err
		}
		if err := s.grantInviteRoles(ctx, tx, inviter, acc.ID, inviteID, roles); err != nil {
			return err
		}
		token, sess, err := s.issue(ctx, tx, acc.ID)
		if err != nil {
			return err
		}
		in = SignIn{Account: acc, Session: sess, Token: token}
		_, err = s.log.AppendTx(ctx, tx, userEntry(acc.ID, actionAccountCreate, map[string]string{"invite": inviteID, "member": acc.MemberID, "provider": c.provider}))
		return err
	})
	switch {
	case errors.Is(err, ErrInvalidToken):
		return signInError(codeInvalidToken)
	case errors.Is(err, ErrInviteRightsChanged):
		return signInError(codeInviteRightsChanged)
	case errors.Is(err, ErrExternalInUse):
		return signInError(codeExternalInUse)
	case err != nil:
		slog.ErrorContext(ctx, "auth: external invitation failed", "err", err)
		return signInError(codeExternalFailed)
	}
	return ExternalResult{Path: pathHome, SignIn: &in}
}

// externalLink links the identity with the account whose fresh session
// started the ceremony, if that session still exists.
func (s *Service) externalLink(ctx context.Context, c ceremony, sub string) ExternalResult {
	now := s.now()
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM sessions s JOIN accounts a ON a.id = s.account_id
			WHERE s.id = ? AND s.account_id = ? AND s.expires_at > ? AND a.disabled_at IS NULL AND a.kind = 'regular'`,
			c.sessionID, c.accountID, formatTime(now)).Scan(&one)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrCeremony
		}
		if err != nil {
			return err
		}
		var owner string
		err = tx.QueryRowContext(ctx, `SELECT account_id FROM external_identities WHERE provider_id = ? AND subject = ?`, c.provider, sub).Scan(&owner)
		switch {
		case err == nil && owner == c.accountID:
			return nil // linked already
		case err == nil:
			return ErrExternalInUse
		case !errors.Is(err, sql.ErrNoRows):
			return err
		}
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM external_identities WHERE account_id = ? AND provider_id = ?`, c.accountID, c.provider).Scan(&n); err != nil {
			return err
		}
		if n > 0 {
			return ErrExternalExists
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO external_identities (provider_id, subject, account_id, created_at) VALUES (?, ?, ?, ?)`,
			c.provider, sub, c.accountID, formatTime(now)); err != nil {
			return err
		}
		_, err = s.log.AppendTx(ctx, tx, userEntry(c.accountID, actionExternalLink, map[string]string{"provider": c.provider}))
		return err
	})
	switch {
	case errors.Is(err, ErrExternalInUse):
		return securityError(codeExternalInUse)
	case errors.Is(err, ErrExternalExists):
		return securityError(codeExternalExists)
	case errors.Is(err, ErrCeremony):
		return securityError(codeExternalFailed)
	case err != nil:
		slog.ErrorContext(ctx, "auth: linking an external identity failed", "err", err)
		return securityError(codeExternalFailed)
	}
	return ExternalResult{Path: pathSecurity}
}

// SecondStep is what the second step offers: passkey options if the
// account has passkeys (nil otherwise) and whether a code of the
// authenticator app works.
type SecondStep struct {
	Ceremony string `json:"ceremony"`
	Options  any    `json:"options"`
	TOTP     bool   `json:"totp"`
}

// SecondBegin prepares the second step of the ceremony: options for one
// of the account's own passkeys.
func (s *Service) SecondBegin(ctx context.Context, ceremonyID string) (SecondStep, error) {
	c, ok := s.ceremonies.get(ceremonyID, kindSecond, s.now())
	if !ok {
		return SecondStep{}, ErrCeremony
	}
	f, err := s.Factors(ctx, c.accountID)
	if err != nil {
		return SecondStep{}, err
	}
	out := SecondStep{Ceremony: ceremonyID, TOTP: f.TOTP}
	if f.Passkeys > 0 {
		creds, err := s.credentials(ctx, s.db, c.accountID)
		if err != nil {
			return SecondStep{}, fmt.Errorf("auth: second step: %w", err)
		}
		assertion, session, err := s.wa.BeginLogin(&user{id: c.accountID, creds: creds}, webauthn.WithUserVerification(protocol.VerificationRequired))
		if err != nil {
			return SecondStep{}, fmt.Errorf("auth: second step: %w", err)
		}
		if _, ok := s.ceremonies.update(ceremonyID, kindSecond, s.now(), func(c *ceremony) { c.session = *session }); !ok {
			return SecondStep{}, ErrCeremony
		}
		out.Options = assertion.Response
	}
	return out, nil
}

// SecondFinish checks the second step with a passkey response or a code of
// the authenticator app and signs the account in. A wrong code keeps the
// ceremony for another try (within the TOTP lock); everything else uses it
// up. Failures are recorded as auth.login_failed.
func (s *Service) SecondFinish(ctx context.Context, ceremonyID string, credential json.RawMessage, code string) (SignIn, error) {
	hasCred := len(credential) > 0 && string(credential) != "null"
	if hasCred == (code != "") {
		return SignIn{}, &ValidationError{Fields: map[string]string{"credential": "one_of_credential_code"}}
	}
	c, ok := s.ceremonies.get(ceremonyID, kindSecond, s.now())
	if !ok {
		return SignIn{}, s.loginFailed(ctx, reasonCeremony, ErrCeremony)
	}
	if hasCred {
		s.ceremonies.remove(ceremonyID)
		return s.secondPasskey(ctx, c, credential)
	}
	return s.secondTOTP(ctx, ceremonyID, c, code)
}

func (s *Service) secondPasskey(ctx context.Context, c ceremony, credential json.RawMessage) (SignIn, error) {
	if len(c.session.Challenge) == 0 {
		return SignIn{}, s.loginFailed(ctx, reasonCeremony, ErrCeremony)
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes(credential)
	if err != nil {
		return SignIn{}, s.loginFailed(ctx, reasonMalformed, ErrVerification)
	}
	creds, err := s.credentials(ctx, s.db, c.accountID)
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: second step: %w", err)
	}
	cred, err := s.wa.ValidateLogin(&user{id: c.accountID, creds: creds}, c.session, parsed)
	if err != nil {
		return SignIn{}, s.loginFailed(ctx, reasonVerification, ErrVerification)
	}
	if cred.Authenticator.CloneWarning {
		return SignIn{}, s.loginFailed(ctx, reasonSignCount, ErrVerification)
	}
	now := s.now()
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE passkeys SET sign_count = ?, last_used_at = ? WHERE credential_id = ?`,
			int64(cred.Authenticator.SignCount), formatTime(now), cred.ID); err != nil {
			return err
		}
		var err error
		in, err = s.secondSession(ctx, tx, c, "passkey")
		return err
	})
	if errors.Is(err, sql.ErrNoRows) {
		return SignIn{}, s.loginFailed(ctx, reasonAccountDisabled, ErrVerification)
	}
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: second step: %w", err)
	}
	return in, nil
}

func (s *Service) secondTOTP(ctx context.Context, ceremonyID string, c ceremony, code string) (SignIn, error) {
	now := s.now()
	if !s.totpLimit.attempt(c.accountID, now) {
		return SignIn{}, s.loginFailed(ctx, reasonTOTPLocked, ErrTOTPLocked)
	}
	outcome := totpReleased
	defer func() { s.totpLimit.done(c.accountID, now, outcome) }()
	var sealed []byte
	err := s.db.QueryRowContext(ctx, `SELECT secret_enc FROM totp WHERE account_id = ?`, c.accountID).Scan(&sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return SignIn{}, ErrNoTOTP
	}
	if err != nil {
		return SignIn{}, fmt.Errorf("auth: second step: %w", err)
	}
	secret, err := openSecret(s.totpAEAD, c.accountID, sealed)
	if err != nil {
		s.undecryptable.Do(func() {
			slog.WarnContext(ctx, "auth: a TOTP secret cannot be decrypted, so its codes are refused; was core.key replaced? Restore it from the backup or remove TOTP and set it up again")
		})
		return SignIn{}, s.loginFailed(ctx, reasonTOTPInvalid, ErrTOTPInvalid)
	}
	step, ok := matchTOTP(secret, code, now)
	if !ok {
		outcome = totpFailed
		return SignIn{}, s.loginFailed(ctx, reasonTOTPInvalid, ErrTOTPInvalid)
	}
	if _, ok := s.ceremonies.take(ceremonyID, kindSecond, now); !ok {
		return SignIn{}, s.loginFailed(ctx, reasonCeremony, ErrCeremony)
	}
	var in SignIn
	err = s.st.Tx(ctx, func(tx *sql.Tx) error {
		// Atomic: of two requests with the same code only one moves
		// last_step.
		res, err := tx.ExecContext(ctx, `UPDATE totp SET last_step = ?, last_used_at = ? WHERE account_id = ? AND last_step < ?`,
			step, formatTime(now), c.accountID, step)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrTOTPReplay
		}
		in, err = s.secondSession(ctx, tx, c, "totp")
		return err
	})
	switch {
	case errors.Is(err, ErrTOTPReplay):
		return SignIn{}, s.loginFailed(ctx, reasonTOTPReplay, ErrTOTPReplay)
	case errors.Is(err, sql.ErrNoRows):
		return SignIn{}, s.loginFailed(ctx, reasonAccountDisabled, ErrVerification)
	case err != nil:
		return SignIn{}, fmt.Errorf("auth: second step: %w", err)
	}
	outcome = totpSucceeded
	return in, nil
}

// secondSession signs the account of the second step in; it must still be
// active and linked with the provider (else sql.ErrNoRows).
func (s *Service) secondSession(ctx context.Context, tx *sql.Tx, c ceremony, method string) (SignIn, error) {
	var sub string
	if err := tx.QueryRowContext(ctx, `SELECT subject FROM external_identities WHERE provider_id = ? AND account_id = ?`, c.provider, c.accountID).Scan(&sub); err != nil {
		return SignIn{}, err
	}
	return s.externalSession(ctx, tx, c.accountID, c.provider, sub, method)
}

// ExternalIdentity is a link of the account with a provider, without the
// subject.
type ExternalIdentity struct {
	Provider   string
	Name       string
	CreatedAt  time.Time
	LastUsedAt time.Time // zero until the first sign-in
}

// ExternalSubject is a link with the subject, for the information of a
// person under Art. 15 GDPR on the server (`vos-core external-login
// identities`). The API never returns it.
type ExternalSubject struct {
	ExternalIdentity
	Subject string
}

// ExternalIdentities returns the links of an account, by provider.
func (s *Service) ExternalIdentities(ctx context.Context, accountID string) ([]ExternalIdentity, error) {
	links, err := queryIdentities(ctx, s.db, accountID, false)
	if err != nil {
		return nil, err
	}
	out := make([]ExternalIdentity, len(links))
	for i, l := range links {
		out[i] = l.ExternalIdentity
	}
	return out, nil
}

// AccountExternalSubjects returns the links of an account with their
// subjects, by provider. It only reads; an unknown account is
// ErrNotFound.
func AccountExternalSubjects(ctx context.Context, st *store.Store, accountID string) ([]ExternalSubject, error) {
	var n int
	if err := st.DB().QueryRowContext(ctx, `SELECT COUNT(*) FROM accounts WHERE id = ?`, accountID).Scan(&n); err != nil {
		return nil, fmt.Errorf("auth: external identities: %w", err)
	}
	if n == 0 {
		return nil, ErrNotFound
	}
	return queryIdentities(ctx, st.DB(), accountID, true)
}

// queryIdentities reads the links of an account, with the subject only if
// withSubject is set.
func queryIdentities(ctx context.Context, db *sql.DB, accountID string, withSubject bool) ([]ExternalSubject, error) {
	subject := `''`
	if withSubject {
		subject = `i.subject`
	}
	rows, err := db.QueryContext(ctx,
		`SELECT i.provider_id, p.name, i.created_at, i.last_used_at, `+subject+` FROM external_identities i
		 JOIN external_providers p ON p.id = i.provider_id WHERE i.account_id = ? ORDER BY i.provider_id`, accountID)
	if err != nil {
		return nil, fmt.Errorf("auth: external identities: %w", err)
	}
	defer rows.Close()
	out := []ExternalSubject{}
	for rows.Next() {
		var e ExternalSubject
		var created string
		var used sql.NullString
		if err := rows.Scan(&e.Provider, &e.Name, &created, &used, &e.Subject); err != nil {
			return nil, fmt.Errorf("auth: external identities: %w", err)
		}
		if e.CreatedAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("auth: external identities: %w", err)
		}
		if used.Valid {
			if e.LastUsedAt, err = time.Parse(time.RFC3339, used.String); err != nil {
				return nil, fmt.Errorf("auth: external identities: %w", err)
			}
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// Unlink removes the link of the account of sess with provider. The
// session must be fresh, and the account must keep a way to sign in: a
// passkey or another link (ErrLastSignIn).
func (s *Service) Unlink(ctx context.Context, sess Session, provider string) error {
	if err := s.requireFresh(sess); err != nil {
		return err
	}
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		var passkeys, links int
		var mine bool
		if err := tx.QueryRowContext(ctx,
			`SELECT (SELECT COUNT(*) FROM passkeys WHERE account_id = ?1),
			        (SELECT COUNT(*) FROM external_identities WHERE account_id = ?1),
			        EXISTS (SELECT 1 FROM external_identities WHERE account_id = ?1 AND provider_id = ?2)`,
			sess.AccountID, provider).Scan(&passkeys, &links, &mine); err != nil {
			return err
		}
		if !mine {
			return ErrNotFound
		}
		if passkeys == 0 && links <= 1 {
			return ErrLastSignIn
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM external_identities WHERE account_id = ? AND provider_id = ?`, sess.AccountID, provider); err != nil {
			return err
		}
		_, err := s.log.AppendTx(ctx, tx, userEntry(sess.AccountID, actionExternalUnlink, map[string]string{"provider": provider}))
		return err
	})
	for _, e := range []error{ErrNotFound, ErrLastSignIn} {
		if errors.Is(err, e) {
			return e
		}
	}
	if err != nil {
		return fmt.Errorf("auth: unlink: %w", err)
	}
	return nil
}

// isAdmin reports whether the account holds the admin role. Without a
// RoleManager there are no roles to hold.
func (s *Service) isAdmin(ctx context.Context, accountID string) (bool, error) {
	if s.roles == nil {
		return false, nil
	}
	ids, err := s.roles.RolesOf(ctx, accountID)
	if err != nil {
		return false, err
	}
	return slices.Contains(ids, adminRole), nil
}

// secondFactorJSON is the duty of a second factor in GET /status.
type secondFactorJSON struct {
	// Required: the account has neither passkey nor authenticator app.
	Required bool `json:"required"`
	// Enforced: the session may only set one up.
	Enforced bool `json:"enforced"`
	// LoginsLeft: external sign-ins without a factor still allowed.
	LoginsLeft int `json:"logins_left"`
	// Notice: the web UI should ask for a factor now.
	Notice bool `json:"notice"`
}

func secondFactorStatus(f factorState) secondFactorJSON {
	if !f.none {
		return secondFactorJSON{}
	}
	left := max(0, MaxFactorlessLogins-f.logins)
	if f.admin {
		left = 0
	}
	return secondFactorJSON{Required: true, Enforced: f.restricted(), LoginsLeft: left, Notice: f.logins >= factorlessNotice || f.restricted()}
}

// bindCookie ties the callback to the browser that began. It is Lax,
// because the provider sends the browser back with a top-level GET from
// its own site, which carries no Strict cookie.
func (s *Service) bindCookie(value string) *http.Cookie {
	return &http.Cookie{
		Name:     bindCookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   int(externalCeremonyTTL / time.Second),
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}
}

func (s *Service) clearBindCookie() *http.Cookie {
	c := s.bindCookie("")
	c.MaxAge = -1
	return c
}
