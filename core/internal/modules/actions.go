package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/terminal"
)

// Confirmations opens a confirmation in the browser next to a web
// terminal; *terminal.Manager is one. Request returns
// terminal.ErrConfirmationPending while one is open for terminal tid and
// terminal.ErrNoTerminal if no session of this core holds tid.
type Confirmations interface {
	Request(ctx context.Context, tid string, a terminal.Action) (terminal.Confirmation, error)
}

type confirmationJSON struct {
	ID        string `json:"id"`
	Action    string `json:"action"`
	Module    string `json:"module"`
	All       bool   `json:"all"`
	ExpiresAt string `json:"expires_at"`
}

// moduleJob answers POST Prefix/{id}/start and /stop, without a body.
func (h *Handler) moduleJob(action string) func(http.ResponseWriter, *http.Request, access.Principal) {
	return func(w http.ResponseWriter, r *http.Request, p access.Principal) {
		id := r.PathValue("id")
		if !manifest.ValidID(id) {
			writeError(w, http.StatusBadRequest, "invalid_module")
			return
		}
		if !h.freshForWeb(w, r, p) {
			return
		}
		body, ok := readManageBody(w, r)
		if !ok {
			return
		}
		if len(bytes.TrimSpace(body)) != 0 {
			writeError(w, http.StatusBadRequest, "invalid_request")
			return
		}
		h.request(w, r, p, JobRequest{Action: action, Module: id})
	}
}

// backupJob answers POST BackupsPath with {"module":"<id>"} or
// {"all":true}.
func (h *Handler) backupJob(w http.ResponseWriter, r *http.Request, p access.Principal) {
	if !h.freshForWeb(w, r, p) {
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Module *string `json:"module"`
		All    *bool   `json:"all"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || (in.Module == nil) == (in.All == nil) || in.All != nil && !*in.All {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if in.All != nil {
		h.request(w, r, p, JobRequest{Action: ActionBackup, All: true})
		return
	}
	if !manifest.ValidID(*in.Module) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	h.request(w, r, p, JobRequest{Action: ActionBackup, Module: *in.Module})
}

// freshForWeb requires a freshly confirmed session of a browser, before
// the body is read. A request of a web terminal is never fresh: it only
// asks for a confirmation (request).
func (h *Handler) freshForWeb(w http.ResponseWriter, r *http.Request, p access.Principal) bool {
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal || p.Fresh {
		return true
	}
	writeError(w, http.StatusForbidden, "reauth_required")
	return false
}

// request starts the job of a browser at once. One of a web terminal
// (core.sock) never starts: it opens a confirmation in the browser that
// opened the terminal, which runs the job once it is confirmed there
// (RunConfirmed).
func (h *Handler) request(w http.ResponseWriter, r *http.Request, p access.Principal, in JobRequest) {
	tid, viaTerminal := auth.TerminalOf(r.Context())
	if !viaTerminal {
		h.start(w, r, p, in)
		return
	}
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	if !in.All {
		mods, err := sup.Modules(r.Context())
		if err != nil {
			h.unavailable(w, r, "reading the modules", err)
			return
		}
		if !slices.ContainsFunc(mods, func(s Status) bool { return s.ID == in.Module }) {
			writeError(w, http.StatusNotFound, "not_installed")
			return
		}
	}
	if h.opts.Confirmations == nil {
		writeError(w, http.StatusServiceUnavailable, "terminal_unavailable")
		return
	}
	c, err := h.opts.Confirmations.Request(r.Context(), tid, terminal.Action{Action: in.Action, Module: in.Module, All: in.All})
	switch {
	case errors.Is(err, terminal.ErrConfirmationPending):
		writeError(w, http.StatusConflict, "confirmation_pending")
		return
	case errors.Is(err, terminal.ErrTooSoon):
		writeError(w, http.StatusTooManyRequests, "too_many_requests")
		return
	case errors.Is(err, terminal.ErrNoTerminal):
		writeError(w, http.StatusNotFound, "not_found")
		return
	case err != nil:
		h.log.ErrorContext(r.Context(), "modules api: asking for a confirmation failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.log.InfoContext(r.Context(), "modules api: confirmation asked for in a terminal", "confirmation", c.ID, "action", in.Action, "module", in.Module, "all", in.All)
	writeJSON(w, http.StatusAccepted, struct {
		Confirmation confirmationJSON `json:"confirmation"`
	}{confirmationJSON{ID: c.ID, Action: c.Action.Action, Module: c.Action.Module, All: c.Action.All,
		ExpiresAt: c.ExpiresAt.UTC().Format(time.RFC3339)}})
}

// RunConfirmed starts the job a person confirmed in the browser for
// terminal session session, as p (terminal.RunFunc). It returns the ID
// and the answer of the job, or the status and code of the refusal.
func (h *Handler) RunConfirmed(ctx context.Context, p access.Principal, session string, a terminal.Action) (string, any, int, string) {
	res, status, code := h.startJob(ctx, requester{p: p, via: ViaTerminal, terminal: session},
		JobRequest{Action: a.Action, Module: a.Module, All: a.All})
	if code != "" {
		return "", nil, status, code
	}
	return res.Job.ID, res.Job, 0, ""
}
