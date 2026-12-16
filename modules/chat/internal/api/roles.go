package api

import (
	"errors"
	"net/http"
	"regexp"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// roleID is the form of a role ID in the core.
var roleID = regexp.MustCompile(`^[a-z][a-z0-9-]{1,31}$`)

// roles lists the roles of the signed-in person with the group bound to
// each, if any: what a role group can be created for (part 3d-ii).
func (a *API) roles(w http.ResponseWriter, r *http.Request, subject string) {
	if a.opts.Roles == nil {
		writeError(w, http.StatusServiceUnavailable, "roles_unavailable")
		return
	}
	held, ok := a.opts.Roles.Of(r.Context(), subject)
	if !ok {
		writeError(w, http.StatusServiceUnavailable, "roles_unavailable")
		return
	}
	groups, err := a.store.RoleGroups(r.Context())
	if err != nil {
		storeError(w, r, err)
		return
	}
	bound := make(map[string]int64, len(groups))
	for _, g := range groups {
		bound[g.Role] = g.ID
	}
	type entry struct {
		ID   string `json:"id"`
		Name string `json:"name"`
		// Conversation is the group bound to the role, null if none.
		Conversation *int64 `json:"conversation"`
	}
	out := make([]entry, 0, len(held))
	for _, ro := range held {
		e := entry{ID: ro.ID, Name: ro.Name}
		if id, ok := bound[ro.ID]; ok {
			e.Conversation = &id
		}
		out = append(out, e)
	}
	writeJSON(w, http.StatusOK, map[string]any{"roles": out})
}

// createRoleGroup creates a group bound to role: its members are the
// holders of the role, the creator, who must hold it, leads. MaxMembers
// does not apply; the role decides.
func (a *API) createRoleGroup(w http.ResponseWriter, r *http.Request, subject, name, description, role string, members []string) {
	if len(members) > 0 {
		writeError(w, http.StatusBadRequest, "members_with_role")
		return
	}
	if !roleID.MatchString(role) {
		writeError(w, http.StatusBadRequest, "invalid_role")
		return
	}
	if a.opts.Roles == nil {
		writeError(w, http.StatusServiceUnavailable, "roles_unavailable")
		return
	}
	ro, found, available := a.opts.Roles.Lookup(r.Context(), role, subject)
	switch {
	case !available:
		writeError(w, http.StatusServiceUnavailable, "roles_unavailable")
		return
	case !found:
		writeError(w, http.StatusBadRequest, "invalid_role")
		return
	case !ro.Has(subject):
		writeError(w, http.StatusForbidden, "not_in_role")
		return
	}
	var c store.Conversation
	err := a.hub.InOrder(func() error {
		var err error
		c, err = a.store.CreateRoleGroup(r.Context(), subject, name, description, ro.ID, ro.Members, a.opts.Now())
		if err == nil {
			a.hub.Publish(events.ConversationUpdated, c, c.Subjects())
		}
		return err
	})
	var taken *store.RoleTakenError
	switch {
	case errors.As(err, &taken):
		body := map[string]any{"error": "role_taken"}
		if taken.Member {
			body["conversation"] = taken.ID
		}
		writeJSON(w, http.StatusConflict, body)
		return
	case err != nil:
		storeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}
