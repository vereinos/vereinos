package main

import (
	"context"
	"log/slog"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/clubimport"
	"codeberg.org/oerm/vereinos/core/internal/server"
)

// newClubImport builds the import of the member list (docs/import.md).
// It keeps no state besides the store, so the API, the desk and the purge
// each build their own.
func newClubImport(c *core) (*clubimport.Service, error) {
	return clubimport.New(clubimport.Options{Store: c.st, Members: c.members, Logger: slog.Default()})
}

// wireClubImport serves the import API.
func wireClubImport(c *core, authz access.Authorizer) ([]server.Option, error) {
	s, err := newClubImport(c)
	if err != nil {
		return nil, err
	}
	api, err := clubimport.NewHandler(s, authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{server.WithAPI(clubimport.Prefix, api)}, nil
}

// clubImportPurgeJob deletes wizard states older than 90 days; the purge
// loop runs it at once at every start of the core.
func clubImportPurgeJob(c *core) purgeJob {
	return purgeJob{"import wizard", func(ctx context.Context) error {
		s, err := newClubImport(c)
		if err != nil {
			return err
		}
		_, err = s.Purge(ctx)
		return err
	}}
}
