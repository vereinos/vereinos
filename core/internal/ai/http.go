package ai

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Prefix is where the AI API is mounted.
const Prefix = "/api/v1/ai"

// TestPath tests the stored setup.
const TestPath = Prefix + "/test"

// maxBody limits every request body of the AI API.
const maxBody = 4 << 10

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the AI API under Prefix. Every request needs
// access.AIManage; changes, removal and tests also need a freshly
// confirmed session (403 reauth_required): the setup decides where club
// data goes, and a test is a call that may cost money.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("ai: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("ai: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.authorized(false, h.get))
	h.mux.HandleFunc("PUT "+Prefix, h.authorized(true, h.update))
	h.mux.HandleFunc("DELETE "+Prefix, h.authorized(true, h.remove))
	h.mux.HandleFunc("POST "+TestPath, h.authorized(true, h.test))
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// authorized runs next only for a principal with access.AIManage and,
// with fresh, a freshly confirmed session; both before the body is read.
func (h *handler) authorized(fresh bool, next func(http.ResponseWriter, *http.Request, audit.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.AIManage)
		switch {
		case err == nil:
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		default:
			slog.ErrorContext(r.Context(), "ai api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
			return
		}
		if fresh && !p.Fresh {
			writeError(w, http.StatusForbidden, "reauth_required", nil)
			return
		}
		next(w, r, audit.Actor{Type: audit.ActorUser, ID: p.ID})
	}
}

// listsJSON comes with every answer about the setup, so the UI keeps no
// list of its own.
type listsJSON struct {
	AvailableTasks []string `json:"available_tasks"`
	EEACountries   []string `json:"eea_countries"`
}

func lists() listsJSON { return listsJSON{AvailableTasks: TaskIDs(), EEACountries: EEACountries()} }

// settingsJSON never holds the API key, only whether one is set.
type settingsJSON struct {
	Configured        bool      `json:"configured"`
	Kind              string    `json:"kind"`
	BaseURL           string    `json:"base_url"`
	Model             string    `json:"model"`
	Tasks             []string  `json:"tasks"`
	Country           string    `json:"country"`
	Recipient         string    `json:"recipient"`
	Safeguard         string    `json:"safeguard"`
	ProcessorContract bool      `json:"processor_contract"`
	APIKeySet         bool      `json:"api_key_set"`
	KeyUnreadable     bool      `json:"key_unreadable"`
	UpdatedAt         time.Time `json:"updated_at"`
	listsJSON
}

func toJSON(s Settings) settingsJSON {
	return settingsJSON{Configured: true, Kind: s.Kind, BaseURL: s.BaseURL, Model: s.Model, Tasks: s.Tasks, Country: s.Country,
		Recipient: s.Recipient, Safeguard: s.Safeguard, ProcessorContract: s.ProcessorContract, APIKeySet: s.APIKeySet,
		KeyUnreadable: s.KeyUnreadable, UpdatedAt: s.UpdatedAt, listsJSON: lists()}
}

func (h *handler) get(w http.ResponseWriter, r *http.Request, _ audit.Actor) {
	s, ok, err := h.svc.Get(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, struct {
			Configured bool `json:"configured"`
			listsJSON
		}{false, lists()})
		return
	}
	writeJSON(w, http.StatusOK, toJSON(s))
}

// update replaces the setup. api_key is three-way: missing keeps the stored
// key (for the same scheme, host and port only), a text replaces it, null
// removes it.
func (h *handler) update(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	var in struct {
		Kind              string          `json:"kind"`
		BaseURL           string          `json:"base_url"`
		Model             string          `json:"model"`
		Tasks             []string        `json:"tasks"`
		Country           string          `json:"country"`
		Recipient         string          `json:"recipient"`
		Safeguard         string          `json:"safeguard"`
		ProcessorContract bool            `json:"processor_contract"`
		APIKey            json.RawMessage `json:"api_key"`
	}
	if !decode(w, r, &in) {
		return
	}
	set := Input{Kind: in.Kind, BaseURL: in.BaseURL, Model: in.Model, Tasks: in.Tasks, Country: in.Country,
		Recipient: in.Recipient, Safeguard: in.Safeguard, ProcessorContract: in.ProcessorContract}
	switch {
	case in.APIKey == nil:
		set.KeepAPIKey = true
	case bytes.Equal(in.APIKey, []byte("null")):
	default:
		if err := json.Unmarshal(in.APIKey, &set.APIKey); err != nil {
			writeError(w, http.StatusBadRequest, "invalid", map[string]string{"api_key": CodeInvalid})
			return
		}
	}
	s, err := h.svc.Set(r.Context(), by, set)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(s))
}

func (h *handler) remove(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	if _, err := h.svc.Remove(r.Context(), by); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// test calls the stored setup with a fixed text: 200 with the model that
// answered, 502 with the outcome, 409 without a usable setup. It reads
// no body.
func (h *handler) test(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	res, err := h.svc.Test(r.Context(), by)
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, struct {
			OK         bool   `json:"ok"`
			Model      string `json:"model"`
			DurationMS int64  `json:"duration_ms"`
		}{true, res.Model, res.Duration.Milliseconds()})
	case errors.Is(err, ErrHostNotASCII):
		writeError(w, http.StatusConflict, "base_url_invalid", nil)
	case errors.Is(err, ErrDisabled):
		// Nothing was sent: no setup, or its key cannot be decrypted.
		_, ok, gerr := h.svc.Get(r.Context())
		switch {
		case gerr != nil:
			h.fail(w, r, gerr)
		case ok:
			writeError(w, http.StatusConflict, "key_unreadable", nil)
		default:
			writeError(w, http.StatusConflict, "not_configured", nil)
		}
	case errors.Is(err, ErrTimeout), errors.Is(err, ErrProvider), errors.Is(err, ErrInvalidAnswer),
		errors.Is(err, ErrTooLarge), errors.Is(err, ErrBusy):
		writeError(w, http.StatusBadGateway, outcome(err), nil)
	default:
		h.fail(w, r, err)
	}
}

// fail answers a service error. The error never holds the key.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	if errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
		return
	}
	slog.ErrorContext(r.Context(), "ai api: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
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
	// The decoder's message may quote the input (the key), so it is not
	// passed on.
	writeError(w, http.StatusBadRequest, "invalid_body", nil)
	return false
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
