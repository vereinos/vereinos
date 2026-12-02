package inbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/fakecore"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// idsBody is a page of vos-ledger-ids.v1; extra goes into the object.
func idsBody(module, epoch string, year int, ids []store.SourceID, extra string) []byte {
	raw, _ := json.Marshal(ids)
	if ids == nil {
		raw = []byte("[]")
	}
	return fmt.Appendf(nil, `{"contract":"vos-ledger-ids.v1","module":%q,"epoch":%q,"year":%d,"ids":%s%s}`, module, epoch, year, raw, extra)
}

// fullPages answers every request with a full page after after.
func fullPages(epochOf func(after int64) string) func(year int, after int64, limit int) []byte {
	return func(year int, after int64, limit int) []byte {
		ids := make([]store.SourceID, limit)
		for i := range ids {
			seq := after + int64(i) + 1
			ids[i] = store.SourceID{Seq: seq, ID: uuidN(int(seq)), Rev: 1}
		}
		return idsBody("beitraege", epochOf(after), year, ids, "")
	}
}

// TestYearIDsPages: the IDs come page by page up to the shorter page,
// only those of the year (AK 2).
func TestYearIDsPages(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	feed := entries(4500, 0)
	for i := range 3 {
		feed[i].Date = "2025-12-30"
	}
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: feed})
	ids, epoch, state := e.f.YearIDs(context.Background(), source2("beitraege"), 2026)
	if state != StateComplete || epoch != epochA || len(ids) != 4497 || ids[0].Seq != 4 || ids[len(ids)-1].Seq != 4500 {
		t.Fatalf("%s %s %d", state, epoch, len(ids))
	}
	if calls := e.core.LedgerIDsCalls("beitraege"); calls != 3 {
		t.Fatalf("%d pages", calls)
	}
}

// source2 is the source as the core lists it.
func source2(module string) CoreSource {
	return CoreSource{Module: module, Reachable: true, Kinds: []Kind{{Kind: "fees.collection"}}}
}

// TestYearIDsStates: every failure of a source gets its state, never a
// panic or an error of the treasury (AK 2).
func TestYearIDsStates(t *testing.T) {
	one := []store.SourceID{{Seq: 1, ID: uuidN(1), Rev: 1}}
	for _, tc := range []struct {
		name  string
		feed  *fakecore.LedgerFeed
		want  string
		calls int
	}{
		{name: "404", want: StateMissing, calls: 1},
		{name: "502", feed: &fakecore.LedgerFeed{IDsStatus: http.StatusBadGateway}, want: StateInvalid},
		{name: "503", feed: &fakecore.LedgerFeed{IDsStatus: http.StatusServiceUnavailable}, want: StateUnavailable},
		{name: "500", feed: &fakecore.LedgerFeed{IDsStatus: http.StatusInternalServerError}, want: StateUnavailable},
		{name: "429 twice", feed: &fakecore.LedgerFeed{IDsBusy: 2}, want: StateBusy, calls: 2},
		{name: "429 once", feed: &fakecore.LedgerFeed{Epoch: epochA, IDsBusy: 1}, want: StateComplete, calls: 2},
		{name: "foreign module", feed: &fakecore.LedgerFeed{IDsBody: func(y int, _ int64, _ int) []byte { return idsBody("spenden", epochA, y, one, "") }}, want: StateInvalid},
		{name: "wrong year", feed: &fakecore.LedgerFeed{IDsBody: func(y int, _ int64, _ int) []byte { return idsBody("beitraege", epochA, y+1, one, "") }}, want: StateInvalid},
		{name: "unknown field", feed: &fakecore.LedgerFeed{IDsBody: func(y int, _ int64, _ int) []byte { return idsBody("beitraege", epochA, y, one, `,"head":1`) }}, want: StateInvalid},
		{name: "unknown field of an id", feed: &fakecore.LedgerFeed{IDsBody: func(y int, _ int64, _ int) []byte {
			return fmt.Appendf(nil, `{"contract":"vos-ledger-ids.v1","module":"beitraege","epoch":%q,"year":%d,"ids":[{"seq":1,"id":%q,"rev":1,"amount_cents":4711}]}`, epochA, y, uuidN(1))
		}}, want: StateInvalid},
		{name: "not JSON", feed: &fakecore.LedgerFeed{IDsBody: func(int, int64, int) []byte { return []byte("<html>") }}, want: StateInvalid},
		{name: "too large", feed: &fakecore.LedgerFeed{IDsBody: func(int, int64, int) []byte { return []byte(strings.Repeat(" ", 300<<10)) }}, want: StateInvalid},
		{name: "epoch changes between pages", feed: &fakecore.LedgerFeed{IDsBody: fullPages(func(after int64) string {
			if after == 0 {
				return epochA
			}
			return epochB
		})}, want: StateChanged, calls: 2},
		{name: "more than 50 pages", feed: &fakecore.LedgerFeed{IDsBody: fullPages(func(int64) string { return epochA })}, want: StateTooMany, calls: MaxIDPages},
		{name: "the same id on two pages", feed: &fakecore.LedgerFeed{IDsBody: func(y int, after int64, limit int) []byte {
			if after == 0 {
				return fullPages(func(int64) string { return epochA })(y, after, limit)
			}
			return idsBody("beitraege", epochA, y, []store.SourceID{{Seq: after + 1, ID: uuidN(1), Rev: 1}}, "")
		}}, want: StateInvalid, calls: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, store.Options{}, nil)
			if tc.feed != nil {
				e.core.SetLedgerFeed("beitraege", *tc.feed)
			}
			ids, _, state := e.f.YearIDs(context.Background(), source2("beitraege"), 2026)
			if state != tc.want {
				t.Fatalf("state %s, want %s", state, tc.want)
			}
			if state != StateComplete && ids != nil {
				t.Errorf("ids %d", len(ids))
			}
			want := tc.calls
			if want == 0 {
				want = 1
			}
			if calls := e.core.LedgerIDsCalls("beitraege"); tc.feed != nil && calls != want {
				t.Errorf("%d requests, want %d", calls, want)
			}
		})
	}
}

// TestVerdict: never ok while a source is not complete or something is
// open, not fetched, gone or missing; no_sources without one (AK 4).
func TestVerdict(t *testing.T) {
	src := func(state string, g *store.ReconcileGroups) SourceReconciliation {
		return SourceReconciliation{Module: "m", State: state, Groups: g}
	}
	clean := &store.ReconcileGroups{Booked: store.CashGroup{Count: 3, InCents: 300}, IgnoredCutoff: store.CashGroup{Count: 1}}
	with := func(f func(g *store.ReconcileGroups)) *store.ReconcileGroups {
		g := *clean
		f(&g)
		return &g
	}
	open := with(func(g *store.ReconcileGroups) { g.Open.Count = 1 })
	notFetched := with(func(g *store.ReconcileGroups) { g.NotFetched.Count = 2 })
	gone := with(func(g *store.ReconcileGroups) { g.Gone.Count = 1 })
	missing := with(func(g *store.ReconcileGroups) { g.MissingInCash.Count = 1 })
	cases := []struct {
		name    string
		sources []SourceReconciliation
		want    string
	}{
		{"no source", nil, VerdictNoSources},
		{"everything decided", []SourceReconciliation{src(StateComplete, clean)}, VerdictOK},
		{"nothing in the year", []SourceReconciliation{src(StateComplete, &store.ReconcileGroups{})}, VerdictOK},
		{"open", []SourceReconciliation{src(StateComplete, open)}, VerdictPending},
		{"not fetched", []SourceReconciliation{src(StateComplete, notFetched)}, VerdictPending},
		{"gone", []SourceReconciliation{src(StateComplete, gone)}, VerdictDeviations},
		{"missing in cash", []SourceReconciliation{src(StateComplete, missing)}, VerdictDeviations},
		{"deviation beats incomplete", []SourceReconciliation{src(StateUnavailable, nil), src(StateComplete, missing)}, VerdictDeviations},
		{"incomplete beats pending", []SourceReconciliation{src(StateComplete, open), src(StateTimeout, nil)}, VerdictIncomplete},
		{"complete without groups is incomplete", []SourceReconciliation{src(StateComplete, nil)}, VerdictIncomplete},
	}
	for _, state := range []string{StateUnavailable, StateInvalid, StateMissing, StateBusy, StateTooMany, StateChanged, StateTimeout, StateDisconnected} {
		cases = append(cases, struct {
			name    string
			sources []SourceReconciliation
			want    string
		}{state, []SourceReconciliation{src(StateComplete, clean), src(state, nil)}, VerdictIncomplete})
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := Verdict(tc.sources); got != tc.want {
				t.Errorf("%s, want %s", got, tc.want)
			}
		})
	}
}

// dbState is what a reconciliation must leave as it was.
func (e *env) dbState() string {
	e.t.Helper()
	var parts []string
	for _, q := range []string{
		`SELECT count(*) FROM audit_log`,
		`SELECT count(*) FROM ledger_inbox`,
		`SELECT sum(length(state) * n + coalesce(length(reason), 0)) FROM ledger_inbox`,
		`SELECT sum(cursor + head + failures + coalesce(length(last_error), 0) + coalesce(length(failing_since), 0) + coalesce(length(epoch), 0)) FROM ledger_sources`,
	} {
		parts = append(parts, fmt.Sprint(e.count(`SELECT coalesce((`+q+`), 0)`)))
	}
	return strings.Join(parts, "/")
}

// TestReconcile: rows fetched before, the IDs of the source with one
// more seen and one more not fetched yet, against a second source that
// fails; nothing changes in the database and the log names no ID or
// amount.
func TestReconcileSources(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	ctx := context.Background()
	if _, err := e.store.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"), source("spenden"))
	feed := entries(4, 1)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: feed})
	e.fetch()
	// The source lists entry 5 above the cursor and entry 2 in a second
	// revision below it, and no longer entry 4.
	ids := []store.SourceID{{Seq: 1, ID: uuidN(1), Rev: 1}, {Seq: 2, ID: uuidN(2), Rev: 1}, {Seq: 3, ID: uuidN(3), Rev: 1}, {Seq: 4, ID: uuidN(2), Rev: 2}, {Seq: 5, ID: uuidN(5), Rev: 1}}
	e.core.UpdateLedgerFeed("beitraege", func(f *fakecore.LedgerFeed) {
		f.IDsBody = func(y int, _ int64, _ int) []byte { return idsBody("beitraege", epochA, y, ids, "") }
	})
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{IDsStatus: http.StatusServiceUnavailable, Status: http.StatusServiceUnavailable})
	before := e.dbState()
	rec, err := e.f.Reconcile(ctx, 2026, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	if rec.Year != 2026 || rec.Verdict != VerdictDeviations || len(rec.Sources) != 2 || rec.CheckedAt == "" {
		t.Fatalf("%+v", rec)
	}
	b, s := rec.Sources[0], rec.Sources[1]
	if b.Module != "beitraege" || b.State != StateComplete || b.Groups == nil || b.Name == nil || b.Name.De != "Beiträge" || b.CutoffOn != "2026-02-01" {
		t.Fatalf("beitraege %+v", b)
	}
	want := store.ReconcileGroups{IgnoredCutoff: store.CashGroup{Count: 1, InCents: 4711}, Open: store.CashGroup{Count: 2, InCents: 9422},
		Gone: store.CashGroup{Count: 1, InCents: 4711}, NotFetched: store.SourceGroup{Count: 1}, MissingInCash: store.SourceGroup{Count: 1}}
	if *b.Groups != want {
		t.Errorf("groups %+v", *b.Groups)
	}
	if len(b.GoneItems.Items) != 1 || b.GoneItems.Items[0].Date != "2026-03-02" || len(b.MissingItems.Items) != 1 || b.MissingItems.Items[0] != (store.MissingItem{ID: uuidN(2), Rev: 2}) {
		t.Errorf("lists %+v %+v", b.GoneItems, b.MissingItems)
	}
	if s.Module != "spenden" || s.State != StateUnavailable || s.Groups != nil || s.GoneItems.Items == nil {
		t.Errorf("spenden %+v", s)
	}
	if after := e.dbState(); after != before {
		t.Errorf("database %s, before %s", after, before)
	}
	if src, _ := e.store.LedgerSource(ctx, "spenden"); src.Failures != 0 || src.LastError != nil {
		t.Errorf("a reconciliation counted a failure: %+v", src)
	}
	logs := e.logs.String()
	for _, secret := range []string{"00000000-0000-4000", "4711", "9422", secretText} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
	if !strings.Contains(logs, `"verdict":"deviations"`) {
		t.Errorf("no log of the verdict: %s", logs)
	}
}

// TestReconcileCore: a core without the list makes every source
// unavailable, a source it no longer lists missing.
func TestReconcileCore(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	e.core.SetLedgerSourcesStatus(http.StatusServiceUnavailable)
	rec, err := e.f.Reconcile(context.Background(), 2026, "sub-pruefer")
	if err != nil || rec.Verdict != VerdictIncomplete || rec.Sources[0].State != StateUnavailable || rec.Sources[0].Name != nil {
		t.Fatalf("%+v %v", rec, err)
	}
	e.core.SetLedgerSourcesStatus(0)
	e.core.SetLedgerSources()
	rec, err = e.f.Reconcile(context.Background(), 2026, "sub-pruefer")
	if err != nil || rec.Verdict != VerdictIncomplete || rec.Sources[0].State != StateMissing {
		t.Fatalf("%+v %v", rec, err)
	}
	if e.core.LedgerIDsCalls("beitraege") != 0 {
		t.Error("asked a source the core does not list")
	}
}

// TestReconcileBudget: a source that holds the first page uses up the
// budget, every source after it is timeout, and the answer comes before
// the budget plus a page (AK 3); meanwhile a second reconciliation is
// refused.
func TestReconcileBudget(t *testing.T) {
	const budget = 300 * time.Millisecond
	e := newEnv(t, store.Options{}, func(c *Config) { c.ManualBudget = budget })
	ctx := context.Background()
	for _, m := range []string{"ehrenamt", "spenden"} {
		if _, err := e.store.ConnectSource(ctx, m, "2026-01-01", "sub-kasse"); err != nil {
			t.Fatal(err)
		}
	}
	e.core.SetLedgerSources(source("beitraege"), source("ehrenamt"), source("spenden"))
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, IDsHold: true})
	e.core.SetLedgerFeed("ehrenamt", fakecore.LedgerFeed{Epoch: epochA})
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{Epoch: epochA})
	done := make(chan Reconciliation)
	start := time.Now()
	go func() {
		rec, err := e.f.Reconcile(ctx, 2026, "sub-pruefer")
		if err != nil {
			t.Error(err)
		}
		done <- rec
	}()
	for e.core.LedgerIDsCalls("beitraege") == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := e.f.Reconcile(ctx, 2026, "sub-pruefer"); !errors.Is(err, ErrReconcileBusy) {
		t.Errorf("second: %v", err)
	}
	rec := <-done
	if took := time.Since(start); took > budget+2*time.Second {
		t.Errorf("took %v", took)
	}
	for _, s := range rec.Sources {
		if s.State != StateTimeout {
			t.Errorf("%s: %s", s.Module, s.State)
		}
	}
	if rec.Verdict != VerdictIncomplete || e.core.LedgerIDsCalls("ehrenamt")+e.core.LedgerIDsCalls("spenden") != 0 {
		t.Errorf("%+v", rec)
	}
	if _, err := e.f.Reconcile(ctx, 2026, "sub-pruefer"); err != nil {
		t.Errorf("after: %v", err)
	}
}

// TestReconcileRest: the account whose reconciliation just ended waits
// ReconcileRest before its next one; another account does not.
func TestReconcileRest(t *testing.T) {
	const rest = 300 * time.Millisecond
	e := newEnv(t, store.Options{}, func(c *Config) { c.ReconcileRest = rest })
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA})
	ctx := context.Background()
	if _, err := e.f.Reconcile(ctx, 2026, "sub-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.f.Reconcile(ctx, 2026, "sub-a"); !errors.Is(err, ErrReconcileBusy) {
		t.Errorf("same account at once: %v", err)
	}
	if _, err := e.f.Reconcile(ctx, 2026, "sub-b"); err != nil {
		t.Errorf("other account: %v", err)
	}
	time.Sleep(rest + 50*time.Millisecond)
	if _, err := e.f.Reconcile(ctx, 2026, "sub-a"); err != nil {
		t.Errorf("after the rest: %v", err)
	}
	if calls := e.core.LedgerIDsCalls("beitraege"); calls != 3 {
		t.Errorf("asked the source %d times", calls)
	}
}

// failingStore is a store whose rows of every source fail.
type failingStore struct{ Store }

func (failingStore) ReconcileRows(context.Context, string, int) (store.ReconcileInput, error) {
	return store.ReconcileInput{}, errors.New("disk failed")
}

// TestReconcileRestOnlySuccess: a run that fails, whose caller goes away
// or that runs out of its budget rests nobody; the same account may try
// again at once.
func TestReconcileRestOnlySuccess(t *testing.T) {
	const budget = 200 * time.Millisecond
	cases := []struct {
		name string
		cfg  func(*Config)
		feed fakecore.LedgerFeed
		// cancel ends the caller once the source was asked.
		cancel bool
	}{
		{name: "store fails", cfg: func(c *Config) { c.Store = failingStore{c.Store} }, feed: fakecore.LedgerFeed{Epoch: epochA}},
		{name: "caller gone", feed: fakecore.LedgerFeed{Epoch: epochA, IDsHold: true}, cancel: true},
		{name: "budget over", feed: fakecore.LedgerFeed{Epoch: epochA, IDsHold: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, store.Options{}, func(c *Config) {
				c.ReconcileRest, c.ManualBudget = time.Hour, budget
				if tc.cfg != nil {
					tc.cfg(c)
				}
			})
			e.core.SetLedgerFeed("beitraege", tc.feed)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			if tc.cancel {
				go func() {
					for e.core.LedgerIDsCalls("beitraege") == 0 {
						time.Sleep(5 * time.Millisecond)
					}
					cancel()
				}()
			}
			_, _ = e.f.Reconcile(ctx, 2026, "sub-a")
			if _, err := e.f.Reconcile(context.Background(), 2026, "sub-a"); errors.Is(err, ErrReconcileBusy) {
				t.Errorf("rests after %s", tc.name)
			}
		})
	}
	// And the counterpart: a run that ends well rests the account.
	e := newEnv(t, store.Options{}, func(c *Config) { c.ReconcileRest, c.ManualBudget = time.Hour, budget })
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA})
	if _, err := e.f.Reconcile(context.Background(), 2026, "sub-a"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.f.Reconcile(context.Background(), 2026, "sub-a"); !errors.Is(err, ErrReconcileBusy) {
		t.Errorf("no rest after success: %v", err)
	}
}

// goneStore is a store whose source gone is disconnected between the list
// of the sources and its rows.
type goneStore struct {
	Store
	gone string
}

func (s goneStore) ReconcileRows(ctx context.Context, module string, year int) (store.ReconcileInput, error) {
	if module == s.gone {
		return store.ReconcileInput{}, store.ErrNotFound
	}
	return s.Store.ReconcileRows(ctx, module, year)
}

// TestReconcileDisconnected: a source disconnected during the
// reconciliation is missing, the others are reconciled.
func TestReconcileDisconnected(t *testing.T) {
	e := newEnv(t, store.Options{}, func(c *Config) { c.Store = goneStore{Store: c.Store, gone: "beitraege"} })
	ctx := context.Background()
	if _, err := e.store.ConnectSource(ctx, "spenden", "2026-01-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"), source("spenden"))
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{Epoch: epochA})
	rec, err := e.f.Reconcile(ctx, 2026, "sub-pruefer")
	if err != nil {
		t.Fatal(err)
	}
	if len(rec.Sources) != 2 || rec.Sources[0].State != StateMissing || rec.Sources[0].Groups != nil || rec.Sources[1].State != StateComplete || rec.Verdict != VerdictIncomplete {
		t.Fatalf("%+v", rec)
	}
	if e.core.LedgerIDsCalls("beitraege") != 0 {
		t.Error("asked the disconnected source")
	}
}
