package modules

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/manifest"
)

// Capabilities of a module (docs/modul-faehigkeiten.md): a capability is
// effective when the stored manifest asks for it and the administration
// allowed it for the publisher of the module (package capability). The
// install and update dialogs allow them with "capability_consent", the
// module view with PUT and DELETE Prefix/{id}/capabilities/{capability};
// only with core.modules.manage, never through the CLI or a move.

// checkCapabilityConsent checks "capability_consent" of an install or
// update: known capabilities, each once.
func checkCapabilityConsent(caps []string) bool {
	for i, c := range caps {
		if !manifest.ValidCapability(c) || slices.Contains(caps[:i], c) {
			return false
		}
	}
	return true
}

// grantsFor returns the capabilities module has for publisher.
func grantsFor(grants map[string]capability.Grant, publisher string) []string {
	out := []string{}
	for _, c := range manifest.CapabilityNames {
		if g, ok := grants[c]; ok && g.Publisher == publisher {
			out = append(out, c)
		}
	}
	return out
}

// storeCapabilityGrant allows capability c of module for publisher and
// origin (what the person was told about where it comes from), tied
// to job until it ends ("" for none), and records
// module.capability_granted. Without the entry the row goes again: no
// capability the audit log does not show. A grant for another publisher
// is replaced, and one for another origin unless the new one is
// ShownProject: a consent given with the warning stays as it is when the
// module comes from the catalog later.
func (h *Handler) storeCapabilityGrant(ctx context.Context, by audit.Actor, module, c, publisher, origin, job, via string) error {
	var jobID any
	if job != "" {
		jobID = job
	}
	res, err := h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_capability_grants (module_id, capability, publisher, source, origin, granted_at, granted_by, job_id)
		VALUES (?, ?, ?, 'consent', ?, ?, ?, ?)
		ON CONFLICT (module_id, capability) DO UPDATE SET publisher = excluded.publisher, source = excluded.source,
			origin = excluded.origin, granted_at = excluded.granted_at, granted_by = excluded.granted_by, job_id = excluded.job_id
		WHERE module_capability_grants.publisher <> excluded.publisher
			OR (excluded.origin <> 'project' AND module_capability_grants.origin <> excluded.origin)`,
		module, c, publisher, origin, h.opts.Now().UTC().Format(time.RFC3339), by.ID, jobID)
	if err != nil {
		return fmt.Errorf("modules: store capability: %w", err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return nil
	}
	details := map[string]string{"capability": c, "publisher": publisher, "via": via}
	if job != "" {
		details["job"] = job
	}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: by, Action: capability.ActionGranted, Target: jobTarget(module, false), Details: details}); err != nil {
		h.deleteGrant(ctx, module, c)
		return fmt.Errorf("modules: record capability: %w", err)
	}
	return nil
}

// revokeGrants deletes the grants of module that match where (a SQL
// condition on the row, with args) and records module.capability_revoked
// with reason for each.
func (h *Handler) revokeGrants(ctx context.Context, by audit.Actor, module, reason, where string, args ...any) error {
	ctx = context.WithoutCancel(ctx)
	rows, err := h.opts.Store.DB().QueryContext(ctx, `SELECT capability, publisher FROM module_capability_grants WHERE module_id = ? AND `+where,
		append([]any{module}, args...)...)
	if err != nil {
		return fmt.Errorf("modules: read capabilities: %w", err)
	}
	type grant struct{ c, publisher string }
	var gone []grant
	for rows.Next() {
		var g grant
		if err := rows.Scan(&g.c, &g.publisher); err != nil {
			rows.Close()
			return fmt.Errorf("modules: read capabilities: %w", err)
		}
		gone = append(gone, g)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return fmt.Errorf("modules: read capabilities: %w", err)
	}
	var errs []error
	for _, g := range gone {
		if err := h.deleteGrant(ctx, module, g.c); err != nil {
			errs = append(errs, err)
			continue
		}
		if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: by, Action: capability.ActionRevoked, Target: jobTarget(module, false),
			Details: map[string]string{"capability": g.c, "publisher": g.publisher, "reason": reason}}); err != nil {
			errs = append(errs, fmt.Errorf("modules: record revoked capability: %w", err))
		}
	}
	return errors.Join(errs...)
}

func (h *Handler) deleteGrant(ctx context.Context, module, c string) error {
	if _, err := h.opts.Store.DB().ExecContext(context.WithoutCancel(ctx), `DELETE FROM module_capability_grants WHERE module_id = ? AND capability = ?`, module, c); err != nil {
		h.log.ErrorContext(ctx, "modules api: deleting a capability of a module failed", "module", module, "capability", c, "err", err)
		return fmt.Errorf("modules: delete capability: %w", err)
	}
	return nil
}

// settleCapabilityGrants ends the tie of the grants of module to job:
// they stay when it succeeded and go when it failed.
func (h *Handler) settleCapabilityGrants(ctx context.Context, module, job string, succeeded bool) {
	if job == "" {
		return
	}
	if succeeded {
		if _, err := h.opts.Store.DB().ExecContext(context.WithoutCancel(ctx), `UPDATE module_capability_grants SET job_id = NULL WHERE module_id = ? AND job_id = ?`, module, job); err != nil {
			h.log.ErrorContext(ctx, "modules api: settling the capabilities of a job failed", "module", module, "job", job, "err", err)
		}
		return
	}
	if err := h.revokeGrants(ctx, audit.Actor{Type: audit.ActorSystem, ID: "modules"}, module, capability.ReasonJobFailed, "job_id = ?", job); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing the capabilities of a failed job failed", "module", module, "job", job, "err", err)
	}
	h.reload(ctx)
}

// reload builds the ingress again after a grant changed; nil does nothing.
func (h *Handler) reload(ctx context.Context) {
	if h.opts.Reload != nil {
		h.opts.Reload(context.WithoutCancel(ctx))
	}
}

// grantCapabilities stores the capabilities a person allowed with an
// install of module from publisher, tied to job, and drops grants of
// another publisher first: they do not carry over. The grants count while
// the job runs, because registering the sign-in builds the ingress and the
// module starts with them; they go if it fails. An update stores nothing
// here: its consent waits with the update (reserveUpdate) and is granted
// once it succeeded (grantUpdateCapabilities), so a failed update leaves
// the module installed before with exactly the grants it had.
func (h *Handler) grantCapabilities(ctx context.Context, by audit.Actor, in JobRequest, job string) {
	if in.Action != ActionInstall {
		return
	}
	// Under h.updates, so that ReconcileOrigins does not take back what
	// this install brings.
	h.updates.Lock()
	defer h.updates.Unlock()
	if err := h.revokeGrants(ctx, by, in.Module, capability.ReasonPublisherChanged, "publisher <> ?", in.Publisher); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing the capabilities of another publisher failed", "module", in.Module, "err", err)
	}
	if err := h.revokeImportConsents(ctx, by, importgate.ReasonPublisherChanged, "module_id = ? AND publisher <> ?", in.Module, in.Publisher); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing the import consents of another publisher failed", "module", in.Module, "err", err)
	}
	for _, c := range in.CapabilityConsent {
		if err := h.storeCapabilityGrant(ctx, by, in.Module, c, in.Publisher, catalogOrigin(in.Publisher), job, capability.ViaInstall); err != nil {
			h.log.ErrorContext(ctx, "modules api: storing a capability failed; the module runs without it", "module", in.Module, "capability", c, "err", err)
		}
	}
}

// dropForeignGrants removes the grants of another publisher than the one
// of the succeeded update u; nothing for a rollback.
func (h *Handler) dropForeignGrants(ctx context.Context, u pendingUpdate) {
	if u.publisher == "" {
		return
	}
	by := audit.Actor{Type: audit.ActorUser, ID: u.accountID}
	if err := h.revokeGrants(ctx, by, u.module, capability.ReasonPublisherChanged, "publisher <> ?", u.publisher); err != nil {
		h.log.ErrorContext(ctx, "modules api: removing the capabilities of another publisher failed", "module", u.module, "err", err)
	}
}

// grantUpdateCapabilities grants what the administration allowed with the
// succeeded update u and builds the ingress again.
func (h *Handler) grantUpdateCapabilities(ctx context.Context, u pendingUpdate) {
	if u.publisher == "" || len(u.capabilities) == 0 {
		return
	}
	by := audit.Actor{Type: audit.ActorUser, ID: u.accountID}
	for _, c := range u.capabilities {
		if err := h.storeCapabilityGrant(ctx, by, u.module, c, u.publisher, catalogOrigin(u.publisher), u.jobID, capability.ViaUpdate); err != nil {
			h.log.ErrorContext(ctx, "modules api: storing a capability failed; the module runs without it", "module", u.module, "capability", c, "err", err)
		}
	}
	h.settleCapabilityGrants(ctx, u.module, u.jobID, true)
	h.reload(ctx)
}

// capabilityOrder returns caps in the order of manifest.CapabilityNames.
func capabilityOrder(caps []string) []string {
	out := []string{}
	for _, c := range manifest.CapabilityNames {
		if slices.Contains(caps, c) {
			out = append(out, c)
		}
	}
	return out
}

// setCapability answers PUT Prefix/{id}/capabilities/{capability} with
// {"publisher", "origin"}: the module view allows a capability that the
// stored manifest asks for. Both are what the person saw: the publisher
// must be the one the supervisor binds the module to (409
// publisher_differs), the origin the one that follows from its answer
// (shownOrigin, 409 origin_differs).
func (h *Handler) setCapability(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id, c, ok := capabilityPath(w, r)
	if !ok {
		return
	}
	body, ok := readManageBody(w, r)
	if !ok {
		return
	}
	var in struct {
		Publisher string `json:"publisher"`
		Origin    string `json:"origin"`
	}
	if err := decodeStrict(body, &in); err != nil || !validPublisher(in.Publisher) || !validShownOrigin(in.Origin) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	m, status, code := h.capabilityModule(r.Context(), id)
	if code != "" {
		writeError(w, status, code)
		return
	}
	if !slices.Contains(capability.Requested(m), c) {
		writeError(w, http.StatusConflict, "not_requested")
		return
	}
	sup := h.supervisor(w)
	if sup == nil {
		return
	}
	// Under h.updates, so that ReconcileOrigins compares the grant with an
	// answer of the supervisor that is not older.
	h.updates.Lock()
	defer h.updates.Unlock()
	mods, err := sup.Modules(r.Context())
	if err != nil {
		h.unavailable(w, r, "reading the installed modules", err)
		return
	}
	i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == id })
	if i < 0 {
		writeError(w, http.StatusConflict, "not_installed")
		return
	}
	if mods[i].Publisher != in.Publisher {
		writeError(w, http.StatusConflict, "publisher_differs")
		return
	}
	if shownOrigin(mods[i], h.opts.Published) != in.Origin {
		writeError(w, http.StatusConflict, "origin_differs")
		return
	}
	actor := audit.Actor{Type: audit.ActorUser, ID: p.ID}
	if err := h.revokeGrants(r.Context(), actor, id, capability.ReasonPublisherChanged, "capability = ? AND publisher <> ?", c, in.Publisher); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: removing a capability of another publisher failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	if err := h.storeCapabilityGrant(r.Context(), actor, id, c, in.Publisher, in.Origin, "", capability.ViaModuleView); err != nil {
		h.log.ErrorContext(r.Context(), "modules api: storing a capability failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.reload(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// deleteCapability answers DELETE Prefix/{id}/capabilities/{capability}:
// the module view switches a capability off. Switching off what is not
// allowed is no error.
func (h *Handler) deleteCapability(w http.ResponseWriter, r *http.Request, p access.Principal) {
	id, c, ok := capabilityPath(w, r)
	if !ok {
		return
	}
	if _, status, code := h.capabilityModule(r.Context(), id); code != "" {
		writeError(w, status, code)
		return
	}
	// Under h.updates, so that an update succeeding at the same time does
	// not grant again what was just switched off.
	h.updates.Lock()
	err := h.revokeGrants(r.Context(), audit.Actor{Type: audit.ActorUser, ID: p.ID}, id, capability.ReasonSwitchedOff, "capability = ?", c)
	if err == nil {
		err = h.dropUpdateCapability(r.Context(), id, c)
	}
	h.updates.Unlock()
	if err != nil {
		h.log.ErrorContext(r.Context(), "modules api: switching a capability off failed", "module", id, "err", err)
		writeError(w, http.StatusInternalServerError, "internal")
		return
	}
	h.reload(r.Context())
	w.WriteHeader(http.StatusNoContent)
}

// dropUpdateCapability strikes c from the consent of the pending update
// of module, if it has one: the update must not grant it once it
// succeeded. The caller holds h.updates.
func (h *Handler) dropUpdateCapability(ctx context.Context, module, c string) error {
	ctx = context.WithoutCancel(ctx)
	u, err := h.loadUpdate(ctx, module)
	if err != nil {
		return err
	}
	if u == nil || !slices.Contains(u.capabilities, c) {
		return nil
	}
	rest := slices.DeleteFunc(slices.Clone(u.capabilities), func(s string) bool { return s == c })
	if _, err := h.opts.Store.DB().ExecContext(ctx, `UPDATE module_update_consents SET capability_consent = ? WHERE module_id = ?`,
		strings.Join(capabilityOrder(rest), ","), module); err != nil {
		return fmt.Errorf("modules: strike a capability from a pending update: %w", err)
	}
	return nil
}

func capabilityPath(w http.ResponseWriter, r *http.Request) (id, c string, ok bool) {
	id, c = r.PathValue("id"), r.PathValue("capability")
	if !manifest.ValidID(id) || !manifest.ValidCapability(c) {
		writeError(w, http.StatusBadRequest, "invalid_request")
		return "", "", false
	}
	return id, c, true
}

// capabilityModule returns the stored manifest of module id; 404
// not_installed for a module the core has not registered.
func (h *Handler) capabilityModule(ctx context.Context, id string) (*manifest.Manifest, int, string) {
	if h.opts.InstalledManifest == nil {
		return nil, http.StatusNotFound, "not_installed"
	}
	m, err := h.opts.InstalledManifest(ctx, id)
	switch {
	case errors.Is(err, ErrNotInstalled):
		return nil, http.StatusNotFound, "not_installed"
	case err != nil:
		h.log.ErrorContext(ctx, "modules api: reading the manifest of a module failed", "module", id, "err", err)
		return nil, http.StatusInternalServerError, "internal"
	}
	return m, 0, ""
}

func decodeStrict(body []byte, v any) error {
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return err
	}
	if dec.More() {
		return errors.New("trailing data")
	}
	return nil
}

// switchedOff reports whether capability c of module last went because a
// person switched it off, as far as the audit log goes back.
func (h *Handler) switchedOff(ctx context.Context, module, c string) (bool, error) {
	target := jobTarget(module, false)
	recs, err := h.opts.Audit.List(ctx, audit.Filter{Action: capability.ActionRevoked, TargetType: target.Type, TargetID: target.ID})
	if err != nil {
		return false, fmt.Errorf("modules: read why a capability went: %w", err)
	}
	for _, r := range recs {
		if r.Details["capability"] == c {
			return r.Details["reason"] == capability.ReasonSwitchedOff, nil
		}
	}
	return false, nil
}

// addCapabilities fills in the capabilities of the modules of out and the
// grace period of the takeover.
func (h *Handler) addCapabilities(ctx context.Context, out *listJSON, installed []Status, registered []Registered) error {
	db := h.opts.Store.DB()
	grants, err := capability.Grants(ctx, db)
	if err != nil {
		return err
	}
	grace, err := capability.ReadGrace(ctx, db)
	if err != nil {
		return err
	}
	now := h.opts.Now()
	out.Grandfathered = nonNil(grace.Modules)
	if grace.Active(now) || grace.Lapsed(now) {
		out.CapabilityGrace = &graceJSON{Until: grace.Until.UTC().Format(time.RFC3339), Expired: grace.Lapsed(now), Modules: []string{}}
	}
	reg := make(map[string]Registered, len(registered))
	for _, r := range registered {
		reg[r.ID] = r
	}
	status := make(map[string]Status, len(installed))
	for _, s := range installed {
		status[s.ID] = s
	}
	for i := range out.Modules {
		m := &out.Modules[i]
		r := reg[m.ID]
		m.TooNew = r.TooNew
		m.Capabilities = capabilitiesJSON{Requested: capability.Requested(r.Manifest), Granted: grantsFor(grants[m.ID], m.Publisher),
			Effective: capability.Effective(r.Manifest, grants[m.ID], grace, now)}
		if m.Publisher == "" {
			// A module the supervisor does not run: its grants count as they are.
			m.Capabilities.Granted = grantsFor(grants[m.ID], capability.PublisherProject)
		}
		m.Origin = shownOrigin(status[m.ID], h.opts.Published)
		asked := slices.Contains(m.Capabilities.Requested, manifest.CapabilityOffline)
		works := slices.Contains(m.Capabilities.Effective, manifest.CapabilityOffline)
		switch {
		case !asked || !capability.LegacyOffline(r.Manifest) || slices.Contains(m.Capabilities.Granted, manifest.CapabilityOffline):
		case grace.Active(now) && works:
			m.OfflineHint = "grace"
			out.CapabilityGrace.Modules = append(out.CapabilityGrace.Modules, m.ID)
		case grace.Lapsed(now):
			m.OfflineHint = "lapsed"
			out.CapabilityGrace.Modules = append(out.CapabilityGrace.Modules, m.ID)
		case !grace.Done.IsZero() && !works && m.Origin != ShownProject &&
			(!slices.Contains(grace.Modules, m.ID) || originLost(status[m.ID])):
			// Not the origin if a person switched it off before.
			off, err := h.switchedOff(ctx, m.ID, manifest.CapabilityOffline)
			if err != nil {
				return err
			}
			if !off {
				m.OfflineHint = "not_from_catalog"
			}
		}
	}
	return nil
}
