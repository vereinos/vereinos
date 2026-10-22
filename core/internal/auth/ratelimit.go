package auth

import (
	"math"
	"net"
	"net/netip"
	"sync"
	"time"
)

// Limits for POST requests under Prefix except signing out: per client
// address and for all clients together. They slow down guessing and keep
// the WebAuthn checks and database writes from eating the small server.
const (
	hostRatePerMin   = 10
	hostBurst        = 5
	globalRatePerMin = 60
	globalBurst      = 30
	maxLimiterHosts  = 10_000
	limiterSweep     = time.Minute
)

type bucket struct {
	tokens float64
	last   time.Time
}

// refill adds the tokens earned since last, up to burst.
func (b *bucket) refill(now time.Time, perSec, burst float64) {
	if d := now.Sub(b.last).Seconds(); d > 0 {
		b.tokens = math.Min(burst, b.tokens+d*perSec)
	}
	b.last = now
}

// wait is how long until the bucket holds one token.
func (b *bucket) wait(perSec float64) time.Duration {
	return time.Duration((1 - b.tokens) / perSec * float64(time.Second))
}

// limit is a token bucket rate.
type limit struct {
	perSec float64
	burst  float64
}

// rateLimiter is a token bucket per client address plus a global one.
// Addresses live only in memory and only until their bucket is full again.
type rateLimiter struct {
	mu        sync.Mutex
	now       func() time.Time
	host      limit
	all       limit
	maxHosts  int
	hosts     map[string]*bucket
	global    bucket
	lastSweep time.Time
}

func newRateLimiter(now func() time.Time) *rateLimiter {
	t := now()
	return &rateLimiter{
		now:       now,
		host:      limit{perSec: hostRatePerMin / 60.0, burst: hostBurst},
		all:       limit{perSec: globalRatePerMin / 60.0, burst: globalBurst},
		maxHosts:  maxLimiterHosts,
		hosts:     map[string]*bucket{},
		global:    bucket{tokens: globalBurst, last: t},
		lastSweep: t,
	}
}

// allow takes one token for the client at remoteAddr. If it may not
// proceed, allow returns false and how long to wait.
func (l *rateLimiter) allow(remoteAddr string) (bool, time.Duration) {
	key := clientKey(remoteAddr)
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= limiterSweep {
		l.sweep(now)
	}
	b, ok := l.hosts[key]
	if !ok {
		if len(l.hosts) >= l.maxHosts {
			l.sweep(now)
		}
		if len(l.hosts) >= l.maxHosts {
			// Fail closed: a flood of addresses must not grow memory.
			return false, time.Duration(l.host.burst / l.host.perSec * float64(time.Second))
		}
		b = &bucket{tokens: l.host.burst, last: now}
		l.hosts[key] = b
	}
	b.refill(now, l.host.perSec, l.host.burst)
	l.global.refill(now, l.all.perSec, l.all.burst)
	if b.tokens < 1 {
		return false, b.wait(l.host.perSec)
	}
	if l.global.tokens < 1 {
		return false, l.global.wait(l.all.perSec)
	}
	b.tokens--
	l.global.tokens--
	return true, 0
}

// sweep forgets addresses whose bucket has filled up again: they would
// start over with a full bucket anyway.
func (l *rateLimiter) sweep(now time.Time) {
	for k, b := range l.hosts {
		b.refill(now, l.host.perSec, l.host.burst)
		if b.tokens >= l.host.burst {
			delete(l.hosts, k)
		}
	}
	l.lastSweep = now
}

// clientKey is the host of remoteAddr. IPv6 clients usually own a whole
// /64, so they are limited per /64.
func clientKey(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	addr, err := netip.ParseAddr(host)
	if err != nil {
		return host
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}
