package members

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/access"
)

// Reading members with a scope (docs/konzept-vereinsstruktur.md, part 4-i):
// a principal who holds access.MembersRead only for some departments reads
// only the members those departments cover. Writing stays club-wide.

// ScopeFilter returns the ids of the members a scope over the departments
// deptIDs (sub-departments included) covers today: a membership there
// effective today or later, and not left. vos-core sets it from package
// departments (MembersInScope), so this package does not depend on it.
type ScopeFilter func(ctx context.Context, deptIDs []string) ([]string, error)

// SetScopeFilter sets the filter behind ListOptions.Scoped and InScope.
// Without it a scope covers no member. Call it before the service is used.
func (s *Service) SetScopeFilter(f ScopeFilter) { s.scopeFilter = f }

// inScope returns the members the scope over deptIDs covers; none without
// a filter.
func (s *Service) inScope(ctx context.Context, deptIDs []string) ([]string, error) {
	if s.scopeFilter == nil || len(deptIDs) == 0 {
		return []string{}, nil
	}
	ids, err := s.scopeFilter(ctx, deptIDs)
	if err != nil {
		return nil, fmt.Errorf("members: scope filter: %w", err)
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

// InScope reports whether the scope over deptIDs covers the member id.
func (s *Service) InScope(ctx context.Context, id string, deptIDs []string) (bool, error) {
	ids, err := s.inScope(ctx, deptIDs)
	return err == nil && slices.Contains(ids, id), err
}

// scopeCond is the condition of filter for opt.Scoped.
func (s *Service) scopeCond(ctx context.Context, opt ListOptions) (string, any, error) {
	ids, err := s.inScope(ctx, opt.ScopeDepartments)
	if err != nil {
		return "", nil, err
	}
	list, err := json.Marshal(ids)
	if err != nil {
		return "", nil, err
	}
	return `id IN (SELECT value FROM json_each(?))`, string(list), nil
}

type scopeKey struct{}

// authorize checks the right of r: reading with its scope, everything
// else club-wide.
func (h *handler) authorize(r *http.Request) (access.Principal, access.Scope, error) {
	right := rightFor(r)
	if right == access.MembersRead {
		p, sc, err := access.AuthorizeScope(h.auth, r, right)
		if errors.Is(err, access.ErrForbidden) && fieldsListRead(r) {
			// The settings page of the fields needs them without
			// members.read. The empty scope shows no member.
			if p, err = h.auth.Authorize(r, access.ClubWrite); errors.Is(err, access.ErrForbidden) {
				err = access.ForbiddenAny(access.MembersRead, access.ClubWrite)
			}
			return p, access.Scope{}, err
		}
		return p, sc, err
	}
	p, err := h.auth.Authorize(r, right)
	if err != nil {
		return access.Principal{}, access.Scope{}, err
	}
	return p, access.Scope{All: true}, nil
}

func scopeOf(r *http.Request) access.Scope {
	sc, _ := r.Context().Value(scopeKey{}).(access.Scope)
	return sc
}

// limitList narrows opt to the scope of r. With a scope only, the members
// of a group and former members need MembersRead club-wide (403), and a
// department outside the scope answers like an unknown one. It reports
// false after it has answered.
func (h *handler) limitList(w http.ResponseWriter, r *http.Request, opt *ListOptions) bool {
	sc := scopeOf(r)
	if sc.All {
		return true
	}
	if opt.Group != "" || (opt.Status != StatusActive && opt.Status != "") {
		access.WriteForbidden(w, access.Forbidden(access.MembersRead))
		return false
	}
	if opt.Department != "" && !sc.Has(opt.Department) {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"department": "unknown"})
		return false
	}
	opt.Scoped = true
	opt.ScopeDepartments = sc.Departments
	return true
}

// visible reports whether the member id is within the scope of r; outside
// it answers 404 like a member that does not exist and reports false.
func (h *handler) visible(w http.ResponseWriter, r *http.Request, id string) bool {
	sc := scopeOf(r)
	if sc.All {
		return true
	}
	ok, err := h.svc.InScope(r.Context(), id, sc.Departments)
	if err != nil {
		h.fail(w, r, id, err)
		return false
	}
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", nil)
	}
	return ok
}
