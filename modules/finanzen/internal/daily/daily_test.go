package daily

import (
	"bytes"
	"context"
	"database/sql"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/finanzen/internal/fakecore"
	"vereinos.org/vereinos/modules/finanzen/internal/notify"
	"vereinos.org/vereinos/modules/finanzen/internal/store"
	"vereinos.org/vereinos/modules/finanzen/internal/store/storetest"
)

type env struct {
	t     *testing.T
	core  *fakecore.Core
	store *store.Store
	path  string
	now   time.Time
	send  *notify.Sender
	logs  bytes.Buffer
	log   *slog.Logger
	bank  string
}

func newEnv(t *testing.T, day string) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", "finanzen", "secret"), path: filepath.Join(t.TempDir(), "finanzen.db")}
	e.setDay(day)
	st, err := store.Open(context.Background(), storetest.Migrated(t, e.path), store.Options{Now: func() time.Time { return e.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.store = st
	e.send = notify.New(notify.Config{CoreURL: e.core.URL(), ClientID: "finanzen", ClientSecret: "secret", Client: &http.Client{Timeout: 5 * time.Second}})
	// Without the time: its nanoseconds could hold a marker like "98765".
	e.log = slog.New(slog.NewJSONHandler(&e.logs, &slog.HandlerOptions{ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
		if len(groups) == 0 && a.Key == slog.TimeKey {
			return slog.Attr{}
		}
		return a
	}}))
	ctx := context.Background()
	if _, err := st.OpenYear(ctx, e.now.Year(), "sub-setup"); err != nil {
		t.Fatal(err)
	}
	a, err := st.CreateAccount(ctx, store.AccountInput{Code: "B", Name: "Girokonto", Kind: store.KindBank}, "sub-setup")
	if err != nil {
		t.Fatal(err)
	}
	e.bank = a.ID
	return e
}

// setDay sets the clock to noon of day in Berlin.
func (e *env) setDay(day string) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		e.t.Fatal(err)
	}
	e.now = d.Add(11 * time.Hour)
}

func (e *env) run() { Run(context.Background(), e.store, e.send, nil, e.log) }

// book books a transfer to a new cash box: no categories needed.
func (e *env) book(day string) []store.Entry {
	e.t.Helper()
	ctx := context.Background()
	k, err := e.store.CreateAccount(ctx, store.AccountInput{Code: "K" + strings.ReplaceAll(day[5:], "-", ""), Name: "Barkasse", Kind: store.KindCash,
		CashMode: ptr(store.CashLedger)}, "sub-setup")
	if err != nil {
		e.t.Fatal(err)
	}
	out, err := e.store.BookEntries(ctx, []store.NewEntry{{Kind: store.BookTransfer, AccountID: e.bank, ToAccountID: &k.ID, BookedOn: day,
		Text: "Bargeld für Hilde Muster", AmountCents: 98765}}, store.Source{Kind: store.SourceManual}, "sub-kasse")
	if err != nil {
		e.t.Fatal(err)
	}
	return out
}

func (e *env) anchorMonth() string {
	m, err := e.store.AnchorMonth(context.Background())
	if err != nil {
		e.t.Fatal(err)
	}
	return m
}

func (e *env) exec(q string) {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(q); err != nil {
		e.t.Fatal(err)
	}
}

func ptr[T any](v T) *T { return &v }

// TestAnchor: the first run in December sends one anchor of November to
// vorstand with the head of the chain, a second run nothing; the logs
// hold no text, amount, document number or hash (AK 10, 11).
func TestAnchor(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	entries := e.book("2026-11-20")
	e.setDay("2026-12-02")
	e.run()
	got := e.anchors()
	if len(got) != 1 {
		t.Fatalf("%d notifications", len(got))
	}
	res, err := e.store.VerifyChain(context.Background(), 2026)
	if err != nil {
		t.Fatal(err)
	}
	n := got[0]
	if n.Kind != Kind || n.To.Role != "vorstand" || n.Key != "finanzen-anchor-2026-11" || n.Importance != "normal" ||
		n.Title["de"] != "Monatsanker der Kasse 11/2026" || n.Title["en"] != "Monthly anchor of the books 2026-11" ||
		n.Text["de"] != "2026: 2 Buchungen, Kopf "+res.Head || n.Text["en"] != "2026: 2 entries, head "+res.Head || res.Head != entries[1].Hash {
		t.Fatalf("%+v", n)
	}
	if e.anchorMonth() != "2026-11" {
		t.Fatalf("anchor month %q", e.anchorMonth())
	}
	e.setDay("2026-12-31")
	e.run()
	if len(e.anchors()) != 1 {
		t.Fatal("sent twice in a month")
	}
	logs := e.logs.String()
	if !strings.Contains(logs, "monthly anchor sent") {
		t.Fatalf("log: %s", logs)
	}
	for _, secret := range []string{res.Head, entries[0].DocNo, "98765", "Hilde", "vorstand", "finanzen-anchor"} {
		if strings.Contains(logs, secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// TestAnchorRetry: an answer 500 leaves anchor_month unset and the next
// run sends again (AK 10).
func TestAnchorRetry(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.book("2026-11-20")
	e.setDay("2026-12-01")
	e.core.SetNotifyStatus(http.StatusInternalServerError)
	e.run()
	if len(e.anchors()) != 1 || e.anchorMonth() != "" {
		t.Fatalf("%d %q", len(e.anchors()), e.anchorMonth())
	}
	e.core.SetNotifyStatus(0)
	e.run()
	if len(e.anchors()) != 2 || e.anchorMonth() != "2026-11" {
		t.Fatalf("%d %q", len(e.anchors()), e.anchorMonth())
	}
	var n int
	db, err := sql.Open("sqlite", e.path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.QueryRow(`SELECT count(*) FROM audit_log WHERE action = 'ANCHOR_SENT' AND object_id = '2026-11' AND detail = 'SENT'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("audit %d %v", n, err)
	}
}

// TestAnchorBroken: a broken chain makes the anchor important and names
// where it breaks (AK 10).
func TestAnchorBroken(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.book("2026-11-20")
	e.exec(`DROP TRIGGER entries_immutable`)
	e.exec(`UPDATE entries SET amount_cents = 1 WHERE chain_seq = 2`)
	e.setDay("2026-12-01")
	e.run()
	got := e.anchors()
	if len(got) != 1 || got[0].Importance != "high" || !strings.HasSuffix(got[0].Text["de"], "Kette unterbrochen ab Nr. 2") ||
		!strings.HasSuffix(got[0].Text["en"], "chain broken from no. 2") {
		t.Fatalf("%+v", got)
	}
}

// TestAnchorQuiet: without entries nothing is sent but the month is
// remembered; without sign-in nothing happens (AK 10).
func TestAnchorQuiet(t *testing.T) {
	e := newEnv(t, "2026-11-25")
	e.setDay("2026-12-01")
	e.run()
	if len(e.anchors()) != 0 || e.anchorMonth() != "2026-11" {
		t.Fatalf("%d %q", len(e.anchors()), e.anchorMonth())
	}
	e = newEnv(t, "2026-11-25")
	e.book("2026-11-20")
	e.setDay("2026-12-01")
	Run(context.Background(), e.store, nil, nil, e.log)
	if len(e.anchors()) != 0 || e.anchorMonth() != "" {
		t.Fatalf("without sender: %d %q", len(e.anchors()), e.anchorMonth())
	}
}

// TestNotificationFits: broken chains first, then the newest years, as
// many as fit into 300 characters.
func TestNotificationFits(t *testing.T) {
	head := strings.Repeat("a", 64)
	broken := 7
	var chains []store.ChainResult
	for y := 2020; y <= 2026; y++ {
		c := store.ChainResult{Year: y, State: store.ChainComplete, Head: head, Count: 1000}
		if y == 2021 {
			c.State, c.BrokenAt = store.ChainBroken, &broken
		}
		chains = append(chains, c)
	}
	n := notification("2026-11", chains, "vorstand")
	for _, lang := range []string{"de", "en"} {
		text := n.Text[lang]
		if len([]rune(text)) > maxText || !strings.HasPrefix(text, "2021: ") || !strings.Contains(text, "\n2026: ") {
			t.Errorf("%s: %q", lang, text)
		}
	}
	if n.Importance != "high" {
		t.Fatal(n.Importance)
	}
}

// TestPurgeLogs: the purge run logs counts only (AK 9).
func TestPurgeLogs(t *testing.T) {
	e := newEnv(t, "2015-12-01")
	e.book("2015-11-20")
	e.setDay("2026-01-01")
	e.run()
	logs := e.logs.String()
	if !strings.Contains(logs, `"msg":"finanzen: records purged","years":1,"entries":2,"lines":0,"number_floors":0`) ||
		!strings.Contains(logs, "audit log purged") {
		t.Fatalf("log: %s", logs)
	}
	e.logs.Reset()
	e.run()
	if strings.Contains(e.logs.String(), "purged") {
		t.Fatalf("second run: %s", e.logs.String())
	}
}

// TestExpireReopenings: the run lets a request to reopen expire after 7
// days with REOPEN_REQUEST/EXPIRED; a second run changes nothing; the
// log holds the count, not the reason (AK 8).
func TestExpireReopenings(t *testing.T) {
	e := newEnv(t, "2026-01-02")
	hash := strings.Repeat("a", 64)
	closing := store.NewUUID()
	e.exec(`INSERT INTO fiscal_years (year, state, opened_at) VALUES (2025, 'CLOSED', '2025-01-01T00:00:00.000000Z')`)
	e.exec(`INSERT INTO year_closings (id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256, retain_until, closing_no)
		VALUES ('` + closing + `', 2025, '2026-01-02T10:00:00.000000Z', '` + hash + `', 0, '` + hash + `', 0, '[]', '` + hash + `', '2035-12-31', 1)`)
	ctx := context.Background()
	r, err := e.store.RequestReopen(ctx, 2025, "Beleg von Hilde fehlt", closing, "sub-close")
	if err != nil {
		t.Fatal(err)
	}
	e.setDay("2026-01-08")
	e.run()
	if n := e.count(`SELECT count(*) FROM year_reopenings WHERE state = 'EXPIRED'`); n != 0 {
		t.Fatal("expired early")
	}
	e.setDay("2026-01-09")
	for range 2 {
		e.run()
		if n := e.count(`SELECT count(*) FROM year_reopenings WHERE state = 'EXPIRED' AND id = '` + r.ID + `'`); n != 1 {
			t.Fatal("not expired")
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'REOPEN_REQUEST' AND detail = 'EXPIRED'`); n != 1 {
			t.Fatalf("%d EXPIRED", n)
		}
	}
	logs := e.logs.String()
	if strings.Count(logs, "reopenings expired") != 1 || strings.Contains(logs, "Hilde") || strings.Contains(logs, "sub-close") {
		t.Fatalf("log: %s", logs)
	}
}

func (e *env) count(q string) int {
	e.t.Helper()
	db, err := sql.Open("sqlite", e.path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		e.t.Fatal(err)
	}
	return n
}

// anchors are the notifications of the monthly anchor the core got.
func (e *env) anchors() []fakecore.Notification {
	var out []fakecore.Notification
	for _, n := range e.core.Notifications() {
		if n.Kind == Kind {
			out = append(out, n)
		}
	}
	return out
}

// TestExpireApprovals: the run lets an approval expire after 7 days with
// APPROVAL/EXPIRED; a second run changes nothing; the log holds the
// count, not the payload or its reason (AK 8, 11).
func TestExpireApprovals(t *testing.T) {
	e := newEnv(t, "2026-11-20")
	ctx := context.Background()
	entry := e.book("2026-11-20")[0]
	if _, _, err := e.store.PutSettings(ctx, store.SettingsInput{SmallBusiness: ptr(true), FourEyes: ptr(true)}, "sub-setup"); err != nil {
		t.Fatal(err)
	}
	a, err := e.store.RequestReverse(ctx, entry.ID, "2026-11-20", "Hilde zahlte doppelt", "sub-kasse")
	if err != nil {
		t.Fatal(err)
	}
	e.setDay("2026-11-26")
	e.run()
	if n := e.count(`SELECT count(*) FROM approvals WHERE state = 'EXPIRED'`); n != 0 {
		t.Fatal("expired early")
	}
	e.setDay("2026-11-27")
	for range 2 {
		e.run()
		if n := e.count(`SELECT count(*) FROM approvals WHERE state = 'EXPIRED' AND id = '` + a.ID + `'`); n != 1 {
			t.Fatal("not expired")
		}
		if n := e.count(`SELECT count(*) FROM audit_log WHERE action = 'APPROVAL' AND detail = 'EXPIRED' AND sub IS NULL`); n != 1 {
			t.Fatalf("%d EXPIRED", n)
		}
	}
	logs := e.logs.String()
	if strings.Count(logs, "approvals expired") != 1 || strings.Contains(logs, "Hilde") || strings.Contains(logs, "sub-kasse") || strings.Contains(logs, entry.ID) {
		t.Fatalf("log: %s", logs)
	}
}
