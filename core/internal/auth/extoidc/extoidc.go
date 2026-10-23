// Package extoidc is the OpenID Connect client of the core for signing in
// through an external provider (Google, Microsoft, any OIDC provider the
// administration enables). It speaks the Authorization Code Flow with PKCE
// S256, state and nonce and the scope openid only (OIDC Core 1.0, RFC 9700),
// and of the ID token it uses the claim sub only.
//
// It has no database and imports no other core package; the caller keeps
// state, nonce and verifier in memory between the two halves of the flow.
// The few lines of JOSE (RS256 and ES256 only) are here instead of a
// dependency such as go-oidc or x/oauth2.
//
// These are the only outgoing connections of the core: only https, at most
// Timeout per request, at most MaxResponse bytes per answer, no
// redirects and, with the default client, only to public addresses (see
// ErrBlockedAddress), checked after name resolution. Discovery and keys stay in memory; on an unknown key ID the
// keys are fetched again at most once per minute.
package extoidc

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const (
	// Timeout bounds every request to a provider.
	Timeout = 10 * time.Second
	// MaxResponse is the largest answer of a provider that is read.
	MaxResponse = 256 << 10

	// DiscoveryPath is appended to the issuer for its metadata.
	DiscoveryPath = "/.well-known/openid-configuration"

	// ClockSkew is the tolerance for exp and iat.
	ClockSkew = 2 * time.Minute

	discoveryTTL   = 24 * time.Hour
	jwksTTL        = 24 * time.Hour
	jwksMinRefresh = time.Minute

	maxIDToken = 16 << 10
	maxSubject = 255
)

var (
	// ErrProvider means the provider could not be reached or answered
	// something unusable (discovery, keys, token endpoint).
	ErrProvider = errors.New("extoidc: provider failed")
	// ErrToken means the ID token was rejected.
	ErrToken = errors.New("extoidc: id token rejected")
)

// Options configures a Provider.
type Options struct {
	// HTTPClient sends the requests; nil means the default client, which
	// connects to public addresses only and ignores HTTPS_PROXY. Set it in
	// tests only (their servers run on 127.0.0.1): a client of its own
	// skips the address check. Its timeout is capped at Timeout and it
	// never follows redirects, whatever it says.
	HTTPClient *http.Client
	// Now returns the current time; nil means time.Now.
	Now func() time.Time
}

// Metadata is the part of the discovery document the client needs.
type Metadata struct {
	Issuer                string   `json:"issuer"`
	AuthorizationEndpoint string   `json:"authorization_endpoint"`
	TokenEndpoint         string   `json:"token_endpoint"`
	JWKSURI               string   `json:"jwks_uri"`
	ResponseTypes         []string `json:"response_types_supported"`
	TokenAuthMethods      []string `json:"token_endpoint_auth_methods_supported"`
	CodeChallengeMethods  []string `json:"code_challenge_methods_supported"`
}

// Provider is one external provider. It is safe for concurrent use.
type Provider struct {
	issuer       string
	clientID     string
	clientSecret string
	http         *http.Client
	now          func() time.Time

	mu      sync.Mutex
	meta    *Metadata
	metaAt  time.Time
	keys    map[string]publicKey
	keysAt  time.Time
	keysTry time.Time
}

// CheckIssuer reports whether issuer is usable: an absolute https URL
// without query, fragment or user info.
func CheckIssuer(issuer string) error {
	u, err := url.Parse(issuer)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Opaque != "" {
		return errors.New("issuer must be an absolute https URL")
	}
	if u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return errors.New("issuer must not have user info, query or fragment")
	}
	return nil
}

// New returns a Provider for issuer, which is compared exactly with the
// issuer of discovery and ID tokens.
func New(issuer, clientID, clientSecret string, opts Options) (*Provider, error) {
	if err := CheckIssuer(issuer); err != nil {
		return nil, fmt.Errorf("extoidc: %w", err)
	}
	if clientID == "" {
		return nil, errors.New("extoidc: client id is required")
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Provider{issuer: issuer, clientID: clientID, clientSecret: clientSecret, http: safeClient(opts.HTTPClient), now: now}, nil
}

// safeClient copies c (or the default client with guardedTransport) with
// a capped timeout and without redirects.
func safeClient(c *http.Client) *http.Client {
	out := http.Client{Transport: guardedTransport}
	if c != nil {
		out = *c
	}
	if out.Timeout <= 0 || out.Timeout > Timeout {
		out.Timeout = Timeout
	}
	out.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &out
}

// Discover loads the discovery document, or returns the one in memory.
func (p *Provider) Discover(ctx context.Context) (*Metadata, error) {
	p.mu.Lock()
	if p.meta != nil && p.now().Sub(p.metaAt) < discoveryTTL {
		m := p.meta
		p.mu.Unlock()
		return m, nil
	}
	p.mu.Unlock()
	var m Metadata
	if err := p.getJSON(ctx, strings.TrimSuffix(p.issuer, "/")+DiscoveryPath, &m); err != nil {
		return nil, err
	}
	if err := p.checkMetadata(&m); err != nil {
		return nil, err
	}
	p.mu.Lock()
	p.meta, p.metaAt = &m, p.now()
	p.mu.Unlock()
	return &m, nil
}

func (p *Provider) checkMetadata(m *Metadata) error {
	if m.Issuer != p.issuer {
		return fmt.Errorf("%w: discovery names issuer %q, not %q", ErrProvider, m.Issuer, p.issuer)
	}
	for _, f := range []struct{ name, v string }{
		{"authorization_endpoint", m.AuthorizationEndpoint}, {"token_endpoint", m.TokenEndpoint}, {"jwks_uri", m.JWKSURI},
	} {
		u, err := url.Parse(f.v)
		if err != nil || u.Scheme != "https" || u.Host == "" || u.Fragment != "" {
			return fmt.Errorf("%w: discovery: %s is not an https URL", ErrProvider, f.name)
		}
	}
	if len(m.ResponseTypes) > 0 && !slices.Contains(m.ResponseTypes, "code") {
		return fmt.Errorf("%w: discovery: response type code is not supported", ErrProvider)
	}
	if len(m.CodeChallengeMethods) > 0 && !slices.Contains(m.CodeChallengeMethods, "S256") {
		return fmt.Errorf("%w: discovery: PKCE S256 is not supported", ErrProvider)
	}
	_, err := tokenAuth(m)
	return err
}

// tokenAuth picks client_secret_basic, else client_secret_post. Without
// the list the default of OAuth applies, client_secret_basic.
func tokenAuth(m *Metadata) (string, error) {
	switch {
	case len(m.TokenAuthMethods) == 0, slices.Contains(m.TokenAuthMethods, "client_secret_basic"):
		return "client_secret_basic", nil
	case slices.Contains(m.TokenAuthMethods, "client_secret_post"):
		return "client_secret_post", nil
	}
	return "", fmt.Errorf("%w: discovery: neither client_secret_basic nor client_secret_post is supported", ErrProvider)
}

// AuthURL returns the address the browser goes to: response type code,
// scope openid, PKCE S256 with challenge, state and nonce.
func (p *Provider) AuthURL(ctx context.Context, redirectURI, state, nonce, challenge string) (string, error) {
	m, err := p.Discover(ctx)
	if err != nil {
		return "", err
	}
	u, err := url.Parse(m.AuthorizationEndpoint)
	if err != nil {
		return "", fmt.Errorf("%w: authorization endpoint: %v", ErrProvider, err)
	}
	q := u.Query()
	q.Set("response_type", "code")
	q.Set("client_id", p.clientID)
	q.Set("redirect_uri", redirectURI)
	q.Set("scope", "openid")
	q.Set("state", state)
	q.Set("nonce", nonce)
	q.Set("code_challenge", challenge)
	q.Set("code_challenge_method", "S256")
	u.RawQuery = q.Encode()
	return u.String(), nil
}

// Redeem exchanges code at the token endpoint, verifies the ID token
// against nonce and returns its subject.
func (p *Provider) Redeem(ctx context.Context, code, redirectURI, verifier, nonce string) (string, error) {
	m, err := p.Discover(ctx)
	if err != nil {
		return "", err
	}
	method, err := tokenAuth(m)
	if err != nil {
		return "", err
	}
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	if method == "client_secret_post" {
		form.Set("client_id", p.clientID)
		form.Set("client_secret", p.clientSecret)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, m.TokenEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("%w: token request: %v", ErrProvider, err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if method == "client_secret_basic" {
		// RFC 6749 §2.3.1: both parts form-encoded before Basic.
		req.SetBasicAuth(url.QueryEscape(p.clientID), url.QueryEscape(p.clientSecret))
	}
	var tok struct {
		IDToken string `json:"id_token"`
	}
	if err := p.doJSON(req, &tok); err != nil {
		return "", err
	}
	if tok.IDToken == "" {
		return "", fmt.Errorf("%w: token response has no id_token", ErrProvider)
	}
	return p.VerifyIDToken(ctx, tok.IDToken, nonce)
}

// VerifyIDToken checks the signature (RS256 or ES256 with a key of the
// JWKS), iss, aud, azp, exp, iat and nonce and returns the subject.
func (p *Provider) VerifyIDToken(ctx context.Context, raw, nonce string) (string, error) {
	if len(raw) > maxIDToken {
		return "", fmt.Errorf("%w: too large", ErrToken)
	}
	tok, err := parseJWS(raw)
	if err != nil {
		return "", err
	}
	key, err := p.key(ctx, tok.header.Kid, tok.header.Alg)
	if err != nil {
		return "", err
	}
	if err := key.verify(tok.header.Alg, tok.signed, tok.sig); err != nil {
		return "", err
	}
	var c claims
	if err := json.Unmarshal(tok.payload, &c); err != nil {
		return "", fmt.Errorf("%w: claims: %v", ErrToken, err)
	}
	if err := c.check(p.issuer, p.clientID, nonce, p.now()); err != nil {
		return "", err
	}
	return c.Sub, nil
}

// key returns the key kid of the JWKS for alg. Without kid there must be
// exactly one key for alg. An unknown kid reloads the JWKS, at most once
// per jwksMinRefresh.
func (p *Provider) key(ctx context.Context, kid, alg string) (publicKey, error) {
	p.mu.Lock()
	keys := p.keys
	stale := keys == nil || p.now().Sub(p.keysAt) >= jwksTTL
	p.mu.Unlock()
	if !stale {
		if k, ok := pickKey(keys, kid, alg); ok {
			return k, nil
		}
	}
	p.mu.Lock()
	mayFetch := stale || p.now().Sub(p.keysTry) >= jwksMinRefresh
	if mayFetch {
		p.keysTry = p.now()
	}
	p.mu.Unlock()
	if mayFetch {
		fresh, err := p.fetchKeys(ctx)
		if err != nil {
			return publicKey{}, err
		}
		p.mu.Lock()
		p.keys, p.keysAt = fresh, p.now()
		p.mu.Unlock()
		keys = fresh
	}
	if k, ok := pickKey(keys, kid, alg); ok {
		return k, nil
	}
	return publicKey{}, fmt.Errorf("%w: unknown key", ErrToken)
}

func pickKey(keys map[string]publicKey, kid, alg string) (publicKey, bool) {
	if kid != "" {
		k, ok := keys[kid]
		return k, ok && k.fits(alg)
	}
	var found publicKey
	n := 0
	for _, k := range keys {
		if k.fits(alg) {
			found = k
			n++
		}
	}
	return found, n == 1
}

func (p *Provider) fetchKeys(ctx context.Context) (map[string]publicKey, error) {
	m, err := p.Discover(ctx)
	if err != nil {
		return nil, err
	}
	var set struct {
		Keys []json.RawMessage `json:"keys"`
	}
	if err := p.getJSON(ctx, m.JWKSURI, &set); err != nil {
		return nil, err
	}
	keys := map[string]publicKey{}
	for i, raw := range set.Keys {
		k, ok := parseJWK(raw)
		if !ok {
			continue // other key types and uses are not for us
		}
		id := k.kid
		if id == "" {
			id = fmt.Sprintf("\x00%d", i) // found only by a token without kid
		}
		keys[id] = k
	}
	return keys, nil
}

func (p *Provider) getJSON(ctx context.Context, rawURL string, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrProvider, err)
	}
	req.Header.Set("Accept", "application/json")
	return p.doJSON(req, v)
}

// doJSON sends req over https and decodes a 200 answer of at most
// MaxResponse bytes into v. The body of other answers is not read: it may
// echo the code or the secret.
func (p *Provider) doJSON(req *http.Request, v any) error {
	if req.URL.Scheme != "https" {
		return fmt.Errorf("%w: only https is allowed", ErrProvider)
	}
	host := req.URL.Host
	resp, err := p.http.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err // without the URL, which may hold a query
		}
		return fmt.Errorf("%w: %s: %w", ErrProvider, host, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%w: %s answered %d", ErrProvider, host, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxResponse+1))
	if err != nil {
		return fmt.Errorf("%w: %s: %v", ErrProvider, host, err)
	}
	if len(body) > MaxResponse {
		return fmt.Errorf("%w: %s: answer larger than %d bytes", ErrProvider, host, MaxResponse)
	}
	if err := json.Unmarshal(body, v); err != nil {
		return fmt.Errorf("%w: %s: invalid JSON", ErrProvider, host)
	}
	return nil
}

// Random returns 32 random bytes in base64url, for state, nonce and the
// PKCE verifier.
func Random() string {
	var b [32]byte
	_, _ = rand.Read(b[:]) // never fails; crashes the program if the OS has no randomness
	return base64.RawURLEncoding.EncodeToString(b[:])
}

// Challenge is the PKCE S256 challenge of verifier.
func Challenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
