package calendar

import (
	"context"
	"encoding/json"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/desk"
)

// guestTom is a guest: rightsMap takes IDs that start with "guest" for guests.
const guestTom = "guest000-0000-4000-8000-000000000001"

// clubBody returns a valid timed club event for everybody; over replaces
// or, with nil, removes fields.
func clubBody(over map[string]any) map[string]any {
	b := map[string]any{
		"to":       map[string]any{"all": true},
		"title":    map[string]any{"de": "Mitgliederversammlung", "en": "General meeting"},
		"text":     map[string]any{"de": "Tagesordnung folgt"},
		"location": "Vereinsheim",
		"start":    "2026-10-27T18:00:00+01:00",
		"end":      "2026-10-27T20:00:00+01:00",
	}
	for k, v := range over {
		if v == nil {
			delete(b, k)
		} else {
			b[k] = v
		}
	}
	return b
}

// manager returns an account with access.CalendarManage and, if
// accounts, access.AccountsRead.
func (e *env) manager(accounts bool) string {
	e.t.Helper()
	id := e.account()
	e.rights[id] = []access.Right{access.CalendarManage}
	if accounts {
		e.rights[id] = append(e.rights[id], access.AccountsRead)
	}
	return id
}

// create posts clubBody(over) as acc and returns the ID of the event.
func (e *env) create(acc string, over map[string]any) string {
	e.t.Helper()
	r := serve(e.t, e.handler(), "POST", EventsPrefix, acc, clubBody(over))
	id, _ := r.body["id"].(string)
	if r.status != http.StatusCreated || !idPattern.MatchString(id) {
		e.t.Fatalf("POST: %d %s", r.status, r.raw)
	}
	return id
}

// Acceptance 1: with the right, create, read, replace (same ID) and
// delete; without it 403; without a session 401.
func TestManageEvents(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	mgr, other := e.manager(false), e.account()
	id := e.create(mgr, nil)

	r := serve(t, h, "GET", EventsPrefix+"/"+id, mgr, nil)
	if r.status != http.StatusOK || r.body["source"] != CoreSource || r.body["to"].(map[string]any)["all"] != true ||
		r.body["location"] != "Vereinsheim" || r.body["editable"] != true || r.header.Get("Cache-Control") != "no-store" {
		t.Fatalf("GET: %d %s", r.status, r.raw)
	}
	e.role("vorstand")
	r = serve(t, h, "PUT", EventsPrefix+"/"+id, mgr, clubBody(map[string]any{"to": map[string]any{"role": "vorstand"},
		"title": map[string]any{"de": "Vorstandssitzung"}, "text": nil, "location": nil,
		"start": nil, "end": nil, "allDay": true, "startDate": "2026-10-28", "endDate": "2026-10-30"}))
	if r.status != http.StatusOK || r.body["id"] != id {
		t.Fatalf("PUT: %d %s", r.status, r.raw)
	}
	r = serve(t, h, "GET", EventsPrefix+"/"+id, mgr, nil)
	if r.status != http.StatusOK || r.body["id"] != id || r.body["allDay"] != true || r.body["startDate"] != "2026-10-28" ||
		r.body["to"].(map[string]any)["role"] != "vorstand" || r.body["text"] != nil || r.body["location"] != nil {
		t.Fatalf("GET after PUT: %d %s", r.status, r.raw)
	}
	if n := e.events(); n != 1 {
		t.Fatalf("events = %d", n)
	}

	for _, tc := range []struct {
		name, method, path, account string
		body                        any
		want                        int
	}{
		{"create without the right", "POST", EventsPrefix, other, clubBody(nil), http.StatusForbidden},
		{"read without the right", "GET", EventsPrefix + "/" + id, other, nil, http.StatusForbidden},
		{"replace without the right", "PUT", EventsPrefix + "/" + id, other, clubBody(nil), http.StatusForbidden},
		{"delete without the right", "DELETE", EventsPrefix + "/" + id, other, nil, http.StatusForbidden},
		{"create without a session", "POST", EventsPrefix, "", clubBody(nil), http.StatusUnauthorized},
		{"read without a session", "GET", EventsPrefix + "/" + id, "", nil, http.StatusUnauthorized},
		{"replace without a session", "PUT", EventsPrefix + "/" + id, "", clubBody(nil), http.StatusUnauthorized},
		{"delete without a session", "DELETE", EventsPrefix + "/" + id, "", nil, http.StatusUnauthorized},
		{"unknown ID", "GET", EventsPrefix + "/00000000-0000-4000-8000-999999999999", mgr, nil, http.StatusNotFound},
		{"malformed ID", "DELETE", EventsPrefix + "/x", mgr, nil, http.StatusNotFound},
		{"no JSON", "POST", EventsPrefix, mgr, "titel", http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := serve(t, h, tc.method, tc.path, tc.account, tc.body)
			if r.status != tc.want {
				t.Fatalf("%d %s, want %d", r.status, r.raw, tc.want)
			}
			if tc.want == http.StatusForbidden && !strings.Contains(string(r.raw), `"rights":["core.calendar.manage"]`) {
				t.Fatalf("403 names %s", r.raw)
			}
		})
	}
	if r := serve(t, h, "DELETE", EventsPrefix+"/"+id, mgr, nil); r.status != http.StatusNoContent {
		t.Fatalf("DELETE: %d %s", r.status, r.raw)
	}
	if r := serve(t, h, "GET", EventsPrefix+"/"+id, mgr, nil); r.status != http.StatusNotFound {
		t.Fatalf("GET after DELETE: %d", r.status)
	}
	if r := serve(t, h, "DELETE", EventsPrefix+"/"+id, mgr, nil); r.status != http.StatusNotFound {
		t.Fatalf("DELETE twice: %d", r.status)
	}
}

// Acceptance 2: the ID of a module's event is unknown here, and the event
// stays as it is.
func TestManageNotModuleEvents(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	mgr := e.manager(false)
	e.put("stand-3", nil)
	var id, before string
	if err := e.st.DB().QueryRow(`SELECT id, title || location || coalesce(starts_at, '') || audience FROM calendar_events`).Scan(&id, &before); err != nil {
		t.Fatal(err)
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		var body any
		if method == "PUT" {
			body = clubBody(nil)
		}
		if r := serve(t, h, method, EventsPrefix+"/"+id, mgr, body); r.status != http.StatusNotFound {
			t.Errorf("%s: %d %s", method, r.status, r.raw)
		}
	}
	var after string
	if err := e.st.DB().QueryRow(`SELECT title || location || coalesce(starts_at, '') || audience FROM calendar_events WHERE id = ?`, id).Scan(&after); err != nil || after != before {
		t.Fatalf("module event changed: %q → %q (%v)", before, after, err)
	}
	// A module cannot write the source core.
	if r := serve(t, e.moduleHandler(), "PUT", EventsPath+"/x", "", eventBody(nil), basic("core", "secret-core")); r.status != http.StatusUnauthorized {
		t.Fatalf("module core: %d", r.status)
	}
}

// Acceptance 3 and 4: audience checks and the error codes of the module
// endpoint.
func TestManageInvalid(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	mgr, reader := e.manager(false), e.manager(true)
	member := e.account()
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('guest000-0000-4000-8000-000000000001', 'Tom', '2026-01-01T00:00:00Z', 'guest')`)
	long := strings.Repeat("x", 121)
	for _, tc := range []struct {
		name    string
		account string
		over    map[string]any
		status  int
		fields  map[string]string
	}{
		{"account without accounts.read", mgr, map[string]any{"to": map[string]any{"account": member}}, http.StatusForbidden, nil},
		{"unknown account", reader, map[string]any{"to": map[string]any{"account": "00000000-0000-4000-8000-999999999999"}}, http.StatusBadRequest, map[string]string{"to": "unknown"}},
		{"guest account", reader, map[string]any{"to": map[string]any{"account": guestTom}}, http.StatusBadRequest, map[string]string{"to": "unknown"}},
		{"unknown role", mgr, map[string]any{"to": map[string]any{"role": "kassenpruefer"}}, http.StatusBadRequest, map[string]string{"to": "unknown"}},
		{"invalid role", mgr, map[string]any{"to": map[string]any{"role": "X"}}, http.StatusBadRequest, map[string]string{"to.role": "invalid"}},
		{"no audience", mgr, map[string]any{"to": nil}, http.StatusBadRequest, map[string]string{"to": "required"}},
		{"two audiences", mgr, map[string]any{"to": map[string]any{"all": true, "role": "vorstand"}}, http.StatusBadRequest, map[string]string{"to": "invalid"}},
		{"all false", mgr, map[string]any{"to": map[string]any{"all": false}}, http.StatusBadRequest, map[string]string{"to.all": "invalid"}},
		{"subject", mgr, map[string]any{"to": map[string]any{"subject": strings.Repeat("a", 43)}}, http.StatusBadRequest, nil},
		{"before start", mgr, map[string]any{"end": "2026-10-27T17:00:00+01:00"}, http.StatusBadRequest, map[string]string{"end": "before_start"}},
		{"too long", mgr, map[string]any{"end": "2026-12-27T17:00:00+01:00"}, http.StatusBadRequest, map[string]string{"end": "too_long"}},
		{"too late", mgr, map[string]any{"start": "2028-10-27T18:00:00+01:00", "end": "2028-10-27T20:00:00+01:00"}, http.StatusBadRequest, map[string]string{"start": "too_late"}},
		{"all-day before start", mgr, map[string]any{"start": nil, "end": nil, "allDay": true, "startDate": "2026-10-28", "endDate": "2026-10-28"}, http.StatusBadRequest, map[string]string{"endDate": "before_start"}},
		{"title too long", mgr, map[string]any{"title": map[string]any{"de": long}}, http.StatusBadRequest, map[string]string{"title": "invalid"}},
		{"no title", mgr, map[string]any{"title": nil}, http.StatusBadRequest, map[string]string{"title": "required"}},
		{"text too long", mgr, map[string]any{"text": map[string]any{"de": strings.Repeat("x", 301)}}, http.StatusBadRequest, map[string]string{"text": "invalid"}},
		{"location too long", mgr, map[string]any{"location": strings.Repeat("x", MaxLocationLen+1)}, http.StatusBadRequest, map[string]string{"location": "invalid"}},
		{"a link", mgr, map[string]any{"url": "/mitglieder"}, http.StatusBadRequest, map[string]string{"url": "invalid"}},
		{"missing start", mgr, map[string]any{"start": nil}, http.StatusBadRequest, map[string]string{"start": "required"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := serve(t, h, "POST", EventsPrefix, tc.account, clubBody(tc.over))
			if r.status != tc.status {
				t.Fatalf("%d %s, want %d", r.status, r.raw, tc.status)
			}
			if tc.status == http.StatusForbidden && !strings.Contains(string(r.raw), `"rights":["core.accounts.read"]`) {
				t.Fatalf("403 names %s", r.raw)
			}
			if tc.fields != nil {
				got, _ := r.body["fields"].(map[string]any)
				if r.body["error"] != "invalid" || len(got) != len(tc.fields) {
					t.Fatalf("fields = %s, want %v", r.raw, tc.fields)
				}
				for k, v := range tc.fields {
					if got[k] != v {
						t.Fatalf("fields = %s, want %v", r.raw, tc.fields)
					}
				}
			}
		})
	}
	if n := e.events(); n != 0 {
		t.Fatalf("events = %d", n)
	}
	// The same for a replacement, which changes nothing.
	id := e.create(mgr, nil)
	if r := serve(t, h, "PUT", EventsPrefix+"/"+id, mgr, clubBody(map[string]any{"to": map[string]any{"account": member}})); r.status != http.StatusForbidden {
		t.Fatalf("PUT account: %d", r.status)
	}
	if r := serve(t, h, "PUT", EventsPrefix+"/"+id, mgr, clubBody(map[string]any{"to": map[string]any{"role": "fehlt"}})); r.status != http.StatusBadRequest {
		t.Fatalf("PUT unknown role: %d", r.status)
	}
	if n := e.count(`SELECT count(*) FROM calendar_events WHERE audience = 'all'`); n != 1 {
		t.Fatalf("event changed")
	}
	// With accounts.read an existing account is fine.
	if r := serve(t, h, "PUT", EventsPrefix+"/"+id, reader, clubBody(map[string]any{"to": map[string]any{"account": member}})); r.status != http.StatusOK {
		t.Fatalf("PUT account: %d %s", r.status, r.raw)
	}
	// Without accounts.read an event for one account does not exist: no
	// read, no change, no delete.
	for _, tc := range []struct {
		method string
		body   any
	}{
		{"GET", nil},
		{"PUT", clubBody(nil)},
		{"DELETE", nil},
	} {
		if r := serve(t, h, tc.method, EventsPrefix+"/"+id, mgr, tc.body); r.status != http.StatusNotFound || strings.Contains(string(r.raw), member) {
			t.Errorf("%s personal without accounts.read: %d %s", tc.method, r.status, r.raw)
		}
	}
	if n := e.count(`SELECT count(*) FROM calendar_events WHERE audience = 'account'`); n != 1 {
		t.Fatalf("personal event changed")
	}
	if r := serve(t, h, "GET", EventsPrefix+"/"+id, reader, nil); r.status != http.StatusOK || r.body["to"].(map[string]any)["account"] != member {
		t.Fatalf("GET personal with accounts.read: %d %s", r.status, r.raw)
	}
	if r := serve(t, h, "DELETE", EventsPrefix+"/"+id, reader, nil); r.status != http.StatusNoContent {
		t.Fatalf("DELETE personal with accounts.read: %d %s", r.status, r.raw)
	}
}

// Acceptance 4: the club keeps at most MaxPerSource events, as a module.
func TestManageLimit(t *testing.T) {
	e := newEnv(t)
	mgr := e.manager(false)
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO calendar_events (id, source, key, title, location, url, all_day, start_date, end_date, audience, updated_at)
		SELECT printf('00000000-0000-4000-8000-%012d', i), 'core', 'k' || i, '{"de":"x"}', '', '', 1, '2026-11-01', '2026-11-02', 'all', '2026-10-25T08:00:00Z' FROM n`, MaxPerSource)
	h := e.handler()
	if r := serve(t, h, "POST", EventsPrefix, mgr, clubBody(nil)); r.status != http.StatusConflict || r.body["error"] != "too_many" {
		t.Fatalf("POST: %d %s", r.status, r.raw)
	}
	if r := serve(t, h, "PUT", EventsPrefix+"/00000000-0000-4000-8000-000000000007", mgr, clubBody(nil)); r.status != http.StatusOK {
		t.Fatalf("replacement: %d %s", r.status, r.raw)
	}
	// A module keeps its own limit.
	e.put("neu", nil)
}

// Acceptance 5 and 7: who sees which club event, and where.
func TestManageVisibility(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	mgr := e.manager(true)
	holder, person, nobody, locked := e.account(), e.account(), e.account(), e.account()
	e.exec(`INSERT INTO accounts (id, display_name, created_at, kind) VALUES ('guest000-0000-4000-8000-000000000001', 'Tom', '2026-01-01T00:00:00Z', 'guest')`)
	e.role("vorstand", holder, locked)
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Alle"}})
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Vorstand"}, "to": map[string]any{"role": "vorstand"}})
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Persönlich"}, "to": map[string]any{"account": person},
		"start": nil, "end": nil, "allDay": true, "startDate": "2026-10-25", "endDate": "2026-10-28"})
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Gesperrt"}, "to": map[string]any{"account": locked}})
	feeds := map[string]string{}
	for _, acc := range []string{holder, person, nobody, guestTom} {
		feeds[acc] = e.newFeed(acc)
	}
	e.lock(locked)
	q := "from=2026-10-25&to=2026-11-01"
	for _, tc := range []struct {
		name, account string
		want          []string
	}{
		{"role holder", holder, []string{"Alle", "Vorstand"}},
		{"person", person, []string{"Alle", "Persönlich"}},
		{"nobody", nobody, []string{"Alle"}},
		{"locked", locked, []string{}},
		{"guest", guestTom, []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := e.titles(tc.account, q)
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("list = %v, want %v", got, tc.want)
			}
			// my_events of MCP reads Events.
			from, _ := time.Parse(dateLayout, "2026-10-25")
			events, _, sources, err := e.s.Events(context.Background(), tc.account, from, from.AddDate(0, 0, 7), time.UTC, "")
			if err != nil {
				t.Fatal(err)
			}
			titles := []string{}
			for _, ev := range events {
				titles = append(titles, ev.Title["de"])
			}
			slices.Sort(titles)
			if !slices.Equal(titles, tc.want) {
				t.Fatalf("Events = %v, want %v", titles, tc.want)
			}
			// The chip "Verein" for everybody but guests.
			hasCore := slices.ContainsFunc(sources, func(s Source) bool { return s.ID == CoreSource })
			if hasCore == (tc.account == guestTom) {
				t.Fatalf("sources = %v", sources)
			}
			if feed, ok := feeds[tc.account]; ok {
				ics := icsSummaries(t, h, feed)
				slices.Sort(ics)
				if !slices.Equal(ics, tc.want) {
					t.Fatalf("feed = %v, want %v", ics, tc.want)
				}
			}
		})
	}
	// Losing the role hides its events at once.
	e.exec(`DELETE FROM role_assignments WHERE principal_id = ?`, holder)
	if got := e.titles(holder, q); !slices.Equal(got, []string{"Alle"}) {
		t.Fatalf("after losing the role: %v", got)
	}
	// The desk shows today's personal all-day event.
	items, err := e.s.DeskSource().Items(context.Background(), desk.Request{AccountID: person, Now: e.now, Location: time.UTC})
	if err != nil || len(items) != 1 || items[0].Title.ByLang["de"] != "Persönlich" || items[0].URL != PagePath+"?datum=2026-10-25" {
		t.Fatalf("desk = %+v, %v", items, err)
	}
	// The access report holds the events for the account alone.
	ex, err := ExportOf(context.Background(), e.st, person)
	if err != nil || len(ex.Events) != 1 || ex.Events[0].Source != CoreSource || ex.Events[0].Title["de"] != "Persönlich" {
		t.Fatalf("export of person = %+v, %v", ex, err)
	}
	// The club export holds the events for everybody alone.
	if got := e.clubTitles(nobody, 0); !slices.Equal(got, []string{"Alle"}) {
		t.Fatalf("club export = %v", got)
	}
	if got := e.clubTitles(guestTom, 0); len(got) != 0 {
		t.Fatalf("club export of a guest = %v", got)
	}
}

// The list marks club events editable for an account with the right.
func TestManageEditable(t *testing.T) {
	e := newEnv(t)
	mgr, other := e.manager(false), e.account()
	e.rights[mgr] = append(e.rights[mgr], "imkerei.staende.lesen")
	e.create(mgr, nil)
	e.put("stand", map[string]any{"to": map[string]any{"all": true}})
	for _, tc := range []struct {
		account string
		want    map[string]bool
	}{
		{mgr, map[string]bool{CoreSource: true, "imkerei": false}},
		{other, map[string]bool{CoreSource: false}},
	} {
		r := serve(t, e.handler(), "GET", Prefix+"?from=2026-10-25&to=2026-11-01", tc.account, nil)
		list, _ := r.body["events"].([]any)
		got := map[string]bool{}
		for _, ev := range list {
			m := ev.(map[string]any)
			got[m["source"].(string)] = m["editable"] == true
		}
		for src, want := range tc.want {
			if v, ok := got[src]; !ok || v != want {
				t.Errorf("%s: editable %s = %v, want %v (%s)", tc.account, src, v, want, r.raw)
			}
		}
	}
}

// countRights counts the questions for each right.
type countRights struct {
	rightsMap
	asked map[access.Right]int
}

func (c *countRights) HasRight(ctx context.Context, id string, right access.Right) (bool, error) {
	c.asked[right]++
	return c.rightsMap.HasRight(ctx, id, right)
}

// An event for one account is editable in the list only with
// access.AccountsRead as well, which is asked at most once per request and
// only if the list holds such an event.
func TestManageEditablePersonal(t *testing.T) {
	e := newEnv(t)
	author := e.manager(true)
	mgr := e.manager(false)
	e.create(author, map[string]any{"title": map[string]any{"de": "Alle"}})
	e.create(author, map[string]any{"title": map[string]any{"de": "Persönlich"}, "to": map[string]any{"account": mgr}})
	e.create(author, map[string]any{"title": map[string]any{"de": "Auch persönlich"}, "to": map[string]any{"account": mgr},
		"start": "2026-10-28T18:00:00+01:00", "end": "2026-10-28T19:00:00+01:00"})
	counter := &countRights{rightsMap: e.rights, asked: map[access.Right]int{}}
	e.s.rights = counter
	list := func(from, to string) map[string]bool {
		t.Helper()
		clear(counter.asked)
		r := serve(t, e.handler(), "GET", Prefix+"?from="+from+"&to="+to, mgr, nil)
		events, _ := r.body["events"].([]any)
		got := map[string]bool{}
		for _, ev := range events {
			m := ev.(map[string]any)
			got[m["title"].(map[string]any)["de"].(string)] = m["editable"] == true
		}
		return got
	}
	for _, tc := range []struct {
		name     string
		accounts bool
		want     map[string]bool
	}{
		{"without accounts read", false, map[string]bool{"Alle": true, "Persönlich": false, "Auch persönlich": false}},
		{"with accounts read", true, map[string]bool{"Alle": true, "Persönlich": true, "Auch persönlich": true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e.rights[mgr] = []access.Right{access.CalendarManage}
			if tc.accounts {
				e.rights[mgr] = append(e.rights[mgr], access.AccountsRead)
			}
			got := list("2026-10-25", "2026-11-01")
			if !maps.Equal(got, tc.want) {
				t.Fatalf("editable = %v, want %v", got, tc.want)
			}
			if n := counter.asked[access.AccountsRead]; n != 1 {
				t.Fatalf("asked for accounts read %d times", n)
			}
		})
	}
	// Only the event for everybody in the window: no question.
	e.exec(`DELETE FROM calendar_events WHERE audience = 'account'`)
	if got := list("2026-10-25", "2026-11-01"); !maps.Equal(got, map[string]bool{"Alle": true}) || counter.asked[access.AccountsRead] != 0 {
		t.Fatalf("editable = %v, asked %d times", got, counter.asked[access.AccountsRead])
	}
}

// The audience stays in the core: the JSON of an event never names it.
func TestEventJSONHidesAudience(t *testing.T) {
	for _, to := range []Recipient{{AccountID: "acc-4711"}, {Role: "vorstand-geheim"}, {All: true}} {
		e := Event{ID: "x", Source: CoreSource, Title: map[string]string{"de": "T"}, To: to}
		b, err := json.Marshal(toEventJSON(e))
		if err != nil {
			t.Fatal(err)
		}
		for _, secret := range []string{"acc-4711", "vorstand-geheim", "audience", `"to"`, "account", "role"} {
			if strings.Contains(string(b), secret) {
				t.Errorf("%s holds %q", b, secret)
			}
		}
	}
}

// Acceptance 6: the purge keeps club events without an OIDC client and
// deletes them 90 days after their end; deleting the account deletes its
// own at once.
func TestManagePurge(t *testing.T) {
	e := newEnv(t)
	mgr := e.manager(true)
	person := e.account()
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Alle"}})
	e.create(mgr, map[string]any{"title": map[string]any{"de": "Persönlich"}, "to": map[string]any{"account": person}})
	if n, err := e.s.Purge(context.Background()); err != nil || n != 0 {
		t.Fatalf("purge = %d, %v", n, err)
	}
	e.exec(`DELETE FROM accounts WHERE id = ?`, person)
	if n := e.events(); n != 1 {
		t.Fatalf("events after deleting the account = %d", n)
	}
	e.now = time.Date(2026, 10, 27, 19, 0, 0, 0, time.UTC).Add(Retention + time.Hour)
	if n, err := e.s.Purge(context.Background()); err != nil || n != 1 || e.events() != 0 {
		t.Fatalf("purge after the retention = %d, %v", n, err)
	}
}

// Acceptance 8: every change is in the audit log, with the event and the
// kind of audience but no title, text, location or account.
func TestManageAudit(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	mgr := e.manager(true)
	person := e.account()
	id := e.create(mgr, map[string]any{"to": map[string]any{"account": person}})
	if r := serve(t, h, "PUT", EventsPrefix+"/"+id, mgr, clubBody(nil)); r.status != http.StatusOK {
		t.Fatalf("PUT: %d", r.status)
	}
	if r := serve(t, h, "DELETE", EventsPrefix+"/"+id, mgr, nil); r.status != http.StatusNoContent {
		t.Fatalf("DELETE: %d", r.status)
	}
	recs, err := e.audit.List(context.Background(), audit.Filter{ActionPrefix: "calendar.event."})
	if err != nil {
		t.Fatal(err)
	}
	slices.SortFunc(recs, func(a, b audit.Record) int { return int(a.Seq - b.Seq) })
	want := []struct{ action, audience string }{{ActionEventCreate, "account"}, {ActionEventUpdate, "all"}, {ActionEventDelete, "all"}}
	if len(recs) != len(want) {
		t.Fatalf("records = %+v", recs)
	}
	for i, w := range want {
		r := recs[i]
		if r.Action != w.action || r.Actor != (audit.Actor{Type: audit.ActorUser, ID: mgr}) || r.Target != (audit.Target{Type: AuditTarget, ID: id}) ||
			len(r.Details) != 1 || r.Details["audience"] != w.audience {
			t.Errorf("record %d = %+v, want %s %s", i, r, w.action, w.audience)
		}
	}
	var dump string
	if err := e.st.DB().QueryRow(`SELECT group_concat(actor_id || target_id || details) FROM audit_log`).Scan(&dump); err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{person, "Mitgliederversammlung", "Tagesordnung", "Vereinsheim"} {
		if strings.Contains(dump, secret) {
			t.Errorf("audit log holds %q", secret)
		}
	}
	for _, secret := range []string{person, "Mitgliederversammlung", "Tagesordnung", "Vereinsheim"} {
		if strings.Contains(e.logs.String(), secret) {
			t.Errorf("log holds %q", secret)
		}
	}
}

// Without the audit log, club events cannot change.
func TestManageNeedsAudit(t *testing.T) {
	e := newEnv(t)
	e.s.audit = nil
	if _, err := e.s.CreateCoreEvent(context.Background(), audit.Actor{Type: audit.ActorUser, ID: "x"}, Input{}); err == nil {
		t.Fatal("no error")
	}
}
