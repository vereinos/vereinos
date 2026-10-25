// Package jws signs compact JSON Web Signatures with ES256 (ECDSA P-256
// with SHA-256, RFC 7518 §3.4; compact serialisation, RFC 7515), on the
// standard library only. The OIDC provider signs ID tokens with it, web
// push its VAPID tokens (RFC 8292).
package jws

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
)

var b64 = base64.RawURLEncoding

// header is the protected header; kid is left out when empty.
type header struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid,omitempty"`
}

// SignES256 returns claims as compact JWS of type JWT, signed with priv.
// The signature is R ‖ S, 32 bytes each (RFC 7518 §3.4), not ASN.1. kid
// goes into the header unless it is empty.
func SignES256(priv *ecdsa.PrivateKey, kid string, claims any) (string, error) {
	if priv == nil || priv.Curve != elliptic.P256() {
		return "", errors.New("jws: key is not on P-256")
	}
	h, err := json.Marshal(header{Alg: "ES256", Typ: "JWT", Kid: kid})
	if err != nil {
		return "", fmt.Errorf("jws: encode header: %w", err)
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("jws: encode claims: %w", err)
	}
	input := b64.EncodeToString(h) + "." + b64.EncodeToString(payload)
	sum := sha256.Sum256([]byte(input))
	r, s, err := ecdsa.Sign(rand.Reader, priv, sum[:])
	if err != nil {
		return "", fmt.Errorf("jws: sign: %w", err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	return input + "." + b64.EncodeToString(sig), nil
}
