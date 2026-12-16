package main

import (
	"cmp"
	"context"
	"fmt"
	"log/slog"
	"slices"

	"github.com/vereinos/vereinos/core/internal/ai"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/core/internal/modules"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/records"
	"github.com/vereinos/vereinos/core/internal/ropa"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newRecords builds the record of processing activities
// (docs/datenschutz/verzeichnis.md): the same modules as the access report,
// asked for /vos/records with call tokens of the OIDC signing key, which
// oidc.New has made by now. From the core data come only the name of the
// club, the details of the controller, the setup of the AI gateway and
// the member fields the club has turned on; the kinds of module mail come
// from the stored manifests.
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
		CatalogSubscriptions: func(ctx context.Context) (bool, error) {
			return modules.HasSubscriptions(ctx, st)
		},
		MemberFields: func(ctx context.Context) ([]string, error) {
			cfg, err := m.Fields(ctx)
			return cfg.Enabled, err
		},
		MailModules: func(ctx context.Context) ([]records.MailModule, error) {
			ms, err := clientManifests(ctx, st)
			if err != nil {
				return nil, err
			}
			return mailModules(ms), nil
		},
		Logger: slog.Default(),
	})
}

// mailModules are the modules of ms with core.mail.send and the names of
// their kinds of mail, in the order of ms.
func mailModules(ms []*manifest.Manifest) []records.MailModule {
	var out []records.MailModule
	for _, m := range ms {
		if !slices.Contains(m.Permissions, manifest.MailSend) {
			continue
		}
		mod := records.MailModule{Name: records.Text{De: cmp.Or(m.Name["de"], m.Name["en"], m.ID), En: cmp.Or(m.Name["en"], m.ID)}}
		for _, k := range m.Provides.Mail {
			mod.Kinds = append(mod.Kinds, records.Text{De: m.MailKindName(k.Kind, "de"), En: m.MailKindName(k.Kind, "en")})
		}
		out = append(out, mod)
	}
	return out
}
