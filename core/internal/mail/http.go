package mail

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"math"
	"mime"
	"net/http"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/routes"
)

// Prefix is where the mail API is mounted.
const Prefix = "/api/v1/mail"

// TestPath sends a test mail.
const TestPath = Prefix + "/test"

// maxBody limits every request body of the mail API.
const maxBody = 4 << 10

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the mail API under Prefix. Every request needs
// access.ClubWrite; changes and test mails also need a freshly confirmed
// session (403 reauth_required): even a change of the host alone would
// send the stored password to another server.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("mail: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("mail: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.authorized(false, h.get))
	h.mux.HandleFunc("PUT "+Prefix, h.authorized(true, h.update))
	h.mux.HandleFunc("DELETE "+Prefix, h.authorized(true, h.delete))
	h.mux.HandleFunc("POST "+TestPath, h.authorized(true, h.test))
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// authorized runs next only for a principal with access.ClubWrite and,
// with fresh, a freshly confirmed session; both before the body is read.
func (h *handler) authorized(fresh bool, next func(http.ResponseWriter, *http.Request, audit.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.ClubWrite)
		switch {
		case err == nil:
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
			return
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
			return
		default:
			slog.ErrorContext(r.Context(), "mail api: authorization failed", "err", err)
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

// settingsJSON never holds the password, only whether one is set.
type settingsJSON struct {
	Configured    bool      `json:"configured"`
	Host          string    `json:"host"`
	Port          int       `json:"port"`
	Security      Security  `json:"security"`
	Username      string    `json:"username"`
	SenderAddress string    `json:"sender_address"`
	SenderName    string    `json:"sender_name"`
	PasswordSet   bool      `json:"password_set"`
	PerMinute     int       `json:"per_minute"`
	PerHour       int       `json:"per_hour"`
	UpdatedAt     time.Time `json:"updated_at"`
}

func toJSON(s Settings) settingsJSON {
	return settingsJSON{Configured: true, Host: s.Host, Port: s.Port, Security: s.Security, Username: s.Username,
		SenderAddress: s.SenderAddress, SenderName: s.SenderName, PasswordSet: s.PasswordSet,
		PerMinute: s.PerMinute, PerHour: s.PerHour, UpdatedAt: s.UpdatedAt}
}

func (h *handler) get(w http.ResponseWriter, r *http.Request, _ audit.Actor) {
	s, err := h.svc.Get(r.Context())
	if errors.Is(err, ErrNotConfigured) {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "per_minute": DefaultPerMinute, "per_hour": DefaultPerHour})
		return
	}
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(s))
}

func (h *handler) update(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	var in struct {
		Host          *string   `json:"host"`
		Port          *int      `json:"port"`
		Security      *Security `json:"security"`
		Username      *string   `json:"username"`
		SenderAddress *string   `json:"sender_address"`
		SenderName    *string   `json:"sender_name"`
		Password      *string   `json:"password"`
		PerMinute     *int      `json:"per_minute"`
		PerHour       *int      `json:"per_hour"`
	}
	if !decode(w, r, &in) {
		return
	}
	fields := map[string]string{}
	for name, missing := range map[string]bool{
		"host": in.Host == nil, "port": in.Port == nil, "security": in.Security == nil, "sender_address": in.SenderAddress == nil,
	} {
		if missing {
			fields[name] = CodeRequired
		}
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	s, err := h.svc.Update(r.Context(), by, Input{Host: *in.Host, Port: *in.Port, Security: *in.Security,
		Username: deref(in.Username), SenderAddress: *in.SenderAddress, SenderName: deref(in.SenderName), Password: in.Password,
		PerMinute: in.PerMinute, PerHour: in.PerHour})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(s))
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func (h *handler) delete(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	if err := h.svc.Delete(r.Context(), by); err != nil {
		h.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// test answers POST TestPath?lang=de|en with {"to": "…"}: 204 when the
// server took the mail, 502 with the error code otherwise.
func (h *handler) test(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	var in struct {
		To *string `json:"to"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.To == nil {
		writeError(w, http.StatusBadRequest, "invalid", map[string]string{"to": CodeRequired})
		return
	}
	err := h.svc.SendTest(r.Context(), by, *in.To, r.URL.Query().Get("lang"))
	var se *SendError
	var rl *RateLimitError
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &rl):
		w.Header().Set("Retry-After", strconv.Itoa(max(1, int(math.Ceil(rl.Wait.Seconds())))))
		writeError(w, http.StatusTooManyRequests, "too_many_requests", nil)
	case errors.As(err, &se):
		writeError(w, http.StatusBadGateway, se.Code, nil)
	default:
		h.fail(w, r, err)
	}
}

// fail answers a service error. The error never holds a password or an
// address.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	switch {
	case errors.As(err, &verr):
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
	case errors.Is(err, ErrNotConfigured):
		writeError(w, http.StatusConflict, "not_configured", nil)
	case errors.Is(err, ErrPasswordMissing):
		writeError(w, http.StatusConflict, "password_missing", nil)
	case errors.Is(err, ErrInvalidMessage):
		writeError(w, http.StatusBadRequest, "invalid", nil)
	default:
		slog.ErrorContext(r.Context(), "mail api: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
		writeError(w, http.StatusInternalServerError, "internal", nil)
	}
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms from other sites out (CSRF).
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
	// The decoder's message may quote the input (a password), so it is not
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
