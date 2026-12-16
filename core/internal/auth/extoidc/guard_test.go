package extoidc

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"testing"

	"github.com/vereinos/vereinos/core/internal/auth/extoidc/extoidctest"
)

func TestAllowedAddr(t *testing.T) {
	for addr, want := range map[string]bool{
		// Public.
		"142.250.185.78":       true,
		"20.190.160.1":         true,
		"2a00:1450:4001:82a::": true,
		"64:ff9b::8efa:b94e":   true, // NAT64 of 142.250.185.78
		// Loopback.
		"127.0.0.1": false,
		"127.8.9.1": false,
		"::1":       false,
		// Private and unique local.
		"10.0.0.2":       false,
		"172.16.0.1":     false,
		"172.31.255.254": false,
		"192.168.1.5":    false,
		"fc00::1":        false,
		"fd12:3456::1":   false,
		// Link-local, also the cloud metadata address.
		"169.254.169.254": false,
		"fe80::1":         false,
		"fe80::1%eth0":    false,
		// Unspecified.
		"0.0.0.0": false,
		"::":      false,
		// Multicast and broadcast.
		"224.0.0.1":       false,
		"239.255.255.250": false,
		"ff02::1":         false,
		"ff05::2":         false,
		"255.255.255.255": false,
		// Mapped and embedded internal addresses.
		"::ffff:127.0.0.1": false,
		"::ffff:10.1.2.3":  false,
		"64:ff9b::a00:2":   false, // NAT64 of 10.0.0.2
		"64:ff9b::7f00:1":  false, // NAT64 of 127.0.0.1
		"64:ff9b:1::a00:2": false,
		// Not public otherwise.
		"0.1.2.3":     false,
		"100.64.0.1":  false,
		"192.0.0.8":   false,
		"198.18.0.1":  false,
		"240.0.0.1":   false,
		"2001:db8::1": false,
		"100::1":      false,
		"fec0::1":     false,
	} {
		ip := netip.MustParseAddr(addr)
		if got := allowedAddr(ip); got != want {
			t.Errorf("allowedAddr(%s) = %v, want %v", addr, got, want)
		}
		if err := dialControl("tcp", netip.AddrPortFrom(ip, 443).String(), nil); (err == nil) != want {
			t.Errorf("dialControl(%s) = %v", addr, err)
		}
	}
	if err := dialControl("tcp", "not-an-address", nil); !errors.Is(err, ErrBlockedAddress) {
		t.Errorf("dialControl(garbage) = %v", err)
	}
}

// The production path, a Provider without a client of its own, does not
// reach the test provider on 127.0.0.1: neither by IP nor by a host name
// that resolves to it.
func TestDefaultClientRefusesInternalAddresses(t *testing.T) {
	idp := extoidctest.New(t)
	u, err := url.Parse(idp.Issuer)
	if err != nil {
		t.Fatal(err)
	}
	for _, issuer := range []string{idp.Issuer, "https://localhost:" + u.Port()} {
		p, err := New(issuer, idp.ClientID, idp.ClientSecret, Options{})
		if err != nil {
			t.Fatal(err)
		}
		_, err = p.Discover(context.Background())
		if !errors.Is(err, ErrProvider) || !errors.Is(err, ErrBlockedAddress) {
			t.Fatalf("%s: Discover = %v, want ErrBlockedAddress", issuer, err)
		}
	}
	if n := idp.Discovery.Load(); n != 0 {
		t.Fatalf("test provider got %d discovery requests", n)
	}
}

func TestDefaultClient(t *testing.T) {
	c := safeClient(nil)
	if c.Transport != guardedTransport || guardedTransport.Proxy != nil || c.Timeout != Timeout || c.CheckRedirect == nil {
		t.Fatalf("default client %+v", c)
	}
	// A client of its own (tests) keeps its transport.
	idp := extoidctest.New(t)
	if c := safeClient(idp.Client()); c.Transport == guardedTransport {
		t.Fatal("injected client got the guarded transport")
	}
}
