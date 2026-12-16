package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/stand"
	"github.com/vereinos/vereinos/core/internal/syshealth"
	"github.com/vereinos/vereinos/core/internal/terminal"
	"github.com/vereinos/vereinos/core/internal/transport"
)

// newTransportAPI serves the plan and the release of a transport
// (docs/stand.md, "Transport anwenden"). It plans against the stand
// GET /api/v1/stand serves; its watchers end with stopTransport.
func newTransportAPI(c *core, authz access.Authorizer) (*transport.Handler, error) {
	var sup *modules.Client
	if c.supervisorSocket != "" {
		sup = modules.NewClient(c.supervisorSocket, slog.Default())
	}
	ctx, cancel := context.WithCancel(context.Background())
	opts := transport.Options{
		Audit:       c.audit,
		Store:       c.st,
		Roles:       c.roles,
		Departments: c.departments,
		Groups:      c.groups,
		Base:        ctx,
		CoreUpdate:  c.coreUpdate,
		Refused:     func(code string) { c.health.Record(syshealth.AreaTransport, code) },
		Current: func(ctx context.Context) (stand.Stand, error) {
			s, err := buildStand(ctx, c, sup)
			if errors.Is(err, errSupervisor) {
				return s, fmt.Errorf("%w: %w", transport.ErrSupervisor, err)
			}
			return s, err
		},
	}
	if sup != nil {
		opts.Supervisor = sup
		opts.Confirmations = c.terminal
	}
	h, err := transport.NewHandler(opts, authz)
	if err != nil {
		cancel()
		return nil, err
	}
	c.stopTransport = func() {
		cancel()
		h.Wait()
	}
	return h, nil
}

// confirmedRunner runs what the browser confirmed for a web terminal: a
// transport through the transport API, start, stop and backup through
// the modules API.
func confirmedRunner(mods *modules.Handler, tr *transport.Handler) terminal.RunFunc {
	return func(ctx context.Context, p access.Principal, session string, a terminal.Action) (string, any, int, string) {
		if a.Action == terminal.ActionTransport {
			return tr.RunConfirmed(ctx, p, session, a)
		}
		return mods.RunConfirmed(ctx, p, session, a)
	}
}
