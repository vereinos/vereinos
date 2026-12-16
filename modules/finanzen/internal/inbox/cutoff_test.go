package inbox

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/vereinos/vereinos/modules/finanzen/internal/fakecore"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// TestFetchCutoffChanged: a change of the cutoff while a page is on its
// way sets the cursor to 0; the fetch ends with more and stores nothing
// after the old cursor, the next one reads the feed again under the new
// cutoff (F8-ii-b AK 5).
func TestFetchCutoffChanged(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	feed := entries(6, 0)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: feed[:3]})
	if res := e.fetch(); res.Stored != 3 || res.More {
		t.Fatalf("%+v", res)
	}
	var once sync.Once
	var changeErr error
	e.core.UpdateLedgerFeed("beitraege", func(f *fakecore.LedgerFeed) {
		f.Entries = feed
		f.Body = func(after int64, limit int) []byte {
			once.Do(func() {
				_, changeErr = e.store.ChangeCutoff(context.Background(), "beitraege", "2026-06-01", "sub-kasse", false)
			})
			page := []fakecore.LedgerEntry{}
			for _, x := range feed {
				if x.Seq > after && len(page) < limit {
					page = append(page, x)
				}
			}
			b, _ := json.Marshal(map[string]any{"contract": "vos-ledger.v1", "module": "beitraege", "epoch": epochA, "head": len(feed), "entries": page})
			return b
		}
	})
	res := e.fetch()
	if changeErr != nil || !res.More || res.Stored != 0 || res.Error != "" {
		t.Fatalf("%+v %v", res, changeErr)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox`); n != 3 {
		t.Fatalf("%d rows", n)
	}
	if src := e.source(); src.Cursor != 0 || src.CutoffOn != "2026-06-01" {
		t.Fatalf("%+v", src)
	}
	if res := e.fetch(); res.Stored != 3 || res.Ignored != 3 || res.More {
		t.Fatalf("again: %+v", res)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE state = 'IGNORED' AND reason = 'before_cutoff'`); n != 6 {
		t.Fatalf("%d ignored", n)
	}
	e.noSecrets()
}
