// Package oidc is the OpenID Connect provider of the core for modules
// (issue #6): Authorization Code flow with PKCE S256, client secrets per
// module, pairwise subjects and ES256 ID tokens. Modules talk only to
// /oidc/* and /.well-known/openid-configuration; they never see account
// or member IDs.
//
// The package reaches sign-in and rights only through access.Identifier,
// Accounts and Rights, which vos-core wires to auth and roles. Codes,
// access tokens and client secrets are stored only as SHA-256, the signing
// key only encrypted with a key derived from core.key. None of them is
// ever logged. See docs/module-anmeldung.md.
package oidc

import (
	"context"
	"crypto/cipher"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Paths of the provider below the issuer.
const (
	// Prefix holds authorize, token, userinfo and jwks.
	Prefix = "/oidc"
	// DiscoveryPath is the OpenID Provider Configuration (OIDC Discovery §4).
	DiscoveryPath   = "/.well-known/openid-configuration"
	AuthorizePath   = Prefix + "/authorize"
	TokenPath       = Prefix + "/token"
	UserInfoPath    = Prefix + "/userinfo"
	JWKSPath        = Prefix + "/jwks"
	defaultSignIn   = "/anmelden"
	signInParameter = "weiter"
)

// Lifetimes.
const (
	CodeTTL    = 60 * time.Second
	TokenTTL   = 10 * time.Minute
	IDTokenTTL = 5 * time.Minute
)

// ErrNoAccount is what Accounts returns for an account that does not
// exist (any more).
var ErrNoAccount = errors.New("oidc: no such account")

// Account is what the provider needs to know about an account.
type Account struct {
	// Name is the display name, the claim "name".
	Name string
	// Language is the language the account chose (accounts.language), the
	// claim "locale"; "" for none, and then the claim is left out.
	Language string
	// Active is false for a locked account; it gets no code, token or claims.
	Active bool
}

// Accounts looks accounts up. It returns ErrNoAccount (possibly wrapped)
// for an unknown account.
type Accounts interface {
	Account(ctx context.Context, id string) (Account, error)
}

// Rights says whether an account holds a right and whether it is a guest
// (roles.Service).
type Rights interface {
	access.ModuleViewer
}

// Options configures a Provider.
type Options struct {
	// Issuer is public_url (see config.ParsePublicURL); endpoints lie below it.
	Issuer string
	// Key is the core key; the pairwise and signing key secrets derive from it.
	Key []byte
	// Sessions identifies the signed-in account of a browser request.
	Sessions access.Identifier
	// Guests identifies a signed-in guest as well
	// (auth.Service.GuestIdentifier); nil treats a guest as signed out. A
	// guest gets an error page instead of the sign-in page.
	Guests   access.Identifier
	Accounts Accounts
	Rights   Rights
	// SignInPath is the page of the UI that signs in; "" means /anmelden.
	SignInPath string
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
	// Logger receives warnings; nil means slog.Default().
	Logger *slog.Logger
}

// Provider serves the OIDC endpoints. It is safe for concurrent use.
type Provider struct {
	st       *store.Store
	db       *sql.DB
	log      *audit.Log
	issuer   string
	sessions access.Identifier
	guests   access.Identifier
	accounts Accounts
	rights   Rights
	signIn   string
	now      func() time.Time
	logger   *slog.Logger
	subKey   []byte
	// memberKey derives the member pseudonyms (MemberPseudonym).
	memberKey []byte
	aead      cipher.AEAD
	key       *signingKey
}

// New returns a Provider and creates the signing key if there is none.
func New(ctx context.Context, st *store.Store, log *audit.Log, opts Options) (*Provider, error) {
	if st == nil || log == nil {
		return nil, errors.New("oidc: store and audit log are required")
	}
	if opts.Sessions == nil || opts.Accounts == nil || opts.Rights == nil {
		return nil, errors.New("oidc: sessions, accounts and rights are required")
	}
	iss, err := issuerOf(opts.Issuer)
	if err != nil {
		return nil, err
	}
	p := &Provider{
		st:       st,
		db:       st.DB(),
		log:      log,
		issuer:   iss,
		sessions: opts.Sessions,
		guests:   opts.Guests,
		accounts: opts.Accounts,
		rights:   opts.Rights,
		signIn:   opts.SignInPath,
		now:      opts.Now,
		logger:   opts.Logger,
	}
	if p.signIn == "" {
		p.signIn = defaultSignIn
	}
	if p.now == nil {
		p.now = time.Now
	}
	if p.logger == nil {
		p.logger = slog.Default()
	}
	if p.subKey, err = deriveKey(opts.Key, pairwiseInfo); err != nil {
		return nil, err
	}
	if p.memberKey, err = deriveKey(opts.Key, memberPseudonymInfo); err != nil {
		return nil, err
	}
	if p.aead, err = newKeyCipher(opts.Key); err != nil {
		return nil, err
	}
	if p.key, err = loadSigningKey(ctx, st, p.aead, p.now(), p.logger); err != nil {
		return nil, err
	}
	return p, nil
}

// Issuer returns the issuer identifier (public_url without trailing slash).
func (p *Provider) Issuer() string { return p.issuer }

// PurgeExpired deletes expired codes and access tokens and returns how
// many rows went.
func (p *Provider) PurgeExpired(ctx context.Context) (int, error) {
	now := formatTime(p.now())
	var total int64
	for _, q := range []string{
		`DELETE FROM oidc_codes WHERE expires_at <= ?`,
		`DELETE FROM oidc_tokens WHERE expires_at <= ?`,
	} {
		res, err := p.db.ExecContext(ctx, q, now)
		if err != nil {
			return int(total), fmt.Errorf("oidc: purge: %w", err)
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return int(total), nil
}

// claims are the claims about the account, the same in ID token and UserInfo.
type claims struct {
	Sub    string   `json:"sub"`
	Name   string   `json:"name"`
	Locale string   `json:"locale,omitempty"`
	Rights []string `json:"vos_rights"`
	// Guest is true for a guest account and left out for every other
	// (docs/module-anmeldung.md).
	Guest bool `json:"vos_guest,omitempty"`
}

// userClaims returns the claims of accountID for c, or ErrNoAccount if the
// account is gone or locked, or a guest without an effective guest right
// in c any more.
func (p *Provider) userClaims(ctx context.Context, c Client, accountID string) (claims, error) {
	acc, err := p.accounts.Account(ctx, accountID)
	if err != nil {
		return claims{}, err
	}
	if !acc.Active {
		return claims{}, ErrNoAccount
	}
	guest, err := p.rights.Guest(ctx, accountID)
	if err != nil {
		return claims{}, err
	}
	if guest {
		// Computed again at every call: a host who lost the module right
		// takes the guest's rights with it (docs/konzept-gastkonten.md, E3).
		rights, err := access.GuestRights(ctx, p.rights, accountID, moduleOf(c))
		if err != nil {
			return claims{}, err
		}
		if len(rights) == 0 {
			p.logger.InfoContext(ctx, "oidc: guest without guest rights", "module", c.ID)
			return claims{}, ErrNoAccount
		}
		return claims{Sub: pairwise(p.subKey, c.ID, accountID), Name: acc.Name, Locale: acc.Language, Rights: rights, Guest: true}, nil
	}
	// Only the rights the module itself provides: manifest.Validate makes
	// each start with "<module id>.", so no core right and no right of
	// another module can appear.
	rights := []string{}
	for _, r := range c.Manifest.Provides.Rights {
		ok, err := p.rights.HasRight(ctx, accountID, access.Right(r))
		if err != nil {
			return claims{}, err
		}
		if ok {
			rights = append(rights, r)
		}
	}
	return claims{Sub: pairwise(p.subKey, c.ID, accountID), Name: acc.Name, Locale: acc.Language, Rights: rights}, nil
}

// HashSecret is the SHA-256 under which codes, tokens and secrets are
// stored; the MCP gateway shares it.
func HashSecret(v string) []byte {
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}
