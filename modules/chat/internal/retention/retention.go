// Package retention deletes what is older than the retention period: at
// start and then every hour (see store.Purge for what goes). When messages
// or conversations went, the event buffer forgets what it kept, so no
// replay hands out a purged text.
package retention

import (
	"context"
	"log/slog"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
)

// Interval is the pause between two runs.
const Interval = time.Hour

// Run purges once now and then every Interval until ctx ends.
func Run(ctx context.Context, st *store.Store, hub *events.Hub, days int, now func() time.Time) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		Once(ctx, st, hub, days, now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once purges with a retention of days, counted back from now.
func Once(ctx context.Context, st *store.Store, hub *events.Hub, days int, now time.Time) store.PurgeCounts {
	c, err := st.Purge(ctx, now, time.Duration(days)*24*time.Hour)
	if c.Messages > 0 || c.Conversations > 0 {
		// Inside InOrder: a write that committed before the purge has
		// published by then, and its event is forgotten too.
		_ = hub.InOrder(func() error { hub.Forget(); return nil })
	}
	if err != nil {
		if ctx.Err() == nil {
			slog.ErrorContext(ctx, "retention failed", "err", err)
		}
		return c
	}
	if c.Total() > 0 {
		slog.InfoContext(ctx, "retention deleted",
			"messages", c.Messages, "conversations", c.Conversations, "accounts", c.Accounts,
			"sessions", c.Sessions, "login_states", c.LoginStates)
	}
	return c
}
