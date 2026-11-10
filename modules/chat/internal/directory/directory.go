// Package directory reads the member directory of the core
// (GET <VOS_CORE_URL>/api/v1/module/members, sdk/kern-erreichen.md): the
// display names of all active accounts, under the module's pairwise
// subjects. It needs the permission core.members.read.
//
// The names stay in memory only. The directory is fetched when needed and
// at most every 5 minutes, with If-None-Match; a subject that is not in it
// forces a fetch at most every 30 seconds. Concurrent fetches are joined.
// If the last success is older than 15 minutes, the directory counts as
// not available and its data is dropped. Invalidate drops the data at
// once (an erased person's name); the next access fetches anew.
package directory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"
)

// Timing and limits.
const (
	Interval      = 5 * time.Minute  // least time between two fetches
	ForceInterval = 30 * time.Second // least time between two fetches for an unknown subject
	MaxAge        = 15 * time.Minute // a directory older than this is not available
	FetchTimeout  = 5 * time.Second
	MaxBody       = 4 << 20
)

// Person is one active account.
type Person struct {
	Subject string `json:"subject"`
	Name    string `json:"name"`
}

// Options of a Directory; Client nil takes a client without own time
// limit (every fetch has FetchTimeout), Now nil takes time.Now.
type Options struct {
	CoreURL      string
	ClientID     string
	ClientSecret string
	Client       *http.Client
	Now          func() time.Time
}

// Directory is the cached member directory.
type Directory struct {
	opts Options

	mu         sync.Mutex
	people     []Person // as the core sent them, sorted by subject
	names      map[string]string
	etag       string
	success    time.Time // last answer 200 or 304; zero if none
	attempt    time.Time // last fetch started
	forced     time.Time // last fetch forced by an unknown subject
	stale      bool      // Invalidate asked for a fetch with the next access
	gen        int       // counts Invalidate; a fetch begun before one is discarded
	inflight   chan struct{}
	fetchCount int
}

// New returns a directory that fetches from opts.CoreURL.
func New(opts Options) *Directory {
	if opts.Client == nil {
		opts.Client = &http.Client{}
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &Directory{opts: opts}
}

// People returns the active accounts; ok is false if the directory is not
// available.
func (d *Directory) People(ctx context.Context) (people []Person, ok bool) {
	d.refresh(ctx, false)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return nil, false
	}
	return append([]Person(nil), d.people...), true
}

// Snapshot returns the active accounts and the time of the fetch they
// come from (the last answer 200 or 304); ok is false if the directory is
// not available.
func (d *Directory) Snapshot(ctx context.Context) (people []Person, at time.Time, ok bool) {
	d.refresh(ctx, false)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return nil, time.Time{}, false
	}
	return append([]Person(nil), d.people...), d.success, true
}

// Name returns the display name of subject. found is false if subject is
// not in the directory, available false if the directory is not
// available.
func (d *Directory) Name(ctx context.Context, subject string) (name string, found, available bool) {
	d.refresh(ctx, false)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return "", false, false
	}
	name, found = d.names[subject]
	return name, found, true
}

// Check reports whether all subjects are in the directory. A missing one
// forces a fetch (at most every ForceInterval) before the answer: the
// account may be brand-new.
func (d *Directory) Check(ctx context.Context, subjects []string) (found, available bool) {
	d.refresh(ctx, false)
	found, available = d.check(subjects)
	if available && !found {
		d.refresh(ctx, true)
		found, available = d.check(subjects)
	}
	return found, available
}

func (d *Directory) check(subjects []string) (found, available bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return false, false
	}
	for _, s := range subjects {
		if _, ok := d.names[s]; !ok {
			return false, true
		}
	}
	return true, true
}

// Invalidate drops names, people and ETag; the directory is not
// available until the next access fetches it anew. That fetch is
// allowed once regardless of Interval, the timestamps of the throttling
// stay. A fetch already running when Invalidate is called is discarded.
// A nil *Directory does nothing.
func (d *Directory) Invalidate() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.people, d.names, d.etag, d.success = nil, nil, "", time.Time{}
	d.stale = true
	d.gen++
}

// Fetches returns how many fetches were started (tests).
func (d *Directory) Fetches() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.fetchCount
}

// availableLocked reports whether the data is fresh enough, and drops it
// if not; d.mu must be held.
func (d *Directory) availableLocked() bool {
	if d.success.IsZero() {
		return false
	}
	if d.opts.Now().Sub(d.success) > MaxAge {
		d.people, d.names, d.etag, d.success = nil, nil, "", time.Time{}
		return false
	}
	return true
}

// refresh fetches the directory if it is due (or forced and the force
// interval has passed) and waits for a fetch already running.
func (d *Directory) refresh(ctx context.Context, force bool) {
	if d.opts.CoreURL == "" {
		return
	}
	d.mu.Lock()
	if wait := d.inflight; wait != nil {
		d.mu.Unlock()
		select {
		case <-wait:
		case <-ctx.Done():
		}
		return
	}
	now := d.opts.Now()
	due := d.stale || d.attempt.IsZero() || now.Sub(d.attempt) >= Interval
	if force && (d.forced.IsZero() || now.Sub(d.forced) >= ForceInterval) {
		due = true
		d.forced = now
	}
	if !due {
		d.mu.Unlock()
		return
	}
	done := make(chan struct{})
	d.inflight = done
	d.attempt = now
	d.stale = false
	d.fetchCount++
	gen := d.gen
	d.mu.Unlock()

	// Detached from the request: the others waiting for this fetch must
	// not lose it when the first caller goes away.
	fctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), FetchTimeout)
	err := d.fetch(fctx, gen)
	cancel()
	if err != nil {
		slog.WarnContext(ctx, "directory: fetch failed", "err", err)
	}
	d.mu.Lock()
	d.inflight = nil
	d.mu.Unlock()
	close(done)
}

// errStatus is a refused fetch; it names only the status code.
type errStatus int

func (e errStatus) Error() string { return fmt.Sprintf("core answered %d", int(e)) }

// fetch loads the directory; gen is d.gen when the fetch was started.
func (d *Directory) fetch(ctx context.Context, gen int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.opts.CoreURL+"/api/v1/module/members", nil)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(d.opts.ClientID), url.QueryEscape(d.opts.ClientSecret))
	d.mu.Lock()
	if d.etag != "" && d.names != nil {
		req.Header.Set("If-None-Match", d.etag)
	}
	d.mu.Unlock()
	resp, err := d.opts.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core, never the secret.
		return fmt.Errorf("request: %w", err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		d.mu.Lock()
		if d.names != nil && d.gen == gen {
			d.success = d.opts.Now()
		}
		d.mu.Unlock()
		return nil
	case http.StatusOK:
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return errStatus(resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return fmt.Errorf("response: %w", err)
	}
	if len(raw) > MaxBody {
		return errors.New("response larger than 4 MiB")
	}
	var body struct {
		Members []struct {
			Sub  string `json:"sub"`
			Name string `json:"name"`
		} `json:"members"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Members == nil {
		// Not the JSON error itself: it may quote a name.
		return errors.New("response is not a member list")
	}
	people := make([]Person, 0, len(body.Members))
	names := make(map[string]string, len(body.Members))
	for _, m := range body.Members {
		if m.Sub == "" {
			continue
		}
		people = append(people, Person{Subject: m.Sub, Name: m.Name})
		names[m.Sub] = m.Name
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.gen != gen {
		// Invalidated meanwhile: the answer may hold an erased name, and
		// Invalidate left stale set for a fresh fetch.
		return nil
	}
	d.people, d.names, d.etag, d.success = people, names, resp.Header.Get("ETag"), d.opts.Now()
	return nil
}
