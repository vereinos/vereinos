package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/vereinos/vereinos/core/internal/access"
)

type resp struct {
	status int
	body   map[string]any
	header http.Header
}

func serve(t *testing.T, h http.Handler, method, path, account string, body any, mods ...func(*http.Request)) resp {
	t.Helper()
	var data []byte
	switch b := body.(type) {
	case nil:
	case string:
		data = []byte(b)
	default:
		var err error
		if data, err = json.Marshal(b); err != nil {
			t.Fatal(err)
		}
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(data))
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if account != "" {
		req.Header.Set("X-Test-Account", account)
	}
	for _, m := range mods {
		m(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	r := resp{status: rec.Code, header: rec.Header()}
	_ = json.Unmarshal(rec.Body.Bytes(), &r.body)
	return r
}

func (e *env) handler() http.Handler {
	e.t.Helper()
	h, err := NewHandler(e.s, headerID{})
	if err != nil {
		e.t.Fatal(err)
	}
	return h
}

func items(r resp) []map[string]any {
	list, _ := r.body["items"].([]any)
	out := []map[string]any{}
	for _, v := range list {
		m, _ := v.(map[string]any)
		out = append(out, m)
	}
	return out
}

// Acceptance 6: the list holds only own entries and pages with before;
// read on a foreign ID is 404; read-all marks all own ones read.
func TestSessionAPI(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	a, _ := e.account(false)
	b, _ := e.account(false)
	e.rights[a] = []access.Right{"imkerei.staende.lesen"}
	for i := range 3 {
		n := note(Recipient{AccountID: a}, fmt.Sprint(i))
		n.Title = map[string]string{"de": fmt.Sprint("n", i)}
		e.send(n)
	}
	mod := note(Recipient{AccountID: a}, "m")
	mod.Source, mod.Kind, mod.URL, mod.Text = "imkerei", "feed", moduleURL, map[string]string{"de": "<b>Text</b>"}
	e.send(mod)
	e.send(note(Recipient{AccountID: b}, "b"))

	for _, path := range []string{Prefix, Prefix + "/x/read", ReadAllPath, SettingsPath} {
		method := "GET"
		if strings.HasSuffix(path, "read") || strings.HasSuffix(path, "read-all") {
			method = "POST"
		}
		if r := serve(t, h, method, path, "", nil); r.status != http.StatusUnauthorized || r.body["error"] != "unauthenticated" {
			t.Errorf("%s %s without session: %d %v", method, path, r.status, r.body)
		}
	}

	r := serve(t, h, "GET", Prefix+"?limit=2", a, nil)
	got := items(r)
	if r.status != http.StatusOK || r.header.Get("Cache-Control") != "no-store" || len(got) != 2 || r.body["more"] != true {
		t.Fatalf("page 1: %d %v %v", r.status, r.body, r.header)
	}
	first := got[0]
	name, _ := first["sourceName"].(map[string]any)
	text, _ := first["text"].(map[string]any)
	if first["source"] != "imkerei" || first["kind"] != "feed" || first["url"] != moduleURL || first["read"] != false ||
		first["importance"] != "normal" || name["de"] != "Imkerei" || text["de"] != "<b>Text</b>" || first["createdAt"] != "2026-10-25T08:00:00Z" {
		t.Fatalf("first item = %v", first)
	}
	if _, ok := got[1]["sourceName"]; ok || got[1]["url"] != nil {
		t.Fatalf("core item = %v", got[1])
	}
	r = serve(t, h, "GET", Prefix+"?limit=2&before="+url.QueryEscape(got[1]["id"].(string)), a, nil)
	if got := items(r); len(got) != 2 || r.body["more"] != false || got[1]["title"].(map[string]any)["de"] != "n0" {
		t.Fatalf("page 2: %v", r.body)
	}
	if got := items(serve(t, h, "GET", Prefix, b, nil)); len(got) != 1 {
		t.Fatalf("b sees %v", got)
	}
	for _, q := range []string{"?limit=0", "?limit=51", "?limit=x", "?before=" + strings.Repeat("x", 65)} {
		if r := serve(t, h, "GET", Prefix+q, a, nil); r.status != http.StatusBadRequest || r.body["error"] != "invalid" {
			t.Errorf("%s: %d %v", q, r.status, r.body)
		}
	}
	bID := items(serve(t, h, "GET", Prefix, b, nil))[0]["id"].(string)
	if r := serve(t, h, "GET", Prefix+"?before="+bID, a, nil); r.status != http.StatusBadRequest {
		t.Errorf("foreign cursor: %d %v", r.status, r.body)
	}

	if r := serve(t, h, "POST", Prefix+"/"+bID+"/read", a, nil); r.status != http.StatusNotFound || r.body["error"] != "not_found" {
		t.Fatalf("foreign read: %d %v", r.status, r.body)
	}
	if r := serve(t, h, "POST", Prefix+"/"+first["id"].(string)+"/read", a, nil); r.status != http.StatusNoContent {
		t.Fatalf("read: %d %v", r.status, r.body)
	}
	if got := items(serve(t, h, "GET", Prefix, a, nil)); got[0]["read"] != true || got[1]["read"] != false {
		t.Fatalf("after read: %v", got)
	}
	if r := serve(t, h, "POST", ReadAllPath, a, nil); r.status != http.StatusNoContent {
		t.Fatalf("read-all: %d", r.status)
	}
	for _, it := range items(serve(t, h, "GET", Prefix, a, nil)) {
		if it["read"] != true {
			t.Fatalf("unread after read-all: %v", it)
		}
	}
	if n, _ := e.s.UnreadCount(context.Background(), b); n != 1 {
		t.Fatalf("read-all of a changed b: %d", n)
	}
	if r := serve(t, h, "DELETE", Prefix, a, nil); r.status != http.StatusMethodNotAllowed {
		t.Fatalf("DELETE: %d", r.status)
	}
}

func sources(r resp) map[string]map[string]any {
	out := map[string]map[string]any{}
	list, _ := r.body["sources"].([]any)
	for _, v := range list {
		m, _ := v.(map[string]any)
		out[m["source"].(string)] = m
	}
	return out
}

func mutedKinds(src map[string]any) string {
	var out []string
	kinds, _ := src["kinds"].([]any)
	for _, k := range kinds {
		m, _ := k.(map[string]any)
		if m["muted"] == true {
			out = append(out, m["kind"].(string))
		}
	}
	return strings.Join(out, ",")
}

// The settings list the senders the account may see; PUT replaces the
// mutes of the listed sources, and Send honours them (acceptance 8).
func TestSettingsAPI(t *testing.T) {
	e := newEnv(t)
	h := e.handler()
	imker, _ := e.account(false)
	other, _ := e.account(false)
	e.rights[imker] = []access.Right{"imkerei.staende.lesen"}

	r := serve(t, h, "GET", SettingsPath, imker, nil)
	list, _ := r.body["sources"].([]any)
	// Sorted by German name, then English: Imkerei, Notice board.
	if r.status != http.StatusOK || len(list) != 2 || list[0].(map[string]any)["source"] != "imkerei" || list[1].(map[string]any)["source"] != "brett" {
		t.Fatalf("settings: %d %v", r.status, r.body)
	}
	imk := sources(r)["imkerei"]
	if imk["muted"] != false || len(imk["kinds"].([]any)) != 2 || imk["name"].(map[string]any)["en"] != "Beekeeping" {
		t.Fatalf("imkerei = %v", imk)
	}
	// Without the right of imkerei only the notice board.
	if s := sources(serve(t, h, "GET", SettingsPath, other, nil)); len(s) != 1 || s["brett"] == nil {
		t.Fatalf("other sees %v", s)
	}

	r = serve(t, h, "PUT", SettingsPath, imker, map[string]any{"sources": []any{
		map[string]any{"source": "imkerei", "muted": false, "kinds": []any{map[string]any{"kind": "feed", "muted": true}}},
		map[string]any{"source": "brett", "muted": true},
	}})
	if r.status != http.StatusOK {
		t.Fatalf("put: %d %v", r.status, r.body)
	}
	s := sources(r)
	if s["imkerei"]["muted"] != false || mutedKinds(s["imkerei"]) != "feed" || s["brett"]["muted"] != true {
		t.Fatalf("after put: %v", r.body)
	}
	e.role("alle", imker, other)
	for _, kind := range []string{"feed", "varroa.check"} {
		n := note(Recipient{Role: "alle"}, kind)
		n.Source, n.Kind = "imkerei", kind
		e.send(n)
	}
	posted := note(Recipient{Role: "alle"}, "p")
	posted.Source, posted.Kind = "brett", "posted"
	e.send(posted)
	if e.count(imker) != 1 || e.count(other) != 3 {
		t.Fatalf("rows: imker %d (want only varroa.check), other %d", e.count(imker), e.count(other))
	}

	// A source left out stays; kinds left out of a listed source are no
	// longer muted.
	r = serve(t, h, "PUT", SettingsPath, imker, map[string]any{"sources": []any{map[string]any{"source": "imkerei", "muted": true}}})
	s = sources(r)
	if s["imkerei"]["muted"] != true || mutedKinds(s["imkerei"]) != "" || s["brett"]["muted"] != true {
		t.Fatalf("second put: %v", r.body)
	}

	for _, tc := range []struct {
		name   string
		body   any
		status int
		field  string
	}{
		{"no sources", map[string]any{}, 400, "sources"},
		{"unknown source", map[string]any{"sources": []any{map[string]any{"source": "gibt-es-nicht"}}}, 400, "sources.0.source"},
		{"source without permission", map[string]any{"sources": []any{map[string]any{"source": "still"}}}, 400, "sources.0.source"},
		{"empty source", map[string]any{"sources": []any{map[string]any{"source": ""}}}, 400, "sources.0.source"},
		{"duplicate source", map[string]any{"sources": []any{map[string]any{"source": "brett"}, map[string]any{"source": "brett"}}}, 400, "sources.1.source"},
		{"unknown kind", map[string]any{"sources": []any{map[string]any{"source": "brett", "kinds": []any{map[string]any{"kind": "feed"}}}}}, 400, "sources.0.kinds.0.kind"},
		{"duplicate kind", map[string]any{"sources": []any{map[string]any{"source": "brett", "kinds": []any{map[string]any{"kind": "posted"}, map[string]any{"kind": "posted"}}}}}, 400, "sources.0.kinds.1.kind"},
		{"too large", `{"sources": [` + strings.Repeat(`{"source": "brett"},`, 1000) + `{"source": "brett"}]}`, 400, "sources"},
		{"unknown field", map[string]any{"sources": []any{}, "x": 1}, 400, ""},
		{"no json", "kaputt", 400, ""},
		{"two values", `{"sources": []} {}`, 400, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := serve(t, h, "PUT", SettingsPath, other, tc.body)
			fields, _ := r.body["fields"].(map[string]any)
			if r.status != tc.status || (tc.field != "" && fields[tc.field] == nil) || (tc.field == "" && r.body["error"] != "invalid_body") {
				t.Fatalf("%d %v", r.status, r.body)
			}
		})
	}
	text := func(r *http.Request) { r.Header.Set("Content-Type", "text/plain") }
	if r := serve(t, h, "PUT", SettingsPath, other, `{"sources": []}`, text); r.status != http.StatusUnsupportedMediaType {
		t.Fatalf("text/plain: %d", r.status)
	}
	var mutes int
	if err := e.st.DB().QueryRow(`SELECT count(*) FROM notification_mutes WHERE account_id = ?`, other).Scan(&mutes); err != nil || mutes != 0 {
		t.Fatalf("refused puts stored %d mutes (%v)", mutes, err)
	}
}
