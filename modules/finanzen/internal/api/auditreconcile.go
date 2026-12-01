package api

import (
	"errors"
	"net/http"
	"slices"
	"time"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/inbox"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// getAuditReconciliation is GET /api/years/{year}/audit/reconciliation
// (F8-iv): every connected source of the ledger inbox against its IDs of
// the year, live, nothing stored. 429 reconciliation_busy while one runs
// or shortly after the caller's last one;
// without sign-in to the core every source is unavailable.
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
		writeJSON(w, http.StatusOK, inbox.Unreachable(year, sources, time.Now()))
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
	writeJSON(w, http.StatusOK, rec)
}
