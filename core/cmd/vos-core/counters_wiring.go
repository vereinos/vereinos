package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/counters"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// newCounters builds the counter service of the top bar (sdk/counters.md),
// registers its chat counter at bar and returns the module endpoint
// (POST /api/v1/module/counters). Modules are the registered OIDC
// clients, read at every request of the bar, so a removed client no
// longer shows its numbers; the button leads to the address the ingress
// serves the module under now. A nil argument is a programming error and
// panics, as topbar.Handler.Register does.
func newCounters(c *core, bar *topbar.Handler) http.Handler {
	if c == nil || bar == nil {
		panic("counters: core and top bar are required")
	}
	s, err := counters.New(counters.Options{
		Store:      c.st,
		Rights:     c.roles,
		Clients:    c.oidc,
		Modules:    func(ctx context.Context) ([]*manifest.Manifest, error) { return registeredManifests(ctx, c.st) },
		ModuleURLs: c.mods.urls,
	})
	if err != nil {
		panic(fmt.Sprintf("counters: %v", err))
	}
	bar.Register(s.Counter())
	return s.ModuleHandler()
}

// The OIDC provider authenticates modules for the counter endpoint.
var _ counters.Clients = (*oidc.Provider)(nil)
