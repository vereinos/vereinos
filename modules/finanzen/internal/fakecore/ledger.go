package fakecore

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"
	"sync"
)

// The routes of booking suggestions (sdk/kern-erreichen.md,
// "Buchungsvorschläge"): the sources, the feed and the IDs of a year.
// Unlike the core the fake passes every body on unchecked, so tests can
// feed the module a broken or hostile page.

// LedgerKind is a kind of a source.
type LedgerKind struct {
	Kind     string            `json:"kind"`
	Name     map[string]string `json:"name"`
	Personal bool              `json:"personal"`
}

// LedgerSource is a source of the list.
type LedgerSource struct {
	Module    string            `json:"module"`
	Name      map[string]string `json:"name"`
	Reachable bool              `json:"reachable"`
	Kinds     []LedgerKind      `json:"kinds"`
}

// LedgerEntry is an entry of vos-ledger.v1.
type LedgerEntry struct {
	Seq          int64             `json:"seq"`
	ID           string            `json:"id"`
	Rev          int               `json:"rev"`
	Kind         string            `json:"kind"`
	Date         string            `json:"date"`
	Direction    string            `json:"direction"`
	AmountCents  int64             `json:"amount_cents"`
	AccountHint  string            `json:"account_hint"`
	AreaHint     string            `json:"area_hint,omitempty"`
	CategoryHint string            `json:"category_hint,omitempty"`
	Text         string            `json:"text"`
	Count        int               `json:"count"`
	BankRef      map[string]string `json:"bank_ref,omitempty"`
	Reverses     string            `json:"reverses,omitempty"`
	DocRef       string            `json:"doc_ref,omitempty"`
}

// LedgerFeed is the feed of a source.
type LedgerFeed struct {
	Epoch   string
	Entries []LedgerEntry
	// Head, if set, replaces the highest seq of Entries.
	Head *int64
	// Status, if set, answers every page with it.
	Status int
	// FailFrom and FailStatus answer FailStatus to every page with
	// after >= FailFrom, when FailStatus is set.
	FailFrom   int64
	FailStatus int
	// Busy answers this many pages 429 first.
	Busy int
	// Body, if set, is the answer 200 to a page.
	Body func(after int64, limit int) []byte
	// Hold makes every page hang until the request ends.
	Hold bool

	// The IDs of a year (/ids): IDsStatus answers every request with it,
	// IDsBusy answers this many requests 429 first, IDsBody, if set, is
	// the answer 200, and IDsHold makes every request hang until it ends.
	IDsStatus int
	IDsBusy   int
	IDsBody   func(year int, after int64, limit int) []byte
	IDsHold   bool
}

type ledger struct {
	mu            sync.Mutex
	sources       []LedgerSource
	sourcesStatus int
	sourcesHold   chan struct{}
	feeds         map[string]*LedgerFeed
	calls         map[string]int
	idsCalls      map[string]int
}

// ledgerOf returns the state of the ledger routes, set up on first use.
func (c *Core) ledgerOf() *ledger {
	c.ledgerOnce.Do(func() {
		c.ledger = &ledger{feeds: map[string]*LedgerFeed{}, calls: map[string]int{}, idsCalls: map[string]int{}}
	})
	return c.ledger
}

// SetLedgerSources sets the list of sources.
func (c *Core) SetLedgerSources(sources ...LedgerSource) {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sources = sources
}

// SetLedgerSourcesStatus makes the list answer status; 0 is 200.
func (c *Core) SetLedgerSourcesStatus(status int) {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.sourcesStatus = status
}

// HoldLedgerSources makes the list hang like HoldClub.
func (c *Core) HoldLedgerSources() (release func()) {
	l := c.ledgerOf()
	hold := make(chan struct{})
	l.mu.Lock()
	l.sourcesHold = hold
	l.mu.Unlock()
	var once sync.Once
	return func() {
		once.Do(func() {
			l.mu.Lock()
			l.sourcesHold = nil
			l.mu.Unlock()
			close(hold)
		})
	}
}

// SetLedgerFeed sets the feed of module.
func (c *Core) SetLedgerFeed(module string, feed LedgerFeed) {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	l.feeds[module] = &feed
}

// UpdateLedgerFeed changes the feed of module in place.
func (c *Core) UpdateLedgerFeed(module string, fn func(*LedgerFeed)) {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.feeds[module] == nil {
		l.feeds[module] = &LedgerFeed{}
	}
	fn(l.feeds[module])
}

// LedgerCalls is the number of page requests for module so far.
func (c *Core) LedgerCalls(module string) int {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.calls[module]
}

func (c *Core) ledgerSourcesHandler(w http.ResponseWriter, r *http.Request) {
	l := c.ledgerOf()
	l.mu.Lock()
	hold := l.sourcesHold
	l.mu.Unlock()
	if !wait(r, hold) {
		return
	}
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	l.mu.Lock()
	status, sources := l.sourcesStatus, append([]LedgerSource{}, l.sources...)
	l.mu.Unlock()
	if status != 0 {
		writeJSON(w, status, map[string]string{"error": "internal"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources})
}

func (c *Core) ledgerFeedHandler(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	module := r.PathValue("module")
	after, err1 := strconv.ParseInt(r.URL.Query().Get("after"), 10, 64)
	limit, err2 := strconv.Atoi(r.URL.Query().Get("limit"))
	if err1 != nil || err2 != nil || after < 0 || limit < 1 || limit > 200 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	l := c.ledgerOf()
	l.mu.Lock()
	l.calls[module]++
	feed, ok := l.feeds[module]
	var f LedgerFeed
	if ok {
		f = *feed
		f.Entries = slices.Clone(feed.Entries)
		if feed.Busy > 0 {
			feed.Busy--
		}
	}
	l.mu.Unlock()
	switch {
	case !ok:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	case f.Hold:
		<-r.Context().Done()
		return
	case f.Busy > 0:
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "busy"})
		return
	case f.Status != 0:
		writeJSON(w, f.Status, map[string]string{"error": "source"})
		return
	case f.FailStatus != 0 && after >= f.FailFrom:
		writeJSON(w, f.FailStatus, map[string]string{"error": "source"})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	if f.Body != nil {
		_, _ = w.Write(f.Body(after, limit))
		return
	}
	head := int64(0)
	for _, e := range f.Entries {
		head = max(head, e.Seq)
	}
	if f.Head != nil {
		head = *f.Head
	}
	page := []LedgerEntry{}
	for _, e := range f.Entries {
		if e.Seq > after && len(page) < limit {
			page = append(page, e)
		}
	}
	_ = json.NewEncoder(w).Encode(map[string]any{"contract": "vos-ledger.v1", "module": module, "epoch": f.Epoch, "head": head, "entries": page})
}

// LedgerIDsCalls is the number of requests of /ids for module so far.
func (c *Core) LedgerIDsCalls(module string) int {
	l := c.ledgerOf()
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.idsCalls[module]
}

// ledgerIDsHandler answers the IDs of the entries of year after after,
// at most limit, like the core forwards them.
func (c *Core) ledgerIDsHandler(w http.ResponseWriter, r *http.Request) {
	if !c.client(r) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid_client"})
		return
	}
	module := r.PathValue("module")
	q := r.URL.Query()
	year, err1 := strconv.Atoi(q.Get("year"))
	after, err2 := strconv.ParseInt(q.Get("after"), 10, 64)
	limit, err3 := strconv.Atoi(q.Get("limit"))
	if err1 != nil || err2 != nil || err3 != nil || year < 2000 || year > 2100 || after < 0 || limit < 1 || limit > 2000 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	type id struct {
		Seq int64  `json:"seq"`
		ID  string `json:"id"`
		Rev int    `json:"rev"`
	}
	l := c.ledgerOf()
	l.mu.Lock()
	l.idsCalls[module]++
	feed, ok := l.feeds[module]
	var f LedgerFeed
	if ok {
		f = *feed
		f.Entries = slices.Clone(feed.Entries)
		if feed.IDsBusy > 0 {
			feed.IDsBusy--
		}
	}
	l.mu.Unlock()
	switch {
	case !ok:
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not_found"})
		return
	case f.IDsHold:
		<-r.Context().Done()
		return
	case f.IDsBusy > 0:
		w.Header().Set("Retry-After", "1")
		writeJSON(w, http.StatusTooManyRequests, map[string]string{"error": "busy"})
		return
	case f.IDsStatus != 0:
		writeJSON(w, f.IDsStatus, map[string]string{"error": "source"})
		return
	case f.IDsBody != nil:
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(f.IDsBody(year, after, limit))
		return
	}
	ids := []id{}
	for _, e := range f.Entries {
		if e.Seq > after && len(ids) < limit && len(e.Date) >= 4 && e.Date[:4] == strconv.Itoa(year) {
			ids = append(ids, id{e.Seq, e.ID, e.Rev})
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"contract": "vos-ledger-ids.v1", "module": module, "epoch": f.Epoch, "year": year, "ids": ids})
}
