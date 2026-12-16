package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// The ledger inbox (F8-i): sources with their cutoff, "Jetzt abholen" and
// the stored proposals. Texts of a source go out as JSON strings only.

// Inbox fetches the sources over the core (*inbox.Fetcher).
type Inbox interface {
	Fetch(ctx context.Context, module, sub string) ([]inbox.Result, error)
	// CoreSources bounds its request itself (inbox.SourcesTimeout).
	CoreSources(ctx context.Context) ([]inbox.CoreSource, error)
	// Reconcile bounds itself (inbox.ManualBudget, F8-iv).
	Reconcile(ctx context.Context, year int, sub string) (inbox.Reconciliation, error)
}

// errUnknownSource means the core lists no such source.
var errUnknownSource = errors.New("unknown source")

// inboxFail answers the errors of the inbox, then those of fail.
func (s *server) inboxFail(w http.ResponseWriter, r *http.Request, err error) {
	var changed *store.SourceChangedError
	switch {
	case errors.Is(err, store.ErrInvalidCutoff):
		apiError(w, http.StatusBadRequest, "invalid_cutoff")
	case errors.Is(err, store.ErrNoOpenYear):
		apiError(w, http.StatusConflict, "no_open_year")
	case errors.Is(err, store.ErrAlreadyConnected):
		apiError(w, http.StatusConflict, "already_connected")
	case errors.Is(err, store.ErrTooManySources):
		apiError(w, http.StatusConflict, "too_many_sources")
	case errors.Is(err, store.ErrSourceBooked):
		apiError(w, http.StatusConflict, "source_booked")
	case errors.Is(err, store.ErrSourceDisconnected):
		apiError(w, http.StatusConflict, "source_disconnected")
	case errors.As(err, &changed):
		writeJSON(w, http.StatusConflict, map[string]any{"error": "source_changed", "open": changed.Open})
	case errors.Is(err, inbox.ErrFetchRunning):
		apiError(w, http.StatusConflict, "fetch_running")
	case errors.Is(err, errUnknownSource):
		apiError(w, http.StatusNotFound, "unknown_source")
	case errors.Is(err, inbox.ErrCoreUnavailable):
		s.fail(w, r, errCoreUnavailable)
	default:
		s.fail(w, r, err)
	}
}

// coreSources asks the core for its sources; errCoreUnavailable without
// an inbox (sign-in not configured).
func (s *server) coreSources(ctx context.Context) ([]inbox.CoreSource, error) {
	if s.Inbox == nil {
		return nil, errCoreUnavailable
	}
	return s.Inbox.CoreSources(ctx)
}

// sourceView is a connected source with what the core says of it; name,
// kinds and reachable are null when the core did not answer or no longer
// lists it.
type sourceView struct {
	store.LedgerSource
	Name      *inbox.Name  `json:"name"`
	Kinds     []inbox.Kind `json:"kinds"`
	Reachable *bool        `json:"reachable"`
}

// inboxSourcesView is GET /api/inbox/sources.
type inboxSourcesView struct {
	Sources       []sourceView       `json:"sources"`
	Available     []inbox.CoreSource `json:"available"`
	CutoffDefault *string            `json:"cutoff_default"`
}

func (s *server) getInboxSources(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	connected, err := s.Store.LedgerSources(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cutoff, err := s.Store.CutoffDefault(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	core, coreErr := s.coreSources(r.Context())
	if coreErr != nil {
		s.log.WarnContext(r.Context(), "inbox: core sources unavailable", "route", r.Pattern)
	}
	out := inboxSourcesView{Sources: []sourceView{}, Available: []inbox.CoreSource{}, CutoffDefault: cutoff}
	known := map[string]bool{}
	for _, src := range connected {
		v := sourceView{LedgerSource: src}
		known[src.Module] = true
		for _, cs := range core {
			if cs.Module == src.Module {
				name, reachable := cs.Name, cs.Reachable
				v.Name, v.Kinds, v.Reachable = &name, cs.Kinds, &reachable
			}
		}
		if v.Reachable == nil && coreErr == nil {
			// The core answered but no longer lists the source.
			unreachable := false
			v.Reachable = &unreachable
		}
		out.Sources = append(out.Sources, v)
	}
	for _, cs := range core {
		if !known[cs.Module] {
			out.Available = append(out.Available, cs)
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// getInboxSummary is GET /api/inbox/summary: the counts behind the hint
// on the overview and the cash book, from the store only, without asking
// the core.
func (s *server) getInboxSummary(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	sum, err := s.Store.InboxSummary(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

func (s *server) connectInboxSource(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Module   string `json:"module"`
		CutoffOn string `json:"cutoff_on"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case !store.ValidSourceID(in.Module):
		s.fail(w, r, store.ErrInvalid)
		return
	case in.CutoffOn == "":
		s.inboxFail(w, r, store.ErrInvalidCutoff)
		return
	}
	core, err := s.coreSources(r.Context())
	if err != nil {
		s.inboxFail(w, r, err)
		return
	}
	listed := false
	for _, cs := range core {
		listed = listed || cs.Module == in.Module
	}
	if !listed {
		s.inboxFail(w, r, errUnknownSource)
		return
	}
	src, err := s.Store.ConnectSource(r.Context(), in.Module, in.CutoffOn, sess.Sub)
	if err != nil {
		s.inboxFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, src)
}

func (s *server) fetchInbox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Module string `json:"module"`
	}
	raw, err := io.ReadAll(r.Body)
	var tooLarge *http.MaxBytesError
	if errors.As(err, &tooLarge) {
		s.fail(w, r, errTooLarge)
		return
	}
	// An empty body fetches every source.
	if len(bytes.TrimSpace(raw)) > 0 {
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if err := decode(r, &in); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	if in.Module != "" && !store.ValidSourceID(in.Module) {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	if s.Inbox == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	results, err := s.Inbox.Fetch(r.Context(), in.Module, sess.Sub)
	if err != nil {
		s.inboxFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"results": results})
}

// inboxView is GET /api/inbox.
type inboxView struct {
	Entries []store.InboxItem `json:"entries"`
	More    bool              `json:"more"`
}

func (s *server) listInbox(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	q := r.URL.Query()
	for name, v := range q {
		switch name {
		case "source", "state", "year", "conflict", "after", "limit":
		default:
			s.fail(w, r, store.ErrInvalid)
			return
		}
		if len(v) != 1 {
			s.fail(w, r, store.ErrInvalid)
			return
		}
	}
	f := store.InboxFilter{Source: q.Get("source"), State: q.Get("state")}
	ok := true
	if v := q.Get("year"); v != "" {
		f.Year, ok = parseYear(v)
	}
	switch q.Get("conflict") {
	case "":
	case "true", "false":
		c := q.Get("conflict") == "true"
		f.Conflict = &c
	default:
		ok = false
	}
	after, ok2 := number(q.Get("after"), 0)
	limit, ok3 := number(q.Get("limit"), defaultListLimit)
	f.After, f.Limit = int64(after), limit
	if !ok || !ok2 || !ok3 {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, more, err := s.Store.InboxEntries(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, inboxView{Entries: list, More: more})
}

// changeInboxCutoff is POST /api/inbox/sources/{module}/cutoff: with
// preview the counts of the change without it.
func (s *server) changeInboxCutoff(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	module := r.PathValue("module")
	if !store.ValidSourceID(module) {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		CutoffOn string `json:"cutoff_on"`
		Preview  bool   `json:"preview"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.ChangeCutoff(r.Context(), module, in.CutoffOn, sess.Sub, in.Preview)
	if err != nil {
		s.inboxFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// disconnectInboxSource is POST /api/inbox/sources/{module}/disconnect
// (F8-ii-d) with open, the number of open proposals the question named.
func (s *server) disconnectInboxSource(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	module := r.PathValue("module")
	if !store.ValidSourceID(module) {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	var in struct {
		Open *int `json:"open"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Open == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.DisconnectSource(r.Context(), module, *in.Open, sess.Sub)
	if err != nil {
		s.inboxFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
