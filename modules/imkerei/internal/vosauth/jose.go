// Package vosauth checks the tokens the core signs for this module: call
// tokens of the endpoints /vos/* (sdk/pflicht-endpunkte.md) and ID tokens
// of the sign-in (docs/module-anmeldung.md). Both are compact JWS with
// ES256, verified against the JWKS of the core, on the standard library
// only. core/internal/modcall and core/internal/oidc are the models; a
// module never imports them.
package vosauth

import (
	"crypto/ecdsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"math/big"
	"slices"
	"strings"
)

var b64 = base64.RawURLEncoding.Strict()

// jws is a compact JWS split into its parts, header and claims decoded.
type jws struct {
	header  map[string]json.RawMessage
	claims  map[string]json.RawMessage
	input   string // header "." payload, the signing input
	payload string
	sig     string
}

// parseJWS splits token and decodes the header. The claims are decoded
// only after the signature verified (see verify).
func parseJWS(token string) (*jws, error) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, errors.New("not a compact JWS")
	}
	header, err := decodePart(parts[0])
	if err != nil {
		return nil, errors.New("header: " + err.Error())
	}
	return &jws{header: header, input: parts[0] + "." + parts[1], payload: parts[1], sig: parts[2]}, nil
}

// checkHeader checks alg, typ and kid of the protected header and refuses
// crit. typ must be one of typs; "" stands for a missing typ.
func (t *jws) checkHeader(typs ...string) (kid string, err error) {
	if alg, _ := stringMember(t.header, "alg"); alg != "ES256" {
		return "", errors.New("alg is not ES256")
	}
	typ, ok := stringMember(t.header, "typ")
	if _, present := t.header["typ"]; present && !ok {
		return "", errors.New("typ is not a string")
	}
	if !slices.Contains(typs, typ) {
		return "", errors.New("wrong typ")
	}
	kid, ok = stringMember(t.header, "kid")
	if !ok || kid == "" {
		return "", errors.New("no kid")
	}
	if t.header["crit"] != nil {
		return "", errors.New("crit is not supported")
	}
	return kid, nil
}

// verify checks the signature R ‖ S (RFC 7518 §3.4) with pub and decodes
// the claims.
func (t *jws) verify(pub *ecdsa.PublicKey) error {
	sig, err := b64.DecodeString(t.sig)
	if err != nil || len(sig) != 64 {
		return errors.New("signature is not R ‖ S")
	}
	sum := sha256.Sum256([]byte(t.input))
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return errors.New("signature does not verify")
	}
	claims, err := decodePart(t.payload)
	if err != nil {
		return errors.New("claims: " + err.Error())
	}
	t.claims = claims
	return nil
}

// decodePart decodes one base64url part into a JSON object. Members are
// matched by their exact name, never case-insensitively like
// encoding/json does with structs.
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

// intMember returns member key of m if it is a JSON integer (no fraction,
// no exponent).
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
