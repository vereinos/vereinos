package api

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/coredir"
	"github.com/vereinos/vereinos/modules/spenden/internal/session"
	"github.com/vereinos/vereinos/modules/spenden/internal/store"
)

// runDonor is a donor of a run with what a receipt for it would say.
type runDonor struct {
	store.RunDonor
	// name is the member's name from the register, or the external name.
	name string
	// address and source are where its receipt would take the address
	// from; source "" means none.
	address store.Address
	source  store.AddressSource
	// skip is the code of a donor the run leaves out; warning a hint for
	// it (address_ignored).
	skip, warning string
}

// kind is the receipt a run issues for d: one donation alone, more
// together.
func (d runDonor) kind() store.ReceiptKind {
	if d.Donations == 1 {
		return store.SingleMoney
	}
	return store.Collective
}

// runCheck runs the locks of every receipt before a run: restore, data
// key and the club.
func (s *server) runCheck(ctx context.Context) error {
	locked, err := s.Store.RestoreLocked(ctx)
	if err != nil {
		return err
	}
	if locked {
		return store.ErrRestoreUnconfirmed
	}
	if err := s.Store.CheckKey(); err != nil {
		return err
	}
	return s.Store.CheckIssuer(ctx)
}

// runDonors resolves names and addresses of donors: members from the
// register and the core (one read per 100 members, ADDRESS_READ_CORE),
// external donors by whether they have an address. manual is the address
// by hand per donor ID; for an external donor or a member the core has an
// address for it is ignored with the warning address_ignored. Addresses
// of external donors are not opened here.
func (s *server) runDonors(ctx context.Context, list []store.RunDonor, manual map[string]store.Address, sub string) ([]runDonor, error) {
	var members []string
	for _, d := range list {
		if d.Member != nil && !d.Blocked {
			members = append(members, *d.Member)
		}
	}
	var names map[string]string
	found := map[string]store.Address{}
	if len(members) > 0 {
		var err error
		if found, err = s.coreAddresses(ctx, members, sub); err != nil {
			return nil, err
		}
		if names, err = s.memberNames(ctx); err != nil {
			return nil, err
		}
	}
	out := make([]runDonor, 0, len(list))
	for _, d := range list {
		r := runDonor{RunDonor: d}
		hand, byHand := manual[d.DonorID]
		switch {
		case d.Blocked:
			r.skip = "donor_blocked"
		case d.Member == nil:
			r.name = *d.Name
			if byHand {
				r.warning = hintAddressIgnored
			}
			if d.HasAddress {
				r.source = store.AddressDonor
			}
		default:
			name, ok := names[*d.Member]
			if !ok {
				r.skip = "unknown_member"
				break
			}
			r.name = name
			if a, ok := found[*d.Member]; ok {
				r.address, r.source = a, store.AddressCore
				if byHand {
					r.warning = hintAddressIgnored
				}
			} else if byHand {
				r.address, r.source = hand, store.AddressManual
			}
		}
		if r.skip == "" && r.source == "" {
			r.skip = "address_missing"
		}
		out = append(out, r)
	}
	return out, nil
}

// runNote is a donor and a code in the answer of a run.
type runNote struct {
	DonorID string `json:"donor_id"`
	Code    string `json:"code"`
}

// previewRun is POST /api/receipts/runs/preview {year}: who would get
// which receipt, and who has no address yet (missing, with the name to
// ask for it, never an address). It saves nothing but ADDRESS_READ_CORE.
func (s *server) previewRun(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	var in struct {
		Year int `json:"year"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validYear(in.Year) {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	ctx := r.Context()
	if err := s.runCheck(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.RunDonors(ctx, in.Year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	donors, err := s.runDonors(ctx, list, nil, sess.Sub)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type ready struct {
		DonorID       string              `json:"donor_id"`
		Kind          store.ReceiptKind   `json:"kind"`
		AddressSource store.AddressSource `json:"address_source"`
	}
	type missing struct {
		DonorID string `json:"donor_id"`
		Name    string `json:"name"`
	}
	out := struct {
		Year       int       `json:"year"`
		Donors     int       `json:"donors"`
		Donations  int       `json:"donations"`
		TotalCents int64     `json:"total_cents"`
		Ready      []ready   `json:"ready"`
		Missing    []missing `json:"missing"`
		Skipped    []runNote `json:"skipped"`
	}{Year: in.Year, Donors: len(donors), Ready: []ready{}, Missing: []missing{}, Skipped: []runNote{}}
	for _, d := range donors {
		out.Donations += d.Donations
		out.TotalCents += d.TotalCents
		switch d.skip {
		case "":
			out.Ready = append(out.Ready, ready{DonorID: d.DonorID, Kind: d.kind(), AddressSource: d.source})
		case "address_missing":
			out.Missing = append(out.Missing, missing{DonorID: d.DonorID, Name: d.name})
		default:
			out.Skipped = append(out.Skipped, runNote{DonorID: d.DonorID, Code: d.skip})
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// skipCodes are the errors of one donor a run notes and goes on after;
// any other error stops it.
var skipCodes = []string{"invalid", "not_found", "donor_blocked", "not_receiptable", "donation_receipted", "already_proven",
	"nothing_to_receipt", "address_missing", "is_member", "too_many_donations"}

// run is POST /api/receipts/runs {year, confirm, liability_ack, manual}:
// a receipt for each of at most store.MaxRunDonors donors with open
// donations in year, each in its own transaction: a single receipt for
// one donation, a collective one for more. A second run issues only what
// is still open. The pages are printed later (POST /api/receipts/print).
//
// A call ends after runBudget, counted from its start, before the next
// donor, and starts no block of addresses that could end past runBudget
// (runBlockTime), so its answer with the receipts it issued reaches the
// client before the write timeout of the server; remaining
// then names the donors not yet looked at and the client calls again. To
// make progress, a call goes on past the budget until it has issued one
// receipt.
func (s *server) run(w http.ResponseWriter, r *http.Request, sess *session.Session) {
	start := runNow()
	deadline := start.Add(runBudget)
	var in struct {
		Year         int                      `json:"year"`
		Confirm      bool                     `json:"confirm"`
		LiabilityAck bool                     `json:"liability_ack"`
		Manual       map[string]store.Address `json:"manual"`
	}
	if err := decode(r, &in); err != nil {
		s.fail(w, r, err)
		return
	}
	if !validYear(in.Year) || len(in.Manual) > store.MaxRunDonors {
		s.fail(w, r, store.ErrInvalid)
		return
	}
	for id, a := range in.Manual {
		checked, err := store.ValidAddress(a)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		in.Manual[id] = checked
	}
	if !in.Confirm || !in.LiabilityAck {
		s.fail(w, r, errUnconfirmed)
		return
	}
	ctx := r.Context()
	if err := s.runCheck(ctx); err != nil {
		s.fail(w, r, err)
		return
	}
	list, err := s.Store.RunDonors(ctx, in.Year)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type issued struct {
		ID      string            `json:"id"`
		Number  string            `json:"number"`
		DonorID string            `json:"donor_id"`
		Kind    store.ReceiptKind `json:"kind"`
	}
	out := struct {
		Year      int       `json:"year"`
		Issued    []issued  `json:"issued"`
		Skipped   []runNote `json:"skipped"`
		Warnings  []runNote `json:"warnings"`
		Remaining int       `json:"remaining"`
		Stopped   string    `json:"stopped,omitempty"`
	}{Year: in.Year, Issued: []issued{}, Skipped: []runNote{}, Warnings: []runNote{}}
	donors, examined, budgetHit, err := s.runSelect(ctx, list, in.Manual, sess.Sub, deadline)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out.Remaining = len(list) - examined
	for i, d := range donors {
		if len(out.Issued) > 0 && !runNow().Before(deadline) {
			// donors[i] is list[i].
			out.Remaining, budgetHit = len(list)-i, true
			break
		}
		if d.warning != "" {
			out.Warnings = append(out.Warnings, runNote{DonorID: d.DonorID, Code: d.warning})
		}
		if d.skip != "" {
			out.Skipped = append(out.Skipped, runNote{DonorID: d.DonorID, Code: d.skip})
			continue
		}
		rec := store.Recipient{Name: d.name, Address: d.address}
		if d.source == store.AddressDonor {
			if rec, err = s.Store.DonorRecipient(ctx, d.DonorID); err != nil {
				if !s.runSkip(&out.Skipped, &out.Stopped, d.DonorID, err) {
					break
				}
				continue
			}
		}
		rc, _, err := s.Store.IssueReceipt(ctx, store.IssueInput{DonorID: d.DonorID, Year: in.Year, Recipient: rec, Source: d.source},
			renderReceipt, sess.Sub)
		if err != nil {
			if !s.runSkip(&out.Skipped, &out.Stopped, d.DonorID, err) {
				break
			}
			continue
		}
		out.Issued = append(out.Issued, issued{ID: rc.ID, Number: rc.Number, DonorID: rc.DonorID, Kind: rc.Kind})
	}
	slices.SortFunc(out.Issued, func(a, b issued) int { return strings.Compare(a.Number, b.Number) })
	s.log.InfoContext(ctx, "receipt run", "issued", len(out.Issued), "skipped", len(out.Skipped), "remaining", out.Remaining,
		"stopped", out.Stopped != "", "budget_hit", budgetHit, "duration_ms", runNow().Sub(start).Milliseconds())
	writeJSON(w, http.StatusOK, out)
}

// runLimit, runBatch, runBudget and runNow are the limits and the clock
// of a run; tests change them.
var (
	runLimit  = store.MaxRunDonors
	runBatch  = coredir.MaxAddressBatch
	runBudget = 20 * time.Second
	runNow    = time.Now
)

// runBlockTime is the longest one block of addresses may take: the
// request for the addresses and a fetch of the register for the names.
const runBlockTime = coredir.CoreTimeout + coredir.RegisterTimeout

// runSelect resolves list in batches of runBatch until runLimit donors can
// be issued, so donors without an address do not keep later ones out of a
// run. It starts no batch that could end past deadline (runBlockTime
// before it), unless no donor so far can be issued (budgetHit then says
// so). It
// returns the donors resolved, up to the last one issued, and how many of
// list they are.
func (s *server) runSelect(ctx context.Context, list []store.RunDonor, manual map[string]store.Address, sub string,
	deadline time.Time) (_ []runDonor, examined int, budgetHit bool, _ error) {
	var out []runDonor
	issuable := 0
	last := deadline.Add(-runBlockTime)
	for examined < len(list) {
		if issuable > 0 && !runNow().Before(last) {
			return out, examined, true, nil
		}
		end := min(examined+runBatch, len(list))
		batch, err := s.runDonors(ctx, list[examined:end], manual, sub)
		if err != nil {
			return nil, 0, false, err
		}
		for _, d := range batch {
			if d.skip == "" {
				if issuable == runLimit {
					return out, examined, false, nil
				}
				issuable++
			}
			out = append(out, d)
			examined++
		}
	}
	return out, examined, false, nil
}

// runSkip notes err of a donor in skipped and reports true when the run
// goes on; else it sets stopped to the code and logs err without values.
func (s *server) runSkip(skipped *[]runNote, stopped *string, donorID string, err error) bool {
	_, code := errorCode(err)
	if slices.Contains(skipCodes, code) {
		*skipped = append(*skipped, runNote{DonorID: donorID, Code: code})
		return true
	}
	*stopped = code
	if code == "internal" {
		s.log.Error("receipt run stopped", "err", err)
	}
	return false
}
