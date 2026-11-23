package api

import (
	"context"
	"net/http"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/session"
	"codeberg.org/oerm/vereinos/modules/beitraege/internal/store"
)

// historyStore is what the page of one key needs from the database; it
// is part of Store.
type historyStore interface {
	ChargeHistory(ctx context.Context, member, feeTypeID, period string) (store.ChargeHistory, error)
	// Today is the current day in the time zone of the club, YYYY-MM-DD.
	Today() string
}

// chargeHistory is GET /api/charge-history?member=&fee_type_id=&period=,
// all three required: {item, held, charges} of the key, every charge
// with its payments, without created_by_sub and retain_until; 404 for a
// key without charges.
func (s *server) chargeHistory(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	f, ok := chargeFilter(w, r)
	if !ok {
		return
	}
	if f.Member == "" || f.FeeTypeID == "" || f.Period == "" {
		apiError(w, http.StatusBadRequest, "invalid")
		return
	}
	out, err := s.Store.ChargeHistory(r.Context(), f.Member, f.FeeTypeID, f.Period)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
