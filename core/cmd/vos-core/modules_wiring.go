package main

import (
	"context"
	"log/slog"
	"net/http"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/modules"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
)

// newModulesAPI builds /api/v1/modules: the modules of the supervisor (if
// supervisor_socket is set) joined with the OIDC clients, the addresses
// the ingress serves since the start and its circuit breakers; and the
// catalog and jobs of the supervisor, recorded in the audit log.
func newModulesAPI(c *core, authz access.Authorizer) (http.Handler, error) {
	urls := map[string]string{}
	for _, m := range c.topbarModules {
		urls[m.ID] = m.URL
	}
	opts := modules.Options{
		Registered: func(ctx context.Context) ([]modules.Registered, error) { return registeredModules(ctx, c) },
		URLs:       urls,
		Disturbed:  c.ingress.Disturbed,
		Audit:      c.audit,
	}
	if c.supervisorSocket != "" {
		opts.Supervisor = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	return modules.NewHandler(opts, authz)
}

// registeredModules lists the OIDC clients with name and version from
// their manifest, read at every request like the tiles do.
func registeredModules(ctx context.Context, c *core) ([]modules.Registered, error) {
	clients, err := oidc.ListClients(ctx, c.st)
	if err != nil {
		return nil, err
	}
	out := make([]modules.Registered, 0, len(clients))
	for _, cl := range clients {
		r := modules.Registered{ID: cl.ID}
		if cl.Manifest != nil {
			r.Name, r.Version = cl.Manifest.Name, cl.Manifest.Version
		}
		out = append(out, r)
	}
	return out, nil
}
