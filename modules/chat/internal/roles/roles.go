// Package roles reads the role directory of the core
// (GET <VOS_CORE_URL>/api/v1/module/roles, sdk/kern-erreichen.md): the
// roles the club created, each with the module's pairwise subjects of its
// active holders. It needs the permission core.roles.read; an older
// installation without it gets 403, and role groups are then not
// available while everything else of the chat keeps working.
//
// Like package directory it keeps the roles in memory only and fetches
// them when needed, at most every 5 minutes, with If-None-Match; a role
// or holder that is not in them forces a fetch at most every 30 seconds.
// Concurrent fetches are joined. If the last success is older than 15
// minutes, the roles count as not available and are dropped. Invalidate
// drops them at once (an erasure); the next access fetches anew.
package roles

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
	"sync"
	"time"
)

// Timing and limits.
const (
	Interval      = 5 * time.Minute  // least time between two fetches
	ForceInterval = 30 * time.Second // least time between two fetches for an unknown role or holder
	MaxAge        = 15 * time.Minute // roles older than this are not available
	FetchTimeout  = 5 * time.Second
	MaxBody       = 4 << 20
)

// Role is one role of the club with the subjects of its active holders,
// sorted.
type Role struct {
	ID      string
	Name    string
	Members []string
}

// Has reports whether subject holds the role.
func (r Role) Has(subject string) bool {
	_, ok := slices.BinarySearch(r.Members, subject)
	return ok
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

// Directory is the cached role directory.
type Directory struct {
	opts Options

	mu         sync.Mutex
	roles      []Role // sorted by ID; nil until the first success
	etag       string
	success    time.Time // last answer 200 or 304; zero if none
	attempt    time.Time // last fetch started
	forced     time.Time // last fetch forced by an unknown role or holder
	stale      bool      // Invalidate asked for a fetch with the next access
	gen        int       // counts Invalidate; a fetch begun before one is discarded
	inflight   chan struct{}
	fetchCount int
	lastErr    string // last logged failure, so a lasting 403 is logged once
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

// Snapshot returns the roles and the time of the fetch they come from
// (the last answer 200 or 304); ok is false if they are not available.
func (d *Directory) Snapshot(ctx context.Context) (roles []Role, at time.Time, ok bool) {
	d.refresh(ctx, false)
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return nil, time.Time{}, false
	}
	return slices.Clone(d.roles), d.success, true
}

// Of returns the roles subject holds; ok is false if the roles are not
// available.
func (d *Directory) Of(ctx context.Context, subject string) (held []Role, ok bool) {
	roles, _, ok := d.Snapshot(ctx)
	if !ok {
		return nil, false
	}
	for _, r := range roles {
		if r.Has(subject) {
			held = append(held, r)
		}
	}
	return held, true
}

// Lookup returns role id. If it is missing or subject does not hold it,
// a fetch is forced (at most every ForceInterval) before the answer: the
// role may have been given a moment ago.
func (d *Directory) Lookup(ctx context.Context, id, subject string) (r Role, found, available bool) {
	d.refresh(ctx, false)
	r, found, available = d.lookup(id)
	if available && (!found || !r.Has(subject)) {
		d.refresh(ctx, true)
		r, found, available = d.lookup(id)
	}
	return r, found, available
}

func (d *Directory) lookup(id string) (Role, bool, bool) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !d.availableLocked() {
		return Role{}, false, false
	}
	i, ok := slices.BinarySearchFunc(d.roles, id, func(r Role, id string) int { return cmp.Compare(r.ID, id) })
	if !ok {
		return Role{}, false, true
	}
	return d.roles[i], true, true
}

// Invalidate drops roles and ETag; they are not available until the next
// access fetches them anew. That fetch is allowed once regardless of
// Interval. A fetch already running when Invalidate is called is
// discarded. A nil *Directory does nothing.
func (d *Directory) Invalidate() {
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.roles, d.etag, d.success = nil, "", time.Time{}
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
		d.roles, d.etag, d.success = nil, "", time.Time{}
		return false
	}
	return true
}

// refresh fetches the roles if due (or forced and the force interval has
// passed) and waits for a fetch already running.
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
	d.mu.Lock()
	d.inflight = nil
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	report := msg != d.lastErr
	d.lastErr = msg
	d.mu.Unlock()
	close(done)
	if report && err != nil {
		slog.WarnContext(ctx, "roles: fetch failed", "err", err)
	}
}

// errStatus is a refused fetch; it names only the status code.
type errStatus int

func (e errStatus) Error() string { return fmt.Sprintf("core answered %d", int(e)) }

// fetch loads the roles; gen is d.gen when the fetch was started.
func (d *Directory) fetch(ctx context.Context, gen int) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, d.opts.CoreURL+"/api/v1/module/roles", nil)
	if err != nil {
		return fmt.Errorf("request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(d.opts.ClientID), url.QueryEscape(d.opts.ClientSecret))
	d.mu.Lock()
	if d.etag != "" && d.roles != nil {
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
		if d.roles != nil && d.gen == gen {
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
		Roles []struct {
			ID      string   `json:"id"`
			Name    string   `json:"name"`
			Members []string `json:"members"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(raw, &body); err != nil || body.Roles == nil {
		// Not the JSON error itself: it may quote a name.
		return errors.New("response is not a role list")
	}
	roles := make([]Role, 0, len(body.Roles))
	for _, r := range body.Roles {
		if r.ID == "" {
			continue
		}
		members := make([]string, 0, len(r.Members))
		for _, m := range r.Members {
			if m != "" {
				members = append(members, m)
			}
		}
		slices.Sort(members)
		roles = append(roles, Role{ID: r.ID, Name: r.Name, Members: slices.Compact(members)})
	}
	slices.SortFunc(roles, func(a, b Role) int { return cmp.Compare(a.ID, b.ID) })
	roles = slices.CompactFunc(roles, func(a, b Role) bool { return a.ID == b.ID })
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.gen != gen {
		// Invalidated meanwhile: the answer may hold an erased person.
		return nil
	}
	d.roles, d.etag, d.success = roles, resp.Header.Get("ETag"), d.opts.Now()
	return nil
}
