package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The kinds of a booking request (NewEntry.Kind).
const (
	BookIn       = "IN"
	BookOut      = "OUT"
	BookTransfer = "TRANSFER"
	// BookTakings is the takings of a count (SaveCount), never a request
	// of POST /api/entries.
	BookTakings = "TAKINGS"
)

// The kinds of an entry. TAKINGS comes with the daily count (F3a).
const (
	KindIn          = "IN"
	KindOut         = "OUT"
	KindTransferOut = "TRANSFER_OUT"
	KindTransferIn  = "TRANSFER_IN"
	KindTakings     = "TAKINGS"
)

// The sources of an entry; LEDGER (SourceLedger) comes with F8-ii, BANK
// with F7a.
const (
	SourceManual = "MANUAL"
	SourceImport = "IMPORT"
	// SourceCount: the difference of a count (SaveCount).
	SourceCount = "COUNT"
)

const (
	// MaxLines bounds the lines of an income or expense.
	MaxLines = 20
	// MaxEntryCents bounds the amount of an entry and of each line.
	MaxEntryCents = 100_000_000_000
	// MaxBatch bounds the entries of one BookEntries.
	MaxBatch = 5000
	// MaxEntryText bounds text and reason in characters.
	MaxEntryText = 140
	// MaxListLimit bounds a page of Entries.
	MaxListLimit = 500
	// MaxNumber bounds the number of an entry and a floor of AckRestore
	// (as MaxSeq of spenden; number_floors checks it too).
	MaxNumber = 999_999
)

var (
	// ErrUnknownAccount means the account of a booking does not exist.
	ErrUnknownAccount = errors.New("store: unknown account")
	// ErrAccountInactive means the account of a booking is deactivated.
	ErrAccountInactive = errors.New("store: account inactive")
	// ErrYearNotOpen means the year of booked_on is no fiscal year.
	ErrYearNotOpen = errors.New("store: year not open")
	// ErrYearClosed means the fiscal year is closed.
	ErrYearClosed = errors.New("store: year closed")
	// ErrIsReversal means the entry to reverse is a reversal itself.
	ErrIsReversal = errors.New("store: entry is a reversal")
	// ErrAlreadyReversed means the entry has a reversal already.
	ErrAlreadyReversed = errors.New("store: entry already reversed")
	// ErrCashBoxClosed means the entry to reverse, or the other half of
	// its transfer, lies on a closed (inactive) cash box: nothing is
	// booked there, a reversal neither, until the box is active again.
	ErrCashBoxClosed = errors.New("store: cash box closed")
	// ErrCashNegative means a cash box would end a day below 0
	// (*CashNegativeError names account and day).
	ErrCashNegative = errors.New("store: cash box negative")
	// ErrRestoreUnconfirmed means the data were restored from a backup
	// and nobody has confirmed the next numbers yet (AckRestore).
	ErrRestoreUnconfirmed = errors.New("store: restore unconfirmed")
	// ErrDayCounted means a booking or reversal on an open till before the
	// last day it was counted (F3a).
	ErrDayCounted = errors.New("store: day counted")
)

// CashNegativeError is ErrCashNegative for the cash box AccountID, whose
// balance at the end of Day is below 0 first.
type CashNegativeError struct {
	AccountID, Day string
}

func (e *CashNegativeError) Error() string { return "store: cash box negative on " + e.Day }

// Is makes errors.Is(err, ErrCashNegative) true.
func (e *CashNegativeError) Is(target error) bool { return target == ErrCashNegative }

// NewLine is a line of an income or expense to book.
type NewLine struct {
	Area         string
	CategoryID   string
	CostCenterID *string
	AmountCents  int64
}

// NewEntry is a booking: an income or expense with lines, or a transfer
// of AmountCents from AccountID to ToAccountID without lines.
type NewEntry struct {
	Kind        string // IN|OUT|TRANSFER; TAKINGS from SaveCount only
	AccountID   string
	ToAccountID *string
	BookedOn    string
	Text        string
	AmountCents int64 // TRANSFER only
	Lines       []NewLine
}

// Source says where a batch of bookings comes from.
type Source struct {
	Kind     string // MANUAL|IMPORT|COUNT; LEDGER from BookInbox only
	ImportID string // UUID, IMPORT only
	// LedgerRef and LineKey (may be empty) of the one entry of LEDGER.
	LedgerRef, LineKey string
}

// EntryError is the error of the booking at Index of a BookEntries.
type EntryError struct {
	Index int
	Err   error
}

func (e *EntryError) Error() string { return fmt.Sprintf("entry %d: %v", e.Index, e.Err) }

func (e *EntryError) Unwrap() error { return e.Err }

// Line is a line of an entry.
type Line struct {
	LineNo       int     `json:"line_no"`
	Area         string  `json:"area"`
	CategoryID   string  `json:"category_id"`
	CostCenterID *string `json:"cost_center_id"`
	AmountCents  int64   `json:"amount_cents"`
}

// Entry is a booked entry. created_by_sub is not shown.
type Entry struct {
	ID             string  `json:"id"`
	AccountID      string  `json:"account_id"`
	Year           int     `json:"year"`
	Number         int     `json:"number"`
	DocNo          string  `json:"doc_no"`
	ChainSeq       int     `json:"chain_seq"`
	BookedOn       string  `json:"booked_on"`
	Kind           string  `json:"kind"`
	AmountCents    int64   `json:"amount_cents"`
	Text           string  `json:"text"`
	TransferPairID *string `json:"transfer_pair_id"`
	// PairAccountID is the account of the other half of a transfer, nil
	// for any other entry; not in the hash chain. The API clears it when
	// the account lies outside the scope of the request.
	PairAccountID *string `json:"pair_account_id"`
	ReversesID    *string `json:"reverses_id"`
	ReversedByID  *string `json:"reversed_by_id"`
	Source        string  `json:"source"`
	ImportID      *string `json:"import_id"`
	LedgerRef     *string `json:"ledger_ref"`
	LineKey       *string `json:"line_key"`
	CreatedAt     string  `json:"created_at"`
	PrevHash      string  `json:"prev_hash"`
	Hash          string  `json:"hash"`
	RetainUntil   string  `json:"retain_until"`
	// Late: booked after the period of its account (Nachbuchung,
	// retention.Late); not in the hash chain, it follows from created_at,
	// booked_on, source and the kind of the account.
	Late  bool   `json:"late"`
	Lines []Line `json:"lines"`
	// CarryCorrection marks the entry of a carry correction (F4a-iii), nil
	// for any other; not in the hash chain.
	CarryCorrection *EntryCarry `json:"carry_correction"`
}

var uuidPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// parseDay parses an ISO day, nothing else.
func parseDay(v string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, v)
	return d, err == nil && d.Format(time.DateOnly) == v
}

// checkAccount checks that the account id exists and is active.
func checkAccount(ctx context.Context, q querier, id string) (Account, error) {
	a, err := readAccount(ctx, q, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return Account{}, ErrUnknownAccount
	case err != nil:
		return Account{}, err
	case !a.Active:
		return Account{}, ErrAccountInactive
	}
	return a, nil
}

// checkYear checks that year is an open fiscal year.
func checkYear(ctx context.Context, q querier, year int) error {
	state, err := yearState(ctx, q, year)
	switch {
	case errors.Is(err, ErrYearNotFound):
		return ErrYearNotOpen
	case err != nil:
		return err
	case state != YearOpen:
		return ErrYearClosed
	}
	return nil
}

// checkBooking checks e (text already trimmed) in the transaction q
// against the day today: first its form (ErrInvalid), then accounts,
// year, categories and cost centres.
func checkBooking(ctx context.Context, q querier, e NewEntry, today time.Time) error {
	if e.Kind != BookIn && e.Kind != BookOut && e.Kind != BookTransfer && e.Kind != BookTakings {
		return invalid("kind")
	}
	day, ok := parseDay(e.BookedOn)
	if !ok || day.After(today) {
		return invalid("booked_on")
	}
	if _, ok := text(e.Text, 1, MaxEntryText); !ok {
		return invalid("text")
	}
	if e.Kind == BookTransfer {
		if len(e.Lines) > 0 {
			return invalid("lines")
		}
		if e.AmountCents < 1 || e.AmountCents > MaxEntryCents {
			return invalid("amount_cents")
		}
		if e.ToAccountID == nil || *e.ToAccountID == e.AccountID {
			return invalid("to_account_id")
		}
	} else {
		if e.ToAccountID != nil {
			return invalid("to_account_id")
		}
		if e.AmountCents != 0 {
			return invalid("amount_cents")
		}
		if _, err := linesTotal(e.Lines); err != nil {
			return err
		}
	}
	if _, err := checkAccount(ctx, q, e.AccountID); err != nil {
		return err
	}
	if e.ToAccountID != nil {
		if _, err := checkAccount(ctx, q, *e.ToAccountID); err != nil {
			return err
		}
	}
	if err := checkYear(ctx, q, day.Year()); err != nil {
		return err
	}
	dir := e.Kind
	if dir == BookTakings {
		dir = DirIn
	}
	for _, l := range e.Lines {
		if _, err := checkCategory(ctx, q, l.CategoryID, dir); err != nil {
			return err
		}
		if l.CostCenterID != nil {
			if _, err := checkCostCenter(ctx, q, *l.CostCenterID); err != nil {
				return err
			}
		}
	}
	return nil
}

// linesTotal checks the form of the lines of an income or expense and
// returns their sum.
func linesTotal(lines []NewLine) (int64, error) {
	if len(lines) < 1 || len(lines) > MaxLines {
		return 0, invalid("lines")
	}
	var total int64
	for _, l := range lines {
		if !slices.Contains(Areas, l.Area) {
			return 0, invalid("area")
		}
		if l.CategoryID == "" {
			return 0, invalid("category_id")
		}
		if l.CostCenterID != nil && *l.CostCenterID == "" {
			return 0, invalid("cost_center_id")
		}
		if l.AmountCents < 1 || l.AmountCents > MaxEntryCents || total > math.MaxInt64-l.AmountCents {
			return 0, invalid("amount_cents")
		}
		total += l.AmountCents
	}
	if total > MaxEntryCents {
		return 0, invalid("amount_cents")
	}
	return total, nil
}

// nextNumber is the next number of the account in year, in the immediate
// transaction of the booking: max(MAX(number)+1, MAX(floor)), so without
// gaps but after a restore (number_floors).
func nextNumber(ctx context.Context, q querier, accountID string, year int) (int, error) {
	var n int
	err := q.QueryRowContext(ctx, `SELECT max(
			coalesce((SELECT max(number) FROM entries WHERE account_id = ?1 AND year = ?2), 0) + 1,
			coalesce((SELECT max(floor) FROM number_floors WHERE account_id = ?1 AND year = ?2), 0))`, accountID, year).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: next number: %w", err)
	}
	if n > MaxNumber {
		return 0, invalid("number")
	}
	return n, nil
}

// insertEntry gives e its number, document number, place in the chain,
// times and hash, and writes it with its lines as sub.
func (s *Store) insertEntry(ctx context.Context, tx *sql.Tx, e *Entry, sub string) error {
	var code, kind string
	if err := tx.QueryRowContext(ctx, `SELECT code, kind FROM accounts WHERE id = ?`, e.AccountID).Scan(&code, &kind); err != nil {
		return fmt.Errorf("store: insert entry: %w", err)
	}
	day, _ := parseDay(e.BookedOn)
	now := s.now()
	e.Late = e.Source != SourceImport && retention.Late(day, retention.Today(now), kind == KindCash)
	e.Year = day.Year()
	n, err := nextNumber(ctx, tx, e.AccountID, e.Year)
	if err != nil {
		return err
	}
	seq, prev, err := chainTail(ctx, tx, e.Year)
	if err != nil {
		return err
	}
	e.ID = s.newID()
	e.Number = n
	e.DocNo = fmt.Sprintf("%s-%04d-%04d", code, e.Year, n)
	e.ChainSeq = seq + 1
	e.PrevHash = prev
	e.CreatedAt = formatTime(now)
	e.RetainUntil = retention.RecordRetainUntil(e.Year).Format(time.DateOnly)
	if e.Lines == nil {
		e.Lines = []Line{}
	}
	e.Hash = entryHash(*e)
	_, err = tx.ExecContext(ctx, `INSERT INTO entries (id, account_id, year, number, doc_no, chain_seq, booked_on, kind, amount_cents, text,
			transfer_pair_id, reverses_id, source, import_id, ledger_ref, line_key, created_by_sub, created_at, prev_hash, hash, retain_until, late)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.ID, e.AccountID, e.Year, e.Number, e.DocNo, e.ChainSeq, e.BookedOn, e.Kind, e.AmountCents, e.Text,
		e.TransferPairID, e.ReversesID, e.Source, e.ImportID, e.LedgerRef, e.LineKey, nullable(sub), e.CreatedAt, e.PrevHash, e.Hash, e.RetainUntil, e.Late)
	if err != nil {
		return fmt.Errorf("store: insert entry: %w", err)
	}
	for _, l := range e.Lines {
		_, err := tx.ExecContext(ctx, `INSERT INTO entry_lines (entry_id, line_no, area, category_id, cost_center_id, amount_cents) VALUES (?, ?, ?, ?, ?, ?)`,
			e.ID, l.LineNo, l.Area, l.CategoryID, l.CostCenterID, l.AmountCents)
		if err != nil {
			return fmt.Errorf("store: insert entry line: %w", err)
		}
	}
	return nil
}

// BookEntries books in as sub, all or nothing in one immediate
// transaction: at most MaxBatch bookings, a TRANSFER gives two entries
// (TRANSFER_OUT, TRANSFER_IN). It returns the entries in order. The error
// of a booking is an *EntryError with its index in in, also a cash box
// below 0 (*CashNegativeError); a restore not yet confirmed is
// ErrRestoreUnconfirmed. Each entry writes ENTRY_BOOKED with the kind of
// src as detail.
func (s *Store) BookEntries(ctx context.Context, in []NewEntry, src Source, sub string) ([]Entry, error) {
	if len(in) < 1 || len(in) > MaxBatch {
		return nil, invalid("entries")
	}
	if src.Kind == SourceLedger {
		return nil, invalid("source")
	}
	var out []Entry
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.book(ctx, tx, in, src, sub)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// book is BookEntries in tx.
func (s *Store) book(ctx context.Context, tx *sql.Tx, in []NewEntry, src Source, sub string) ([]Entry, error) {
	var importID *string
	detail := DetailManual
	switch {
	case src.Kind == SourceManual && src.ImportID == "":
	case src.Kind == SourceImport && uuidPattern.MatchString(src.ImportID):
		importID, detail = &src.ImportID, DetailImport
	case src.Kind == SourceCount && src.ImportID == "":
		detail = DetailCount
	case src.Kind == SourceLedger && src.ImportID == "" && src.LedgerRef != "" && len(in) == 1 && in[0].Kind != BookTransfer:
		detail = DetailLedger
	default:
		return nil, invalid("source")
	}
	if err := s.checkRestore(ctx, tx); err != nil {
		return nil, err
	}
	today := s.Today()
	var out []Entry
	// touched holds, per account and year, the inputs that book on it in
	// order: checkCash checks one year of one account at a time.
	type cashKey struct{ account, year string }
	touched := map[cashKey][]int{}
	for i, ne := range in {
		ne.Text = strings.TrimSpace(ne.Text)
		if ne.Kind == BookTakings && src.Kind != SourceCount {
			return nil, &EntryError{Index: i, Err: invalid("kind")}
		}
		if err := checkBooking(ctx, tx, ne, today); err != nil {
			return nil, &EntryError{Index: i, Err: err}
		}
		for _, account := range []*string{&ne.AccountID, ne.ToAccountID} {
			if account == nil {
				continue
			}
			if err := checkDayCounted(ctx, tx, *account, ne.BookedOn); err != nil {
				return nil, &EntryError{Index: i, Err: err}
			}
		}
		var entries []Entry
		base := Entry{BookedOn: ne.BookedOn, Text: ne.Text, Source: src.Kind, ImportID: importID}
		if src.Kind == SourceLedger {
			base.LedgerRef, base.LineKey = &src.LedgerRef, emptyNull(src.LineKey)
		}
		if ne.Kind == BookTransfer {
			pair := s.newID()
			from, to := base, base
			from.Kind, from.AccountID, from.AmountCents, from.TransferPairID = KindTransferOut, ne.AccountID, ne.AmountCents, &pair
			to.Kind, to.AccountID, to.AmountCents, to.TransferPairID = KindTransferIn, *ne.ToAccountID, ne.AmountCents, &pair
			from.PairAccountID, to.PairAccountID = &to.AccountID, &from.AccountID
			entries = []Entry{from, to}
		} else {
			e := base
			e.Kind, e.AccountID = ne.Kind, ne.AccountID
			e.AmountCents, _ = linesTotal(ne.Lines)
			for j, l := range ne.Lines {
				e.Lines = append(e.Lines, Line{LineNo: j + 1, Area: l.Area, CategoryID: l.CategoryID, CostCenterID: l.CostCenterID, AmountCents: l.AmountCents})
			}
			entries = []Entry{e}
		}
		for k := range entries {
			if err := s.insertEntry(ctx, tx, &entries[k], sub); err != nil {
				return nil, &EntryError{Index: i, Err: err}
			}
			if err := s.audit(ctx, tx, sub, AuditEntryBooked, entries[k].ID, detail); err != nil {
				return nil, err
			}
			key := cashKey{entries[k].AccountID, ne.BookedOn[:4]}
			touched[key] = append(touched[key], i)
		}
		out = append(out, entries...)
	}
	// The cash boxes are checked once, after the whole batch: the order
	// within a batch does not matter, only the balance of each day.
	first := -1
	var firstErr error
	keys := slices.SortedFunc(maps.Keys(touched), func(a, b cashKey) int {
		return cmp.Or(cmp.Compare(a.account, b.account), cmp.Compare(a.year, b.year))
	})
	for _, key := range keys {
		inputs := touched[key]
		from := in[inputs[0]].BookedOn
		for _, i := range inputs {
			from = min(from, in[i].BookedOn)
		}
		cn, err := checkCash(ctx, tx, key.account, from)
		if err != nil {
			return nil, err
		}
		if cn == nil {
			continue
		}
		for _, i := range inputs {
			if in[i].BookedOn <= cn.Day {
				if first < 0 || i < first {
					first, firstErr = i, cn
				}
				break
			}
		}
	}
	if first >= 0 {
		return nil, &EntryError{Index: first, Err: firstErr}
	}
	return out, nil
}

// counterKind is the kind of the reversal of kind.
func counterKind(kind string) string {
	switch kind {
	case KindIn:
		return KindOut
	case KindTransferOut:
		return KindTransferIn
	case KindTransferIn:
		return KindTransferOut
	case KindTakings: // an income
		return KindOut
	default: // OUT
		return KindIn
	}
}

// ReverseEntry reverses the entry id on bookedOn with reason as its text,
// as sub: the reversal has the counter kind, reverses_id and the lines of
// the original, copied without checking direction or active state. A
// half of a transfer reverses the pair (a new pair). bookedOn lies in
// the year of the original, not before it and not after today; an
// inactive bank account may be reversed on, a closed cash box not
// (ErrCashBoxClosed, checkReverse). It writes
// ENTRY_REVERSED for each reversal and returns them. With four eyes on
// it changes nothing and answers ErrFourEyes: RequestReverse asks for
// the reversal then.
func (s *Store) ReverseEntry(ctx context.Context, id, bookedOn, reason, sub string) ([]Entry, error) {
	reason, ok := text(reason, 1, MaxEntryText)
	if !ok {
		return nil, invalid("reason")
	}
	if _, ok := parseDay(bookedOn); !ok {
		return nil, invalid("booked_on")
	}
	var out []Entry
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		on, err := fourEyes(ctx, tx)
		if err != nil {
			return err
		}
		if on {
			return ErrFourEyes
		}
		out, err = s.reverse(ctx, tx, id, bookedOn, reason, sub)
		return err
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// checkReverse checks in tx that the entry id may be reversed on bookedOn
// (a valid day) and returns it with the other half of a transfer: no
// restore pending, the entry neither a reversal nor a carry correction
// nor reversed, no half on a closed cash box (ErrCashBoxClosed; the
// trigger entries_no_reverse_closed_cash is the second line), its year
// and that of bookedOn open, bookedOn in the year
// of the entry, not before it and not after today, no account counted
// on or after bookedOn.
func (s *Store) checkReverse(ctx context.Context, tx *sql.Tx, id, bookedOn string) ([]Entry, error) {
	day, _ := parseDay(bookedOn)
	if err := s.checkRestore(ctx, tx); err != nil {
		return nil, err
	}
	orig, err := readEntry(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	if orig.ReversesID != nil {
		return nil, ErrIsReversal
	}
	if orig.CarryCorrection != nil {
		return nil, ErrCarryCorrection
	}
	originals := []Entry{orig}
	if orig.TransferPairID != nil {
		list, err := queryEntries(ctx, tx, `WHERE e.transfer_pair_id = ? AND e.id <> ?`, *orig.TransferPairID, orig.ID)
		if err != nil {
			return nil, err
		}
		originals = append(originals, list...)
	}
	for _, o := range originals {
		if o.ReversedByID != nil {
			return nil, ErrAlreadyReversed
		}
	}
	for _, o := range originals {
		var closed bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM accounts WHERE id = ? AND kind = ? AND active = 0)`,
			o.AccountID, KindCash).Scan(&closed); err != nil {
			return nil, fmt.Errorf("store: reverse: %w", err)
		}
		if closed {
			return nil, ErrCashBoxClosed
		}
	}
	if err := checkYear(ctx, tx, orig.Year); err != nil {
		return nil, err
	}
	if err := checkYear(ctx, tx, day.Year()); err != nil {
		return nil, err
	}
	if day.Year() != orig.Year || bookedOn < orig.BookedOn || day.After(s.Today()) {
		return nil, invalid("booked_on")
	}
	for _, o := range originals {
		if err := checkDayCounted(ctx, tx, o.AccountID, bookedOn); err != nil {
			return nil, err
		}
	}
	return originals, nil
}

// reverse is ReverseEntry in tx without the switch of four eyes, reason
// already checked: the confirmation of an approval runs it too.
func (s *Store) reverse(ctx context.Context, tx *sql.Tx, id, bookedOn, reason, sub string) ([]Entry, error) {
	originals, err := s.checkReverse(ctx, tx, id, bookedOn)
	if err != nil {
		return nil, err
	}
	var pair *string
	if originals[0].TransferPairID != nil {
		p := s.newID()
		pair = &p
	}
	// The reversal of a pair books its TRANSFER_OUT first, as a transfer.
	slices.SortFunc(originals, func(a, b Entry) int {
		return strings.Compare(counterKind(b.Kind), counterKind(a.Kind))
	})
	var out []Entry
	for _, o := range originals {
		r := Entry{
			AccountID: o.AccountID, BookedOn: bookedOn, Kind: counterKind(o.Kind), AmountCents: o.AmountCents, Text: reason,
			TransferPairID: pair, ReversesID: &o.ID, Source: SourceManual, Lines: o.Lines,
		}
		if err := s.insertEntry(ctx, tx, &r, sub); err != nil {
			return nil, err
		}
		if err := s.audit(ctx, tx, sub, AuditEntryReversed, r.ID, DetailReversed); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	if pair != nil {
		a, b := out[0].AccountID, out[1].AccountID
		out[0].PairAccountID, out[1].PairAccountID = &b, &a
	}
	for _, r := range out {
		cn, err := checkCash(ctx, tx, r.AccountID, bookedOn)
		if err != nil {
			return nil, err
		}
		if cn != nil {
			return nil, cn
		}
	}
	return out, nil
}

const entryColumns = `e.id, e.account_id, e.year, e.number, e.doc_no, e.chain_seq, e.booked_on, e.kind, e.amount_cents, e.text,
	e.transfer_pair_id, p.account_id, e.reverses_id, r.id, e.source, e.import_id, e.ledger_ref, e.line_key, e.created_at, e.prev_hash, e.hash, e.retain_until, e.late,
	cc.year, cc.reason, cc.from_cents, cc.to_cents`

// queryEntries returns the entries matching where (on alias e) in its
// order, each with its lines, the id of its reversal and the account of
// the other half of a transfer (UNIQUE (transfer_pair_id, kind) indexes
// the join; a pair has exactly two halves).
func queryEntries(ctx context.Context, q querier, where string, args ...any) ([]Entry, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+entryColumns+` FROM entries e LEFT JOIN entries r ON r.reverses_id = e.id
		LEFT JOIN entries p ON p.transfer_pair_id = e.transfer_pair_id AND p.id <> e.id
		LEFT JOIN carry_corrections cc ON cc.entry_id = e.id `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("store: entries: %w", err)
	}
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var carryYear, carryFrom, carryTo *int64
		var carryReason *string
		if err := rows.Scan(&e.ID, &e.AccountID, &e.Year, &e.Number, &e.DocNo, &e.ChainSeq, &e.BookedOn, &e.Kind, &e.AmountCents, &e.Text,
			&e.TransferPairID, &e.PairAccountID, &e.ReversesID, &e.ReversedByID, &e.Source, &e.ImportID, &e.LedgerRef, &e.LineKey, &e.CreatedAt,
			&e.PrevHash, &e.Hash, &e.RetainUntil, &e.Late, &carryYear, &carryReason, &carryFrom, &carryTo); err != nil {
			rows.Close()
			return nil, fmt.Errorf("store: entries: %w", err)
		}
		if carryYear != nil && carryReason != nil && carryFrom != nil && carryTo != nil {
			e.CarryCorrection = &EntryCarry{ClosedYear: int(*carryYear), Reason: *carryReason, FromCents: *carryFrom, ToCents: *carryTo}
		}
		e.Lines = []Line{}
		out = append(out, e)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: entries: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: entries: %w", err)
	}
	for i := range out {
		if out[i].Lines, err = readLines(ctx, q, out[i].ID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func readLines(ctx context.Context, q querier, entryID string) ([]Line, error) {
	rows, err := q.QueryContext(ctx, `SELECT line_no, area, category_id, cost_center_id, amount_cents FROM entry_lines WHERE entry_id = ? ORDER BY line_no`, entryID)
	if err != nil {
		return nil, fmt.Errorf("store: entry lines: %w", err)
	}
	defer rows.Close()
	out := []Line{}
	for rows.Next() {
		var l Line
		if err := rows.Scan(&l.LineNo, &l.Area, &l.CategoryID, &l.CostCenterID, &l.AmountCents); err != nil {
			return nil, fmt.Errorf("store: entry lines: %w", err)
		}
		out = append(out, l)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: entry lines: %w", err)
	}
	return out, nil
}

func readEntry(ctx context.Context, q querier, id string) (Entry, error) {
	list, err := queryEntries(ctx, q, `WHERE e.id = ?`, id)
	if err != nil {
		return Entry{}, err
	}
	if len(list) == 0 {
		return Entry{}, ErrNotFound
	}
	return list[0], nil
}

// Entry returns the entry id.
func (s *Store) Entry(ctx context.Context, id string) (Entry, error) {
	return readEntry(ctx, s.db, id)
}

// Entries returns at most limit entries of the account in year with a
// number above after, by number; more tells whether there are further
// ones.
func (s *Store) Entries(ctx context.Context, accountID string, year, after, limit int) (list []Entry, more bool, err error) {
	if limit < 1 || limit > MaxListLimit || after < 0 {
		return nil, false, invalid("limit")
	}
	// Entries never change, so lines read after their entries still fit.
	list, err = queryEntries(ctx, s.db, `WHERE e.account_id = ? AND e.year = ? AND e.number > ? ORDER BY e.number LIMIT ?`,
		accountID, year, after, limit+1)
	if err != nil {
		return nil, false, err
	}
	if len(list) > limit {
		list, more = list[:limit], true
	}
	return list, more, nil
}
