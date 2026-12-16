package groups

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Where the API is mounted: the groups, and the groups of a member, a path
// below the member API that the server routes here.
const (
	Prefix       = "/api/v1/groups"
	MemberPrefix = "/api/v1/members/{id}/groups"
)

// maxBody limits every request body of the API.
const maxBody = 16 << 10

type principalKey struct{}

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the API under Prefix and MemberPrefix. Every request
// is authorized first, before the path is parsed or the body is read:
// every request needs access.GroupsRead, every request but GET and HEAD
// also access.GroupsWrite.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("groups: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("groups: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix, h.create)
	h.mux.HandleFunc("POST "+Prefix+"/preview", h.preview)
	h.mux.HandleFunc("GET "+Prefix+"/{id}", h.get)
	h.mux.HandleFunc("PATCH "+Prefix+"/{id}", h.update)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}", h.delete)
	h.mux.HandleFunc("GET "+Prefix+"/{id}/members", h.members)
	h.mux.HandleFunc("POST "+Prefix+"/{id}/members", h.addMember)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}/members/{mid}", h.removeMember)
	h.mux.HandleFunc("GET "+MemberPrefix, h.memberGroups)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Members of groups are personal data.
	w.Header().Set("Cache-Control", "no-store")

	p, err := h.auth.Authorize(r, access.GroupsRead)
	if err == nil && r.Method != http.MethodGet && r.Method != http.MethodHead {
		p, err = h.auth.Authorize(r, access.GroupsWrite)
	}
	if err != nil {
		h.denied(w, r, err)
		return
	}
	h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
}

func (h *handler) denied(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "groups api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

func actor(r *http.Request) audit.Actor {
	p, _ := r.Context().Value(principalKey{}).(access.Principal)
	return audit.Actor{Type: audit.ActorUser, ID: p.ID}
}

type ruleJSON struct {
	DepartmentID string  `json:"department_id"`
	Subtree      bool    `json:"subtree"`
	FeeTypeID    *string `json:"fee_type_id"`
}

type groupJSON struct {
	ID    string     `json:"id"`
	Key   string     `json:"key"`
	Name  string     `json:"name"`
	Kind  Kind       `json:"kind"`
	Rule  []ruleJSON `json:"rule"`
	Count *int       `json:"count,omitempty"`
	// RoleIDs are the roles bound to the group (part 3), only in the
	// answer for one group; ids, never who holds them.
	RoleIDs *[]string `json:"role_ids,omitempty"`
}

func groupOut(g Group) groupJSON {
	j := groupJSON{ID: g.ID, Key: g.Key, Name: g.Name, Kind: g.Kind}
	if g.Kind == KindRule {
		j.Rule = make([]ruleJSON, 0, len(g.Rule))
		for _, l := range g.Rule {
			rj := ruleJSON{DepartmentID: l.DepartmentID, Subtree: l.Subtree}
			if l.FeeTypeID != "" {
				rj.FeeTypeID = &l.FeeTypeID
			}
			j.Rule = append(j.Rule, rj)
		}
	}
	return j
}

func ruleIn(in []ruleJSON) []RuleLine {
	out := make([]RuleLine, 0, len(in))
	for _, l := range in {
		rl := RuleLine{DepartmentID: l.DepartmentID, Subtree: l.Subtree}
		if l.FeeTypeID != nil {
			rl.FeeTypeID = *l.FeeTypeID
		}
		out = append(out, rl)
	}
	return out
}

// withCount answers g with the number of its members today.
func (h *handler) withCount(w http.ResponseWriter, r *http.Request, status int, g Group) {
	counts, err := h.svc.Counts(r.Context(), []Group{g}, h.svc.Today())
	if err != nil {
		h.fail(w, r, g.ID, err)
		return
	}
	j := groupOut(g)
	n := counts[g.ID]
	j.Count = &n
	writeJSON(w, status, j)
}

// get answers one group with its number of members today and the ids of
// the roles bound to it.
func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	g, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	counts, err := h.svc.Counts(r.Context(), []Group{g}, h.svc.Today())
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	roleIDs, err := RoleIDsOf(r.Context(), h.svc.st.DB(), g.ID)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	j := groupOut(g)
	n := counts[g.ID]
	j.Count = &n
	j.RoleIDs = &roleIDs
	writeJSON(w, http.StatusOK, j)
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	gs, err := h.svc.List(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	counts, err := h.svc.Counts(r.Context(), gs, h.svc.Today())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	out := make([]groupJSON, 0, len(gs))
	for _, g := range gs {
		j := groupOut(g)
		n := counts[g.ID]
		j.Count = &n
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, map[string]any{"groups": out})
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string     `json:"name"`
		Key  string     `json:"key"`
		Kind Kind       `json:"kind"`
		Rule []ruleJSON `json:"rule"`
	}
	if !decode(w, r, &in) {
		return
	}
	g, err := h.svc.Create(r.Context(), actor(r), NewGroup{Name: in.Name, Key: in.Key, Kind: in.Kind, Rule: ruleIn(in.Rule)})
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	h.withCount(w, r, http.StatusCreated, g)
}

// preview answers how many members a rule would give today. As a POST it
// needs access.GroupsWrite, checked before the body is read: a count of a
// small set can tell about single members.
func (h *handler) preview(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rule []ruleJSON `json:"rule"`
	}
	if !decode(w, r, &in) {
		return
	}
	n, err := h.svc.Preview(r.Context(), ruleIn(in.Rule))
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": n})
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name *string    `json:"name"`
		Key  *string    `json:"key"`
		Kind *Kind      `json:"kind"`
		Rule []ruleJSON `json:"rule"`
	}
	if !decode(w, r, &in) {
		return
	}
	c := Changes{Name: in.Name, Key: in.Key, Kind: in.Kind}
	if in.Rule != nil {
		rule := ruleIn(in.Rule)
		c.Rule = &rule
	}
	g, err := h.svc.Update(r.Context(), actor(r), id, c)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	h.withCount(w, r, http.StatusOK, g)
}

func (h *handler) delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.Delete(r.Context(), actor(r), id); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type memberJSON struct {
	ID         string `json:"id"`
	GivenName  string `json:"given_name"`
	FamilyName string `json:"family_name"`
	Source     Kind   `json:"source"`
}

func (h *handler) members(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	day, ok := h.day(w, r)
	if !ok {
		return
	}
	ms, err := h.svc.Members(r.Context(), id, day)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	out := make([]memberJSON, 0, len(ms))
	for _, m := range ms {
		out = append(out, memberJSON{ID: m.ID, GivenName: m.GivenName, FamilyName: m.FamilyName, Source: m.Source})
	}
	writeJSON(w, http.StatusOK, map[string]any{"on": day, "members": out})
}

// day reads the query parameter on (YYYY-MM-DD), today without it. On
// failure it has written the response.
func (h *handler) day(w http.ResponseWriter, r *http.Request) (string, bool) {
	on := r.URL.Query().Get("on")
	if on == "" {
		return h.svc.Today(), true
	}
	if d, err := time.Parse(time.DateOnly, on); err != nil || d.Format(time.DateOnly) != on {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"on": departments.CodeInvalidDate})
		return "", false
	}
	return on, true
}

func (h *handler) addMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		MemberID string `json:"member_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := h.svc.AddMember(r.Context(), actor(r), id, in.MemberID); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) removeMember(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.RemoveMember(r.Context(), actor(r), id, r.PathValue("mid")); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type memberGroupJSON struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
	Kind Kind   `json:"kind"`
}

func (h *handler) memberGroups(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	day, ok := h.day(w, r)
	if !ok {
		return
	}
	gs, err := h.svc.GroupsOf(r.Context(), id, day)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	out := make([]memberGroupJSON, 0, len(gs))
	for _, g := range gs {
		out = append(out, memberGroupJSON{ID: g.ID, Key: g.Key, Name: g.Name, Kind: g.Kind})
	}
	writeJSON(w, http.StatusOK, map[string]any{"on": day, "groups": out})
}

// fail answers a service error. Only the id (pseudonymous) and the error,
// which never holds names, are logged.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, id string, err error) {
	var (
		verr *ValidationError
		cerr *ConflictError
	)
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.As(err, &cerr):
		writeError(w, http.StatusConflict, "exists", cerr.Fields)
	case errors.Is(err, ErrRuleGroup):
		writeError(w, http.StatusConflict, "rule_group", nil)
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrMemberNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, access.ErrForbidden):
		// A guard refuses with the bare ErrForbidden: no right named.
		access.WriteForbidden(w, err)
	default:
		slog.ErrorContext(r.Context(), "groups api: request failed", "method", r.Method, "id", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms from other sites out (CSRF).
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
		// Decode stops after the first value; a second one, or trailing
		// garbage, would otherwise pass unnoticed.
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.Join(errors.New("data after the JSON object"), tokErr)
		}
	}
	if err == nil {
		return true
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", nil)
		return false
	}
	// The decoder's message may quote the input, so it is not passed on.
	writeError(w, http.StatusBadRequest, "invalid_body", nil)
	return false
}

type errorJSON struct {
	Error  string            `json:"error"`
	Fields map[string]string `json:"fields,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
