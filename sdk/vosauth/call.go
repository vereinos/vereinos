package vosauth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// The rules of sdk/pflicht-endpunkte.md.
const (
	// CallTokenType is the typ header of a call token.
	CallTokenType = "vos-call+jwt"
	// MaxCallLifetime is the longest exp − iat accepted.
	MaxCallLifetime = 300 * time.Second
	// ClockSkew is the tolerance for the clocks of core and module.
	ClockSkew = 30 * time.Second
	// MaxTokenLen bounds the work for a forged header.
	MaxTokenLen = 4096
	// RejectBody is the body of every refusal, whatever the reason.
	RejectBody = "unauthorized\n"
	// maxSafeInt is 2^53 − 1 (Number.MAX_SAFE_INTEGER).
	maxSafeInt = 1<<53 - 1
)

// ErrInvalidToken wraps every reason a token is refused. The reason is for
// tests only; it never reaches the caller or a log.
var ErrInvalidToken = errors.New("vosauth: invalid token")

func invalid(reason string) error { return fmt.Errorf("%w: %s", ErrInvalidToken, reason) }

// CallClaims are the claims of a call token.
type CallClaims struct {
	Iss, Aud, Jti, Htm, VosPath string
	Iat, Exp                    int64
}

// VerifyCall checks the call token of r by steps 1 to 5 of
// sdk/pflicht-endpunkte.md, in their order: keys only from keys, iss =
// issuer, aud = moduleID, now as current time.
func VerifyCall(r *http.Request, keys Keys, issuer, moduleID string, now time.Time) (CallClaims, error) {
	// 1. Bearer token, alg, typ, kid.
	values := r.Header.Values("Authorization")
	if len(values) != 1 {
		return CallClaims{}, invalid("not exactly one Authorization header")
	}
	scheme, token, ok := strings.Cut(values[0], " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return CallClaims{}, invalid("not a bearer token")
	}
	if len(token) > MaxTokenLen {
		return CallClaims{}, invalid("token too long")
	}
	t, err := parseJWS(token)
	if err != nil {
		return CallClaims{}, invalid(err.Error())
	}
	kid, err := t.checkHeader(CallTokenType)
	if err != nil {
		return CallClaims{}, invalid(err.Error())
	}

	// 2. The key comes from the JWKS of the issuer only.
	pub := keys.Key(r.Context(), kid)
	if pub == nil {
		return CallClaims{}, invalid("unknown kid")
	}

	// 3. Signature and claims.
	if err := t.verify(pub); err != nil {
		return CallClaims{}, invalid(err.Error())
	}
	var c CallClaims
	var ok1, ok2, ok3, ok4, ok5, ok6, ok7 bool
	c.Iss, ok1 = stringMember(t.claims, "iss")
	c.Aud, ok2 = stringMember(t.claims, "aud")
	c.Iat, ok3 = intMember(t.claims, "iat")
	c.Exp, ok4 = intMember(t.claims, "exp")
	c.Jti, ok5 = stringMember(t.claims, "jti")
	c.Htm, ok6 = stringMember(t.claims, "htm")
	c.VosPath, ok7 = stringMember(t.claims, "vos_path")
	switch {
	case !(ok1 && ok2 && ok3 && ok4 && ok5 && ok6 && ok7):
		return CallClaims{}, invalid("a claim is missing or of the wrong type")
	case c.Iss != issuer:
		return CallClaims{}, invalid("wrong iss")
	case c.Aud != moduleID:
		return CallClaims{}, invalid("wrong aud")
	case c.Jti == "":
		return CallClaims{}, invalid("no jti")
	}

	// 4. Time.
	if c.Iat < 0 || c.Exp > maxSafeInt {
		return CallClaims{}, invalid("time out of range")
	}
	if c.Exp <= c.Iat || c.Exp-c.Iat > int64(MaxCallLifetime/time.Second) {
		return CallClaims{}, invalid("lifetime out of range")
	}
	if time.Unix(c.Iat, 0).After(now.Add(ClockSkew)) {
		return CallClaims{}, invalid("issued in the future")
	}
	if !now.Before(time.Unix(c.Exp, 0).Add(ClockSkew)) {
		return CallClaims{}, invalid("expired")
	}

	// 5. Bound to this method and this raw request target, byte for byte.
	target := r.RequestURI
	if target == "" {
		target = r.URL.RequestURI()
	}
	if c.Htm != r.Method {
		return CallClaims{}, invalid("wrong method")
	}
	if c.VosPath != target {
		return CallClaims{}, invalid("wrong path")
	}
	return c, nil
}

// Reject writes the one answer to a refused call: 401 with
// WWW-Authenticate: Bearer, no-store and RejectBody.
func Reject(w http.ResponseWriter) {
	h := w.Header()
	h.Set("WWW-Authenticate", "Bearer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusUnauthorized)
	_, _ = io.WriteString(w, RejectBody)
}

// CallGuard lets a request through to next only with a valid call token
// and answers every other one with Reject, before next can touch data.
// keys == nil (the module does not know its issuer) refuses everything,
// and so does a guard with neither or both of Issuer and IssuerFrom.
type CallGuard struct {
	Keys Keys
	// Issuer is the fixed issuer call tokens must carry.
	Issuer string
	// IssuerFrom gives the issuer per request, such as *Issuer from the
	// discovery document; an error refuses the call.
	IssuerFrom interface {
		Get(context.Context) (string, error)
	}
	ModuleID string
	Now      func() time.Time
	// Refused, if set, is called with each refused request before Reject,
	// for a log line. It gets no reason: a log must not hold the token,
	// the query or why it was refused.
	Refused func(*http.Request)
}

// Wrap returns next behind the guard.
func (g CallGuard) Wrap(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !g.allowed(r) {
			if g.Refused != nil {
				g.Refused(r)
			}
			Reject(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (g CallGuard) allowed(r *http.Request) bool {
	// The last term is true when both or neither of Issuer and IssuerFrom
	// are set; exactly one must be.
	if g.Keys == nil || g.ModuleID == "" || (g.Issuer == "") == (g.IssuerFrom == nil) {
		return false
	}
	issuer := g.Issuer
	if g.IssuerFrom != nil {
		var err error
		if issuer, err = g.IssuerFrom.Get(r.Context()); err != nil || issuer == "" {
			return false
		}
	}
	now := time.Now
	if g.Now != nil {
		now = g.Now
	}
	_, err := VerifyCall(r, g.Keys, issuer, g.ModuleID, now())
	return err == nil
}
