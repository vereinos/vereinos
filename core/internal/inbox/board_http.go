package inbox

import (
	"errors"
	"io"
	"mime"
	"net/http"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
)

// Kinds and retention years the board may choose in the web UI.
var (
	boardKinds       = []string{"invitation", "notice", "confirmation", "other"}
	boardRetainYears = []int{3, 6, 10}
)

// boardTo is the recipient of a board delivery: {"members": "active"} or
// {"member": "<id>"}.
type boardTo struct {
	Members *string `json:"members"`
	Member  *string `json:"member"`
}

// apply sets the recipients of in, or returns the reason to of a field.
func (to *boardTo) apply(in *Input) string {
	switch {
	case to == nil:
		return "required"
	case (to.Members == nil) == (to.Member == nil):
		return "invalid"
	case to.Members != nil && *to.Members != "active":
		return "invalid"
	case to.Members != nil:
		in.AllActive = true
	case *to.Member == "":
		return "invalid"
	default:
		in.Members = []string{*to.Member}
	}
	return ""
}

// recipients answers POST AdminPrefix/recipients with the counts only:
// {"digital", "noAccount", "noConsent"}.
func (h *Handler) recipients(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	var to boardTo
	if status, code := decodeJSON(w, r, &to); status != 0 {
		writeError(w, status, code, nil)
		return
	}
	var in Input
	if reason := to.apply(&in); reason != "" {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"to": reason})
		return
	}
	p, err := h.s.Preview(r.Context(), in)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Digital   int `json:"digital"`
		NoAccount int `json:"noAccount"`
		NoConsent int `json:"noConsent"`
	}{p.Digital, p.NoAccount, p.NoConsent})
}

type summaryJSON struct {
	ID         string            `json:"id"`
	Source     string            `json:"source"`
	Kind       string            `json:"kind"`
	Title      map[string]string `json:"title"`
	CreatedAt  time.Time         `json:"createdAt"`
	Recipients int               `json:"recipients"`
	Digital    int               `json:"digital"`
	Print      int               `json:"print"`
	Opened     int               `json:"opened"`
	PostalOpen int               `json:"postalOpen"`
}

func (h *Handler) documents(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	docs, err := h.s.Documents(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items []summaryJSON `json:"items"`
	}{Items: make([]summaryJSON, 0, len(docs))}
	for _, d := range docs {
		out.Items = append(out.Items, summaryJSON{ID: d.ID, Source: d.Source, Kind: d.Kind, Title: d.Title, CreatedAt: d.CreatedAt,
			Recipients: d.Recipients, Digital: d.Digital, Print: d.Print, Opened: d.Opened, PostalOpen: d.PostalOpen})
	}
	writeJSON(w, http.StatusOK, out)
}

// boardMeta is the part meta of a board delivery.
type boardMeta struct {
	To             *boardTo          `json:"to"`
	Kind           string            `json:"kind"`
	Title          map[string]string `json:"title"`
	Filename       string            `json:"filename"`
	Key            string            `json:"key"`
	RetainYears    *int              `json:"retain_years"`
	PrintAfterDays *int              `json:"print_after_days"`
}

// deliver answers POST AdminPrefix/documents: multipart with meta, then
// file, under the limits of the module API. Delivering reaches many people
// with legal effect, so it needs a freshly confirmed session.
func (h *Handler) deliver(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required", nil)
		return
	}
	status, code, fields, id := h.deliverBoard(w, r, p)
	if status != http.StatusCreated {
		if status != http.StatusInternalServerError {
			h.log.WarnContext(r.Context(), "inbox: board document refused", "reason", code, "fields", len(fields))
		}
		writeError(w, status, code, fields)
		return
	}
	digital, printed, err := h.s.Counts(r.Context(), id)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, struct {
		ID      string `json:"id"`
		Digital int    `json:"digital"`
		Print   int    `json:"print"`
	}{id, digital, printed})
}

// deliverBoard reads and delivers; it returns 201 and the document ID, or
// the status, error code and fields.
func (h *Handler) deliverBoard(w http.ResponseWriter, r *http.Request, p access.Principal) (int, string, map[string]string, string) {
	ctx := r.Context()
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type", nil, ""
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxUpload)
	mr, err := r.MultipartReader()
	if err != nil {
		return http.StatusBadRequest, "invalid_body", nil, ""
	}
	part, err := mr.NextPart()
	if err != nil || part.FormName() != "meta" {
		return http.StatusBadRequest, "invalid_body", map[string]string{"meta": "required"}, ""
	}
	data, err := io.ReadAll(io.LimitReader(part, maxMeta+1))
	if err != nil {
		return tooLargeOr(err, http.StatusBadRequest, "invalid_body")
	}
	if len(data) > maxMeta {
		return http.StatusRequestEntityTooLarge, "too_large", nil, ""
	}
	var meta boardMeta
	if status, code := decodeBytes(data, &meta); status != 0 {
		return status, code, nil, ""
	}
	by := actor(p)
	in := Input{Source: BoardSource, Kind: meta.Kind, Title: meta.Title, Filename: meta.Filename, Key: meta.Key,
		PrintAfterDays: meta.PrintAfterDays, Actor: &by}
	fields := map[string]string{}
	if reason := meta.To.apply(&in); reason != "" {
		fields["to"] = reason
	}
	if meta.Kind != "" && !slices.Contains(boardKinds, meta.Kind) {
		fields["kind"] = "invalid"
	}
	if meta.RetainYears != nil {
		in.RetainYears = *meta.RetainYears
		if !slices.Contains(boardRetainYears, in.RetainYears) {
			fields["retain_years"] = "invalid"
		}
	}
	for k, v := range check(&in) {
		if _, ok := fields[k]; !ok {
			fields[k] = v
		}
	}
	if len(fields) > 0 {
		return http.StatusBadRequest, "invalid", fields, ""
	}
	// A document that reaches nobody proves nothing; the UI offers no
	// sending then either.
	pv, err := h.s.Preview(ctx, in)
	if err != nil {
		h.log.ErrorContext(ctx, "inbox: board preview failed", "err", err)
		return http.StatusInternalServerError, "internal", nil, ""
	}
	if pv.Digital+pv.NoAccount+pv.NoConsent == 0 {
		return http.StatusConflict, "no_recipients", nil, ""
	}
	part, err = mr.NextPart()
	if err != nil || part.FormName() != "file" {
		return tooLargeOr(err, http.StatusBadRequest, "invalid_body")
	}
	id, err := h.s.Deliver(ctx, in, part)
	if err == nil {
		return http.StatusCreated, "", nil, id
	}
	if status, code, fields := deliverError(err); status != 0 {
		return status, code, fields, ""
	}
	h.log.ErrorContext(ctx, "inbox: board delivery failed", "err", err)
	return http.StatusInternalServerError, "internal", nil, ""
}

// deliverError maps the errors of Deliver to the status and code of the
// module API; 0 for an unexpected error.
func deliverError(err error) (int, string, map[string]string) {
	var verr *ValidationError
	switch {
	case errors.Is(err, ErrNotPDF):
		return http.StatusBadRequest, "not_pdf", nil
	case errors.Is(err, ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "too_large", nil
	case errors.Is(err, ErrQuota):
		return http.StatusInsufficientStorage, "quota_exceeded", nil
	case errors.Is(err, ErrKeyConflict):
		return http.StatusConflict, "key_conflict", nil
	case errors.As(err, &verr):
		return http.StatusBadRequest, "invalid", verr.Fields
	}
	s, c, f, _ := tooLargeOr(err, 0, "")
	return s, c, f
}

// memberConsentState answers GET AdminPrefix/members/{id}/consent.
func (h *Handler) memberConsentState(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	c, err := h.s.MemberConsentState(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeMemberConsent(w, c)
}

func writeMemberConsent(w http.ResponseWriter, c MemberConsent) {
	out := struct {
		Given bool       `json:"given"`
		Since *time.Time `json:"since,omitempty"`
		By    string     `json:"by,omitempty"`
	}{Given: c.Given}
	if c.Given {
		t := c.Since
		out.Since, out.By = &t, c.By
	}
	writeJSON(w, http.StatusOK, out)
}
