package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"

	"github.com/vereinos/vereinos/core/internal/config"
	"github.com/vereinos/vereinos/core/internal/ingress"
)

// Development with Docker Desktop (dev_relay_ports = B): unix sockets do
// not cross into its VM, so each module gets a pair of ports on 127.0.0.1
// instead, h = B+2k for its surface (the relay publishes it) and h+1 for
// its way back to the core (the core listens). The core keeps only the
// upstream http://127.0.0.1:h and derives h+1 from it; the supervisor
// reports nothing (docs/supervisor.md, "Entwicklung mit Docker Desktop").

// relayUpstreamPrefix is the start of every upstream of a relay over TCP.
const relayUpstreamPrefix = "http://127.0.0.1:"

// errNoRelayPort means every pair of ports of dev_relay_ports is taken.
var errNoRelayPort = errors.New("modules: no free pair of ports in dev_relay_ports; remove a module or choose another base")

// relayUpstream is the upstream of the relay over TCP on port h.
func relayUpstream(h int) string { return relayUpstreamPrefix + strconv.Itoa(h) }

// relayPortOK reports whether h is a port of the surface in the range of
// base: base+2k with 0 ≤ k < config.DevRelayPairs.
func relayPortOK(base, h int) bool {
	return base != 0 && h >= base && h < base+2*config.DevRelayPairs && (h-base)%2 == 0
}

// relayPortOf returns h if up is exactly relayUpstream(h) with h in the
// range of base.
func relayPortOf(base int, up string) (int, bool) {
	rest, ok := strings.CutPrefix(up, relayUpstreamPrefix)
	if !ok {
		return 0, false
	}
	h, err := strconv.Atoi(rest)
	if err != nil || strconv.Itoa(h) != rest || !relayPortOK(base, h) {
		return 0, false
	}
	return h, true
}

// relayPort finds h for module id: the one it has if its upstream is in
// the range already (a new installation keeps its port), else the
// smallest pair no other upstream holds and whose two ports can be bound
// on 127.0.0.1 now.
func (p provisioner) relayPort(ctx context.Context, id string) (int, error) {
	base := p.c.devRelayPorts
	routes, err := ingress.List(ctx, p.c.st)
	if err != nil {
		return 0, err
	}
	used := map[int]bool{}
	for _, r := range routes {
		h, ok := relayPortOf(base, r.Upstream)
		if !ok {
			continue
		}
		if r.ModuleID == id {
			return h, nil
		}
		used[h] = true
	}
	for k := range config.DevRelayPairs {
		h := base + 2*k
		if !used[h] && bindable(h) && bindable(h+1) {
			return h, nil
		}
	}
	return 0, errNoRelayPort
}

// bindable reports whether port can be bound on 127.0.0.1 now.
func bindable(port int) bool {
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = ln.Close()
	return true
}

// relayedPorts returns the port of the way back, h+1, for each module of
// snap whose upstream is a relay over TCP in the range. A port two
// modules share serves neither: it could not tell them apart.
func (c *core) relayedPorts(snap *moduleSnapshot) map[string]int {
	byPort := map[int][]string{}
	for id, up := range snap.upstreams {
		if h, ok := relayPortOf(c.devRelayPorts, up); ok {
			byPort[h] = append(byPort[h], id)
		}
	}
	out := map[string]int{}
	for h, ids := range byPort {
		if len(ids) > 1 {
			slog.Warn("vos-core: modules share the port of a relay; neither gets a back channel", "modules", ids, "port", h)
			continue
		}
		out[ids[0]] = h + 1
	}
	return out
}

// logDevRelay is the warning at start when dev_relay_ports is set.
func logDevRelay(l *slog.Logger, base int) {
	l.Warn("development only: the relays of the modules use TCP on 127.0.0.1 (dev_relay_ports); every local process can reach these ports, never set it in production",
		"dev_relay_ports", base, "ports", fmt.Sprintf("%d-%d", base, base+2*config.DevRelayPairs-1))
}
