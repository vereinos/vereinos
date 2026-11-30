package store

import (
	"cmp"
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The feed of booking suggestions for the cash book (B9-i,
// provides.ledger, vos-ledger.v1), as the bank statement shows the money:
// a booked collection as one entry with its total, every return and its
// bank fee on its own with the end-to-end ID, and day totals of the
// payments and refunds entered by hand. No entry names a member, a
// mandate, a department, a fee type, a period or a reason code. It is
// written in the transaction of the event, and never changed: a new day
// total is a new rev of the same id, a total of zero an entry that
// reverses the last one.

// The kinds by their index in ledgerKinds.
const (
	kindCollection = iota
	kindReturn
	kindReturnFee
	kindPayment
	kindFeeRecovery
	kindRefund
)

// ledgerKind is a kind of provides.ledger. A fixed kind has one entry per
// event (rev 1 only); the others are day totals per payment method.
type ledgerKind struct {
	kind           string
	nameDe, nameEn string
	direction      string
	category       string
	fixed          bool
}

// ledgerKinds is the one list of the kinds; module.json lists the same
// (TestManifestLedger). Which events make an entry of which kind, and how
// they are grouped, is decided in ledgerFactsOf and the keys of the events
// (paymentKey, SetCollectionState, ReturnItem).
var ledgerKinds = []ledgerKind{
	kindCollection:  {"fees.collection", "Beitragseinzug (Sammellastschrift)", "Fee collection (batch direct debit)", "IN", "membership_fees", true},
	kindReturn:      {"fees.return", "Rücklastschrift", "Returned direct debit", "OUT", "", true},
	kindReturnFee:   {"fees.return-fee", "Bankgebühr für Rücklastschrift", "Bank fee for returned debit", "OUT", "bank_fees", true},
	kindPayment:     {"fees.payment", "Beitragszahlungen (Überweisung, bar)", "Fee payments (transfer, cash)", "IN", "membership_fees", false},
	kindFeeRecovery: {"fees.fee-recovery", "Ersatz von Rücklastschriftgebühren", "Recovered return fees", "IN", "", false},
	kindRefund:      {"fees.refund", "Erstattung von Beiträgen", "Fee refunds", "OUT", "", false},
}

// LedgerKind is a kind of provides.ledger as module.json lists it.
type LedgerKind struct {
	Kind     string
	Name     map[string]string
	Personal bool
}

// LedgerKinds returns the kinds of the feed. All are personal: a return
// and its fee name an end-to-end ID the bank statement ties to a person,
// consecutive revisions of a day total show single payments, and a
// collection of few debits shows single amounts.
func LedgerKinds() []LedgerKind {
	out := make([]LedgerKind, len(ledgerKinds))
	for i, k := range ledgerKinds {
		out[i] = LedgerKind{Kind: k.kind, Name: map[string]string{"de": k.nameDe, "en": k.nameEn}, Personal: true}
	}
	return out
}

// methodRefund is src of the refunds of a day.
const methodRefund = "REFUND"

// ledgerMethodText names the payment methods summed by hand in the texts.
var ledgerMethodText = map[string]string{
	"TRANSFER": "Überweisung",
	"CASH":     "bar",
	"OTHER":    "sonstiger Zahlweg",
}

// maxLedgerRev is the highest rev of an id (vos-ledger.v1).
const maxLedgerRev = 1000

// ledgerKey is what an entry stands for: kind (index in ledgerKinds), day
// and src, the collection (kindCollection), the collection item
// (kindReturn, kindReturnFee) or the payment method (day totals).
type ledgerKey struct {
	kind int
	date string
	src  string
}

func compareKeys(a, b ledgerKey) int {
	return cmp.Or(strings.Compare(a.date, b.date), cmp.Compare(a.kind, b.kind), strings.Compare(a.src, b.src))
}

// paymentKey is the key of the day total a payment by hand counts in:
// TRANSFER, CASH and OTHER by the kind of the charge, every REFUND alike;
// false for OFFSET, DEBIT and RETURN, which move no money or are in a
// collection or a return.
func paymentKey(feeTypeID, method, paidOn string) (ledgerKey, bool) {
	switch {
	case method == methodRefund:
		return ledgerKey{kind: kindRefund, date: paidOn, src: methodRefund}, true
	case ledgerMethodText[method] == "":
		return ledgerKey{}, false
	case isReturnFee(feeTypeID):
		return ledgerKey{kind: kindFeeRecovery, date: paidOn, src: method}, true
	}
	return ledgerKey{kind: kindPayment, date: paidOn, src: method}, true
}

// bankRef are the SEPA identifiers of an entry.
type bankRef struct {
	msgID, pmtInfID, endToEndID *string
}

// ledgerFacts is what an entry says, read from the rows as they are now.
// count 0 means there is nothing to book.
type ledgerFacts struct {
	amount int64
	count  int
	ref    bankRef
	// collected is the day of the collection (fixed kinds), for the text.
	collected string
}

// ledgerFactsOf reads the facts of k. A collection is BOOKED with its total
// and count; a return the amount of its item; a fee the amount of the
// charge as first entered (cancellations and corrections change what the
// member owes, not what the bank charged); a day total the sum and number
// of its payments.
func ledgerFactsOf(ctx context.Context, q querier, k ledgerKey) (ledgerFacts, error) {
	var f ledgerFacts
	var err error
	switch k.kind {
	case kindCollection:
		var msg string
		err = q.QueryRowContext(ctx, `SELECT total_cents, count, msg_id, collection_date FROM collections
			WHERE id = ? AND state = 'BOOKED' AND collection_date = ?`, k.src, k.date).Scan(&f.amount, &f.count, &msg, &f.collected)
		f.ref = bankRef{msgID: &msg, pmtInfID: &msg}
	case kindReturn:
		var e2e string
		err = q.QueryRowContext(ctx, `SELECT i.amount_cents, 1, i.end_to_end_id, c.collection_date FROM collection_items i
			JOIN collections c ON c.id = i.collection_id
			WHERE i.id = ? AND EXISTS (SELECT 1 FROM payments p WHERE p.collection_item_id = i.id AND p.method = 'RETURN' AND p.paid_on = ?)`,
			k.src, k.date).Scan(&f.amount, &f.count, &e2e, &f.collected)
		f.ref = bankRef{endToEndID: &e2e}
	case kindReturnFee:
		var e2e string
		err = q.QueryRowContext(ctx, `SELECT f.amount_cents, 1, i.end_to_end_id, c.collection_date FROM charges f
			JOIN collection_items i ON i.id = ? JOIN collections c ON c.id = i.collection_id
			WHERE f.fee_type_id = ? AND f.revision = 1 AND f.cancels_charge_id IS NULL AND f.due_on = ?`,
			k.src, returnFeePrefix+k.src, k.date).Scan(&f.amount, &f.count, &e2e, &f.collected)
		f.ref = bankRef{endToEndID: &e2e}
	case kindRefund:
		err = q.QueryRowContext(ctx, `SELECT coalesce(sum(-amount_cents), 0), count(*) FROM payments WHERE paid_on = ? AND method = ?`,
			k.date, methodRefund).Scan(&f.amount, &f.count)
	default:
		err = q.QueryRowContext(ctx, `SELECT coalesce(sum(p.amount_cents), 0), count(*) FROM payments p JOIN charges c ON c.id = p.charge_id
			WHERE p.paid_on = ? AND p.method = ? AND (c.fee_type_id GLOB 'rf:*') = ?`,
			k.date, k.src, k.kind == kindFeeRecovery).Scan(&f.amount, &f.count)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return ledgerFacts{}, nil
	}
	if err != nil {
		return ledgerFacts{}, fmt.Errorf("store: ledger facts: %w", err)
	}
	return f, nil
}

// germanDate turns YYYY-MM-DD into DD.MM.YYYY.
func germanDate(d string) string {
	if len(d) != 10 {
		return d
	}
	return d[8:10] + "." + d[5:7] + "." + d[0:4]
}

func plural(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %s", n, many)
}

// ledgerText is the fixed German text of an entry, such as
// "Beitragseinzug vom 15.03.2027, 182 Lastschriften" or "Mitgliedsbeiträge,
// Überweisung, 3 Zahlungen". The text is not compared when a total is
// brought up to date, so changing it writes no revision.
func ledgerText(k ledgerKey, collected string, count int, reversal bool) string {
	var s string
	switch k.kind {
	case kindCollection:
		s = "Beitragseinzug vom " + germanDate(collected) + ", " + plural(count, "Lastschrift", "Lastschriften")
	case kindReturn:
		s = "Rücklastschrift aus Beitragseinzug vom " + germanDate(collected)
	case kindReturnFee:
		s = "Bankgebühr für Rücklastschrift aus Beitragseinzug vom " + germanDate(collected)
	case kindPayment:
		s = "Mitgliedsbeiträge, " + ledgerMethodText[k.src] + ", " + plural(count, "Zahlung", "Zahlungen")
	case kindFeeRecovery:
		s = "Ersatz Rücklastschriftgebühren, " + ledgerMethodText[k.src] + ", " + plural(count, "Zahlung", "Zahlungen")
	case kindRefund:
		s = "Erstattung Mitgliedsbeiträge, " + plural(count, "Erstattung", "Erstattungen")
	}
	if reversal {
		s = "Storno: " + s
	}
	return s
}

// accountHint is CASH for cash, BANK for anything else: OTHER and refunds
// are suggestions the treasurer confirms in the inbox.
func accountHint(src string) string {
	if src == "CASH" {
		return "CASH"
	}
	return "BANK"
}

// lastEntry is the newest entry of a key.
type lastEntry struct {
	id        string
	rev       int
	direction string
	amount    int64
	count     int
	reversal  bool
}

func readLastEntry(ctx context.Context, q querier, k ledgerKey) (lastEntry, bool, error) {
	var e lastEntry
	err := q.QueryRowContext(ctx, `SELECT id, rev, direction, amount_cents, count, reverses IS NOT NULL FROM ledger_feed
		WHERE kind = ? AND date = ? AND src = ? ORDER BY seq DESC LIMIT 1`, ledgerKinds[k.kind].kind, k.date, k.src).
		Scan(&e.id, &e.rev, &e.direction, &e.amount, &e.count, &e.reversal)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return lastEntry{}, false, nil
	case err != nil:
		return lastEntry{}, false, fmt.Errorf("store: last ledger entry: %w", err)
	}
	return e, true, nil
}

// updateLedger brings the feed up to date for keys, inside the
// transaction of the event that changed them. A fixed kind gets its one
// entry if it has none; a day total at most one new revision, or the
// reversal of the last entry when the total is zero. Keys whose period
// has ended get nothing: their entries are gone or about to go
// (PurgeLedger).
func (s *Store) updateLedger(ctx context.Context, tx *sql.Tx, keys []ledgerKey) error {
	keys = slices.Clone(keys)
	slices.SortFunc(keys, compareKeys)
	keys = slices.Compact(keys)
	today := s.today().Format(dateLayout)
	for _, k := range keys {
		d, ok := parseDate(k.date)
		if !ok {
			return fmt.Errorf("store: ledger day %q", k.date)
		}
		until := RetainUntil(d)
		if until < today {
			continue
		}
		f, err := ledgerFactsOf(ctx, tx, k)
		if err != nil {
			return err
		}
		last, ok, err := readLastEntry(ctx, tx, k)
		if err != nil {
			return err
		}
		kd := ledgerKinds[k.kind]
		ins := func(id string, rev int, direction string, amount int64, n int, reverses *string) error {
			return s.insertLedger(ctx, tx, k, f, id, rev, direction, amount, n, reverses, until)
		}
		if kd.fixed {
			if !ok && f.count > 0 {
				err = ins(s.newID(), 1, kd.direction, f.amount, f.count, nil)
			}
			if err != nil {
				return err
			}
			continue
		}
		have := ok && !last.reversal
		switch {
		case !have && f.count == 0, have && last.amount == f.amount && last.count == f.count:
		case f.count == 0:
			err = ins(s.newID(), 1, opposite(last.direction), last.amount, last.count, &last.id)
		case !have:
			err = ins(s.newID(), 1, kd.direction, f.amount, f.count, nil)
		case last.rev >= maxLedgerRev:
			// The id is full: reverse it and start again, so the cash book
			// never books both.
			if err = ins(s.newID(), 1, opposite(last.direction), last.amount, last.count, &last.id); err == nil {
				err = ins(s.newID(), 1, kd.direction, f.amount, f.count, nil)
			}
		default:
			err = ins(last.id, last.rev+1, kd.direction, f.amount, f.count, nil)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func opposite(direction string) string {
	if direction == "IN" {
		return "OUT"
	}
	return "IN"
}

func (s *Store) insertLedger(ctx context.Context, tx *sql.Tx, k ledgerKey, f ledgerFacts, id string, rev int, direction string, amount int64,
	count int, reverses *string, until string) error {
	kd := ledgerKinds[k.kind]
	var category *string
	if kd.category != "" {
		category = &kd.category
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO ledger_feed (id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint,
		text, count, msg_id, pmt_inf_id, end_to_end_id, reverses, src, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, 'IDEELL', ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		id, rev, kd.kind, k.date, direction, amount, accountHint(k.src), category,
		ledgerText(k, f.collected, count, reverses != nil), count, f.ref.msgID, f.ref.pmtInfID, f.ref.endToEndID, reverses, k.src, until)
	if err != nil {
		return fmt.Errorf("store: ledger entry: %w", err)
	}
	return nil
}

// newEpoch is a random epoch of 26 characters.
func newEpoch() string { return rand.Text() }

// ensureLedger starts the feed at the first start after migration 0009:
// in one transaction the epoch and an entry rev 1 per key of the rows
// there are, by day. Once the epoch is there it does nothing; a start
// that fails half-way leaves nothing behind.
func (s *Store) ensureLedger(ctx context.Context) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM ledger_state`).Scan(&n); err != nil {
			return fmt.Errorf("store: ledger state: %w", err)
		}
		if n > 0 {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO ledger_state (id, epoch) VALUES (1, ?)`, newEpoch()); err != nil {
			return fmt.Errorf("store: ledger state: %w", err)
		}
		keys, err := allLedgerKeys(ctx, tx)
		if err != nil {
			return err
		}
		return s.updateLedger(ctx, tx, keys)
	})
}

// allLedgerKeys returns the key of every booked collection, return, bank
// fee and payment by hand there is.
func allLedgerKeys(ctx context.Context, q querier) ([]ledgerKey, error) {
	var keys []ledgerKey
	for _, src := range []struct {
		kind  int
		query string
	}{
		{kindCollection, `SELECT collection_date, id FROM collections WHERE state = 'BOOKED'`},
		{kindReturn, `SELECT DISTINCT paid_on, collection_item_id FROM payments WHERE method = 'RETURN'`},
		{kindReturnFee, `SELECT due_on, substr(fee_type_id, 4) FROM charges WHERE fee_type_id GLOB 'rf:*' AND revision = 1 AND cancels_charge_id IS NULL`},
		{-1, `SELECT DISTINCT c.fee_type_id GLOB 'rf:*', p.method, p.paid_on FROM payments p JOIN charges c ON c.id = p.charge_id
			WHERE p.method IN ('TRANSFER', 'CASH', 'OTHER', 'REFUND')`},
	} {
		rows, err := q.QueryContext(ctx, src.query)
		if err != nil {
			return nil, fmt.Errorf("store: ledger keys: %w", err)
		}
		for rows.Next() {
			var k ledgerKey
			if src.kind >= 0 {
				k.kind = src.kind
				err = rows.Scan(&k.date, &k.src)
			} else {
				var fee bool
				var method, day string
				if err = rows.Scan(&fee, &method, &day); err == nil {
					feeType := ""
					if fee {
						feeType = returnFeePrefix
					}
					k, _ = paymentKey(feeType, method, day)
				}
			}
			if err != nil {
				rows.Close()
				return nil, fmt.Errorf("store: ledger keys: %w", err)
			}
			keys = append(keys, k)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return nil, fmt.Errorf("store: ledger keys: %w", err)
		}
	}
	return keys, nil
}

// BankRef are the SEPA identifiers of an entry of vos-ledger.v1.
type BankRef struct {
	MsgID      string `json:"msg_id,omitempty"`
	PmtInfID   string `json:"pmt_inf_id,omitempty"`
	EndToEndID string `json:"end_to_end_id,omitempty"`
}

// LedgerEntry is an entry of vos-ledger.v1.
type LedgerEntry struct {
	Seq          int64    `json:"seq"`
	ID           string   `json:"id"`
	Rev          int      `json:"rev"`
	Kind         string   `json:"kind"`
	Date         string   `json:"date"`
	Direction    string   `json:"direction"`
	AmountCents  int64    `json:"amount_cents"`
	AccountHint  string   `json:"account_hint"`
	AreaHint     *string  `json:"area_hint,omitempty"`
	CategoryHint *string  `json:"category_hint,omitempty"`
	Text         string   `json:"text"`
	Count        int      `json:"count"`
	BankRef      *BankRef `json:"bank_ref,omitempty"`
	Reverses     *string  `json:"reverses,omitempty"`
}

// LedgerPage is a page of the feed: the epoch, the highest seq there is
// (0 for an empty feed) and the entries after a seq.
type LedgerPage struct {
	Epoch   string
	Head    int64
	Entries []LedgerEntry
}

// Ledger returns at most limit entries with seq above after, ascending,
// read in one statement with epoch and head.
func (s *Store) Ledger(ctx context.Context, after int64, limit int) (LedgerPage, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT s.epoch, (SELECT coalesce(max(seq), 0) FROM ledger_feed),
		f.seq, f.id, f.rev, f.kind, f.date, f.direction, f.amount_cents, f.account_hint, f.area_hint, f.category_hint, f.text, f.count,
		f.msg_id, f.pmt_inf_id, f.end_to_end_id, f.reverses
		FROM ledger_state s LEFT JOIN (SELECT * FROM ledger_feed WHERE seq > ? ORDER BY seq LIMIT ?) f ON 1 = 1
		ORDER BY f.seq`, after, limit)
	if err != nil {
		return LedgerPage{}, fmt.Errorf("store: ledger: %w", err)
	}
	defer rows.Close()
	out := LedgerPage{Entries: []LedgerEntry{}}
	n := 0
	for rows.Next() {
		n++
		var seq, amount *int64
		var id, kind, date, direction, account, text, msg, pmt, e2e *string
		var rev, count *int
		var e LedgerEntry
		if err := rows.Scan(&out.Epoch, &out.Head, &seq, &id, &rev, &kind, &date, &direction, &amount, &account, &e.AreaHint, &e.CategoryHint,
			&text, &count, &msg, &pmt, &e2e, &e.Reverses); err != nil {
			return LedgerPage{}, fmt.Errorf("store: ledger: %w", err)
		}
		if seq == nil {
			continue
		}
		e.Seq, e.ID, e.Rev, e.Kind, e.Date, e.Direction, e.AmountCents, e.AccountHint, e.Text, e.Count =
			*seq, *id, *rev, *kind, *date, *direction, *amount, *account, *text, *count
		if msg != nil || pmt != nil || e2e != nil {
			e.BankRef = &BankRef{}
			for _, v := range []struct {
				to   *string
				from *string
			}{{&e.BankRef.MsgID, msg}, {&e.BankRef.PmtInfID, pmt}, {&e.BankRef.EndToEndID, e2e}} {
				if v.from != nil {
					*v.to = *v.from
				}
			}
		}
		out.Entries = append(out.Entries, e)
	}
	if err := rows.Err(); err != nil {
		return LedgerPage{}, fmt.Errorf("store: ledger: %w", err)
	}
	if n == 0 {
		return LedgerPage{}, errors.New("store: ledger: no epoch")
	}
	return out, nil
}

// LedgerID is an entry of vos-ledger-ids.v1.
type LedgerID struct {
	Seq int64  `json:"seq"`
	ID  string `json:"id"`
	Rev int    `json:"rev"`
}

// LedgerIDsPage is a page of the IDs of a year.
type LedgerIDsPage struct {
	Epoch string
	IDs   []LedgerID
}

// LedgerIDs returns seq, id and rev of at most limit entries dated in
// year with seq above after, ascending.
func (s *Store) LedgerIDs(ctx context.Context, year int, after int64, limit int) (LedgerIDsPage, error) {
	y := fmt.Sprintf("%04d", year)
	rows, err := s.db.QueryContext(ctx, `SELECT s.epoch, f.seq, f.id, f.rev
		FROM ledger_state s LEFT JOIN (SELECT seq, id, rev FROM ledger_feed WHERE date BETWEEN ? AND ? AND seq > ? ORDER BY seq LIMIT ?) f ON 1 = 1
		ORDER BY f.seq`, y+"-01-01", y+"-12-31", after, limit)
	if err != nil {
		return LedgerIDsPage{}, fmt.Errorf("store: ledger ids: %w", err)
	}
	defer rows.Close()
	out := LedgerIDsPage{IDs: []LedgerID{}}
	n := 0
	for rows.Next() {
		n++
		var seq *int64
		var id *string
		var rev *int
		if err := rows.Scan(&out.Epoch, &seq, &id, &rev); err != nil {
			return LedgerIDsPage{}, fmt.Errorf("store: ledger ids: %w", err)
		}
		if seq != nil {
			out.IDs = append(out.IDs, LedgerID{Seq: *seq, ID: *id, Rev: *rev})
		}
	}
	if err := rows.Err(); err != nil {
		return LedgerIDsPage{}, fmt.Errorf("store: ledger ids: %w", err)
	}
	if n == 0 {
		return LedgerIDsPage{}, errors.New("store: ledger ids: no epoch")
	}
	return out, nil
}

// PurgeLedger deletes the entries past their period, by the earlier of
// the clock of the store and that of the database like PurgeCharges. It
// writes no revision: the cash book keeps its own copy.
func (s *Store) PurgeLedger(ctx context.Context) (int, error) {
	n, err := count(s.db.ExecContext(ctx, `DELETE FROM ledger_feed WHERE retain_until < min(?, date('now'))`,
		s.now().UTC().Format(dateLayout)))
	if err != nil {
		return 0, fmt.Errorf("store: purge ledger: %w", err)
	}
	return n, nil
}

// feedPayment brings the day total p of the charge c counts in up to date.
func (s *Store) feedPayment(ctx context.Context, tx *sql.Tx, c Charge, p Payment) error {
	k, ok := paymentKey(c.FeeTypeID, p.Method, p.PaidOn)
	if !ok {
		return nil
	}
	return s.updateLedger(ctx, tx, []ledgerKey{k})
}
