package main

import (
	"context"
	"log/slog"
	"time"

	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/version"
	"vereinos.org/vereinos/packaging"
)

// takeoverInterval is how often the core tries the takeover of the
// offline mode again while the supervisor does not answer.
const takeoverInterval = time.Minute

// originInterval is how often the core compares the capabilities allowed
// for modules of the project catalog with where they come from now: how
// long one stays after a module was replaced by hand on the server.
const originInterval = time.Minute

// runOrigins calls ReconcileOriginsSlow every interval until ctx ends; serve
// has called ReconcileOrigins once before it listens.
func (c *core) runOrigins(ctx context.Context, interval time.Duration) {
	tick := time.NewTicker(interval)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			c.modulesAPI.ReconcileOriginsSlow(ctx)
		}
	}
}

// startTakeover writes the mark of the takeover at the first start of a
// core with it (package capability), before the ingress is built, so the
// grace period applies from the first request on.
func startTakeover(ctx context.Context, st *store.Store, log *audit.Log) error {
	return (&capability.Takeover{Store: st, Audit: log, CoreVersion: version.Version, Now: time.Now}).Start(ctx)
}

// newTakeover asks the supervisor of supervisorSocket for the installed
// modules. Without a supervisor nothing is installed from the catalog:
// the takeover ends at once and grants nothing. It runs in the background
// (runTakeover), so it gives a slow server the longer limit.
func newTakeover(st *store.Store, log *audit.Log, supervisorSocket string) (*capability.Takeover, error) {
	pub, err := capability.ParsePublished(packaging.PublishedModuleDigests)
	if err != nil {
		return nil, err
	}
	var client *modules.Client
	if supervisorSocket != "" {
		client = modules.NewClient(supervisorSocket, slog.Default())
	}
	return &capability.Takeover{Store: st, Audit: log, CoreVersion: version.Version, Published: pub, Now: time.Now,
		Modules: func(ctx context.Context) ([]capability.Installed, error) {
			if client == nil {
				return nil, nil
			}
			list, err := client.ModulesSlow(ctx)
			if err != nil {
				return nil, err
			}
			out := make([]capability.Installed, 0, len(list))
			for _, m := range list {
				out = append(out, capability.Installed{ID: m.ID, Publisher: m.Publisher, Digest: m.Digest})
			}
			return out, nil
		}}, nil
}

// runTakeover tries the takeover at once and then every
// takeoverInterval until it is done, and builds the ingress again when
// effective capabilities changed (takeover, end of the grace period).
func (c *core) runTakeover(ctx context.Context, t *capability.Takeover) {
	tick := time.NewTicker(takeoverInterval)
	defer tick.Stop()
	for {
		changed, err := t.Step(ctx)
		if err != nil {
			slog.ErrorContext(ctx, "vos-core: the takeover of the offline mode failed; trying again", "err", err)
		}
		if changed {
			if err := c.reloadModules(ctx); err != nil {
				slog.ErrorContext(ctx, "vos-core: building the ingress after the takeover failed", "err", err)
			}
		}
		g, err := capability.ReadGrace(ctx, c.st.DB())
		if err == nil && g.Present && !g.Done.IsZero() {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
