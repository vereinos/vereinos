package clubexport

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/routes"
)

// file names and content types per format.
var (
	extensions   = map[Format]string{FormatXLSX: "xlsx", FormatCSV: "csv", FormatJSON: "json", FormatVCard: "vcf", FormatICS: "ics"}
	contentTypes = map[Format]string{
		FormatXLSX:  "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet",
		FormatCSV:   "text/csv; charset=utf-8",
		FormatJSON:  "application/json; charset=utf-8",
		FormatVCard: "text/vcard; charset=utf-8",
		FormatICS:   "text/calendar; charset=utf-8",
	}
)

// Handler serves the API under Prefix. A download and its check need every
// right of their kind and a freshly confirmed session (403
// reauth_required); the list of kinds a session; the wizard state every
// right of at least one kind with rights (wizardKinds). The kinds of
// modules are under Prefix/<module>.<kind>.
// No answer is cached.
type Handler struct {
	s     *Service
	id    access.Identifier
	authz access.Authorizer
	mux   *routes.Mux
	// writeStep and writeMax are ModuleWriteStep and ModuleWriteMax.
	writeStep, writeMax time.Duration
}

// The write deadline of the download of a module kind: each page the
// module delivers moves it to ModuleWriteStep from then, but never past
// ModuleWriteMax from the start. The server's WriteTimeout alone would end
// a large export after its 30 seconds.
const (
	ModuleWriteStep = 30 * time.Second
	ModuleWriteMax  = 10 * time.Minute
)

// NewHandler builds the API on s, which needs a calendar source.
func NewHandler(s *Service, id access.Identifier, authz access.Authorizer) (*Handler, error) {
	if s == nil || id == nil || authz == nil {
		return nil, errors.New("clubexport: service, identifier and authorizer are required")
	}
	if s.calendar == nil {
		return nil, errors.New("clubexport: the service has no calendar source")
	}
	h := &Handler{s: s, id: id, authz: authz, mux: routes.NewMux(), writeStep: ModuleWriteStep, writeMax: ModuleWriteMax}
	for _, k := range Kinds {
		if !s.offered(k) {
			continue
		}
		h.mux.HandleFunc("GET "+Prefix+"/"+k.Path, h.fresh(k, h.download))
		h.mux.HandleFunc("GET "+Prefix+"/"+k.Path+"/check", h.fresh(k, h.check))
	}
	// The fixed paths above are more specific, so {key} only gets the rest.
	h.mux.HandleFunc("GET "+Prefix+"/{key}", h.module(h.download))
	h.mux.HandleFunc("GET "+Prefix+"/{key}/check", h.module(h.check))
	h.mux.HandleFunc("GET "+Prefix+"/kinds", h.kinds)
	h.mux.HandleFunc("GET "+Prefix+"/wizard", h.wizardAccess(h.wizard))
	h.mux.HandleFunc("PUT "+Prefix+"/wizard", h.wizardAccess(h.saveWizard))
	h.mux.HandleFunc("DELETE "+Prefix+"/wizard", h.wizardAccess(h.deleteWizard))
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type action func(w http.ResponseWriter, r *http.Request, p access.Principal)

type kindAction func(w http.ResponseWriter, r *http.Request, k Kind, p access.Principal)

// fresh runs next for a principal with every right of k in a freshly
// confirmed session; a kind without rights only identifies.
func (h *Handler) fresh(k Kind, next kindAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.allowed(r, k)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		if !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required", nil)
			return
		}
		next(w, r, k, p)
	}
}

// module runs fresh(k, next) for the module kind k named by the path; an
// unknown kind, or one whose module is gone, is 404 not_found.
func (h *Handler) module(next kindAction) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if _, err := h.id.Identify(r); err != nil {
			h.fail(w, r, err)
			return
		}
		key := r.PathValue("key")
		if !isModuleKey(key) {
			writeError(w, http.StatusNotFound, "not_found", nil)
			return
		}
		resolve, err := h.s.resolver(r.Context())
		if err != nil {
			h.fail(w, r, err)
			return
		}
		k, ok := resolve(key)
		if !ok {
			writeError(w, http.StatusNotFound, "not_found", nil)
			return
		}
		h.fresh(k, next)(w, r)
	}
}

// allowed returns the principal of r if it holds every right of k;
// otherwise the error names all the missing ones.
func (h *Handler) allowed(r *http.Request, k Kind) (access.Principal, error) {
	if len(k.Rights) == 0 {
		return h.id.Identify(r)
	}
	return access.AuthorizeAll(h.authz, r, k.Rights...)
}

// columnsAllowed returns the columns of k the principal of r may choose:
// those without ColumnRights and those whose rights it holds, without the
// disabled ones.
func (h *Handler) columnsAllowed(r *http.Request, k Kind) ([]string, error) {
	off, err := h.s.disabled(r.Context(), k)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(k.Columns))
	for _, c := range k.Columns {
		if slices.Contains(off, c) {
			continue
		}
		if rights := k.ColumnRights[c]; len(rights) > 0 {
			if _, err := access.AuthorizeAll(h.authz, r, rights...); errors.Is(err, access.ErrForbidden) {
				continue
			} else if err != nil {
				return nil, err
			}
		}
		out = append(out, c)
	}
	return out, nil
}

// parse is ParseRequest for the principal of r: a chosen column whose
// ColumnRights it lacks is 403, naming every missing right; one of a field
// that is turned off is CodeDisabled.
func (h *Handler) parse(r *http.Request, k Kind) (Request, error) {
	req, err := ParseRequest(k, r.URL.RawQuery)
	if err != nil {
		return Request{}, err
	}
	var need []access.Right
	for _, c := range req.Columns {
		for _, right := range k.ColumnRights[c] {
			if !slices.Contains(need, right) {
				need = append(need, right)
			}
		}
	}
	if len(need) > 0 {
		if _, err := access.AuthorizeAll(h.authz, r, need...); err != nil {
			return Request{}, err
		}
	}
	off, err := h.s.disabled(r.Context(), k)
	if err != nil {
		return Request{}, err
	}
	if slices.ContainsFunc(req.Columns, func(c string) bool { return slices.Contains(off, c) }) {
		return Request{}, &ValidationError{Fields: map[string]string{"columns": CodeDisabled}}
	}
	return req, nil
}

// kindJSON is a kind as GET Prefix/kinds lists it.
type kindJSON struct {
	Key         string   `json:"key"`
	Path        string   `json:"path"`
	Columns     []string `json:"columns"`
	Preselected []string `json:"preselected"`
	Formats     []Format `json:"formats"`
	Status      bool     `json:"status"`
	Lang        bool     `json:"lang"`
}

// moduleKindJSON is a module kind: with its module and its name, the
// names of the kind and of its columns from the manifest, and the columns
// with personal data.
type moduleKindJSON struct {
	kindJSON
	Module      string                       `json:"module"`
	ModuleName  map[string]string            `json:"module_name"`
	Name        map[string]string            `json:"name"`
	ColumnNames map[string]map[string]string `json:"column_names"`
	Personal    []string                     `json:"personal"`
}

// allowedKinds returns the principal of r and the kinds it may download:
// those of the core in the order of Kinds, then those of the active
// modules (Service.moduleKinds); a module kind without upstream does not
// count. wizard tells whether one of them has rights, which opens the
// wizard: the club events alone, which need no right, do not.
func (h *Handler) allowedKinds(r *http.Request) (p access.Principal, kinds []Kind, wizard bool, err error) {
	if p, err = h.id.Identify(r); err != nil {
		return access.Principal{}, nil, false, err
	}
	mods, err := h.s.moduleKinds(r.Context())
	if err != nil {
		return access.Principal{}, nil, false, err
	}
	for _, k := range append(slices.Clone(Kinds), mods...) {
		if k.Module != "" && k.upstream == "" || !h.s.offered(k) {
			continue
		}
		if _, err := h.allowed(r, k); err != nil {
			if errors.Is(err, access.ErrForbidden) {
				continue
			}
			return access.Principal{}, nil, false, err
		}
		kinds = append(kinds, k)
		wizard = wizard || len(k.Rights) > 0
	}
	return p, kinds, wizard, nil
}

// kinds lists the kinds the account may download (allowedKinds) and
// whether it may open the wizard. It needs no fresh session: it holds no
// data.
func (h *Handler) kinds(w http.ResponseWriter, r *http.Request) {
	_, kinds, wizard, err := h.allowedKinds(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := []any{}
	for _, k := range kinds {
		cols, err := h.columnsAllowed(r, k)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		kj := kindJSON{Key: k.Key, Path: k.Path, Columns: cols, Preselected: k.Preselected, Formats: k.Formats, Status: k.Status, Lang: k.Lang}
		if k.Module == "" {
			out = append(out, kj)
			continue
		}
		mk := moduleKindJSON{kindJSON: kj, Module: k.Module, ModuleName: k.moduleName, Name: k.export.Name, ColumnNames: map[string]map[string]string{}, Personal: []string{}}
		if mk.ModuleName == nil {
			mk.ModuleName = map[string]string{}
		}
		for _, c := range k.export.Columns {
			mk.ColumnNames[c.Key] = c.Name
			if c.Personal {
				mk.Personal = append(mk.Personal, c.Key)
			}
		}
		out = append(out, mk)
	}
	writeJSON(w, http.StatusOK, map[string]any{"kinds": out, "wizard": wizard})
}

// wizardAccess runs next for a principal that may open the wizard
// (allowedKinds): every right of a kind of the core with rights or of a
// kind of an active module, so also an account with a module right only.
func (h *Handler) wizardAccess(next action) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, _, wizard, err := h.allowedKinds(r)
		if err == nil && !wizard {
			err = access.ErrForbidden
		}
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, p)
	}
}

// check answers 204 if the download would start: the page asks first, so
// the confirmation dialog can come up before the browser downloads.
func (h *Handler) check(w http.ResponseWriter, r *http.Request, k Kind, _ access.Principal) {
	if _, err := h.parse(r, k); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// download records the export in the audit log before the first byte
// leaves: without an entry no export. The count is the number of rows at
// that moment; for a module kind the total of its first page, which
// bounds the rows that follow.
func (h *Handler) download(w http.ResponseWriter, r *http.Request, k Kind, p access.Principal) {
	req, err := h.parse(r, k)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	req.Account = p.ID
	ctx := r.Context()
	var count int
	if k.Module != "" {
		// The first page comes before the audit entry: a module that does
		// not answer gets no entry, and its total is the count.
		req.subject = h.s.subjects.Subject(k.Module, p.ID)
		req.onPage = h.extendWrite(w)
		if req.first, err = h.s.fetchPage(ctx, req, ""); err == nil {
			err = checkFirst(req.first)
		}
		if err != nil {
			h.s.log.WarnContext(ctx, "clubexport: module not available", "module", k.Module, "kind", k.export.Kind, "reason", reasonOf(err), "canceled", ctx.Err() != nil)
			writeError(w, http.StatusBadGateway, "module_unavailable", nil)
			return
		}
		req.onPage()
		count = req.first.Total
	} else if count, err = h.s.count(ctx, &req); err != nil {
		h.fail(w, r, err)
		return
	}
	details := map[string]string{
		"format":  string(req.Format),
		"columns": strings.Join(req.Columns, ","),
		"count":   strconv.Itoa(count),
	}
	if k.Status {
		details["status"] = string(req.Status)
	}
	if k.Module != "" {
		details["module"], details["kind"] = k.Module, k.export.Kind
	}
	if _, err := h.s.audit.Append(ctx, audit.Entry{
		Actor:   audit.Actor{Type: audit.ActorUser, ID: p.ID},
		Action:  k.Action,
		Details: details,
	}); err != nil {
		h.fail(w, r, err)
		return
	}
	now := h.s.now()
	hd := w.Header()
	hd.Set("Content-Type", contentTypes[req.Format])
	hd.Set("Content-Disposition", `attachment; filename="`+k.Path+`-`+now.Format("2006-01-02")+"."+extensions[req.Format]+`"`)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.WriteHeader(http.StatusOK)
	if _, stage, err := h.s.write(ctx, w, req, now); err != nil {
		// Not the error itself: it may name a person.
		attrs := []any{"kind", k.Key, "format", string(req.Format), "stage", stage, "canceled", ctx.Err() != nil}
		if k.Module != "" {
			attrs = append(attrs, "reason", reasonOf(err))
		}
		h.s.log.WarnContext(ctx, "clubexport: download incomplete", attrs...)
		// Breaks the connection, so the browser sees a failed download
		// instead of a list that only looks complete.
		panic(http.ErrAbortHandler)
	}
}

// extendWrite returns a func that moves the write deadline of w to
// writeStep from now, at most writeMax after extendWrite was called. A
// writer without deadlines (a test recorder) is left as it is.
func (h *Handler) extendWrite(w http.ResponseWriter) func() {
	rc := http.NewResponseController(w)
	limit := time.Now().Add(h.writeMax)
	return func() {
		d := time.Now().Add(h.writeStep)
		if d.After(limit) {
			d = limit
		}
		_ = rc.SetWriteDeadline(d)
	}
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
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps forms of other sites out (CSRF): they cannot send JSON
		// without a preflight.
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type", nil)
		return
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxWizardState))
	dec.DisallowUnknownFields()
	var in WizardState
	err := dec.Decode(&in)
	if err == nil {
		if _, tokErr := dec.Token(); tokErr != io.EOF {
			err = errors.New("data after the JSON object")
		}
	}
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		h.fail(w, r, ErrTooLarge)
		return
	}
	if err != nil {
		// The decoder's message may quote the input, so it is not passed on.
		writeError(w, http.StatusBadRequest, "invalid_body", nil)
		return
	}
	st, err := h.s.SaveWizard(r.Context(), p.ID, in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) deleteWizard(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if err := h.s.DeleteWizard(r.Context(), p.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrTooLarge):
		writeError(w, http.StatusBadRequest, "too_large", nil)
	default:
		h.s.log.ErrorContext(r.Context(), "clubexport: request failed", "method", r.Method, "path", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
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
