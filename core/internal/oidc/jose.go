package oidc

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
)

// The JOSE subset the provider needs: ES256 (ECDSA P-256 with SHA-256,
// RFC 7518 §3.4), compact JWS (RFC 7515) and EC JWKs (RFC 7517). Built on
// the standard library only, see docs/module-anmeldung.md.

var b64 = base64.RawURLEncoding

// signingKey is the active key for ID tokens.
type signingKey struct {
	kid  string
	priv *ecdsa.PrivateKey
}

// jwk is a public EC key as JSON Web Key.
type jwk struct {
	Kty string `json:"kty"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	Kid string `json:"kid"`
}

// jwks is a JSON Web Key Set.
type jwks struct {
	Keys []jwk `json:"keys"`
}

// pointXY returns the coordinates of a P-256 public key, 32 bytes each.
func pointXY(pub *ecdsa.PublicKey) (x, y []byte, err error) {
	if pub.Curve != elliptic.P256() {
		return nil, nil, fmt.Errorf("oidc: key is not on P-256")
	}
	b, err := pub.Bytes()
	if err != nil {
		return nil, nil, fmt.Errorf("oidc: encode public key: %w", err)
	}
	// Uncompressed point: 0x04 ‖ X ‖ Y.
	return b[1:33], b[33:65], nil
}

// thumbprint is the RFC 7638 thumbprint of an EC public key: SHA-256 of
// the required members in lexicographic order, without whitespace.
func thumbprint(pub *ecdsa.PublicKey) (string, error) {
	x, y, err := pointXY(pub)
	if err != nil {
		return "", err
	}
	canon := `{"crv":"P-256","kty":"EC","x":"` + b64.EncodeToString(x) + `","y":"` + b64.EncodeToString(y) + `"}`
	sum := sha256.Sum256([]byte(canon))
	return b64.EncodeToString(sum[:]), nil
}

func (k *signingKey) jwk() (jwk, error) {
	x, y, err := pointXY(&k.priv.PublicKey)
	if err != nil {
		return jwk{}, err
	}
	return jwk{Kty: "EC", Crv: "P-256", X: b64.EncodeToString(x), Y: b64.EncodeToString(y), Use: "sig", Alg: "ES256", Kid: k.kid}, nil
}

// sign returns claims as compact JWS with ES256: the signature is R ‖ S,
// 32 bytes each (RFC 7518 §3.4), not ASN.1.
func (k *signingKey) sign(claims any) (string, error) {
	header, err := json.Marshal(struct {
		Alg string `json:"alg"`
		Typ string `json:"typ"`
		Kid string `json:"kid"`
	}{"ES256", "JWT", k.kid})
	if err != nil {
		return "", fmt.Errorf("oidc: encode header: %w", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("oidc: encode claims: %w", err)
	}
	input := b64.EncodeToString(header) + "." + b64.EncodeToString(payload)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, k.priv, sum[:])
	if err != nil {
		return "", fmt.Errorf("oidc: sign: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + b64.EncodeToString(sig), nil
}
