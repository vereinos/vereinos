// Package vosauthtest builds what tests of a module need from the core:
// signing keys, a JWKS, call tokens and ID tokens. Only tests import it;
// packaging/vosauthtest_test.go keeps it out of every program and image build context.
package vosauthtest

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"testing"
	"time"
)

var b64 = base64.RawURLEncoding

// Key is a signing key of the core.
type Key struct {
	Kid  string
	Priv *ecdsa.PrivateKey
}

// NewKey returns a fresh P-256 key with kid.
func NewKey(t testing.TB, kid string) Key {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return Key{Kid: kid, Priv: priv}
}

// JWKS returns the public JWKS of keys. It panics only on a key that is
// not P-256, which NewKey never returns; so it needs no testing.TB and a
// fake server can call it from its own goroutine.
func JWKS(keys ...Key) []byte {
	type jwk struct {
		Kty string `json:"kty"`
		Crv string `json:"crv"`
		X   string `json:"x"`
		Y   string `json:"y"`
		Use string `json:"use"`
		Alg string `json:"alg"`
		Kid string `json:"kid"`
	}
	set := struct {
		Keys []jwk `json:"keys"`
	}{Keys: []jwk{}}
	for _, k := range keys {
		b, err := k.Priv.PublicKey.Bytes()
		if err != nil || len(b) != 65 {
			panic("vosauthtest: not a P-256 key")
		}
		set.Keys = append(set.Keys, jwk{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(b[1:33]), Y: b64.EncodeToString(b[33:65]), Use: "sig", Alg: "ES256", Kid: k.Kid})
	}
	data, err := json.Marshal(set)
	if err != nil {
		panic(err)
	}
	return data
}

// Sign returns header and claims as compact JWS signed with ES256 by k,
// whatever header says, so tests can build any token.
func (k Key) Sign(t testing.TB, header, claims any) string {
	t.Helper()
	input := encode(t, header) + "." + encode(t, claims)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, k.Priv, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + b64.EncodeToString(sig)
}

func encode(t testing.TB, v any) string {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b64.EncodeToString(data)
}

// CallToken returns a valid call token of issuer for module, method and
// target, issued at now and valid for a minute.
func (k Key) CallToken(t testing.TB, issuer, module, method, target string, now time.Time) string {
	t.Helper()
	return k.Sign(t, map[string]any{"alg": "ES256", "typ": "vos-call+jwt", "kid": k.Kid}, map[string]any{
		"iss": issuer, "aud": module, "iat": now.Unix(), "exp": now.Unix() + 60,
		"jti": "AAECAwQFBgcICQoLDA0ODw", "htm": method, "vos_path": target,
	})
}

// CallTokenBody is CallToken for a request with body: the token is bound
// to it by the claim vos_body_sha256.
func (k Key) CallTokenBody(t testing.TB, issuer, module, method, target string, body []byte, now time.Time) string {
	t.Helper()
	sum := sha256.Sum256(body)
	return k.Sign(t, map[string]any{"alg": "ES256", "typ": "vos-call+jwt", "kid": k.Kid}, map[string]any{
		"iss": issuer, "aud": module, "iat": now.Unix(), "exp": now.Unix() + 60,
		"jti": "AAECAwQFBgcICQoLDA0ODw", "htm": method, "vos_path": target,
		"vos_body_sha256": b64.EncodeToString(sum[:]),
	})
}

// IDHeader is the header of an ID token of the core.
func (k Key) IDHeader() map[string]any {
	return map[string]any{"alg": "ES256", "typ": "JWT", "kid": k.Kid}
}

// IDClaims returns the claims of a valid ID token, issued at now and valid
// for 5 minutes like the core's, to be changed by tests.
func IDClaims(issuer, clientID, sub, name, nonce string, rights []string, now time.Time) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": clientID, "iat": now.Unix(), "exp": now.Unix() + 300, "auth_time": now.Unix(),
		"nonce": nonce, "sub": sub, "name": name, "vos_rights": rights,
	}
}

// WithGuest sets the claim "vos_guest" of claims (from IDClaims) as the
// core does for a guest account; false removes it, as for a member.
func WithGuest(claims map[string]any, guest bool) map[string]any {
	if guest {
		claims["vos_guest"] = true
	} else {
		delete(claims, "vos_guest")
	}
	return claims
}

// WithLocale sets the claim "locale" of claims (from IDClaims) to locale,
// as the core does for an account that chose a language; "" removes it.
func WithLocale(claims map[string]any, locale string) map[string]any {
	if locale == "" {
		delete(claims, "locale")
	} else {
		claims["locale"] = locale
	}
	return claims
}
