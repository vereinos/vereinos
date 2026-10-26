// Package directory reads the member directory of the core
// (GET <VOS_CORE_URL>/api/v1/module/members, sdk/kern-erreichen.md) and
// keeps it in memory only: the pairwise subject and display name of every
// active account. Shares of apiaries count only while it is fresh.
//
// The directory is fetched when it is needed and at most every
// RefreshEvery; an unknown subject when adding a helper forces a fetch at
// most every ForceEvery. Concurrent fetches are merged into one. After
// every successful fetch the shares in the database are reconciled with
// it. Logs hold status codes and counts, never a subject, a name or the
// credentials.
package directory

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

// Limits of the client.
const (
	// Path is where the core serves the directory.
	Path = "/api/v1/module/members"
	// RefreshEvery is the shortest time between two fetches when nobody
	// asks for an unknown subject.
	RefreshEvery = 5 * time.Minute
	// ForceEvery is the shortest time between two fetches forced by an
	// unknown subject.
	ForceEvery = 30 * time.Second
	// MaxAge is how old the last successful fetch may be for shares to
	// count. Older means the core is gone, refuses the module or sign-in is
	// not set up: fail closed.
	MaxAge = 15 * time.Minute
	// ReconcileEvery is how often Run reconciles in the background, so
	// that shares of missing subjects go after their time without users.
	ReconcileEvery = time.Hour
	// ExpireEvery is how often Run drops a directory older than MaxAge.
	ExpireEvery = time.Minute
	// Timeout bounds one fetch.
	Timeout = 5 * time.Second
	// MaxBody bounds the answer of the core.
	MaxBody = 4 << 20
)

// ErrUnavailable means the directory is not fresh enough to use.
var ErrUnavailable = errors.New("directory: unavailable")

// Member is an active account of the core.
type Member struct {
	Sub  string
	Name string
}

// Snapshot is the directory of one fetch. It is never changed after it
// was made.
type Snapshot struct {
	names map[string]string
}

// Name returns the display name of sub, if sub is in the directory.
func (s *Snapshot) Name(sub string) (string, bool) {
	if s == nil {
		return "", false
	}
	n, ok := s.names[sub]
	return n, ok
}

// Has reports whether sub is in the directory.
func (s *Snapshot) Has(sub string) bool {
	_, ok := s.Name(sub)
	return ok
}

// Members returns every member but except, sorted by name and subject.
func (s *Snapshot) Members(except string) []Member {
	if s == nil {
		return []Member{}
	}
	out := make([]Member, 0, len(s.names))
	for sub, name := range s.names {
		if sub != except {
			out = append(out, Member{Sub: sub, Name: name})
		}
	}
	slices.SortFunc(out, func(a, b Member) int {
		return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Sub, b.Sub))
	})
	return out
}

// Config wires a Client.
type Config struct {
	// CoreURL is VOS_CORE_URL; the client calls CoreURL+Path only.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits; each fetch has Timeout besides.
	Client *http.Client
	// Reconcile matches the shares with a new directory; present reports
	// whether a subject is in it. A fetch counts as successful only when
	// Reconcile succeeds too.
	Reconcile func(ctx context.Context, present func(sub string) bool) error
	Now       func() time.Time
	Logger    *slog.Logger
}

// Client is the directory of one module. A nil *Client is a directory
// that is never available (sign-in not set up). It is safe for concurrent
// use.
type Client struct {
	cfg Config
	url string
	now func() time.Time
	log *slog.Logger

	mu          sync.Mutex
	snap        *Snapshot
	etag        string
	lastAttempt time.Time
	lastSuccess time.Time
	// running is closed when the fetch under way ends; nil if none.
	running chan struct{}
}

// New returns a Client for cfg.
func New(cfg Config) *Client {
	c := &Client{cfg: cfg, url: strings.TrimRight(cfg.CoreURL, "/") + Path, now: cfg.Now, log: cfg.Logger}
	if c.now == nil {
		c.now = time.Now
	}
	if c.log == nil {
		c.log = slog.New(slog.DiscardHandler)
	}
	if c.cfg.Client == nil {
		c.cfg.Client = &http.Client{Timeout: Timeout}
	}
	return c
}

// Current returns the directory, fetching it first when the last fetch is
// RefreshEvery old. ok is false when the last successful fetch is older
// than MaxAge, the core answered 401 or 403 since, or there was none: then
// snap is nil and shares do not count.
func (c *Client) Current(ctx context.Context) (snap *Snapshot, ok bool) {
	if c == nil {
		return nil, false
	}
	c.refresh(ctx, RefreshEvery)
	return c.current()
}

// Find returns the name of sub for adding a helper. An unknown sub forces
// a fetch, at most every ForceEvery. ok is false when sub is not in the
// directory; ErrUnavailable when the directory is not fresh.
func (c *Client) Find(ctx context.Context, sub string) (name string, ok bool, err error) {
	snap, fresh := c.Current(ctx)
	if fresh {
		if name, ok := snap.Name(sub); ok {
			return name, true, nil
		}
	}
	if c == nil {
		return "", false, ErrUnavailable
	}
	c.refresh(ctx, ForceEvery)
	if snap, fresh = c.current(); !fresh {
		return "", false, ErrUnavailable
	}
	name, ok = snap.Name(sub)
	return name, ok, nil
}

// Run refreshes and reconciles every ReconcileEvery until ctx ends. Every
// ExpireEvery it drops a directory older than MaxAge, so that the names
// leave memory even when nobody asks.
func (c *Client) Run(ctx context.Context) {
	if c == nil {
		return
	}
	reconcile := time.NewTicker(ReconcileEvery)
	defer reconcile.Stop()
	expire := time.NewTicker(ExpireEvery)
	defer expire.Stop()
	c.refresh(ctx, RefreshEvery)
	for {
		select {
		case <-ctx.Done():
			return
		case <-expire.C:
			c.current()
		case <-reconcile.C:
			c.refresh(ctx, RefreshEvery)
		}
	}
}

// Refresh fetches the directory unless the last fetch is younger than
// RefreshEvery (the step of Run, for tests).
func (c *Client) Refresh(ctx context.Context) { c.refresh(ctx, RefreshEvery) }

// current returns the snapshot while it is fresh. An older one is dropped
// with its ETag: the names must not outlive MaxAge in memory.
func (c *Client) current() (*Snapshot, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.lastSuccess.IsZero() || c.now().Sub(c.lastSuccess) > MaxAge {
		c.drop()
		return nil, false
	}
	return c.snap, true
}

// drop forgets the directory; shares stop counting. c.mu must be held.
func (c *Client) drop() {
	c.snap, c.etag, c.lastSuccess = nil, "", time.Time{}
}

// refresh fetches the directory if the last attempt is at least minAge
// old. A caller that finds a fetch under way waits for it instead (or for
// the end of its ctx).
func (c *Client) refresh(ctx context.Context, minAge time.Duration) {
	c.mu.Lock()
	if running := c.running; running != nil {
		c.mu.Unlock()
		select {
		case <-running:
		case <-ctx.Done():
		}
		return
	}
	if !c.lastAttempt.IsZero() && c.now().Sub(c.lastAttempt) < minAge {
		c.mu.Unlock()
		return
	}
	c.lastAttempt = c.now()
	done := make(chan struct{})
	c.running = done
	etag, prev := c.etag, c.snap
	c.mu.Unlock()

	// The fetch serves every waiter: the end of one request must not
	// cancel it.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
	snap, newTag, err := c.fetch(fctx, etag, prev)
	if err == nil {
		err = c.reconcile(fctx, snap)
	}
	cancel()

	c.mu.Lock()
	var status statusError
	switch {
	case err == nil:
		c.snap, c.etag, c.lastSuccess = snap, newTag, c.now()
	case errors.As(err, &status) && (status == http.StatusUnauthorized || status == http.StatusForbidden):
		// The core refuses the module (right revoked, credentials
		// changed): fail closed at once instead of after MaxAge.
		c.drop()
	}
	c.running = nil
	c.mu.Unlock()
	close(done)
	if err != nil {
		c.log.WarnContext(ctx, "imkerei: fetching the member directory failed", "err", err)
	}
}

// statusError is an answer of the core other than 200 or 304.
type statusError int

func (e statusError) Error() string { return fmt.Sprintf("directory: core answered %d", int(e)) }

type body struct {
	Members []struct {
		Sub  string `json:"sub"`
		Name string `json:"name"`
	} `json:"members"`
}

// fetch asks the core for the directory. With a 304 the previous snapshot
// stays.
func (c *Client) fetch(ctx context.Context, etag string, prev *Snapshot) (*Snapshot, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return nil, "", fmt.Errorf("directory: request: %w", err)
	}
	// client_secret_basic: both parts form-encoded (RFC 6749 §2.3.1).
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	req.Header.Set("Accept", "application/json")
	if etag != "" && prev != nil {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		return nil, "", fmt.Errorf("directory: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		if prev == nil || etag == "" {
			return nil, "", errors.New("directory: 304 without a directory")
		}
		return prev, etag, nil
	case http.StatusOK:
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return nil, "", statusError(resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, "", fmt.Errorf("directory: read: %w", err)
	}
	if len(data) > MaxBody {
		return nil, "", errors.New("directory: answer is too large")
	}
	var b body
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, "", fmt.Errorf("directory: decode: %w", err)
	}
	if b.Members == nil {
		return nil, "", errors.New("directory: answer has no members")
	}
	snap := &Snapshot{names: make(map[string]string, len(b.Members))}
	for _, m := range b.Members {
		if m.Sub == "" {
			return nil, "", errors.New("directory: member without sub")
		}
		snap.names[m.Sub] = m.Name
	}
	return snap, resp.Header.Get("ETag"), nil
}

func (c *Client) reconcile(ctx context.Context, snap *Snapshot) error {
	if c.cfg.Reconcile == nil {
		return nil
	}
	if err := c.cfg.Reconcile(ctx, snap.Has); err != nil {
		return fmt.Errorf("directory: reconcile: %w", err)
	}
	return nil
}
