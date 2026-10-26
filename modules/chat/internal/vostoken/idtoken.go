package vostoken

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"time"
)

// MaxSubjectLen bounds the subject a module stores; the core's pairwise
// subject has 43 characters.
const MaxSubjectLen = 255

// VerifyIDToken checks an ID token of the sign-in (OIDC Core §3.1.3.7)
// and returns its subject: ES256 with a key of the JWKS, typ JWT or none
// (never a call token), iss = issuer, aud = module ID, exp and iat with
// ClockSkew, nonce = the one sent with the request.
func (v *Verifier) VerifyIDToken(ctx context.Context, token, nonce string, now time.Time) (string, error) {
	fail := func(reason string) (string, error) { return "", fmt.Errorf("%w: %s", ErrInvalid, reason) }
	if len(token) > 16*MaxTokenLen {
		return fail("token too long")
	}
	j, kid, err := split(token)
	if err != nil {
		return fail(err.Error())
	}
	if _, ok := j.header["typ"]; ok {
		if typ, _ := stringMember(j.header, "typ"); typ != "JWT" {
			return fail("typ is not JWT")
		}
	}
	pub, err := v.Keys.Key(ctx, kid)
	if err != nil {
		return fail("key: " + err.Error())
	}
	issuer, err := v.Keys.Issuer(ctx)
	if err != nil {
		return fail(err.Error())
	}
	if err := j.verify(pub); err != nil {
		return fail(err.Error())
	}
	c := j.payload
	iss, ok1 := stringMember(c, "iss")
	sub, ok2 := stringMember(c, "sub")
	iat, ok3 := intMember(c, "iat")
	exp, ok4 := intMember(c, "exp")
	got, ok5 := stringMember(c, "nonce")
	switch {
	case !(ok1 && ok2 && ok3 && ok4 && ok5):
		return fail("a claim is missing or of the wrong type")
	case iss != issuer:
		return fail("wrong iss")
	case !audience(c, v.ModuleID):
		return fail("wrong aud")
	case nonce == "" || subtle.ConstantTimeCompare([]byte(got), []byte(nonce)) != 1:
		return fail("wrong nonce")
	case !validSubject(sub):
		return fail("invalid sub")
	}
	if iat < 0 || exp > MaxSafeInt || exp <= iat {
		return fail("time out of range")
	}
	if time.Unix(iat, 0).After(now.Add(ClockSkew)) {
		return fail("issued in the future")
	}
	if !now.Before(time.Unix(exp, 0).Add(ClockSkew)) {
		return fail("expired")
	}
	return sub, nil
}

// audience reports whether aud is the module ID: a string, or a list with
// the module ID as its only entry (more audiences would need azp).
func audience(c map[string]json.RawMessage, moduleID string) bool {
	if s, ok := stringMember(c, "aud"); ok {
		return s == moduleID
	}
	var list []string
	raw, ok := c["aud"]
	if !ok || json.Unmarshal(raw, &list) != nil {
		return false
	}
	return len(list) == 1 && list[0] == moduleID
}

// validSubject accepts 1 to MaxSubjectLen printable ASCII characters
// without spaces: a subject goes into paths and keys and must not carry
// separators.
func validSubject(s string) bool {
	if s == "" || len(s) > MaxSubjectLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] <= ' ' || s[i] > '~' {
			return false
		}
	}
	return true
}

// ValidSubject reports whether s can be the subject of an account.
func ValidSubject(s string) bool { return validSubject(s) }
