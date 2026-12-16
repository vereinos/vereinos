package main

import (
	"context"
	"fmt"
	"strings"

	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/push"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// NotificationsPath is the page of the web UI with the list.
const NotificationsPath = "/benachrichtigungen"

// newNotify builds the notification service: senders are the registered
// OIDC clients, read at every call, so a module set later can send and
// shows up in the settings without a restart; a module links only to the
// address urls returns for it. Every stored notification also goes to web
// push p.
func newNotify(st *store.Store, rights notify.Rights, urls func() map[string]string, p *push.Service) (*notify.Service, error) {
	return notify.New(notify.Options{
		Store:      st,
		Rights:     rights,
		Modules:    func(ctx context.Context) ([]*manifest.Manifest, error) { return clientManifests(ctx, st) },
		ModuleURLs: urls,
		Push:       p,
	})
}

// clientManifests returns the valid manifests of the OIDC clients. Unlike
// oidc.ClientManifests it does not warn: that happens once at start.
func clientManifests(ctx context.Context, st *store.Store) ([]*manifest.Manifest, error) {
	clients, err := oidc.ListClients(ctx, st)
	if err != nil {
		return nil, err
	}
	out := make([]*manifest.Manifest, 0, len(clients))
	for _, c := range clients {
		if c.Manifest != nil {
			out = append(out, c.Manifest)
		}
	}
	return out, nil
}

// notifySource puts the newest unread notifications into the section
// "new" of the desk. Tapping one leads to its link, without one to the list.
type notifySource struct{ n *notify.Service }

var _ desk.Source = notifySource{}

func (notifySource) Key() string           { return "core.notifications" }
func (notifySource) Section() desk.Section { return desk.SectionNew }

func (s notifySource) Items(ctx context.Context, req desk.Request) ([]desk.Item, error) {
	unread, err := s.n.Unread(ctx, req.AccountID, desk.MaxItemsPerSource)
	if err != nil {
		return nil, err
	}
	items := make([]desk.Item, 0, len(unread))
	for _, u := range unread {
		it := desk.Item{ID: u.ID, Title: desk.Text{ByLang: u.Title}, URL: u.URL, At: &u.CreatedAt}
		if u.Text != nil {
			it.Text = &desk.Text{ByLang: u.Text}
		}
		if it.URL == "" {
			it.URL = NotificationsPath
		}
		items = append(items, it)
	}
	return items, nil
}

// notifyCounter is the bell of the top bar: the unread notifications,
// leading to the list.
type notifyCounter struct {
	n   *notify.Service
	url string
}

var _ topbar.Counter = notifyCounter{}

func newNotifyCounter(n *notify.Service, publicURL string) notifyCounter {
	return notifyCounter{n: n, url: strings.TrimSuffix(publicURL, "/") + NotificationsPath}
}

func (notifyCounter) Key() string { return topbar.KeyNotifications }

func (c notifyCounter) Count(ctx context.Context, accountID string) (topbar.Count, error) {
	n, err := c.n.UnreadCount(ctx, accountID)
	if err != nil {
		return topbar.Count{}, fmt.Errorf("notifications: %w", err)
	}
	return topbar.Count{Unread: n, URL: c.url}, nil
}

// The OIDC provider authenticates modules for the notification endpoint.
var _ notify.Clients = (*oidc.Provider)(nil)
