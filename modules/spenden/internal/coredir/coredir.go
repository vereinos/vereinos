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
// they answer only from a register fetched at most FreshFor ago (counted
// from the start of that fetch) and never bridge an outage; Members does,
// up to StaleFor. MemberKnown answers from a fresh register only, too.
//
// Every request to the core is bounded by Config.Timeout (CoreTimeout,
// 3 s), a whole fetch of the register over all its pages by
// RegisterTimeout (10 s), ClubName by ClubTimeout: far below the time
// limits of the HTTP client, so a core that hangs delays a request by at
// most that long. Concurrent calls share one fetch of the register, and
// after a failed one the core is not asked for FailRetryAfter (3 s).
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
	"runtime/debug"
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
	// core again, from the start of the fetch that read it.
	FreshFor = 30 * time.Second
	// StaleFor is how long after the last usable answer the cached
	// register still answers Members while the core is down (no
	// connection, time limit, 5xx), and how long it is kept in memory at
	// all. On any other failure (401, 403, an answer that does not fit)
	// it is dropped at once.
	StaleFor = 15 * time.Minute
	// RetryAfter is how long a pseudonym missing from the register counts
	// as missing before the core is asked again.
	RetryAfter = 2 * time.Second
	// CoreTimeout is the longest one request asks the core (roles, a page
	// of the register, a batch of addresses). The core runs on the same
	// machine and answers within milliseconds; 3 s leaves room for load
	// on small hardware, stays below the patience of a person and below
	// the 10/15 s of the HTTP client.
	CoreTimeout = 3 * time.Second
	// RegisterTimeout bounds one fetch of the register over all its
	// pages, so a core that answers slowly page by page does not bind it
	// for long. A fetch that its callers gave up on lives no longer.
	RegisterTimeout = 10 * time.Second
	// FailRetryAfter is how long after a failed fetch of the register,
	// counted from its end, the core is not asked for it: a core that
	// hangs costs one time limit, not one per request.
	FailRetryAfter = 3 * time.Second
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
	// Timeout bounds each request to the core; 0 is CoreTimeout. Only
	// tests set less.
	Timeout time.Duration
	// AddressesTimeout bounds one call of Addresses; 0 is
	// AddressesTimeout. Only tests set less.
	AddressesTimeout time.Duration
	// Now is the clock; nil is time.Now.
	Now func() time.Time
	// Logger gets the warnings of ClubName and a panic of a fetch of the
	// register; nil logs nothing.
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

// register is the register as one fetch read it.
type register struct {
	pages   []page
	members map[string]Member
	// subs maps an account to its member; "" is an account of more than
	// one member.
	subs map[string]string
	// accounts are the members with an account.
	accounts map[string]bool
}

// Client asks the core for its roles and caches its register. It is safe
// for concurrent use.
type Client struct {
	cfg Config
	now func() time.Time

	// mu guards the fields below; it is never held during a request to
	// the core.
	mu sync.Mutex
	register
	club clubCache
	// fetched is the start of the fetch that read the cache; ForgetMember
	// resets it.
	fetched time.Time
	// ok is the start of the last fetch the core answered usably; it
	// bounds StaleFor.
	ok time.Time
	// drop clears the cache StaleFor after the last usable answer, even
	// when nobody asks; gen tells it whether a newer answer came since.
	drop *time.Timer
	gen  uint64
	// fetching is closed when the running fetch of the register ends; nil
	// if none runs.
	fetching chan struct{}
	// failedAt is the end of the last fetch if it failed; zero after a
	// good one.
	failedAt time.Time
	// epoch counts ForgetMember: a fetch that started in an older epoch
	// may not write its result.
	epoch uint64
}

// New returns a client.
func New(cfg Config) *Client {
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = CoreTimeout
	}
	if cfg.AddressesTimeout <= 0 {
		cfg.AddressesTimeout = AddressesTimeout
	}
	c := &Client{cfg: cfg, now: cfg.Now}
	if c.now == nil {
		c.now = time.Now
	}
	return c
}

// RoleKnown reports whether the club has a role with the ID id. It asks
// the core afresh, for at most Config.Timeout.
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
	if !c.freshLocked(c.now()) {
		c.awaitLocked(ctx)
		if now := c.now(); !c.freshLocked(now) && !c.bridgeLocked(now) {
			return nil, fmt.Errorf("%w: register not read", ErrUnavailable)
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
// missing. If that fetch fails or is not tried (FailRetryAfter), a fresh
// cache still answers, as it does for every other method; it never
// bridges an outage.
func (c *Client) MemberKnown(ctx context.Context, member string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	if c.freshLocked(now) {
		if _, ok := c.members[member]; ok || now.Sub(c.fetched) < RetryAfter {
			return ok, nil
		}
	}
	if err := c.freshenAfterLocked(ctx); err != nil {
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
	if err := c.freshenLocked(ctx); err != nil {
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
	if err := c.freshenLocked(ctx); err != nil {
		return false, err
	}
	return c.accounts[member], nil
}

// freshenLocked waits for a fetch unless the cache is fresh, and returns
// ErrUnavailable if it is not fresh then; c.mu is held.
func (c *Client) freshenLocked(ctx context.Context) error {
	if c.freshLocked(c.now()) {
		return nil
	}
	return c.freshenAfterLocked(ctx)
}

// freshenAfterLocked waits for a fetch, even if the cache is fresh, and
// returns ErrUnavailable if it is not fresh then; c.mu is held.
func (c *Client) freshenAfterLocked(ctx context.Context) error {
	c.awaitLocked(ctx)
	if !c.freshLocked(c.now()) {
		return fmt.Errorf("%w: register not read", ErrUnavailable)
	}
	return nil
}

// freshLocked reports whether the cache was fetched at most FreshFor
// before now; c.mu is held.
func (c *Client) freshLocked(now time.Time) bool {
	return c.members != nil && now.Sub(c.fetched) < FreshFor && !now.Before(c.fetched)
}

// bridgeLocked reports whether the cache may answer Members while the
// core is down: a failure of the kind outage keeps it, any other drops
// it; c.mu is held.
func (c *Client) bridgeLocked(now time.Time) bool {
	return len(c.members) > 0 && now.Sub(c.ok) < StaleFor
}

// awaitLocked joins the running fetch of the register or starts one and
// waits for it or for ctx, with c.mu released meanwhile. Within
// FailRetryAfter of a failed fetch it does not ask the core and reports
// false. c.mu is held on entry and on return.
func (c *Client) awaitLocked(ctx context.Context) bool {
	now := c.now()
	done := c.fetching
	if done == nil {
		if !c.failedAt.IsZero() && now.Sub(c.failedAt) < FailRetryAfter && !now.Before(c.failedAt) {
			return false
		}
		done = make(chan struct{})
		c.fetching = done
		go c.refreshRegister(context.WithoutCancel(ctx), done, c.pages, c.epoch, now)
	}
	c.mu.Unlock()
	defer c.mu.Lock()
	select {
	case <-done:
	case <-ctx.Done():
	}
	return true
}

// ForgetMember drops the cache, so the next check reads the register
// afresh without ETags, and the result of a fetch that runs now.
// /vos/erase calls it: an erased member must not be entered again from a
// cached confirmation or a fetch that started before, and a page kept
// for a 304 must not lose or keep it wrongly.
func (c *Client) ForgetMember(string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epoch++
	c.clear()
}

// clear drops the cache; c.mu is held.
func (c *Client) clear() {
	c.register, c.fetched, c.ok = register{}, time.Time{}, time.Time{}
	if c.drop != nil {
		c.drop.Stop()
		c.drop = nil
	}
}

// failed handles a failed fetch: the cache keeps answering Members during
// an outage of at most StaleFor since the last usable answer, else it is
// dropped. c.mu is held.
func (c *Client) failed(err error) {
	if !outage(err) || !c.bridgeLocked(c.now()) {
		c.clear()
	}
}

// refreshRegister is the one running fetch of the register, started at
// start in epoch with the pages of before for their ETags. It runs for
// at most RegisterTimeout whatever its callers do. In every path, a
// panic included, it sets the state, clears c.fetching and closes done.
// A panic counts as a failure and is not passed on: in this goroutine it
// would end the whole module.
func (c *Client) refreshRegister(ctx context.Context, done chan struct{}, old []page, epoch uint64, start time.Time) {
	var reg register
	err := fmt.Errorf("%w: register fetch panicked", ErrUnavailable)
	defer func() {
		if p := recover(); p != nil {
			// Type and stack, not the value: the value could hold data of
			// the answer, a stack holds function names and machine words
			// but no contents.
			c.cfg.Logger.ErrorContext(ctx, "coredir: the register fetch panicked",
				"type", fmt.Sprintf("%T", p), "stack", string(debug.Stack()))
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case epoch != c.epoch:
			// ForgetMember came meanwhile: the result may hold the erased
			// member, and the next call fetches afresh. A failure is
			// dropped too: failedAt, and with it the pause, stays as it
			// was.
		case err != nil:
			c.failed(err)
			c.failedAt = c.now()
		default:
			c.store(reg, start)
		}
		c.fetching = nil
		close(done)
	}()
	ctx, cancel := context.WithTimeout(ctx, RegisterTimeout)
	defer cancel()
	reg, err = c.fetchRegister(ctx, old)
}

// store makes reg, fetched at start, the cache; c.mu is held.
func (c *Client) store(reg register, start time.Time) {
	c.register, c.fetched, c.ok, c.failedAt = reg, start, start, time.Time{}
	c.gen++
	gen := c.gen
	if c.drop != nil {
		c.drop.Stop()
	}
	c.drop = time.AfterFunc(StaleFor, func() { c.expire(gen) })
}

// fetchRegister fetches every page of the register, each with the ETag
// it had in old.
func (c *Client) fetchRegister(ctx context.Context, old []page) (register, error) {
	reg := register{members: map[string]Member{}, subs: map[string]string{}, accounts: map[string]bool{}}
	cursor := ""
	for i := 0; ; i++ {
		if i == maxPages {
			return register{}, fmt.Errorf("%w: more than %d pages", ErrUnavailable, maxPages)
		}
		var prev *page
		if i < len(old) && old[i].cursor == cursor {
			prev = &old[i]
		}
		p, err := c.fetch(ctx, cursor, prev)
		if err != nil {
			return register{}, err
		}
		reg.pages = append(reg.pages, p)
		for _, m := range p.members {
			reg.members[m.Member] = m
		}
		for sub, m := range p.subs {
			if have, seen := reg.subs[sub]; seen && have != m {
				m = ""
			}
			reg.subs[sub] = m
		}
		for m := range p.accounts {
			reg.accounts[m] = true
		}
		if p.next == "" {
			return reg, nil
		}
		cursor = p.next
	}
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

// get asks the core for path (one page from cursor) for at most
// Config.Timeout, with If-None-Match etag if it is not empty. notModified
// is a 304 to it.
func (c *Client) get(ctx context.Context, path, cursor, etag string) (body []byte, newTag string, notModified bool, err error) {
	ctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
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
