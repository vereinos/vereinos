package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/calendar"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/oidc"
)

// manyCalls lifts the limit of calls per account for tests that call
// often.
func (e *env) manyCalls() {
	e.s.calls = newLimiter(e.s.now, limit{perMin: 6000, burst: 1000}, limit{perMin: 6000, burst: 1000})
}

// today is midnight of the current day in the zone of the club.
func (e *env) today() time.Time {
	now := e.clock.now().In(berlin)
	return time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, berlin)
}

// request returns tools and personal_tools of the consent request id of
// account; they are those of the moment.
func (e *env) request(account, id string) (tools, personal []string) {
	e.t.Helper()
	rec := e.do("GET", RequestsPrefix+"/"+id, account, "")
	var req struct {
		Tools         []string `json:"tools"`
		PersonalTools []string `json:"personal_tools"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &req) != nil || req.PersonalTools == nil {
		e.t.Fatalf("request: %d %s", rec.Code, rec.Body)
	}
	return req.Tools, req.PersonalTools
}

// The core tools come in the order of the catalog on the consent page;
// my_events and my_unread need no right beside core.mcp.use, and each
// exists only with its service.
func TestCoreTools(t *testing.T) {
	e := newEnv(t)
	e.rights.set(accB, access.MCPUse)
	idA, idB := e.requestID(accA), e.requestID(accB)
	tools, personal := e.request(accB, idB)
	if want := []string{"club_info", "whoami", "my_events", "my_unread"}; !slices.Equal(tools, want) || !slices.Equal(personal, []string{"my_events"}) {
		t.Fatalf("request without members.read: %v, personal %v", tools, personal)
	}
	trB := e.connect(accB)
	if got := names(e.list(trB.AccessToken)); !slices.Equal(got, sorted("club_info", "whoami", "my_events", "my_unread")) {
		t.Fatalf("tools/list without members.read: %v", got)
	}
	tools, _ = e.request(accA, idA)
	if want := []string{"club_info", "whoami", "member_statistics", "my_events", "my_unread"}; !slices.Equal(tools, want) {
		t.Fatalf("request with members.read: %v", tools)
	}
	trA := e.connect(accA)
	for _, tl := range e.list(trA.AccessToken) {
		a := tl.Annotations
		if !a.ReadOnlyHint || !a.IdempotentHint || a.OpenWorldHint == nil || *a.OpenWorldHint || a.Destructive != nil {
			t.Errorf("%s: annotations %+v", tl.Name, a)
		}
	}

	e.s.opts.Calendar, e.s.opts.Unread = nil, nil
	tools, personal = e.request(accA, idA)
	if want := []string{"club_info", "whoami", "member_statistics"}; !slices.Equal(tools, want) || len(personal) != 0 {
		t.Fatalf("request without calendar and unread: %v, personal %v", tools, personal)
	}
	if got := names(e.list(trA.AccessToken)); slices.Contains(got, "my_events") || slices.Contains(got, "my_unread") {
		t.Fatalf("tools/list without calendar and unread: %v", got)
	}
	before := len(e.entries())
	if _, body := e.call(trA.AccessToken, "my_events", `{}`); !strings.Contains(body, "unknown tool") {
		t.Fatalf("my_events without calendar: %s", body)
	}
	if len(e.entries()) != before {
		t.Fatal("a call of a missing tool was recorded")
	}
}

// brett is a module every account sees, imkerei one that needs a right.
func calendarClients(context.Context) ([]oidc.Client, error) {
	m := func(id string, rights ...string) *manifest.Manifest {
		return &manifest.Manifest{ID: id, Version: "2026.11.0", Name: map[string]string{"de": "Modul " + id, "en": "Module " + id},
			Image: "ghcr.io/vereinos/vereinos-" + id, Permissions: []string{manifest.CalendarWrite},
			Provides:  manifest.Provides{Rights: rights, Calendar: &manifest.CalendarSource{Name: map[string]string{"de": "Termine " + id, "en": "Dates " + id}}},
			Resources: manifest.Resources{MemoryMB: 64, CPU: 0.5}}
	}
	return []oidc.Client{{ID: "brett", Manifest: m("brett")}, {ID: "imkerei", Manifest: m("imkerei", "imkerei.lesen")}}, nil
}

// my_events lists exactly what the calendar shows the account for the
// same days, without text, link, ID or audience.
func TestMyEventsLikeCalendar(t *testing.T) {
	e := newEnv(t)
	cal, err := calendar.New(calendar.Options{Store: e.s.st, Rights: e.rights, Clients: calendarClients, PublicURL: publicURL, Now: e.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	e.s.opts.Calendar = cal
	db := e.s.st.DB()
	for _, q := range []string{
		`INSERT INTO roles (id, name, created_at, updated_at) VALUES ('vorstand', 'Vorstand', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z'),
			('kasse', 'Kasse', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z')`,
		`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES ('` + accA + `', 'vorstand', '2026-01-01T00:00:00Z'),
			('` + accB + `', 'kasse', '2026-01-01T00:00:00Z')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	today := e.today()
	at := func(day, hour int) time.Time { return today.AddDate(0, 0, day).Add(time.Duration(hour) * time.Hour) }
	date := func(day int) string { return today.AddDate(0, 0, day).Format(time.DateOnly) }
	ctx := context.Background()
	for _, in := range []calendar.Input{
		{Source: "brett", Key: "own", To: calendar.Recipient{AccountID: accA}, Start: at(1, 10), End: at(1, 11)},
		{Source: "brett", Key: "role", To: calendar.Recipient{Role: "vorstand"}, Start: at(2, 18), End: at(2, 20), Location: "Vereinsheim, Lindenweg 3"},
		{Source: "brett", Key: "foreign-role", To: calendar.Recipient{Role: "kasse"}, Start: at(3, 9), End: at(3, 10)},
		{Source: "brett", Key: "other", To: calendar.Recipient{AccountID: accB}, Start: at(4, 9), End: at(4, 10)},
		{Source: "brett", Key: "all", To: calendar.Recipient{All: true}, AllDay: true, StartDate: date(5), EndDate: date(7)},
		{Source: "imkerei", Key: "hidden", To: calendar.Recipient{All: true}, Start: at(6, 9), End: at(6, 10)},
		{Source: "brett", Key: "later", To: calendar.Recipient{All: true}, Start: at(20, 9), End: at(20, 10)},
	} {
		in.Title = map[string]string{"de": "Termin " + in.Key, "en": "Event " + in.Key}
		in.Text = map[string]string{"de": "Geheimtext"}
		in.URL = "/kalender"
		if err := cal.Put(ctx, in); err != nil {
			t.Fatalf("put %s: %v", in.Key, err)
		}
	}
	tr := e.connect(accA)
	res, body := e.call(tr.AccessToken, "my_events", `{}`)
	if res.Result.IsError || strings.Contains(body, "Geheimtext") || strings.Contains(body, "/kalender") {
		t.Fatalf("my_events: %s", body)
	}
	var out map[string]json.RawMessage
	if err := json.Unmarshal(res.Result.StructuredContent, &out); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(func(yield func(string) bool) {
		for k := range out {
			if !yield(k) {
				return
			}
		}
	}); !slices.Equal(keys, []string{"events", "from", "time_zone", "to", "truncated"}) {
		t.Fatalf("keys %v", keys)
	}
	var got MyEvents
	if err := json.Unmarshal(res.Result.StructuredContent, &got); err != nil {
		t.Fatal(err)
	}
	if got.TimeZone != calendar.DefaultZone || got.From != date(0) || got.To != date(14) || got.Truncated {
		t.Fatalf("window %+v", got)
	}
	var events []map[string]any
	if err := json.Unmarshal(out["events"], &events); err != nil {
		t.Fatal(err)
	}
	allowed := []string{"all_day", "end", "location", "module", "module_name", "start", "title"}
	var titles []string
	for i, ev := range events {
		for k := range ev {
			if !slices.Contains(allowed, k) {
				t.Errorf("event with key %q: %v", k, ev)
			}
		}
		g := got.Events[i]
		titles = append(titles, g.Title["de"])
		if g.Module != "brett" || g.ModuleName["de"] != "Termine brett" || g.Title["en"] == "" {
			t.Errorf("event %+v", g)
		}
		if g.AllDay {
			if g.Start != date(5) || g.End != date(7) {
				t.Errorf("all-day event %+v", g)
			}
			continue
		}
		start, err1 := time.Parse(time.RFC3339, g.Start)
		end, err2 := time.Parse(time.RFC3339, g.End)
		if err1 != nil || err2 != nil || strings.HasSuffix(g.Start, "Z") || !end.After(start) {
			t.Errorf("timed event %+v", g)
		}
	}
	want := []string{"Termin own", "Termin role", "Termin all"}
	if !slices.Equal(titles, want) {
		t.Fatalf("titles %v, want %v", titles, want)
	}
	if got.Events[1].Location != "Vereinsheim, Lindenweg 3" || got.Events[1].Start != at(2, 18).Format(time.RFC3339) {
		t.Fatalf("event with location %+v", got.Events[1])
	}

	// The calendar of the UI for the same days shows the same events.
	api, err := calendar.NewHandler(cal, e.sessions)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("GET", calendar.Prefix+"?from="+date(0)+"&to="+date(14), nil)
	req.AddCookie(&http.Cookie{Name: sessCookie, Value: accA})
	rec := httptest.NewRecorder()
	api.ServeHTTP(rec, req)
	var ui struct {
		Events []struct {
			Title map[string]string `json:"title"`
		} `json:"events"`
	}
	if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &ui) != nil {
		t.Fatalf("calendar: %d %s", rec.Code, rec.Body)
	}
	var uiTitles []string
	for _, ev := range ui.Events {
		uiTitles = append(uiTitles, ev.Title["de"])
	}
	if !slices.Equal(uiTitles, titles) {
		t.Fatalf("calendar shows %v, my_events %v", uiTitles, titles)
	}

	// From a later day for fewer days.
	res, body = e.call(tr.AccessToken, "my_events", fmt.Sprintf(`{"from":%q,"days":2}`, date(19)))
	if res.Result.IsError || json.Unmarshal(res.Result.StructuredContent, &got) != nil || len(got.Events) != 1 ||
		got.Events[0].Title["de"] != "Termin later" || got.From != date(19) || got.To != date(21) {
		t.Fatalf("later: %s", body)
	}
}

// Without input my_events lists 14 days from today; an invalid input is
// an error result without data and without asking the calendar.
func TestMyEventsInput(t *testing.T) {
	e := newEnv(t)
	e.manyCalls()
	tr := e.connect(accA)
	today := e.today()
	date := func(day int) string { return today.AddDate(0, 0, day).Format(time.DateOnly) }
	for _, tc := range []struct {
		name, args string
		from       string
		days       int
	}{
		{"defaults", `{}`, date(0), 14},
		{"from and days", fmt.Sprintf(`{"from":%q,"days":31}`, date(-30)), date(-30), 31},
		{"latest from", fmt.Sprintf(`{"from":%q,"days":1}`, date(365)), date(365), 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, body := e.call(tr.AccessToken, "my_events", tc.args)
			var got MyEvents
			if res.Result.IsError || json.Unmarshal(res.Result.StructuredContent, &got) != nil || got.Events == nil {
				t.Fatalf("result %s", body)
			}
			from, _ := time.ParseInLocation(time.DateOnly, tc.from, berlin)
			e.calendar.mu.Lock()
			qFrom, qTo := e.calendar.from, e.calendar.to
			e.calendar.mu.Unlock()
			if got.From != tc.from || got.To != from.AddDate(0, 0, tc.days).Format(time.DateOnly) ||
				!qFrom.Equal(from) || !qTo.Equal(from.AddDate(0, 0, tc.days)) {
				t.Fatalf("result %+v, query %v to %v", got, qFrom, qTo)
			}
		})
	}

	queries := e.calendar.queries()
	for _, tc := range []struct {
		name, args string
		// audited: the handler refused it (outcome error); otherwise the
		// schema of the SDK did, before the handler.
		audited bool
	}{
		{"days 0", `{"days":0}`, false},
		{"days 32", `{"days":32}`, false},
		{"days fraction", `{"days":1.5}`, false},
		{"from too early", fmt.Sprintf(`{"from":%q}`, date(-31)), true},
		{"from too late", fmt.Sprintf(`{"from":%q}`, date(366)), true},
		{"from no date", `{"from":"morgen"}`, false},
		{"from impossible date", `{"from":"2026-02-30"}`, true},
		{"unknown key", `{"to":"2026-12-01"}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := len(e.entries())
			res, body := e.call(tr.AccessToken, "my_events", tc.args)
			if !res.Result.IsError || res.Result.StructuredContent != nil || !strings.Contains(body, "invalid") && !strings.Contains(body, "validating") {
				t.Fatalf("result %s", body)
			}
			entries := e.entries()[before:]
			if tc.audited {
				if len(entries) != 1 || entries[0].Target.ID != "my_events" || entries[0].Details["outcome"] != OutcomeError {
					t.Fatalf("entries %+v", entries)
				}
			} else if len(entries) != 0 {
				t.Fatalf("entries %+v", entries)
			}
		})
	}
	if n := e.calendar.queries(); n != queries {
		t.Fatalf("the calendar was asked %d times for invalid input", n-queries)
	}
}

// More than 100 events: the first 100 and truncated.
func TestMyEventsTruncated(t *testing.T) {
	e := newEnv(t)
	tr := e.connect(accA)
	start := e.today().Add(10 * time.Hour)
	for i := range 150 {
		e.calendar.events = append(e.calendar.events, calendar.Event{ID: fmt.Sprint(i), Source: "brett", Title: map[string]string{"de": fmt.Sprint("T", i)},
			Start: start.Add(time.Duration(i) * time.Minute).UTC(), End: start.Add(time.Duration(i+1) * time.Minute).UTC()})
	}
	res, body := e.call(tr.AccessToken, "my_events", `{}`)
	var got MyEvents
	if res.Result.IsError || json.Unmarshal(res.Result.StructuredContent, &got) != nil || len(got.Events) != 100 || !got.Truncated ||
		got.Events[99].Title["de"] != "T99" {
		t.Fatalf("150 events: %d, truncated %v, %.200s", len(got.Events), got.Truncated, body)
	}
	// The calendar itself left some out.
	e.calendar.events, e.calendar.more = e.calendar.events[:3], true
	res, _ = e.call(tr.AccessToken, "my_events", `{}`)
	if json.Unmarshal(res.Result.StructuredContent, &got) != nil || len(got.Events) != 3 || !got.Truncated {
		t.Fatalf("more in the calendar: %+v", got)
	}
}

// my_unread gives the two numbers of the own account and nothing else.
func TestMyUnread(t *testing.T) {
	e := newEnv(t)
	e.rights.set(accB, access.MCPUse)
	for _, tc := range []struct {
		account, want string
	}{
		{accA, `{"documents":1,"notifications":2}`},
		{accB, `{"documents":0,"notifications":0}`},
	} {
		tr := e.connect(tc.account)
		res, body := e.call(tr.AccessToken, "my_unread", `{}`)
		var got any
		_ = json.Unmarshal(res.Result.StructuredContent, &got)
		if b, _ := json.Marshal(got); res.Result.IsError || string(b) != tc.want {
			t.Fatalf("%s: %s", tc.account, body)
		}
	}
}

// A lock or core.mcp.use taken away after the list of the request was
// built: the call is refused without data and recorded as denied.
func TestCoreToolsRefusedAtCall(t *testing.T) {
	e := newEnv(t)
	e.manyCalls()
	e.calendar.events = []calendar.Event{{ID: "1", Source: "brett", Title: map[string]string{"de": "Geheimtitel"},
		Start: e.today().Add(30 * time.Hour), End: e.today().Add(31 * time.Hour)}}
	tr := e.connect(accA)
	for _, change := range []struct {
		name         string
		apply, reset func()
	}{
		{"locked", func() { e.accounts.mu.Lock(); e.accounts.locked[accA] = true; e.accounts.mu.Unlock() },
			func() { e.accounts.mu.Lock(); e.accounts.locked[accA] = false; e.accounts.mu.Unlock() }},
		{"right taken", func() { e.rights.set(accA) }, func() { e.rights.set(accA, access.MCPUse, access.MembersRead) }},
	} {
		for _, tool := range []string{"my_events", "my_unread", "member_statistics"} {
			t.Run(change.name+"/"+tool, func(t *testing.T) {
				defer change.reset()
				// The gateway asks for the module tools last when it builds
				// the list of the request.
				e.s.opts.Modules = func(context.Context) ([]Module, error) { change.apply(); return nil, nil }
				defer func() { e.s.opts.Modules = nil }()
				res, body := e.call(tr.AccessToken, tool, `{}`)
				if !res.Result.IsError || res.Result.StructuredContent != nil || !strings.Contains(body, "permission denied") ||
					strings.Contains(body, "Geheimtitel") || strings.Contains(body, `"notifications"`) {
					t.Fatalf("result %s", body)
				}
				last := e.entries()[len(e.entries())-1]
				if last.Target.ID != tool || last.Details["outcome"] != OutcomeDenied {
					t.Fatalf("entry %+v", last)
				}
			})
		}
	}
}

// Neither the audit log nor the log of the core holds input or result of
// the core tools.
func TestCoreToolsKeepNothing(t *testing.T) {
	e := newEnv(t)
	e.manyCalls()
	var logs bytes.Buffer
	e.s.logger = slog.New(slog.NewTextHandler(&logs, &slog.HandlerOptions{Level: slog.LevelDebug}))
	e.calendar.events = []calendar.Event{{ID: "1", Source: "brett", Title: map[string]string{"de": "Geheimtitel"}, Location: "Geheimort",
		Start: e.today().Add(30 * time.Hour), End: e.today().Add(31 * time.Hour)}}
	e.s.opts.Unread = unread{accA: {4711, 815}}
	tr := e.connect(accA)
	far := e.today().AddDate(0, 0, 200).Format(time.DateOnly)
	for _, c := range []struct{ name, args string }{
		{"club_info", `{}`}, {"whoami", `{}`}, {"member_statistics", `{}`},
		{"my_events", fmt.Sprintf(`{"from":%q,"days":9}`, far)},
		{"my_events", `{"from":"1999-01-01"}`},
		{"my_unread", `{}`},
	} {
		e.call(tr.AccessToken, c.name, c.args)
	}
	e.s.opts.ClubName = func(context.Context) (string, error) { return "", fmt.Errorf("down %s", "Geheimfehler") }
	e.call(tr.AccessToken, "club_info", `{}`)
	var outcomes []string
	for _, r := range e.entries() {
		if r.Action != ActionToolCall {
			continue
		}
		outcomes = append(outcomes, r.Target.ID+"/"+r.Details["outcome"])
		all := string(mustJSON(t, r))
		for _, secret := range []string{"Geheimtitel", "Geheimort", far, "1999-01-01", "Imkerverein", "Anna"} {
			if strings.Contains(all, secret) {
				t.Fatalf("entry holds %q: %s", secret, all)
			}
		}
		// Hashes and IDs may hold any digits; the numbers must not be in
		// what the entry says.
		said := string(mustJSON(t, []any{r.Target, r.Details}))
		for _, n := range []string{"4711", "815"} {
			if strings.Contains(said, n) {
				t.Fatalf("entry holds %s: %s", n, said)
			}
		}
	}
	want := []string{"club_info/ok", "whoami/ok", "member_statistics/ok", "my_events/ok", "my_events/error", "my_unread/ok", "club_info/error"}
	if !slices.Equal(outcomes, want) {
		t.Fatalf("outcomes %v, want %v", outcomes, want)
	}
	for _, secret := range []string{"Geheimtitel", "Geheimort", far, "1999-01-01", "Imkerverein", "Anna"} {
		if strings.Contains(logs.String(), secret) {
			t.Fatalf("log holds %q: %s", secret, logs.String())
		}
	}
}
