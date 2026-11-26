package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"codeberg.org/oerm/vereinos/modules/spenden/internal/coredir"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/printout"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/session"
	"codeberg.org/oerm/vereinos/modules/spenden/internal/store"
)

// receiptInput is POST /api/receipts and /api/receipts/preview.
// recipient is the address of a member by hand; confirm and liability_ack
// are the fresh confirmation and the notice on liability (R14), asked
// before every receipt; replaces_id names a revoked receipt this one
// replaces. kind is SINGLE_MONEY ("" too) or SINGLE_IN_KIND.
type receiptInput struct {
	Kind         string         `json:"kind"`
	DonationID   string         `json:"donation_id"`
	Recipient    *store.Address `json:"recipient"`
	Confirm      bool           `json:"confirm"`
	LiabilityAck bool           `json:"liability_ack"`
	ReplacesID   *string        `json:"replaces_id"`
}

// collectiveInput is POST /api/receipts/collective and its preview: every
// open donation of donor_id received in year.
type collectiveInput struct {
	DonorID      string         `json:"donor_id"`
	Year         int            `json:"year"`
	Recipient    *store.Address `json:"recipient"`
	Confirm      bool           `json:"confirm"`
	LiabilityAck bool           `json:"liability_ack"`
	ReplacesID   *string        `json:"replaces_id"`
}

// The hints of an answer: in X-Receipt-Hints of a page, in hints or
// warnings of JSON.
const (
	// hintAddressIgnored: the core had the member's address; the one by
	// hand was not used.
	hintAddressIgnored = "address_ignored"
	// hintReclaimOriginal: a revoked receipt's original should come back
	// from the donor.
	hintReclaimOriginal = "reclaim_original"
)

// coreAddresses asks the core for the addresses of members and writes
// ADDRESS_READ_CORE by sub for every request it answered. A member
// without a usable address is missing from the map: unavailable, the
// core refused (403) or failed, or no directory. Only an error of the
// audit log is returned; then no address may be used.
func (s *server) coreAddresses(ctx context.Context, members []string, sub string) (map[string]store.Address, error) {
	out := map[string]store.Address{}
	if s.Directory == nil || len(members) == 0 {
		return out, nil
	}
	cctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	res, err := s.Directory.Addresses(cctx, members)
	if err != nil {
		reason := "unavailable"
		if errors.Is(err, coredir.ErrForbidden) {
			reason = "forbidden"
		}
		s.log.WarnContext(ctx, "addresses from the core not read", "reason", reason, "requests", len(res.Requests))
	}
	if err := s.Store.AddressesRead(ctx, res.Requests, sub); err != nil {
		return nil, err
	}
	for m, a := range res.Found {
		addr, err := store.ValidAddress(store.Address{Street: a.Street, Postcode: a.PostalCode, City: a.City, Country: a.Country})
		if err == nil {
			out[m] = addr
		}
	}
	return out, nil
}

// recipientFor is the name and address a receipt for donor names, where
// the address came from and the hints for the answer: an external donor
// from its sealed address (manual must be nil); a member by its name in
// the register and the address from the core (CORE, a manual one is
// ignored with address_ignored), else manual (MANUAL), else
// ErrAddressMissing. Nothing of the address is kept beyond the request.
func (s *server) recipientFor(ctx context.Context, donor store.Donor, manual *store.Address, sub string) (store.Recipient, store.AddressSource, []string, error) {
	if donor.Kind == store.DonorExternal {
		if manual != nil {
			return store.Recipient{}, "", nil, store.ErrInvalid
		}
		rec, err := s.Store.DonorRecipient(ctx, donor.ID)
		return rec, store.AddressDonor, nil, err
	}
	if donor.Member == nil {
		return store.Recipient{}, "", nil, store.ErrInvalid
	}
	found, err := s.coreAddresses(ctx, []string{*donor.Member}, sub)
	if err != nil {
		return store.Recipient{}, "", nil, err
	}
	var address store.Address
	var source store.AddressSource
	var hints []string
	if a, ok := found[*donor.Member]; ok {
		address, source = a, store.AddressCore
		if manual != nil {
			hints = append(hints, hintAddressIgnored)
		}
	} else if manual != nil {
		address, source = *manual, store.AddressManual
	} else {
		return store.Recipient{}, "", nil, store.ErrAddressMissing
	}
	name, err := s.memberName(ctx, *donor.Member)
	if err != nil {
		return store.Recipient{}, "", nil, err
	}
	return store.Recipient{Name: name, Address: address}, source, hints, nil
}

// memberName is given and family name of member in the register of the
// core.
func (s *server) memberName(ctx context.Context, member string) (string, error) {
	names, err := s.memberNames(ctx)
	if err != nil {
		return "", err
	}
	name, ok := names[member]
	if !ok {
		return "", errUnknownMember
	}
	return name, nil
}

// memberNames maps the pseudonyms of the register to given and family
// name.
func (s *server) memberNames(ctx context.Context) (map[string]string, error) {
	if s.Directory == nil {
		return nil, errCoreUnavailable
	}
	ctx, cancel := context.WithTimeout(ctx, coreCheckLimit)
	defer cancel()
	list, err := s.Directory.Members(ctx)
	if err != nil {
		return nil, errCoreUnavailable
	}
	out := make(map[string]string, len(list))
	for _, m := range list {
		out[m.Member] = strings.TrimSpace(m.GivenName + " " + m.FamilyName)
	}
	return out, nil
}

// plan is a receipt checked up to its number.
type plan struct {
	draft                          store.ReceiptDraft
	rec                            store.Recipient
	source                         store.AddressSource
	hints                          []string
	replacesID                     string
	replacesNumber, replacesIssued string
}

// numbered is the plan as the page of a preview shows it.
func (p plan) numbered(today time.Time) store.Numbered {
	return store.Numbered{Draft: p.draft, IssuedOn: today, Recipient: p.rec, ReplacesNumber: p.replacesNumber, ReplacesIssuedOn: p.replacesIssued}
}

// renderReceipt renders n with the template of its kind, which a run
// learns only in the transaction of the number.
func renderReceipt(n store.Numbered) ([]byte, error) {
	switch n.Draft.Kind {
	case store.Collective:
		return printout.CollectiveReceipt(n)
	case store.SingleInKind:
		return printout.InKindReceipt(n)
	}
	return printout.MoneyReceipt(n)
}

// planReceipt runs the checks before the number in the order of the
// README: the address by hand, the confirmations when issue is set, the
// restore, the data key, the checks of prepare, the replacement and the
// recipient.
func (s *server) planReceipt(ctx context.Context, sess *session.Session, manual *store.Address, replacesID *string, issue, confirm, ack bool,
	prepare func() (store.ReceiptDraft, error)) (plan, error) {
	if manual != nil {
		a, err := store.ValidAddress(*manual)
		if err != nil {
			return plan{}, err
		}
		manual = &a
	}
	if replacesID != nil && *replacesID == "" {
		return plan{}, store.ErrInvalid
	}
	if issue && (!confirm || !ack) {
		return plan{}, errUnconfirmed
	}
	locked, err := s.Store.RestoreLocked(ctx)
	if err != nil {
		return plan{}, err
	}
	if locked {
		return plan{}, store.ErrRestoreUnconfirmed
	}
	if err := s.Store.CheckKey(); err != nil {
		return plan{}, err
	}
	draft, err := prepare()
	if err != nil {
		return plan{}, err
	}
	p := plan{draft: draft}
	if replacesID != nil {
		p.replacesID = *replacesID
		if p.replacesNumber, p.replacesIssued, err = s.Store.CheckReplacement(ctx, draft.Donor.ID, *replacesID); err != nil {
			return plan{}, err
		}
	}
	if p.rec, p.source, p.hints, err = s.recipientFor(ctx, draft.Donor, manual, sess.Sub); err != nil {
		return plan{}, err
	}
	return p, nil
}

// writeReceipt answers a page of package printout: no script, not cached.
func writeReceipt(w http.ResponseWriter, status int, page, footer []byte) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", printout.CSP)
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(page)+len(footer)))
	w.WriteHeader(status)
	_, _ = w.Write(page)
	_, _ = w.Write(footer)
}

// planHeaders names the source of the address and the hints of p.
func planHeaders(w http.ResponseWriter, p plan) {
	w.Header().Set("X-Address-Source", string(p.source))
	if len(p.hints) > 0 {
		w.Header().Set("X-Receipt-Hints", strings.Join(p.hints, ","))
	}
}

// preview answers the page of p with the note of a preview instead of
// number and check value. It saves no receipt and takes no number; the
// full address of an external donor it shows is logged as ADDRESS_SHOWN,
// as by GET /api/donors/{id}/address.
func (s *server) preview(w http.ResponseWriter, r *http.Request, sess *session.Session, p plan) {
	page, err := renderReceipt(p.numbered(s.Store.Today()))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if p.source == store.AddressDonor {
		if err := s.Store.AddressShown(r.Context(), p.draft.Donor.ID, sess.Sub); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	planHeaders(w, p)
	writeReceipt(w, http.StatusOK, page, printout.Footer("", "", printout.Preview))
}

// issue issues p: number, copy, chain and the page with its footer, once,
// counted as printed. The page is not kept apart from the sealed copy.
func (s *server) issue(w http.ResponseWriter, r *http.Request, sess *session.Session, p plan) {
	ids := make([]string, len(p.draft.Donations))
	for i, d := range p.draft.Donations {
		ids[i] = d.ID
	}
	out, page, err := s.Store.IssueReceipt(r.Context(), store.IssueInput{Kind: p.draft.Kind, DonorID: p.draft.Donor.ID, DonationIDs: ids,
		Recipient: p.rec, Source: p.source, ReplacesID: p.replacesID, Printed: true}, renderReceipt, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	w.Header().Set("X-Receipt-Id", out.ID)
	w.Header().Set("X-Receipt-Number", out.Number)
	planHeaders(w, p)
	writeReceipt(w, http.StatusCreated, page, printout.Footer(out.Number, out.SHA256, printout.Original))
}

// singlePlan reads POST /api/receipts or its preview.
func (s *server) singlePlan(r *http.Request, sess *session.Session, issue bool) (plan, error) {
	var in receiptInput
	if err := decode(r, &in); err != nil {
		return plan{}, err
	}
	kind := store.ReceiptKind(in.Kind)
	switch kind {
	case "":
		kind = store.SingleMoney
	case store.SingleMoney, store.SingleInKind:
	default:
		return plan{}, store.ErrInvalid
	}
	if in.DonationID == "" {
		return plan{}, store.ErrInvalid
	}
	return s.planReceipt(r.Context(), sess, in.Recipient, in.ReplacesID, issue, in.Confirm, in.LiabilityAck, func() (store.ReceiptDraft, error) {
		return s.Store.PrepareReceipt(r.Context(), kind, "", []string{in.DonationID})
	})
}

// collectivePlan reads POST /api/receipts/collective or its preview.
func (s *server) collectivePlan(r *http.Request, sess *session.Session, issue bool) (plan, error) {
	var in collectiveInput
	if err := decode(r, &in); err != nil {
		return plan{}, err
	}
	if in.DonorID == "" || !validYear(in.Year) {
		return plan{}, store.ErrInvalid
	}
	return s.planReceipt(r.Context(), sess, in.Recipient, in.ReplacesID, issue, in.Confirm, in.LiabilityAck, func() (store.ReceiptDraft, error) {
		return s.Store.PrepareCollective(r.Context(), in.DonorID, in.Year)
	})
}

// validYear reports whether year is one of the module (four digits).
func validYear(year int) bool { return year >= 1900 && year <= 9999 }

// previewReceipt is POST /api/receipts/preview.
func (s *server) previewReceipt(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	p, err := s.singlePlan(r, sess, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.preview(w, r, sess, p)
}

// issueReceipt is POST /api/receipts.
func (s *server) issueReceipt(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	p, err := s.singlePlan(r, sess, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.issue(w, r, sess, p)
}

// previewCollective is POST /api/receipts/collective/preview.
func (s *server) previewCollective(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	p, err := s.collectivePlan(r, sess, false)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.preview(w, r, sess, p)
}

// issueCollective is POST /api/receipts/collective.
func (s *server) issueCollective(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	p, err := s.collectivePlan(r, sess, true)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	s.issue(w, r, sess, p)
}

// printReceipts is POST /api/receipts/print {ids, confirm}: the stored
// pages, one per sheet, each with the footer Original the first time and
// Zweitschrift after. One receipt is its page as stored plus footer.
func (s *server) printReceipts(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		IDs     []string `json:"ids"`
		Confirm bool     `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if len(in.IDs) == 0 || len(in.IDs) > store.MaxPrints {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	printed, err := s.Store.PrintReceipts(r.Context(), in.IDs, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	kind := func(p store.Printed) printout.FooterKind {
		if p.Duplicate {
			return printout.Duplicate
		}
		return printout.Original
	}
	if len(printed) == 1 {
		p := printed[0]
		writeReceipt(w, http.StatusOK, p.Page, printout.Footer(p.Receipt.Number, p.Receipt.SHA256, kind(p)))
		return
	}
	sheets := make([]printout.Sheet, len(printed))
	for i, p := range printed {
		sheets[i] = printout.Sheet{Page: p.Page, Footer: printout.FooterLine(p.Receipt.Number, p.Receipt.SHA256, kind(p))}
	}
	page, err := printout.Sheets(sheets)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeReceipt(w, http.StatusOK, page, nil)
}

// revokeReceipt is POST /api/receipts/{id}/revoke {reason, confirm}.
func (s *server) revokeReceipt(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Reason  string `json:"reason"`
		Confirm bool   `json:"confirm"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !in.Confirm {
		s.fail(w, r, errUnconfirmed)
		return
	}
	out, err := s.Store.RevokeReceipt(r.Context(), r.PathValue("id"), in.Reason, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, struct {
		Receipt store.Receipt `json:"receipt"`
		Hints   []string      `json:"hints"`
	}{out, []string{hintReclaimOriginal}})
}

// yearParam reads the query parameter year, which must be there.
func yearParam(r *http.Request) (int, error) {
	year, ok := store.ParseYear(r.URL.Query().Get("year"))
	if !ok {
		return 0, store.ErrInvalid
	}
	return year, nil
}

// numbers is GET /api/receipts/numbers?year=: the list of numbers with
// the state of the chain, without names, addresses or reasons.
func (s *server) numbers(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	year, err := yearParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.Numbers(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// printNumbers is GET /api/receipts/numbers/print?year=: the same list as
// a page to print.
func (s *server) printNumbers(w http.ResponseWriter, r *http.Request, _ *session.Session) {
	year, err := yearParam(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.Numbers(r.Context(), year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	page, err := printout.Numbers(list, s.Store.Today())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeReceipt(w, http.StatusOK, page, nil)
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
