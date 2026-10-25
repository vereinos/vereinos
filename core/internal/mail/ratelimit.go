package mail

import (
	"math"
	"sync"
	"time"
)

// Limits of test mails, per account and for all accounts together. A test
// mail is a connection to a server of the admin's choosing; the limit keeps
// it from serving as a mail cannon or a port scanner.
const (
	testPerAccountPerHour = 5
	testAllPerHour        = 20
	maxLimiterAccounts    = 10_000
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

func (b *bucket) wait(perSec float64) time.Duration {
	return time.Duration((1 - b.tokens) / perSec * float64(time.Second))
}

type limit struct{ perSec, burst float64 }

// testLimiter keeps a bucket per account and one for all. Account IDs live
// only in memory and only until their bucket is full again.
type testLimiter struct {
	mu       sync.Mutex
	now      func() time.Time
	account  limit
	all      limit
	accounts map[string]*bucket
	global   bucket
}

func newTestLimiter(now func() time.Time) *testLimiter {
	return &testLimiter{
		now:      now,
		account:  limit{perSec: testPerAccountPerHour / 3600.0, burst: testPerAccountPerHour},
		all:      limit{perSec: testAllPerHour / 3600.0, burst: testAllPerHour},
		accounts: map[string]*bucket{},
		global:   bucket{tokens: testAllPerHour, last: now()},
	}
}

// allow takes one token for account. If it may not proceed, allow returns
// false and how long to wait.
func (l *testLimiter) allow(account string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	b, ok := l.accounts[account]
	if !ok {
		if len(l.accounts) >= maxLimiterAccounts {
			l.sweep(now)
		}
		if len(l.accounts) >= maxLimiterAccounts {
			// Fail closed: a flood of accounts must not grow memory.
			return false, time.Duration(l.account.burst / l.account.perSec * float64(time.Second))
		}
		b = &bucket{tokens: l.account.burst, last: now}
		l.accounts[account] = b
	}
	b.refill(now, l.account.perSec, l.account.burst)
	l.global.refill(now, l.all.perSec, l.all.burst)
	if b.tokens < 1 {
		return false, b.wait(l.account.perSec)
	}
	if l.global.tokens < 1 {
		return false, l.global.wait(l.all.perSec)
	}
	b.tokens--
	l.global.tokens--
	return true, 0
}

func (l *testLimiter) sweep(now time.Time) {
	for k, b := range l.accounts {
		b.refill(now, l.account.perSec, l.account.burst)
		if b.tokens >= l.account.burst {
			delete(l.accounts, k)
		}
	}
}
