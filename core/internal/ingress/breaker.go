package ingress

import (
	"log/slog"
	"sync"
	"time"
)

// Circuit breaker settings (docs/ingress.md).
const (
	breakerThreshold = 5
	breakerOpenFor   = 30 * time.Second
)

type breakerState int

const (
	stateClosed breakerState = iota
	stateOpen
	stateHalfOpen
)

func (s breakerState) String() string {
	switch s {
	case stateOpen:
		return "open"
	case stateHalfOpen:
		return "half-open"
	default:
		return "closed"
	}
}

// outcome is how a proxied request ended for the breaker.
type outcome int

const (
	outcomeOK outcome = iota
	outcomeFailure
	// outcomeNeutral says nothing about the module (client went away, body
	// too large); it only frees the probe slot.
	outcomeNeutral
)

// breaker is the in-memory circuit breaker of one module. After
// breakerThreshold failures in a row it opens for breakerOpenFor; then one
// probe goes through, whose result closes or opens it again.
type breaker struct {
	module string
	now    func() time.Time
	log    *slog.Logger

	mu       sync.Mutex
	state    breakerState
	failures int
	openedAt time.Time
	probing  bool
}

// allow reports whether a request may go to the module. A request that
// was allowed must be followed by exactly one call to done.
func (b *breaker) allow() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	switch b.state {
	case stateOpen:
		if b.now().Sub(b.openedAt) < breakerOpenFor {
			return false
		}
		b.set(stateHalfOpen)
		b.probing = true
		return true
	case stateHalfOpen:
		if b.probing {
			return false
		}
		b.probing = true
		return true
	default:
		return true
	}
}

// tripped reports whether the breaker holds requests back or tests the
// module with a single probe: open or half-open.
func (b *breaker) tripped() bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.state != stateClosed
}

func (b *breaker) done(o outcome) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.state == stateHalfOpen {
		b.probing = false
		switch o {
		case outcomeOK:
			b.failures = 0
			b.set(stateClosed)
		case outcomeFailure:
			b.openedAt = b.now()
			b.set(stateOpen)
		}
		return
	}
	switch o {
	case outcomeOK:
		b.failures = 0
	case outcomeFailure:
		b.failures++
		if b.state == stateClosed && b.failures >= breakerThreshold {
			b.openedAt = b.now()
			b.set(stateOpen)
		}
	}
}

// set changes the state and logs the change; only the module ID and the
// state go to the log.
func (b *breaker) set(s breakerState) {
	if s == b.state {
		return
	}
	b.state = s
	if s == stateOpen {
		b.log.Warn("ingress: circuit breaker of a module changed", "module", b.module, "state", s.String())
		return
	}
	b.log.Info("ingress: circuit breaker of a module changed", "module", b.module, "state", s.String())
}
