package ingress

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/clientaddr"
	"github.com/vereinos/vereinos/core/internal/server"
)

// liveCore serves the proxy on a real http.Server with short ReadTimeout
// and WriteTimeout, the old total limit, so the tests see whether the
// deadlines move along with the progress. Close of the proxy runs on
// Shutdown, as in vos-core.
func liveCore(t *testing.T, p *Proxy, serverTimeout time.Duration) (*http.Server, string) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{
		Handler:           clientaddr.New(nil).Middleware(p.Wrap(server.NewHandler("test"))),
		ReadHeaderTimeout: time.Second,
		ReadTimeout:       serverTimeout,
		WriteTimeout:      serverTimeout,
	}
	srv.RegisterOnShutdown(p.Close)
	go srv.Serve(l)
	t.Cleanup(func() { srv.Close() })
	return srv, "http://" + l.Addr().String()
}

func newProxy(t *testing.T, mods []Module, opts Options) *Proxy {
	t.Helper()
	if opts.PublicURL == "" {
		opts.PublicURL = testPublicURL
	}
	if opts.Logger == nil {
		opts.Logger = quiet
	}
	p, err := New(mods, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

// to is a request through the core at base to the module host of label.
func to(t *testing.T, ctx context.Context, method, base, label, path string, body io.Reader) *http.Request {
	t.Helper()
	req, err := http.NewRequestWithContext(ctx, method, base+path, body)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = label + ".localhost:8300"
	return req
}

func failures(m *module) int {
	m.br.mu.Lock()
	defer m.br.mu.Unlock()
	return m.br.failures
}

const threeMiB = 3 << 20

// AK 1: a slow download with steady progress outlasts the old total limit
// and the timeouts of the server.
func TestSlowDownload(t *testing.T) {
	chunk := bytes.Repeat([]byte("x"), threeMiB/15)
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		rc := http.NewResponseController(w)
		for range 15 {
			if _, err := w.Write(chunk); err != nil {
				return
			}
			_ = rc.Flush()
			time.Sleep(200 * time.Millisecond)
		}
	})
	p := newProxy(t, imkerei(up), Options{IdleTimeout: 500 * time.Millisecond})
	_, base := liveCore(t, p, time.Second)
	start := time.Now()
	resp, err := http.DefaultClient.Do(to(t, context.Background(), "GET", base, testLabel, "/file", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	n, err := io.Copy(io.Discard, resp.Body)
	if err != nil || resp.StatusCode != http.StatusOK || n != int64(len(chunk)*15) {
		t.Fatalf("status %d, %d bytes, %v", resp.StatusCode, n, err)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("took only %v; the test must outlast the server timeouts", took)
	}
	if f := failures(p.routes().module(testLabel)); f != 0 {
		t.Fatalf("breaker counted %d failures", f)
	}
}

// slowReader hands out its data in parts with a pause before each.
type slowReader struct {
	parts [][]byte
	pause time.Duration
}

func (s *slowReader) Read(b []byte) (int, error) {
	if len(s.parts) == 0 {
		return 0, io.EOF
	}
	time.Sleep(s.pause)
	n := copy(b, s.parts[0])
	if n == len(s.parts[0]) {
		s.parts = s.parts[1:]
	} else {
		s.parts[0] = s.parts[0][n:]
	}
	return n, nil
}

// AK 2: a slow upload with steady progress reaches the module in full.
func TestSlowUpload(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		n, err := io.Copy(io.Discard, r.Body)
		if err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		io.WriteString(w, strconv.FormatInt(n, 10))
	})
	p := newProxy(t, imkerei(up), Options{IdleTimeout: 500 * time.Millisecond})
	_, base := liveCore(t, p, time.Second)
	body := &slowReader{pause: 200 * time.Millisecond}
	for range 15 {
		body.parts = append(body.parts, make([]byte, threeMiB/15))
	}
	start := time.Now()
	resp, err := http.DefaultClient.Do(to(t, context.Background(), "POST", base, testLabel, "/upload", body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	got, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusOK || string(got) != strconv.Itoa(threeMiB/15*15) {
		t.Fatalf("status %d, module got %q bytes", resp.StatusCode, got)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("took only %v", took)
	}
}

// AK 3: a client that stops sending the body loses its connection after
// IdleTimeout; the module sees the abort, the breaker counts nothing and
// the log holds no request data.
func TestSlowloris(t *testing.T) {
	aborted := make(chan error, 1)
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		_, err := io.Copy(io.Discard, r.Body)
		aborted <- err
	})
	var logs bytes.Buffer
	var logMu sync.Mutex
	logger := slog.New(slog.NewTextHandler(&lockedWriter{w: &logs, mu: &logMu}, nil))
	const idle = time.Second
	p := newProxy(t, imkerei(up), Options{IdleTimeout: idle, Logger: logger})
	// Server timeouts far above the idle limit: the idle limit must act.
	_, base := liveCore(t, p, 10*time.Second)
	for i := range 2 {
		conn, err := net.Dial("tcp", strings.TrimPrefix(base, "http://"))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_, err = io.WriteString(conn, "POST /up?secret=1 HTTP/1.1\r\nHost: "+testLabel+".localhost:8300\r\nContent-Length: 1000\r\n\r\n0123456789")
		if err != nil {
			t.Fatal(err)
		}
		sent := time.Now()
		_ = conn.SetReadDeadline(sent.Add(5 * time.Second))
		got, err := io.ReadAll(conn)
		took := time.Since(sent)
		if err != nil {
			t.Fatalf("round %d: connection not closed: %v", i, err)
		}
		if took > idle+idle/10 || took < idle*9/10 {
			t.Fatalf("round %d: closed after %v, want about %v", i, took, idle)
		}
		if !strings.HasPrefix(string(got), "HTTP/1.1 408") {
			t.Fatalf("round %d: answer %q", i, got)
		}
		select {
		case err := <-aborted:
			if err == nil {
				t.Fatalf("round %d: the module read the body to the end", i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("round %d: the module did not see the abort", i)
		}
	}
	if f := failures(p.routes().module(testLabel)); f != 0 || p.Disturbed("imkerei") {
		t.Fatalf("breaker counted %d failures", f)
	}
	logMu.Lock()
	defer logMu.Unlock()
	out := logs.String()
	if !strings.Contains(out, "reason=idle") || !strings.Contains(out, "module=imkerei") || !strings.Contains(out, "status=408") {
		t.Errorf("log lacks module, reason or status:\n%s", out)
	}
	if strings.Contains(out, "secret") || strings.Contains(out, "/up") || strings.Contains(out, "127.0.0.1") {
		t.Errorf("log holds request data:\n%s", out)
	}
}

// trickle answers with one byte every 50 ms, endlessly; with silent it
// sends one and then nothing.
func trickle(contentType string, silent bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", contentType)
		rc := http.NewResponseController(w)
		for {
			if _, err := io.WriteString(w, ":\n"); err != nil {
				return
			}
			_ = rc.Flush()
			wait := 50 * time.Millisecond
			if silent {
				wait = time.Minute
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(wait):
			}
		}
	}
}

// AK 4: every answer ends at its hard limit or after a pause; event
// streams have their own limits. Neither counts against the module.
func TestHardAndStreamLimits(t *testing.T) {
	opts := Options{
		IdleTimeout: 400 * time.Millisecond, MaxDuration: 800 * time.Millisecond,
		StreamIdleTimeout: 300 * time.Millisecond, StreamMaxDuration: 1600 * time.Millisecond,
	}
	for _, tc := range []struct {
		name       string
		h          http.HandlerFunc
		want, slop time.Duration
	}{
		{"max duration", trickle("application/octet-stream", false), 800 * time.Millisecond, 400 * time.Millisecond},
		{"idle", trickle("application/octet-stream", true), 400 * time.Millisecond, 300 * time.Millisecond},
		{"stream max duration", trickle("text/event-stream", false), 1600 * time.Millisecond, 400 * time.Millisecond},
		{"stream idle", trickle("text/event-stream; charset=utf-8", true), 300 * time.Millisecond, 300 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newProxy(t, imkerei(upstream(t, tc.h)), opts)
			_, base := liveCore(t, p, 5*time.Second)
			start := time.Now()
			resp, err := http.DefaultClient.Do(to(t, context.Background(), "GET", base, testLabel, "/", nil))
			if err != nil {
				t.Fatal(err)
			}
			defer resp.Body.Close()
			_, err = io.Copy(io.Discard, resp.Body)
			took := time.Since(start)
			if resp.StatusCode != http.StatusOK || err == nil {
				t.Fatalf("status %d, end of body %v; want 200 and a cut", resp.StatusCode, err)
			}
			if took < tc.want || took > tc.want+tc.slop {
				t.Fatalf("ended after %v, want %v", took, tc.want)
			}
			m := p.routes().module(testLabel)
			if f := failures(m); f != 0 {
				t.Fatalf("breaker counted %d failures", f)
			}
			waitFor(t, func() bool { return m.streams.Load() == 0 && p.streams.open.Load() == 0 })
		})
	}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 3 s")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// AK 5: an event stream with events closer than StreamIdleTimeout stays
// open longer than the server timeouts, and every event arrives at once.
func TestEventStreamUnbuffered(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		rc := http.NewResponseController(w)
		for range 12 {
			if _, err := io.WriteString(w, "data: "+strconv.FormatInt(time.Now().UnixNano(), 10)+"\n\n"); err != nil {
				return
			}
			_ = rc.Flush()
			time.Sleep(200 * time.Millisecond)
		}
	})
	p := newProxy(t, imkerei(up), Options{IdleTimeout: 300 * time.Millisecond, MaxDuration: time.Second, StreamIdleTimeout: 500 * time.Millisecond})
	_, base := liveCore(t, p, time.Second)
	start := time.Now()
	resp, err := http.DefaultClient.Do(to(t, context.Background(), "GET", base, testLabel, "/events", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	sc := bufio.NewScanner(resp.Body)
	events := 0
	for sc.Scan() {
		v, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		ns, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		if late := time.Since(time.Unix(0, ns)); late > 150*time.Millisecond {
			t.Fatalf("event %d arrived %v late", events, late)
		}
		events++
	}
	if err := sc.Err(); err != nil || events != 12 {
		t.Fatalf("%d events, %v", events, err)
	}
	if took := time.Since(start); took < 2*time.Second {
		t.Fatalf("stream ended after %v", took)
	}
}

// holdStream answers with an event stream until the request ends.
func holdStream(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/event-stream")
	w.WriteHeader(http.StatusOK)
	_ = http.NewResponseController(w).Flush()
	<-r.Context().Done()
}

// openStream opens an event stream through the core and returns the
// response; cancel ends it from the side of the browser.
func openStream(t *testing.T, base, label string) (*http.Response, context.CancelFunc) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	resp, err := http.DefaultClient.Do(to(t, ctx, "GET", base, label, "/events", nil))
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(func() { cancel(); resp.Body.Close() })
	return resp, cancel
}

// AK 6: open event streams are limited per module and in all; a refused
// stream gets 503 with Retry-After and does not count against the module.
func TestStreamLimits(t *testing.T) {
	mods := []Module{
		{ID: "aaa", Label: "aaa-aaaaaaaa", Upstream: upstream(t, holdStream), Path: "/"},
		{ID: "bbb", Label: "bbb-bbbbbbbb", Upstream: upstream(t, holdStream), Path: "/"},
	}
	for _, tc := range []struct {
		name               string
		perModule, total   int
		thirdTo, wantThird string
	}{
		{"per module", 2, 10, "aaa-aaaaaaaa", "bbb-bbbbbbbb"},
		{"in all", 5, 2, "bbb-bbbbbbbb", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := &logBuffer{}
			p := newProxy(t, mods, Options{MaxStreamsPerModule: tc.perModule, MaxStreams: tc.total, Logger: logs.logger()})
			_, base := liveCore(t, p, 5*time.Second)
			_, end := openStream(t, base, "aaa-aaaaaaaa")
			if resp, _ := openStream(t, base, "aaa-aaaaaaaa"); resp.StatusCode != http.StatusOK {
				t.Fatalf("second stream: %d", resp.StatusCode)
			}
			resp, _ := openStream(t, base, tc.thirdTo)
			if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "5" {
				t.Fatalf("third stream: %d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
			}
			wantRefusalLine(t, logs, reasonStreamLimit)
			if tc.wantThird != "" {
				if resp, _ := openStream(t, base, tc.wantThird); resp.StatusCode != http.StatusOK {
					t.Fatalf("stream of another module: %d", resp.StatusCode)
				}
			}
			// A stream that ends frees its place.
			end()
			a := p.routes().module("aaa-aaaaaaaa")
			waitFor(t, func() bool { return a.streams.Load() == 1 })
			if resp, _ := openStream(t, base, tc.thirdTo); resp.StatusCode != http.StatusOK {
				t.Fatalf("after the end of a stream: %d", resp.StatusCode)
			}
			for _, id := range []string{"aaa", "bbb"} {
				if p.Disturbed(id) {
					t.Fatalf("%s disturbed", id)
				}
			}
			if f := failures(a); f != 0 {
				t.Fatalf("breaker counted %d failures", f)
			}
		})
	}
}

// holdRequest answers at once and keeps the request running until the
// browser goes away; entered reports each request that arrived.
func holdRequest(entered chan<- struct{}) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusOK)
		_ = http.NewResponseController(w).Flush()
		entered <- struct{}{}
		<-r.Context().Done()
	}
}

// Running requests are limited per module and in all, like event streams
// (AK 6); a refused request gets 503 with Retry-After and a page, does not
// reach the module and does not count against it.
func TestActiveLimits(t *testing.T) {
	entered := make(chan struct{}, 16)
	mods := []Module{
		{ID: "aaa", Label: "aaa-aaaaaaaa", Upstream: upstream(t, holdRequest(entered)), Path: "/"},
		{ID: "bbb", Label: "bbb-bbbbbbbb", Upstream: upstream(t, holdRequest(entered)), Path: "/"},
	}
	open := func(t *testing.T, base, label string) (*http.Response, context.CancelFunc) {
		t.Helper()
		resp, end := openStream(t, base, label)
		if resp.StatusCode == http.StatusOK {
			<-entered
		}
		return resp, end
	}
	for _, tc := range []struct {
		name               string
		perModule, total   int
		thirdTo, wantThird string
	}{
		{"per module", 2, 10, "aaa-aaaaaaaa", "bbb-bbbbbbbb"},
		{"in all", 5, 2, "bbb-bbbbbbbb", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			logs := &logBuffer{}
			p := newProxy(t, mods, Options{MaxActivePerModule: tc.perModule, MaxActive: tc.total, Logger: logs.logger()})
			a := p.routes().module("aaa-aaaaaaaa")
			if a.tr.MaxConnsPerHost != tc.perModule {
				t.Fatalf("MaxConnsPerHost %d, want %d", a.tr.MaxConnsPerHost, tc.perModule)
			}
			_, base := liveCore(t, p, 5*time.Second)
			_, end := open(t, base, "aaa-aaaaaaaa")
			if resp, _ := open(t, base, "aaa-aaaaaaaa"); resp.StatusCode != http.StatusOK {
				t.Fatalf("second request: %d", resp.StatusCode)
			}
			resp, _ := open(t, base, tc.thirdTo)
			body, _ := io.ReadAll(resp.Body)
			if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "5" || !bytes.Contains(body, []byte(pageBusy.TitleDe)) {
				t.Fatalf("third request: %d, Retry-After %q", resp.StatusCode, resp.Header.Get("Retry-After"))
			}
			wantRefusalLine(t, logs, reasonActiveLimit)
			if tc.wantThird != "" {
				if resp, _ := open(t, base, tc.wantThird); resp.StatusCode != http.StatusOK {
					t.Fatalf("request to another module: %d", resp.StatusCode)
				}
			}
			// A request that ends frees its place.
			end()
			waitFor(t, func() bool { return a.requests.Load() == 1 })
			if resp, _ := open(t, base, tc.thirdTo); resp.StatusCode != http.StatusOK {
				t.Fatalf("after the end of a request: %d", resp.StatusCode)
			}
			for _, id := range []string{"aaa", "bbb"} {
				if p.Disturbed(id) {
					t.Fatalf("%s disturbed", id)
				}
			}
			if f := failures(a); f != 0 {
				t.Fatalf("breaker counted %d failures", f)
			}
		})
	}
}

// A stream that took its place just before Close, but switched to stream
// limits only after Close looked for streams, is refused all the same.
func TestCloseWhileStreamOpens(t *testing.T) {
	p := newProxy(t, imkerei(upstream(t, holdStream)), Options{})
	m := p.routes().module(testLabel)
	m.opened = p.Close
	_, base := liveCore(t, p, 5*time.Second)
	resp, _ := openStream(t, base, testLabel)
	if resp.StatusCode != http.StatusServiceUnavailable || resp.Header.Get("Retry-After") != "5" {
		t.Fatalf("stream opened during Close: %d", resp.StatusCode)
	}
	waitFor(t, func() bool { return m.streams.Load() == 0 && p.streams.open.Load() == 0 })
	if p.Disturbed("imkerei") || failures(m) != 0 {
		t.Fatal("refused stream counted as failure")
	}
}

// endsWithin reports whether the body of resp ends within d.
func endsWithin(resp *http.Response, d time.Duration) bool {
	done := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, resp.Body)
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}

// AK 8: Retire ends the streams of a module that is gone, Close all
// streams, and Shutdown does not wait for them.
func TestRetireCloseShutdown(t *testing.T) {
	gone := make(chan struct{}, 1)
	hold := func(w http.ResponseWriter, r *http.Request) {
		holdStream(w, r)
		select {
		case gone <- struct{}{}:
		default:
		}
	}
	mods := []Module{
		{ID: "aaa", Label: "aaa-aaaaaaaa", Upstream: upstream(t, hold), Path: "/"},
		{ID: "bbb", Label: "bbb-bbbbbbbb", Upstream: upstream(t, hold), Path: "/"},
	}

	t.Run("retire", func(t *testing.T) {
		p := newProxy(t, mods, Options{})
		var cur atomic.Pointer[Routes]
		cur.Store(p.routes())
		p.Use(cur.Load)
		_, base := liveCore(t, p, 5*time.Second)
		a, _ := openStream(t, base, "aaa-aaaaaaaa")
		b, _ := openStream(t, base, "bbb-bbbbbbbb")
		next, err := p.Build(mods[1:], cur.Load())
		if err != nil {
			t.Fatal(err)
		}
		prev := cur.Swap(next)
		prev.Retire(next)
		if !endsWithin(a, time.Second) {
			t.Fatal("stream of the removed module still open")
		}
		<-gone
		if endsWithin(b, 200*time.Millisecond) {
			t.Fatal("stream of the kept module ended")
		}
		if p.Disturbed("aaa") || p.Disturbed("bbb") {
			t.Fatal("retire counted as failure")
		}
	})

	t.Run("close", func(t *testing.T) {
		p := newProxy(t, mods, Options{})
		_, base := liveCore(t, p, 5*time.Second)
		a, _ := openStream(t, base, "aaa-aaaaaaaa")
		b, _ := openStream(t, base, "bbb-bbbbbbbb")
		p.Close()
		if !endsWithin(a, time.Second) || !endsWithin(b, time.Second) {
			t.Fatal("streams still open after Close")
		}
		if resp, _ := openStream(t, base, "aaa-aaaaaaaa"); resp.StatusCode != http.StatusServiceUnavailable {
			t.Fatalf("new stream after Close: %d", resp.StatusCode)
		}
	})

	t.Run("shutdown", func(t *testing.T) {
		p := newProxy(t, mods, Options{})
		srv, base := liveCore(t, p, 5*time.Second)
		a, _ := openStream(t, base, "aaa-aaaaaaaa")
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		start := time.Now()
		if err := srv.Shutdown(ctx); err != nil {
			t.Fatalf("Shutdown: %v", err)
		}
		if took := time.Since(start); took > 2*time.Second {
			t.Fatalf("Shutdown waited %v", took)
		}
		if !endsWithin(a, time.Second) {
			t.Fatal("stream open after Shutdown")
		}
	})
}

// A module that sends no headers still gets 504 after
// ResponseHeaderTimeout over a real server, as a failure (AK 7).
func TestHeaderTimeoutLive(t *testing.T) {
	up := upstream(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
	p := newProxy(t, imkerei(up), Options{ResponseHeaderTimeout: 200 * time.Millisecond, IdleTimeout: time.Second})
	_, base := liveCore(t, p, 5*time.Second)
	resp, err := http.DefaultClient.Do(to(t, context.Background(), "GET", base, testLabel, "/", nil))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusGatewayTimeout || failures(p.routes().module(testLabel)) != 1 {
		t.Fatalf("status %d, %d failures", resp.StatusCode, failures(p.routes().module(testLabel)))
	}
}

// The watch reports progress in either direction and fires by the limits.
func TestWatch(t *testing.T) {
	rc := http.NewResponseController(nil)
	ctx, cancel := context.WithCancel(context.Background())
	// Touches a fifth of the idle time apart: one may come late by four
	// fifths without the watch firing.
	w := newWatch(rc, cancel, limits{idle: 250 * time.Millisecond, max: time.Hour})
	for range 5 {
		time.Sleep(50 * time.Millisecond)
		w.touch()
	}
	if ctx.Err() != nil {
		t.Fatal("fired despite progress")
	}
	<-ctx.Done()
	if reason, stall := w.result(); reason != reasonIdle || stall {
		t.Fatalf("reason %q, stall %v", reason, stall)
	}
	w.done()
	w.stop(reasonRetired)
	if reason, _ := w.result(); reason != reasonIdle {
		t.Fatal("reason changed after the end")
	}
	if !errors.Is(ctx.Err(), context.Canceled) {
		t.Fatal(ctx.Err())
	}
}
