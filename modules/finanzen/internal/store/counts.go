package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Denominations are the 15 euro denominations in cents, highest first:
// the keys of the denominations of a count.
var Denominations = []int64{50000, 20000, 10000, 5000, 2000, 1000, 500, 200, 100, 50, 20, 10, 5, 2, 1}

// MaxPieces bounds the pieces of one denomination in a count.
const MaxPieces = 1_000_000

// The texts of the entries a count books. They are records of the club,
// not texts of the UI, so they are German only (Prüfpunkt R3).
const (
	TakingsText    = "Tageslosung"
	DifferenceText = "Kassendifferenz Zählung"
)

var (
	// ErrNotCash means the account of a count is no cash box.
	ErrNotCash = errors.New("store: not a cash box")
	// ErrTakingsNegative means the count of an open till is below its
	// balance: an expense, a withdrawal or the count is missing.
	ErrTakingsNegative = errors.New("store: takings negative")
	// ErrCountOrder means the day of a count lies before the last count
	// of the account.
	ErrCountOrder = errors.New("store: count order")
	// ErrCountChanged means the balance changed since the preview
	// (*CountChangedError has the current one).
	ErrCountChanged = errors.New("store: count changed")
)

// CountChangedError is ErrCountChanged with the current balance.
type CountChangedError struct{ BookCents int64 }

func (e *CountChangedError) Error() string { return "store: count changed" }

// Is makes errors.Is(err, ErrCountChanged) true.
func (e *CountChangedError) Is(target error) bool { return target == ErrCountChanged }

// CountPreview is the balance of a cash box at the end of Day as the
// cash book has it: the opening balance of the year plus every entry up
// to Day. A reversal lessens the side of its original.
type CountPreview struct {
	AccountID        string  `json:"account_id"`
	Mode             string  `json:"mode"`
	Day              string  `json:"day"`
	OpeningCents     int64   `json:"opening_cents"`
	InCents          int64   `json:"in_cents"`
	TakingsCents     int64   `json:"takings_cents"`
	OutCents         int64   `json:"out_cents"`
	TransferInCents  int64   `json:"transfer_in_cents"`
	TransferOutCents int64   `json:"transfer_out_cents"`
	BookCents        int64   `json:"book_cents"`
	LastCountedOn    *string `json:"last_counted_on"`
	Denominations    []int64 `json:"denominations"`
}

// CountInput is a count to save. BookCents is the balance of the preview
// the counter saw; Lines and Reason only when the count books a
// difference.
type CountInput struct {
	CountedOn     string
	Denominations map[string]int64
	BookCents     int64
	Lines         []NewLine
	Reason        *string
}

// CountEntry is the entry a count booked.
type CountEntry struct {
	ID    string `json:"id"`
	DocNo string `json:"doc_no"`
	Kind  string `json:"kind"`
}

// Count is a saved count. counted_by_sub is not shown.
type Count struct {
	ID            string           `json:"id"`
	AccountID     string           `json:"account_id"`
	Year          int              `json:"-"`
	CountedOn     string           `json:"counted_on"`
	Mode          string           `json:"mode"`
	Denominations map[string]int64 `json:"denominations"`
	CountedCents  int64            `json:"counted_cents"`
	BookCents     int64            `json:"book_cents"`
	DiffCents     int64            `json:"diff_cents"`
	// AfterSeq is the chain_seq of the last entry of the year before the
	// count: the entries it saw.
	AfterSeq  int         `json:"-"`
	Entry     *CountEntry `json:"entry"`
	Reason    *string     `json:"reason"`
	CreatedAt string      `json:"created_at"`
	Hash      string      `json:"hash"`
}

// sides sums entries by the side of their original: a reversal counts
// negative on the side of the entry it reverses.
type sides struct{ In, Takings, Out, TransferIn, TransferOut int64 }

func (s *sides) add(side string, cents int64) {
	switch side {
	case KindIn:
		s.In += cents
	case KindTakings:
		s.Takings += cents
	case KindOut:
		s.Out += cents
	case KindTransferIn:
		s.TransferIn += cents
	case KindTransferOut:
		s.TransferOut += cents
	}
}

func (s sides) balance(opening int64) int64 {
	return opening + s.In + s.Takings + s.TransferIn - s.Out - s.TransferOut
}

// sideSums sums the entries of account in year matching where (on alias
// e) by side.
func sideSums(ctx context.Context, q querier, account string, year int, where string, args ...any) (sides, error) {
	rows, err := q.QueryContext(ctx, `SELECT coalesce(o.kind, e.kind), sum(CASE WHEN e.reverses_id IS NULL THEN e.amount_cents ELSE -e.amount_cents END)
		FROM entries e LEFT JOIN entries o ON o.id = e.reverses_id
		WHERE e.account_id = ? AND e.year = ? `+where+` GROUP BY 1`, append([]any{account, year}, args...)...)
	if err != nil {
		return sides{}, fmt.Errorf("store: count sums: %w", err)
	}
	defer rows.Close()
	var out sides
	for rows.Next() {
		var side string
		var cents int64
		if err := rows.Scan(&side, &cents); err != nil {
			return sides{}, fmt.Errorf("store: count sums: %w", err)
		}
		out.add(side, cents)
	}
	if err := rows.Err(); err != nil {
		return sides{}, fmt.Errorf("store: count sums: %w", err)
	}
	return out, nil
}

// openingOf is the opening balance of account in year, 0 without one.
func openingOf(ctx context.Context, q querier, account string, year int) (int64, error) {
	var cents int64
	err := q.QueryRowContext(ctx, `SELECT amount_cents FROM opening_balances WHERE account_id = ? AND year = ?`, account, year).Scan(&cents)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return 0, fmt.Errorf("store: opening: %w", err)
	}
	return cents, nil
}

// cashAccount reads the account id: ErrNotFound, ErrNotCash for a bank
// account.
func cashAccount(ctx context.Context, q querier, id string) (Account, error) {
	a, err := readAccount(ctx, q, id)
	if err != nil {
		return Account{}, err
	}
	if a.Kind != KindCash || a.CashMode == nil {
		return Account{}, ErrNotCash
	}
	return a, nil
}

// preview is CountPreview in q.
func (s *Store) preview(ctx context.Context, q querier, accountID, day string) (CountPreview, error) {
	d, ok := parseDay(day)
	if !ok || d.After(s.Today()) {
		return CountPreview{}, invalid("day")
	}
	a, err := cashAccount(ctx, q, accountID)
	if err != nil {
		return CountPreview{}, err
	}
	if _, err := yearState(ctx, q, d.Year()); err != nil {
		return CountPreview{}, err
	}
	opening, err := openingOf(ctx, q, accountID, d.Year())
	if err != nil {
		return CountPreview{}, err
	}
	sum, err := sideSums(ctx, q, accountID, d.Year(), `AND e.booked_on <= ?`, day)
	if err != nil {
		return CountPreview{}, err
	}
	p := CountPreview{AccountID: a.ID, Mode: *a.CashMode, Day: day, OpeningCents: opening, InCents: sum.In, TakingsCents: sum.Takings,
		OutCents: sum.Out, TransferInCents: sum.TransferIn, TransferOutCents: sum.TransferOut, BookCents: sum.balance(opening),
		Denominations: Denominations}
	if err := q.QueryRowContext(ctx, `SELECT max(counted_on) FROM cash_counts WHERE account_id = ?`, accountID).Scan(&p.LastCountedOn); err != nil {
		return CountPreview{}, fmt.Errorf("store: last count: %w", err)
	}
	return p, nil
}

// CountPreview returns the balance of the cash box accountID at the end
// of day (not in the future, in a fiscal year), for a count.
func (s *Store) CountPreview(ctx context.Context, accountID, day string) (CountPreview, error) {
	var out CountPreview
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.preview(ctx, tx, accountID, day)
		return err
	})
	if err != nil {
		return CountPreview{}, err
	}
	return out, nil
}

// denominationsJSON checks the pieces per denomination and returns them
// as JSON object with every denomination, highest first, and their sum.
func denominationsJSON(in map[string]int64) (string, int64, error) {
	if in == nil {
		return "", 0, invalid("denominations")
	}
	known := map[string]bool{}
	for _, d := range Denominations {
		known[strconv.FormatInt(d, 10)] = true
	}
	for k, n := range in {
		if !known[k] || n < 0 || n > MaxPieces {
			return "", 0, invalid("denominations")
		}
	}
	var b strings.Builder
	var total int64
	b.WriteByte('{')
	for i, d := range Denominations {
		k := strconv.FormatInt(d, 10)
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%q:%d", k, in[k])
		total += d * in[k]
	}
	b.WriteByte('}')
	if total > MaxEntryCents {
		return "", 0, invalid("denominations")
	}
	return b.String(), total, nil
}

// dayDE writes an ISO day as TT.MM.JJJJ.
func dayDE(d time.Time) string { return d.Format("02.01.2006") }

// checkDayCounted is ErrDayCounted for a booking on day on account when an
// open till was counted on a later day: the counted days are closed (R3-g).
func checkDayCounted(ctx context.Context, q querier, account, day string) error {
	var counted bool
	err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cash_counts WHERE account_id = ? AND mode = ? AND counted_on > ?)`,
		account, CashOpenTill, day).Scan(&counted)
	if err != nil {
		return fmt.Errorf("store: day counted: %w", err)
	}
	if counted {
		return ErrDayCounted
	}
	return nil
}

// SaveCount saves the count in of the cash box accountID as sub in one
// immediate transaction. An open till books a positive difference as
// TAKINGS with the lines of in (a negative one is ErrTakingsNegative); a
// ledger box books a difference as IN or OUT with reason and lines. The
// entry goes the way of every booking (number, chain, late, cash box
// not below 0) with source COUNT. It writes COUNT_SAVED. With four eyes
// on (read in the same transaction) a count of a ledger box with a
// difference changes nothing and answers ErrFourEyes:
// RequestCountDifference asks for it then (F4d-vii).
func (s *Store) SaveCount(ctx context.Context, accountID string, in CountInput, sub string) (Count, error) {
	var out Count
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.saveCount(ctx, tx, accountID, in, sub, true)
		return err
	})
	if err != nil {
		return Count{}, err
	}
	return out, nil
}

// saveCount is the effect of SaveCount in tx; gated asks four eyes
// before a difference of a ledger box is booked.
func (s *Store) saveCount(ctx context.Context, tx *sql.Tx, accountID string, in CountInput, sub string, gated bool) (Count, error) {
	denoms, counted, err := denominationsJSON(in.Denominations)
	if err != nil {
		return Count{}, err
	}
	day, ok := parseDay(in.CountedOn)
	if !ok || day.After(s.Today()) {
		return Count{}, invalid("counted_on")
	}
	var reason *string
	if in.Reason != nil {
		r, ok := text(*in.Reason, 1, MaxEntryText)
		if !ok {
			return Count{}, invalid("reason")
		}
		reason = &r
	}
	if err := s.checkRestore(ctx, tx); err != nil {
		return Count{}, err
	}
	a, err := cashAccount(ctx, tx, accountID)
	if err != nil {
		return Count{}, err
	}
	if !a.Active {
		return Count{}, ErrAccountInactive
	}
	if err := checkYear(ctx, tx, day.Year()); err != nil {
		return Count{}, err
	}
	p, err := s.preview(ctx, tx, accountID, in.CountedOn)
	if err != nil {
		return Count{}, err
	}
	if p.LastCountedOn != nil && in.CountedOn < *p.LastCountedOn {
		return Count{}, ErrCountOrder
	}
	if p.BookCents != in.BookCents {
		return Count{}, &CountChangedError{BookCents: p.BookCents}
	}
	diff := counted - p.BookCents
	var ne *NewEntry
	detail := DetailNoEntry
	switch {
	case p.Mode == CashOpenTill && diff < 0:
		return Count{}, ErrTakingsNegative
	case p.Mode == CashOpenTill && reason != nil:
		return Count{}, invalid("reason")
	case p.Mode == CashOpenTill && diff > 0:
		ne = &NewEntry{Kind: BookTakings, Text: TakingsText + " " + dayDE(day)}
		detail = DetailTakings
	case diff != 0:
		if reason == nil {
			return Count{}, invalid("reason")
		}
		if gated {
			on, err := fourEyes(ctx, tx)
			if err != nil {
				return Count{}, err
			}
			if on {
				return Count{}, ErrFourEyes
			}
		}
		ne = &NewEntry{Kind: BookIn, Text: DifferenceText + " " + dayDE(day)}
		if diff < 0 {
			ne.Kind = BookOut
		}
		detail = DetailDifference
	case reason != nil:
		return Count{}, invalid("reason")
	}
	c := Count{ID: s.newID(), AccountID: accountID, Year: day.Year(), CountedOn: in.CountedOn, Mode: p.Mode, CountedCents: counted,
		BookCents: p.BookCents, DiffCents: diff, Reason: reason, CreatedAt: formatTime(s.now())}
	if c.AfterSeq, _, err = chainTail(ctx, tx, c.Year); err != nil {
		return Count{}, err
	}
	if ne == nil {
		if len(in.Lines) > 0 {
			return Count{}, invalid("lines")
		}
	} else {
		total, err := linesTotal(in.Lines)
		if err != nil {
			return Count{}, err
		}
		if total != max(diff, -diff) {
			return Count{}, invalid("lines")
		}
		ne.AccountID, ne.BookedOn, ne.Lines = accountID, in.CountedOn, in.Lines
		entries, err := s.book(ctx, tx, []NewEntry{*ne}, Source{Kind: SourceCount}, sub)
		if err != nil {
			return Count{}, err
		}
		e := entries[0]
		c.Entry = &CountEntry{ID: e.ID, DocNo: e.DocNo, Kind: e.Kind}
	}
	c.Hash = countHash(c, denoms)
	var entryID *string
	if c.Entry != nil {
		entryID = &c.Entry.ID
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO cash_counts (id, account_id, year, counted_on, mode, denominations, counted_cents, book_cents,
			diff_cents, after_seq, entry_id, reason, counted_by_sub, created_at, hash, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.AccountID, c.Year, c.CountedOn, c.Mode, denoms, c.CountedCents, c.BookCents, c.DiffCents, c.AfterSeq, entryID, c.Reason,
		nullable(sub), c.CreatedAt, c.Hash, retention.RecordRetainUntil(c.Year).Format(time.DateOnly))
	if err != nil {
		return Count{}, fmt.Errorf("store: save count: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditCountSaved, c.ID, detail); err != nil {
		return Count{}, err
	}
	if err := json.Unmarshal([]byte(denoms), &c.Denominations); err != nil {
		return Count{}, fmt.Errorf("store: save count: %w", err)
	}
	return c, nil
}

// countRecord is what the hash of a count covers, in this order;
// counted_by_sub and retain_until are not in it, as with entries.
type countRecord struct {
	V             int             `json:"v"`
	ID            string          `json:"id"`
	AccountID     string          `json:"account_id"`
	Year          int             `json:"year"`
	CountedOn     string          `json:"counted_on"`
	Mode          string          `json:"mode"`
	Denominations json.RawMessage `json:"denominations"`
	CountedCents  int64           `json:"counted_cents"`
	BookCents     int64           `json:"book_cents"`
	DiffCents     int64           `json:"diff_cents"`
	AfterSeq      int             `json:"after_seq"`
	EntryID       *string         `json:"entry_id"`
	Reason        *string         `json:"reason"`
	CreatedAt     string          `json:"created_at"`
}

// countHash is SHA-256 of a fixed prefix and the JSON of countRecord;
// denoms is the stored JSON of the denominations.
func countHash(c Count, denoms string) string {
	r := countRecord{V: 1, ID: c.ID, AccountID: c.AccountID, Year: c.Year, CountedOn: c.CountedOn, Mode: c.Mode,
		Denominations: json.RawMessage(denoms), CountedCents: c.CountedCents, BookCents: c.BookCents, DiffCents: c.DiffCents,
		AfterSeq: c.AfterSeq, Reason: c.Reason, CreatedAt: c.CreatedAt}
	if c.Entry != nil {
		r.EntryID = &c.Entry.ID
	}
	body, err := json.Marshal(r)
	if err != nil {
		panic("store: count record: " + err.Error()) // strings, ints and valid JSON only
	}
	sum := sha256.Sum256(append([]byte("vereinos finanzen cash count v1\n"), body...))
	return hex.EncodeToString(sum[:])
}

const countColumns = `c.id, c.account_id, c.year, c.counted_on, c.mode, c.denominations, c.counted_cents, c.book_cents, c.diff_cents,
	c.after_seq, c.entry_id, e.doc_no, e.kind, c.reason, c.created_at, c.hash`

// queryCounts returns the counts matching where (on alias c) in its order.
func queryCounts(ctx context.Context, q querier, where string, args ...any) ([]Count, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+countColumns+` FROM cash_counts c LEFT JOIN entries e ON e.id = c.entry_id `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("store: counts: %w", err)
	}
	defer rows.Close()
	out := []Count{}
	for rows.Next() {
		var c Count
		var denoms string
		var entryID, docNo, kind *string
		if err := rows.Scan(&c.ID, &c.AccountID, &c.Year, &c.CountedOn, &c.Mode, &denoms, &c.CountedCents, &c.BookCents, &c.DiffCents,
			&c.AfterSeq, &entryID, &docNo, &kind, &c.Reason, &c.CreatedAt, &c.Hash); err != nil {
			return nil, fmt.Errorf("store: counts: %w", err)
		}
		if err := json.Unmarshal([]byte(denoms), &c.Denominations); err != nil {
			return nil, fmt.Errorf("store: counts: %w", err)
		}
		if entryID != nil && docNo != nil && kind != nil {
			c.Entry = &CountEntry{ID: *entryID, DocNo: *docNo, Kind: *kind}
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: counts: %w", err)
	}
	return out, nil
}

// Counts returns the counts of the cash box accountID in year, newest
// first. A year that is no fiscal year is ErrYearNotFound.
func (s *Store) Counts(ctx context.Context, accountID string, year int) ([]Count, error) {
	var out []Count
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := cashAccount(ctx, tx, accountID); err != nil {
			return err
		}
		if _, err := yearState(ctx, tx, year); err != nil {
			return err
		}
		var err error
		out, err = queryCounts(ctx, tx, `WHERE c.account_id = ? AND c.year = ? ORDER BY c.counted_on DESC, c.created_at DESC, c.rowid DESC`, accountID, year)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// readCount reads the count id of the account accountID; one of another
// account is ErrNotFound.
func readCount(ctx context.Context, q querier, accountID, id string) (Count, error) {
	list, err := queryCounts(ctx, q, `WHERE c.id = ? AND c.account_id = ?`, id, accountID)
	if err != nil {
		return Count{}, err
	}
	if len(list) == 0 {
		return Count{}, ErrNotFound
	}
	return list[0], nil
}

// Count returns the count id of the cash box accountID.
func (s *Store) Count(ctx context.Context, accountID, id string) (Count, error) {
	return readCount(ctx, s.db, accountID, id)
}

// CountItem is an entry of the counted day in a CountReport: a reversal
// has the negative amount on the side of its original.
type CountItem struct {
	DocNo       string
	Text        string
	AmountCents int64
}

// CountReport is what the report of a count shows: the count, its
// account and the retrograde calculation of its day from the entries the
// count saw (Kassenbericht Tag, R3-c):
//
//	counted + Expenses + Withdrawals − Deposits − OtherIncome
//	− TakingsBefore − DayOpening = Count.DiffCents
type CountReport struct {
	Count       Count
	AccountCode string
	AccountName string
	// DayOpeningCents is the balance at the end of the day before.
	DayOpeningCents int64
	// Expenses are the OUT entries of the day, one by one.
	Expenses []CountItem
	// Withdrawals are TRANSFER_OUT, Deposits TRANSFER_IN, OtherIncome IN
	// and TakingsBefore the TAKINGS booked on the day before the count.
	WithdrawalsCents, DepositsCents, OtherIncomeCents, TakingsBeforeCents int64
	// EntryCents is the amount of the entry of the count, 0 without one.
	EntryCents int64
}

// errReportMismatch means the entries of a count do not give its
// difference: the data were changed outside the module.
var errReportMismatch = errors.New("store: count report does not add up")

// CountReportData returns the report of the count id of the cash box
// accountID.
func (s *Store) CountReportData(ctx context.Context, accountID, id string) (CountReport, error) {
	var out CountReport
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		c, err := readCount(ctx, tx, accountID, id)
		if err != nil {
			return err
		}
		a, err := readAccount(ctx, tx, accountID)
		if err != nil {
			return err
		}
		out = CountReport{Count: c, AccountCode: a.Code, AccountName: a.Name, Expenses: []CountItem{}}
		if c.Entry != nil {
			out.EntryCents = max(c.DiffCents, -c.DiffCents)
		}
		opening, err := openingOf(ctx, tx, accountID, c.Year)
		if err != nil {
			return err
		}
		before, err := sideSums(ctx, tx, accountID, c.Year, `AND e.booked_on < ? AND e.chain_seq <= ?`, c.CountedOn, c.AfterSeq)
		if err != nil {
			return err
		}
		// A carry correction booked after the count changed the opening
		// balance by its own amount (F4a-iii): the count saw the opening
		// balance before it.
		var shift int64
		err = tx.QueryRowContext(ctx, `SELECT coalesce(sum(c.from_cents - c.to_cents), 0) FROM carry_corrections c
			JOIN entries e ON e.id = c.entry_id WHERE e.account_id = ? AND e.year = ? AND e.chain_seq > ?`, accountID, c.Year, c.AfterSeq).Scan(&shift)
		if err != nil {
			return fmt.Errorf("store: count report: %w", err)
		}
		out.DayOpeningCents = before.balance(opening + shift)
		rows, err := tx.QueryContext(ctx, `SELECT e.doc_no, e.text, coalesce(o.kind, e.kind),
				CASE WHEN e.reverses_id IS NULL THEN e.amount_cents ELSE -e.amount_cents END
			FROM entries e LEFT JOIN entries o ON o.id = e.reverses_id
			WHERE e.account_id = ? AND e.year = ? AND e.booked_on = ? AND e.chain_seq <= ? ORDER BY e.chain_seq`,
			accountID, c.Year, c.CountedOn, c.AfterSeq)
		if err != nil {
			return fmt.Errorf("store: count report: %w", err)
		}
		defer rows.Close()
		var day sides
		for rows.Next() {
			var it CountItem
			var side string
			if err := rows.Scan(&it.DocNo, &it.Text, &side, &it.AmountCents); err != nil {
				return fmt.Errorf("store: count report: %w", err)
			}
			day.add(side, it.AmountCents)
			if side == KindOut {
				out.Expenses = append(out.Expenses, it)
			}
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: count report: %w", err)
		}
		out.WithdrawalsCents, out.DepositsCents, out.OtherIncomeCents, out.TakingsBeforeCents = day.TransferOut, day.TransferIn, day.In, day.Takings
		if c.CountedCents+day.Out+day.TransferOut-day.TransferIn-day.In-day.Takings-out.DayOpeningCents != c.DiffCents {
			return errReportMismatch
		}
		return nil
	})
	if err != nil {
		return CountReport{}, err
	}
	return out, nil
}

// CountsBy reports whether sub saved any count that is still kept:
// /vos/erase names cash_counts in retained then.
func (s *Store) CountsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM cash_counts WHERE counted_by_sub = ?)`, sub).Scan(&found); err != nil {
		return false, fmt.Errorf("store: counts by: %w", err)
	}
	return found, nil
}
