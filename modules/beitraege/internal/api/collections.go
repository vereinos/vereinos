package api

import (
	"context"
	"mime"
	"net/http"

	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// collectionStore is what the routes of collections need (*store.Store).
type collectionStore interface {
	PreviewCollection(ctx context.Context, date string, recollect ...string) (store.CollectionPreview, error)
	CreateCollection(ctx context.Context, date string, creditorConfirmedAt *string, sub string, recollect ...string) (store.Collection, error)
	Collections(ctx context.Context) ([]store.Collection, error)
	Collection(ctx context.Context, id string) (store.Collection, error)
	CollectionFile(ctx context.Context, id, sub string) (string, []byte, error)
	SetCollectionState(ctx context.Context, id, to string, statementChecked bool, sub string) (store.Collection, error)
	Restore(ctx context.Context) (store.RestoreStatus, error)
	AckRestore(ctx context.Context, restoredAt, sub string) (store.RestoreStatus, error)
	ReturnItem(ctx context.Context, itemID string, in store.ReturnInput, sub string) (store.ReturnResult, error)
}

// previewCollection is GET /api/collections/preview?date=&recollect=…:
// what a collection on date (without: the earliest day) would take, with
// the returned items recollect taken again. It writes nothing and opens
// no IBAN.
func (s *server) previewCollection(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	if len(q["date"]) > 1 {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.PreviewCollection(r.Context(), q.Get("date"), q["recollect"]...)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// createCollection is POST /api/collections {collection_date,
// creditor_confirmed_at?, recollect_item_ids?}; without
// recollect_item_ids no returned item is taken again.
func (s *server) createCollection(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		CollectionDate      *string  `json:"collection_date"`
		CreditorConfirmedAt *string  `json:"creditor_confirmed_at"`
		RecollectItemIDs    []string `json:"recollect_item_ids"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.CollectionDate == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.CreateCollection(r.Context(), *in.CollectionDate, in.CreditorConfirmedAt, sess.Sub, in.RecollectItemIDs...)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "collection created", "transactions", out.NbOfTxs)
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) listCollections(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Collections(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) getCollection(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Collection(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// collectionFile is POST /api/collections/{id}/file {confirm: true}: the
// file pain.008.001.08, written anew and only after FILE_DOWNLOADED is
// in the audit log. It is never stored and never logged.
func (s *server) collectionFile(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		Confirm bool `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	name, file, err := s.Store.CollectionFile(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/xml")
	h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": name}))
	h.Set("Cache-Control", "no-store")
	h.Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(file)
}

// collectionState is POST /api/collections/{id}/state {to,
// statement_checked?}; REJECTED needs statement_checked: true.
func (s *server) collectionState(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		To               *string `json:"to"`
		StatementChecked bool    `json:"statement_checked"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.To == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.SetCollectionState(r.Context(), r.PathValue("id"), *in.To, in.StatementChecked, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "collection state", "state", out.State, "transactions", out.NbOfTxs)
	writeJSON(w, http.StatusOK, out)
}

// restoreAck is POST /api/collections/restore-ack {restored_at}: the
// collections since that restore were checked against the bank
// statement; restored_at must be the time of the marker.
func (s *server) restoreAck(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		RestoredAt *string `json:"restored_at"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.RestoredAt == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.AckRestore(r.Context(), *in.RestoredAt, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// returnItem is POST /api/collection-items/{id}/return {returned_on,
// reason, fee_cents?, fee_member?, fee_actual?}: the return of an item
// of a booked collection. The log has no amount, reason code or
// identifier.
func (s *server) returnItem(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		ReturnedOn *string `json:"returned_on"`
		Reason     *string `json:"reason"`
		FeeCents   *int64  `json:"fee_cents"`
		FeeMember  *string `json:"fee_member"`
		FeeActual  bool    `json:"fee_actual"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.ReturnedOn == nil || in.Reason == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.ReturnItem(r.Context(), r.PathValue("id"), store.ReturnInput{ReturnedOn: *in.ReturnedOn, Reason: *in.Reason,
		FeeCents: in.FeeCents, FeeMember: in.FeeMember, FeeActual: in.FeeActual}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.log.InfoContext(r.Context(), "collection item returned")
	writeJSON(w, http.StatusCreated, out)
}
