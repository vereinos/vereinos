// Package vostoken checks the tokens the core signs for the module: the
// call tokens of the endpoints /vos/* (sdk/pflicht-endpunkte.md) and the
// ID tokens of the sign-in (docs/module-anmeldung.md). Both are compact JWS
// with ES256 and keys from the JWKS of the core. It is built on the
// standard library after the core's reference (core/internal/modcall),
// which modules must not import.
package vostoken

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
)

var b64 = base64.RawURLEncoding.Strict()

// KeySet holds the ES256 keys of a JWKS by kid.
type KeySet map[string]*ecdsa.PublicKey

// ParseJWKS takes the EC P-256 signing keys out of a JWKS (RFC 7517) and
// skips all others. Two keys with the same kid make it fail.
func ParseJWKS(data []byte) (KeySet, error) {
	var set struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			X   string `json:"x"`
			Y   string `json:"y"`
			Use string `json:"use"`
			Alg string `json:"alg"`
			Kid string `json:"kid"`
		} `json:"keys"`
	}
	if err := json.Unmarshal(data, &set); err != nil {
		return nil, fmt.Errorf("vostoken: jwks: %w", err)
	}
	keys := KeySet{}
	for _, k := range set.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" || k.Kid == "" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "ES256") {
			continue
		}
		x, errX := b64.DecodeString(k.X)
		y, errY := b64.DecodeString(k.Y)
		if errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
			return nil, fmt.Errorf("vostoken: jwks: key %q has invalid coordinates", k.Kid)
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, fmt.Errorf("vostoken: jwks: key %q: %w", k.Kid, err)
		}
		if _, dup := keys[k.Kid]; dup {
			return nil, fmt.Errorf("vostoken: jwks: kid %q appears twice", k.Kid)
		}
		keys[k.Kid] = pub
	}
	return keys, nil
}

// jws is a compact JWS split into its parts, header decoded.
type jws struct {
	header  map[string]json.RawMessage
	parts   []string
	payload map[string]json.RawMessage // set after the signature checks out
}

// split parses token into a compact JWS whose header has alg ES256, a
// non-empty kid and no crit. Other header parameters (jwk, jku, x5u, …)
// are ignored: the key comes from the JWKS only.
func split(token string) (*jws, string, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, "", errors.New("not a compact JWS")
	}
	header, err := decodePart(parts[0])
	if err != nil {
		return nil, "", fmt.Errorf("header: %w", err)
	}
	kid, kidOK := stringMember(header, "kid")
	switch alg, _ := stringMember(header, "alg"); {
	case alg != "ES256":
		return nil, "", errors.New("alg is not ES256")
	case !kidOK || kid == "":
		return nil, "", errors.New("no kid")
	case header["crit"] != nil:
		return nil, "", errors.New("crit is not supported")
	}
	return &jws{header: header, parts: parts}, kid, nil
}

// verify checks the signature (R ‖ S, 32 bytes each, RFC 7518 §3.4) with
// pub and decodes the payload.
func (j *jws) verify(pub *ecdsa.PublicKey) error {
	sig, err := b64.DecodeString(j.parts[2])
	if err != nil || len(sig) != 64 {
		return errors.New("signature is not R ‖ S")
	}
	sum := sha256.Sum256([]byte(j.parts[0] + "." + j.parts[1]))
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return errors.New("signature does not verify")
	}
	payload, err := decodePart(j.parts[1])
	if err != nil {
		return fmt.Errorf("claims: %w", err)
	}
	j.payload = payload
	return nil
}

// decodePart decodes one base64url part into a JSON object. Members are
// matched by their exact name, never case-insensitively.
func decodePart(part string) (map[string]json.RawMessage, error) {
	raw, err := b64.DecodeString(part)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if m == nil {
		return nil, errors.New("not a JSON object")
	}
	return m, nil
}

// stringMember returns member key of m if it is a JSON string.
func stringMember(m map[string]json.RawMessage, key string) (string, bool) {
	raw, ok := m[key]
	if !ok || len(raw) == 0 || raw[0] != '"' {
		return "", false
	}
	var s string
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", false
	}
	return s, true
}

// intMember returns member key of m if it is a JSON integer.
func intMember(m map[string]json.RawMessage, key string) (int64, bool) {
	raw, ok := m[key]
	if !ok || string(raw) == "null" {
		return 0, false
	}
	var n int64
	if err := json.Unmarshal(raw, &n); err != nil {
		return 0, false
	}
	return n, true
}
