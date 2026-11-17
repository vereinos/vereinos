package roles

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/routes"
)

// Prefix is where the role API is mounted.
const Prefix = "/api/v1/roles"

// maxBody limits every request body of the role API.
const maxBody = 16 << 10

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

type principalKey struct{}

// NewHandler serves the role API under Prefix. Every request is authorized
// first, before the path is parsed or the body is read: GET and HEAD need
// access.RolesRead, all other methods access.RolesWrite and a fresh
// session (403 reauth_required). The service then applies the escalation
// rules to the authorized principal.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("roles: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("roles: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix, h.create)
	h.mux.HandleFunc("GET "+Prefix+"/rights", h.rights)
	h.mux.HandleFunc("GET "+Prefix+"/{id}", h.get)
	h.mux.HandleFunc("PATCH "+Prefix+"/{id}", h.rename)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}", h.delete)
	h.mux.HandleFunc("PUT "+Prefix+"/{id}/rights", h.setRights)
	h.mux.HandleFunc("GET "+Prefix+"/{id}/principals", h.principals)
	h.mux.HandleFunc("PUT "+Prefix+"/{id}/principals/{principal}", h.assign)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}/principals/{principal}", h.unassign)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Assignments are personal data; keep them out of shared and browser caches.
	w.Header().Set("Cache-Control", "no-store")

	right := access.RolesWrite
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		right = access.RolesRead
	}
	p, err := h.auth.Authorize(r, right)
	switch {
	case err == nil && right == access.RolesWrite && !p.Fresh:
		// Before the path and body are read, so the answer tells nothing
		// about the role or the target. Nothing changes, nothing is logged.
		writeError(w, http.StatusForbidden, "reauth_required", nil)
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "roles api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// actor is the authorized principal of r as audit actor.
func actor(r *http.Request) audit.Actor {
	p, _ := r.Context().Value(principalKey{}).(access.Principal)
	return audit.Actor{Type: audit.ActorUser, ID: p.ID}
}

// roleJSON is the API representation of a role. A built-in role holds
// every right of the catalog; rights lists only stored rights.
type roleJSON struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Builtin   bool     `json:"builtin"`
	Rights    []string `json:"rights"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

func toJSON(r Role) roleJSON {
	j := roleJSON{
		ID:        r.ID,
		Name:      r.Name,
		Builtin:   r.Builtin,
		Rights:    rightStrings(r.Rights),
		CreatedAt: r.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt: r.UpdatedAt.UTC().Format(time.RFC3339),
	}
	return j
}

func rightStrings(rs []access.Right) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, string(r))
	}
	return out
}

func toRights(ss []string) []access.Right {
	out := make([]access.Right, 0, len(ss))
	for _, s := range ss {
		out = append(out, access.Right(s))
	}
	return out
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	var rs []Role
	var err error
	if q := r.URL.Query(); q.Has("principal") {
		rs, err = h.svc.RolesOf(r.Context(), q.Get("principal"))
	} else {
		rs, err = h.svc.ListRoles(r.Context())
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Roles []roleJSON `json:"roles"`
	}{Roles: make([]roleJSON, 0, len(rs))}
	for _, role := range rs {
		out.Roles = append(out.Roles, toJSON(role))
	}
	writeJSON(w, http.StatusOK, out)
}

// groupJSON is a group of the catalog; name is left out where there is
// none (core group, right without provides.right_names).
type groupJSON struct {
	Module string            `json:"module"`
	Name   map[string]string `json:"name,omitempty"`
	Rights []groupRightJSON  `json:"rights"`
}

// groupRightJSON is a right of a group; requires are its direct
// prerequisites, never null.
type groupRightJSON struct {
	ID       string            `json:"id"`
	Name     map[string]string `json:"name,omitempty"`
	Requires []string          `json:"requires"`
}

// rights answers the catalog: rights as before (vos and stand read it) and
// groups with the names from the manifests for the role editor.
func (h *handler) rights(w http.ResponseWriter, _ *http.Request) {
	cat := h.svc.Catalog()
	catGroups := cat.Groups()
	groups := make([]groupJSON, 0, len(catGroups))
	for _, g := range catGroups {
		out := groupJSON{Module: g.Module, Name: g.Name, Rights: make([]groupRightJSON, 0, len(g.Rights))}
		for _, r := range g.Rights {
			out.Rights = append(out.Rights, groupRightJSON{ID: string(r.ID), Name: r.Name, Requires: rightStrings(r.Requires)})
		}
		groups = append(groups, out)
	}
	writeJSON(w, http.StatusOK, struct {
		Rights []string    `json:"rights"`
		Groups []groupJSON `json:"groups"`
	}{rightStrings(cat.Rights()), groups})
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	role, err := h.svc.GetRole(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(role))
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID     string   `json:"id"`
		Name   string   `json:"name"`
		Rights []string `json:"rights"`
	}
	if !decode(w, r, &in) {
		return
	}
	role, err := h.svc.CreateRole(r.Context(), actor(r), in.ID, in.Name, toRights(in.Rights))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Location", Prefix+"/"+role.ID)
	writeJSON(w, http.StatusCreated, toJSON(role))
}

func (h *handler) rename(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	role, err := h.svc.RenameRole(r.Context(), actor(r), r.PathValue("id"), in.Name)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(role))
}

func (h *handler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteRole(r.Context(), actor(r), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) setRights(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rights *[]string `json:"rights"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Rights == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"rights": CodeRequired})
		return
	}
	role, err := h.svc.SetRights(r.Context(), actor(r), r.PathValue("id"), toRights(*in.Rights))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(role))
}

func (h *handler) principals(w http.ResponseWriter, r *http.Request) {
	ps, err := h.svc.Principals(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Principals []string `json:"principals"`
	}{ps})
}

func (h *handler) assign(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.AssignAs(r.Context(), actor(r), r.PathValue("principal"), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) unassign(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.UnassignAs(r.Context(), actor(r), r.PathValue("principal"), r.PathValue("id")); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// fail answers a service error. The log names the route pattern, never the
// path, which may hold a principal ID.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrExists):
		writeError(w, http.StatusConflict, "exists", nil)
	case errors.Is(err, ErrBuiltin):
		writeError(w, http.StatusConflict, "builtin", nil)
	case errors.Is(err, ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin", nil)
	default:
		slog.ErrorContext(r.Context(), "roles api: request failed", "route", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms from other sites out (CSRF), which can only
		// send form or text content types without a preflight.
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody))
	dec.DisallowUnknownFields()
	err := dec.Decode(v)
	if err == nil {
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
