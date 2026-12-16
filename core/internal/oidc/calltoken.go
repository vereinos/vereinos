package oidc

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/jws"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Call tokens authorise the calls of the core to the endpoints /vos/* of a
// module (sdk/pflicht-endpunkte.md). They are signed with the signing key
// of the ID tokens, so modules check them against the same JWKS, but carry
// their own typ: an ID token is no call token and a call token no ID token.
const (
	// CallTokenType is the typ header of a call token.
	CallTokenType = "vos-call+jwt"
	// CallTokenTTL is the lifetime of a call token.
	CallTokenTTL = 60 * time.Second
)

// ErrNoSigningKey means there is no signing key the core key opens: the
// core has not started yet, or core.key was replaced since.
var ErrNoSigningKey = errors.New("oidc: no signing key for this core.key; start vos-core once")

// callClaims are the claims of a call token, deliberately without sub,
// nonce and auth_time.
type callClaims struct {
	Iss     string `json:"iss"`
	Aud     string `json:"aud"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
	Jti     string `json:"jti"`
	Htm     string `json:"htm"`
	VosPath string `json:"vos_path"`
}

// CallSigner issues call tokens with the active signing key. It is safe
// for concurrent use; the private key never leaves the package.
type CallSigner struct {
	issuer string
	key    *signingKey
	now    func() time.Time
}

// CallSignerOptions configures NewCallSigner.
type CallSignerOptions struct {
	// PublicURL is public_url, the issuer.
	PublicURL string
	// Key is the core key.
	Key []byte
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// NewCallSigner reads the active signing key. Unlike New it never creates
// or replaces a key: a key the running core does not have would be missing
// from its JWKS. Without a key that opens with opts.Key it returns
// ErrNoSigningKey.
func NewCallSigner(ctx context.Context, st *store.Store, opts CallSignerOptions) (*CallSigner, error) {
	if st == nil {
		return nil, errors.New("oidc: store is required")
	}
	iss, err := issuerOf(opts.PublicURL)
	if err != nil {
		return nil, err
	}
	aead, err := newKeyCipher(opts.Key)
	if err != nil {
		return nil, err
	}
	var kid string
	var sealed []byte
	err = st.DB().QueryRowContext(ctx, newestKeyQuery).Scan(&kid, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNoSigningKey
	}
	if err != nil {
		return nil, fmt.Errorf("oidc: signing key: %w", err)
	}
	priv, err := openKey(aead, kid, sealed)
	if err != nil {
		return nil, ErrNoSigningKey
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &CallSigner{issuer: iss, key: &signingKey{kid: kid, priv: priv}, now: now}, nil
}

// Issuer returns the iss of the tokens.
func (s *CallSigner) Issuer() string { return s.issuer }

// CallToken returns a new call token for one request of method to target
// (path with query, exactly as sent) at module moduleID. Every request
// needs its own token.
func (s *CallSigner) CallToken(moduleID, method, target string) (string, error) {
	if moduleID == "" || method == "" || !strings.HasPrefix(target, "/") {
		return "", errors.New("oidc: call token needs module, method and a target starting with /")
	}
	jti := make([]byte, 16)
	_, _ = rand.Read(jti) // never fails; crashes the program if the OS has no randomness
	now := s.now()
	tok, err := jws.SignES256Typed(s.key.priv, CallTokenType, s.key.kid, callClaims{
		Iss:     s.issuer,
		Aud:     moduleID,
		Iat:     now.Unix(),
		Exp:     now.Add(CallTokenTTL).Unix(),
		Jti:     b64.EncodeToString(jti),
		Htm:     method,
		VosPath: target,
	})
	if err != nil {
		return "", fmt.Errorf("oidc: %w", err)
	}
	return tok, nil
}

// issuerOf returns the issuer identifier of publicURL: scheme and host,
// without trailing slash.
func issuerOf(publicURL string) (string, error) {
	u, err := config.ParsePublicURL(publicURL)
	if err != nil {
		return "", fmt.Errorf("oidc: public_url %q %w", publicURL, err)
	}
	return u.Scheme + "://" + u.Host, nil
}
