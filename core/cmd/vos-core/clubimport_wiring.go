package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"vereinos.org/vereinos/core/internal/access"
	"vereinos.org/vereinos/core/internal/ai"
	"vereinos.org/vereinos/core/internal/audit"
	"vereinos.org/vereinos/core/internal/capability"
	"vereinos.org/vereinos/core/internal/clubimport"
	"vereinos.org/vereinos/core/internal/importgate"
	"vereinos.org/vereinos/core/internal/modules"
	"vereinos.org/vereinos/core/internal/server"
	"vereinos.org/vereinos/packaging"
)

// newClubImport builds the import of the member list and into the lists of
// modules (docs/import.md).
// It keeps no state besides the store, so the API, the desk and the purge
// each build their own.
func newClubImport(c *core) (*clubimport.Service, error) {
	opts := clubimport.Options{Store: c.st, Members: c.members, Logger: slog.Default()}
	if c.ai != nil {
		opts.Suggester = aiSuggester{c.ai}
	}
	if c.departments != nil {
		opts.Departments = c.departments
	}
	opts.Lists = &clubimport.ListOptions{Identifier: c.auth, Rights: c.roles, Caller: c.moduleCalls, Subjects: c.oidc, Audit: c.audit, Locks: c.importLocks}
	if c.supervisorSocket != "" {
		published, err := capability.ParsePublished(packaging.PublishedModuleDigests)
		if err != nil {
			return nil, fmt.Errorf("published module digests: %w", err)
		}
		opts.Lists.Sources = moduleSources(modules.NewClient(c.supervisorSocket, slog.Default()), published)
	}
	return clubimport.New(opts)
}

// moduleSources returns where every installed module comes from, judged as
// the modules API does (modules.ImportSource), with the longer limit: on a
// slow server the short one could fail every time.
func moduleSources(sup *modules.Client, published map[string]map[string]bool) func(context.Context) (map[string]importgate.Source, error) {
	return func(ctx context.Context) (map[string]importgate.Source, error) {
		mods, err := sup.ModulesSlow(ctx)
		if err != nil {
			return nil, err
		}
		out := make(map[string]importgate.Source, len(mods))
		for _, m := range mods {
			out[m.ID] = modules.ImportSource(m, published)
		}
		return out, nil
	}
}

// aiSuggester is the AI gateway as clubimport.Suggester: the task
// import.mapping, audited as ai.call with the user as actor.
type aiSuggester struct{ svc *ai.Service }

func (a aiSuggester) Status(ctx context.Context) (clubimport.SuggestStatus, error) {
	st, ok, err := a.svc.Get(ctx)
	if err != nil {
		return clubimport.SuggestStatus{}, fmt.Errorf("ai settings: %w", err)
	}
	if !ok || !a.svc.Allowed(ctx, ai.TaskImportMapping) {
		return clubimport.SuggestStatus{}, nil
	}
	return clubimport.SuggestStatus{Available: true, Recipient: st.Recipient, Host: st.Host(), Country: st.Country,
		ThirdCountry: ai.ThirdCountry(st.Country)}, nil
}

func (a aiSuggester) Suggest(ctx context.Context, by audit.Actor, header []string, rows [][]string, headerConfirmed bool, known []string) (clubimport.Mapping, error) {
	m, err := a.svc.SuggestMapping(ctx, by, ai.MappingInput{Header: header, Rows: rows, Known: known, HeaderConfirmed: headerConfirmed})
	switch {
	case err == nil:
		return m, nil
	case errors.Is(err, ai.ErrDisabled):
		return nil, clubimport.ErrSuggestUnavailable
	case errors.Is(err, ai.ErrBusy):
		return nil, clubimport.ErrSuggestBusy
	case errors.Is(err, ai.ErrTimeout):
		return nil, clubimport.ErrSuggestTimeout
	case errors.Is(err, ai.ErrProvider), errors.Is(err, ai.ErrInvalidAnswer), errors.Is(err, ai.ErrTooLarge), errors.Is(err, ai.ErrInvalidInput):
		return nil, clubimport.ErrSuggestFailed
	}
	// The audit entry could not be written; its error names no values.
	return nil, fmt.Errorf("ai suggestion: %w", err)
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
