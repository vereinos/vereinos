package calendar

import (
	"bytes"
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
)

// Acceptance 2: PUT creates, a second PUT with the same key replaces the
// same event (same ID, no duplicate), DELETE removes it; both idempotent.
func TestPutReplacesAndDeleteRemoves(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	id := func() string {
		var id string
		if err := e.st.DB().QueryRow(`SELECT id FROM calendar_events WHERE source = 'imkerei' AND key = 'stand-3'`).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}
	for i, tc := range []struct {
		name   string
		method string
		body   any
		status int
		rows   int
	}{
		{"create", "PUT", eventBody(nil), 200, 1},
		{"replace", "PUT", eventBody(map[string]any{"title": map[string]any{"de": "Abgesagt?"}, "to": map[string]any{"all": true}}), 200, 1},
		{"same again", "PUT", eventBody(map[string]any{"title": map[string]any{"de": "Abgesagt?"}, "to": map[string]any{"all": true}}), 200, 1},
		{"delete", "DELETE", nil, 204, 0},
		{"delete again", "DELETE", nil, 204, 0},
		{"delete unknown", "DELETE", nil, 204, 0},
	} {
		var before string
		if i > 0 && e.events() > 0 {
			before = id()
		}
		path := EventsPath + "/stand-3"
		if tc.name == "delete unknown" {
			path = EventsPath + "/gibt-es-nicht"
		}
		r := serve(t, h, tc.method, path, "", tc.body, imkerAuth)
		if r.status != tc.status || e.events() != tc.rows || r.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: %d %s, %d rows", tc.name, r.status, r.raw, e.events())
		}
		if tc.status == 200 && string(r.raw) != "{}\n" {
			t.Fatalf("%s: body %q", tc.name, r.raw)
		}
		if tc.status == 204 && len(r.raw) != 0 {
			t.Fatalf("%s: body %q", tc.name, r.raw)
		}
		if before != "" && tc.rows == 1 && id() != before {
			t.Fatalf("%s: id changed from %s to %s", tc.name, before, id())
		}
		for k := range r.header {
			if strings.HasPrefix(k, "Access-Control-") {
				t.Errorf("%s: CORS header %s", tc.name, k)
			}
		}
	}
	// The replacement took over every field.
	e.put("stand-4", nil)
	e.put("stand-4", map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-11-01", "endDate": "2026-11-02",
		"location": nil, "url": nil, "text": nil, "to": map[string]any{"all": true}})
	var allDay int
	var loc, u, audience string
	var text, role any
	if err := e.st.DB().QueryRow(`SELECT all_day, location, url, text, audience, role_id FROM calendar_events WHERE key = 'stand-4'`).Scan(&allDay, &loc, &u, &text, &audience, &role); err != nil {
		t.Fatal(err)
	}
	if allDay != 1 || loc != "" || u != "" || text != nil || audience != "all" || role != nil {
		t.Fatalf("replaced row: %v %q %q %v %s %v", allDay, loc, u, text, audience, role)
	}
}

// Acceptance 3 and the error answers of sdk/calendar.md.
func TestModuleErrors(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	long := strings.Repeat("x", 121)
	for _, tc := range []struct {
		name   string
		method string
		path   string
		body   any
		mods   []func(*http.Request)
		status int
		code   string
		field  string
	}{
		{"wrong secret", "PUT", "/k", eventBody(nil), []func(*http.Request){basic("imkerei", "secret-brett")}, 401, "invalid_client", ""},
		{"no credentials", "PUT", "/k", eventBody(nil), []func(*http.Request){}, 401, "invalid_client", ""},
		{"unknown client", "DELETE", "/k", nil, []func(*http.Request){basic("gibt-es", "secret-gibt-es")}, 401, "invalid_client", ""},
		{"without permission", "PUT", "/k", eventBody(nil), []func(*http.Request){basic("still", "secret-still")}, 403, "forbidden", ""},
		{"delete without permission", "DELETE", "/k", nil, []func(*http.Request){basic("still", "secret-still")}, 403, "forbidden", ""},
		{"bad key", "PUT", "/k%20x", eventBody(nil), nil, 400, "invalid", "key"},
		{"too long key", "PUT", "/" + strings.Repeat("k", 129), eventBody(nil), nil, 400, "invalid", "key"},
		{"no json", "PUT", "/k", "nope", nil, 400, "invalid_body", ""},
		{"unknown field", "PUT", "/k", eventBody(map[string]any{"color": "red"}), nil, 400, "invalid_body", ""},
		{"too large", "PUT", "/k", eventBody(map[string]any{"location": strings.Repeat("x", 17<<10)}), nil, 413, "too_large", ""},
		{"no recipient", "PUT", "/k", eventBody(map[string]any{"to": nil}), nil, 400, "invalid", "to"},
		{"two recipients", "PUT", "/k", eventBody(map[string]any{"to": map[string]any{"role": "imker", "all": true}}), nil, 400, "invalid", "to"},
		{"all false", "PUT", "/k", eventBody(map[string]any{"to": map[string]any{"all": false}}), nil, 400, "invalid", "to.all"},
		{"bad subject", "PUT", "/k", eventBody(map[string]any{"to": map[string]any{"subject": "x"}}), nil, 400, "invalid", "to.subject"},
		{"bad role", "PUT", "/k", eventBody(map[string]any{"to": map[string]any{"role": "Imker!"}}), nil, 400, "invalid", "to.role"},
		{"no title", "PUT", "/k", eventBody(map[string]any{"title": nil}), nil, 400, "invalid", "title"},
		{"too long title", "PUT", "/k", eventBody(map[string]any{"title": map[string]any{"de": long}}), nil, 400, "invalid", "title"},
		{"too long text", "PUT", "/k", eventBody(map[string]any{"text": map[string]any{"de": strings.Repeat("x", 301)}}), nil, 400, "invalid", "text"},
		{"too long location", "PUT", "/k", eventBody(map[string]any{"location": strings.Repeat("ö", 201)}), nil, 400, "invalid", "location"},
		{"foreign host", "PUT", "/k", eventBody(map[string]any{"url": "https://evil.example/"}), nil, 400, "invalid", "url"},
		{"javascript link", "PUT", "/k", eventBody(map[string]any{"url": "javascript:alert(1)"}), nil, 400, "invalid", "url"},
		{"no start", "PUT", "/k", eventBody(map[string]any{"start": nil}), nil, 400, "invalid", "start"},
		{"start without offset", "PUT", "/k", eventBody(map[string]any{"start": "2026-10-27T15:00:00"}), nil, 400, "invalid", "start"},
		{"end before start", "PUT", "/k", eventBody(map[string]any{"end": "2026-10-27T14:00:00+01:00"}), nil, 400, "invalid", "end"},
		{"end equals start", "PUT", "/k", eventBody(map[string]any{"end": "2026-10-27T14:00:00Z"}), nil, 400, "invalid", "end"},
		{"longer than 31 days", "PUT", "/k", eventBody(map[string]any{"end": "2026-11-28T15:00:00+01:00"}), nil, 400, "invalid", "end"},
		{"more than 2 years ahead", "PUT", "/k", eventBody(map[string]any{"start": "2028-10-26T15:00:00Z", "end": "2028-10-26T16:00:00Z"}), nil, 400, "invalid", "start"},
		{"all-day with start", "PUT", "/k", eventBody(map[string]any{"allDay": true, "startDate": "2026-11-01", "endDate": "2026-11-02"}), nil, 400, "invalid", "start"},
		{"date without allDay", "PUT", "/k", eventBody(map[string]any{"startDate": "2026-11-01"}), nil, 400, "invalid", "startDate"},
		{"all-day without end", "PUT", "/k", eventBody(map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-11-01"}), nil, 400, "invalid", "endDate"},
		{"bad date", "PUT", "/k", eventBody(map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "1.11.2026", "endDate": "2026-11-02"}), nil, 400, "invalid", "startDate"},
		{"all-day end not after start", "PUT", "/k", eventBody(map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-11-01", "endDate": "2026-11-01"}), nil, 400, "invalid", "endDate"},
		{"all-day too long", "PUT", "/k", eventBody(map[string]any{"allDay": true, "start": nil, "end": nil, "startDate": "2026-11-01", "endDate": "2026-12-03"}), nil, 400, "invalid", "endDate"},
		{"wrong method", "POST", "/k", eventBody(nil), nil, 405, "method_not_allowed", ""},
		{"other path", "PUT", "", eventBody(nil), nil, 404, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			mods := tc.mods
			if mods == nil {
				mods = []func(*http.Request){imkerAuth}
			}
			r := serve(t, h, tc.method, EventsPath+tc.path, "", tc.body, mods...)
			if r.status != tc.status {
				t.Fatalf("status %d %s, want %d", r.status, r.raw, tc.status)
			}
			if tc.code != "" && r.body["error"] != tc.code {
				t.Fatalf("error %v, want %s", r.body["error"], tc.code)
			}
			if tc.field != "" {
				fields, _ := r.body["fields"].(map[string]any)
				if _, ok := fields[tc.field]; !ok {
					t.Fatalf("fields %v, want %s", fields, tc.field)
				}
			}
			if tc.status == 401 && r.header.Get("WWW-Authenticate") != `Basic realm="vereinos"` {
				t.Fatalf("WWW-Authenticate = %q", r.header.Get("WWW-Authenticate"))
			}
			if e.events() != 0 {
				t.Fatalf("%d rows stored", e.events())
			}
		})
	}
	r := serve(t, h, "PUT", EventsPath+"/k", "", eventBody(nil), imkerAuth, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") })
	if r.status != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", r.status)
	}
}

// Acceptance 4: the answer for a foreign or unknown subject, an unknown
// role and a hit is the same, byte for byte.
func TestModuleAnswerSaysNothingAboutRecipients(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	klaus := e.account()
	e.role("imker", klaus)
	var answers [][]byte
	for _, to := range []map[string]any{
		{"subject": subject("imkerei", klaus)},
		{"subject": subject("brett", klaus)},
		{"subject": strings.Repeat("A", 43)},
		{"role": "gibt-es-nicht"},
		{"role": "imker"},
		{"all": true},
	} {
		r := serve(t, h, "PUT", EventsPath+"/k-"+fmt.Sprint(len(answers)), "", eventBody(map[string]any{"to": to}), imkerAuth)
		answers = append(answers, append([]byte(fmt.Sprintf("%d ", r.status)), r.raw...))
	}
	for i, a := range answers {
		if !bytes.Equal(a, answers[0]) {
			t.Fatalf("answer %d = %q, want %q", i, a, answers[0])
		}
	}
	// The hit is stored for the account, the misses not at all, the unknown
	// role for later.
	if n := e.count(`SELECT count(*) FROM calendar_events WHERE account_id = ?`, klaus); n != 1 {
		t.Fatalf("events of klaus = %d", n)
	}
	if e.events() != 4 {
		t.Fatalf("events = %d, want 4", e.events())
	}
	// A replacement for an unknown subject takes the old version away.
	e.put("k-0", map[string]any{"to": map[string]any{"subject": strings.Repeat("A", 43)}})
	if n := e.count(`SELECT count(*) FROM calendar_events WHERE account_id = ?`, klaus); n != 0 {
		t.Fatalf("events of klaus after the replacement = %d", n)
	}
}

// fill gives imkerei n events with keys k1 … kn, straight through SQL.
func (e *env) fill(n int) {
	e.t.Helper()
	e.exec(`WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?)
		INSERT INTO calendar_events (id, source, key, title, location, url, all_day, start_date, end_date, audience, updated_at)
		SELECT printf('00000000-0000-4000-8000-%012d', i), 'imkerei', 'k' || i, '{"de":"x"}', '', '', 1, '2026-11-01', '2026-11-02', 'all', '2026-10-25T08:00:00Z' FROM n`, n)
}

// A module keeps at most MaxPerSource events; replacing one still works.
func TestModuleLimit(t *testing.T) {
	e := newEnv(t)
	e.fill(MaxPerSource)
	h := e.moduleHandler()
	if r := serve(t, h, "PUT", EventsPath+"/neu", "", eventBody(nil), imkerAuth); r.status != http.StatusConflict || r.body["error"] != "too_many" {
		t.Fatalf("new event: %d %s", r.status, r.raw)
	}
	if r := serve(t, h, "PUT", EventsPath+"/k7", "", eventBody(nil), imkerAuth); r.status != http.StatusOK {
		t.Fatalf("replacement: %d %s", r.status, r.raw)
	}
	// Another module has its own limit.
	brett := basic("brett", "secret-brett")
	if r := serve(t, h, "PUT", EventsPath+"/neu", "", eventBody(map[string]any{"url": nil}), brett); r.status != http.StatusOK {
		t.Fatalf("other module: %d %s", r.status, r.raw)
	}
}

// At the limit the answer depends on source, key and count only: a subject
// that names nobody gets the same answer as one of an active account, so
// the limit does not tell whether a subject belongs to someone.
func TestModuleLimitSameForHitAndMiss(t *testing.T) {
	unknown := strings.Repeat("A", 43)
	for _, tc := range []struct {
		name   string
		fill   int
		method string
		key    string
		to     map[string]any // nil: DELETE without body
		status int
		rows   int    // events of imkerei afterwards
		want   string // "" (key absent) or "hit" (event for the hit)
	}{
		{"1 new key, hit", MaxPerSource, "PUT", "neu", map[string]any{"subject": "hit"}, 409, MaxPerSource, ""},
		{"2 new key, unknown subject", MaxPerSource, "PUT", "neu", map[string]any{"subject": unknown}, 409, MaxPerSource, ""},
		{"2 new key, locked account", MaxPerSource, "PUT", "neu", map[string]any{"subject": "locked"}, 409, MaxPerSource, ""},
		{"3 existing key, hit", MaxPerSource, "PUT", "k7", map[string]any{"subject": "hit"}, 200, MaxPerSource, "hit"},
		{"4 existing key, unknown subject", MaxPerSource, "PUT", "k7", map[string]any{"subject": unknown}, 200, MaxPerSource - 1, ""},
		{"5 below the limit, new key, unknown subject", MaxPerSource - 1, "PUT", "neu", map[string]any{"subject": unknown}, 200, MaxPerSource - 1, ""},
		{"6 new key, role", MaxPerSource, "PUT", "neu", map[string]any{"role": "imker"}, 409, MaxPerSource, ""},
		{"6 new key, all", MaxPerSource, "PUT", "neu", map[string]any{"all": true}, 409, MaxPerSource, ""},
		{"6 delete existing key", MaxPerSource, "DELETE", "k7", nil, 204, MaxPerSource - 1, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			hit, locked := e.account(), e.account()
			e.lock(locked)
			e.fill(tc.fill)
			var body any
			if tc.to != nil {
				to := map[string]any{}
				for k, v := range tc.to {
					switch v {
					case "hit":
						v = subject("imkerei", hit)
					case "locked":
						v = subject("imkerei", locked)
					}
					to[k] = v
				}
				body = eventBody(map[string]any{"to": to})
			}
			r := serve(t, e.moduleHandler(), tc.method, EventsPath+"/"+tc.key, "", body, imkerAuth)
			if r.status != tc.status {
				t.Fatalf("status %d %s, want %d", r.status, r.raw, tc.status)
			}
			if tc.status == http.StatusConflict && string(r.raw) != "{\"error\":\"too_many\"}\n" {
				t.Fatalf("body %q", r.raw)
			}
			if n := e.count(`SELECT count(*) FROM calendar_events WHERE source = 'imkerei'`); n != tc.rows {
				t.Fatalf("events = %d, want %d", n, tc.rows)
			}
			var audience string
			var account sql.NullString
			err := e.st.DB().QueryRow(`SELECT audience, account_id FROM calendar_events WHERE source = 'imkerei' AND key = ?`, tc.key).Scan(&audience, &account)
			switch {
			case tc.want == "" && err == nil:
				t.Fatalf("event %s still there (%s)", tc.key, audience)
			case tc.want == "hit" && (err != nil || audience != "account" || account.String != hit):
				t.Fatalf("event %s: %s %q %v, want account %s", tc.key, audience, account.String, err, hit)
			}
		})
	}
}

// A module writes and deletes only its own events, even under the same key.
func TestModuleOnlyOwnEvents(t *testing.T) {
	e := newEnv(t)
	h := e.moduleHandler()
	e.put("gemeinsam", nil)
	brett := basic("brett", "secret-brett")
	if r := serve(t, h, "DELETE", EventsPath+"/gemeinsam", "", nil, brett); r.status != http.StatusNoContent {
		t.Fatalf("delete: %d", r.status)
	}
	if e.events() != 1 {
		t.Fatal("brett deleted the event of imkerei")
	}
	if r := serve(t, h, "PUT", EventsPath+"/gemeinsam", "", eventBody(map[string]any{"url": nil}), brett); r.status != http.StatusOK {
		t.Fatalf("put: %d", r.status)
	}
	if n := e.count(`SELECT count(DISTINCT source) FROM calendar_events WHERE key = 'gemeinsam'`); n != 2 {
		t.Fatalf("sources = %d, want 2", n)
	}
}

// Acceptance 4 and 5: after the module is known, every answer waits for
// the floor once before its first byte, whatever happened to the subject;
// a wrong secret does not wait.
func TestModuleFloor(t *testing.T) {
	e := newEnv(t)
	hit := e.account()
	locked := e.account()
	e.lock(locked)
	h, err := NewModuleHandler(e.s, fakeClients{e})
	if err != nil {
		t.Fatal(err)
	}
	rec := &pacetest.Recorder{}
	h.floor = rec.Floor()
	to := func(sub string) map[string]any {
		return eventBody(map[string]any{"to": map[string]any{"subject": sub}})
	}
	for i, tc := range []struct {
		name   string
		method string
		body   any
		auth   func(*http.Request)
		status int
	}{
		{"hit", "PUT", to(subject("imkerei", hit)), imkerAuth, 200},
		{"unknown subject", "PUT", to(strings.Repeat("A", 43)), imkerAuth, 200},
		{"locked account", "PUT", to(subject("imkerei", locked)), imkerAuth, 200},
		{"invalid body", "PUT", "kaputt", imkerAuth, 400},
		{"invalid field", "PUT", eventBody(map[string]any{"title": nil}), imkerAuth, 400},
		{"delete", "DELETE", nil, imkerAuth, 204},
		{"forbidden", "PUT", to(subject("imkerei", hit)), basic("still", "secret-still"), 403},
		{"wrong secret", "PUT", to(subject("imkerei", hit)), basic("imkerei", "falsch"), 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec.Reset()
			r := serve(t, rec.Wrap(h), tc.method, fmt.Sprintf("%s/k-%d", EventsPath, i), "", tc.body, tc.auth)
			if r.status != tc.status {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			check := rec.CheckOnce
			if tc.status == http.StatusUnauthorized {
				check = rec.CheckNone
			}
			if err := check(); err != nil {
				t.Fatal(err)
			}
		})
	}
	if n := e.count(`SELECT count(*) FROM calendar_events`); n != 1 {
		t.Fatalf("events = %d, want 1", n)
	}
}
