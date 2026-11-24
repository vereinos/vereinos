package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/printout"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// receiptInput is POST /api/receipts and /api/receipts/preview.
// recipient is the address of a member by hand; confirm and liability_ack
// are the fresh confirmation and the notice on liability (R14), asked
// before every receipt.
type receiptInput struct {
	DonationID   string         `json:"donation_id"`
	Recipient    *store.Address `json:"recipient"`
	Confirm      bool           `json:"confirm"`
	LiabilityAck bool           `json:"liability_ack"`
}

// recipientFor is the name and address a receipt for donor names, and
// where the address came from: an external donor from its sealed address
// (manual must be nil), a member by its name in the register and manual.
// It is the one place S2b adds the address from the core (CORE before
// MANUAL).
func (s *server) recipientFor(ctx context.Context, donor store.Donor, manual *store.Address) (store.Recipient, store.AddressSource, error) {
	if donor.Kind == store.DonorExternal {
		if manual != nil {
			return store.Recipient{}, "", store.ErrInvalid
		}
		rec, err := s.Store.DonorRecipient(ctx, donor.ID)
		return rec, store.AddressDonor, err
	}
	if donor.Member == nil {
		return store.Recipient{}, "", store.ErrInvalid
	}
	if manual == nil {
		return store.Recipient{}, "", store.ErrAddressMissing
	}
	name, err := s.memberName(ctx, *donor.Member)
	if err != nil {
		return store.Recipient{}, "", err
	}
	return store.Recipient{Name: name, Address: *manual}, store.AddressManual, nil
}

// memberName is given and family name of member in the register of the
// core.
func (s *server) memberName(ctx context.Context, member string) (string, error) {
	if s.Directory == nil {
		return "", errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	list, err := s.Directory.Members(ctx)
	if err != nil {
		return "", errCoreUnavailable
	}
	for _, m := range list {
		if m.Member == member {
			return strings.TrimSpace(m.GivenName + " " + m.FamilyName), nil
		}
	}
	return "", errUnknownMember
}

// receiptRequest reads the body and runs the checks before the number in
// the order of the README; issue adds confirm and liability_ack.
func (s *server) receiptRequest(r *http.Request, issue bool) (store.ReceiptDraft, store.Recipient, store.AddressSource, error) {
	var in receiptInput
	if err := decode(r, &in); err != nil {
		return store.ReceiptDraft{}, store.Recipient{}, "", err
	}
	if in.DonationID == "" {
		return store.ReceiptDraft{}, store.Recipient{}, "", store.ErrInvalid
	}
	if in.Recipient != nil {
		a, err := store.ValidAddress(*in.Recipient)
		if err != nil {
			return store.ReceiptDraft{}, store.Recipient{}, "", err
		}
		in.Recipient = &a
	}
	if issue && (!in.Confirm || !in.LiabilityAck) {
		return store.ReceiptDraft{}, store.Recipient{}, "", errUnconfirmed
	}
	ctx := r.Context()
	locked, err := s.Store.RestoreLocked(ctx)
	if err != nil {
		return store.ReceiptDraft{}, store.Recipient{}, "", err
	}
	if locked {
		return store.ReceiptDraft{}, store.Recipient{}, "", store.ErrRestoreUnconfirmed
	}
	if err := s.Store.CheckKey(); err != nil {
		return store.ReceiptDraft{}, store.Recipient{}, "", err
	}
	draft, err := s.Store.PrepareReceipt(ctx, store.SingleMoney, "", []string{in.DonationID})
	if err != nil {
		return store.ReceiptDraft{}, store.Recipient{}, "", err
	}
	rec, source, err := s.recipientFor(ctx, draft.Donor, in.Recipient)
	if err != nil {
		return store.ReceiptDraft{}, store.Recipient{}, "", err
	}
	return draft, rec, source, nil
}

// writeReceipt answers a page of package printout: no script, not cached.
func writeReceipt(w http.ResponseWriter, status int, page, footer []byte) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", printout.CSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_, _ = w.Write(page)
	_, _ = w.Write(footer)
}

// previewReceipt is POST /api/receipts/preview: the page with the note of
// a preview instead of number and check value. It saves no receipt and
// takes no number; the full address of an external donor it shows is
// logged as ADDRESS_SHOWN, as by GET /api/donors/{id}/address.
func (s *server) previewReceipt(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	draft, rec, source, err := s.receiptRequest(r, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := printout.MoneyReceipt(store.Numbered{Draft: draft, IssuedOn: s.Store.Today(), Recipient: rec})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if source == store.AddressDonor {
		if err := s.Store.AddressShown(r.Context(), draft.Donor.ID, sess.Sub); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	writeReceipt(w, http.StatusOK, page, printout.Footer("", "", printout.Preview))
}

// issueReceipt is POST /api/receipts: number, copy, chain and the page
// with its footer, once. The page is not kept apart from the sealed copy.
func (s *server) issueReceipt(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	draft, rec, source, err := s.receiptRequest(r, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ids := make([]string, len(draft.Donations))
	for i, d := range draft.Donations {
		ids[i] = d.ID
	}
	out, page, err := s.Store.IssueReceipt(r.Context(), store.IssueInput{Kind: store.SingleMoney, DonorID: draft.Donor.ID, DonationIDs: ids,
		Recipient: rec, Source: source}, printout.MoneyReceipt, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("X-Receipt-Id", out.ID)
	w.Header().Set("X-Receipt-Number", out.Number)
	writeReceipt(w, http.StatusCreated, page, printout.Footer(out.Number, out.SHA256, printout.Original))
}

// listReceipts is GET /api/receipts?year=&donor_id=.
func (s *server) listReceipts(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	q := r.URL.Query()
	var f store.ReceiptFilter
	if y := q.Get("year"); y != "" {
		year, ok := store.ParseYear(y)
		if !ok {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		f.Year = year
	}
	f.DonorID = q.Get("donor_id")
	list, err := s.Store.Receipts(r.Context(), f)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// restoreAck is POST /api/receipts/restore-ack {restored_at,
// next_numbers, confirm}: the next number of every year from the year of
// the restore to today, from the highest number on paper.
func (s *server) restoreAck(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		RestoredAt  *string        `json:"restored_at"`
		NextNumbers map[string]int `json:"next_numbers"`
		Confirm     bool           `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if in.RestoredAt == nil {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	next := make(map[int]int, len(in.NextNumbers))
	for k, v := range in.NextNumbers {
		year, ok := store.ParseYear(k)
		if !ok || strconv.Itoa(year) != k {
			s.fail(w, r, store.ErrInvalid)
			return
		}
		next[year] = v
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	if err := s.Store.AckRestore(r.Context(), *in.RestoredAt, next, sess.Sub); err != nil {
		s.fail(w, r, err)
		return
	}
	st, err := s.Store.Settings(r.Context())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	view, err := s.settingsView(r.Context(), st)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
