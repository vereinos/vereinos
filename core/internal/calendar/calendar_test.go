package calendar

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/desk"
)

// newFeed makes a feed for accountID through the API and returns the path
// of its link.
func (e *env) newFeed(accountID string) string {
	e.t.Helper()
	r := serve(e.t, e.handler(), "POST", FeedPath, accountID, nil)
	u, _ := r.body["url"].(string)
	if r.status != http.StatusOK || !strings.HasPrefix(u, publicURL+ICSPrefix+"/") {
		e.t.Fatalf("POST feed: %d %s", r.status, r.raw)
	}
	return strings.TrimPrefix(u, publicURL)
}

// icsSummaries fetches the feed at path and returns its SUMMARY values.
func icsSummaries(t *testing.T, h http.Handler, path string) []string {
	t.Helper()
	r := serve(t, h, "GET", path, "", nil)
	if r.status != http.StatusOK {
		t.Fatalf("GET %s: %d %s", path, r.status, r.raw)
	}
	out := []string{}
	for _, l := range strings.Split(string(r.raw), "\r\n") {
		if s, ok := strings.CutPrefix(l, "SUMMARY:"); ok {
			out = append(out, s)
		}
	}
	return out
}

// Acceptance 5: three accounts – with the role and the module right, with
// the role but without the right, and a locked one – see exactly what they
// may, in the list and in the feed.
func TestVisibility(t *testing.T) {
	e := newEnv(t)
	imker, blind, locked := e.account(), e.account(), e.account()
	e.rights[imker] = []access.Right{"imkerei.staende.lesen"}
	e.rights[locked] = []access.Right{"imkerei.staende.lesen"}
	e.role("imker", imker, blind, locked)
	e.role("vorstand", blind)
	e.put("rolle", map[string]any{"title": map[string]any{"de": "Rolle"}})
	e.put("alle", map[string]any{"title": map[string]any{"de": "Alle"}, "to": map[string]any{"all": true}})
	e.put("vorstand", map[string]any{"title": map[string]any{"de": "Vorstand"}, "to": map[string]any{"role": "vorstand"}})
	e.put("persoenlich", map[string]any{"title": map[string]any{"de": "Persönlich"}, "to": map[string]any{"subject": subject("imkerei", imker)}})
	// brett has no provides.rights: everybody sees it.
	r := serve(t, e.moduleHandler(), "PUT", EventsPath+"/aushang", "", eventBody(map[string]any{"title": map[string]any{"de": "Aushang"},
		"to": map[string]any{"all": true}, "url": nil, "start": "2026-10-27T18:00:00Z", "end": "2026-10-27T19:00:00Z"}), basic("brett", "secret-brett"))
	if r.status != http.StatusOK {
		t.Fatalf("brett: %d", r.status)
	}
	feeds := map[string]string{imker: e.newFeed(imker), blind: e.newFeed(blind), locked: e.newFeed(locked)}
	e.lock(locked)
	q := "from=2026-10-26&to=2026-11-02"
	want := map[string][]string{
		imker:  {"Alle", "Persönlich", "Rolle", "Aushang"},
		blind:  {"Aushang"},
		locked: nil,
	}
	h := e.handler()
	for acc, titles := range want {
		got := e.titles(acc, q)
		if acc == locked {
			if len(got) != 0 {
				t.Errorf("locked account sees %v", got)
			}
			if r := serve(t, h, "GET", feeds[acc], "", nil); r.status != http.StatusNotFound {
				t.Errorf("feed of the locked account: %d", r.status)
			}
			continue
		}
		slices.Sort(got)
		slices.Sort(titles)
		if !slices.Equal(got, titles) {
			t.Errorf("list of %s = %v, want %v", acc, got, titles)
		}
		ics := icsSummaries(t, h, feeds[acc])
		slices.Sort(ics)
		if !slices.Equal(ics, titles) {
			t.Errorf("feed of %s = %v, want %v", acc, ics, titles)
		}
	}
	// The sources of the filters: the club first, then what the account
	// may see, with the name from provides.calendar or else the module name.
	r = serve(t, h, "GET", Prefix+"?"+q, imker, nil)
	srcs, _ := r.body["sources"].([]any)
	if len(srcs) != 3 {
		t.Fatalf("sources = %v", srcs)
	}
	club, _ := srcs[0].(map[string]any)
	first, _ := srcs[1].(map[string]any)
	second, _ := srcs[2].(map[string]any)
	if club["id"] != CoreSource || club["name"].(map[string]any)["de"] != "Verein" || club["name"].(map[string]any)["en"] != "Club" ||
		first["id"] != "brett" || first["name"].(map[string]any)["de"] != "Aushang" ||
		second["id"] != "imkerei" || second["name"].(map[string]any)["de"] != "Imkertermine" {
		t.Fatalf("sources = %v", srcs)
	}
	r = serve(t, h, "GET", Prefix+"?"+q, blind, nil)
	if srcs, _ := r.body["sources"].([]any); len(srcs) != 2 {
		t.Fatalf("sources of blind = %v", srcs)
	}
	// ?source= filters.
	if got := e.titles(imker, q+"&source=brett"); !slices.Equal(got, []string{"Aushang"}) {
		t.Fatalf("source=brett: %v", got)
	}
	// A removed module: its events are gone from list and feed at once.
	delete(e.modules, "imkerei")
	if got := e.titles(imker, q); !slices.Equal(got, []string{"Aushang"}) {
		t.Fatalf("after removing imkerei: %v", got)
	}
}

// Acceptance 6: an all-day event on 2026-11-01 is on 1 November in
// Europe/Berlin and DTSTART;VALUE=DATE:20261101 in the feed; 23:30 UTC is
// the next day in Berlin, also on the desk.
func TestTimeZones(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	e.put("ganztags", map[string]any{"title": map[string]any{"de": "Ganztags"}, "to": map[string]any{"all": true}, "allDay": true,
		"start": nil, "end": nil, "startDate": "2026-11-01", "endDate": "2026-11-02"})
	e.put("spaet", map[string]any{"title": map[string]any{"de": "Spät"}, "to": map[string]any{"all": true}, "url": nil,
		"start": "2026-10-25T23:30:00Z", "end": "2026-10-26T00:30:00Z"})
	for _, tc := range []struct{ q, want string }{
		{"from=2026-11-01&to=2026-11-02&tz=Europe/Berlin", "Ganztags"},
		{"from=2026-10-31&to=2026-11-01&tz=Europe/Berlin", ""},
		{"from=2026-11-02&to=2026-11-03&tz=Europe/Berlin", ""},
		// Missing or unknown tz: Europe/Berlin.
		{"from=2026-10-26&to=2026-10-27", "Spät"},
		{"from=2026-10-26&to=2026-10-27&tz=Mars/Olympus", "Spät"},
		{"from=2026-10-25&to=2026-10-26&tz=Europe/Berlin", ""},
		{"from=2026-10-25&to=2026-10-26&tz=UTC", "Spät"},
	} {
		if got := strings.Join(e.titles(acc, tc.q), ","); got != tc.want {
			t.Errorf("%s: %q, want %q", tc.q, got, tc.want)
		}
	}
	r := serve(t, e.handler(), "GET", Prefix+"?from=2026-11-01&to=2026-11-02&tz=../../etc/passwd", acc, nil)
	if r.body["tz"] != "Europe/Berlin" {
		t.Fatalf("tz = %v", r.body["tz"])
	}
	ev, _ := r.body["events"].([]any)
	first, _ := ev[0].(map[string]any)
	if first["allDay"] != true || first["startDate"] != "2026-11-01" || first["endDate"] != "2026-11-02" || first["start"] != nil {
		t.Fatalf("all-day event = %v", first)
	}

	feed := e.newFeed(acc)
	body := string(serve(t, e.handler(), "GET", feed, "", nil).raw)
	for _, l := range []string{"DTSTART;VALUE=DATE:20261101\r\n", "DTEND;VALUE=DATE:20261102\r\n", "DTSTART:20261025T233000Z\r\n", "DTEND:20261026T003000Z\r\n"} {
		if !strings.Contains(body, l) {
			t.Errorf("feed without %q:\n%s", l, body)
		}
	}

	berlin, _ := time.LoadLocation("Europe/Berlin")
	src := e.s.DeskSource()
	if src.Key() != "core.calendar" || src.Section() != desk.SectionToday {
		t.Fatalf("desk source %s %s", src.Key(), src.Section())
	}
	for _, tc := range []struct {
		now  time.Time
		loc  *time.Location
		want []string
	}{
		{time.Date(2026, 10, 26, 7, 0, 0, 0, berlin), berlin, []string{"Spät"}},
		{time.Date(2026, 10, 25, 20, 0, 0, 0, berlin), berlin, nil},
		{time.Date(2026, 10, 25, 20, 0, 0, 0, time.UTC), time.UTC, []string{"Spät"}},
		{time.Date(2026, 11, 1, 9, 0, 0, 0, berlin), berlin, []string{"Ganztags"}},
	} {
		items, err := src.Items(context.Background(), desk.Request{AccountID: acc, Now: tc.now, Location: tc.loc})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range items {
			got = append(got, it.Title.ByLang["de"])
			switch it.Title.ByLang["de"] {
			case "Spät":
				if it.At == nil || !it.At.Equal(time.Date(2026, 10, 25, 23, 30, 0, 0, time.UTC)) || it.URL != PagePath+"?datum="+tc.now.In(tc.loc).Format("2006-01-02") {
					t.Errorf("timed desk item = %+v", it)
				}
			case "Ganztags":
				if it.At != nil || it.URL != moduleURL+"termine/3" {
					t.Errorf("all-day desk item = %+v", it)
				}
			}
		}
		if !slices.Equal(got, tc.want) {
			t.Errorf("desk at %v: %v, want %v", tc.now, got, tc.want)
		}
	}
}

// Acceptance 7: the feed is valid RFC 5545 – CRLF, folded at 75 octets,
// escaped – and holds no names, e-mail addresses, account or member IDs.
func TestICSFormat(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	long := strings.Repeat("Bienenstöcke ", 12)
	e.put("format", map[string]any{"to": map[string]any{"subject": subject("imkerei", acc)},
		"title": map[string]any{"de": "Treffen; Imker, Gäste \\ alle", "en": "Meeting"},
		"text":  map[string]any{"de": long}, "location": "Weg 1, Hof", "url": "/kalender"})
	feed := e.newFeed(acc)
	r := serve(t, e.handler(), "GET", feed, "", nil)
	if r.header.Get("Content-Type") != "text/calendar; charset=utf-8" || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("headers %v", r.header)
	}
	body := string(r.raw)
	if !strings.HasPrefix(body, "BEGIN:VCALENDAR\r\nVERSION:2.0\r\nPRODID:") || !strings.HasSuffix(body, "END:VCALENDAR\r\n") {
		t.Fatalf("calendar frame:\n%s", body)
	}
	if strings.Contains(strings.ReplaceAll(body, "\r\n", ""), "\n") {
		t.Fatal("bare LF in the feed")
	}
	var unfolded []string
	for _, l := range strings.Split(strings.TrimSuffix(body, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("line of %d octets: %q", len(l), l)
		}
		if strings.HasPrefix(l, " ") {
			unfolded[len(unfolded)-1] += l[1:]
			continue
		}
		unfolded = append(unfolded, l)
	}
	var id string
	if err := e.st.DB().QueryRow(`SELECT id FROM calendar_events`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`SUMMARY:Treffen\; Imker\, Gäste \\ alle`,
		"DESCRIPTION:" + long,
		`LOCATION:Weg 1\, Hof`,
		"URL:" + publicURL + "/kalender",
		"UID:" + id + "@verein.example",
		"DTSTAMP:20261025T080000Z",
	} {
		if !slices.Contains(unfolded, want) {
			t.Errorf("no line %q in %q", want, unfolded)
		}
	}
	// Folding never splits a UTF-8 sequence.
	for _, l := range strings.Split(body, "\r\n") {
		if !utf8.ValidString(strings.TrimPrefix(l, " ")) {
			t.Errorf("broken UTF-8 in %q", l)
		}
	}
	for _, secret := range []string{acc, "Erika", "Mustermann", "@" + "example.org", subject("imkerei", acc)} {
		if strings.Contains(body, secret) {
			t.Errorf("feed contains %q", secret)
		}
	}
	// ?lang=en, else German.
	if got := icsSummaries(t, e.handler(), feed+"?lang=en"); !slices.Equal(got, []string{"Meeting"}) {
		t.Fatalf("lang=en: %v", got)
	}
	if got := icsSummaries(t, e.handler(), feed+"?lang=fr"); !strings.HasPrefix(got[0], "Treffen") {
		t.Fatalf("lang=fr: %v", got)
	}
}

func TestEscapeAndFold(t *testing.T) {
	for in, want := range map[string]string{
		"a,b;c\\d":   `a\,b\;c\\d`,
		"x\ny\r\nz":  `x\ny\nz`,
		"plain text": "plain text",
	} {
		if got := escapeText(in); got != want {
			t.Errorf("escapeText(%q) = %q, want %q", in, got, want)
		}
	}
	var b strings.Builder
	w := icsWriter{w: &b}
	w.line("DESCRIPTION:" + strings.Repeat("ä", 80))
	lines := strings.Split(strings.TrimSuffix(b.String(), "\r\n"), "\r\n")
	if len(lines) != 3 || len(lines[0]) > 75 || !strings.HasPrefix(lines[1], " ") || len(lines[1]) > 75 {
		t.Fatalf("folded = %q", lines)
	}
	if got := lines[0] + strings.TrimPrefix(lines[1], " ") + strings.TrimPrefix(lines[2], " "); got != "DESCRIPTION:"+strings.Repeat("ä", 80) {
		t.Fatalf("unfolded = %q", got)
	}
}

// Acceptance 8: POST gives the link once, GET only the state; the old token
// is dead after a new one and after DELETE; the database holds the hash.
func TestFeedLifecycle(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	h := e.handler()
	if r := serve(t, h, "GET", FeedPath, acc, nil); r.status != 200 || r.body["active"] != false || r.body["createdAt"] != nil || r.body["url"] != nil {
		t.Fatalf("GET before: %d %s", r.status, r.raw)
	}
	first := e.newFeed(acc)
	r := serve(t, h, "GET", FeedPath, acc, nil)
	if r.body["active"] != true || r.body["createdAt"] != "2026-10-25T08:00:00Z" || r.body["url"] != nil || strings.Contains(string(r.raw), ICSPrefix) {
		t.Fatalf("GET after: %s", r.raw)
	}
	token := strings.TrimPrefix(first, ICSPrefix+"/")
	if len(token) != 43 {
		t.Fatalf("token %q", token)
	}
	hash := sha256.Sum256([]byte(token))
	if n := e.count(`SELECT count(*) FROM calendar_feeds WHERE token_hash = ? AND account_id = ?`, hash[:], acc); n != 1 {
		t.Fatal("hash not stored")
	}
	if n := e.count(`SELECT count(*) FROM calendar_feeds WHERE instr(token_hash, ?) > 0`, token); n != 0 {
		t.Fatal("token stored in the clear")
	}
	if r := serve(t, h, "GET", first, "", nil); r.status != 200 {
		t.Fatalf("first link: %d", r.status)
	}
	second := e.newFeed(acc)
	if r := serve(t, h, "GET", first, "", nil); r.status != http.StatusNotFound {
		t.Fatalf("old link after a new one: %d", r.status)
	}
	if r := serve(t, h, "GET", second, "", nil); r.status != 200 {
		t.Fatalf("new link: %d", r.status)
	}
	if r := serve(t, h, "DELETE", FeedPath, acc, nil); r.status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", r.status)
	}
	unknown := serve(t, h, "GET", second, "", nil)
	garbage := serve(t, h, "GET", ICSPrefix+"/kurz", "", nil)
	if unknown.status != http.StatusNotFound || string(unknown.raw) != string(garbage.raw) || garbage.status != http.StatusNotFound {
		t.Fatalf("after DELETE: %d %s / %d %s", unknown.status, unknown.raw, garbage.status, garbage.raw)
	}
	if r := serve(t, h, "GET", FeedPath, acc, nil); r.body["active"] != false {
		t.Fatalf("GET after DELETE: %s", r.raw)
	}
	// Without a session: 401.
	for _, m := range []string{"GET", "POST", "DELETE"} {
		if r := serve(t, h, m, FeedPath, "", nil); r.status != http.StatusUnauthorized {
			t.Errorf("%s without session: %d", m, r.status)
		}
	}
	if r := serve(t, h, "GET", Prefix, "", nil); r.status != http.StatusUnauthorized {
		t.Errorf("list without session: %d", r.status)
	}
}

// Acceptance 9: locking makes the feed 404; deleting the account takes its
// feed and its events (cascade).
func TestAccountLockAndDelete(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.account()
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	e.put("p", map[string]any{"to": map[string]any{"subject": subject("imkerei", acc)}})
	e.put("a", map[string]any{"to": map[string]any{"all": true}})
	feed := e.newFeed(acc)
	e.lock(acc)
	if r := serve(t, e.handler(), "GET", feed, "", nil); r.status != http.StatusNotFound {
		t.Fatalf("feed of a locked account: %d", r.status)
	}
	e.exec(`DELETE FROM accounts WHERE id = ?`, acc)
	if e.count(`SELECT count(*) FROM calendar_feeds`) != 0 || e.events() != 1 {
		t.Fatalf("after deleting: %d feeds, %d events", e.count(`SELECT count(*) FROM calendar_feeds`), e.events())
	}
}

// Acceptance 10: the seventh fetch with one token within a minute is 429
// with Retry-After; the limit per address holds 60 per minute.
func TestFeedRateLimit(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	feed := e.newFeed(acc)
	h := e.handler()
	for i := range 6 {
		if r := serve(t, h, "GET", feed, "", nil); r.status != 200 {
			t.Fatalf("fetch %d: %d", i+1, r.status)
		}
	}
	r := serve(t, h, "GET", feed, "", nil)
	if r.status != http.StatusTooManyRequests || r.header.Get("Retry-After") != "10" {
		t.Fatalf("seventh: %d, Retry-After %q", r.status, r.header.Get("Retry-After"))
	}
	e.now = e.now.Add(10 * time.Second)
	if r := serve(t, h, "GET", feed, "", nil); r.status != 200 {
		t.Fatalf("after 10 s: %d", r.status)
	}
	// Guessing many tokens from one address: 60, then 429.
	h = e.handler()
	codes := map[int]int{}
	for i := range 61 {
		codes[serve(t, h, "GET", ICSPrefix+"/"+strings.Repeat(string(rune('a'+i%26)), 40)+string(rune('A'+i/26))+"xy", "", nil).status]++
	}
	if codes[404] != 60 || codes[429] != 1 {
		t.Fatalf("codes = %v", codes)
	}
}

// Unknown tokens get no bucket of their own: 10 000 random tokens, sent
// from 167 addresses within their limit of 60 per minute (the clock
// stands still, so no bucket empties), cannot fill the token limiter; a
// real feed still answers.
func TestUnknownTokensDoNotFillLimiter(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	feed := e.newFeed(acc)
	h := e.handler()
	for i := range maxLimiterKeys {
		token := fmt.Sprintf("%043d", i)
		r := serve(t, h, "GET", ICSPrefix+"/"+token, "", nil, func(r *http.Request) {
			r.RemoteAddr = fmt.Sprintf("10.0.%d.%d:1234", i/addrRatePerMin/256, i/addrRatePerMin%256)
		})
		if r.status != http.StatusNotFound {
			t.Fatalf("unknown token %d: %d", i, r.status)
		}
	}
	if r := serve(t, h, "GET", feed, "", nil); r.status != http.StatusOK {
		t.Fatalf("real feed after %d unknown tokens: %d", maxLimiterKeys, r.status)
	}
}

// Making a link needs a freshly confirmed session; reading the state and
// ending the subscription do not.
func TestNewFeedNeedsFreshSession(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	h := e.handler()
	stale := func(r *http.Request) { r.Header.Set("X-Test-Stale", "1") }
	r := serve(t, h, "POST", FeedPath, acc, nil, stale)
	if r.status != http.StatusForbidden || r.body["error"] != "reauth_required" || r.body["url"] != nil {
		t.Fatalf("POST with a stale session: %d %s", r.status, r.raw)
	}
	if n := e.count(`SELECT count(*) FROM calendar_feeds`); n != 0 {
		t.Fatalf("%d feeds after a refused POST", n)
	}
	e.newFeed(acc)
	if r := serve(t, h, "GET", FeedPath, acc, nil, stale); r.status != http.StatusOK || r.body["active"] != true {
		t.Fatalf("GET with a stale session: %d %s", r.status, r.raw)
	}
	if r := serve(t, h, "DELETE", FeedPath, acc, nil, stale); r.status != http.StatusNoContent {
		t.Fatalf("DELETE with a stale session: %d", r.status)
	}
}

// Acceptance 11: no log line holds a token, title, text, subject or
// account ID.
func TestLogsHoldNoContent(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	h := e.moduleHandler()
	sub := subject("imkerei", acc)
	e.put("geheim", map[string]any{"to": map[string]any{"subject": sub}, "title": map[string]any{"de": "Geheimtitel"}, "text": map[string]any{"de": "Geheimtext"}})
	serve(t, h, "PUT", EventsPath+"/x", "", eventBody(map[string]any{"title": map[string]any{"de": strings.Repeat("Geheimtitel", 20)}}), imkerAuth)
	serve(t, h, "PUT", EventsPath+"/x", "", eventBody(nil), basic("Geheimclient", "x"))
	serve(t, h, "DELETE", EventsPath+"/geheim", "", nil, imkerAuth)
	feed := e.newFeed(acc)
	for range 8 {
		serve(t, e.handler(), "GET", feed, "", nil)
	}
	e.now = e.now.AddDate(1, 0, 0)
	if _, err := e.s.Purge(context.Background()); err != nil {
		t.Fatal(err)
	}
	logs := e.logs.String()
	if logs == "" {
		t.Fatal("no logs at all")
	}
	for _, secret := range []string{strings.TrimPrefix(feed, ICSPrefix+"/"), "Geheimtitel", "Geheimtext", sub, acc, "Geheimclient", "Erika"} {
		if strings.Contains(logs, secret) {
			t.Errorf("logs contain %q:\n%s", secret, logs)
		}
	}
}

// Withdraw keeps to the limit like Put: at the limit a new key is refused,
// an existing one is deleted; below it an unknown key changes nothing.
func TestWithdraw(t *testing.T) {
	for _, tc := range []struct {
		name string
		fill int
		key  string
		err  error
		rows int
	}{
		{"at the limit, key missing", MaxPerSource, "neu", ErrTooMany, MaxPerSource},
		{"at the limit, key present", MaxPerSource, "k7", nil, MaxPerSource - 1},
		{"below the limit, key missing", 3, "neu", nil, 3},
		{"below the limit, key present", 3, "k2", nil, 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			e.fill(tc.fill)
			if err := e.s.Withdraw(context.Background(), "imkerei", tc.key); !errors.Is(err, tc.err) || (tc.err == nil && err != nil) {
				t.Fatalf("err = %v, want %v", err, tc.err)
			}
			if n := e.events(); n != tc.rows {
				t.Fatalf("events = %d, want %d", n, tc.rows)
			}
			if n := e.count(`SELECT count(*) FROM calendar_events WHERE key = ?`, tc.key); n != 0 {
				t.Fatalf("event %s still there", tc.key)
			}
			if tc.err != nil && !strings.Contains(e.logs.String(), "source=imkerei reason=too_many") {
				t.Fatalf("no too_many log line:\n%s", e.logs)
			}
		})
	}
}

// Acceptance 12: the purge deletes events that ended more than 90 days ago
// and those of modules that are no longer registered.
func TestPurge(t *testing.T) {
	e := newEnv(t)
	e.now = time.Date(2026, 6, 1, 8, 0, 0, 0, time.UTC)
	e.put("alt", map[string]any{"start": "2026-07-26T10:00:00Z", "end": "2026-07-27T08:00:00Z"})
	e.put("knapp", map[string]any{"start": "2026-07-26T10:00:00Z", "end": "2026-07-28T08:00:00Z"})
	e.put("tag-alt", map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-07-25", "endDate": "2026-07-26"})
	e.put("tag-knapp", map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-07-26", "endDate": "2026-07-28"})
	r := serve(t, e.moduleHandler(), "PUT", EventsPath+"/weg", "", eventBody(map[string]any{"url": nil}), basic("brett", "secret-brett"))
	if r.status != 200 {
		t.Fatal(r.status)
	}
	delete(e.modules, "brett")
	// 2026-10-26T08:00Z minus 90 days is 2026-07-28T08:00Z: "alt" ended 91
	// days before, "knapp" exactly at the limit.
	e.now = time.Date(2026, 10, 26, 8, 0, 0, 0, time.UTC)
	n, err := e.s.Purge(context.Background())
	if err != nil || n != 3 {
		t.Fatalf("Purge = %d, %v; want 3", n, err)
	}
	rows, err := e.st.DB().Query(`SELECT key FROM calendar_events ORDER BY key`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			t.Fatal(err)
		}
		keys = append(keys, k)
	}
	if !slices.Equal(keys, []string{"knapp", "tag-knapp"}) {
		t.Fatalf("left: %v", keys)
	}
}

func TestListParameters(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	h := e.handler()
	for _, tc := range []struct{ q, field string }{
		{"from=gestern", "from"},
		{"from=2026-10-26&to=2026-10-26", "to"},
		{"from=2026-10-26&to=2026-10-25", "to"},
		{"from=2026-01-01&to=2026-04-04", "to"},
		{"to=morgen", "to"},
		{"source=Imkerei!", "source"},
	} {
		r := serve(t, h, "GET", Prefix+"?"+tc.q, acc, nil)
		fields, _ := r.body["fields"].(map[string]any)
		if r.status != 400 || fields[tc.field] == nil {
			t.Errorf("%s: %d %s", tc.q, r.status, r.raw)
		}
	}
	if r := serve(t, h, "GET", Prefix+"?from=2026-01-01&to=2026-04-03", acc, nil); r.status != 200 {
		t.Errorf("92 days: %d %s", r.status, r.raw)
	}
	// Without from and to: this week from today.
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	e.put("bald", map[string]any{"title": map[string]any{"de": "Bald"}, "to": map[string]any{"all": true}})
	if got := e.titles(acc, ""); !slices.Equal(got, []string{"Bald"}) {
		t.Fatalf("default window: %v", got)
	}
	if r := serve(t, h, "PUT", Prefix, acc, nil); r.status != http.StatusMethodNotAllowed {
		t.Fatalf("PUT list: %d", r.status)
	}
}

// The order: by start, an all-day event before timed ones of its day, at
// most MaxEvents with "more".
func TestListOrderAndLimit(t *testing.T) {
	e := newEnv(t)
	acc := e.account()
	e.rights[acc] = []access.Right{"imkerei.staende.lesen"}
	all := map[string]any{"all": true}
	e.put("b", map[string]any{"title": map[string]any{"de": "Abend"}, "to": all, "start": "2026-10-27T18:00:00Z", "end": "2026-10-27T19:00:00Z"})
	e.put("a", map[string]any{"title": map[string]any{"de": "Morgen"}, "to": all, "start": "2026-10-27T06:00:00Z", "end": "2026-10-27T07:00:00Z"})
	e.put("c", map[string]any{"title": map[string]any{"de": "Ganztags"}, "to": all, "allDay": true, "start": nil, "end": nil, "startDate": "2026-10-27", "endDate": "2026-10-28"})
	e.put("d", map[string]any{"title": map[string]any{"de": "Vortag"}, "to": all, "start": "2026-10-26T22:00:00Z", "end": "2026-10-26T23:00:00Z"})
	if got := e.titles(acc, "from=2026-10-26&to=2026-10-29&tz=Europe/Berlin"); !slices.Equal(got, []string{"Vortag", "Ganztags", "Morgen", "Abend"}) {
		t.Fatalf("order: %v", got)
	}
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 1001)
		INSERT INTO calendar_events (id, source, key, title, location, url, all_day, start_date, end_date, audience, updated_at)
		SELECT printf('00000000-0000-4000-8000-%012d', i), 'imkerei', 'k' || i, '{"de":"x"}', '', '', 1, '2026-11-10', '2026-11-11', 'all', '2026-10-25T08:00:00Z' FROM n`)
	r := serve(t, e.handler(), "GET", Prefix+"?from=2026-11-10&to=2026-11-11", acc, nil)
	if ev, _ := r.body["events"].([]any); len(ev) != MaxEvents || r.body["more"] != true {
		t.Fatalf("limit: %d events, more %v", len(ev), r.body["more"])
	}
}
