package api

import (
	"net/http"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// openFestkasse is POST /api/festkassen: a cash box with open till and
// its change money in one transaction (F3a-ii).
func (s *server) openFestkasse(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in store.FestkasseInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.OpenFestkasse(r.Context(), in, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// closeCashBox is POST /api/accounts/{id}/close {"to_account_id", "day"}:
// the counted balance back to to_account_id and the cash box deactivated.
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
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}
