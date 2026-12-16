package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/beitraege/internal/sepa"
)

// The states of a collection (docs/konzept-beitraege.md, section 5.4).
const (
	CollectionCreated   = "CREATED"
	CollectionSubmitted = "SUBMITTED"
	CollectionBooked    = "BOOKED"
	CollectionDiscarded = "DISCARDED"
	CollectionRejected  = "REJECTED"
)

// CollectionHorizonYears is how far ahead of today a collection may be
// due. The earliest day is sepa.EarliestCollection with
// Settings.LeadDays, the most mandates of one collection
// sepa.MaxTransactions.
const CollectionHorizonYears = 1

// The reasons why the preview of a collection skips a charge.
const (
	SkipNoPayer        = "no_payer"
	SkipNoMandate      = "no_mandate"
	SkipMandateEnded   = "mandate_ended"
	SkipMandateExpired = "mandate_expired"
	SkipInCollection   = "in_collection"
	SkipCredit         = "credit"
	SkipLimit          = "limit"
)

// FileHashHint is the i18n key of the text beside the start of
// file_sha256: compare it with the upload confirmation of the bank.
const FileHashHint = "collections.compareHash"

// fileHashShown is how many hex digits of file_sha256 the API shows.
const fileHashShown = 12

var (
	// ErrCreditorUnconfirmed means the creditor data changed since the
	// last collection and the request did not confirm that change.
	ErrCreditorUnconfirmed = errors.New("store: creditor change unconfirmed")
	// ErrFileChanged means the file of a collection would differ from
	// the one created (a mandate or the creditor changed since): discard
	// the collection and create a new one.
	ErrFileChanged = errors.New("store: collection file changed")
	// ErrInvalidTransition means a collection cannot go from its state to
	// the one asked.
	ErrInvalidTransition = errors.New("store: invalid transition")
	// ErrNotCreated means the file of a collection is only there while it
	// is CREATED.
	ErrNotCreated = errors.New("store: collection not in state created")
	// ErrChargeInCollection means a charge is in a collection CREATED or
	// SUBMITTED and can be neither cancelled nor corrected.
	ErrChargeInCollection = errors.New("store: charge in collection")
)

// CollectionPreview is what a collection on CollectionDate would take.
type CollectionPreview struct {
	EarliestDate   string `json:"earliest_date"`
	CollectionDate string `json:"collection_date"`
	NbOfTxs        int    `json:"nb_of_txs"`
	CtrlSumCents   int64  `json:"ctrl_sum_cents"`
	// CreditorIBAN is the account of the club masked, nil without
	// creditor data.
	CreditorIBAN *string         `json:"creditor_iban"`
	Items        []PreviewItem   `json:"items"`
	Skipped      []SkippedCharge `json:"skipped"`
	// CreditorChange is set when the creditor data changed since the
	// last collection that was not discarded or rejected; creating then
	// needs creditor_confirmed_at = ChangedAt.
	CreditorChange *CreditorChange `json:"creditor_change"`
	RestoreLocked  bool            `json:"restore_locked"`
	// Recollect are the returned items the collection may take again,
	// by returned_on and reference.
	Recollect []RecollectItem `json:"recollect"`
	// PrenoticeWarnings are the mandates of Items without a fitting
	// pre-notification; they block nothing.
	PrenoticeWarnings []PrenoticeWarning `json:"prenotice_warnings"`
}

// PreviewItem is the transaction of one mandate.
type PreviewItem struct {
	MandateReference string `json:"mandate_reference"`
	IBAN             string `json:"iban"`
	AmountCents      int64  `json:"amount_cents"`
	Charges          int    `json:"charges"`
}

// SkippedCharge is an open charge a collection does not take, and why.
type SkippedCharge struct {
	ChargeID  string `json:"charge_id"`
	Member    string `json:"member"`
	FeeTypeID string `json:"fee_type_id"`
	Period    string `json:"period"`
	OpenCents int64  `json:"open_cents"`
	Reason    string `json:"reason"`
}

// CreditorChange is the creditor data changed since the last collection.
type CreditorChange struct {
	IBANMasked string `json:"iban_masked"`
	ChangedAt  string `json:"changed_at"`
	Changed    bool   `json:"changed"`
}

// Collection is a collection as the API shows it: the account of the
// club and those of the items only by their last four characters.
type Collection struct {
	ID             string `json:"id"`
	CollectionDate string `json:"collection_date"`
	State          string `json:"state"`
	NbOfTxs        int    `json:"nb_of_txs"`
	CtrlSumCents   int64  `json:"ctrl_sum_cents"`
	CreditorIBAN   string `json:"creditor_iban"`
	// FileHash is the start of the SHA-256 of the file, to compare with
	// the upload confirmation of the bank (FileHashHint).
	FileHash     string `json:"file_sha256_prefix"`
	FileHashHint string `json:"file_sha256_hint"`
	CreatedAt    string `json:"created_at"`
	StateAt      string `json:"state_at"`
	// BookedCents is the sum of the DEBIT payments of the collection; only
	// a single collection has it.
	BookedCents *int64           `json:"booked_cents,omitempty"`
	Items       []CollectionItem `json:"items,omitempty"`
}

// CollectionItem is the transaction of one mandate in a collection.
type CollectionItem struct {
	ID               string `json:"id"`
	MandateReference string `json:"mandate_reference"`
	IBAN             string `json:"iban"`
	AmountCents      int64  `json:"amount_cents"`
	// Members are the members of the charges the item collected, sorted:
	// who may owe the bank fee of a return, whoever pays through the
	// mandate today.
	Members []string `json:"members"`
	// Returned is set once the item was returned.
	Returned *ItemReturn `json:"returned,omitempty"`
}

// keyBalance is a key (member, fee type, period) with what it was
// charged and paid and its current charge: the highest revision not
// cancelled, nil when there is none.
type keyBalance struct {
	member, feeTypeID, period string
	charged, paid             int64
	chargeID, dueOn           *string
}

type payerRow struct {
	method    string
	mandateID *string
}

type mandateRow struct {
	id, reference, holderName, ibanLast4, status, signedOn string
	endedOn, lastCollected                                 *string
	amendSMNDA                                             bool
	amendOld                                               *string
}

type selCharge struct {
	chargeID, member, feeTypeID, period string
	open                                int64
}

type selMandate struct {
	mandateRow
	charges []selCharge
	amount  int64
}

// selection is what a collection on a day takes: the mandates by
// reference, at most sepa.MaxTransactions, the charges it skips and the
// returned items it may take again.
type selection struct {
	mandates  []*selMandate
	skipped   []SkippedCharge
	total     int64
	recollect []RecollectItem
}

// selectCharges selects, for a collection on date, the open keys due by
// then whose member pays by direct debit through an active mandate, one
// transaction per mandate with the current charge of each key and its
// open amount. Charges in a collection CREATED, SUBMITTED, or BOOKED
// without a RETURN are in collection already. A key whose last booked
// item was returned is skipped unless that item is in recollect
// (selectReturns); the bank fee of a return is never taken.
func selectCharges(ctx context.Context, q querier, date time.Time, recollect []string) (selection, error) {
	keys, err := keyBalances(ctx, q)
	if err != nil {
		return selection{}, err
	}
	inColl, err := stringSet(ctx, q, `SELECT ic.charge_id FROM collection_item_charges ic
		JOIN collection_items i ON i.id = ic.item_id JOIN collections c ON c.id = i.collection_id
		WHERE c.state IN ('CREATED', 'SUBMITTED') OR (c.state = 'BOOKED'
			AND NOT EXISTS (SELECT 1 FROM payments p WHERE p.collection_item_id = i.id AND p.method = 'RETURN'))`)
	if err != nil {
		return selection{}, err
	}
	payers, err := payerRows(ctx, q)
	if err != nil {
		return selection{}, err
	}
	mandates, err := mandateRows(ctx, q)
	if err != nil {
		return selection{}, err
	}
	returns, err := selectReturns(ctx, q, date, keys, inColl, mandates, recollect)
	if err != nil {
		return selection{}, err
	}
	dateS := date.Format(dateLayout)
	out := selection{recollect: returns.recollect}
	skip := func(k keyBalance, open int64, reason string) {
		out.skipped = append(out.skipped, SkippedCharge{ChargeID: *k.chargeID, Member: k.member, FeeTypeID: k.feeTypeID, Period: k.period,
			OpenCents: open, Reason: reason})
	}
	byMandate := map[string]*selMandate{}
	credit := map[string]int64{}
	for _, k := range keys {
		open, err := subCents(k.charged, k.paid)
		if err != nil {
			return selection{}, err
		}
		p, hasPayer := payers[k.member]
		if open < 0 {
			if hasPayer && p.method == "DEBIT" && p.mandateID != nil {
				if credit[*p.mandateID], err = addCents(credit[*p.mandateID], open); err != nil {
					return selection{}, err
				}
			}
			continue
		}
		if open == 0 || k.chargeID == nil || *k.dueOn > dateS {
			continue
		}
		switch {
		case isReturnFee(k.feeTypeID):
			skip(k, open, SkipReturnFee)
			continue
		case inColl[*k.chargeID]:
			skip(k, open, SkipInCollection)
			continue
		case returns.skips(k):
			skip(k, open, SkipReturned)
			continue
		case !hasPayer:
			skip(k, open, SkipNoPayer)
			continue
		case p.method != "DEBIT":
			continue
		case p.mandateID == nil || mandates[*p.mandateID] == nil:
			skip(k, open, SkipNoMandate)
			continue
		}
		m := mandates[*p.mandateID]
		if m.endedOn != nil {
			reason := SkipMandateEnded
			if m.status == mandateStatusExp {
				reason = SkipMandateExpired
			}
			skip(k, open, reason)
			continue
		}
		// Expired before the day of collection, even if the daily run
		// has not marked it yet.
		exp, err := expiresOn(m.signedOn, m.lastCollected)
		if err != nil {
			return selection{}, err
		}
		if exp.Before(date) {
			skip(k, open, SkipMandateExpired)
			continue
		}
		sm := byMandate[m.id]
		if sm == nil {
			sm = &selMandate{mandateRow: *m}
			byMandate[m.id] = sm
		}
		sm.charges = append(sm.charges, selCharge{chargeID: *k.chargeID, member: k.member, feeTypeID: k.feeTypeID, period: k.period, open: open})
		if sm.amount, err = addCents(sm.amount, open); err != nil {
			return selection{}, err
		}
	}
	var taken []*selMandate
	for _, id := range sortedKeys(byMandate) {
		sm := byMandate[id]
		// Credit is never set off automatically (offset by hand); when it
		// covers all that is open, nothing is collected.
		net, err := addCents(sm.amount, credit[id])
		if err != nil {
			return selection{}, err
		}
		if net <= 0 {
			for _, c := range sm.charges {
				out.skipped = append(out.skipped, SkippedCharge{ChargeID: c.chargeID, Member: c.member, FeeTypeID: c.feeTypeID,
					Period: c.period, OpenCents: c.open, Reason: SkipCredit})
			}
			continue
		}
		taken = append(taken, sm)
	}
	slices.SortFunc(taken, func(a, b *selMandate) int { return strings.Compare(a.reference, b.reference) })
	for i, sm := range taken {
		if i >= sepa.MaxTransactions {
			for _, c := range sm.charges {
				out.skipped = append(out.skipped, SkippedCharge{ChargeID: c.chargeID, Member: c.member, FeeTypeID: c.feeTypeID,
					Period: c.period, OpenCents: c.open, Reason: SkipLimit})
			}
			continue
		}
		out.mandates = append(out.mandates, sm)
		if out.total, err = addCents(out.total, sm.amount); err != nil {
			return selection{}, err
		}
	}
	slices.SortFunc(out.skipped, func(a, b SkippedCharge) int {
		return strings.Compare(a.Member+"\x00"+a.FeeTypeID+"\x00"+a.Period, b.Member+"\x00"+b.FeeTypeID+"\x00"+b.Period)
	})
	if out.skipped == nil {
		out.skipped = []SkippedCharge{}
	}
	return out, nil
}

// keyBalances returns every key with its balance and current charge, by
// member, fee type and period.
func keyBalances(ctx context.Context, q querier) ([]keyBalance, error) {
	rows, err := q.QueryContext(ctx, `WITH k AS (
			SELECT member, fee_type_id, period, sum(amount_cents) AS charged FROM charges GROUP BY member, fee_type_id, period
		), p AS (
			SELECT c.member, c.fee_type_id, c.period, sum(p.amount_cents) AS paid
			FROM payments p JOIN charges c ON c.id = p.charge_id GROUP BY c.member, c.fee_type_id, c.period
		), cur AS (
			SELECT c.id, c.member, c.fee_type_id, c.period, c.due_on,
				row_number() OVER (PARTITION BY c.member, c.fee_type_id, c.period ORDER BY c.revision DESC) AS rn
			FROM charges c
			WHERE c.cancels_charge_id IS NULL AND NOT EXISTS (SELECT 1 FROM charges x WHERE x.cancels_charge_id = c.id)
		)
		SELECT k.member, k.fee_type_id, k.period, k.charged, coalesce(p.paid, 0), cur.id, cur.due_on
		FROM k LEFT JOIN p ON p.member = k.member AND p.fee_type_id = k.fee_type_id AND p.period = k.period
			LEFT JOIN cur ON cur.member = k.member AND cur.fee_type_id = k.fee_type_id AND cur.period = k.period AND cur.rn = 1
		ORDER BY k.member, k.fee_type_id, k.period`)
	if err != nil {
		return nil, fmt.Errorf("store: key balances: %w", err)
	}
	defer rows.Close()
	var out []keyBalance
	for rows.Next() {
		var k keyBalance
		if err := rows.Scan(&k.member, &k.feeTypeID, &k.period, &k.charged, &k.paid, &k.chargeID, &k.dueOn); err != nil {
			return nil, fmt.Errorf("store: key balances: %w", err)
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func payerRows(ctx context.Context, q querier) (map[string]payerRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT member, method, mandate_id FROM payers`)
	if err != nil {
		return nil, fmt.Errorf("store: payers: %w", err)
	}
	defer rows.Close()
	out := map[string]payerRow{}
	for rows.Next() {
		var member string
		var p payerRow
		if err := rows.Scan(&member, &p.method, &p.mandateID); err != nil {
			return nil, fmt.Errorf("store: payers: %w", err)
		}
		out[member] = p
	}
	return out, rows.Err()
}

func mandateRows(ctx context.Context, q querier) (map[string]*mandateRow, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, reference, holder_name, iban_last4, status, signed_on, ended_on, last_collected_on,
		amend_smnda, amend_old_creditor_id FROM mandates`)
	if err != nil {
		return nil, fmt.Errorf("store: mandates: %w", err)
	}
	defer rows.Close()
	out := map[string]*mandateRow{}
	for rows.Next() {
		var m mandateRow
		if err := rows.Scan(&m.id, &m.reference, &m.holderName, &m.ibanLast4, &m.status, &m.signedOn, &m.endedOn, &m.lastCollected,
			&m.amendSMNDA, &m.amendOld); err != nil {
			return nil, fmt.Errorf("store: mandates: %w", err)
		}
		out[m.id] = &m
	}
	return out, rows.Err()
}

// creditorRow is what a collection needs of the creditor data.
type creditorRow struct {
	name, id, head, last4, changedAt string
	ibanEnc                          []byte
}

// creditor returns the creditor data, nil without.
func creditor(ctx context.Context, q querier) (*creditorRow, error) {
	var c creditorRow
	var id, name, head, last4, at sql.NullString
	err := q.QueryRowContext(ctx, `SELECT creditor_id, creditor_name, creditor_iban_head, creditor_iban_last4, creditor_changed_at, creditor_iban_enc
		FROM settings WHERE id = 1`).Scan(&id, &name, &head, &last4, &at, &c.ibanEnc)
	if errors.Is(err, sql.ErrNoRows) || err == nil && !id.Valid {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: creditor: %w", err)
	}
	c.id, c.name, c.head, c.last4, c.changedAt = id.String, name.String, head.String, last4.String, at.String
	return &c, nil
}

// creditorChange is the change of the creditor data when it is newer
// than the last collection not discarded or rejected, or there is none.
func creditorChange(ctx context.Context, q querier, c *creditorRow) (*CreditorChange, error) {
	var latest sql.NullString
	if err := q.QueryRowContext(ctx, `SELECT max(created_at) FROM collections WHERE state NOT IN ('DISCARDED', 'REJECTED')`).Scan(&latest); err != nil {
		return nil, fmt.Errorf("store: last collection: %w", err)
	}
	if latest.Valid && c.changedAt <= latest.String {
		return nil, nil
	}
	return &CreditorChange{IBANMasked: maskIBAN(c.head, c.last4), ChangedAt: c.changedAt, Changed: true}, nil
}

// earliestCollection is the first day a collection created today may be
// due.
func (s *Store) earliestCollection(ctx context.Context, q querier) (time.Time, error) {
	set, err := settings(ctx, q)
	if err != nil {
		return time.Time{}, err
	}
	return sepa.EarliestCollection(s.today(), set.LeadDays), nil
}

// collectionDate checks date ("" is the earliest day): a TARGET2
// business day from the earliest day to CollectionHorizonYears after
// today.
func (s *Store) collectionDate(ctx context.Context, q querier, date string) (d, earliest time.Time, err error) {
	if earliest, err = s.earliestCollection(ctx, q); err != nil {
		return
	}
	if date == "" {
		return earliest, earliest, nil
	}
	d, ok := parseDate(date)
	if !ok || d.Before(earliest) || d.After(s.today().AddDate(CollectionHorizonYears, 0, 0)) || !sepa.IsBankDay(d) {
		return time.Time{}, time.Time{}, invalid("collection_date")
	}
	return d, earliest, nil
}

// PreviewCollection computes what a collection on date ("" the earliest
// day) would take, with the returned items recollect taken again; it
// writes nothing and opens no IBAN.
func (s *Store) PreviewCollection(ctx context.Context, date string, recollect ...string) (CollectionPreview, error) {
	d, earliest, err := s.collectionDate(ctx, s.db, date)
	if err != nil {
		return CollectionPreview{}, err
	}
	sel, err := selectCharges(ctx, s.db, d, recollect)
	if err != nil {
		return CollectionPreview{}, err
	}
	out := CollectionPreview{EarliestDate: earliest.Format(dateLayout), CollectionDate: d.Format(dateLayout),
		NbOfTxs: len(sel.mandates), CtrlSumCents: sel.total, Items: []PreviewItem{}, Skipped: sel.skipped, Recollect: sel.recollect}
	for _, m := range sel.mandates {
		out.Items = append(out.Items, PreviewItem{MandateReference: m.reference, IBAN: "••••" + m.ibanLast4, AmountCents: m.amount, Charges: len(m.charges)})
	}
	c, err := creditor(ctx, s.db)
	if err != nil {
		return CollectionPreview{}, err
	}
	if c != nil {
		masked := maskIBAN(c.head, c.last4)
		out.CreditorIBAN = &masked
		if out.CreditorChange, err = creditorChange(ctx, s.db, c); err != nil {
			return CollectionPreview{}, err
		}
	}
	ack, err := restoreAck(ctx, s.db)
	if err != nil {
		return CollectionPreview{}, err
	}
	out.RestoreLocked = s.readMarker().locked(ack)
	if out.PrenoticeWarnings, err = s.prenoticeWarnings(ctx, s.db, sel, d); err != nil {
		return CollectionPreview{}, err
	}
	return out, nil
}

// fileHead and fileItem are a collection and its items as the file needs
// them, from the rows written or about to be written.
type fileHead struct {
	msgID, date, createdAt string
}

type fileItem struct {
	mandateID, reference, endToEndID, holderName string
	amount                                       int64
	amendSMNDA                                   bool
	amendOld                                     *string
	chargeIDs                                    []string
}

// buildFile writes the file of a collection from its rows and the
// current creditor data and mandates: the creditor's and each mandate's
// IBAN opened, the years of the charges as purpose. A mandate gone or
// ended, or a charge gone, is ErrFileChanged.
func (s *Store) buildFile(ctx context.Context, q querier, h fileHead, items []fileItem) ([]byte, error) {
	c, err := creditor(ctx, q)
	if err != nil {
		return nil, err
	}
	if c == nil {
		return nil, ErrCreditorMissing
	}
	creditorIBAN, err := s.keys.OpenCreditor(c.ibanEnc)
	if err != nil {
		s.keyChanged()
		return nil, ErrKeyChanged
	}
	f := sepa.File{MsgID: h.msgID, CreatedAt: h.createdAt, CollectionDate: h.date,
		Creditor: sepa.Creditor{Name: c.name, CreditorID: c.id, IBAN: creditorIBAN}}
	for _, it := range items {
		var sealed []byte
		var signedOn string
		var ended bool
		err := q.QueryRowContext(ctx, `SELECT iban_enc, signed_on, ended_on IS NOT NULL FROM mandates WHERE id = ?`, it.mandateID).
			Scan(&sealed, &signedOn, &ended)
		if errors.Is(err, sql.ErrNoRows) || err == nil && ended {
			return nil, ErrFileChanged
		}
		if err != nil {
			return nil, fmt.Errorf("store: mandate of collection: %w", err)
		}
		iban, err := s.keys.Open(it.mandateID, sealed)
		if err != nil {
			s.keyChanged()
			return nil, ErrKeyChanged
		}
		years, err := chargeYears(ctx, q, it.chargeIDs)
		if err != nil {
			return nil, err
		}
		t := sepa.Transaction{EndToEndID: it.endToEndID, AmountCents: it.amount, MandateID: it.reference, SignedOn: signedOn,
			DebtorName: it.holderName, DebtorIBAN: iban, Purpose: sepa.Purpose(years, it.reference), AmendSMNDA: it.amendSMNDA}
		if it.amendOld != nil {
			t.OldCreditorID = *it.amendOld
		}
		f.Transactions = append(f.Transactions, t)
	}
	file, err := sepa.Build(f)
	if errors.Is(err, sepa.ErrInvalid) {
		return nil, fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	return file, err
}

// chargeYears are the years of the periods of the charges ids;
// ErrFileChanged when one is gone.
func chargeYears(ctx context.Context, q querier, ids []string) ([]string, error) {
	raw, err := json.Marshal(ids)
	if err != nil {
		return nil, fmt.Errorf("store: %w", err)
	}
	rows, err := q.QueryContext(ctx, `SELECT substr(period, 1, 4) FROM charges WHERE id IN (SELECT value FROM json_each(?))`, string(raw))
	if err != nil {
		return nil, fmt.Errorf("store: charge years: %w", err)
	}
	defer rows.Close()
	var years []string
	for rows.Next() {
		var y string
		if err := rows.Scan(&y); err != nil {
			return nil, fmt.Errorf("store: charge years: %w", err)
		}
		years = append(years, y)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: charge years: %w", err)
	}
	if len(years) != len(ids) {
		return nil, ErrFileChanged
	}
	return years, nil
}

func fileHash(file []byte) string {
	sum := sha256.Sum256(file)
	return hex.EncodeToString(sum[:])
}

// CreateCollection creates the collection on date by sub, in one
// transaction: the items and their charges as PreviewCollection selects
// them, the hash of the file, STATE_CHANGED CREATED and, when the
// creditor data changed since the last collection, CREDITOR_CONFIRMED.
// That change must be confirmed with creditorConfirmedAt equal to its
// time (ErrCreditorUnconfirmed); without charges to collect it is
// ErrInvalid. recollect are the returned items taken again, each one of
// the preview's (ErrRecollectInvalid).
func (s *Store) CreateCollection(ctx context.Context, date string, creditorConfirmedAt *string, sub string, recollect ...string) (Collection, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return Collection{}, err
	}
	if date == "" {
		return Collection{}, invalid("collection_date")
	}
	var out Collection
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		c, err := creditor(ctx, tx)
		if err != nil {
			return err
		}
		if c == nil {
			return ErrCreditorMissing
		}
		d, _, err := s.collectionDate(ctx, tx, date)
		if err != nil {
			return err
		}
		change, err := creditorChange(ctx, tx, c)
		if err != nil {
			return err
		}
		if change != nil && (creditorConfirmedAt == nil || *creditorConfirmedAt != change.ChangedAt) {
			return ErrCreditorUnconfirmed
		}
		sel, err := selectCharges(ctx, tx, d, recollect)
		if err != nil {
			return err
		}
		if len(sel.mandates) == 0 {
			return invalid("charges")
		}
		id, at := s.newID(), formatTime(s.now())
		key := s.keys.SEPAIDKey()
		var chargeIDs []string
		items := make([]fileItem, 0, len(sel.mandates))
		for _, m := range sel.mandates {
			it := fileItem{mandateID: m.id, reference: m.reference, endToEndID: sepa.EndToEndID(key, id, m.id), holderName: m.holderName,
				amount: m.amount, amendSMNDA: m.amendSMNDA, amendOld: m.amendOld}
			for _, ch := range m.charges {
				it.chargeIDs = append(it.chargeIDs, ch.chargeID)
			}
			chargeIDs = append(chargeIDs, it.chargeIDs...)
			items = append(items, it)
		}
		h := fileHead{msgID: sepa.MsgID(key, date, chargeIDs), date: date, createdAt: at}
		file, err := s.buildFile(ctx, tx, h, items)
		if err != nil {
			return err
		}
		retain := RetainUntil(d)
		_, err = tx.ExecContext(ctx, `INSERT INTO collections (id, msg_id, collection_date, count, total_cents, creditor_iban_last4, creditor_id,
				file_sha256, state, created_by_sub, created_at, state_by_sub, state_at, retain_until)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, 'CREATED', ?, ?, ?, ?, ?)`,
			id, h.msgID, date, len(items), sel.total, c.last4, c.id, fileHash(file), sub, at, sub, at, retain)
		if err != nil {
			return fmt.Errorf("store: create collection: %w", err)
		}
		for i, it := range items {
			itemID := s.newID()
			_, err := tx.ExecContext(ctx, `INSERT INTO collection_items (id, collection_id, mandate_id, mandate_reference, end_to_end_id, amount_cents,
					holder_name, iban_last4, amend_smnda, amend_old_creditor_id, retain_until)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				itemID, id, it.mandateID, it.reference, it.endToEndID, it.amount, it.holderName, sel.mandates[i].ibanLast4,
				it.amendSMNDA, it.amendOld, retain)
			if err != nil {
				return fmt.Errorf("store: create collection item: %w", err)
			}
			for _, ch := range sel.mandates[i].charges {
				if _, err := tx.ExecContext(ctx, `INSERT INTO collection_item_charges (item_id, charge_id, amount_cents) VALUES (?, ?, ?)`,
					itemID, ch.chargeID, ch.open); err != nil {
					return fmt.Errorf("store: create collection charge: %w", err)
				}
			}
		}
		if err := s.audit(ctx, tx, &sub, AuditStateChanged, id, CollectionCreated); err != nil {
			return err
		}
		if change != nil {
			if err := s.audit(ctx, tx, &sub, AuditCreditorConfirmed, id, ""); err != nil {
				return err
			}
		}
		out, err = collection(ctx, tx, id)
		return err
	})
	return out, err
}

const collectionColumns = `id, collection_date, state, count, total_cents, creditor_iban_last4, file_sha256, created_at, state_at`

func scanCollection(row interface{ Scan(...any) error }) (Collection, error) {
	var c Collection
	var last4, hash string
	if err := row.Scan(&c.ID, &c.CollectionDate, &c.State, &c.NbOfTxs, &c.CtrlSumCents, &last4, &hash, &c.CreatedAt, &c.StateAt); err != nil {
		return Collection{}, err
	}
	c.CreditorIBAN = "••••" + last4
	c.FileHash, c.FileHashHint = hash[:fileHashShown], FileHashHint
	return c, nil
}

// Collections returns every collection, the newest first, without items.
func (s *Store) Collections(ctx context.Context) ([]Collection, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+collectionColumns+` FROM collections ORDER BY created_at DESC, rowid DESC`)
	if err != nil {
		return nil, fmt.Errorf("store: collections: %w", err)
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		c, err := scanCollection(rows)
		if err != nil {
			return nil, fmt.Errorf("store: collections: %w", err)
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// Collection returns the collection id with its items by reference.
func (s *Store) Collection(ctx context.Context, id string) (Collection, error) {
	return collection(ctx, s.db, id)
}

func collection(ctx context.Context, q querier, id string) (Collection, error) {
	c, err := scanCollection(q.QueryRowContext(ctx, `SELECT `+collectionColumns+` FROM collections WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Collection{}, ErrNotFound
	}
	if err != nil {
		return Collection{}, fmt.Errorf("store: collection: %w", err)
	}
	booked, err := bookedCents(ctx, q, id)
	if err != nil {
		return Collection{}, err
	}
	c.BookedCents = &booked
	if c.Items, err = collectionItems(ctx, q, `i.collection_id = ?`, id); err != nil {
		return Collection{}, err
	}
	return c, nil
}

// collectionItems returns the items that match where (on collection_items
// i) by reference, each with its members and its return.
func collectionItems(ctx context.Context, q querier, where string, args ...any) ([]CollectionItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.id, i.mandate_reference, i.iban_last4, i.amount_cents,
			(SELECT json_group_array(m.member) FROM (SELECT DISTINCT c.member FROM collection_item_charges ic JOIN charges c ON c.id = ic.charge_id
				WHERE ic.item_id = i.id ORDER BY c.member) m),
			r.paid_on, r.return_reason
		FROM collection_items i
			LEFT JOIN payments r ON r.id = (SELECT p.id FROM payments p WHERE p.collection_item_id = i.id AND p.method = 'RETURN' LIMIT 1)
		WHERE `+where+` ORDER BY i.mandate_reference, i.id`, args...)
	if err != nil {
		return nil, fmt.Errorf("store: collection items: %w", err)
	}
	defer rows.Close()
	out := []CollectionItem{}
	for rows.Next() {
		var it CollectionItem
		var last4, members string
		var on, reason sql.NullString
		if err := rows.Scan(&it.ID, &it.MandateReference, &last4, &it.AmountCents, &members, &on, &reason); err != nil {
			return nil, fmt.Errorf("store: collection items: %w", err)
		}
		if err := json.Unmarshal([]byte(members), &it.Members); err != nil {
			return nil, fmt.Errorf("store: collection item members: %w", err)
		}
		it.IBAN = "••••" + last4
		if on.Valid {
			it.Returned = &ItemReturn{ReturnedOn: on.String, Reason: reason.String}
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// collectionStates are the states the API takes.
var collectionStates = map[string]bool{CollectionCreated: true, CollectionSubmitted: true, CollectionBooked: true,
	CollectionDiscarded: true, CollectionRejected: true}

// collectionTransitions are the changes of state SetCollectionState makes.
var collectionTransitions = map[string]map[string]bool{
	CollectionCreated:   {CollectionSubmitted: true, CollectionDiscarded: true},
	CollectionSubmitted: {CollectionBooked: true, CollectionRejected: true},
}

// SetCollectionState moves the collection id to the state to, by sub,
// and writes STATE_CHANGED <OLD>_<NEW>: CREATED → SUBMITTED (sent to the
// bank, no download after) or DISCARDED (its charges are open again),
// SUBMITTED → BOOKED (book, from the day of collection on: ErrNotDue) or
// REJECTED (only with statementChecked; its charges are open again).
// A collection already in the state to is returned unchanged; anything
// else is ErrInvalidTransition.
func (s *Store) SetCollectionState(ctx context.Context, id, to string, statementChecked bool, sub string) (Collection, error) {
	if !collectionStates[to] {
		return Collection{}, invalid("to")
	}
	if to == CollectionRejected && !statementChecked {
		return Collection{}, invalid("statement_checked")
	}
	var out Collection
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		var from, date, createdAt string
		var creditorID sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT state, collection_date, created_at, creditor_id FROM collections WHERE id = ?`, id).
			Scan(&from, &date, &createdAt, &creditorID)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: collection: %w", err)
		}
		if from == to && to != CollectionCreated {
			out, err = collection(ctx, tx, id)
			return err
		}
		if !collectionTransitions[from][to] {
			return ErrInvalidTransition
		}
		if to == CollectionBooked {
			if err := s.book(ctx, tx, id, date, createdAt, creditorID, sub); err != nil {
				return err
			}
		}
		_, err = tx.ExecContext(ctx, `UPDATE collections SET state = ?, state_by_sub = ?, state_at = ? WHERE id = ?`, to, sub, formatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: collection state: %w", err)
		}
		if to == CollectionBooked {
			// One entry per collection, as on the bank statement (B9-i).
			if err := s.updateLedger(ctx, tx, []ledgerKey{{kind: kindCollection, date: date, src: id}}); err != nil {
				return err
			}
		}
		if err := s.audit(ctx, tx, &sub, AuditStateChanged, id, from+"_"+to); err != nil {
			return err
		}
		out, err = collection(ctx, tx, id)
		return err
	})
	return out, err
}

// CollectionFile writes the file of the collection id anew, by sub: only
// while it is CREATED (ErrNotCreated), only when it is the file created
// (ErrFileChanged), and only with FILE_DOWNLOADED written in the same
// transaction. It returns a file name without personal data.
func (s *Store) CollectionFile(ctx context.Context, id, sub string) (string, []byte, error) {
	if err := s.CheckKey(KeyForIBAN); err != nil {
		return "", nil, err
	}
	var name string
	var file []byte
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		var h fileHead
		var state, hash string
		err := tx.QueryRowContext(ctx, `SELECT msg_id, collection_date, created_at, state, file_sha256 FROM collections WHERE id = ?`, id).
			Scan(&h.msgID, &h.date, &h.createdAt, &state, &hash)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: collection: %w", err)
		}
		if state != CollectionCreated {
			return ErrNotCreated
		}
		items, err := fileItems(ctx, tx, id)
		if err != nil {
			return err
		}
		f, err := s.buildFile(ctx, tx, h, items)
		if errors.Is(err, ErrInvalid) {
			return ErrFileChanged
		}
		if err != nil {
			return err
		}
		if fileHash(f) != hash {
			return ErrFileChanged
		}
		if err := s.audit(ctx, tx, &sub, AuditFileDownloaded, id, ""); err != nil {
			return err
		}
		short := id
		if len(short) > 8 {
			short = short[:8]
		}
		name, file = "pain008-"+h.date+"-"+short+".xml", f
		return nil
	})
	if err != nil {
		return "", nil, err
	}
	return name, file, nil
}

// fileItems reads the items of the collection id in the order they were
// written to the file: by mandate reference.
func fileItems(ctx context.Context, q querier, id string) ([]fileItem, error) {
	rows, err := q.QueryContext(ctx, `SELECT i.mandate_id, i.mandate_reference, i.end_to_end_id, i.holder_name, i.amount_cents, i.amend_smnda,
			i.amend_old_creditor_id, (SELECT json_group_array(charge_id) FROM collection_item_charges WHERE item_id = i.id)
		FROM collection_items i WHERE i.collection_id = ? ORDER BY i.mandate_reference`, id)
	if err != nil {
		return nil, fmt.Errorf("store: collection items: %w", err)
	}
	defer rows.Close()
	var out []fileItem
	for rows.Next() {
		var it fileItem
		var charges string
		if err := rows.Scan(&it.mandateID, &it.reference, &it.endToEndID, &it.holderName, &it.amount, &it.amendSMNDA, &it.amendOld, &charges); err != nil {
			return nil, fmt.Errorf("store: collection items: %w", err)
		}
		if err := json.Unmarshal([]byte(charges), &it.chargeIDs); err != nil {
			return nil, fmt.Errorf("store: collection items: %w", err)
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// checkNotInCollection is ErrChargeInCollection while the charge id is
// in a collection CREATED or SUBMITTED. A charge booked can be cancelled:
// its DEBIT stays and becomes credit.
func checkNotInCollection(ctx context.Context, q querier, id string) error {
	in, err := exists(ctx, q, `SELECT 1 FROM collection_item_charges ic JOIN collection_items i ON i.id = ic.item_id
		JOIN collections c ON c.id = i.collection_id WHERE ic.charge_id = ? AND c.state IN ('CREATED', 'SUBMITTED') LIMIT 1`, id)
	if err != nil {
		return err
	}
	if in {
		return ErrChargeInCollection
	}
	return nil
}

// PurgedCollections counts what PurgeCollections deleted.
type PurgedCollections struct {
	Collections, Items int
}

// PurgeCollections deletes the collections whose retain_until has passed,
// by the earlier of the clock of the store and that of the database, with
// their items and the charges of those (as PurgeCharges).
func (s *Store) PurgeCollections(ctx context.Context) (PurgedCollections, error) {
	var out PurgedCollections
	today := s.now().UTC().Format(dateLayout)
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		const past = `retain_until < min(?, date('now'))`
		if _, err := tx.ExecContext(ctx, `DELETE FROM collection_item_charges WHERE item_id IN (SELECT id FROM collection_items WHERE `+past+`)`, today); err != nil {
			return fmt.Errorf("store: purge collection charges: %w", err)
		}
		n, err := count(tx.ExecContext(ctx, `DELETE FROM collection_items WHERE `+past+`
			AND collection_id IN (SELECT id FROM collections WHERE `+past+`)`, today, today))
		if err != nil {
			return fmt.Errorf("store: purge collection items: %w", err)
		}
		out.Items = n
		if n, err = count(tx.ExecContext(ctx, `DELETE FROM collections WHERE `+past+`
			AND NOT EXISTS (SELECT 1 FROM collection_items i WHERE i.collection_id = collections.id)`, today)); err != nil {
			return fmt.Errorf("store: purge collections: %w", err)
		}
		out.Collections = n
		return nil
	})
	if err != nil {
		return PurgedCollections{}, err
	}
	return out, nil
}
