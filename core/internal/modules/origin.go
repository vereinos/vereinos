package modules

import (
	"cmp"
	"context"
	"errors"
	"maps"
	"slices"
	"sync"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/importgate"
)

// Origins of an installed module as the supervisor stores and reports them
// (Status.Origin); "" when it stored none.
const (
	// OriginCatalog: from the catalog, the image checked by its digest.
	OriginCatalog = "catalog"
	// OriginManual: installed by hand on the server.
	OriginManual = "manual"
	// OriginUnverified: from a catalog, but the image was not checked.
	OriginUnverified = "unverified"
)

// Origins of a module in the answer of Prefix ("origin"): what the pages
// may say about where the installed version comes from. A capability keeps
// the one it was allowed for (module_capability_grants.origin).
const (
	// ShownProject: from the catalog of the project.
	ShownProject = capability.OriginProject
	// ShownPublisher: from the catalog of another publisher.
	ShownPublisher = "publisher"
	// ShownManual: installed by hand on the server.
	ShownManual = "manual"
	// ShownUnknown: VereinOS cannot check where it comes from.
	ShownUnknown = "unknown"
)

func storedOrigin(s string) string {
	switch s {
	case "", OriginCatalog, OriginManual, OriginUnverified:
		return s
	}
	return OriginUnverified
}

// shownOrigin is the origin of s for people. Only a module without a
// stored origin (installed before the supervisor stored one) counts by its
// digest: published are the images the project is known to have published,
// by module. A stored origin always wins over the digest.
func shownOrigin(s Status, published map[string]map[string]bool) string {
	switch {
	case s.Publisher == "":
		return ShownUnknown
	case s.Publisher != PublisherVereinOS:
		return ShownPublisher
	case s.Origin == OriginCatalog, s.Origin == "" && published[s.ID][s.Digest]:
		return ShownProject
	case s.Origin == OriginManual:
		return ShownManual
	}
	return ShownUnknown
}

func validShownOrigin(s string) bool {
	return s == ShownProject || s == ShownPublisher || s == ShownManual || s == ShownUnknown
}

// catalogOrigin is the origin of a module an install or update takes from
// the catalog of publisher.
func catalogOrigin(publisher string) string {
	if publisher == PublisherVereinOS {
		return ShownProject
	}
	return ShownPublisher
}

// originLost reports whether the supervisor says that s does not come
// from a checked image of the catalog. No stored origin (installed before
// the supervisor stored one) says nothing.
func originLost(s Status) bool {
	return s.Origin == OriginManual || s.Origin == OriginUnverified
}

// ReconcileOrigins takes back the capabilities allowed for a module of
// the project catalog (also those of the takeover) whose installed version
// no longer comes from there: replaced by hand on the server, taken back
// to such a version, or a core.db restored next to one. The person who
// allowed them saw the calm dialog, not the warning. It records
// module.capability_revoked and builds the ingress again. Without an
// answer of the supervisor, and for a module without a stored origin, it
// takes back nothing. It also takes back the consents for import lists of a
// module from another publisher or origin (reconcileImportConsents).
// vos-core calls it before it listens, the handler after every job; ReconcileOriginsSlow
// follows every minute.
func (h *Handler) ReconcileOrigins(ctx context.Context) {
	if h.opts.Supervisor != nil {
		h.reconcile(ctx, h.opts.Supervisor.Modules)
	}
}

// ReconcileOriginsSlow is ReconcileOrigins with the longer limit of
// ModulesSlow: on a slow server the short one could fail every time.
func (h *Handler) ReconcileOriginsSlow(ctx context.Context) {
	if h.opts.Supervisor != nil {
		h.reconcile(ctx, h.opts.Supervisor.ModulesSlow)
	}
}

// reconcile compares capabilities and consents with one answer of the
// supervisor, asked at most once and only if there is something to compare.
func (h *Handler) reconcile(ctx context.Context, modules func(context.Context) ([]Status, error)) {
	// Before the answer, so that no consent compared is newer than it.
	consents, err := importgate.Consents(ctx, h.opts.Store.DB())
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: comparing the consents for import lists with the publishers failed", "err", err)
	}
	asked := false
	var failed error
	note := func(err error) {
		asked = true
		failed = cmp.Or(failed, err)
	}
	once := sync.OnceValues(func() ([]Status, error) {
		mods, err := modules(ctx)
		note(err)
		return mods, err
	})
	h.reconcileOrigins(ctx, once, func() ([]Job, error) {
		jobs, err := h.opts.Supervisor.Jobs(ctx)
		note(err)
		return jobs, err
	})
	h.reconcileImportConsents(ctx, consents, once)
	// Only after both: one answer must not hide that the other failed, else
	// the warning comes back every minute.
	switch {
	case failed != nil:
		h.originsUnread(ctx, failed)
	case asked:
		h.updates.Lock()
		h.originsFailed = false
		h.updates.Unlock()
	}
}

func (h *Handler) reconcileOrigins(ctx context.Context, modules func() ([]Status, error), listJobs func() ([]Job, error)) {
	// In this order: a grant or a finished job read here is older than the
	// state of the modules it is compared with. The supervisor is asked
	// without h.updates, so a slow answer holds up no install or consent.
	before, tied, err := h.projectGrants(ctx)
	if err != nil || len(before) == 0 {
		return
	}
	var jobs []Job
	if tied {
		if jobs, err = listJobs(); err != nil {
			return
		}
	}
	mods, err := modules()
	if err != nil {
		return
	}
	h.updates.Lock()
	defer h.updates.Unlock()
	// A grant that changed meanwhile may be newer than the answer; the
	// next comparison looks at it.
	project, _, err := h.projectGrants(ctx)
	if err != nil {
		return
	}
	for id, grants := range project {
		maps.DeleteFunc(grants, func(c string, g capability.Grant) bool { return before[id][c] != g })
	}
	by := audit.Actor{Type: audit.ActorSystem, ID: "modules"}
	revoked := false
	for _, s := range mods {
		if !originLost(s) {
			continue
		}
		for _, c := range capabilityOrder(slices.Collect(maps.Keys(project[s.ID]))) {
			// An install from the catalog still replaces the module that
			// the supervisor reports.
			if job := project[s.ID][c].JobID; job != "" &&
				slices.ContainsFunc(jobs, func(j Job) bool { return j.ID == job && j.State == JobRunning }) {
				continue
			}
			revoked = true
			if err := h.revokeGrants(ctx, by, s.ID, capability.ReasonOriginChanged, "capability = ? AND origin = ?", c, ShownProject); err != nil {
				h.log.ErrorContext(ctx, "modules api: taking back a capability of a module that no longer comes from the catalog failed", "module", s.ID, "capability", c, "err", err)
				continue
			}
			h.log.WarnContext(ctx, "modules api: took back a capability: the module no longer comes from the catalog of VereinOS", "module", s.ID, "capability", c, "origin", s.Origin)
		}
	}
	if revoked {
		h.reload(ctx)
	}
}

// projectGrants returns the grants for modules of the project catalog, by
// module and capability; tied reports that one waits for its job.
func (h *Handler) projectGrants(ctx context.Context) (project map[string]map[string]capability.Grant, tied bool, err error) {
	project, err = capability.Grants(ctx, h.opts.Store.DB())
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: comparing the capabilities with the origin of the modules failed", "err", err)
		return nil, false, err
	}
	for id, grants := range project {
		maps.DeleteFunc(grants, func(_ string, g capability.Grant) bool { return g.Origin != ShownProject })
		for _, g := range grants {
			tied = tied || g.JobID != ""
		}
		if len(grants) == 0 {
			delete(project, id)
		}
	}
	return project, tied, nil
}

// originsUnread logs once per outage that the supervisor did not answer.
func (h *Handler) originsUnread(ctx context.Context, err error) {
	h.updates.Lock()
	defer h.updates.Unlock()
	if !h.originsFailed && !errors.Is(err, context.Canceled) {
		h.originsFailed = true
		h.log.WarnContext(ctx, "modules api: the origin of the modules is unavailable; their capabilities stay until the supervisor answers", "err", err)
	}
}

// originsDiffer reports whether installed has a module with a capability
// that ReconcileOrigins would look at.
func (h *Handler) originsDiffer(ctx context.Context, installed []Status) bool {
	if !slices.ContainsFunc(installed, originLost) {
		return false
	}
	all, err := capability.Grants(ctx, h.opts.Store.DB())
	if err != nil {
		return false // addCapabilities reports it
	}
	return slices.ContainsFunc(installed, func(s Status) bool {
		if !originLost(s) {
			return false
		}
		for _, g := range all[s.ID] {
			if g.Origin == ShownProject {
				return true
			}
		}
		return false
	})
}
