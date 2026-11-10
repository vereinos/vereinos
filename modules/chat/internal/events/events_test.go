package events

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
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
	retry      string
	lastID     string // last id: line seen, also without data
	events     []sseEvent
	comments   int // lines starting with ":"
	status     int
	retryAfter string
	took       time.Duration // from the request to the end of the stream
}

// read reads the stream at url as subject until it ends.
func read(t *testing.T, srv *httptest.Server, subject, lastID string) sseStream {
	t.Helper()
	req, _ := http.NewRequest("GET", srv.URL+"/?s="+subject, nil)
	if lastID != "" {
		req.Header.Set("Last-Event-ID", lastID)
	}
	start := time.Now()
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Error(err) // may run in a goroutine
		return sseStream{}
	}
	defer resp.Body.Close()
	out := sseStream{status: resp.StatusCode, retryAfter: resp.Header.Get("Retry-After")}
	if resp.StatusCode != 200 {
		return out
	}
	parse(resp.Body, &out)
	out.took = time.Since(start)
	return out
}

// parse reads an event stream after the rules of the SSE standard: a line
// starting with ":" is a comment, "field: value" or "field:value" sets a
// field, a blank line dispatches the event if it has data. The event ID
// stays from one event to the next, as in the browser.
func parse(r io.Reader, out *sseStream) {
	sc := bufio.NewScanner(r)
	var typ string
	var data []string
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, ":") {
			out.comments++
			continue
		}
		if line == "" {
			if len(data) > 0 {
				out.events = append(out.events, sseEvent{id: out.lastID, typ: typ, data: strings.Join(data, "\n")})
			}
			typ, data = "", nil
			continue
		}
		k, v, _ := strings.Cut(line, ":")
		v = strings.TrimPrefix(v, " ")
		switch k {
		case "retry":
			out.retry = v
		case "id":
			out.lastID = v
		case "event":
			typ = v
		case "data":
			data = append(data, v)
		}
	}
}

func newServer(t *testing.T, h *Hub) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.Serve(w, r, r.URL.Query().Get("s"), nil)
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

func TestDefaults(t *testing.T) {
	o := NewHub(Options{}).opts
	if o.StreamDuration != 20*time.Minute || o.Heartbeat != 20*time.Second || o.WriteTimeout != 30*time.Second ||
		o.PerSubject != 8 || o.Total != 256 || o.Retry != time.Second || o.Buffer != 1024 || o.BufferBytes != 8<<20 ||
		o.Presence != time.Minute {
		t.Fatalf("defaults %+v", o)
	}
}

// TestQuietStreamBeatsAndEnds: a stream without events writes a comment
// every heartbeat and ends after 90 to 100 % of its duration.
func TestQuietStreamBeatsAndEnds(t *testing.T) {
	h := NewHub(Options{StreamDuration: time.Second, Heartbeat: 100 * time.Millisecond})
	srv := newServer(t, h)
	st := read(t, srv, "a", "")
	if st.took < 900*time.Millisecond || st.took > time.Second+500*time.Millisecond {
		t.Fatalf("stream took %v", st.took)
	}
	if st.comments < 5 {
		t.Fatalf("%d comment lines", st.comments)
	}
	if st.retry != "1000" || len(st.events) != 0 || st.lastID != h.boot+".0" {
		t.Fatalf("stream %+v", st)
	}
}

// TestHeartbeatsBetweenEvents: events come at once, not at the next
// heartbeat, and the comment lines change neither IDs nor events.
func TestHeartbeatsBetweenEvents(t *testing.T) {
	t.Run("at once", func(t *testing.T) {
		h := NewHub(Options{StreamDuration: time.Minute, Heartbeat: time.Minute})
		t.Cleanup(h.Close)
		srv := newServer(t, h)
		resp, err := srv.Client().Get(srv.URL + "/?s=a")
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		waitStreams(t, h, 1)
		start := time.Now()
		h.Publish(MessageCreated, 1, []string{"a"})
		br := bufio.NewReader(resp.Body)
		for {
			line, err := br.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if line == "data: 1\n" {
				break
			}
		}
		if d := time.Since(start); d > 5*time.Second {
			t.Fatalf("event took %v", d)
		}
	})
	t.Run("comments change nothing", func(t *testing.T) {
		h := NewHub(Options{StreamDuration: time.Second, Heartbeat: 20 * time.Millisecond})
		srv := newServer(t, h)
		done := make(chan sseStream)
		go func() { done <- read(t, srv, "a", "") }()
		waitStreams(t, h, 1)
		var want []string
		for i := range 5 {
			time.Sleep(60 * time.Millisecond)
			h.Publish(MessageCreated, i, []string{"a"})
			h.Publish(MessageCreated, -i, []string{"b"})
			want = append(want, fmt.Sprintf("%s.%d %s %d", h.boot, 2*i+1, MessageCreated, i))
		}
		st := <-done
		var got []string
		for _, ev := range st.events {
			got = append(got, ev.id+" "+ev.typ+" "+ev.data)
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("got %v, want %v", got, want)
		}
		if st.comments < 5 || st.lastID != h.boot+".9" {
			t.Fatalf("%d comments, last id %s", st.comments, st.lastID)
		}
	})
}

// TestAlive: when alive reports false at a heartbeat, the stream ends
// without a further event; nil is not asked.
func TestAlive(t *testing.T) {
	h := NewHub(Options{StreamDuration: time.Minute, Heartbeat: 50 * time.Millisecond})
	t.Cleanup(h.Close)
	var mu sync.Mutex
	asked := 0
	alive := func() bool {
		mu.Lock()
		defer mu.Unlock()
		asked++
		return asked == 1
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.Serve(w, r, "a", alive)
	}))
	t.Cleanup(srv.Close)
	st := read(t, srv, "a", "")
	if st.took > 5*time.Second {
		t.Fatalf("stream took %v", st.took)
	}
	mu.Lock()
	n := asked
	mu.Unlock()
	if n != 2 || st.comments != 1 || len(st.events) != 0 {
		t.Fatalf("asked %d times, %d comments, events %+v", n, st.comments, st.events)
	}
	waitStreams(t, h, 0)
}

// TestDuration: every stream draws its own duration from 90 to 100 %.
func TestDuration(t *testing.T) {
	const d = 20 * time.Minute
	h := NewHub(Options{StreamDuration: d, PerSubject: 100, Total: 100})
	t.Cleanup(h.Close)
	seen := map[time.Duration]bool{}
	for range 100 {
		st, _, _, _, ok := h.open("a", "")
		if !ok {
			t.Fatal("not opened")
		}
		if st.duration < d*9/10 || st.duration > d {
			t.Fatalf("duration %v", st.duration)
		}
		seen[st.duration] = true
	}
	if len(seen) < 2 {
		t.Fatal("all streams last the same")
	}
}

// pipeWriter is a ResponseWriter on one end of a net.Pipe: a write blocks
// until the other end reads or the deadline passes.
type pipeWriter struct {
	net.Conn
	header http.Header
}

func (p *pipeWriter) Header() http.Header { return p.header }
func (p *pipeWriter) WriteHeader(int)     {}
func (p *pipeWriter) FlushError() error   { return nil }

// TestWriteTimeout: a client that stops reading holds its stream no
// longer than WriteTimeout after the next heartbeat.
func TestWriteTimeout(t *testing.T) {
	const timeout, beat = 200 * time.Millisecond, 100 * time.Millisecond
	h := NewHub(Options{StreamDuration: time.Minute, Heartbeat: beat, WriteTimeout: timeout})
	t.Cleanup(h.Close)
	server, client := net.Pipe()
	t.Cleanup(func() { _ = server.Close(); _ = client.Close() })
	w := &pipeWriter{Conn: server, header: http.Header{}}
	r := httptest.NewRequest("GET", "/", nil)
	served := make(chan struct{})
	go func() { defer close(served); h.Serve(w, r, "a", nil) }()
	// Read the start of the stream, then nothing more.
	if _, err := client.Read(make([]byte, 512)); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	select {
	case <-served:
	case <-time.After(5 * time.Second):
		t.Fatal("stream not ended")
	}
	if d := time.Since(start); d > timeout+beat+500*time.Millisecond {
		t.Fatalf("stream ended after %v", d)
	}
	if n := h.Streams(); n != 0 {
		t.Fatalf("%d streams", n)
	}
}

// TestDefaultLimits: the 9th stream of a subject and the 257th in all get
// 503 with Retry-After; when a stream ends there is room at once.
func TestDefaultLimits(t *testing.T) {
	h := NewHub(Options{})
	t.Cleanup(h.Close)
	srv := newServer(t, h)
	var held []*stream
	for i := range 32 {
		for range 8 {
			st, _, _, _, ok := h.open(fmt.Sprintf("s%d", i), "")
			if !ok {
				t.Fatalf("stream %d not opened", len(held)+1)
			}
			held = append(held, st)
		}
	}
	for _, sub := range []string{"s0", "new"} {
		if st := read(t, srv, sub, ""); st.status != http.StatusServiceUnavailable || st.retryAfter != "5" {
			t.Fatalf("%s: %d, Retry-After %q", sub, st.status, st.retryAfter)
		}
	}
	h.close(held[0])
	ctx, cancel := context.WithCancel(context.Background())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL+"/?s=s0", nil)
	resp, err := srv.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("after an end: %d", resp.StatusCode)
	}
	cancel()
	resp.Body.Close()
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

// TestDisconnectAndClose: erasure and shutdown end a long stream at once.
func TestDisconnectAndClose(t *testing.T) {
	for _, tc := range []struct {
		name string
		end  func(h *Hub)
	}{
		{"disconnect", func(h *Hub) { h.Disconnect("a") }},
		{"close", func(h *Hub) { h.Close() }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := NewHub(Options{})
			t.Cleanup(h.Close)
			srv := newServer(t, h)
			done := make(chan sseStream)
			go func() { done <- read(t, srv, "a", "") }()
			waitStreams(t, h, 1)
			tc.end(h)
			select {
			case st := <-done:
				if len(st.events) != 0 {
					t.Fatalf("events %+v", st.events)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("stream not ended")
			}
		})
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

// TestPresence: only a fresh sign of life counts, an open stream alone
// not; opening a stream is one. Disconnect forgets at once.
func TestPresence(t *testing.T) {
	t0 := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	c := &clock{now: t0}
	h := NewHub(Options{StreamDuration: time.Hour, Heartbeat: 5 * time.Millisecond, Now: c.Now})
	t.Cleanup(h.Close)
	srv := newServer(t, h)
	if h.Present("a") {
		t.Fatal("present without sign of life")
	}
	done := make(chan sseStream)
	go func() { done <- read(t, srv, "a", "") }()
	waitStreams(t, h, 1)
	if !h.Present("a") || h.Present("b") {
		t.Fatal("a with new stream not present, or b present")
	}
	time.Sleep(20 * time.Millisecond) // heartbeats are no sign of life
	for _, tc := range []struct {
		after time.Duration
		want  bool
	}{{0, true}, {60 * time.Second, true}, {60*time.Second + time.Millisecond, false}, {61 * time.Second, false}} {
		c.set(t0.Add(tc.after))
		if got := h.Present("a"); got != tc.want {
			t.Fatalf("%v after opening, stream still open: present %v, want %v", tc.after, got, tc.want)
		}
	}
	if h.Streams() != 1 {
		t.Fatal("stream ended")
	}

	// Seen makes present again; Disconnect forgets at once.
	h.Seen("a")
	if !h.Present("a") || h.remembered() != 1 {
		t.Fatal("not present after Seen")
	}
	c.set(t0.Add(121 * time.Second))
	if !h.Present("a") {
		t.Fatal("not present 60 s after Seen")
	}
	h.Disconnect("a")
	<-done
	if h.Present("a") || h.remembered() != 0 {
		t.Fatalf("present after Disconnect, %d remembered", h.remembered())
	}

	h.Seen("b")
	h.Close()
	if h.Present("b") || h.remembered() != 0 {
		t.Fatal("present after Close")
	}
	h.Seen("b")
	if h.remembered() != 0 {
		t.Fatal("Seen after Close kept")
	}
}

// TestSeenAfterDisconnect: a sign of life noted just after Disconnect,
// from a request that checked the session before, does not make the
// subject present again; one after Presence does.
func TestSeenAfterDisconnect(t *testing.T) {
	t0 := time.Date(2026, 10, 26, 12, 0, 0, 0, time.UTC)
	c := &clock{now: t0}
	h := NewHub(Options{Now: c.Now})
	t.Cleanup(h.Close)
	h.Seen("a")
	h.Disconnect("a")
	for _, after := range []time.Duration{0, 30 * time.Second, 60 * time.Second} {
		c.set(t0.Add(after))
		h.Seen("a")
		if h.Present("a") || h.remembered() != 0 {
			t.Fatalf("present %v after Disconnect", after)
		}
	}
	h.Seen("b")
	if !h.Present("b") {
		t.Fatal("Disconnect of a blocks b")
	}
	c.set(t0.Add(60*time.Second + time.Millisecond))
	h.Seen("a")
	if !h.Present("a") {
		t.Fatal("not present after Presence has passed")
	}
	h.Close()
	h.Disconnect("c")
	if h.disconnected() != 0 {
		t.Fatal("Disconnect after Close kept")
	}
}

// TestPresenceSwept: a sign of life and a disconnect are kept no longer
// than Presence.
func TestPresenceSwept(t *testing.T) {
	h := NewHub(Options{Presence: 100 * time.Millisecond})
	t.Cleanup(h.Close)
	h.Seen("a")
	h.Disconnect("c")
	time.Sleep(50 * time.Millisecond)
	h.Seen("b")
	if !h.Present("a") || h.remembered() != 2 || h.disconnected() != 1 {
		t.Fatal("signs of life not kept")
	}
	deadline := time.Now().Add(5 * time.Second)
	for h.remembered() != 0 || h.disconnected() != 0 {
		if time.Now().After(deadline) {
			t.Fatal("signs of life not swept")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if h.Present("a") || h.Present("b") {
		t.Fatal("present after the sweep")
	}
}
