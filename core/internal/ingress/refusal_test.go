package ingress

import (
	"bytes"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// logBuffer collects log lines from several goroutines.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *logBuffer) logger() *slog.Logger {
	return slog.New(slog.NewTextHandler(&lockedWriter{w: &b.buf, mu: &b.mu}, nil))
}

// refusals returns the refusal lines logged so far.
func (b *logBuffer) refusals() []string {
	b.mu.Lock()
	defer b.mu.Unlock()
	var lines []string
	for line := range strings.Lines(b.buf.String()) {
		if strings.Contains(line, `msg="ingress: request to a module refused"`) {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// wantRefusalLine checks that the one refusal so far was logged at once.
func wantRefusalLine(t *testing.T, logs *logBuffer, reason string) {
	t.Helper()
	lines := logs.refusals()
	if len(lines) != 1 || !strings.Contains(lines[0], "level=WARN") || !strings.Contains(lines[0], "reason="+reason+" status=503 refused=1") {
		t.Fatalf("refusal lines %q, want one with reason=%s refused=1", lines, reason)
	}
}

func TestRefusalLogThrottles(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)}
	logs := &logBuffer{}
	p := newProxy(t, imkerei("http://imkerei:3000"), Options{Now: clock.Now, Logger: logs.logger()})
	m := p.routes().module(testLabel)
	if m == nil {
		t.Fatal("no module")
	}
	for range 1000 {
		m.refused(&m.activeRefusals, reasonActiveLimit)
	}
	want := []string{"module=imkerei reason=active_limit status=503 refused=1"}
	check := func(when string) {
		t.Helper()
		lines := logs.refusals()
		if len(lines) != len(want) {
			t.Fatalf("%s: %d lines %q, want %d", when, len(lines), lines, len(want))
		}
		for i, line := range lines {
			if !strings.HasSuffix(line, want[i]) {
				t.Fatalf("%s: line %d = %q, want it to end with %q", when, i+1, line, want[i])
			}
		}
	}
	check("1000 refusals at once")
	clock.Add(refusalInterval)
	m.refused(&m.activeRefusals, reasonActiveLimit)
	want = append(want, "module=imkerei reason=active_limit status=503 refused=1000")
	check("after the interval")
	if n := m.activeRefusals.count.Load(); n != 0 {
		t.Fatalf("%d refusals left after the line", n)
	}
}

// A line falls due exactly 10 s after the last one, not a nanosecond
// earlier.
func TestRefusalLogInterval(t *testing.T) {
	start := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	l := refusalLog{base: start}
	if n := l.note(start); n != 1 {
		t.Fatalf("first refusal: %d, want 1", n)
	}
	for i := range 999 {
		at := start.Add(time.Duration(i) * time.Millisecond)
		if i == 998 {
			at = start.Add(refusalInterval - time.Nanosecond)
		}
		if n := l.note(at); n != 0 {
			t.Fatalf("refusal %d within 10 s: %d", i+2, n)
		}
	}
	if n := l.note(start.Add(refusalInterval)); n != 1000 {
		t.Fatalf("after 10 s: %d, want 1000", n)
	}
}

// A clock that goes back by more than refusalClockBack gets a line at
// once instead of none for the time it went back; after that the interval
// holds again. A caller that read the clock a little before the last line
// gets none.
func TestRefusalLogClockBack(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)}
	logs := &logBuffer{}
	p := newProxy(t, imkerei("http://imkerei:3000"), Options{Now: clock.Now, Logger: logs.logger()})
	m := p.routes().module(testLabel)
	if m == nil {
		t.Fatal("no module")
	}
	for range 4 {
		m.refused(&m.activeRefusals, reasonActiveLimit)
	}
	clock.Add(-refusalClockBack)
	m.refused(&m.activeRefusals, reasonActiveLimit)
	clock.Add(refusalClockBack - time.Hour)
	m.refused(&m.activeRefusals, reasonActiveLimit)
	for _, d := range []time.Duration{0, 5 * time.Second, refusalInterval - time.Nanosecond} {
		clock.Add(d)
		m.refused(&m.activeRefusals, reasonActiveLimit)
		clock.Add(-d)
	}
	lines := logs.refusals()
	want := []string{"reason=active_limit status=503 refused=1", "reason=active_limit status=503 refused=5"}
	if len(lines) != len(want) {
		t.Fatalf("lines %q, want %d", lines, len(want))
	}
	for i, line := range lines {
		if !strings.HasSuffix(line, want[i]) {
			t.Fatalf("line %d = %q, want it to end with %q", i+1, line, want[i])
		}
	}
}

// With time.Now the throttle measures from base on the monotonic clock,
// not in Unix time.
func TestRefusalLogMonotonic(t *testing.T) {
	l := refusalLog{base: time.Now()}
	now := time.Now()
	if n := l.note(now); n != 1 {
		t.Fatalf("first refusal: %d, want 1", n)
	}
	if got, want := l.last.Load(), int64(now.Sub(l.base))+1; got != want {
		t.Fatalf("last %d, want %d (now.Sub(base)+1)", got, want)
	}
	if n := l.note(time.Now()); n != 0 {
		t.Fatalf("second refusal at once: %d, want 0", n)
	}
	// Moving base back by the interval stands for the interval passing.
	l.base = l.base.Add(-refusalInterval)
	if n := l.note(time.Now()); n != 2 {
		t.Fatalf("after the interval: %d, want 2", n)
	}
}

// Each module and reason has its own throttle and gets its first line at
// once.
func TestRefusalLogSeparate(t *testing.T) {
	clock := &fakeClock{t: time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)}
	logs := &logBuffer{}
	mods := []Module{
		{ID: "aaa", Label: "aaa-aaaaaaaa", Upstream: "http://aaa:3000", Path: "/"},
		{ID: "bbb", Label: "bbb-bbbbbbbb", Upstream: "http://bbb:3000", Path: "/"},
	}
	p := newProxy(t, mods, Options{Now: clock.Now, Logger: logs.logger()})
	var want []string
	for _, label := range []string{"aaa-aaaaaaaa", "bbb-bbbbbbbb"} {
		m := p.routes().module(label)
		for range 3 {
			m.refused(&m.activeRefusals, reasonActiveLimit)
			m.refused(&m.streamRefusals, reasonStreamLimit)
		}
		want = append(want,
			fmt.Sprintf("module=%s reason=active_limit status=503 refused=1", m.id),
			fmt.Sprintf("module=%s reason=stream_limit status=503 refused=1", m.id))
	}
	lines := logs.refusals()
	if len(lines) != len(want) {
		t.Fatalf("lines %q, want %d", lines, len(want))
	}
	for i, line := range lines {
		if !strings.HasSuffix(line, want[i]) {
			t.Fatalf("line %d = %q, want it to end with %q", i+1, line, want[i])
		}
	}
}

// No refusal gets lost between goroutines (run with -race): the reported
// counts and the rest of the counter add up to all refusals.
func TestRefusalLogConcurrent(t *testing.T) {
	const workers, each = 32, 2000
	start := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	var ticks atomic.Int64
	// Every refusal moves the clock on by 1 ms, so lines fall due all the
	// time and goroutines compete for them.
	now := func() time.Time { return start.Add(time.Duration(ticks.Add(1)) * time.Millisecond) }
	l := refusalLog{base: start}
	var reported, lines atomic.Int64
	var wg sync.WaitGroup
	for range workers {
		wg.Go(func() {
			for range each {
				if n := l.note(now()); n > 0 {
					reported.Add(n)
					lines.Add(1)
				}
			}
		})
	}
	wg.Wait()
	if got := reported.Load() + l.count.Load(); got != workers*each {
		t.Fatalf("reported %d + left %d = %d, want %d", reported.Load(), l.count.Load(), got, workers*each)
	}
	// 64000 ms of clock: at most one line per 10 s, plus the first.
	if n := lines.Load(); n < 2 || n > workers*each/10000+1 {
		t.Fatalf("%d lines", n)
	}
}
