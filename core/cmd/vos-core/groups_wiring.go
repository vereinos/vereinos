package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/departments"
	"github.com/vereinos/vereinos/core/internal/groups"
	"github.com/vereinos/vereinos/core/internal/guests"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/rolereach"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// groupResolver tells roles which members are in which group (package
// groups), so roles does not import groups.
type groupResolver struct{}

func (groupResolver) GroupsOfMember(ctx context.Context, q roles.Querier, memberID, day string) ([]string, error) {
	return groups.GroupsOfMember(ctx, q, memberID, day)
}

func (groupResolver) MembersOf(ctx context.Context, q roles.Querier, groupID, day string) ([]string, error) {
	return groups.MembersOf(ctx, q, groupID, day)
}

func (groupResolver) MembersReached(ctx context.Context, q roles.Querier, groupID, day string) ([]string, error) {
	return groups.MembersReached(ctx, q, groupID, day)
}

// wireRoleGroups gives roles the groups of members. It returns the
// checker of part 3 (package rolereach) for the leave guard, the account
// checks of auth and wireReachGuards.
func wireRoleGroups(r *roles.Service) (*rolereach.Checker, error) {
	r.SetGroupRoles(groupResolver{})
	return rolereach.New(r)
}

// wireReachGuards sets the guards on the writes of memberships, structure
// and groups. First nobody gains a role through them that they could not
// assign (rolereach); then, in the same transaction, the open guest links
// of everyone who lost core.guests.invite through them are revoked
// (guests.Service.RightsChangedTx), with the account by as actor.
func wireReachGuards(reach *rolereach.Checker, d *departments.Service, g *groups.Service, gs *guests.Service) {
	membership, structure, group := reach.MembershipGuard(), reach.StructureGuard(), reach.GroupGuard()
	d.SetMembershipGuard(func(ctx context.Context, tx *sql.Tx, by, memberID string, before, after []departments.Membership) error {
		if err := membership(ctx, tx, by, memberID, before, after); err != nil {
			return err
		}
		return gs.RightsChangedTx(ctx, tx, userActor(by))
	})
	d.SetStructureGuard(func(ctx context.Context, tx *sql.Tx, by string, ch departments.StructureChange) error {
		if err := structure(ctx, tx, by, ch); err != nil {
			return err
		}
		return gs.RightsChangedTx(ctx, tx, userActor(by))
	})
	g.SetGroupGuard(func(ctx context.Context, tx *sql.Tx, by string, ch groups.GroupChange) error {
		if err := group(ctx, tx, by, ch); err != nil {
			return err
		}
		return gs.RightsChangedTx(ctx, tx, userActor(by))
	})
}

func userActor(id string) audit.Actor { return audit.Actor{Type: audit.ActorUser, ID: id} }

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
