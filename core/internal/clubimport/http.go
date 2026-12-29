package clubimport

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/departments"
	"vereinos.org/vereinos/core/internal/members"
	"vereinos.org/vereinos/core/internal/routes"
	"vereinos.org/vereinos/sdk/vostable"
)

// Limits of a request besides the file.
const (
	// maxPart is the most bytes of a form field other than the file.
	maxPart = 8 << 10
	// maxBody leaves room for the other fields and the multipart framing
	// around a file of vostable.MaxFileSize.
	maxBody = vostable.MaxFileSize + 96<<10
)

// Handler serves the API under Prefix. Every request needs Right, answers
// that turn on fields access.ClubWrite as well; the
// import also needs a freshly confirmed session (403 reauth_required). The
// lists of modules under /lists have rights of their own (lists_http.go).
// No answer is cached.
type Handler struct {
	s     *Service
	authz access.Authorizer
	mux   *routes.Mux
	// listRuns holds a slot per running preview or save of a list.
	listRuns chan struct{}
}

// NewHandler builds the API on s.
func NewHandler(s *Service, authz access.Authorizer) (*Handler, error) {
	if s == nil || authz == nil {
		return nil, errors.New("clubimport: service and authorizer are required")
	}
	h := &Handler{s: s, authz: authz, mux: routes.NewMux(), listRuns: make(chan struct{}, maxListRuns)}
	h.mux.HandleFunc("POST "+Prefix+"/members/preview", h.authorized(false, h.preview))
	h.mux.HandleFunc("GET "+Prefix+"/suggestion", h.authorized(false, h.suggestionStatus))
	h.mux.HandleFunc("POST "+Prefix+"/members/suggestion", h.authorized(false, h.suggestion))
	h.mux.HandleFunc("POST "+Prefix+"/members", h.authorized(true, h.importMembers))
	h.mux.HandleFunc("GET "+Prefix+"/wizard", h.authorized(false, h.wizard))
	h.mux.HandleFunc("PUT "+Prefix+"/wizard", h.authorized(false, h.saveWizard))
	h.mux.HandleFunc("DELETE "+Prefix+"/wizard", h.authorized(false, h.deleteWizard))
	if s.lists != nil {
		h.listRoutes()
	}
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type action func(w http.ResponseWriter, r *http.Request, p access.Principal)

// authorized runs next for a principal with Right and, if fresh, only in a
// freshly confirmed session.
func (h *Handler) authorized(fresh bool, next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.authz.Authorize(r, Right)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if fresh && !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required", nil)
			return
		}
		next(w, r, p)
	}
}

// upload is a read request: the file and the optional fields.
type upload struct {
	file    []byte
	mapping Mapping
	answers Answers
	sep     rune
	digest  string
	// state is the state of the module, only for a save into a list.
	state           string
	headerConfirmed bool
	// sheet is the index of the sheet of an XLSX or ODS file, 0 by default.
	sheet int
	// confirmNames is Input.ConfirmNames.
	confirmNames int
}

// Optional form fields of the preview, the import and the suggestion.
var (
	tableFields   = []string{"mapping", "sep", "sheet", "digest", "options"}
	importFields  = append(slices.Clone(tableFields), "confirm_names")
	suggestFields = []string{"sep", "sheet", "header_confirmed"}
)

// errUploadTooLarge means the body or the file is over its limit.
var errUploadTooLarge = errors.New("clubimport: upload too large")

// readUpload reads the multipart body part by part with MultipartReader,
// so nothing goes to a temporary file as with ParseMultipartForm. Fields:
// file (required) and those named in allowed, out of mapping (JSON object
// field → header), options (Answers as JSON), sep, sheet (index from 0 as a decimal number), digest,
// state, confirm_names (a decimal number) and header_confirmed ("true" or ""); each at most once.
func readUpload(w http.ResponseWriter, r *http.Request, allowed []string, maxMapping int64) (upload, error) {
	var up upload
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "multipart/form-data" {
		return up, errUnsupportedMediaType
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxBody)
	mr, err := r.MultipartReader()
	if err != nil {
		return up, errInvalidBody
	}
	seen := map[string]bool{}
	hasFile := false
	for {
		part, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return up, tooLargeOr(err)
		}
		name := part.FormName()
		if name != "file" && !slices.Contains(allowed, name) {
			return up, errInvalidBody
		}
		if seen[name] {
			return up, &ValidationError{Fields: map[string]string{name: CodeRepeated}}
		}
		seen[name] = true
		limit := int64(maxPart)
		switch name {
		case "file":
			limit = vostable.MaxFileSize
		case "options":
			limit = MaxOptions
		case "mapping":
			limit = maxMapping
		}
		data, err := io.ReadAll(io.LimitReader(part, limit+1))
		if err != nil {
			return up, tooLargeOr(err)
		}
		if int64(len(data)) > limit {
			if name == "file" {
				return up, errUploadTooLarge
			}
			return up, &ValidationError{Fields: map[string]string{name: CodeTooLong}}
		}
		switch name {
		case "file":
			up.file, hasFile = data, true
		case "mapping":
			if up.mapping, err = decodeMapping(data); err != nil {
				return up, err
			}
		case "options":
			if up.answers, err = decodeAnswers(data); err != nil {
				return up, err
			}
		case "sep":
			if !slices.Contains(Separators, string(data)) {
				return up, &ValidationError{Fields: map[string]string{"sep": CodeUnknown}}
			}
			if len(data) > 0 {
				up.sep = rune(data[0])
			}
		case "sheet":
			if up.sheet, err = parseSheet(string(data)); err != nil {
				return up, err
			}
		case "digest":
			up.digest = string(data)
		case "state":
			if len(data) > 0 && !statePattern.Match(data) {
				return up, &ValidationError{Fields: map[string]string{name: CodeInvalid}}
			}
			up.state = string(data)
		case "confirm_names":
			n, err := strconv.ParseUint(string(data), 10, 31)
			if err != nil {
				return up, &ValidationError{Fields: map[string]string{name: CodeInvalid}}
			}
			up.confirmNames = int(n)
		case "header_confirmed":
			switch string(data) {
			case "true":
				up.headerConfirmed = true
			case "":
			default:
				return up, &ValidationError{Fields: map[string]string{name: CodeInvalid}}
			}
		default:
			return up, errInvalidBody
		}
	}
	if !hasFile {
		return up, &ValidationError{Fields: map[string]string{"file": CodeRequired}}
	}
	return up, nil
}

// parseSheet reads the index of a sheet: decimal digits only, so no sign,
// space or exponent. Whether the file has the sheet is for its reader.
func parseSheet(v string) (int, error) {
	if v == "" || len(v) > 3 || strings.Trim(v, "0123456789") != "" {
		return 0, &vostable.SheetError{Code: CodeInvalid}
	}
	n, _ := strconv.Atoi(v)
	return n, nil
}

// decodeMapping reads a JSON object of strings; empty headers mean no
// column.
func decodeMapping(data []byte) (Mapping, error) {
	var raw map[string]string
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&raw); err != nil || raw == nil || dec.More() {
		return nil, &ValidationError{Fields: map[string]string{"mapping": CodeInvalid}}
	}
	m := Mapping{}
	for f, h := range raw {
		if h != "" {
			m[f] = h
		}
	}
	return m, nil
}

var (
	errUnsupportedMediaType = errors.New("clubimport: not multipart/form-data")
	errInvalidBody          = errors.New("clubimport: invalid body")
)

func tooLargeOr(err error) error {
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		return errUploadTooLarge
	}
	return errInvalidBody
}

// readTable reads the request with the fields of allowed and its file,
// as CSV, XLSX or ODS.
func readTable(w http.ResponseWriter, r *http.Request, allowed []string, maxMapping int64) (upload, *vostable.Table, error) {
	up, err := readUpload(w, r, allowed, maxMapping)
	if err != nil {
		return up, nil, err
	}
	t, err := vostable.ReadFile(up.file, up.sep, up.sheet)
	return up, t, err
}

// input is the upload as Input, with what the principal of r may see. Fields
// to turn on without the right to do so are access.ErrForbidden naming it.
func (h *Handler) input(r *http.Request, up upload) (Input, error) {
	if len(up.answers.Enable) > 0 {
		if _, err := access.AuthorizeAll(h.authz, r, access.ClubWrite); err != nil {
			return Input{}, err
		}
	}
	in := Input{Mapping: up.mapping, Answers: up.answers, ConfirmNames: up.confirmNames}
	_, err := h.authz.Authorize(r, access.MembersBirthdate)
	if errors.Is(err, access.ErrForbidden) {
		in.BirthDateHidden = true
	} else if err != nil {
		return Input{}, err
	}
	return in, nil
}

func (h *Handler) preview(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	up, t, err := readTable(w, r, tableFields, maxPart)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	in, err := h.input(r, up)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	p, err := h.s.Analyze(r.Context(), t, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// importMembers checks the file again and imports it if the digest of
// the preview still holds and no row has an error: new members are
// created, recognized ones changed. A done import also ends the stored
// wizard state.
func (h *Handler) importMembers(w http.ResponseWriter, r *http.Request, p access.Principal) {
	up, t, err := readTable(w, r, importFields, maxPart)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	in, err := h.input(r, up)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ctx := r.Context()
	res, err := h.s.Import(ctx, audit.Actor{Type: audit.ActorUser, ID: p.ID}, t, in, up.digest)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.s.log.InfoContext(ctx, "clubimport: members imported", "created", res.Created, "updated", res.Updated, "skipped", res.Skipped, "departments", res.Departments, "rows", len(t.Rows), "format", t.Format, "sheet", t.Sheet)
	if err := h.s.DeleteWizard(ctx, p.ID); err != nil {
		// The import is done; the reminder ends after 90 days anyway.
		h.s.log.WarnContext(ctx, "clubimport: wizard state not deleted after the import", "err", err)
	}
	writeJSON(w, http.StatusOK, struct {
		Created int `json:"created"`
		Updated int `json:"updated"`
		Skipped int `json:"skipped"`
		// Only with memberships added, so a plain import answers as before.
		Departments int `json:"departments,omitempty"`
	}{res.Created, res.Updated, res.Skipped, res.Departments})
}

// suggestionStatus tells the wizard whether to offer the AI suggestion
// and whom it would send to.
func (h *Handler) suggestionStatus(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	st, err := h.s.SuggestStatus(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// suggestion asks the AI for a mapping of the file; nothing is stored. A
// fresh session is not needed: the request is pseudonymized and changes
// nothing, and the import asks for one anyway.
func (h *Handler) suggestion(w http.ResponseWriter, r *http.Request, p access.Principal) {
	up, t, err := readTable(w, r, suggestFields, maxPart)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	m, err := h.s.SuggestMapping(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, t, up.headerConfirmed)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if m == nil {
		m = Mapping{}
	}
	writeJSON(w, http.StatusOK, struct {
		Mapping Mapping `json:"mapping"`
	}{m})
}

// wizard answers 200 with null while the account has no state: no state
// is normal, and browsers log every 4xx as a console error.
func (h *Handler) wizard(w http.ResponseWriter, r *http.Request, p access.Principal) {
	st, err := h.s.Wizard(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) saveWizard(w http.ResponseWriter, r *http.Request, p access.Principal) {
	in, ok := h.readWizard(w, r, MaxWizardState)
	if !ok {
		return
	}
	st, err := h.s.SaveWizard(r.Context(), p.ID, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// readWizard reads a wizard state of at most limit bytes; on false it has
// answered.
func (h *Handler) readWizard(w http.ResponseWriter, r *http.Request, limit int64) (in WizardState, ok bool) {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps forms of other sites out (CSRF): they cannot send JSON
		// without a preflight.
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return in, false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
	dec.DisallowUnknownFields()
	err := dec.Decode(&in)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		h.fail(w, r, ErrTooLarge)
		return in, false
	}
	if err != nil {
		// The decoder's message may quote the input, so it is not passed on.
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return in, false
	}
	return in, true
}

func (h *Handler) deleteWizard(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if err := h.s.DeleteWizard(r.Context(), p.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var (
		verr *ValidationError
		ferr *vostable.FileError
		serr *vostable.SheetError
		merr *members.ValidationError
		derr *departments.ValidationError
	)
	if failList(w, err) {
		return
	}
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case errors.Is(err, access.ErrForbidden):
		// Also the leave guard of an import, with the bare ErrForbidden: no
		// right named, so nobody learns that a member's account holds roles.
		access.WriteForbidden(w, err)
	case errors.Is(err, errUnsupportedMediaType):
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
	case errors.Is(err, errInvalidBody):
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
	case errors.Is(err, errUploadTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "too_large", nil)
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrTooLarge):
		writeError(w, http.StatusBadRequest, "too_large", nil)
	case errors.As(err, &serr):
		writeError(w, http.StatusUnprocessableEntity, vostable.CodeInvalidSheet, map[string]string{"sheet": serr.Code})
	case errors.As(err, &ferr):
		var fields map[string]string
		if ferr.Line > 0 {
			fields = map[string]string{"line": strconv.Itoa(ferr.Line)}
		}
		writeError(w, http.StatusUnprocessableEntity, ferr.Code, fields)
	case errors.Is(err, ErrDigestMismatch), errors.Is(err, members.ErrNotFound), errors.Is(err, members.ErrImportStale):
		// A member to change was erased or changed after the digest was
		// checked.
		writeError(w, http.StatusConflict, "digest_mismatch", nil)
	case errors.Is(err, members.ErrLastAdmin):
		writeError(w, http.StatusConflict, "last_admin", nil)
	case errors.Is(err, ErrMappingIncomplete):
		writeError(w, http.StatusUnprocessableEntity, "mapping_incomplete", nil)
	case errors.Is(err, ErrNamesUnconfirmed):
		writeError(w, http.StatusUnprocessableEntity, "names_unconfirmed", nil)
	case errors.Is(err, ErrInvalidRows), errors.As(err, &merr), errors.As(err, &derr):
		// derr: a membership the transaction refuses, as the structure
		// changed since the preview.
		writeError(w, http.StatusUnprocessableEntity, "invalid_rows", nil)
	case errors.Is(err, ErrSuggestUnavailable):
		writeError(w, http.StatusConflict, "ai_unavailable", nil)
	case errors.Is(err, ErrSuggestBusy):
		h.suggestFailed(w, r, http.StatusServiceUnavailable, "ai_busy")
	case errors.Is(err, ErrSuggestTimeout):
		h.suggestFailed(w, r, http.StatusGatewayTimeout, "ai_timeout")
	case errors.Is(err, ErrSuggestFailed):
		h.suggestFailed(w, r, http.StatusBadGateway, "ai_failed")
	default:
		// The errors of members and of the store name no values.
		h.s.log.ErrorContext(r.Context(), "clubimport: request failed", "method", r.Method, "path", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// suggestFailed logs a failed AI suggestion with its code only: the
// audit entry ai.call holds the details.
func (h *Handler) suggestFailed(w http.ResponseWriter, r *http.Request, status int, code string) {
	h.s.log.WarnContext(r.Context(), "clubimport: AI suggestion failed", "code", code)
	writeError(w, status, code, nil)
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
