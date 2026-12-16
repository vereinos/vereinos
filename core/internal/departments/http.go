package departments

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Where the API is mounted: departments, fee types and the memberships of
// a member, a path below the member API that the server routes here.
const (
	Prefix         = "/api/v1/departments"
	FeeTypesPrefix = "/api/v1/fee-types"
	MemberPrefix   = "/api/v1/members/{id}/departments"
)

const membersRoot = "/api/v1/members/"

// maxBody limits every request body of the API.
const maxBody = 16 << 10

type principalKey struct{}

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the API under Prefix, FeeTypesPrefix and MemberPrefix.
// Every request is authorized first, before the path is parsed or the body
// is read: listing the departments needs access.MembersRead or
// access.DepartmentsWrite (with MembersRead it also counts the members),
// every other request on departments and fee types DepartmentsWrite; the
// memberships of a member need MembersRead to read and MembersWrite to
// change, each club-wide or with a scope (part 4-iii: the service checks
// the scope again in the writing transaction).
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("departments: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("departments: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("POST "+Prefix, h.create)
	h.mux.HandleFunc("GET "+Prefix+"/wizard", h.wizard)
	h.mux.HandleFunc("PUT "+Prefix+"/wizard", h.setWizard)
	h.mux.HandleFunc("PATCH "+Prefix+"/{id}", h.update)
	h.mux.HandleFunc("DELETE "+Prefix+"/{id}", h.delete)
	h.mux.HandleFunc("POST "+Prefix+"/{id}/fee-types", h.createFeeType)
	h.mux.HandleFunc("PATCH "+FeeTypesPrefix+"/{id}", h.updateFeeType)
	h.mux.HandleFunc("DELETE "+FeeTypesPrefix+"/{id}", h.deleteFeeType)
	h.mux.HandleFunc("GET "+MemberPrefix, h.memberships)
	h.mux.HandleFunc("POST "+MemberPrefix, h.addMembership)
	h.mux.HandleFunc("PATCH "+MemberPrefix+"/{mid}", h.updateMembership)
	h.mux.HandleFunc("DELETE "+MemberPrefix+"/{mid}", h.removeMembership)
	h.mux.HandleFunc("POST "+MemberPrefix+"/{mid}/fee-change", h.changeFee)
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// Memberships are personal data; the structure is read with them.
	w.Header().Set("Cache-Control", "no-store")

	p, err := h.authorize(r)
	if err != nil {
		h.denied(w, r, err)
		return
	}
	h.mux.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), principalKey{}, p)))
}

// authorize checks the right a request needs, read from method and path
// alone.
func (h *handler) authorize(r *http.Request) (principal, error) {
	read := r.Method == http.MethodGet || r.Method == http.MethodHead
	switch {
	case strings.HasPrefix(r.URL.Path, membersRoot) && read:
		p, sc, err := access.AuthorizeScope(h.auth, r, access.MembersRead)
		return principal{Principal: p, scope: sc}, err
	case strings.HasPrefix(r.URL.Path, membersRoot):
		p, sc, err := access.AuthorizeScope(h.auth, r, access.MembersWrite)
		return principal{Principal: p, scope: sc}, err
	case read && r.URL.Path == Prefix:
		p, sc, err := access.AuthorizeScope(h.auth, r, access.MembersRead)
		if err == nil && sc.All {
			return principal{Principal: p, membersRead: true, scope: sc}, nil
		}
		if err != nil && !errors.Is(err, access.ErrForbidden) {
			return principal{}, err
		}
		// DepartmentsWrite shows the whole tree; members are counted only
		// within a scope of MembersRead, if any.
		pw, werr := h.auth.Authorize(r, access.DepartmentsWrite)
		switch {
		case werr == nil:
			return principal{Principal: pw, membersRead: !sc.Empty(), scope: sc, wholeTree: true}, nil
		case !errors.Is(werr, access.ErrForbidden):
			return principal{}, werr
		case err == nil:
			return principal{Principal: p, membersRead: true, scope: sc}, nil
		}
		return principal{}, access.ForbiddenAny(access.MembersRead, access.DepartmentsWrite)
	}
	p, err := h.auth.Authorize(r, access.DepartmentsWrite)
	return principal{Principal: p}, err
}

// principal is the authorized principal and whether it may read members.
// scope is where it reads them; wholeTree lists every department even
// with a scope (DepartmentsWrite).
type principal struct {
	access.Principal
	membersRead bool
	scope       access.Scope
	wholeTree   bool
}

func (h *handler) denied(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	default:
		slog.ErrorContext(r.Context(), "departments api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

func principalOf(r *http.Request) principal {
	p, _ := r.Context().Value(principalKey{}).(principal)
	return p
}

func actor(r *http.Request) audit.Actor {
	return audit.Actor{Type: audit.ActorUser, ID: principalOf(r).ID}
}

type feeTypeJSON struct {
	ID   string `json:"id"`
	Key  string `json:"key"`
	Name string `json:"name"`
}

type departmentJSON struct {
	ID             string        `json:"id"`
	Key            string        `json:"key"`
	ParentID       *string       `json:"parent_id"`
	Name           string        `json:"name"`
	FeeTypes       []feeTypeJSON `json:"fee_types"`
	CurrentMembers *int          `json:"current_members,omitempty"`
}

func departmentOut(d Department) departmentJSON {
	j := departmentJSON{ID: d.ID, Key: d.Key, Name: d.Name, FeeTypes: make([]feeTypeJSON, 0, len(d.FeeTypes))}
	if d.ParentID != "" {
		j.ParentID = &d.ParentID
	}
	for _, f := range d.FeeTypes {
		j.FeeTypes = append(j.FeeTypes, feeTypeOut(f))
	}
	return j
}

func feeTypeOut(f FeeType) feeTypeJSON { return feeTypeJSON{ID: f.ID, Key: f.Key, Name: f.Name} }

type membershipJSON struct {
	ID           string  `json:"id"`
	DepartmentID string  `json:"department_id"`
	FeeTypeID    *string `json:"fee_type_id"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
	Status       Status  `json:"status"`
}

func membershipOut(m Membership) membershipJSON {
	j := membershipJSON{ID: m.ID, DepartmentID: m.DepartmentID, StartedOn: m.StartedOn, Status: m.Status}
	if m.FeeTypeID != "" {
		j.FeeTypeID = &m.FeeTypeID
	}
	if m.EndedOn != "" {
		j.EndedOn = &m.EndedOn
	}
	return j
}

func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ds, err := h.svc.List(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	p := principalOf(r)
	var counts map[string]int
	if p.membersRead {
		if counts, err = h.svc.CurrentMembers(r.Context()); err != nil {
			h.fail(w, r, "", err)
			return
		}
	}
	out := make([]departmentJSON, 0, len(ds))
	for _, d := range ds {
		in := p.scope.Has(d.ID)
		if !in && !p.wholeTree {
			continue
		}
		j := departmentOut(d)
		// The top of a scope shows no parent: it lies outside.
		if !p.wholeTree && !p.scope.Has(d.ParentID) {
			j.ParentID = nil
		}
		if counts != nil && in {
			n := counts[d.ID]
			j.CurrentMembers = &n
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, map[string]any{"departments": out})
}

func (h *handler) create(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name     string  `json:"name"`
		Key      string  `json:"key"`
		ParentID *string `json:"parent_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	nd := NewDepartment{Name: in.Name, Key: in.Key}
	if in.ParentID != nil {
		nd.ParentID = *in.ParentID
	}
	d, err := h.svc.Create(r.Context(), actor(r), nd)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusCreated, departmentOut(d))
}

func (h *handler) update(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name     *string         `json:"name"`
		Key      *string         `json:"key"`
		ParentID json.RawMessage `json:"parent_id"`
	}
	if !decode(w, r, &in) {
		return
	}
	parent, ok := nullableString(in.ParentID)
	if !ok {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"parent_id": CodeInvalid})
		return
	}
	d, err := h.svc.Update(r.Context(), actor(r), id, DepartmentChanges{Name: in.Name, Key: in.Key, ParentID: parent})
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusOK, departmentOut(d))
}

func (h *handler) delete(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.Delete(r.Context(), actor(r), id); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) createFeeType(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name string `json:"name"`
		Key  string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	f, err := h.svc.CreateFeeType(r.Context(), actor(r), id, NewFeeType{Name: in.Name, Key: in.Key})
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusCreated, feeTypeOut(f))
}

func (h *handler) updateFeeType(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		Name *string `json:"name"`
		Key  *string `json:"key"`
	}
	if !decode(w, r, &in) {
		return
	}
	f, err := h.svc.UpdateFeeType(r.Context(), actor(r), id, FeeTypeChanges{Name: in.Name, Key: in.Key})
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusOK, feeTypeOut(f))
}

func (h *handler) deleteFeeType(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if err := h.svc.DeleteFeeType(r.Context(), actor(r), id); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) wizard(w http.ResponseWriter, r *http.Request) {
	st, err := h.svc.Wizard(r.Context())
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]WizardState{"state": st})
}

func (h *handler) setWizard(w http.ResponseWriter, r *http.Request) {
	var in struct {
		State WizardState `json:"state"`
	}
	if !decode(w, r, &in) {
		return
	}
	st, err := h.svc.SetWizard(r.Context(), in.State)
	if err != nil {
		h.fail(w, r, "", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]WizardState{"state": st})
}

func (h *handler) memberships(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sc := principalOf(r).scope
	if !sc.All {
		// Outside the scope a member answers as if it did not exist.
		in, _, err := h.svc.MemberScope(r.Context(), id, sc.Departments)
		if err != nil {
			h.fail(w, r, id, err)
			return
		}
		if !in {
			h.fail(w, r, id, ErrMemberNotFound)
			return
		}
	}
	ms, err := h.svc.Memberships(r.Context(), id)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	out := make([]membershipJSON, 0, len(ms))
	for _, m := range ms {
		// Memberships outside the scope stay hidden (T4, duty b).
		if sc.Has(m.DepartmentID) {
			out = append(out, membershipOut(m))
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"memberships": out})
}

func (h *handler) addMembership(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	var in struct {
		DepartmentID string  `json:"department_id"`
		FeeTypeID    *string `json:"fee_type_id"`
		StartedOn    string  `json:"started_on"`
	}
	if !decode(w, r, &in) {
		return
	}
	nm := NewMembership{DepartmentID: in.DepartmentID, StartedOn: in.StartedOn}
	if in.FeeTypeID != nil {
		nm.FeeTypeID = *in.FeeTypeID
	}
	m, err := h.svc.Add(r.Context(), actor(r), principalOf(r).scope, id, nm)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusCreated, membershipOut(m))
}

func (h *handler) updateMembership(w http.ResponseWriter, r *http.Request) {
	id, mid := r.PathValue("id"), r.PathValue("mid")
	var in struct {
		FeeTypeID json.RawMessage `json:"fee_type_id"`
		StartedOn *string         `json:"started_on"`
		EndedOn   json.RawMessage `json:"ended_on"`
	}
	if !decode(w, r, &in) {
		return
	}
	fields := map[string]string{}
	fee, ok := nullableString(in.FeeTypeID)
	if !ok {
		fields["fee_type_id"] = CodeInvalid
	}
	ended, ok := nullableString(in.EndedOn)
	if !ok {
		fields["ended_on"] = CodeInvalid
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	m, err := h.svc.UpdateMembership(r.Context(), actor(r), principalOf(r).scope, id, mid, MembershipChanges{FeeTypeID: fee, StartedOn: in.StartedOn, EndedOn: ended})
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusOK, membershipOut(m))
}

func (h *handler) removeMembership(w http.ResponseWriter, r *http.Request) {
	id, mid := r.PathValue("id"), r.PathValue("mid")
	if err := h.svc.RemoveMembership(r.Context(), actor(r), principalOf(r).scope, id, mid); err != nil {
		h.fail(w, r, id, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *handler) changeFee(w http.ResponseWriter, r *http.Request) {
	id, mid := r.PathValue("id"), r.PathValue("mid")
	var in struct {
		FeeTypeID string `json:"fee_type_id"`
		On        string `json:"on"`
	}
	if !decode(w, r, &in) {
		return
	}
	m, err := h.svc.ChangeFee(r.Context(), actor(r), principalOf(r).scope, id, mid, in.FeeTypeID, in.On)
	if err != nil {
		h.fail(w, r, id, err)
		return
	}
	writeJSON(w, http.StatusCreated, membershipOut(m))
}

// nullableString reads an optional field that may be null: absent gives
// nil, null a pointer to "", a string a pointer to it; anything else is
// not ok.
func nullableString(raw json.RawMessage) (*string, bool) {
	if len(raw) == 0 {
		return nil, true
	}
	var v *string
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil, false
	}
	if v == nil {
		v = new(string)
	}
	return v, true
}

// fail answers a service error. Only the id (pseudonymous) and the error,
// which never holds names or dates, are logged.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, id string, err error) {
	var (
		verr  *ValidationError
		cerr  *ConflictError
		inUse *InUseError
	)
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.As(err, &cerr):
		writeError(w, http.StatusConflict, "exists", cerr.Fields)
	case errors.As(err, &inUse):
		writeJSON(w, http.StatusConflict, errorJSON{Error: "in_use", Reason: inUse.Reason})
	case errors.Is(err, ErrNotFound), errors.Is(err, ErrMemberNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, access.ErrForbidden):
		// A guard refuses with the bare ErrForbidden: no right named.
		access.WriteForbidden(w, err)
	default:
		slog.ErrorContext(r.Context(), "departments api: request failed", "method", r.Method, "id", id, "err", err)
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
	Reason string            `json:"reason,omitempty"`
}

func writeError(w http.ResponseWriter, status int, code string, fields map[string]string) {
	writeJSON(w, status, errorJSON{Error: code, Fields: fields})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
