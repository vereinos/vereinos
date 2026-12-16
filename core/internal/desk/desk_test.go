package desk

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// headerIdentifier signs a request in as the account in X-Account.
type headerIdentifier struct{}

func (headerIdentifier) Identify(r *http.Request) (access.Principal, error) {
	id := r.Header.Get("X-Account")
	if id == "" {
		return access.Principal{}, access.ErrUnauthenticated
	}
	return access.Principal{ID: id}, nil
}

const (
	accountA = "00000000-0000-4000-8000-00000000000a"
	accountB = "00000000-0000-4000-8000-00000000000b"
)

// syncBuffer is a log sink the source goroutines may write to.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

type fixture struct {
	h    *Handler
	st   *store.Store
	logs *syncBuffer
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	st := storetest.New(t)
	for _, id := range []string{accountA, accountB} {
		if _, err := st.DB().Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'X', '2026-10-25T00:00:00Z')`, id); err != nil {
			t.Fatal(err)
		}
	}
	logs := &syncBuffer{}
	h, err := NewHandler(Options{
		Identifier: headerIdentifier{}, Store: st,
		Logger: slog.New(slog.NewTextHandler(logs, nil)),
		Now:    func() time.Time { return time.Date(2026, 10, 25, 8, 0, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return &fixture{h: h, st: st, logs: logs}
}

type answer struct {
	status int
	header http.Header
	body   map[string]any
	raw    string
}

func (f *fixture) do(t *testing.T, method, path, account, body string) answer {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if account != "" {
		req.Header.Set("X-Account", account)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	f.h.ServeHTTP(rec, req)
	a := answer{status: rec.Code, header: rec.Header(), raw: rec.Body.String()}
	_ = json.Unmarshal(rec.Body.Bytes(), &a.body)
	return a
}

// desk decodes a GET answer into Response.
func (f *fixture) desk(t *testing.T, path string) Response {
	t.Helper()
	a := f.do(t, "GET", path, accountA, "")
	if a.status != http.StatusOK {
		t.Fatalf("GET %s = %d %s", path, a.status, a.raw)
	}
	var r Response
	if err := json.Unmarshal([]byte(a.raw), &r); err != nil {
		t.Fatal(err)
	}
	return r
}

// fakeSource answers with items or err, panics, or blocks for delay.
type fakeSource struct {
	key     string
	section Section
	items   []Item
	err     error
	panic   bool
	delay   time.Duration
	// ignoreCtx keeps it sleeping after the deadline.
	ignoreCtx bool
	got       chan Request
}

func (s *fakeSource) Key() string      { return s.key }
func (s *fakeSource) Section() Section { return s.section }
func (s *fakeSource) Items(ctx context.Context, req Request) ([]Item, error) {
	if s.got != nil {
		s.got <- req
	}
	if s.panic {
		panic("boom: secret content")
	}
	if s.delay > 0 {
		if s.ignoreCtx {
			time.Sleep(s.delay)
		} else {
			select {
			case <-time.After(s.delay):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
	}
	return s.items, s.err
}

func title(s string) Text { return Text{ByLang: map[string]string{"de": s}} }

func item(id string) Item { return Item{ID: id, Title: title("Eintrag " + id), URL: "/x"} }

func ids(entries []Entry) []string {
	out := []string{}
	for _, e := range entries {
		out = append(out, e.Source+"/"+e.ID)
	}
	return out
}

func TestDeskWithoutSources(t *testing.T) {
	f := newFixture(t)
	a := f.do(t, "GET", Prefix, accountA, "")
	if a.status != http.StatusOK || a.header.Get("Cache-Control") != "no-store" || a.header.Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("answer: %d %v", a.status, a.header)
	}
	want := `{"sections":{"new":[],"tiles":[],"today":[],"wizards":[]},"active":[],"unavailable":[],"unavailableSections":[],"tiles":[]}`
	if got := strings.TrimSpace(a.raw); got != want {
		t.Fatalf("body = %s\nwant   %s", got, want)
	}
}

func TestDeskSourceFailures(t *testing.T) {
	tests := []struct {
		name string
		src  *fakeSource
	}{
		{"error", &fakeSource{key: "core.failing", section: SectionToday, err: errors.New("db down: secret content")}},
		{"panic", &fakeSource{key: "core.panicking", section: SectionNew, panic: true}},
		{"hangs 2s", &fakeSource{key: "imkerei", section: SectionTiles, delay: 2 * time.Second, ignoreCtx: true}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.h.Register(&fakeSource{key: "core.healthy", section: SectionToday, items: []Item{item("a")}})
			f.h.Register(tt.src)
			start := time.Now()
			r := f.desk(t, Prefix)
			if d := time.Since(start); d >= time.Second {
				t.Fatalf("answer took %v", d)
			}
			if !slices.Equal(r.Unavailable, []string{tt.src.key}) || !slices.Equal(r.UnavailableSections, []Section{tt.src.section}) {
				t.Fatalf("unavailable = %v %v", r.Unavailable, r.UnavailableSections)
			}
			if got := ids(r.Sections[SectionToday]); !slices.Equal(got, []string{"core.healthy/a"}) {
				t.Fatalf("today = %v", got)
			}
			if strings.Contains(f.logs.String(), "secret content") {
				t.Fatalf("log holds content: %s", f.logs.String())
			}
		})
	}
}

// All failures at once, with the default time limit: the healthy source
// still answers and the whole answer comes within a second.
func TestDeskAllFailuresAtOnce(t *testing.T) {
	f := newFixture(t)
	f.h.Register(&fakeSource{key: "core.failing", section: SectionToday, err: errors.New("x")})
	f.h.Register(&fakeSource{key: "core.panicking", section: SectionNew, panic: true})
	f.h.Register(&fakeSource{key: "imkerei", section: SectionTiles, delay: 2 * time.Second, ignoreCtx: true})
	f.h.Register(&fakeSource{key: "core.healthy", section: SectionWizards, items: []Item{item("a")}})
	start := time.Now()
	r := f.desk(t, Prefix)
	if d := time.Since(start); d >= time.Second || d < SourceTimeout/2 {
		t.Fatalf("answer took %v", d)
	}
	if !slices.Equal(r.Unavailable, []string{"core.failing", "core.panicking", "imkerei"}) {
		t.Fatalf("unavailable = %v", r.Unavailable)
	}
	if !slices.Equal(r.Active, []Section{SectionToday, SectionNew, SectionTiles, SectionWizards}) {
		t.Fatalf("active = %v", r.Active)
	}
	if got := ids(r.Sections[SectionWizards]); !slices.Equal(got, []string{"core.healthy/a"}) {
		t.Fatalf("wizards = %v", got)
	}
}

// A source that honours ctx ends with the deadline.
func TestDeskSlowSourceHonouringContext(t *testing.T) {
	f := newFixture(t)
	f.h.timeout = 20 * time.Millisecond
	f.h.Register(&fakeSource{key: "core.slow", section: SectionToday, delay: time.Minute})
	r := f.desk(t, Prefix)
	if !slices.Equal(r.Unavailable, []string{"core.slow"}) || !slices.Equal(r.Active, []Section{SectionToday}) {
		t.Fatalf("answer = %+v", r)
	}
}

func TestRegisterPanics(t *testing.T) {
	tests := []struct {
		name string
		src  Source
	}{
		{"nil", nil},
		{"duplicate key", &fakeSource{key: "core.one", section: SectionNew}},
		{"unknown section", &fakeSource{key: "core.two", section: "elsewhere"}},
		{"empty section", &fakeSource{key: "core.three"}},
		{"empty key", &fakeSource{key: "", section: SectionNew}},
		{"bad key", &fakeSource{key: "Core.X", section: SectionNew}},
		{"core without name", &fakeSource{key: "core.", section: SectionNew}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			f.h.Register(&fakeSource{key: "core.one", section: SectionToday})
			defer func() {
				if recover() == nil {
					t.Fatal("Register did not panic")
				}
			}()
			f.h.Register(tt.src)
		})
	}
}

func TestRegisterAcceptsCoreAndModuleKeys(t *testing.T) {
	f := newFixture(t)
	for _, key := range []string{"core.setup", "core.second-factor", "imkerei", "ab"} {
		f.h.Register(&fakeSource{key: key, section: SectionNew})
	}
}

func intp(n int) *int { return &n }

func TestDeskDropsInvalidEntries(t *testing.T) {
	long := strings.Repeat("ä", MaxTitleLen+1)
	tests := []struct {
		name    string
		key     string
		section Section
		item    Item
		valid   bool
	}{
		{"core path", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "/mitglieder?x=1#y"}, true},
		{"https URL", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "https://imkerei.example.org/stand/1"}, true},
		{"core text key", "core.setup", SectionWizards, Item{ID: "setup", Title: Text{Key: "setup.title"}, Text: &Text{Key: "setup.text"}, URL: "/verein/einrichten", Step: &Progress{Done: 2, Total: 4}}, true},
		{"title of 120 characters", "imkerei", SectionNew, Item{ID: "a", Title: title(strings.Repeat("ä", MaxTitleLen)), URL: "/x"}, true},
		{"count zero", "imkerei", SectionTiles, Item{ID: "imkerei", Title: title("x"), URL: "/x", Count: intp(0)}, true},
		{"protocol-relative", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "//evil.example"}, false},
		{"javascript", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "javascript:alert(1)"}, false},
		{"upper-case javascript", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "JavaScript:alert(1)"}, false},
		{"backslash", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "/\\evil.example"}, false},
		{"data URL", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "data:text/html,x"}, false},
		{"user info", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "https://user@evil.example/"}, false},
		{"no URL", "imkerei", SectionNew, Item{ID: "a", Title: title("x")}, false},
		{"relative path", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), URL: "mitglieder"}, false},
		{"text key of a module", "imkerei", SectionNew, Item{ID: "a", Title: Text{Key: "setup.title"}, URL: "/x"}, false},
		{"text key of a module in text", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), Text: &Text{Key: "x"}, URL: "/x"}, false},
		{"title too long", "imkerei", SectionNew, Item{ID: "a", Title: title(long), URL: "/x"}, false},
		{"text too long", "imkerei", SectionNew, Item{ID: "a", Title: title("x"), Text: &Text{ByLang: map[string]string{"en": strings.Repeat("x", MaxTextLen+1)}}, URL: "/x"}, false},
		{"empty title", "imkerei", SectionNew, Item{ID: "a", URL: "/x"}, false},
		{"key and languages", "core.x", SectionNew, Item{ID: "a", Title: Text{Key: "k", ByLang: map[string]string{"de": "x"}}, URL: "/x"}, false},
		{"bad language", "imkerei", SectionNew, Item{ID: "a", Title: Text{ByLang: map[string]string{"<b>": "x"}}, URL: "/x"}, false},
		{"control character", "imkerei", SectionNew, Item{ID: "a", Title: title("a\u0000b"), URL: "/x"}, false},
		{"bad id", "imkerei", SectionNew, Item{ID: "A b", Title: title("x"), URL: "/x"}, false},
		{"empty id", "imkerei", SectionNew, Item{Title: title("x"), URL: "/x"}, false},
		{"negative count", "imkerei", SectionTiles, Item{ID: "a", Title: title("x"), URL: "/x", Count: intp(-1)}, false},
		{"negative step", "core.x", SectionWizards, Item{ID: "a", Title: title("x"), URL: "/x", Step: &Progress{Done: -1, Total: 4}}, false},
		{"step beyond total", "core.x", SectionWizards, Item{ID: "a", Title: title("x"), URL: "/x", Step: &Progress{Done: 5, Total: 4}}, false},
		{"step outside wizards", "core.x", SectionToday, Item{ID: "a", Title: title("x"), URL: "/x", Step: &Progress{Done: 1, Total: 4}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			ok := Item{ID: "ok", Title: title("gültig"), URL: "/ok"}
			f.h.Register(&fakeSource{key: tt.key, section: tt.section, items: []Item{ok, tt.item}})
			r := f.desk(t, Prefix)
			want := []string{tt.key + "/ok"}
			if tt.valid {
				want = append(want, tt.key+"/"+tt.item.ID)
			}
			if got := ids(r.Sections[tt.section]); !slices.Equal(got, want) {
				t.Fatalf("entries = %v, want %v", got, want)
			}
			if logs := f.logs.String(); !tt.valid && (!strings.Contains(logs, "source="+tt.key) || !strings.Contains(logs, "reason=")) {
				t.Fatalf("log = %s", logs)
			}
		})
	}
}

func TestDeskKeepsTwentyEntriesPerSource(t *testing.T) {
	f := newFixture(t)
	var items []Item
	for i := range MaxItemsPerSource + 1 {
		items = append(items, item(fmt.Sprintf("n%02d", i)))
	}
	// A duplicate and an invalid entry do not count towards the limit.
	items = slices.Insert(items, 1, item("n00"), Item{ID: "bad", URL: "/x"})
	f.h.Register(&fakeSource{key: "imkerei", section: SectionNew, items: items})
	f.h.Register(&fakeSource{key: "brett", section: SectionNew, items: []Item{item("b")}})
	r := f.desk(t, Prefix)
	got := ids(r.Sections[SectionNew])
	if len(got) != MaxItemsPerSource+1 || slices.Contains(got, "imkerei/n20") || !slices.Contains(got, "imkerei/n19") || !slices.Contains(got, "brett/b") {
		t.Fatalf("entries = %v", got)
	}
	if logs := f.logs.String(); !strings.Contains(logs, "reason=too_many_items") || !strings.Contains(logs, "reason=duplicate_id") {
		t.Fatalf("log = %s", logs)
	}
}

func at(h int) *time.Time { t := time.Date(2026, 10, 25, h, 0, 0, 0, time.UTC); return &t }

func TestDeskSortsSections(t *testing.T) {
	f := newFixture(t)
	timed := func(id string, a *time.Time) Item { i := item(id); i.At = a; return i }
	f.h.Register(&fakeSource{key: "core.wiz-b", section: SectionWizards, items: []Item{item("b1"), item("b2")}})
	f.h.Register(&fakeSource{key: "kalender", section: SectionToday, items: []Item{timed("t14", at(14)), timed("none", nil), timed("t09", at(9))}})
	f.h.Register(&fakeSource{key: "aufgaben", section: SectionToday, items: []Item{timed("t12", at(12))}})
	f.h.Register(&fakeSource{key: "postfach", section: SectionNew, items: []Item{timed("n07", at(7)), timed("n11", at(11)), timed("none", nil)}})
	f.h.Register(&fakeSource{key: "core.wiz-a", section: SectionWizards, items: []Item{item("a1")}})
	r := f.desk(t, Prefix)
	for section, want := range map[Section][]string{
		SectionToday:   {"kalender/t09", "aufgaben/t12", "kalender/t14", "kalender/none"},
		SectionNew:     {"postfach/n11", "postfach/n07", "postfach/none"},
		SectionWizards: {"core.wiz-b/b1", "core.wiz-b/b2", "core.wiz-a/a1"},
	} {
		if got := ids(r.Sections[section]); !slices.Equal(got, want) {
			t.Errorf("%s = %v, want %v", section, got, want)
		}
	}
}

func TestDeskTimeZone(t *testing.T) {
	tests := []struct {
		tz   string
		want string
	}{
		{"Europe/Berlin", "Europe/Berlin"},
		{"America/Argentina/Buenos_Aires", "America/Argentina/Buenos_Aires"},
		{"", "UTC"},
		{"Mars/Olympus", "UTC"},
		{"Local", "UTC"},
		{"../../etc/passwd", "UTC"},
		{"/etc/localtime", "UTC"},
	}
	for _, tt := range tests {
		t.Run(tt.tz, func(t *testing.T) {
			f := newFixture(t)
			src := &fakeSource{key: "kalender", section: SectionToday, items: []Item{{ID: "a", Title: title("x"), URL: "/x", At: at(12)}}, got: make(chan Request, 1)}
			f.h.Register(src)
			r := f.desk(t, Prefix+"?tz="+tt.tz)
			req := <-src.got
			if req.Location.String() != tt.want || req.AccountID != accountA || !req.Now.Equal(*at(8)) {
				t.Fatalf("request = %+v", req)
			}
			if e := r.Sections[SectionToday][0]; !e.At.Equal(*at(12)) {
				t.Fatalf("at = %v", e.At)
			}
		})
	}
	// The time goes out in the zone of the account.
	f := newFixture(t)
	f.h.Register(&fakeSource{key: "kalender", section: SectionToday, items: []Item{{ID: "a", Title: title("x"), URL: "/x", At: at(12)}}})
	if a := f.do(t, "GET", Prefix+"?tz=Europe/Berlin", accountA, ""); !strings.Contains(a.raw, `"at":"2026-10-25T13:00:00+01:00"`) {
		t.Fatalf("body = %s", a.raw)
	}
}

func TestDeskMethodsAndPaths(t *testing.T) {
	f := newFixture(t)
	for _, tt := range []struct {
		method, path string
		status       int
	}{
		{"GET", Prefix, http.StatusOK},
		{"POST", Prefix, http.StatusMethodNotAllowed},
		{"DELETE", TilesPath, http.StatusMethodNotAllowed},
		{"GET", Prefix + "/other", http.StatusNotFound},
	} {
		if a := f.do(t, tt.method, tt.path, accountA, ""); a.status != tt.status || a.header.Get("Cache-Control") != "no-store" {
			t.Errorf("%s %s = %d %v", tt.method, tt.path, a.status, a.header)
		}
	}
}

func TestNewHandlerNeedsIdentifierAndStore(t *testing.T) {
	if _, err := NewHandler(Options{Identifier: headerIdentifier{}}); err == nil {
		t.Fatal("no error without store")
	}
	if _, err := NewHandler(Options{Store: storetest.New(t)}); err == nil {
		t.Fatal("no error without identifier")
	}
}

// desk stays apart from club and roles; sources are wired in cmd/vos-core.
func TestDeskImportsNeitherClubNorRoles(t *testing.T) {
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", nil, parser.ImportsOnly)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		for name, f := range p.Files {
			for _, imp := range f.Imports {
				if path := strings.Trim(imp.Path.Value, `"`); strings.HasSuffix(path, "/internal/club") || strings.HasSuffix(path, "/internal/roles") {
					t.Errorf("%s imports %s", name, path)
				}
			}
		}
	}
}
