package vosauth_test

// What the tests need from the core: signing keys, a JWKS, call tokens and
// ID tokens. A copy of modules/imkerei/internal/vostest, because sdk/ must
// not import a module.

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

// testKey is a signing key of the core.
type testKey struct {
	Kid  string
	Priv *ecdsa.PrivateKey
}

// newKey returns a fresh P-256 key with kid.
func newKey(t testing.TB, kid string) testKey {
	t.Helper()
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return testKey{Kid: kid, Priv: priv}
}

// jwksOf returns the public JWKS of keys.
func jwksOf(t testing.TB, keys ...testKey) []byte {
	t.Helper()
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
		if err != nil {
			t.Fatal(err)
		}
		set.Keys = append(set.Keys, jwk{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(b[1:33]), Y: b64.EncodeToString(b[33:65]), Use: "sig", Alg: "ES256", Kid: k.Kid})
	}
	data, err := json.Marshal(set)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// Sign returns header and claims as compact JWS signed with ES256 by k,
// whatever header says, so tests can build any token.
func (k testKey) Sign(t testing.TB, header, claims any) string {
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
// target, issued at now.
func (k testKey) CallToken(t testing.TB, issuer, module, method, target string, now time.Time) string {
	t.Helper()
	return k.Sign(t, map[string]any{"alg": "ES256", "typ": "vos-call+jwt", "kid": k.Kid}, map[string]any{
		"iss": issuer, "aud": module, "iat": now.Unix(), "exp": now.Unix() + 60,
		"jti": "AAECAwQFBgcICQoLDA0ODw", "htm": method, "vos_path": target,
	})
}

// IDHeader is the header of an ID token of the core.
func (k testKey) IDHeader() map[string]any {
	return map[string]any{"alg": "ES256", "typ": "JWT", "kid": k.Kid}
}

// idClaims returns the claims of a valid ID token, to be changed by tests.
func idClaims(issuer, clientID, sub, name, nonce string, rights []string, now time.Time) map[string]any {
	return map[string]any{
		"iss": issuer, "aud": clientID, "iat": now.Unix(), "exp": now.Unix() + 300, "auth_time": now.Unix(),
		"nonce": nonce, "sub": sub, "name": name, "vos_rights": rights,
	}
}
