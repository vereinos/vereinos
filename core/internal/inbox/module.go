package inbox

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/pace"
)

// Paths of the module API (sdk/inbox.md).
const (
	ModulePrefix  = "/api/v1/module/inbox"
	DocumentsPath = ModulePrefix + "/documents"
)

// maxMeta is the size limit of the part meta.
const maxMeta = 8 << 10

// maxUpload bounds the whole request: the file, meta and the multipart
// framing.
const maxUpload = MaxFileSize + maxMeta + 16<<10

// Clients authenticates modules with the secret of their OIDC client and
// computes their pairwise subjects (oidc.Provider).
type Clients interface {
	// VerifyClient returns oidc.ErrInvalidClient (possibly wrapped) for an
	// unknown client or a wrong secret.
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
	Subject(clientID, accountID string) string
}

// subjectPattern: base64url of an HMAC-SHA256 (oidc pairwise).
var subjectPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// ModuleHandler answers POST DocumentsPath. A module authenticates with
// HTTP Basic and the client_id and client_secret of its OIDC client,
// exactly as for notifications; cookies do not count and there is no CORS.
// It delivers only under its own ID, and the answer never says whom a
// document reached, which way, or whether a subject names anybody.
type ModuleHandler struct {
	s       *Service
	clients Clients
	log     *slog.Logger
	// floor gives every authenticated answer the same minimum duration,
	// so the time says nothing about the recipient.
	floor *pace.Floor
}

// newFloor makes the floor of a new ModuleHandler; tests replace it.
var newFloor = func(log *slog.Logger) *pace.Floor { return pace.New(pace.Module, pace.WithLogger(log)) }

// NewModuleHandler builds the module endpoint on s.
func NewModuleHandler(s *Service, clients Clients) (*ModuleHandler, error) {
	if s == nil || clients == nil {
		return nil, errors.New("inbox: service and clients are required")
	}
	return &ModuleHandler{s: s, clients: clients, log: s.log, floor: newFloor(s.log)}, nil
}

// metaRequest is the part meta (inbox-document.v1).
type metaRequest struct {
	To *struct {
		Subject *string `json:"subject"`
		Members *string `json:"members"`
	} `json:"to"`
	Kind           string            `json:"kind"`
	Title          map[string]string `json:"title"`
	Filename       string            `json:"filename"`
	Key            string            `json:"key"`
	RetainYears    *int              `json:"retain_years"`
	PrintAfterDays *int              `json:"print_after_days"`
}

func (h *ModuleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != DocumentsPath {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
		return
	}
	ctx := r.Context()
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = h.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			h.log.ErrorContext(ctx, "inbox: module: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		h.log.WarnContext(ctx, "inbox: module: invalid client", "client", clientForLog(id))
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = h.floor.Writer(ctx, w, c.ID)
	m := c.Manifest
	if m == nil || !slices.Contains(m.Permissions, manifest.InboxDeliver) {
		h.log.WarnContext(ctx, "inbox: module: document refused", "source", c.ID, "reason", "no_permission")
		writeError(w, http.StatusForbidden, "forbidden", nil)
		return
	}
	status, code, fields, docID := h.deliver(raw, r, m)
	if status != http.StatusAccepted {
		if status != http.StatusInternalServerError {
			h.log.WarnContext(ctx, "inbox: module: document refused", "source", m.ID, "reason", code, "fields", len(fields))
		}
		writeError(w, status, code, fields)
		return
	}
	writeJSON(w, http.StatusAccepted, struct {
		ID string `json:"id"`
	}{docID})
}

// deliver reads the multipart body (meta first, then file) and delivers.
// It returns the status and, unless 202, the error code and fields. raw is
// the server's own writer and only limits the body; deliver writes nothing.
func (h *ModuleHandler) deliver(raw http.ResponseWriter, r *http.Request, m *manifest.Manifest) (int, string, map[string]string, string) {
	ctx := r.Context()
	mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mt != "multipart/form-data" {
		return http.StatusUnsupportedMediaType, "unsupported_media_type", nil, ""
	}
	r.Body = http.MaxBytesReader(raw, r.Body, maxUpload)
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
	var meta metaRequest
	if status, code := decodeBytes(data, &meta); status != 0 {
		return status, code, nil, ""
	}
	in := Input{Source: m.ID, Kind: meta.Kind, Title: meta.Title, Filename: meta.Filename, Key: meta.Key, PrintAfterDays: meta.PrintAfterDays}
	fields := map[string]string{}
	if meta.RetainYears != nil {
		in.RetainYears = *meta.RetainYears
		if in.RetainYears == 0 {
			fields["retain_years"] = "invalid"
		}
	}
	var subject string
	switch to := meta.To; {
	case to == nil:
		fields["to"] = "required"
	case (to.Subject == nil) == (to.Members == nil):
		fields["to"] = "invalid"
	case to.Subject != nil && !subjectPattern.MatchString(*to.Subject):
		fields["to.subject"] = "invalid"
	case to.Subject != nil:
		subject = *to.Subject
	case *to.Members != "active":
		fields["to.members"] = "invalid"
	default:
		in.AllActive = true
	}
	for k, v := range check(&in) {
		if _, ok := fields[k]; !ok {
			fields[k] = v
		}
	}
	if len(fields) > 0 {
		return http.StatusBadRequest, "invalid", fields, ""
	}
	part, err = mr.NextPart()
	if err != nil || part.FormName() != "file" {
		return tooLargeOr(err, http.StatusBadRequest, "invalid_body")
	}
	if subject != "" {
		member, err := h.member(ctx, m.ID, subject)
		if err != nil {
			h.log.ErrorContext(ctx, "inbox: module: subject lookup failed", "source", m.ID, "err", err)
			return http.StatusInternalServerError, "internal", nil, ""
		}
		if member != "" {
			in.Members = []string{member}
		}
	}
	id, err := h.s.Deliver(ctx, in, part)
	var verr *ValidationError
	switch {
	case err == nil:
		return http.StatusAccepted, "", nil, id
	case errors.Is(err, ErrNotPDF):
		return http.StatusBadRequest, "not_pdf", nil, ""
	case errors.Is(err, ErrTooLarge):
		return http.StatusRequestEntityTooLarge, "too_large", nil, ""
	case errors.Is(err, ErrQuota):
		return http.StatusInsufficientStorage, "quota_exceeded", nil, ""
	case errors.Is(err, ErrKeyConflict):
		return http.StatusConflict, "key_conflict", nil, ""
	case errors.As(err, &verr):
		return http.StatusBadRequest, "invalid", verr.Fields, ""
	}
	if s, c, f, _ := tooLargeOr(err, 0, ""); s != 0 {
		return s, c, f, ""
	}
	h.log.ErrorContext(ctx, "inbox: module: delivery failed", "source", m.ID, "err", err)
	return http.StatusInternalServerError, "internal", nil, ""
}

// tooLargeOr maps a body over maxUpload to 413, anything else to status.
func tooLargeOr(err error, status int, code string) (int, string, map[string]string, string) {
	if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
		return http.StatusRequestEntityTooLarge, "too_large", nil, ""
	}
	return status, code, nil, ""
}

// member returns the member of the active account whose pairwise subject
// for the module is sub, or "". The subject is computed anew for every
// account: it is never stored (docs/module-anmeldung.md).
func (h *ModuleHandler) member(ctx context.Context, moduleID, sub string) (string, error) {
	rows, err := h.s.db.QueryContext(ctx, `SELECT id, member_id FROM accounts WHERE disabled_at IS NULL AND member_id IS NOT NULL ORDER BY id`)
	if err != nil {
		return "", fmt.Errorf("inbox: accounts: %w", err)
	}
	defer rows.Close()
	found := ""
	for rows.Next() {
		var id, member string
		if err := rows.Scan(&id, &member); err != nil {
			return "", fmt.Errorf("inbox: accounts: %w", err)
		}
		// Every account is compared, so the time says nothing about where
		// the subject is.
		if h.clients.Subject(moduleID, id) == sub && found == "" {
			found = member
		}
	}
	if err := rows.Err(); err != nil {
		return "", fmt.Errorf("inbox: accounts: %w", err)
	}
	return found, nil
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}
