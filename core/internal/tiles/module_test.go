package tiles

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/desk"
	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
)

// Acceptance 2: credentials, permission, size and Content-Type.
func TestModuleEndpointAccess(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	for _, tc := range []struct {
		name   string
		body   any
		mods   []func(*http.Request)
		status int
		code   string
	}{
		{"no credentials", countBody(a, nil), nil, 401, "invalid_client"},
		{"wrong secret", countBody(a, nil), []func(*http.Request){basic("imkerei", "secret-brett")}, 401, "invalid_client"},
		{"unknown client", countBody(a, nil), []func(*http.Request){basic("gibt-es", "secret-gibt-es")}, 401, "invalid_client"},
		{"bearer instead of basic", countBody(a, nil), []func(*http.Request){func(r *http.Request) { r.Header.Set("Authorization", "Bearer x") }}, 401, "invalid_client"},
		{"cookie instead of basic", countBody(a, nil), []func(*http.Request){func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "vos_session", Value: "x"}) }}, 401, "invalid_client"},
		{"without permission", countBody(a, nil), []func(*http.Request){basic("still", "secret-still")}, 403, "forbidden"},
		{"too large", tileWith(a, map[string]any{"url": "/" + strings.Repeat("x", 17<<10)}), []func(*http.Request){auth}, 413, "too_large"},
		{"not json", countBody(a, nil), []func(*http.Request){auth, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }}, 415, "unsupported_media_type"},
		{"no json", "kaputt", []func(*http.Request){auth}, 400, "invalid_body"},
		{"two values", `{"to":{}} {}`, []func(*http.Request){auth}, 400, "invalid_body"},
		{"unknown field", countBody(a, map[string]any{"source": "brett"}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"unknown tile field", tileWith(a, map[string]any{"html": "<b>"}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"role as recipient", countBody(a, map[string]any{"to": map[string]any{"role": "imker"}}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"ttl as text", countBody(a, map[string]any{"ttl": "3600"}), []func(*http.Request){auth}, 400, "invalid_body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.post(tc.body, tc.mods...)
			if r.status != tc.status || r.body["error"] != tc.code || r.header.Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			if tc.status == 401 && r.header.Get("WWW-Authenticate") != `Basic realm="vereinos"` {
				t.Fatal("401 without WWW-Authenticate")
			}
			for k := range r.header {
				if strings.HasPrefix(k, "Access-Control-") {
					t.Errorf("CORS header %s", k)
				}
			}
		})
	}
	for _, m := range []string{"GET", "OPTIONS", "PUT", "DELETE"} {
		if r := e.serve(m, nil, auth); r.status != http.StatusMethodNotAllowed || r.header.Get("Allow") != "POST" {
			t.Errorf("%s: %d", m, r.status)
		}
	}
	if e.rows("") != 0 {
		t.Fatalf("refused calls stored %d rows", e.rows(""))
	}
}

// Acceptance 3: every invalid field answers 400 with its key; nothing is
// stored.
func TestModuleEndpointValidation(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	list := func(n int) []any {
		out := []any{}
		for i := range n {
			out = append(out, map[string]any{"title": map[string]any{"de": fmt.Sprint("Stand ", i)}})
		}
		return out
	}
	listTile := func(rows any) map[string]any {
		return tileWith(a, map[string]any{"type": "list", "count": nil, "rows": rows})
	}
	for _, tc := range []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"no recipient", countBody(a, map[string]any{"to": nil}), "to", "required"},
		{"no subject", countBody(a, map[string]any{"to": map[string]any{}}), "to.subject", "required"},
		{"account ID as subject", countBody(a, map[string]any{"to": map[string]any{"subject": a}}), "to.subject", "invalid"},
		{"no tile", countBody(a, map[string]any{"tile": nil}), "tile", "required"},
		{"ttl too short", countBody(a, map[string]any{"ttl": MinTTL - 1}), "ttl", "invalid"},
		{"ttl too long", countBody(a, map[string]any{"ttl": MaxTTL + 1}), "ttl", "invalid"},
		{"no type", tileWith(a, map[string]any{"type": nil}), "tile.type", "required"},
		{"unknown type", tileWith(a, map[string]any{"type": "chart"}), "tile.type", "invalid"},
		{"no title", tileWith(a, map[string]any{"title": nil}), "tile.title", "required"},
		{"empty title", tileWith(a, map[string]any{"title": map[string]any{}}), "tile.title", "required"},
		{"too long title", tileWith(a, map[string]any{"title": map[string]any{"de": strings.Repeat("ä", desk.MaxTitleLen+1)}}), "tile.title", "invalid"},
		{"control character", tileWith(a, map[string]any{"title": map[string]any{"de": "a\u0007b"}}), "tile.title", "invalid"},
		{"bad language", tileWith(a, map[string]any{"title": map[string]any{"<b>": "x"}}), "tile.title", "invalid"},
		{"no count", tileWith(a, map[string]any{"count": nil}), "tile.count", "required"},
		{"negative count", tileWith(a, map[string]any{"count": -1}), "tile.count", "invalid"},
		{"too large count", tileWith(a, map[string]any{"count": MaxCount + 1}), "tile.count", "invalid"},
		{"rows on a count", tileWith(a, map[string]any{"rows": list(1)}), "tile.rows", "invalid"},
		{"no rows", listTile(nil), "tile.rows", "required"},
		{"empty rows", listTile([]any{}), "tile.rows", "invalid"},
		{"six rows", listTile(list(6)), "tile.rows", "invalid"},
		{"row without title", listTile([]any{map[string]any{"url": "/x"}}), "tile.rows.0.title", "required"},
		{"too long row title", listTile([]any{map[string]any{"title": map[string]any{"de": strings.Repeat("x", 121)}}}), "tile.rows.0.title", "invalid"},
		{"row with javascript", listTile([]any{map[string]any{"title": map[string]any{"de": "x"}, "url": "javascript:alert(1)"}}), "tile.rows.0.url", "invalid"},
		{"row on a foreign host", listTile([]any{map[string]any{"title": map[string]any{"de": "x"}}, map[string]any{"title": map[string]any{"de": "y"}, "url": "https://evil.example/"}}), "tile.rows.1.url", "invalid"},
		{"no time", tileWith(a, map[string]any{"type": "event", "count": nil}), "tile.at", "required"},
		{"time not RFC 3339", tileWith(a, map[string]any{"type": "event", "count": nil, "at": "2026-10-26 18:00"}), "tile.at", "invalid"},
		{"time without zone", tileWith(a, map[string]any{"type": "event", "count": nil, "at": "2026-10-26T18:00:00"}), "tile.at", "invalid"},
		{"javascript link", tileWith(a, map[string]any{"url": "javascript:alert(1)"}), "tile.url", "invalid"},
		{"protocol-relative link", tileWith(a, map[string]any{"url": "//evil.example/"}), "tile.url", "invalid"},
		{"foreign host", tileWith(a, map[string]any{"url": "https://evil.example/"}), "tile.url", "invalid"},
		{"other module host", tileWith(a, map[string]any{"url": "https://brett-a1b2c3d4.verein.example/"}), "tile.url", "invalid"},
		{"own host over http", tileWith(a, map[string]any{"url": "http://imkerei-k7m2qx9a.verein.example/"}), "tile.url", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.post(tc.body, auth)
			fields, _ := r.body["fields"].(map[string]any)
			if r.status != http.StatusBadRequest || r.body["error"] != "invalid" || fields[tc.field] != tc.code {
				t.Fatalf("%d %s, want %s=%s", r.status, r.raw, tc.field, tc.code)
			}
		})
	}
	// A type the module did not declare.
	r := e.post(map[string]any{
		"to":   map[string]any{"subject": subject("brett", a)},
		"tile": map[string]any{"type": "list", "title": map[string]any{"de": "x"}, "rows": list(1)},
	}, basic("brett", "secret-brett"))
	if fields, _ := r.body["fields"].(map[string]any); r.status != 400 || fields["tile.type"] != "unknown" {
		t.Fatalf("undeclared type: %d %s", r.status, r.raw)
	}
	// Too much content for 8 KiB: 5 rows in 32 languages of 120 characters.
	langs := map[string]any{}
	for i := range 32 {
		langs[fmt.Sprintf("l%c%c", 'a'+i/26, 'a'+i%26)] = strings.Repeat("x", 18)
	}
	big := []any{}
	for range 5 {
		big = append(big, map[string]any{"title": langs, "url": "/" + strings.Repeat("p", 1000)})
	}
	r = e.post(listTile(big), auth)
	if fields, _ := r.body["fields"].(map[string]any); r.status != 400 || fields["tile"] != "too_large" {
		t.Fatalf("too large content: %d %s", r.status, r.raw)
	}
	if e.rows("") != 0 {
		t.Fatalf("invalid calls stored %d rows", e.rows(""))
	}
}

// Acceptance 4 at the source: a valid call shows on the desk of the
// account, a second one replaces it, "tile": null removes it.
func TestModuleEndpointStoresReplacesRemoves(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	other := e.beekeeper()
	r := e.post(countBody(a, nil), auth)
	if r.status != http.StatusAccepted || r.raw != "{}\n" {
		t.Fatalf("%d %q", r.status, r.raw)
	}
	items := e.items(a)
	if len(items) != 1 || items[0].ID != "imkerei" || items[0].Kind != desk.KindCount || *items[0].Count != 3 ||
		items[0].Title.ByLang["de"] != "Offene Kontrollen" || items[0].URL != moduleURL+"kontrollen" {
		t.Fatalf("items = %+v", items)
	}
	if len(e.items(other)) != 0 || e.rows("") != 1 {
		t.Fatalf("other account: %v, rows %d", e.items(other), e.rows(""))
	}

	// Replaced by a list without a link: the tile leads to the module.
	r = e.post(tileWith(a, map[string]any{"type": "list", "count": nil, "url": nil, "rows": []any{
		map[string]any{"title": map[string]any{"de": "Stand 1"}, "url": moduleURL + "staende/1"},
		map[string]any{"title": map[string]any{"de": "Stand 2"}, "url": "/hilfe"},
		map[string]any{"title": map[string]any{"de": "Stand 3"}},
	}}), auth)
	items = e.items(a)
	if r.status != http.StatusAccepted || e.rows("") != 1 || len(items) != 1 || items[0].Kind != desk.KindList || items[0].Count != nil ||
		items[0].URL != moduleURL || len(items[0].Rows) != 3 || items[0].Rows[0].URL != moduleURL+"staende/1" || items[0].Rows[2].URL != "" {
		t.Fatalf("replaced: %d %+v", r.status, items)
	}

	// An event in the future, written in another zone, read in UTC.
	r = e.post(tileWith(a, map[string]any{"type": "event", "count": nil, "at": "2026-10-26T18:30:00+02:00", "title": map[string]any{"de": "Imkertreffen"}}), auth)
	items = e.items(a)
	if r.status != http.StatusAccepted || len(items) != 1 || items[0].Kind != desk.KindEvent ||
		!items[0].At.Equal(time.Date(2026, 10, 26, 16, 30, 0, 0, time.UTC)) {
		t.Fatalf("event: %d %+v", r.status, items)
	}

	r = e.post(countBody(a, map[string]any{"tile": nil, "ttl": nil}), auth)
	if r.status != http.StatusBadRequest {
		t.Fatalf("without tile: %d", r.status)
	}
	r = e.post(`{"to":{"subject":"`+subject("imkerei", a)+`"},"tile":null}`, auth)
	if r.status != http.StatusAccepted || r.raw != "{}\n" || e.rows("") != 0 || len(e.items(a)) != 0 {
		t.Fatalf("removed: %d %s, rows %d", r.status, r.raw, e.rows(""))
	}
	// Removing what is not there is fine.
	if r := e.post(`{"to":{"subject":"`+subject("imkerei", a)+`"},"tile":null}`, auth); r.status != http.StatusAccepted {
		t.Fatalf("removed twice: %d", r.status)
	}
}

// Acceptance 5: whatever the account, the answer is the same 202 {}; only
// the own subject of an active account that may see the module stores.
func TestModuleEndpointSameAnswer(t *testing.T) {
	e := newEnv(t)
	seeing := e.beekeeper()
	blind := e.account()
	locked := e.beekeeper()
	e.lock(locked)
	var answers []string
	for _, sub := range []string{
		subject("brett", seeing), // the subject another module knows
		subject("imkerei", blind),
		subject("imkerei", locked),
		strings.Repeat("A", 43), // nobody
		subject("imkerei", seeing),
	} {
		r := e.post(countBody(seeing, map[string]any{"to": map[string]any{"subject": sub}}), auth)
		answers = append(answers, fmt.Sprint(r.status, r.header.Get("Content-Type"), r.raw))
	}
	for _, a := range answers[1:] {
		if a != answers[0] {
			t.Fatalf("answers differ: %q", answers)
		}
	}
	if e.rows(seeing) != 1 || e.rows("") != 1 {
		t.Fatalf("rows: seeing %d, all %d", e.rows(seeing), e.rows(""))
	}
	// Removing for an invisible account answers the same and touches nothing.
	if r := e.post(`{"to":{"subject":"`+subject("imkerei", blind)+`"},"tile":null}`, auth); r.status != 202 || e.rows("") != 1 {
		t.Fatalf("remove for blind: %d, rows %d", r.status, e.rows(""))
	}
	// A module without provides.rights is seen by everyone; it writes under
	// its own ID.
	r := e.post(map[string]any{
		"to": map[string]any{"subject": subject("brett", blind)}, "tile": map[string]any{"type": "count", "title": map[string]any{"de": "Neue Aushänge"}, "count": 0},
	}, basic("brett", "secret-brett"))
	var module string
	if err := e.st.DB().QueryRow(`SELECT module_id FROM module_tiles WHERE account_id = ?`, blind).Scan(&module); r.status != 202 || err != nil || module != "brett" {
		t.Fatalf("brett: %d, module %q (%v)", r.status, module, err)
	}
	// The subject is not stored.
	var n int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM module_tiles WHERE content LIKE ?`, "%"+subject("brett", blind)+"%").Scan(&n); err != nil || n != 0 {
		t.Fatalf("subject stored: %d (%v)", n, err)
	}
}

// Acceptance 6: after ttl the entry is gone at once and the row with the
// next purge; an event that has begun does not show.
func TestExpiry(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	if r := e.post(countBody(a, map[string]any{"ttl": MinTTL}), auth); r.status != 202 {
		t.Fatal(r.raw)
	}
	var expires string
	if err := e.st.DB().QueryRow(`SELECT expires_at FROM module_tiles`).Scan(&expires); err != nil || expires != "2026-10-25T08:05:00Z" {
		t.Fatalf("expires_at = %q (%v)", expires, err)
	}
	e.now = e.now.Add(MinTTL*time.Second - time.Second)
	if len(e.items(a)) != 1 {
		t.Fatal("gone before ttl")
	}
	if n, err := e.s.Purge(t.Context()); err != nil || n != 0 {
		t.Fatalf("purge before ttl: %d %v", n, err)
	}
	e.now = e.now.Add(time.Second)
	if len(e.items(a)) != 0 {
		t.Fatal("shown after ttl")
	}
	if e.rows("") != 1 {
		t.Fatal("reading deleted the row; only the purge does")
	}
	if n, err := Purge(t.Context(), e.st, e.now); err != nil || n != 1 || e.rows("") != 0 {
		t.Fatalf("purge: %d %v, rows %d", n, err, e.rows(""))
	}

	// The default ttl is a day.
	e.post(countBody(a, map[string]any{"ttl": nil}), auth)
	if err := e.st.DB().QueryRow(`SELECT expires_at FROM module_tiles`).Scan(&expires); err != nil || expires != "2026-10-26T08:05:00Z" {
		t.Fatalf("default expires_at = %q (%v)", expires, err)
	}

	// An event: shown until it begins, not after.
	at := e.now.Add(time.Hour).Format(time.RFC3339)
	e.post(tileWith(a, map[string]any{"type": "event", "count": nil, "at": at}), auth)
	if len(e.items(a)) != 1 {
		t.Fatal("future event not shown")
	}
	e.now = e.now.Add(time.Hour)
	if len(e.items(a)) != 0 {
		t.Fatal("event shown once it began")
	}
	// One that is past already when sent is accepted but never shown.
	e.post(tileWith(a, map[string]any{"type": "event", "count": nil, "at": "2020-01-01T00:00:00Z"}), auth)
	if len(e.items(a)) != 0 {
		t.Fatal("past event shown")
	}
}

// Acceptance 7: the rows go with the account; a lost right or a removed
// client hides the entry.
func TestAccountRightsAndClients(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	e.post(countBody(a, nil), auth)
	e.post(map[string]any{"to": map[string]any{"subject": subject("brett", a)}, "tile": map[string]any{"type": "count", "title": map[string]any{"de": "Neu"}, "count": 1}}, basic("brett", "secret-brett"))
	if got := e.items(a); len(got) != 2 || got[0].ID != "imkerei" || got[1].ID != "brett" {
		t.Fatalf("items in registration order: %+v", got)
	}
	e.order = []string{"brett", "imkerei"}
	if got := e.items(a); got[0].ID != "brett" {
		t.Fatalf("order: %+v", got)
	}

	e.rights.set(a)
	if got := e.items(a); len(got) != 1 || got[0].ID != "brett" {
		t.Fatalf("after losing the right: %+v", got)
	}
	e.rights.set(a, "imkerei.staende.lesen")
	delete(e.modules, "imkerei")
	if got := e.items(a); len(got) != 1 || got[0].ID != "brett" {
		t.Fatalf("after removing the client: %+v", got)
	}
	// The permission or the type taken out of the manifest hides it too.
	brett := *e.modules["brett"]
	brett.Permissions = nil
	e.modules["brett"] = &brett
	if got := e.items(a); len(got) != 0 {
		t.Fatalf("without permission: %+v", got)
	}

	e.exec(`DELETE FROM accounts WHERE id = ?`, a)
	if e.rows("") != 0 {
		t.Fatalf("%d rows after deleting the account", e.rows(""))
	}
}

// Acceptance 8: logs name the module or the claimed client, a reason and
// a count, never subject, account, title or content.
func TestModuleLogs(t *testing.T) {
	e := newEnv(t)
	a := e.beekeeper()
	e.post(countBody(a, nil), basic("gibt-es", "secret-gibt-es"))
	e.post(countBody(a, nil), basic("x y<script>", "z"))
	e.post(countBody(a, nil), basic("still", "secret-still"))
	e.post(tileWith(a, map[string]any{"title": map[string]any{"de": strings.Repeat("Geheim", 30)}, "url": "https://evil.example/geheim"}), auth)
	e.post(countBody(a, map[string]any{"tile": "Geheim"}), auth)
	e.post(countBody(a, nil), auth)
	logs := e.logs.String()
	for _, s := range []string{"secret-", "Geheim", "Offene Kontrollen", "evil.example", "kontrollen", a, subject("imkerei", a), "<script>"} {
		if strings.Contains(logs, s) {
			t.Errorf("logs contain %q:\n%s", s, logs)
		}
	}
	for _, s := range []string{"client=gibt-es", "client=invalid", "module=still reason=no_permission", "module=imkerei reason=invalid fields=2", "module=imkerei reason=invalid_body"} {
		if !strings.Contains(logs, s) {
			t.Errorf("logs lack %q:\n%s", s, logs)
		}
	}
}

// Acceptance 10: with 1 000 active accounts a call stays below 200 ms.
func TestModuleEndpointSpeed(t *testing.T) {
	e := newEnv(t)
	tx, err := e.st.DB().Begin()
	if err != nil {
		t.Fatal(err)
	}
	for i := range 1000 {
		if _, err := tx.Exec(`INSERT INTO accounts (id, display_name, created_at) VALUES (?, 'A', '2026-01-01T00:00:00Z')`,
			fmt.Sprintf("10000000-0000-4000-8000-%012d", i)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	last := "10000000-0000-4000-8000-000000000999"
	e.rights.set(last, "imkerei.staende.lesen")
	body := countBody(last, nil)
	e.post(body, auth) // warm up
	start := time.Now()
	r := e.post(body, auth)
	if d := time.Since(start); r.status != 202 || d > 200*time.Millisecond {
		t.Fatalf("%d after %v", r.status, d)
	}
	if e.rows(last) != 1 {
		t.Fatal("not stored")
	}
}

func TestNewNeedsDependencies(t *testing.T) {
	e := newEnv(t)
	if _, err := New(Options{Store: e.st}); err == nil {
		t.Fatal("New without rights, clients and modules")
	}
	// An address that is no URL is left out: the module may then link only
	// to the core.
	if _, _, ok := e.s.moduleURL("kaputt"); ok || e.s.validURL("kaputt", "https://kaputt/") {
		t.Fatal("invalid module address kept")
	}
}

// Acceptance 4 and 5: after the module is known, every answer waits for
// the floor once before its first byte, whatever happened to the subject;
// a wrong secret does not wait.
func TestModuleFloor(t *testing.T) {
	e := newEnv(t)
	seeing := e.beekeeper()
	blind := e.account()
	locked := e.beekeeper()
	e.lock(locked)
	rec := &pacetest.Recorder{}
	e.s.floor = rec.Floor()
	h := rec.Wrap(e.s.ModuleHandler())
	for _, tc := range []struct {
		name   string
		body   any
		auth   func(*http.Request)
		status int
	}{
		{"hit", countBody(seeing, nil), auth, 202},
		{"unknown subject", countBody(seeing, map[string]any{"to": map[string]any{"subject": strings.Repeat("A", 43)}}), auth, 202},
		{"locked account", countBody(locked, nil), auth, 202},
		{"no module right", countBody(blind, nil), auth, 202},
		{"invalid body", "kaputt", auth, 400},
		{"invalid field", tileWith(seeing, map[string]any{"count": -1}), auth, 400},
		{"too large", tileWith(seeing, map[string]any{"url": "/" + strings.Repeat("x", 17<<10)}), auth, 413},
		{"forbidden", countBody(seeing, nil), basic("still", "secret-still"), 403},
		{"wrong secret", countBody(seeing, nil), basic("imkerei", "falsch"), 401},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec.Reset()
			var data []byte
			if s, ok := tc.body.(string); ok {
				data = []byte(s)
			} else {
				data, _ = json.Marshal(tc.body)
			}
			req := httptest.NewRequest("POST", ModulePath, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			tc.auth(req)
			w := httptest.NewRecorder()
			h.ServeHTTP(w, req)
			if w.Code != tc.status {
				t.Fatalf("%d %s", w.Code, w.Body)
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
	if e.rows(seeing) != 1 || e.rows("") != 1 {
		t.Fatalf("rows %d of %d", e.rows(seeing), e.rows(""))
	}
}
