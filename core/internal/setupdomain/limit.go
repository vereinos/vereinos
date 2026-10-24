package setupdomain

import (
	"sync"
	"time"
)

// Limits of the self-test (in memory; a restart resets them). One check
// sends at most a few DNS queries and, with tls "acme", one HTTP request
// per address of the host and of the wildcard name.
const (
	// accountInterval is the least time between two checks of one account.
	accountInterval = 10 * time.Second
	// windowChecks checks at most per window, over all accounts.
	windowChecks = 60
	window       = time.Hour
	// busyRetry is the wait suggested while another check runs; one takes
	// at most the time limit of certs.Check (15 s), usually a second.
	busyRetry = 5 * time.Second
)

// Error codes of a refused check (HTTP 429).
const (
	codeBusy    = "busy"
	codeLimited = "rate_limited"
)

// limiter lets one check run at a time, one per account every
// accountInterval and windowChecks per window.
type limiter struct {
	now func() time.Time

	mu      sync.Mutex
	running bool
	// last is the start of the latest check per account, kept for
	// accountInterval.
	last map[string]time.Time
	// starts are the starts within the window, oldest first.
	starts []time.Time
}

func newLimiter(now func() time.Time) *limiter {
	return &limiter{now: now, last: map[string]time.Time{}}
}

// begin starts a check for account. It returns the function that ends it,
// or the error code and the time to wait before the next try.
func (l *limiter) begin(account string) (release func(), code string, wait time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		return nil, codeBusy, busyRetry
	}
	now := l.now()
	for id, t := range l.last {
		if now.Sub(t) >= accountInterval {
			delete(l.last, id)
		}
	}
	for len(l.starts) > 0 && now.Sub(l.starts[0]) >= window {
		l.starts = l.starts[1:]
	}
	if t, ok := l.last[account]; ok {
		return nil, codeLimited, accountInterval - now.Sub(t)
	}
	if len(l.starts) >= windowChecks {
		return nil, codeLimited, window - now.Sub(l.starts[0])
	}
	l.running = true
	l.last[account] = now
	l.starts = append(l.starts, now)
	return func() {
		l.mu.Lock()
		l.running = false
		l.mu.Unlock()
	}, "", 0
}
