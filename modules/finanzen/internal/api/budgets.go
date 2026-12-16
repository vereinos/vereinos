package api

import (
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// listBudgets is GET /api/years/{year}/budgets: every version with its
// totals and lines_sha256, current and opened; for a fiscal year and the
// year after the last one.
func (s *server) listBudgets(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	b, err := s.Store.Budgets(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, b)
}

// getBudget is GET /api/budgets/{id}: a version with its lines and the
// sums of every area.
func (s *server) getBudget(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	d, err := s.Store.Budget(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// createBudget is POST /api/years/{year}/budgets with the body {} or
// {"copy_from": id}, the current version of the year before (F5-iv): 201
// with the new draft.
func (s *server) createBudget(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in struct {
		CopyFrom *string `json:"copy_from"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	from := ""
	if in.CopyFrom != nil {
		if *in.CopyFrom == "" {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		from = *in.CopyFrom
	}
	d, err := s.Store.CreateBudget(r.Context(), year, sess.Sub, from)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// budgetLinesInput is PUT /api/budgets/{id}/lines; every field of a line
// is required, and so is lines_sha256 of the lines the change is based on.
type budgetLinesInput struct {
	Lines []struct {
		CategoryID  *string `json:"category_id"`
		Area        *string `json:"area"`
		Direction   *string `json:"direction"`
		AmountCents *int64  `json:"amount_cents"`
	} `json:"lines"`
	LinesSHA256 *string `json:"lines_sha256"`
}

// putBudgetLines is PUT /api/budgets/{id}/lines: replaces every line of
// the draft, if it still has lines_sha256, and answers it with the new one.
func (s *server) putBudgetLines(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in budgetLinesInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Lines == nil || len(in.Lines) > store.MaxBudgetLines || in.LinesSHA256 == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	lines := make([]store.BudgetLineInput, 0, len(in.Lines))
	for _, l := range in.Lines {
		if l.CategoryID == nil || l.Area == nil || l.Direction == nil || l.AmountCents == nil {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		lines = append(lines, store.BudgetLineInput{CategoryID: *l.CategoryID, Area: *l.Area, Direction: *l.Direction, AmountCents: *l.AmountCents})
	}
	d, err := s.Store.SetBudgetLines(r.Context(), r.PathValue("id"), lines, *in.LinesSHA256, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// adoptInput is POST /api/budgets/{id}/adopt.
type adoptInput struct {
	Confirm     bool    `json:"confirm"`
	AdoptedOn   *string `json:"adopted_on"`
	AdoptedBody *string `json:"adopted_body"`
	AdoptedRef  *string `json:"adopted_ref"`
	LinesSHA256 *string `json:"lines_sha256"`
}

// adoptBudget is POST /api/budgets/{id}/adopt: records the decision on
// exactly the lines shown (lines_sha256); adopted_ref is never logged.
func (s *server) adoptBudget(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in adoptInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.AdoptedOn == nil || in.AdoptedBody == nil || in.LinesSHA256 == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, err := s.Store.AdoptBudget(r.Context(), r.PathValue("id"), store.AdoptInput{AdoptedOn: *in.AdoptedOn, AdoptedBody: *in.AdoptedBody,
		AdoptedRef: in.AdoptedRef, LinesSHA256: *in.LinesSHA256}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// discardBudget is DELETE /api/budgets/{id}: 204.
func (s *server) discardBudget(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	if err := s.Store.DiscardBudget(r.Context(), r.PathValue("id"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
