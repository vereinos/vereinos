package club

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/moduledir"
)

// ModulePath is where modules read the name of the club over the back
// channel (sdk/kern-erreichen.md#vereinsname, contract vos-club.v1).
const ModulePath = "/api/v1/module/club"

// Clients authenticates modules with the secret of their OIDC client
// (oidc.Provider).
type Clients = moduledir.Clients

type moduleHandler struct {
	svc     *Service
	clients Clients
	log     *slog.Logger
}

// NewModuleHandler serves ModulePath: {"name": …} for every module with a
// valid client, without a permission, since the name is public anyway
// (GET Prefix, the sign-in page). Colour, guests and the wizard stay out.
// It belongs on the back channel only and answers 404 elsewhere. A single
// read is neither logged nor audited; refusals are logged like those of
// the directories (moduledir), never with the name or the secret.
func NewModuleHandler(svc *Service, clients Clients, log *slog.Logger) (http.Handler, error) {
	if svc == nil || clients == nil {
		return nil, errors.New("club: module handler needs a service and clients")
	}
	if log == nil {
		log = slog.Default()
	}
	return &moduleHandler{svc: svc, clients: clients, log: log}, nil
}

// moduleJSON is vos-club.v1; adding a field needs a new contract.
type moduleJSON struct {
	Name string `json:"name"`
}

func (h *moduleHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path != ModulePath {
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	c, ok := moduledir.Authenticate(w, r, h.clients, h.log, "club", http.MethodGet, http.MethodHead)
	if !ok {
		return
	}
	// A later parameter must not be ignored silently by an older core.
	if r.URL.RawQuery != "" || r.URL.ForceQuery {
		h.log.WarnContext(ctx, "club: refused", "module", c.ID, "reason", "query")
		moduledir.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	cl, err := h.svc.Get(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "club: module read failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	body, err := json.Marshal(moduleJSON{Name: cl.Name})
	if err != nil {
		h.log.ErrorContext(ctx, "club: module encode failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	moduledir.WriteJSON(w, r, append(body, '\n'))
}
