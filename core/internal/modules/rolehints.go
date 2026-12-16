package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// RoleService is what the suggested roles of the modules need from the
// roles of the core; *roles.Service is one.
type RoleService interface {
	ListRoles(ctx context.Context) ([]roles.Role, error)
	HolderCounts(ctx context.Context) (map[string]int, error)
	Grants(ctx context.Context, by audit.Actor) (roles.Grants, error)
	ApplyDefinitionsFrom(ctx context.Context, by audit.Actor, origin roles.Origin, changes []roles.Change) error
	// Catalog has the prerequisites of the rights (docs/rollen.md,
	// "Voraussetzungen").
	Catalog() roles.Catalog
}

// ErrNotInstalled is what Options.InstalledManifest returns for a module
// the core has not registered.
var ErrNotInstalled = errors.New("modules: the module is not installed")

// States of a suggested role in the catalog.
const (
	// HintCreate: no role has the ID; taking it over creates the role.
	HintCreate = "create"
	// HintExtend: the role exists and lacks some of the suggested rights.
	HintExtend = "extend"
	// HintPresent: the role exists with every suggested right.
	HintPresent = "present"
)

// Why a suggested role cannot be taken over by the person asking.
const (
	ReasonBuiltin    = "builtin"
	ReasonEscalation = "escalation"
)

// maxRoleHintsBody limits the body of POST …/role-hints.
const maxRoleHintsBody = 4 << 10

type roleHintJSON struct {
	Role       string                       `json:"role"`
	Name       map[string]string            `json:"name"`
	Rights     []string                     `json:"rights"`
	RightNames map[string]map[string]string `json:"right_names"`
	State      string                       `json:"state"`
	// Missing are the suggested rights and their prerequisites the role
	// lacks; all of them for HintCreate. Taking over adds them, so a
	// role never gets a right without its prerequisites.
	Missing []string `json:"missing"`
	// RoleName and RoleRights are those of the existing role, what the
	// page sends back as from_name and from_rights; "" and [] for
	// HintCreate.
	RoleName   string   `json:"role_name"`
	RoleRights []string `json:"role_rights"`
	// Holders is the number of principals the role is assigned to
	// directly; never who they are.
	Holders int    `json:"holders"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

// roleView is what the catalog needs of the roles for one request.
type roleView struct {
	roles   map[string]roles.Role
	holders map[string]int
	grants  roles.Grants
	catalog roles.Catalog
}

// loadRoleView reads the roles, their holders and the grants of p; nil
// when the core has no role service or reading failed (logged): the
// catalog then shows no suggested roles.
func (h *Handler) loadRoleView(ctx context.Context, p access.Principal) *roleView {
	rs := h.opts.Roles
	if rs == nil {
		return nil
	}
	list, err := rs.ListRoles(ctx)
	if err != nil {
		h.log.WarnContext(ctx, "modules api: reading the roles failed; the catalog shows no suggested roles", "err", err)
		return nil
	}
	holders, err := rs.HolderCounts(ctx)
	if err != nil {
		h.log.WarnContext(ctx, "modules api: counting the holders of the roles failed; the catalog shows no suggested roles", "err", err)
		return nil
	}
	g, err := rs.Grants(ctx, userActor(p))
	if err != nil {
		h.log.WarnContext(ctx, "modules api: reading the rights of the account failed; the catalog shows no suggested roles", "err", err)
		return nil
	}
	v := &roleView{roles: make(map[string]roles.Role, len(list)), holders: holders, grants: g, catalog: rs.Catalog()}
	for _, r := range list {
		v.roles[r.ID] = r
	}
	return v
}

// hints describes the suggested roles of a catalog module for the
// person of v.
func (v *roleView) hints(hs []CatalogRoleHint) []roleHintJSON {
	out := make([]roleHintJSON, 0, len(hs))
	if v == nil {
		return out
	}
	for _, hint := range hs {
		suggested := withRequirements(v.catalog, hint.Rights)
		j := roleHintJSON{Role: hint.Role, Name: hint.Name, Rights: hint.Rights, RightNames: hint.RightNames,
			State: HintCreate, Missing: fromRights(suggested), RoleRights: []string{}}
		role, exists := v.roles[hint.Role]
		target := roles.Role{ID: hint.Role, Rights: suggested}
		if exists {
			j.RoleName, j.RoleRights, j.Holders = role.Name, fromRights(role.Rights), v.holders[role.ID]
			j.Missing = []string{}
			for _, r := range suggested {
				if !slices.Contains(role.Rights, r) {
					j.Missing = append(j.Missing, string(r))
				}
			}
			j.State = HintExtend
			if len(j.Missing) == 0 {
				j.State = HintPresent
			}
			target = roles.Role{ID: role.ID, Builtin: role.Builtin, Rights: union(role.Rights, suggested)}
		}
		switch {
		case role.Builtin:
			j.Reason = ReasonBuiltin
		case !v.grants.MayManage(target):
			j.Reason = ReasonEscalation
		default:
			j.Allowed = true
		}
		out = append(out, j)
	}
	return out
}

// roleHints takes suggested roles of the installed module {id} over:
// {"lang":"de"|"en","apply":[{"role","rights","from_name","from_rights"}]}.
// Name and rights come from the manifest the core stores for the module,
// never from the request; rights are the suggested rights the page showed
// and must still be those of the installed manifest, so an update between
// showing and taking over cannot slip in rights nobody saw. from_name and
// from_rights are what the page showed of an existing role and are left
// out for a role to create. The prerequisites of the suggested rights
// come along, as the catalog showed them in missing. Everything
// happens in one transaction under the escalation rules of the roles,
// with the person as actor.
func (h *Handler) roleHints(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readBody(w, r, maxRoleHintsBody)
	if !ok {
		return
	}
	var in struct {
		Lang  string `json:"lang"`
		Apply []struct {
			Role       string    `json:"role"`
			Rights     *[]string `json:"rights"`
			FromName   *string   `json:"from_name"`
			FromRights *[]string `json:"from_rights"`
		} `json:"apply"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || (in.Lang != "de" && in.Lang != "en") ||
		len(in.Apply) == 0 || len(in.Apply) > manifest.MaxRoleHints {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	seen := map[string]bool{}
	for _, a := range in.Apply {
		if seen[a.Role] || a.Rights == nil || (a.FromName == nil) != (a.FromRights == nil) {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		seen[a.Role] = true
	}
	if h.opts.Roles == nil || h.opts.InstalledManifest == nil {
		writeError(w, http.StatusNotFound, "not_installed")
		return
	}
	m, err := h.opts.InstalledManifest(r.Context(), id)
	switch {
	case errors.Is(err, ErrNotInstalled):
		writeError(w, http.StatusNotFound, "not_installed")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "modules api: reading the installed manifest failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	cat := h.opts.Roles.Catalog()
	changes := make([]roles.Change, 0, len(in.Apply))
	for _, a := range in.Apply {
		hint, ok := m.RoleHint(a.Role)
		if !ok {
			writeError(w, http.StatusBadRequest, "unknown_role_hint")
			return
		}
		suggested := withRequirements(cat, hint.Rights)
		if !sameRights(*a.Rights, hint.Rights) {
			writeError(w, http.StatusConflict, "changed")
			return
		}
		if a.FromName == nil {
			changes = append(changes, roles.Change{ID: hint.Role, Create: true, Name: strings.TrimSpace(hint.Name[in.Lang]), Rights: suggested})
			continue
		}
		from := toRights(*a.FromRights)
		changes = append(changes, roles.Change{ID: hint.Role, Name: *a.FromName, Rights: union(from, suggested),
			FromName: *a.FromName, FromRights: from})
	}
	err = h.opts.Roles.ApplyDefinitionsFrom(r.Context(), userActor(p), roles.Origin{Source: roles.SourceModuleHint, Module: id}, changes)
	var verr *roles.ValidationError
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, roles.ErrChanged):
		writeError(w, http.StatusConflict, "changed")
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.As(err, &verr) && verr.Fields["rights"] == roles.CodeConfirmationRequired:
		// A sensitive right on a role bound to a rule group: confirmed only
		// in the role editor, with its reach.
		writeJSON(w, http.StatusBadRequest, errorJSON{Error: "invalid_request", Fields: map[string]string{"rights": roles.CodeConfirmationRequired}})
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid_request")
	default:
		h.log.ErrorContext(r.Context(), "modules api: taking over suggested roles failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

// withRequirements returns the suggested rights in their order, then
// their prerequisites in the catalog that they do not name.
func withRequirements(cat roles.Catalog, suggested []string) []access.Right {
	out := toRights(suggested)
	for _, r := range cat.WithRequirements(out) {
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	return out
}

// userActor is the account p as actor of a change.
func userActor(p access.Principal) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: p.ID} }

func toRights(rs []string) []access.Right {
	out := make([]access.Right, len(rs))
	for i, r := range rs {
		out[i] = access.Right(r)
	}
	return out
}

func fromRights(rs []access.Right) []string {
	out := make([]string, len(rs))
	for i, r := range rs {
		out[i] = string(r)
	}
	return out
}

// sameRights reports whether a and b name the same rights, in any order.
func sameRights(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(slices.Compact(a), slices.Compact(b))
}

// union returns the rights of a and b, sorted, each once.
func union(a, b []access.Right) []access.Right {
	out := append(slices.Clone(a), b...)
	slices.Sort(out)
	return slices.Compact(out)
}
