package access

import (
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
)

// ForbiddenError is ErrForbidden that names the missing rights. With Any,
// one of them is enough; otherwise every one is needed. errors.Is(err,
// ErrForbidden) holds for it.
type ForbiddenError struct {
	Rights []Right
	Any    bool
}

func (e *ForbiddenError) Error() string {
	if len(e.Rights) == 0 {
		return ErrForbidden.Error()
	}
	names := make([]string, len(e.Rights))
	for i, r := range e.Rights {
		names[i] = string(r)
	}
	sep := " and "
	if e.Any {
		sep = " or "
	}
	return ErrForbidden.Error() + ": needs " + strings.Join(names, sep)
}

// Is makes errors.Is(err, ErrForbidden) true.
func (e *ForbiddenError) Is(target error) bool { return target == ErrForbidden }

// Forbidden returns a ForbiddenError that needs every one of rights.
func Forbidden(rights ...Right) error {
	return &ForbiddenError{Rights: normalize(rights)}
}

// ForbiddenAny returns a ForbiddenError that one of rights would satisfy.
func ForbiddenAny(rights ...Right) error {
	return &ForbiddenError{Rights: normalize(rights), Any: true}
}

// normalize sorts rights into a new slice and drops duplicates.
func normalize(rights []Right) []Right {
	out := slices.Clone(rights)
	slices.Sort(out)
	return slices.Compact(out)
}

type forbiddenJSON struct {
	Error  string  `json:"error"`
	Rights []Right `json:"rights,omitempty"`
	Any    bool    `json:"any,omitempty"`
}

// WriteForbidden answers 403 {"error":"forbidden"} as JSON. When err holds
// a *ForbiddenError, the answer adds its rights ("rights", sorted) and,
// if one of them is enough, "any": true. It sets no other header, so
// handlers keep setting Cache-Control themselves. Only rights the core
// checks by name end up here, never values of the request: rules against
// privilege escalation return the bare ErrForbidden (docs/rollen.md).
func WriteForbidden(w http.ResponseWriter, err error) {
	body := forbiddenJSON{Error: "forbidden"}
	var fe *ForbiddenError
	if errors.As(err, &fe) && len(fe.Rights) > 0 {
		body.Rights = normalize(fe.Rights)
		body.Any = fe.Any
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusForbidden)
	_ = json.NewEncoder(w).Encode(body)
}

// AuthorizeAll checks every one of rights for r. If the principal lacks
// some, it returns Forbidden with all the missing ones, not only the
// first. ErrUnauthenticated and failed checks end it at once. Without
// rights it refuses, so a forgotten argument never grants access.
func AuthorizeAll(a Authorizer, r *http.Request, rights ...Right) (Principal, error) {
	if len(rights) == 0 {
		return Principal{}, errors.New("access: AuthorizeAll needs a right")
	}
	var (
		p       Principal
		missing []Right
	)
	for _, right := range rights {
		q, err := a.Authorize(r, right)
		switch {
		case err == nil:
			p = q
		case errors.Is(err, ErrForbidden):
			missing = append(missing, right)
		default:
			return Principal{}, err
		}
	}
	if len(missing) > 0 {
		return Principal{}, Forbidden(missing...)
	}
	return p, nil
}
