package ropa

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// ControllerPrefix is where the API of the controller's details is mounted.
const ControllerPrefix = "/api/v1/privacy/controller"

// maxControllerBody limits the body of PUT ControllerPrefix.
const maxControllerBody = 16 << 10

type controllerHandler struct {
	svc   *ControllerService
	authz access.Authorizer
	log   *slog.Logger
	mux   *routes.Mux
}

// NewControllerHandler serves GET and PUT ControllerPrefix. Both need
// Manage, checked before the body is read; no answer is cached. The
// details name persons, so they are not part of the public club API.
func NewControllerHandler(svc *ControllerService, authz access.Authorizer, log *slog.Logger) (http.Handler, error) {
	if svc == nil || authz == nil {
		return nil, errors.New("ropa: controller handler needs a service and an authorizer")
	}
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	h := &controllerHandler{svc: svc, authz: authz, log: log, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+ControllerPrefix, h.get)
	h.mux.HandleFunc("PUT "+ControllerPrefix, h.put)
	return h, nil
}

func (h *controllerHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	p, err := h.authz.Authorize(r, Manage)
	switch {
	case err == nil:
		h.mux.ServeHTTP(w, r.WithContext(withPrincipal(r.Context(), p)))
	case errors.Is(err, access.ErrForbidden):
		access.WriteForbidden(w, err)
	case errors.Is(err, access.ErrUnauthenticated):
		writeError(w, http.StatusUnauthorized, "unauthenticated")
	default:
		h.log.ErrorContext(r.Context(), "ropa controller api: authorization failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	}
}

// controllerJSON is the API form of ControllerSettings.
type controllerJSON struct {
	Address        string `json:"address"`
	Representation string `json:"representation"`
	Contact        string `json:"contact"`
	DPOAppointed   *bool  `json:"dpo_appointed"`
	DPOContact     string `json:"dpo_contact"`
}

func controllerToJSON(c ControllerSettings) controllerJSON {
	return controllerJSON{Address: c.Address, Representation: c.Representation, Contact: c.Contact, DPOAppointed: c.DPOAppointed, DPOContact: c.DPOContact}
}

func (h *controllerHandler) get(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Get(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, controllerToJSON(c))
}

func (h *controllerHandler) put(w http.ResponseWriter, r *http.Request) {
	var in controllerJSON
	if !decodeJSON(w, r, &in, maxControllerBody) {
		return
	}
	p := principal(r.Context())
	c, err := h.svc.Update(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, ControllerSettings{
		Address: in.Address, Representation: in.Representation, Contact: in.Contact, DPOAppointed: in.DPOAppointed, DPOContact: in.DPOContact,
	})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, controllerToJSON(c))
}

// fail answers a service error; neither the answer nor the log holds the
// details themselves.
func (h *controllerHandler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	if errors.As(err, &verr) {
		writeJSON(w, http.StatusBadRequest, map[string]any{"error": "invalid", "fields": verr.Fields})
		return
	}
	h.log.ErrorContext(r.Context(), "ropa controller api: request failed", "method", r.Method, "err", err)
	writeError(w, http.StatusInternalServerError, "internal")
}

// decodeJSON reads exactly one JSON object of at most limit bytes into v
// and rejects unknown fields. On failure it has written the response.
func decodeJSON(w http.ResponseWriter, r *http.Request, v any, limit int64) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms of other sites out (CSRF): without a
		// preflight they can only send form or text content types.
		writeError(w, http.StatusUnsupportedMediaType, "unsupported_media_type")
		return false
	}
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, limit))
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
		writeError(w, http.StatusRequestEntityTooLarge, "too_large")
		return false
	}
	// The decoder's message may quote the input, so it is not passed on.
	writeError(w, http.StatusBadRequest, "invalid_body")
	return false
}
