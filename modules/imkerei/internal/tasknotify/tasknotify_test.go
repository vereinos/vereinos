package tasknotify

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/imkerei/internal/store"
	"vereinos.org/vereinos/modules/imkerei/internal/store/storetest"
)

// fakeCore records the calls of the notification endpoint and answers
// with the statuses queued, then 202.
type fakeCore struct {
	mu       sync.Mutex
	calls    []map[string]any
	auth     []string
	statuses []int
}

func (c *fakeCore) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if r.Method != http.MethodPost || r.URL.Path != "/api/v1/module/notifications" || r.Header.Get("Content-Type") != "application/json" {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	id, secret, _ := r.BasicAuth()
	c.auth = append(c.auth, id+":"+secret)
	body, _ := io.ReadAll(r.Body)
	var m map[string]any
	_ = json.Unmarshal(body, &m)
	c.calls = append(c.calls, m)
	status := http.StatusAccepted
	if len(c.statuses) > 0 {
		status, c.statuses = c.statuses[0], c.statuses[1:]
	}
	w.WriteHeader(status)
	_, _ = w.Write([]byte("{}"))
}

type fixture struct {
	st    *store.Store
	core  *fakeCore
	n     *Notifier
	now   time.Time
	logs  *bytes.Buffer
	owner store.Actor
	a     store.Apiary
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	ctx := context.Background()
	f := &fixture{core: &fakeCore{}, now: time.Date(2026, 10, 26, 8, 0, 0, 0, time.UTC), logs: &bytes.Buffer{}}
	var err error
	f.st, err = store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), "imkerei.db")), store.Options{Now: func() time.Time { return f.now }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.st.Close() })
	srv := httptest.NewServer(f.core)
	t.Cleanup(srv.Close)
	f.n = New(f.st, Options{CoreURL: srv.URL, ClientID: "imkerei", ClientSecret: "s3cret", ModuleURL: "https://imkerei-k7m2qx9a.verein.example",
		Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(f.logs, nil))})
	f.owner = store.Owner("sub-anna-Xy3")
	if f.a, err = f.st.CreateApiary(ctx, f.owner, store.Apiary{Name: "Garten am Bach"}); err != nil {
		t.Fatal(err)
	}
	other, err := f.st.CreateApiary(ctx, f.owner, store.Apiary{Name: "Wald"})
	if err != nil {
		t.Fatal(err)
	}
	yes := true
	for _, a := range []store.Apiary{f.a, other} {
		h, err := f.st.CreateHive(ctx, f.owner, store.Hive{ApiaryID: a.ID, Name: "Volk von Anna"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := f.st.CreateInspection(ctx, f.owner, store.Inspection{HiveID: h.ID, Date: f.now, Observations: []store.Observation{
			{Type: "reminder_low_stores", Flag: &yes}, {Type: "reminder_queen_issues", Flag: &yes},
		}}); err != nil {
			t.Fatal(err)
		}
	}
	return f
}

func (f *fixture) run(t *testing.T) int {
	t.Helper()
	n, err := f.n.RunOnce(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// TestRunOnce: off by default; once on, one notification per apiary and
// day with the fields of notification.v1, none again the same day.
func TestRunOnce(t *testing.T) {
	f := newFixture(t)
	if n := f.run(t); n != 0 || len(f.core.calls) != 0 {
		t.Fatalf("notify off: sent %d, calls %v", n, f.core.calls)
	}
	if err := f.st.SetTaskSettings(context.Background(), f.owner.Sub, true); err != nil {
		t.Fatal(err)
	}
	if n := f.run(t); n != 2 || len(f.core.calls) != 2 {
		t.Fatalf("sent %d, calls %v", n, f.core.calls)
	}
	if n := f.run(t); n != 0 || len(f.core.calls) != 2 {
		t.Fatalf("second run sent %d", n)
	}
	var garten map[string]any
	for _, c := range f.core.calls {
		if strings.Contains(c["key"].(string), f.a.ID) {
			garten = c
		}
	}
	if garten == nil {
		t.Fatalf("no notification of %s: %v", f.a.ID, f.core.calls)
	}
	want := map[string]any{
		"to":         map[string]any{"subject": "sub-anna-Xy3"},
		"kind":       "task.due",
		"importance": "normal",
		"title":      map[string]any{"de": "Aufgaben in der Imkerei", "en": "Beekeeping tasks"},
		"text":       map[string]any{"de": "2 Aufgaben heute fällig am Stand „Garten am Bach“", "en": "2 tasks due today at apiary “Garten am Bach”"},
		"url":        "https://imkerei-k7m2qx9a.verein.example/",
		"key":        "tasks-" + f.a.ID + "-2026-10-26",
	}
	got, _ := json.Marshal(garten)
	exp, _ := json.Marshal(want)
	if !bytes.Equal(got, exp) {
		t.Errorf("notification\n%s\nwant\n%s", got, exp)
	}
	for _, c := range f.core.calls {
		b, _ := json.Marshal(map[string]any{"title": c["title"], "text": c["text"], "key": c["key"]})
		if strings.Contains(string(b), "sub-anna") || strings.Contains(string(b), "Anna") {
			t.Errorf("personal data in %s", b)
		}
	}
	if f.core.auth[0] != "imkerei:s3cret" {
		t.Errorf("auth %q", f.core.auth[0])
	}
	if strings.Contains(f.logs.String(), "Garten") || strings.Contains(f.logs.String(), "sub-anna") {
		t.Errorf("personal data in the log: %s", f.logs)
	}
	// The next day nothing is due any more.
	f.now = f.now.Add(24 * time.Hour)
	if n := f.run(t); n != 0 {
		t.Errorf("next day sent %d", n)
	}
}

// TestRunOnceRetries: what the core does not accept goes again at the
// next run; before seven in the morning nothing goes.
func TestRunOnceRetries(t *testing.T) {
	f := newFixture(t)
	if err := f.st.SetTaskSettings(context.Background(), f.owner.Sub, true); err != nil {
		t.Fatal(err)
	}
	f.now = time.Date(2026, 10, 26, 5, 30, 0, 0, time.UTC) // 06:30 in Berlin
	if n := f.run(t); n != 0 || len(f.core.calls) != 0 {
		t.Fatalf("before seven: %d", n)
	}
	f.now = f.now.Add(time.Hour)
	f.core.statuses = []int{http.StatusServiceUnavailable}
	n, err := f.n.RunOnce(context.Background())
	if err == nil || n != 1 {
		t.Fatalf("with a failure: %d, %v", n, err)
	}
	if strings.Contains(err.Error(), "Garten") || strings.Contains(err.Error(), "127.0.0.1") {
		t.Errorf("error names too much: %v", err)
	}
	if n := f.run(t); n != 1 || len(f.core.calls) != 3 {
		t.Fatalf("retry: %d, %d calls", n, len(f.core.calls))
	}
	if f.core.calls[0]["key"] != f.core.calls[2]["key"] {
		t.Errorf("the retry has another key: %v, %v", f.core.calls[0]["key"], f.core.calls[2]["key"])
	}
	// 403 (no permission yet) ends the run with an error, nothing marked.
	f.now = f.now.Add(24 * time.Hour)
	yes := true
	hives, _ := f.st.Hives(context.Background(), f.owner, store.HiveFilter{ApiaryID: f.a.ID})
	if _, err := f.st.CreateInspection(context.Background(), f.owner, store.Inspection{HiveID: hives[0].ID, Date: f.now,
		Observations: []store.Observation{{Type: "reminder_needs_super", Flag: &yes}}}); err != nil {
		t.Fatal(err)
	}
	f.core.statuses = []int{http.StatusForbidden}
	if _, err := f.n.RunOnce(context.Background()); err == nil {
		t.Fatal("403 without error")
	}
	if n := f.run(t); n != 1 {
		t.Errorf("after 403: %d", n)
	}
}

func TestNewOff(t *testing.T) {
	if New(nil, Options{CoreURL: "http://core"}) != nil {
		t.Error("without credentials New must be nil")
	}
	var n *Notifier
	if sent, err := n.RunOnce(context.Background()); sent != 0 || err != nil {
		t.Error("nil notifier sent")
	}
}
