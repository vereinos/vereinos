package ingress

import (
	"net/http"
	"sync/atomic"
	"time"
)

// refusalInterval is the least time between two log lines for the same
// module and reason. Refusals can be caused by anyone; one line each could
// flood the journal, whose rate limit then drops all logs of the core.
const refusalInterval = 10 * time.Second

// refusalClockBack is how far a refusal may lie before the last line
// before the clock counts as gone back, which only a clock without
// monotonic reading does (Options.Now in tests); a line is due then.
// Smaller negative distances come from callers that read the clock just
// before the winner of the last line.
const refusalClockBack = time.Minute

// refusalLog throttles the warning for refused requests of one module and
// reason. It needs no lock, timer or goroutine; refusals counted after the
// last line are lost when the module is rebuilt.
type refusalLog struct {
	// base is the start of the time scale of last. Taken from time.Now it
	// carries the monotonic clock, so a jump of the wall clock does not
	// stretch the interval.
	base time.Time
	// last is the time of the last line as nanoseconds since base plus 1,
	// so that 0 still means no line yet; count holds the refusals since
	// then.
	last  atomic.Int64
	count atomic.Int64
}

// note counts one refusal at now. It returns the refusals to report, this
// one included, when a line is due and this caller won it, else 0.
func (l *refusalLog) note(now time.Time) int64 {
	l.count.Add(1)
	t := int64(now.Sub(l.base)) + 1
	last := l.last.Load()
	if d := t - last; last != 0 && d >= -int64(refusalClockBack) && d < int64(refusalInterval) {
		return 0
	}
	if !l.last.CompareAndSwap(last, t) {
		return 0
	}
	// Swap, not Load and Store: refusals counted meanwhile stay for the
	// next line.
	return l.count.Swap(0)
}

// refused logs a refusal of m for reason, at most once per refusalInterval.
func (m *module) refused(l *refusalLog, reason string) {
	if n := l.note(m.now()); n > 0 {
		m.log.Warn("ingress: request to a module refused", "module", m.id, "reason", reason, "status", http.StatusServiceUnavailable, "refused", n)
	}
}
