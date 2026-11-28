// Package coredir reads the role directory and the member register of the
// core over the back channel with HTTP Basic of the module's client
// (sdk/kern-erreichen.md): GET /api/v1/module/roles (core.roles.read) and
// GET /api/v1/module/register (core.register.read).
//
// The roles are asked afresh each time and nothing of them is kept: the
// module checks settings.notify_role only when the club data are saved.
//
// Of the register it keeps pseudonym, given and family name and member
// number per member, in memory only, with the ETag per page: the module
// checks that a pseudonym belongs to a member and shows the names for
// choosing one (GET /api/members). Besides it keeps which account (sub)
// belongs to which member, so that a member sees their own donations
// ("Meine Spenden", MemberOfSub); an account named by more than one
// member counts as none. Of every member it keeps whether it has an
// account at all (AccountOf), for the mail "receipt ready". Joining and
// leaving days are dropped while decoding. Nothing of it is written to
// the database or the log, and the cache is dropped at the latest
// StaleFor after the last usable answer of the core.
//
// MemberOfSub and AccountOf decide who sees or is sent personal data, so
// they answer only from a register at most FreshFor old and never bridge
// an outage; Members and MemberKnown do, up to StaleFor.
//
// The name of the club (ClubName, GET /api/v1/module/club) only fills
// the field of the setup wizard and a hint; it lives in memory for
// ClubMaxAge and is never logged.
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
	"slices"
	"strings"
	"sync"
	"time"
)

// ErrUnavailable means the core did not answer usably: no connection, a
// status other than 200 (or 304 for the register), or a body that does
// not fit the contract.
var ErrUnavailable = errors.New("coredir: core unavailable")

const (
	// FreshFor is how long the fetched register counts without asking the
	// core again.
	FreshFor = 30 * time.Second
	// StaleFor is how long after the last usable answer the cached
	// register still answers while the core is down (no connection, time
	// limit, 5xx), and how long it is kept in memory at all. On any other
	// failure (401, 403, an answer that does not fit) it is dropped at
	// once.
	StaleFor = 15 * time.Minute
	// RetryAfter is how long a pseudonym missing from the register counts
	// as missing before the core is asked again.
	RetryAfter = 2 * time.Second
	// maxBody bounds an answer of the core (1 000 members per page).
	maxBody = 4 << 20
	// maxPages bounds the pages of the register (100 000 members).
	maxPages = 100

	rolesPath    = "/api/v1/module/roles"
	registerPath = "/api/v1/module/register"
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

// Member is a member of the register: pseudonym, names and member number,
// nothing else.
type Member struct {
	Member       string  `json:"member"`
	GivenName    string  `json:"given_name"`
	FamilyName   string  `json:"family_name"`
	MemberNumber *string `json:"member_number"`
}

// page is one page of the register as last fetched, for If-None-Match.
type page struct {
	cursor, etag, next string
	members            []Member
	// subs maps the accounts of the page to their member; "" is an account
	// of more than one member.
	subs map[string]string
	// accounts are the members of the page with an account.
	accounts map[string]bool
}

// Client asks the core for its roles and caches its register. It is safe
// for concurrent use.
type Client struct {
	cfg Config
	now func() time.Time

	mu      sync.Mutex
	members map[string]Member
	// subs maps an account to its member; "" is an account of more than
	// one member.
	subs map[string]string
	// accounts are the members with an account.
	accounts map[string]bool
	pages    []page
	club     clubCache
	// fetched is when the cache counts as fetched; ForgetMember resets it.
	fetched time.Time
	// ok is when the core last answered usably; it bounds StaleFor.
	ok time.Time
	// drop clears the cache StaleFor after the last usable answer, even
	// when nobody asks; gen tells it whether a newer answer came since.
	drop *time.Timer
	gen  uint64
}

// New returns a client.
func New(cfg Config) *Client {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	c := &Client{cfg: cfg, now: cfg.Now}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// RoleKnown reports whether the club has a role with the ID id.
func (c *Client) RoleKnown(ctx context.Context, id string) (bool, error) {
	body, _, _, err := c.get(ctx, rolesPath, "", "")
	if err != nil {
		return false, err
	}
	var doc struct {
		Roles *[]struct {
			ID string `json:"id"`
		} `json:"roles"`
	}
	if err := json.Unmarshal(body, &doc); err != nil || doc.Roles == nil {
		return false, fmt.Errorf("%w: answer does not fit vos-roles", ErrUnavailable)
	}
	for _, r := range *doc.Roles {
		if r.ID == id {
			return true, nil
		}
	}
	return false, nil
}

// Members returns the members of the register by family name, given name
// and pseudonym: from the cache while it is fresh, else fetched again.
// While the core is down (StaleFor), the cache answers if it has
// anything; else ErrUnavailable.
func (c *Client) Members(ctx context.Context) ([]Member, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.members == nil || c.now().Sub(c.fetched) >= FreshFor {
		if err := c.refresh(ctx); err != nil && !c.failed(err) {
			return nil, err
		}
	}
	out := make([]Member, 0, len(c.members))
	for _, m := range c.members {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b Member) int {
		return cmp.Or(cmp.Compare(a.FamilyName, b.FamilyName), cmp.Compare(a.GivenName, b.GivenName), cmp.Compare(a.Member, b.Member))
	})
	return out, nil
}

// MemberKnown reports whether member is a pseudonym of the register. It
// answers from the cache while it is fresh and has member; else it asks
// the core, but not more often than RetryAfter for a pseudonym that is
// missing.
func (c *Client) MemberKnown(ctx context.Context, member string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	age := c.now().Sub(c.fetched)
	if c.members != nil && age < FreshFor {
		if _, ok := c.members[member]; ok || age < RetryAfter {
			return ok, nil
		}
	}
	if err := c.refresh(ctx); err != nil {
		c.failed(err)
		return false, err
	}
	_, ok := c.members[member]
	return ok, nil
}

// MemberOfSub returns the member whose account is sub, with ok false if
// there is none or more than one. It answers from the cache while it is
// fresh, else from the register fetched again; if that fails,
// ErrUnavailable, never the older cache.
func (c *Client) MemberOfSub(ctx context.Context, sub string) (member string, ok bool, err error) {
	if sub == "" {
		return "", false, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.fresh(ctx); err != nil {
		return "", false, err
	}
	member = c.subs[sub]
	return member, member != "", nil
}

// AccountOf reports whether member is in the register and has an
// account; a member without one or no longer in the register is false.
// Like MemberOfSub it answers only from a fresh register.
func (c *Client) AccountOf(ctx context.Context, member string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err := c.fresh(ctx); err != nil {
		return false, err
	}
	return c.accounts[member], nil
}

// fresh fetches the register unless the cache is at most FreshFor old;
// c.mu is held. A failure keeps the cache for Members as failed says, but
// is returned.
func (c *Client) fresh(ctx context.Context) error {
	if c.members != nil && c.now().Sub(c.fetched) < FreshFor {
		return nil
	}
	if err := c.refresh(ctx); err != nil {
		c.failed(err)
		return err
	}
	return nil
}

// ForgetMember drops the cache, so the next check reads the register
// afresh without ETags. /vos/erase calls it: an erased member must not be
// entered again from a cached confirmation, and a page kept for a 304
// must not lose or keep it wrongly.
func (c *Client) ForgetMember(string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.clear()
}

// clear drops the cache; c.mu is held.
func (c *Client) clear() {
	c.members, c.subs, c.accounts, c.pages, c.fetched, c.ok = nil, nil, nil, nil, time.Time{}, time.Time{}
	if c.drop != nil {
		c.drop.Stop()
		c.drop = nil
	}
}

// failed handles a refresh error: the cache keeps answering during an
// outage of at most StaleFor since the last usable answer, else it is
// dropped. It reports whether the cache may answer.
func (c *Client) failed(err error) bool {
	if len(c.members) > 0 && outage(err) && c.now().Sub(c.ok) < StaleFor {
		return true
	}
	c.clear()
	return false
}

// refresh fetches every page of the register, each with the ETag it had
// last time; c.mu is held.
func (c *Client) refresh(ctx context.Context) error {
	var pages []page
	members := map[string]Member{}
	subs := map[string]string{}
	accounts := map[string]bool{}
	cursor := ""
	for i := 0; ; i++ {
		if i == maxPages {
			return fmt.Errorf("%w: more than %d pages", ErrUnavailable, maxPages)
		}
		var old *page
		if i < len(c.pages) && c.pages[i].cursor == cursor {
			old = &c.pages[i]
		}
		p, err := c.fetch(ctx, cursor, old)
		if err != nil {
			return err
		}
		pages = append(pages, p)
		for _, m := range p.members {
			members[m.Member] = m
		}
		for sub, m := range p.subs {
			if have, seen := subs[sub]; seen && have != m {
				m = ""
			}
			subs[sub] = m
		}
		for m := range p.accounts {
			accounts[m] = true
		}
		if p.next == "" {
			break
		}
		cursor = p.next
	}
	c.pages, c.members, c.subs, c.accounts, c.fetched, c.ok = pages, members, subs, accounts, c.now(), c.now()
	c.gen++
	gen := c.gen
	if c.drop != nil {
		c.drop.Stop()
	}
	c.drop = time.AfterFunc(StaleFor, func() { c.expire(gen) })
	return nil
}

// expire drops the cache unless the core answered again after the
// answer gen.
func (c *Client) expire(gen uint64) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.gen == gen {
		c.clear()
	}
}

func (c *Client) fetch(ctx context.Context, cursor string, old *page) (page, error) {
	etag := ""
	if old != nil {
		etag = old.etag
	}
	body, newTag, notModified, err := c.get(ctx, registerPath, cursor, etag)
	if err != nil {
		return page{}, err
	}
	if notModified && old != nil {
		return *old, nil
	}
	p, err := decodeMembers(body)
	if err != nil {
		return page{}, fmt.Errorf("%w: %s: %w", ErrUnavailable, registerPath, err)
	}
	p.cursor, p.etag = cursor, newTag
	return p, nil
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

// get asks the core for path (one page from cursor), with If-None-Match
// etag if it is not empty. notModified is a 304 to it.
func (c *Client) get(ctx context.Context, path, cursor, etag string) (body []byte, newTag string, notModified bool, err error) {
	target := strings.TrimRight(c.cfg.CoreURL, "/") + path
	if cursor != "" {
		target += "?cursor=" + url.QueryEscape(cursor)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, "", false, fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Accept", "application/json")
	// Like at the token endpoint: id and secret form-encoded before Basic.
	req.SetBasicAuth(url.QueryEscape(c.cfg.ClientID), url.QueryEscape(c.cfg.ClientSecret))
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

// decodeMembers reads a page of the register: its members, which account
// belongs to which member ("" for an account of more than one), which
// members have an account and the cursor of the next page. Member has no
// field for the days of joining and leaving or the account, so they never
// reach a caller of Members.
func decodeMembers(body []byte) (page, error) {
	var doc struct {
		Members *[]struct {
			Member
			Sub *string `json:"sub"`
		} `json:"members"`
		Next *string `json:"next"`
	}
	if err := json.Unmarshal(body, &doc); err != nil {
		return page{}, errors.New("not JSON of vos-register.v1")
	}
	if doc.Members == nil {
		return page{}, errors.New("no members")
	}
	p := page{members: make([]Member, 0, len(*doc.Members)), subs: map[string]string{}, accounts: map[string]bool{}}
	for _, e := range *doc.Members {
		if e.Member.Member == "" {
			return page{}, errors.New("member without pseudonym")
		}
		p.members = append(p.members, e.Member)
		if e.Sub == nil || *e.Sub == "" {
			continue
		}
		p.accounts[e.Member.Member] = true
		if have, seen := p.subs[*e.Sub]; seen && have != e.Member.Member {
			p.subs[*e.Sub] = ""
		} else {
			p.subs[*e.Sub] = e.Member.Member
		}
	}
	if doc.Next != nil {
		p.next = *doc.Next
	}
	return p, nil
}
