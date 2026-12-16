package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

var (
	// ErrRestoreUnconfirmed means the data were restored from a backup
	// after the last confirmation: numbers issued since may be missing, so
	// receipts wait for AckRestore.
	ErrRestoreUnconfirmed = errors.New("store: restore unconfirmed")
	// ErrRestoreNotPending means AckRestore found no restore waiting for
	// confirmation: floors without a real restore would leave gaps.
	ErrRestoreNotPending = errors.New("store: no restore pending")
	// ErrBackupUnconfirmed means the setup has not confirmed a backup of
	// the core with core.key (E13).
	ErrBackupUnconfirmed = errors.New("store: backup unconfirmed")
	// ErrSettingsIncomplete means club name, address, tax office, tax
	// number or the answer on fee_clause is missing.
	ErrSettingsIncomplete = errors.New("store: settings incomplete")
	// ErrExemptionIncomplete means the notice a receipt rests on lacks a
	// field the form needs (period_to of a Freistellung or Anlage KSt).
	ErrExemptionIncomplete = errors.New("store: exemption incomplete")
	// ErrNotReceiptable means a donation gets no receipt: cancelled, a
	// cancellation, with something in return or a payment the club
	// expects, a gift in kind from business assets or without documents
	// of its value.
	ErrNotReceiptable = errors.New("store: donation not receiptable")
	// ErrDonationReceipted means a valid receipt names the donation.
	ErrDonationReceipted = errors.New("store: donation receipted")
	// ErrAddressMissing means the recipient of a receipt has no address.
	ErrAddressMissing = errors.New("store: address missing")
	// ErrCopyMismatch means a copy opened but does not match its
	// html_sha256.
	ErrCopyMismatch = errors.New("store: copy does not match its hash")
	// ErrNothingToReceipt means a donor has no receiptable donation in
	// the year that is neither receipted nor proven.
	ErrNothingToReceipt = errors.New("store: nothing to receipt")
	// ErrAlreadyProven means a simplified proof names the donation.
	ErrAlreadyProven = errors.New("store: donation has a simplified proof")
	// ErrReplaceInvalid means replaces_id names no revoked receipt of the
	// same donor.
	ErrReplaceInvalid = errors.New("store: replacement invalid")
	// ErrAlreadyReplaced means another receipt replaces the revoked one.
	ErrAlreadyReplaced = errors.New("store: already replaced")
	// ErrAlreadyRevoked means the receipt is revoked already.
	ErrAlreadyRevoked = errors.New("store: already revoked")
	// ErrRevoked means a revoked receipt is not printed again.
	ErrRevoked = errors.New("store: receipt revoked")
	// ErrPageTooLarge means the page would exceed MaxPageBytes, as a
	// collective receipt over some 400 donations does.
	ErrPageTooLarge = errors.New("store: page too large")
)

// The bounds of a receipt.
const (
	// MaxPageBytes bounds the page of a receipt without footer.
	MaxPageBytes = 64 << 10
	// MaxSeq is the greatest number of a year.
	MaxSeq = 999_999
	// maxRecipientBytes bounds the sealed name and address.
	maxRecipientBytes = 4096 - 28
)

// AddressSource says where the address of a receipt came from.
type AddressSource string

// The sources of an address.
const (
	// AddressManual: entered by hand for this receipt.
	AddressManual AddressSource = "MANUAL"
	// AddressDonor: the sealed address of an external donor.
	AddressDonor AddressSource = "DONOR"
	// AddressCore: read from the core (K-A, S2b).
	AddressCore AddressSource = "CORE"
)

// ReceiptKind is the form of a receipt.
type ReceiptKind string

// The kinds of receipt: SingleInKind names one gift in kind (S3), the
// others only money.
const (
	SingleMoney  ReceiptKind = "SINGLE_MONEY"
	Collective   ReceiptKind = "COLLECTIVE"
	SingleInKind ReceiptKind = "SINGLE_IN_KIND"
)

// The states of a receipt.
const (
	ReceiptIssued  = "ISSUED"
	ReceiptRevoked = "REVOKED"
)

// The states of ChainResult.
const (
	ChainComplete = "complete"
	ChainBroken   = "broken"
)

// Recipient is name and address of the donor as the receipt names them.
type Recipient struct {
	Name    string  `json:"name"`
	Address Address `json:"address"`
}

// ReceiptDraft is everything a receipt says, checked by PrepareReceipt.
type ReceiptDraft struct {
	Kind       ReceiptKind
	Donor      Donor
	Donations  []Donation
	Exemption  Exemption
	Settings   Settings
	TotalCents int64
}

// IssueInput is a receipt to issue. ReplacesID names a revoked receipt
// of the same donor this one replaces. Without DonationIDs the receipt
// takes every receiptable donation of DonorID received in Year, read in
// the transaction of the number; Kind "" is then SingleMoney for one
// donation and Collective for more. Printed says the page goes out with
// the answer (receipt_prints); a run prints later.
type IssueInput struct {
	Kind        ReceiptKind
	DonorID     string
	DonationIDs []string
	Year        int
	Recipient   Recipient
	Source      AddressSource
	ReplacesID  string
	Printed     bool
}

// Numbered is what the page of a receipt is rendered from.
// ReplacesNumber and ReplacesIssuedOn (ISO day) name the revoked receipt
// it replaces. Nonce is random per receipt, so that its html_sha256
// cannot confirm a guess of name and address; a preview has none.
type Numbered struct {
	Draft            ReceiptDraft
	Number           string
	IssuedOn         time.Time
	Recipient        Recipient
	ReplacesNumber   string
	ReplacesIssuedOn string
	Nonce            string
}

// Receipt is a receipt as GET /api/receipts shows it: no content, no
// name, no address.
type Receipt struct {
	ID            string        `json:"id"`
	Number        string        `json:"number"`
	Kind          ReceiptKind   `json:"kind"`
	DonorID       string        `json:"donor_id"`
	TotalCents    int64         `json:"total_cents"`
	IssuedOn      string        `json:"issued_on"`
	State         string        `json:"state"`
	AddressSource AddressSource `json:"address_source"`
	SHA256Prefix  string        `json:"sha256_prefix"`
	// SHA256 is html_sha256 in full, for the footer.
	SHA256      string `json:"-"`
	Year        int    `json:"-"`
	Seq         int    `json:"-"`
	ExemptionID string `json:"-"`
	// ReplacesID is the revoked receipt this one replaces, ReplacedBy the
	// receipt that replaces this one; both nil if there is none.
	ReplacesID  *string `json:"replaces_id"`
	ReplacedBy  *string `json:"replaced_by"`
	RetainUntil string  `json:"-"`
}

// ReceiptFilter narrows Receipts; zero values do not.
type ReceiptFilter struct {
	Year    int
	DonorID string
}

// Gap is a range of numbers no receipt has, explained by number_floors
// (a restore).
type Gap struct {
	From       string `json:"from"`
	To         string `json:"to"`
	RestoredAt string `json:"restored_at"`
}

// ChainResult is VerifyChain of a year. BrokenAt is the number where the
// chain breaks ("" when complete); CopiesChecked is false when the data
// key is not ok and the copies could not be compared with their hashes.
type ChainResult struct {
	State         string `json:"state"`
	BrokenAt      string `json:"broken_at"`
	Gaps          []Gap  `json:"gaps"`
	CopiesChecked bool   `json:"copies_checked"`
}

// ChainStart is prev_sha256 of the first receipt of year.
func ChainStart(year int) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "vereinos spenden receipt chain v1 %04d", year))
	return hex.EncodeToString(sum[:])
}

// ReceiptNumber is the number of seq in year, JJJJ-NNNN.
func ReceiptNumber(year, seq int) string { return fmt.Sprintf("%04d-%04d", year, seq) }

func receiptHTMLAD(id string) []byte      { return []byte("receipts.html:" + id) }
func receiptRecipientAD(id string) []byte { return []byte("receipts.recipient:" + id) }

// ValidAddress checks an address as for an external donor and returns it
// trimmed, or ErrInvalid naming the field.
func ValidAddress(a Address) (Address, error) {
	_, out, field := validateExternal("-", &a)
	if field != "" {
		return Address{}, invalid(field)
	}
	return *out, nil
}

// validRecipient checks r and returns it trimmed.
func validRecipient(r Recipient) (Recipient, error) {
	name, ok := text(r.Name, 1, 200)
	if !ok {
		return Recipient{}, invalid("recipient.name")
	}
	a, err := ValidAddress(r.Address)
	if err != nil {
		return Recipient{}, err
	}
	return Recipient{Name: name, Address: a}, nil
}

// donationReceipted reports whether a valid receipt names the donation id.
func donationReceipted(ctx context.Context, q querier, id string) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM receipt_items WHERE donation_id = ? AND active = 1`, id).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: receipt items: %w", err)
	}
	return true, nil
}

// PrepareReceipt checks everything a receipt of kind for the donations
// needs except the restore and the data key, in this order:
// ErrBackupUnconfirmed, ErrSettingsIncomplete,
// exemption.ErrExemptionExpired, ErrExemptionIncomplete, ErrNotFound,
// ErrDonorBlocked, ErrNotReceiptable, ErrDonationReceipted,
// ErrAlreadyProven. donorID "" is the donor of the donations; they must
// all be of one donor and, for a collective receipt, of one year
// (ErrInvalid). It writes nothing. IssueReceipt runs every check again in
// its transaction: a caller that needs no answer before the number (the
// mass run) calls IssueReceipt alone.
func (s *Store) PrepareReceipt(ctx context.Context, kind ReceiptKind, donorID string, donationIDs []string) (ReceiptDraft, error) {
	return s.prepare(ctx, s.db, selection{kind: kind, donorID: donorID, ids: donationIDs})
}

// PrepareCollective is PrepareReceipt of a collective receipt over every
// receiptable donation of donorID received in year that no valid receipt
// and no simplified proof names: ErrNotFound for an unknown donor,
// ErrDonorBlocked, ErrNothingToReceipt without such a donation.
func (s *Store) PrepareCollective(ctx context.Context, donorID string, year int) (ReceiptDraft, error) {
	return s.prepare(ctx, s.db, selection{kind: Collective, donorID: donorID, year: year})
}

// CheckIssuer runs the checks of the club before any receipt:
// ErrBackupUnconfirmed, ErrSettingsIncomplete,
// exemption.ErrExemptionExpired, ErrExemptionIncomplete.
func (s *Store) CheckIssuer(ctx context.Context) error {
	_, _, err := s.issuer(ctx, s.db)
	return err
}

// selection is what a receipt covers: ids, or without them every open
// donation of donorID in year (kind "" chooses by their number).
type selection struct {
	kind    ReceiptKind
	donorID string
	ids     []string
	year    int
}

// issuer returns the settings and the notice a receipt rests on.
func (s *Store) issuer(ctx context.Context, q querier) (Settings, Exemption, error) {
	st, err := readSettings(ctx, q)
	if err != nil {
		return Settings{}, Exemption{}, err
	}
	if st.BackupConfirmedAt == nil {
		return Settings{}, Exemption{}, ErrBackupUnconfirmed
	}
	if st.ClubName == nil || st.ClubAddress == nil || st.TaxOffice == nil || st.TaxNumber == nil || st.FeeClause == nil {
		return Settings{}, Exemption{}, ErrSettingsIncomplete
	}
	list, err := readExemptions(ctx, q)
	if err != nil {
		return Settings{}, Exemption{}, err
	}
	notices, err := asNotices(list)
	if err != nil {
		return Settings{}, Exemption{}, err
	}
	today := s.Today()
	if err := exemption.Allow(notices, today); err != nil {
		return Settings{}, Exemption{}, err
	}
	basisID := exemption.Status(notices, today).BasisID
	i := slices.IndexFunc(list, func(e Exemption) bool { return e.ID == basisID })
	if i < 0 {
		return Settings{}, Exemption{}, fmt.Errorf("store: exemption %s missing", basisID)
	}
	basis := list[i]
	if basis.Kind != exemption.Feststellung60a && basis.PeriodTo == nil {
		return Settings{}, Exemption{}, ErrExemptionIncomplete
	}
	return st, basis, nil
}

// openDonation is the condition on a donation d received between the
// two parameters that a receipt or simplified proof may name it: money,
// receiptable, not in a valid receipt, without a proof.
const openDonation = `d.kind = 'MONEY' AND d.cancels_id IS NULL AND d.consideration = 0
	AND (d.member_obligation IS NULL OR d.member_obligation = 0) AND d.received_on BETWEEN ? AND ?
	AND NOT EXISTS (SELECT 1 FROM donations c WHERE c.cancels_id = d.id)
	AND NOT EXISTS (SELECT 1 FROM receipt_items i WHERE i.donation_id = d.id AND i.active = 1)
	AND NOT EXISTS (SELECT 1 FROM simple_proofs p WHERE p.donation_id = d.id)`

// openDonations returns the IDs of the receiptable donations of donor
// received in year that no valid receipt and no simplified proof names,
// by day received.
func openDonations(ctx context.Context, q querier, donor string, year int) ([]string, error) {
	y := fmt.Sprintf("%04d", year)
	rows, err := q.QueryContext(ctx, `SELECT d.id FROM donations d WHERE d.donor_id = ? AND `+openDonation+`
		ORDER BY d.received_on, d.created_at, d.id`, donor, y+"-01-01", y+"-12-31")
	if err != nil {
		return nil, fmt.Errorf("store: open donations: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("store: open donations: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// donationProven reports whether a simplified proof names the donation.
func donationProven(ctx context.Context, q querier, id string) (bool, error) {
	var one int
	err := q.QueryRowContext(ctx, `SELECT 1 FROM simple_proofs WHERE donation_id = ?`, id).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: simple proofs: %w", err)
	}
	return true, nil
}

func (s *Store) prepare(ctx context.Context, q querier, sel selection) (ReceiptDraft, error) {
	kind, donorID, ids := sel.kind, sel.donorID, sel.ids
	byYear := len(ids) == 0 && sel.year != 0
	switch {
	case byYear && (donorID == "" || sel.year < minYear):
		return ReceiptDraft{}, invalid("year")
	case byYear && (kind == "" || kind == Collective):
	case kind == SingleMoney || kind == SingleInKind:
		if len(ids) != 1 {
			return ReceiptDraft{}, invalid("donation_ids")
		}
	case kind == Collective:
		if len(ids) == 0 || len(ids) > MaxDonations {
			return ReceiptDraft{}, invalid("donation_ids")
		}
	default:
		return ReceiptDraft{}, invalid("kind")
	}
	if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
		return ReceiptDraft{}, invalid("donation_ids")
	}
	st, basis, err := s.issuer(ctx, q)
	if err != nil {
		return ReceiptDraft{}, err
	}
	if byYear {
		donor, err := readDonor(ctx, q, donorID)
		if err != nil {
			return ReceiptDraft{}, err
		}
		if donor.blockedAt != nil {
			return ReceiptDraft{}, ErrDonorBlocked
		}
		if ids, err = openDonations(ctx, q, donorID, sel.year); err != nil {
			return ReceiptDraft{}, err
		}
		switch {
		case len(ids) == 0:
			return ReceiptDraft{}, ErrNothingToReceipt
		case len(ids) > MaxDonations:
			return ReceiptDraft{}, invalid("donation_ids")
		case kind == "" && len(ids) == 1:
			kind = SingleMoney
		case kind == "":
			kind = Collective
		}
	}
	donations := make([]Donation, 0, len(ids))
	for _, id := range ids {
		d, err := readDonation(ctx, q, id)
		if err != nil {
			return ReceiptDraft{}, err
		}
		if donorID == "" {
			donorID = d.DonorID
		}
		if d.DonorID != donorID || (d.Kind == KindInKind) != (kind == SingleInKind) {
			return ReceiptDraft{}, invalid("donation_ids")
		}
		donations = append(donations, d)
	}
	donor, err := readDonor(ctx, q, donorID)
	if err != nil {
		return ReceiptDraft{}, err
	}
	if donor.blockedAt != nil {
		return ReceiptDraft{}, ErrDonorBlocked
	}
	var total int64
	for _, d := range donations {
		if !d.Receiptable {
			return ReceiptDraft{}, ErrNotReceiptable
		}
		if kind == Collective && d.ReceivedOn[:4] != donations[0].ReceivedOn[:4] {
			return ReceiptDraft{}, invalid("donation_ids")
		}
		total += d.AmountCents
	}
	for _, d := range donations {
		receipted, err := donationReceipted(ctx, q, d.ID)
		if err != nil {
			return ReceiptDraft{}, err
		}
		if receipted {
			return ReceiptDraft{}, ErrDonationReceipted
		}
		proven, err := donationProven(ctx, q, d.ID)
		if err != nil {
			return ReceiptDraft{}, err
		}
		if proven {
			return ReceiptDraft{}, ErrAlreadyProven
		}
	}
	for i := range donations {
		if donations[i].InKind, err = s.openInKind(donations[i]); err != nil {
			return ReceiptDraft{}, err
		}
	}
	slices.SortStableFunc(donations, func(a, b Donation) int { return strings.Compare(a.ReceivedOn, b.ReceivedOn) })
	return ReceiptDraft{Kind: kind, Donor: s.view(donor), Donations: donations, Exemption: basis, Settings: st, TotalCents: total}, nil
}

// CheckReplacement returns number and day of issue of the receipt id a
// new receipt of donorID would replace: ErrReplaceInvalid unless it is a
// revoked receipt of that donor, ErrAlreadyReplaced when another receipt
// replaces it already.
func (s *Store) CheckReplacement(ctx context.Context, donorID, id string) (number, issuedOn string, err error) {
	return replacement(ctx, s.db, donorID, id)
}

func replacement(ctx context.Context, q querier, donorID, id string) (number, issuedOn string, err error) {
	var donor, state string
	err = q.QueryRowContext(ctx, `SELECT donor_id, state, number, issued_on FROM receipts WHERE id = ?`, id).Scan(&donor, &state, &number, &issuedOn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return "", "", ErrReplaceInvalid
	case err != nil:
		return "", "", fmt.Errorf("store: replaced receipt: %w", err)
	case donor != donorID || state != ReceiptRevoked:
		return "", "", ErrReplaceInvalid
	}
	var one int
	err = q.QueryRowContext(ctx, `SELECT 1 FROM receipts WHERE replaces_id = ?`, id).Scan(&one)
	switch {
	case err == nil:
		return "", "", ErrAlreadyReplaced
	case !errors.Is(err, sql.ErrNoRows):
		return "", "", fmt.Errorf("store: replaced receipt: %w", err)
	}
	return number, issuedOn, nil
}

// nextSeq is the next number of year: max(MAX(seq)+1, MAX(floor)).
func nextSeq(ctx context.Context, q querier, year int) (int, error) {
	var next int
	err := q.QueryRowContext(ctx, `SELECT max(coalesce((SELECT max(seq) FROM receipts WHERE year = ?), 0) + 1,
		coalesce((SELECT max(floor) FROM number_floors WHERE year = ?), 0))`, year, year).Scan(&next)
	if err != nil {
		return 0, fmt.Errorf("store: next number: %w", err)
	}
	return next, nil
}

// prevSHA is html_sha256 of the receipt of year with the greatest seq
// below seq, or ChainStart.
func prevSHA(ctx context.Context, q querier, year, seq int) (string, error) {
	var sum string
	err := q.QueryRowContext(ctx, `SELECT html_sha256 FROM receipts WHERE year = ? AND seq < ? ORDER BY seq DESC LIMIT 1`, year, seq).Scan(&sum)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return ChainStart(year), nil
	case err != nil:
		return "", fmt.Errorf("store: chain: %w", err)
	}
	return sum, nil
}

// newNonce is 128 random bits in hex.
func newNonce() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // crypto/rand.Read never fails
	return hex.EncodeToString(b[:])
}

// IssueReceipt issues a receipt by sub in one transaction: the checks of
// PrepareReceipt, the restore and the data key again, the replacement,
// the number, the page from render, the sealed copy and recipient, the
// chain, the items, the periods of donations and donor, the print when
// in.Printed, the mail of a member while member_mail is on and
// RECEIPT_ISSUED. If render fails, nothing is saved. It
// returns the receipt and the page without footer.
func (s *Store) IssueReceipt(ctx context.Context, in IssueInput, render func(Numbered) ([]byte, error), sub string) (Receipt, []byte, error) {
	rec, err := validRecipient(in.Recipient)
	if err != nil {
		return Receipt{}, nil, err
	}
	switch in.Source {
	case AddressManual, AddressDonor, AddressCore:
	default:
		return Receipt{}, nil, invalid("source")
	}
	recipientJSON, err := json.Marshal(rec)
	if err != nil {
		return Receipt{}, nil, fmt.Errorf("store: recipient: %w", err)
	}
	if len(recipientJSON) > maxRecipientBytes {
		return Receipt{}, nil, invalid("recipient")
	}
	var out Receipt
	var page []byte
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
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
		draft, err := s.prepare(ctx, tx, selection{kind: in.Kind, donorID: in.DonorID, ids: in.DonationIDs, year: in.Year})
		if err != nil {
			return err
		}
		var replaces *string
		var replacesNumber, replacesDay string
		if in.ReplacesID != "" {
			if replacesNumber, replacesDay, err = replacement(ctx, tx, draft.Donor.ID, in.ReplacesID); err != nil {
				return err
			}
			replaces = &in.ReplacesID
		}
		issued := s.Today()
		year := issued.Year()
		seq, err := nextSeq(ctx, tx, year)
		if err != nil {
			return err
		}
		if seq > MaxSeq {
			return fmt.Errorf("store: no number left in %d", year)
		}
		prev, err := prevSHA(ctx, tx, year, seq)
		if err != nil {
			return err
		}
		number := ReceiptNumber(year, seq)
		page, err = render(Numbered{Draft: draft, Number: number, IssuedOn: issued, Recipient: rec, ReplacesNumber: replacesNumber,
			ReplacesIssuedOn: replacesDay, Nonce: newNonce()})
		if err != nil {
			return fmt.Errorf("store: render receipt: %w", err)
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
		htmlEnc, err := s.receiptKey.Seal(page, receiptHTMLAD(id))
		if err != nil {
			return fmt.Errorf("store: seal receipt: %w", err)
		}
		recipientEnc, err := s.receiptKey.Seal(recipientJSON, receiptRecipientAD(id))
		if err != nil {
			return fmt.Errorf("store: seal recipient: %w", err)
		}
		day := issued.Format(time.DateOnly)
		until := retention.ReceiptRetainUntil(issued).Format(time.DateOnly)
		now := formatTime(s.now())
		_, err = tx.ExecContext(ctx, `INSERT INTO receipts (id, year, seq, number, kind, donor_id, total_cents, issued_on, exemption_id,
			html_enc, html_sha256, prev_sha256, recipient_enc, address_source, state, replaces_id, issued_by_sub, created_at, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, year, seq, number, string(draft.Kind), draft.Donor.ID, draft.TotalCents, day, draft.Exemption.ID,
			htmlEnc, sum, prev, recipientEnc, string(in.Source), ReceiptIssued, replaces, nullable(sub), now, until)
		if err != nil {
			return fmt.Errorf("store: insert receipt: %w", err)
		}
		for _, d := range draft.Donations {
			if _, err := tx.ExecContext(ctx, `INSERT INTO receipt_items (receipt_id, donation_id, active) VALUES (?, ?, 1)`, id, d.ID); err != nil {
				return fmt.Errorf("store: receipt item: %w", err)
			}
			if err := keepDonation(ctx, tx, d, issued); err != nil {
				return err
			}
		}
		if err := setDonorRetention(ctx, tx, draft.Donor.ID); err != nil {
			return err
		}
		if in.Printed {
			if _, err := tx.ExecContext(ctx, `INSERT INTO receipt_prints (receipt_id, printed_at) VALUES (?, ?)`, id, now); err != nil {
				return fmt.Errorf("store: receipt print: %w", err)
			}
		}
		if err := s.queueMail(ctx, tx, id, draft.Settings.MemberMail, draft.Donor.Member); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, sub, AuditReceiptIssued, id, string(draft.Kind)); err != nil {
			return err
		}
		out = Receipt{ID: id, Number: number, Kind: draft.Kind, DonorID: draft.Donor.ID, TotalCents: draft.TotalCents, IssuedOn: day,
			State: ReceiptIssued, AddressSource: in.Source, SHA256Prefix: sum[:12], SHA256: sum, Year: year, Seq: seq,
			ExemptionID: draft.Exemption.ID, ReplacesID: replaces, RetainUntil: until}
		return nil
	})
	if busy(err) {
		return Receipt{}, nil, fmt.Errorf("%w: %w", ErrBusy, err)
	}
	if err != nil {
		return Receipt{}, nil, err
	}
	return out, page, nil
}

// keepDonation extends the period of the donation d to that of a receipt
// or simplified proof issued on issued.
func keepDonation(ctx context.Context, tx *sql.Tx, d Donation, issued time.Time) error {
	received, err := time.Parse(time.DateOnly, d.ReceivedOn)
	if err != nil {
		return fmt.Errorf("store: donation %s: %w", d.ID, err)
	}
	keep := retention.ReceiptedDonationRetainUntil(received, issued).Format(time.DateOnly)
	if _, err := tx.ExecContext(ctx, `UPDATE donations SET retain_until = ? WHERE id = ? AND retain_until < ?`, keep, d.ID, keep); err != nil {
		return fmt.Errorf("store: donation retention: %w", err)
	}
	return nil
}

const receiptColumns = `id, year, seq, number, kind, donor_id, total_cents, issued_on, exemption_id, html_sha256, address_source, state,
	replaces_id, retain_until, (SELECT n.id FROM receipts n WHERE n.replaces_id = receipts.id ORDER BY n.year, n.seq LIMIT 1)`

func scanReceipt(sc interface{ Scan(...any) error }, extra ...any) (Receipt, error) {
	var r Receipt
	err := sc.Scan(append([]any{&r.ID, &r.Year, &r.Seq, &r.Number, &r.Kind, &r.DonorID, &r.TotalCents, &r.IssuedOn, &r.ExemptionID,
		&r.SHA256, &r.AddressSource, &r.State, &r.ReplacesID, &r.RetainUntil, &r.ReplacedBy}, extra...)...)
	if len(r.SHA256) >= 12 {
		r.SHA256Prefix = r.SHA256[:12]
	}
	return r, err
}

// Receipts returns the receipts by year and number.
func (s *Store) Receipts(ctx context.Context, f ReceiptFilter) ([]Receipt, error) {
	q := `SELECT ` + receiptColumns + ` FROM receipts WHERE 1 = 1`
	var args []any
	if f.Year != 0 {
		q += ` AND year = ?`
		args = append(args, f.Year)
	}
	if f.DonorID != "" {
		q += ` AND donor_id = ?`
		args = append(args, f.DonorID)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY year, seq`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: receipts: %w", err)
	}
	defer rows.Close()
	out := []Receipt{}
	for rows.Next() {
		r, err := scanReceipt(rows)
		if err != nil {
			return nil, fmt.Errorf("store: receipts: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: receipts: %w", err)
	}
	return out, nil
}

// openCopy opens the sealed page of the receipt id and checks it against
// sum: ErrKeyUnavailable or ErrKeyChanged without a usable key,
// ErrKeyChanged when it does not open, ErrCopyMismatch when it opens but
// differs.
func (s *Store) openCopy(id string, sealed []byte, sum string) ([]byte, error) {
	if err := s.CheckKey(); err != nil {
		return nil, err
	}
	page, err := s.receiptKey.Open(sealed, receiptHTMLAD(id))
	if err != nil {
		return nil, ErrKeyChanged
	}
	digest := sha256.Sum256(page)
	if hex.EncodeToString(digest[:]) != sum {
		return nil, ErrCopyMismatch
	}
	return page, nil
}

// OpenReceipt returns a receipt with its page without footer and its
// recipient: ErrNotFound, an error of the key or ErrCopyMismatch.
func (s *Store) OpenReceipt(ctx context.Context, id string) (Receipt, []byte, Recipient, error) {
	var htmlEnc, recipientEnc []byte
	r, err := scanReceipt(s.db.QueryRowContext(ctx, `SELECT `+receiptColumns+`, html_enc, recipient_enc FROM receipts WHERE id = ?`, id),
		&htmlEnc, &recipientEnc)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return Receipt{}, nil, Recipient{}, ErrNotFound
	case err != nil:
		return Receipt{}, nil, Recipient{}, fmt.Errorf("store: receipt: %w", err)
	}
	page, err := s.openCopy(id, htmlEnc, r.SHA256)
	if err != nil {
		return Receipt{}, nil, Recipient{}, err
	}
	plain, err := s.receiptKey.Open(recipientEnc, receiptRecipientAD(id))
	if err != nil {
		return Receipt{}, nil, Recipient{}, ErrKeyChanged
	}
	var rec Recipient
	if err := json.Unmarshal(plain, &rec); err != nil {
		return Receipt{}, nil, Recipient{}, fmt.Errorf("store: recipient: %w", err)
	}
	return r, page, rec, nil
}

// floorRange is the range [lo, hi) of numbers a row of number_floors
// skipped.
type floorRange struct {
	lo, hi            int
	restoredAt, setAt string
}

// readFloors returns the rows of number_floors of year.
func readFloors(ctx context.Context, q querier, year int) ([]floorRange, error) {
	rows, err := q.QueryContext(ctx, `SELECT prev_next, floor, restored_at, set_at FROM number_floors WHERE year = ? ORDER BY floor`, year)
	if err != nil {
		return nil, fmt.Errorf("store: number floors: %w", err)
	}
	defer rows.Close()
	var out []floorRange
	for rows.Next() {
		var r floorRange
		if err := rows.Scan(&r.lo, &r.hi, &r.restoredAt, &r.setAt); err != nil {
			return nil, fmt.Errorf("store: number floors: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// uncovered returns the first number of [from, to) no range covers, or
// -1.
func uncovered(from, to int, ranges []floorRange) (int, string) {
	n, at := from, ""
	for n < to {
		next := n
		for _, r := range ranges {
			if r.lo <= n && n < r.hi && r.hi > next {
				next = r.hi
				if at == "" {
					at = r.restoredAt
				}
			}
		}
		if next == n {
			return n, ""
		}
		n = next
	}
	return -1, at
}

// VerifyChain checks the receipts of year: every prev_sha256 is the
// html_sha256 of the receipt before (the first: ChainStart), every gap in
// the numbers is explained by number_floors, every RECEIPT_ISSUED of the
// year in the audit log still has its receipt, and, when the data key is
// ok, every copy matches its html_sha256. The first break wins.
func (s *Store) VerifyChain(ctx context.Context, year int) (ChainResult, error) {
	out := ChainResult{State: ChainComplete, Gaps: []Gap{}, CopiesChecked: s.keyState == KeyOK}
	ranges, err := readFloors(ctx, s.db, year)
	if err != nil {
		return ChainResult{}, err
	}
	broken := func(number string) {
		if out.State == ChainComplete {
			out.State, out.BrokenAt = ChainBroken, number
		}
	}
	expect, prev := 1, ChainStart(year)
	err = func() error {
		rows, err := s.db.QueryContext(ctx, `SELECT id, seq, number, html_sha256, prev_sha256, html_enc FROM receipts WHERE year = ? ORDER BY seq`, year)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var id, number, sum, prevSum string
			var seq int
			var sealed []byte
			if err := rows.Scan(&id, &seq, &number, &sum, &prevSum, &sealed); err != nil {
				return err
			}
			if seq > expect {
				if n, at := uncovered(expect, seq, ranges); n >= 0 {
					broken(ReceiptNumber(year, n))
				} else {
					out.Gaps = append(out.Gaps, Gap{From: ReceiptNumber(year, expect), To: ReceiptNumber(year, seq-1), RestoredAt: at})
				}
			}
			if prevSum != prev {
				broken(number)
			}
			if out.CopiesChecked {
				if _, err := s.openCopy(id, sealed, sum); err != nil {
					broken(number)
				}
			}
			prev, expect = sum, seq+1
		}
		return rows.Err()
	}()
	if err != nil {
		return ChainResult{}, fmt.Errorf("store: verify chain: %w", err)
	}
	missing, err := s.missingIssued(ctx, year)
	if err != nil {
		return ChainResult{}, err
	}
	if missing {
		broken(ReceiptNumber(year, expect))
	}
	return out, nil
}

// missingIssued reports whether the audit log has a RECEIPT_ISSUED of
// year (by the day in Europe/Berlin) whose receipt is gone: so a deleted
// last receipt shows too, as long as its audit row is kept.
func (s *Store) missingIssued(ctx context.Context, year int) (bool, error) {
	// audit.at is UTC of fixed width: the bounds of the year in Berlin
	// compare as text.
	from, to := formatTime(berlinYearStart(year)), formatTime(berlinYearStart(year+1))
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM audit a WHERE action = ? AND at >= ? AND at < ?
		AND NOT EXISTS (SELECT 1 FROM receipts r WHERE r.id = a.object_id) LIMIT 1`, AuditReceiptIssued, from, to).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: verify chain: %w", err)
	}
	return true, nil
}

// berlinYearStart is midnight of January 1st of year in Europe/Berlin.
func berlinYearStart(year int) time.Time {
	loc, err := time.LoadLocation(exemption.Zone)
	if err != nil {
		panic("store: " + err.Error()) // time/tzdata is linked in by package exemption
	}
	return time.Date(year, time.January, 1, 0, 0, 0, 0, loc)
}

// PurgeReceipts deletes the receipts past retain_until with their items
// and prints and the rows of number_floors past theirs, by the earlier of the day of
// the store and that of the database (as PurgeDonations). The daily run
// calls it before PurgeDonations.
func (s *Store) PurgeReceipts(ctx context.Context) (receipts, floors int, err error) {
	cut := s.Today().Format(time.DateOnly)
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM receipt_items WHERE receipt_id IN
			(SELECT id FROM receipts WHERE retain_until < min(?, date('now')))`, cut); err != nil {
			return fmt.Errorf("store: purge receipt items: %w", err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM receipt_prints WHERE receipt_id IN
			(SELECT id FROM receipts WHERE retain_until < min(?, date('now')))`, cut); err != nil {
			return fmt.Errorf("store: purge receipt prints: %w", err)
		}
		var err error
		if receipts, err = rowsAffected(tx.ExecContext(ctx, `DELETE FROM receipts WHERE retain_until < min(?, date('now'))`, cut)); err != nil {
			return fmt.Errorf("store: purge receipts: %w", err)
		}
		if floors, err = rowsAffected(tx.ExecContext(ctx, `DELETE FROM number_floors WHERE retain_until < min(?, date('now'))`, cut)); err != nil {
			return fmt.Errorf("store: purge number floors: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return receipts, floors, nil
}

// AddressShown writes ADDRESS_SHOWN for the donor id by sub: the preview
// of a receipt showed its full address.
func (s *Store) AddressShown(ctx context.Context, id, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		return s.audit(ctx, tx, sub, AuditAddressShown, id, "")
	})
}

// DonorRecipient is name and full address of an external donor for a
// receipt: ErrNotFound, ErrIsMember, ErrAddressMissing, or an error of
// the key. It writes nothing: the caller logs a preview (AddressShown),
// IssueReceipt its receipt.
func (s *Store) DonorRecipient(ctx context.Context, id string) (Recipient, error) {
	r, err := readDonor(ctx, s.db, id)
	switch {
	case err != nil:
		return Recipient{}, err
	case r.member != nil:
		return Recipient{}, ErrIsMember
	case r.sealed == nil:
		return Recipient{}, ErrAddressMissing
	}
	a, err := s.openAddress(id, r.sealed)
	if err != nil {
		return Recipient{}, err
	}
	return Recipient{Name: *r.name, Address: *a}, nil
}
