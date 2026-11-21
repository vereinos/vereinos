package mail

import (
	"context"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func (c *fakeClock) sleep(_ context.Context, d time.Duration) error {
	c.t = c.t.Add(d)
	return nil
}

// The pace holds in every window: at most PerMinute mails a minute and
// PerHour an hour; a hold stops everything until it ends; the limits are
// read at every Take.
func TestPacer(t *testing.T) {
	ctx := t.Context()
	for _, tc := range []struct {
		name            string
		limits          Limits
		mails           int
		perMin, perHour int
	}{
		{"default", Limits{PerMinute: 20}, 100, 20, 0},
		{"per hour", Limits{PerMinute: 5, PerHour: 12}, 40, 5, 12},
		{"fast", Limits{PerMinute: 60, PerHour: 100}, 250, 60, 100},
		{"invalid falls back to the default", Limits{PerMinute: 0}, 50, 20, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := &fakeClock{t: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
			p := NewPacer(func(context.Context) Limits { return tc.limits }, c.now)
			var at []time.Time
			for range tc.mails {
				if _, err := p.Wait(ctx, c.sleep); err != nil {
					t.Fatal(err)
				}
				at = append(at, c.t)
			}
			for i := range at {
				if i >= tc.perMin && at[i].Sub(at[i-tc.perMin]) < time.Minute {
					t.Fatalf("mails %d to %d within %v", i-tc.perMin, i, at[i].Sub(at[i-tc.perMin]))
				}
				if tc.perHour > 0 && i >= tc.perHour && at[i].Sub(at[i-tc.perHour]) < time.Hour {
					t.Fatalf("mails %d to %d within %v", i-tc.perHour, i, at[i].Sub(at[i-tc.perHour]))
				}
			}
		})
	}
	t.Run("hold and start", func(t *testing.T) {
		c := &fakeClock{t: time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)}
		start := c.t
		p := NewPacer(nil, c.now)
		// After a start the first mail waits one gap.
		if d := p.Take(ctx); d != 3*time.Second {
			t.Fatalf("first take = %v", d)
		}
		c.t = c.t.Add(3 * time.Second)
		if d := p.Take(ctx); d != 0 {
			t.Fatalf("take after the gap = %v", d)
		}
		p.Hold(c.t.Add(time.Minute))
		p.Hold(c.t.Add(time.Second))
		if d := p.Take(ctx); d != time.Minute {
			t.Fatalf("take during the hold = %v", d)
		}
		if _, err := p.Wait(ctx, c.sleep); err != nil {
			t.Fatal(err)
		}
		if got := c.t.Sub(start); got != 3*time.Second+time.Minute {
			t.Fatalf("sent after %v", got)
		}
	})
}
