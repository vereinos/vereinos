package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
)

// MyCoverage is what covers a donation as its donor sees it: the number
// of a valid receipt, or a simplified proof; no IDs.
type MyCoverage struct {
	Kind   string `json:"kind"`
	Number string `json:"number,omitempty"`
}

// MyDonation is a donation as its donor sees it ("Meine Spenden").
// Description is that of a gift in kind, nil for other kinds and while
// the data key does not open it.
type MyDonation struct {
	ID          string      `json:"id"`
	ReceivedOn  string      `json:"received_on"`
	Kind        string      `json:"kind"`
	AmountCents int64       `json:"amount_cents"`
	Earmark     *string     `json:"earmark"`
	Description *string     `json:"description"`
	Covered     *MyCoverage `json:"covered"`
}

// MyReceipt is a receipt as its donor sees it: no address, no check
// value.
type MyReceipt struct {
	ID               string      `json:"id"`
	Number           string      `json:"number"`
	Kind             ReceiptKind `json:"kind"`
	IssuedOn         string      `json:"issued_on"`
	TotalCents       int64       `json:"total_cents"`
	State            string      `json:"state"`
	ReplacedByNumber *string     `json:"replaced_by_number"`
}

// ownDonor is the condition on the donor o of a member, not blocked (a
// blocked donor is restricted after an erasure, Art. 18 GDPR).
const ownDonor = `o.member = ? AND o.blocked_at IS NULL`

// HasMemberDonor reports whether member is a donor that is not blocked.
func (s *Store) HasMemberDonor(ctx context.Context, member string) (bool, error) {
	if !ValidMember(member) {
		return false, nil
	}
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM donors o WHERE `+ownDonor, member).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: member donor: %w", err)
	}
	return true, nil
}

// MyDonations returns the donations of the donor of member, newest
// first, without cancellations and the donations they cancel; none
// without such a donor. It works without the data key, then without the
// descriptions of gifts in kind.
func (s *Store) MyDonations(ctx context.Context, member string) ([]MyDonation, error) {
	out := []MyDonation{}
	if !ValidMember(member) {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT d.id, d.received_on, d.kind, d.amount_cents, d.earmark,
		(SELECT r.number FROM receipt_items i JOIN receipts r ON r.id = i.receipt_id
			WHERE i.donation_id = d.id AND i.active = 1 AND r.state = 'ISSUED'),
		EXISTS (SELECT 1 FROM simple_proofs p WHERE p.donation_id = d.id),
		(SELECT k.details_enc FROM in_kind_details k WHERE k.donation_id = d.id)
		FROM donations d JOIN donors o ON o.id = d.donor_id
		WHERE `+ownDonor+` AND d.cancels_id IS NULL AND NOT EXISTS (SELECT 1 FROM donations c WHERE c.cancels_id = d.id)
		ORDER BY d.received_on DESC, d.created_at DESC, d.id`, member)
	if err != nil {
		return nil, fmt.Errorf("store: my donations: %w", err)
	}
	defer rows.Close()
	keyOK := s.CheckKey() == nil
	for rows.Next() {
		var d MyDonation
		var number *string
		var proven bool
		var sealed []byte
		if err := rows.Scan(&d.ID, &d.ReceivedOn, &d.Kind, &d.AmountCents, &d.Earmark, &number, &proven, &sealed); err != nil {
			return nil, fmt.Errorf("store: my donations: %w", err)
		}
		if sealed != nil && keyOK {
			d.Description = s.inKindDescription(d.ID, sealed)
		}
		switch {
		case number != nil:
			d.Covered = &MyCoverage{Kind: CoveredReceipt, Number: *number}
		case proven:
			d.Covered = &MyCoverage{Kind: CoveredProof}
		}
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: my donations: %w", err)
	}
	return out, nil
}

// inKindDescription opens the description of the gift in kind id, nil
// when it does not open.
func (s *Store) inKindDescription(id string, sealed []byte) *string {
	plain, err := s.inKindKey.Open(sealed, inKindAD(id))
	if err != nil {
		return nil
	}
	var t inKindText
	if json.Unmarshal(plain, &t) != nil {
		return nil
	}
	return &t.Description
}

// MyReceipts returns the receipts of the donor of member, valid and
// revoked, newest first; none without such a donor.
func (s *Store) MyReceipts(ctx context.Context, member string) ([]MyReceipt, error) {
	out := []MyReceipt{}
	if !ValidMember(member) {
		return out, nil
	}
	rows, err := s.db.QueryContext(ctx, `SELECT r.id, r.number, r.kind, r.issued_on, r.total_cents, r.state,
		(SELECT n.number FROM receipts n WHERE n.replaces_id = r.id ORDER BY n.year, n.seq LIMIT 1)
		FROM receipts r JOIN donors o ON o.id = r.donor_id
		WHERE `+ownDonor+` ORDER BY r.year DESC, r.seq DESC`, member)
	if err != nil {
		return nil, fmt.Errorf("store: my receipts: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var r MyReceipt
		if err := rows.Scan(&r.ID, &r.Number, &r.Kind, &r.IssuedOn, &r.TotalCents, &r.State, &r.ReplacedByNumber); err != nil {
			return nil, fmt.Errorf("store: my receipts: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: my receipts: %w", err)
	}
	return out, nil
}

// MemberCopy opens the page without footer of the valid receipt id of
// the donor of member, checks it against its hash and writes
// RECEIPT_SELF_VIEWED by sub in the same transaction. It is no print:
// receipt_prints stays as it is. An error of the key first; then
// ErrNotFound alike for a receipt of someone else, an unknown one and a
// revoked one; ErrCopyMismatch.
func (s *Store) MemberCopy(ctx context.Context, member, id, sub string) (Receipt, []byte, error) {
	if err := s.CheckKey(); err != nil {
		return Receipt{}, nil, err
	}
	if !ValidMember(member) {
		return Receipt{}, nil, ErrNotFound
	}
	var r Receipt
	var page []byte
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var sealed []byte
		var err error
		r, err = scanReceipt(tx.QueryRowContext(ctx, `SELECT `+receiptColumns+`, html_enc FROM receipts
			WHERE id = ? AND state = ? AND donor_id IN (SELECT o.id FROM donors o WHERE `+ownDonor+`)`, id, ReceiptIssued, member), &sealed)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: receipt: %w", err)
		}
		if page, err = s.openCopy(id, sealed, r.SHA256); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditReceiptSelfViewed, id, "")
	})
	if busy(err) {
		return Receipt{}, nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if err != nil {
		return Receipt{}, nil, err
	}
	return r, page, nil
}
