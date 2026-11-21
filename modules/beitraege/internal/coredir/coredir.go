// Package coredir reads the departments and the member register of the
// core over the back channel (sdk/kern-erreichen.md): GET
// /api/v1/module/departments (core.departments.read) and
// /api/v1/module/register (core.register.read), with HTTP Basic of the
// module's client, ETag per page and the pages of the register over next.
// It keeps only the IDs of the fee types and the member pseudonyms, in
// memory; names from the register are dropped while decoding.
package coredir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// ErrUnavailable means the core did not answer usably: no connection, a
// status other than 200 or 304, or a body that does not fit the contract.
var ErrUnavailable = errors.New("coredir: core unavailable")

const (
	// FreshFor is how long a fetched list counts without asking the core
	// again (sdk/kern-erreichen.md: at most every 5 minutes, or when
	// needed; writes are rare, so "when needed" is at most every 30 s).
	FreshFor = 30 * time.Second
	// RetryAfter is how long an ID missing from a list counts as missing
	// before the core is asked again.
	RetryAfter = 2 * time.Second
	// maxBody bounds an answer of the core (1 000 members per page).
	maxBody = 4 << 20
	// maxPages bounds the pages of the register (100 000 members).
	maxPages = 100
)

// Config wires the client.
type Config struct {
	// CoreURL is VOS_CORE_URL.
	CoreURL      string
	ClientID     string
	ClientSecret string
	// Client must have time limits.
	Client *http.Client
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Client caches the fee types and members of the core. It is safe for
// concurrent use.
type Client struct {
	cfg Config
	now func() time.Time

	feeTypes list
	members  list
}

// list is a cached list of IDs read from one or more pages.
type list struct {
	path string
	// paged lists follow next and send cursor.
	paged bool
	// decode reads the IDs of one page and the cursor of the next.
	decode func([]byte) (ids []string, next string, err error)

	mu      sync.Mutex
	ids     map[string]struct{}
	pages   []page
	fetched time.Time
}

// page is one page as last fetched, for If-None-Match.
type page struct {
	cursor, etag, next string
	ids                []string
}

// New returns a client for cfg.
func New(cfg Config) *Client {
	c := &Client{cfg: cfg, now: cfg.Now}
	if c.now == nil {
		c.now = time.Now
	}
	c.feeTypes = list{path: "/api/v1/module/departments", decode: decodeFeeTypes}
	c.members = list{path: "/api/v1/module/register", paged: true, decode: decodeMembers}
	return c
}

// FeeTypeKnown reports whether the core has the fee type id.
func (c *Client) FeeTypeKnown(ctx context.Context, id string) (bool, error) {
	return c.known(ctx, &c.feeTypes, id)
}

// MembersKnown reports whether every one of ids is a member in the
// register of the core.
func (c *Client) MembersKnown(ctx context.Context, ids ...string) (bool, error) {
	for _, id := range ids {
		ok, err := c.known(ctx, &c.members, id)
		if err != nil || !ok {
			return false, err
		}
	}
	return true, nil
}

// ForgetMember drops member from the cache and marks the register stale,
// so the next check asks the core. /vos/erase calls it: an erased member
// must not be written again from a cached confirmation.
func (c *Client) ForgetMember(member string) {
	l := &c.members
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.ids, member)
	l.fetched = time.Time{}
}

// known answers from the cached list while it is fresh and has id; else it
// fetches the list again, but not more often than RetryAfter for an ID
// that is missing.
func (c *Client) known(ctx context.Context, l *list, id string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	age := c.now().Sub(l.fetched)
	if l.ids != nil && age < FreshFor {
		if _, ok := l.ids[id]; ok || age < RetryAfter {
			return ok, nil
		}
	}
	if err := c.refresh(ctx, l); err != nil {
		return false, err
	}
	_, ok := l.ids[id]
	return ok, nil
}

// refresh fetches every page of l, each with the ETag it had last time.
func (c *Client) refresh(ctx context.Context, l *list) error {
	var pages []page
	ids := map[string]struct{}{}
	cursor := ""
	for i := 0; ; i++ {
		if i == maxPages {
			return fmt.Errorf("%w: more than %d pages", ErrUnavailable, maxPages)
		}
		var old *page
		if i < len(l.pages) && l.pages[i].cursor == cursor {
			old = &l.pages[i]
		}
		p, err := c.fetch(ctx, l, cursor, old)
		if err != nil {
			return err
		}
		pages = append(pages, p)
		for _, id := range p.ids {
			ids[id] = struct{}{}
		}
		if !l.paged || p.next == "" {
			break
		}
		cursor = p.next
	}
	l.pages, l.ids, l.fetched = pages, ids, c.now()
	return nil
}

func (c *Client) fetch(ctx context.Context, l *list, cursor string, old *page) (page, error) {
	target := strings.TrimRight(c.cfg.CoreURL, "/") + l.path
	if cursor != "" {
		target += "?cursor=" + url.QueryEscape(cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return page{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Accept", "application/json")
	if old != nil && old.etag != "" {
		req.Header.Set("If-None-Match", old.etag)
	}
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		// Without the URL: a cursor of the register may be derived from a
		// pseudonym, and errors reach the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return page{}, fmt.Errorf("%w: %s: %w", ErrUnavailable, l.path, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && old != nil:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return *old, nil
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return page{}, fmt.Errorf("%w: %s answered %d", ErrUnavailable, l.path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return page{}, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(body) > maxBody {
		return page{}, fmt.Errorf("%w: %s answer too large", ErrUnavailable, l.path)
	}
	ids, next, err := l.decode(body)
	if err != nil {
		return page{}, fmt.Errorf("%w: %s: %w", ErrUnavailable, l.path, err)
	}
	return page{cursor: cursor, etag: resp.Header.Get("ETag"), next: next, ids: ids}, nil
}

func decodeFeeTypes(body []byte) ([]string, string, error) {
	var doc struct {
		FeeTypes *[]struct {
			ID string `json:"id"`
		} `json:"fee_types"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", errors.New("not JSON of vos-departments.v1")
	}
	if doc.FeeTypes == nil {
		return nil, "", errors.New("no fee_types")
	}
	ids := make([]string, 0, len(*doc.FeeTypes))
	for _, f := range *doc.FeeTypes {
		if f.ID == "" {
			return nil, "", errors.New("fee type without id")
		}
		ids = append(ids, f.ID)
	}
	return ids, "", nil
}

// decodeMembers reads the pseudonyms of a page of the register; the
// struct has no field for names, numbers or dates, so they never reach
// memory beyond the raw body.
func decodeMembers(body []byte) ([]string, string, error) {
	var doc struct {
		Members *[]struct {
			Member string `json:"member"`
		} `json:"members"`
		Next *string `json:"next"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", errors.New("not JSON of vos-register.v1")
	}
	if doc.Members == nil {
		return nil, "", errors.New("no members")
	}
	ids := make([]string, 0, len(*doc.Members))
	for _, m := range *doc.Members {
		if m.Member == "" {
			return nil, "", errors.New("member without pseudonym")
		}
		ids = append(ids, m.Member)
	}
	next := ""
	if doc.Next != nil {
		next = *doc.Next
	}
	return ids, next, nil
}
