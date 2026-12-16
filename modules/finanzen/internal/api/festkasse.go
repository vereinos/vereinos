package api

import (
	"errors"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// openFestkasse is POST /api/festkassen: a cash box with open till and
// its change money in one transaction (F3a-ii); with four eyes on 202
// with the approval OPEN_CASH_BOX, nothing opened.
func (s *server) openFestkasse(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.FestkasseInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.OpenFestkasse(r.Context(), in, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) { return s.Store.RequestOpenFestkasse(r.Context(), in, sess.Sub) })
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// closeCashBox is POST /api/accounts/{id}/close {"to_account_id", "day"}:
// the counted balance back to to_account_id and the cash box deactivated;
// with four eyes on 202 with the approval CLOSE_CASH_BOX, nothing
// changed.
func (s *server) closeCashBox(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		ToAccountID string `json:"to_account_id"`
		Day         string `json:"day"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.CloseCashBox(r.Context(), r.PathValue("id"), in.ToAccountID, in.Day, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) {
			return s.Store.RequestCloseCashBox(r.Context(), r.PathValue("id"), in.ToAccountID, in.Day, sess.Sub)
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// requested answers a request with four eyes on: 202 with the approval
// request made and whether notify_role learnt of it.
func (s *server) requested(w http.ResponseWriter, r *http.Request, request func() (store.Approval, error)) {
	a, err := request()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, approvalView{Approval: a, Notified: s.notifyApproval(r, a)})
}
