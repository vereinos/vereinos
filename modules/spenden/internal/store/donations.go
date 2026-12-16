package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

var (
	// ErrQuestionUnanswered means a question of Prüfpunkt R11 has no
	// answer.
	ErrQuestionUnanswered = errors.New("store: question unanswered")
	// ErrAlreadyCancelled means the donation has a cancellation already.
	ErrAlreadyCancelled = errors.New("store: already cancelled")
	// ErrIsCancellation means the donation is itself a cancellation.
	ErrIsCancellation = errors.New("store: is a cancellation")
)

// The values of donations.
const (
	KindMoney  = "MONEY"
	KindInKind = "IN_KIND"

	SourceManual = "MANUAL"
	SourceImport = "IMPORT"

	// NoticeSponsoring: the giver gets something in return (R11-b).
	NoticeSponsoring = "sponsoring"
	// NoticeMemberObligation: the payment is one the club expects of the
	// member (R11-d).
	NoticeMemberObligation = "member_obligation"
	// NoticeInKindBusinessAssets: the gift in kind comes from business
	// assets; its value is that of the withdrawal, not supported yet (E7).
	NoticeInKindBusinessAssets = "in_kind_business_assets"
	// NoticeInKindValuationMissing: no documents of the valuation are at
	// hand (R7-e).
	NoticeInKindValuationMissing = "in_kind_valuation_missing"

	// MaxAmountCents bounds the amount of a donation.
	MaxAmountCents = 999_999_999
	// MaxDonations bounds the rows of one AddDonations call.
	MaxDonations = 5000
)

var (
	// BANK_DEPOSIT is cash the donor paid in at a bank to the club's
	// account (S2b): it comes with a bank statement like a transfer.
	methods       = []string{"TRANSFER", "DEBIT", "CASH", "OTHER", "BANK_DEPOSIT"}
	cancelReasons = []string{"ENTRY_ERROR", "RETURNED", "OTHER"}
)

// NewDonation is a money donation to enter. Consideration and
// MemberObligation are the answers of Prüfpunkt R11, nil unanswered;
// MemberObligation is asked of members only.
type NewDonation struct {
	Donor            DonorInput
	ReceivedOn       time.Time
	AmountCents      int64
	Method           string
	Earmark          *string
	Consideration    *bool
	MemberObligation *bool
	// Source is SourceManual or SourceImport; ImportID goes with the
	// latter, and only there.
	Source   string
	ImportID *string
}

// RowError is an error of row Index of AddDonations; Err is ErrInvalid,
// ErrQuestionUnanswered, ErrNotFound, ErrDonorBlocked or
// ErrAddressConflict, Field names the field.
type RowError struct {
	Index int
	Field string
	Err   error
}

func (e *RowError) Error() string {
	return fmt.Sprintf("%s: row %d: %s", e.Err, e.Index, e.Field)
}

func (e *RowError) Unwrap() error { return e.Err }

// Donation is a donation as the API shows it. Receiptable and Notice are
// computed: a receipt goes for money or a gift in kind that is not
// cancelled, without anything in return and not a payment the club
// expects of a member; a gift in kind besides from private assets and
// with documents of its value. InKind is the details of a gift in kind,
// opened; nil for money, a cancellation or without the data key.
type Donation struct {
	ID               string  `json:"id"`
	DonorID          string  `json:"donor_id"`
	Kind             string  `json:"kind"`
	ReceivedOn       string  `json:"received_on"`
	AmountCents      int64   `json:"amount_cents"`
	Method           string  `json:"method"`
	Earmark          *string `json:"earmark"`
	Consideration    bool    `json:"consideration"`
	MemberObligation *bool   `json:"member_obligation"`
	CancelsID        *string `json:"cancels_id"`
	CancelReason     *string `json:"cancel_reason"`
	Cancelled        bool    `json:"cancelled"`
	Receiptable      bool    `json:"receiptable"`
	Notice           *string `json:"notice"`
	Source           string  `json:"source"`
	ImportID         *string `json:"import_id"`
	CreatedAt        string  `json:"created_at"`
	RetainUntil      string  `json:"retain_until"`
	// Covered names the valid receipt or the simplified proof the
	// donation is in; nil if there is neither.
	Covered *Coverage `json:"covered"`
	InKind  *InKind   `json:"in_kind"`
	// facts are the answers of a gift in kind as stored, nil for any
	// other row.
	facts *inKindFacts
}

// Coverage kinds.
const (
	CoveredReceipt = "receipt"
	CoveredProof   = "proof"
)

// Coverage is what covers a donation: a valid receipt (Number set) or a
// simplified proof.
type Coverage struct {
	Kind   string `json:"kind"`
	ID     string `json:"id"`
	Number string `json:"number,omitempty"`
}

// finish sets Receiptable and Notice.
func (d *Donation) finish() {
	inKindOK := d.Kind == KindInKind && d.facts != nil && !d.facts.businessAssets && d.facts.valuationPresent
	d.Receiptable = (d.Kind == KindMoney || inKindOK) && d.CancelsID == nil && !d.Cancelled && !d.Consideration &&
		(d.MemberObligation == nil || !*d.MemberObligation)
	var n string
	switch {
	case d.Consideration:
		n = NoticeSponsoring
	case d.MemberObligation != nil && *d.MemberObligation:
		n = NoticeMemberObligation
	case d.facts != nil && d.facts.businessAssets:
		n = NoticeInKindBusinessAssets
	case d.facts != nil && !d.facts.valuationPresent:
		n = NoticeInKindValuationMissing
	default:
		d.Notice = nil
		return
	}
	d.Notice = &n
}

const donationColumns = `id, donor_id, kind, received_on, amount_cents, method, earmark, consideration, member_obligation,
	cancels_id, cancel_reason, EXISTS (SELECT 1 FROM donations c WHERE c.cancels_id = donations.id), source, import_id, created_at, retain_until,
	(SELECT r.id FROM receipt_items i JOIN receipts r ON r.id = i.receipt_id
		WHERE i.donation_id = donations.id AND i.active = 1 AND r.state = 'ISSUED'),
	(SELECT r.number FROM receipt_items i JOIN receipts r ON r.id = i.receipt_id
		WHERE i.donation_id = donations.id AND i.active = 1 AND r.state = 'ISSUED'),
	(SELECT p.id FROM simple_proofs p WHERE p.donation_id = donations.id), ` + inKindColumns

func scanDonation(sc interface{ Scan(...any) error }) (Donation, error) {
	var d Donation
	var receiptID, receiptNumber, proofID *string
	var k inKindScan
	err := sc.Scan(&d.ID, &d.DonorID, &d.Kind, &d.ReceivedOn, &d.AmountCents, &d.Method, &d.Earmark, &d.Consideration, &d.MemberObligation,
		&d.CancelsID, &d.CancelReason, &d.Cancelled, &d.Source, &d.ImportID, &d.CreatedAt, &d.RetainUntil,
		&receiptID, &receiptNumber, &proofID, &k.sealed, &k.businessAssets, &k.heldUnderYear, &k.purchasePrice, &k.basis, &k.valuationPresent)
	d.facts = k.facts()
	switch {
	case receiptID != nil && receiptNumber != nil:
		d.Covered = &Coverage{Kind: CoveredReceipt, ID: *receiptID, Number: *receiptNumber}
	case proofID != nil:
		d.Covered = &Coverage{Kind: CoveredProof, ID: *proofID}
	}
	d.finish()
	return d, err
}

func readDonation(ctx context.Context, q querier, id string) (Donation, error) {
	d, err := scanDonation(q.QueryRowContext(ctx, `SELECT `+donationColumns+` FROM donations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Donation{}, ErrNotFound
	}
	if err != nil {
		return Donation{}, fmt.Errorf("store: donation: %w", err)
	}
	return d, nil
}

// DonationFilter narrows Donations; zero values do not.
type DonationFilter struct {
	Year    int
	DonorID string
}

// Donations returns the donations and cancellations by day received and
// entry.
func (s *Store) Donations(ctx context.Context, f DonationFilter) ([]Donation, error) {
	q := `SELECT ` + donationColumns + ` FROM donations WHERE 1 = 1`
	var args []any
	if f.Year != 0 {
		q += ` AND received_on BETWEEN ? AND ?`
		y := fmt.Sprintf("%04d", f.Year)
		args = append(args, y+"-01-01", y+"-12-31")
	}
	if f.DonorID != "" {
		q += ` AND donor_id = ?`
		args = append(args, f.DonorID)
	}
	rows, err := s.db.QueryContext(ctx, q+` ORDER BY received_on, created_at, cancels_id IS NOT NULL, id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: donations: %w", err)
	}
	defer rows.Close()
	out := []Donation{}
	for rows.Next() {
		d, err := scanDonation(rows)
		if err != nil {
			return nil, fmt.Errorf("store: donations: %w", err)
		}
		s.revealInKind(&d)
		out = append(out, d)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: donations: %w", err)
	}
	return out, nil
}

// donationRow is a NewDonation checked and trimmed.
type donationRow struct {
	receivedOn time.Time
	earmark    *string
}

// validateDonation checks what needs no database; it returns the field
// that breaks a rule.
func validateDonation(in NewDonation, today time.Time) (donationRow, string) {
	var out donationRow
	n := 0
	if in.Donor.ID != "" {
		n++
	}
	if in.Donor.Member != "" {
		n++
		if !ValidMember(in.Donor.Member) {
			return out, "donor.member"
		}
	}
	if in.Donor.External != nil {
		n++
	}
	if n != 1 {
		return out, "donor"
	}
	if in.ReceivedOn.IsZero() {
		return out, "received_on"
	}
	y, m, d := in.ReceivedOn.Date()
	out.receivedOn = time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
	if out.receivedOn.After(today) || y < today.Year()-retention.DonationYears {
		return out, "received_on"
	}
	if in.AmountCents < 1 || in.AmountCents > MaxAmountCents {
		return out, "amount_cents"
	}
	if !slices.Contains(methods, in.Method) {
		return out, "method"
	}
	var ok bool
	if out.earmark, ok = optText(in.Earmark, 1, 100); !ok {
		return out, "earmark"
	}
	switch in.Source {
	case SourceManual:
		if in.ImportID != nil {
			return out, "import_id"
		}
	case SourceImport:
		if in.ImportID == nil || !uuidPattern.MatchString(*in.ImportID) {
			return out, "import_id"
		}
	default:
		return out, "source"
	}
	return out, ""
}

// AddDonations enters money donations by sub in one transaction: all or
// nothing. It finds or creates the donors, sets the periods of donations
// and donors and writes DONATION_CHANGED (CREATED) per row (and
// DONOR_CHANGED for a donor created) and brings the feed for the cash
// book up to date (updateLedger). A row that breaks a rule fails with
// a *RowError; more than MaxDonations rows or none are ErrInvalid; an
// external donor needs the data key (ErrKeyUnavailable, ErrKeyChanged).
func (s *Store) AddDonations(ctx context.Context, in []NewDonation, sub string) ([]Donation, error) {
	var out []Donation
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.addDonationsTx(ctx, tx, in, sub)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// group is the donor shared by the rows of one ExternalDonor.Group.
type group struct {
	id      string
	address *Address
}

// addDonationsTx is AddDonations inside tx, for a caller that writes more
// in the same transaction (S1c: the row of the import). On an error the
// caller must roll tx back.
func (s *Store) addDonationsTx(ctx context.Context, tx *sql.Tx, in []NewDonation, sub string) ([]Donation, error) {
	if len(in) == 0 || len(in) > MaxDonations {
		return nil, invalid("rows")
	}
	for _, d := range in {
		if d.Donor.External != nil {
			if err := s.CheckKey(); err != nil {
				return nil, err
			}
			break
		}
	}
	today, now := s.Today(), formatTime(s.now())
	groups := map[string]group{}
	var touched []string
	out := make([]Donation, 0, len(in))
	for i, d := range in {
		id, donorID, err := s.insertDonation(ctx, tx, i, d, KindMoney, today, now, groups, sub)
		if err != nil {
			return nil, err
		}
		if !slices.Contains(touched, donorID) {
			touched = append(touched, donorID)
		}
		added, err := readDonation(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, added)
	}
	for _, id := range touched {
		if err := setDonorRetention(ctx, tx, id); err != nil {
			return nil, err
		}
	}
	var keys []ledgerKey
	for _, d := range out {
		if k, ok := donationKey(d); ok {
			keys = append(keys, k)
		}
	}
	if err := s.updateLedger(ctx, tx, keys); err != nil {
		return nil, err
	}
	return out, nil
}

// insertDonation checks and enters row i of kind and writes
// DONATION_CHANGED (CREATED); it returns the IDs of donation and donor.
// The caller sets the period of the donor.
func (s *Store) insertDonation(ctx context.Context, tx *sql.Tx, i int, d NewDonation, kind string, today time.Time, now string,
	groups map[string]group, sub string) (id, donorID string, err error) {
	fail := func(field string, err error) (string, string, error) {
		return "", "", &RowError{Index: i, Field: field, Err: err}
	}
	row, field := validateDonation(d, today)
	if field != "" {
		return fail(field, ErrInvalid)
	}
	donorID, isMember, field, err := s.resolveDonor(ctx, tx, d.Donor, groups, sub)
	if err != nil {
		if field != "" {
			return fail(field, err)
		}
		return "", "", err
	}
	switch {
	case !isMember && d.MemberObligation != nil:
		return fail("member_obligation", ErrInvalid)
	case d.Consideration == nil:
		return fail("consideration", ErrQuestionUnanswered)
	case isMember && d.MemberObligation == nil:
		return fail("member_obligation", ErrQuestionUnanswered)
	}
	id = s.newID()
	until := retention.DonationRetainUntil(row.receivedOn).Format(time.DateOnly)
	_, err = tx.ExecContext(ctx, `INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, earmark, consideration,
		member_obligation, source, import_id, created_by_sub, created_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, donorID, kind, row.receivedOn.Format(time.DateOnly), d.AmountCents, d.Method, row.earmark, *d.Consideration,
		d.MemberObligation, d.Source, d.ImportID, nullable(sub), now, until)
	if err != nil {
		return "", "", fmt.Errorf("store: add donation %d: %w", i, err)
	}
	if err := s.audit(ctx, tx, sub, AuditDonationChanged, id, detailCreated); err != nil {
		return "", "", err
	}
	return id, donorID, nil
}

// resolveDonor finds or creates the donor of in. An error with a field is
// one of the row.
func (s *Store) resolveDonor(ctx context.Context, tx *sql.Tx, in DonorInput, groups map[string]group, sub string) (id string, isMember bool, field string, err error) {
	switch {
	case in.ID != "":
		r, err := readDonor(ctx, tx, in.ID)
		switch {
		case errors.Is(err, ErrNotFound):
			return "", false, "donor.id", ErrNotFound
		case err != nil:
			return "", false, "", err
		case r.blockedAt != nil:
			return "", false, "donor.id", ErrDonorBlocked
		}
		return r.id, r.member != nil, "", nil
	case in.Member != "":
		id, err := memberDonor(ctx, tx, in.Member)
		switch {
		case errors.Is(err, ErrDonorBlocked):
			return "", true, "donor.member", err
		case err != nil:
			return "", true, "", err
		case id == "":
			if id, err = s.insertMemberDonor(ctx, tx, in.Member, sub); err != nil {
				return "", true, "", err
			}
		}
		return id, true, "", nil
	}
	name, a, bad := validateExternal(in.External.Name, in.External.Address)
	if bad != "" {
		return "", false, "donor." + bad, ErrInvalid
	}
	g := in.External.Group
	if prev, ok := groups[g]; ok && g != "" {
		if !sameAddress(prev.address, a) {
			return "", false, "donor.address", ErrAddressConflict
		}
		return prev.id, false, "", nil
	}
	if id, err = s.insertExternalDonor(ctx, tx, name, a, sub); err != nil {
		return "", false, "", err
	}
	if g != "" {
		groups[g] = group{id: id, address: a}
	}
	return id, false, "", nil
}

func sameAddress(a, b *Address) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Street == b.Street && a.Postcode == b.Postcode && a.City == b.City && countryOf(a) == countryOf(b)
}

func countryOf(a *Address) string {
	if a.Country == nil {
		return "DE"
	}
	return *a.Country
}

// CancelDonation enters the cancellation of the donation id by sub for
// reason: a row with the negated amount and the period of the original,
// DONATION_CHANGED (CANCELLED) for the original and the entry of the
// feed for the cash book: the day total, or for RETURNED the refunds of
// today. ErrNotFound,
// ErrIsCancellation, ErrAlreadyCancelled, ErrDonationReceipted while a
// valid receipt names it, ErrAlreadyProven when a simplified proof does:
// there is no way to take a proof back.
func (s *Store) CancelDonation(ctx context.Context, id, reason, sub string) (Donation, error) {
	if !slices.Contains(cancelReasons, reason) {
		return Donation{}, invalid("reason")
	}
	var out Donation
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		orig, err := readDonation(ctx, tx, id)
		switch {
		case err != nil:
			return err
		case orig.CancelsID != nil:
			return ErrIsCancellation
		case orig.Cancelled:
			return ErrAlreadyCancelled
		}
		if receipted, err := donationReceipted(ctx, tx, id); err != nil {
			return err
		} else if receipted {
			return ErrDonationReceipted
		}
		if proven, err := donationProven(ctx, tx, id); err != nil {
			return err
		} else if proven {
			return ErrAlreadyProven
		}
		cid, now := s.newID(), s.now()
		_, err = tx.ExecContext(ctx, `INSERT INTO donations (id, donor_id, kind, received_on, amount_cents, method, earmark, consideration,
			member_obligation, cancels_id, cancel_reason, source, created_by_sub, created_at, retain_until)
			SELECT ?, donor_id, kind, received_on, -amount_cents, method, earmark, consideration, member_obligation, id, ?, ?, ?, ?, retain_until
			FROM donations WHERE id = ?`, cid, reason, SourceManual, nullable(sub), formatTime(now), id)
		if err != nil {
			return fmt.Errorf("store: cancel donation: %w", err)
		}
		// A return leaves the day total as it was: the money came and went
		// back, and the bank statement shows both.
		key, feeds := donationKey(orig)
		if reason == "RETURNED" {
			key, feeds = refundKey(orig, exemption.Today(now))
		}
		if feeds {
			if err := s.updateLedger(ctx, tx, []ledgerKey{key}); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, tx, sub, AuditDonationChanged, id, detailCancelled); err != nil {
			return err
		}
		out, err = readDonation(ctx, tx, cid)
		return err
	})
	if err != nil {
		return Donation{}, err
	}
	return out, nil
}

// PurgeDonations deletes the donations past retain_until, an original
// together with its cancellation and the details of a gift in kind, and
// then the donors without donations past theirs. It counts by the earlier of the day of the store
// (Europe/Berlin) and that of the database (UTC), which the trigger
// donations_retained counts by: in the first hours of a day in Berlin it
// deletes a day later, never too early, and the trigger never stops it.
func (s *Store) PurgeDonations(ctx context.Context) (donations, donors int, err error) {
	cut := s.Today().Format(time.DateOnly)
	const expired = `WITH cut (day) AS (SELECT min(?, date('now'))) SELECT d.id FROM donations d, cut
		LEFT JOIN donations p ON p.id = d.cancels_id OR p.cancels_id = d.id
		WHERE d.retain_until < cut.day AND (p.id IS NULL OR p.retain_until < cut.day)`
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM in_kind_details WHERE donation_id IN (`+expired+`)`, cut); err != nil {
			return fmt.Errorf("store: purge in kind details: %w", err)
		}
		var err error
		donations, err = rowsAffected(tx.ExecContext(ctx, `DELETE FROM donations WHERE id IN (`+expired+`)`, cut))
		if err != nil {
			return fmt.Errorf("store: purge donations: %w", err)
		}
		donors, err = rowsAffected(tx.ExecContext(ctx, `DELETE FROM donors WHERE retain_until < min(?, date('now'))
			AND NOT EXISTS (SELECT 1 FROM donations WHERE donor_id = donors.id)`, cut))
		if err != nil {
			return fmt.Errorf("store: purge donors: %w", err)
		}
		return nil
	})
	if err != nil {
		return 0, 0, err
	}
	return donations, donors, nil
}

// ParseYear reads the query parameter year: four digits.
func ParseYear(s string) (int, bool) {
	if len(s) != 4 {
		return 0, false
	}
	y, err := strconv.Atoi(s)
	return y, err == nil && y >= minYear
}
