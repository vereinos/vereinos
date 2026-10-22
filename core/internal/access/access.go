// Package access decides whether an HTTP request may use a core right.
//
// Handlers depend only on Authorizer. An Identifier (sessions, #5) says who
// made a request; package roles turns it into an Authorizer that checks the
// principal's roles. Until both are wired, vos-core uses DenyAll, so no
// endpoint hands out personal data without a login.
package access

import (
	"errors"
	"net/http"
)

// Right names a permission, spelled like the "permissions" in module manifests.
type Right string

const (
	MembersRead  Right = "core.members.read"
	MembersWrite Right = "core.members.write"
	RolesRead    Right = "core.roles.read"
	RolesWrite   Right = "core.roles.write"
)

// CoreRights returns the rights the core itself defines, in a new slice.
func CoreRights() []Right {
	return []Right{MembersRead, MembersWrite, RolesRead, RolesWrite}
}

// Principal is who made the request. The audit log will need it for "who".
type Principal struct {
	ID string
}

var (
	// ErrUnauthenticated means the request carries no valid login (HTTP 401).
	ErrUnauthenticated = errors.New("access: not authenticated")
	// ErrForbidden means the principal lacks the right (HTTP 403).
	ErrForbidden = errors.New("access: forbidden")
)

// Identifier says who made a request. It returns ErrUnauthenticated
// (possibly wrapped) when the request carries no valid login.
type Identifier interface {
	Identify(r *http.Request) (Principal, error)
}

// Authorizer checks a request for one right. It returns ErrUnauthenticated,
// ErrForbidden (possibly wrapped) or another error when the check itself failed.
type Authorizer interface {
	Authorize(r *http.Request, right Right) (Principal, error)
}

// DenyAll refuses every request as unauthenticated.
type DenyAll struct{}

func (DenyAll) Authorize(*http.Request, Right) (Principal, error) {
	return Principal{}, ErrUnauthenticated
}
