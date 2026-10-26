package vostoken

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Rules of sdk/pflicht-endpunkte.md.
const (
	CallTokenType = "vos-call+jwt"
	MaxLifetime   = 300 * time.Second
	ClockSkew     = 30 * time.Second
	MaxTokenLen   = 4096
	RejectBody    = "unauthorized\n"
	MaxSafeInt    = 1<<53 - 1
)

// ErrInvalid wraps every reason a token is refused. The reason is for
// tests; it must reach neither the caller nor a log next to the token.
var ErrInvalid = errors.New("vostoken: invalid token")

// Verifier checks tokens for one module.
type Verifier struct {
	Keys     *Keys
	ModuleID string
}

// VerifyCall checks the call token of r by steps 1 to 5 of
// sdk/pflicht-endpunkte.md, in their order, with now as current time.
func (v *Verifier) VerifyCall(ctx context.Context, r *http.Request, now time.Time) error {
	fail := func(reason string) error { return fmt.Errorf("%w: %s", ErrInvalid, reason) }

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
	j, kid, err := split(token)
	if err != nil {
		return fail(err.Error())
	}
	if typ, _ := stringMember(j.header, "typ"); typ != CallTokenType {
		return fail("typ is not " + CallTokenType)
	}

	// 2. The key comes from the JWKS of the issuer only.
	pub, err := v.Keys.Key(ctx, kid)
	if err != nil {
		return fail("key: " + err.Error())
	}
	issuer, err := v.Keys.Issuer(ctx)
	if err != nil {
		return fail(err.Error())
	}

	// 3. Signature and claims.
	if err := j.verify(pub); err != nil {
		return fail(err.Error())
	}
	c := j.payload
	iss, ok1 := stringMember(c, "iss")
	aud, ok2 := stringMember(c, "aud")
	iat, ok3 := intMember(c, "iat")
	exp, ok4 := intMember(c, "exp")
	jti, ok5 := stringMember(c, "jti")
	htm, ok6 := stringMember(c, "htm")
	path, ok7 := stringMember(c, "vos_path")
	switch {
	case !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7):
		return fail("a claim is missing or of the wrong type")
	case iss != issuer:
		return fail("wrong iss")
	case aud != v.ModuleID:
		return fail("wrong aud")
	case jti == "":
		return fail("no jti")
	}

	// 4. Time.
	if iat < 0 || exp > MaxSafeInt {
		return fail("time out of range")
	}
	if exp <= iat || exp-iat > int64(MaxLifetime/time.Second) {
		return fail("lifetime out of range")
	}
	if time.Unix(iat, 0).After(now.Add(ClockSkew)) {
		return fail("issued in the future")
	}
	if !now.Before(time.Unix(exp, 0).Add(ClockSkew)) {
		return fail("expired")
	}

	// 5. Bound to this method and the raw request target, byte for byte.
	target := r.RequestURI
	if target == "" {
		target = r.URL.RequestURI()
	}
	if htm != r.Method {
		return fail("wrong method")
	}
	if path != target {
		return fail("wrong path")
	}
	return nil
}

// Reject writes the one answer to a refused call: the same for every
// reason and every subject.
func Reject(w http.ResponseWriter) {
	h := w.Header()
	h.Set("WWW-Authenticate", "Bearer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, RejectBody)
}
