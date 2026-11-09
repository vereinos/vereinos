package clubexport

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
)

// file names and content types per format.
var (
	extensions   = map[Format]string{FormatCSV: "csv", FormatJSON: "json", FormatVCard: "vcf"}
	contentTypes = map[Format]string{FormatCSV: "text/csv; charset=utf-8", FormatJSON: "application/json; charset=utf-8", FormatVCard: "text/vcard; charset=utf-8"}
)

// Handler serves the API under Prefix. Every request needs Right; the
// download and its check also need a freshly confirmed session (403
// reauth_required). No answer is cached.
type Handler struct {
	s     *Service
	authz access.Authorizer
	mux   *http.ServeMux
}

// NewHandler builds the API on s.
func NewHandler(s *Service, authz access.Authorizer) (*Handler, error) {
	if s == nil || authz == nil {
		return nil, errors.New("clubexport: service and authorizer are required")
	}
	h := &Handler{s: s, authz: authz, mux: http.NewServeMux()}
	h.mux.HandleFunc("GET "+Prefix+"/members", h.authorized(true, h.download))
	h.mux.HandleFunc("GET "+Prefix+"/members/check", h.authorized(true, h.check))
	h.mux.HandleFunc("GET "+Prefix+"/wizard", h.authorized(false, h.wizard))
	h.mux.HandleFunc("PUT "+Prefix+"/wizard", h.authorized(false, h.saveWizard))
	h.mux.HandleFunc("DELETE "+Prefix+"/wizard", h.authorized(false, h.deleteWizard))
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

// check answers 204 if the download would start: the page asks first, so
// the confirmation dialog can come up before the browser downloads.
func (h *Handler) check(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	if _, err := ParseRequest(r.URL.RawQuery); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// download records the export in the audit log before the first byte
// leaves: without an entry no export. The count is the number of members
// at that moment.
func (h *Handler) download(w http.ResponseWriter, r *http.Request, p access.Principal) {
	req, err := ParseRequest(r.URL.RawQuery)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	ctx := r.Context()
	count, err := h.s.members.Count(ctx, req.Status)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if _, err := h.s.audit.Append(ctx, audit.Entry{
		Actor:  audit.Actor{Type: audit.ActorUser, ID: p.ID},
		Action: ActionMembers,
		Details: map[string]string{
			"format":  string(req.Format),
			"columns": strings.Join(req.Columns, ","),
			"status":  string(req.Status),
			"count":   strconv.Itoa(count),
		},
	}); err != nil {
		h.fail(w, r, err)
		return
	}
	now := h.s.now()
	hd := w.Header()
	hd.Set("Content-Type", contentTypes[req.Format])
	hd.Set("Content-Disposition", `attachment; filename="members-`+now.Format("2006-01-02")+"."+extensions[req.Format]+`"`)
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	w.WriteHeader(http.StatusOK)
	if _, stage, err := h.s.writeMembers(ctx, w, req, now); err != nil {
		// Not the error itself: it may name a member.
		h.s.log.WarnContext(ctx, "clubexport: download incomplete", "format", string(req.Format), "stage", stage, "canceled", ctx.Err() != nil)
		// Breaks the connection, so the browser sees a failed download
		// instead of a list that only looks complete.
		panic(http.ErrAbortHandler)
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
		writeError(w, http.StatusForbidden, "forbidden", nil)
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
