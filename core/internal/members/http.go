package members

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/routes"
)

// Prefix is where the member API is mounted.
const Prefix = "/api/v1/members"

// maxBody limits every request body of the member API.
const maxBody = 16 << 10

type principalKey struct{}

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the member API under Prefix. Every request is
// authorized first, before the path is parsed or the body is read: GET and
// HEAD need access.MembersRead, club-wide or with a scope (scope.go), all
// other methods access.MembersWrite, with a scope only to create and
// change a member (scopedWrite), else club-wide. The
// erasure on request (Prefix/{id}/erase and its preview) needs
// access.PrivacyManage instead, and erasing a freshly confirmed session.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("members: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("members: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix, h.create)
	h.mux.HandleFunc("POST "+Prefix+"/self", h.createSelf)
	h.mux.HandleFunc("GET "+Prefix+"/{id}", h.get)
	h.mux.HandleFunc("PATCH "+Prefix+"/{id}", h.update)
	h.mux.HandleFunc("POST "+Prefix+"/{id}/leave", h.leave)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}/leave", h.cancelLeave)
	// rightFor already asks for PrivacyManage on these paths; the route
	// checks it again, so path parsing and routing cannot drift apart.
	h.mux.HandleFunc("GET "+Prefix+"/{id}/erase-preview", h.require(access.PrivacyManage, h.erasePreview))
	h.mux.HandleFunc("POST "+Prefix+"/{id}/erase", h.require(access.PrivacyManage, h.erase))
	// Optional fields (fields_http.go); rightFor asks for these rights too.
	h.mux.HandleFunc("GET "+Prefix+"/next-number", h.require(access.MembersWrite, h.nextNumber))
	h.mux.HandleFunc("GET "+Prefix+"/fields", h.fields)
	h.mux.HandleFunc("PUT "+Prefix+"/fields", h.require(access.ClubWrite, h.setFields))
	h.mux.HandleFunc("POST "+Prefix+"/fields/enable", h.require(access.ClubWrite, h.enableFields))
	h.mux.HandleFunc("GET "+Prefix+"/fields/wizard", h.require(access.ClubWrite, h.fieldsWizard))
	h.mux.HandleFunc("PUT "+Prefix+"/fields/wizard", h.require(access.ClubWrite, h.setFieldsWizard))
	return h, nil
}

// rightFor is the right a request needs, read from method and path alone.
func rightFor(r *http.Request) access.Right {
	if right, ok := fieldsRightFor(r); ok {
		return right
	}
	if rest, ok := strings.CutPrefix(r.URL.Path, Prefix+"/"); ok {
		if _, action, ok := strings.Cut(rest, "/"); ok && (action == "erase" || action == "erase-preview") {
			return access.PrivacyManage
		}
	}
	if r.Method == http.MethodGet || r.Method == http.MethodHead {
		return access.MembersRead
	}
	return access.MembersWrite
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Personal data must not end up in shared or browser caches.
	w.Header().Set("Cache-Control", "no-store")

	p, sc, err := h.authorize(r)
	if err != nil {
		h.denied(w, r, err)
		return
	}
	ctx := context.WithValue(context.WithValue(r.Context(), principalKey{}, p), scopeKey{}, sc)
	h.mux.ServeHTTP(w, r.WithContext(ctx))
}

// require wraps next so that it runs only if the request has right.
func (h *handler) require(right access.Right, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.auth.Authorize(r, right); err != nil {
			h.denied(w, r, err)
			return
		}
		next(w, r)
	}
}

// denied answers a failed authorization.
func (h *handler) denied(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "members api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// actor is the authorized principal of r as audit actor.
func actor(r *http.Request) audit.Actor {
	return audit.Actor{Type: audit.ActorUser, ID: principal(r).ID}
}

func principal(r *http.Request) access.Principal {
	p, _ := r.Context().Value(principalKey{}).(access.Principal)
	return p
}

// memberJSON is the API representation of a member.
type memberJSON struct {
	ID         string  `json:"id"`
	GivenName  string  `json:"given_name"`
	FamilyName string  `json:"family_name"`
	JoinedOn   string  `json:"joined_on"`
	LeftOn     *string `json:"left_on"`
	Status     Status  `json:"status"`
	EraseAfter string  `json:"erase_after,omitempty"`
	// Editable is set only for a principal who writes only with a scope.
	Editable *bool `json:"editable,omitempty"`
	// Departments are, with include=departments, the departments the
	// member is in today (with a scope only those within it).
	Departments *[]string `json:"departments,omitempty"`
	detailsJSON
}

func (h *handler) toJSON(m Member, v view) memberJSON {
	j := memberJSON{
		ID:         m.ID,
		GivenName:  m.GivenName,
		FamilyName: m.FamilyName,
		JoinedOn:   m.JoinedOn,
		Status:     h.svc.Status(m),
		EraseAfter: h.svc.EraseAfter(m),
	}
	if m.LeftOn != "" {
		j.LeftOn = &m.LeftOn
	}
	j.detailsJSON = v.details(m.Details)
	return j
}

type listJSON struct {
	Members []memberJSON `json:"members"`
	Limit   int          `json:"limit"`
	Offset  int          `json:"offset"`
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	opt := ListOptions{Status: StatusActive, Limit: DefaultLimit}
	fields := map[string]string{}
	if v := q.Get("status"); v != "" {
		switch s := Status(v); s {
		case StatusActive, StatusLeft, StatusAll:
			opt.Status = s
		default:
			fields["status"] = "invalid"
		}
	}
	if v := q.Get("department"); v != "" {
		if validID(v) {
			opt.Department = v
		} else {
			fields["department"] = "invalid"
		}
	}
	if v := q.Get("group"); v != "" {
		// Who is in a group is for those who may read groups.
		if _, err := h.auth.Authorize(r, access.GroupsRead); err != nil {
			h.denied(w, r, err)
			return
		}
		// The service checks the value (groupCond).
		opt.Group = v
	}
	include := q.Get("include")
	if include != "" && include != "departments" {
		fields["include"] = "invalid"
	}
	switch q.Get("subtree") {
	case "", "0", "false":
	case "1", "true":
		opt.Subtree = true
	default:
		fields["subtree"] = "invalid"
	}
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 1 {
			fields["limit"] = "invalid"
		} else {
			opt.Limit = min(n, MaxLimit)
		}
	}
	if v := q.Get("offset"); v != "" {
		if n, err := strconv.Atoi(v); err != nil || n < 0 {
			fields["offset"] = "invalid"
		} else {
			opt.Offset = n
		}
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	if !h.limitList(w, r, &opt) {
		return
	}
	ms, err := h.svc.List(r.Context(), opt)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	v, ok := h.view(w, r)
	if !ok {
		return
	}
	var depts map[string][]string
	if include == "departments" {
		if depts, err = h.departmentsOf(r, ms); err != nil {
			h.fail(w, r, "", err)
			return
		}
	}
	out := listJSON{Members: make([]memberJSON, 0, len(ms)), Limit: opt.Limit, Offset: opt.Offset}
	for _, m := range ms {
		j := h.toJSON(m, v)
		if depts != nil {
			d := depts[m.ID]
			j.Departments = &d
		}
		out.Members = append(out.Members, j)
	}
	writeJSON(w, http.StatusOK, out)
}

// departmentsOf returns the departments the members ms are in today, in
// one query for the page; with a scope only those within it.
func (h *handler) departmentsOf(r *http.Request, ms []Member) (map[string][]string, error) {
	ids := make([]string, 0, len(ms))
	for _, m := range ms {
		ids = append(ids, m.ID)
	}
	depts, err := h.svc.DepartmentsOf(r.Context(), ids)
	if err != nil {
		return nil, err
	}
	if sc := scopeOf(r); !sc.All {
		for id, list := range depts {
			depts[id] = slices.DeleteFunc(list, func(d string) bool { return !sc.Has(d) })
		}
	}
	return depts, nil
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !h.visible(w, r, id) {
		return
	}
	m, err := h.svc.Get(r.Context(), id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	editable, err := h.editable(r, id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	v, ok := h.view(w, r)
	if !ok {
		return
	}
	j := h.toJSON(m, v)
	j.Editable = editable
	writeJSON(w, http.StatusOK, j)
}

// editable tells a principal who holds access.MembersWrite only with a
// scope whether it may change the member id (Service.Editable); nil for
// everyone else, who learns it from the right alone.
func (h *handler) editable(r *http.Request, id string) (*bool, error) {
	_, sc, err := access.AuthorizeScope(h.auth, r, access.MembersWrite)
	switch {
	case errors.Is(err, access.ErrForbidden):
		return nil, nil
	case err != nil:
		return nil, err
	case sc.All:
		return nil, nil
	}
	ok, err := h.svc.Editable(r.Context(), id, sc)
	if err != nil {
		return nil, err
	}
	return &ok, nil
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		GivenName    string `json:"given_name"`
		FamilyName   string `json:"family_name"`
		JoinedOn     string `json:"joined_on"`
		DepartmentID string `json:"department_id"`
		FeeTypeID    string `json:"fee_type_id"`
		detailsIn
	}
	if !decode(w, r, &in) {
		return
	}
	if !h.mayWriteDetails(w, r, in.detailsIn) {
		return
	}
	nm := NewMember{GivenName: in.GivenName, FamilyName: in.FamilyName, JoinedOn: in.JoinedOn, Optional: in.values(),
		DepartmentID: in.DepartmentID, FeeTypeID: in.FeeTypeID}
	m, err := h.svc.CreateIn(r.Context(), actor(r), nm, scopeOf(r))
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	w.Header().Set("Location", Prefix+"/"+m.ID)
	h.writeMember(w, r, http.StatusCreated, m)
}

// createSelf creates a member for the account of the session and binds
// the account to it (Service.CreateSelf): the first person after the
// setup, who has an account but no member. Only the session's own account
// is bound, never one from the body. A request with an Authorization
// header (the CLI) is refused: it is a step of the setup in the browser.
func (h *handler) createSelf(w http.ResponseWriter, r *http.Request) {
	p := principal(r)
	if p.ID == "" || r.Header.Get("Authorization") != "" {
		writeError(w, http.StatusForbidden, "session_required", nil)
		return
	}
	var in struct {
		GivenName  string `json:"given_name"`
		FamilyName string `json:"family_name"`
		JoinedOn   string `json:"joined_on"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := h.svc.CreateSelf(r.Context(), actor(r), p.ID, NewMember{GivenName: in.GivenName, FamilyName: in.FamilyName, JoinedOn: in.JoinedOn})
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	w.Header().Set("Location", Prefix+"/"+m.ID)
	h.writeMember(w, r, http.StatusCreated, m)
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		GivenName  *string `json:"given_name"`
		FamilyName *string `json:"family_name"`
		JoinedOn   *string `json:"joined_on"`
		detailsIn
	}
	if !decode(w, r, &in) {
		return
	}
	if !h.mayWriteDetails(w, r, in.detailsIn) {
		return
	}
	c := Changes{GivenName: in.GivenName, FamilyName: in.FamilyName, JoinedOn: in.JoinedOn, Optional: in.values()}
	if in.JoinedOn != nil {
		birth, err := h.mayBirthDate(r)
		if err != nil {
			h.denied(w, r, err)
			return
		}
		c.BirthDateHidden = !birth
	}
	m, err := h.svc.UpdateIn(r.Context(), actor(r), id, c, scopeOf(r))
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	h.writeMember(w, r, http.StatusOK, m)
}

func (h *handler) leave(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		LeftOn string `json:"left_on"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := h.svc.Leave(r.Context(), actor(r), id, in.LeftOn)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	h.writeMember(w, r, http.StatusOK, m)
}

func (h *handler) cancelLeave(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	m, err := h.svc.CancelLeave(r.Context(), actor(r), id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	h.writeMember(w, r, http.StatusOK, m)
}

func (h *handler) erasePreview(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	p, err := h.svc.ErasePreview(r.Context(), id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"account": p.Account, "modules": p.Modules})
}

// erase erases the member on request at once. It is final, so the
// session must be freshly confirmed, whoever the member is.
func (h *handler) erase(w http.ResponseWriter, r *http.Request) {
	if !principal(r).Fresh {
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	id := r.PathValue("id")
	ref, err := h.svc.EraseNow(r.Context(), actor(r), id, EraseReasonRequest)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"erasure": ref})
}

// fail answers a service error. Only the id (pseudonymous) and the error,
// which never holds names or dates, are logged.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, id string, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrAlreadyLeft):
		writeError(w, http.StatusConflict, "member_left", nil)
	case errors.Is(err, ErrSelf):
		writeError(w, http.StatusConflict, "self", nil)
	case errors.Is(err, ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin", nil)
	case errors.Is(err, ErrAccountHasMember):
		writeError(w, http.StatusConflict, "account_has_member", nil)
	case errors.Is(err, access.ErrForbidden):
		// Leave guard and erasure refuse with the bare ErrForbidden: no
		// right named, so nobody learns that the member's account holds roles.
		access.WriteForbidden(w, err)
	default:
		slog.ErrorContext(r.Context(), "members api: request failed", "method", r.Method, "id", id, "err", err)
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
