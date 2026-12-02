package inbox

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
	"codeberg.org/oerm/vereinos/sdk/vosconform"
)

// The reconciliation of the ledger inbox with its sources (F8-iv,
// docs/finanzen-verfahren.md section 13): the IDs a source lists for a
// year (GET /api/v1/module/ledger/{module}/ids, vos-ledger-ids.v1)
// against the rows of the inbox. Live on request only; it stores
// nothing, counts no failure and writes no audit.

// The states of a source in a reconciliation.
const (
	StateComplete    = "complete"
	StateUnavailable = store.SourceUnavailable
	StateInvalid     = store.SourceInvalid
	StateMissing     = store.SourceMissing
	StateBusy        = "busy"
	StateTooMany     = "too_many"
	StateChanged     = "changed"
	StateTimeout     = "timeout"
	// StateDisconnected: the source is disconnected (F8-ii-d); it is not
	// asked, and the verdict is never ok.
	StateDisconnected = "disconnected"
)

// The verdicts over every source, in the order they win.
const (
	VerdictNoSources  = "no_sources"
	VerdictDeviations = "deviations"
	VerdictIncomplete = "incomplete"
	VerdictPending    = "pending"
	VerdictOK         = "ok"
)

// MaxIDPages is how many pages of IDs a reconciliation reads at most per
// source.
const MaxIDPages = 50

// idsLimit is limit of every request of IDs.
const idsLimit = vosconform.MaxLedgerIDsPage

// ErrReconcileBusy means a reconciliation runs already, or the same
// account ended one successfully less than Config.ReconcileRest ago.
var ErrReconcileBusy = errors.New("inbox: reconciliation running")

// idsPage is a page of vos-ledger-ids.v1.
type idsPage struct {
	Contract string           `json:"contract"`
	Module   string           `json:"module"`
	Epoch    string           `json:"epoch"`
	Year     int              `json:"year"`
	IDs      []store.SourceID `json:"ids"`
}

// idsPageOf asks the core for the IDs of src in year after after, for at
// most Config.PageTimeout and what is left of ctx; the errors are those
// of page.
func (f *Fetcher) idsPageOf(ctx context.Context, src CoreSource, year int, after int64) (idsPage, error) {
	ctx, cancel := context.WithTimeout(ctx, f.cfg.PageTimeout)
	defer cancel()
	status, body, err := f.get(ctx, "/api/v1/module/ledger/"+url.PathEscape(src.Module)+"/ids?year="+strconv.Itoa(year)+
		"&after="+strconv.FormatInt(after, 10)+"&limit="+strconv.Itoa(idsLimit))
	switch {
	case err != nil:
		return idsPage{}, &fetchError{code: store.SourceUnavailable}
	case status == http.StatusTooManyRequests:
		return idsPage{}, &fetchError{busy: true, status: status}
	case status == http.StatusBadGateway:
		return idsPage{}, &fetchError{code: store.SourceInvalid, status: status}
	case status == http.StatusNotFound:
		return idsPage{}, &fetchError{code: store.SourceMissing, status: status}
	case status != http.StatusOK:
		return idsPage{}, &fetchError{code: store.SourceUnavailable, status: status}
	}
	var p idsPage
	if vosconform.ValidateLedgerIDs(body, src.Module, year, after, idsLimit) != nil || strict(body, &p) != nil {
		return idsPage{}, &fetchError{code: store.SourceInvalid, status: status}
	}
	return p, nil
}

// YearIDs reads the IDs of src in year page by page up to the first
// shorter page, at most MaxIDPages, and returns them with their epoch and
// the state of the source: complete, or why not.
func (f *Fetcher) YearIDs(ctx context.Context, src CoreSource, year int) ([]store.SourceID, string, string) {
	type key struct {
		id  string
		rev int
	}
	seen := map[key]bool{}
	var ids []store.SourceID
	var epoch string
	after := int64(0)
	for pages := 0; ; pages++ {
		if pages >= MaxIDPages {
			return nil, "", StateTooMany
		}
		if ctx.Err() != nil {
			return nil, "", StateTimeout
		}
		p, err := f.idsPageOf(ctx, src, year, after)
		var fe *fetchError
		if errors.As(err, &fe) && fe.busy && sleep(ctx, f.cfg.BusyWait) {
			p, err = f.idsPageOf(ctx, src, year, after)
		}
		switch {
		case err != nil && ctx.Err() != nil:
			return nil, "", StateTimeout
		case errors.As(err, &fe) && fe.busy:
			return nil, "", StateBusy
		case errors.As(err, &fe):
			return nil, "", fe.code
		case err != nil:
			return nil, "", StateUnavailable
		case pages > 0 && p.Epoch != epoch:
			return nil, "", StateChanged
		}
		epoch = p.Epoch
		for _, id := range p.IDs {
			k := key{id.ID, id.Rev}
			if seen[k] {
				// Each page is checked by itself; across pages the same
				// (id, rev) twice does not fit the contract either.
				return nil, "", StateInvalid
			}
			seen[k] = true
			ids = append(ids, id)
			after = id.Seq
		}
		if len(p.IDs) < idsLimit {
			return ids, epoch, StateComplete
		}
	}
}

// SourceReconciliation is the reconciliation of one connected source.
// Name and Kinds are what the core says of it, nil when it did not
// answer or no longer lists it; Groups is nil unless State is complete.
type SourceReconciliation struct {
	Module       string                             `json:"module"`
	Name         *Name                              `json:"name"`
	Kinds        []Kind                             `json:"kinds"`
	CutoffOn     string                             `json:"cutoff_on"`
	State        string                             `json:"state"`
	Groups       *store.ReconcileGroups             `json:"groups"`
	GoneItems    store.AuditList[store.GoneItem]    `json:"gone_items"`
	MissingItems store.AuditList[store.MissingItem] `json:"missing_items"`
	// DisconnectedAt is set for a source in state disconnected.
	DisconnectedAt *string `json:"disconnected_at"`
}

// Reconciliation is GET /api/years/{year}/audit/reconciliation.
type Reconciliation struct {
	Year      int                    `json:"year"`
	CheckedAt string                 `json:"checked_at"`
	Verdict   string                 `json:"verdict"`
	Sources   []SourceReconciliation `json:"sources"`
}

// DisconnectedInVerdict decides how a disconnected source counts in the
// verdict (F8-ii-d): true makes it incomplete, so the verdict is never ok
// while one is disconnected; false would leave it out. The maintainer may
// still change it here; the pages and help say why the verdict is
// incomplete.
const DisconnectedInVerdict = true

// Verdict is the verdict over sources: no_sources without one,
// deviations if any source has gone or missing_in_cash, incomplete if any
// is not complete (a disconnected one as DisconnectedInVerdict says),
// pending if any has open or not_fetched, ok only when none of these
// holds.
func Verdict(sources []SourceReconciliation) string {
	if len(sources) == 0 {
		return VerdictNoSources
	}
	deviations, incomplete, pending := false, false, false
	for _, s := range sources {
		if s.State == StateDisconnected && !DisconnectedInVerdict {
			continue
		}
		if s.State != StateComplete || s.Groups == nil {
			incomplete = true
			continue
		}
		g := s.Groups
		deviations = deviations || g.Gone.Count > 0 || g.MissingInCash.Count > 0
		pending = pending || g.Open.Count > 0 || g.NotFetched.Count > 0
	}
	switch {
	case deviations:
		return VerdictDeviations
	case incomplete:
		return VerdictIncomplete
	case pending:
		return VerdictPending
	}
	return VerdictOK
}

// newSourceReconciliation is src in state, not reconciled yet; a
// disconnected source is always in state disconnected.
func newSourceReconciliation(src store.LedgerSource, state string) SourceReconciliation {
	if src.DisconnectedAt != nil {
		state = StateDisconnected
	}
	return SourceReconciliation{Module: src.Module, CutoffOn: src.CutoffOn, State: state, DisconnectedAt: src.DisconnectedAt,
		GoneItems: store.EmptyAuditList[store.GoneItem](), MissingItems: store.EmptyAuditList[store.MissingItem]()}
}

// Unreachable is the reconciliation of year when the treasury cannot ask
// the core at all (sign-in not configured): every source unavailable.
func Unreachable(year int, sources []store.LedgerSource, now time.Time) Reconciliation {
	out := Reconciliation{Year: year, CheckedAt: now.UTC().Format(time.RFC3339), Sources: []SourceReconciliation{}}
	for _, src := range sources {
		out.Sources = append(out.Sources, newSourceReconciliation(src, StateUnavailable))
	}
	out.Verdict = Verdict(out.Sources)
	return out
}

// Reconcile reconciles every connected source with its IDs of year, one
// after the other within Config.ManualBudget; the sources the budget does
// not reach are timeout. One reconciliation at a time, and the account sub
// starts none within Config.ReconcileRest after its last successful one, else
// ErrReconcileBusy: so nobody holds the one place by asking in a loop. It
// runs beside a fetch. Errors are those of the store.
func (f *Fetcher) Reconcile(ctx context.Context, year int, sub string) (Reconciliation, error) {
	select {
	case f.reconciling <- struct{}{}:
	default:
		return Reconciliation{}, ErrReconcileBusy
	}
	defer func() { <-f.reconciling }()
	if !f.reconcileMay(sub) {
		return Reconciliation{}, ErrReconcileBusy
	}
	ctx, cancel := context.WithTimeout(ctx, f.cfg.ManualBudget)
	defer cancel()
	out, err := f.reconcile(ctx, year)
	// Only a run that ended within its budget, with its caller still
	// waiting, rests the account: after a failure, a cancel or a timeout
	// the next try may come at once.
	if err == nil && ctx.Err() == nil {
		f.reconcileEnded(sub)
	}
	return out, err
}

// reconcile is one run of Reconcile within the budget of ctx.
func (f *Fetcher) reconcile(ctx context.Context, year int) (Reconciliation, error) {
	start := time.Now()
	// The store reads only; the budget running out between two sources
	// must not turn into an error of the treasury.
	db := context.WithoutCancel(ctx)
	connected, err := f.cfg.Store.LedgerSources(db)
	if err != nil {
		return Reconciliation{}, err
	}
	out := Reconciliation{Year: year, Sources: []SourceReconciliation{}}
	var core []CoreSource
	var coreErr error
	if slices.ContainsFunc(connected, func(src store.LedgerSource) bool { return !disconnected(src) }) {
		core, coreErr = f.CoreSources(ctx)
	}
	log := f.cfg.Logger
	for _, src := range connected {
		res := newSourceReconciliation(src, StateComplete)
		var cs *CoreSource
		for i := range core {
			if core[i].Module == src.Module {
				cs = &core[i]
			}
		}
		if cs != nil {
			name := cs.Name
			res.Name, res.Kinds = &name, cs.Kinds
		}
		began := time.Now()
		ids := 0
		switch {
		case disconnected(src):
			// Not asked: the state says why, the verdict is incomplete.
		case ctx.Err() != nil:
			res.State = StateTimeout
		case coreErr != nil:
			res.State = StateUnavailable
		case cs == nil:
			res.State = StateMissing
		default:
			// The rows before the IDs: what a fetch beside stores in
			// between is above the cursor read here, so not_fetched, never
			// gone.
			in, err := f.cfg.Store.ReconcileRows(db, src.Module, year)
			if errors.Is(err, store.ErrNotFound) {
				// Gone from the list since it was read above.
				res.State = StateMissing
				break
			}
			if err != nil {
				return Reconciliation{}, err
			}
			if in.DisconnectedAt != nil {
				// Disconnected since the list above: not asked either.
				res.State, res.DisconnectedAt = StateDisconnected, in.DisconnectedAt
				break
			}
			list, epoch, state := f.YearIDs(ctx, *cs, year)
			res.State, ids = state, len(list)
			if state == StateComplete {
				r := store.Reconcile(in.Rows, in.Cursor, in.Epoch, list, epoch)
				res.Groups, res.GoneItems, res.MissingItems = &r.Groups, r.GoneItems, r.MissingItems
			}
		}
		attrs := []any{"source", src.Module, "year", year, "state", res.State, "ids", ids, "duration_ms", time.Since(began).Milliseconds()}
		if res.Groups != nil {
			attrs = append(attrs, "gone", res.Groups.Gone.Count, "missing_in_cash", res.Groups.MissingInCash.Count,
				"not_fetched", res.Groups.NotFetched.Count, "open", res.Groups.Open.Count)
		}
		log.InfoContext(ctx, "finanzen: inbox reconciled", attrs...)
		out.Sources = append(out.Sources, res)
	}
	out.Verdict = Verdict(out.Sources)
	out.CheckedAt = time.Now().UTC().Format(time.RFC3339)
	log.InfoContext(ctx, "finanzen: inbox reconciliation", "year", year, "sources", len(out.Sources), "verdict", out.Verdict,
		"duration_ms", time.Since(start).Milliseconds())
	return out, nil
}

// reconcileMay says whether sub may start a reconciliation now; it drops
// the rests that are over.
func (f *Fetcher) reconcileMay(sub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for k, until := range f.reconcileRest {
		if !now.Before(until) {
			delete(f.reconcileRest, k)
		}
	}
	_, resting := f.reconcileRest[sub]
	return !resting
}

// reconcileEnded starts the rest of sub.
func (f *Fetcher) reconcileEnded(sub string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reconcileRest[sub] = time.Now().Add(f.cfg.ReconcileRest)
}
