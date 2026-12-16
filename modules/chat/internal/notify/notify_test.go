package notify

import (
	"bytes"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vereinos/vereinos/modules/chat/internal/fakecore"
)

const (
	secret  = "client-secret-for-tests-XYZ"
	subject = "pairwise-bob-Zt8aaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	link    = "https://chat-k7m2qx9a.verein.example/c/7"
)

var title = Text{"de": "Neue Nachricht in Geheimrat", "en": "New message in Geheimrat"}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func captureLogs(t *testing.T) *syncBuffer {
	t.Helper()
	buf := &syncBuffer{}
	old := slog.Default()
	slog.SetDefault(slog.New(slog.NewJSONHandler(buf, &slog.HandlerOptions{Level: slog.LevelDebug})))
	t.Cleanup(func() { slog.SetDefault(old) })
	return buf
}

type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = c.now.Add(d)
}

type env struct {
	t     *testing.T
	core  *fakecore.Core
	clock *clock
	s     *Sender
	logs  *syncBuffer
}

func newEnv(t *testing.T, opts Options) *env {
	t.Helper()
	e := &env{t: t, logs: captureLogs(t), core: fakecore.New(t, "https://verein.example", "chat", secret)}
	e.clock = &clock{now: time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)}
	if opts.CoreURL == "" {
		opts.CoreURL = e.core.URL()
	}
	opts.ClientID, opts.ClientSecret, opts.Client, opts.Now = "chat", secret, e.core.Server.Client(), e.clock.Now
	if opts.Backoff == nil {
		opts.Backoff = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	}
	e.s = New(opts)
	t.Cleanup(e.s.Close)
	return e
}

func (e *env) send() bool {
	return e.s.Send(Notification{Subject: subject, Kind: "message", Title: title, URL: link})
}

// idle waits until nothing is queued or being sent.
func (e *env) idle() {
	e.t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for e.s.Pending() != 0 {
		if time.Now().After(deadline) {
			e.t.Fatalf("%d notifications still pending", e.s.Pending())
		}
		time.Sleep(time.Millisecond)
	}
}

// noLeaks checks that no log line names the subject, the title, the
// link, a key or the address of the core.
func (e *env) noLeaks() {
	e.t.Helper()
	out := e.logs.String()
	leaks := []string{subject, "Geheimrat", "Neue Nachricht", link, "/c/7", e.core.URL(), "/api/v1/module/notifications", secret}
	for _, n := range e.core.Notifications() {
		leaks = append(leaks, n.Key)
	}
	for _, leak := range leaks {
		if strings.Contains(out, leak) {
			e.t.Fatalf("log holds %q:\n%s", leak, out)
		}
	}
}

func TestBody(t *testing.T) {
	e := newEnv(t, Options{})
	e.send()
	e.send()
	e.idle()
	got := e.core.Notifications()
	if len(got) != 2 {
		t.Fatalf("%d calls", len(got))
	}
	key := regexp.MustCompile(`^n-[0-9a-f]{32}$`)
	for _, n := range got {
		if n.Status != 202 || n.To.Subject != subject || n.Kind != "message" || n.Importance != "normal" ||
			n.Title["de"] != title["de"] || n.Title["en"] != title["en"] || n.URL != link || !key.MatchString(n.Key) {
			t.Fatalf("notification %+v", n)
		}
		if n.Text != nil || strings.Contains(n.Body, `"text"`) {
			t.Fatalf("body with text: %s", n.Body)
		}
	}
	if got[0].Key == got[1].Key {
		t.Fatal("two notifications share a key")
	}
	e.noLeaks()
}

func TestRetries(t *testing.T) {
	tests := []struct {
		name     string
		statuses []int
		calls    int
		log      string
	}{
		{"503 then 202", []int{503}, 2, ""},
		{"429 then 202 after Retry-After", []int{429}, 2, ""},
		{"400 not again", []int{400}, 1, "notification refused by the core"},
		{"422 not again", []int{422}, 1, "notification refused by the core"},
		{"three repetitions at most", []int{500, 502, 503, 504, 202}, 4, "notification not sent"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t, Options{})
			e.core.SetNotifyStatus(tc.statuses...)
			start := time.Now()
			e.send()
			e.idle()
			got := e.core.Notifications()
			if len(got) != tc.calls {
				t.Fatalf("%d calls, want %d", len(got), tc.calls)
			}
			for _, n := range got {
				if n.Key != got[0].Key {
					t.Fatalf("repetition with another key: %q, %q", n.Key, got[0].Key)
				}
			}
			if tc.statuses[0] == 429 && time.Since(start) < 900*time.Millisecond {
				t.Fatalf("429 repeated after %v, Retry-After says 1 s", time.Since(start))
			}
			if out := e.logs.String(); (tc.log == "") != (out == "") || !strings.Contains(out, tc.log) {
				t.Fatalf("log %q, want %q", out, tc.log)
			}
			e.noLeaks()
		})
	}
}

func TestNetworkError(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	gone.Close()
	e := newEnv(t, Options{CoreURL: gone.URL})
	e.send()
	e.idle()
	out := e.logs.String()
	if !strings.Contains(out, "notification not sent") || !strings.Contains(out, `"attempts":4`) || strings.Contains(out, gone.URL) {
		t.Fatalf("log %s", out)
	}
	e.noLeaks()
}

// TestRefused: 401 and 403 stop sending for an hour, logged once.
func TestRefused(t *testing.T) {
	for _, status := range []int{401, 403} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			e := newEnv(t, Options{})
			e.core.SetNotifyStatus(status)
			e.send()
			e.idle()
			for range 3 {
				if e.send() {
					t.Fatal("queued while paused")
				}
			}
			e.clock.add(59 * time.Minute)
			e.send()
			e.idle()
			if n := len(e.core.Notifications()); n != 1 {
				t.Fatalf("%d calls within the hour", n)
			}
			if out := e.logs.String(); strings.Count(out, "\n") != 1 || !strings.Contains(out, "pausing for an hour") {
				t.Fatalf("log %q", out)
			}
			e.clock.add(time.Minute)
			if !e.send() {
				t.Fatal("not queued after the hour")
			}
			e.idle()
			if got := e.core.Notifications(); len(got) != 2 || got[1].Status != 202 {
				t.Fatalf("after the hour: %+v", got)
			}
			e.noLeaks()
		})
	}
}

// TestQueueFull: Send never waits; what does not fit is dropped and
// counted in the log, as is what is queued at Close.
func TestQueueFull(t *testing.T) {
	e := newEnv(t, Options{Queue: 2, Workers: 1})
	release := e.core.HoldNotifications()
	defer release()
	start := time.Now()
	queued := 0
	for range 50 {
		if e.send() {
			queued++
		}
	}
	if d := time.Since(start); d > time.Second {
		t.Fatalf("Send waited %v", d)
	}
	if queued < 2 || queued > 3 {
		t.Fatalf("%d queued, want 2 or 3 (queue and worker)", queued)
	}
	e.s.Close()
	release()
	out := e.logs.String()
	if !strings.Contains(out, "notifications dropped") || !strings.Contains(out, `"count":`) {
		t.Fatalf("log %s", out)
	}
	if e.send() {
		t.Fatal("queued after Close")
	}
	if e.s.Pending() != 0 {
		t.Fatalf("%d pending after Close", e.s.Pending())
	}
	e.noLeaks()
}

func TestOff(t *testing.T) {
	for _, o := range []Options{
		{ClientID: "chat", ClientSecret: secret},
		{CoreURL: "http://core:8080", ClientSecret: secret},
		{CoreURL: "http://core:8080", ClientID: "chat"},
	} {
		s := New(o)
		if s != nil {
			t.Fatalf("%+v: sender on", o)
		}
		if s.Send(Notification{Subject: subject}) || s.Pending() != 0 {
			t.Fatal("nil sender queued")
		}
		s.Close()
	}
}
