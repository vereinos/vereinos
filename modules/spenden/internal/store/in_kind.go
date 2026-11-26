package store

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"time"
)

// ErrValueAboveCost means a gift in kind held for less than a year is
// worth more than its purchase price (§ 10b Abs. 3 S. 3 EStG, R7-d).
var ErrValueAboveCost = errors.New("store: value above purchase price")

// The bases of the value of a gift in kind (valuation_basis).
const (
	ValuationInvoice    = "INVOICE"
	ValuationComparison = "COMPARISON"
	ValuationAppraisal  = "APPRAISAL"
	ValuationOther      = "OTHER"
)

var valuationBases = []string{ValuationInvoice, ValuationComparison, ValuationAppraisal, ValuationOther}

// methodInKind is donations.method of a gift in kind: the CHECK of 0002
// cannot be extended without copying the table.
const methodInKind = "OTHER"

// InKindInput is what a gift in kind adds to a donation. The questions
// are nil when unanswered. ValuationNote is required for ValuationOther.
type InKindInput struct {
	Description        string  `json:"description"`
	Age                string  `json:"age"`
	Condition          string  `json:"condition"`
	ValuationNote      *string `json:"valuation_note"`
	BusinessAssets     *bool   `json:"business_assets"`
	HeldUnderYear      *bool   `json:"held_under_year"`
	PurchasePriceCents *int64  `json:"purchase_price_cents"`
	ValuationBasis     string  `json:"valuation_basis"`
	ValuationPresent   *bool   `json:"valuation_present"`
	NotService         *bool   `json:"not_service"`
}

// NewInKindDonation is a gift in kind to enter by hand. ValueCents is its
// value (donations.amount_cents); the rest is as for money.
type NewInKindDonation struct {
	Donor            DonorInput
	ReceivedOn       time.Time
	ValueCents       int64
	Earmark          *string
	Consideration    *bool
	MemberObligation *bool
	Details          InKindInput
}

// InKind is the details of a gift in kind as the API shows them.
type InKind struct {
	Description        string  `json:"description"`
	Age                string  `json:"age"`
	Condition          string  `json:"condition"`
	ValuationNote      *string `json:"valuation_note"`
	BusinessAssets     bool    `json:"business_assets"`
	HeldUnderYear      bool    `json:"held_under_year"`
	PurchasePriceCents *int64  `json:"purchase_price_cents"`
	ValuationBasis     string  `json:"valuation_basis"`
	ValuationPresent   bool    `json:"valuation_present"`
	NotService         bool    `json:"not_service"`
}

// inKindText is the sealed part of the details.
type inKindText struct {
	Description   string  `json:"description"`
	Age           string  `json:"age"`
	Condition     string  `json:"condition"`
	ValuationNote *string `json:"valuation_note,omitempty"`
}

// inKindFacts is a row of in_kind_details as read, still sealed.
type inKindFacts struct {
	sealed           []byte
	businessAssets   bool
	heldUnderYear    bool
	purchasePrice    *int64
	basis            string
	valuationPresent bool
}

// inKindColumns are the columns of in_kind_details beside a donation.
const inKindColumns = `(SELECT k.details_enc FROM in_kind_details k WHERE k.donation_id = donations.id),
	(SELECT k.business_assets FROM in_kind_details k WHERE k.donation_id = donations.id),
	(SELECT k.held_under_year FROM in_kind_details k WHERE k.donation_id = donations.id),
	(SELECT k.purchase_price_cents FROM in_kind_details k WHERE k.donation_id = donations.id),
	(SELECT k.valuation_basis FROM in_kind_details k WHERE k.donation_id = donations.id),
	(SELECT k.valuation_present FROM in_kind_details k WHERE k.donation_id = donations.id)`

// inKindScan takes inKindColumns, NULL for a donation without details.
type inKindScan struct {
	sealed           []byte
	businessAssets   *bool
	heldUnderYear    *bool
	purchasePrice    *int64
	basis            *string
	valuationPresent *bool
}

func (k inKindScan) facts() *inKindFacts {
	if k.sealed == nil || k.businessAssets == nil || k.heldUnderYear == nil || k.basis == nil || k.valuationPresent == nil {
		return nil
	}
	return &inKindFacts{sealed: k.sealed, businessAssets: *k.businessAssets, heldUnderYear: *k.heldUnderYear,
		purchasePrice: k.purchasePrice, basis: *k.basis, valuationPresent: *k.valuationPresent}
}

func inKindAD(donationID string) []byte { return []byte("in_kind_details.details:" + donationID) }

// validateInKind checks the details of a gift in kind worth value and
// returns the text to seal, or the field that breaks a rule with its
// error.
func validateInKind(in InKindInput, value int64) (inKindText, string, error) {
	var out inKindText
	var ok bool
	for _, f := range []struct {
		field    string
		from     string
		to       *string
		min, max int
	}{
		{"in_kind.description", in.Description, &out.Description, 1, 300},
		{"in_kind.age", in.Age, &out.Age, 1, 50},
		{"in_kind.condition", in.Condition, &out.Condition, 1, 100},
	} {
		if *f.to, ok = text(f.from, f.min, f.max); !ok {
			return out, f.field, ErrInvalid
		}
	}
	switch {
	case in.BusinessAssets == nil:
		return out, "in_kind.business_assets", ErrQuestionUnanswered
	case in.HeldUnderYear == nil:
		return out, "in_kind.held_under_year", ErrQuestionUnanswered
	case in.PurchasePriceCents != nil && (*in.PurchasePriceCents < 1 || *in.PurchasePriceCents > MaxAmountCents):
		return out, "in_kind.purchase_price_cents", ErrInvalid
	case *in.HeldUnderYear && in.PurchasePriceCents == nil:
		return out, "in_kind.purchase_price_cents", ErrInvalid
	case !slices.Contains(valuationBases, in.ValuationBasis):
		return out, "in_kind.valuation_basis", ErrInvalid
	}
	if out.ValuationNote, ok = optText(in.ValuationNote, 1, 200); !ok || (in.ValuationBasis == ValuationOther && out.ValuationNote == nil) {
		return out, "in_kind.valuation_note", ErrInvalid
	}
	switch {
	case in.ValuationPresent == nil:
		return out, "in_kind.valuation_present", ErrQuestionUnanswered
	case in.NotService == nil || !*in.NotService:
		return out, "in_kind.not_service", ErrInvalid
	case *in.HeldUnderYear && value > *in.PurchasePriceCents:
		return out, "amount_cents", ErrValueAboveCost
	}
	return out, "", nil
}

// sealInKind seals t for the donation id; the key is KeyOK.
func (s *Store) sealInKind(id string, t inKindText) ([]byte, error) {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(t); err != nil {
		return nil, fmt.Errorf("store: in kind: %w", err)
	}
	sealed, err := s.inKindKey.Seal(bytes.TrimSuffix(buf.Bytes(), []byte("\n")), inKindAD(id))
	if err != nil {
		return nil, fmt.Errorf("store: seal in kind: %w", err)
	}
	return sealed, nil
}

// openInKind opens the details of the gift in kind d: nil without
// details, ErrKeyUnavailable or ErrKeyChanged without a usable key,
// ErrKeyChanged when they do not open (another key, or the value of
// another row).
func (s *Store) openInKind(d Donation) (*InKind, error) {
	f := d.facts
	if f == nil {
		return nil, nil
	}
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	plain, err := s.inKindKey.Open(f.sealed, inKindAD(d.ID))
	if err != nil {
		return nil, ErrKeyChanged
	}
	var t inKindText
	if err := json.Unmarshal(plain, &t); err != nil {
		return nil, fmt.Errorf("store: in kind: %w", err)
	}
	return &InKind{Description: t.Description, Age: t.Age, Condition: t.Condition, ValuationNote: t.ValuationNote,
		BusinessAssets: f.businessAssets, HeldUnderYear: f.heldUnderYear, PurchasePriceCents: f.purchasePrice,
		ValuationBasis: f.basis, ValuationPresent: f.valuationPresent, NotService: true}, nil
}

// revealInKind sets d.InKind where the key opens it, else leaves it nil.
func (s *Store) revealInKind(d *Donation) {
	if k, err := s.openInKind(*d); err == nil {
		d.InKind = k
	}
}

// AddInKindDonation enters a gift in kind from private assets by sub, in
// one transaction: the donation (method OTHER), its sealed details,
// DONATION_CHANGED (CREATED) and the period of the donor. It needs the
// data key (ErrKeyUnavailable, ErrKeyChanged); a rule broken is a
// *RowError with ErrInvalid, ErrQuestionUnanswered, ErrValueAboveCost,
// ErrNotFound or ErrDonorBlocked. Business assets and missing documents
// are stored, but get no receipt (Donation.Notice).
func (s *Store) AddInKindDonation(ctx context.Context, in NewInKindDonation, sub string) (Donation, error) {
	if err := s.CheckKey(); err != nil {
		return Donation{}, err
	}
	t, field, err := validateInKind(in.Details, in.ValueCents)
	if err != nil {
		return Donation{}, &RowError{Field: field, Err: err}
	}
	d := in.Details
	var out Donation
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		id, donorID, err := s.insertDonation(ctx, tx, 0, NewDonation{Donor: in.Donor, ReceivedOn: in.ReceivedOn, AmountCents: in.ValueCents,
			Method: methodInKind, Earmark: in.Earmark, Consideration: in.Consideration, MemberObligation: in.MemberObligation,
			Source: SourceManual}, KindInKind, s.Today(), formatTime(s.now()), map[string]group{}, sub)
		if err != nil {
			return err
		}
		sealed, err := s.sealInKind(id, t)
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO in_kind_details (donation_id, details_enc, business_assets, held_under_year,
			purchase_price_cents, valuation_basis, valuation_present, not_service, retain_until)
			SELECT ?, ?, ?, ?, ?, ?, ?, 1, retain_until FROM donations WHERE id = ?`,
			id, sealed, *d.BusinessAssets, *d.HeldUnderYear, d.PurchasePriceCents, d.ValuationBasis, *d.ValuationPresent, id)
		if err != nil {
			return fmt.Errorf("store: in kind details: %w", err)
		}
		if err := setDonorRetention(ctx, tx, donorID); err != nil {
			return err
		}
		if out, err = readDonation(ctx, tx, id); err != nil {
			return err
		}
		out.InKind, err = s.openInKind(out)
		return err
	})
	if err != nil {
		return Donation{}, err
	}
	return out, nil
}
