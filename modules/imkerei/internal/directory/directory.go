// Package directory reads the member directory of the core
// (GET <VOS_CORE_URL>/api/v1/module/members) and its helper directory
// (GET <VOS_CORE_URL>/api/v1/module/helpers, sdk/kern-erreichen.md) and
// keeps both in memory only: the pairwise subject and display name of
// every active account, and the pairs host – helper of the lists "Meine
// Helfer". Shares of apiaries count only while the directory is fresh.
//
// The directory is fetched when it is needed and at most every
// RefreshEvery; an unknown subject when adding a helper forces a fetch at
// most every ForceEvery. Concurrent fetches are merged into one. A fetch
// succeeds only when both lists come; a helper directory the core refuses
// with 403 or does not know (404: core.helpers.read not confirmed yet, or
// an older core) counts as "no helpers". After every successful fetch the
// shares in the database are reconciled with it. Logs hold status codes
// and counts, never a subject, a name or the credentials.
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
	// Path is where the core serves the member directory.
	Path = "/api/v1/module/members"
	// HelpersPath is where the core serves the helper directory.
	HelpersPath = "/api/v1/module/helpers"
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
	// Timeout bounds one request.
	Timeout = 5 * time.Second
	// MaxBody bounds each answer of the core.
	MaxBody = 4 << 20
)

// ErrUnavailable means the directory is not fresh enough to use.
var ErrUnavailable = errors.New("directory: unavailable")

// Member is an active account of the core.
type Member struct {
	Sub  string
	Name string
}

// Helper is a helper of a host: a member or a guest.
type Helper struct {
	Sub   string
	Name  string
	Guest bool
}

// pair is host – helper.
type pair struct{ host, sub string }

// Snapshot is the directory of one fetch. It is never changed after it
// was made.
type Snapshot struct {
	names map[string]string
	// helpers is the helper directory as the core sent it.
	helpers []helperEntry
	// byHost holds the helpers of each host, once per sub, by name.
	byHost map[string][]Helper
	pairs  map[pair]bool
	// pairNames are the names of the helpers by pair, as the host has them.
	pairNames map[pair]string
	// helperNames are the names of the helpers by sub.
	helperNames map[string]string
}

type helperEntry struct {
	Host  string `json:"host"`
	Sub   string `json:"sub"`
	Name  string `json:"name"`
	Guest bool   `json:"guest"`
}

func newSnapshot(names map[string]string, helpers []helperEntry) *Snapshot {
	s := &Snapshot{names: names, helpers: helpers, byHost: map[string][]Helper{}, pairs: map[pair]bool{}, pairNames: map[pair]string{}, helperNames: map[string]string{}}
	for _, h := range helpers {
		p := pair{h.Host, h.Sub}
		if s.pairs[p] {
			continue
		}
		s.pairs[p] = true
		s.pairNames[p] = h.Name
		s.byHost[h.Host] = append(s.byHost[h.Host], Helper{Sub: h.Sub, Name: h.Name, Guest: h.Guest})
		if _, ok := s.helperNames[h.Sub]; !ok {
			s.helperNames[h.Sub] = h.Name
		}
	}
	for _, list := range s.byHost {
		slices.SortFunc(list, func(a, b Helper) int {
			return cmp.Or(strings.Compare(a.Name, b.Name), strings.Compare(a.Sub, b.Sub))
		})
	}
	return s
}

// Name returns the display name of sub: from the member directory, else
// from the helper directory.
func (s *Snapshot) Name(sub string) (string, bool) {
	if s == nil {
		return "", false
	}
	if n, ok := s.names[sub]; ok {
		return n, true
	}
	n, ok := s.helperNames[sub]
	return n, ok
}

// NameFor returns the display name of sub as a reader of an apiary of
// owner may see it: that of a member, or that of a helper of owner. A
// helper of other hosts only gives ("", false), so that the name does not
// tell whom else sub helps.
func (s *Snapshot) NameFor(owner, sub string) (string, bool) {
	if s == nil {
		return "", false
	}
	if n, ok := s.names[sub]; ok {
		return n, true
	}
	n, ok := s.pairNames[pair{owner, sub}]
	return n, ok
}

// Has reports whether sub is in the member directory.
func (s *Snapshot) Has(sub string) bool {
	if s == nil {
		return false
	}
	_, ok := s.names[sub]
	return ok
}

// Known reports whether sub is in the member directory or a helper of
// anyone.
func (s *Snapshot) Known(sub string) bool {
	_, ok := s.Name(sub)
	return ok
}

// Allowed reports whether host may share with sub: sub is a member, or
// sub is a helper of host. A helper of another host is not allowed.
func (s *Snapshot) Allowed(host, sub string) bool {
	if s == nil {
		return false
	}
	return s.Has(sub) || s.pairs[pair{host, sub}]
}

// Helpers returns the helpers of host, each sub once, sorted by name and
// subject. Pairs of other hosts never show.
func (s *Snapshot) Helpers(host string) []Helper {
	if s == nil {
		return []Helper{}
	}
	return append([]Helper{}, s.byHost[host]...)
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
	// CoreURL is VOS_CORE_URL; the client calls CoreURL+Path and
	// CoreURL+HelpersPath only.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits; each request has Timeout besides.
	Client *http.Client
	// Reconcile matches the shares with a new directory. A fetch counts as
	// successful only when Reconcile succeeds too.
	Reconcile func(ctx context.Context, snap *Snapshot) error
	Now       func() time.Time
	Logger    *slog.Logger
}

// Client is the directory of one module. A nil *Client is a directory
// that is never available (sign-in not set up). It is safe for concurrent
// use.
type Client struct {
	cfg        Config
	membersURL string
	helpersURL string
	now        func() time.Time
	log        *slog.Logger

	mu          sync.Mutex
	snap        *Snapshot
	memberTag   string
	helperTag   string
	lastAttempt time.Time
	lastSuccess time.Time
	// helpersRefused is whether the last helper directory was refused
	// (403 or 404), so that it is logged once when it changes.
	helpersRefused bool
	// running is closed when the fetch under way ends; nil if none.
	running chan struct{}
}

// New returns a Client for cfg.
func New(cfg Config) *Client {
	base := strings.TrimRight(cfg.CoreURL, "/")
	c := &Client{cfg: cfg, membersURL: base + Path, helpersURL: base + HelpersPath, now: cfg.Now, log: cfg.Logger}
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
// than MaxAge, the core answered 401 or 403 for the members or 401 for
// the helpers since, or there was none: then snap is nil and shares do not
// count.
func (c *Client) Current(ctx context.Context) (snap *Snapshot, ok bool) {
	if c == nil {
		return nil, false
	}
	c.refresh(ctx, RefreshEvery)
	return c.current()
}

// FindFor returns the name of sub for adding a helper of host. ok is
// whether host may share with sub (Snapshot.Allowed). A sub that is not
// allowed forces a fetch, at most every ForceEvery. ErrUnavailable when
// the directory is not fresh.
func (c *Client) FindFor(ctx context.Context, host, sub string) (name string, ok bool, err error) {
	snap, fresh := c.Current(ctx)
	if fresh && snap.Allowed(host, sub) {
		name, _ := snap.Name(sub)
		return name, true, nil
	}
	if c == nil {
		return "", false, ErrUnavailable
	}
	c.refresh(ctx, ForceEvery)
	if snap, fresh = c.current(); !fresh {
		return "", false, ErrUnavailable
	}
	if !snap.Allowed(host, sub) {
		return "", false, nil
	}
	name, _ = snap.Name(sub)
	return name, true, nil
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
// with its ETags: the names must not outlive MaxAge in memory.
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
	c.snap, c.memberTag, c.helperTag, c.lastSuccess = nil, "", "", time.Time{}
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
	prev := fetched{snap: c.snap, memberTag: c.memberTag, helperTag: c.helperTag}
	wasRefused := c.helpersRefused
	c.mu.Unlock()

	// The fetch serves every waiter: the end of one request must not
	// cancel it.
	next, err := c.fetchBoth(context.WithoutCancel(ctx), prev)
	if err == nil {
		rctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), Timeout)
		err = c.reconcile(rctx, next.snap)
		cancel()
	}

	c.mu.Lock()
	var status statusError
	switch {
	case err == nil:
		c.snap, c.memberTag, c.helperTag, c.lastSuccess = next.snap, next.memberTag, next.helperTag, c.now()
		c.helpersRefused = next.helpersRefused
	case errors.As(err, &status) && status.refuses():
		// The core refuses the module (right revoked, credentials
		// changed): fail closed at once instead of after MaxAge.
		c.drop()
	}
	c.running = nil
	c.mu.Unlock()
	close(done)
	if err != nil {
		c.log.WarnContext(ctx, "imkerei: fetching the directory failed", "err", err)
	} else if next.helpersRefused != wasRefused {
		if next.helpersRefused {
			c.log.InfoContext(ctx, "imkerei: the core does not hand out the helper directory; shares count for members only", "status", next.helperStatus)
		} else {
			c.log.InfoContext(ctx, "imkerei: the core hands out the helper directory again")
		}
	}
}

// fetched is the outcome of one fetch of both lists.
type fetched struct {
	snap                 *Snapshot
	memberTag, helperTag string
	// helpersRefused is set when the core answered 403 or 404 for the
	// helpers: no helpers, but the directory is fresh.
	helpersRefused bool
	helperStatus   int
}

// fetchBoth fetches the member directory, then the helper directory. With
// 304 for both the previous snapshot stays.
func (c *Client) fetchBoth(ctx context.Context, prev fetched) (fetched, error) {
	var prevNames map[string]string
	var prevHelpers []helperEntry
	if prev.snap != nil {
		prevNames, prevHelpers = prev.snap.names, prev.snap.helpers
	}
	var next fetched
	names, memberTag, membersSame, err := c.fetchMembers(ctx, prev.memberTag, prevNames)
	if err != nil {
		return fetched{}, err
	}
	helpers, helperTag, helpersSame, err := c.fetchHelpers(ctx, prev.helperTag, prevHelpers)
	var status statusError
	switch {
	case err == nil:
	case errors.As(err, &status) && status.list == listHelpers && (status.code == http.StatusForbidden || status.code == http.StatusNotFound):
		helpers, helperTag, helpersSame = []helperEntry{}, "", prev.snap != nil && len(prevHelpers) == 0
		next.helpersRefused, next.helperStatus = true, status.code
	default:
		return fetched{}, err
	}
	next.memberTag, next.helperTag = memberTag, helperTag
	if membersSame && helpersSame {
		next.snap = prev.snap
	} else {
		next.snap = newSnapshot(names, helpers)
	}
	return next, nil
}

// The two lists of the directory, for errors.
const (
	listMembers = "member directory"
	listHelpers = "helper directory"
)

// statusError is an answer of the core other than 200 or 304.
type statusError struct {
	list string
	code int
}

func (e statusError) Error() string {
	return fmt.Sprintf("directory: core answered %d for the %s", e.code, e.list)
}

// refuses reports whether the core refuses the module: 401 for either
// list, 403 for the members.
func (e statusError) refuses() bool {
	return e.code == http.StatusUnauthorized || e.code == http.StatusForbidden && e.list == listMembers
}

func (c *Client) fetchMembers(ctx context.Context, etag string, prev map[string]string) (map[string]string, string, bool, error) {
	data, tag, same, err := c.get(ctx, c.membersURL, listMembers, etag, prev != nil)
	if err != nil || same {
		return prev, etag, same, err
	}
	var b struct {
		Members []struct {
			Sub  string `json:"sub"`
			Name string `json:"name"`
		} `json:"members"`
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, "", false, fmt.Errorf("directory: decode %s: %w", listMembers, err)
	}
	if b.Members == nil {
		return nil, "", false, errors.New("directory: answer has no members")
	}
	names := make(map[string]string, len(b.Members))
	for _, m := range b.Members {
		if m.Sub == "" {
			return nil, "", false, errors.New("directory: member without sub")
		}
		names[m.Sub] = m.Name
	}
	return names, tag, false, nil
}

func (c *Client) fetchHelpers(ctx context.Context, etag string, prev []helperEntry) ([]helperEntry, string, bool, error) {
	data, tag, same, err := c.get(ctx, c.helpersURL, listHelpers, etag, prev != nil)
	if err != nil || same {
		return prev, etag, same, err
	}
	var b struct {
		Helpers []helperEntry `json:"helpers"`
	}
	if err := json.Unmarshal(data, &b); err != nil {
		return nil, "", false, fmt.Errorf("directory: decode %s: %w", listHelpers, err)
	}
	if b.Helpers == nil {
		return nil, "", false, errors.New("directory: answer has no helpers")
	}
	for _, h := range b.Helpers {
		if h.Host == "" || h.Sub == "" {
			return nil, "", false, errors.New("directory: helper without host or sub")
		}
	}
	return b.Helpers, tag, false, nil
}

// get asks the core for one list. same is true for a 304, which needs a
// previous list (havePrev) and its ETag.
func (c *Client) get(ctx context.Context, target, list, etag string, havePrev bool) (data []byte, newTag string, same bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, Timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("directory: request: %w", err)
	}
	// client_secret_basic: both parts form-encoded (RFC 6749 §2.3.1).
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	req.Header.Set("Accept", "application/json")
	if etag != "" && havePrev {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		return nil, "", false, fmt.Errorf("directory: %s: %w", list, err)
	}
	defer resp.Body.Close()
	switch resp.StatusCode {
	case http.StatusNotModified:
		if !havePrev || etag == "" {
			return nil, "", false, fmt.Errorf("directory: 304 without a %s", list)
		}
		return nil, etag, true, nil
	case http.StatusOK:
	default:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
		return nil, "", false, statusError{list: list, code: resp.StatusCode}
	}
	data, err = io.ReadAll(io.LimitReader(resp.Body, MaxBody+1))
	if err != nil {
		return nil, "", false, fmt.Errorf("directory: read %s: %w", list, err)
	}
	if len(data) > MaxBody {
		return nil, "", false, fmt.Errorf("directory: the %s is too large", list)
	}
	return data, resp.Header.Get("ETag"), false, nil
}

func (c *Client) reconcile(ctx context.Context, snap *Snapshot) error {
	if c.cfg.Reconcile == nil {
		return nil
	}
	if err := c.cfg.Reconcile(ctx, snap); err != nil {
		return fmt.Errorf("directory: reconcile: %w", err)
	}
	return nil
}
