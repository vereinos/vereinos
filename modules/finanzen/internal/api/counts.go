package api

import (
	"errors"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// countInput is POST /api/accounts/{id}/counts.
type countInput struct {
	CountedOn     *string          `json:"counted_on"`
	Denominations map[string]int64 `json:"denominations"`
	BookCents     *int64           `json:"book_cents"`
	Lines         []lineInput      `json:"lines"`
	Reason        *string          `json:"reason"`
}

// oneQuery returns the query parameter name given exactly once.
func oneQuery(r *http.Request, name string) (string, bool) {
	v := r.URL.Query()[name]
	if len(v) != 1 {
		return "", false
	}
	return v[0], true
}

// getCountPreview is GET /api/accounts/{id}/count?day=YYYY-MM-DD.
func (s *server) getCountPreview(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if !s.ownAccount(w, r, sc) {
		return
	}
	day, ok := oneQuery(r, "day")
	if !ok {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	p, err := s.Store.CountPreview(r.Context(), r.PathValue("id"), day)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// saveCount is POST /api/accounts/{id}/counts; with four eyes on a count
// of a ledger box with a difference is 202 with the approval
// COUNT_DIFFERENCE, nothing saved.
func (s *server) saveCount(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	if !s.ownAccount(w, r, sc) {
		return
	}
	var in countInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.CountedOn == nil || in.BookCents == nil || in.Denominations == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	ci := store.CountInput{CountedOn: *in.CountedOn, Denominations: in.Denominations, BookCents: *in.BookCents, Reason: in.Reason}
	for _, l := range in.Lines {
		ci.Lines = append(ci.Lines, store.NewLine(l))
	}
	c, err := s.Store.SaveCount(r.Context(), r.PathValue("id"), ci, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		s.requested(w, r, func() (store.Approval, error) {
			return s.Store.RequestCountDifference(r.Context(), r.PathValue("id"), ci, sess.Sub)
		})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

// countsView is GET /api/accounts/{id}/counts?year=.
type countsView struct {
	Counts []store.Count `json:"counts"`
}

func (s *server) listCounts(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if !s.ownAccount(w, r, sc) {
		return
	}
	v, ok := oneQuery(r, "year")
	year, valid := parseYear(v)
	if !ok || !valid {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	list, err := s.Store.Counts(r.Context(), r.PathValue("id"), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, countsView{Counts: list})
}

func (s *server) getCount(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if !s.ownAccount(w, r, sc) {
		return
	}
	c, err := s.Store.Count(r.Context(), r.PathValue("id"), r.PathValue("count"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

// getCountReport answers the report of a count to print.
func (s *server) getCountReport(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if !s.ownAccount(w, r, sc) {
		return
	}
	data, err := s.Store.CountReportData(r.Context(), r.PathValue("id"), r.PathValue("count"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := printout.DayReport(data, s.clubName(r.Context()))
	s.writePage(w, r, page, err)
}

// ownAccount answers 404 not_found for an account in the path outside
// sc: for a sub cash box, another account does not exist.
func (s *server) ownAccount(w http.ResponseWriter, r *http.Request, sc scope) bool {
	if !sc.has(r.PathValue("id")) {
		apiError(w, http.StatusNotFound, "not_found")
		return false
	}
	return true
}
