package api

import (
	"net/http"

	"github.com/vereinos/vereinos/modules/finanzen/internal/printout"
	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
)

// auditMe is the part of the audit page for the session: whether it kept
// the books of the year (the UI locks its buttons), the rights it holds
// besides finanzen.pruefen and whether it signed the open draft.
type auditMe struct {
	Conflict   bool     `json:"conflict"`
	HeldRights []string `json:"held_rights"`
	Signed     bool     `json:"signed"`
}

// auditView is GET /api/years/{year}/audit.
type auditView struct {
	store.AuditPage
	Me auditMe `json:"me"`
}

// heldRights are the rights of sess among store.AuditorRights.
func heldRights(sess *session.Session) []string {
	out := []string{}
	for _, r := range store.AuditorRights {
		if sess.Has(r) {
			out = append(out, r)
		}
	}
	return out
}

// getAudit is GET /api/years/{year}/audit: the facts of the audit page,
// facts_sha256, the open draft with its signatures, the audit note and
// me. It works for an open year too.
func (s *server) getAudit(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	page, err := s.Store.AuditPage(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	conflict, err := s.Store.AuditorConflict(r.Context(), year, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	me := auditMe{Conflict: conflict, HeldRights: heldRights(sess), Signed: page.Draft != nil && page.Draft.SignedBy(sess.Sub)}
	writeJSON(w, http.StatusOK, auditView{AuditPage: page, Me: me})
}

// auditDraftInput is POST /api/years/{year}/audit/drafts.
type auditDraftInput struct {
	Confirm          bool    `json:"confirm"`
	FactsSHA256      *string `json:"facts_sha256"`
	AuditedOn        *string `json:"audited_on"`
	Result           *string `json:"result"`
	Findings         *string `json:"findings"`
	Discharge        *string `json:"discharge"`
	AuditorsExpected *int    `json:"auditors_expected"`
}

// createAuditDraft is POST /api/years/{year}/audit/drafts: 201 with the
// draft, its sample and no signature yet.
func (s *server) createAuditDraft(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrYearNotFound)
		return
	}
	var in auditDraftInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.FactsSHA256 == nil || in.AuditedOn == nil || in.Result == nil || in.Discharge == nil || in.AuditorsExpected == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, err := s.Store.CreateAuditDraft(r.Context(), year, store.AuditDraftInput{FactsSHA256: *in.FactsSHA256, AuditedOn: *in.AuditedOn,
		Result: *in.Result, Findings: in.Findings, Discharge: *in.Discharge, AuditorsExpected: *in.AuditorsExpected}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// signInput is POST /api/audit-drafts/{id}/sign.
type signInput struct {
	Confirm     bool    `json:"confirm"`
	DisplayName *string `json:"display_name"`
}

// signedView is the answer of a signature: the draft and, after the
// last signature, the audit note.
type signedView struct {
	Draft store.AuditDraft `json:"draft"`
	Audit *store.AuditNote `json:"audit"`
}

// signAuditDraft is POST /api/audit-drafts/{id}/sign with the name the
// auditor types; the name is never logged.
func (s *server) signAuditDraft(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in signInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.DisplayName == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, note, err := s.Store.SignAuditDraft(r.Context(), r.PathValue("id"), *in.DisplayName, heldRights(sess), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, signedView{Draft: d, Audit: note})
}

// discardAuditDraft is POST /api/audit-drafts/{id}/discard.
func (s *server) discardAuditDraft(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	var in struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	d, err := s.Store.DiscardAuditDraft(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// getAuditDraftReport is GET /api/audit-drafts/{id}/report: the report
// of a draft to print, marked "Entwurf". The recorded reconciliation only
// with finanzen.lesen beside finanzen.pruefen: its numbers are those of
// the ledger inbox.
func (s *server) getAuditDraftReport(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
	rep, err := s.Store.AuditDraftReport(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !sess.Has(RightRead) {
		rep.Reconciliation = nil
	}
	page, err := printout.Audit(rep, s.clubName(r.Context()))
	s.writePage(w, r, page, err)
}

// getAuditReport is GET /api/years/{year}/audit/report: the report of
// the audit note to print; 404 without one.
func (s *server) getAuditReport(w http.ResponseWriter, r *http.Request, _ *session.Session, _ scope) {
	year, ok := parseYear(r.PathValue("year"))
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	rep, err := s.Store.YearAuditReport(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := printout.Audit(rep, s.clubName(r.Context()))
	s.writePage(w, r, page, err)
}
