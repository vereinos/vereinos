package api

import (
	"fmt"
	"log/slog"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

type searchPage struct {
	Hits       []store.Hit `json:"hits"`
	NextBefore *int64      `json:"next_before"`
}

func searchPath(q string, params ...string) string {
	v := url.Values{"q": {q}}
	for i := 0; i+1 < len(params); i += 2 {
		v.Set(params[i], params[i+1])
	}
	return "/api/v1/search?" + v.Encode()
}

func TestSearch(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("ada", "bob", "cem")
	g := e.group("ada", "bob")
	var want []int64
	for i := range 60 {
		m := e.post("ada", g.ID, fmt.Sprintf("Arbeitseinsatz Nummer %d", i))
		want = append([]int64{m.ID}, want...)
	}
	e.post("bob", g.ID, "Kuchen bringt Max")

	for _, tc := range []struct {
		name, subject, path string
		status              int
		code                string
	}{
		{"no session", "", searchPath("arbeit"), 401, "not_signed_in"},
		{"no q", "ada", "/api/v1/search", 400, "bad_query"},
		{"one character", "ada", searchPath("a"), 400, "bad_query"},
		{"201 characters", "ada", searchPath(strings.Repeat("a", 201)), 400, "bad_query"},
		{"no word", "ada", searchPath("?!"), 400, "bad_query"},
		{"limit 0", "ada", searchPath("arbeit", "limit", "0"), 400, "invalid_query"},
		{"limit no number", "ada", searchPath("arbeit", "limit", "x"), 400, "invalid_query"},
		{"before 0", "ada", searchPath("arbeit", "before", "0"), 400, "invalid_query"},
	} {
		r := e.call(tc.subject, "GET", tc.path, nil)
		if r.status != tc.status || r.errCode() != tc.code {
			t.Errorf("%s: %d %s", tc.name, r.status, r.body)
		}
	}

	// 200 characters are allowed.
	if r := e.call("ada", "GET", searchPath("arbeit"+strings.Repeat(" ", 194)), nil); r.status != 200 {
		t.Fatalf("200 characters: %d %s", r.status, r.body)
	}

	// Default page, then limit above the maximum is cut to 50.
	var p searchPage
	r := e.call("bob", "GET", searchPath("arbeit"), nil)
	r.decode(t, &p)
	if r.status != 200 || len(p.Hits) != DefaultSearchPage || p.NextBefore == nil || *p.NextBefore != p.Hits[len(p.Hits)-1].MessageID {
		t.Fatalf("default page: %d %s", r.status, r.body)
	}
	if h := p.Hits[0]; h.MessageID != want[0] || h.ConversationID != g.ID || h.Author == nil || *h.Author != "ada" ||
		h.Snippet != store.MarkStart+"Arbeitseinsatz"+store.MarkEnd+" Nummer 59" {
		t.Fatalf("hit %+v", h)
	}
	if !strings.Contains(string(r.body), `"author_subject":"ada"`) || !strings.Contains(string(r.body), `"message_id":`) {
		t.Fatalf("fields %s", r.body)
	}
	p = searchPage{}
	e.call("bob", "GET", searchPath("arbeit", "limit", "500"), nil).decode(t, &p)
	if len(p.Hits) != MaxSearchPage || p.NextBefore == nil {
		t.Fatalf("limit 500: %d hits", len(p.Hits))
	}

	// Pages through next_before: no overlap, nothing missing, null at the end.
	var got []int64
	path := searchPath("arbeit", "limit", "25")
	for range 5 {
		p = searchPage{}
		e.call("bob", "GET", path, nil).decode(t, &p)
		for _, h := range p.Hits {
			got = append(got, h.MessageID)
		}
		if p.NextBefore == nil {
			break
		}
		path = searchPath("arbeit", "limit", "25", "before", fmt.Sprint(*p.NextBefore))
	}
	if !slices.Equal(got, want) || p.NextBefore != nil {
		t.Fatalf("pages %v, next %v; want %v", got, p.NextBefore, want)
	}
	// Exactly a full last page: next_before is null all the same.
	p = searchPage{}
	e.call("bob", "GET", searchPath("arbeit", "limit", "20", "before", fmt.Sprint(want[39])), nil).decode(t, &p)
	if len(p.Hits) != 20 || p.NextBefore != nil {
		t.Fatalf("full last page: %d hits, next %v", len(p.Hits), p.NextBefore)
	}

	// Someone outside the conversation finds nothing: an empty list, not null.
	r = e.call("cem", "GET", searchPath("arbeit"), nil)
	if r.status != 200 || string(r.body) != `{"hits":[],"next_before":null}`+"\n" {
		t.Fatalf("outsider: %d %s", r.status, r.body)
	}
}

// TestSearchTimeout: a query over its time answers 503 search_timeout.
func TestSearchTimeout(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("ada")
	g := e.group("ada")
	e.post("ada", g.ID, "Arbeitseinsatz")
	opts := e.opts
	opts.SearchTimeout = time.Nanosecond
	e.restart(opts)
	if r := e.call("ada", "GET", searchPath("arbeit"), nil); r.status != 503 || r.errCode() != "search_timeout" {
		t.Fatalf("%d %s", r.status, r.body)
	}
}

// TestSearchNotLogged: the search text shows up in no log line, whatever
// the answer.
func TestSearchNotLogged(t *testing.T) {
	buf := &lockedBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	e := newEnv(t, events.Options{})
	e.account("ada")
	g := e.group("ada")
	e.post("ada", g.ID, "Wo liegt der Hallenschlüssel?")
	const secret = "hallenschl"
	for _, path := range []string{
		searchPath(secret),
		searchPath(secret + strings.Repeat("x", 200)),
		searchPath(secret, "limit", "nein"),
	} {
		e.call("ada", "GET", path, nil)
	}
	opts := e.opts
	short := opts
	short.SearchTimeout = time.Nanosecond
	e.restart(short)
	e.call("ada", "GET", searchPath(secret), nil)
	e.restart(opts)
	// A failing database: the error of the driver is not logged either.
	_ = e.st.Close()
	if r := e.call("ada", "GET", searchPath(secret), nil); r.status != 500 {
		t.Fatalf("closed store: %d %s", r.status, r.body)
	}
	out := buf.String()
	if !strings.Contains(out, "search failed") {
		t.Fatalf("log %s", out)
	}
	if strings.Contains(strings.ToLower(out), secret) {
		t.Fatalf("log holds the search text: %s", out)
	}
}
