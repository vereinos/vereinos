package modmail

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/pace"
)

// ModulePath is where modules send mail (sdk/mail.md, mail-message.v1);
// ModulePath/{id} answers its status (mail-status.v1).
const ModulePath = "/api/v1/module/mail"

// maxBody limits the body of a message.
const maxBody = 64 << 10

// Clients authenticates modules with the secret of their OIDC client
// (oidc.Provider).
type Clients interface {
	VerifyClient(ctx context.Context, id, secret string) (oidc.Client, error)
}

// Handler answers ModulePath on the back channel only. A module
// authenticates with HTTP Basic and the client_id and client_secret of
// its OIDC client and needs core.mail.send in its stored manifest.
type Handler struct {
	s       *Service
	clients Clients
	log     *slog.Logger
	// floor gives every authenticated answer the same minimum duration,
	// so the time says nothing about whether a pseudonym names a member.
	floor *pace.Floor
}

// NewHandler builds the module endpoint on s.
func NewHandler(s *Service, clients Clients) (*Handler, error) {
	if s == nil || clients == nil {
		return nil, errors.New("modmail: service and clients are required")
	}
	return &Handler{s: s, clients: clients, log: s.logger, floor: pace.New(pace.Module, pace.WithLogger(s.logger))}, nil
}

var idPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// request is the body of POST ModulePath (mail-message.v1).
type request struct {
	To *struct {
		Member string `json:"member"`
	} `json:"to"`
	Subject map[string]string `json:"subject"`
	Text    map[string]string `json:"text"`
	Key     string            `json:"key"`
	Kind    string            `json:"kind"`
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	ctx := r.Context()
	if _, ok := oidc.ModuleFrom(ctx); !ok {
		h.log.WarnContext(ctx, "modmail: refused", "reason", "not_backchannel")
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	var msgID string
	switch {
	case r.URL.Path == ModulePath:
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
	case strings.HasPrefix(r.URL.Path, ModulePath+"/"):
		msgID = strings.TrimPrefix(r.URL.Path, ModulePath+"/")
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			writeError(w, http.StatusMethodNotAllowed, "method_not_allowed", nil)
			return
		}
	default:
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	id, secret, ok := oidc.BasicCredentials(r)
	var c oidc.Client
	err := oidc.ErrInvalidClient
	if ok {
		c, err = h.clients.VerifyClient(ctx, id, secret)
	}
	if err != nil {
		if !errors.Is(err, oidc.ErrInvalidClient) {
			h.log.ErrorContext(ctx, "modmail: client check failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		h.log.WarnContext(ctx, "modmail: refused", "client", clientForLog(id), "reason", "invalid_client")
		w.Header().Set("WWW-Authenticate", `Basic realm="vereinos"`)
		writeError(w, http.StatusUnauthorized, "invalid_client", nil)
		return
	}
	// raw only limits the body: http.MaxBytesReader marks the connection
	// for closing on 413 only through the server's own writer.
	raw := w
	w = h.floor.Writer(ctx, w, c.ID)
	if c.Manifest == nil || !slices.Contains(c.Manifest.Permissions, manifest.MailSend) {
		h.log.WarnContext(ctx, "modmail: refused", "module", c.ID, "reason", "no_permission")
		access.WriteForbidden(w, access.Forbidden(access.Right(manifest.MailSend)))
		return
	}
	if msgID != "" {
		h.status(w, r, c.ID, msgID)
		return
	}
	h.send(raw, w, r, c.ID, c.Manifest)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request, module, id string) {
	if !idPattern.MatchString(id) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	st, err := h.s.StatusOf(r.Context(), module, id)
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.log.ErrorContext(r.Context(), "modmail: status failed", "module", module, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
		return
	}
	out := struct {
		Status string  `json:"status"`
		Code   *string `json:"code"`
	}{Status: st.Status}
	if st.Code != "" {
		out.Code = &st.Code
	}
	writeJSON(w, http.StatusOK, out)
}

// send queues a message of module; a kind must be one mf declares.
func (h *Handler) send(raw, w http.ResponseWriter, r *http.Request, module string, mf *manifest.Manifest) {
	ctx := r.Context()
	var body request
	if status, code := decodeJSON(raw, r, &body); status != 0 {
		h.log.WarnContext(ctx, "modmail: refused", "module", module, "reason", code)
		writeError(w, status, code, nil)
		return
	}
	m := Message{Subject: body.Subject, Text: body.Text, Key: body.Key, Kind: body.Kind}
	if body.To != nil {
		m.Member = body.To.Member
	}
	var verr *ValidationError
	err := Validate(m)
	if m.Kind != "" && manifest.KindPattern.MatchString(m.Kind) && !mf.HasMailKind(m.Kind) {
		if !errors.As(err, &verr) {
			verr = &ValidationError{Fields: map[string]string{}}
		}
		verr.Fields["kind"] = "unknown"
		err = verr
	}
	var id string
	if err == nil {
		id, err = h.s.Queue(ctx, module, m)
	}
	var rerr *RateLimitError
	switch {
	case err == nil:
		writeJSON(w, http.StatusAccepted, map[string]string{"id": id})
	case errors.As(err, &verr):
		h.log.WarnContext(ctx, "modmail: refused", "module", module, "reason", "invalid", "fields", len(verr.Fields))
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrUnknownMember):
		h.log.WarnContext(ctx, "modmail: refused", "module", module, "reason", "unknown_member")
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"to": "unknown"})
	case errors.As(err, &rerr):
		h.log.WarnContext(ctx, "modmail: refused", "module", module, "reason", "rate_limited", "limit", rerr.Limit)
		writeError(w, http.StatusTooManyRequests, "rate_limited", map[string]string{"limit": rerr.Limit})
	default:
		h.log.ErrorContext(ctx, "modmail: queue failed", "module", module, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// clientForLog returns the claimed client ID if it could be a module ID,
// so the log never carries what someone typed.
func clientForLog(id string) string {
	if manifest.ValidID(id) {
		return id
	}
	return "invalid"
}

// decodeJSON reads one JSON object of at most maxBody bytes without
// unknown fields into v. It returns 0 on success, else the status and
// error code: 415 for another Content-Type, 413 "too_large", 400
// "invalid_body".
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
