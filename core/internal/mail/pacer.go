package mail

import (
	"context"
	"errors"
	"sync"
	"time"
)

// MaxAttempts is how many tries a mail gets: after the 1st to 4th
// temporary failure it waits Backoff, the 5th counts as final. Backoff(5)
// exists only because the contract names five waits; no mail uses it.
const MaxAttempts = 5

// MaxHold is the longest Hold after one failure of the server: long
// enough for a server to recover from a short outage, short enough that
// mandatory notices and other recipients do not wait for an hour.
const MaxHold = 5 * time.Minute

// backoff is the wait after the 1st to 5th temporary failure, like the
// deferred queue of Postfix.
var backoff = [MaxAttempts]time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour, 4 * time.Hour}

// Backoff returns how long a mail waits after its attempt-th temporary
// failure (1 to MaxAttempts): 1, 5, 15, 60 and 240 minutes. Outside that
// range it returns 0: there is no further try.
func Backoff(attempt int) time.Duration {
	if attempt < 1 || attempt > MaxAttempts {
		return 0
	}
	return backoff[attempt-1]
}

// HoldFor returns how long all mail of the core waits after err, the
// attempts-th temporary failure of one mail: 0 unless the server or the
// connection failed (SendError.Server), else Backoff(attempts) but at most
// MaxHold.
func HoldFor(err error, attempts int) time.Duration {
	var se *SendError
	if !errors.As(err, &se) || !se.Temporary || !se.Server {
		return 0
	}
	return min(Backoff(attempts), MaxHold)
}

// Retry reports whether the attempts-th failure err of a mail is worth
// another try: a temporary failure before the last attempt. stopped means
// the worker was stopped during the send (shutdown); then only a failure
// before the end of the data counts, since the server may have taken the
// mail otherwise and a second try would send it twice.
func Retry(err error, attempts int, stopped bool) bool {
	var se *SendError
	if !errors.As(err, &se) || !se.Temporary || attempts >= MaxAttempts {
		return false
	}
	return !stopped || !se.MaybeAccepted
}

// Temporary reports whether err is a failure worth another try later
// (SendError.Temporary).
func Temporary(err error) bool {
	var se *SendError
	return errors.As(err, &se) && se.Temporary
}

// Limits is the pace of the mailbox.
type Limits struct {
	PerMinute int
	PerHour   int
}

// Limits returns the pace stored with the mailbox, the defaults without
// one. A failure to read gives the defaults as well: pacing must not stop
// the mail.
func (s *Service) Limits(ctx context.Context) Limits {
	r, err := load(ctx, s.st.DB())
	if err != nil {
		if !errors.Is(err, ErrNotConfigured) {
			s.logger.WarnContext(ctx, "mail: reading the pace failed; the defaults apply", "err", err)
		}
		return Limits{PerMinute: DefaultPerMinute, PerHour: DefaultPerHour}
	}
	return Limits{PerMinute: r.PerMinute, PerHour: r.PerHour}
}

// Pacer keeps the pace of the mailbox for every worker of the core that
// sends through it (club mail, module mail): mails per minute as an even
// gap, mails per hour over the last hour. After a failure of the server
// Hold stops all of them for a while (HoldFor, at most MaxHold): if the
// server is in trouble, the core waits instead of burning its queues. It
// lives in memory only; after a restart the first mail waits one gap and
// the count of the hour starts anew. It is safe for concurrent use.
type Pacer struct {
	limits func(ctx context.Context) Limits
	now    func() time.Time

	mu   sync.Mutex
	last time.Time
	hour []time.Time
	hold time.Time
}

// NewPacer returns a Pacer that reads its limits from limits at every
// Take; limits nil means the defaults, now nil means time.Now.
func NewPacer(limits func(ctx context.Context) Limits, now func() time.Time) *Pacer {
	if limits == nil {
		limits = func(context.Context) Limits { return Limits{PerMinute: DefaultPerMinute, PerHour: DefaultPerHour} }
	}
	if now == nil {
		now = time.Now
	}
	return &Pacer{limits: limits, now: now, last: now()}
}

// Take reserves the next mail. It returns 0 if the mail may go out now
// and counts it; else how long to wait before asking again, and counts
// nothing.
func (p *Pacer) Take(ctx context.Context) time.Duration {
	l := p.limits(ctx)
	if l.PerMinute < 1 || l.PerMinute > MaxPerMinute {
		l.PerMinute = DefaultPerMinute
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	now := p.now()
	wait := max(p.hold.Sub(now), p.last.Add(time.Minute/time.Duration(l.PerMinute)).Sub(now))
	cut := 0
	for cut < len(p.hour) && !p.hour[cut].After(now.Add(-time.Hour)) {
		cut++
	}
	p.hour = p.hour[cut:]
	if l.PerHour > 0 && len(p.hour) >= l.PerHour {
		wait = max(wait, p.hour[len(p.hour)-l.PerHour].Add(time.Hour).Sub(now))
	}
	if wait > 0 {
		return wait
	}
	p.last = now
	// The gap keeps this at MaxPerMinute*60 entries at most.
	p.hour = append(p.hour, now)
	return 0
}

// Hold lets no mail go out before until; an earlier until than the
// current hold changes nothing.
func (p *Pacer) Hold(until time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if until.After(p.hold) {
		p.hold = until
	}
}

// Wait takes the next mail as soon as the pace allows, sleeping with
// sleep in between. It reports whether it had to wait.
func (p *Pacer) Wait(ctx context.Context, sleep func(ctx context.Context, d time.Duration) error) (bool, error) {
	waited := false
	for {
		d := p.Take(ctx)
		if d <= 0 {
			return waited, nil
		}
		waited = true
		if err := sleep(ctx, d); err != nil {
			return waited, err
		}
	}
}
