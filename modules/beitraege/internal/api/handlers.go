package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/vereinos/vereinos/modules/beitraege/internal/sepa"
	"github.com/vereinos/vereinos/modules/beitraege/internal/session"
	"github.com/vereinos/vereinos/modules/beitraege/internal/store"
)

// errCoreUnavailable means a write could not be checked against the back
// channel; nothing is written then.
var errCoreUnavailable = errors.New("core unavailable")

// checkFeeType answers 422 unknown_fee_type or 503 core_unavailable and
// returns false, or returns true.
func (s *server) checkFeeType(w http.ResponseWriter, r *http.Request, id string) bool {
	if s.Directory == nil {
		s.fail(w, r, errCoreUnavailable)
		return false
	}
	ok, err := s.Directory.FeeTypeKnown(r.Context(), id)
	if err != nil {
		s.fail(w, r, fmt.Errorf("%w: %w", errCoreUnavailable, err))
		return false
	}
	if !ok {
		apiError(w, http.StatusUnprocessableEntity, "unknown_fee_type")
	}
	return ok
}

// checkMembers is checkFeeType for member pseudonyms (422
// unknown_member).
func (s *server) checkMembers(w http.ResponseWriter, r *http.Request, members ...string) bool {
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
		apiError(w, http.StatusUnprocessableEntity, "unknown_member")
	}
	return ok
}

// memberFilter reads ?member=: "" without it, false after a 400.
func memberFilter(w http.ResponseWriter, r *http.Request) (string, bool) {
	values := r.URL.Query()["member"]
	switch {
	case len(values) == 0:
		return "", true
	case len(values) == 1 && store.ValidMember(values[0]):
		return values[0], true
	}
	apiError(w, http.StatusBadRequest, "invalid")
	return "", false
}

// getSettings is GET /api/settings: the settings, the creditor data
// with the IBAN masked (null before PUT /api/settings/creditor) and the
// restore marker with its confirmation.
func (s *server) getSettings(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	set, err := s.Store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	cred, err := s.Store.Creditor(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	restore, err := s.Store.Restore(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		store.Settings
		Creditor *store.CreditorView `json:"creditor"`
		Restore  store.RestoreStatus `json:"restore"`
	}{set, cred, restore})
}

// coreClub is GET /api/settings/core-club: the name of the club at the
// core, for the setup wizard to fill an empty creditor name and for a hint
// when the saved one differs; null when the core has none, does not
// answer (at most coredir.ClubTimeout) or sign-in is not configured.
// fits is whether the name goes into a direct debit file as it is:
// PutCreditor takes it and sepa.Text neither turns a character into '.'
// nor cuts it. Always 200, apart from GET /api/settings, so that neither
// waits for or fails on the core.
func (s *server) coreClub(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var name *string
	if s.Directory != nil {
		if n := strings.TrimSpace(s.Directory.ClubName(r.Context())); n != "" {
			name = &n
		}
	}
	fits := name != nil && store.ValidCreditorName(*name) && sepa.Fits(*name, sepa.MaxNameLen)
	writeJSON(w, http.StatusOK, struct {
		Name *string `json:"name"`
		Fits bool    `json:"fits"`
	}{name, fits})
}

// putCreditor is PUT /api/settings/creditor {name, address, creditor_id,
// iban}, every field required.
func (s *server) putCreditor(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if !s.keyFor(w, r, store.KeyForIBAN) {
		return
	}
	var in struct {
		Name       *string `json:"name"`
		Address    *string `json:"address"`
		CreditorID *string `json:"creditor_id"`
		IBAN       *string `json:"iban"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Name == nil || in.Address == nil || in.CreditorID == nil || in.IBAN == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out, err := s.Store.PutCreditor(r.Context(), store.Creditor{Name: *in.Name, Address: *in.Address, CreditorID: *in.CreditorID, IBAN: *in.IBAN}, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putSettings replaces all settings; every field is required,
// mandate_prefix may be null.
func (s *server) putSettings(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	var in struct {
		Proration     *string         `json:"proration"`
		LeadDays      *int            `json:"lead_days"`
		PrenoticeDays *int            `json:"prenotice_days"`
		MandatePrefix json.RawMessage `json:"mandate_prefix"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	var prefix *string
	if in.MandatePrefix == nil || in.Proration == nil || in.LeadDays == nil || in.PrenoticeDays == nil ||
		json.Unmarshal(in.MandatePrefix, &prefix) != nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	out := store.Settings{Proration: *in.Proration, LeadDays: *in.LeadDays, PrenoticeDays: *in.PrenoticeDays, MandatePrefix: prefix}
	if err := s.Store.PutSettings(r.Context(), out); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) listFeeRates(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.FeeRates(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// feeRateIn reads a fee rate, every field required, and checks its form
// and its fee type in the core.
func (s *server) feeRateIn(w http.ResponseWriter, r *http.Request) (store.FeeRate, bool) {
	var in struct {
		FeeTypeID     *string `json:"fee_type_id"`
		ValidFrom     *string `json:"valid_from"`
		AmountCents   *int64  `json:"amount_cents"`
		PeriodKind    *string `json:"period_kind"`
		DueOffsetDays *int    `json:"due_offset_days"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return store.FeeRate{}, false
	}
	if in.FeeTypeID == nil || in.ValidFrom == nil || in.AmountCents == nil || in.PeriodKind == nil || in.DueOffsetDays == nil {
		s.fail(w, r, store.ErrInvalid)
		return store.FeeRate{}, false
	}
	fr := store.FeeRate{FeeTypeID: *in.FeeTypeID, ValidFrom: *in.ValidFrom, AmountCents: *in.AmountCents, PeriodKind: *in.PeriodKind, DueOffsetDays: *in.DueOffsetDays}
	if err := fr.Validate(); err != nil {
		s.fail(w, r, err)
		return store.FeeRate{}, false
	}
	return fr, s.checkFeeType(w, r, fr.FeeTypeID)
}

func (s *server) createFeeRate(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.feeRateIn(w, r)
	if !ok {
		return
	}
	out, err := s.Store.CreateFeeRate(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) updateFeeRate(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.feeRateIn(w, r)
	if !ok {
		return
	}
	in.ID = r.PathValue("id")
	out, err := s.Store.UpdateFeeRate(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteFeeRate(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if err := s.Store.DeleteFeeRate(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listReductions(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	out, err := s.Store.Reductions(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// reductionIn reads a reduction: name, kind and value required,
// needs_proof false without it.
func (s *server) reductionIn(w http.ResponseWriter, r *http.Request) (store.Reduction, bool) {
	var in struct {
		Name       *string `json:"name"`
		Kind       *string `json:"kind"`
		Value      *int64  `json:"value"`
		NeedsProof bool    `json:"needs_proof"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return store.Reduction{}, false
	}
	if in.Name == nil || in.Kind == nil || in.Value == nil {
		s.fail(w, r, store.ErrInvalid)
		return store.Reduction{}, false
	}
	return store.Reduction{Name: *in.Name, Kind: *in.Kind, Value: *in.Value, NeedsProof: in.NeedsProof}, true
}

func (s *server) createReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.reductionIn(w, r)
	if !ok {
		return
	}
	out, err := s.Store.CreateReduction(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) updateReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.reductionIn(w, r)
	if !ok {
		return
	}
	in.ID = r.PathValue("id")
	out, err := s.Store.UpdateReduction(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if err := s.Store.DeleteReduction(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listMemberReductions(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	member, ok := memberFilter(w, r)
	if !ok {
		return
	}
	out, err := s.Store.MemberReductions(r.Context(), member)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// memberReductionIn reads a reduction of a member: member, reduction_id
// and valid_from required, valid_to and proof_checked_on null without
// them; the member must be in the register of the core.
func (s *server) memberReductionIn(w http.ResponseWriter, r *http.Request) (store.MemberReduction, bool) {
	var in struct {
		Member         *string `json:"member"`
		ReductionID    *string `json:"reduction_id"`
		ValidFrom      *string `json:"valid_from"`
		ValidTo        *string `json:"valid_to"`
		ProofCheckedOn *string `json:"proof_checked_on"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return store.MemberReduction{}, false
	}
	if in.Member == nil || in.ReductionID == nil || in.ValidFrom == nil {
		s.fail(w, r, store.ErrInvalid)
		return store.MemberReduction{}, false
	}
	m := store.MemberReduction{Member: *in.Member, ReductionID: *in.ReductionID, ValidFrom: *in.ValidFrom, ValidTo: in.ValidTo, ProofCheckedOn: in.ProofCheckedOn}
	if err := m.Validate(); err != nil {
		s.fail(w, r, err)
		return store.MemberReduction{}, false
	}
	return m, s.checkMembers(w, r, m.Member)
}

func (s *server) createMemberReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.memberReductionIn(w, r)
	if !ok {
		return
	}
	out, err := s.Store.CreateMemberReduction(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, out)
}

func (s *server) updateMemberReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	in, ok := s.memberReductionIn(w, r)
	if !ok {
		return
	}
	in.ID = r.PathValue("id")
	out, err := s.Store.UpdateMemberReduction(r.Context(), in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deleteMemberReduction(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	if err := s.Store.DeleteMemberReduction(r.Context(), r.PathValue("id")); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) listPayers(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	member, ok := memberFilter(w, r)
	if !ok {
		return
	}
	out, err := s.Store.Payers(r.Context(), member)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// putPayer sets the payer of the member in the path: without
// payer_member (or null) the member pays themselves. Both must be in the
// register of the core; the session's subject is kept as updated_by_sub.
func (s *server) putPayer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		PayerMember *string `json:"payer_member"`
		Method      *string `json:"method"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.Method == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	p := store.Payer{Member: r.PathValue("member"), PayerMember: in.PayerMember, Method: *in.Method}
	if err := p.Validate(); err != nil {
		s.fail(w, r, err)
		return
	}
	members := []string{p.Member}
	if p.PayerMember != nil {
		members = append(members, *p.PayerMember)
	}
	if !s.checkMembers(w, r, members...) {
		return
	}
	out, err := s.Store.PutPayer(r.Context(), p, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *server) deletePayer(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	if err := s.Store.DeletePayer(r.Context(), r.PathValue("member"), sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
