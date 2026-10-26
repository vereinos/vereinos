// Package retention deletes what is older than the retention period: at
// start and then every hour (see store.Purge for what goes).
package retention

import (
	"context"
	"log/slog"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
)

// Interval is the pause between two runs.
const Interval = time.Hour

// Run purges once now and then every Interval until ctx ends.
func Run(ctx context.Context, st *store.Store, days int, now func() time.Time) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		Once(ctx, st, days, now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Once purges with a retention of days, counted back from now.
func Once(ctx context.Context, st *store.Store, days int, now time.Time) store.PurgeCounts {
	c, err := st.Purge(ctx, now, time.Duration(days)*24*time.Hour)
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
