package inbox

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// disconnectSpenden connects spenden from 2026-01-01, lists both sources
// at the core with a feed each, fetches spenden and disconnects it.
func (e *env) disconnectSpenden() {
	e.t.Helper()
	ctx := context.Background()
	if _, err := e.store.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
		e.t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"), source("spenden"))
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(3, 0)})
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{Epoch: epochB, Entries: entries(2, 0)})
	if _, err := e.f.Fetch(ctx, "spenden", "sub-kasse"); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.store.DisconnectSource(ctx, "spenden", 2, "sub-kasse"); err != nil {
		e.t.Fatal(err)
	}
}

// TestFetchDisconnected: "Alle abholen" and the daily run leave a
// disconnected source out and never ask the core for it; "Jetzt abholen"
// of it is store.ErrSourceDisconnected (AK 4).
func TestFetchDisconnected(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	ctx := context.Background()
	e.disconnectSpenden()
	calls := e.core.LedgerCalls("spenden")
	res, err := e.f.Fetch(ctx, "", "sub-kasse")
	if err != nil || len(res) != 1 || res[0].Module != "beitraege" || res[0].Stored != 3 {
		t.Fatalf("%+v %v", res, err)
	}
	if res := e.f.FetchDaily(ctx); len(res) != 1 || res[0].Module != "beitraege" {
		t.Fatalf("daily %+v", res)
	}
	if _, err := e.f.Fetch(ctx, "spenden", "sub-kasse"); !errors.Is(err, store.ErrSourceDisconnected) {
		t.Fatalf("one: %v", err)
	}
	if got := e.core.LedgerCalls("spenden"); got != calls {
		t.Fatalf("asked the core %d times for the disconnected source", got-calls)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE source = 'spenden' AND state = 'IGNORED' AND reason = 'disconnected'`); n != 2 {
		t.Fatalf("%d rows", n)
	}
}

// disconnectingStore disconnects spenden right before the fetch stores a
// page of it or counts a failure of it: a disconnect during the fetch.
type disconnectingStore struct {
	*store.Store
	once sync.Once
}

func (s *disconnectingStore) disconnect(ctx context.Context, module string) {
	if module != "spenden" {
		return
	}
	s.once.Do(func() {
		if _, err := s.Store.DisconnectSource(ctx, module, 0, "sub-b"); err != nil {
			panic(err)
		}
	})
}

func (s *disconnectingStore) StoreInboxPage(ctx context.Context, p store.InboxPage, sub string, audited bool) (store.PageResult, error) {
	s.disconnect(ctx, p.Module)
	return s.Store.StoreInboxPage(ctx, p, sub, audited)
}

func (s *disconnectingStore) InboxSourceFailed(ctx context.Context, module, code string) (store.LedgerSource, error) {
	s.disconnect(ctx, module)
	return s.Store.InboxSourceFailed(ctx, module, code)
}

func (s *disconnectingStore) ResetInboxSource(ctx context.Context, module, epoch string, head int64, sub string) error {
	s.disconnect(ctx, module)
	return s.Store.ResetInboxSource(ctx, module, epoch, head, sub)
}

// TestFetchDisconnectedDuring: a source disconnected while its page, its
// reset or its failure is on the way stores no row, counts no failure,
// sends no notification and ends quietly; the other source goes on (AK 4).
func TestFetchDisconnectedDuring(t *testing.T) {
	for _, tc := range []struct {
		name string
		feed fakecore.LedgerFeed
	}{
		{"page", fakecore.LedgerFeed{Epoch: epochB, Entries: entries(3, 0)}},
		{"failure", fakecore.LedgerFeed{Epoch: epochB, Status: http.StatusServiceUnavailable}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var ds *disconnectingStore
			e := newEnv(t, store.Options{}, func(c *Config) {
				ds = &disconnectingStore{Store: c.Store.(*store.Store)}
				c.Store = ds
			})
			ctx := context.Background()
			if _, err := e.store.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
				t.Fatal(err)
			}
			// Two failures before: the third would notify.
			for range 2 {
				if _, err := e.store.InboxSourceFailed(ctx, "spenden", store.SourceUnavailable); err != nil {
					t.Fatal(err)
				}
			}
			e.core.SetLedgerSources(source("beitraege"), source("spenden"))
			e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(2, 0)})
			e.core.SetLedgerFeed("spenden", tc.feed)
			res, err := e.f.Fetch(ctx, "", "sub-kasse")
			if err != nil || len(res) != 2 {
				t.Fatalf("%+v %v", res, err)
			}
			if res[0].Stored != 2 || res[1].Module != "spenden" || res[1].Error != "" || res[1].Stored != 0 {
				t.Fatalf("%+v", res)
			}
			src, err := e.store.LedgerSource(ctx, "spenden")
			if err != nil || src.DisconnectedAt == nil || src.Failures != 0 || src.LastError != nil {
				t.Fatalf("%+v %v", src, err)
			}
			if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE source = 'spenden'`); n != 0 {
				t.Fatalf("%d rows stored", n)
			}
			if n := len(e.core.Notifications()); n != 0 {
				t.Fatalf("%d notifications", n)
			}
			if strings.Contains(e.logs.String(), `"level":"ERROR"`) {
				t.Fatalf("error logged: %s", e.logs.String())
			}
			e.noSecrets()
		})
	}
}

// TestReconcileDisconnectedSource: a disconnected source is in state
// disconnected with its time, the core is not asked for it, and the
// verdict is incomplete, never ok, even when every other source fits; a
// reconciliation without the core says the same (AK 4).
func TestReconcileDisconnectedSource(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	ctx := context.Background()
	e.disconnectSpenden()
	e.fetch()
	// beitraege fits: everything fetched and nothing open would be ok,
	// open rows pending; either way a disconnected source makes it
	// incomplete.
	e.core.UpdateLedgerFeed("beitraege", func(f *fakecore.LedgerFeed) {
		f.IDsBody = func(y int, _ int64, _ int) []byte {
			return idsBody("beitraege", epochA, y, []store.SourceID{{Seq: 1, ID: uuidN(1), Rev: 1}, {Seq: 2, ID: uuidN(2), Rev: 1}, {Seq: 3, ID: uuidN(3), Rev: 1}}, "")
		}
	})
	rec, err := e.f.Reconcile(ctx, 2026, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Sources) != 2 || rec.Verdict != VerdictIncomplete {
		t.Fatalf("%+v", rec)
	}
	b, s := rec.Sources[0], rec.Sources[1]
	if b.State != StateComplete || b.Groups == nil || b.DisconnectedAt != nil {
		t.Fatalf("beitraege %+v", b)
	}
	if s.Module != "spenden" || s.State != StateDisconnected || s.DisconnectedAt == nil || s.Groups != nil || s.GoneItems.Items == nil {
		t.Fatalf("spenden %+v", s)
	}
	if e.core.LedgerIDsCalls("spenden") != 0 {
		t.Error("asked the core for the disconnected source")
	}
	list, err := e.store.LedgerSources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	un := Unreachable(2026, list, time.Now())
	if un.Sources[1].State != StateDisconnected || un.Sources[1].DisconnectedAt == nil || un.Sources[0].State != StateUnavailable || un.Verdict != VerdictIncomplete {
		t.Fatalf("unreachable %+v", un)
	}

	// Only the disconnected source left: still incomplete.
	if _, err := e.store.DisconnectSource(ctx, "beitraege", 3, "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Millisecond)
	rec, err = e.f.Reconcile(ctx, 2026, "sub-pruefer")
	if err != nil || rec.Verdict != VerdictIncomplete || rec.Sources[0].State != StateDisconnected {
		t.Fatalf("%+v %v", rec, err)
	}
	if e.core.LedgerIDsCalls("beitraege") != 1 {
		t.Errorf("asked the core for beitraege after it was disconnected: %d", e.core.LedgerIDsCalls("beitraege"))
	}
}

// reconcileDisconnectingStore disconnects its source module (without open rows)
// between the list of the sources and its rows.
type reconcileDisconnectingStore struct {
	Store
	st     *store.Store
	module string
}

func (s reconcileDisconnectingStore) ReconcileRows(ctx context.Context, module string, year int) (store.ReconcileInput, error) {
	if module == s.module {
		if _, err := s.st.DisconnectSource(ctx, module, 0, "sub-kasse"); err != nil {
			return store.ReconcileInput{}, err
		}
	}
	return s.Store.ReconcileRows(ctx, module, year)
}

// TestReconcileDisconnectedDuring: a source disconnected while the
// reconciliation runs is disconnected with its time, not asked, and the
// verdict is incomplete.
func TestReconcileDisconnectedDuring(t *testing.T) {
	var st *store.Store
	e := newEnv(t, store.Options{}, func(c *Config) {
		st = c.Store.(*store.Store)
		c.Store = reconcileDisconnectingStore{Store: c.Store, st: st, module: "spenden"}
	})
	ctx := context.Background()
	if _, err := st.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"), source("spenden"))
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{Epoch: epochA})
	rec, err := e.f.Reconcile(ctx, 2026, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	s := rec.Sources[1]
	if len(rec.Sources) != 2 || s.State != StateDisconnected || s.DisconnectedAt == nil || s.Groups != nil || rec.Verdict != VerdictIncomplete {
		t.Fatalf("%+v", rec)
	}
	if e.core.LedgerIDsCalls("spenden") != 0 {
		t.Error("asked the disconnected source")
	}
}
