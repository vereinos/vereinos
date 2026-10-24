package certs

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// CheckPublic probes nothing when a resolved address is not public and
// names those addresses; with public addresses only it is Check.
func TestCheckPublic(t *testing.T) {
	f := newFixture(t, fixtureOpts{})
	m := f.manager()
	m.checkTimeout = 300 * time.Millisecond
	var dials atomic.Int32
	inner := m.dial
	m.dial = func(ctx context.Context, network, addr string) (net.Conn, error) {
		dials.Add(1)
		return inner(ctx, network, addr)
	}
	a := netip.MustParseAddr
	for _, tc := range []struct {
		name  string
		addrs []netip.Addr
		want  string
		bad   []netip.Addr
	}{
		{"private", []netip.Addr{a("10.0.0.5")}, ReasonNotPublic, []netip.Addr{a("10.0.0.5")}},
		{"loopback next to own", []netip.Addr{ourIP, a("127.0.0.1")}, ReasonNotPublic, []netip.Addr{a("127.0.0.1")}},
		{"link-local", []netip.Addr{a("fe80::1")}, ReasonNotPublic, []netip.Addr{a("fe80::1")}},
		{"cgnat", []netip.Addr{a("100.64.0.1"), ourIP6}, ReasonNotPublic, []netip.Addr{a("100.64.0.1")}},
		{"ula", []netip.Addr{a("fd00::1")}, ReasonNotPublic, []netip.Addr{a("fd00::1")}},
		{"all of them", []netip.Addr{a("10.0.0.5"), a("127.0.0.1"), a("fe80::1"), a("100.64.0.1"), a("fd00::1")},
			ReasonNotPublic, []netip.Addr{a("10.0.0.5"), a("100.64.0.1"), a("127.0.0.1"), a("fd00::1"), a("fe80::1")}},
		{"nat64 private", []netip.Addr{ourIP, a("64:ff9b:1::a00:5")}, ReasonNotPublic, []netip.Addr{a("64:ff9b:1::a00:5")}},
		{"6to4 private", []netip.Addr{a("2002:a00:5::1")}, ReasonNotPublic, []netip.Addr{a("2002:a00:5::1")}},
		{"documentation", []netip.Addr{a("203.0.113.10")}, ReasonNotPublic, []netip.Addr{a("203.0.113.10")}},
		{"mapped private", []netip.Addr{netip.AddrFrom16(a("192.168.1.1").As16())}, ReasonNotPublic, []netip.Addr{a("192.168.1.1")}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := strings.ReplaceAll(tc.name, " ", "-") + ".verein.example"
			f.setDNS(host, tc.addrs...)
			before := dials.Load()
			got := m.CheckPublic(context.Background(), host)
			if got.Reason != tc.want || !slices.Equal(got.Addrs, tc.bad) {
				t.Fatalf("CheckPublic = %q %v, want %q %v", got.Reason, got.Addrs, tc.want, tc.bad)
			}
			if n := dials.Load() - before; n != 0 {
				t.Fatalf("dialed %d times, want none", n)
			}
		})
	}

	// Public addresses only: the same as Check, with probes.
	for _, tc := range []struct {
		name  string
		addrs []netip.Addr
	}{
		{"own", []netip.Addr{ourIP, ourIP6}},
		{"foreign", []netip.Addr{ourIP, foreignIP}},
		{"closed", []netip.Addr{deadIP}},
		{"none", nil},
	} {
		t.Run("public "+tc.name, func(t *testing.T) {
			host := "public-" + tc.name + ".verein.example"
			if tc.addrs != nil {
				f.setDNS(host, tc.addrs...)
			}
			want := m.Check(context.Background(), host)
			before := dials.Load()
			got := m.CheckPublic(context.Background(), host)
			if got.Reason != want.Reason || !slices.Equal(got.Addrs, want.Addrs) {
				t.Fatalf("CheckPublic = %+v, Check = %+v", got, want)
			}
			if n := dials.Load() - before; n != int32(len(tc.addrs)) {
				t.Fatalf("dialed %d times, want %d", n, len(tc.addrs))
			}
		})
	}
	if n := f.prod.Requests() + f.staging.Requests(); n != 0 {
		t.Fatalf("the CA got %d requests", n)
	}
}

// resolverFunc adapts a function to Resolver.
type resolverFunc func(ctx context.Context, host string) ([]netip.Addr, error)

func (r resolverFunc) LookupNetIP(ctx context.Context, _, host string) ([]netip.Addr, error) {
	return r(ctx, host)
}

func TestCheckDNS(t *testing.T) {
	a := netip.MustParseAddr
	own := []netip.Addr{ourIP, ourIP6}
	notFound := &net.DNSError{Err: "no such host", IsNotFound: true}
	timeout := &net.DNSError{Err: "i/o timeout", IsTimeout: true}
	for _, tc := range []struct {
		name  string
		addrs []netip.Addr
		err   error
		own   []netip.Addr
		want  string
		bad   []netip.Addr
	}{
		{"own addresses", []netip.Addr{ourIP6, ourIP}, nil, own, ReasonOK, nil},
		{"mapped own address", []netip.Addr{netip.AddrFrom16(ourIP.As16())}, nil, own, ReasonOK, nil},
		{"no such host", nil, notFound, own, ReasonDNSMissing, nil},
		{"no records", []netip.Addr{}, nil, own, ReasonDNSMissing, nil},
		{"timeout", nil, timeout, own, ReasonTimeout, nil},
		{"private", []netip.Addr{ourIP, a("10.0.0.5")}, nil, own, ReasonNotPublic, []netip.Addr{a("10.0.0.5")}},
		{"other host", []netip.Addr{ourIP, foreignIP, foreignIP6}, nil, own, ReasonDNSOtherHost, []netip.Addr{foreignIP, foreignIP6}},
		{"empty own", []netip.Addr{foreignIP, foreignIP6}, nil, nil, ReasonOK, nil},
		{"own without IPv4 (NAT)", []netip.Addr{foreignIP, ourIP6}, nil, []netip.Addr{ourIP6}, ReasonOK, nil},
		{"own without IPv4, foreign IPv6", []netip.Addr{foreignIP, foreignIP6}, nil, []netip.Addr{ourIP6}, ReasonDNSOtherHost, []netip.Addr{foreignIP6}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asked string
			r := resolverFunc(func(_ context.Context, host string) ([]netip.Addr, error) {
				asked = host
				return slices.Clone(tc.addrs), tc.err
			})
			got := CheckDNS(context.Background(), r, "Verein.Example.", tc.own)
			if got.Reason != tc.want || !slices.Equal(got.Addrs, tc.bad) {
				t.Fatalf("CheckDNS = %q %v, want %q %v", got.Reason, got.Addrs, tc.want, tc.bad)
			}
			if asked != coreHost {
				t.Fatalf("asked for %q", asked)
			}
		})
	}

	// A resolver that does not answer before the deadline.
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	hang := resolverFunc(func(ctx context.Context, _ string) ([]netip.Addr, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	})
	if got := CheckDNS(ctx, hang, coreHost, own); got.Reason != ReasonTimeout {
		t.Fatalf("CheckDNS with a hanging resolver = %+v", got)
	}
}

func TestIsPublic(t *testing.T) {
	for _, tc := range []struct {
		addr string
		want bool
	}{
		// Public (example addresses of hosting and CDN networks, data only).
		{"5.9.10.10", true}, {"8.8.8.8", true}, {"151.101.0.7", true},
		{"2a01:4f8:10::10", true}, {"2a01:4f8::1", true}, {"::ffff:5.9.10.10", true},
		{"64:ff9b::509:a0a", true}, // NAT64 of 5.9.10.10
		{"2002:509:a0a::1", true},  // 6to4 of 5.9.10.10
		{"2001:200::1", true},      // just above 2001::/23
		// IPv4 that is not public.
		{"10.0.0.5", false}, {"172.16.0.1", false}, {"192.168.1.1", false},
		{"127.0.0.1", false}, {"127.0.1.1", false}, {"169.254.1.1", false},
		{"100.64.0.1", false}, {"100.127.255.254", false}, // carrier-grade NAT
		{"0.0.0.0", false}, {"0.1.2.3", false},
		{"224.0.0.1", false}, {"239.255.255.250", false}, // multicast
		{"192.0.0.1", false}, {"192.0.0.170", false}, // IETF protocol assignments
		{"198.18.0.1", false}, {"198.19.255.254", false}, // benchmarking
		{"240.0.0.1", false}, {"255.255.255.254", false}, {"255.255.255.255", false},
		{"192.0.2.1", false}, {"198.51.100.7", false}, {"203.0.113.10", false}, // documentation
		// IPv6 that is not public.
		{"::", false}, {"::1", false}, {"fe80::1", false}, {"fd00::1", false}, {"fc00::1", false},
		{"ff02::1", false}, {"ff0e::1", false}, // multicast
		{"::ffff:10.0.0.1", false},
		{"::7f00:1", false}, {"::509:a0a", false}, // IPv4-compatible, even with a public IPv4
		{"::ffff:0:509:a0a", false},                                                       // IPv4-translated
		{"64:ff9b::a00:5", false}, {"64:ff9b::7f00:1", false}, {"64:ff9b::c612:1", false}, // NAT64 of internal IPv4
		{"64:ff9b:1::7f00:1", false}, {"64:ff9b:1::509:a0a", false}, // NAT64 local use
		{"2002:a00:5::1", false}, {"2002:c0a8:101::1", false}, {"2002:7f00:1::", false}, // 6to4 of internal IPv4
		{"fec0::1", false}, {"feff::1", false}, // site-local
		{"100::1", false},                               // discard
		{"100:0:0:1::1", false}, {"100:0:0:2::1", true}, // dummy prefix (RFC 9780)
		{"3fff::1", false}, {"3fff:fff::1", false}, {"3fff:1000::1", true}, // documentation (RFC 9637)
		{"5f00::1", false}, {"5f00:ffff::1", false}, // SRv6 SIDs (RFC 9602)
		{"2001::1", false}, {"2001:0:4136:e378::1", false}, // Teredo
		{"2001:20::1", false}, {"2001:2f:ffff::1", false}, // ORCHIDv2
		{"2001:1ff::1", false},                               // rest of 2001::/23
		{"2001:db8::10", false}, {"2001:db8:ffff::1", false}, // documentation
	} {
		if got := IsPublic(netip.MustParseAddr(tc.addr)); got != tc.want {
			t.Errorf("IsPublic(%s) = %v, want %v", tc.addr, got, tc.want)
		}
	}
	if IsPublic(netip.Addr{}) {
		t.Error("the zero Addr is public")
	}
}
