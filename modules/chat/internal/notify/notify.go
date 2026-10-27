// Package notify sends notifications to the core
// (POST <VOS_CORE_URL>/api/v1/module/notifications, notification.v1 in
// sdk/notifications.md), with the module's client ID and secret as Basic
// auth like the member directory.
//
// Send only queues: at most Options.Queue entries, more are dropped and
// counted in the log. Options.Workers send them, each call with
// CallTimeout. Network errors, 5xx and 429 are tried again up to three
// times with the same key (pauses from Options.Backoff, after 429 from
// Retry-After); other 4xx are not. 401 and 403 pause all sending for
// RefusedPause and are logged once: the client may not be registered yet,
// or without the permission core.notifications.send. Close drops what is
// still queued.
//
// Logs name neither subject, title, URL nor key, only status codes and
// counts.
package notify

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"sync"
	"time"
)

// Defaults and limits.
const (
	DefaultQueue   = 1000
	DefaultWorkers = 4 // the back channel allows 16 connections and 20 requests per second
	CallTimeout    = 5 * time.Second
	RefusedPause   = time.Hour
	// MaxRetryAfter bounds the wait a 429 asks for.
	MaxRetryAfter = time.Minute
	// DropReport is how often dropped entries are counted in the log.
	DropReport = time.Minute
)

// DefaultBackoff are the pauses before the three repetitions.
var DefaultBackoff = []time.Duration{time.Second, 4 * time.Second, 16 * time.Second}

// Text is a text per language.
type Text map[string]string

// Notification is one notice for one account.
type Notification struct {
	Subject string
	Kind    string
	Title   Text
	URL     string
}

// Options of a Sender; zero values take the defaults.
type Options struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	Client       *http.Client // nil: a client without own time limit (each call has CallTimeout)
	Now          func() time.Time
	Queue        int
	Workers      int
	Backoff      []time.Duration
}

// entry is a queued notification with its key, the same for every attempt.
type entry struct {
	n   Notification
	key string
}

// Sender queues and sends notifications. A nil *Sender sends nothing.
type Sender struct {
	opts   Options
	queue  chan entry
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup

	mu      sync.Mutex
	paused  time.Time // no sending before
	dropped int       // not yet reported
	closed  bool
	pending int // queued or being sent
}

// New starts the workers of a sender. Without core address, client ID or
// secret it returns nil: sending is off.
func New(opts Options) *Sender {
	if opts.CoreURL == "" || opts.ClientID == "" || opts.ClientSecret == "" {
		return nil
	}
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Queue <= 0 {
		opts.Queue = DefaultQueue
	}
	if opts.Workers <= 0 {
		opts.Workers = DefaultWorkers
	}
	if opts.Backoff == nil {
		opts.Backoff = DefaultBackoff
	}
	s := &Sender{opts: opts, queue: make(chan entry, opts.Queue)}
	s.ctx, s.cancel = context.WithCancel(context.Background())
	for range opts.Workers {
		s.wg.Add(1)
		go s.work()
	}
	s.wg.Add(1)
	go s.reportDrops()
	return s
}

// Send queues n and returns at once; it reports false if n was dropped
// (queue full, sender paused, closed or off). Only a full queue counts in
// the log: a pause was logged when it began.
func (s *Sender) Send(n Notification) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.opts.Now().Before(s.paused) {
		return false
	}
	select {
	case s.queue <- entry{n: n, key: newKey()}:
		s.pending++
		return true
	default:
		s.dropped++
		return false
	}
}

// Pending returns the notifications queued or being sent.
func (s *Sender) Pending() int {
	if s == nil {
		return 0
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.pending
}

// Close drops what is queued, ends running calls and waits for the
// workers.
func (s *Sender) Close() {
	if s == nil {
		return
	}
	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return
	}
	s.closed = true
	s.mu.Unlock()
	s.cancel()
	s.wg.Wait()
	s.mu.Lock()
	for len(s.queue) > 0 {
		<-s.queue
		s.dropped++
		s.pending--
	}
	s.mu.Unlock()
	s.report()
}

// newKey is "n-" and 128 random bits in hex: unique per notification and
// free of personal data, so the core's merging by key never joins two.
func newKey() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "n-" + hex.EncodeToString(b)
}

func (s *Sender) work() {
	defer s.wg.Done()
	for {
		select {
		case <-s.ctx.Done():
			return
		case e := <-s.queue:
			s.deliver(e)
			s.mu.Lock()
			s.pending--
			s.mu.Unlock()
		}
	}
}

func (s *Sender) reportDrops() {
	defer s.wg.Done()
	t := time.NewTicker(DropReport)
	defer t.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-t.C:
			s.report()
		}
	}
}

// report logs the count of dropped notifications since the last report.
func (s *Sender) report() {
	s.mu.Lock()
	n := s.dropped
	s.dropped = 0
	s.mu.Unlock()
	if n > 0 {
		slog.Warn("notify: notifications dropped", "count", n)
	}
}

// outcome of one call.
type outcome int

const (
	sent outcome = iota
	retry
	refused // 401, 403: pause
	failed  // other 4xx: give up
	stopped // the sender is closing
)

func (s *Sender) deliver(e entry) {
	body, err := json.Marshal(payload(e))
	if err != nil {
		slog.Error("notify: encode", "err", err)
		return
	}
	for attempt := 0; ; attempt++ {
		s.mu.Lock()
		paused := s.opts.Now().Before(s.paused)
		s.mu.Unlock()
		if paused {
			return
		}
		res, status, wait := s.call(body)
		switch res {
		case sent, stopped:
			return
		case refused:
			s.pause(status)
			return
		case failed:
			slog.Warn("notify: notification refused by the core", "status", status)
			return
		}
		if attempt == len(s.opts.Backoff) {
			if status != 0 {
				slog.Warn("notify: notification not sent", "status", status, "attempts", attempt+1)
			} else {
				slog.Warn("notify: notification not sent", "err", "network", "attempts", attempt+1)
			}
			return
		}
		if wait < 0 {
			wait = s.opts.Backoff[attempt]
		}
		select {
		case <-s.ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// pause stops sending for RefusedPause and logs that once per pause.
func (s *Sender) pause(status int) {
	s.mu.Lock()
	now := s.opts.Now()
	already := now.Before(s.paused)
	if !already {
		s.paused = now.Add(RefusedPause)
	}
	s.mu.Unlock()
	if !already {
		slog.Warn("notify: the core refuses notifications, pausing for an hour", "status", status)
	}
}

// call sends body once. wait is the pause the core asked for (429 with
// Retry-After), negative if none.
func (s *Sender) call(body []byte) (res outcome, status int, wait time.Duration) {
	ctx, cancel := context.WithTimeout(s.ctx, CallTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, s.opts.CoreURL+"/api/v1/module/notifications", bytes.NewReader(body))
	if err != nil {
		return stopped, 0, -1
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(s.opts.ClientID), url.QueryEscape(s.opts.ClientSecret))
	resp, err := s.opts.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core; it is not logged.
		if s.ctx.Err() != nil {
			return stopped, 0, -1
		}
		return retry, 0, -1
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	resp.Body.Close()
	switch st := resp.StatusCode; {
	case st >= 200 && st < 300:
		return sent, st, -1
	case st == http.StatusTooManyRequests:
		return retry, st, retryAfter(resp.Header.Get("Retry-After"))
	case st >= 500:
		return retry, st, -1
	case st == http.StatusUnauthorized || st == http.StatusForbidden:
		return refused, st, -1
	default:
		return failed, st, -1
	}
}

// retryAfter reads Retry-After in seconds, at most MaxRetryAfter;
// negative if absent or not a number.
func retryAfter(v string) time.Duration {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return -1
	}
	return min(time.Duration(n)*time.Second, MaxRetryAfter)
}

func payload(e entry) any {
	type to struct {
		Subject string `json:"subject"`
	}
	return struct {
		To         to     `json:"to"`
		Kind       string `json:"kind"`
		Importance string `json:"importance"`
		Title      Text   `json:"title"`
		URL        string `json:"url,omitempty"`
		Key        string `json:"key"`
	}{to{e.n.Subject}, e.n.Kind, "normal", e.n.Title, e.n.URL, e.key}
}
