package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

// SimpleProofLimitCents is the greatest amount of one donation the
// simplified proof covers (§ 50 Abs. 4 Satz 1 Nr. 2 EStDV: 300 €; Prüfpunkt
// R9-e).
const SimpleProofLimitCents = 30000

var (
	// ErrMethodNotAllowed means a simplified proof needs a transfer, a
	// direct debit or cash paid in at a bank: the bank statement is the
	// other half of it.
	ErrMethodNotAllowed = errors.New("store: payment method not allowed")
	// ErrNotMoney means a simplified proof is only for money (§ 50 Abs. 4
	// S. 1 Nr. 2 EStDV: paid through a bank).
	ErrNotMoney = errors.New("store: not a money donation")
	// ErrOverLimit means the donation is above SimpleProofLimitCents.
	ErrOverLimit = errors.New("store: over the limit of the simplified proof")
)

// SimpleProof is a simplified proof as GET /api/simple-proofs lists it:
// no content, no name.
type SimpleProof struct {
	ID           string `json:"id"`
	DonationID   string `json:"donation_id"`
	DonorID      string `json:"donor_id"`
	IssuedOn     string `json:"issued_on"`
	SHA256Prefix string `json:"sha256_prefix"`
	// SHA256 is html_sha256 in full, for the footer.
	SHA256 string `json:"-"`
}

// ProofPage is what the page of a simplified proof is rendered from: the
// draft of its one donation and the name of the donor. Nonce is as in
// Numbered.
type ProofPage struct {
	Draft    ReceiptDraft
	Name     string
	IssuedOn time.Time
	Nonce    string
}

func proofHTMLAD(id string) []byte { return []byte("simple_proofs.html:" + id) }

// CheckProof is the rule of the simplified proof for one donation, in this
// order: ErrNotMoney for anything but money, ErrMethodNotAllowed unless
// paid by TRANSFER, DEBIT or BANK_DEPOSIT (cash paid in at a bank; Prüfpunkt R9-e),
// ErrOverLimit above SimpleProofLimitCents, ErrNotReceiptable unless
// receiptable.
func CheckProof(d Donation) error {
	switch {
	case d.Kind != KindMoney:
		return ErrNotMoney
	case d.Method != "TRANSFER" && d.Method != "DEBIT" && d.Method != "BANK_DEPOSIT":
		return ErrMethodNotAllowed
	case d.AmountCents > SimpleProofLimitCents:
		return ErrOverLimit
	case !d.Receiptable:
		return ErrNotReceiptable
	}
	return nil
}

// PrepareProof checks everything a simplified proof of the donation needs
// except the restore and the data key: the checks of the club as for a
// receipt, ErrNotFound, ErrDonorBlocked, CheckProof, ErrDonationReceipted
// and ErrAlreadyProven. It writes nothing.
func (s *Store) PrepareProof(ctx context.Context, donationID string) (ReceiptDraft, error) {
	return s.prepareProof(ctx, s.db, donationID)
}

func (s *Store) prepareProof(ctx context.Context, q querier, donationID string) (ReceiptDraft, error) {
	st, basis, err := s.issuer(ctx, q)
	if err != nil {
		return ReceiptDraft{}, err
	}
	d, err := readDonation(ctx, q, donationID)
	if err != nil {
		return ReceiptDraft{}, err
	}
	donor, err := readDonor(ctx, q, d.DonorID)
	if err != nil {
		return ReceiptDraft{}, err
	}
	if donor.blockedAt != nil {
		return ReceiptDraft{}, ErrDonorBlocked
	}
	if err := CheckProof(d); err != nil {
		return ReceiptDraft{}, err
	}
	if receipted, err := donationReceipted(ctx, q, d.ID); err != nil {
		return ReceiptDraft{}, err
	} else if receipted {
		return ReceiptDraft{}, ErrDonationReceipted
	}
	if proven, err := donationProven(ctx, q, d.ID); err != nil {
		return ReceiptDraft{}, err
	} else if proven {
		return ReceiptDraft{}, ErrAlreadyProven
	}
	return ReceiptDraft{Donor: s.view(donor), Donations: []Donation{d}, Exemption: basis, Settings: st, TotalCents: d.AmountCents}, nil
}

// IssueProof issues the simplified proof of the donation by sub for the
// donor named name, in one transaction: the restore, the data key and the
// checks of PrepareProof again, the page from render, the sealed copy,
// the periods of donation and donor and SIMPLE_PROOF_ISSUED. It returns
// the proof and the page without footer.
func (s *Store) IssueProof(ctx context.Context, donationID, name string, render func(ProofPage) ([]byte, error), sub string) (SimpleProof, []byte, error) {
	who, ok := text(name, 1, 200)
	if !ok {
		return SimpleProof{}, nil, invalid("name")
	}
	var out SimpleProof
	var page []byte
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		locked, err := s.restoreLocked(ctx, tx)
		if err != nil {
			return err
		}
		if locked {
			return ErrRestoreUnconfirmed
		}
		if err := s.CheckKey(); err != nil {
			return err
		}
		draft, err := s.prepareProof(ctx, tx, donationID)
		if err != nil {
			return err
		}
		issued := s.Today()
		page, err = render(ProofPage{Draft: draft, Name: who, IssuedOn: issued, Nonce: newNonce()})
		if err != nil {
			return fmt.Errorf("store: render proof: %w", err)
		}
		if len(page) == 0 {
			return errors.New("store: empty page")
		}
		if len(page) > MaxPageBytes {
			return ErrPageTooLarge
		}
		digest := sha256.Sum256(page)
		sum := hex.EncodeToString(digest[:])
		id := s.newID()
		sealed, err := s.receiptKey.Seal(page, proofHTMLAD(id))
		if err != nil {
			return fmt.Errorf("store: seal proof: %w", err)
		}
		day := issued.Format(time.DateOnly)
		_, err = tx.ExecContext(ctx, `INSERT INTO simple_proofs (id, donation_id, issued_on, html_enc, html_sha256, issued_by_sub, created_at, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, donationID, day, sealed, sum, nullable(sub), formatTime(s.now()),
			retention.ReceiptRetainUntil(issued).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: insert proof: %w", err)
		}
		if err := keepDonation(ctx, tx, draft.Donations[0], issued); err != nil {
			return err
		}
		if err := setDonorRetention(ctx, tx, draft.Donor.ID); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, sub, AuditProofIssued, id, ""); err != nil {
			return err
		}
		out = SimpleProof{ID: id, DonationID: donationID, DonorID: draft.Donor.ID, IssuedOn: day, SHA256Prefix: sum[:12], SHA256: sum}
		return nil
	})
	if busy(err) {
		return SimpleProof{}, nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if err != nil {
		return SimpleProof{}, nil, err
	}
	return out, page, nil
}

const proofColumns = `p.id, p.donation_id, d.donor_id, p.issued_on, p.html_sha256`

func scanProof(sc interface{ Scan(...any) error }, extra ...any) (SimpleProof, error) {
	var p SimpleProof
	err := sc.Scan(append([]any{&p.ID, &p.DonationID, &p.DonorID, &p.IssuedOn, &p.SHA256}, extra...)...)
	if len(p.SHA256) >= 12 {
		p.SHA256Prefix = p.SHA256[:12]
	}
	return p, err
}

// ReprintProof gives out the simplified proof id again by sub and writes
// SIMPLE_PROOF_REPRINTED: an error of the key, ErrNotFound or
// ErrCopyMismatch writes nothing.
func (s *Store) ReprintProof(ctx context.Context, id, sub string) (SimpleProof, []byte, error) {
	if err := s.CheckKey(); err != nil {
		return SimpleProof{}, nil, err
	}
	var out SimpleProof
	var page []byte
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var sealed []byte
		p, err := scanProof(tx.QueryRowContext(ctx, `SELECT `+proofColumns+`, p.html_enc FROM simple_proofs p
			JOIN donations d ON d.id = p.donation_id WHERE p.id = ?`, id), &sealed)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: proof: %w", err)
		}
		if page, err = s.openProof(id, sealed, p.SHA256); err != nil {
			return err
		}
		out = p
		return s.audit(ctx, tx, sub, AuditProofReprinted, id, "")
	})
	if err != nil {
		return SimpleProof{}, nil, err
	}
	return out, page, nil
}

// openProof opens the sealed page of the proof id and checks it against
// sum, as openCopy.
func (s *Store) openProof(id string, sealed []byte, sum string) ([]byte, error) {
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	page, err := s.receiptKey.Open(sealed, proofHTMLAD(id))
	if err != nil {
		return nil, ErrKeyChanged
	}
	digest := sha256.Sum256(page)
	if hex.EncodeToString(digest[:]) != sum {
		return nil, ErrCopyMismatch
	}
	return page, nil
}

// SimpleProofs returns the simplified proofs issued in year (0: all) by
// day of issue.
func (s *Store) SimpleProofs(ctx context.Context, year int) ([]SimpleProof, error) {
	q := `SELECT ` + proofColumns + ` FROM simple_proofs p JOIN donations d ON d.id = p.donation_id`
	var args []any
	if year != 0 {
		y := fmt.Sprintf("%04d", year)
		q += ` WHERE p.issued_on BETWEEN ? AND ?`
		args = append(args, y+"-01-01", y+"-12-31")
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY p.issued_on, p.created_at, p.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: proofs: %w", err)
	}
	defer rows.Close()
	out := []SimpleProof{}
	for rows.Next() {
		p, err := scanProof(rows)
		if err != nil {
			return nil, fmt.Errorf("store: proofs: %w", err)
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// PurgeSimpleProofs deletes the simplified proofs past retain_until, by
// the earlier of the day of the store and that of the database (as
// PurgeDonations). The daily run calls it before PurgeDonations.
func (s *Store) PurgeSimpleProofs(ctx context.Context) (int, error) {
	n, err := rowsAffected(s.db.ExecContext(ctx, `DELETE FROM simple_proofs WHERE retain_until < min(?, date('now'))`,
		s.Today().Format(time.DateOnly)))
	if err != nil {
		return 0, fmt.Errorf("store: purge proofs: %w", err)
	}
	return n, nil
}
