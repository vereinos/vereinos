package vos

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codeberg.org/oerm/vereinos/modules/chat/internal/events"
	"codeberg.org/oerm/vereinos/modules/chat/internal/fakecore"
	"codeberg.org/oerm/vereinos/modules/chat/internal/store"
	"codeberg.org/oerm/vereinos/modules/chat/internal/vostoken"
)

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

type env struct {
	t    *testing.T
	core *fakecore.Core
	st   *store.Store
	hub  *events.Hub
	db   string
	srv  *httptest.Server
}

func newEnv(t *testing.T) *env {
	t.Helper()
	e := &env{t: t, core: fakecore.New(t, "https://verein.example", "chat", "secret")}
	e.db = filepath.Join(t.TempDir(), store.FileName)
	st, err := store.Open(context.Background(), e.db)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	e.st = st
	e.hub = events.NewHub(events.Options{StreamDuration: 100 * time.Millisecond})
	t.Cleanup(e.hub.Close)
	now := func() time.Time { return t0 }
	h := &Handler{
		Store: st, Hub: e.hub, Now: now, RetentionDays: 365,
		Verifier: &vostoken.Verifier{Keys: vostoken.NewKeys(e.core.Server.Client(), e.core.URL(), "", now), ModuleID: "chat"},
	}
	mux := http.NewServeMux()
	h.Register(mux)
	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)
	return e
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
	for target, status := range map[string]int{"/vos/health": 200, "/vos/records": 200, "/vos/nothing": 404, "/vos/export": 400} {
		if a := e.signed("GET", target); a.status != status {
			t.Fatalf("%s: %d %s", target, a.status, a.body)
		}
	}
	var rec RecordsDoc
	if err := json.Unmarshal([]byte(e.signed("GET", "/vos/records").body), &rec); err != nil ||
		rec.Module != "chat" || rec.Purpose.De == "" || rec.Purpose.En == "" || rec.DataKinds[0].RetentionDays != 365 || rec.Recipients == nil {
		t.Fatalf("records %+v, %v", rec, err)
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
	g, _ := e.st.CreateGroup(ctx, ada, "Vorstand", "", []string{bob}, t0)
	e.hub.Publish(events.ConversationUpdated, g, g.Subjects())
	d, _, _, _ := e.st.CreateDirect(ctx, bob, ada, t0)
	e.hub.Publish(events.ConversationUpdated, d, d.Subjects())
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
	// bob's stream before the erasure shows the boot ID and ada's text.
	stream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { e.hub.Serve(w, r, bob) }))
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
	if len(ex.Data.Messages) != 2 || len(ex.Data.Memberships) != 2 || ex.Data.Account == nil ||
		ex.Data.Memberships[0].Name != "Vorstand" || ex.Data.Memberships[0].Role != "lead" || ex.Data.Memberships[1].Kind != "direct" {
		t.Fatalf("export %+v", ex.Data)
	}
	if ex.Data.Memberships[0].LastReadMessageID != 3 || ex.Data.Memberships[1].LastReadMessageID != 0 ||
		!strings.Contains(a.body, `"last_read_message_id":3`) {
		t.Fatalf("read pointers %+v", ex.Data.Memberships)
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

	first := e.signed("POST", "/vos/erase?subject="+ada)
	if first.status != 200 {
		t.Fatalf("erase: %d %s", first.status, first.body)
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
		if a := e.signed("GET", "/vos/export?subject="+s); a.status != 200 || !strings.Contains(a.body, `"account":null`) || !strings.Contains(a.body, `"messages":[]`) {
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
