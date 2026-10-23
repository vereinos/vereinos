// Package extoidctest is a small OpenID provider for tests: discovery,
// JWKS with an RSA and a P-256 key, an authorization step without a page
// (Login) and a token endpoint that checks client authentication, redirect
// URI and PKCE. It runs on an httptest TLS server, so the client under
// test talks https to it through Client().
package extoidctest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Key IDs of the two signing keys in the JWKS.
const (
	KidRSA = "rsa-1"
	KidEC  = "ec-1"
)

// IdP is the test provider. Set its fields before the client under test
// first talks to it.
type IdP struct {
	Server       *httptest.Server
	Issuer       string
	ClientID     string
	ClientSecret string

	RSA *rsa.PrivateKey
	EC  *ecdsa.PrivateKey

	// AuthMethods is token_endpoint_auth_methods_supported of discovery
	// (nil: left out, which means client_secret_basic).
	AuthMethods []string
	// Alg signs the ID tokens of the token endpoint: "RS256" (default) or
	// "ES256".
	Alg string
	// Claims, if set, changes the claims of every ID token the token
	// endpoint issues.
	Claims func(map[string]any)
	// IssuerOverride, if set, is the issuer discovery names.
	IssuerOverride string
	// Now is the clock of the issued tokens; nil means time.Now.
	Now func() time.Time

	// Requests per endpoint.
	Discovery, JWKS, Token atomic.Int32

	mu     sync.Mutex
	grants map[string]grant
}

type grant struct {
	sub, nonce, challenge, redirectURI, clientID string
}

// New starts the provider; it stops with the test.
func New(t testing.TB) *IdP {
	t.Helper()
	rk, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ek, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p := &IdP{ClientID: "vereinos-client", ClientSecret: "s3cr3t:with/special+chars", RSA: rk, EC: ek, Alg: "RS256", grants: map[string]grant{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", p.discovery)
	mux.HandleFunc("GET /jwks", p.jwks)
	mux.HandleFunc("POST /token", p.token)
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Server.Close)
	p.Issuer = p.Server.URL
	return p
}

// Client returns an HTTP client that trusts the server's certificate.
func (p *IdP) Client() *http.Client { return p.Server.Client() }

func (p *IdP) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *IdP) discovery(w http.ResponseWriter, _ *http.Request) {
	p.Discovery.Add(1)
	iss := p.Issuer
	if p.IssuerOverride != "" {
		iss = p.IssuerOverride
	}
	doc := map[string]any{
		"issuer":                           iss,
		"authorization_endpoint":           p.Issuer + "/authorize",
		"token_endpoint":                   p.Issuer + "/token",
		"jwks_uri":                         p.Issuer + "/jwks",
		"response_types_supported":         []string{"code"},
		"code_challenge_methods_supported": []string{"S256"},
	}
	if p.AuthMethods != nil {
		doc["token_endpoint_auth_methods_supported"] = p.AuthMethods
	}
	writeJSON(w, doc)
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (p *IdP) jwks(w http.ResponseWriter, _ *http.Request) {
	p.JWKS.Add(1)
	writeJSON(w, map[string]any{"keys": []map[string]any{
		{"kty": "RSA", "kid": KidRSA, "use": "sig", "alg": "RS256", "n": b64(p.RSA.N.Bytes()), "e": b64(big.NewInt(int64(p.RSA.E)).Bytes())},
		{"kty": "EC", "kid": KidEC, "use": "sig", "crv": "P-256", "x": b64(p.EC.X.FillBytes(make([]byte, 32))), "y": b64(p.EC.Y.FillBytes(make([]byte, 32)))},
		{"kty": "RSA", "kid": "enc-1", "use": "enc", "n": b64(p.RSA.N.Bytes()), "e": "AQAB"},
	}})
}

// Login plays the browser at the provider: it reads the authorization URL
// the client built, signs in as sub and returns the code and state the
// provider would send to the redirect URI.
func (p *IdP) Login(t testing.TB, authURL, sub string) (code, state string) {
	t.Helper()
	u, err := url.Parse(authURL)
	if err != nil {
		t.Fatal(err)
	}
	q := u.Query()
	if got := u.Scheme + "://" + u.Host + u.Path; got != p.Issuer+"/authorize" {
		t.Fatalf("authorization URL %s, want %s/authorize", got, p.Issuer)
	}
	for k, want := range map[string]string{"response_type": "code", "scope": "openid", "code_challenge_method": "S256", "client_id": p.ClientID} {
		if q.Get(k) != want {
			t.Fatalf("authorization URL: %s = %q, want %q", k, q.Get(k), want)
		}
	}
	if q.Get("nonce") == "" || q.Get("state") == "" || len(q.Get("code_challenge")) != 43 {
		t.Fatalf("authorization URL lacks nonce, state or challenge: %s", authURL)
	}
	var raw [16]byte
	_, _ = rand.Read(raw[:])
	code = b64(raw[:])
	p.mu.Lock()
	p.grants[code] = grant{sub: sub, nonce: q.Get("nonce"), challenge: q.Get("code_challenge"), redirectURI: q.Get("redirect_uri"), clientID: q.Get("client_id")}
	p.mu.Unlock()
	return code, q.Get("state")
}

func (p *IdP) token(w http.ResponseWriter, r *http.Request) {
	p.Token.Add(1)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "bad form", http.StatusBadRequest)
		return
	}
	id, secret, basic := r.BasicAuth()
	if basic {
		id, _ = url.QueryUnescape(id)
		secret, _ = url.QueryUnescape(secret)
	} else {
		id, secret = r.PostForm.Get("client_id"), r.PostForm.Get("client_secret")
	}
	if id != p.ClientID || secret != p.ClientSecret {
		w.WriteHeader(http.StatusUnauthorized)
		writeJSON(w, map[string]string{"error": "invalid_client"})
		return
	}
	p.mu.Lock()
	g, ok := p.grants[r.PostForm.Get("code")]
	delete(p.grants, r.PostForm.Get("code"))
	p.mu.Unlock()
	sum := sha256.Sum256([]byte(r.PostForm.Get("code_verifier")))
	if !ok || r.PostForm.Get("grant_type") != "authorization_code" || g.redirectURI != r.PostForm.Get("redirect_uri") ||
		g.clientID != id || b64(sum[:]) != g.challenge {
		w.WriteHeader(http.StatusBadRequest)
		writeJSON(w, map[string]string{"error": "invalid_grant"})
		return
	}
	now := p.now()
	c := map[string]any{"iss": p.Issuer, "sub": g.sub, "aud": p.ClientID, "exp": now.Add(time.Hour).Unix(), "iat": now.Unix(), "nonce": g.nonce, "email": "erika@example.org"}
	if p.Claims != nil {
		p.Claims(c)
	}
	kid := KidRSA
	if p.Alg == "ES256" {
		kid = KidEC
	}
	writeJSON(w, map[string]any{"access_token": "at", "token_type": "Bearer", "id_token": p.Sign(c, p.Alg, kid)})
}

// Sign returns a compact JWS of claims with alg ("RS256", "ES256",
// "HS256" with the client secret, or "none") and kid ("" for none).
func (p *IdP) Sign(claims map[string]any, alg, kid string) string {
	h := map[string]any{"alg": alg, "typ": "JWT"}
	if kid != "" {
		h["kid"] = kid
	}
	hb, _ := json.Marshal(h)
	cb, _ := json.Marshal(claims)
	signed := b64(hb) + "." + b64(cb)
	sum := sha256.Sum256([]byte(signed))
	var sig []byte
	switch alg {
	case "RS256":
		sig, _ = rsa.SignPKCS1v15(rand.Reader, p.RSA, crypto.SHA256, sum[:])
	case "ES256":
		r, s, _ := ecdsa.Sign(rand.Reader, p.EC, sum[:])
		sig = append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	case "HS256":
		m := hmac.New(sha256.New, []byte(p.ClientSecret))
		m.Write([]byte(signed))
		sig = m.Sum(nil)
	case "none":
	default:
		panic(fmt.Sprintf("extoidctest: unknown alg %s", alg))
	}
	return signed + "." + b64(sig)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
