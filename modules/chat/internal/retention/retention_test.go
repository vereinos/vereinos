package retention

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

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
	g, err := st.CreateGroup(ctx, "a", "g", "", nil, old)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "old", 0, old); err != nil {
		t.Fatal(err)
	}
	if _, _, err := st.PostMessage(ctx, "a", g.ID, "young", 0, now.Add(-29*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	// 30 days: the old message and the session go, the rest stays.
	if c := Once(ctx, st, 30, now); c.Messages != 1 || c.Sessions != 1 || c.Conversations != 0 || c.Accounts != 0 {
		t.Fatalf("counts %+v", c)
	}

	// Run purges at once and stops with its context.
	rctx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		Run(rctx, st, 1, func() time.Time { return now })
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
