package main

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/modsetup"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newModSetup builds the cache of the setup wizards of the modules
// (provides.setup): the desk source core.modsetup and the module overview
// read it, never a module.
func newModSetup(c *core) *modsetup.Cache {
	return modsetup.New(modsetup.Options{
		Caller:    c.moduleCalls,
		Modules:   func(ctx context.Context) ([]modsetup.Module, error) { return setupModules(ctx, c.st) },
		Disturbed: c.ingress.Disturbed,
	})
}

// setupModules are the registered modules with a valid provides.setup in
// their manifest; one without a route has no upstream and stays unknown.
func setupModules(ctx context.Context, st *store.Store) ([]modsetup.Module, error) {
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		return nil, err
	}
	routes, err := ingress.List(ctx, st)
	if err != nil {
		return nil, err
	}
	up := map[string]string{}
	for _, r := range routes {
		up[r.ModuleID] = r.Upstream
	}
	var out []modsetup.Module
	for _, cl := range clients {
		if cl.Manifest == nil || cl.Manifest.Provides.Setup == nil {
			continue
		}
		out = append(out, modsetup.Module{ID: cl.ID, Name: cl.Manifest.Name, Setup: *cl.Manifest.Provides.Setup, Upstream: up[cl.ID]})
	}
	return out, nil
}
