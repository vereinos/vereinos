package main

import (
	"context"

	"codeberg.org/oerm/vereinos/core/internal/calendar"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/topbar"
)

// wireCalendar builds the calendar (docs/kalender.md), keeps the service in
// c for the daily purge, registers the desk source core.calendar and
// returns the mounts of the session API with the feed and of the module
// endpoint.
func wireCalendar(c *core, deskAPI *desk.Handler) ([]server.Option, error) {
	svc, err := newCalendar(c.st, c.roles, c.topbarModules, c.publicURL)
	if err != nil {
		return nil, err
	}
	c.calendar = svc
	deskAPI.Register(svc.DeskSource())
	api, err := calendar.NewHandler(svc, c.auth)
	if err != nil {
		return nil, err
	}
	moduleAPI, err := calendar.NewModuleHandler(svc, c.oidc)
	if err != nil {
		return nil, err
	}
	return []server.Option{
		server.WithAPI(calendar.Prefix, api),
		server.WithAPI(calendar.ModulePrefix, moduleAPI),
	}, nil
}

// newCalendar builds the calendar service: its sources are the registered
// OIDC clients, read at every call, so a module set later shows up without
// a restart; a module links only to the address the ingress serves it
// under since the start.
func newCalendar(st *store.Store, rights calendar.Rights, mods []topbar.Module, publicURL string) (*calendar.Service, error) {
	urls := map[string]string{}
	for _, m := range mods {
		urls[m.ID] = m.URL
	}
	return calendar.New(calendar.Options{
		Store:      st,
		Rights:     rights,
		Clients:    func(ctx context.Context) ([]oidc.Client, error) { return oidc.ListClients(ctx, st) },
		ModuleURLs: urls,
		PublicURL:  publicURL,
	})
}

// The OIDC provider authenticates modules for the calendar endpoint.
var _ calendar.Clients = (*oidc.Provider)(nil)
