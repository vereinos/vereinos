package main

import (
	"context"
	"errors"
	"fmt"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/dataexport"
	"codeberg.org/oerm/vereinos/core/internal/groups"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// newGroups builds the groups of members and gives the member register its
// group filter, so members does not import groups.
func newGroups(st *store.Store, log *audit.Log, m *members.Service) (*groups.Service, error) {
	g, err := groups.New(st, log)
	if err != nil {
		return nil, err
	}
	m.SetGroupFilter(groupFilter(g))
	return g, nil
}

func groupFilter(g *groups.Service) members.GroupFilter {
	return func(ctx context.Context, id string) ([]string, error) {
		ids, err := g.MemberIDs(ctx, id)
		if errors.Is(err, groups.ErrNotFound) {
			return nil, fmt.Errorf("%w: %w", members.ErrUnknownGroup, err)
		}
		return ids, err
	}
}

// wireGroups mounts the API of groups and the groups of a member, a path
// below the member API.
func wireGroups(g *groups.Service, authz access.Authorizer) ([]server.Option, error) {
	api, err := groups.NewHandler(g, authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{
		server.WithAPI(groups.Prefix, api),
		server.WithAPI(groups.MemberPrefix, api),
	}, nil
}

// groupsSection is core/groups.json of the access report: the manual
// groups of the member with the time it was added and the rule groups
// that include it today.
func groupsSection(g *groups.Service) dataexport.Section {
	return dataexport.Section{Name: "groups", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		if p.MemberID == "" {
			return nil, nil, nil
		}
		e, err := g.ExportOf(ctx, p.MemberID)
		return e, nil, err
	}}
}

// The report counts the groups.
var _ dataexport.Counted = (*groups.Export)(nil)
