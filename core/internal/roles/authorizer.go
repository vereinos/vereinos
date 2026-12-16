package roles

import (
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/access"
)

type authorizer struct {
	id  access.Identifier
	svc *Service
}

// NewAuthorizer checks requests against the roles of s: it identifies the
// principal with id (errors pass through unchanged), then asks HasRight.
// Without the right it returns access.Forbidden(right), which names it
// and satisfies errors.Is(err, access.ErrForbidden); a failed check returns
// a wrapped error and never grants access. It panics if an argument is nil.
func NewAuthorizer(id access.Identifier, s *Service) access.Authorizer {
	if id == nil || s == nil {
		panic("roles: NewAuthorizer needs an identifier and a service")
	}
	return &authorizer{id: id, svc: s}
}

func (a *authorizer) Authorize(r *http.Request, right access.Right) (access.Principal, error) {
	p, err := a.id.Identify(r)
	if err != nil {
		return access.Principal{}, err
	}
	ok, err := a.svc.HasRight(r.Context(), p.ID, right)
	if err != nil {
		return access.Principal{}, fmt.Errorf("roles: authorize: %w", err)
	}
	if !ok {
		return access.Principal{}, access.Forbidden(right)
	}
	return p, nil
}
