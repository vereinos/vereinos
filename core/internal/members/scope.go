package members

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
)

// Members with a scope (docs/konzept-vereinsstruktur.md, part 4): a
// principal who holds access.MembersRead only for some departments reads
// only the members those departments cover (4-i); with access.MembersWrite
// for them it creates members with a membership there and changes the
// members only there (4-iii). Everything else stays club-wide.

// ScopeFilter returns the ids of the members a scope over the departments
// deptIDs (sub-departments included) covers: a membership there
// effective on day (YYYY-MM-DD) or later, and not left; read in q. vos-core
// sets it from package departments (MembersInScope), so this package does
// not depend on it.
type ScopeFilter func(ctx context.Context, q Querier, deptIDs []string, day string) ([]string, error)

// SetScopeFilter sets the filter behind ListOptions.Scoped and ActiveIn.
// Without it a scope lists no member. Call it before the service is used.
func (s *Service) SetScopeFilter(f ScopeFilter) { s.scopeFilter = f }

// Querier is *sql.DB or *sql.Tx.
type Querier interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// MemberScopeFunc tells, read in q, how the member memberID stands to a
// scope over deptIDs on day (YYYY-MM-DD): in, the scope covers it as
// ScopeFilter does; outside, some membership of it, an ended one included,
// lies outside deptIDs. vos-core sets departments.MemberScope.
type MemberScopeFunc func(ctx context.Context, q Querier, memberID string, deptIDs []string, day string) (in, outside bool, err error)

// SetMemberScope sets the check behind InScope and the writes with a
// scope. Without it a scope covers no member. Call it before the service
// is used.
func (s *Service) SetMemberScope(f MemberScopeFunc) { s.memberScope = f }

// AddMembershipFunc gives the member memberID, created in tx just now, its
// first membership: in departmentID with the fee type feeTypeID ("" for
// none) from startedOn on, the department within sc. vos-core sets
// departments.Service.AddNewTx, the one service function that writes
// memberships, with its membership guard; a field error comes back as a
// ValidationError.
type AddMembershipFunc func(ctx context.Context, tx *sql.Tx, by audit.Actor, sc access.Scope, memberID, departmentID, feeTypeID, startedOn string) error

// SetAddMembership sets how Create and CreateIn add the membership of
// NewMember.DepartmentID. Without it a department is refused. Call it
// before the service is used.
func (s *Service) SetAddMembership(f AddMembershipFunc) { s.addMembership = f }

// inScope returns the members the scope over deptIDs covers today, read in
// q; none without a filter.
func (s *Service) inScope(ctx context.Context, q Querier, deptIDs []string) ([]string, error) {
	if s.scopeFilter == nil || len(deptIDs) == 0 {
		return []string{}, nil
	}
	ids, err := s.scopeFilter(ctx, q, deptIDs, s.today())
	if err != nil {
		return nil, fmt.Errorf("members: scope filter: %w", err)
	}
	if ids == nil {
		ids = []string{}
	}
	return ids, nil
}

// scopeOfMember is the MemberScopeFunc on today; neither in nor outside
// without the check or departments.
func (s *Service) scopeOfMember(ctx context.Context, q Querier, id string, deptIDs []string) (in, outside bool, err error) {
	if s.memberScope == nil || len(deptIDs) == 0 {
		return false, false, nil
	}
	in, outside, err = s.memberScope(ctx, q, id, deptIDs, s.today())
	if err != nil {
		return false, false, fmt.Errorf("members: scope of a member: %w", err)
	}
	return in, outside, nil
}

// InScope reports whether the scope over deptIDs covers the member id.
func (s *Service) InScope(ctx context.Context, id string, deptIDs []string) (bool, error) {
	in, _, err := s.scopeOfMember(ctx, s.st.DB(), id, deptIDs)
	return err == nil && in, err
}

// Editable reports whether the holder of sc may change the member id, the
// same check as the writes make (changeable). It does not say why not.
func (s *Service) Editable(ctx context.Context, id string, sc access.Scope) (bool, error) {
	err := s.changeable(ctx, s.st.DB(), id, sc)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrNotFound), errors.Is(err, access.ErrForbidden):
		return false, nil
	}
	return false, err
}

// changeable checks, read in q (for a write its transaction), that sc
// lets its holder change the member id: club-wide always. With a scope
// the member must be in it (else ErrNotFound, as for a member that does
// not exist), only in it with every membership, ended ones included
// (duty c), and without an account: its name and address decide on
// invitation and sign-in, which stay club-wide. Both refuse with the bare
// access.ErrForbidden.
func (s *Service) changeable(ctx context.Context, q Querier, id string, sc access.Scope) error {
	if sc.All {
		return nil
	}
	in, outside, err := s.scopeOfMember(ctx, q, id, sc.Departments)
	switch {
	case err != nil:
		return err
	case !in:
		return ErrNotFound
	case outside:
		return access.ErrForbidden
	}
	var account bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE member_id = ?)`, id).Scan(&account); err != nil {
		return err
	}
	if account {
		return access.ErrForbidden
	}
	return nil
}

// scopeCond is the condition of filter for opt.Scoped.
func (s *Service) scopeCond(ctx context.Context, opt ListOptions) (string, any, error) {
	ids, err := s.inScope(ctx, s.st.DB(), opt.ScopeDepartments)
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

// authorize checks the right of r: reading, creating and changing a
// member with its scope, everything else club-wide.
func (h *handler) authorize(r *http.Request) (access.Principal, access.Scope, error) {
	right := rightFor(r)
	if right == access.MembersWrite && scopedWrite(r) {
		return access.AuthorizeScope(h.auth, r, right)
	}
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

// scopedWrite reports whether r is a write a scope may make: creating a
// member (POST Prefix) and changing one (PATCH Prefix/{id}). Leaving,
// the first member of the setup, the number suggestion, the fields,
// erasure, import and export stay club-wide (duty c).
func scopedWrite(r *http.Request) bool {
	switch r.Method {
	case http.MethodPost:
		return r.URL.Path == Prefix
	case http.MethodPatch:
		rest, ok := strings.CutPrefix(r.URL.Path, Prefix+"/")
		return ok && rest != "" && !strings.Contains(rest, "/")
	}
	return false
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

// DetailScope and ScopeDepartment mark the record of member.create and
// member.update written with a scope that is not club-wide:
// details "scope":"department".
const (
	DetailScope     = "scope"
	ScopeDepartment = "department"
)

// markScope adds the scope marking to details if scoped.
func markScope(details map[string]string, scoped bool) map[string]string {
	if !scoped {
		return details
	}
	if details == nil {
		details = map[string]string{}
	}
	details[DetailScope] = ScopeDepartment
	return details
}

// AddressFromScope reports whether the newest record of member.create or
// member.update for the member id that set the email address carries the
// scope marking: someone who writes only in departments set it last. A
// record already purged by the retention of the audit log counts as none
// (false).
func (s *Service) AddressFromScope(ctx context.Context, id string) (bool, error) {
	var before int64
	for {
		recs, err := s.log.List(ctx, audit.Filter{TargetType: TargetType, TargetID: id, ActionPrefix: "member.", BeforeSeq: before, Limit: audit.MaxLimit})
		if err != nil {
			return false, fmt.Errorf("members: address from scope: %w", err)
		}
		for _, rec := range recs {
			if rec.Action != ActionCreate && rec.Action != ActionUpdate {
				continue
			}
			if slices.Contains(strings.Split(rec.Details["fields"], ","), FieldEmail) {
				return rec.Details[DetailScope] == ScopeDepartment, nil
			}
		}
		if len(recs) < audit.MaxLimit {
			return false, nil
		}
		before = recs[len(recs)-1].Seq
	}
}
