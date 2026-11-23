package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"

	"codeberg.org/oerm/vereinos/modules/beitraege/internal/session"
	"codeberg.org/oerm/vereinos/modules/beitraege/internal/store"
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
