package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/directory"
	"vereinos.org/vereinos/modules/chat/internal/events"
	"vereinos.org/vereinos/modules/chat/internal/files"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

const moduleURL = "https://chat-k7m2qx9a.verein.example"

// cookieAuth takes the subject from the cookie "s"; the real sessions are
// tested in package login.
type cookieAuth struct{}

func (cookieAuth) Subject(r *http.Request) (string, bool) {
	c, err := r.Cookie("s")
	if err != nil || c.Value == "" {
		return "", false
	}
	return c.Value, true
}

type env struct {
	t    *testing.T
	srv  *httptest.Server
	st   *store.Store
	hub  *events.Hub
	api  *API
	opts Options
	data string // data directory: chat.db and files/
	dir  *files.Dir
	mu   sync.Mutex
	now  time.Time
	step time.Duration // added to now on every call of clock
}

// newEnv starts the API; burst is the rate limit burst (0: high enough
// to stay out of the way).
func newEnv(t *testing.T, hubOpts events.Options, burst ...int) *env {
	t.Helper()
	data := t.TempDir()
	st, err := store.Open(context.Background(), storetest.Migrated(t, filepath.Join(data, store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	dir, err := files.Open(data)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{t: t, st: st, data: data, dir: dir, now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC), step: time.Millisecond}
	if hubOpts.Now == nil {
		hubOpts.Now = e.peek
	}
	e.hub = events.NewHub(hubOpts)
	b := 100000
	if len(burst) > 0 {
		b = burst[0]
	}
	t.Cleanup(e.hub.Close)
	e.restart(Options{ModuleURL: moduleURL, Now: e.clock, Burst: b, Files: dir})
	return e
}

// restart serves a new API of e with opts.
func (e *env) restart(opts Options) {
	if e.srv != nil {
		e.srv.Close()
	}
	e.opts = opts
	e.api = New(e.st, e.hub, cookieAuth{}, opts)
	mux := http.NewServeMux()
	e.api.Register(mux)
	e.srv = httptest.NewServer(mux)
	e.t.Cleanup(e.srv.Close)
}

// clock advances by e.step (a millisecond unless a test fixes it) per
// call, so writes never share a time and the rate limit refills slowly.
func (e *env) clock() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now = e.now.Add(e.step)
	return e.now
}

// peek returns the time without moving it.
func (e *env) peek() time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.now
}

// setNow fixes the clock at t; it moves on only through setNow.
func (e *env) setNow(t time.Time) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.now, e.step = t, 0
}

func (e *env) account(subjects ...string) {
	e.t.Helper()
	for _, s := range subjects {
		now := e.clock()
		if err := e.st.SignIn(context.Background(), s, store.HashToken(s), now, now.Add(time.Hour)); err != nil {
			e.t.Fatal(err)
		}
	}
}

type reply struct {
	status int
	body   []byte
}

func (r reply) decode(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.body, v); err != nil {
		t.Fatalf("decode %s: %v", r.body, err)
	}
}

func (r reply) errCode() string {
	var e struct {
		Error string `json:"error"`
	}
	_ = json.Unmarshal(r.body, &e)
	return e.Error
}

// call sends a request as subject ("" = no session). Writes carry the
// right Origin and Content-Type unless headers override them.
func (e *env) call(subject, method, path string, body any, headers ...string) reply {
	e.t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case []byte:
		rd = bytes.NewReader(b)
	case string:
		rd = strings.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			e.t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, rd)
	if err != nil {
		e.t.Fatal(err)
	}
	if method != http.MethodGet {
		req.Header.Set("Origin", moduleURL)
		req.Header.Set("Content-Type", "application/json")
	}
	for i := 0; i+1 < len(headers); i += 2 {
		if headers[i+1] == "" {
			req.Header.Del(headers[i])
		} else {
			req.Header.Set(headers[i], headers[i+1])
		}
	}
	if subject != "" {
		req.AddCookie(&http.Cookie{Name: "s", Value: subject})
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return reply{status: resp.StatusCode, body: raw}
}

func (e *env) group(lead string, members ...string) store.Conversation {
	e.t.Helper()
	r := e.call(lead, "POST", "/api/v1/conversations/groups", map[string]any{"name": "Vorstand", "members": members})
	if r.status != 201 {
		e.t.Fatalf("create group: %d %s", r.status, r.body)
	}
	var c store.Conversation
	r.decode(e.t, &c)
	return c
}

func (e *env) post(subject string, conv int64, body string) store.Message {
	e.t.Helper()
	r := e.call(subject, "POST", fmt.Sprintf("/api/v1/conversations/%d/messages", conv), map[string]any{"body": body})
	if r.status != 201 {
		e.t.Fatalf("post: %d %s", r.status, r.body)
	}
	var m store.Message
	r.decode(e.t, &m)
	return m
}

func (e *env) list(subject string) []store.Summary {
	e.t.Helper()
	r := e.call(subject, "GET", "/api/v1/conversations", nil)
	if r.status != 200 {
		e.t.Fatalf("list: %d %s", r.status, r.body)
	}
	var out struct {
		Conversations []store.Summary `json:"conversations"`
	}
	r.decode(e.t, &out)
	return out.Conversations
}

// fakeDirectory is the member directory with fixed answers; checks counts
// the calls of Check.
type fakeDirectory struct {
	mu        sync.Mutex
	available bool
	people    []directory.Person
	checks    int
}

func (d *fakeDirectory) People(context.Context) ([]directory.Person, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.available {
		return nil, false
	}
	return append([]directory.Person(nil), d.people...), true
}

func (d *fakeDirectory) Name(_ context.Context, subject string) (string, bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.available {
		return "", false, false
	}
	for _, p := range d.people {
		if p.Subject == subject {
			return p.Name, true, true
		}
	}
	return "", false, true
}

func (d *fakeDirectory) Check(ctx context.Context, subjects []string) (bool, bool) {
	d.mu.Lock()
	d.checks++
	d.mu.Unlock()
	for _, s := range subjects {
		_, found, available := d.Name(ctx, s)
		if !available {
			return false, false
		}
		if !found {
			return false, true
		}
	}
	return true, d.available
}

func (d *fakeDirectory) set(available bool, people ...directory.Person) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.available, d.people = available, people
}

// withDirectory restarts the API of e with dir and the core address.
func (e *env) withDirectory(dir *fakeDirectory) {
	opts := e.opts
	opts.CoreURL, opts.Directory = "https://verein.example", dir
	e.restart(opts)
}

func TestMe(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	r := e.call("a", "GET", "/api/v1/me", nil)
	if r.status != 200 || strings.TrimSpace(string(r.body)) != `{"subject":"a","name":null,"core_url":"","files":{"max_bytes":26214400,"chunk_bytes":2097152}}` {
		t.Fatalf("%d %s", r.status, r.body)
	}
	dir := &fakeDirectory{}
	dir.set(true, directory.Person{Subject: "a", Name: "Ada"})
	e.withDirectory(dir)
	r = e.call("a", "GET", "/api/v1/me", nil)
	if r.status != 200 || strings.TrimSpace(string(r.body)) != `{"subject":"a","name":"Ada","core_url":"https://verein.example","files":{"max_bytes":26214400,"chunk_bytes":2097152}}` {
		t.Fatalf("%d %s", r.status, r.body)
	}
	// Not in the directory, or no directory: name is null.
	for _, available := range []bool{true, false} {
		dir.set(available)
		r = e.call("a", "GET", "/api/v1/me", nil)
		if !strings.Contains(string(r.body), `"name":null`) {
			t.Fatalf("available %v: %s", available, r.body)
		}
	}
	if r := e.call("", "GET", "/api/v1/me", nil); r.status != 401 {
		t.Fatalf("without session: %d", r.status)
	}
}

func TestPeople(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a")
	if r := e.call("a", "GET", "/api/v1/people", nil); r.status != 503 || r.errCode() != "directory_unavailable" {
		t.Fatalf("without directory: %d %s", r.status, r.body)
	}
	dir := &fakeDirectory{}
	e.withDirectory(dir)
	if r := e.call("a", "GET", "/api/v1/people", nil); r.status != 503 || r.errCode() != "directory_unavailable" {
		t.Fatalf("not available: %d %s", r.status, r.body)
	}
	dir.set(true, directory.Person{Subject: "a", Name: "Ada"}, directory.Person{Subject: "z", Name: "Zoe"})
	r := e.call("a", "GET", "/api/v1/people", nil)
	if r.status != 200 || strings.TrimSpace(string(r.body)) != `{"people":[{"subject":"a","name":"Ada"},{"subject":"z","name":"Zoe"}]}` {
		t.Fatalf("%d %s", r.status, r.body)
	}
	if r := e.call("", "GET", "/api/v1/people", nil); r.status != 401 {
		t.Fatalf("without session: %d", r.status)
	}
}

// TestAddWithDirectory: with an available directory, a subject must be in
// it and gets an account row; one only in accounts is refused. Without it
// part 1 holds (only accounts).
func TestAddWithDirectory(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("lead", "old")
	dir := &fakeDirectory{}
	dir.set(true, directory.Person{Subject: "lead", Name: "L"}, directory.Person{Subject: "fresh", Name: "F"}, directory.Person{Subject: "fresh2", Name: "F2"}, directory.Person{Subject: "fresh3", Name: "F3"})
	e.withDirectory(dir)
	accounts := func(subject string) bool {
		ex, err := e.st.Export(context.Background(), subject)
		if err != nil {
			t.Fatal(err)
		}
		return ex.Account != nil
	}

	r := e.call("lead", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "fresh"})
	if r.status != 201 || !accounts("fresh") {
		t.Fatalf("direct with directory subject: %d %s", r.status, r.body)
	}
	for _, tc := range []struct {
		name, path string
		body       any
	}{
		{"direct", "/api/v1/conversations/direct", map[string]string{"subject": "old"}},
		{"group", "/api/v1/conversations/groups", map[string]any{"name": "g", "members": []string{"fresh", "old"}}},
	} {
		if r := e.call("lead", "POST", tc.path, tc.body); r.status != 400 || r.errCode() != "unknown_subject" {
			t.Fatalf("%s with subject only in accounts: %d %s", tc.name, r.status, r.body)
		}
	}
	r = e.call("lead", "POST", "/api/v1/conversations/groups", map[string]any{"name": "g", "members": []string{"lead", "fresh2"}})
	if r.status != 201 || !accounts("fresh2") {
		t.Fatalf("group with directory subjects: %d %s", r.status, r.body)
	}
	var g store.Conversation
	r.decode(t, &g)
	path := fmt.Sprintf("/api/v1/conversations/%d/members", g.ID)
	if r := e.call("lead", "POST", path, map[string]string{"subject": "old"}); r.status != 400 || r.errCode() != "unknown_subject" {
		t.Fatalf("member only in accounts: %d %s", r.status, r.body)
	}
	if r := e.call("lead", "POST", path, map[string]string{"subject": "fresh3"}); r.status != 200 || !accounts("fresh3") {
		t.Fatalf("member from directory: %d %s", r.status, r.body)
	}
	if r := e.call("lead", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "lead"}); r.status != 400 || r.errCode() != "self" {
		t.Fatalf("oneself: %d %s", r.status, r.body)
	}

	// Directory not available: part 1, only accounts.
	dir.set(false)
	if r := e.call("lead", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "old"}); r.status != 201 {
		t.Fatalf("direct without directory, account: %d %s", r.status, r.body)
	}
	if r := e.call("lead", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "never"}); r.status != 400 || r.errCode() != "unknown_subject" || accounts("never") {
		t.Fatalf("direct without directory, no account: %d %s", r.status, r.body)
	}
	if r := e.call("lead", "POST", "/api/v1/conversations/groups", map[string]any{"name": "g", "members": []string{"old", "never"}}); r.status != 400 || r.errCode() != "unknown_subject" {
		t.Fatalf("group without directory: %d %s", r.status, r.body)
	}
	if r := e.call("lead", "POST", path, map[string]string{"subject": "old"}); r.status != 200 {
		t.Fatalf("member without directory: %d %s", r.status, r.body)
	}
}

func TestDirect(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	tests := []struct {
		name    string
		subject string
		status  int
		code    string
	}{
		{"oneself", "a", 400, "self"},
		{"unknown subject", "nobody", 400, "unknown_subject"},
		{"invalid subject", "a b", 400, "invalid_subject"},
		{"empty subject", "", 400, "invalid_subject"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := e.call("a", "POST", "/api/v1/conversations/direct", map[string]string{"subject": tc.subject})
			if r.status != tc.status || r.errCode() != tc.code {
				t.Fatalf("%d %s", r.status, r.body)
			}
		})
	}

	// A→B and B→A at the same time: one conversation.
	var wg sync.WaitGroup
	results := make([]reply, 20)
	for i := range results {
		from, to := "a", "b"
		if i%2 == 1 {
			from, to = "b", "a"
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i] = e.call(from, "POST", "/api/v1/conversations/direct", map[string]string{"subject": to})
		}()
	}
	wg.Wait()
	created, id := 0, int64(0)
	for _, r := range results {
		var c store.Conversation
		r.decode(t, &c)
		switch r.status {
		case 201:
			created++
		case 200:
		default:
			t.Fatalf("status %d %s", r.status, r.body)
		}
		if id != 0 && c.ID != id {
			t.Fatalf("two conversations: %d and %d", id, c.ID)
		}
		id = c.ID
		if c.Kind != "direct" || len(c.Members) != 2 {
			t.Fatalf("conversation %+v", c)
		}
	}
	if created != 1 || len(e.list("a")) != 1 || len(e.list("b")) != 1 {
		t.Fatalf("created %d", created)
	}
}

func TestGroupRules(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("lead", "m1", "m2", "m3")
	g := e.group("lead", "m1", "m2")
	if g.Members[0] != (store.Member{Subject: "lead", Role: "lead"}) || len(g.Members) != 3 || g.Members[1].Role != "member" {
		t.Fatalf("members %+v", g.Members)
	}
	path := fmt.Sprintf("/api/v1/conversations/%d", g.ID)

	steps := []struct {
		name   string
		as     string
		method string
		path   string
		body   any
		status int
	}{
		{"member may not add", "m1", "POST", path + "/members", map[string]string{"subject": "m3"}, 403},
		{"member may not rename", "m1", "PATCH", path, map[string]string{"name": "x"}, 403},
		{"member may not remove another", "m1", "DELETE", path + "/members/m2", nil, 403},
		{"lead adds", "lead", "POST", path + "/members", map[string]string{"subject": "m3"}, 200},
		{"lead adds unknown", "lead", "POST", path + "/members", map[string]string{"subject": "nobody"}, 400},
		{"lead renames", "lead", "PATCH", path, map[string]string{"name": "Kasse", "description": "Geld\nund mehr"}, 200},
		{"empty name", "lead", "PATCH", path, map[string]string{"name": " "}, 400},
		{"name too long", "lead", "PATCH", path, map[string]string{"name": strings.Repeat("x", 81)}, 400},
		{"nothing to change", "lead", "PATCH", path, map[string]string{}, 400},
		{"unknown field", "lead", "PATCH", path, map[string]string{"color": "red"}, 400},
		{"lead removes m3", "lead", "DELETE", path + "/members/m3", nil, 204},
		{"m2 leaves", "m2", "DELETE", path + "/members/m2", nil, 204},
		{"m2 is out", "m2", "GET", path + "/messages", nil, 404},
	}
	for _, s := range steps {
		r := e.call(s.as, s.method, s.path, s.body)
		if r.status != s.status {
			t.Fatalf("%s: %d %s", s.name, r.status, r.body)
		}
	}
	list := e.list("m1")
	if len(list) != 1 || list[0].Name != "Kasse" || list[0].Description != "Geld\nund mehr" {
		t.Fatalf("after rename: %+v", list)
	}

	// The last lead leaves: the member present longest becomes lead.
	e.call("lead", "POST", path+"/members", map[string]string{"subject": "m3"})
	if r := e.call("lead", "DELETE", path+"/members/lead", nil); r.status != 204 {
		t.Fatalf("lead leaves: %d", r.status)
	}
	list = e.list("m1")
	if len(list[0].Members) != 2 || list[0].Members[0] != (store.Member{Subject: "m1", Role: "lead"}) || list[0].Members[1].Role != "member" {
		t.Fatalf("hand-over: %+v", list[0].Members)
	}
	if r := e.call("m1", "POST", path+"/members", map[string]string{"subject": "lead"}); r.status != 200 {
		t.Fatalf("new lead adds: %d", r.status)
	}
	// With the last member the conversation goes.
	for _, s := range []string{"lead", "m3", "m1"} {
		if r := e.call(s, "DELETE", path+"/members/"+s, nil); r.status != 204 {
			t.Fatalf("%s leaves: %d %s", s, r.status, r.body)
		}
	}
	for _, s := range []string{"lead", "m1", "m2", "m3"} {
		if len(e.list(s)) != 0 {
			t.Fatalf("%s still sees the group", s)
		}
	}

	// Direct conversations are no groups.
	d := e.call("m1", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "m2"})
	var dc store.Conversation
	d.decode(t, &dc)
	dpath := fmt.Sprintf("/api/v1/conversations/%d", dc.ID)
	if r := e.call("m1", "POST", dpath+"/members", map[string]string{"subject": "m3"}); r.status != 400 || r.errCode() != "not_a_group" {
		t.Fatalf("add to direct: %d %s", r.status, r.body)
	}
	if r := e.call("m1", "PATCH", dpath, map[string]string{"name": "x"}); r.status != 400 {
		t.Fatalf("rename direct: %d", r.status)
	}
}

func TestNewMemberReadsHistory(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a")
	old := e.post("a", g.ID, "before you came")
	e.call("a", "POST", fmt.Sprintf("/api/v1/conversations/%d/members", g.ID), map[string]string{"subject": "b"})
	r := e.call("b", "GET", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), nil)
	var out struct {
		Messages []store.Message `json:"messages"`
	}
	r.decode(t, &out)
	if r.status != 200 || len(out.Messages) != 1 || out.Messages[0].ID != old.ID || out.Messages[0].Body != "before you came" {
		t.Fatalf("%d %s", r.status, r.body)
	}
}

func TestMessageRules(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	other := e.group("a")
	foreign := e.post("a", other.ID, "elsewhere")
	path := fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID)
	first := e.post("a", g.ID, "first")
	tests := []struct {
		name   string
		body   any
		status int
	}{
		{"one character", map[string]any{"body": "x"}, 201},
		{"4000 runes of two bytes", map[string]any{"body": strings.Repeat("ä", 4000)}, 201},
		{"4001 runes", map[string]any{"body": strings.Repeat("ä", 4001)}, 400},
		{"empty", map[string]any{"body": ""}, 400},
		{"only white space", map[string]any{"body": " \n\t "}, 400},
		{"line feed and tab", map[string]any{"body": "a\n\tb"}, 201},
		{"NUL", map[string]any{"body": "a\x00b"}, 400},
		{"carriage return", map[string]any{"body": "a\rb"}, 400},
		{"escape", map[string]any{"body": "a\x1b[31m"}, 400},
		{"C1 control", map[string]any{"body": "a\u0085b"}, 400},
		{"invalid UTF-8", []byte("{\"body\":\"a\xffb\"}"), 400},
		{"not JSON", "body=a", 400},
		{"two JSON values", `{"body":"a"}{"body":"b"}`, 400},
		{"reply in the same conversation", map[string]any{"body": "re", "reply_to": first.ID}, 201},
		{"reply to another conversation", map[string]any{"body": "re", "reply_to": foreign.ID}, 400},
		{"reply to nothing", map[string]any{"body": "re", "reply_to": 99999}, 400},
		{"too large", map[string]any{"body": strings.Repeat("x", 17<<10)}, 413},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if r := e.call("b", "POST", path, tc.body); r.status != tc.status {
				t.Fatalf("%d %s", r.status, r.body)
			}
		})
	}
}

func TestEditAndDelete(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b", "c")
	g := e.group("a", "b")
	m := e.post("a", g.ID, "hello")
	path := fmt.Sprintf("/api/v1/messages/%d", m.ID)

	if r := e.call("b", "PATCH", path, map[string]string{"body": "hijack"}); r.status != 403 {
		t.Fatalf("other member edits: %d", r.status)
	}
	if r := e.call("c", "PATCH", path, map[string]string{"body": "hijack"}); r.status != 404 {
		t.Fatalf("non-member edits: %d", r.status)
	}
	if r := e.call("b", "DELETE", path, nil); r.status != 403 {
		t.Fatalf("other member deletes: %d", r.status)
	}
	r := e.call("a", "PATCH", path, map[string]string{"body": "hello again"})
	var edited store.Message
	r.decode(t, &edited)
	if r.status != 200 || edited.Body != "hello again" || edited.EditedAt == nil {
		t.Fatalf("edit: %d %s", r.status, r.body)
	}
	if r := e.call("a", "PATCH", path, map[string]string{"body": ""}); r.status != 400 {
		t.Fatalf("edit to empty: %d", r.status)
	}
	r = e.call("a", "DELETE", path, nil)
	var deleted store.Message
	r.decode(t, &deleted)
	if r.status != 200 || deleted.Body != "" || deleted.DeletedAt == nil || deleted.Author == nil {
		t.Fatalf("delete: %d %s", r.status, r.body)
	}
	if r := e.call("a", "DELETE", path, nil); r.status != 200 {
		t.Fatalf("delete again: %d", r.status)
	}
	if r := e.call("a", "PATCH", path, map[string]string{"body": "back"}); r.status != 409 {
		t.Fatalf("edit deleted: %d", r.status)
	}
	r = e.call("b", "GET", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), nil)
	var out struct {
		Messages []store.Message `json:"messages"`
	}
	r.decode(t, &out)
	if len(out.Messages) != 1 || out.Messages[0].Body != "" || out.Messages[0].DeletedAt == nil {
		t.Fatalf("placeholder: %s", r.body)
	}
}

func TestPagesHaveNoGaps(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	other := e.group("b")
	var want []int64
	for i := range 25 {
		want = append(want, e.post("a", g.ID, fmt.Sprintf("m%d", i)).ID)
		e.post("b", other.ID, "noise") // IDs of another conversation in between
	}
	page := func(q string) []store.Message {
		r := e.call("b", "GET", fmt.Sprintf("/api/v1/conversations/%d/messages?%s", g.ID, q), nil)
		if r.status != 200 {
			t.Fatalf("%s: %d %s", q, r.status, r.body)
		}
		var out struct {
			Messages []store.Message `json:"messages"`
		}
		r.decode(t, &out)
		return out.Messages
	}
	// Backwards from the newest.
	var got []int64
	q := "limit=7"
	for {
		ms := page(q)
		if len(ms) == 0 {
			break
		}
		for i := len(ms) - 1; i >= 0; i-- {
			got = append([]int64{ms[i].ID}, got...)
		}
		q = fmt.Sprintf("limit=7&before=%d", ms[0].ID)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("before: %v, want %v", got, want)
	}
	// Forwards from the start.
	got = nil
	after := int64(0)
	for {
		ms := page(fmt.Sprintf("limit=4&after=%d", after))
		if len(ms) == 0 {
			break
		}
		for _, m := range ms {
			got = append(got, m.ID)
		}
		after = ms[len(ms)-1].ID
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after: %v, want %v", got, want)
	}
	if ms := page("limit=500"); len(ms) != 25 {
		t.Fatalf("limit over 200: %d", len(ms))
	}
	for _, bad := range []string{"limit=0", "before=x", "before=1&after=1", "after=-1", "before=0"} {
		r := e.call("b", "GET", fmt.Sprintf("/api/v1/conversations/%d/messages?%s", g.ID, bad), nil)
		if r.status != 400 {
			t.Fatalf("%s: %d", bad, r.status)
		}
	}
	// Default 50.
	for range 30 {
		e.post("a", g.ID, "more")
	}
	if ms := page(""); len(ms) != 50 {
		t.Fatalf("default page: %d", len(ms))
	}
}

func TestUnreadAndReadPointer(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b")
	g := e.group("a", "b")
	a1 := e.post("a", g.ID, "1")
	a2 := e.post("a", g.ID, "2")
	a3 := e.post("a", g.ID, "3")
	e.post("b", g.ID, "own")
	unread := func(s string) (int, int64) {
		l := e.list(s)
		return l[0].Unread, l[0].LastReadMessageID
	}
	if n, _ := unread("b"); n != 3 {
		t.Fatalf("b unread %d, want 3 (own messages do not count)", n)
	}
	if n, _ := unread("a"); n != 1 {
		t.Fatalf("a unread %d", n)
	}
	e.call("a", "DELETE", fmt.Sprintf("/api/v1/messages/%d", a2.ID), nil)
	if n, _ := unread("b"); n != 2 {
		t.Fatalf("deleted still counts: %d", n)
	}
	read := func(id int64) store.ReadState {
		r := e.call("b", "POST", fmt.Sprintf("/api/v1/conversations/%d/read", g.ID), map[string]int64{"message_id": id})
		if r.status != 200 {
			t.Fatalf("read: %d %s", r.status, r.body)
		}
		var st store.ReadState
		r.decode(t, &st)
		return st
	}
	if st := read(a1.ID); st.LastReadMessageID != a1.ID || st.Unread != 1 {
		t.Fatalf("after reading a1: %+v", st)
	}
	if st := read(a3.ID); st.LastReadMessageID != a3.ID || st.Unread != 0 {
		t.Fatalf("after reading a3: %+v", st)
	}
	if st := read(a1.ID); st.LastReadMessageID != a3.ID {
		t.Fatalf("pointer went back: %+v", st)
	}
	if st := read(1 << 40); st.LastReadMessageID <= a3.ID || st.LastReadMessageID > a3.ID+1 {
		t.Fatalf("pointer beyond the newest message: %+v", st)
	}
	if _, ptr := unread("b"); ptr != a3.ID+1 {
		t.Fatalf("pointer %d", ptr)
	}
}

func TestAccess(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b", "stranger")
	g := e.group("a", "b")
	m := e.post("a", g.ID, "x")
	c := fmt.Sprintf("/api/v1/conversations/%d", g.ID)
	mp := fmt.Sprintf("/api/v1/messages/%d", m.ID)

	notMember := []struct{ method, path string }{
		{"GET", c + "/messages"},
		{"POST", c + "/messages"},
		{"PATCH", c},
		{"POST", c + "/members"},
		{"DELETE", c + "/members/a"},
		{"DELETE", c + "/members/stranger"},
		{"POST", c + "/read"},
		{"PATCH", mp},
		{"DELETE", mp},
		{"GET", "/api/v1/conversations/99999/messages"},
	}
	bodies := map[string]any{
		c + "/messages": map[string]string{"body": "x"}, c: map[string]string{"name": "x"},
		c + "/members": map[string]string{"subject": "stranger"}, c + "/read": map[string]int64{"message_id": m.ID},
		mp: map[string]string{"body": "x"},
	}
	for _, tc := range notMember {
		var body any
		if tc.method == "POST" || tc.method == "PATCH" {
			body = bodies[tc.path]
		}
		if r := e.call("stranger", tc.method, tc.path, body); r.status != 404 {
			t.Fatalf("stranger %s %s: %d %s", tc.method, tc.path, r.status, r.body)
		}
	}

	writes := []struct {
		name    string
		headers []string
		status  int
	}{
		{"no Origin", []string{"Origin", ""}, 403},
		{"other Origin", []string{"Origin", "https://evil.example"}, 403},
		{"Origin of the core", []string{"Origin", "https://verein.example"}, 403},
		{"no Content-Type", []string{"Content-Type", ""}, 403},
		{"form", []string{"Content-Type", "application/x-www-form-urlencoded"}, 403},
		{"text/plain", []string{"Content-Type", "text/plain"}, 403},
		{"JSON with charset", []string{"Content-Type", "application/json; charset=utf-8"}, 201},
	}
	for _, tc := range writes {
		if r := e.call("a", "POST", c+"/messages", map[string]string{"body": "x"}, tc.headers...); r.status != tc.status {
			t.Fatalf("%s: %d %s", tc.name, r.status, r.body)
		}
	}
	for _, p := range []struct{ method, path string }{{"GET", "/api/v1/me"}, {"GET", "/api/v1/conversations"}, {"GET", "/api/v1/events"}, {"POST", c + "/messages"}} {
		if r := e.call("", p.method, p.path, map[string]string{"body": "x"}); r.status != 401 {
			t.Fatalf("no session %s %s: %d", p.method, p.path, r.status)
		}
	}
	if r := e.call("a", "GET", "/api/v1/nothing", nil); r.status != 404 {
		t.Fatalf("unknown path: %d", r.status)
	}
}

func TestRateLimit(t *testing.T) {
	e := newEnv(t, events.Options{}, 30)
	e.account("a", "b")
	g := e.group("a")
	path := fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID)
	// The clock moves 1 ms per call: the burst of 30 is the limit.
	limited := 0
	for range 40 {
		if r := e.call("a", "POST", path, map[string]string{"body": "x"}); r.status == 429 {
			limited++
		}
	}
	if limited < 5 {
		t.Fatalf("only %d of 40 writes limited", limited)
	}
	// Another subject has its own bucket; reading is not limited.
	if r := e.call("b", "POST", "/api/v1/conversations/groups", map[string]any{"name": "x"}); r.status != 201 {
		t.Fatalf("b: %d", r.status)
	}
	if r := e.call("a", "GET", "/api/v1/conversations", nil); r.status != 200 {
		t.Fatalf("read: %d", r.status)
	}
	e.mu.Lock()
	e.now = e.now.Add(time.Second)
	e.mu.Unlock()
	if r := e.call("a", "POST", path, map[string]string{"body": "x"}); r.status != 201 {
		t.Fatalf("after a second: %d", r.status)
	}
}

// stuckWriter stands for a client that does not read its answer: the
// first WriteHeader or Write blocks until release is closed.
type stuckWriter struct {
	header  http.Header
	once    sync.Once
	writing chan struct{}
	release chan struct{}
}

func (w *stuckWriter) Header() http.Header { return w.header }

func (w *stuckWriter) block() {
	w.once.Do(func() { close(w.writing) })
	<-w.release
}

func (w *stuckWriter) WriteHeader(int) { w.block() }

func (w *stuckWriter) Write(p []byte) (int, error) { w.block(); return len(p), nil }

// TestStuckClientDoesNotBlockWrites holds the answer of every writing
// call in turn and checks that a write of someone else still goes through.
func TestStuckClientDoesNotBlockWrites(t *testing.T) {
	e := newEnv(t, events.Options{})
	e.account("a", "b", "c", "d")
	g := e.group("a", "b")
	m := e.post("a", g.ID, "first")
	mux := http.NewServeMux()
	e.api.Register(mux)

	tests := []struct {
		name, method, path, body string
	}{
		{"direct", "POST", "/api/v1/conversations/direct", `{"subject":"d"}`},
		{"group", "POST", "/api/v1/conversations/groups", `{"name":"Kasse","members":["b"]}`},
		{"rename", "PATCH", fmt.Sprintf("/api/v1/conversations/%d", g.ID), `{"name":"Neu"}`},
		{"add member", "POST", fmt.Sprintf("/api/v1/conversations/%d/members", g.ID), `{"subject":"c"}`},
		{"remove member", "DELETE", fmt.Sprintf("/api/v1/conversations/%d/members/c", g.ID), ``},
		{"post", "POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), `{"body":"hi"}`},
		{"read", "POST", fmt.Sprintf("/api/v1/conversations/%d/read", g.ID), fmt.Sprintf(`{"message_id":%d}`, m.ID)},
		{"edit", "PATCH", fmt.Sprintf("/api/v1/messages/%d", m.ID), `{"body":"edited"}`},
		{"delete", "DELETE", fmt.Sprintf("/api/v1/messages/%d", m.ID), ``},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body))
			req.Header.Set("Origin", moduleURL)
			req.Header.Set("Content-Type", "application/json")
			req.AddCookie(&http.Cookie{Name: "s", Value: "a"})
			w := &stuckWriter{header: http.Header{}, writing: make(chan struct{}), release: make(chan struct{})}
			served := make(chan struct{})
			go func() {
				defer close(served)
				mux.ServeHTTP(w, req)
			}()
			defer func() { close(w.release); <-served }()
			select {
			case <-w.writing:
			case <-time.After(5 * time.Second):
				t.Fatal("handler did not answer")
			}

			done := make(chan reply, 1)
			go func() {
				done <- e.call("b", "POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), map[string]any{"body": "still going"})
			}()
			select {
			case r := <-done:
				if r.status != 201 {
					t.Fatalf("write of b: %d %s", r.status, r.body)
				}
			case <-time.After(5 * time.Second):
				t.Fatal("write of b blocked by the stuck answer of a")
			}
		})
	}
}

// TestReplayAfterEditAndDelete checks that a reconnect from before an
// edit or deletion gets reset, never the old text.
func TestReplayAfterEditAndDelete(t *testing.T) {
	tests := []struct {
		name   string
		change func(e *env, m store.Message) reply
		want   string // event on reconnect from just before the change
	}{
		{"edit", func(e *env, m store.Message) reply {
			return e.call("a", "PATCH", fmt.Sprintf("/api/v1/messages/%d", m.ID), map[string]string{"body": "NEW-TEXT"})
		}, events.MessageUpdated},
		{"delete", func(e *env, m store.Message) reply {
			return e.call("a", "DELETE", fmt.Sprintf("/api/v1/messages/%d", m.ID), nil)
		}, events.MessageDeleted},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, events.Options{StreamDuration: 300 * time.Millisecond})
			e.account("a", "b")
			g := e.group("a", "b")
			wait := e.listen("b", "")
			e.waitStreams(1)
			m := e.post("a", g.ID, "OLD-SECRET-TEXT")
			e.post("a", g.ID, "second")
			_, live := wait()
			if types(live) != "message.created,message.created" {
				t.Fatalf("live: %q", types(live))
			}
			boot, _, _ := strings.Cut(live[0].id, ".")
			if r := tc.change(e, m); r.status != 200 {
				t.Fatalf("change: %d %s", r.status, r.body)
			}

			for _, rc := range []struct{ lastID, want string }{
				{boot + ".0", events.Reset},
				{live[0].id, events.Reset},
				{live[1].id, tc.want},
			} {
				_, evs := e.listen("b", rc.lastID)()
				if types(evs) != rc.want {
					t.Fatalf("from %s: %q, want %q", rc.lastID, types(evs), rc.want)
				}
				for _, ev := range evs {
					if strings.Contains(ev.data, "OLD-SECRET-TEXT") {
						t.Fatalf("replay from %s holds the old text: %s", rc.lastID, ev.data)
					}
				}
			}
		})
	}
}
