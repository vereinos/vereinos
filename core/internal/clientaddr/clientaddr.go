// Package clientaddr determines the address of the client behind a request.
// Behind trusted reverse proxies it reads X-Forwarded-For from the right,
// like Caddy and Home Assistant; otherwise it uses the connection's address.
// This is the one place that decides which address a request comes from.
package clientaddr

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"strings"
)

// maxHops bounds how many X-Forwarded-For entries are examined.
const maxHops = 32

type ctxKey struct{}

// Resolver finds the client address of requests.
type Resolver struct {
	trusted []netip.Prefix
}

// New returns a resolver that believes X-Forwarded-For only when it comes
// from one of the trusted prefixes. With none it ignores the header.
func New(trusted []netip.Prefix) *Resolver {
	return &Resolver{trusted: append([]netip.Prefix(nil), trusted...)}
}

// Middleware stores the client address of every request in its context,
// where From finds it.
func (rs *Resolver) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := context.WithValue(r.Context(), ctxKey{}, rs.resolve(r))
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// From returns the client address of r. Without Middleware it is the host
// of r.RemoteAddr. The result is invalid if RemoteAddr is not an IP address
// (callers treat all such requests as one client).
func From(r *http.Request) netip.Addr {
	if a, ok := r.Context().Value(ctxKey{}).(netip.Addr); ok {
		return a
	}
	return parse(r.RemoteAddr)
}

// TrustedPeer reports whether the direct sender of r (RemoteAddr, not
// X-Forwarded-For) is one of the trusted proxies.
func (rs *Resolver) TrustedPeer(r *http.Request) bool {
	return rs.isTrusted(parse(r.RemoteAddr))
}

func (rs *Resolver) resolve(r *http.Request) netip.Addr {
	remote := parse(r.RemoteAddr)
	if !rs.isTrusted(remote) {
		return remote
	}
	// Several headers count as one list, in order. Their size is bounded
	// by the server's MaxHeaderBytes. Without a header the only entry is
	// empty, which ends the search at once.
	hops := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	client := remote
	// Past maxHops entries the search ends as at an unparsable one.
	for i := len(hops) - 1; i >= 0 && i >= len(hops)-maxHops; i-- {
		a := parse(hops[i])
		if !a.IsValid() {
			break
		}
		client = a
		if !rs.isTrusted(a) {
			break
		}
	}
	return client
}

func (rs *Resolver) isTrusted(a netip.Addr) bool {
	if !a.IsValid() {
		return false
	}
	for _, p := range rs.trusted {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// parse accepts an address with or without port ("1.2.3.4", "1.2.3.4:80",
// "::1", "[::1]:80") and returns it without zone, IPv4-mapped addresses
// unmapped. Anything else gives the zero Addr.
func parse(s string) netip.Addr {
	s = strings.TrimSpace(s)
	if host, _, err := net.SplitHostPort(s); err == nil {
		s = host
	} else if len(s) > 1 && s[0] == '[' && s[len(s)-1] == ']' {
		s = s[1 : len(s)-1]
	}
	a, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}
	}
	return a.Unmap().WithZone("")
}
