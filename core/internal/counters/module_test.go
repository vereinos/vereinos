package counters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/pace/pacetest"
	"github.com/vereinos/vereinos/core/internal/topbar"
)

// Acceptance 3: credentials, permission, size and Content-Type; nothing
// is stored.
func TestModuleEndpointAccess(t *testing.T) {
	e := newEnv(t)
	a := e.chatter()
	big := report(a, 1)
	big["counts"] = append(big["counts"].([]any), map[string]any{"subject": strings.Repeat("x", 65<<10), "unread": 1})
	for _, tc := range []struct {
		name   string
		body   any
		mods   []func(*http.Request)
		status int
		code   string
	}{
		{"no credentials", report(a, 1), nil, 401, "invalid_client"},
		{"wrong secret", report(a, 1), []func(*http.Request){basic("chat", "secret-brett")}, 401, "invalid_client"},
		{"unknown client", report(a, 1), []func(*http.Request){basic("gibt-es", "secret-gibt-es")}, 401, "invalid_client"},
		{"bearer instead of basic", report(a, 1), []func(*http.Request){func(r *http.Request) { r.Header.Set("Authorization", "Bearer x") }}, 401, "invalid_client"},
		{"cookie instead of basic", report(a, 1), []func(*http.Request){func(r *http.Request) { r.AddCookie(&http.Cookie{Name: "vos_session", Value: "x"}) }}, 401, "invalid_client"},
		{"without permission", report(a, 1), []func(*http.Request){basic("still", "secret-still")}, 403, "forbidden"},
		{"too large", big, []func(*http.Request){auth}, 413, "too_large"},
		{"not json", report(a, 1), []func(*http.Request){auth, func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }}, 415, "unsupported_media_type"},
		{"no json", "kaputt", []func(*http.Request){auth}, 400, "invalid_body"},
		{"two values", `{"counter":"chat"} {}`, []func(*http.Request){auth}, 400, "invalid_body"},
		{"unknown field", with(report(a, 1), map[string]any{"source": "chat"}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"unknown entry field", with(report(a, 1), map[string]any{"counts": []any{map[string]any{"subject": subject("chat", a), "unread": 1, "name": "x"}}}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"unread as text", with(report(a, 1), map[string]any{"counts": []any{map[string]any{"subject": subject("chat", a), "unread": "1"}}}), []func(*http.Request){auth}, 400, "invalid_body"},
		{"counts as object", with(report(a, 1), map[string]any{"counts": map[string]any{}}), []func(*http.Request){auth}, 400, "invalid_body"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.post(tc.body, tc.mods...)
			if r.status != tc.status || r.body["error"] != tc.code || r.header.Get("Cache-Control") != "no-store" {
				t.Fatalf("%d %s", r.status, r.raw)
			}
			// A 403 names the permission from the module's manifest, nothing else.
			if tc.status == 403 && strings.TrimSpace(r.raw) != `{"error":"forbidden","rights":["core.counters.write"]}` {
				t.Fatalf("403 body %s", r.raw)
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
// stored, not even the valid entries of the same call.
func TestModuleEndpointValidation(t *testing.T) {
	e := newEnv(t)
	a, b := e.chatter(), e.chatter()
	many := func(n int) []any {
		out := []any{}
		for i := range n {
			out = append(out, map[string]any{"subject": subject("chat", strconv.Itoa(i)), "unread": 1})
		}
		return out
	}
	entry := func(over map[string]any) []any {
		m := map[string]any{"subject": subject("chat", a), "unread": 1}
		for k, v := range over {
			if v == nil {
				delete(m, k)
			} else {
				m[k] = v
			}
		}
		return []any{map[string]any{"subject": subject("chat", b), "unread": 2}, m}
	}
	for _, tc := range []struct {
		name  string
		body  map[string]any
		field string
		code  string
	}{
		{"no counter", with(report(a, 1), map[string]any{"counter": nil}), "counter", "required"},
		{"unknown counter", with(report(a, 1), map[string]any{"counter": "inbox"}), "counter", "unknown"},
		{"empty counter", with(report(a, 1), map[string]any{"counter": ""}), "counter", "unknown"},
		{"no counts", with(report(a, 1), map[string]any{"counts": nil}), "counts", "required"},
		{"no entries", with(report(a, 1), map[string]any{"counts": []any{}}), "counts", "invalid"},
		{"501 entries", with(report(a, 1), map[string]any{"counts": many(MaxEntries + 1)}), "counts", "invalid"},
		{"no subject", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"subject": nil})}), "counts.1.subject", "required"},
		{"account ID as subject", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"subject": a})}), "counts.1.subject", "invalid"},
		{"duplicate subject", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"subject": subject("chat", b)})}), "counts.1.subject", "duplicate"},
		{"no unread", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"unread": nil})}), "counts.1.unread", "required"},
		{"negative unread", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"unread": -1})}), "counts.1.unread", "invalid"},
		{"too large unread", with(report(a, 1), map[string]any{"counts": entry(map[string]any{"unread": MaxUnread + 1})}), "counts.1.unread", "invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := e.post(tc.body, auth)
			fields, _ := r.body["fields"].(map[string]any)
			if r.status != http.StatusBadRequest || r.body["error"] != "invalid" || fields[tc.field] != tc.code {
				t.Fatalf("%d %s, want 400 invalid with %s=%s", r.status, r.raw, tc.field, tc.code)
			}
			if e.rows("") != 0 {
				t.Fatalf("stored %d rows", e.rows(""))
			}
		})
	}
	// Several problems at once come as one answer.
	r := e.post(map[string]any{"counts": []any{map[string]any{}}}, auth)
	fields, _ := r.body["fields"].(map[string]any)
	if r.status != 400 || len(fields) != 3 || fields["counter"] != "required" || fields["counts.0.subject"] != "required" || fields["counts.0.unread"] != "required" {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if !strings.Contains(e.logs.String(), "reason=invalid fields=3") {
		t.Fatalf("log:\n%s", e.logs.String())
	}
}

// Acceptance 4: one call with 500 entries, among them own, foreign,
// unknown and locked accounts, answers 202 {} byte for byte the same;
// only the own active accounts with sight of the module are stored, and
// the floor sleeps once for every call.
func TestModuleReportMixed(t *testing.T) {
	e := newEnv(t)
	rec := &pacetest.Recorder{}
	e.s.floor = rec.Floor()
	seeing, blind, locked := e.chatter(), e.account(), e.chatter()
	e.lock(locked)
	counts := []any{
		map[string]any{"subject": subject("chat", seeing), "unread": 3},
		map[string]any{"subject": subject("chat", blind), "unread": 4},
		map[string]any{"subject": subject("chat", locked), "unread": 5},
		map[string]any{"subject": subject("brett", seeing), "unread": 6},
		map[string]any{"subject": strings.Repeat("A", 43), "unread": 7},
	}
	for len(counts) < MaxEntries {
		counts = append(counts, map[string]any{"subject": subject("chat", "nobody-"+strconv.Itoa(len(counts))), "unread": len(counts)})
	}
	body := map[string]any{"counter": "chat", "counts": counts}
	first := e.post(body, auth)
	if first.status != http.StatusAccepted || first.raw != "{}\n" {
		t.Fatalf("%d %q", first.status, first.raw)
	}
	if err := rec.CheckOnce(); err != nil {
		t.Fatal(err)
	}
	if e.rows("") != 1 {
		t.Fatalf("rows = %d, want only the seeing account", e.rows(""))
	}
	if n, exp := e.stored(seeing); n != 3 || exp != "2026-11-01T08:00:00Z" {
		t.Fatalf("stored %d until %s", n, exp)
	}
	// A call of misses only answers the same bytes with the same wait.
	rec.Reset()
	misses := map[string]any{"counter": "chat", "counts": counts[1:]}
	if r := e.post(misses, auth); r.status != first.status || r.raw != first.raw || r.header.Get("Content-Type") != first.header.Get("Content-Type") {
		t.Fatalf("misses: %d %q", r.status, r.raw)
	}
	if err := rec.CheckOnce(); err != nil {
		t.Fatal(err)
	}
	// A refused call waits as well.
	rec.Reset()
	if r := e.post(with(report(seeing, 1), map[string]any{"counter": "inbox"}), auth); r.status != 400 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if err := rec.CheckOnce(); err != nil {
		t.Fatal(err)
	}
	// Before the credentials are checked there is no floor.
	rec.Reset()
	if r := e.post(report(seeing, 1)); r.status != 401 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if err := rec.CheckNone(); err != nil {
		t.Fatal(err)
	}
	// Acceptance 7: no subject, account ID or number in the log.
	logs := e.logs.String()
	for _, leak := range []string{seeing, blind, locked, subject("chat", seeing), subject("brett", seeing), "unread=3", "=3 "} {
		if strings.Contains(logs, leak) {
			t.Fatalf("log holds %q:\n%s", leak, logs)
		}
	}
}

// Acceptance 5: 0 deletes the row, a number sets the end to now plus 7
// days, an expired row reads as 0 and the purge deletes it; the account
// and the client take their rows along.
func TestModuleLifecycle(t *testing.T) {
	e := newEnv(t)
	a, b := e.chatter(), e.chatter()
	if r := e.post(report(a, 2, b, 9), auth); r.status != 202 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if c, err := e.count(a); err != nil || c != (topbar.Count{Unread: 2, URL: chatURL}) {
		t.Fatalf("count = %+v, %v", c, err)
	}
	// A new report replaces the number and renews the end.
	e.now = e.now.Add(time.Hour)
	if r := e.post(report(a, 5), auth); r.status != 202 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if n, exp := e.stored(a); n != 5 || exp != "2026-11-01T09:00:00Z" {
		t.Fatalf("stored %d until %s", n, exp)
	}
	// 0 deletes.
	if r := e.post(report(a, 0), auth); r.status != 202 || e.rows(a) != 0 || e.rows(b) != 1 {
		t.Fatalf("%d %s, rows %d/%d", r.status, r.raw, e.rows(a), e.rows(b))
	}
	if c, err := e.count(a); err != nil || c != (topbar.Count{Unread: 0, URL: chatURL}) {
		t.Fatalf("count after 0 = %+v, %v", c, err)
	}
	// Expired: read as 0, then purged.
	e.now = e.now.Add(TTL)
	if c, err := e.count(b); err != nil || c.Unread != 0 {
		t.Fatalf("expired count = %+v, %v", c, err)
	}
	if n, err := e.s.Purge(context.Background()); err != nil || n != 1 || e.rows("") != 0 {
		t.Fatalf("purge: %d, %v, rows %d", n, err, e.rows(""))
	}
	// Cascade: the account and the client.
	c := e.chatter()
	if r := e.post(report(b, 1, c, 1), auth); r.status != 202 || e.rows("") != 2 {
		t.Fatalf("%d %s, rows %d", r.status, r.raw, e.rows(""))
	}
	e.exec(`DELETE FROM accounts WHERE id = ?`, b)
	if e.rows("") != 1 {
		t.Fatalf("rows after account deletion = %d", e.rows(""))
	}
	e.exec(`DELETE FROM oidc_clients WHERE id = 'chat'`)
	if e.rows("") != 0 {
		t.Fatalf("rows after client deletion = %d", e.rows(""))
	}
}

// Acceptance 6: the counter of the bar names the first registered module
// that may write the key and has an address; without one, without the
// address or without sight of the module the key is hidden.
func TestCounter(t *testing.T) {
	e := newEnv(t)
	a, blind := e.chatter(), e.account()
	if c := e.s.Counter(); c.Key() != topbar.KeyChat {
		t.Fatalf("key = %q", c.Key())
	}
	if c, err := e.count(a); err != nil || c != (topbar.Count{Unread: 0, URL: chatURL}) {
		t.Fatalf("without row: %+v, %v", c, err)
	}
	if _, err := e.count(blind); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("without sight: %v", err)
	}
	if r := e.post(report(a, 7), auth); r.status != 202 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if c, err := e.count(a); err != nil || c.Unread != 7 {
		t.Fatalf("with row: %+v, %v", c, err)
	}
	// Without an address of the module: hidden, the row stays.
	delete(e.urls, "chat")
	if _, err := e.count(a); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("without address: %v", err)
	}
	e.urls["chat"] = "nicht da"
	if _, err := e.count(a); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("with an invalid address: %v", err)
	}
	e.urls["chat"] = chatURL
	// The module loses the key, then the permission, then is gone.
	e.modules["chat"].Provides.Counters = nil
	if _, err := e.count(a); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("without key: %v", err)
	}
	e.modules["chat"] = chat()
	e.modules["chat"].Permissions = nil
	if _, err := e.count(a); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("without permission: %v", err)
	}
	e.order = []string{"still", "brett"}
	if _, err := e.count(a); !errors.Is(err, topbar.ErrHidden) {
		t.Fatalf("without module: %v", err)
	}
	// The first provider in registration order wins; a module everybody
	// sees shows 0 to the blind account.
	e.modules["chat"] = chat()
	other := chat()
	other.ID, other.Provides.Rights = "brett", nil
	e.modules["brett"] = other
	e.order = []string{"brett", "chat"}
	if c, err := e.count(blind); err != nil || c != (topbar.Count{Unread: 0, URL: "https://brett-a1b2c3d4.verein.example/"}) {
		t.Fatalf("first provider: %+v, %v", c, err)
	}
	if e.rows(a) != 1 {
		t.Fatalf("rows = %d, the hidden counter deleted them", e.rows(a))
	}
}

// Counter honours the context of the bar.
func TestCounterContext(t *testing.T) {
	e := newEnv(t)
	a := e.chatter()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := e.s.Counter().Count(ctx, a); err == nil {
		t.Fatal("no error with a cancelled context")
	}
}

// A miss (unknown subject, locked account, no sight) waits for the write
// lock like a hit, for storing and for deleting.
func TestModuleMissWaitsForWriteLock(t *testing.T) {
	e := newEnv(t)
	seeing, blind, locked := e.chatter(), e.account(), e.chatter()
	e.lock(locked)
	unknown := strings.Repeat("A", 43)
	for _, tc := range []struct {
		name string
		body map[string]any
	}{
		{"hit", report(seeing, 1)},
		{"unknown subject", map[string]any{"counter": "chat", "counts": []any{map[string]any{"subject": unknown, "unread": 1}}}},
		{"locked account", report(locked, 1)},
		{"no sight", report(blind, 1)},
		{"delete hit", report(seeing, 0)},
		{"delete unknown subject", map[string]any{"counter": "chat", "counts": []any{map[string]any{"subject": unknown, "unread": 0}}}},
		{"delete locked account", report(locked, 0)},
		{"delete no sight", report(blind, 0)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.body)
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest("POST", ModulePath, bytes.NewReader(data))
			req.Header.Set("Content-Type", "application/json")
			auth(req)
			pacetest.CheckWaitsForWriteLock(t, e.st.DB(), e.s.ModuleHandler(), req, http.StatusAccepted)
		})
	}
	if e.rows("") != 0 {
		t.Fatalf("rows %d, want none after the deletion", e.rows(""))
	}
}

// A body over the limit closes the connection, also behind the floor.
func TestModuleTooLargeCloses(t *testing.T) {
	e := newEnv(t)
	pacetest.CheckTooLargeCloses(t, e.s.ModuleHandler(), "POST", ModulePath, maxBody, auth)
}

// The subject is computed once per account and call, whatever the number
// of entries.
func TestModuleSubjectsOnce(t *testing.T) {
	e := newEnv(t)
	for range 5 {
		e.chatter()
	}
	c := &countingClients{fakeClients: fakeClients{e}}
	e.s.clients = c
	body := map[string]any{"counter": "chat", "counts": []any{}}
	for i := range 20 {
		body["counts"] = append(body["counts"].([]any), map[string]any{"subject": subject("chat", fmt.Sprint(i)), "unread": 1})
	}
	if r := e.post(body, auth); r.status != 202 {
		t.Fatalf("%d %s", r.status, r.raw)
	}
	if c.n != 5 {
		t.Fatalf("subjects computed: %d, want 5 (once per active account)", c.n)
	}
}

type countingClients struct {
	fakeClients
	n int
}

func (c *countingClients) Subject(clientID, accountID string) string {
	c.n++
	return c.fakeClients.Subject(clientID, accountID)
}
