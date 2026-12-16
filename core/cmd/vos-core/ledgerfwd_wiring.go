package main

import (
	"context"
	"fmt"
	"net/http"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/ingress"
	"github.com/vereinos/vereinos/core/internal/ledgerfwd"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newLedgerFwd forwards the booking suggestions of the modules with
// provides.ledger to modules with core.ledger.read
// (GET /api/v1/module/ledger…). It serves modules over the back channel
// only (newBackHandler). A nil core is a programming error and panics,
// as newHelperDir does.
func newLedgerFwd(c *core) http.Handler {
	if c == nil {
		panic("ledgerfwd: core is required")
	}
	h, err := ledgerfwd.New(ledgerfwd.Options{
		Clients:   c.oidc,
		Sources:   func(ctx context.Context) ([]ledgerfwd.Source, error) { return ledgerSources(ctx, c.st) },
		Disturbed: c.ingress.Disturbed,
		Caller:    c.moduleCalls,
		Audit:     c.audit,
	})
	if err != nil {
		panic(fmt.Sprintf("ledgerfwd: %v", err))
	}
	return h
}

// ledgerSources are the registered modules with provides.ledger in their
// stored manifest; one without a route has no upstream and is not active.
func ledgerSources(ctx context.Context, st *store.Store) ([]ledgerfwd.Source, error) {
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
	var out []ledgerfwd.Source
	for _, cl := range clients {
		if cl.Manifest == nil || cl.Manifest.Provides.Ledger == nil {
			continue
		}
		out = append(out, ledgerfwd.Source{ID: cl.ID, Name: cl.Manifest.Name, Ledger: *cl.Manifest.Provides.Ledger, Upstream: up[cl.ID]})
	}
	return out, nil
}

var (
	_ ledgerfwd.Caller  = (*modcall.Client)(nil)
	_ ledgerfwd.Auditor = (*audit.Log)(nil)
)
