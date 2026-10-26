package modcall

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"time"
)

// The rules of sdk/pflicht-endpunkte.md.
const (
	// TokenType is the typ header of a call token.
	TokenType = "vos-call+jwt"
	// MaxLifetime is the longest exp − iat a module accepts.
	MaxLifetime = 300 * time.Second
	// ClockSkew is the tolerance for clocks of core and module.
	ClockSkew = 30 * time.Second
	// MaxTokenLen bounds the work for a forged header.
	MaxTokenLen = 4096
	// RejectBody is the body of every refusal, whatever the reason.
	RejectBody = "unauthorized\n"
	// MaxSafeInt (2^53 − 1, Number.MAX_SAFE_INTEGER) bounds exp. With
	// 0 ≤ iat, exp − iat cannot overflow, and every accepted time is exact
	// in JavaScript, so a module in TypeScript decides the same.
	MaxSafeInt = 1<<53 - 1
)

// ErrInvalidToken wraps every reason Verify refuses a request.
var ErrInvalidToken = errors.New("modcall: invalid call token")

var b64 = base64.RawURLEncoding.Strict()

// KeySet holds the ES256 keys of the JWKS of the issuer by kid.
type KeySet map[string]*ecdsa.PublicKey

// ParseJWKS takes the EC P-256 signing keys out of a JWKS (RFC 7517) and
// skips all others. Two keys with the same kid make it fail, so the key
// for a kid is never a guess.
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
		return nil, fmt.Errorf("modcall: jwks: %w", err)
	}
	keys := KeySet{}
	for _, k := range set.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" || k.Kid == "" || (k.Use != "" && k.Use != "sig") || (k.Alg != "" && k.Alg != "ES256") {
			continue
		}
		x, errX := b64.DecodeString(k.X)
		y, errY := b64.DecodeString(k.Y)
		if errX != nil || errY != nil || len(x) != 32 || len(y) != 32 {
			return nil, fmt.Errorf("modcall: jwks: key %q has invalid coordinates", k.Kid)
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), append(append([]byte{4}, x...), y...))
		if err != nil {
			return nil, fmt.Errorf("modcall: jwks: key %q: %w", k.Kid, err)
		}
		if _, dup := keys[k.Kid]; dup {
			return nil, fmt.Errorf("modcall: jwks: kid %q appears twice", k.Kid)
		}
		keys[k.Kid] = pub
	}
	return keys, nil
}

// Claims are the claims of a call token.
type Claims struct {
	Iss     string `json:"iss"`
	Aud     string `json:"aud"`
	Iat     int64  `json:"iat"`
	Exp     int64  `json:"exp"`
	Jti     string `json:"jti"`
	Htm     string `json:"htm"`
	VosPath string `json:"vos_path"`
}

// Verify checks the call token of r by the rules of
// sdk/pflicht-endpunkte.md, in their order: keys only from the JWKS of
// issuer, aud = moduleID, now as current time. It is the Go reference of
// the check a module does before it touches any data. Every refusal wraps
// ErrInvalidToken; the reason is for tests and must not reach the caller
// (answer with Reject) nor a log together with the token.
func Verify(r *http.Request, keys KeySet, issuer, moduleID string, now time.Time) (Claims, error) {
	fail := func(reason string) (Claims, error) { return Claims{}, fmt.Errorf("%w: %s", ErrInvalidToken, reason) }

	// 1. Bearer token, alg, typ, kid.
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return fail("not exactly one Authorization header")
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return fail("not a bearer token")
	}
	if len(token) > MaxTokenLen {
		return fail("token too long")
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return fail("not a compact JWS")
	}
	header, err := decodePart(parts[0])
	if err != nil {
		return fail("header: " + err.Error())
	}
	kid, kidOK := stringMember(header, "kid")
	switch alg, _ := stringMember(header, "alg"); {
	case alg != "ES256":
		return fail("alg is not ES256")
	case !hasString(header, "typ", TokenType):
		return fail("typ is not " + TokenType)
	case !kidOK || kid == "":
		return fail("no kid")
	case header["crit"] != nil:
		return fail("crit is not supported")
	}

	// 2. The key comes from the JWKS of the issuer only.
	pub := keys[kid]
	if pub == nil {
		return fail("unknown kid")
	}

	// 3. Signature, iss, aud and the claims every token carries.
	sig, err := b64.DecodeString(parts[2])
	if err != nil || len(sig) != 64 {
		return fail("signature is not R ‖ S")
	}
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(pub, sum[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		return fail("signature does not verify")
	}
	claims, err := decodePart(parts[1])
	if err != nil {
		return fail("claims: " + err.Error())
	}
	var c Claims
	var ok1, ok2, ok3, ok4, ok5, ok6, ok7 bool
	c.Iss, ok1 = stringMember(claims, "iss")
	c.Aud, ok2 = stringMember(claims, "aud")
	c.Iat, ok3 = intMember(claims, "iat")
	c.Exp, ok4 = intMember(claims, "exp")
	c.Jti, ok5 = stringMember(claims, "jti")
	c.Htm, ok6 = stringMember(claims, "htm")
	c.VosPath, ok7 = stringMember(claims, "vos_path")
	switch {
	case !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7):
		return fail("a claim is missing or of the wrong type")
	case c.Iss != issuer:
		return fail("wrong iss")
	case c.Aud != moduleID:
		return fail("wrong aud")
	case c.Jti == "":
		return fail("no jti")
	}

	// 4. Time, with ClockSkew for the clocks of core and module.
	if c.Iat < 0 || c.Exp > MaxSafeInt {
		return fail("time out of range")
	}
	if c.Exp <= c.Iat || c.Exp-c.Iat > int64(MaxLifetime/time.Second) {
		return fail("lifetime out of range")
	}
	if time.Unix(c.Iat, 0).After(now.Add(ClockSkew)) {
		return fail("issued in the future")
	}
	if !now.Before(time.Unix(c.Exp, 0).Add(ClockSkew)) {
		return fail("expired")
	}

	// 5. Bound to this method and this request target, byte for byte.
	target := r.RequestURI
	if target == "" {
		target = r.URL.RequestURI()
	}
	if c.Htm != r.Method {
		return fail("wrong method")
	}
	if c.VosPath != target {
		return fail("wrong path")
	}
	return c, nil
}

// decodePart decodes one base64url part of a compact JWS into a JSON
// object. Members are matched by their exact name, never case-insensitively
// like encoding/json does with structs.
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

func hasString(m map[string]json.RawMessage, key, want string) bool {
	s, ok := stringMember(m, key)
	return ok && s == want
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

// Reject writes the one answer to a request Verify refuses: 401 with
// WWW-Authenticate: Bearer, no-store and RejectBody, the same for every
// reason and every subject.
func Reject(w http.ResponseWriter) {
	h := w.Header()
	h.Set("WWW-Authenticate", "Bearer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, RejectBody)
}
