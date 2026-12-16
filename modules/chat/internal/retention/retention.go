// Package retention deletes what is older than the retention period: at
// start and then every hour (see store.Purge for what goes), then the
// files no row uses any more (files.Collect and files.Sweep). When
// messages or conversations went, the event buffer forgets what it kept,
// so no replay hands out a purged text.
package retention

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/files"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

// Interval is the pause between two runs.
const Interval = time.Hour

// Run purges once now and then every Interval until ctx ends. After a run
// that deleted rows it calls deleted, if given: the sums of unread
// messages may have changed for anyone.
func Run(ctx context.Context, st *store.Store, hub *events.Hub, dir *files.Dir, days int, now func() time.Time, deleted func()) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		if c := Once(ctx, st, hub, dir, days, now()); c.Total() > 0 && deleted != nil {
			deleted()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Counts tells what one run deleted.
type Counts struct {
	store.PurgeCounts
	// Blobs are contents whose last reference went, Swept files without
	// any row (left by an interruption).
	Blobs, Swept int
}

// Once purges with a retention of days, counted back from now.
func Once(ctx context.Context, st *store.Store, hub *events.Hub, dir *files.Dir, days int, now time.Time) Counts {
	pc, err := st.Purge(ctx, now, time.Duration(days)*24*time.Hour)
	c := Counts{PurgeCounts: pc}
	if err == nil {
		var cerr, serr error
		c.Blobs, cerr = dir.Collect(ctx, st)
		c.Swept, serr = dir.Sweep(ctx, st, now)
		err = errors.Join(cerr, serr)
		if c.Blobs > 0 {
			err = errors.Join(err, st.Checkpoint(ctx))
		}
	}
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
	if c.Total() > 0 || c.Blobs > 0 || c.Swept > 0 {
		slog.InfoContext(ctx, "retention deleted",
			"messages", c.Messages, "uploads", c.Uploads, "conversations", c.Conversations, "accounts", c.Accounts,
			"sessions", c.Sessions, "login_states", c.LoginStates, "blobs", c.Blobs, "swept_files", c.Swept)
	}
	return c
}
