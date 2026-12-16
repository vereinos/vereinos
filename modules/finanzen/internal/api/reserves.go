package api

import (
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// listReserves is GET /api/years/{year}/reserves: the reserves with their
// figures, the moves of the year and the hints.
func (s *server) listReserves(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	list, err := s.Store.YearReserves(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// getReservesCSV is GET /api/years/{year}/reserves.csv: the reserves of
// the year with a move as CSV file to download, without purpose,
// reference or reason.
func (s *server) getReservesCSV(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	list, err := s.Store.YearReserves(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	file, err := printout.ReservesCSV(list)
	s.writeCSV(w, r, printout.ReservesCSVName(year), file, err)
}

// getReserve is GET /api/reserves/{id}: the reserve with every move and
// the figures of every year.
func (s *server) getReserve(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	d, err := s.Store.Reserve(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// getReserveMovesCSV is GET /api/reserves/{id}/moves.csv: every move of
// the reserve as CSV file to download, named after the id of the store,
// without name, purpose, reference or reason.
func (s *server) getReserveMovesCSV(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	d, err := s.Store.Reserve(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	file, err := printout.ReserveMovesCSV(d)
	s.writeCSV(w, r, printout.ReserveMovesCSVName(d.ID), file, err)
}

// reserveInput is POST /api/reserves; kind and name are required.
type reserveInput struct {
	Kind        *string `json:"kind"`
	Name        *string `json:"name"`
	Purpose     *string `json:"purpose"`
	PlannedYear *int    `json:"planned_year"`
}

// createReserve is POST /api/reserves: 201 with the new reserve.
func (s *server) createReserve(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in reserveInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Kind == nil || in.Name == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	purpose := ""
	if in.Purpose != nil {
		purpose = *in.Purpose
	}
	d, err := s.Store.CreateReserve(r.Context(), store.ReserveInput{Kind: *in.Kind, Name: *in.Name, Purpose: purpose, PlannedYear: in.PlannedYear}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// deleteReserve is DELETE /api/reserves/{id}: 204, only without a move.
func (s *server) deleteReserve(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	if err := s.Store.DeleteReserve(r.Context(), r.PathValue("id"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// reserveMoveInput is POST /api/reserves/{id}/moves; decided_ref is the
// only optional field.
type reserveMoveInput struct {
	Confirm     bool    `json:"confirm"`
	Year        *int    `json:"year"`
	Kind        *string `json:"kind"`
	AmountCents *int64  `json:"amount_cents"`
	DecidedOn   *string `json:"decided_on"`
	DecidedBody *string `json:"decided_body"`
	DecidedRef  *string `json:"decided_ref"`
}

// recordReserveMove is POST /api/reserves/{id}/moves: 201 with the
// reserve and every move; decided_ref is never logged.
func (s *server) recordReserveMove(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in reserveMoveInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Year == nil || in.Kind == nil || in.AmountCents == nil || in.DecidedOn == nil || in.DecidedBody == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, err := s.Store.RecordReserveMove(r.Context(), r.PathValue("id"), store.ReserveMoveInput{Year: *in.Year, Kind: *in.Kind,
		AmountCents: *in.AmountCents, DecidedOn: *in.DecidedOn, DecidedBody: *in.DecidedBody, DecidedRef: in.DecidedRef}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// reverseReserveMove is POST /api/reserve-moves/{id}/reverse with
// {"confirm": true, "reason": …}: 201 with the reserve and every move.
func (s *server) reverseReserveMove(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Confirm bool    `json:"confirm"`
		Reason  *string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Reason == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, err := s.Store.ReverseReserveMove(r.Context(), r.PathValue("id"), *in.Reason, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}
