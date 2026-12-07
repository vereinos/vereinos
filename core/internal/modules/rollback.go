package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
)

// ActionRollbackRequested is the audit action of a rollback request.
const ActionRollbackRequested = "module.rollback_requested"

// rollback starts the rollback of module {id} with the body
// {"version": "…"}: the version the page showed as the way back. The
// supervisor alone decides where a rollback goes (rollback.json,
// previous/); the version only binds the request to what the person saw,
// like transport. 409 no_rollback without a way back, 409
// rollback_differs for another version.
func (h *Handler) rollback(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id := r.PathValue("id")
	if !manifest.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid_module")
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Version string `json:"version"`
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&in); err != nil || !versionRe.MatchString(in.Version) || len(in.Version) > 32 {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	mods, err := sup.Modules(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the installed modules", err)
		return
	}
	i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == id })
	switch {
	case i < 0:
		writeError(w, http.StatusConflict, "not_installed")
		return
	case mods[i].Rollback == nil:
		writeError(w, http.StatusConflict, "no_rollback")
		return
	case mods[i].Rollback.Version != in.Version:
		h.log.WarnContext(r.Context(), "modules api: the rollback goes back to another version than the request names; the job was not started", "module", id,
			"version", in.Version, "rollback_version", mods[i].Rollback.Version)
		writeError(w, http.StatusConflict, "rollback_differs")
		return
	}
	rb := *mods[i].Rollback
	h.start(w, r, p, JobRequest{Action: ActionRollback, Module: id, Version: in.Version, Rollback: &rb, fromVersion: mods[i].Version})
}

// reserveRollback reads the manifest of the version the rollback in goes
// back to and stores it as the pending update of the module, replacing
// an older one, so that settling applies it once the job succeeded. A
// rollback with data stores when the update began, for the erasures to
// do again. On failure it returns status and code; then nothing is
// stored. On success h.updates stays locked until the caller stored the
// job ID, as for an update.
func (h *Handler) reserveRollback(ctx context.Context, rq requester, in JobRequest) (int, string) {
	m, raw, err := h.opts.Supervisor.PreviousManifest(ctx, in.Module)
	if errors.Is(err, ErrNoRollback) {
		return http.StatusConflict, "no_rollback"
	}
	if err == nil && m.Version != in.Version {
		err = errors.New("the manifest of the previous version names another version")
	}
	if err != nil {
		_, status, code := h.unavailableJob(ctx, "reading the manifest of the previous version", err)
		return status, code
	}
	u := pendingUpdate{module: in.Module, version: in.Version, fromVersion: in.fromVersion, sha: ManifestSHA256(raw), manifest: raw,
		accountID: rq.p.ID, createdAt: h.opts.Now()}
	if in.Rollback.WithData {
		since := in.Rollback.Since.UTC()
		u.eraseSince = &since
	}
	h.updates.Lock()
	h.dropUpdate(ctx, in.Module)
	if err := h.insertUpdate(ctx, u); err != nil {
		h.updates.Unlock()
		h.log.ErrorContext(ctx, "modules api: storing the pending rollback failed; the job was not started", "module", in.Module, "err", err)
		return http.StatusInternalServerError, "internal"
	}
	return 0, ""
}
