package certs

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"
)

// Reason codes of Check and of the host status (docs/tls.md).
const (
	ReasonOK                = "ok"
	ReasonDNSMissing        = "dns_missing"
	ReasonDNSOtherHost      = "dns_other_host"
	ReasonPort80Unreachable = "port80_unreachable"
	ReasonTimeout           = "timeout"
	// ReasonBudget: the order was not sent, the budget of the account is
	// used up (10 orders per hour, 40 certificates per 7 days).
	ReasonBudget = "budget"
	// ReasonStagingFailed: the trial authorization at Let's Encrypt
	// staging failed.
	ReasonStagingFailed = "staging_failed"
	// ReasonACMEFailed: the order at the CA failed.
	ReasonACMEFailed = "acme_failed"
	// ReasonStoreFailed: the own database failed after the CA was asked
	// (account registered or certificate issued, but not stored).
	ReasonStoreFailed = "store_failed"
	// ReasonNotPublic: the host resolves to an address that is not a
	// global unicast address on the internet (loopback, private,
	// link-local, unique local, shared address space of carrier-grade NAT,
	// multicast or unspecified). CheckPublic and CheckDNS do not probe it.
	ReasonNotPublic = "not_public"
)

// challengePath is where HTTP-01 tokens are served (RFC 8555 §8.3).
const challengePath = "/.well-known/acme-challenge/"

// maxProbeBody bounds the answer read from port 80 during the self-test.
const maxProbeBody = 512

// Resolver looks up the addresses of a host; *net.Resolver is one.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// Result is the outcome of Check.
type Result struct {
	// Reason is ReasonOK or the most telling problem found:
	// ReasonDNSMissing, ReasonDNSOtherHost, ReasonPort80Unreachable or
	// ReasonTimeout.
	Reason string
	// Addrs are the resolved addresses that failed with Reason, sorted;
	// empty for ReasonOK, ReasonDNSMissing and a DNS timeout. They let a
	// caller say which record is wrong ("the AAAA record 2001:db8::1
	// points at another server"). They do not go into logs.
	Addrs []netip.Addr
}

// OK reports whether the check passed.
func (r Result) OK() bool { return r.Reason == ReasonOK }

// rank orders failures: the more telling one wins when several addresses
// fail differently.
var rank = map[string]int{ReasonOK: 0, ReasonTimeout: 1, ReasonPort80Unreachable: 2, ReasonDNSOtherHost: 3}

// Check tests whether a CA would reach this core for host over HTTP-01,
// without asking a CA: host must have A and/or AAAA records, and for every
// address GET http://<address>:80/.well-known/acme-challenge/<token> with
// Host: host must return the token the core just made up. That shows DNS
// points at this core and its port 80 listener answers. Redirects are not
// followed; the whole check is bounded by a time limit.
//
// Every resolved address is probed, loopback and private ones included:
// the hosts come from ingress.Hosts only (public_url and labels the core
// makes), and on Debian /etc/hosts often maps the own name to 127.0.1.1,
// which must not fail the check. A check someone starts by request (the
// setup step "Domain") uses CheckPublic instead.
func (m *Manager) Check(ctx context.Context, host string) Result {
	return m.check(ctx, host, false)
}

// CheckPublic is Check that probes global unicast addresses only: if host
// resolves to any other address (see IsPublic), it probes nothing and
// returns ReasonNotPublic with those addresses. So a check started over
// the API never scans port 80 of the internal network. The caller still
// checks the right of the requester and limits the requests.
func (m *Manager) CheckPublic(ctx context.Context, host string) Result {
	return m.check(ctx, host, true)
}

func (m *Manager) check(ctx context.Context, host string, publicOnly bool) Result {
	host = normalize(host)
	ctx, cancel := context.WithTimeout(ctx, m.checkTimeout)
	defer cancel()
	addrs, res := lookup(ctx, m.resolver, host)
	if res.Reason != "" {
		return res
	}
	if publicOnly {
		if bad := notPublic(addrs); len(bad) > 0 {
			return Result{Reason: ReasonNotPublic, Addrs: bad}
		}
	}
	token, content := randomToken(), randomToken()
	m.addToken(host, token, content)
	defer m.removeToken(host, token)
	res = Result{Reason: ReasonOK}
	for _, a := range addrs {
		switch r := m.probe(ctx, a, host, token, content); {
		case r == ReasonOK:
		case rank[r] > rank[res.Reason]:
			res = Result{Reason: r, Addrs: []netip.Addr{a}}
		case r == res.Reason:
			res.Addrs = append(res.Addrs, a)
		}
	}
	return res
}

// CheckDNS checks the records of host without probing a port, for a core
// behind a proxy of its own (tls "off"). It returns ReasonOK,
// ReasonDNSMissing, ReasonTimeout, ReasonNotPublic (with the addresses
// that are not public) or ReasonDNSOtherHost (with the addresses missing
// from own). own are the public addresses of this server. An address is
// only compared if own has at least one address of its family: an empty
// own, or one without IPv4 behind NAT, never yields ReasonDNSOtherHost
// for that family.
func CheckDNS(ctx context.Context, resolver Resolver, host string, own []netip.Addr) Result {
	ctx, cancel := context.WithTimeout(ctx, defaultCheckTimeout)
	defer cancel()
	addrs, res := lookup(ctx, resolver, normalize(host))
	if res.Reason != "" {
		return res
	}
	if bad := notPublic(addrs); len(bad) > 0 {
		return Result{Reason: ReasonNotPublic, Addrs: bad}
	}
	var has4, has6 bool
	mine := make(map[netip.Addr]bool, len(own))
	for _, a := range own {
		a = a.Unmap()
		mine[a] = true
		has4, has6 = has4 || a.Is4(), has6 || a.Is6()
	}
	var other []netip.Addr
	for _, a := range addrs {
		if (a.Is4() && has4 || a.Is6() && has6) && !mine[a] {
			other = append(other, a)
		}
	}
	if len(other) > 0 {
		return Result{Reason: ReasonDNSOtherHost, Addrs: other}
	}
	return Result{Reason: ReasonOK}
}

// lookup resolves host to its sorted, unique, unmapped addresses. If that
// fails, the Result has ReasonTimeout or ReasonDNSMissing; otherwise its
// Reason is empty.
func lookup(ctx context.Context, resolver Resolver, host string) ([]netip.Addr, Result) {
	addrs, err := resolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		if isTimeout(ctx, err) {
			return nil, Result{Reason: ReasonTimeout}
		}
		return nil, Result{Reason: ReasonDNSMissing}
	}
	for i, a := range addrs {
		addrs[i] = a.Unmap()
	}
	slices.SortFunc(addrs, func(a, b netip.Addr) int { return a.Compare(b) })
	addrs = slices.Compact(addrs)
	if len(addrs) == 0 {
		return nil, Result{Reason: ReasonDNSMissing}
	}
	return addrs, Result{}
}

// Ranges netip does not exclude by itself. None of them is a server on the
// internet that a self-test may probe: some are reserved or for
// documentation, some are used inside networks (benchmarking, local fake-IP
// proxies, NAT64 local use) and some embed an IPv4 address of their own.
var (
	notPublic4 = []netip.Prefix{
		netip.MustParsePrefix("0.0.0.0/8"),       // "this network" (RFC 791), like unspecified
		netip.MustParsePrefix("100.64.0.0/10"),   // carrier-grade NAT (RFC 6598)
		netip.MustParsePrefix("192.0.0.0/24"),    // IETF protocol assignments (RFC 6890)
		netip.MustParsePrefix("192.0.2.0/24"),    // documentation TEST-NET-1 (RFC 5737)
		netip.MustParsePrefix("198.18.0.0/15"),   // benchmarking (RFC 2544)
		netip.MustParsePrefix("198.51.100.0/24"), // documentation TEST-NET-2
		netip.MustParsePrefix("203.0.113.0/24"),  // documentation TEST-NET-3
		netip.MustParsePrefix("240.0.0.0/4"),     // reserved, includes 255.255.255.255
	}
	notPublic6 = []netip.Prefix{
		netip.MustParsePrefix("::/96"),           // IPv4-compatible (RFC 4291, deprecated)
		netip.MustParsePrefix("::ffff:0:0:0/96"), // IPv4-translated (RFC 2765)
		netip.MustParsePrefix("64:ff9b:1::/48"),  // NAT64 local use (RFC 8215), may map to private IPv4
		netip.MustParsePrefix("100::/64"),        // discard (RFC 6666)
		netip.MustParsePrefix("100:0:0:1::/64"),  // dummy prefix (RFC 9780)
		netip.MustParsePrefix("2001::/23"),       // IETF protocols: Teredo 2001::/32, ORCHIDv2 2001:20::/28, …
		netip.MustParsePrefix("2001:db8::/32"),   // documentation (RFC 3849)
		netip.MustParsePrefix("3fff::/20"),       // documentation (RFC 9637)
		netip.MustParsePrefix("5f00::/16"),       // SRv6 SIDs (RFC 9602)
		netip.MustParsePrefix("fec0::/10"),       // site-local (RFC 3879, deprecated)
	}
	nat64  = netip.MustParsePrefix("64:ff9b::/96") // NAT64 well-known prefix (RFC 6052)
	sixTo4 = netip.MustParsePrefix("2002::/16")    // 6to4 (RFC 3056)
)

// IsPublic reports whether a is a global unicast address on the internet:
// not loopback, private (RFC 1918), link-local, unique local (fc00::/7),
// multicast, broadcast, unspecified or in one of the ranges above (carrier-
// grade NAT, documentation, benchmarking, reserved, special IPv6 ranges).
// An IPv4-mapped IPv6 address counts as its IPv4 address. A NAT64
// (64:ff9b::/96) or 6to4 (2002::/16) address is public only when the IPv4
// address it embeds is.
func IsPublic(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() {
		return false
	}
	if a.Is4() {
		return !containsAny(notPublic4, a)
	}
	b := a.As16()
	switch {
	case nat64.Contains(a):
		return IsPublic(netip.AddrFrom4([4]byte{b[12], b[13], b[14], b[15]}))
	case sixTo4.Contains(a):
		return IsPublic(netip.AddrFrom4([4]byte{b[2], b[3], b[4], b[5]}))
	}
	return !containsAny(notPublic6, a)
}

func containsAny(prefixes []netip.Prefix, a netip.Addr) bool {
	for _, p := range prefixes {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// notPublic returns the addresses of addrs that are not public, in order.
func notPublic(addrs []netip.Addr) []netip.Addr {
	var bad []netip.Addr
	for _, a := range addrs {
		if !IsPublic(a) {
			bad = append(bad, a)
		}
	}
	return bad
}

func (m *Manager) probe(ctx context.Context, addr netip.Addr, host, token, content string) string {
	target := net.JoinHostPort(addr.String(), m.port)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy: nil,
			DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
				return m.dial(ctx, network, target)
			},
			DisableKeepAlives: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+target+challengePath+token, nil)
	if err != nil {
		return ReasonPort80Unreachable
	}
	req.Host = host
	resp, err := client.Do(req)
	if err != nil {
		if isTimeout(ctx, err) {
			return ReasonTimeout
		}
		return ReasonPort80Unreachable
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxProbeBody))
	if err != nil {
		if isTimeout(ctx, err) {
			return ReasonTimeout
		}
		return ReasonPort80Unreachable
	}
	if resp.StatusCode != http.StatusOK || strings.TrimSpace(string(body)) != content {
		// Something answers on port 80 of that address, but not this core.
		return ReasonDNSOtherHost
	}
	return ReasonOK
}

func isTimeout(ctx context.Context, err error) bool {
	if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func randomToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b) // never fails; crashes the program if the OS has no randomness
	return base64.RawURLEncoding.EncodeToString(b)
}

// normalize lowercases a host name and drops a trailing dot.
func normalize(host string) string {
	return strings.TrimSuffix(strings.ToLower(host), ".")
}

// defaultCheckTimeout bounds one Check.
const defaultCheckTimeout = 15 * time.Second
