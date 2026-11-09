package main

import (
	"context"
	"log/slog"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/clubexport"
	"codeberg.org/oerm/vereinos/core/internal/server"
)

// newClubExport builds the export of members, roles and role assignments
// (docs/export.md).
// It keeps no state besides the store, so the API, the desk and the purge
// each build their own.
func newClubExport(c *core) (*clubexport.Service, error) {
	return clubexport.New(clubexport.Options{Store: c.st, Members: c.members, Roles: c.roles, Audit: c.audit, Logger: slog.Default()})
}

// wireClubExport serves the export API.
func wireClubExport(c *core, authz access.Authorizer) ([]server.Option, error) {
	s, err := newClubExport(c)
	if err != nil {
		return nil, err
	}
	api, err := clubexport.NewHandler(s, authz)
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
