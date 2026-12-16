package main

import (
	"context"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/broadcast"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/dataexport"
	"github.com/vereinos/vereinos/core/internal/mail"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// newBroadcast builds the club mail to departments and groups
// (docs/e-mail.md, "Rundmail"); its worker starts in run.
func newBroadcast(st *store.Store, log *audit.Log, key []byte, publicURL string, m *members.Service, ml *mail.Service, cl *club.Service, p *mail.Pacer) (*broadcast.Service, error) {
	return broadcast.New(st, log, broadcast.Options{Addresses: m, Mailbox: ml, Key: key, PublicURL: publicURL, Pacer: p,
		ClubName: func(ctx context.Context) (string, error) {
			c, err := cl.Get(ctx)
			return c.Name, err
		}})
}

// wireBroadcast mounts the runs, the unsubscribe link and the objection
// of a member (these lie below the mail API, whose mount does not serve
// them), and the own objection of the signed-in member.
func wireBroadcast(b *broadcast.Service, authz access.Authorizer, id access.Identifier) ([]server.Option, error) {
	api, err := broadcast.NewHandler(b, authz, id)
	if err != nil {
		return nil, err
	}
	return []server.Option{
		server.WithAPI(broadcast.Prefix, api),
		server.WithAPI(broadcast.UnsubscribePath, api),
		server.WithAPI(broadcast.ObjectionsPrefix, api),
		server.WithAPI(broadcast.MyObjectionPath, api),
	}, nil
}

// broadcastPurgeJob deletes runs with their counters after a year.
func broadcastPurgeJob(b *broadcast.Service) purgeJob {
	return purgeJob{"club mail runs", func(ctx context.Context) error { _, err := b.Purge(ctx); return err }}
}

// broadcastSection is core/mail_objection.json of the access report: the
// objection of the member to club mail, if any.
func broadcastSection(b *broadcast.Service) dataexport.Section {
	return dataexport.Section{Name: "mail_objection", Collect: func(ctx context.Context, p dataexport.Person) (any, []dataexport.SectionFile, error) {
		if p.MemberID == "" {
			return nil, nil, nil
		}
		o, err := b.ObjectionOf(ctx, p.MemberID)
		if err != nil || o == nil {
			return nil, nil, err
		}
		return o, nil, nil
	}}
}
