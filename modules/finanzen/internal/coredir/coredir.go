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
// (RolesOf) it keeps role ID → holders in memory for at most MaxAge and
// revalidates with If-None-Match; role names are dropped. The name of the
// club for the printouts (ClubName) lives in memory alone, as long. Nothing
// is stored, and neither a name nor a holder is logged.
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

// MaxAge is the longest RolesOf answers from the holders it read before.
const MaxAge = 60 * time.Second

// RetryAfter is how long RolesOf answers ErrUnavailable at once after a
// failed fetch, so a core that hangs costs one time limit, not one per
// request.
const RetryAfter = 3 * time.Second

const rolesPath = "/api/v1/module/roles"

// Config wires the client.
type Config struct {
	// CoreURL is VOS_CORE_URL.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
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
	checked time.Time
	// failed is when the last fetch failed; zero after a good one.
	failed time.Time
	// fetching is closed when the running fetch ends; nil if none runs.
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
	return &Client{cfg: cfg}
}

// get decodes the answer 200 of path into v.
func (c *Client) get(ctx context.Context, path string, v any) error {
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
// an answer of the core at most MaxAge old: past it the client asks
// again (with If-None-Match), and if the core does not answer usably it
// returns ErrUnavailable, never older holders, and goes on doing so for
// RetryAfter without asking. A role deleted at the core is no longer in
// the answer. Concurrent calls share one fetch; a call waiting for it
// ends with its ctx.
func (c *Client) RolesOf(ctx context.Context, sub string) (map[string]bool, error) {
	for {
		c.mu.Lock()
		now := c.cfg.Now()
		if c.holders != nil && now.Sub(c.checked) < MaxAge && !now.Before(c.checked) {
			out := map[string]bool{}
			for role, subs := range c.holders {
				if subs[sub] {
					out[role] = true
				}
			}
			c.mu.Unlock()
			return out, nil
		}
		if !c.failed.IsZero() && now.Sub(c.failed) < RetryAfter && !now.Before(c.failed) {
			c.mu.Unlock()
			return nil, fmt.Errorf("%w: failed shortly before", ErrUnavailable)
		}
		if c.fetching != nil {
			done := c.fetching
			c.mu.Unlock()
			select {
			case <-done:
				continue
			case <-ctx.Done():
				return nil, fmt.Errorf("%w: %w", ErrUnavailable, ctx.Err())
			}
		}
		done := make(chan struct{})
		c.fetching = done
		etag := ""
		if c.holders != nil {
			etag = c.etag
		}
		c.mu.Unlock()
		holders, newETag, err := c.fetchHolders(ctx, etag)
		c.mu.Lock()
		switch {
		case err != nil:
			c.holders, c.etag = nil, ""
			// The caller giving up says nothing about the core.
			if ctx.Err() == nil {
				c.failed = c.cfg.Now()
			}
		default:
			if holders != nil {
				c.holders = holders
			}
			c.etag, c.checked, c.failed = newETag, now, time.Time{}
		}
		c.fetching = nil
		close(done)
		c.mu.Unlock()
		if err != nil {
			return nil, err
		}
	}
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
