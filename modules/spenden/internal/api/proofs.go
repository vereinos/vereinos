package api

import (
	"context"
	"net/http"

	"github.com/vereinos/vereinos/modules/spenden/internal/printout"
	"github.com/vereinos/vereinos/modules/spenden/internal/session"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// proofInput is POST /api/simple-proofs and its preview.
type proofInput struct {
	DonationID string `json:"donation_id"`
	Confirm    bool   `json:"confirm"`
}

// proofPlan reads a request for a simplified proof and runs the checks
// before it: confirm when issue is set, the restore, the data key,
// PrepareProof and the name of the donor (only the name: the proof names
// no address).
func (s *server) proofPlan(r *http.Request, issue bool) (store.ReceiptDraft, string, error) {
	var in proofInput
	if err := decode(r, &in); err != nil {
		return store.ReceiptDraft{}, "", err
	}
	if in.DonationID == "" {
		return store.ReceiptDraft{}, "", store.ErrInvalid
	}
	if issue && !in.Confirm {
		return store.ReceiptDraft{}, "", errUnconfirmed
	}
	ctx := r.Context()
	locked, err := s.Store.RestoreLocked(ctx)
	if err != nil {
		return store.ReceiptDraft{}, "", err
	}
	if locked {
		return store.ReceiptDraft{}, "", store.ErrRestoreUnconfirmed
	}
	if err := s.Store.CheckKey(); err != nil {
		return store.ReceiptDraft{}, "", err
	}
	draft, err := s.Store.PrepareProof(ctx, in.DonationID)
	if err != nil {
		return store.ReceiptDraft{}, "", err
	}
	name, err := s.donorName(ctx, draft.Donor)
	if err != nil {
		return store.ReceiptDraft{}, "", err
	}
	return draft, name, nil
}

// donorName is the name of donor: from the register for a member.
func (s *server) donorName(ctx context.Context, donor store.Donor) (string, error) {
	if donor.Member != nil {
		return s.memberName(ctx, *donor.Member)
	}
	if donor.Name == nil {
		return "", store.ErrInvalid
	}
	return *donor.Name, nil
}

// previewProof is POST /api/simple-proofs/preview {donation_id}: the page
// with the note of a preview; nothing is saved.
func (s *server) previewProof(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	draft, name, err := s.proofPlan(r, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := printout.SimpleProof(store.ProofPage{Draft: draft, Name: name, IssuedOn: s.Store.Today()})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeReceipt(w, http.StatusOK, page, printout.Footer("", "", printout.Preview))
}

// issueProof is POST /api/simple-proofs {donation_id, confirm}: the proof
// with its footer (check value, no number), once.
func (s *server) issueProof(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	draft, name, err := s.proofPlan(r, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out, page, err := s.Store.IssueProof(r.Context(), draft.Donations[0].ID, name, printout.SimpleProof, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("X-Proof-Id", out.ID)
	writeReceipt(w, http.StatusCreated, page, printout.Footer("", out.SHA256, printout.Original))
}

// reprintProof is POST /api/simple-proofs/{id}/print {confirm}: the
// stored page with the footer Zweitschrift.
func (s *server) reprintProof(w http.ResponseWriter, r *http.Request, sess *session.Session) {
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
	out, page, err := s.Store.ReprintProof(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeReceipt(w, http.StatusOK, page, printout.Footer("", out.SHA256, printout.Duplicate))
}

// listProofs is GET /api/simple-proofs?year=: the proofs without content.
func (s *server) listProofs(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	year := 0
	if y := r.URL.Query().Get("year"); y != "" {
		var ok bool
		if year, ok = store.ParseYear(y); !ok {
			s.fail(w, r, store.ErrInvalid)
			return
		}
	}
	list, err := s.Store.SimpleProofs(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}
