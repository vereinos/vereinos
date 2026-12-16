// Package topbar serves GET /api/v1/topbar, the data of the shared top bar
// <vos-topbar> (sdk/topbar.md, contract sdk/contracts/topbar.v1.json):
// display name and chosen language of the signed-in account, the module
// surfaces the account
// may see, the pages of the modules for every member ("For me"), the link
// to the administration area if the account holds an administration right,
// and the counters of notifications, inbox and chat.
//
// The bar runs on module hosts as well, so this endpoint, and only this
// one, answers CORS requests with credentials from the origins of the
// module hosts the ingress serves. The origin is never mirrored: it must
// equal one of those origins after normalization.
package topbar

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/menugroup"
)

// Prefix is where the handler is mounted.
const Prefix = "/api/v1/topbar"

// CounterTimeout is how long one counter may take before its key is left
// out of the answer.
const CounterTimeout = 300 * time.Millisecond

// Counter keys the bar knows. Other keys are a programming error.
const (
	KeyNotifications = "notifications"
	KeyInbox         = "inbox"
	KeyChat          = "chat"
)

var allowedKeys = []string{KeyNotifications, KeyInbox, KeyChat}

// ErrHidden is what a Counter returns when there is no button for the
// account: no module provides the key, it has no address or the account
// may not see it. The key is left out of the answer without a log line.
var ErrHidden = errors.New("topbar: counter hidden")

// Count is what a counter reports for one account.
type Count struct {
	// Unread is the number of unread items; negative values count as 0.
	Unread int `json:"unread"`
	// URL is where the button of the counter leads (absolute http(s) URL).
	URL string `json:"url"`
}

// Counter fills one button of the bar (notifications, inbox or chat).
// Count must honour ctx: after CounterTimeout its answer is dropped. It
// returns ErrHidden (possibly wrapped) when the account gets no button.
type Counter interface {
	Key() string
	Count(ctx context.Context, accountID string) (Count, error)
}

// Module is one module surface the ingress serves.
type Module struct {
	ID string
	// Name is the name of the manifest by language ("de", "en", …).
	Name map[string]string
	// URL is where the surface opens (ingress.ModuleURL).
	URL string
	// Rights and GuestRights are provides.rights and provides.guest_rights
	// of the stored manifest, the one the administration agreed to; who
	// sees the module decides access.ModuleVisible.
	Rights      []string
	GuestRights []string
	// Group is provides.group of the stored manifest: pages of the module
	// under a menu group of the core (package menugroup), or nil.
	Group *manifest.GroupProvides
	// SelfService is provides.self_service of the stored manifest: the page
	// of the module for every member with an account, or nil. Who sees it
	// decides access.SelfServiceVisible.
	SelfService *manifest.SelfService
}

// Accounts tells display name and language of an account.
type Accounts interface {
	// Account reads both in one query. It returns
	// access.ErrUnauthenticated (possibly wrapped) if the account no longer
	// exists.
	Account(ctx context.Context, accountID string) (Account, error)
}

// Rights tells whether an account holds a right, whether it is a guest
// and whether it has a member (roles.Service).
type Rights interface {
	access.ModuleViewer
	HasMember(ctx context.Context, accountID string) (bool, error)
}

// Limits of the memory of the scoped administration check (Handler.admin).
// A right taken away keeps the tile at most ScopeCacheTTL longer; the tile
// only shows the way, every page checks its own right.
const (
	ScopeCacheTTL = 30 * time.Second
	ScopeCacheMax = 1000
)

// Options configures NewHandler.
type Options struct {
	// CoreURL is public_url; the answer carries its origin as coreUrl.
	CoreURL string
	// AdminURL is where the administration area of the core opens
	// (<public_url>/verwaltung). The answer carries it as admin.url for
	// accounts that hold at least one of access.AdminRights, or one of
	// access.ScopedAdminRights for some department (Rights is an
	// access.Scoper); empty leaves
	// the field out for everyone.
	AdminURL string
	// Modules are the modules of the app grid, unless Current is set:
	// then the handler asks it at every request, for modules installed or
	// removed while the core runs.
	Modules    []Module
	Current    func() *ModuleSet
	Identifier access.Identifier
	Accounts   Accounts
	Rights     Rights
	Logger     *slog.Logger
	// CounterTimeout replaces the package default; tests shorten it.
	CounterTimeout time.Duration
	// Now replaces time.Now; tests move the clock.
	Now func() time.Time
}

// Handler answers GET /api/v1/topbar. Register counters before serving.
type Handler struct {
	coreURL  string
	adminURL string
	modules  func() *ModuleSet
	id       access.Identifier
	accounts Accounts
	rights   Rights
	log      *slog.Logger
	timeout  time.Duration

	mu       sync.RWMutex
	counters []keyedCounter

	now     func() time.Time
	scopeMu sync.Mutex
	// scoped remembers per account whether it holds one of
	// access.ScopedAdminRights for some department, and since when.
	scoped map[string]scopedEntry
}

type scopedEntry struct {
	tile bool
	at   time.Time
}

// keyedCounter keeps the key Register checked, so Key is called only once.
type keyedCounter struct {
	key string
	c   Counter
}

// NewHandler builds the handler. Modules are sorted by their German name
// (English, then the ID if there is none).
func NewHandler(opts Options) (*Handler, error) {
	if opts.Identifier == nil || opts.Accounts == nil || opts.Rights == nil {
		return nil, errors.New("topbar: identifier, accounts and rights are required")
	}
	core, err := origin(opts.CoreURL)
	if err != nil {
		return nil, fmt.Errorf("topbar: public URL: %w", err)
	}
	h := &Handler{
		coreURL: core,
		id:      opts.Identifier, accounts: opts.Accounts, rights: opts.Rights,
		log: opts.Logger, timeout: opts.CounterTimeout,
		now: opts.Now, scoped: map[string]scopedEntry{},
	}
	if h.now == nil {
		h.now = time.Now
	}
	if h.log == nil {
		h.log = slog.Default()
	}
	if h.timeout <= 0 {
		h.timeout = CounterTimeout
	}
	if opts.AdminURL != "" {
		if _, err := origin(opts.AdminURL); err != nil {
			return nil, fmt.Errorf("topbar: admin URL: %w", err)
		}
		h.adminURL = opts.AdminURL
	}
	h.modules = opts.Current
	if h.modules == nil {
		set, err := NewModuleSet(opts.Modules, h.log)
		if err != nil {
			return nil, err
		}
		h.modules = func() *ModuleSet { return set }
	}
	return h, nil
}

// ModuleSet is the app grid: the modules sorted by their German name
// (English, then the ID if there is none) with the origins of their hosts,
// the only ones that get CORS answers, the menu groups whose anchor
// module is served and the self-service pages. It never changes.
type ModuleSet struct {
	modules []Module
	origins map[string]bool
	groups  []groupSet
	// selfService are the pages of provides.self_service in the order of
	// modules, with the origin of the module host and the path.
	selfService []SelfServiceEntry
}

// groupSet is a menu group with the pages of its modules, in the order of
// the answer: the anchor first, then the other modules by name, the pages
// of each module by order.
type groupSet struct {
	group menugroup.Group
	pages []GroupPage
}

// NewModuleSet checks the addresses of mods and sorts them. A module that
// names a menu group the core does not know is left out of every group,
// with a warning on log (nil: slog.Default()).
func NewModuleSet(mods []Module, log *slog.Logger) (*ModuleSet, error) {
	if log == nil {
		log = slog.Default()
	}
	set := &ModuleSet{origins: map[string]bool{}}
	for _, m := range mods {
		o, err := origin(m.URL)
		if err != nil {
			return nil, fmt.Errorf("topbar: module %s: %w", m.ID, err)
		}
		set.origins[o] = true
		set.modules = append(set.modules, m)
	}
	slices.SortStableFunc(set.modules, func(a, b Module) int { return strings.Compare(sortName(a), sortName(b)) })
	for _, m := range set.modules {
		if m.SelfService != nil {
			base, _ := origin(m.URL)
			set.selfService = append(set.selfService, SelfServiceEntry{
				Module: m.ID,
				Name:   map[string]string{"de": m.SelfService.Name.DE, "en": m.SelfService.Name.EN},
				URL:    base + m.SelfService.Path,
			})
		}
		if m.Group != nil && !menugroup.Known(m.Group.ID) {
			log.Warn("topbar: a module names an unknown menu group; its pages are shown under no group", "module", m.ID, "group", m.Group.ID)
		}
	}
	for _, g := range menugroup.All() {
		if !slices.ContainsFunc(set.modules, func(m Module) bool { return m.ID == g.Anchor }) {
			continue
		}
		members := slices.DeleteFunc(slices.Clone(set.modules), func(m Module) bool { return m.Group == nil || m.Group.ID != g.ID })
		// Stable: the anchor moves to the front, the others keep the order
		// by name.
		slices.SortStableFunc(members, func(a, b Module) int {
			switch {
			case a.ID == g.Anchor && b.ID != g.Anchor:
				return -1
			case b.ID == g.Anchor && a.ID != g.Anchor:
				return 1
			}
			return 0
		})
		gs := groupSet{group: g}
		for _, m := range members {
			base, _ := origin(m.URL)
			ps := slices.Clone(m.Group.Pages)
			slices.SortStableFunc(ps, func(a, b manifest.GroupPage) int { return a.Order - b.Order })
			for _, p := range ps {
				gs.pages = append(gs.pages, GroupPage{
					Module: m.ID,
					Label:  map[string]string{"de": p.Label.DE, "en": p.Label.EN},
					Icon:   p.Icon,
					URL:    base + p.Path,
				})
			}
		}
		set.groups = append(set.groups, gs)
	}
	return set, nil
}

func sortName(m Module) string {
	for _, l := range []string{"de", "en"} {
		if n := m.Name[l]; n != "" {
			return strings.ToLower(n)
		}
	}
	return m.ID
}

// Register adds a counter. A key other than notifications, inbox or chat,
// or a key registered twice, is a programming error and panics.
func (h *Handler) Register(c Counter) {
	if c == nil {
		panic("topbar: nil counter")
	}
	key := c.Key()
	if !slices.Contains(allowedKeys, key) {
		panic(fmt.Sprintf("topbar: counter key %q is not one of %v", key, allowedKeys))
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if slices.ContainsFunc(h.counters, func(o keyedCounter) bool { return o.key == key }) {
		panic(fmt.Sprintf("topbar: counter key %q registered twice", key))
	}
	h.counters = append(h.counters, keyedCounter{key: key, c: c})
}

// origin returns scheme://host[:port] of an absolute http(s) URL,
// lowercased, without a trailing dot of the host and without the default
// port of the scheme.
func origin(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.Opaque != "" {
		return "", fmt.Errorf("%q is not an absolute http(s) URL", raw)
	}
	scheme := strings.ToLower(u.Scheme)
	host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	port := u.Port()
	if (scheme == "http" && port == "80") || (scheme == "https" && port == "443") {
		port = ""
	}
	switch {
	case port != "":
		host = net.JoinHostPort(host, port)
	case strings.Contains(host, ":"):
		host = "[" + host + "]"
	}
	return scheme + "://" + host, nil
}

// allowedOrigin returns the Origin header, exactly as the browser sent
// it, if it is byte for byte the origin of a served module host. The
// served origins are in the form browsers send (lowercase, no default
// port, no trailing dot); any other spelling, a path, "null" and every
// other value is refused rather than answered with a value the browser
// would not accept.
func (h *Handler) allowedOrigin(r *http.Request, set *ModuleSet) (string, bool) {
	vals := r.Header.Values("Origin")
	if len(vals) != 1 || !set.origins[vals[0]] {
		return "", false
	}
	return vals[0], true
}

// ServeHTTP answers GET with the bar data and OPTIONS with the CORS
// preflight; other methods get 405.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	hd.Add("Vary", "Origin")
	hd.Set("Cache-Control", "no-store")
	if r.URL.Path != Prefix {
		http.NotFound(w, r)
		return
	}
	set := h.modules()
	o, cors := h.allowedOrigin(r, set)
	switch r.Method {
	case http.MethodOptions:
		// Only a plain GET: no extra request headers, so no Authorization
		// either.
		if cors && r.Header.Get("Access-Control-Request-Method") == http.MethodGet && r.Header.Get("Access-Control-Request-Headers") == "" {
			setCORS(hd, o)
			hd.Set("Access-Control-Allow-Methods", http.MethodGet)
			hd.Set("Access-Control-Max-Age", "600")
		}
		hd.Set("Allow", "GET, OPTIONS")
		w.WriteHeader(http.StatusNoContent)
		return
	case http.MethodGet:
	default:
		hd.Set("Allow", "GET, OPTIONS")
		http.Error(w, http.StatusText(http.StatusMethodNotAllowed), http.StatusMethodNotAllowed)
		return
	}
	if cors {
		setCORS(hd, o)
	}
	// Whether the request counts as activity of the core session is up to
	// the Identifier (auth.Service decides by Sec-Fetch-Site and Origin):
	// the bar of an open module tab does not keep the session from going
	// idle, the bar of the core's own pages does.
	p, err := h.id.Identify(r)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	acc, err := h.accounts.Account(r.Context(), p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	mods, err := h.visible(r.Context(), set, p.ID)
	if err != nil {
		h.fail(w, r, err)
		return
	}
	groups := set.visibleGroups(mods)
	self := h.selfService(r.Context(), set, p.ID)
	var admin *AdminEntry
	counters := map[string]Count{}
	// A guest has no administration, bell, chat or inbox
	// (docs/konzept-gastkonten.md, section 5); the bar shows its menu.
	acc.Guest = p.Guest
	if !p.Guest {
		if admin, err = h.admin(r.Context(), p.ID); err != nil {
			h.fail(w, r, err)
			return
		}
		counters = h.count(r.Context(), p.ID)
	}
	writeJSON(w, http.StatusOK, Response{
		Account:     acc,
		CoreURL:     h.coreURL,
		Modules:     mods,
		Groups:      groups,
		SelfService: self,
		Admin:       admin,
		Counters:    counters,
	})
}

func setCORS(h http.Header, origin string) {
	h.Set("Access-Control-Allow-Origin", origin)
	h.Set("Access-Control-Allow-Credentials", "true")
}

func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, access.ErrUnauthenticated) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthenticated"})
		return
	}
	h.log.ErrorContext(r.Context(), "topbar: request failed", "err", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal"})
}

// Response is the answer of GET /api/v1/topbar (topbar.v1).
type Response struct {
	Account Account       `json:"account"`
	CoreURL string        `json:"coreUrl"`
	Modules []ModuleEntry `json:"modules"`
	// Groups are the menu groups the account sees, with the pages of the
	// modules of Modules that belong to them. Older bars ignore the field
	// and show those modules one by one.
	Groups []GroupEntry `json:"groups"`
	// SelfService are the pages for every member the account sees under
	// "For me", sorted by the name of their module; empty for guests and
	// accounts without a member. Older bars ignore the field.
	SelfService []SelfServiceEntry `json:"selfService"`
	// Admin is nil unless the account holds an administration right. A
	// module learns only that, never which rights.
	Admin    *AdminEntry      `json:"admin,omitempty"`
	Counters map[string]Count `json:"counters"`
}

// AdminEntry is the tile of the administration area in the app grid.
type AdminEntry struct {
	URL string `json:"url"`
}

// Account is what the bar shows of the signed-in account.
type Account struct {
	DisplayName string `json:"displayName"`
	// Language is the language the account chose (i18n.Codes), left out
	// while it has chosen none. The bar asks the page to follow it.
	Language string `json:"language,omitempty"`
	// Guest is true for a guest account and left out for every other: the
	// bar then shows only the modules and the menu of a guest.
	Guest bool `json:"guest,omitempty"`
}

// ModuleEntry is one tile of the app grid.
type ModuleEntry struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
	URL  string            `json:"url"`
}

// GroupEntry is one menu group: a tile of the app grid and the pages
// <vos-nav group> shows.
type GroupEntry struct {
	ID   string            `json:"id"`
	Name map[string]string `json:"name"`
	// URL is that of the first page.
	URL   string      `json:"url"`
	Pages []GroupPage `json:"pages"`
}

// GroupPage is one page of a menu group: the origin of the module host
// and provides.group.pages[].path.
type GroupPage struct {
	Module string            `json:"module"`
	Label  map[string]string `json:"label"`
	Icon   string            `json:"icon,omitempty"`
	URL    string            `json:"url"`
}

// SelfServiceEntry is one page of provides.self_service: the origin of
// the module host and the path of the page.
type SelfServiceEntry struct {
	Module string            `json:"module"`
	Name   map[string]string `json:"name"`
	URL    string            `json:"url"`
}

// selfService returns the self-service pages of set if the account sees
// them (access.SelfServiceVisible), else an empty list. The account is
// checked once and only if a served module has such a page; a failure
// counts as no (fail closed: the rest of the bar still answers).
func (h *Handler) selfService(ctx context.Context, set *ModuleSet, accountID string) []SelfServiceEntry {
	if len(set.selfService) == 0 {
		return []SelfServiceEntry{}
	}
	ok, err := access.SelfServiceVisible(ctx, h.rights, accountID)
	if err != nil {
		h.log.WarnContext(ctx, "topbar: self-service pages left out", "err", err)
	}
	if !ok {
		return []SelfServiceEntry{}
	}
	return slices.Clone(set.selfService)
}

// visibleGroups returns the groups of set with the pages of the modules
// in visible; a group without such a page is left out. Who sees a page
// is decided per module, as for the app grid, not by rights of pages.
func (set *ModuleSet) visibleGroups(visible []ModuleEntry) []GroupEntry {
	out := []GroupEntry{}
	for _, g := range set.groups {
		var pages []GroupPage
		for _, p := range g.pages {
			if slices.ContainsFunc(visible, func(m ModuleEntry) bool { return m.ID == p.Module }) {
				pages = append(pages, p)
			}
		}
		if len(pages) == 0 {
			continue
		}
		out = append(out, GroupEntry{ID: g.group.ID, Name: g.group.Name, URL: pages[0].URL, Pages: pages})
	}
	return out
}

// visible returns the modules of set accountID may see, in their order
// (access.ModuleVisible).
func (h *Handler) visible(ctx context.Context, set *ModuleSet, accountID string) ([]ModuleEntry, error) {
	out := []ModuleEntry{}
	for _, m := range set.modules {
		ok, err := access.ModuleVisible(ctx, h.rights, accountID, access.Module{ID: m.ID, Rights: m.Rights, GuestRights: m.GuestRights})
		if err != nil {
			return nil, fmt.Errorf("topbar: rights of module %s: %w", m.ID, err)
		}
		if ok {
			out = append(out, ModuleEntry{ID: m.ID, Name: m.Name, URL: m.URL})
		}
	}
	return out, nil
}

// admin returns the administration tile if accountID holds any of
// access.AdminRights, or one of access.ScopedAdminRights for at least one
// department, else nil. The tile only shows the way; every page of the
// administration checks its own right.
func (h *Handler) admin(ctx context.Context, accountID string) (*AdminEntry, error) {
	if h.adminURL == "" {
		return nil, nil
	}
	for _, right := range access.AdminRights() {
		has, err := h.rights.HasRight(ctx, accountID, right)
		if err != nil {
			return nil, fmt.Errorf("topbar: administration rights: %w", err)
		}
		if has {
			return &AdminEntry{URL: h.adminURL}, nil
		}
	}
	if h.scopedTile(ctx, accountID) {
		return &AdminEntry{URL: h.adminURL}, nil
	}
	return nil, nil
}

// scopedTile reports whether accountID holds one of
// access.ScopedAdminRights for at least one department. The answer is
// kept ScopeCacheTTL per account; a failure is not kept and counts as no
// (fail closed: the tile stays away, the rest of the bar still answers).
func (h *Handler) scopedTile(ctx context.Context, accountID string) bool {
	sc, ok := h.rights.(access.Scoper)
	if !ok {
		return false
	}
	now := h.now()
	h.scopeMu.Lock()
	e, ok := h.scoped[accountID]
	h.scopeMu.Unlock()
	if ok && now.Sub(e.at) < ScopeCacheTTL {
		return e.tile
	}
	tile := false
	for _, right := range access.ScopedAdminRights() {
		scope, err := sc.Scope(ctx, accountID, right)
		if err != nil {
			h.log.WarnContext(ctx, "topbar: scope of an administration right", "err", err)
			return false
		}
		if !scope.Empty() {
			tile = true
			break
		}
	}
	h.scopeMu.Lock()
	defer h.scopeMu.Unlock()
	if _, ok := h.scoped[accountID]; !ok && len(h.scoped) >= ScopeCacheMax {
		for id, old := range h.scoped {
			if now.Sub(old.at) >= ScopeCacheTTL {
				delete(h.scoped, id)
			}
		}
		if len(h.scoped) >= ScopeCacheMax {
			clear(h.scoped)
		}
	}
	h.scoped[accountID] = scopedEntry{tile: tile, at: now}
	return tile
}

type counted struct {
	key   string
	count Count
	ok    bool
}

// count asks all counters at once, each with the time limit. A counter
// that fails, panics, reports an invalid URL or is too late is left out;
// count does not wait for it beyond the limit.
func (h *Handler) count(ctx context.Context, accountID string) map[string]Count {
	h.mu.RLock()
	counters := slices.Clone(h.counters)
	h.mu.RUnlock()
	out := map[string]Count{}
	if len(counters) == 0 {
		return out
	}
	ctx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	// Buffered: a late counter can still deliver and end.
	results := make(chan counted, len(counters))
	for _, c := range counters {
		go func() {
			res := counted{key: c.key}
			defer func() {
				if v := recover(); v != nil {
					h.log.Error("topbar: counter panicked", "counter", res.key)
					res.ok = false
				}
				results <- res
			}()
			n, err := c.c.Count(ctx, accountID)
			if errors.Is(err, ErrHidden) {
				return
			}
			if err != nil {
				h.log.Warn("topbar: counter failed", "counter", res.key, "err", err)
				return
			}
			if !validURL(n.URL) {
				h.log.Warn("topbar: counter reported an invalid URL", "counter", res.key)
				return
			}
			n.Unread = max(n.Unread, 0)
			res.count, res.ok = n, true
		}()
	}
	for range counters {
		select {
		case res := <-results:
			if res.ok {
				out[res.key] = res.count
			}
		case <-ctx.Done():
			return out
		}
	}
	return out
}

func validURL(raw string) bool {
	_, err := origin(raw)
	return err == nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
