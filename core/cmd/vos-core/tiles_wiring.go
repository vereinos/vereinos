package main

import (
	"cmp"
	"context"
	"fmt"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/tiles"
)

// newTiles builds the tile data service, registers its source core.tiles
// at d and returns the module endpoint (POST /api/v1/module/tiles).
// Modules are the registered OIDC clients, read at every desk request, so
// a removed client no longer shows its data; a module links only to the
// address the ingress serves it under since the start. A nil argument is
// a programming error and panics, as desk.Handler.Register does.
func newTiles(c *core, d *desk.Handler) http.Handler {
	if c == nil || d == nil {
		panic("tiles: core and desk handler are required")
	}
	urls := map[string]string{}
	for _, m := range c.topbarModules {
		urls[m.ID] = m.URL
	}
	s, err := tiles.New(tiles.Options{
		Store:      c.st,
		Rights:     c.roles,
		Clients:    c.oidc,
		Modules:    func(ctx context.Context) ([]*manifest.Manifest, error) { return registeredManifests(ctx, c.st) },
		ModuleURLs: urls,
	})
	if err != nil {
		panic(fmt.Sprintf("tiles: %v", err))
	}
	d.Register(s.Source())
	return s.ModuleHandler()
}

// registeredManifests returns the valid manifests of the OIDC clients in
// the order of their registration (then by ID).
func registeredManifests(ctx context.Context, st *store.Store) ([]*manifest.Manifest, error) {
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(clients, func(a, b oidc.Client) int { return cmp.Compare(a.CreatedAt.UnixNano(), b.CreatedAt.UnixNano()) })
	out := make([]*manifest.Manifest, 0, len(clients))
	for _, c := range clients {
		if c.Manifest != nil {
			out = append(out, c.Manifest)
		}
	}
	return out, nil
}

// The OIDC provider authenticates modules for the tile endpoint.
var _ tiles.Clients = (*oidc.Provider)(nil)
