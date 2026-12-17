package ingress

import (
	"context"
	"mime"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Reasons why the proxy ends a request early; only these go to the log.
const (
	reasonIdle        = "idle"
	reasonMaxDuration = "max_duration"
	reasonStreamLimit = "stream_limit"
	reasonActiveLimit = "active_limit"
	reasonRetired     = "retired"
	reasonShutdown    = "shutdown"
)

// errorPageGrace is how long an error page may take to reach the browser
// after a time limit ended the request; the page is small.
const errorPageGrace = 5 * time.Second

// limits are the time limits of one phase of a request: idle is the
// longest pause without a byte in either direction, max the longest
// duration since the request came in.
type limits struct{ idle, max time.Duration }

// watch ends a request to a module after a pause without progress or at
// its hard limit, and moves the deadlines of the connection to the
// browser along with the progress (like nginx client_body_timeout,
// send_timeout and proxy_read_timeout). The deadlines of the server
// alone would end every request after its ReadTimeout and WriteTimeout.
type watch struct {
	rc     *http.ResponseController
	cancel context.CancelFunc
	start  time.Time

	mu    sync.Mutex
	timer *time.Timer
	lim   limits
	last  time.Time
	// reading is set while a read of the request body waits for the
	// browser; stall keeps it from the moment the watch fired.
	reading bool
	stall   bool
	stream  bool
	reason  string
	stopped bool
}

func newWatch(rc *http.ResponseController, cancel context.CancelFunc, lim limits) *watch {
	now := time.Now()
	w := &watch{rc: rc, cancel: cancel, start: now, last: now, lim: lim}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.timer = time.AfterFunc(lim.idle, w.check)
	w.setDeadlines()
	return w
}

// end returns when the request ends by the current limits, if nothing
// flows any more. The caller holds w.mu.
func (w *watch) end() time.Time {
	idle, hard := w.last.Add(w.lim.idle), w.start.Add(w.lim.max)
	if hard.Before(idle) {
		return hard
	}
	return idle
}

// setDeadlines gives the connection a little more time than the watch,
// so the watch decides and can tell why. Writers that are no connection
// (tests) do not support deadlines; that is fine. The caller holds w.mu.
func (w *watch) setDeadlines() {
	d := w.end().Add(w.lim.idle / 20)
	_ = w.rc.SetReadDeadline(d)
	_ = w.rc.SetWriteDeadline(d)
}

// touch records progress: bytes from the browser or from the module.
func (w *watch) touch() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || w.reason != "" {
		return
	}
	w.last = time.Now()
	w.setDeadlines()
}

// setReading marks that a read of the request body waits for the browser.
func (w *watch) setReading(on bool) {
	w.mu.Lock()
	w.reading = on
	w.mu.Unlock()
}

// toStream switches to the limits of an event stream; the response
// headers count as progress.
func (w *watch) toStream(lim limits) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || w.reason != "" {
		return
	}
	w.lim, w.stream, w.last = lim, true, time.Now()
	w.timer.Reset(time.Until(w.end()))
	w.setDeadlines()
}

func (w *watch) isStream() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.stream
}

func (w *watch) check() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || w.reason != "" {
		return
	}
	now := time.Now()
	if end := w.end(); now.Before(end) {
		w.timer.Reset(end.Sub(now))
		return
	}
	reason := reasonIdle
	if !now.Before(w.start.Add(w.lim.max)) {
		reason = reasonMaxDuration
	}
	w.fire(reason)
}

// stop ends the request for reason (Retire, Close) unless it has ended.
func (w *watch) stop(reason string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.stopped || w.reason != "" {
		return
	}
	w.fire(reason)
}

// fire cancels the request to the module. A read waiting for the browser
// is cut off at once. The caller holds w.mu.
func (w *watch) fire(reason string) {
	w.reason, w.stall = reason, w.reading
	w.timer.Stop()
	w.cancel()
	if w.reading {
		_ = w.rc.SetReadDeadline(time.Now())
	}
}

// grace gives the error page some time after the watch fired.
func (w *watch) grace() {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.stopped {
		_ = w.rc.SetWriteDeadline(time.Now().Add(errorPageGrace))
	}
}

// result reports why the watch fired ("" if not) and whether the browser
// held back the request body at that moment.
func (w *watch) result() (reason string, stall bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.reason, w.stall
}

// done ends the watch; it must be called before the handler returns, as
// the ResponseController must not be used afterwards.
func (w *watch) done() {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.stopped = true
	w.timer.Stop()
}

// progressWriter counts every write to the browser as progress. Flush
// and Unwrap keep the ResponseController working, so the reverse proxy
// still flushes event streams at once.
type progressWriter struct {
	http.ResponseWriter
	w *watch
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if len(b) > 0 {
		p.w.touch()
	}
	return p.ResponseWriter.Write(b)
}

// WriteHeader drops informational answers of the module (1xx but 101,
// above all 103 Early Hints): the reverse proxy would pass their headers
// on as they are, outside modifyResponse, so a Link preload in them would
// load past the ceiling CSP. 100 Continue comes from the server itself.
func (p *progressWriter) WriteHeader(code int) {
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		clear(p.ResponseWriter.Header())
		return
	}
	p.ResponseWriter.WriteHeader(code)
}

func (p *progressWriter) FlushError() error { return p.w.rc.Flush() }

func (p *progressWriter) Flush() { _ = p.FlushError() }

func (p *progressWriter) Unwrap() http.ResponseWriter { return p.ResponseWriter }

// slots limits how many requests of one kind run at once, per module and
// in all; it counts in memory only.
type slots struct {
	max, perModule int64
	open           atomic.Int64
}

// take takes a place, counted in mine for the module, if there is one.
func (s *slots) take(mine *atomic.Int64) bool {
	if mine.Add(1) > s.perModule {
		mine.Add(-1)
		return false
	}
	if s.open.Add(1) > s.max {
		s.open.Add(-1)
		mine.Add(-1)
		return false
	}
	return true
}

func (s *slots) give(mine *atomic.Int64) {
	mine.Add(-1)
	s.open.Add(-1)
}

// streamCount counts the open event streams of all modules; Close sets
// closed, so no new stream starts while the server shuts down.
type streamCount struct {
	slots
	closed atomic.Bool
}

func isEventStream(contentType string) bool {
	mt, _, err := mime.ParseMediaType(contentType)
	return err == nil && mt == "text/event-stream"
}

// openStream takes a place for an event stream of m, if there is one.
func (m *module) openStream() bool {
	return !m.streamCount.closed.Load() && m.streamCount.take(&m.streams)
}

func (m *module) closeStream() { m.streamCount.give(&m.streams) }

// track registers a running request; false means the module is retired.
func (m *module) track(w *watch) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.retired {
		return false
	}
	if m.active == nil {
		m.active = make(map[*watch]struct{})
	}
	m.active[w] = struct{}{}
	return true
}

func (m *module) untrack(w *watch) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.active, w)
}

// retire ends all running requests of m and refuses new ones.
func (m *module) retire() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.retired = true
	for w := range m.active {
		w.stop(reasonRetired)
	}
}

// endStreams ends the running event streams of m.
func (m *module) endStreams() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for w := range m.active {
		if w.isStream() {
			w.stop(reasonShutdown)
		}
	}
}
