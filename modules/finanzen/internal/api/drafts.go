package api

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"

	"github.com/vereinos/vereinos/modules/finanzen/internal/session"
	"github.com/vereinos/vereinos/modules/finanzen/internal/store"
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

func (s *server) createDraft(w http.ResponseWriter, r *http.Request, sess *session.Session, sc scope) {
	in, err := readDraft(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !sc.has(*in.AccountID) {
		apiError(w, http.StatusForbidden, "forbidden")
		return
	}
	d, err := s.Store.CreateDraft(r.Context(), *in.AccountID, in.Payload, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

// updateDraft is PUT /api/drafts/{id}: a sub cash box changes only its
// own drafts (404 otherwise) and keeps them on its accounts (403). The
// look ahead answers 404 before a bad body; the store checks the account
// again in the transaction that writes.
func (s *server) updateDraft(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if !sc.all {
		if _, ok := s.ownDraft(w, r, r.PathValue("id"), sc); !ok {
			return
		}
	}
	in, err := readDraft(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !sc.has(*in.AccountID) {
		apiError(w, http.StatusForbidden, "forbidden")
		return
	}
	d, err := s.Store.UpdateDraft(r.Context(), r.PathValue("id"), *in.AccountID, in.Payload, sc.has)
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

func (s *server) listDrafts(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	list, err := s.Store.Drafts(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list = slices.DeleteFunc(list, func(d store.Draft) bool { return !sc.has(d.AccountID) })
	writeJSON(w, http.StatusOK, draftsView{Drafts: list})
}

func (s *server) getDraft(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	d, ok := s.ownDraft(w, r, r.PathValue("id"), sc)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// ownDraft reads the draft id; one on an account outside sc does not
// exist (404 draft_not_found). It answers the error itself and returns
// false then.
func (s *server) ownDraft(w http.ResponseWriter, r *http.Request, id string, sc scope) (store.Draft, bool) {
	d, err := s.Store.Draft(r.Context(), id)
	if err == nil && !sc.has(d.AccountID) {
		err = store.ErrDraftNotFound
	}
	if err != nil {
		s.fail(w, r, err)
		return store.Draft{}, false
	}
	return d, true
}

// deleteDraft is DELETE /api/drafts/{id}; a draft on an account outside
// sc does not exist (404), checked in the transaction that deletes.
func (s *server) deleteDraft(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	if err := s.Store.DeleteDraft(r.Context(), r.PathValue("id"), sc.has); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) getRestore(w http.ResponseWriter, r *http.Request, _ *session.Session, sc scope) {
	st, err := s.Store.RestoreStatus(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	st.NextNumbers = slices.DeleteFunc(st.NextNumbers, func(n store.NextNumber) bool { return !sc.has(n.AccountID) })
	writeJSON(w, http.StatusOK, st)
}

// ackRestore is POST /api/restore/ack: restored_at must be the marker,
// confirm true (400 unconfirmed otherwise) and next_numbers every pair of
// GET /api/restore. It answers the new state.
func (s *server) ackRestore(w http.ResponseWriter, r *http.Request, sess *session.Session, _ scope) {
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
	s.getRestore(w, r, sess, everyAccount)
}
