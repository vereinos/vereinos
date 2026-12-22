package inbox

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/finanzen/internal/fakecore"
	"vereinos.org/vereinos/modules/finanzen/internal/notify"
	"vereinos.org/vereinos/modules/finanzen/internal/store"
	"vereinos.org/vereinos/modules/finanzen/internal/store/storetest"
)

const (
	moduleID = "finanzen"
	secret   = "client-secret-for-tests"
	epochA   = "epoch-aaaaaaaaaaaaaaaa"
	epochB   = "epoch-bbbbbbbbbbbbbbbb"
	// secretText is in every entry; it must never reach the log.
	secretText = "Beitragseinzug Geheimtext"
)

type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

type env struct {
	t     *testing.T
	core  *fakecore.Core
	store *store.Store
	f     *Fetcher
	logs  *logBuffer
	path  string
	now   time.Time
}

// newEnv is a store on 2026-11-25 with the year 2026 open, beitraege
// connected with cutoff 2026-02-01 and listed by the fake core, and a
// fetcher with short time limits; cfg changes its config.
func newEnv(t *testing.T, opts store.Options, cfg func(*Config)) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", moduleID, secret), logs: &logBuffer{},
		path: filepath.Join(t.TempDir(), "finanzen.db"), now: time.Date(2026, 11, 25, 11, 0, 0, 0, time.UTC)}
	opts.Now = func() time.Time { return e.now }
	st, err := store.Open(context.Background(), storetest.Migrated(t, e.path), opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	ctx := context.Background()
	if _, err := st.OpenYear(ctx, 2026, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ConnectSource(ctx, "beitraege", "2026-02-01", "sub-kasse"); err != nil {
		t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"))
	client := &http.Client{Timeout: 5 * time.Second}
	c := Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client, Store: st,
		Notifier: notify.New(notify.Config{CoreURL: e.core.URL(), ClientID: moduleID, ClientSecret: secret, Client: client}),
		Logger:   slog.New(slog.NewJSONHandler(e.logs, logOptions)),
		Pause:    time.Millisecond, BusyWait: 10 * time.Millisecond, PageTimeout: 2 * time.Second,
		// Tests reconcile one after the other as one account.
		ReconcileRest: time.Nanosecond,
	}
	if cfg != nil {
		cfg(&c)
	}
	e.f = New(c)
	return e
}

func source(module string) fakecore.LedgerSource {
	return fakecore.LedgerSource{Module: module, Name: map[string]string{"de": "Beiträge", "en": "Fees"}, Reachable: true,
		Kinds: []fakecore.LedgerKind{{Kind: "fees.collection", Name: map[string]string{"de": "Einzug", "en": "Collection"}}}}
}

func uuidN(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// entries are n entries with seq 1…n: the first before the cutoff
// (2026-01-xx), the rest after it.
func entries(n, before int) []fakecore.LedgerEntry {
	out := make([]fakecore.LedgerEntry, n)
	for i := range out {
		day := "2026-03-02"
		if i < before {
			day = "2026-01-15"
		}
		out[i] = fakecore.LedgerEntry{Seq: int64(i + 1), ID: uuidN(i + 1), Rev: 1, Kind: "fees.collection", Date: day, Direction: "IN",
			AmountCents: 4711, AccountHint: "BANK", Text: secretText, Count: 1, BankRef: map[string]string{"end_to_end_id": "E2E-SECRET"}}
	}
	return out
}

func (e *env) count(q string, args ...any) int {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path+"?_pragma=busy_timeout(5000)")
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(q, args...).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

func (e *env) source() store.LedgerSource {
	e.t.Helper()
	src, err := e.store.LedgerSource(context.Background(), "beitraege")
	if err != nil {
		e.t.Fatal(err)
	}
	return src
}

func (e *env) fetch() Result {
	e.t.Helper()
	res, err := e.f.Fetch(context.Background(), "beitraege", "sub-kasse")
	if err != nil || len(res) != 1 {
		e.t.Fatalf("%+v %v", res, err)
	}
	return res[0]
}

// logOptions keep the clock out of the log: the nanoseconds of the time
// and the milliseconds of a duration could hold a marker like "4711".
var logOptions = &slog.HandlerOptions{Level: slog.LevelDebug, ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
	if len(groups) > 0 {
		return a
	}
	switch a.Key {
	case slog.TimeKey:
		return slog.Attr{}
	case "duration_ms":
		return slog.Int("duration_ms", 0)
	}
	return a
}}

// noSecrets checks that the log holds no content of an entry.
func (e *env) noSecrets() {
	e.t.Helper()
	logs := e.logs.String()
	for _, s := range []string{secretText, "4711", "E2E-SECRET", uuidN(1)} {
		if strings.Contains(logs, s) {
			e.t.Errorf("log holds %q", s)
		}
	}
}

// TestFetchPages: 450 entries come in three pages up to head, those
// before the cutoff IGNORED; fetching again changes nothing and writes no
// INBOX_FETCHED (AK 4).
func TestFetchPages(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(450, 30)})
	res := e.fetch()
	if res != (Result{Module: "beitraege", Stored: 450, Ignored: 30}) {
		t.Fatalf("%+v", res)
	}
	if calls := e.core.LedgerCalls("beitraege"); calls != 3 {
		t.Fatalf("%d pages", calls)
	}
	if src := e.source(); src.Cursor != 450 || src.Head != 450 || *src.Epoch != epochA || src.LastOKAt == nil {
		t.Fatalf("%+v", src)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE state = 'NEW'`); n != 420 {
		t.Fatalf("%d NEW", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE state = 'IGNORED' AND reason = 'before_cutoff' AND decided_at IS NOT NULL`); n != 30 {
		t.Fatalf("%d IGNORED", n)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_FETCHED' AND object_id = 'beitraege' AND sub = 'sub-kasse'`); n != 1 {
		t.Fatalf("%d INBOX_FETCHED", n)
	}
	if res := e.fetch(); res != (Result{Module: "beitraege"}) {
		t.Fatalf("again: %+v", res)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_FETCHED'`); n != 1 {
		t.Fatalf("%d INBOX_FETCHED after the second fetch", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox`); n != 450 {
		t.Fatalf("%d rows", n)
	}
	e.noSecrets()
}

// TestFetchAbort: a failure on page 3 keeps pages 1–2 and their cursor;
// the next fetch goes on from there (AK 5).
func TestFetchAbort(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(450, 0), FailFrom: 400, FailStatus: http.StatusServiceUnavailable})
	res := e.fetch()
	if res.Stored != 400 || res.Error != store.SourceUnavailable {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Cursor != 400 || src.Failures != 1 || *src.LastError != store.SourceUnavailable {
		t.Fatalf("%+v", src)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE id > ?`, uuidN(400)); n != 0 {
		t.Fatalf("%d rows of page 3", n)
	}
	e.core.UpdateLedgerFeed("beitraege", func(f *fakecore.LedgerFeed) { f.FailStatus = 0 })
	if res := e.fetch(); res.Stored != 50 || res.Error != "" {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Cursor != 450 || src.Failures != 0 || src.LastError != nil {
		t.Fatalf("%+v", src)
	}
}

// TestFetchHostile: a broken or hostile page is refused as a whole
// (invalid), leaves cursor and rows alone and never panics; a valid page
// with odd content is stored as it is.
func TestFetchHostile(t *testing.T) {
	valid := func(mod func(m map[string]any)) func(int64, int) []byte {
		return func(after int64, limit int) []byte {
			es := entries(2, 0)
			m := map[string]any{"contract": "vos-ledger.v1", "module": "beitraege", "epoch": epochA, "head": 2, "entries": es}
			mod(m)
			b, _ := json.Marshal(m)
			return b
		}
	}
	entry := func(m map[string]any, fn func(*fakecore.LedgerEntry)) {
		es := m["entries"].([]fakecore.LedgerEntry)
		fn(&es[1])
	}
	raw := func(s string) func(int64, int) []byte { return func(int64, int) []byte { return []byte(s) } }
	for _, tc := range []struct {
		name   string
		body   func(int64, int) []byte
		stored int
	}{
		{"too large", raw(`{"contract":"vos-ledger.v1","pad":"` + strings.Repeat("x", 300<<10) + `"}`), 0},
		{"not JSON", raw(`{"contract":`), 0},
		{"two values", func(a int64, l int) []byte { return append(valid(func(map[string]any) {})(a, l), []byte(` {}`)...) }, 0},
		{"unknown field", valid(func(m map[string]any) { m["extra"] = 1 }), 0},
		{"other module", valid(func(m map[string]any) { m["module"] = "spenden" }), 0},
		{"seq above head", valid(func(m map[string]any) { m["head"] = 1 }), 0},
		{"same id and rev twice", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.ID = uuidN(1) }) }), 0},
		{"text 141", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Text = strings.Repeat("x", 141) }) }), 0},
		{"control character", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Text = "a\u0000b" }) }), 0},
		{"bidi override", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Text = "a\u202eb" }) }), 0},
		{"kind not listed", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Kind = "fees.other" }) }), 0},
		{"reverses itself", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Reverses = e.ID }) }), 0},
		{"no calendar day", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Date = "2026-02-30" }) }), 0},
		{"bad epoch", valid(func(m map[string]any) { m["epoch"] = "x" }), 0},
		{"more than limit", func(after int64, limit int) []byte {
			es := entries(limit+1, 0)
			b, _ := json.Marshal(map[string]any{"contract": "vos-ledger.v1", "module": "beitraege", "epoch": epochA, "head": len(es), "entries": es})
			return b
		}, 0},
		{"seq not above after", func(after int64, limit int) []byte {
			es := entries(2, 0)
			es[0].Seq = after
			b, _ := json.Marshal(map[string]any{"contract": "vos-ledger.v1", "module": "beitraege", "epoch": epochA, "head": 2, "entries": es})
			return b
		}, 0},
		{"date far ahead", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Date = "9995-06-01" }) }), 0},
		{"date after next year", valid(func(m map[string]any) { entry(m, func(e *fakecore.LedgerEntry) { e.Date = "2028-01-01" }) }), 0},
		{"empty page below head", valid(func(m map[string]any) { m["entries"] = []fakecore.LedgerEntry{} }), 0},
		{"reverses an unknown id", valid(func(m map[string]any) {
			entry(m, func(e *fakecore.LedgerEntry) { e.Reverses = uuidN(99); e.Direction = "OUT" })
		}), 2},
		{"markup as text", valid(func(m map[string]any) {
			entry(m, func(e *fakecore.LedgerEntry) { e.Text = `<img src=x onerror=alert(1)>` })
		}), 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, store.Options{}, nil)
			e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Body: tc.body})
			res := e.fetch()
			if res.Stored != tc.stored {
				t.Fatalf("%+v", res)
			}
			src := e.source()
			if tc.stored == 0 {
				if res.Error != store.SourceInvalid || src.Cursor != 0 || src.Failures != 1 || e.count(`SELECT count(*) FROM ledger_inbox`) != 0 {
					t.Fatalf("%+v %+v", res, src)
				}
				return
			}
			if res.Error != "" || src.Cursor != 2 {
				t.Fatalf("%+v %+v", res, src)
			}
		})
	}
}

// TestFetchStoreRefused: a page that passes the contract but not the
// store (an entry dated 9995, whose retention would end past the year
// 9999) counts as a failure of the source like any invalid page: visible
// at once, notified from the third time, and the source goes on once it
// delivers valid entries again.
func TestFetchStoreRefused(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	body := `{"contract":"vos-ledger.v1","module":"beitraege","epoch":"` + epochA + `","head":2,"entries":[` +
		`{"seq":1,"id":"` + uuidN(1) + `","rev":1,"kind":"fees.collection","date":"9995-06-01","direction":"IN","amount_cents":4711,"account_hint":"BANK","text":"Einzug","count":1},` +
		`{"seq":2,"id":"` + uuidN(2) + `","rev":1,"kind":"fees.collection","date":"2026-03-02","direction":"IN","amount_cents":4711,"account_hint":"BANK","text":"Einzug","count":1}]}`
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Body: func(int64, int) []byte { return []byte(body) }})
	res := e.fetch()
	if res != (Result{Module: "beitraege", Error: store.SourceInvalid}) {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Failures != 1 || src.LastError == nil || *src.LastError != store.SourceInvalid || src.Cursor != 0 {
		t.Fatalf("%+v", src)
	}
	e.fetch()
	e.fetch()
	if got := e.core.Notifications(); len(got) != 1 || got[0].Kind != NotifyKind {
		t.Fatalf("%+v", got)
	}
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(3, 0)})
	if res := e.fetch(); res != (Result{Module: "beitraege", Stored: 3}) {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Failures != 0 || src.LastError != nil || src.Cursor != 3 {
		t.Fatalf("%+v", src)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE date > '9000'`); n != 0 {
		t.Fatalf("%d rows dated 9995", n)
	}
	e.noSecrets()
}

// refusingStore refuses pages or resets with err.
type refusingStore struct {
	*store.Store
	mu          sync.Mutex
	page, reset error
}

func (s *refusingStore) set(page, reset error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.page, s.reset = page, reset
}

func (s *refusingStore) StoreInboxPage(ctx context.Context, p store.InboxPage, sub string, audited bool) (store.PageResult, error) {
	s.mu.Lock()
	err := s.page
	s.mu.Unlock()
	if err != nil {
		return store.PageResult{}, err
	}
	return s.Store.StoreInboxPage(ctx, p, sub, audited)
}

func (s *refusingStore) ResetInboxSource(ctx context.Context, module, epoch string, head int64, sub string) error {
	s.mu.Lock()
	err := s.reset
	s.mu.Unlock()
	if err != nil {
		return err
	}
	return s.Store.ResetInboxSource(ctx, module, epoch, head, sub)
}

// TestFetchStoreErrors: an error of the store on a page or a reset is a
// failure: invalid when the store refused the content, storage when its
// own database failed (never invalid, the source is not at fault); a
// moved cursor and a restore waiting for its confirmation leave the page
// for the next fetch without one.
func TestFetchStoreErrors(t *testing.T) {
	broken := errors.New("store: inbox insert: constraint failed")
	for _, tc := range []struct {
		name        string
		page, reset error
		want        string
	}{
		{"page not stored", broken, nil, store.SourceStorage},
		{"page invalid", fmt.Errorf("x: %w", store.ErrInvalid), nil, store.SourceInvalid},
		{"reset not stored", nil, broken, store.SourceStorage},
		{"reset invalid", nil, fmt.Errorf("x: %w", store.ErrInvalid), store.SourceInvalid},
		{"cursor moved", store.ErrInboxMoved, nil, ""},
		{"restore", store.ErrRestoreUnconfirmed, nil, ""},
		{"reset while restore", nil, store.ErrRestoreUnconfirmed, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rs := &refusingStore{}
			e := newEnv(t, store.Options{}, func(c *Config) {
				rs.Store = c.Store.(*store.Store)
				c.Store = rs
			})
			e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(3, 0)})
			e.fetch()
			// A new epoch makes the next fetch reset first.
			e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochB, Entries: entries(4, 0)})
			rs.set(tc.page, tc.reset)
			res := e.fetch()
			if res.Error != tc.want || res.More != (tc.want == "") || res.Stored != 0 {
				t.Fatalf("%+v", res)
			}
			wantFailures := 0
			if tc.want != "" {
				wantFailures = 1
			}
			if src := e.source(); src.Failures != wantFailures || (tc.reset != nil && src.Cursor != 3) ||
				(tc.want != "" && (src.LastError == nil || *src.LastError != tc.want)) {
				t.Fatalf("%+v", src)
			}
			rs.set(nil, nil)
			if res := e.fetch(); res.Error != "" || res.Stored != 1 {
				t.Fatalf("after: %+v", res)
			}
		})
	}
}

// TestFetchStorageNotified: a lasting fault of the treasury's database
// counts like any failure: the third in a row notifies once, with a text
// that names the storage of the server and not the source; a success
// ends the disturbance.
func TestFetchStorageNotified(t *testing.T) {
	rs := &refusingStore{}
	e := newEnv(t, store.Options{}, func(c *Config) {
		rs.Store = c.Store.(*store.Store)
		c.Store = rs
	})
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(3, 0)})
	rs.set(errors.New("store: inbox insert: database is locked"), nil)
	for i := 1; i <= 4; i++ {
		if res := e.fetch(); res != (Result{Module: "beitraege", Error: store.SourceStorage}) {
			t.Fatalf("%d: %+v", i, res)
		}
	}
	if src := e.source(); src.Failures != 4 || src.LastError == nil || *src.LastError != store.SourceStorage || src.Cursor != 0 {
		t.Fatalf("%+v", src)
	}
	got := e.core.Notifications()
	if len(got) != 1 || got[0].Kind != NotifyKind || !strings.Contains(got[0].Text["de"], "nicht an der Quelle") ||
		strings.Contains(got[0].Title["de"], "ungültig") {
		t.Fatalf("%+v", got)
	}
	rs.set(nil, nil)
	if res := e.fetch(); res != (Result{Module: "beitraege", Stored: 3}) {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Failures != 0 || src.LastError != nil || src.Cursor != 3 {
		t.Fatalf("%+v", src)
	}
	e.noSecrets()
}

// TestFetchReset: a new epoch and a cursor above head start over at 0
// with INBOX_SOURCE/RESET, without double rows; seq alone makes no
// conflict (AK 8, 9).
func TestFetchReset(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	es := entries(3, 0)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: es})
	e.fetch()
	// A restored source: new epoch, other seq, the same entries and one
	// more.
	es = entries(4, 0)
	for i := range es {
		es[i].Seq += 10
	}
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochB, Entries: es})
	res := e.fetch()
	if res != (Result{Module: "beitraege", Stored: 1}) {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Cursor != 14 || *src.Epoch != epochB || src.ResetAt == nil {
		t.Fatalf("%+v", src)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'RESET' AND object_id = 'beitraege'`); n != 1 {
		t.Fatalf("%d RESET", n)
	}
	// Same epoch, head below the cursor: the source lost entries.
	head := int64(2)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochB, Entries: entries(2, 0), Head: &head})
	if res := e.fetch(); res != (Result{Module: "beitraege"}) {
		t.Fatalf("%+v", res)
	}
	if src := e.source(); src.Cursor != 2 {
		t.Fatalf("%+v", src)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_SOURCE' AND detail = 'RESET'`); n != 2 {
		t.Fatalf("%d RESET", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox WHERE conflict_at IS NOT NULL`); n != 0 {
		t.Fatalf("%d conflicts", n)
	}
	if n := e.count(`SELECT count(*) FROM ledger_inbox`); n != 4 {
		t.Fatalf("%d rows", n)
	}
	// A conflict after reading again: same (id, rev), other content.
	changed := entries(2, 0)
	changed[1].AmountCents++
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: changed})
	if res := e.fetch(); res.Conflicts != 1 {
		t.Fatalf("%+v", res)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_CONFLICT'`); n != 1 {
		t.Fatalf("%d INBOX_CONFLICT", n)
	}
}

// TestFetchErrors: 502, 503, 404 and a hanging source leave the cursor
// and count failures; a 429 is repeated once and counts nothing; the
// third failure in a row notifies once, a success clears the count
// (AK 10).
func TestFetchErrors(t *testing.T) {
	for _, tc := range []struct {
		name string
		feed fakecore.LedgerFeed
		want string
	}{
		{"502", fakecore.LedgerFeed{Status: http.StatusBadGateway}, store.SourceInvalid},
		{"503", fakecore.LedgerFeed{Status: http.StatusServiceUnavailable}, store.SourceUnavailable},
		{"404", fakecore.LedgerFeed{Status: http.StatusNotFound}, store.SourceMissing},
		{"401", fakecore.LedgerFeed{Status: http.StatusUnauthorized}, store.SourceUnavailable},
		{"hangs", fakecore.LedgerFeed{Hold: true}, store.SourceUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, store.Options{}, func(c *Config) { c.PageTimeout = 100 * time.Millisecond })
			tc.feed.Epoch = epochA
			e.core.SetLedgerFeed("beitraege", tc.feed)
			for i := 1; i <= 4; i++ {
				if res := e.fetch(); res.Error != tc.want || res.Stored != 0 {
					t.Fatalf("%d: %+v", i, res)
				}
			}
			src := e.source()
			if src.Cursor != 0 || src.Failures != 4 || src.NotifiedAt == nil {
				t.Fatalf("%+v", src)
			}
			got := e.core.Notifications()
			if len(got) != 1 || got[0].Kind != NotifyKind || got[0].Key != NotifyKey("beitraege", *src.FailingSince) || got[0].To.Role != "vorstand" {
				t.Fatalf("%+v", got)
			}
			e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(1, 0)})
			if res := e.fetch(); res.Error != "" || res.Stored != 1 {
				t.Fatalf("%+v", res)
			}
			if src := e.source(); src.Failures != 0 || src.NotifiedAt != nil {
				t.Fatalf("%+v", src)
			}
		})
	}
	t.Run("429", func(t *testing.T) {
		e := newEnv(t, store.Options{}, nil)
		e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(1, 0), Busy: 1})
		if res := e.fetch(); res.Stored != 1 || res.Error != "" {
			t.Fatalf("%+v", res)
		}
		e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(2, 0), Busy: 2})
		if res := e.fetch(); res.Stored != 0 || res.Error != "" || !res.More {
			t.Fatalf("%+v", res)
		}
		if src := e.source(); src.Failures != 0 || src.Cursor != 1 {
			t.Fatalf("%+v", src)
		}
	})
	t.Run("core without the list", func(t *testing.T) {
		e := newEnv(t, store.Options{}, nil)
		e.core.SetLedgerSourcesStatus(http.StatusInternalServerError)
		if res := e.fetch(); res.Error != store.SourceUnavailable {
			t.Fatalf("%+v", res)
		}
		e.core.SetLedgerSourcesStatus(0)
		e.core.SetLedgerSources()
		if res := e.fetch(); res.Error != store.SourceMissing {
			t.Fatalf("%+v", res)
		}
	})
}

// TestFetchNotificationText: no amount, the source and the time; each
// code names its cause, storage the server and not the source.
func TestFetchNotificationText(t *testing.T) {
	for _, tc := range []struct{ code, title, text string }{
		{store.SourceInvalid, "Eingangskorb: Quelle beitraege liefert ungültige Daten", "keine Buchungsvorschläge von beitraege abholen"},
		{store.SourceUnavailable, "Eingangskorb: Quelle beitraege ist nicht erreichbar", "keine Buchungsvorschläge von beitraege abholen"},
		{store.SourceMissing, "Eingangskorb: Quelle beitraege ist nicht mehr installiert oder liefert keine Vorschläge", "abholen"},
		{store.SourceStorage, "Eingangskorb: Vorschläge von beitraege nicht gespeichert", "Speicher dieses Servers, nicht an der Quelle"},
	} {
		n := Notification("beitraege", tc.code, "2026-11-25T10:00:00.000000Z", "vorstand")
		if n.Title["de"] != tc.title || !strings.Contains(n.Text["de"], tc.text) || !strings.Contains(n.Text["de"], "25.11.2026 11:00") ||
			!strings.Contains(n.Text["en"], "2026-11-25 10:00 UTC") || n.Key != "finanzen-inbox-beitraege-2026-11-25T10:00:00.000000Z" ||
			n.Kind != NotifyKind || n.Role != "vorstand" {
			t.Fatalf("%s: %+v", tc.code, n)
		}
		for _, lang := range []string{"de", "en"} {
			if len([]rune(n.Title[lang])) > 120 || len([]rune(n.Text[lang])) > 300 {
				t.Errorf("%s %s too long", tc.code, lang)
			}
		}
	}
}

// TestFetchRunning: a second fetch while one runs is ErrFetchRunning
// (AK 10).
func TestFetchRunning(t *testing.T) {
	e := newEnv(t, store.Options{}, func(c *Config) { c.PageTimeout = 2 * time.Second })
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Hold: true})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = e.f.Fetch(context.Background(), "", "sub-kasse")
	}()
	deadline := time.Now().Add(2 * time.Second)
	for e.core.LedgerCalls("beitraege") == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if _, err := e.f.Fetch(context.Background(), "beitraege", "sub-kasse"); !errors.Is(err, ErrFetchRunning) {
		t.Fatalf("%v", err)
	}
	<-done
}

// TestFetchManualLimits: "Jetzt abholen" against a hanging source ends
// within ManualHard; the defaults answer within 31 s (AK 10). A page the
// hard limit cuts short counts no failure: the source may only be slow.
func TestFetchManualLimits(t *testing.T) {
	if ManualHard > 30*time.Second || ManualBudget+PageTimeout < ManualHard || SourcesTimeout >= ManualBudget {
		t.Fatalf("limits %v %v %v", ManualBudget, ManualHard, PageTimeout)
	}
	e := newEnv(t, store.Options{}, func(c *Config) {
		c.PageTimeout, c.ManualBudget, c.ManualHard = time.Second, 50*time.Millisecond, 300*time.Millisecond
	})
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Hold: true})
	start := time.Now()
	res := e.fetch()
	if took := time.Since(start); took > 800*time.Millisecond || res.Error != "" || !res.More {
		t.Fatalf("%v %+v", took, res)
	}
	if src := e.source(); src.Failures != 0 || src.LastError != nil {
		t.Fatalf("%+v", src)
	}
	// Past the budget no new page starts: more, and nothing counted.
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(450, 0)})
	e2 := newEnv(t, store.Options{}, func(c *Config) { c.ManualBudget = time.Nanosecond })
	e2.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(450, 0)})
	if res := e2.fetch(); !res.More || res.Stored > 200 || res.Error != "" {
		t.Fatalf("%+v", res)
	}
}

// TestFetchDaily: at most DailyPages pages, the rest the next day; a
// disturbed source only once a day; nothing while a restore waits
// (AK 9, 11).
func TestFetchDaily(t *testing.T) {
	e := newEnv(t, store.Options{}, func(c *Config) { c.DailyPages = 2 })
	ctx := context.Background()
	if _, err := e.store.ConnectSource(ctx, "spenden", "2026-01-01", ""); err != nil {
		t.Fatal(err)
	}
	e.core.SetLedgerSources(source("beitraege"), source("spenden"))
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(450, 0)})
	e.core.SetLedgerFeed("spenden", fakecore.LedgerFeed{Epoch: epochB, Status: http.StatusServiceUnavailable})
	res := e.f.FetchDaily(ctx)
	if len(res) != 2 || res[0].Stored != 400 || !res[0].More || res[1].Error != store.SourceUnavailable {
		t.Fatalf("%+v", res)
	}
	if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'INBOX_FETCHED' AND sub IS NULL`); n != 1 {
		t.Fatalf("%d INBOX_FETCHED without sub", n)
	}
	for i := 0; i < 2; i++ {
		e.f.FetchDaily(ctx)
	}
	if calls := e.core.LedgerCalls("spenden"); calls != 3 {
		t.Fatalf("%d calls", calls)
	}
	// Disturbed now: once a day.
	e.f.FetchDaily(ctx)
	if calls := e.core.LedgerCalls("spenden"); calls != 3 {
		t.Fatalf("disturbed source fetched again the same day: %d", calls)
	}
	e.now = e.now.AddDate(0, 0, 1)
	e.f.FetchDaily(ctx)
	if calls := e.core.LedgerCalls("spenden"); calls != 4 {
		t.Fatalf("next day: %d", calls)
	}
	if _, err := e.f.Fetch(ctx, "spenden", "sub"); err != nil {
		t.Fatal(err)
	}
	if calls := e.core.LedgerCalls("spenden"); calls != 5 {
		t.Fatalf("Jetzt abholen is always allowed: %d", calls)
	}
}

// TestFetchRestore: while a restore waits for its confirmation, "Jetzt
// abholen" is ErrRestoreUnconfirmed and the daily run fetches nothing
// (AK 9).
func TestFetchRestore(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "restored")
	if err := os.WriteFile(marker, []byte("2026-11-01T03:00:00Z\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := newEnvRestored(t, marker)
	e.core.SetLedgerFeed("beitraege", fakecore.LedgerFeed{Epoch: epochA, Entries: entries(3, 0)})
	if _, err := e.f.Fetch(context.Background(), "", "sub"); !errors.Is(err, store.ErrRestoreUnconfirmed) {
		t.Fatalf("%v", err)
	}
	if res := e.f.FetchDaily(context.Background()); len(res) != 0 || e.core.LedgerCalls("beitraege") != 0 {
		t.Fatalf("%+v", res)
	}
}

// newEnvRestored is newEnv whose source was connected before a restore
// marked by marker.
func newEnvRestored(t *testing.T, marker string) *env {
	t.Helper()
	e := newEnv(t, store.Options{}, nil)
	e.store.Close()
	st, err := store.Open(context.Background(), e.path, store.Options{RestoredAtFile: marker, Now: func() time.Time { return e.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	e.f.cfg.Store = st
	return e
}

// TestFetchUnknownSource: a source that is not connected is
// store.ErrNotFound.
func TestFetchUnknownSource(t *testing.T) {
	e := newEnv(t, store.Options{}, nil)
	if _, err := e.f.Fetch(context.Background(), "spenden", "sub"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("%v", err)
	}
}
