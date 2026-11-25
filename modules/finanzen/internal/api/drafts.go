package api

import (
	"bytes"
	"encoding/json"
	"net/http"

	"codeberg.org/oerm/vereinos/modules/finanzen/internal/session"
	"codeberg.org/oerm/vereinos/modules/finanzen/internal/store"
)

// draftInput is POST /api/drafts and PUT /api/drafts/{id}.
type draftInput struct {
	AccountID *string         `json:"account_id"`
	Payload   json.RawMessage `json:"payload"`
}

// readDraft decodes a draft: account_id is required, payload an object
// of the form of POST /api/entries without draft_id, unknown fields
// included in it are ErrInvalid. Its content is not checked: a draft may
// be incomplete.
func readDraft(r *http.Request) (draftInput, error) {
	var in draftInput
	if err := decode(r, &in); err != nil {
		return in, err
	}
	if in.AccountID == nil || len(in.Payload) == 0 || in.Payload[0] != '{' {
		return in, store.ErrInvalid
	}
	dec := json.NewDecoder(bytes.NewReader(in.Payload))
	dec.DisallowUnknownFields()
	var form entryInput
	if err := dec.Decode(&form); err != nil {
		return in, store.ErrInvalid
	}
	return in, nil
}

func (s *server) createDraft(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	in, err := readDraft(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d, err := s.Store.CreateDraft(r.Context(), *in.AccountID, in.Payload, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *server) updateDraft(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, err := readDraft(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	d, err := s.Store.UpdateDraft(r.Context(), r.PathValue("id"), *in.AccountID, in.Payload)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// draftsView is GET /api/drafts.
type draftsView struct {
	Drafts []store.Draft `json:"drafts"`
}

func (s *server) listDrafts(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	list, err := s.Store.Drafts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, draftsView{Drafts: list})
}

func (s *server) getDraft(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	d, err := s.Store.Draft(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) deleteDraft(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if err := s.Store.DeleteDraft(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getRestore(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	st, err := s.Store.RestoreStatus(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// ackRestore is POST /api/restore/ack: restored_at must be the marker,
// confirm true (400 unconfirmed otherwise) and next_numbers every pair of
// GET /api/restore. It answers the new state.
func (s *server) ackRestore(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		RestoredAt  *string `json:"restored_at"`
		Confirm     bool    `json:"confirm"`
		NextNumbers []struct {
			AccountID string `json:"account_id"`
			Year      int    `json:"year"`
			Next      int    `json:"next"`
		} `json:"next_numbers"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.RestoredAt == nil || in.NextNumbers == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	next := make([]store.NextNumber, 0, len(in.NextNumbers))
	for _, n := range in.NextNumbers {
		next = append(next, store.NextNumber{AccountID: n.AccountID, Year: n.Year, Next: n.Next})
	}
	if err := s.Store.AckRestore(r.Context(), *in.RestoredAt, next, sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	s.getRestore(w, r, sess)
}
