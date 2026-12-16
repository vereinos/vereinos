package inbox

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the member and the board API.
const (
	Prefix      = "/api/v1/inbox"
	ConsentPath = Prefix + "/consent"
	AdminPrefix = Prefix + "/admin"
)

// Manage is the right of the board API (print list, postal, documents and
// their protocols, files, delivering documents, consents from paper forms).
const Manage = access.InboxManage

// maxBody is the size limit of a JSON request body.
const maxBody = 4 << 10

// Handler answers the member API (the own inbox, files, protocols and the
// consent) and the board API under AdminPrefix, which needs Manage. No
// answer is cached and none carries CORS headers; writes come only from
// the own origin (the Identifier checks it).
type Handler struct {
	s     *Service
	id    access.Identifier
	authz access.Authorizer
	log   *slog.Logger
	mux   *routes.Mux
}

// NewHandler builds the APIs on s.
func NewHandler(s *Service, id access.Identifier, authz access.Authorizer) (*Handler, error) {
	if s == nil || id == nil || authz == nil {
		return nil, errors.New("inbox: service, identifier and authorizer are required")
	}
	h := &Handler{s: s, id: id, authz: authz, log: s.log, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.list)
	h.mux.HandleFunc("GET "+Prefix+"/{id}/file", h.file)
	h.mux.HandleFunc("GET "+Prefix+"/{id}/protocol", h.protocol)
	h.mux.HandleFunc("GET "+ConsentPath, h.consent)
	h.mux.HandleFunc("PUT "+ConsentPath, h.setConsent)
	h.mux.HandleFunc("GET "+AdminPrefix+"/print-list", h.admin(h.printList))
	h.mux.HandleFunc("POST "+AdminPrefix+"/deliveries/{id}/postal", h.admin(h.postal))
	h.mux.HandleFunc("GET "+AdminPrefix+"/documents/{id}/protocol", h.admin(h.documentProtocol))
	h.mux.HandleFunc("GET "+AdminPrefix+"/documents/{id}/file", h.admin(h.documentFile))
	h.mux.HandleFunc("PUT "+AdminPrefix+"/members/{id}/consent", h.admin(h.memberConsent))
	h.mux.HandleFunc("GET "+AdminPrefix+"/members/{id}/consent", h.admin(h.memberConsentState))
	h.mux.HandleFunc("GET "+AdminPrefix+"/documents", h.admin(h.documents))
	h.mux.HandleFunc("POST "+AdminPrefix+"/documents", h.admin(h.deliver))
	h.mux.HandleFunc("POST "+AdminPrefix+"/recipients", h.admin(h.recipients))
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

type documentJSON struct {
	ID          string            `json:"id"`
	Source      string            `json:"source"`
	Kind        string            `json:"kind"`
	Title       map[string]string `json:"title"`
	Filename    string            `json:"filename"`
	Size        int64             `json:"size"`
	Way         string            `json:"way"`
	DeliveredAt time.Time         `json:"deliveredAt"`
	HintAt      *time.Time        `json:"hintAt,omitempty"`
	OpenedAt    *time.Time        `json:"openedAt,omitempty"`
}

func toDocumentJSON(d Document) documentJSON {
	return documentJSON{ID: d.ID, Source: d.Source, Kind: d.Kind, Title: d.Title, Filename: cleanFilename(d.Filename), Size: d.Size,
		Way: d.Way, DeliveredAt: d.DeliveredAt, HintAt: d.HintAt, OpenedAt: d.OpenedAt}
}

func (h *Handler) list(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	docs, err := h.s.List(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items    []documentJSON `json:"items"`
		Unopened int            `json:"unopened"`
	}{Items: make([]documentJSON, 0, len(docs))}
	for _, d := range docs {
		out.Items = append(out.Items, toDocumentJSON(d))
		if d.OpenedAt == nil {
			out.Unopened++
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// file sends the own PDF. Only a 200 whose bytes all went out counts as
// opened, and only the first.
func (h *Handler) file(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	f, d, err := h.s.OpenOwn(r.Context(), p.ID, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer f.Close()
	if n, err := sendPDF(w, f, d.Filename, d.Size); err != nil || n != d.Size {
		h.log.WarnContext(r.Context(), "inbox: download incomplete", "err", err)
		return
	}
	// net/http swallows the body of a HEAD: nothing went out.
	if r.Method != http.MethodGet {
		return
	}
	// Recorded even if the client went away right after the last byte.
	if err := h.s.MarkOpened(context.WithoutCancel(r.Context()), d); err != nil {
		h.log.ErrorContext(r.Context(), "inbox: recording opened failed", "err", err)
	}
}

// sendPDF writes the headers of a download and the file. The PDF can
// never run as a page of the core: attachment, nosniff and a sandbox.
func sendPDF(w http.ResponseWriter, f io.Reader, filename string, size int64) (int64, error) {
	hd := w.Header()
	hd.Set("Content-Type", "application/pdf")
	hd.Set("Content-Length", strconv.FormatInt(size, 10))
	hd.Set("Content-Disposition", contentDisposition(filename))
	hd.Set("X-Content-Type-Options", "nosniff")
	hd.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	hd.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	return io.Copy(w, f)
}

// cleanFilename keeps letters, digits, dashes, space, dot, underscore and
// parentheses, drops leading dots and ends in .pdf.
func cleanFilename(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.Is(unicode.Pd, r) || strings.ContainsRune(" ._()", r):
			b.WriteRune(r)
		default:
			b.WriteRune('_')
		}
	}
	out := strings.TrimLeft(strings.TrimSpace(b.String()), ".")
	if !strings.HasSuffix(strings.ToLower(out), ".pdf") {
		out += ".pdf"
	}
	if out == ".pdf" {
		out = "dokument.pdf"
	}
	return out
}

// contentDisposition: an ASCII name for old clients and the UTF-8 name
// (RFC 6266, RFC 5987).
func contentDisposition(name string) string {
	clean := cleanFilename(name)
	var ascii strings.Builder
	for _, r := range clean {
		if r < 0x80 {
			ascii.WriteRune(r)
		} else {
			ascii.WriteRune('_')
		}
	}
	return `attachment; filename="` + ascii.String() + `"; filename*=UTF-8''` + url.PathEscape(clean)
}

type stepJSON struct {
	Event  string    `json:"event"`
	At     time.Time `json:"at"`
	Reason string    `json:"reason,omitempty"`
}

func toSteps(steps []Step) []stepJSON {
	out := make([]stepJSON, 0, len(steps))
	for _, st := range steps {
		out = append(out, stepJSON{Event: st.Event, At: st.At, Reason: st.Details["reason"]})
	}
	return out
}

func (h *Handler) protocol(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	d, steps, err := h.s.Protocol(r.Context(), p.ID, r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Document documentJSON `json:"document"`
		Events   []stepJSON   `json:"events"`
	}{toDocumentJSON(d), toSteps(steps)})
}

type consentJSON struct {
	Member bool       `json:"member"`
	Given  bool       `json:"given"`
	Since  *time.Time `json:"since,omitempty"`
	By     string     `json:"by,omitempty"`
	Prompt string     `json:"prompt"`
}

func toConsentJSON(c Consent) consentJSON {
	out := consentJSON{Member: c.Member, Given: c.Given, Prompt: c.Prompt}
	if c.Given {
		t := c.Since
		out.Since, out.By = &t, c.By
	}
	return out
}

func (h *Handler) consent(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	c, err := h.s.ConsentState(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toConsentJSON(c))
}

// setConsent answers PUT ConsentPath with exactly one of {"given": bool}
// or {"prompt": "open"|"later"|"dismissed"}.
func (h *Handler) setConsent(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var body struct {
		Given  *bool   `json:"given"`
		Prompt *string `json:"prompt"`
	}
	if status, code := decodeJSON(w, r, &body); status != 0 {
		writeError(w, status, code, nil)
		return
	}
	var c Consent
	switch {
	case (body.Given == nil) == (body.Prompt == nil):
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"given": "invalid"})
		return
	case body.Given != nil:
		c, err = h.s.SetConsent(r.Context(), p.ID, *body.Given)
	default:
		c, err = h.s.SetPrompt(r.Context(), p.ID, *body.Prompt)
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toConsentJSON(c))
}

// admin runs next only for a principal with Manage.
func (h *Handler) admin(next func(http.ResponseWriter, *http.Request, access.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.authz.Authorize(r, Manage)
		if err != nil {
			h.fail(w, r, err)
			return
		}
		next(w, r, p)
	}
}

func actor(p access.Principal) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: p.ID} }

type adminDeliveryJSON struct {
	ID          string            `json:"id"`
	DocumentID  string            `json:"documentId"`
	MemberID    string            `json:"memberId"`
	GivenName   string            `json:"givenName,omitempty"`
	FamilyName  string            `json:"familyName,omitempty"`
	Title       map[string]string `json:"title"`
	Filename    string            `json:"filename"`
	Way         string            `json:"way"`
	Reason      string            `json:"reason,omitempty"`
	DeliveredAt time.Time         `json:"deliveredAt"`
	HintAt      *time.Time        `json:"hintAt,omitempty"`
	OpenedAt    *time.Time        `json:"openedAt,omitempty"`
	ListedAt    *time.Time        `json:"listedAt,omitempty"`
	PostalAt    *time.Time        `json:"postalAt,omitempty"`
}

func toAdminJSON(d Document, given, family string) adminDeliveryJSON {
	return adminDeliveryJSON{ID: d.ID, DocumentID: d.DocumentID, MemberID: d.MemberID, GivenName: given, FamilyName: family,
		Title: d.Title, Filename: cleanFilename(d.Filename), Way: d.Way, Reason: d.Reason, DeliveredAt: d.DeliveredAt,
		HintAt: d.HintAt, OpenedAt: d.OpenedAt, ListedAt: d.ListedAt, PostalAt: d.PostalAt}
}

func (h *Handler) printList(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	items, err := h.s.PrintList(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := struct {
		Items []adminDeliveryJSON `json:"items"`
	}{Items: make([]adminDeliveryJSON, 0, len(items))}
	for _, it := range items {
		j := toAdminJSON(it.Document, it.GivenName, it.FamilyName)
		j.Reason = it.Why
		out.Items = append(out.Items, j)
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) postal(w http.ResponseWriter, r *http.Request, p access.Principal) {
	d, err := h.s.Postal(r.Context(), actor(p), r.PathValue("id"))
	if errors.Is(err, ErrNotListed) {
		writeError(w, http.StatusConflict, "not_listed", nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toAdminJSON(d, "", ""))
}

func (h *Handler) documentProtocol(w http.ResponseWriter, r *http.Request, _ access.Principal) {
	in, recipients, err := h.s.DocumentProtocol(r.Context(), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	type infoJSON struct {
		ID             string            `json:"id"`
		Source         string            `json:"source"`
		Kind           string            `json:"kind"`
		Title          map[string]string `json:"title"`
		Filename       string            `json:"filename"`
		Size           int64             `json:"size"`
		SHA256         string            `json:"sha256"`
		PrintAfterDays int               `json:"printAfterDays"`
		CreatedAt      time.Time         `json:"createdAt"`
		RetainUntil    string            `json:"retainUntil"`
	}
	out := struct {
		Document   infoJSON            `json:"document"`
		Deliveries []adminDeliveryJSON `json:"deliveries"`
	}{
		Document: infoJSON{ID: in.ID, Source: in.Source, Kind: in.Kind, Title: in.Title, Filename: cleanFilename(in.Filename), Size: in.Size,
			SHA256: in.SHA256, PrintAfterDays: in.PrintAfter, CreatedAt: in.CreatedAt, RetainUntil: in.RetainUntil},
		Deliveries: make([]adminDeliveryJSON, 0, len(recipients)),
	}
	for _, rc := range recipients {
		out.Deliveries = append(out.Deliveries, toAdminJSON(rc.Document, rc.GivenName, rc.FamilyName))
	}
	writeJSON(w, http.StatusOK, out)
}

func (h *Handler) documentFile(w http.ResponseWriter, r *http.Request, p access.Principal) {
	f, in, err := h.s.OpenForBoard(r.Context(), actor(p), r.PathValue("id"))
	if err != nil {
		h.fail(w, r, err)
		return
	}
	defer f.Close()
	if _, err := sendPDF(w, f, in.Filename, in.Size); err != nil {
		h.log.WarnContext(r.Context(), "inbox: download incomplete", "err", err)
	}
}

func (h *Handler) memberConsent(w http.ResponseWriter, r *http.Request, p access.Principal) {
	var body struct {
		Given *bool `json:"given"`
	}
	if status, code := decodeJSON(w, r, &body); status != 0 {
		writeError(w, status, code, nil)
		return
	}
	if body.Given == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"given": "required"})
		return
	}
	c, err := h.s.SetMemberConsent(r.Context(), actor(p), r.PathValue("id"), *body.Given)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeMemberConsent(w, c)
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", nil)
	case errors.Is(err, ErrNoMember):
		writeError(w, http.StatusConflict, "no_member", nil)
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrFileCorrupt):
		// Logged by the service with the document; nothing about the caller.
		writeError(w, http.StatusInternalServerError, "internal", nil)
	default:
		h.log.ErrorContext(r.Context(), "inbox: request failed", "method", r.Method, "path", r.Pattern, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decodeJSON reads one JSON value of at most maxBody bytes without unknown
// fields into v. It returns 0 on success, else the status and error code:
// 415 for another Content-Type, 413 "too_large", 400 "invalid_body".
func decodeJSON(w http.ResponseWriter, r *http.Request, v any) (int, string) {
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "application/json" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type"
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			return http.StatusRequestEntityTooLarge, "too_large"
		}
		return http.StatusBadRequest, "invalid_body"
	}
	return decodeBytes(data, v)
}

func decodeBytes(data []byte, v any) (int, string) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return http.StatusBadRequest, "invalid_body"
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return http.StatusBadRequest, "invalid_body"
	}
	return 0, ""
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
