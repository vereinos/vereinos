package access

import (
	"net/http"
	"slices"
)

// scopable are the rights a role may give within a department and its
// sub-departments (docs/konzept-vereinsstruktur.md, T4 c). Every other core
// right and every module right acts club-wide only. The triggers of the
// latest migration that re-creates them (0051) list the same rights;
// change both together.
var scopable = []Right{MembersRead, MembersWrite, MailBroadcast, MailMandatory}

// Scopable reports whether right may be given with a scope: a role is
// assigned with a scope only if each of its rights and their prerequisites
// is scopable.
func Scopable(right Right) bool { return slices.Contains(scopable, right) }

// ScopableRights returns the scopable rights, sorted, in a new slice.
func ScopableRights() []Right { return slices.Sorted(slices.Values(scopable)) }

// Scope is where a principal holds a right: club-wide (All) or only for
// the members of Departments, each department with all its
// sub-departments already included. The zero value grants nothing.
type Scope struct {
	All         bool
	Departments []string
}

// Empty reports whether the scope grants nothing.
func (s Scope) Empty() bool { return !s.All && len(s.Departments) == 0 }

// Has reports whether department is within the scope.
func (s Scope) Has(department string) bool {
	return s.All || slices.Contains(s.Departments, department)
}

// ScopeAuthorizer checks a request for one right and says where the
// principal holds it. Without the right anywhere it returns
// Forbidden(right); a failed check returns another error and an empty
// scope, never a wider one.
type ScopeAuthorizer interface {
	AuthorizeScope(r *http.Request, right Right) (Principal, Scope, error)
}

// AuthorizeScope asks a for right with its scope if a is a
// ScopeAuthorizer; any other Authorizer can only answer club-wide, so a
// success there is Scope{All: true}.
func AuthorizeScope(a Authorizer, r *http.Request, right Right) (Principal, Scope, error) {
	if sa, ok := a.(ScopeAuthorizer); ok {
		p, sc, err := sa.AuthorizeScope(r, right)
		if err != nil {
			return Principal{}, Scope{}, err
		}
		return p, sc, nil
	}
	p, err := a.Authorize(r, right)
	if err != nil {
		return Principal{}, Scope{}, err
	}
	return p, Scope{All: true}, nil
}
