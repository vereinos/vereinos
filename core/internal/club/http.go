package club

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

// Prefix is where the club API is mounted.
const Prefix = "/api/v1/club"

// maxBody limits every request body of the club API.
const maxBody = 4 << 10

type handler struct {
	svc  *Service
	auth access.Authorizer
	mux  *routes.Mux
}

// NewHandler serves the club API under Prefix. GET Prefix needs no
// sign-in: name and colour colour the sign-in and setup pages as well, and
// guests_enabled tells whether members may invite guests. Every other
// request needs access.ClubWrite, checked before the body is read. PUT
// Prefix takes name and colour, guests_enabled or both.
func NewHandler(svc *Service, auth access.Authorizer) (http.Handler, error) {
	if svc == nil {
		return nil, errors.New("club: handler needs a service")
	}
	if auth == nil {
		return nil, errors.New("club: handler needs an authorizer")
	}
	h := &handler{svc: svc, auth: auth, mux: routes.NewMux()}
	h.mux.HandleFunc("GET "+Prefix, h.get)
	h.mux.HandleFunc("PUT "+Prefix, h.authorized(h.update))
	h.mux.HandleFunc("GET "+Prefix+"/wizard", h.authorized(h.wizard))
	h.mux.HandleFunc("PUT "+Prefix+"/wizard", h.authorized(h.setWizard))
	return h, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	// The UI must see a new colour at once, not a cached one.
	w.Header().Set("Cache-Control", "no-store")
	h.mux.ServeHTTP(w, r)
}

// authorized runs next only for a principal with access.ClubWrite.
func (h *handler) authorized(next func(http.ResponseWriter, *http.Request, audit.Actor)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, err := h.auth.Authorize(r, access.ClubWrite)
		switch {
		case err == nil:
			next(w, r, audit.Actor{Type: audit.ActorUser, ID: p.ID})
		case errors.Is(err, access.ErrForbidden):
			access.WriteForbidden(w, err)
		case errors.Is(err, access.ErrUnauthenticated):
			writeError(w, http.StatusUnauthorized, "unauthenticated", nil)
		default:
			slog.ErrorContext(r.Context(), "club api: authorization failed", "err", err)
			writeError(w, http.StatusInternalServerError, "internal", nil)
		}
	}
}

// clubJSON is the API representation of the club; color is null for the
// default colour.
type clubJSON struct {
	Name          string  `json:"name"`
	Color         *string `json:"color"`
	GuestsEnabled bool    `json:"guests_enabled"`
}

func toJSON(c Club) clubJSON {
	j := clubJSON{Name: c.Name, GuestsEnabled: c.GuestsEnabled}
	if c.Color != "" {
		j.Color = &c.Color
	}
	return j
}

type wizardJSON struct {
	State WizardState `json:"state"`
	Step  int         `json:"step"`
}

func (h *handler) get(w http.ResponseWriter, r *http.Request) {
	c, err := h.svc.Get(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, toJSON(c))
}

func (h *handler) update(w http.ResponseWriter, r *http.Request, by audit.Actor) {
	var in struct {
		Name          *string `json:"name"`
		Color         *string `json:"color"`
		GuestsEnabled *bool   `json:"guests_enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Name != nil || in.Color != nil || in.GuestsEnabled == nil {
		c := Club{}
		if in.Name != nil {
			c.Name = *in.Name
		}
		if in.Color != nil {
			c.Color = *in.Color
			if c.Color == "" {
				// "" is not a colour; only null means the default.
				writeError(w, http.StatusBadRequest, "invalid", map[string]string{"color": CodeInvalid})
				return
			}
		}
		if _, err := h.svc.Update(r.Context(), by, c); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	if in.GuestsEnabled != nil {
		if err := h.svc.SetGuestsEnabled(r.Context(), by, *in.GuestsEnabled); err != nil {
			h.fail(w, r, err)
			return
		}
	}
	h.get(w, r)
}

func (h *handler) wizard(w http.ResponseWriter, r *http.Request, _ audit.Actor) {
	wz, err := h.svc.Wizard(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, wizardJSON{State: wz.State, Step: wz.Step})
}

func (h *handler) setWizard(w http.ResponseWriter, r *http.Request, _ audit.Actor) {
	var in struct {
		State *WizardState `json:"state"`
		Step  *int         `json:"step"`
	}
	if !decode(w, r, &in) {
		return
	}
	fields := map[string]string{}
	if in.State == nil {
		fields["state"] = CodeRequired
	}
	if in.Step == nil {
		fields["step"] = CodeRequired
	}
	if len(fields) > 0 {
		writeError(w, http.StatusBadRequest, "invalid", fields)
		return
	}
	wz, err := h.svc.SetWizard(r.Context(), Wizard{State: *in.State, Step: *in.Step})
	if err != nil {
		h.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, wizardJSON{State: wz.State, Step: wz.Step})
}

// fail answers a service error. The error never holds the club's name.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	var verr *ValidationError
	if errors.As(err, &verr) {
		writeError(w, http.StatusBadRequest, "invalid", verr.Fields)
		return
	}
	slog.ErrorContext(r.Context(), "club api: request failed", "method", r.Method, "path", r.URL.Path, "err", err)
	writeError(w, http.StatusInternalServerError, "internal", nil)
}

// decode reads exactly one JSON object of at most maxBody bytes into v and
// rejects unknown fields. On failure it has written the response.
func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		// Also keeps HTML forms from other sites out (CSRF), which can only
		// send form or text content types without a preflight.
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
	// The decoder's message may quote the input, so it is not passed on.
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
