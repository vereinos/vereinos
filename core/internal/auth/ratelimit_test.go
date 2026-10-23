package auth

import (
	"fmt"
	"net/netip"
	"testing"
	"time"
)

func TestRateLimiterPerHost(t *testing.T) {
	c := &clock{t: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)}
	l := newRateLimiter(c.now)
	for i := range hostBurst {
		if ok, _ := l.allow(at("192.0.2.1:1000")); !ok {
			t.Fatalf("request %d refused within the burst", i+1)
		}
	}
	ok, wait := l.allow(at("192.0.2.1:2000"))
	if ok || wait != 6*time.Second {
		t.Fatalf("after the burst: ok=%v wait=%v, want refused for 6s", ok, wait)
	}
	if ok, _ := l.allow(at("192.0.2.2:1000")); !ok {
		t.Fatal("another host was refused")
	}
	// A steady 10 per minute keeps going.
	for i := range 20 {
		c.advance(6 * time.Second)
		if ok, _ := l.allow(at("192.0.2.1:1000")); !ok {
			t.Fatalf("steady request %d refused", i+1)
		}
	}
}

func TestRateLimiterGlobal(t *testing.T) {
	c := &clock{t: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)}
	l := newRateLimiter(c.now)
	for i := range globalBurst {
		if ok, _ := l.allow(at(fmt.Sprintf("192.0.2.%d:1", i+1))); !ok {
			t.Fatalf("request %d refused within the global burst", i+1)
		}
	}
	ok, wait := l.allow(at("198.51.100.1:1"))
	if ok || wait != time.Second {
		t.Fatalf("over the global limit: ok=%v wait=%v, want refused for 1s", ok, wait)
	}
	c.advance(time.Second)
	if ok, _ := l.allow(at("198.51.100.1:1")); !ok {
		t.Fatal("refused after the global bucket refilled")
	}
}

func TestRateLimiterForgetsAndBoundsHosts(t *testing.T) {
	c := &clock{t: time.Date(2026, 10, 22, 9, 0, 0, 0, time.UTC)}
	l := newRateLimiter(c.now)
	l.all = limit{perSec: 1000, burst: 1e9}
	l.global.tokens = 1e9
	l.maxHosts = 3
	for i := range 3 {
		l.allow(at(fmt.Sprintf("192.0.2.%d:1", i+1)))
	}
	ok, wait := l.allow(at("192.0.2.9:1"))
	if ok || wait <= 0 || len(l.hosts) != 3 {
		t.Fatalf("full table: ok=%v wait=%v hosts=%d, want refused and 3 hosts", ok, wait, len(l.hosts))
	}
	// After 6 s each bucket has regained its one token and is full again.
	c.advance(6 * time.Second)
	if ok, _ := l.allow(at("192.0.2.9:1")); !ok || len(l.hosts) != 1 {
		t.Fatalf("after refill: ok=%v hosts=%d, want allowed with only the new host kept", ok, len(l.hosts))
	}
	// The periodic sweep forgets idle hosts as well.
	l.maxHosts = maxLimiterHosts
	l.allow(at("192.0.2.10:1"))
	c.advance(limiterSweep)
	l.allow(at("192.0.2.11:1"))
	if len(l.hosts) != 1 {
		t.Fatalf("hosts after sweep = %d, want 1", len(l.hosts))
	}
}

func TestClientKey(t *testing.T) {
	cases := map[string]string{
		"192.0.2.1:1234":             "192.0.2.1",
		"[2001:db8:1:2:3:4:5:6]:443": "2001:db8:1:2::/64",
		"[2001:db8:1:2:ffff::1]:443": "2001:db8:1:2::/64",
		"[::ffff:192.0.2.1]:80":      "192.0.2.1",
		"[fe80::1%eth0]:80":          "fe80::/64",
	}
	for in, want := range cases {
		if got := clientKey(at(in)); got != want {
			t.Errorf("clientKey(%q) = %q, want %q", in, got, want)
		}
	}
	if got := clientKey(netip.Addr{}); got != "" {
		t.Errorf("clientKey(invalid) = %q, want the shared key %q", got, "")
	}
}

// at is the address of host:port s, as clientaddr.From returns it for a
// connection without trusted proxies.
func at(s string) netip.Addr {
	return netip.MustParseAddrPort(s).Addr()
}
