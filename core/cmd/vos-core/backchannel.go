package main

import (
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"path/filepath"
	"slices"

	"github.com/vereinos/vereinos/core/internal/addressdir"
	"github.com/vereinos/vereinos/core/internal/backchannel"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/club"
	"github.com/vereinos/vereinos/core/internal/counters"
	"github.com/vereinos/vereinos/core/internal/helperdir"
	"github.com/vereinos/vereinos/core/internal/inbox"
	"github.com/vereinos/vereinos/core/internal/ledgerfwd"
	"github.com/vereinos/vereinos/core/internal/memberdir"
	"github.com/vereinos/vereinos/core/internal/modmail"
	"github.com/vereinos/vereinos/core/internal/notify"
	"github.com/vereinos/vereinos/core/internal/oidc"
	"github.com/vereinos/vereinos/core/internal/roledir"
	"github.com/vereinos/vereinos/core/internal/routes"
	"github.com/vereinos/vereinos/core/internal/structdir"
	"github.com/vereinos/vereinos/core/internal/tiles"
)

// backRoutes are the handlers a module reaches over the back channel,
// the same instances the main handler mounts; members only here.
type backRoutes struct {
	oidc, notify, tiles, calendar, inbox, counters, members, roles, helpers, structure, addresses, mail, ledger, club http.Handler
}

// newBackHandler is the allowlist of the back channel: the endpoints of
// the sign-in a module calls itself (never authorize, which needs the
// browser) and the module APIs. Everything else, the administration UI,
// the admin API and /vos/* included, is 404. Unlike the main handler it
// passes neither clientaddr nor the ingress nor the security headers of
// the UI.
func newBackHandler(r backRoutes) http.Handler {
	mux := routes.NewMux()
	for _, pattern := range []string{
		"GET " + oidc.DiscoveryPath,
		"GET " + oidc.JWKSPath,
		"POST " + oidc.TokenPath,
		"GET " + oidc.UserInfoPath,
		"POST " + oidc.UserInfoPath,
	} {
		mux.Handle(pattern, r.oidc)
	}
	for _, m := range []struct {
		prefix string
		h      http.Handler
	}{
		{notify.ModulePath, r.notify},
		{tiles.ModulePath, r.tiles},
		{calendar.ModulePrefix, r.calendar},
		{inbox.ModulePrefix, r.inbox},
		{counters.ModulePath, r.counters},
		{memberdir.Path, r.members},
		{roledir.Path, r.roles},
		{helperdir.Path, r.helpers},
		{structdir.DepartmentsPath, r.structure},
		{structdir.MembershipsPath, r.structure},
		{structdir.RegisterPath, r.structure},
		{addressdir.Path, r.addresses},
		{modmail.ModulePath, r.mail},
		{ledgerfwd.Path, r.ledger},
		{club.ModulePath, r.club},
	} {
		mux.Handle(m.prefix, m.h)
		mux.Handle(m.prefix+"/", m.h)
	}
	mux.HandleFunc("/", backchannel.NotFound)
	return mux
}

// ingressDirOf is <directory of supervisor_socket>/ingress, where the
// supervisor puts the socket directories of the relays.
func ingressDirOf(supervisorSocket string) string {
	return filepath.Join(filepath.Dir(supervisorSocket), "ingress")
}

// startBackchannel listens on the back channel for the modules served now;
// reloadModules keeps the set up to date. Without supervisor_socket there
// is no relay and nothing to do; with dev_relay_ports it listens on TCP
// instead of the sockets. tune lets tests change the options.
func (c *core) startBackchannel(h http.Handler, tune func(*backchannel.Options)) error {
	if c.supervisorSocket == "" {
		return nil
	}
	opts := backchannel.Options{Dir: ingressDirOf(c.supervisorSocket), Handler: h, Logger: slog.Default()}
	if tune != nil {
		tune(&opts)
	}
	if c.devRelayPorts != 0 {
		m, err := backchannel.NewTCP(opts)
		if err != nil {
			return fmt.Errorf("back channel: %w", err)
		}
		c.mods.mu.Lock()
		defer c.mods.mu.Unlock()
		c.backTCP = m
		m.Sync(c.relayedPorts(c.mods.load()))
		return nil
	}
	m, err := backchannel.New(opts)
	if err != nil {
		return fmt.Errorf("back channel: %w", err)
	}
	c.mods.mu.Lock()
	defer c.mods.mu.Unlock()
	c.back = m
	m.Sync(c.relayedModules(c.mods.load()))
	return nil
}

// stopBackchannel closes the sockets or ports of the back channel.
func (c *core) stopBackchannel() {
	c.mods.mu.Lock()
	m, t := c.back, c.backTCP
	c.back, c.backTCP = nil, nil
	c.mods.mu.Unlock()
	if m != nil {
		_ = m.Close()
	}
	if t != nil {
		_ = t.Close()
	}
}

// relayedModules returns the modules of snap whose upstream is the socket
// of their relay as the core derives it (provisioner.upstream), with
// dev_relay_ports those with a relay over TCP in its range
// (relayedPorts). An upstream set by hand elsewhere gets no back channel:
// there is no relay of the supervisor that would pass it on.
func (c *core) relayedModules(snap *moduleSnapshot) []string {
	if c.devRelayPorts != 0 {
		return slices.Sorted(maps.Keys(c.relayedPorts(snap)))
	}
	p := provisioner{c: c, ingressDir: ingressDirOf(c.supervisorSocket)}
	var ids []string
	for id, up := range snap.upstreams {
		if want, err := p.upstream(id); err == nil && up == want {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}
