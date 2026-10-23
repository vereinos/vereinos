package extoidc

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// ErrBlockedAddress means a provider host resolved to an address the core
// does not connect to: loopback, private, link-local, unique local,
// unspecified, multicast or otherwise not public. A provider (or a wrong
// discovery document) must not make the core talk to the server itself or
// to services in its network.
var ErrBlockedAddress = errors.New("extoidc: address not allowed")

// blockedPrefixes are ranges that are neither loopback, private,
// link-local nor multicast by the checks of netip, yet not public either.
var blockedPrefixes = []netip.Prefix{
	netip.MustParsePrefix("0.0.0.0/8"),      // "this network"
	netip.MustParsePrefix("100.64.0.0/10"),  // shared address space (carrier-grade NAT)
	netip.MustParsePrefix("192.0.0.0/24"),   // IETF protocol assignments
	netip.MustParsePrefix("198.18.0.0/15"),  // benchmarking
	netip.MustParsePrefix("240.0.0.0/4"),    // reserved, with broadcast
	netip.MustParsePrefix("2001:db8::/32"),  // documentation
	netip.MustParsePrefix("100::/64"),       // discard-only
	netip.MustParsePrefix("fec0::/10"),      // deprecated site-local
	netip.MustParsePrefix("64:ff9b:1::/48"), // local-use NAT64
}

// nat64 is the well-known NAT64 prefix; its addresses carry an IPv4
// address in the last 32 bits, which is checked instead.
var nat64 = netip.MustParsePrefix("64:ff9b::/96")

// allowedAddr reports whether the core may connect to ip.
func allowedAddr(ip netip.Addr) bool {
	ip = ip.WithZone("").Unmap()
	if nat64.Contains(ip) {
		b := ip.As16()
		ip = netip.AddrFrom4([4]byte(b[12:]))
	}
	// IsGlobalUnicast is false for unspecified, loopback, link-local,
	// multicast and the IPv4 broadcast address; IsPrivate covers
	// 10/8, 172.16/12, 192.168/16 and the unique local fc00::/7.
	if !ip.IsValid() || !ip.IsGlobalUnicast() || ip.IsPrivate() {
		return false
	}
	for _, p := range blockedPrefixes {
		if p.Contains(ip) {
			return false
		}
	}
	return true
}

// dialControl runs after name resolution for each address the dialer
// tries, so a host name that resolves to an internal address is refused,
// also when its DNS answer changes between two requests (DNS rebinding).
func dialControl(_, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrBlockedAddress, err)
	}
	ip, err := netip.ParseAddr(host)
	if err != nil || !allowedAddr(ip) {
		return ErrBlockedAddress
	}
	return nil
}

// guardedTransport is the transport of the default client, shared by all
// providers. It ignores HTTPS_PROXY: through a proxy the core would not
// see the address it reaches, and the check above could not apply.
var guardedTransport = &http.Transport{
	Proxy: nil,
	DialContext: (&net.Dialer{
		Timeout:   Timeout,
		KeepAlive: 30 * time.Second,
		Control:   dialControl,
	}).DialContext,
	ForceAttemptHTTP2:     true,
	TLSHandshakeTimeout:   Timeout,
	ResponseHeaderTimeout: Timeout,
	MaxIdleConns:          10,
	IdleConnTimeout:       90 * time.Second,
	ExpectContinueTimeout: time.Second,
}
