package main

import (
	"context"
	"errors"

	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/mcp"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/version"
)

// newMCP builds the MCP gateway (docs/mcp.md) on the services of c; a
// service c lacks leaves its tool out.
func newMCP(c *core) (*mcp.Service, error) {
	opts := mcp.Options{
		PublicURL: c.publicURL,
		Sessions:  c.auth,
		Accounts:  mcpAccounts{c.auth},
		Rights:    c.roles,
		Members:   c.members,
		ClubName:  clubName(c.club),
		Version:   version.Version,
		Modules:   func(ctx context.Context) ([]mcp.Module, error) { return mcpModules(ctx, c.st) },
		Caller:    c.moduleCalls,
		Subjects:  c.oidc,
	}
	if c.calendar != nil {
		opts.Calendar = c.calendar
	}
	if c.notify != nil && c.inbox != nil {
		opts.Unread = mcpUnread{c.notify, c.inbox}
	}
	return mcp.New(c.st, c.audit, opts)
}

// mcpModules are the registered modules with provides.tools in their
// manifest; one without a route to its upstream is not active.
func mcpModules(ctx context.Context, st *store.Store) ([]mcp.Module, error) {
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
	var out []mcp.Module
	for _, c := range clients {
		if c.Manifest == nil || len(c.Manifest.Provides.Tools) == 0 {
			continue
		}
		out = append(out, mcp.Module{ID: c.ID, Name: c.Manifest.Name, Upstream: up[c.ID], Tools: c.Manifest.Provides.Tools})
	}
	return out, nil
}

func clubName(svc *club.Service) func(ctx context.Context) (string, error) {
	return func(ctx context.Context) (string, error) {
		cl, err := svc.Get(ctx)
		return cl.Name, err
	}
}

// mcpAPIs mounts the gateway: the endpoint with the OAuth endpoints below
// it, both metadata documents and the APIs of the consent page and the
// connection list.
func mcpAPIs(m *mcp.Service) []server.Option {
	h := m.Handler()
	return []server.Option{
		server.WithAPI(mcp.Path, h),
		server.WithAPI(mcp.ResourceMetadataPath, h),
		server.WithAPI(mcp.AuthServerMetadataPath, h),
		server.WithAPI(mcp.RequestsPrefix, h),
		server.WithAPI(mcp.ConnectionsPrefix, h),
	}
}

// mcpPurgeJob deletes expired codes, requests, tokens and connections.
func mcpPurgeJob(m *mcp.Service) purgeJob {
	return purgeJob{"mcp codes, tokens and connections", func(ctx context.Context) error { _, err := m.PurgeExpired(ctx); return err }}
}

// mcpAccounts tells the gateway display name and lock state of an
// account, without mcp importing auth.
type mcpAccounts struct{ a *auth.Service }

var _ mcp.Accounts = mcpAccounts{}

func (m mcpAccounts) Account(ctx context.Context, id string) (mcp.Account, error) {
	acc, err := m.a.Account(ctx, id)
	if errors.Is(err, auth.ErrNotFound) {
		return mcp.Account{}, mcp.ErrNoAccount
	}
	if err != nil {
		return mcp.Account{}, err
	}
	return mcp.Account{Name: acc.DisplayName, Active: !acc.Disabled()}, nil
}

// mcpUnread counts the unread notifications and unopened documents of an
// account for the tool my_unread.
type mcpUnread struct {
	n *notify.Service
	i *inbox.Service
}

var _ mcp.Unread = mcpUnread{}

func (m mcpUnread) UnreadNotifications(ctx context.Context, accountID string) (int, error) {
	return m.n.UnreadCount(ctx, accountID)
}

func (m mcpUnread) UnopenedDocuments(ctx context.Context, accountID string) (int, error) {
	return m.i.UnopenedCount(ctx, accountID)
}

// The calendar tells the gateway the events of an account.
var _ mcp.Calendar = (*calendar.Service)(nil)

// The roles service tells the gateway the rights of an account.
var _ mcp.Rights = (*roles.Service)(nil)
