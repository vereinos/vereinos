package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
)

// MemberExport is what the module keeps about a member
// (/vos/export?subject_kind=member). It names no other member: who pays
// for the member is only "another member", and for whom the member pays
// only a count.
type MemberExport struct {
	Reductions   []MemberReductionExport `json:"reductions"`
	Payer        *PayerExport            `json:"payer"`
	PaysForCount int                     `json:"pays_for_count"`
	// Charges and Payments are the member's, without who wrote them.
	Charges  []ChargeExport  `json:"charges"`
	Payments []PaymentExport `json:"payments"`
	// HeldSince is set when the member was erased and the charges are
	// kept for their retention only.
	HeldSince *string `json:"held_since"`
	// Mandates are those the member's fees are collected through and
	// those the member holds the account of.
	Mandates []MandateExport `json:"mandates"`
	// CollectionItems are the shares of the member's charges in
	// collections.
	CollectionItems []CollectionItemExport `json:"collection_items"`
	// CollectionItemsAsHolder are the debits of the account of mandates
	// the member holds, while the mandate still names them.
	CollectionItemsAsHolder []CollectionHolderItemExport `json:"collection_items_as_holder"`
}

// ChargeExport is a charge in an export, without the member and without
// who wrote it.
type ChargeExport struct {
	ID              string         `json:"id"`
	FeeTypeID       string         `json:"fee_type_id"`
	DepartmentID    string         `json:"department_id"`
	Period          string         `json:"period"`
	Revision        int            `json:"revision"`
	DueOn           string         `json:"due_on"`
	BaseCents       int64          `json:"base_cents"`
	Reduction       *ReductionCopy `json:"reduction"`
	AmountCents     int64          `json:"amount_cents"`
	CancelsChargeID *string        `json:"cancels_charge_id"`
	Kind            string         `json:"kind"`
	CreatedAt       string         `json:"created_at"`
	RetainUntil     string         `json:"retain_until"`
}

// PaymentExport is a payment in an export, without who wrote it.
type PaymentExport struct {
	ID          string `json:"id"`
	ChargeID    string `json:"charge_id"`
	AmountCents int64  `json:"amount_cents"`
	PaidOn      string `json:"paid_on"`
	Method      string `json:"method"`
	// ReturnReason is the reason code of the bank of a RETURN; only in
	// the export of the member.
	ReturnReason *string `json:"return_reason,omitempty"`
	Note         *string `json:"note"`
	CreatedAt    string  `json:"created_at"`
	RetainUntil  string  `json:"retain_until"`
}

func chargeExports(cs []Charge) []ChargeExport {
	out := make([]ChargeExport, 0, len(cs))
	for _, c := range cs {
		out = append(out, ChargeExport{ID: c.ID, FeeTypeID: c.FeeTypeID, DepartmentID: c.DepartmentID, Period: c.Period, Revision: c.Revision,
			DueOn: c.DueOn, BaseCents: c.BaseCents, Reduction: c.Reduction, AmountCents: c.AmountCents, CancelsChargeID: c.CancelsChargeID,
			Kind: c.Kind, CreatedAt: c.CreatedAt, RetainUntil: c.RetainUntil})
	}
	return out
}

// paymentExports converts ps; withNote false leaves out the note and the
// reason code of a return, which are about the member, not about the
// account that wrote them.
func paymentExports(ps []Payment, withNote bool) []PaymentExport {
	out := make([]PaymentExport, 0, len(ps))
	for _, p := range ps {
		e := PaymentExport{ID: p.ID, ChargeID: p.ChargeID, AmountCents: p.AmountCents, PaidOn: p.PaidOn, Method: p.Method,
			CreatedAt: p.CreatedAt, RetainUntil: p.RetainUntil}
		if withNote {
			e.Note, e.ReturnReason = p.Note, p.ReturnReason
		}
		out = append(out, e)
	}
	return out
}

// MemberReductionExport is a reduction of the member with its name and
// value.
type MemberReductionExport struct {
	Name           string  `json:"name"`
	Kind           string  `json:"kind"`
	Value          int64   `json:"value"`
	ValidFrom      string  `json:"valid_from"`
	ValidTo        *string `json:"valid_to"`
	ProofCheckedOn *string `json:"proof_checked_on"`
}

// PayerExport is the payer row of the member.
type PayerExport struct {
	Method            string `json:"method"`
	PaidByOtherMember bool   `json:"paid_by_other_member"`
}

// AccountExport is what the module keeps about an account: the payer rows
// it changed last, without the members they belong to.
type AccountExport struct {
	PayersUpdated []PayerUpdateExport `json:"payers_updated"`
	// ChargesCreated and PaymentsCreated are those the account wrote,
	// without the members.
	ChargesCreated  []ChargeExport  `json:"charges_created"`
	PaymentsCreated []PaymentExport `json:"payments_created"`
	// MandatesWritten are the mandates the account created or changed
	// last, without IBAN and account holder.
	MandatesWritten []MandateAccountExport `json:"mandates_written"`
	// Audit are the rows of the audit log of the account.
	Audit []AuditEntry `json:"audit"`
	// CreditorChanged is true when the account changed the creditor data
	// last (settings.creditor_changed_by_sub).
	CreditorChanged bool `json:"creditor_changed"`
	// PrenoticesCreated are the pre-notifications the account printed.
	PrenoticesCreated []PrenoticeAccountExport `json:"prenotices_created"`
	// CollectionsWritten are the collections the account created or last
	// changed the state of.
	CollectionsWritten []CollectionAccountExport `json:"collections_written"`
}

// PrenoticeAccountExport is a pre-notification an account wrote.
type PrenoticeAccountExport struct {
	Reference   string `json:"reference"`
	DueOn       string `json:"due_on"`
	AmountCents int64  `json:"amount_cents"`
	Source      string `json:"source"`
	CreatedAt   string `json:"created_at"`
}

// PayerUpdateExport is a payer row last changed by the account.
type PayerUpdateExport struct {
	Method       string `json:"method"`
	PaysSelf     bool   `json:"pays_self"`
	UpdatedBySub string `json:"updated_by_sub"`
}

// ExportMember returns the data of member; an unknown member gets the
// same form, empty.
func (s *Store) ExportMember(ctx context.Context, member string) (MemberExport, error) {
	out := MemberExport{Reductions: []MemberReductionExport{}}
	rows, err := s.db.QueryContext(ctx, `SELECT r.name, r.kind, r.value, m.valid_from, m.valid_to, m.proof_checked_on
		FROM member_reductions m JOIN reductions r ON r.id = m.reduction_id WHERE m.member = ? ORDER BY m.valid_from, m.id`, member)
	if err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e MemberReductionExport
		if err := rows.Scan(&e.Name, &e.Kind, &e.Value, &e.ValidFrom, &e.ValidTo, &e.ProofCheckedOn); err != nil {
			return MemberExport{}, fmt.Errorf("store: export member: %w", err)
		}
		out.Reductions = append(out.Reductions, e)
	}
	if err := rows.Err(); err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	var p PayerExport
	err = s.db.QueryRowContext(ctx, `SELECT method, payer_member IS NOT NULL FROM payers WHERE member = ?`, member).Scan(&p.Method, &p.PaidByOtherMember)
	switch {
	case errors.Is(err, sql.ErrNoRows):
	case err != nil:
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	default:
		out.Payer = &p
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM payers WHERE payer_member = ?`, member).Scan(&out.PaysForCount); err != nil {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	cs, err := queryCharges(ctx, s.db, `SELECT `+chargeColumns+` FROM charges c WHERE c.member = ?
		ORDER BY c.fee_type_id, c.period, c.revision, c.cancels_charge_id IS NOT NULL, c.created_at, c.id`, member)
	if err != nil {
		return MemberExport{}, err
	}
	out.Charges = chargeExports(cs)
	ps, err := queryPayments(ctx, s.db, `SELECT `+paymentColumns+` FROM payments
		WHERE charge_id IN (SELECT id FROM charges WHERE member = ?) ORDER BY created_at, id`, member)
	if err != nil {
		return MemberExport{}, err
	}
	out.Payments = paymentExports(ps, true)
	err = s.db.QueryRowContext(ctx, `SELECT held_since FROM member_holds WHERE member = ?`, member).Scan(&out.HeldSince)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return MemberExport{}, fmt.Errorf("store: export member: %w", err)
	}
	if out.Mandates, err = s.mandatesOfMember(ctx, member); err != nil {
		return MemberExport{}, err
	}
	if out.CollectionItems, err = collectionItemsOfMember(ctx, s.db, member); err != nil {
		return MemberExport{}, err
	}
	if out.CollectionItemsAsHolder, err = collectionItemsOfHolder(ctx, s.db, member); err != nil {
		return MemberExport{}, err
	}
	return out, nil
}

// HeldRecords are the records of /vos/records whose data stays after a
// member with charges is erased.
var HeldRecords = []string{"charges", "member_holds", "payments"}

// Erased is what EraseMember did.
type Erased struct {
	// Rows counts the rows deleted or changed, for the log.
	Rows int64
	// Held is true when the member has charges and is held instead.
	Held bool
	// MandatesDeleted and MandatesRevoked count the mandates left without
	// payers; MandatesKept is true when a mandate with data of the member
	// stays (revoked, or held by them as account holder for others), as
	// mandate_holds remembers.
	MandatesDeleted, MandatesRevoked int
	MandatesKept                     bool
	// CollectionsKept is true when collection items keep data of the
	// member (receipts, Art. 17(3)(b) GDPR).
	CollectionsKept bool
}

// Retained are the records of /vos/records whose data of the member
// stays, sorted.
func (e Erased) Retained() []string {
	out := []string{}
	if e.Held {
		out = append(out, HeldRecords...)
	}
	if e.MandatesKept {
		out = append(out, "mandates")
	}
	if e.CollectionsKept {
		out = append(out, "collection_items")
	}
	slices.Sort(out)
	return out
}

// EraseMember deletes the reductions and the payer row of member and
// clears it as payer of others, who then lack a payer and a mandate, and
// as account holder of mandates. A mandate without payers left is deleted
// unless it was collected within MandateRetainMonths; then it is revoked
// and kept until retain_until (Art. 17(3)(b) GDPR). mandate_holds keeps
// which mandates still hold data of the member, until they go. Charges
// and payments are receipts and stay until retain_until; with any the
// member is held instead (Art. 17(3)(b), Art. 18 GDPR).
func (s *Store) EraseMember(ctx context.Context, member string) (Erased, error) {
	var out Erased
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		// The mandates with data of the member: those they hold the
		// account of, and those they pay through.
		type link struct {
			id     string
			holder bool
		}
		var linked []link
		rows, err := tx.QueryContext(ctx, `SELECT id, holder_member IS ?1 FROM mandates
			WHERE holder_member = ?1 OR id IN (SELECT mandate_id FROM payers WHERE member = ?1)`, member)
		if err != nil {
			return fmt.Errorf("store: erase member: %w", err)
		}
		for rows.Next() {
			var l link
			if err := rows.Scan(&l.id, &l.holder); err != nil {
				rows.Close()
				return fmt.Errorf("store: erase member: %w", err)
			}
			linked = append(linked, l)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: erase member: %w", err)
		}
		if out.CollectionsKept, err = memberInCollections(ctx, tx, member); err != nil {
			return err
		}
		for _, q := range []string{
			`DELETE FROM member_reductions WHERE member = ?`,
			`DELETE FROM payers WHERE member = ?`,
			`UPDATE payers SET payer_member = NULL, mandate_id = NULL WHERE payer_member = ?`,
			`UPDATE mandates SET holder_member = NULL WHERE holder_member = ?`,
		} {
			c, err := count(tx.ExecContext(ctx, q, member))
			if err != nil {
				return fmt.Errorf("store: erase member: %w", err)
			}
			out.Rows += int64(c)
		}
		o, err := s.endOrphanedMandates(ctx, tx, nil, true)
		if err != nil {
			return err
		}
		out.MandatesDeleted, out.MandatesRevoked = o.deleted, o.revoked
		out.Rows += int64(o.deleted + o.revoked)
		// A mandate that stays keeps data of the member: as account
		// holder, or as payer of a revoked one. An active mandate the
		// member only paid through keeps nothing of them.
		for _, l := range linked {
			_, err := tx.ExecContext(ctx, `INSERT INTO mandate_holds (member, mandate_id, as_holder) SELECT ?1, id, ?3 FROM mandates
				WHERE id = ?2 AND (?3 OR status = 'REVOKED')
				ON CONFLICT (member, mandate_id) DO UPDATE SET as_holder = max(as_holder, excluded.as_holder)`, member, l.id, l.holder)
			if err != nil {
				return fmt.Errorf("store: hold mandate: %w", err)
			}
		}
		if out.MandatesKept, err = exists(ctx, tx, `SELECT 1 FROM mandate_holds WHERE member = ? LIMIT 1`, member); err != nil {
			return err
		}
		has, err := exists(ctx, tx, `SELECT 1 FROM charges WHERE member = ? LIMIT 1`, member)
		if err != nil || !has {
			return err
		}
		out.Held = true
		_, err = tx.ExecContext(ctx, `INSERT INTO member_holds (member, held_since) VALUES (?, ?) ON CONFLICT (member) DO NOTHING`,
			member, formatTime(s.now()))
		if err != nil {
			return fmt.Errorf("store: hold member: %w", err)
		}
		return nil
	})
	return out, err
}

// ExportAccount returns the data of the account sub; an unknown one gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{PayersUpdated: []PayerUpdateExport{}}
	var err error
	if out.MandatesWritten, err = mandatesWrittenBy(ctx, s.db, sub); err != nil {
		return AccountExport{}, err
	}
	if out.Audit, err = auditOf(ctx, s.db, sub); err != nil {
		return AccountExport{}, err
	}
	if out.CreditorChanged, err = exists(ctx, s.db, `SELECT 1 FROM settings WHERE creditor_changed_by_sub = ?`, sub); err != nil {
		return AccountExport{}, err
	}
	if out.PrenoticesCreated, err = prenoticesWrittenBy(ctx, s.db, sub); err != nil {
		return AccountExport{}, err
	}
	if out.CollectionsWritten, err = collectionsWrittenBy(ctx, s.db, sub); err != nil {
		return AccountExport{}, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT method, payer_member IS NULL FROM payers WHERE updated_by_sub = ? ORDER BY rowid`, sub)
	if err != nil {
		return AccountExport{}, fmt.Errorf("store: export account: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		e := PayerUpdateExport{UpdatedBySub: sub}
		if err := rows.Scan(&e.Method, &e.PaysSelf); err != nil {
			return AccountExport{}, fmt.Errorf("store: export account: %w", err)
		}
		out.PayersUpdated = append(out.PayersUpdated, e)
	}
	if err := rows.Err(); err != nil {
		return AccountExport{}, fmt.Errorf("store: export account: %w", err)
	}
	cs, err := queryCharges(ctx, s.db, `SELECT `+chargeColumns+` FROM charges c WHERE c.created_by_sub = ? ORDER BY c.created_at, c.id`, sub)
	if err != nil {
		return AccountExport{}, err
	}
	out.ChargesCreated = chargeExports(cs)
	ps, err := queryPayments(ctx, s.db, `SELECT `+paymentColumns+` FROM payments WHERE created_by_sub = ? ORDER BY created_at, id`, sub)
	if err != nil {
		return AccountExport{}, err
	}
	out.PaymentsCreated = paymentExports(ps, false)
	return out, nil
}

// EraseAccount clears the account sub as the last to change payer rows,
// mandates, the creditor data and the state of collections and as the
// writer of charges, payments, mandates, pre-notifications and
// collections (the
// one change the triggers allow on charges and payments). The audit log
// keeps sub (Art. 6(1)(f) GDPR, AuditRetainYears); audit is true when it
// has rows of sub. It returns how many rows changed, for the log.
func (s *Store) EraseAccount(ctx context.Context, sub string) (n int64, audit bool, err error) {
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, q := range []string{
			`UPDATE payers SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
			`UPDATE mandates SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE mandates SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
			`UPDATE charges SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE payments SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE settings SET creditor_changed_by_sub = NULL WHERE creditor_changed_by_sub = ?`,
			`UPDATE prenotices SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE collections SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE collections SET state_by_sub = NULL WHERE state_by_sub = ?`,
		} {
			c, err := count(tx.ExecContext(ctx, q, sub))
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			n += int64(c)
		}
		var err error
		audit, err = exists(ctx, tx, `SELECT 1 FROM audit WHERE sub = ? LIMIT 1`, sub)
		return err
	})
	return n, audit, err
}

func prenoticesWrittenBy(ctx context.Context, q querier, sub string) ([]PrenoticeAccountExport, error) {
	rows, err := q.QueryContext(ctx, `SELECT m.reference, p.due_on, p.amount_cents, p.source, p.created_at
		FROM prenotices p JOIN mandates m ON m.id = p.mandate_id WHERE p.created_by_sub = ? ORDER BY p.created_at, p.rowid`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export account prenotices: %w", err)
	}
	defer rows.Close()
	out := []PrenoticeAccountExport{}
	for rows.Next() {
		var e PrenoticeAccountExport
		if err := rows.Scan(&e.Reference, &e.DueOn, &e.AmountCents, &e.Source, &e.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: export account prenotices: %w", err)
		}
		out = append(out, e)
	}
	return out, rows.Err()
}
