package api

import (
	"crypto/sha256"
	"errors"
	"net/http"
	"slices"
	"sync"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/inbox"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// getAuditReconciliation is GET /api/years/{year}/audit/reconciliation
// (F8-iv): every connected source of the ledger inbox against its IDs of
// the year, live. The answer is held in memory for the caller and the
// year (heldReconciliations), so that it can be recorded (F8-iv-b); the
// database gets nothing. 429 reconciliation_busy while one runs or
// shortly after the caller's last one; without sign-in to the core every
// source is unavailable.
func (s *server) getAuditReconciliation(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	years, err := s.Store.Years(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !slices.ContainsFunc(years, func(y store.Year) bool { return y.Year == year }) {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	if s.Inbox == nil {
		sources, err := s.Store.LedgerSources(r.Context())
		if err != nil {
			s.fail(w, r, err)
			return
		}
		rec := inbox.Unreachable(year, sources, time.Now())
		s.held.put(sess.Sub, rec)
		writeJSON(w, http.StatusOK, rec)
		return
	}
	rec, err := s.Inbox.Reconcile(r.Context(), year, sess.Sub)
	if errors.Is(err, inbox.ErrReconcileBusy) {
		w.Header().Set("Retry-After", "5")
		apiError(w, http.StatusTooManyRequests, "reconciliation_busy")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.held.put(sess.Sub, rec)
	writeJSON(w, http.StatusOK, rec)
}

// HeldReconciliationTTL is how long a reconciliation stays recordable.
const HeldReconciliationTTL = 15 * time.Minute

// maxHeld bounds the reconciliations held at once; the oldest goes first.
const maxHeld = 256

// heldKey is an account, as a hash of its sub, and a year.
type heldKey struct {
	account [sha256.Size]byte
	year    int
}

type heldReconciliation struct {
	checkedAt string
	sources   []store.RecordedSource
	at        time.Time
}

// heldReconciliations is the last reconciliation per account and year,
// cut to what a recorded state keeps (inbox.Recorded): no lists of
// entries, no kinds, no sub (the key is its hash). Only in memory, gone
// after HeldReconciliationTTL or a restart.
type heldReconciliations struct {
	mu   sync.Mutex
	now  func() time.Time
	held map[heldKey]heldReconciliation
}

func newHeldReconciliations(now func() time.Time) *heldReconciliations {
	return &heldReconciliations{now: now, held: map[heldKey]heldReconciliation{}}
}

func keyOf(sub string, year int) heldKey {
	return heldKey{account: sha256.Sum256([]byte(sub)), year: year}
}

// put holds rec for sub in place of its last one of the same year.
func (h *heldReconciliations) put(sub string, rec inbox.Reconciliation) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	h.dropExpired(now)
	k := keyOf(sub, rec.Year)
	if _, ok := h.held[k]; !ok && len(h.held) >= maxHeld {
		var oldest heldKey
		first := true
		for key, v := range h.held {
			if first || v.at.Before(h.held[oldest].at) {
				oldest, first = key, false
			}
		}
		delete(h.held, oldest)
	}
	h.held[k] = heldReconciliation{checkedAt: rec.CheckedAt, sources: inbox.Recorded(rec.Sources), at: now}
}

// get is the reconciliation held for sub and year if it is the one of
// checkedAt and not expired.
func (h *heldReconciliations) get(sub string, year int, checkedAt string) (store.ReconciliationInput, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.dropExpired(h.now())
	v, ok := h.held[keyOf(sub, year)]
	if !ok || checkedAt == "" || v.checkedAt != checkedAt {
		return store.ReconciliationInput{}, false
	}
	return store.ReconciliationInput{CheckedAt: v.checkedAt, Sources: slices.Clone(v.sources)}, true
}

func (h *heldReconciliations) dropExpired(now time.Time) {
	for k, v := range h.held {
		if now.Sub(v.at) > HeldReconciliationTTL {
			delete(h.held, k)
		}
	}
}

// recordedView is the answer of the routes of the recorded state.
type recordedView struct {
	Recorded *store.AuditReconciliation `json:"recorded"`
}

// recordAuditReconciliation is POST
// /api/years/{year}/audit/reconciliation/record with {"checked_at"}: it
// records the reconciliation held for the caller and the year with
// exactly that checked_at; the sources are not asked again and the body
// carries no numbers. 409 reconciliation_expired without one.
func (s *server) recordAuditReconciliation(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in struct {
		CheckedAt *string `json:"checked_at"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.CheckedAt == nil || *in.CheckedAt == "" {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	held, ok := s.held.get(sess.Sub, year, *in.CheckedAt)
	if !ok {
		apiError(w, http.StatusConflict, "reconciliation_expired")
		return
	}
	rec, err := s.Store.RecordReconciliation(r.Context(), year, held, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "finanzen: reconciliation recorded", "year", year, "verdict", rec.Verdict, "sources", len(rec.Sources))
	writeJSON(w, http.StatusOK, recordedView{Recorded: &rec})
}

// getRecordedReconciliation is GET
// /api/years/{year}/audit/reconciliation/recorded: the recorded state,
// or {"recorded": null}.
func (s *server) getRecordedReconciliation(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	rec, err := s.Store.RecordedReconciliation(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, recordedView{Recorded: rec})
}
