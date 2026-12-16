package push

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Paths of the session API.
const (
	Prefix      = "/api/v1/notifications/push"
	KeyPath     = Prefix + "/key"
	DevicesPath = Prefix + "/devices"
)

// maxBody is the size limit of a request body.
const maxBody = 8 << 10

// Handler answers the session API: the public VAPID key and the own
// devices. Every request needs a session; writes come only from the own
// origin (the Identifier checks it). No answer is cached, none carries
// CORS headers, and none ever shows an endpoint.
type Handler struct {
	s   *Service
	id  access.Identifier
	log *slog.Logger
	mux *routes.Mux
}

// NewHandler builds the session API on s.
func NewHandler(s *Service, id access.Identifier) (*Handler, error) {
	if s == nil || id == nil {
		return nil, errors.New("push: service and identifier are required")
	}
	h := &Handler{s: s, id: id, log: s.log, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+KeyPath, h.key)
	h.mux.HandleFunc("GET "+DevicesPath, h.devices)
	h.mux.HandleFunc("POST "+DevicesPath, h.subscribe)
	h.mux.HandleFunc("DELETE "+DevicesPath, h.unsubscribeAll)
	h.mux.HandleFunc("PUT "+DevicesPath+"/{id}", h.confirm)
	h.mux.HandleFunc("DELETE "+DevicesPath+"/{id}", h.unsubscribe)
	return h, nil
}

func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

func (h *Handler) key(w http.ResponseWriter, r *http.Request) {
	if _, err := h.id.Identify(r); err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"key": h.s.PublicKey()})
}

type deviceJSON struct {
	ID             string     `json:"id"`
	Label          string     `json:"label"`
	CreatedAt      time.Time  `json:"createdAt"`
	LastSuccessAt  *time.Time `json:"lastSuccessAt,omitempty"`
	ConsentAt      time.Time  `json:"consentAt"`
	ConsentCurrent bool       `json:"consentCurrent"`
}

func (h *Handler) devices(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	list, err := h.s.Devices(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	out := make([]deviceJSON, 0, len(list))
	for _, d := range list {
		out = append(out, deviceJSON(d))
	}
	writeJSON(w, http.StatusOK, map[string]any{"devices": out})
}

// subscribeRequest is the body of POST DevicesPath and PUT
// DevicesPath/{id}, the fields of PushSubscription.toJSON() the core needs
// plus language and name. Replaces (POST only) is the endpoint of the
// subscription the browser renewed: then the device with it is updated and
// none is created. ConsentVersion is the version of the dialog the person
// consented to; only POST without Replaces needs it.
type subscribeRequest struct {
	Endpoint string `json:"endpoint"`
	Keys     struct {
		P256dh string `json:"p256dh"`
		Auth   string `json:"auth"`
	} `json:"keys"`
	Lang           string `json:"lang"`
	Label          string `json:"label"`
	Replaces       string `json:"replaces"`
	ConsentVersion int    `json:"consentVersion"`
}

// decodeKey reads base64url with or without padding.
func decodeKey(s string) []byte {
	b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
	if err != nil {
		return nil
	}
	return b
}

func (h *Handler) subscribe(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var body subscribeRequest
	if status, code := decodeJSON(w, r, &body); status != 0 {
		writeError(w, status, code, nil)
		return
	}
	var id string
	if body.Replaces != "" {
		id, err = h.s.Renew(r.Context(), p.ID, body.Replaces, body.subscription())
	} else {
		id, err = h.s.Subscribe(r.Context(), p.ID, body.subscription())
	}
	if h.writeErr(w, r, err) {
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"id": id})
}

func (b *subscribeRequest) subscription() Subscription {
	return Subscription{Endpoint: b.Endpoint, P256dh: decodeKey(b.Keys.P256dh), Auth: decodeKey(b.Keys.Auth), Lang: b.Lang, Label: b.Label,
		ConsentVersion: b.ConsentVersion}
}

// confirm answers PUT DevicesPath/{id}: the app reports its device again
// at the start. 404 if the account does not have it (any more), 409
// "consent_outdated" if it consented to an older dialog.
func (h *Handler) confirm(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	var body subscribeRequest
	if status, code := decodeJSON(w, r, &body); status != 0 {
		writeError(w, status, code, nil)
		return
	}
	if body.Replaces != "" {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"replaces": "invalid"})
		return
	}
	if h.writeErr(w, r, h.s.Confirm(r.Context(), p.ID, r.PathValue("id"), body.subscription())) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// unsubscribeAll answers DELETE DevicesPath: every device of the account
// goes, as when signing out everywhere.
func (h *Handler) unsubscribeAll(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if _, err := h.s.UnsubscribeAll(r.Context(), p.ID); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// writeErr answers err of Subscribe, Renew or Confirm and reports whether
// it did.
func (h *Handler) writeErr(w http.ResponseWriter, r *http.Request, err error) bool {
	if err == nil {
		return false
	}
	if verr := (*ValidationError)(nil); errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	} else if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
	} else if errors.Is(err, ErrConsentOutdated) {
		writeError(w, http.StatusConflict, "consent_outdated", nil)
	} else {
		h.fail(w, r, err)
	}
	return true
}

func (h *Handler) unsubscribe(w http.ResponseWriter, r *http.Request) {
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	err = h.s.Unsubscribe(r.Context(), p.ID, r.PathValue("id"))
	if errors.Is(err, ErrNotFound) {
		writeError(w, http.StatusNotFound, "not_found", nil)
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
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

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrUnauthenticated) {
		writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		return
	}
	h.log.ErrorContext(r.Context(), "push: request failed", "method", r.Method, "path", r.Pattern, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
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
