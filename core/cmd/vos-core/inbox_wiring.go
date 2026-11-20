package main

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"

	"codeberg.org/oerm/vereinos/core/internal/access"
	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/desk"
	"codeberg.org/oerm/vereinos/core/internal/erasure"
	"codeberg.org/oerm/vereinos/core/internal/inbox"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/notify"
	"codeberg.org/oerm/vereinos/core/internal/oidc"
	"codeberg.org/oerm/vereinos/core/internal/server"
	"codeberg.org/oerm/vereinos/core/internal/store"
	"codeberg.org/oerm/vereinos/core/internal/topbar"
)

// inboxDir is where the PDFs of the inbox lie: <data_dir>/inbox.
func inboxDir(dataDir string) string { return filepath.Join(dataDir, "inbox") }

// newInbox builds the inbox (docs/postfach.md); its hints go through the
// notifications.
func newInbox(st *store.Store, log *audit.Log, key []byte, dataDir string, quotaMB int, n *notify.Service) (*inbox.Service, error) {
	return inbox.New(inbox.Options{Store: st, Audit: log, Key: key, Dir: inboxDir(dataDir), QuotaMB: quotaMB, Sender: n})
}

// eraseHooks chains what must go with a member the purge erases, in its
// transaction: the account is marked (auth), the consent to digital
// delivery goes (inbox), and the erasure is queued with the part core and a
// part for each module that knows members, under the member's pseudonym
// (erasure). Deliveries stay until their retain_until.
func eraseHooks(a *auth.Service, ib *inbox.Service, er *erasure.Service) func(ctx context.Context, tx *sql.Tx, memberID string) error {
	return func(ctx context.Context, tx *sql.Tx, memberID string) error {
		if err := a.MemberErasedTx(ctx, tx, memberID); err != nil {
			return err
		}
		if err := ib.MemberErasedTx(ctx, tx, memberID); err != nil {
			return err
		}
		_, err := er.EnqueueTx(ctx, tx, erasure.Target{Type: erasure.TargetMember, ID: memberID}, members.EraseReasonRetention)
		return err
	}
}

// wireInbox registers the desk sources and the counter of the top bar and
// returns the mounts of the member and board API and of the module
// endpoint, and the module endpoint for the back channel.
func wireInbox(c *core, authz access.Authorizer, deskAPI *desk.Handler, bar *topbar.Handler) ([]server.Option, http.Handler, error) {
	deskAPI.Register(c.inbox.DeskSource())
	deskAPI.Register(c.inbox.ConsentSource())
	bar.Register(newInboxCounter(c.inbox, c.publicURL))
	api, err := inbox.NewHandler(c.inbox, c.auth, authz)
	if err != nil {
		return nil, nil, err
	}
	moduleAPI, err := inbox.NewModuleHandler(c.inbox, c.oidc)
	if err != nil {
		return nil, nil, err
	}
	return []server.Option{
		server.WithAPI(inbox.Prefix, api),
		server.WithAPI(inbox.ModulePrefix, moduleAPI),
	}, moduleAPI, nil
}

// inboxCounter is the inbox of the top bar: the unopened documents,
// leading to the inbox page.
type inboxCounter struct {
	ib  *inbox.Service
	url string
}

var _ topbar.Counter = inboxCounter{}

func newInboxCounter(ib *inbox.Service, publicURL string) inboxCounter {
	return inboxCounter{ib: ib, url: strings.TrimSuffix(publicURL, "/") + inbox.PagePath}
}

func (inboxCounter) Key() string { return topbar.KeyInbox }

func (c inboxCounter) Count(ctx context.Context, accountID string) (topbar.Count, error) {
	n, err := c.ib.UnopenedCount(ctx, accountID)
	if err != nil {
		return topbar.Count{}, fmt.Errorf("inbox: %w", err)
	}
	return topbar.Count{Unread: n, URL: c.url}, nil
}

// The OIDC provider authenticates modules for the inbox endpoint, and the
// notifications send its hints.
var (
	_ inbox.Clients = (*oidc.Provider)(nil)
	_ inbox.Sender  = (*notify.Service)(nil)
)
