package retention

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
)

func TestOnceAndRun(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	now := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	old := now.Add(-31 * 24 * time.Hour)
	if err := st.SignIn(ctx, "a", store.HashToken("a"), old, old.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	g, err := st.CreateGroup(ctx, "a", "g", "", nil, old, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "old", 0, old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "young", 0, now.Add(-29*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	hub := events.NewHub(events.Options{})
	defer hub.Close()
	hub.Publish(events.MessageCreated, map[string]string{"body": "old"}, []string{"a"})
	// 60 days: only the expired session goes, no message: the buffer stays.
	if c := Once(ctx, st, hub, 60, now); c.Sessions != 1 || c.Messages != 0 || c.Conversations != 0 || hub.BufferedBytes() == 0 {
		t.Fatalf("counts %+v, buffer %d", c, hub.BufferedBytes())
	}
	// 30 days: the old message goes, the rest stays, and the buffer
	// forgets the old message.
	if c := Once(ctx, st, hub, 30, now); c.Messages != 1 || c.Sessions != 0 || c.Conversations != 0 || c.Accounts != 0 {
		t.Fatalf("counts %+v", c)
	}
	if b := hub.BufferedBytes(); b != 0 {
		t.Fatalf("buffer keeps %d bytes after the purge", b)
	}

	// Run purges at once and stops with its context.
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		Run(rctx, st, hub, 1, func() time.Time { return now })
		close(done)
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		msgs, err := st.Messages(ctx, "a", g.ID, store.Page{Limit: 10})
		if errors.Is(err, store.ErrNotFound) || (err == nil && len(msgs) == 0) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("Run did not purge: %v %v", msgs, err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("Run did not stop")
	}
}
