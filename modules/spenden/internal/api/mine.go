package api

import (
	"context"
	"net/http"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/printout"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// memberOf is the member of the account of sess by the register of the
// core: ok false without one (or with more than one), errCoreUnavailable
// when the core cannot tell. The subject comes only from the session and
// the mapping only from the register; neither is kept or logged.
func (s *server) memberOf(ctx context.Context, sess *session.Session) (member string, ok bool, err error) {
	if s.Directory == nil {
		return "", false, errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	member, ok, err = s.Directory.MemberOfSub(ctx, sess.Sub)
	if err != nil {
		return "", false, errCoreUnavailable
	}
	return member, ok, nil
}

// self reports whether the session belongs to a member who is a donor.
// Any doubt is false.
func (s *server) self(ctx context.Context, sess *session.Session) (bool, error) {
	member, ok, err := s.memberOf(ctx, sess)
	if err != nil || !ok {
		return false, err
	}
	return s.Store.HasMemberDonor(ctx, member)
}

// my is GET /api/my: the donations and receipts of the donor of the
// session's member ("Meine Spenden"), without cancellations; empty lists
// when the session belongs to no member or the member is no donor, so
// the answer does not tell whether there are data.
func (s *server) my(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	out := struct {
		Donations []store.MyDonation `json:"donations"`
		Receipts  []store.MyReceipt  `json:"receipts"`
	}{[]store.MyDonation{}, []store.MyReceipt{}}
	member, ok, err := s.memberOf(r.Context(), sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if ok {
		if out.Donations, err = s.Store.MyDonations(r.Context(), member); err == nil {
			out.Receipts, err = s.Store.MyReceipts(r.Context(), member)
		}
		if err != nil {
			s.fail(w, r, err)
			return
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// myCopy is POST /api/my/receipts/{id}/copy {}: the copy of a valid
// receipt of the session's member, the stored page with the footer of a
// copy (printout.MemberCopy), never an original. It writes
// RECEIPT_SELF_VIEWED, no print. A receipt of someone else, an unknown
// and a revoked one answer the same 404.
func (s *server) myCopy(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct{}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	member, ok, err := s.memberOf(r.Context(), sess)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !ok {
		s.fail(w, r, store.ErrNotFound)
		return
	}
	rec, page, err := s.Store.MemberCopy(r.Context(), member, r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeReceipt(w, http.StatusOK, page, printout.Footer(rec.Number, rec.SHA256, printout.MemberCopy))
}
