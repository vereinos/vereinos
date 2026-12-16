package roles

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// TemplatesPrefix is where the API of the ready-made roles is mounted: a
// path of its own, so no role with the ID "templates" is hidden.
const TemplatesPrefix = "/api/v1/role-templates"

// States of a template, as for the suggested roles of modules.
const (
	TemplateCreate  = "create"
	TemplateExtend  = "extend"
	TemplatePresent = "present"
)

// Why a template cannot be taken over by the person asking.
const (
	TemplateReasonBuiltin    = "builtin"
	TemplateReasonEscalation = "escalation"
	// TemplateReasonEmpty: the template has no right, because no module
	// that gives it rights is installed.
	TemplateReasonEmpty = "empty"
)

// NewTemplatesHandler serves the ready-made roles under TemplatesPrefix
// with the rules of NewHandler: GET needs access.RolesRead, POST
// access.RolesWrite and a fresh session.
func NewTemplatesHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("roles: templates handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("roles: templates handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+TemplatesPrefix, h.templates)
	h.mux.HandleFunc("POST "+TemplatesPrefix+"/{id}", h.applyTemplate)
	return h, nil
}

type templateJSON struct {
	ID     string   `json:"id"`
	Scoped bool     `json:"scoped"`
	Rights []string `json:"rights"`
	State  string   `json:"state"`
	// Missing are the rights the existing role lacks; all rights for
	// TemplateCreate.
	Missing []string `json:"missing"`
	// RoleName and RoleRights are those of the existing role, what the
	// page sends back as from_name and from_rights; "" and [] for
	// TemplateCreate.
	RoleName   string   `json:"role_name"`
	RoleRights []string `json:"role_rights"`
	// Holders is the number of accounts holding the role, never who.
	Holders int    `json:"holders"`
	Allowed bool   `json:"allowed"`
	Reason  string `json:"reason"`
}

func (h *handler) templates(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	list, err := h.svc.ListRoles(ctx)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	holders, err := h.svc.HolderCounts(ctx)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	g, err := h.svc.Grants(ctx, actor(r))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	byID := make(map[string]Role, len(list))
	for _, role := range list {
		byID[role.ID] = role
	}
	cat := h.svc.Catalog()
	out := []templateJSON{}
	for _, t := range Templates() {
		rights := cat.TemplateRights(t)
		j := templateJSON{ID: t.ID, Scoped: t.Scoped, Rights: rightStrings(rights), State: TemplateCreate,
			Missing: rightStrings(rights), RoleRights: []string{}}
		target := Role{ID: t.ID, Rights: rights}
		role, exists := byID[t.ID]
		if exists {
			j.RoleName, j.RoleRights, j.Holders = role.Name, rightStrings(role.Rights), holders[role.ID]
			j.Missing = []string{}
			for _, right := range rights {
				if !slices.Contains(role.Rights, right) {
					j.Missing = append(j.Missing, string(right))
				}
			}
			j.State = TemplateExtend
			if len(j.Missing) == 0 {
				j.State = TemplatePresent
			}
			target = Role{ID: role.ID, Builtin: role.Builtin, Rights: normRights(append(slices.Clone(role.Rights), rights...))}
		}
		switch {
		case len(rights) == 0:
			j.Reason = TemplateReasonEmpty
		case role.Builtin:
			j.Reason = TemplateReasonBuiltin
		case !g.MayManage(target):
			j.Reason = TemplateReasonEscalation
		default:
			j.Allowed = true
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, struct {
		Templates []templateJSON `json:"templates"`
	}{out})
}

// applyTemplate creates the role of template {id} or adds the rights it
// lacks. The body names the rights the page showed, which must still be
// those of the template, so a module installed meanwhile cannot slip in
// rights nobody saw (409 changed). To create: {"name","rights"}, the name
// in the language of the browser. To extend: {"rights","from_name",
// "from_rights"}, what the page showed of the role; the name stays, and
// "confirm_reach" confirms the reach the core named in its last 409
// confirmation_required (a new sensitive right on a role bound to a rule
// group, as PUT /roles/{id}/rights). Everything else (escalation rules,
// reach of rule groups, audit) is ApplyDefinitionsFrom with the source
// SourceCoreTemplate.
func (h *handler) applyTemplate(w http.ResponseWriter, r *http.Request) {
	t, ok := templateByID(r.PathValue("id"))
	if !ok {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	var in struct {
		Name         *string   `json:"name"`
		Rights       *[]string `json:"rights"`
		FromName     *string   `json:"from_name"`
		FromRights   *[]string `json:"from_rights"`
		ConfirmReach *int      `json:"confirm_reach"`
	}
	if !decode(w, r, &in) {
		return
	}
	create := in.FromName == nil && in.FromRights == nil
	extend := in.FromName != nil && in.FromRights != nil
	if in.Rights == nil || (!create && !extend) || (create == (in.Name == nil)) || (create && in.ConfirmReach != nil) {
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return
	}
	rights := h.svc.Catalog().TemplateRights(t)
	if len(rights) == 0 {
		writeError(w, http.StatusConflict, TemplateReasonEmpty, nil)
		return
	}
	if !slices.Equal(normRights(toRights(*in.Rights)), rights) {
		writeError(w, http.StatusConflict, "changed", nil)
		return
	}
	var c Change
	if create {
		c = Change{ID: t.ID, Create: true, Name: strings.TrimSpace(*in.Name), Rights: rights}
	} else {
		from := toRights(*in.FromRights)
		// Without confirm_reach the core answers with the reach to confirm
		// (409 confirmation_required) instead of refusing outright: the
		// page asks the person, as for PUT /roles/{id}/rights.
		reach := in.ConfirmReach
		if reach == nil {
			unconfirmed := -1
			reach = &unconfirmed
		}
		c = Change{ID: t.ID, Name: *in.FromName, Rights: append(slices.Clone(from), rights...),
			FromName: *in.FromName, FromRights: from, ConfirmReach: reach}
	}
	err := h.svc.ApplyDefinitionsFrom(r.Context(), actor(r), Origin{Source: SourceCoreTemplate}, []Change{c})
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, ErrChanged):
		writeError(w, http.StatusConflict, "changed", nil)
	default:
		h.fail(w, r, err)
	}
}
