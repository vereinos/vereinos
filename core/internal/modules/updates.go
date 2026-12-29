package modules

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/manifest"
)

// ActionUpdateConsented is the audit action of the consent of the
// administration to what an update changes.
const ActionUpdateConsented = "module.update_consented"

// updateRetention is how long a row of module_update_consents waits for
// its update at most; jobs end within an hour.
const updateRetention = 7 * 24 * time.Hour

// pendingUpdate is a row of module_update_consents: an update the core
// started whose manifest it applies once the update succeeded.
type pendingUpdate struct {
	module, version, sha string
	// fromVersion is the version installed when the update started; ""
	// only in rows of older cores, which the version never settles.
	fromVersion string
	// manifest are the bytes the core checked against sha.
	manifest []byte
	// changes are what the administration agreed to, sorted and joined
	// by commas.
	changes   string
	accountID string
	// jobID is "" until the supervisor accepted the job.
	jobID     string
	createdAt time.Time
	// capabilities, only for an update, are the capabilities the
	// administration allowed with it (capability_consent), granted for
	// publisher once it succeeded (applyUpdate).
	capabilities []string
	publisher    string
	// eraseSince, only for a rollback that brings back the data of the
	// module, is when the update it takes back began: the erasures since
	// then are done again once it succeeded. Nil once they are queued.
	eraseSince *time.Time
}

// consentChanges returns the consent of an update request sorted and
// joined by commas, as the audit log and module_update_consents hold it.
func consentChanges(consent []string) string {
	return strings.Join(slices.Sorted(slices.Values(consent)), ",")
}

func (h *Handler) loadUpdate(ctx context.Context, module string) (*pendingUpdate, error) {
	rows, err := h.queryUpdates(ctx, `WHERE module_id = ?`, module)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return &rows[0], nil
}

func (h *Handler) queryUpdates(ctx context.Context, where string, args ...any) ([]pendingUpdate, error) {
	rows, err := h.opts.Store.DB().QueryContext(ctx, `SELECT module_id, version, from_version, manifest_sha256, manifest, changes, account_id, job_id, created_at, erase_since,
			capability_consent, publisher
		FROM module_update_consents `+where+` ORDER BY module_id`, args...)
	if err != nil {
		return nil, fmt.Errorf("modules: read pending updates: %w", err)
	}
	defer rows.Close()
	var out []pendingUpdate
	for rows.Next() {
		var u pendingUpdate
		var created string
		var since sql.NullString
		var caps string
		if err := rows.Scan(&u.module, &u.version, &u.fromVersion, &u.sha, &u.manifest, &u.changes, &u.accountID, &u.jobID, &created, &since,
			&caps, &u.publisher); err != nil {
			return nil, fmt.Errorf("modules: read pending updates: %w", err)
		}
		if caps != "" {
			u.capabilities = strings.Split(caps, ",")
		}
		if u.createdAt, err = time.Parse(time.RFC3339, created); err != nil {
			return nil, fmt.Errorf("modules: pending update of %s: %w", u.module, err)
		}
		if since.Valid {
			t, err := time.Parse(time.RFC3339, since.String)
			if err != nil {
				return nil, fmt.Errorf("modules: pending update of %s: %w", u.module, err)
			}
			u.eraseSince = &t
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("modules: read pending updates: %w", err)
	}
	return out, nil
}

func (h *Handler) insertUpdate(ctx context.Context, u pendingUpdate) error {
	var since any
	if u.eraseSince != nil {
		since = u.eraseSince.UTC().Format(time.RFC3339)
	}
	_, err := h.opts.Store.DB().ExecContext(ctx, `INSERT INTO module_update_consents
		(module_id, version, from_version, manifest_sha256, manifest, changes, account_id, job_id, created_at, erase_since, capability_consent, publisher)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.module, u.version, u.fromVersion, u.sha, u.manifest, u.changes, u.accountID, u.jobID, u.createdAt.UTC().Format(time.RFC3339), since,
		strings.Join(capabilityOrder(u.capabilities), ","), u.publisher)
	if err != nil {
		return fmt.Errorf("modules: store pending update: %w", err)
	}
	return nil
}

func (h *Handler) setUpdateJob(ctx context.Context, module, jobID string) error {
	if _, err := h.opts.Store.DB().ExecContext(ctx, `UPDATE module_update_consents SET job_id = ? WHERE module_id = ?`, jobID, module); err != nil {
		return fmt.Errorf("modules: store the job of a pending update: %w", err)
	}
	return nil
}

func (h *Handler) deleteUpdate(ctx context.Context, module string) error {
	if _, err := h.opts.Store.DB().ExecContext(ctx, `DELETE FROM module_update_consents WHERE module_id = ?`, module); err != nil {
		return fmt.Errorf("modules: delete pending update: %w", err)
	}
	return nil
}

// reserveUpdate stores the row of the update request in, with raw the
// manifest bytes checked against it and from the installed version, for
// the requester rq, and records the consent if there is any. A row the
// module still has is settled first; if it stays, the update answers 409
// busy. On failure it returns status and code; then nothing is stored.
// The caller holds h.updates.
func (h *Handler) reserveUpdate(ctx context.Context, rq requester, in JobRequest, raw []byte, from string) (int, string) {
	old, err := h.loadUpdate(ctx, in.Module)
	if err == nil && old != nil {
		h.settleLocked(ctx, nil)
		old, err = h.loadUpdate(ctx, in.Module)
	}
	switch {
	case err != nil:
		h.log.ErrorContext(ctx, "modules api: reading the pending update failed; the update was not started", "module", in.Module, "err", err)
		return http.StatusInternalServerError, "internal"
	case old != nil:
		h.log.WarnContext(ctx, "modules api: an earlier update of the module is not settled yet; the update was not started", "module", in.Module,
			"version", old.version, "job", old.jobID)
		return http.StatusConflict, "busy"
	}
	u := pendingUpdate{module: in.Module, version: in.Version, fromVersion: from, sha: in.ManifestSHA256, manifest: raw, changes: consentChanges(in.Consent),
		accountID: rq.p.ID, createdAt: h.opts.Now(), capabilities: in.CapabilityConsent, publisher: in.Publisher}
	if err := h.insertUpdate(ctx, u); err != nil {
		h.log.ErrorContext(ctx, "modules api: storing the pending update failed; the update was not started", "module", in.Module, "err", err)
		return http.StatusInternalServerError, "internal"
	}
	if len(in.Consent) == 0 {
		return 0, ""
	}
	details := map[string]string{"via": rq.via, "version": in.Version, "manifest_sha256": in.ManifestSHA256, "changes": u.changes}
	if _, err := h.opts.Audit.Append(ctx, audit.Entry{Actor: audit.Actor{Type: audit.ActorUser, ID: rq.p.ID}, Action: ActionUpdateConsented,
		Target: jobTarget(in.Module, false), Details: details}); err != nil {
		h.log.ErrorContext(ctx, "modules api: recording the consent to an update failed; the update was not started", "module", in.Module, "err", err)
		h.dropUpdate(ctx, in.Module)
		return http.StatusInternalServerError, "internal"
	}
	return 0, ""
}

// dropUpdate deletes the row of module, logging a failure: the row then
// waits for the next settling. The caller holds h.updates.
func (h *Handler) dropUpdate(ctx context.Context, module string) {
	delete(h.applyFailed, module)
	if err := h.deleteUpdate(context.WithoutCancel(ctx), module); err != nil {
		h.log.ErrorContext(ctx, "modules api: deleting a pending update failed; the next settling deletes it", "module", module, "err", err)
	}
}

// SettleUpdates settles the pending updates against the jobs and
// modules of the supervisor; vos-core calls it once at its start.
func (h *Handler) SettleUpdates(ctx context.Context) {
	h.updates.Lock()
	defer h.updates.Unlock()
	h.settleLocked(ctx, nil)
}

// settleUpdates is SettleUpdates with the jobs the supervisor just listed.
func (h *Handler) settleUpdates(ctx context.Context, jobs []Job) {
	h.updates.Lock()
	defer h.updates.Unlock()
	h.settleLocked(ctx, jobs)
}

// settleLocked applies or drops each pending update (docs/supervisor.md,
// "Update mit Zustimmung"): its job succeeded, or the supervisor does not
// know the job and the module runs the version of the row, which is not
// the one it had before, without an unfinished update: the core takes
// over the manifest. Its job failed, or it is older than updateRetention: the row
// goes, the rights stay. Otherwise it waits. jobs nil means it asks the
// supervisor; without an answer only the age counts. The caller holds
// h.updates.
func (h *Handler) settleLocked(ctx context.Context, jobs []Job) {
	ctx = context.WithoutCancel(ctx)
	pending, err := h.queryUpdates(ctx, "")
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: settling the pending updates failed", "err", err)
		return
	}
	if len(pending) == 0 {
		return
	}
	sup := h.opts.Supervisor
	if jobs == nil && sup != nil {
		if jobs, err = sup.Jobs(ctx); err != nil {
			h.log.WarnContext(ctx, "modules api: the jobs of the supervisor are unavailable; pending updates wait", "err", err)
		}
	}
	var mods []Status
	modsRead := false
	installed := func(id string) (Status, bool) {
		if !modsRead && sup != nil {
			modsRead = true
			if mods, err = sup.Modules(ctx); err != nil {
				h.log.WarnContext(ctx, "modules api: the modules of the supervisor are unavailable; pending updates wait", "err", err)
			}
		}
		i := slices.IndexFunc(mods, func(s Status) bool { return s.ID == id })
		if i < 0 {
			return Status{}, false
		}
		return mods[i], true
	}
	now := h.opts.Now()
	for _, u := range pending {
		var job *Job
		if i := slices.IndexFunc(jobs, func(j Job) bool { return u.jobID != "" && j.ID == u.jobID }); i >= 0 &&
			(jobs[i].Action == ActionUpdate || jobs[i].Action == ActionRollback) && jobs[i].Module == u.module {
			job = &jobs[i]
		}
		switch {
		case job != nil && job.State == JobSucceeded:
			h.applyUpdate(ctx, u)
			continue
		case job != nil && job.State == JobFailed:
			h.log.InfoContext(ctx, "modules api: the update failed; the module keeps its rights", "module", u.module, "version", u.version, "code", job.Code)
			h.settleAddressConsent(ctx, u.module, u.jobID, false)
			h.dropUpdate(ctx, u.module)
			continue
		case job == nil:
			if s, ok := installed(u.module); ok && s.Version == u.version && u.fromVersion != "" && u.fromVersion != u.version && s.Update == "" {
				h.applyUpdate(ctx, u)
				continue
			}
		}
		if now.Sub(u.createdAt) > updateRetention {
			h.log.WarnContext(ctx, "modules api: the update did not end within 7 days; the module keeps its rights", "module", u.module, "version", u.version)
			h.settleAddressConsent(ctx, u.module, u.jobID, false)
			h.dropUpdate(ctx, u.module)
		}
	}
}

// applyUpdate hands the stored manifest of u to the provisioner and
// deletes the row; on failure the row stays for the next settling. A
// rollback with data first queues the erasures since its update began
// again (replayErasures).
func (h *Handler) applyUpdate(ctx context.Context, u pendingUpdate) {
	if !h.replayErasures(ctx, u) {
		return
	}
	m, err := manifest.Parse(u.manifest)
	switch {
	case err != nil:
	case m.ID != u.module || m.Version != u.version || ManifestSHA256(u.manifest) != u.sha:
		err = errors.New("the stored manifest is not the one agreed to")
	default:
		// The new code runs already: what was allowed another publisher goes
		// before its manifest takes effect.
		h.dropForeignGrants(ctx, u)
		err = h.dropForeignImportConsents(ctx, u)
	}
	if err == nil && h.opts.Provisioner != nil {
		err = h.opts.Provisioner.UpdateManifest(ctx, audit.Actor{Type: audit.ActorUser, ID: u.accountID}, m)
	}
	if err != nil {
		// Settling runs with every poll of the jobs: an error that stays
		// is logged once per row, the retries below that.
		level := slog.LevelError
		if h.applyFailed[u.module] == u.sha {
			level = slog.LevelDebug
		}
		h.applyFailed[u.module] = u.sha
		h.log.Log(ctx, level, "modules api: taking over the manifest of an updated module failed; trying again with the next settling", "module", u.module,
			"version", u.version, "manifest_sha256", u.sha, "err", err)
		return
	}
	h.log.InfoContext(ctx, "modules api: took over the manifest of an updated module", "module", u.module, "version", u.version, "manifest_sha256", u.sha)
	if needsAddress(m) {
		h.settleAddressConsent(ctx, u.module, u.jobID, true)
	} else {
		h.dropAddressConsent(ctx, u.module)
	}
	h.grantUpdateCapabilities(ctx, u)
	h.dropUpdate(ctx, u.module)
}

// replayErasures queues the erasures since u.eraseSince again and clears
// eraseSince in one transaction, then carries them out at once in the
// background; a failure of that is logged, the next start of the core
// carries them out. It reports false if queueing failed: the row then stays for the next
// settling.
func (h *Handler) replayErasures(ctx context.Context, u pendingUpdate) bool {
	if u.eraseSince == nil || h.opts.QueueReplays == nil {
		return true
	}
	by := audit.Actor{Type: audit.ActorUser, ID: u.accountID}
	err := h.opts.Store.Tx(ctx, func(tx *sql.Tx) error {
		if err := h.opts.QueueReplays(ctx, tx, by, u.module, *u.eraseSince); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, `UPDATE module_update_consents SET erase_since = NULL WHERE module_id = ?`, u.module)
		return err
	})
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: queueing the erasures undone by a rollback failed; trying again with the next settling", "module", u.module, "err", err)
		return false
	}
	h.log.InfoContext(ctx, "modules api: queued the erasures undone by a rollback again", "module", u.module, "since", u.eraseSince.UTC().Format(time.RFC3339))
	if h.opts.RunReplays != nil {
		// Not under h.updates: erasures that hang in a module must not
		// hold up settling and the start of updates.
		h.replays.Add(1)
		go func() {
			defer h.replays.Done()
			h.replaying.Lock()
			defer h.replaying.Unlock()
			rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), replayTimeout)
			defer cancel()
			if err := h.opts.RunReplays(rctx); err != nil {
				h.log.ErrorContext(rctx, "modules api: carrying out the erasures undone by a rollback failed; the next start of the core does them", "module", u.module, "err", err)
			}
		}()
	}
	return true
}

// replayTimeout bounds carrying out the erasures undone by a rollback.
const replayTimeout = 10 * time.Minute
