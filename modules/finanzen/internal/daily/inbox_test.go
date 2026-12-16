package daily

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
)

type fakeFetcher struct{ calls int }

func (f *fakeFetcher) FetchDaily(context.Context) []inbox.Result {
	f.calls++
	return nil
}

type purgeStore struct {
	calls []string
	err   error
}

func (p *purgeStore) PurgeInbox(context.Context) (int, error) {
	p.calls = append(p.calls, "purge")
	return 2, p.err
}

// TestInbox: the end of the daily run fetches, then purges; without a
// fetcher it only purges (F8-i AK 11).
func TestInbox(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	f := &fakeFetcher{}
	st := &purgeStore{}
	Inbox(context.Background(), st, f, e.log)
	if f.calls != 1 || len(st.calls) != 1 || !strings.Contains(e.logs.String(), `"rows":2`) {
		t.Fatalf("%d %v %s", f.calls, st.calls, e.logs.String())
	}
	Inbox(context.Background(), st, nil, e.log)
	if len(st.calls) != 2 {
		t.Fatal(st.calls)
	}
	st.err = errors.New("disk")
	Inbox(context.Background(), st, nil, e.log)
	if !strings.Contains(e.logs.String(), "purging the ledger inbox failed") {
		t.Fatal(e.logs.String())
	}
	// The real store purges nothing young.
	if n, err := e.store.PurgeInbox(context.Background()); err != nil || n != 0 {
		t.Fatalf("%d %v", n, err)
	}
}
