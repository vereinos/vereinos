package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"

	"github.com/vereinos/vereinos/modules/beitraege/internal/printout"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// knownMembers answers 400 invalid when a pseudonym is not in the
// register of the core, or 503 core_unavailable, and returns false.
func (s *server) knownMembers(w http.ResponseWriter, r *http.Request, members ...string) bool {
	if len(members) == 0 {
		return true
	}
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return false
	}
	ok, err := s.Directory.MembersKnown(r.Context(), members...)
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return false
	}
	if !ok {
		s.fail(w, r, store.ErrInvalid)
	}
	return ok
}

// keyFor answers the error of the data key for use and returns false, or
// returns true.
func (s *server) keyFor(w http.ResponseWriter, r *http.Request, use store.KeyUse) bool {
	if err := s.Store.CheckKey(use); err != nil {
		s.fail(w, r, err)
		return false
	}
	return true
}

func (s *server) listMandates(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Mandates(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getMandate(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Mandate(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// createMandate is POST /api/mandates {holder_name, holder_member
// (pseudonym or null, required), iban, signed_on, members,
// allow_duplicate?}.
func (s *server) createMandate(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		HolderName     *string         `json:"holder_name"`
		HolderMember   json.RawMessage `json:"holder_member"`
		IBAN           *string         `json:"iban"`
		SignedOn       *string         `json:"signed_on"`
		Members        []string        `json:"members"`
		AllowDuplicate bool            `json:"allow_duplicate"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var holder *string
	if in.HolderName == nil || in.HolderMember == nil || in.IBAN == nil || in.SignedOn == nil ||
		json.Unmarshal(in.HolderMember, &holder) != nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	m := store.NewMandate{HolderName: *in.HolderName, HolderMember: holder, IBAN: *in.IBAN, SignedOn: *in.SignedOn,
		Members: in.Members, AllowDuplicate: in.AllowDuplicate}
	if err := m.Validate(s.Store.Today()); err != nil {
		s.fail(w, r, err)
		return
	}
	people := slices.Clone(m.Members)
	if holder != nil && !slices.Contains(people, *holder) {
		people = append(people, *holder)
	}
	if !s.knownMembers(w, r, people...) {
		return
	}
	out, err := s.Store.CreateMandate(r.Context(), m, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

// putMandatePayers is PUT /api/mandates/{id}/payers {members}: the
// members whose fees are collected through the mandate; none ends it.
func (s *server) putMandatePayers(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		Members []string `json:"members"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := store.ValidMembers(in.Members); err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.knownMembers(w, r, in.Members...) {
		return
	}
	out, err := s.Store.SetMandatePayers(r.Context(), r.PathValue("id"), in.Members, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// showIBAN is POST /api/mandates/{id}/iban {}: the full IBAN, written to
// the audit log first.
func (s *server) showIBAN(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct{}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	iban, err := s.Store.ShowIBAN(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, map[string]string{"iban": iban})
}

// deleteMandate is DELETE /api/mandates/{id}, for a mandate entered by
// mistake and never collected.
func (s *server) deleteMandate(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForMandateWrite) {
		return
	}
	if err := s.Store.DeleteMandate(r.Context(), r.PathValue("id"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// patchMandate is PATCH /api/mandates/{id} {holder_name?, iban?,
// allow_duplicate?}: at least one of the first two.
func (s *server) patchMandate(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		HolderName     *string `json:"holder_name"`
		IBAN           *string `json:"iban"`
		AllowDuplicate bool    `json:"allow_duplicate"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	out, err := s.Store.ChangeMandate(r.Context(), r.PathValue("id"),
		store.MandateChange{HolderName: in.HolderName, IBAN: in.IBAN, AllowDuplicate: in.AllowDuplicate}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// revokeMandate is POST /api/mandates/{id}/revoke {on}: the day the
// account holder revoked it, from signed_on to today.
func (s *server) revokeMandate(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForMandateWrite) {
		return
	}
	var in struct {
		On *string `json:"on"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.On == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.RevokeMandate(r.Context(), r.PathValue("id"), *in.On, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) listPrenotices(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Prenotices(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// printLang reads {lang} of a page to print.
func printLang(r *http.Request) (string, error) {
	var in struct {
		Lang *string `json:"lang"`
	}
	if err := decode(r, &in); err != nil {
		return "", err
	}
	if in.Lang == nil || !printout.ValidLang(*in.Lang) {
		return "", store.ErrInvalid
	}
	return *in.Lang, nil
}

// writePage answers a page of package printout: no script, no form, not
// cached.
func writePage(w http.ResponseWriter, page []byte) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", printout.CSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(page)
}

// mandateForm is POST /api/mandates/{id}/form {lang}: the mandate form to
// print and sign, with the full IBAN, the names of the members and fee
// types from the register cache and the plan of due days, each line written to
// prenotices. Without the audit row no page.
func (s *server) mandateForm(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	lang, err := printLang(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	snap, err := s.snapshot(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	members, err := s.Directory.Members(r.Context())
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return
	}
	names := make(map[string]string, len(members))
	for _, m := range members {
		names[m.Member] = strings.TrimSpace(m.GivenName + " " + m.FamilyName)
	}
	fts, err := s.Directory.FeeTypes(r.Context())
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return
	}
	feeTypes := make(map[string]string, len(fts))
	for _, ft := range fts {
		feeTypes[ft.ID] = ft.Name
	}
	var page []byte
	err = s.Store.MandatePrintForm(r.Context(), r.PathValue("id"), snap, sess.Sub, func(f store.MandateForm) error {
		var err error
		page, err = printout.Form(lang, f, names, feeTypes)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, page)
}

// holderReport is POST /api/mandates/{id}/holder-report {lang}: what the
// module keeps about the account holder of the mandate, to print for
// them, also without membership.
func (s *server) holderReport(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	lang, err := printLang(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var page []byte
	err = s.Store.HolderPrintReport(r.Context(), r.PathValue("id"), sess.Sub, func(rep store.HolderReport) error {
		var err error
		page, err = printout.HolderReport(lang, rep)
		return err
	})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writePage(w, page)
}
