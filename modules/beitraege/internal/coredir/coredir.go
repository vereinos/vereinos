// Package coredir reads the departments, the member register and the
// memberships of the core over the back channel (sdk/kern-erreichen.md):
// GET /api/v1/module/departments (core.departments.read),
// /api/v1/module/register (core.register.read) and
// /api/v1/module/memberships (core.memberships.read), with HTTP Basic of
// the module's client and the pages over next. It keeps the fee types
// with the names of their departments and of the register only
// pseudonym, given and family name and member number, in memory only,
// with the ETag per page: the pages of the module show the names live
// (GET /api/members, docs/konzept-beitraege.md E2), nothing is written to
// the database or the log. Joining and leaving days and the account are
// dropped while decoding, memberships are not kept at all.
//
// The name of the club (ClubName, GET /api/v1/module/club) only fills
// the creditor name in the setup wizard and a hint; it lives in memory
// for ClubMaxAge and is never logged.
package coredir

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
	"regexp"
	"slices"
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
	// StaleFor is how long after the last successful fetch the cached
	// lists still answer Members and FeeTypes while the core is down
	// (no connection, time limit, 5xx). Past it, or on any other failure
	// (401, 403, an answer that does not fit), the cache is dropped and
	// the caller gets ErrUnavailable.
	StaleFor = 15 * time.Minute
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
	// Logger gets the warnings of ClubName; nil logs nothing.
	Logger *slog.Logger
}

// Client caches the fee types and members of the core. It is safe for
// concurrent use.
type Client struct {
	cfg Config
	now func() time.Time

	feeTypes list
	members  list
	club     clubCache
}

// list is a cached list of IDs read from one or more pages.
type list struct {
	path string
	// paged lists follow next and send cursor.
	paged bool
	// decode reads the entries of one page and the cursor of the next.
	decode func([]byte) (entries []entry, next string, err error)

	mu    sync.Mutex
	ids   map[string]entry
	pages []page
	// fetched is when the cache counts as fetched; ForgetMember resets it.
	fetched time.Time
	// ok is when the core last answered usably; it bounds StaleFor.
	ok time.Time
}

// statusError is an answer of the core with an unexpected status.
type statusError struct {
	path   string
	status int
}

func (e *statusError) Error() string {
	return fmt.Sprintf("%s: %s answered %d", ErrUnavailable, e.path, e.status)
}

func (e *statusError) Unwrap() error { return ErrUnavailable }

// transportError is a request that got no answer: no connection, a time
// limit or a cancelled request.
type transportError struct {
	path string
	err  error
}

func (e *transportError) Error() string {
	return fmt.Sprintf("%s: %s: %s", ErrUnavailable, e.path, e.err)
}

func (e *transportError) Unwrap() []error { return []error{ErrUnavailable, e.err} }

// outage reports whether err means the core is down for a while, so that
// the cache may bridge it: no answer or a 5xx. A 401 or 403 (secret
// rotated, right withdrawn) or an answer outside the contract is not.
func outage(err error) bool {
	var se *statusError
	if errors.As(err, &se) {
		return se.status >= 500
	}
	var te *transportError
	return errors.As(err, &te)
}

// failed handles a refresh error of l: the cache keeps answering during
// an outage of at most StaleFor since the last usable answer, else it is
// dropped. It reports whether the cache may answer.
func (c *Client) failed(l *list, err error) bool {
	if len(l.ids) > 0 && outage(err) && c.now().Sub(l.ok) < StaleFor {
		return true
	}
	l.ids, l.pages, l.fetched, l.ok = nil, nil, time.Time{}, time.Time{}
	return false
}

// entry is an ID of a list with what the pages show of it: a member of
// the register or a fee type.
type entry struct {
	id      string
	member  Member
	feeType FeeType
}

// Member is a member of the register as the pages show it: pseudonym,
// name and member number, nothing else.
type Member struct {
	Member       string  `json:"member"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	MemberNumber *string `json:"member_number"`
}

// FeeType is a fee type of the core with the name of its department.
type FeeType struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	DepartmentID   string `json:"department_id"`
	DepartmentName string `json:"department_name"`
}

// page is one page as last fetched, for If-None-Match.
type page struct {
	cursor, etag, next string
	entries            []entry
}

// New returns a client for cfg.
func New(cfg Config) *Client {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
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
	for i := range l.pages {
		l.pages[i].entries = slices.DeleteFunc(l.pages[i].entries, func(e entry) bool { return e.id == member })
	}
	l.fetched = time.Time{}
}

// Members returns the members of the register by family name, given name
// and pseudonym: from the cache while it is fresh, else fetched again.
// While the core is down (StaleFor), the cache answers if it has
// anything; else ErrUnavailable.
func (c *Client) Members(ctx context.Context) ([]Member, error) {
	entries, err := c.all(ctx, &c.members)
	if err != nil {
		return nil, err
	}
	out := make([]Member, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.member)
	}
	slices.SortFunc(out, func(a, b Member) int {
		return cmp.Or(cmp.Compare(a.FamilyName, b.FamilyName), cmp.Compare(a.GivenName, b.GivenName), cmp.Compare(a.Member, b.Member))
	})
	return out, nil
}

// FeeTypes returns the fee types by department name, name and ID, cached
// like Members.
func (c *Client) FeeTypes(ctx context.Context) ([]FeeType, error) {
	entries, err := c.all(ctx, &c.feeTypes)
	if err != nil {
		return nil, err
	}
	out := make([]FeeType, 0, len(entries))
	for _, e := range entries {
		out = append(out, e.feeType)
	}
	slices.SortFunc(out, func(a, b FeeType) int {
		return cmp.Or(cmp.Compare(a.DepartmentName, b.DepartmentName), cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID))
	})
	return out, nil
}

// all returns every entry of l: the cache while fresh, else fetched; the
// stale cache only as failed allows.
func (c *Client) all(ctx context.Context, l *list) ([]entry, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.ids == nil || c.now().Sub(l.fetched) >= FreshFor {
		if err := c.refresh(ctx, l); err != nil && !c.failed(l, err) {
			return nil, err
		}
	}
	out := make([]entry, 0, len(l.ids))
	for _, e := range l.ids {
		out = append(out, e)
	}
	return out, nil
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
		c.failed(l, err)
		return false, err
	}
	_, ok := l.ids[id]
	return ok, nil
}

// refresh fetches every page of l, each with the ETag it had last time.
func (c *Client) refresh(ctx context.Context, l *list) error {
	var pages []page
	ids := map[string]entry{}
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
		for _, e := range p.entries {
			ids[e.id] = e
		}
		if !l.paged || p.next == "" {
			break
		}
		cursor = p.next
	}
	l.pages, l.ids, l.fetched, l.ok = pages, ids, c.now(), c.now()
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
	entries, next, err := l.decode(body)
	if err != nil {
		return page{}, fmt.Errorf("%w: %s: %w", ErrUnavailable, l.path, err)
	}
	return page{cursor: cursor, etag: newTag, next: next, entries: entries}, nil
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
		return nil, "", false, &transportError{path: path, err: err}
	}
	defer resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusNotModified && etag != "":
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, etag, true, nil
	case resp.StatusCode != http.StatusOK:
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxBody))
		return nil, "", false, &statusError{path: path, status: resp.StatusCode}
	}
	body, err = io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, "", false, &transportError{path: path, err: err}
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
		c.failed(l, err)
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

func decodeFeeTypes(body []byte) ([]entry, string, error) {
	var doc struct {
		Departments []struct {
			ID   string `json:"id"`
			Name string `json:"name"`
		} `json:"departments"`
		FeeTypes *[]struct {
			ID           string `json:"id"`
			DepartmentID string `json:"department_id"`
			Name         string `json:"name"`
		} `json:"fee_types"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", errors.New("not JSON of vos-departments.v1")
	}
	if doc.FeeTypes == nil {
		return nil, "", errors.New("no fee_types")
	}
	departments := map[string]string{}
	for _, d := range doc.Departments {
		departments[d.ID] = d.Name
	}
	out := make([]entry, 0, len(*doc.FeeTypes))
	for _, f := range *doc.FeeTypes {
		if f.ID == "" {
			return nil, "", errors.New("fee type without id")
		}
		out = append(out, entry{id: f.ID, feeType: FeeType{ID: f.ID, Name: f.Name, DepartmentID: f.DepartmentID, DepartmentName: departments[f.DepartmentID]}})
	}
	return out, "", nil
}

// decodeMembers reads a page of the register: pseudonym, names and
// member number. The struct has no field for the days of joining and
// leaving or the account, so they never reach memory beyond the raw body.
func decodeMembers(body []byte) ([]entry, string, error) {
	var doc struct {
		Members *[]Member `json:"members"`
		Next    *string   `json:"next"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return nil, "", errors.New("not JSON of vos-register.v1")
	}
	if doc.Members == nil {
		return nil, "", errors.New("no members")
	}
	out := make([]entry, 0, len(*doc.Members))
	for _, m := range *doc.Members {
		if m.Member == "" {
			return nil, "", errors.New("member without pseudonym")
		}
		out = append(out, entry{id: m.Member, member: m})
	}
	next := ""
	if doc.Next != nil {
		next = *doc.Next
	}
	return out, next, nil
}
