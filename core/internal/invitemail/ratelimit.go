package invitemail

import (
	"math"
	"sync"
	"time"
)

// Limits of invitation mails per hour, per account and for all accounts
// together. Each goes to a stored address only, but a stolen session must
// not flood the members' inboxes or the club's mailbox.
const (
	perAccountPerHour  = 30
	allPerHour         = 100
	maxLimiterAccounts = 10_000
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

// limiter keeps a bucket per account and one for all. Account IDs live
// only in memory and only until their bucket is full again.
type limiter struct {
	mu       sync.Mutex
	now      func() time.Time
	accounts map[string]*bucket
	global   bucket
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, accounts: map[string]*bucket{}, global: bucket{tokens: allPerHour, last: now()}}
}

const (
	accountPerSec = perAccountPerHour / 3600.0
	allPerSec     = allPerHour / 3600.0
)

// allow takes one token for account, or reports false if either bucket is
// empty.
func (l *limiter) allow(account string) bool {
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
			return false
		}
		b = &bucket{tokens: perAccountPerHour, last: now}
		l.accounts[account] = b
	}
	b.refill(now, accountPerSec, perAccountPerHour)
	l.global.refill(now, allPerSec, allPerHour)
	if b.tokens < 1 || l.global.tokens < 1 {
		return false
	}
	b.tokens--
	l.global.tokens--
	return true
}

// wait returns how long until account may send again, 0 if it may now.
// It takes no token.
func (l *limiter) wait(account string) time.Duration {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.global.refill(now, allPerSec, allPerHour)
	wait := time.Duration(0)
	if l.global.tokens < 1 {
		wait = time.Duration((1 - l.global.tokens) / allPerSec * float64(time.Second))
	}
	if b, ok := l.accounts[account]; ok {
		b.refill(now, accountPerSec, perAccountPerHour)
		if b.tokens < 1 {
			wait = max(wait, time.Duration((1-b.tokens)/accountPerSec*float64(time.Second)))
		}
	}
	return wait
}

func (l *limiter) sweep(now time.Time) {
	for k, b := range l.accounts {
		b.refill(now, accountPerSec, perAccountPerHour)
		if b.tokens >= perAccountPerHour {
			delete(l.accounts, k)
		}
	}
}
