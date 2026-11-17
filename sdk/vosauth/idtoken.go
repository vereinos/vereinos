package vosauth

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"regexp"
	"time"
)

// Limits for the claims of an ID token; the core stays far below them.
const (
	maxSubLen     = 256
	maxNameLen    = 512
	maxRights     = 256
	maxRightLen   = 128
	maxIDTokenLen = 16 << 10
	maxLocaleLen  = 35
)

// localePattern is the shape of a BCP 47 tag as the core sends it ("de",
// "zh-Hans"); stricter than BCP 47 would be is fine, the core sends less.
var localePattern = regexp.MustCompile(`^[a-z]{2,3}(-[A-Za-z0-9]{1,8})*$`)

// Identity is what an ID token says about the signed-in account.
type Identity struct {
	// Sub is the pairwise subject of the account for this module.
	Sub    string
	Name   string
	Rights []string
	// Locale is the language the account chose in the core (claim
	// "locale", e.g. "fr" or "zh-Hans"); "" if it chose none or the value
	// is malformed. Then fall back to the browser language, else English.
	Locale string
	// Guest is true for a guest account (claim "vos_guest"): someone a
	// member invited to help, not a member. A module gives a guest access
	// only to what a member shared with it (docs/module-anmeldung.md).
	Guest bool
}

// IDTokenCheck holds what an ID token must match.
type IDTokenCheck struct {
	Keys     Keys
	Issuer   string
	ClientID string
	Nonce    string
	Now      time.Time
}

// VerifyIDToken checks an ID token of the core (OIDC Core §3.1.3.7): ES256
// with a key of the JWKS, typ JWT or none (a call token is refused by its
// typ), iss, aud, nonce and time, and returns sub, name, vos_rights,
// locale and vos_guest. A vos_guest that is not a boolean makes the token
// invalid: a module must never take a guest for a member.
func VerifyIDToken(ctx context.Context, token string, c IDTokenCheck) (Identity, error) {
	if token == "" || len(token) > maxIDTokenLen {
		return Identity{}, invalid("empty or too long")
	}
	t, err := parseJWS(token)
	if err != nil {
		return Identity{}, invalid(err.Error())
	}
	kid, err := t.checkHeader("JWT", "")
	if err != nil {
		return Identity{}, invalid(err.Error())
	}
	pub := c.Keys.Key(ctx, kid)
	if pub == nil {
		return Identity{}, invalid("unknown kid")
	}
	if err := t.verify(pub); err != nil {
		return Identity{}, invalid(err.Error())
	}
	iss, ok1 := stringMember(t.claims, "iss")
	aud, ok2 := stringMember(t.claims, "aud")
	iat, ok3 := intMember(t.claims, "iat")
	exp, ok4 := intMember(t.claims, "exp")
	nonce, ok5 := stringMember(t.claims, "nonce")
	sub, ok6 := stringMember(t.claims, "sub")
	name, ok7 := stringMember(t.claims, "name")
	switch {
	case !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7):
		return Identity{}, invalid("a claim is missing or of the wrong type")
	case iss != c.Issuer:
		return Identity{}, invalid("wrong iss")
	case aud != c.ClientID:
		return Identity{}, invalid("wrong aud")
	case c.Nonce == "" || subtle.ConstantTimeCompare([]byte(nonce), []byte(c.Nonce)) != 1:
		return Identity{}, invalid("wrong nonce")
	case sub == "" || len(sub) > maxSubLen || len(name) > maxNameLen:
		return Identity{}, invalid("sub or name out of range")
	case iat < 0 || exp > maxSafeInt || exp <= iat:
		return Identity{}, invalid("time out of range")
	case time.Unix(iat, 0).After(c.Now.Add(ClockSkew)):
		return Identity{}, invalid("issued in the future")
	case !c.Now.Before(time.Unix(exp, 0).Add(ClockSkew)):
		return Identity{}, invalid("expired")
	}
	var rights []string
	if raw, ok := t.claims["vos_rights"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &rights); err != nil {
			return Identity{}, invalid("vos_rights is not a list of strings")
		}
	}
	if len(rights) > maxRights {
		return Identity{}, invalid("too many rights")
	}
	for _, r := range rights {
		if r == "" || len(r) > maxRightLen {
			return Identity{}, invalid("right out of range")
		}
	}
	var guest bool
	if raw, ok := t.claims["vos_guest"]; ok && string(raw) != "null" {
		if err := json.Unmarshal(raw, &guest); err != nil {
			return Identity{}, invalid("vos_guest is not a boolean")
		}
	}
	return Identity{Sub: sub, Name: name, Rights: rights, Locale: locale(t.claims), Guest: guest}, nil
}

// locale returns the claim "locale" if it is a well-formed tag. It is
// optional: a missing or malformed value gives "" and leaves the token valid.
func locale(claims map[string]json.RawMessage) string {
	s, ok := stringMember(claims, "locale")
	if !ok || len(s) > maxLocaleLen || !localePattern.MatchString(s) {
		return ""
	}
	return s
}
