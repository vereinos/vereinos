package main

import (
	"context"
	"database/sql"
	"log/slog"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/guests"
	"github.com/vereinos/vereinos/core/internal/members"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/server"
	"github.com/vereinos/vereinos/core/internal/store"
)

// Guests and helpers per member (docs/konzept-gastkonten.md): package
// guests keeps relations and guest links, auth signs guests in. Every way
// a relation ends goes through guests: the lock of a host's account
// (auth), the leaving date (members), the erasure of a member and the
// deletion of an account (the hooks below) and the withdrawal of
// core.guests.invite (roles).

// membersActor erases members after their period (members.Service).
var membersActor = audit.Actor{Type: audit.ActorSystem, ID: "members"}

// newGuests builds the guests service and wires it into auth, roles and
// members. The erasure hooks are wrapped by withGuestsErase and
// withGuestsEraseNow, the deletion of accounts by withGuestsDelete.
func newGuests(st *store.Store, log *audit.Log, a *auth.Service, r *roles.Service, m *members.Service, n *notify.Service, publicURL string) (*guests.Service, error) {
	g, err := guests.New(guests.Options{Store: st, Audit: log, Auth: a, Rights: r, Notify: n, PublicURL: publicURL, Logger: slog.Default()})
	if err != nil {
		return nil, err
	}
	a.SetGuests(g)
	r.SetAfterChange(g.RightsChangedTx)
	m.SetLeaveTx(g.MemberLeavingTx)
	return g, nil
}

// withGuestsErase ends the relations of a member as host before the purge
// erases it (members.Service.SetBeforeErase), then runs next.
func withGuestsErase(g *guests.Service, next func(ctx context.Context, tx *sql.Tx, memberID string) error) func(ctx context.Context, tx *sql.Tx, memberID string) error {
	return func(ctx context.Context, tx *sql.Tx, memberID string) error {
		if err := g.MemberErasedTx(ctx, tx, membersActor, memberID); err != nil {
			return err
		}
		return next(ctx, tx, memberID)
	}
}

// withGuestsEraseNow is withGuestsErase for an erasure on request
// (members.Service.SetBeforeEraseNow).
func withGuestsEraseNow(g *guests.Service, next func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error)) func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error) {
	return func(ctx context.Context, tx *sql.Tx, by audit.Actor, memberID, reason string) (string, error) {
		if err := g.MemberErasedTx(ctx, tx, by, memberID); err != nil {
			return "", err
		}
		return next(ctx, tx, by, memberID, reason)
	}
}

// withGuestsDelete ends the relations of an account as helper before it
// is deleted for good (auth.Service.SetBeforeAccountDelete), then runs
// next.
func withGuestsDelete(g *guests.Service, next func(ctx context.Context, tx *sql.Tx, accountID, reason string) error) func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
	return func(ctx context.Context, tx *sql.Tx, accountID, reason string) error {
		if err := g.AccountDeletedTx(ctx, tx, accountID); err != nil {
			return err
		}
		return next(ctx, tx, accountID, reason)
	}
}

// guestsPurgeJob is the daily run of guests.Service.Purge: guests without
// host locked and, after 7 days, deleted; relations of hosts who left
// ended; expired links gone.
func guestsPurgeJob(g *guests.Service) purgeJob {
	return purgeJob{"guests and guest links", func(ctx context.Context) error { _, err := g.Purge(ctx); return err }}
}

// guestsAPI mounts "Meine Helfer" and "Meine Gastgeber". The account API
// of package auth serves MePath.
func guestsAPI(c *core, authz access.Authorizer) ([]server.Option, error) {
	h, err := guests.NewHandler(c.guests, c.auth, c.auth.GuestIdentifier(), authz)
	if err != nil {
		return nil, err
	}
	return []server.Option{
		server.WithAPI(guests.HelpersPrefix, h),
		server.WithAPI(guests.HostsPrefix, h),
		server.WithAPI(auth.MePath, auth.NewMeHandler(c.auth)),
	}, nil
}
