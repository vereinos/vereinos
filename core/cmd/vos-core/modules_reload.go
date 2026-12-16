package main

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// moduleSnapshot is what the core serves of the modules: the routes of the
// ingress, the app grid of the top bar and the addresses of the module
// surfaces. It never changes; a reload swaps it as a whole, so no request
// sees routes of one state and addresses of another.
type moduleSnapshot struct {
	routes *ingress.Routes
	bar    *topbar.ModuleSet
	// urls are the addresses of the module surfaces by module ID.
	urls map[string]string
	// upstreams are the upstreams of the ingress by module ID; the back
	// channel serves the modules behind a relay (relayedModules).
	upstreams map[string]string
}

// moduleState holds the current snapshot. Proxy, top bar, tiles, calendar,
// notifications and the module overview read it at every request.
type moduleState struct {
	// mu serializes reloads, so two never build on the same old state.
	mu  sync.Mutex
	cur atomic.Pointer[moduleSnapshot]
}

func (s *moduleState) load() *moduleSnapshot      { return s.cur.Load() }
func (s *moduleState) routes() *ingress.Routes    { return s.load().routes }
func (s *moduleState) bar() *topbar.ModuleSet     { return s.load().bar }
func (s *moduleState) urls() map[string]string    { return s.load().urls }
func (s *moduleState) store(next *moduleSnapshot) { s.cur.Store(next) }

// buildSnapshot builds the snapshot of mods; modules of prev that did not
// change keep transport and circuit breaker (ingress.Proxy.Build). A menu
// group the core does not know is reported on logger.
func buildSnapshot(proxy *ingress.Proxy, mods []ingress.Module, prev *ingress.Routes, publicURL string, logger *slog.Logger) (*moduleSnapshot, error) {
	routes, err := proxy.Build(mods, prev)
	if err != nil {
		return nil, err
	}
	bar, err := topbarModules(mods, publicURL)
	if err != nil {
		return nil, err
	}
	set, err := topbar.NewModuleSet(bar, logger)
	if err != nil {
		return nil, err
	}
	urls := make(map[string]string, len(bar))
	for _, m := range bar {
		urls[m.ID] = m.URL
	}
	upstreams := make(map[string]string, len(mods))
	for _, m := range mods {
		upstreams[m.ID] = m.Upstream
	}
	return &moduleSnapshot{routes: routes, bar: set, urls: urls, upstreams: upstreams}, nil
}

// reloadModules reads ingress entries and OIDC clients anew and builds the
// rights catalog and the snapshot completely before it swaps anything: on
// an error the old state stays, never half of it. The catalog goes first,
// so a module that appears in the app grid can already be granted.
// Modules no longer served get their idle connections closed; requests
// still running finish. The OIDC provider reads its clients at every
// request and needs nothing. The back channel follows the new set of
// modules behind a relay.
func (c *core) reloadModules(ctx context.Context) error {
	c.mods.mu.Lock()
	defer c.mods.mu.Unlock()
	logger := slog.Default()
	mods, err := ingress.Load(ctx, c.st, logger)
	if err != nil {
		return fmt.Errorf("reload modules: %w", err)
	}
	manifests, err := oidc.ClientManifests(ctx, c.st, logger)
	if err != nil {
		return fmt.Errorf("reload modules: %w", err)
	}
	cat, err := roles.NewCatalog(fittingModules(manifests, logger)...)
	if err != nil {
		return fmt.Errorf("reload modules: %w", err)
	}
	prev := c.mods.load()
	next, err := buildSnapshot(c.ingress, mods, prev.routes, c.publicURL, logger)
	if err != nil {
		return fmt.Errorf("reload modules: %w", err)
	}
	if err := c.roles.SetCatalog(cat); err != nil {
		return fmt.Errorf("reload modules: %w", err)
	}
	c.mods.store(next)
	prev.routes.Retire(next.routes)
	if c.back != nil {
		c.back.Sync(c.relayedModules(next))
	}
	if c.backTCP != nil {
		c.backTCP.Sync(c.relayedPorts(next))
	}
	logger.InfoContext(ctx, "vos-core: modules reloaded", "served", len(mods), "registered", len(manifests))
	return nil
}
