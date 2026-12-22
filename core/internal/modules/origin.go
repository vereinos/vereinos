package modules

import (
	"context"
	"errors"
	"maps"
	"slices"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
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
// takes back nothing. vos-core calls it before it listens and then every
// minute, the handler after every job.
func (h *Handler) ReconcileOrigins(ctx context.Context) {
	sup := h.opts.Supervisor
	if sup == nil {
		return
	}
	h.updates.Lock()
	defer h.updates.Unlock()
	// In this order: a grant or a finished job read here is older than the
	// state of the modules it is compared with.
	all, err := capability.Grants(ctx, h.opts.Store.DB())
	if err != nil {
		h.log.ErrorContext(ctx, "modules api: comparing the capabilities with the origin of the modules failed", "err", err)
		return
	}
	project, tied := map[string]map[string]capability.Grant{}, false
	for id, grants := range all {
		for c, g := range grants {
			if g.Origin != ShownProject {
				continue
			}
			if project[id] == nil {
				project[id] = map[string]capability.Grant{}
			}
			project[id][c] = g
			tied = tied || g.JobID != ""
		}
	}
	if len(project) == 0 {
		return
	}
	var jobs []Job
	if tied {
		if jobs, err = sup.Jobs(ctx); err != nil {
			h.originsUnread(ctx, err)
			return
		}
	}
	mods, err := sup.Modules(ctx)
	if err != nil {
		h.originsUnread(ctx, err)
		return
	}
	h.originsFailed = false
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

// originsUnread logs once per outage that the supervisor did not answer.
// The caller holds h.updates.
func (h *Handler) originsUnread(ctx context.Context, err error) {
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
