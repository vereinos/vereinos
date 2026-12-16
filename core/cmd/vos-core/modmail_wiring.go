package main

import (
	"context"
	"fmt"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/modmail"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newModmail builds the mail of modules to members (core.mail.send,
// sdk/mail.md) at the pace p it shares with the club mail; its worker
// starts in run. The footer names the module as its registered manifest
// does; a module no longer registered with core.mail.send sends nothing
// more.
func newModmail(st *store.Store, log *audit.Log, o *oidc.Provider, m *members.Service, ml *mail.Service, cl *club.Service, p *mail.Pacer) (*modmail.Service, error) {
	return modmail.New(modmail.Options{Store: st, Log: log, Pseudonyms: o, Addresses: m, Mailbox: ml, Pacer: p,
		ClubName: func(ctx context.Context) (string, error) {
			c, err := cl.Get(ctx)
			return c.Name, err
		},
		ModuleName: func(ctx context.Context, id, lang string) string {
			ms, err := clientManifests(ctx, st)
			if err != nil {
				return ""
			}
			for _, mf := range ms {
				if mf.ID != id {
					continue
				}
				for _, l := range []string{lang, "de", "en"} {
					if n := mf.Name[l]; n != "" {
						return n
					}
				}
			}
			return ""
		},
		MaySend: func(ctx context.Context, id string) (bool, error) {
			clients, err := oidc.ListClients(ctx, st)
			if err != nil {
				return false, err
			}
			for _, c := range clients {
				if c.ID == id {
					return c.Manifest != nil && slices.Contains(c.Manifest.Permissions, manifest.MailSend), nil
				}
			}
			return false, nil
		},
		Manifests: func(ctx context.Context) ([]*manifest.Manifest, error) { return clientManifests(ctx, st) }})
}

// newModmailAPI is POST/GET /api/v1/module/mail; it belongs on the back
// channel only (newBackHandler), and the OIDC provider authenticates the
// modules. A core without both is a programming error and panics, as
// newStructDir does.
func newModmailAPI(c *core) http.Handler {
	h, err := modmail.NewHandler(c.modmail, c.oidc)
	if err != nil {
		panic(fmt.Sprintf("modmail: %v", err))
	}
	return h
}

// modmailPurgeJob deletes the status of module mail after 90 days.
func modmailPurgeJob(s *modmail.Service) purgeJob {
	return purgeJob{"module mail", func(ctx context.Context) error { _, err := s.Purge(ctx); return err }}
}

// modmailSection is core/module_mails.json of the access report: module,
// kind, time and status of every mail a module sent the member, no
// content.
func modmailSection(s *modmail.Service) dataexport.Section {
	return dataexport.Section{Name: "module_mails", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		if p.MemberID == "" {
			return nil, nil, nil
		}
		list, err := s.ExportOf(ctx, p.MemberID)
		if err != nil || len(list) == 0 {
			return nil, nil, err
		}
		return list, nil, nil
	}}
}
