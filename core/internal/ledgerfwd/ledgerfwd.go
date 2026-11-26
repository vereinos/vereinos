// Package ledgerfwd lets a module with core.ledger.read (the cash book)
// fetch the booking suggestions of the modules with provides.ledger (the
// sub-ledgers) through the core, so modules never talk to each other
// (sdk/kern-erreichen.md "Buchungsvorschläge", docs/konzept-finanzen.md
// 3.3):
//
//	GET /api/v1/module/ledger                                   vos-ledger-sources.v1
//	GET /api/v1/module/ledger/{module}?after=&limit=            vos-ledger.v1
//	GET /api/v1/module/ledger/{module}/ids?year=&after=&limit=  vos-ledger-ids.v1
//
// The list calls no module and also answers HEAD. A page takes GET only
// (405 for HEAD, so no call and no audit entry without a body) and is
// fetched from GET /vos/ledger or /vos/ledger/ids of the source with a
// fresh call token bound to the normalized query, within Timeout and MaxLedgerAnswer, checked with
// vosconform and passed on byte for byte. At most MaxParallel pages are
// fetched at a time.
//
// Like helperdir the handler belongs on the back channel only and
// answers 404 to a request that did not come in over a module's socket.
// It stores nothing. A fetch with entries or one that failed at the
// source writes module.ledger_read to the audit log with endpoint,
// outcome and count only; logs name modules, status, duration and count,
// never the query or the body.
package ledgerfwd

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/manifest"
	"codeberg.org/oerm/vereinos/core/internal/modcall"
	"codeberg.org/oerm/vereinos/core/internal/moduledir"
	"codeberg.org/oerm/vereinos/sdk/vosconform"
)

// Path is the list of sources; the pages lie below it.
const Path = "/api/v1/module/ledger"

// ActionRead is the audit action of a fetch: actor the module that
// fetched, target the source, details endpoint, outcome and count.
const ActionRead = "module.ledger_read"

// Endpoints and outcomes in the details of ActionRead.
const (
	EndpointFeed       = "feed"
	EndpointIDs        = "ids"
	OutcomeOK          = "ok"
	OutcomeInvalid     = "invalid"
	OutcomeUnavailable = "unavailable"
)

// Limits of a fetch.
const (
	// Timeout is how long the core waits for a source.
	Timeout = 8 * time.Second
	// MaxParallel is how many fetches run at a time in the core; one
	// more is 429.
	MaxParallel = 4
	// Paths of the source.
	sourceFeedPath = "/vos/ledger"
	sourceIDsPath  = "/vos/ledger/ids"
	minYear        = 2000
	maxYear        = 2100
)

// Source is an installed module with provides.ledger in its stored
// manifest.
type Source struct {
	ID     string
	Name   map[string]string
	Ledger manifest.Ledger
	// Upstream is where the core reaches the module, "" while it is not
	// active.
	Upstream string
}

// Caller calls a module endpoint (*modcall.Client).
type Caller interface {
	Do(ctx context.Context, req modcall.Request) (*modcall.Response, error)
}

// Auditor records the fetches (audit.Log).
type Auditor interface {
	Append(ctx context.Context, e audit.Entry) (int64, error)
}

// Options configures New.
type Options struct {
	Clients moduledir.Clients
	// Sources lists the installed modules with provides.ledger.
	Sources func(ctx context.Context) ([]Source, error)
	// Disturbed reports whether the circuit breaker of a module is open;
	// nil means never.
	Disturbed func(id string) bool
	Caller    Caller
	Audit     Auditor
	Logger    *slog.Logger
	// Timeout replaces Timeout; tests shorten it.
	Timeout time.Duration
}

type handler struct {
	opts Options
	log  *slog.Logger
	// slots holds a token per running fetch.
	slots chan struct{}
}

// New returns the handler of Path and the pages below it.
func New(opts Options) (http.Handler, error) {
	if opts.Clients == nil || opts.Sources == nil || opts.Caller == nil || opts.Audit == nil {
		return nil, errors.New("ledgerfwd: clients, sources, caller and audit are required")
	}
	opts.Timeout = cmp.Or(opts.Timeout, Timeout)
	if opts.Disturbed == nil {
		opts.Disturbed = func(string) bool { return false }
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &handler{opts: opts, log: log, slots: make(chan struct{}, MaxParallel)}, nil
}

func (h *handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Path == Path {
		h.list(w, r)
		return
	}
	rest, ok := strings.CutPrefix(r.URL.Path, Path+"/")
	if !ok {
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	module, endpoint := rest, EndpointFeed
	if m, ok := strings.CutSuffix(rest, "/ids"); ok {
		module, endpoint = m, EndpointIDs
	}
	if !manifest.ValidID(module) {
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	h.forward(w, r, module, endpoint)
}

// list answers vos-ledger-sources.v1.
func (h *handler) list(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	c, ok := moduledir.Authorize(w, r, h.opts.Clients, h.log, "ledgerfwd", manifest.LedgerRead)
	if !ok {
		return
	}
	sources, err := h.opts.Sources(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "ledgerfwd: listing the sources failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	type kind struct {
		Kind     string            `json:"kind"`
		Name     map[string]string `json:"name"`
		Personal bool              `json:"personal"`
	}
	type source struct {
		Module    string            `json:"module"`
		Name      map[string]string `json:"name"`
		Reachable bool              `json:"reachable"`
		Kinds     []kind            `json:"kinds"`
	}
	out := struct {
		Sources []source `json:"sources"`
	}{Sources: []source{}}
	slices.SortFunc(sources, func(a, b Source) int { return cmp.Compare(a.ID, b.ID) })
	for _, s := range sources {
		src := source{Module: s.ID, Name: names(s.Name, s.ID), Reachable: h.reachable(s), Kinds: []kind{}}
		for _, k := range s.Ledger.Kinds {
			src.Kinds = append(src.Kinds, kind{Kind: k.Kind, Name: names(k.Name, k.Kind), Personal: k.Personal != nil && *k.Personal})
		}
		out.Sources = append(out.Sources, src)
	}
	body, err := json.Marshal(out)
	if err != nil {
		h.log.ErrorContext(ctx, "ledgerfwd: encoding the sources failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	status := moduledir.WriteJSON(w, r, append(body, '\n'))
	h.log.DebugContext(ctx, "ledgerfwd: sources served", "module", c.ID, "count", len(out.Sources), "status", status)
}

// names returns de and en of n; a missing one takes the other, and
// without both fallback, as the core shows a module without name.
func names(n map[string]string, fallback string) map[string]string {
	en := cmp.Or(n["en"], n["de"], fallback)
	return map[string]string{"de": cmp.Or(n["de"], en), "en": en}
}

func (h *handler) reachable(s Source) bool { return s.Upstream != "" && !h.opts.Disturbed(s.ID) }

// query is a checked request for a page.
type query struct {
	year         int
	after        int64
	limit        int
	sourceTarget string
}

// parse checks the query of a page of endpoint: after 0 to 2^53−1
// (default 0), limit 1 to the page size (default the page size) and for
// IDs year 2000 to 2100. Authorize has refused unknown and repeated
// parameters already.
func parse(raw string, endpoint string) (query, bool) {
	v, err := url.ParseQuery(raw)
	if err != nil {
		return query{}, false
	}
	max := vosconform.MaxLedgerPage
	if endpoint == EndpointIDs {
		max = vosconform.MaxLedgerIDsPage
	}
	q := query{limit: max}
	if s, ok := v["after"]; ok {
		n, err := strconv.ParseInt(s[0], 10, 64)
		if err != nil || n < 0 || n > vosconform.MaxLedgerSeq || !digits(s[0]) {
			return query{}, false
		}
		q.after = n
	}
	if s, ok := v["limit"]; ok {
		n, err := strconv.Atoi(s[0])
		if err != nil || n < 1 || n > max || !digits(s[0]) {
			return query{}, false
		}
		q.limit = n
	}
	if endpoint == EndpointFeed {
		q.sourceTarget = fmt.Sprintf("%s?after=%d&limit=%d", sourceFeedPath, q.after, q.limit)
		return q, true
	}
	s, ok := v["year"]
	if !ok {
		return query{}, false
	}
	n, err := strconv.Atoi(s[0])
	if err != nil || n < minYear || n > maxYear || !digits(s[0]) {
		return query{}, false
	}
	q.year = n
	q.sourceTarget = fmt.Sprintf("%s?year=%d&after=%d&limit=%d", sourceIDsPath, q.year, q.after, q.limit)
	return q, true
}

// digits reports whether s is only ASCII digits: strconv takes a sign.
func digits(s string) bool {
	return s != "" && !strings.ContainsFunc(s, func(r rune) bool { return r < '0' || r > '9' })
}

func (h *handler) forward(w http.ResponseWriter, r *http.Request, module, endpoint string) {
	ctx := r.Context()
	params := []string{"after", "limit"}
	if endpoint == EndpointIDs {
		params = append(params, "year")
	}
	c, ok := moduledir.AuthorizeGet(w, r, h.opts.Clients, h.log, "ledgerfwd", manifest.LedgerRead, params...)
	if !ok {
		return
	}
	q, ok := parse(r.URL.RawQuery, endpoint)
	if !ok {
		h.log.WarnContext(ctx, "ledgerfwd: refused", "module", c.ID, "source", module, "reason", "query")
		moduledir.WriteError(w, http.StatusBadRequest, "invalid_request")
		return
	}
	sources, err := h.opts.Sources(ctx)
	if err != nil {
		h.log.ErrorContext(ctx, "ledgerfwd: listing the sources failed", "module", c.ID, "err", err)
		moduledir.WriteError(w, http.StatusInternalServerError, "internal")
		return
	}
	i := slices.IndexFunc(sources, func(s Source) bool { return s.ID == module })
	if i < 0 {
		h.log.WarnContext(ctx, "ledgerfwd: refused", "module", c.ID, "reason", "unknown_source")
		moduledir.WriteError(w, http.StatusNotFound, "not_found")
		return
	}
	src := sources[i]
	if !h.reachable(src) {
		h.fail(w, r, c.ID, src.ID, endpoint, OutcomeUnavailable, "not_reachable", nil)
		return
	}
	select {
	case h.slots <- struct{}{}:
		defer func() { <-h.slots }()
	default:
		h.log.WarnContext(ctx, "ledgerfwd: busy", "module", c.ID, "source", src.ID)
		w.Header().Set("Retry-After", "1")
		moduledir.WriteError(w, http.StatusTooManyRequests, "busy")
		return
	}
	callCtx, cancel := context.WithTimeout(ctx, h.opts.Timeout)
	defer cancel()
	resp, err := h.opts.Caller.Do(callCtx, modcall.Request{
		Module: src.ID, Upstream: src.Upstream, Method: http.MethodGet, Target: q.sourceTarget, MaxBody: vosconform.MaxLedgerAnswer,
	})
	switch {
	case errors.Is(err, modcall.ErrTooLarge):
		h.fail(w, r, c.ID, src.ID, endpoint, OutcomeInvalid, "too_large", nil)
		return
	case err != nil:
		h.fail(w, r, c.ID, src.ID, endpoint, OutcomeUnavailable, "call", err)
		return
	case resp.Status != http.StatusOK:
		h.fail(w, r, c.ID, src.ID, endpoint, OutcomeInvalid, "status_"+strconv.Itoa(resp.Status), nil)
		return
	}
	var count int
	if endpoint == EndpointFeed {
		err = vosconform.ValidateLedger(resp.Body, src.ID, src.Ledger.KindNames(), q.after, q.limit)
		count = countOf(resp.Body, "entries")
	} else {
		err = vosconform.ValidateLedgerIDs(resp.Body, src.ID, q.year, q.after, q.limit)
		count = countOf(resp.Body, "ids")
	}
	if err != nil {
		h.fail(w, r, c.ID, src.ID, endpoint, OutcomeInvalid, "contract", err)
		return
	}
	if count > 0 {
		// Without the entry no suggestion leaves the core.
		if err := h.record(ctx, c.ID, src.ID, endpoint, OutcomeOK, count); err != nil {
			h.log.ErrorContext(ctx, "ledgerfwd: recording the fetch failed; nothing was sent", "module", c.ID, "source", src.ID, "err", err)
			moduledir.WriteError(w, http.StatusInternalServerError, "internal")
			return
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Length", strconv.Itoa(len(resp.Body)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(resp.Body)
	level := slog.LevelInfo
	if count == 0 {
		level = slog.LevelDebug
	}
	h.log.Log(ctx, level, "ledgerfwd: forwarded", "module", c.ID, "source", src.ID, "endpoint", endpoint, "count", count, "duration", resp.Duration)
}

// fail answers a fetch that failed at the source, 503 source_unavailable
// or 502 invalid_source_response by outcome, and records it. err names
// the rule an answer broke or what went wrong with the call, never a
// value of the answer or the query.
func (h *handler) fail(w http.ResponseWriter, r *http.Request, module, source, endpoint, outcome, reason string, err error) {
	ctx := r.Context()
	args := []any{"module", module, "source", source, "endpoint", endpoint, "reason", reason}
	if err != nil {
		args = append(args, "err", err)
	}
	h.log.WarnContext(ctx, "ledgerfwd: the source did not deliver", args...)
	if err := h.record(ctx, module, source, endpoint, outcome, 0); err != nil {
		h.log.ErrorContext(ctx, "ledgerfwd: recording the fetch failed", "module", module, "source", source, "err", err)
	}
	if outcome == OutcomeUnavailable {
		moduledir.WriteError(w, http.StatusServiceUnavailable, "source_unavailable")
		return
	}
	moduledir.WriteError(w, http.StatusBadGateway, "invalid_source_response")
}

func (h *handler) record(ctx context.Context, module, source, endpoint, outcome string, count int) error {
	_, err := h.opts.Audit.Append(ctx, audit.Entry{
		Actor:  audit.Actor{Type: audit.ActorModule, ID: module},
		Action: ActionRead,
		Target: audit.Target{Type: "module", ID: source},
		Details: map[string]string{
			"endpoint": endpoint, "outcome": outcome, "count": strconv.Itoa(count),
		},
	})
	return err
}

// countOf returns the length of the array key of a checked body.
func countOf(body []byte, key string) int {
	var page map[string]json.RawMessage
	if json.Unmarshal(body, &page) != nil {
		return 0
	}
	var list []json.RawMessage
	if json.Unmarshal(page[key], &list) != nil {
		return 0
	}
	return len(list)
}
