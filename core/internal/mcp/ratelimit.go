package mcp

import (
	"math"
	"net/http"
	"net/netip"
	"strconv"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/clientaddr"
)

// Limits. Path: a request without a valid access token per client address
// and overall, one with a valid token per account and overall. The two
// never share a bucket, so a flood without token cannot lock out the
// connected clients. The OAuth endpoints: per client address and overall,
// as at sign-in (auth/ratelimit.go); a refresh with a live refresh token
// counts per connection instead, so other addresses cannot block it.
const (
	callsPerMin    = 30
	callsBurst     = 10
	allCallsPerMin = 300
	allCallsBurst  = 60
	anonPerMin     = 60
	anonBurst      = 20
	allAnonPerMin  = 300
	allAnonBurst   = 60
	oauthPerMin    = 10
	oauthBurst     = 5
	allOAuthPerMin = 60
	allOAuthBurst  = 30
	maxLimiterKeys = 10_000
	limiterSweep   = time.Minute
)

type limit struct{ perMin, burst float64 }

func (l limit) perSec() float64 { return l.perMin / 60 }

type bucket struct {
	tokens float64
	last   time.Time
}

func (b *bucket) refill(now time.Time, l limit) {
	if d := now.Sub(b.last).Seconds(); d > 0 {
		b.tokens = math.Min(l.burst, b.tokens+d*l.perSec())
	}
	b.last = now
}

// wait is how long until the bucket holds one token.
func (b *bucket) wait(l limit) time.Duration {
	return time.Duration((1 - b.tokens) / l.perSec() * float64(time.Second))
}

// limiter is a token bucket per key plus, unless all is zero, a global
// one. Keys live only in memory and only until their bucket is full again.
type limiter struct {
	mu        sync.Mutex
	now       func() time.Time
	one, all  limit
	keys      map[string]*bucket
	global    bucket
	lastSweep time.Time
}

func newLimiter(now func() time.Time, one, all limit) *limiter {
	t := now()
	return &limiter{now: now, one: one, all: all, keys: map[string]*bucket{}, global: bucket{tokens: all.burst, last: t}, lastSweep: t}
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
		if len(l.keys) >= maxLimiterKeys {
			l.sweep(now)
		}
		if len(l.keys) >= maxLimiterKeys {
			// Fail closed: a flood of keys must not grow memory.
			return false, time.Duration(l.one.burst / l.one.perSec() * float64(time.Second))
		}
		b = &bucket{tokens: l.one.burst, last: now}
		l.keys[key] = b
	}
	b.refill(now, l.one)
	if b.tokens < 1 {
		return false, b.wait(l.one)
	}
	if l.all.perMin > 0 {
		l.global.refill(now, l.all)
		if l.global.tokens < 1 {
			return false, l.global.wait(l.all)
		}
		l.global.tokens--
	}
	b.tokens--
	return true, 0
}

func (l *limiter) sweep(now time.Time) {
	for k, b := range l.keys {
		b.refill(now, l.one)
		if b.tokens >= l.one.burst {
			delete(l.keys, k)
		}
	}
	l.lastSweep = now
}

// tooMany answers 429 with Retry-After in whole seconds.
func tooMany(w http.ResponseWriter, wait time.Duration) {
	secs := max(1, int(math.Ceil(wait.Seconds())))
	w.Header().Set("Retry-After", strconv.Itoa(secs))
	writeJSON(w, http.StatusTooManyRequests, oauthError{Error: "rate_limited"})
}

// limitOAuth limits next per client address: IPv6 per /64, requests
// without a valid address (Unix socket) share one bucket.
func (s *Service) limitOAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := s.oauth.allow(addrKey(clientaddr.From(r))); !ok {
			tooMany(w, wait)
			return
		}
		next(w, r)
	}
}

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
