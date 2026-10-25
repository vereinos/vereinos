package calendar

import (
	"math"
	"net/netip"
	"sync"
	"time"
)

// Limits of the iCal feed: calendar apps fetch every few minutes at most;
// more is guessing or a broken client.
const (
	tokenRatePerMin = 6
	addrRatePerMin  = 60
	maxLimiterKeys  = 10_000
	limiterSweep    = time.Minute
)

// bucket is a token bucket (the pattern of auth/ratelimit.go).
type bucket struct {
	tokens float64
	last   time.Time
}

func (b *bucket) refill(now time.Time, perSec, burst float64) {
	if d := now.Sub(b.last).Seconds(); d > 0 {
		b.tokens = math.Min(burst, b.tokens+d*perSec)
	}
	b.last = now
}

// limiter keeps one bucket per key, in memory only and only until the
// bucket is full again.
type limiter struct {
	mu        sync.Mutex
	now       func() time.Time
	perSec    float64
	burst     float64
	maxKeys   int
	keys      map[string]*bucket
	lastSweep time.Time
}

// newLimiter allows perMin requests per minute and key, all of them at
// once after a quiet minute.
func newLimiter(perMin int, now func() time.Time) *limiter {
	return &limiter{now: now, perSec: float64(perMin) / 60, burst: float64(perMin), maxKeys: maxLimiterKeys,
		keys: map[string]*bucket{}, lastSweep: now()}
}

// allow takes one token for key. If it may not proceed, allow returns
// false and how long to wait.
func (l *limiter) allow(key string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= limiterSweep {
		l.sweep(now)
	}
	b, ok := l.keys[key]
	if !ok {
		if len(l.keys) >= l.maxKeys {
			l.sweep(now)
		}
		if len(l.keys) >= l.maxKeys {
			// Fail closed: a flood of keys must not grow memory.
			return false, time.Duration(l.burst / l.perSec * float64(time.Second))
		}
		b = &bucket{tokens: l.burst, last: now}
		l.keys[key] = b
	}
	b.refill(now, l.perSec, l.burst)
	if b.tokens < 1 {
		return false, time.Duration((1 - b.tokens) / l.perSec * float64(time.Second))
	}
	b.tokens--
	return true, 0
}

func (l *limiter) sweep(now time.Time) {
	for k, b := range l.keys {
		b.refill(now, l.perSec, l.burst)
		if b.tokens >= l.burst {
			delete(l.keys, k)
		}
	}
	l.lastSweep = now
}

// addrKey is the bucket of a client address; IPv6 per /64, requests
// without a valid address share one bucket.
func addrKey(addr netip.Addr) string {
	if !addr.IsValid() {
		return ""
	}
	addr = addr.Unmap().WithZone("")
	if addr.Is6() {
		p, _ := addr.Prefix(64)
		return p.String()
	}
	return addr.String()
}
