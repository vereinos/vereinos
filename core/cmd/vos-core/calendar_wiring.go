package main

import (
	"context"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// wireCalendar mounts the calendar (docs/kalender.md): it builds the
// service unless c has it already, keeps it in c for the daily purge,
// registers the desk source core.calendar and returns the mounts of the
// session API with the feed and of the module endpoint, and the module
// endpoint for the back channel.
func wireCalendar(c *core, deskAPI *desk.Handler) ([]server.Option, http.Handler, error) {
	if c.calendar == nil {
		svc, err := newCalendar(c.st, c.audit, c.roles, c.mods.urls, c.publicURL)
		if err != nil {
			return nil, nil, err
		}
		c.calendar = svc
	}
	svc := c.calendar
	deskAPI.Register(svc.DeskSource())
	api, err := calendar.NewHandler(svc, c.auth)
	if err != nil {
		return nil, nil, err
	}
	moduleAPI, err := calendar.NewModuleHandler(svc, c.oidc)
	if err != nil {
		return nil, nil, err
	}
	return []server.Option{
		server.WithAPI(calendar.Prefix, api),
		server.WithAPI(calendar.ModulePrefix, moduleAPI),
	}, moduleAPI, nil
}

// newCalendar builds the calendar service: its sources are the registered
// OIDC clients, read at every call, so a module set later shows up without
// a restart; a module links only to the address urls returns for it. log
// records the changes of the club events.
func newCalendar(st *store.Store, log *audit.Log, rights calendar.Rights, urls func() map[string]string, publicURL string) (*calendar.Service, error) {
	return calendar.New(calendar.Options{
		Store:      st,
		Audit:      log,
		Rights:     rights,
		Clients:    func(ctx context.Context) ([]oidc.Client, error) { return oidc.ListClients(ctx, st) },
		ModuleURLs: urls,
		PublicURL:  publicURL,
	})
}

// The OIDC provider authenticates modules for the calendar endpoint.
var _ calendar.Clients = (*oidc.Provider)(nil)
