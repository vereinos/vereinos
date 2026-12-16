package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
)

// ExemptionRef is a notice an account entered, as /vos/export shows it:
// no contents.
type ExemptionRef struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	IssuedOn string `json:"issued_on"`
}

// EntryRef is a donor or donation an account entered, as /vos/export
// shows it: ID and the day of entry (Europe/Berlin), no contents.
type EntryRef struct {
	ID        string `json:"id"`
	CreatedOn string `json:"created_on"`
}

// AccountExport is what the module holds about an account
// (/vos/export): the notices, donors, donations and imports it entered,
// the receipts and simplified proofs it issued, the numbers it set after
// a restore, when it
// last saved the club data (if it was the last to do so) and its rows of
// the audit log.
type AccountExport struct {
	ExemptionsCreated []ExemptionRef `json:"exemptions_created"`
	DonorsCreated     []EntryRef     `json:"donors_created"`
	DonationsCreated  []EntryRef     `json:"donations_created"`
	ImportsCreated    []EntryRef     `json:"imports_created"`
	ReceiptsIssued    []EntryRef     `json:"receipts_issued"`
	ProofsIssued      []EntryRef     `json:"simple_proofs_issued"`
	NumberFloorsSet   []EntryRef     `json:"number_floors_set"`
	SettingsUpdatedAt *string        `json:"settings_updated_at"`
	Audit             []AuditEntry   `json:"audit"`
}

// entryRefs reads ID and created_at of the rows of table entered by sub.
func entryRefs(ctx context.Context, q querier, table, sub string) ([]EntryRef, error) {
	return entryRefsBy(ctx, q, table, "created_by_sub", "created_at", sub)
}

// entryRefsBy reads ID and the time column at of the rows of table whose
// column by is sub; table and columns are constants of the callers.
func entryRefsBy(ctx context.Context, q querier, table, by, at, sub string) ([]EntryRef, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, `+at+` FROM `+table+` WHERE `+by+` = ? ORDER BY `+at+`, id`, sub)
	if err != nil {
		return nil, fmt.Errorf("store: export %s: %w", table, err)
	}
	defer rows.Close()
	out := []EntryRef{}
	for rows.Next() {
		var r EntryRef
		var at string
		if err := rows.Scan(&r.ID, &at); err != nil {
			return nil, fmt.Errorf("store: export %s: %w", table, err)
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("store: export %s: %w", table, err)
		}
		r.CreatedOn = exemption.Today(t).Format(time.DateOnly)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ExportAccount returns the data of the account sub; an unknown sub gets
// the same form, empty.
func (s *Store) ExportAccount(ctx context.Context, sub string) (AccountExport, error) {
	out := AccountExport{ExemptionsCreated: []ExemptionRef{}, Audit: []AuditEntry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, kind, issued_on FROM exemptions WHERE created_by_sub = ? ORDER BY created_at, id`, sub)
		if err != nil {
			return fmt.Errorf("store: export exemptions: %w", err)
		}
		for rows.Next() {
			var e ExemptionRef
			if err := rows.Scan(&e.ID, &e.Kind, &e.IssuedOn); err != nil {
				rows.Close()
				return fmt.Errorf("store: export exemptions: %w", err)
			}
			out.ExemptionsCreated = append(out.ExemptionsCreated, e)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: export exemptions: %w", err)
		}
		if out.DonorsCreated, err = entryRefs(ctx, tx, "donors", sub); err != nil {
			return err
		}
		if out.DonationsCreated, err = entryRefs(ctx, tx, "donations", sub); err != nil {
			return err
		}
		if out.ImportsCreated, err = entryRefs(ctx, tx, "imports", sub); err != nil {
			return err
		}
		if out.ReceiptsIssued, err = entryRefsBy(ctx, tx, "receipts", "issued_by_sub", "created_at", sub); err != nil {
			return err
		}
		if out.ProofsIssued, err = entryRefsBy(ctx, tx, "simple_proofs", "issued_by_sub", "created_at", sub); err != nil {
			return err
		}
		if out.NumberFloorsSet, err = entryRefsBy(ctx, tx, "number_floors", "set_by_sub", "set_at", sub); err != nil {
			return err
		}
		err = tx.QueryRowContext(ctx, `SELECT updated_at FROM settings WHERE id = 1 AND updated_by_sub = ?`, sub).Scan(&out.SettingsUpdatedAt)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("store: export settings: %w", err)
		}
		rows, err = tx.QueryContext(ctx, `SELECT at, action, object_id, detail FROM audit WHERE sub = ? ORDER BY at, id`, sub)
		if err != nil {
			return fmt.Errorf("store: export audit: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var a AuditEntry
			if err := rows.Scan(&a.At, &a.Action, &a.ObjectID, &a.Detail); err != nil {
				return fmt.Errorf("store: export audit: %w", err)
			}
			out.Audit = append(out.Audit, a)
		}
		return rows.Err()
	})
	if err != nil {
		return AccountExport{}, err
	}
	return out, nil
}

// EraseAccount clears sub as created_by_sub of notices, donors,
// donations and imports, as issued_by_sub of receipts and simplified
// proofs, set_by_sub of
// number_floors and updated_by_sub of the settings and returns the rows
// changed. Its rows of the audit log
// stay until retention.AuditYears (audit true when there are any).
func (s *Store) EraseAccount(ctx context.Context, sub string) (rows int64, audit bool, err error) {
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		for _, q := range []string{
			`UPDATE exemptions SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE donors SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE donations SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE imports SET created_by_sub = NULL WHERE created_by_sub = ?`,
			`UPDATE receipts SET issued_by_sub = NULL WHERE issued_by_sub = ?`,
			`UPDATE simple_proofs SET issued_by_sub = NULL WHERE issued_by_sub = ?`,
			`UPDATE number_floors SET set_by_sub = NULL WHERE set_by_sub = ?`,
			`UPDATE settings SET updated_by_sub = NULL WHERE updated_by_sub = ?`,
		} {
			res, err := tx.ExecContext(ctx, q, sub)
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			n, err := res.RowsAffected()
			if err != nil {
				return fmt.Errorf("store: erase account: %w", err)
			}
			rows += n
		}
		var one int
		err := tx.QueryRowContext(ctx, `SELECT 1 FROM audit WHERE sub = ? LIMIT 1`, sub).Scan(&one)
		switch {
		case err == nil:
			audit = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase account: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, false, err
	}
	return rows, audit, nil
}

// MemberDonor is the donor row of a member as /vos/export shows it.
type MemberDonor struct {
	ID          string  `json:"id"`
	Member      string  `json:"member"`
	BlockedAt   *string `json:"blocked_at"`
	CreatedAt   string  `json:"created_at"`
	RetainUntil string  `json:"retain_until"`
}

// MemberReceipt is a receipt as /vos/export shows it to the member: the
// copy as issued (without footer), nil when the data key is not ok or the
// copy does not open.
type MemberReceipt struct {
	ID         string `json:"id"`
	Number     string `json:"number"`
	Kind       string `json:"kind"`
	IssuedOn   string `json:"issued_on"`
	TotalCents int64  `json:"total_cents"`
	State      string `json:"state"`
	// MailState is the state of the mail "receipt ready" (receipt_mails),
	// nil when none was due.
	MailState *string `json:"mail_state"`
	HTML      *string `json:"html"`
}

// MemberProof is a simplified proof as /vos/export shows it to the
// member: the copy as issued (without footer), nil as in MemberReceipt.
type MemberProof struct {
	ID         string  `json:"id"`
	DonationID string  `json:"donation_id"`
	IssuedOn   string  `json:"issued_on"`
	HTML       *string `json:"html"`
}

// MemberInKind is the details of a gift in kind as /vos/export shows them
// to the member. Without a usable data key the sealed fields are nil and
// DetailsUnavailable is set; the rest is stored in clear and always shown.
type MemberInKind struct {
	Description        *string `json:"description"`
	Age                *string `json:"age"`
	Condition          *string `json:"condition"`
	ValuationNote      *string `json:"valuation_note"`
	BusinessAssets     bool    `json:"business_assets"`
	HeldUnderYear      bool    `json:"held_under_year"`
	PurchasePriceCents *int64  `json:"purchase_price_cents"`
	ValuationBasis     string  `json:"valuation_basis"`
	ValuationPresent   bool    `json:"valuation_present"`
	NotService         bool    `json:"not_service"`
	DetailsUnavailable bool    `json:"details_unavailable"`
}

// MemberDonation is a donation as /vos/export shows it to the member; its
// in_kind replaces that of Donation.
type MemberDonation struct {
	Donation
	InKind *MemberInKind `json:"in_kind"`
}

// memberDonation adds the details of a gift in kind to d.
func (s *Store) memberDonation(d Donation) MemberDonation {
	out := MemberDonation{Donation: d}
	f := d.facts
	if f == nil {
		return out
	}
	k := &MemberInKind{BusinessAssets: f.businessAssets, HeldUnderYear: f.heldUnderYear, PurchasePriceCents: f.purchasePrice,
		ValuationBasis: f.basis, ValuationPresent: f.valuationPresent, NotService: true}
	if open, err := s.openInKind(d); err == nil && open != nil {
		k.Description, k.Age, k.Condition, k.ValuationNote = &open.Description, &open.Age, &open.Condition, open.ValuationNote
	} else {
		k.DetailsUnavailable = true
	}
	out.InKind = k
	return out
}

// MemberExport is what the module holds about a member (/vos/export with
// subject_kind=member): the donor row, the donations, the receipts and
// the simplified proofs, without the account that entered them. Donor is
// nil and the lists empty for a member the module does not know.
type MemberExport struct {
	Donor        *MemberDonor     `json:"donor"`
	Donations    []MemberDonation `json:"donations"`
	Receipts     []MemberReceipt  `json:"receipts"`
	SimpleProofs []MemberProof    `json:"simple_proofs"`
}

// ExportMember returns the data of the member pseudonym member.
func (s *Store) ExportMember(ctx context.Context, member string) (MemberExport, error) {
	out := MemberExport{Donations: []MemberDonation{}, Receipts: []MemberReceipt{}, SimpleProofs: []MemberProof{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var d MemberDonor
		err := tx.QueryRowContext(ctx, `SELECT id, member, blocked_at, created_at, retain_until FROM donors WHERE member = ?`, member).
			Scan(&d.ID, &d.Member, &d.BlockedAt, &d.CreatedAt, &d.RetainUntil)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("store: export member: %w", err)
		}
		out.Donor = &d
		rows, err := tx.QueryContext(ctx, `SELECT `+donationColumns+` FROM donations WHERE donor_id = ? ORDER BY received_on, created_at, cancels_id IS NOT NULL, id`, d.ID)
		if err != nil {
			return fmt.Errorf("store: export member: %w", err)
		}
		for rows.Next() {
			dn, err := scanDonation(rows)
			if err != nil {
				rows.Close()
				return fmt.Errorf("store: export member: %w", err)
			}
			out.Donations = append(out.Donations, s.memberDonation(dn))
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: export member: %w", err)
		}
		rows, err = tx.QueryContext(ctx, `SELECT r.id, r.number, r.kind, r.issued_on, r.total_cents, r.state, m.state, r.html_sha256, r.html_enc FROM receipts r
			LEFT JOIN receipt_mails m ON m.receipt_id = r.id WHERE r.donor_id = ? ORDER BY r.year, r.seq`, d.ID)
		if err != nil {
			return fmt.Errorf("store: export member: %w", err)
		}
		for rows.Next() {
			var r MemberReceipt
			var sum string
			var sealed []byte
			if err := rows.Scan(&r.ID, &r.Number, &r.Kind, &r.IssuedOn, &r.TotalCents, &r.State, &r.MailState, &sum, &sealed); err != nil {
				return fmt.Errorf("store: export member: %w", err)
			}
			if page, err := s.openCopy(r.ID, sealed, sum); err == nil {
				html := string(page)
				r.HTML = &html
			}
			out.Receipts = append(out.Receipts, r)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: export member: %w", err)
		}
		rows, err = tx.QueryContext(ctx, `SELECT p.id, p.donation_id, p.issued_on, p.html_sha256, p.html_enc FROM simple_proofs p
			JOIN donations d ON d.id = p.donation_id WHERE d.donor_id = ? ORDER BY p.issued_on, p.id`, d.ID)
		if err != nil {
			return fmt.Errorf("store: export member: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var p MemberProof
			var sum string
			var sealed []byte
			if err := rows.Scan(&p.ID, &p.DonationID, &p.IssuedOn, &sum, &sealed); err != nil {
				return fmt.Errorf("store: export member: %w", err)
			}
			if page, err := s.openProof(p.ID, sealed, sum); err == nil {
				html := string(page)
				p.HTML = &html
			}
			out.SimpleProofs = append(out.SimpleProofs, p)
		}
		return rows.Err()
	})
	if err != nil {
		return MemberExport{}, err
	}
	return out, nil
}

// MemberErased is what EraseMember did.
type MemberErased struct {
	// Deleted: the donor had no donations and is gone.
	Deleted bool
	// Blocked: the donor has donations within their period and is blocked
	// (Art. 18 GDPR) until the daily run deletes both (Art. 17(3)(b)).
	Blocked bool
	// Receipts: copies of receipts for the donor stay until their period
	// ends.
	Receipts bool
	// SimpleProofs: copies of simplified proofs likewise.
	SimpleProofs bool
	// InKind: details of gifts in kind stay with their donations.
	InKind bool
}

// EraseMember erases the member pseudonym member: a donor without
// donations is deleted, one with donations blocked (DONOR_CHANGED,
// BLOCKED, the first time) and the rows of receipt_mails of its receipts
// deleted. It is idempotent.
func (s *Store) EraseMember(ctx context.Context, member string) (MemberErased, error) {
	var out MemberErased
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var id string
		var blocked *string
		err := tx.QueryRowContext(ctx, `SELECT id, blocked_at FROM donors WHERE member = ?`, member).Scan(&id, &blocked)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return nil
		case err != nil:
			return fmt.Errorf("store: erase member: %w", err)
		}
		var one int
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM donations WHERE donor_id = ? LIMIT 1`, id).Scan(&one)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if _, err := tx.ExecContext(ctx, `DELETE FROM donors WHERE id = ?`, id); err != nil {
				return fmt.Errorf("store: erase member: %w", err)
			}
			out.Deleted = true
			return s.audit(ctx, tx, "", AuditDonorChanged, id, detailDeleted)
		case err != nil:
			return fmt.Errorf("store: erase member: %w", err)
		}
		out.Blocked = true
		// The mails of the receipts go at once: no mail after an erasure.
		if _, err := tx.ExecContext(ctx, `DELETE FROM receipt_mails WHERE receipt_id IN (SELECT id FROM receipts WHERE donor_id = ?)`, id); err != nil {
			return fmt.Errorf("store: erase member: %w", err)
		}
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM receipts WHERE donor_id = ? LIMIT 1`, id).Scan(&one)
		switch {
		case err == nil:
			out.Receipts = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase member: %w", err)
		}
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM simple_proofs p JOIN donations d ON d.id = p.donation_id WHERE d.donor_id = ? LIMIT 1`, id).Scan(&one)
		switch {
		case err == nil:
			out.SimpleProofs = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase member: %w", err)
		}
		err = tx.QueryRowContext(ctx, `SELECT 1 FROM in_kind_details k JOIN donations d ON d.id = k.donation_id WHERE d.donor_id = ? LIMIT 1`, id).Scan(&one)
		switch {
		case err == nil:
			out.InKind = true
		case !errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("store: erase member: %w", err)
		}
		if blocked != nil {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `UPDATE donors SET blocked_at = ? WHERE id = ?`, formatTime(s.now()), id); err != nil {
			return fmt.Errorf("store: erase member: %w", err)
		}
		return s.audit(ctx, tx, "", AuditDonorChanged, id, detailBlocked)
	})
	if err != nil {
		return MemberErased{}, err
	}
	return out, nil
}
