// Package coredir reads the departments, the member register and the
// memberships of the core over the back channel (sdk/kern-erreichen.md):
// GET /api/v1/module/departments (core.departments.read),
// /api/v1/module/register (core.register.read) and
// /api/v1/module/memberships (core.memberships.read), with HTTP Basic of
// the module's client and the pages over next. It keeps only the IDs of
// the fee types and the member pseudonyms, in memory, with the ETag per
// page; names from the register are dropped while decoding, memberships
// are not kept at all.
package coredir

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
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
	etag := ""
	if old != nil {
		etag = old.etag
	}
	body, newTag, notModified, err := c.get(ctx, l.path, cursor, etag)
	if err != nil {
		return page{}, err
	}
	if notModified && old != nil {
		return *old, nil
	}
	ids, next, err := l.decode(body)
	if err != nil {
		return page{}, fmt.Errorf("%w: %s: %w", ErrUnavailable, l.path, err)
	}
	return page{cursor: cursor, etag: newTag, next: next, ids: ids}, nil
}

// get asks the core for one page of path, with If-None-Match etag if it
// is not empty. notModified is a 304 to it.
func (c *Client) get(ctx context.Context, path, cursor, etag string) (body []byte, newTag string, notModified bool, err error) {
	target := strings.TrimRight(c.cfg.CoreURL, "/") + path
	if cursor != "" {
		target += "?cursor=" + url.QueryEscape(cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.SetBasicAuth(c.cfg.ClientID, c.cfg.ClientSecret)
	req.Header.Set("Accept", "application/json")
	if etag != "" {
		req.Header.Set("If-None-Match", etag)
	}
	resp, err := c.cfg.Client.Do(req)
	if err != nil {
		// Without the URL: a cursor may be derived from a pseudonym, and
		// errors reach the log.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, "", false, fmt.Errorf("%w: %s: %w", ErrUnavailable, path, err)
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && etag != "":
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, etag, true, nil
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, "", false, fmt.Errorf("%w: %s answered %d", ErrUnavailable, path, resp.StatusCode)
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, "", false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(body) > maxBody {
		return nil, "", false, fmt.Errorf("%w: %s answer too large", ErrUnavailable, path)
	}
	return body, resp.Header.Get("ETag"), false, nil
}

// RegisterMembers returns the pseudonyms of the register, fetched now
// (with the ETag of each page from last time).
func (c *Client) RegisterMembers(ctx context.Context) (map[string]bool, error) {
	l := &c.members
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := c.refresh(ctx, l); err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(l.ids))
	for id := range l.ids {
		out[id] = true
	}
	return out, nil
}

// Membership is a membership of a member in a department
// (vos-memberships.v1). FeeTypeID and EndedOn are nil without one.
type Membership struct {
	Member       string  `json:"member"`
	DepartmentID string  `json:"department_id"`
	FeeTypeID    *string `json:"fee_type_id"`
	StartedOn    string  `json:"started_on"`
	EndedOn      *string `json:"ended_on"`
}

// membershipsPath is GET /api/v1/module/memberships
// (core.memberships.read).
const membershipsPath = "/api/v1/module/memberships"

// Memberships reads every page of the memberships, fresh for each charge
// run. Unlike the register they are not kept between calls: the
// pseudonyms with their dates live only while the run needs them (record
// memberships_read), so there is no ETag to send.
func (c *Client) Memberships(ctx context.Context) ([]Membership, error) {
	var out []Membership
	cursor := ""
	for i := 0; ; i++ {
		if i == maxPages {
			return nil, fmt.Errorf("%w: more than %d pages", ErrUnavailable, maxPages)
		}
		body, _, _, err := c.get(ctx, membershipsPath, cursor, "")
		if err != nil {
			return nil, err
		}
		page, next, err := decodeMemberships(body)
		if err != nil {
			return nil, fmt.Errorf("%w: %s: %w", ErrUnavailable, membershipsPath, err)
		}
		out = append(out, page...)
		if next == "" {
			return out, nil
		}
		cursor = next
	}
}

var pseudonym = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

func validDay(s string) bool {
	t, err := time.Parse(time.DateOnly, s)
	return err == nil && t.Format(time.DateOnly) == s
}

// decodeMemberships reads a page of vos-memberships.v1 and checks the
// form of every entry.
func decodeMemberships(body []byte) ([]Membership, string, error) {
	var doc struct {
		Memberships *[]Membership `json:"memberships"`
		Next        *string       `json:"next"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", errors.New("not JSON of vos-memberships.v1")
	}
	if doc.Memberships == nil {
		return nil, "", errors.New("no memberships")
	}
	for _, m := range *doc.Memberships {
		switch {
		case !pseudonym.MatchString(m.Member):
			return nil, "", errors.New("membership without pseudonym")
		case m.DepartmentID == "" || len(m.DepartmentID) > 64:
			return nil, "", errors.New("membership without department")
		case m.FeeTypeID != nil && (*m.FeeTypeID == "" || len(*m.FeeTypeID) > 64):
			return nil, "", errors.New("membership with an empty fee type")
		case !validDay(m.StartedOn) || (m.EndedOn != nil && !validDay(*m.EndedOn)):
			return nil, "", errors.New("membership with an invalid day")
		}
	}
	next := ""
	if doc.Next != nil {
		next = *doc.Next
	}
	return *doc.Memberships, next, nil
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
