package api

import (
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
)

// TestHeldEvicts: with maxHeld accounts held, one more pushes out the
// oldest only; the newest and the others stay recordable.
func TestHeldEvicts(t *testing.T) {
	now := time.Date(2026, 2, 14, 9, 0, 0, 0, time.UTC)
	h := newHeldReconciliations(func() time.Time { return now })
	at := func(i int) string { return fmt.Sprintf("2026-02-14T09:%02d:%02dZ", i/60, i%60) }
	for i := range maxHeld + 1 {
		now = now.Add(time.Second)
		h.put(fmt.Sprintf("sub-%d", i), inbox.Reconciliation{Year: 2025, CheckedAt: at(i)})
	}
	if len(h.held) != maxHeld {
		t.Fatalf("%d held, want %d", len(h.held), maxHeld)
	}
	if _, ok := h.get("sub-0", 2025, at(0)); ok {
		t.Error("the oldest is still held")
	}
	for _, i := range []int{1, maxHeld / 2, maxHeld} {
		if _, ok := h.get(fmt.Sprintf("sub-%d", i), 2025, at(i)); !ok {
			t.Errorf("sub-%d is gone", i)
		}
	}
	// The same account and year again replaces, it pushes out nobody.
	h.put("sub-1", inbox.Reconciliation{Year: 2025, CheckedAt: "later"})
	if _, ok := h.get("sub-2", 2025, at(2)); !ok || len(h.held) != maxHeld {
		t.Errorf("replacing evicted: %d held", len(h.held))
	}
}

// TestHeldParallel: put and get from many requests at once keep the
// bound and lose nobody's own last result (run with -race).
func TestHeldParallel(t *testing.T) {
	h := newHeldReconciliations(time.Now)
	var wg sync.WaitGroup
	for i := range 32 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sub := fmt.Sprintf("sub-%d", i)
			for j := range 50 {
				at := fmt.Sprintf("%d-%d", i, j)
				h.put(sub, inbox.Reconciliation{Year: 2025, CheckedAt: at})
				if _, ok := h.get(sub, 2025, at); !ok {
					t.Errorf("%s lost %s", sub, at)
					return
				}
			}
		}()
	}
	wg.Wait()
	if len(h.held) != 32 {
		t.Errorf("%d held, want 32", len(h.held))
	}
}
