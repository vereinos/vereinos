package api

import (
	"context"
	"net/http"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// listMembers is GET /api/members: the register of the core, live (cached
// at most StaleFor by coredir), for choosing a member as donor.
func (s *server) listMembers(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), coreCheckLimit)
	defer cancel()
	list, err := s.Directory.Members(ctx)
	if err != nil {
		s.fail(w, r, errCoreUnavailable)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// checkMember asks the register whether member is a member of the club.
func (s *server) checkMember(ctx context.Context, member string) error {
	if s.Directory == nil {
		return errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	known, err := s.Directory.MemberKnown(ctx, member)
	switch {
	case err != nil:
		return errCoreUnavailable
	case !known:
		return errUnknownMember
	}
	return nil
}

// erasedMeanwhile asks the register again after a member donor was
// created. Only a clear "not a member" counts: if the core does not
// answer now, the first check stands.
func (s *server) erasedMeanwhile(ctx context.Context, member string) bool {
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	known, err := s.Directory.MemberKnown(ctx, member)
	return err == nil && !known
}

func (s *server) listDonors(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	list, err := s.Store.Donors(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *server) getDonor(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	d, err := s.Store.Donor(r.Context(), r.PathValue("id"))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

// donorInput is POST /api/donors: {member} or {name, address?}.
type donorInput struct {
	Member  *string        `json:"member"`
	Name    *string        `json:"name"`
	Address *store.Address `json:"address"`
}

// createdDonor is the answer of POST /api/donors.
type createdDonor struct {
	store.Donor
	PossibleDuplicates []string `json:"possible_duplicates"`
}

// createDonor enters a donor. A member is checked against the register
// and is idempotent (201 new, 200 there); an external donor is always new,
// with the donors that may be the same person.
func (s *server) createDonor(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in donorInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	switch {
	case in.Member != nil && in.Name == nil && in.Address == nil:
		if !store.ValidMember(*in.Member) {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		if err := s.checkMember(r.Context(), *in.Member); err != nil {
			s.fail(w, r, err)
			return
		}
		d, created, err := s.Store.EnsureMemberDonor(r.Context(), *in.Member, sess.Sub)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if created && s.erasedMeanwhile(r.Context(), *in.Member) {
			// /vos/erase ran between the check and the entry: the new row
			// must not outlive the erasure.
			if err := s.Store.DeleteDonor(r.Context(), d.ID, sess.Sub); err != nil {
				s.fail(w, r, err)
				return
			}
			s.fail(w, r, errUnknownMember)
			return
		}
		status := http.StatusOK
		if created {
			status = http.StatusCreated
		}
		writeJSON(w, status, createdDonor{Donor: d, PossibleDuplicates: []string{}})
	case in.Member == nil && in.Name != nil:
		d, dups, err := s.Store.CreateExternalDonor(r.Context(), *in.Name, in.Address, sess.Sub)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusCreated, createdDonor{Donor: d, PossibleDuplicates: dups})
	default:
		s.fail(w, r, store.ErrInvalid)
	}
}

// externalInput is PUT /api/donors/{id}.
type externalInput struct {
	Name    *string        `json:"name"`
	Address *store.Address `json:"address"`
}

func (s *server) updateDonor(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in externalInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Name == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	d, err := s.Store.UpdateExternalDonor(r.Context(), r.PathValue("id"), *in.Name, in.Address, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, d)
}

func (s *server) deleteDonor(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeleteDonor(r.Context(), r.PathValue("id"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// donorAddress shows the full address of an external donor and writes
// ADDRESS_SHOWN.
func (s *server) donorAddress(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	a, err := s.Store.ShowAddress(r.Context(), r.PathValue("id"), sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, http.StatusOK, a)
}

// listDonations is GET /api/donations?year=&donor_id=.
func (s *server) listDonations(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	var f store.DonationFilter
	if y := q.Get("year"); y != "" {
		year, ok := store.ParseYear(y)
		if !ok {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		f.Year = year
	}
	f.DonorID = q.Get("donor_id")
	list, err := s.Store.Donations(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// donationInput is POST /api/donations. consideration and
// member_obligation are the answers of Prüfpunkt R11; null or missing is
// unanswered. kind is MONEY ("" too) or IN_KIND with in_kind; the method
// of a gift in kind is OTHER (or missing) and amount_cents its value.
type donationInput struct {
	Kind             string             `json:"kind"`
	InKind           *store.InKindInput `json:"in_kind"`
	DonorID          string             `json:"donor_id"`
	ReceivedOn       string             `json:"received_on"`
	AmountCents      int64              `json:"amount_cents"`
	Method           string             `json:"method"`
	Earmark          *string            `json:"earmark"`
	Consideration    *bool              `json:"consideration"`
	MemberObligation *bool              `json:"member_obligation"`
}

func (s *server) createDonation(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in donationInput
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	day, err := time.Parse(time.DateOnly, in.ReceivedOn)
	if err != nil {
		s.fail(w, r, &store.RowError{Field: "received_on", Err: store.ErrInvalid})
		return
	}
	switch in.Kind {
	case "", store.KindMoney:
		if in.InKind != nil {
			s.fail(w, r, &store.RowError{Field: "in_kind", Err: store.ErrInvalid})
			return
		}
	case store.KindInKind:
		s.createInKind(w, r, sess, in, day)
		return
	default:
		s.fail(w, r, &store.RowError{Field: "kind", Err: store.ErrInvalid})
		return
	}
	added, err := s.Store.AddDonations(r.Context(), []store.NewDonation{{
		Donor: store.DonorInput{ID: in.DonorID}, ReceivedOn: day, AmountCents: in.AmountCents, Method: in.Method,
		Earmark: in.Earmark, Consideration: in.Consideration, MemberObligation: in.MemberObligation, Source: store.SourceManual,
	}}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, added[0])
}

// createInKind enters a gift in kind (S3); its details are sealed, so it
// needs the data key.
func (s *server) createInKind(w http.ResponseWriter, r *http.Request, sess *session.Session, in donationInput, day time.Time) {
	switch {
	case in.InKind == nil:
		s.fail(w, r, &store.RowError{Field: "in_kind", Err: store.ErrInvalid})
		return
	case in.Method != "" && in.Method != "OTHER":
		s.fail(w, r, &store.RowError{Field: "method", Err: store.ErrInvalid})
		return
	}
	d, err := s.Store.AddInKindDonation(r.Context(), store.NewInKindDonation{Donor: store.DonorInput{ID: in.DonorID}, ReceivedOn: day,
		ValueCents: in.AmountCents, Earmark: in.Earmark, Consideration: in.Consideration, MemberObligation: in.MemberObligation,
		Details: *in.InKind}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}

func (s *server) cancelDonation(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Reason string `json:"reason"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	d, err := s.Store.CancelDonation(r.Context(), r.PathValue("id"), in.Reason, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, d)
}
