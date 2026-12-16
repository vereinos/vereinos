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
	"time"

	"github.com/vereinos/vereinos/modules/spenden/internal/exemption"
	"github.com/vereinos/vereinos/modules/spenden/internal/retention"
)

// The feed of booking suggestions for the cash book (S7, provides.ledger,
// vos-ledger.v1): per day, kind and payment method the total and number
// of money donations, and of the money paid back (cancellations
// RETURNED) on the day the return was entered. It names no donor, no
// donation and no earmark. It is written in the transaction of the event
// that changes a total, and never changed: a new total is a new rev of
// the same id, a total of zero an entry that reverses the last one.

// ledgerKind is a kind of provides.ledger and the donations it sums.
// Gifts in kind and waivers move no money and feed no kind (Prüfpunkt R9
// of the finance concept); a kind for them would be one more row here.
type ledgerKind struct {
	kind           string
	nameDe, nameEn string
	// donationKind is donations.kind of the donations summed.
	donationKind string
	// refund sums the cancellations RETURNED by the day they were
	// entered; otherwise the donations not cancelled for another reason
	// by the day received.
	refund    bool
	earmarked bool
}

var ledgerKinds = []ledgerKind{
	{"donations.free", "Geldspenden (ohne Zweckbindung)", "Donations (unrestricted)", KindMoney, false, false},
	{"donations.earmarked", "Geldspenden (zweckgebunden)", "Donations (earmarked)", KindMoney, false, true},
	{"donations.refund.free", "Rückzahlung Geldspenden (ohne Zweckbindung)", "Donation refunds (unrestricted)", KindMoney, true, false},
	{"donations.refund.earmarked", "Rückzahlung Geldspenden (zweckgebunden)", "Donation refunds (earmarked)", KindMoney, true, true},
}

// LedgerKind is a kind of provides.ledger as module.json lists it.
type LedgerKind struct {
	Kind     string
	Name     map[string]string
	Personal bool
}

// LedgerKinds returns the kinds of the feed. All are personal: a day
// with one donation shows its amount, and two consecutive revisions of a
// day show the amount of a donation entered or cancelled on its own
// (sdk/pflicht-endpunkte.md).
func LedgerKinds() []LedgerKind {
	out := make([]LedgerKind, len(ledgerKinds))
	for i, k := range ledgerKinds {
		out[i] = LedgerKind{Kind: k.kind, Name: map[string]string{"de": k.nameDe, "en": k.nameEn}, Personal: true}
	}
	return out
}

// kindOf returns the index in ledgerKinds of a donation of donationKind,
// or false if no kind sums it.
func kindOf(donationKind string, refund, earmarked bool) (int, bool) {
	for i, k := range ledgerKinds {
		if k.donationKind == donationKind && k.refund == refund && k.earmarked == earmarked {
			return i, true
		}
	}
	return 0, false
}

// methodText names the payment methods in the fixed texts of the feed.
var methodText = map[string]string{
	"TRANSFER":     "Überweisung",
	"DEBIT":        "Lastschrift",
	"CASH":         "bar",
	"BANK_DEPOSIT": "Bareinzahlung bei der Bank",
	"OTHER":        "sonstige Zahlart",
}

// accountHint is CASH for cash, BANK for anything else: OTHER is a
// suggestion the treasurer confirms in the inbox.
func accountHint(method string) string {
	if method == "CASH" {
		return "CASH"
	}
	return "BANK"
}

// ledgerText is the fixed German text of an entry, such as
// "Geldspenden, Überweisung, zweckgebunden, 3 Spenden". The text is not
// compared when a total is brought up to date, so changing it writes no
// revision.
func ledgerText(k ledgerKind, method string, count int, reversal bool) string {
	var b strings.Builder
	if reversal {
		b.WriteString("Storno: ")
	}
	if k.refund {
		b.WriteString("Rückzahlung ")
	}
	b.WriteString("Geldspenden, " + methodText[method] + ", ")
	if k.earmarked {
		b.WriteString("zweckgebunden")
	} else {
		b.WriteString("ohne Zweckbindung")
	}
	if count == 1 {
		b.WriteString(", 1 Spende")
	} else {
		fmt.Fprintf(&b, ", %d Spenden", count)
	}
	return b.String()
}

// maxLedgerRev is the highest rev of an id (vos-ledger.v1).
const maxLedgerRev = 1000

var berlin = mustBerlin()

func mustBerlin() *time.Location {
	loc, err := time.LoadLocation(exemption.Zone)
	if err != nil {
		panic("store: " + err.Error()) // exemption links time/tzdata in
	}
	return loc
}

// ledgerKey is what an entry sums: kind (index in ledgerKinds), day and
// payment method.
type ledgerKey struct {
	kind   int
	date   string
	method string
}

func compareKeys(a, b ledgerKey) int {
	return cmp.Or(strings.Compare(a.date, b.date), cmp.Compare(a.kind, b.kind), strings.Compare(a.method, b.method))
}

// donationKey is the key of the day total a donation counts in; false
// for a donation no kind sums.
func donationKey(d Donation) (ledgerKey, bool) {
	k, ok := kindOf(d.Kind, false, d.Earmark != nil)
	return ledgerKey{kind: k, date: d.ReceivedOn, method: d.Method}, ok
}

// refundKey is the key of the refunds of day a return of d counts in.
func refundKey(d Donation, day time.Time) (ledgerKey, bool) {
	k, ok := kindOf(d.Kind, true, d.Earmark != nil)
	return ledgerKey{kind: k, date: day.Format(time.DateOnly), method: d.Method}, ok
}

// dayBounds returns the times (as stored) at which day starts and the
// next one starts in Europe/Berlin.
func dayBounds(day string) (from, to string, err error) {
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		return "", "", fmt.Errorf("store: ledger day: %w", err)
	}
	start := time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, berlin)
	return formatTime(start), formatTime(start.AddDate(0, 0, 1)), nil
}

// ledgerTotal sums the donations of k as they are now.
func ledgerTotal(ctx context.Context, q querier, k ledgerKey) (sum int64, count int, err error) {
	kd := ledgerKinds[k.kind]
	if kd.refund {
		from, to, err := dayBounds(k.date)
		if err != nil {
			return 0, 0, err
		}
		err = q.QueryRowContext(ctx, `SELECT coalesce(sum(-amount_cents), 0), count(*) FROM donations
			WHERE kind = ? AND cancel_reason = 'RETURNED' AND created_at >= ? AND created_at < ? AND method = ? AND (earmark IS NOT NULL) = ?`,
			kd.donationKind, from, to, k.method, kd.earmarked).Scan(&sum, &count)
	} else {
		err = q.QueryRowContext(ctx, `SELECT coalesce(sum(o.amount_cents), 0), count(*) FROM donations o
			WHERE o.kind = ? AND o.cancels_id IS NULL AND o.received_on = ? AND o.method = ? AND (o.earmark IS NOT NULL) = ?
			AND NOT EXISTS (SELECT 1 FROM donations c WHERE c.cancels_id = o.id AND c.cancel_reason <> 'RETURNED')`,
			kd.donationKind, k.date, k.method, kd.earmarked).Scan(&sum, &count)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("store: ledger total: %w", err)
	}
	return sum, count, nil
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
		WHERE kind = ? AND date = ? AND method = ? ORDER BY seq DESC LIMIT 1`, ledgerKinds[k.kind].kind, k.date, k.method).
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
// transaction of the event that changed them: per key at most one new
// revision, or the reversal of the last entry when the total is zero.
// Keys whose period has ended get nothing: their entries are gone or
// about to go (PurgeLedger).
func (s *Store) updateLedger(ctx context.Context, tx *sql.Tx, keys []ledgerKey) error {
	keys = slices.Clone(keys)
	slices.SortFunc(keys, compareKeys)
	keys = slices.Compact(keys)
	today := s.Today()
	for _, k := range keys {
		day, err := time.Parse(time.DateOnly, k.date)
		if err != nil {
			return fmt.Errorf("store: ledger day: %w", err)
		}
		until := retention.LedgerRetainUntil(day)
		if until.Before(today) {
			continue
		}
		sum, count, err := ledgerTotal(ctx, tx, k)
		if err != nil {
			return err
		}
		last, ok, err := readLastEntry(ctx, tx, k)
		if err != nil {
			return err
		}
		have := ok && !last.reversal
		ins := func(id string, rev int, direction string, amount int64, n int, reverses *string) error {
			return s.insertLedger(ctx, tx, k, id, rev, direction, amount, n, reverses, until.Format(time.DateOnly))
		}
		in := "IN"
		if ledgerKinds[k.kind].refund {
			in = "OUT"
		}
		switch {
		case !have && count == 0, have && last.amount == sum && last.count == count:
		case count == 0:
			err = ins(s.newID(), 1, opposite(last.direction), last.amount, last.count, &last.id)
		case !have:
			err = ins(s.newID(), 1, in, sum, count, nil)
		case last.rev >= maxLedgerRev:
			// The id is full: reverse it and start again, so the cash book
			// never books both.
			if err = ins(s.newID(), 1, opposite(last.direction), last.amount, last.count, &last.id); err == nil {
				err = ins(s.newID(), 1, in, sum, count, nil)
			}
		default:
			err = ins(last.id, last.rev+1, in, sum, count, nil)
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

func (s *Store) insertLedger(ctx context.Context, tx *sql.Tx, k ledgerKey, id string, rev int, direction string, amount int64, count int,
	reverses *string, until string) error {
	kd := ledgerKinds[k.kind]
	var category *string
	if !kd.refund {
		c := "donations"
		category = &c
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO ledger_feed (id, rev, kind, date, direction, amount_cents, account_hint, area_hint, category_hint,
		text, count, reverses, method, earmarked, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?, 'IDEELL', ?, ?, ?, ?, ?, ?, ?)`,
		id, rev, kd.kind, k.date, direction, amount, accountHint(k.method), category,
		ledgerText(kd, k.method, count, reverses != nil), count, reverses, k.method, kd.earmarked, until)
	if err != nil {
		return fmt.Errorf("store: ledger entry: %w", err)
	}
	return nil
}

// newEpoch is a random epoch of 26 characters.
func newEpoch() string { return rand.Text() }

// ensureLedger starts the feed at the first start after migration 0009:
// in one transaction the epoch and an entry rev 1 per key of the
// donations there are, by day. Once the epoch is there it does nothing;
// a start that fails half-way leaves nothing behind.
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

// allLedgerKeys returns the key of every donation and return there is.
func allLedgerKeys(ctx context.Context, q querier) ([]ledgerKey, error) {
	var keys []ledgerKey
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT kind, received_on, method, earmark IS NOT NULL FROM donations WHERE cancels_id IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("store: ledger keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, day, method string
		var earmarked bool
		if err := rows.Scan(&kind, &day, &method, &earmarked); err != nil {
			return nil, fmt.Errorf("store: ledger keys: %w", err)
		}
		if k, ok := kindOf(kind, false, earmarked); ok {
			keys = append(keys, ledgerKey{kind: k, date: day, method: method})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: ledger keys: %w", err)
	}
	rows.Close()
	rows, err = q.QueryContext(ctx, `SELECT kind, created_at, method, earmark IS NOT NULL FROM donations WHERE cancel_reason = 'RETURNED'`)
	if err != nil {
		return nil, fmt.Errorf("store: ledger keys: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var kind, at, method string
		var earmarked bool
		if err := rows.Scan(&kind, &at, &method, &earmarked); err != nil {
			return nil, fmt.Errorf("store: ledger keys: %w", err)
		}
		t, err := time.Parse(timeLayout, at)
		if err != nil {
			return nil, fmt.Errorf("store: ledger keys: %w", err)
		}
		if k, ok := kindOf(kind, true, earmarked); ok {
			keys = append(keys, ledgerKey{kind: k, date: exemption.Today(t).Format(time.DateOnly), method: method})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: ledger keys: %w", err)
	}
	return keys, nil
}

// LedgerEntry is an entry of vos-ledger.v1.
type LedgerEntry struct {
	Seq          int64   `json:"seq"`
	ID           string  `json:"id"`
	Rev          int     `json:"rev"`
	Kind         string  `json:"kind"`
	Date         string  `json:"date"`
	Direction    string  `json:"direction"`
	AmountCents  int64   `json:"amount_cents"`
	AccountHint  string  `json:"account_hint"`
	AreaHint     *string `json:"area_hint,omitempty"`
	CategoryHint *string `json:"category_hint,omitempty"`
	Text         string  `json:"text"`
	Count        int     `json:"count"`
	Reverses     *string `json:"reverses,omitempty"`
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
		f.seq, f.id, f.rev, f.kind, f.date, f.direction, f.amount_cents, f.account_hint, f.area_hint, f.category_hint, f.text, f.count, f.reverses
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
		var id, kind, date, direction, account, text *string
		var rev, count *int
		var e LedgerEntry
		if err := rows.Scan(&out.Epoch, &out.Head, &seq, &id, &rev, &kind, &date, &direction, &amount, &account, &e.AreaHint, &e.CategoryHint,
			&text, &count, &e.Reverses); err != nil {
			return LedgerPage{}, fmt.Errorf("store: ledger: %w", err)
		}
		if seq == nil {
			continue
		}
		e.Seq, e.ID, e.Rev, e.Kind, e.Date, e.Direction, e.AmountCents, e.AccountHint, e.Text, e.Count =
			*seq, *id, *rev, *kind, *date, *direction, *amount, *account, *text, *count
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
// the day of the store and that of the database like PurgeDonations. It
// writes no revision: the cash book keeps its own copy.
func (s *Store) PurgeLedger(ctx context.Context) (int, error) {
	n, err := rowsAffected(s.db.ExecContext(ctx, `DELETE FROM ledger_feed WHERE retain_until < min(?, date('now'))`,
		s.Today().Format(time.DateOnly)))
	if err != nil {
		return 0, fmt.Errorf("store: purge ledger: %w", err)
	}
	return n, nil
}
