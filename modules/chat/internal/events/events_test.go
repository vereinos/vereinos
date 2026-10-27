package events

import (
	"bufio"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

type sseEvent struct{ id, typ, data string }

type sseStream struct {
	retry  string
	lastID string // last id: line seen, also without data
	events []sseEvent
	status int
}

// read reads the stream at url as subject until it ends.
func read(t *testing.T, srv *httptest.Server, subject, lastID string) sseStream {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+"/?s="+subject, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Error(err) // may run in a goroutine
		return sseStream{}
	}
	defer resp.Body.Close()
	out := sseStream{status: resp.StatusCode}
	if resp.StatusCode != 200 {
		return out
	}
	sc := bufio.NewScanner(resp.Body)
	var cur sseEvent
	for sc.Scan() {
		line := sc.Text()
		k, v, _ := strings.Cut(line, ": ")
		switch k {
		case "retry":
			out.retry = v
		case "id":
			cur.id, out.lastID = v, v
		case "event":
			cur.typ = v
		case "data":
			cur.data = v
		case "":
			if cur.typ != "" {
				out.events = append(out.events, cur)
			}
			cur = sseEvent{}
		}
	}
	return out
}

func newServer(t *testing.T, h *Hub) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.Serve(w, r, r.URL.Query().Get("s"))
	}))
	t.Cleanup(srv.Close)
	return srv
}

// waitStreams waits until n streams are open.
func waitStreams(t *testing.T, h *Hub, n int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		h.mu.Lock()
		total := h.total
		h.mu.Unlock()
		if total == n {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d streams open, want %d", total, n)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestLiveEventsOnlyToRecipients(t *testing.T) {
	h := NewHub(Options{StreamDuration: 300 * time.Millisecond})
	srv := newServer(t, h)
	var wg sync.WaitGroup
	got := map[string]sseStream{}
	var mu sync.Mutex
	for _, s := range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st := read(t, srv, s, "")
			mu.Lock()
			got[s] = st
			mu.Unlock()
		}()
	}
	waitStreams(t, h, 2)
	h.Publish(MessageCreated, map[string]int{"id": 1}, []string{"a"})
	h.Publish(MessageCreated, map[string]int{"id": 2}, []string{"a", "b"})
	wg.Wait()
	if a := got["a"]; a.retry != "1000" || len(a.events) != 2 || a.events[1].data != `{"id":2}` || a.events[1].id != h.boot+".2" {
		t.Fatalf("a got %+v", a)
	}
	if b := got["b"]; len(b.events) != 1 || b.events[0].data != `{"id":2}` {
		t.Fatalf("b got %+v", b)
	}
}

func TestLastEventID(t *testing.T) {
	h := NewHub(Options{Buffer: 4, StreamDuration: 50 * time.Millisecond})
	srv := newServer(t, h)
	first := read(t, srv, "a", "")
	if first.lastID != h.boot+".0" || len(first.events) != 0 {
		t.Fatalf("empty stream %+v", first)
	}
	h.Publish(MessageCreated, 1, []string{"a"})
	h.Publish(MessageCreated, 2, []string{"b"})
	h.Publish(MessageCreated, 3, []string{"a"})

	tests := []struct {
		name   string
		lastID string
		want   []string // data, or "reset"
	}{
		{"missed events of a", first.lastID, []string{"1", "3"}},
		{"from the middle", h.boot + ".1", []string{"3"}},
		{"up to date", h.boot + ".3", nil},
		{"other boot", "000000000000.1", []string{"reset"}},
		{"from the future", h.boot + ".9", []string{"reset"}},
		{"garbage", "x", []string{"reset"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			st := read(t, srv, "a", tc.lastID)
			var got []string
			for _, ev := range st.events {
				if ev.typ == Reset {
					got = append(got, "reset")
					if ev.id != h.boot+".3" {
						t.Fatalf("reset id %s", ev.id)
					}
					continue
				}
				got = append(got, ev.data)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
			if st.lastID != h.boot+".3" {
				t.Fatalf("last id %s", st.lastID)
			}
		})
	}

	// Push seq 1 out of the buffer of 4: ID 0 is too old now.
	for i := 4; i <= 6; i++ {
		h.Publish(MessageCreated, i, []string{"a"})
	}
	if st := read(t, srv, "a", first.lastID); len(st.events) != 1 || st.events[0].typ != Reset {
		t.Fatalf("too old: %+v", st.events)
	}
	if st := read(t, srv, "a", h.boot+".2"); len(st.events) != 4 {
		t.Fatalf("oldest in buffer: %+v", st.events)
	}
}

func TestStreamEndsByItself(t *testing.T) {
	h := NewHub(Options{StreamDuration: 100 * time.Millisecond})
	srv := newServer(t, h)
	start := time.Now()
	st := read(t, srv, "a", "")
	if d := time.Since(start); d < 100*time.Millisecond || d > 3*time.Second {
		t.Fatalf("stream took %v", d)
	}
	if st.retry != "1000" {
		t.Fatalf("no retry: %+v", st)
	}
	if NewHub(Options{}).opts.StreamDuration != 25*time.Second {
		t.Fatal("default duration")
	}
}

func TestStreamLimits(t *testing.T) {
	h := NewHub(Options{StreamDuration: 2 * time.Second, PerSubject: 8, Total: 10})
	srv := newServer(t, h)
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() { defer wg.Done(); read(t, srv, "a", "") }()
	}
	waitStreams(t, h, 8)
	if st := read(t, srv, "a", ""); st.status != http.StatusServiceUnavailable {
		t.Fatalf("9th stream of a: %d", st.status)
	}
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); read(t, srv, "b", "") }()
	}
	waitStreams(t, h, 10)
	if st := read(t, srv, "c", ""); st.status != http.StatusServiceUnavailable {
		t.Fatalf("stream over the total: %d", st.status)
	}
	h.Close()
	wg.Wait()
	waitStreams(t, h, 0)
}

func TestSlowStreamGetsReset(t *testing.T) {
	h := NewHub(Options{StreamDuration: 5 * time.Second})
	st, _, _, _, ok := h.open("a", "")
	if !ok {
		t.Fatal("not opened")
	}
	for i := range queue + 1 {
		h.Publish(MessageCreated, i, []string{"a"})
	}
	select {
	case <-st.done:
	default:
		t.Fatal("overflowing stream not ended")
	}
	if !st.reset {
		t.Fatal("no reset")
	}
	// The queue is freed at once, not when a reader comes.
	if n := len(st.ch); n != 0 {
		t.Fatalf("%d events still queued", n)
	}
}

func TestDisconnect(t *testing.T) {
	h := NewHub(Options{StreamDuration: 5 * time.Second})
	srv := newServer(t, h)
	done := make(chan sseStream)
	go func() { done <- read(t, srv, "a", "") }()
	waitStreams(t, h, 1)
	h.Disconnect("a")
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream not ended")
	}
}

// replay reads the stream of subject from lastID and returns the event
// types and all data, joined.
func replay(t *testing.T, srv *httptest.Server, subject, lastID string) (types, data string) {
	t.Helper()
	st := read(t, srv, subject, lastID)
	var ty, da []string
	for _, ev := range st.events {
		ty = append(ty, ev.typ)
		da = append(da, ev.data)
	}
	return strings.Join(ty, ","), strings.Join(da, "\n")
}

func TestForget(t *testing.T) {
	h := NewHub(Options{StreamDuration: 50 * time.Millisecond})
	srv := newServer(t, h)
	h.Publish(MessageCreated, map[string]string{"body": "SECRET-BODY", "author": "alice-subject"}, []string{"a", "b"})
	h.Publish(MessageCreated, map[string]string{"body": "other"}, []string{"b"})
	h.Forget()
	if h.BufferedBytes() != 0 {
		t.Fatalf("%d bytes kept after Forget", h.BufferedBytes())
	}
	h.Publish(MessageDeleted, map[string]string{"body": ""}, []string{"b"})

	tests := []struct {
		name, lastID, want string
	}{
		{"before the forgotten events", h.boot + ".0", Reset},
		{"between them", h.boot + ".1", Reset},
		{"at Forget", h.boot + ".2", MessageDeleted},
		{"up to date", h.boot + ".3", ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			types, data := replay(t, srv, "b", tc.lastID)
			if types != tc.want {
				t.Fatalf("got %q, want %q", types, tc.want)
			}
			for _, gone := range []string{"SECRET-BODY", "alice-subject", "other"} {
				if strings.Contains(data, gone) {
					t.Fatalf("replay holds %q: %s", gone, data)
				}
			}
		})
	}
}

// TestBufferBytes publishes events of a group with 1000 members, the
// largest the API allows: the buffer stays within its bytes, and so does
// the heap.
func TestBufferBytes(t *testing.T) {
	const members, limit = 1000, 2 << 20
	h := NewHub(Options{BufferBytes: limit, StreamDuration: 50 * time.Millisecond})
	srv := newServer(t, h)

	var before runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range 1024 {
		to := make([]string, members)
		for j := range to {
			to[j] = fmt.Sprintf("pairwise-subject-%04d-%06d-padding-to-a-realistic-length", j, i)
		}
		h.Publish(ConversationUpdated, map[string]any{"id": i, "members": to}, to)
		if b := h.BufferedBytes(); b > limit {
			t.Fatalf("event %d: buffer %d bytes > %d", i, b, limit)
		}
	}
	var after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&after)
	// Unbounded, the 1024 events would hold about 200 MiB.
	if grown := int64(after.HeapAlloc) - int64(before.HeapAlloc); grown > 3*limit {
		t.Fatalf("heap grew by %d bytes, limit %d", grown, limit)
	}

	h.mu.Lock()
	kept, oldest := len(h.buf), h.buf[0].seq
	h.mu.Unlock()
	if kept < 2 || kept >= 1024 {
		t.Fatalf("%d events kept", kept)
	}
	// Older than the buffer: reset; from the oldest kept on: the rest.
	if types, _ := replay(t, srv, "pairwise-subject-0000-000000-padding-to-a-realistic-length", fmt.Sprintf("%s.%d", h.boot, oldest-2)); types != Reset {
		t.Fatalf("too old: %q", types)
	}
	sub := fmt.Sprintf("pairwise-subject-0001-%06d-padding-to-a-realistic-length", oldest-1)
	if types, _ := replay(t, srv, sub, fmt.Sprintf("%s.%d", h.boot, oldest-1)); types != ConversationUpdated {
		t.Fatalf("oldest kept: %q", types)
	}
}

// clock is a time the test moves by hand.
type clock struct {
	mu  sync.Mutex
	now time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.now
}

func (c *clock) set(t time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.now = t
}

// TestPresence: present with an open stream and up to 30 s after the last
// one ended; Disconnect and Close forget at once.
func TestPresence(t *testing.T) {
	t0 := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	c := &clock{now: t0}
	h := NewHub(Options{StreamDuration: 100 * time.Millisecond, Now: c.Now})
	t.Cleanup(h.Close)
	srv := newServer(t, h)
	if h.Present("a") {
		t.Fatal("present without stream")
	}
	c.set(t0.Add(time.Hour)) // when the stream ends
	done := make(chan sseStream)
	go func() { done <- read(t, srv, "a", "") }()
	waitStreams(t, h, 1)
	if !h.Present("a") || h.Present("b") {
		t.Fatal("a with stream not present, or b present")
	}
	<-done
	waitStreams(t, h, 0)
	for _, tc := range []struct {
		after time.Duration
		want  bool
	}{{0, true}, {30 * time.Second, true}, {30*time.Second + time.Millisecond, false}, {31 * time.Second, false}} {
		c.set(t0.Add(time.Hour + tc.after))
		if got := h.Present("a"); got != tc.want {
			t.Fatalf("%v after the end: present %v, want %v", tc.after, got, tc.want)
		}
	}

	// A new stream counts again; Disconnect forgets at once.
	go func() { done <- read(t, srv, "a", "") }()
	waitStreams(t, h, 1)
	h.Disconnect("a")
	<-done
	if h.Present("a") || h.remembered() != 0 {
		t.Fatalf("present after Disconnect, %d remembered", h.remembered())
	}
}

// TestPresenceSwept: the end of a stream is kept no longer than 30 s.
func TestPresenceSwept(t *testing.T) {
	h := NewHub(Options{StreamDuration: 50 * time.Millisecond, Presence: 100 * time.Millisecond})
	t.Cleanup(h.Close)
	srv := newServer(t, h)
	read(t, srv, "a", "")
	waitStreams(t, h, 0)
	if !h.Present("a") || h.remembered() != 1 {
		t.Fatal("end of the stream not kept")
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.remembered() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("end of the stream not swept")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if h.Present("a") {
		t.Fatal("present after the sweep")
	}
}
