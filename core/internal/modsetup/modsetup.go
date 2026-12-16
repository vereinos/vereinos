// Package modsetup keeps the state of the setup wizards of the modules
// with provides.setup (GET /vos/setup, vos-setup.v1) in a cache, so the
// desk and the module overview never wait for a module: a card among the
// open assistants while a wizard is open or postponed, a button in the
// module overview (docs/schreibtisch.md).
//
// The module stores the state of its wizard itself, for the whole club;
// the core stores nothing. It asks at start, after an install or update
// succeeded, and in the background when an entry older than MaxAge is
// read, at most one call per module at a time. An entry keeps the Module
// of the last listing, so a call lists the modules only for a module the
// cache has not seen listed yet. A call that fails, is
// late, too large or invalid, or a module whose circuit breaker is open,
// gives StateUnknown; the log never holds an answer.
package modsetup

import (
	"cmp"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/vereinos/vereinos/core/internal/manifest"
	"github.com/vereinos/vereinos/core/internal/modcall"
	"github.com/vereinos/vereinos/sdk/vosconform"
)

// MaxAge is how long an entry counts as current; reading an older one
// asks the module again in the background.
const MaxAge = 60 * time.Second

// States of a wizard: those of vos-setup.v1 and StateUnknown.
const (
	StateOpen      = vosconform.SetupOpen
	StateLater     = vosconform.SetupLater
	StateDismissed = vosconform.SetupDismissed
	StateDone      = vosconform.SetupDone
	// StateUnknown means the core has no valid answer of the module.
	StateUnknown = "unknown"
)

// Steps is the progress a module reports: Done of Total steps.
type Steps struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

// Status is what the cache knows of the wizard of a module.
type Status struct {
	State string
	// Steps is nil if the module reports none.
	Steps *Steps
	// At is when the module was asked; zero if never.
	At time.Time
}

// Module is an installed module with a valid provides.setup.
type Module struct {
	ID   string
	Name map[string]string
	// Setup is provides.setup of its installed manifest.
	Setup manifest.Setup
	// Upstream is the upstream of the ingress; "" without a route.
	Upstream string
}

// Caller calls a module endpoint (*modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Options configures New.
type Options struct {
	Caller Caller
	// Modules lists the installed modules with a valid provides.setup.
	Modules func(ctx context.Context) ([]Module, error)
	// Disturbed reports whether the circuit breaker of a module is open;
	// such a module is not asked. Nil means never.
	Disturbed func(id string) bool
	// MaxAge and Timeout replace MaxAge and modcall.SetupTimeout; tests
	// shorten them.
	MaxAge, Timeout time.Duration
	// Now replaces time.Now.
	Now    func() time.Time
	Logger *slog.Logger
}

// Cache holds the state of the wizards by module ID. It is safe for
// concurrent use.
type Cache struct {
	opts Options
	log  *slog.Logger
	// base ends the calls still running on Close.
	base   context.Context
	cancel context.CancelFunc

	mu      sync.Mutex
	entries map[string]*entry
	running sync.WaitGroup
	// closed stops new calls after Close: the store may be closed, and
	// running.Add must not follow running.Wait.
	closed bool
}

type entry struct {
	status Status
	// mod is the module as last listed; nil until then.
	mod *Module
	// fetching is set while a call runs; again asks once more after it,
	// because something changed while it ran.
	fetching, again bool
}

// New returns an empty cache.
func New(opts Options) *Cache {
	opts.MaxAge = cmp.Or(opts.MaxAge, MaxAge)
	opts.Timeout = cmp.Or(opts.Timeout, modcall.SetupTimeout)
	if opts.Now == nil {
		opts.Now = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	base, cancel := context.WithCancel(context.Background())
	return &Cache{opts: opts, log: log, base: base, cancel: cancel, entries: map[string]*entry{}}
}

// Status returns what the cache knows of module id, StateUnknown before
// the first answer. An entry older than MaxAge, or none, starts a call in
// the background unless one runs; Status never waits for it.
func (c *Cache) Status(id string) Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entry(id)
	if !e.fetching && (e.status.At.IsZero() || c.opts.Now().Sub(e.status.At) >= c.opts.MaxAge) {
		c.start(id, e)
	}
	return e.status
}

// Refresh asks module id again in the background, after a running call
// if there is one: an install or update has just changed it.
func (c *Cache) Refresh(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e := c.entry(id)
	if e.fetching {
		e.again = true
		return
	}
	c.start(id, e)
}

// RefreshAll drops the entries of modules no longer listed and asks every
// listed module in the background; vos-core calls it at start.
func (c *Cache) RefreshAll(ctx context.Context) error {
	mods, err := c.list(ctx)
	if err != nil {
		return err
	}
	for _, m := range mods {
		c.Refresh(m.ID)
	}
	return nil
}

// list lists the modules, keeps each in its entry and drops the entries
// of modules no longer listed.
func (c *Cache) list(ctx context.Context) ([]Module, error) {
	mods, err := c.opts.Modules(ctx)
	if err != nil {
		return nil, err
	}
	listed := make(map[string]bool, len(mods))
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, m := range mods {
		listed[m.ID] = true
		c.entry(m.ID).mod = &m
	}
	for id := range c.entries {
		if !listed[id] {
			delete(c.entries, id)
		}
	}
	return mods, nil
}

// Remove drops the entry of module id: the module was removed. A call
// still running for it no longer stores its answer.
func (c *Cache) Remove(id string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, id)
}

// Wait waits until no call runs.
func (c *Cache) Wait() { c.running.Wait() }

// Close ends the calls still running and waits for them; vos-core calls
// it before the store closes.
func (c *Cache) Close() {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	c.cancel()
	c.Wait()
}

// entry returns the entry of id, a new unknown one if there is none.
// c.mu is held.
func (c *Cache) entry(id string) *entry {
	e, ok := c.entries[id]
	if !ok {
		e = &entry{status: Status{State: StateUnknown}}
		c.entries[id] = e
	}
	return e
}

// start starts a call for id unless the cache is closed; c.mu is held.
func (c *Cache) start(id string, e *entry) {
	if c.closed {
		return
	}
	e.fetching = true
	c.running.Add(1)
	mod := e.mod
	go func() {
		defer c.running.Done()
		c.run(id, e, mod)
	}()
}

// run asks the module and stores the answer in e, unless e was removed
// meanwhile. mod is the module as last listed; without it run lists the
// modules once, and a module that no longer offers a wizard loses its
// entry.
func (c *Cache) run(id string, e *entry, mod *Module) {
	ctx, cancel := context.WithTimeout(c.base, c.opts.Timeout)
	defer cancel()
	var st Status
	found := false
	if mod == nil {
		mods, err := c.opts.Modules(ctx)
		if err != nil {
			c.log.Warn("modsetup: listing the modules failed", "module", id, "err", err)
			st = Status{State: StateUnknown, At: c.opts.Now()}
			found = true
		}
		for _, m := range mods {
			if m.ID == id {
				mod = &m
				break
			}
		}
	}
	if mod != nil {
		st, found = c.fetch(ctx, *mod), true
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.entries[id] != e {
		return
	}
	if !found {
		delete(c.entries, id)
		return
	}
	if e.mod == nil {
		e.mod = mod
	}
	e.status, e.fetching = st, false
	if e.again {
		e.again = false
		c.start(id, e)
	}
}

// fetch calls GET /vos/setup of m. Only the module, the status and the
// error go to the log, which names the rule an answer broke, never a
// value of it.
func (c *Cache) fetch(ctx context.Context, m Module) Status {
	unknown := Status{State: StateUnknown, At: c.opts.Now()}
	if m.Upstream == "" || (c.opts.Disturbed != nil && c.opts.Disturbed(m.ID)) {
		return unknown
	}
	resp, err := c.opts.Caller.Do(ctx, modcall.Request{
		Module: m.ID, Upstream: m.Upstream, Method: http.MethodGet, Target: modcall.SetupPath, MaxBody: modcall.MaxSetupAnswer,
	})
	if err != nil {
		c.log.Warn("modsetup: the module did not report its setup state", "module", m.ID, "err", err)
		return unknown
	}
	if resp.Status != http.StatusOK {
		c.log.Warn("modsetup: the module did not report its setup state", "module", m.ID, "status", resp.Status)
		return unknown
	}
	if err := vosconform.ValidateSetup(resp.Body, m.ID); err != nil {
		c.log.Warn("modsetup: the setup state of the module is invalid", "module", m.ID, "err", err)
		return unknown
	}
	var a struct {
		State string `json:"state"`
		Steps *Steps `json:"steps"`
	}
	if err := json.Unmarshal(resp.Body, &a); err != nil {
		return unknown
	}
	return Status{State: a.State, Steps: a.Steps, At: unknown.At}
}
