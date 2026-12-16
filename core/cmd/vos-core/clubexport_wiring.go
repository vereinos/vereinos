package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/clubexport"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newClubExport builds the export of members, roles, role assignments,
// departments, department memberships, groups, group members, club events
// and the kinds of data of the modules (docs/export.md). It keeps no state besides the store, so
// the API, the desk and the purge each build their own. Without a calendar
// (tests) the club events are left out.
func newClubExport(c *core) (*clubexport.Service, error) {
	opts := clubexport.Options{Store: c.st, Members: c.members, Roles: c.roles, Audit: c.audit, Logger: slog.Default(),
		Modules: func(ctx context.Context) ([]clubexport.Module, error) { return clubExportModules(ctx, c.st) },
		Caller:  c.moduleCalls, Subjects: c.oidc}
	if c.calendar != nil {
		opts.Calendar = c.calendar
	}
	if c.departments != nil {
		opts.Departments = c.departments
	}
	if c.groups != nil {
		opts.Groups = c.groups
	}
	return clubexport.New(opts)
}

// newModuleCaller calls /vos/* of the modules with call tokens of the
// OIDC signing key, which oidc.New has made by now.
func newModuleCaller(st *store.Store, publicURL string, key []byte) (*modcall.Client, error) {
	signer, err := oidc.NewCallSigner(context.Background(), st, oidc.CallSignerOptions{PublicURL: publicURL, Key: key})
	if err != nil {
		return nil, fmt.Errorf("module calls: %w", err)
	}
	return modcall.New(signer, modcall.Options{Logger: slog.Default()}), nil
}

// clubExportModules are the registered modules with provides.exports in
// their manifest; one without a route to its upstream is not active.
func clubExportModules(ctx context.Context, st *store.Store) ([]clubexport.Module, error) {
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
	var out []clubexport.Module
	for _, c := range clients {
		if c.Manifest == nil || len(c.Manifest.Provides.Exports) == 0 {
			continue
		}
		out = append(out, clubexport.Module{ID: c.ID, Name: c.Manifest.Name, Upstream: up[c.ID], Exports: c.Manifest.Provides.Exports})
	}
	return out, nil
}

// wireClubExport serves the export API; it runs after wireCalendar.
func wireClubExport(c *core, authz access.Authorizer) ([]server.Option, error) {
	s, err := newClubExport(c)
	if err != nil {
		return nil, err
	}
	api, err := clubexport.NewHandler(s, c.auth, authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{server.WithAPI(clubexport.Prefix, api)}, nil
}

// clubExportPurgeJob deletes wizard states older than 90 days; the purge
// loop runs it at once at every start of the core.
func clubExportPurgeJob(c *core) purgeJob {
	return purgeJob{"export wizard", func(ctx context.Context) error {
		s, err := newClubExport(c)
		if err != nil {
			return err
		}
		_, err = s.Purge(ctx)
		return err
	}}
}
