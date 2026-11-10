package main

import (
	"context"
	"errors"

	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/club"
	"codeberg.org/oerm/vereinos/core/internal/mcp"
	"codeberg.org/oerm/vereinos/core/internal/roles"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/version"
)

// newMCP builds the MCP gateway (docs/mcp.md) on the services of c.
func newMCP(c *core) (*mcp.Service, error) {
	return mcp.New(c.st, c.audit, mcp.Options{
		PublicURL: c.publicURL,
		Sessions:  c.auth,
		Accounts:  mcpAccounts{c.auth},
		Rights:    c.roles,
		Members:   c.members,
		ClubName:  clubName(c.club),
		Version:   version.Version,
	})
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

// The roles service tells the gateway the rights of an account.
var _ mcp.Rights = (*roles.Service)(nil)
