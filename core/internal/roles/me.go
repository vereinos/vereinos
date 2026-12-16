package roles

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/core/internal/access"
)

// MeRightsPath is where the own core rights of the signed-in account are
// served (NewMeHandler).
const MeRightsPath = "/api/v1/me/rights"

// CoreGrants returns whether principalID holds the role admin and the core
// rights it holds, sorted, through roles held directly or through groups.
// Admin holds every core right except the explicit ones
// (access.Explicit), which only a role that lists them gives. Module
// rights are never part of the answer.
func (s *Service) CoreGrants(ctx context.Context, principalID string) (admin bool, rights []access.Right, err error) {
	held, err := s.RolesWithOrigins(ctx, principalID)
	if err != nil {
		return false, nil, fmt.Errorf("roles: core grants: %w", err)
	}
	admin, rights = coreGrants(held)
	return admin, rights, nil
}

// coreGrants derives what CoreGrants answers from the held roles.
func coreGrants(rs []HeldRole) (admin bool, rights []access.Right) {
	core := access.CoreRights()
	held := map[access.Right]bool{}
	for _, r := range rs {
		if r.ID == AdminRole {
			admin = true
		}
		for _, right := range r.Rights {
			held[right] = true
		}
	}
	rights = []access.Right{}
	for _, right := range core {
		if (admin && !access.Explicit(right)) || held[right] {
			rights = append(rights, right)
		}
	}
	slices.Sort(rights)
	return admin, rights
}

// heldRoleJSON is a held role by id with where it comes from.
type heldRoleJSON struct {
	ID      string   `json:"id"`
	Origins []string `json:"origins"`
}

type meHandler struct {
	svc *Service
	id  access.Identifier
}

// NewMeHandler serves GET MeRightsPath: the core rights of the signed-in
// account, so the UI can show what the account may use, and its roles
// with where each comes from (OriginDirect, OriginGroupPrefix). It needs only a
// session, never a right: an account that may read members but not roles
// still learns its own rights. It sends no CORS headers, so modules cannot
// read it.
func NewMeHandler(svc *Service, id access.Identifier) (http.Handler, error) {
	if svc == nil || id == nil {
		return nil, errors.New("roles: me handler needs a service and an identifier")
	}
	return &meHandler{svc: svc, id: id}, nil
}

func (h *meHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != MeRightsPath {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	p, err := h.id.Identify(r)
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	if err != nil {
		slog.ErrorContext(r.Context(), "me rights: identify failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	held, err := h.svc.RolesWithOrigins(r.Context(), p.ID)
	if err != nil {
		slog.ErrorContext(r.Context(), "me rights: request failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	admin, rights := coreGrants(held)
	roles := make([]heldRoleJSON, 0, len(held))
	for _, h := range held {
		roles = append(roles, heldRoleJSON{ID: h.ID, Origins: h.Origins})
	}
	scoped, err := h.svc.scopedGrants(r.Context(), p.ID, rights)
	if err != nil {
		// Fail closed: without the field the UI offers nothing within a scope.
		slog.ErrorContext(r.Context(), "me rights: scope failed", "err", err)
		scoped = nil
	}
	writeJSON(w, http.StatusOK, struct {
		Admin  bool                `json:"admin"`
		Rights []string            `json:"rights"`
		Roles  []heldRoleJSON      `json:"roles"`
		Scoped map[string][]string `json:"scoped,omitempty"`
	}{admin, rightStrings(rights), roles, scoped})
}

// scopedGrants returns, for each scopable right principalID does not hold
// club-wide (clubWide), the departments where it holds it (Scope), each
// with its sub-departments; rights without departments are left out. The
// UI reads it to offer what a scope allows; rights stays club-wide.
func (s *Service) scopedGrants(ctx context.Context, principalID string, clubWide []access.Right) (map[string][]string, error) {
	out := map[string][]string{}
	for _, right := range access.ScopableRights() {
		if slices.Contains(clubWide, right) {
			continue
		}
		sc, err := s.Scope(ctx, principalID, right)
		if err != nil {
			return nil, fmt.Errorf("roles: scoped grants: %w", err)
		}
		if sc.All || len(sc.Departments) == 0 {
			continue
		}
		out[string(right)] = sc.Departments
	}
	return out, nil
}
