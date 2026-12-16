package api

import (
	"errors"
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// getClosing is GET /api/years/{year}/closing: checklist, preview,
// checklist_sha256, the closings so far, the requests to reopen (mine for
// the session's own) and reopen_blocked.
func (s *server) getClosing(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	c, err := s.Store.YearChecklist(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for i := range c.Reopenings {
		c.Reopenings[i].Mine = c.Reopenings[i].RequestedBy(sess.Sub)
	}
	writeJSON(w, http.StatusOK, c)
}

// closeInput is POST /api/years/{year}/close.
type closeInput struct {
	Confirm         bool    `json:"confirm"`
	ChecklistSHA256 *string `json:"checklist_sha256"`
	Bank            []struct {
		AccountID      string `json:"account_id"`
		StatementCents *int64 `json:"statement_cents"`
	} `json:"bank"`
	Corrections []struct {
		AccountID string  `json:"account_id"`
		Area      string  `json:"area"`
		Reason    *string `json:"reason"`
	} `json:"corrections"`
}

// closeYear is POST /api/years/{year}/close: confirm true (400
// unconfirmed otherwise), the checklist_sha256 of GET …/closing and the
// statement of every bank account of its bank list; corrections (may be
// left out) carries a carry correction for every account of a
// correctable conflict of carry_possible (F4a-iii). It answers the
// closing; with four eyes on 202 with the approval CLOSE_YEAR, the year
// still open.
func (s *server) closeYear(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in closeInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ChecklistSHA256 == nil || in.Bank == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	ci := store.CloseInput{ChecklistSHA256: *in.ChecklistSHA256, Bank: make([]store.BankStatement, 0, len(in.Bank))}
	for _, b := range in.Bank {
		if b.StatementCents == nil {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		ci.Bank = append(ci.Bank, store.BankStatement{AccountID: b.AccountID, StatementCents: *b.StatementCents})
	}
	for _, c := range in.Corrections {
		if c.Reason == nil {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		ci.Corrections = append(ci.Corrections, store.CarryCorrectionInput{AccountID: c.AccountID, Area: c.Area, Reason: *c.Reason})
	}
	c, err := s.Store.CloseYear(r.Context(), year, ci, sess.Sub)
	if errors.Is(err, store.ErrFourEyes) {
		a, err := s.Store.RequestClose(r.Context(), year, ci, sess.Sub)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusAccepted, approvalView{Approval: a, Notified: s.notifyApproval(r, a)})
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}
