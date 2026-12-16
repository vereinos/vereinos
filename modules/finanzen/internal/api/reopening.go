package api

import (
	"context"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// reopenInput is POST /api/years/{year}/reopenings.
type reopenInput struct {
	Confirm   bool    `json:"confirm"`
	Reason    *string `json:"reason"`
	ClosingID *string `json:"closing_id"`
}

// requestReopen is POST /api/years/{year}/reopenings: confirm true, the
// reason (1–140 characters, never logged) and the closing_id of the last
// closing the person saw. 201 with the request, PENDING.
func (s *server) requestReopen(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in reopenInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Reason == nil || in.ClosingID == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	ro, err := s.Store.RequestReopen(r.Context(), year, *in.Reason, *in.ClosingID, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, ro)
}

// decisionInput is POST /api/reopenings/{id}/confirm and …/cancel.
type decisionInput struct {
	Confirm bool `json:"confirm"`
}

// confirmReopen is POST /api/reopenings/{id}/confirm: another account
// than the requesting one confirms; the year is OPEN again.
func (s *server) confirmReopen(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	s.decideReopen(w, r, sess, s.Store.ConfirmReopen)
}

// cancelReopen is POST /api/reopenings/{id}/cancel: WITHDRAWN for the
// requesting account, DECLINED for any other.
func (s *server) cancelReopen(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	s.decideReopen(w, r, sess, s.Store.CancelReopen)
}

func (s *server) decideReopen(w http.ResponseWriter, r *http.Request, sess *session.Session,
	act func(ctx context.Context, id, sub string) (store.Reopening, error)) {
	var in decisionInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	ro, err := act(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ro.Mine = ro.RequestedBy(sess.Sub)
	writeJSON(w, http.StatusOK, ro)
}
