package transport

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/coreupdate"
	"github.com/vereinos/vereinos/core/internal/stand"
)

// CoreUpdater asks for an update of the core and tells its state;
// *coreupdate.Manager is one.
type CoreUpdater interface {
	Request(ctx context.Context, by audit.Actor, from, to string) (string, error)
	Status(ctx context.Context) (coreupdate.Status, error)
	Ack(ctx context.Context, by audit.Actor, id string) error
}

// Codes of the answers about an update of the core.
const (
	CodeUpdaterMissing     = "updater_missing"
	CodeCoreUpdateRunning  = "core_update_running"
	CodeReleaseUnavailable = "release_unavailable"
	CodeSignatureInvalid   = "signature_invalid"
	// CodeNoCoreUpdate: the plan has no step core_update.
	CodeNoCoreUpdate = "no_core_update"
)

// coreUpdate answers POST CoreUpdatePath with {"stand":{…},"plan_id":"…"}:
// with a fresh session, the core plans again and, if that plan is the one
// shown and needs core_update, asks vos-upgrade for exactly that update.
// A web terminal is never fresh: the update is released in the browser.
func (h *Handler) coreUpdate(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r)
	if !ok {
		return
	}
	if _, viaTerminal := auth.TerminalOf(r.Context()); viaTerminal || !p.Fresh {
		writeError(w, http.StatusForbidden, "reauth_required")
		return
	}
	body, ok := readBody(w, r, maxApplyBody)
	if !ok {
		return
	}
	var in struct {
		Stand           json.RawMessage `json:"stand"`
		PlanID          *string         `json:"plan_id"`
		WithDepartments bool            `json:"with_departments"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || in.PlanID == nil || !planIDPattern.MatchString(*in.PlanID) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	target, err := stand.Decode(in.Stand)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_stand")
		return
	}
	plan, ok := h.current(w, r, target, stand.Options{WithDepartments: in.WithDepartments})
	if !ok {
		return
	}
	var step *stand.Step
	for i, s := range plan.Steps {
		if s.Kind == stand.StepCoreUpdate {
			step = &plan.Steps[i]
		}
	}
	switch {
	case plan.ID != *in.PlanID:
		writeError(w, http.StatusConflict, "plan_changed")
		return
	case plan.Refusal == RefusalBlocked:
		writeError(w, http.StatusConflict, RefusalBlocked)
		return
	case step == nil:
		writeError(w, http.StatusConflict, CodeNoCoreUpdate)
		return
	case h.opts.CoreUpdate == nil:
		writeError(w, http.StatusServiceUnavailable, CodeUpdaterMissing)
		return
	}
	id, err := h.opts.CoreUpdate.Request(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, step.From, step.To)
	switch {
	case errors.Is(err, coreupdate.ErrUpdaterMissing):
		writeError(w, http.StatusServiceUnavailable, CodeUpdaterMissing)
	case errors.Is(err, coreupdate.ErrRunning):
		writeError(w, http.StatusConflict, CodeCoreUpdateRunning)
	case errors.Is(err, coreupdate.ErrSignature):
		h.log.WarnContext(r.Context(), "transport: the release of the core update is not signed by a known key", "to", step.To, "err", err)
		writeError(w, http.StatusUnprocessableEntity, CodeSignatureInvalid)
	case errors.Is(err, coreupdate.ErrReleaseUnavailable):
		h.log.WarnContext(r.Context(), "transport: the release of the core update is not available", "to", step.To, "err", err)
		writeError(w, http.StatusUnprocessableEntity, CodeReleaseUnavailable)
	case err != nil:
		h.log.ErrorContext(r.Context(), "transport: asking for the core update failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	default:
		writeJSON(w, http.StatusAccepted, struct {
			ID string `json:"id"`
		}{id})
	}
}

// coreUpdateJSON is the answer of GET CoreUpdatePath.
type coreUpdateJSON struct {
	// Phase is "", downloading, requested, running or finished; Step the
	// phase of vos-upgrade while it runs.
	Phase              string `json:"phase"`
	Step               string `json:"step"`
	Available          bool   `json:"available"`
	NoBackupRecipients bool   `json:"no_backup_recipients"`
	// Source is release_url; the releases come from <source>/v<version>/.
	Source string             `json:"source"`
	Update *coreupdate.Update `json:"update"`
	Log    string             `json:"log"`
}

// coreUpdateStatus answers GET CoreUpdatePath: the last update of the
// core, its phase and, once it ended, the log of vos-upgrade.
func (h *Handler) coreUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if _, ok := h.authorize(w, r); !ok {
		return
	}
	if h.opts.CoreUpdate == nil {
		writeJSON(w, http.StatusOK, coreUpdateJSON{})
		return
	}
	st, err := h.opts.CoreUpdate.Status(r.Context())
	if err != nil {
		h.log.ErrorContext(r.Context(), "transport: reading the state of the core update failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	writeJSON(w, http.StatusOK, coreUpdateJSON{Phase: st.Phase, Step: st.Step, Available: st.Available,
		NoBackupRecipients: st.NoBackupRecipients, Source: st.Source, Update: st.Update, Log: st.Log})
}

// coreUpdateAck answers POST CoreUpdateAckPath with {"id":"…"}: the
// person saw the result of that update.
func (h *Handler) coreUpdateAck(w http.ResponseWriter, r *http.Request) {
	p, ok := h.authorize(w, r)
	if !ok {
		return
	}
	body, ok := readBody(w, r, 1<<10)
	if !ok {
		return
	}
	var in struct {
		ID string `json:"id"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if h.opts.CoreUpdate == nil {
		writeError(w, http.StatusNotFound, "not_found")
		return
	}
	switch err := h.opts.CoreUpdate.Ack(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, in.ID); {
	case errors.Is(err, coreupdate.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found")
	case err != nil:
		h.log.ErrorContext(r.Context(), "transport: confirming the core update failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}
