package main

import (
	"context"
	"fmt"
	"log/slog"

	"codeberg.org/oerm/vereinos/core/internal/ai"
	"codeberg.org/oerm/vereinos/core/internal/club"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/modcall"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/ropa"
	"codeberg.org/oerm/vereinos/core/internal/store"
)

// newRecords builds the record of processing activities
// (docs/datenschutz/verzeichnis.md): the same modules as the access report,
// asked for /vos/records with call tokens of the OIDC signing key, which
// oidc.New has made by now. From the core data come only the name of the
// club, the details of the controller, the setup of the AI gateway and
// the member fields the club has turned on.
func newRecords(st *store.Store, publicURL string, key []byte, cl *club.Service, ctrl *ropa.ControllerService, aiSvc *ai.Service, m *members.Service) (*ropa.Builder, error) {
	signer, err := oidc.NewCallSigner(context.Background(), st, oidc.CallSignerOptions{PublicURL: publicURL, Key: key})
	if err != nil {
		return nil, fmt.Errorf("record of processing activities: %w", err)
	}
	return ropa.New(ropa.Options{
		Modules: func(ctx context.Context) ([]ropa.Module, error) {
			mods, err := exportModules(ctx, st)
			if err != nil {
				return nil, err
			}
			out := make([]ropa.Module, 0, len(mods))
			for _, m := range mods {
				out = append(out, ropa.Module{ID: m.ID, Name: m.Name, Upstream: m.Upstream})
			}
			return out, nil
		},
		Caller: modcall.New(signer, modcall.Options{Logger: slog.Default()}),
		ClubName: func(ctx context.Context) (string, error) {
			c, err := cl.Get(ctx)
			return c.Name, err
		},
		Controller: ctrl.Get,
		AI:         aiSvc.Record,
		MemberFields: func(ctx context.Context) ([]string, error) {
			cfg, err := m.Fields(ctx)
			return cfg.Enabled, err
		},
		Logger: slog.Default(),
	})
}
