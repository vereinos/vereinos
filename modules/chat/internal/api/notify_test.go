package api

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/directory"
	"github.com/vereinos/vereinos/modules/chat/internal/events"
	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
	"github.com/vereinos/vereinos/modules/chat/internal/notify"
	"github.com/vereinos/vereinos/modules/chat/internal/store"
)

const coreSecret = "client-secret-for-tests-XYZ"

var t0 = time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)

// noticeEnv is an API with a fixed clock that sends notices to a fake
// core.
type noticeEnv struct {
	*env
	core   *fakecore.Core
	sender *notify.Sender
}

func newNoticeEnv(t *testing.T, hubOpts events.Options, senderOpts notify.Options) *noticeEnv {
	t.Helper()
	e := &noticeEnv{env: newEnv(t, hubOpts), core: fakecore.New(t, "https://verein.example", "chat", coreSecret)}
	e.setNow(t0)
	senderOpts.CoreURL, senderOpts.ClientID, senderOpts.ClientSecret = e.core.URL(), "chat", coreSecret
	senderOpts.Client, senderOpts.Now = e.core.Server.Client(), e.peek
	e.sender = notify.New(senderOpts)
	t.Cleanup(e.sender.Close)
	opts := e.opts
	opts.Notify = e.sender
	e.restart(opts)
	return e
}

// sent waits until the sender is idle and returns the calls to the core
// since the last time.
func (e *noticeEnv) sent(since *int) []fakecore.Notification {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for e.sender.Pending() != 0 {
		if time.Now().After(deadline) {
			e.t.Fatalf("%d notices pending", e.sender.Pending())
		}
		time.Sleep(time.Millisecond)
	}
	all := e.core.Notifications()
	out := all[*since:]
	*since = len(all)
	return out
}

func recipients(ns []fakecore.Notification) []string {
	var out []string
	for _, n := range ns {
		out = append(out, n.To.Subject)
	}
	slices.Sort(out)
	return out
}

var noticeKey = regexp.MustCompile(`^n-[0-9a-f]{32}$`)

// TestNoticeGroup: a message in a group tells everyone but the author,
// without text, then not again within 10 minutes.
func TestNoticeGroup(t *testing.T) {
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	e.account("a", "b", "c")
	g := e.group("a", "b", "c")
	var seen int
	first := e.post("a", g.ID, "Treffen um acht")
	got := e.sent(&seen)
	if rs := recipients(got); !slices.Equal(rs, []string{"b", "c"}) {
		t.Fatalf("recipients %v", rs)
	}
	for _, n := range got {
		if n.Status != 202 || n.Kind != "message" || n.Importance != "normal" ||
			n.Title["de"] != "Neue Nachricht in Vorstand" || n.Title["en"] != "New message in Vorstand" || len(n.Title) != 2 ||
			n.URL != fmt.Sprintf("%s/c/%d", moduleURL, g.ID) || n.Text != nil || !noticeKey.MatchString(n.Key) {
			t.Fatalf("notice %+v", n)
		}
		if strings.Contains(n.Body, "Treffen") || strings.Contains(n.Body, `"text"`) {
			t.Fatalf("body with text: %s", n.Body)
		}
	}
	if got[0].Key == got[1].Key {
		t.Fatal("same key twice")
	}

	e.setNow(first.CreatedAt.Add(10*time.Minute - time.Second))
	e.post("a", g.ID, "noch da?")
	if got := e.sent(&seen); len(got) != 0 {
		t.Fatalf("9:59 later: %d notices", len(got))
	}
	e.setNow(first.CreatedAt.Add(10 * time.Minute))
	e.post("a", g.ID, "hallo?")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"b", "c"}) {
		t.Fatalf("10:00 later: %v", rs)
	}
	// An answer of b a minute later tells a (never told yet, and no longer
	// present after writing), not c (told just now).
	e.setNow(first.CreatedAt.Add(11*time.Minute + time.Second))
	e.post("b", g.ID, "ja")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"a"}) {
		t.Fatalf("answer of b: %v", rs)
	}
}

// TestNoticeDirect: a direct conversation names nobody.
func TestNoticeDirect(t *testing.T) {
	const ada, bob = "pairwise-ada-Qw3", "pairwise-bob-Zt8"
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	dir := &fakeDirectory{}
	dir.set(true, directory.Person{Subject: ada, Name: "Ada Lovelace"}, directory.Person{Subject: bob, Name: "Bob Geheim"})
	e.withDirectory(dir)
	e.account(ada, bob)
	r := e.call(ada, "POST", "/api/v1/conversations/direct", map[string]string{"subject": bob})
	var d store.Conversation
	r.decode(t, &d)
	e.post(ada, d.ID, "Hallo Bob")
	var seen int
	got := e.sent(&seen)
	if len(got) != 1 || got[0].To.Subject != bob || got[0].Title["de"] != "Neue Direktnachricht" || got[0].Title["en"] != "New direct message" {
		t.Fatalf("notices %+v", got)
	}
	for _, leak := range []string{ada, "Ada", "Lovelace", "Bob Geheim", "Hallo"} {
		if strings.Contains(got[0].Body, leak) {
			t.Fatalf("body holds %q: %s", leak, got[0].Body)
		}
	}
}

// TestNoticePresence: only a sign of life of at most 60 s counts as
// present; an open stream alone does not.
func TestNoticePresence(t *testing.T) {
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	e.account("a", "b", "c")
	g := e.group("a", "b", "c")
	var seen int
	waitB, waitC := e.listen("b", ""), e.listen("c", "")
	e.waitStreams(2)
	e.post("a", g.ID, "eins")
	if got := e.sent(&seen); len(got) != 0 {
		t.Fatalf("with fresh streams: %d notices", len(got))
	}
	e.setNow(t0.Add(51 * time.Second))
	if r := e.call("c", "POST", "/api/v1/presence", map[string]any{}); r.status != 204 {
		t.Fatalf("presence: %d %s", r.status, r.body)
	}
	e.setNow(t0.Add(61 * time.Second))
	e.post("a", g.ID, "zwei")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"b"}) {
		t.Fatalf("61 s after the stream opened: %v", rs)
	}
	if e.hub.Streams() != 2 {
		t.Fatal("streams ended")
	}
	e.hub.Disconnect("b")
	e.hub.Disconnect("c")
	waitB()
	waitC()
}

// TestNoticeMuted: muted hears nothing and keeps notified_at; unmuted
// hears again.
func TestNoticeMuted(t *testing.T) {
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	e.account("a", "b", "c")
	g := e.group("a", "b", "c")
	path := fmt.Sprintf("/api/v1/conversations/%d/mute", g.ID)
	notifiedAt := func(sub string) *time.Time {
		ex, err := e.st.Export(context.Background(), sub)
		if err != nil || len(ex.Memberships) != 1 {
			t.Fatalf("export %+v %v", ex, err)
		}
		return ex.Memberships[0].NotifiedAt
	}
	var seen int
	e.post("a", g.ID, "eins")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"b", "c"}) {
		t.Fatalf("first: %v", rs)
	}
	before := notifiedAt("b")
	if r := e.call("b", "PUT", path, map[string]bool{"muted": true}); r.status != 200 {
		t.Fatalf("mute: %d %s", r.status, r.body)
	}
	e.setNow(t0.Add(time.Hour))
	e.post("a", g.ID, "zwei")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"c"}) {
		t.Fatalf("muted: %v", rs)
	}
	if after := notifiedAt("b"); after == nil || !after.Equal(*before) {
		t.Fatalf("notified_at of muted b moved from %v to %v", before, after)
	}
	if r := e.call("b", "PUT", path, map[string]bool{"muted": false}); r.status != 200 {
		t.Fatalf("unmute: %d %s", r.status, r.body)
	}
	e.setNow(t0.Add(2 * time.Hour))
	e.post("a", g.ID, "drei")
	if rs := recipients(e.sent(&seen)); !slices.Equal(rs, []string{"b", "c"}) {
		t.Fatalf("unmuted: %v", rs)
	}
}

// TestNoticeConcurrent: 20 messages at once tell every member once.
func TestNoticeConcurrent(t *testing.T) {
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	e.account("a", "b", "c", "d")
	g := e.group("a", "b", "c", "d")
	// a and b are present before they write: otherwise the first message
	// of one may reach the other, depending on which goroutine runs first.
	for _, u := range []string{"a", "b"} {
		if r := e.call(u, "POST", "/api/v1/presence", map[string]any{}); r.status != 204 {
			t.Fatalf("presence %s: %d %s", u, r.status, r.body)
		}
	}
	var wg sync.WaitGroup
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			author := []string{"a", "b"}[i%2]
			r := e.call(author, "POST", fmt.Sprintf("/api/v1/conversations/%d/messages", g.ID), map[string]string{"body": "m" + strconv.Itoa(i)})
			if r.status != 201 {
				t.Errorf("post %d: %d", i, r.status)
			}
		}()
	}
	wg.Wait()
	var seen int
	rs := recipients(e.sent(&seen))
	// a and b are present; c and d hear once.
	if !slices.Equal(rs, []string{"c", "d"}) {
		t.Fatalf("told %v", rs)
	}
}

// TestNoNoticeWithoutNewMessage: editing, deleting, joining, reading and
// muting tell nobody.
func TestNoNoticeWithoutNewMessage(t *testing.T) {
	e := newNoticeEnv(t, events.Options{}, notify.Options{})
	e.account("a", "b", "c")
	g := e.group("a", "b")
	m, _, err := e.st.PostMessage(context.Background(), "a", g.ID, "vorher", 0, t0)
	if err != nil {
		t.Fatal(err)
	}
	msg := fmt.Sprintf("/api/v1/messages/%d", m.ID)
	conv := fmt.Sprintf("/api/v1/conversations/%d", g.ID)
	for _, c := range []struct {
		user, method, path string
		body               any
	}{
		{"a", "PATCH", msg, map[string]string{"body": "geändert"}},
		{"a", "POST", conv + "/members", map[string]string{"subject": "c"}},
		{"b", "POST", conv + "/read", map[string]int64{"message_id": m.ID}},
		{"b", "PUT", conv + "/mute", map[string]bool{"muted": true}},
		{"a", "DELETE", msg, nil},
		{"a", "POST", "/api/v1/conversations/direct", map[string]string{"subject": "c"}},
		{"a", "DELETE", conv + "/members/c", nil},
	} {
		if r := e.call(c.user, c.method, c.path, c.body); r.status >= 300 {
			t.Fatalf("%s %s: %d %s", c.method, c.path, r.status, r.body)
		}
	}
	var seen int
	if got := e.sent(&seen); len(got) != 0 {
		t.Fatalf("%d notices: %+v", len(got), got)
	}
}

// TestPostDoesNotWaitForNotices: with the core stuck and the queue full,
// posting goes on with 201; the drops are counted in the log, which names
// nobody.
func TestPostDoesNotWaitForNotices(t *testing.T) {
	buf := &lockedBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, nil)))
	t.Cleanup(func() { slog.SetDefault(old) })
	e := newNoticeEnv(t, events.Options{}, notify.Options{Queue: 1, Workers: 1})
	release := e.core.HoldNotifications()
	defer release()
	members := []string{"m1", "m2", "m3", "m4", "m5", "m6"}
	e.account(append([]string{"a"}, members...)...)
	g := e.group("a", members...)
	start := time.Now()
	for i := range 5 {
		e.setNow(t0.Add(time.Duration(i) * time.Hour))
		e.post("a", g.ID, "eilig")
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("posting took %v", d)
	}
	e.sender.Close()
	out := buf.String()
	if !strings.Contains(out, "notifications dropped") {
		t.Fatalf("log %s", out)
	}
	for _, leak := range append(members, "Vorstand", moduleURL, "/c/") {
		if strings.Contains(out, leak) {
			t.Fatalf("log holds %q: %s", leak, out)
		}
	}
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestMute(t *testing.T) {
	e := newEnv(t, events.Options{StreamDuration: 500 * time.Millisecond})
	e.account("a", "b", "x")
	g := e.group("a", "b")
	path := fmt.Sprintf("/api/v1/conversations/%d/mute", g.ID)
	tests := []struct {
		name    string
		subject string
		path    string
		body    any
		headers []string
		status  int
		code    string
	}{
		{"not a member", "x", path, map[string]bool{"muted": true}, nil, 404, "not_found"},
		{"no conversation", "a", "/api/v1/conversations/999/mute", map[string]bool{"muted": true}, nil, 404, "not_found"},
		{"foreign origin", "a", path, map[string]bool{"muted": true}, []string{"Origin", "https://evil.example"}, 403, "origin_not_allowed"},
		{"no bool", "a", path, map[string]string{"muted": "yes"}, nil, 400, "invalid_json"},
		{"no field", "a", path, map[string]any{}, nil, 400, "invalid_muted"},
		{"null", "a", path, `{"muted":null}`, nil, 400, "invalid_muted"},
		{"unknown field", "a", path, map[string]any{"muted": true, "until": 8}, nil, 400, "invalid_json"},
		{"too large", "a", path, `{"muted":true,"x":"` + strings.Repeat("x", MaxBody) + `"}`, nil, 413, "too_large"},
		{"no session", "", path, map[string]bool{"muted": true}, nil, 401, "not_signed_in"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := e.call(tc.subject, "PUT", tc.path, tc.body, tc.headers...)
			if r.status != tc.status || r.errCode() != tc.code {
				t.Fatalf("%d %s, want %d %s", r.status, r.body, tc.status, tc.code)
			}
		})
	}
	waits := map[string]func() (int, []got){}
	for _, s := range []string{"a", "b"} {
		waits[s] = e.listen(s, "")
	}
	waits["a2"] = e.listen("a", "") // a second tab of a
	e.waitStreams(3)
	r := e.call("a", "PUT", path, map[string]bool{"muted": true})
	if r.status != 200 || strings.TrimSpace(string(r.body)) != fmt.Sprintf(`{"conversation_id":%d,"muted":true}`, g.ID) {
		t.Fatalf("mute: %d %s", r.status, r.body)
	}
	list := map[string]bool{}
	for _, s := range []string{"a", "b"} {
		for _, c := range e.list(s) {
			list[s] = c.Muted
		}
	}
	if !list["a"] || list["b"] {
		t.Fatalf("muted in the lists: %v", list)
	}
	if !strings.Contains(string(e.call("a", "GET", "/api/v1/conversations", nil).body), `"muted":true`) {
		t.Fatal("list without muted")
	}
	for s, want := range map[string]string{"a": "muted", "a2": "muted", "b": ""} {
		_, evs := waits[s]()
		if types(evs) != want {
			t.Fatalf("%s got %q, want %q", s, types(evs), want)
		}
		if want != "" && evs[0].data != fmt.Sprintf(`{"conversation_id":%d,"muted":true}`, g.ID) {
			t.Fatalf("event data %s", evs[0].data)
		}
	}
	if r := e.call("a", "PUT", path, map[string]bool{"muted": false}); r.status != 200 || e.list("a")[0].Muted {
		t.Fatalf("unmute: %d %s", r.status, r.body)
	}
}
