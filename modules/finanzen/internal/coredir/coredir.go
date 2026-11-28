// Package coredir reads the role directory (GET /api/v1/module/roles with
// core.roles.read, sdk/kern-erreichen.md#rollenverzeichnis) and the
// departments (GET /api/v1/module/departments with core.departments.read)
// of the core over the back channel with HTTP Basic of the module's
// client. The module needs them to check settings.notify_role, the roles
// of a sub cash box and the department of a cost centre when they are
// saved, and to offer the departments and roles by name when a cost
// centre or a sub cash box is edited; for these it asks afresh each time
// and keeps nothing but IDs: keys, fee types and role holders are
// dropped while decoding, department and role names live only in the
// answer to the UI. To find the sub cash boxes of a session
// (RolesOf) it keeps role ID → holders in memory for at most MaxAge from
// the start of the fetch that read or confirmed them and revalidates with
// If-None-Match; role names are dropped. The name of the club for the
// printouts (ClubName) lives in memory alone, as long. Nothing is stored,
// and neither a name nor a holder is logged.
//
// Every request to the core is bounded by Config.Timeout (CoreTimeout),
// ClubName by ClubTimeout, far below the time limits of the HTTP client:
// a core that hangs delays a request by at most that long.
package coredir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"runtime/debug"
	"sync"
	"time"
)

// ErrUnavailable means the core did not answer usably: no connection, a
// status other than 200, or a body that does not fit the contract.
var ErrUnavailable = errors.New("coredir: core unavailable")

// errNotFound is the status 404: a core older than the route.
var errNotFound = errors.New("status 404")

// maxBody bounds an answer of the core.
const maxBody = 4 << 20

// MaxAge is the longest RolesOf answers from the holders it read before,
// counted from the start of the fetch that read or confirmed them. Past
// it no holders of before count, not even while a fetch hangs: a role
// taken away at the core takes effect after at most MaxAge + CoreTimeout.
const MaxAge = 60 * time.Second

// RetryAfter is how long RolesOf answers ErrUnavailable at once after a
// failed fetch, counted from its end, so a core that hangs costs one time
// limit, not one per request.
const RetryAfter = 3 * time.Second

// CoreTimeout is the longest one request asks the core for roles or
// departments. The core runs on the same machine and answers within
// milliseconds; 3 s leaves room for load on small hardware, stays below
// the patience of a person and below the 10/15 s of the HTTP client. A
// wrong 503 costs more for rights than for the club name, hence 1 s more
// than ClubTimeout.
const CoreTimeout = 3 * time.Second

const rolesPath = "/api/v1/module/roles"

// Config wires the client.
type Config struct {
	// CoreURL is VOS_CORE_URL.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
	// Timeout bounds each request for roles or departments; 0 is
	// CoreTimeout. Only tests set less.
	Timeout time.Duration
	// Now is the clock of the caches of RolesOf and ClubName; nil is
	// time.Now.
	Now func() time.Time
	// Logger gets the warnings of ClubName; nil logs nothing.
	Logger *slog.Logger
}

// Client asks the core for its roles, departments and club name.
type Client struct {
	cfg Config

	// mu guards the fields below; it is not held during a fetch.
	mu      sync.Mutex
	holders map[string]map[string]bool
	etag    string
	// checked is the start of the fetch that read or confirmed holders.
	checked time.Time
	// failed is when the last fetch ended in failure; zero after a good
	// one.
	failed time.Time
	// fetching is closed when the running fetch of the holders ends; nil
	// if none runs.
	fetching chan struct{}

	club clubCache
}

// New returns a client.
func New(cfg Config) *Client {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = CoreTimeout
	}
	return &Client{cfg: cfg}
}

// get decodes the answer 200 of path into v, asking the core for at most
// Config.Timeout.
func (c *Client) get(ctx context.Context, path string, v any) error {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	_, _, err := c.fetch(ctx, path, "", v)
	return err
}

// fetch decodes the answer 200 of path into v and returns its ETag. With
// etag it sends If-None-Match; a 304 then returns notModified and leaves
// v alone.
func (c *Client) fetch(ctx context.Context, path, etag string, v any) (notModified bool, newETag string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.cfg.CoreURL+path, nil)
	if err != nil {
		return false, "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		// The error holds the URL of the core only, no data.
		return false, "", fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && etag != "":
		return true, etag, nil
	case resp.StatusCode == http.StatusNotFound:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, "", fmt.Errorf("%w: %w", ErrUnavailable, errNotFound)
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
		return false, "", fmt.Errorf("%w: status %d", ErrUnavailable, resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(v); err != nil {
		return false, "", fmt.Errorf("%w: answer does not fit the contract", ErrUnavailable)
	}
	return false, resp.Header.Get("ETag"), nil
}

// RolesOf returns the IDs of the roles sub holds. The holders come from
// a fetch that started at most MaxAge ago: within it the core is not
// asked; past it the client asks again (with If-None-Match) for at most
// Config.Timeout, and if the core does not answer usably in time it
// returns ErrUnavailable, never older holders, and goes on doing so for
// RetryAfter from the end of that fetch without asking. A role deleted at
// the core is no longer in the answer.
//
// Concurrent calls share one fetch: the first starts it in a goroutine
// detached from its ctx, every call waits for it or for its own ctx and
// then reads the state once. A caller that gives up neither ends the
// fetch nor makes another call fetch again.
func (c *Client) RolesOf(ctx context.Context, sub string) (map[string]bool, error) {
	c.mu.Lock()
	now := c.cfg.Now()
	if out, ok := c.rolesOfLocked(now, sub); ok {
		c.mu.Unlock()
		return out, nil
	}
	if !c.failed.IsZero() && now.Sub(c.failed) < RetryAfter && !now.Before(c.failed) {
		c.mu.Unlock()
		return nil, fmt.Errorf("%w: failed shortly before", ErrUnavailable)
	}
	done := c.fetching
	if done == nil {
		done = make(chan struct{})
		c.fetching = done
		etag := ""
		if c.holders != nil {
			etag = c.etag
		}
		go c.refreshHolders(context.WithoutCancel(ctx), done, etag, now)
	}
	c.mu.Unlock()

	select {
	case <-done:
	case <-ctx.Done():
		return nil, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if out, ok := c.rolesOfLocked(c.cfg.Now(), sub); ok {
		return out, nil
	}
	return nil, fmt.Errorf("%w: role directory not read", ErrUnavailable)
}

// rolesOfLocked returns the roles of sub if the holders are fresh at
// now. c.mu must be held.
func (c *Client) rolesOfLocked(now time.Time, sub string) (map[string]bool, bool) {
	if c.holders == nil || now.Sub(c.checked) >= MaxAge || now.Before(c.checked) {
		return nil, false
	}
	out := map[string]bool{}
	for role, subs := range c.holders {
		if subs[sub] {
			out[role] = true
		}
	}
	return out, true
}

// refreshHolders is the one running fetch of the holders, started at
// start. It asks the core for at most Config.Timeout, so it ends by then
// whatever its callers do. In every path, a panic included, it sets the
// state, clears c.fetching and closes done. A panic counts as a failure
// and is not passed on: a request handler's panic is recovered by
// net/http, and in this goroutine it would end the whole module.
func (c *Client) refreshHolders(ctx context.Context, done chan struct{}, etag string, start time.Time) {
	var holders map[string]map[string]bool
	newETag := ""
	err := fmt.Errorf("%w: role fetch panicked", ErrUnavailable)
	defer func() {
		if p := recover(); p != nil {
			// Type and stack, not the value: the value could hold data of
			// the answer, a stack holds function names and machine words
			// but no contents.
			c.cfg.Logger.ErrorContext(ctx, "coredir: the role fetch panicked",
				"type", fmt.Sprintf("%T", p), "stack", string(debug.Stack()))
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case err != nil, holders == nil && c.holders == nil:
			c.holders, c.etag, c.failed = nil, "", c.cfg.Now()
		default:
			if holders != nil {
				c.holders = holders
			}
			c.etag, c.checked, c.failed = newETag, start, time.Time{}
		}
		c.fetching = nil
		close(done)
	}()
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	holders, newETag, err = c.fetchHolders(ctx, etag)
}

// fetchHolders reads the role directory: role ID → holders, or nil if
// the core answered 304 to etag.
func (c *Client) fetchHolders(ctx context.Context, etag string) (map[string]map[string]bool, string, error) {
	var doc struct {
		Roles *[]struct {
			ID      string   `json:"id"`
			Members []string `json:"members"`
		} `json:"roles"`
	}
	notModified, newETag, err := c.fetch(ctx, rolesPath, etag, &doc)
	if err != nil {
		return nil, "", err
	}
	if notModified {
		return nil, newETag, nil
	}
	if doc.Roles == nil {
		return nil, "", fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	holders := make(map[string]map[string]bool, len(*doc.Roles))
	for _, r := range *doc.Roles {
		subs := make(map[string]bool, len(r.Members))
		for _, m := range r.Members {
			subs[m] = true
		}
		holders[r.ID] = subs
	}
	return holders, newETag, nil
}

// RoleKnown reports whether the club has a role with the ID id.
func (c *Client) RoleKnown(ctx context.Context, id string) (bool, error) {
	var doc struct {
		Roles *[]struct {
			ID string `json:"id"`
		} `json:"roles"`
	}
	if err := c.get(ctx, rolesPath, &doc); err != nil {
		return false, err
	}
	if doc.Roles == nil {
		return false, fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	for _, r := range *doc.Roles {
		if r.ID == id {
			return true, nil
		}
	}
	return false, nil
}

// Role is a role of the club as the UI offers it: ID and name, never its
// holders.
type Role struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Roles returns the roles of the club (vos-roles.v1) in the order of the
// core; the holders are dropped while decoding.
func (c *Client) Roles(ctx context.Context) ([]Role, error) {
	var doc struct {
		Roles *[]Role `json:"roles"`
	}
	if err := c.get(ctx, rolesPath, &doc); err != nil {
		return nil, err
	}
	if doc.Roles == nil {
		return nil, fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	return *doc.Roles, nil
}

// Department is a department of the club as the UI offers it: ID and
// name, nothing else of vos-departments.v1.
type Department struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Departments returns the departments of the club (vos-departments.v1)
// in the order of the core; keys, parents and fee types are dropped.
func (c *Client) Departments(ctx context.Context) ([]Department, error) {
	var doc struct {
		Departments *[]Department `json:"departments"`
	}
	if err := c.get(ctx, "/api/v1/module/departments", &doc); err != nil {
		return nil, err
	}
	if doc.Departments == nil {
		return nil, fmt.Errorf("%w: answer does not fit vos-departments", ErrUnavailable)
	}
	return *doc.Departments, nil
}

// DepartmentIDs returns the IDs of the departments of the club
// (vos-departments.v1).
func (c *Client) DepartmentIDs(ctx context.Context) ([]string, error) {
	deps, err := c.Departments(ctx)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(deps))
	for _, d := range deps {
		ids = append(ids, d.ID)
	}
	return ids, nil
}
