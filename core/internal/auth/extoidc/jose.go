package extoidc

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"strings"
	"time"
)

// The JOSE subset of ID tokens: compact JWS signed with RS256 or ES256.
// Every other algorithm, "none" and HMAC included, is refused before any
// key is looked at.

const (
	algRS256 = "RS256"
	algES256 = "ES256"

	minRSABits = 2048
)

type jwsHeader struct {
	Alg  string          `json:"alg"`
	Kid  string          `json:"kid"`
	Crit json.RawMessage `json:"crit"`
}

type jws struct {
	header  jwsHeader
	payload []byte
	signed  []byte // header.payload as sent
	sig     []byte
}

func b64(s string) ([]byte, error) {
	if strings.ContainsAny(s, "=+/") {
		return nil, errors.New("not base64url")
	}
	return base64.RawURLEncoding.DecodeString(s)
}

func parseJWS(raw string) (jws, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return jws{}, fmt.Errorf("%w: not a compact JWS", ErrToken)
	}
	hb, err := b64(parts[0])
	if err != nil {
		return jws{}, fmt.Errorf("%w: header: %v", ErrToken, err)
	}
	var t jws
	if err := json.Unmarshal(hb, &t.header); err != nil {
		return jws{}, fmt.Errorf("%w: header: %v", ErrToken, err)
	}
	if t.header.Alg != algRS256 && t.header.Alg != algES256 {
		return jws{}, fmt.Errorf("%w: algorithm %q is not allowed", ErrToken, t.header.Alg)
	}
	if len(t.header.Crit) > 0 {
		return jws{}, fmt.Errorf("%w: critical header parameters are not supported", ErrToken)
	}
	if t.payload, err = b64(parts[1]); err != nil {
		return jws{}, fmt.Errorf("%w: payload: %v", ErrToken, err)
	}
	if t.sig, err = b64(parts[2]); err != nil {
		return jws{}, fmt.Errorf("%w: signature: %v", ErrToken, err)
	}
	t.signed = []byte(parts[0] + "." + parts[1])
	return t, nil
}

// publicKey is a signing key of the provider's JWKS, for one algorithm.
type publicKey struct {
	kid string
	alg string
	rsa *rsa.PublicKey
	ec  *ecdsa.PublicKey
}

func (k publicKey) fits(alg string) bool { return k.alg != "" && k.alg == alg }

func (k publicKey) verify(alg string, signed, sig []byte) error {
	if !k.fits(alg) {
		return fmt.Errorf("%w: key does not fit the algorithm", ErrToken)
	}
	sum := sha256.Sum256(signed)
	switch alg {
	case algRS256:
		if rsa.VerifyPKCS1v15(k.rsa, crypto.SHA256, sum[:], sig) == nil {
			return nil
		}
	case algES256:
		if len(sig) == 64 {
			r, s := new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])
			if ecdsa.Verify(k.ec, sum[:], r, s) {
				return nil
			}
		}
	}
	return fmt.Errorf("%w: bad signature", ErrToken)
}

type jwk struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Use string `json:"use"`
	Alg string `json:"alg"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

// parseJWK returns a signing key for RS256 or ES256, or false for anything
// else (encryption keys, other curves and types, broken keys).
func parseJWK(raw json.RawMessage) (publicKey, bool) {
	var j jwk
	if err := json.Unmarshal(raw, &j); err != nil || (j.Use != "" && j.Use != "sig") {
		return publicKey{}, false
	}
	switch j.Kty {
	case "RSA":
		if j.Alg != "" && j.Alg != algRS256 {
			return publicKey{}, false
		}
		n, err1 := b64(j.N)
		e, err2 := b64(j.E)
		if err1 != nil || err2 != nil || len(e) == 0 || len(e) > 4 {
			return publicKey{}, false
		}
		exp := int(new(big.Int).SetBytes(e).Int64())
		pub := &rsa.PublicKey{N: new(big.Int).SetBytes(n), E: exp}
		if pub.N.BitLen() < minRSABits || exp < 3 || exp%2 == 0 {
			return publicKey{}, false
		}
		return publicKey{kid: j.Kid, alg: algRS256, rsa: pub}, true
	case "EC":
		if j.Crv != "P-256" || (j.Alg != "" && j.Alg != algES256) {
			return publicKey{}, false
		}
		x, err1 := b64(j.X)
		y, err2 := b64(j.Y)
		if err1 != nil || err2 != nil || len(x) != 32 || len(y) != 32 {
			return publicKey{}, false
		}
		pub, err := ecdsa.ParseUncompressedPublicKey(elliptic.P256(), slices.Concat([]byte{4}, x, y))
		if err != nil {
			return publicKey{}, false
		}
		return publicKey{kid: j.Kid, alg: algES256, ec: pub}, true
	}
	return publicKey{}, false
}

// audience is the aud claim: one string or an array of strings.
type audience []string

func (a *audience) UnmarshalJSON(b []byte) error {
	var one string
	if err := json.Unmarshal(b, &one); err == nil {
		*a = audience{one}
		return nil
	}
	var many []string
	if err := json.Unmarshal(b, &many); err != nil {
		return err
	}
	*a = many
	return nil
}

type claims struct {
	Iss   string   `json:"iss"`
	Sub   string   `json:"sub"`
	Aud   audience `json:"aud"`
	Azp   string   `json:"azp"`
	Exp   *float64 `json:"exp"`
	Iat   *float64 `json:"iat"`
	Nonce string   `json:"nonce"`
}

// check applies OIDC Core 1.0 §3.1.3.7 with ClockSkew for exp and iat.
func (c claims) check(issuer, clientID, nonce string, now time.Time) error {
	switch {
	case c.Iss != issuer:
		return fmt.Errorf("%w: wrong issuer", ErrToken)
	case !slices.Contains(c.Aud, clientID):
		return fmt.Errorf("%w: wrong audience", ErrToken)
	case len(c.Aud) > 1 && c.Azp != clientID:
		return fmt.Errorf("%w: several audiences without matching azp", ErrToken)
	case c.Azp != "" && c.Azp != clientID:
		return fmt.Errorf("%w: wrong azp", ErrToken)
	case c.Exp == nil || c.Iat == nil:
		return fmt.Errorf("%w: exp or iat missing", ErrToken)
	case !now.Before(unix(*c.Exp).Add(ClockSkew)):
		return fmt.Errorf("%w: expired", ErrToken)
	case unix(*c.Iat).After(now.Add(ClockSkew)):
		return fmt.Errorf("%w: issued in the future", ErrToken)
	case nonce == "" || subtle.ConstantTimeCompare([]byte(c.Nonce), []byte(nonce)) != 1:
		return fmt.Errorf("%w: wrong nonce", ErrToken)
	case c.Sub == "" || len(c.Sub) > maxSubject:
		return fmt.Errorf("%w: subject missing or too long", ErrToken)
	}
	return nil
}

func unix(f float64) time.Time {
	sec := int64(f)
	return time.Unix(sec, int64((f-float64(sec))*1e9))
}
