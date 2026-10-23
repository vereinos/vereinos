package auth

import (
	"context"
	"log/slog"
	"sort"
	"strconv"
	"sync"
	"time"
)

// failFlushInterval is how often RunFailCounter writes the counts of
// minutes that have ended (a variable so tests can shorten it).
var failFlushInterval = 15 * time.Second

// failWriteTimeout bounds the writes of one flush or failed sign-in, which
// do not run on the request context.
const failWriteTimeout = 5 * time.Second

// failKey is one reason in one minute (UTC, truncated to the minute).
type failKey struct {
	reason string
	minute time.Time
}

// failCounter sums up failed sign-ins without an account. The first
// failure of a key is recorded at once; the map then holds the number of
// further failures until a flush writes them as one entry. Reasons are
// constants, so the map holds at most a few keys per minute.
type failCounter struct {
	mu     sync.Mutex
	counts map[failKey]int
}

func newFailCounter() *failCounter {
	return &failCounter{counts: map[failKey]int{}}
}

// add counts one failure and reports whether it is the first of its key.
func (c *failCounter) add(k failKey) (first bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	n, ok := c.counts[k]
	if !ok {
		c.counts[k] = 0
		return true
	}
	c.counts[k] = n + 1
	return false
}

// failBatch is the count of one key taken out of the counter.
type failBatch struct {
	key   failKey
	count int
}

// take removes all keys whose minute is before cutoff (all keys for a zero
// cutoff) and returns those with further failures, oldest minute first.
func (c *failCounter) take(cutoff time.Time) []failBatch {
	c.mu.Lock()
	var out []failBatch
	for k, n := range c.counts {
		if !cutoff.IsZero() && !k.minute.Before(cutoff) {
			continue
		}
		delete(c.counts, k)
		if n > 0 {
			out = append(out, failBatch{k, n})
		}
	}
	c.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		if !out[i].key.minute.Equal(out[j].key.minute) {
			return out[i].key.minute.Before(out[j].key.minute)
		}
		return out[i].key.reason < out[j].key.reason
	})
	return out
}

// failMinute is the counter minute of t.
func failMinute(t time.Time) time.Time {
	return t.UTC().Truncate(time.Minute)
}

// loginFailed records a failed sign-in and returns err. Nothing about the
// client (address, credential ID) is recorded. Per reason and minute only
// the first failure is written at once (count=1); the others are summed up
// and written as one entry after the minute (see flushFailures).
//
// The writes do not use the request context: a client that hangs up must
// not cancel the batch of an ended minute (its counts are already taken
// out of the counter) or its own first entry.
func (s *Service) loginFailed(ctx context.Context, reason string, err error) error {
	wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failWriteTimeout)
	defer cancel()
	minute := failMinute(s.now())
	s.flushFailures(wctx, minute)
	if s.fails.add(failKey{reason, minute}) {
		s.appendFailure(wctx, map[string]string{"reason": reason, "count": "1"})
	}
	return err
}

// flushFailures writes the summed-up failures of all minutes before cutoff
// (of all minutes for a zero cutoff). A count whose entry cannot be written
// is dropped, so a broken log is not retried endlessly.
func (s *Service) flushFailures(ctx context.Context, cutoff time.Time) {
	for _, b := range s.fails.take(cutoff) {
		s.appendFailure(ctx, map[string]string{
			"reason": b.key.reason,
			"count":  strconv.Itoa(b.count),
			"minute": b.key.minute.Format(time.RFC3339),
		})
	}
}

func (s *Service) appendFailure(ctx context.Context, details map[string]string) {
	if _, err := s.log.Append(ctx, systemEntry(actionLoginFailed, details)); err != nil {
		slog.ErrorContext(ctx, "auth: recording a failed sign-in failed", "err", err)
	}
}

// RunFailCounter writes the summed-up failed sign-ins of each ended minute
// about every 15 seconds until ctx ends. It does not write the current
// minute; call FlushFailures for that once no request can fail any more.
func (s *Service) RunFailCounter(ctx context.Context) {
	t := time.NewTicker(failFlushInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			wctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), failWriteTimeout)
			s.flushFailures(wctx, failMinute(s.now()))
			cancel()
		}
	}
}

// FlushFailures writes all summed-up failed sign-ins, including those of
// the current minute. Afterwards the counter is empty.
func (s *Service) FlushFailures(ctx context.Context) {
	s.flushFailures(ctx, time.Time{})
}
