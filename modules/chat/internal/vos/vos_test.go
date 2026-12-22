package vos

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/chat/internal/events"
	"vereinos.org/vereinos/modules/chat/internal/fakecore"
	"vereinos.org/vereinos/modules/chat/internal/files"
	"vereinos.org/vereinos/modules/chat/internal/store"
	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
	"vereinos.org/vereinos/sdk/vosauth"
	"vereinos.org/vereinos/sdk/vosconform"
	"vereinos.org/vereinos/sdk/vosconform/conformtest"
)

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

// fakeDirectory counts Invalidate calls.
type fakeDirectory struct {
	mu sync.Mutex
	n  int
}

func (f *fakeDirectory) Invalidate() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.n++
}

func (f *fakeDirectory) calls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.n
}

type env struct {
	t     *testing.T
	dir   *fakeDirectory
	roles *fakeDirectory
	core  *fakecore.Core
	st    *store.Store
	hub   *events.Hub
	db    string
	srv   *httptest.Server
	files *files.Dir
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", "chat", "secret"), dir: &fakeDirectory{}, roles: &fakeDirectory{}}
	e.db = filepath.Join(t.TempDir(), store.FileName)
	st, err := store.Open(context.Background(), storetest.Migrated(t, e.db))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.st = st
	e.hub = events.NewHub(events.Options{StreamDuration: 100 * time.Millisecond})
	t.Cleanup(e.hub.Close)
	now := func() time.Time { return t0 }
	dir, err := files.Open(filepath.Dir(e.db))
	if err != nil {
		t.Fatal(err)
	}
	e.files = dir
	h := &Handler{Store: st, Hub: e.hub, Now: now, RetentionDays: 365, Files: dir, Directory: e.dir, Roles: e.roles, ModuleID: "chat"}
	h.Keys, h.Issuer = keysOf(e.core, now)
	mux := http.NewServeMux()
	h.Register(mux)
	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)
	return e
}

// keysOf returns the JWKS and the issuer of core as the module wires them
// without a configured issuer.
func keysOf(core *fakecore.Core, now func() time.Time) (vosauth.Keys, *vosauth.Issuer) {
	keys := vosauth.NewCacheWith(core.URL()+"/oidc/jwks", core.Server.Client(), vosauth.CacheOptions{
		Now: now, RetryAfterError: 5 * time.Second, Timeout: 5 * time.Second,
	})
	iss := vosauth.NewIssuer(core.URL()+"/.well-known/openid-configuration", core.Server.Client(), vosauth.IssuerOptions{
		Now: now, RetryAfterError: 5 * time.Second, Timeout: 5 * time.Second,
	})
	return keys, iss
}

type answer struct {
	status int
	header http.Header
	body   string
}

// call sends method target with authorization (none if empty).
func (e *env) call(method, target, authorization string) answer {
	e.t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+target, nil)
	if err != nil {
		e.t.Fatal(err)
	}
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	resp, err := e.srv.Client().Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return answer{status: resp.StatusCode, header: resp.Header, body: string(raw)}
}

// signed sends method target with a call token for exactly that.
func (e *env) signed(method, target string) answer {
	return e.call(method, target, "Bearer "+e.core.CallToken(method, target, t0))
}

func isSDKRejection(a answer) bool {
	h := a.header.Clone()
	h.Del("Date")
	h.Del("Content-Length")
	want := http.Header{
		"Www-Authenticate": {"Bearer"},
		"Cache-Control":    {"no-store"},
		"Content-Type":     {"text/plain; charset=utf-8"},
	}
	if len(h) != len(want) {
		return false
	}
	for k, v := range want {
		if strings.Join(h[k], ",") != v[0] {
			return false
		}
	}
	return a.status == 401 && a.body == "unauthorized\n"
}

func TestCallTokenRequired(t *testing.T) {
	e := newEnv(t)
	idToken := e.core.IDToken(e.core.IDClaims("s", "n", t0))
	tests := []struct {
		name          string
		method        string
		target        string
		authorization string
	}{
		{"no token", "GET", "/vos/health", ""},
		{"ID token", "GET", "/vos/health", "Bearer " + idToken},
		{"token for another path", "GET", "/vos/records", "Bearer " + e.core.CallToken("GET", "/vos/health", t0)},
		{"token for another subject", "GET", "/vos/export?subject=b", "Bearer " + e.core.CallToken("GET", "/vos/export?subject=a", t0)},
		{"token for another method", "POST", "/vos/erase?subject=a", "Bearer " + e.core.CallToken("GET", "/vos/erase?subject=a", t0)},
		{"wrong method on health", "POST", "/vos/health", "Bearer " + e.core.CallToken("GET", "/vos/health", t0)},
		{"other encoding", "GET", "/vos/%65xport?subject=a", "Bearer " + e.core.CallToken("GET", "/vos/export?subject=a", t0)},
		{"expired", "GET", "/vos/health", "Bearer " + e.core.CallToken("GET", "/vos/health", t0.Add(-2*time.Minute))},
		{"unknown path without token", "GET", "/vos/nothing", ""},
		{"/vos itself", "GET", "/vos", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if a := e.call(tc.method, tc.target, tc.authorization); !isSDKRejection(a) {
				t.Fatalf("got %d %v %q", a.status, a.header, a.body)
			}
		})
	}
	for _, c := range []struct {
		method, target string
		status         int
		body           string
	}{
		{"GET", "/vos/health", 200, ""},
		{"GET", "/vos/records", 200, ""},
		{"GET", "/vos/nothing", 404, `{"error":"not_found"}`},
		{"GET", "/vos/export", 400, `{"error":"subject_required"}`},
		{"GET", "/vos/export?subject=a&subject=b", 400, `{"error":"subject_required"}`},
		{"POST", "/vos/health", 405, `{"error":"method_not_allowed"}`},
		{"GET", "/vos/erase?subject=a", 405, `{"error":"method_not_allowed"}`},
		{"POST", "/vos/export/files/1?subject=a", 405, `{"error":"method_not_allowed"}`},
	} {
		a := e.signed(c.method, c.target)
		if a.status != c.status || (c.body != "" && a.body != c.body+"\n") {
			t.Fatalf("%s %s: %d %s", c.method, c.target, a.status, a.body)
		}
	}
	body := e.signed("GET", "/vos/records").body
	if err := vosconform.Validate(vosconform.RecordsV2, []byte(body)); err != nil {
		t.Fatalf("records: %v", err)
	}
	var rec RecordsDoc
	if err := json.Unmarshal([]byte(body), &rec); err != nil || rec.Module != "chat" || rec.Contract != vosconform.RecordsV2 || len(rec.TOMs) == 0 {
		t.Fatalf("records %+v, %v", rec, err)
	}
	byID := map[string]Record{}
	for _, r := range rec.Records {
		byID[r.ID] = r
	}
	if r := byID["messages"]; r.RetentionDays == nil || *r.RetentionDays != 365 || !strings.Contains(r.Recipients.De, "nie Nachrichtentexte") {
		t.Errorf("messages %+v", r)
	}
	if r, m := byID["messages.search"], byID["messages"]; r.Storage != "messages_fts" || r.RetentionDays == nil || m.RetentionDays == nil ||
		*r.RetentionDays != *m.RetentionDays || !strings.Contains(r.Retention.De, "verschwindet mit ihnen") || r.Purpose.En == "" {
		t.Errorf("messages.search %+v", r)
	}
	if r := byID["members"]; !strings.Contains(r.Recipients.De, "Summe der ungelesenen Nachrichten") || !strings.Contains(r.Recipients.En, "counter of the top bar") {
		t.Errorf("members %+v", r)
	}
	// Notifications and counters go to the core; nothing leaves the club.
	for id, want := range map[string][]string{
		"messages": {"internal", "core"}, "members": {"internal", "core"}, "attachments": {"internal"}, "directory": {"internal"},
		"attachments.unsent": {}, "accounts": {}, "presence": {}, "sessions": {}, "messages.search": {"internal"},
		"conversations.role": {"internal"}, "roles": {"internal"},
	} {
		if r := byID[id]; !slices.Equal(r.RecipientCategories, want) || r.ThirdCountryTransfers == nil || len(r.ThirdCountryTransfers) != 0 {
			t.Errorf("record %s: categories %v, transfers %v", id, r.RecipientCategories, r.ThirdCountryTransfers)
		}
	}
	for id, storage := range map[string]string{"attachments": "attachments", "attachments.unsent": "attachments", "accounts": "accounts",
		"directory": "memory", "presence": "memory", "sessions": "sessions", "conversations.role": "conversations", "roles": "memory"} {
		if r, ok := byID[id]; !ok || r.Storage != storage || r.Purpose.De == "" || r.LegalBasis.En == "" {
			t.Errorf("record %s: %+v", id, r)
		}
	}
}

// TestIncompleteHandlerRefuses: without keys, issuer or module ID (no
// VOS_CORE_URL) a valid call token is refused like any other.
func TestIncompleteHandlerRefuses(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "chat", "secret")
	now := func() time.Time { return t0 }
	keys, iss := keysOf(core, now)
	for _, tc := range []struct {
		name string
		h    Handler
	}{
		{"complete", Handler{Keys: keys, Issuer: iss, ModuleID: "chat", Now: now}},
		{"no keys", Handler{Issuer: iss, ModuleID: "chat", Now: now}},
		{"no issuer", Handler{Keys: keys, ModuleID: "chat", Now: now}},
		{"no module ID", Handler{Keys: keys, Issuer: iss, Now: now}},
		{"other module", Handler{Keys: keys, Issuer: iss, ModuleID: "imkerei", Now: now}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/vos/nothing", nil)
			r.Header.Set("Authorization", "Bearer "+core.CallToken("GET", "/vos/nothing", t0))
			w := httptest.NewRecorder()
			tc.h.ServeHTTP(w, r)
			a := answer{status: w.Code, header: w.Header(), body: w.Body.String()}
			if refused := isSDKRejection(a); refused == (tc.name == "complete") {
				t.Fatalf("got %d %v %q", a.status, a.header, a.body)
			}
		})
	}
}

func TestExportAndErase(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const (
		ada = "pairwise-ada-Xk2"
		bob = "pairwise-bob-Lm7"
	)
	for _, s := range []string{ada, bob} {
		if err := e.st.SignIn(ctx, s, store.HashToken(s), t0, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	// A second browser of ada.
	if err := e.st.SignIn(ctx, ada, store.HashToken("ada-2"), t0.Add(time.Minute), t0.Add(time.Hour+time.Minute)); err != nil {
		t.Fatal(err)
	}
	g, _ := e.st.CreateGroup(ctx, ada, "Vorstand", "", []string{bob}, t0, store.KnownOnly)
	e.hub.Publish(events.ConversationUpdated, g, g.Subjects())
	d, _, _, _ := e.st.CreateDirect(ctx, bob, ada, t0, store.KnownOnly)
	e.hub.Publish(events.ConversationUpdated, d, d.Subjects())
	rg, err := e.st.CreateRoleGroup(ctx, bob, "Alle Trainer", "", "trainer", []string{ada, bob}, t0)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []struct {
		author string
		conv   int64
		body   string
	}{{ada, g.ID, "ada-writes-in-group"}, {ada, d.ID, "ada-writes-to-bob"}, {bob, g.ID, "bob-writes"}} {
		m, to, err := e.st.PostMessage(ctx, w.author, w.conv, w.body, 0, t0)
		if err != nil {
			t.Fatal(err)
		}
		e.hub.Publish(events.MessageCreated, m, to)
	}
	if _, _, err := e.st.MarkRead(ctx, ada, g.ID, 3); err != nil {
		t.Fatal(err)
	}
	if err := e.st.SetMuted(ctx, ada, g.ID, true); err != nil {
		t.Fatal(err)
	}
	if n, err := e.st.ClaimNotices(ctx, d.ID, []string{ada}, t0, 10*time.Minute); err != nil || len(n.Subjects) != 1 {
		t.Fatalf("notices %+v %v", n, err)
	}
	// bob's stream before the erasure shows the boot ID and ada's text.
	stream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { e.hub.Serve(w, r, bob, nil) }))
	defer stream.Close()
	before := readStream(t, stream.URL, "")
	boot, _, _ := strings.Cut(strings.TrimPrefix(before[strings.Index(before, "id: "):], "id: "), ".")
	if all := readStream(t, stream.URL, boot+".0"); !strings.Contains(all, "ada-writes-to-bob") || !strings.Contains(all, ada) {
		t.Fatalf("replay before erase: %s", all)
	}

	a := e.signed("GET", "/vos/export?subject="+ada)
	var ex struct {
		Module string       `json:"module"`
		Data   store.Export `json:"data"`
	}
	if err := json.Unmarshal([]byte(a.body), &ex); err != nil || a.status != 200 {
		t.Fatalf("export: %d %s", a.status, a.body)
	}
	if len(ex.Data.Messages) != 2 || len(ex.Data.Memberships) != 3 || ex.Data.Account == nil ||
		ex.Data.Memberships[0].Name != "Vorstand" || ex.Data.Memberships[0].Role != "lead" || ex.Data.Memberships[1].Kind != "direct" {
		t.Fatalf("export %+v", ex.Data)
	}
	// The role a group is bound to; null for other groups and direct conversations.
	if ms := ex.Data.Memberships; ms[0].GroupRole != nil || ms[1].GroupRole != nil || ms[2].ConversationID != rg.ID ||
		ms[2].GroupRole == nil || *ms[2].GroupRole != "trainer" || ms[2].Role != "member" ||
		strings.Count(a.body, `"group_role":null`) != 2 || !strings.Contains(a.body, `"group_role":"trainer"`) {
		t.Fatalf("group roles %s", a.body)
	}
	if ex.Data.Memberships[0].LastReadMessageID != 3 || ex.Data.Memberships[1].LastReadMessageID != 0 ||
		!strings.Contains(a.body, `"last_read_message_id":3`) {
		t.Fatalf("read pointers %+v", ex.Data.Memberships)
	}
	if ms := ex.Data.Memberships; !ms[0].Muted || ms[0].NotifiedAt != nil || ms[1].Muted || ms[1].NotifiedAt == nil || !ms[1].NotifiedAt.Equal(t0) ||
		!strings.Contains(a.body, `"muted":true,"notified_at":null`) || !strings.Contains(a.body, `"muted":false,"notified_at":"2026-10-26T12:00:00Z"`) {
		t.Fatalf("muting and notices %s", a.body)
	}
	if len(ex.Data.Sessions) != 2 || !ex.Data.Sessions[0].CreatedAt.Equal(t0) || !ex.Data.Sessions[1].ExpiresAt.Equal(t0.Add(time.Hour+time.Minute)) {
		t.Fatalf("sessions %+v", ex.Data.Sessions)
	}
	for _, secret := range []string{store.HashToken(ada), store.HashToken("ada-2"), "token_hash"} {
		if strings.Contains(a.body, secret) {
			t.Fatalf("export holds %q", secret)
		}
	}
	if strings.Contains(a.body, "bob-writes") {
		t.Fatal("export holds a message of someone else")
	}
	// The search index holds nothing beyond the messages: the export has
	// no part of its own for it (part 3c).
	var parts struct {
		Data map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal([]byte(a.body), &parts); err != nil {
		t.Fatal(err)
	}
	if keys := slices.Sorted(maps.Keys(parts.Data)); !slices.Equal(keys, []string{"account", "attachments", "memberships", "messages", "sessions"}) {
		t.Fatalf("export parts %v", keys)
	}

	e.hub.Seen(ada)
	first := e.signed("POST", "/vos/erase?subject="+ada)
	if first.status != 200 {
		t.Fatalf("erase: %d %s", first.status, first.body)
	}
	// A request that checked ada's session before the erase notes its sign
	// of life only now: ada stays absent.
	e.hub.Seen(ada)
	if e.hub.Present(ada) {
		t.Fatal("ada present after the erase")
	}
	if n, r := e.dir.calls(), e.roles.calls(); n != 1 || r != 1 {
		t.Fatalf("directory invalidated %d times, roles %d times, want 1", n, r)
	}
	var files []byte
	for _, f := range []string{e.db, e.db + "-wal"} {
		raw, _ := os.ReadFile(f)
		files = append(files, raw...)
	}
	for _, gone := range []string{ada, "ada-writes"} {
		if bytes.Contains(files, []byte(gone)) {
			t.Fatalf("%q still in the database files", gone)
		}
	}
	if !bytes.Contains(files, []byte("bob-writes")) {
		t.Fatal("message of bob is gone")
	}
	// Both sessions of ada are gone: the cookie lookup finds nothing.
	for _, tok := range []string{ada, "ada-2"} {
		if _, err := e.st.SessionSubject(ctx, store.HashToken(tok), t0); !errors.Is(err, store.ErrNotFound) {
			t.Fatalf("session %s after erase: %v", tok, err)
		}
	}
	// No replay hands out ada's texts or subject, from whatever ID.
	for _, from := range []string{boot + ".0", boot + ".3"} {
		all := readStream(t, stream.URL, from)
		if !strings.Contains(all, "event: reset") {
			t.Fatalf("replay from %s after erase without reset: %s", from, all)
		}
		for _, gone := range []string{ada, "ada-writes"} {
			if strings.Contains(all, gone) {
				t.Fatalf("replay from %s after erase holds %q: %s", from, gone, all)
			}
		}
	}
	second := e.signed("POST", "/vos/erase?subject="+ada)
	unknown := e.signed("POST", "/vos/erase?subject=never-seen")
	invalid := e.signed("POST", "/vos/erase?subject="+url.QueryEscape(bob+"\n"+ada))
	for _, a := range []answer{second, unknown, invalid} {
		if a.status != first.status || a.body != first.body {
			t.Fatalf("erase answers differ: %d %q vs %d %q", a.status, a.body, first.status, first.body)
		}
	}
	for _, s := range []string{ada, url.QueryEscape("a b")} {
		if a := e.signed("GET", "/vos/export?subject="+s); a.status != 200 || !strings.Contains(a.body, `"account":null`) || !strings.Contains(a.body, `"messages":[]`) ||
			!strings.Contains(a.body, `"memberships":[]`) {
			t.Fatalf("export of %s: %s", s, a.body)
		}
	}
	// bob is untouched by the invalid subject.
	if a := e.signed("GET", "/vos/export?subject="+bob); !strings.Contains(a.body, "bob-writes") {
		t.Fatalf("bob after erase: %s", a.body)
	}
}

// readStream reads an event stream until it ends and returns it as text.
func readStream(t *testing.T, url, lastID string) string {
	t.Helper()
	req, _ := http.NewRequest("GET", url, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	return string(raw)
}

// failingCheckpoint erases like the store, then reports the checkpoint
// after the commit as failed.
type failingCheckpoint struct{ *store.Store }

func (f failingCheckpoint) Erase(ctx context.Context, subject string, now time.Time) (store.Erasure, error) {
	er, err := f.Store.Erase(ctx, subject, now)
	if err != nil {
		return er, err
	}
	return er, errors.New("store: checkpoint: injected")
}

// TestEraseCheckpointFails: a failing checkpoint gives 500, but the
// person's streams end, the buffer is empty and the others hear of it.
func TestEraseCheckpointFails(t *testing.T) {
	core := fakecore.New(t, "https://verein.example", "chat", "secret")
	ctx := context.Background()
	st, err := store.Open(ctx, storetest.Migrated(t, filepath.Join(t.TempDir(), store.FileName)))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	hub := events.NewHub(events.Options{StreamDuration: 10 * time.Second})
	t.Cleanup(hub.Close)
	now := func() time.Time { return t0 }
	mux := http.NewServeMux()
	dir, err := files.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	people := &fakeDirectory{}
	h := &Handler{Store: failingCheckpoint{st}, Hub: hub, Now: now, RetentionDays: 365, Files: dir, Directory: people, ModuleID: "chat"}
	h.Keys, h.Issuer = keysOf(core, now)
	h.Register(mux)
	mux.HandleFunc("GET /events/{subject}", func(w http.ResponseWriter, r *http.Request) { hub.Serve(w, r, r.PathValue("subject"), nil) })
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	const ada, bob = "pairwise-ada-Xk2", "pairwise-bob-Lm7"
	for _, s := range []string{ada, bob} {
		if err := st.SignIn(ctx, s, store.HashToken(s), t0, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	g, err := st.CreateGroup(ctx, ada, "Vorstand", "", []string{bob}, t0, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	m, to, err := st.PostMessage(ctx, ada, g.ID, "ada-writes", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	hub.Publish(events.MessageCreated, m, to)
	before := readUntil(t, srv.URL+"/events/"+bob, "", "id: ")
	// The ID before ada's message: a replay from there would hand it out.
	boot, _, _ := strings.Cut(before[strings.Index(before, "id: ")+4:], ".")
	lastID := boot + ".0"
	if text := readUntil(t, srv.URL+"/events/"+bob, lastID, "ada-writes"); !strings.Contains(text, "ada-writes") {
		t.Fatalf("replay before the erase: %s", text)
	}

	// Live streams of both: ada's must end by itself, bob's must hear of
	// the deleted message.
	adaDone := make(chan string, 1)
	bobGot := make(chan string, 1)
	go func() { adaDone <- readStream(t, srv.URL+"/events/"+ada, "") }()
	go func() { bobGot <- readUntil(t, srv.URL+"/events/"+bob, "", "event: message.deleted") }()
	deadline := time.Now().Add(5 * time.Second)
	for hub.Streams() != 2 {
		if time.Now().After(deadline) {
			t.Fatal("streams not open")
		}
		time.Sleep(5 * time.Millisecond)
	}

	target := "/vos/erase?subject=" + ada
	req, _ := http.NewRequest("POST", srv.URL+target, nil)
	req.Header.Set("Authorization", "Bearer "+core.CallToken("POST", target, t0))
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != 500 {
		t.Fatalf("erase: %d", resp.StatusCode)
	}
	if n := people.calls(); n != 1 {
		t.Fatalf("directory invalidated %d times, want 1", n)
	}

	select {
	case <-adaDone:
	case <-time.After(5 * time.Second):
		t.Fatal("ada's stream still open after the erase")
	}
	if text := <-bobGot; !strings.Contains(text, "event: message.deleted") || strings.Contains(text, "ada-writes") || strings.Contains(text, ada) {
		t.Fatalf("bob's stream: %s", text)
	}
	// The buffer was emptied: the old ID gets reset.
	if text := readUntil(t, srv.URL+"/events/"+bob, lastID, "event: reset"); !strings.Contains(text, "event: reset") || strings.Contains(text, "ada-writes") {
		t.Fatalf("replay from %s: %s", lastID, text)
	}
}

// readUntil reads an event stream until a line holds want, the stream
// ends or 5 seconds pass, and returns what it read.
func readUntil(t *testing.T, url, lastID, want string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", url, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Error(err)
		return ""
	}
	defer resp.Body.Close()
	var b strings.Builder
	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		b.WriteString(sc.Text() + "\n")
		if strings.Contains(sc.Text(), want) {
			break
		}
	}
	return b.String()
}

// put stores content as a complete upload of subject in conversation
// conv, the way the API does, and returns its ID.
func (e *env) put(subject string, conv int64, name, content string) int64 {
	e.t.Helper()
	ctx := context.Background()
	id, err := e.st.CreateUpload(ctx, subject, conv, name, int64(len(content)), 1<<40, t0)
	if err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.files.WriteAt(id, 0, strings.NewReader(content)); err != nil {
		e.t.Fatal(err)
	}
	c, err := files.Inspect(e.files.TempPath(id))
	if err != nil {
		e.t.Fatal(err)
	}
	if err := e.files.Keep(ctx, e.st, e.files.TempPath(id), c.SHA256, func() error {
		_, err := e.st.CompleteUpload(ctx, subject, id, store.Blob{SHA256: c.SHA256, Size: c.Size}, c.Type, c.Image, t0)
		return err
	}); err != nil {
		e.t.Fatal(err)
	}
	return id
}

// volume is everything the module keeps on disk: database, WAL and files.
func (e *env) volume() []byte {
	e.t.Helper()
	var all []byte
	err := filepath.WalkDir(filepath.Dir(e.db), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := os.ReadFile(p)
		all = append(all, raw...)
		return err
	})
	if err != nil {
		e.t.Fatal(err)
	}
	return all
}

func TestFilesExportAndErase(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const ada, bob = "pairwise-ada-Xk2", "pairwise-bob-Lm7"
	for _, s := range []string{ada, bob} {
		if err := e.st.SignIn(ctx, s, store.HashToken(s), t0, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	g, err := e.st.CreateGroup(ctx, ada, "Vorstand", "", []string{bob}, t0, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	const (
		adaOnly = "Adas-geheime-Datei-7f3a"
		shared  = "Gemeinsames-Protokoll-91c"
		bobOnly = "Bobs-eigene-Datei-2d8e"
		adaOpen = "Adas-halber-Upload-55b"
	)
	adaFile := e.put(ada, g.ID, "Ada-Kasse.pdf", adaOnly)
	adaShared := e.put(ada, g.ID, "Protokoll.txt", shared)
	bobShared := e.put(bob, g.ID, "Protokoll.txt", shared)
	bobFile := e.put(bob, g.ID, "Bob.txt", bobOnly)
	if _, _, err := e.st.PostMessage(ctx, ada, g.ID, "ada-writes", 0, t0, adaFile, adaShared); err != nil {
		t.Fatal(err)
	}
	if _, _, err := e.st.PostMessage(ctx, bob, g.ID, "bob-writes", 0, t0, bobShared, bobFile); err != nil {
		t.Fatal(err)
	}
	open, err := e.st.CreateUpload(ctx, ada, g.ID, "halb.bin", 1000, 1<<40, t0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.files.WriteAt(open, 0, strings.NewReader(adaOpen)); err != nil {
		t.Fatal(err)
	}

	// Export: metadata of own uploads, content of own files only.
	a := e.signed("GET", "/vos/export?subject="+ada)
	var ex struct {
		Data store.Export `json:"data"`
	}
	if err := json.Unmarshal([]byte(a.body), &ex); err != nil || len(ex.Data.Attachments) != 3 {
		t.Fatalf("export: %s", a.body)
	}
	if at := ex.Data.Attachments[0]; at.ID != adaFile || at.Name != "Ada-Kasse.pdf" || at.MessageID == nil || !at.Complete ||
		at.Size != int64(len(adaOnly)) || ex.Data.Attachments[2].Complete || ex.Data.Attachments[2].MessageID != nil {
		t.Fatalf("attachments %+v", ex.Data.Attachments)
	}
	if strings.Contains(a.body, "Bob.txt") {
		t.Fatalf("export holds more than ada's metadata: %s", a.body)
	}
	// files lists the complete uploads with their hash, not the open one.
	var listed struct {
		Files []struct {
			ID, Name, SHA256 string
			Size             int64
		} `json:"files"`
	}
	if err := json.Unmarshal([]byte(a.body), &listed); err != nil || len(listed.Files) != 2 || listed.Files[0].ID != fmt.Sprint(adaFile) ||
		listed.Files[0].Name != "Ada-Kasse.pdf" || len(listed.Files[0].SHA256) != 64 || listed.Files[1].ID != fmt.Sprint(adaShared) {
		t.Fatalf("files %+v %v", listed.Files, err)
	}
	file := func(id int64, subject string) string {
		return fmt.Sprintf("/vos/export/files/%d?subject=%s", id, subject)
	}
	if f := e.signed("GET", file(adaFile, ada)); f.status != 200 || f.body != adaOnly ||
		f.header.Get("Content-Type") != "application/octet-stream" || f.header.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("own file: %d %v %q", f.status, f.header, f.body)
	}
	for _, target := range []string{file(bobFile, ada), file(open, ada), file(9999, ada), file(adaFile, "never-seen"), "/vos/export/files/x?subject=" + ada} {
		if f := e.signed("GET", target); f.status != 404 || strings.Contains(f.body, "Datei") {
			t.Fatalf("%s: %d %s", target, f.status, f.body)
		}
	}
	if f := e.call("GET", file(adaFile, ada), ""); !isSDKRejection(f) {
		t.Fatalf("without token: %d %s", f.status, f.body)
	}
	if f := e.call("GET", file(adaFile, ada), "Bearer "+e.core.CallToken("GET", file(adaFile, bob), t0)); !isSDKRejection(f) {
		t.Fatalf("token for another subject: %d", f.status)
	}

	before := e.volume()
	for _, s := range []string{adaOnly, shared, bobOnly, adaOpen, "Ada-Kasse.pdf"} {
		if !bytes.Contains(before, []byte(s)) {
			t.Fatalf("%q not in the volume before the erase", s)
		}
	}
	first := e.signed("POST", "/vos/erase?subject="+ada)
	if first.status != 200 {
		t.Fatalf("erase: %d %s", first.status, first.body)
	}
	after := e.volume()
	for _, gone := range []string{adaOnly, adaOpen, "Ada-Kasse.pdf", ada} {
		if bytes.Contains(after, []byte(gone)) {
			t.Fatalf("%q still in database, WAL or files", gone)
		}
	}
	for _, kept := range []string{shared, bobOnly, "bob-writes"} {
		if !bytes.Contains(after, []byte(kept)) {
			t.Fatalf("%q is gone", kept)
		}
	}
	msgs, err := e.st.Messages(ctx, bob, g.ID, store.Page{Limit: 10})
	if err != nil || len(msgs) != 2 || len(msgs[0].Attachments) != 0 || len(msgs[1].Attachments) != 2 {
		t.Fatalf("messages after erase %+v %v", msgs, err)
	}
	if second := e.signed("POST", "/vos/erase?subject="+ada); second.status != first.status || second.body != first.body {
		t.Fatalf("second erase: %d %s", second.status, second.body)
	}
	if f := e.signed("GET", file(adaFile, ada)); f.status != 404 {
		t.Fatalf("file after erase: %d", f.status)
	}
}

// TestConformance puts the module through the checks of the contract of
// sdk/contracts, with a message and a file of the subject.
func TestConformance(t *testing.T) {
	e := newEnv(t)
	ctx := context.Background()
	const ada, bob = "pairwise-ada-Xk2", "pairwise-bob-Lm7"
	for _, s := range []string{ada, bob} {
		if err := e.st.SignIn(ctx, s, store.HashToken(s), t0, t0.Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	g, err := e.st.CreateGroup(ctx, ada, "Vorstand", "", []string{bob}, t0, store.KnownOnly)
	if err != nil {
		t.Fatal(err)
	}
	f := e.put(ada, g.ID, "Protokoll.txt", "Tagesordnung")
	if _, _, err := e.st.PostMessage(ctx, ada, g.ID, "ada-writes", 0, t0, f); err != nil {
		t.Fatal(err)
	}
	raw := func(method, target, authorization string) *http.Response {
		req, err := http.NewRequest(method, e.srv.URL+target, nil)
		if err != nil {
			t.Fatal(err)
		}
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		resp, err := e.srv.Client().Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	conformtest.Run(t, func(method, target string) *http.Response {
		return raw(method, target, "Bearer "+e.core.CallToken(method, target, t0))
	}, conformtest.Options{
		ModuleID: "chat", Subject: ada, UnknownSubject: "never-seen", RequireRecordsV2: true,
		Raw: raw, Issuer: e.core.Issuer, Kid: e.core.Key().Kid, Now: func() time.Time { return t0 },
	})
}

// TestRefusalLog: a refused call leaves one log line with the path only,
// never the query (it holds the subject), the token or the reason.
func TestRefusalLog(t *testing.T) {
	e := newEnv(t)
	var buf bytes.Buffer
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	const secret = "pairwise-ada-Xk2"
	token := e.core.CallToken("GET", "/vos/export?subject=other", t0)
	if a := e.call("GET", "/vos/export?subject="+secret, "Bearer "+token); !isSDKRejection(a) {
		t.Fatalf("got %d %q", a.status, a.body)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log lines: %q", buf.String())
	}
	var line map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &line); err != nil {
		t.Fatal(err)
	}
	delete(line, "time")
	want := map[string]any{"level": "INFO", "msg": "call token refused", "path": "/vos/export"}
	if fmt.Sprint(line) != fmt.Sprint(want) {
		t.Fatalf("log line %v, want %v", line, want)
	}
	for _, leak := range []string{secret, token, "subject"} {
		if strings.Contains(buf.String(), leak) {
			t.Errorf("log holds %q: %s", leak, buf.String())
		}
	}
}
