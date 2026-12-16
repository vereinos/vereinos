package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The decisions of the ledger inbox (F8-ii, docs/finanzen-verfahren.md
// section 17): book a proposal, match it with an entry, ignore it, decide
// its conflict. Each decision is one immediate transaction; of two at
// once on the same row, one wins and the other finds it decided.

var (
	// ErrInboxDecided means the row is no longer NEW (its conflict is
	// decided already, for a conflict decision).
	ErrInboxDecided = errors.New("store: inbox row decided")
	// ErrInboxConflict means the row has a conflict not yet decided.
	ErrInboxConflict = errors.New("store: inbox row in conflict")
	// ErrConflictMismatch means the row has no conflict with the hash
	// named.
	ErrConflictMismatch = errors.New("store: conflict mismatch")
	// ErrUseMatch means the row is a reversal of the source: it is matched
	// with the reversal of the entry, never booked.
	ErrUseMatch = errors.New("store: reversal of the source: match it")
	// ErrAmountMismatch means the lines do not add up to the amount of the
	// row.
	ErrAmountMismatch = errors.New("store: amount mismatch")
	// ErrEntryMismatch means the entry does not fit the row (unknown,
	// reversed or a reversal, part of a transfer, other amount, kind or
	// line_key; for a reversal of the source not the reversal of a booked
	// revision).
	ErrEntryMismatch = errors.New("store: entry does not fit")
	// ErrEntryLinked means the entry belongs to a proposal already.
	ErrEntryLinked = errors.New("store: entry linked")
	// ErrReverseFirst: a revision of the id has an entry not reversed yet
	// (*ReverseFirstError names it).
	ErrReverseFirst = errors.New("store: reverse first")
	// ErrLineKeyKnown: an entry not reversed has the line_key of the row
	// (*LineKeyKnownError names it).
	ErrLineKeyKnown = errors.New("store: line_key known")
	// ErrPossibleDuplicate: entries like the booking exist
	// (*DuplicateError lists them).
	ErrPossibleDuplicate = errors.New("store: possible duplicate")
)

// ReverseFirstError is ErrReverseFirst with the entry to reverse first and
// its open approval REVERSE, if any.
type ReverseFirstError struct {
	EntryID    string
	ApprovalID *string
}

func (e *ReverseFirstError) Error() string { return "store: reverse entry " + e.EntryID + " first" }

// Is makes errors.Is(err, ErrReverseFirst) true.
func (e *ReverseFirstError) Is(target error) bool { return target == ErrReverseFirst }

// LineKeyKnownError is ErrLineKeyKnown with the entry of the line_key.
type LineKeyKnownError struct{ EntryID string }

func (e *LineKeyKnownError) Error() string { return "store: line_key known at " + e.EntryID }

// Is makes errors.Is(err, ErrLineKeyKnown) true.
func (e *LineKeyKnownError) Is(target error) bool { return target == ErrLineKeyKnown }

// DuplicateError is ErrPossibleDuplicate with the candidates.
type DuplicateError struct{ Entries []EntryMatch }

func (e *DuplicateError) Error() string { return "store: possible duplicate" }

// Is makes errors.Is(err, ErrPossibleDuplicate) true.
func (e *DuplicateError) Is(target error) bool { return target == ErrPossibleDuplicate }

// The reasons of IGNORED a person gives, and that of a conflict ignored.
const (
	IgnoreBookedByHand = "booked_by_hand"
	IgnoreNotOurs      = "not_ours"
	IgnoreNoChange     = "no_change"
	IgnoreSourceError  = "source_error"
	ReasonConflict     = "conflict"
)

// IgnoreReasons are the reasons of POST /api/inbox/{n}/ignore.
var IgnoreReasons = []string{IgnoreBookedByHand, IgnoreNotOurs, IgnoreNoChange, IgnoreSourceError}

// The decisions of a conflict.
const (
	ConflictKeep   = "keep"
	ConflictIgnore = "ignore"
)

// The values of InboxProposal.Locked.
const (
	LockedDecided  = "decided"
	LockedConflict = "conflict"
	LockedOldRev   = "old_rev"
)

const (
	// MaxDuplicates bounds the candidates of a possible duplicate.
	MaxDuplicates = 10
	// DuplicateDays is the distance in days of a candidate from the day
	// of the row.
	DuplicateDays = 3
)

// The audit of a decision: object <source>/<id>/<rev>, no amounts, texts
// or reasons.
const (
	AuditInboxDecided     = "INBOX_DECIDED"
	DetailBooked          = "BOOKED"
	DetailMatched         = "MATCHED"
	DetailIgnored         = "IGNORED"
	DetailConflictKept    = "CONFLICT_KEPT"
	DetailConflictIgnored = "CONFLICT_IGNORED"
	// DetailLedger is the source of an entry booked from the inbox
	// (ENTRY_BOOKED).
	DetailLedger = "LEDGER"
)

// SourceLedger: an entry booked from a proposal of the ledger inbox.
const SourceLedger = "LEDGER"

// EntryMatch is an entry a proposal points to: the one with its line_key,
// or a possible duplicate.
type EntryMatch struct {
	ID        string `json:"id"`
	DocNo     string `json:"doc_no"`
	AccountID string `json:"account_id"`
	BookedOn  string `json:"booked_on"`
}

// ProposalLine is the line a proposal suggests: the whole amount.
type ProposalLine struct {
	Area         *string `json:"area"`
	CategoryID   *string `json:"category_id"`
	CostCenterID *string `json:"cost_center_id"`
	AmountCents  int64   `json:"amount_cents"`
}

// ProposalReverse is the entry of a booked revision that a reversal of
// the source or a newer revision asks to reverse, its reversal once
// booked, and whether an approval REVERSE of it is open and not expired
// (ApprovalPending) with its id. The API clears ApprovalID for a reader
// who may not decide it; ApprovalPending stays.
type ProposalReverse struct {
	EntryID         string  `json:"entry_id"`
	ReversedByID    *string `json:"reversed_by_id"`
	ApprovalID      *string `json:"approval_id"`
	ApprovalPending bool    `json:"approval_pending"`
}

// Proposal is what GET /api/inbox/{n} suggests for a row.
type Proposal struct {
	AccountID    *string          `json:"account_id"`
	Kind         string           `json:"kind"`
	BookedOn     *string          `json:"booked_on"`
	ClosedYear   bool             `json:"closed_year"`
	Future       bool             `json:"future"`
	Text         string           `json:"text"`
	Lines        []ProposalLine   `json:"lines"`
	LineKeyEntry *EntryMatch      `json:"line_key_entry"`
	Duplicates   []EntryMatch     `json:"duplicates"`
	Reverse      *ProposalReverse `json:"reverse"`
	Locked       *string          `json:"locked"`
}

// InboxProposal is a row with its proposal and, for a row a person
// ignored, whether the ignore can be taken back: ReopenOK or why not
// (F8-ii-b); for a MATCHED row whether the link can be taken back:
// UnlinkOK or why not (F8-ii-e); nil for any other row.
type InboxProposal struct {
	InboxItem
	Proposal Proposal `json:"proposal"`
	Reopen   *string  `json:"reopen"`
	Unlink   *string  `json:"unlink"`
	// UnlinkNext: for unlink newer_rev or reversed, the row that took over.
	UnlinkNext *InboxNext `json:"unlink_next"`
}

// InboxDecision is the answer of a decision: the row after it and, for a
// booking, the entry.
type InboxDecision struct {
	Item  InboxItem `json:"item"`
	Entry *Entry    `json:"entry"`
}

// BookInboxInput is POST /api/inbox/{n}/book. BookedOn and Text empty
// take the day and the text of the row.
type BookInboxInput struct {
	PayloadSHA256    string
	AccountID        string
	BookedOn         string
	Text             string
	Lines            []NewLine
	ConfirmDuplicate bool
}

// object is <source>/<id>/<rev>, the audit object and ledger_ref of a row.
func (it InboxItem) object() string { return it.Source + "/" + it.ID + "/" + strconv.Itoa(it.Rev) }

// lineKey is bank_ref.line_key of the row, "" without.
func (it InboxItem) lineKey() string {
	var b BankRef
	if len(it.BankRef) == 0 || json.Unmarshal(it.BankRef, &b) != nil {
		return ""
	}
	return b.LineKey
}

// openConflict reports a conflict not yet decided.
func (it InboxItem) openConflict() bool { return it.ConflictAt != nil && it.ConflictDecidedAt == nil }

// readInboxItem reads the row n; ErrNotFound without it.
func readInboxItem(ctx context.Context, q querier, n int64) (InboxItem, error) {
	it, err := scanInboxItem(q.QueryRowContext(ctx, `SELECT `+inboxColumns+` FROM ledger_inbox WHERE n = ?`, n))
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return InboxItem{}, ErrNotFound
	case err != nil:
		return InboxItem{}, fmt.Errorf("store: inbox row: %w", err)
	}
	return it, nil
}

// InboxProposal returns the row n with what to book: account, day, text,
// one line, the entry of its line_key, possible duplicates, the entry to
// reverse first and why it cannot be decided. ErrNotFound without it.
func (s *Store) InboxProposal(ctx context.Context, n int64) (InboxProposal, error) {
	var out InboxProposal
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := readInboxItem(ctx, tx, n)
		if err != nil {
			return err
		}
		p := Proposal{Kind: it.Direction, Text: it.Text, Duplicates: []EntryMatch{}}
		if p.AccountID, err = proposedAccount(ctx, tx, it); err != nil {
			return err
		}
		state, err := yearState(ctx, tx, mustYear(it.Date))
		switch {
		case errors.Is(err, ErrYearNotFound):
		case err != nil:
			return err
		}
		switch {
		case state == YearClosed:
			p.ClosedYear = true
		case it.Date > s.Today().Format(time.DateOnly):
			p.Future = true
		default:
			day := it.Date
			p.BookedOn = &day
		}
		line := ProposalLine{Area: it.AreaHint, AmountCents: it.AmountCents}
		if it.CategoryHint != nil {
			var id, area string
			err := tx.QueryRowContext(ctx, `SELECT id, default_area FROM categories WHERE key = ? AND active = 1 AND direction IN (?, 'BOTH')`,
				*it.CategoryHint, it.Direction).Scan(&id, &area)
			switch {
			case err == nil:
				line.CategoryID = &id
				if line.Area == nil {
					line.Area = &area
				}
			case !errors.Is(err, sql.ErrNoRows):
				return fmt.Errorf("store: proposal category: %w", err)
			}
		}
		p.Lines = []ProposalLine{line}
		if k := it.lineKey(); k != "" {
			if p.LineKeyEntry, err = lineKeyEntry(ctx, tx, k); err != nil {
				return err
			}
		}
		if p.Duplicates, err = duplicates(ctx, tx, it, ""); err != nil {
			return err
		}
		if it.State == InboxNew {
			if p.Reverse, err = s.reverseTarget(ctx, tx, it); err != nil {
				return err
			}
		}
		switch {
		case it.State == InboxSuperseded && it.Reason != nil && (*it.Reason == ReasonNewRev || *it.Reason == ReasonOldRev):
			p.Locked = ptrString(LockedOldRev)
		case it.State != InboxNew:
			p.Locked = ptrString(LockedDecided)
		case it.openConflict():
			p.Locked = ptrString(LockedConflict)
		}
		out = InboxProposal{InboxItem: it, Proposal: p}
		if out.Reopen, err = proposalReopen(ctx, tx, it); err != nil {
			return err
		}
		if out.Unlink, err = proposalUnlink(ctx, tx, it); err != nil || out.Unlink == nil {
			return err
		}
		out.UnlinkNext, err = unlinkNext(ctx, tx, it, *out.Unlink)
		return err
	})
	return out, err
}

func ptrString(v string) *string { return &v }

// proposedAccount is the account of the last BOOKED row of the same source
// and kind if it is active and of the kind of account_hint, else the only
// active account of that kind, else nil.
func proposedAccount(ctx context.Context, tx *sql.Tx, it InboxItem) (*string, error) {
	var id string
	err := tx.QueryRowContext(ctx, `SELECT a.id FROM ledger_inbox li JOIN entries e ON e.id = li.entry_id JOIN accounts a ON a.id = e.account_id
		WHERE li.source = ? AND li.kind = ? AND li.state = 'BOOKED' ORDER BY li.decided_at DESC, li.n DESC LIMIT 1`, it.Source, it.Kind).Scan(&id)
	switch {
	case err == nil:
		var ok bool
		if err := tx.QueryRowContext(ctx, `SELECT active = 1 AND kind = ? FROM accounts WHERE id = ?`, it.AccountHint, id).Scan(&ok); err != nil {
			return nil, fmt.Errorf("store: proposal account: %w", err)
		}
		if ok {
			return &id, nil
		}
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("store: proposal account: %w", err)
	}
	var n int
	if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(min(id), '') FROM accounts WHERE kind = ? AND active = 1`, it.AccountHint).Scan(&n, &id); err != nil {
		return nil, fmt.Errorf("store: proposal account: %w", err)
	}
	if n == 1 {
		return &id, nil
	}
	return nil, nil
}

// lineKeyEntry is the entry not reversed with lineKey, nil without. The
// condition on account_id lets the index (account_id, line_key) serve.
func lineKeyEntry(ctx context.Context, q querier, lineKey string) (*EntryMatch, error) {
	var m EntryMatch
	err := q.QueryRowContext(ctx, `SELECT e.id, e.doc_no, e.account_id, e.booked_on FROM entries e
		WHERE e.account_id IN (SELECT id FROM accounts) AND e.line_key = ? AND NOT EXISTS (SELECT 1 FROM entries r WHERE r.reverses_id = e.id)
		ORDER BY e.year, e.chain_seq LIMIT 1`, lineKey).Scan(&m.ID, &m.DocNo, &m.AccountID, &m.BookedOn)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("store: line_key entry: %w", err)
	}
	return &m, nil
}

// duplicates are at most MaxDuplicates entries on any account of the
// direction and amount of it, within DuplicateDays of its day, neither
// reversed nor a reversal nor linked to a proposal, other than except.
func duplicates(ctx context.Context, q querier, it InboxItem, except string) ([]EntryMatch, error) {
	kinds := []any{KindOut, KindOut}
	if it.Direction == DirIn {
		kinds = []any{KindIn, KindTakings}
	}
	day, _ := parseDay(it.Date)
	from, to := day.AddDate(0, 0, -DuplicateDays), day.AddDate(0, 0, DuplicateDays)
	out := []EntryMatch{}
	rows, err := q.QueryContext(ctx, `SELECT e.id, e.doc_no, e.account_id, e.booked_on FROM entries e
		WHERE e.year BETWEEN ? AND ? AND e.booked_on BETWEEN ? AND ? AND e.kind IN (?, ?) AND e.amount_cents = ? AND e.id <> ?
			AND e.reverses_id IS NULL AND NOT EXISTS (SELECT 1 FROM entries r WHERE r.reverses_id = e.id)
			AND NOT EXISTS (SELECT 1 FROM ledger_inbox li WHERE li.entry_id = e.id)
		ORDER BY e.booked_on, e.doc_no LIMIT ?`, from.Year(), to.Year(), from.Format(time.DateOnly), to.Format(time.DateOnly),
		kinds[0], kinds[1], it.AmountCents, except, MaxDuplicates)
	if err != nil {
		return nil, fmt.Errorf("store: duplicates: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var m EntryMatch
		if err := rows.Scan(&m.ID, &m.DocNo, &m.AccountID, &m.BookedOn); err != nil {
			return nil, fmt.Errorf("store: duplicates: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: duplicates: %w", err)
	}
	return out, nil
}

// reverseTarget is the entry of a BOOKED or MATCHED revision of the id
// the row stands for (the id it reverses, for a reversal of the source),
// one not reversed first, then the highest revision; nil without.
func (s *Store) reverseTarget(ctx context.Context, q querier, it InboxItem) (*ProposalReverse, error) {
	id := it.ID
	if it.Reverses != nil {
		id = *it.Reverses
	}
	var r ProposalReverse
	err := q.QueryRowContext(ctx, `SELECT li.entry_id, r.id FROM ledger_inbox li LEFT JOIN entries r ON r.reverses_id = li.entry_id
		WHERE li.source = ? AND li.id = ? AND li.state IN ('BOOKED', 'MATCHED') ORDER BY r.id IS NULL DESC, li.rev DESC LIMIT 1`,
		it.Source, id).Scan(&r.EntryID, &r.ReversedByID)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("store: reverse target: %w", err)
	}
	var approval string
	err = q.QueryRowContext(ctx, `SELECT id FROM approvals WHERE action = ? AND object_id = ? AND state = ? AND expires_at > ?`,
		ActionReverse, r.EntryID, ApprovalPending, formatTime(s.now())).Scan(&approval)
	switch {
	case err == nil:
		r.ApprovalID, r.ApprovalPending = &approval, true
	case !errors.Is(err, sql.ErrNoRows):
		return nil, fmt.Errorf("store: reverse approval: %w", err)
	}
	return &r, nil
}

// checkReverseFirst answers *ReverseFirstError when a booked revision of
// the id of it has an entry not reversed yet.
func (s *Store) checkReverseFirst(ctx context.Context, tx *sql.Tx, it InboxItem) error {
	r, err := s.reverseTarget(ctx, tx, it)
	if err != nil {
		return err
	}
	if r != nil && r.ReversedByID == nil {
		return &ReverseFirstError{EntryID: r.EntryID, ApprovalID: r.ApprovalID}
	}
	return nil
}

// decidable reads the row n in tx for a decision on the content
// payloadSHA256: no restore pending, the row NEW, the content the one
// shown, no open conflict.
func (s *Store) decidable(ctx context.Context, tx *sql.Tx, n int64, payloadSHA256 string) (InboxItem, error) {
	if err := s.checkRestore(ctx, tx); err != nil {
		return InboxItem{}, err
	}
	it, err := readInboxItem(ctx, tx, n)
	switch {
	case err != nil:
		return InboxItem{}, err
	case it.State != InboxNew:
		return InboxItem{}, ErrInboxDecided
	case it.PayloadSHA256 != payloadSHA256:
		return InboxItem{}, ErrPayloadMismatch
	case it.openConflict():
		return InboxItem{}, ErrInboxConflict
	}
	return it, nil
}

// decideInbox sets the row to state with entryID, reason and retainUntil as sub
// and writes INBOX_DECIDED with detail; it returns the row after.
func (s *Store) decideInbox(ctx context.Context, tx *sql.Tx, it InboxItem, state string, entryID, reason *string, retainUntil, sub, detail string) (InboxItem, error) {
	_, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = ?, entry_id = ?, reason = ?, decided_by_sub = ?, decided_at = ?, retain_until = ?
		WHERE n = ?`, state, entryID, reason, nullable(sub), formatTime(s.now()), retainUntil, it.N)
	if err != nil {
		return InboxItem{}, fmt.Errorf("store: inbox decision: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditInboxDecided, it.object(), detail); err != nil {
		return InboxItem{}, err
	}
	return readInboxItem(ctx, tx, it.N)
}

// BookInbox books the row n as sub in one immediate transaction: the entry
// with source LEDGER, ledger_ref <source>/<id>/<rev> and the line_key of
// the row (none when a reversed entry on the account holds it), and the
// row BOOKED with it, retain_until the later of the row's and the
// entry's. Beside the errors of decidable and BookEntries: ErrInvalid
// (form, a day before that of the row), ErrUseMatch for a reversal of the
// source, *ReverseFirstError, *LineKeyKnownError, ErrAmountMismatch and,
// without ConfirmDuplicate, *DuplicateError. Nothing is written on an
// error, no number used.
func (s *Store) BookInbox(ctx context.Context, n int64, in BookInboxInput, sub string) (InboxDecision, error) {
	total, err := linesTotal(in.Lines)
	if err != nil {
		return InboxDecision{}, err
	}
	if in.BookedOn != "" {
		if _, ok := parseDay(in.BookedOn); !ok {
			return InboxDecision{}, invalid("booked_on")
		}
	}
	var out InboxDecision
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := s.decidable(ctx, tx, n, in.PayloadSHA256)
		if err != nil {
			return err
		}
		if it.Reverses != nil {
			return ErrUseMatch
		}
		if err := s.checkReverseFirst(ctx, tx, it); err != nil {
			return err
		}
		lineKey := it.lineKey()
		if lineKey != "" {
			m, err := lineKeyEntry(ctx, tx, lineKey)
			if err != nil {
				return err
			}
			if m != nil {
				return &LineKeyKnownError{EntryID: m.ID}
			}
			var held bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries WHERE account_id = ? AND line_key = ?)`,
				in.AccountID, lineKey).Scan(&held); err != nil {
				return fmt.Errorf("store: line_key: %w", err)
			}
			if held {
				lineKey = ""
			}
		}
		if total != it.AmountCents {
			return ErrAmountMismatch
		}
		bookedOn, text := in.BookedOn, in.Text
		if bookedOn == "" {
			bookedOn = it.Date
		}
		if bookedOn < it.Date {
			return invalid("booked_on")
		}
		if text == "" {
			text = it.Text
		}
		ne := NewEntry{Kind: it.Direction, AccountID: in.AccountID, BookedOn: bookedOn, Text: text, Lines: in.Lines}
		entries, err := s.book(ctx, tx, []NewEntry{ne}, Source{Kind: SourceLedger, LedgerRef: it.object(), LineKey: lineKey}, sub)
		if err != nil {
			return err
		}
		e := entries[0]
		if !in.ConfirmDuplicate {
			list, err := duplicates(ctx, tx, it, e.ID)
			if err != nil {
				return err
			}
			if len(list) > 0 {
				return &DuplicateError{Entries: list}
			}
		}
		out.Item, err = s.decideInbox(ctx, tx, it, InboxBooked, &e.ID, nil, max(it.RetainUntil, e.RetainUntil), sub, DetailBooked)
		out.Entry = &e
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}

// MatchInbox links the row n with the entry entryID as sub, also in a
// closed year: it books nothing. The entry is neither reversed nor a
// reversal nor part of a transfer, has the amount of the row, a kind of
// its direction (IN or TAKINGS for IN) and no or the same line_key; for
// a reversal of the source it is the reversal of the entry of a BOOKED or
// MATCHED revision of the id reversed (entryFits, which InboxCandidates
// shares). Beside the errors of decidable: *ReverseFirstError,
// ErrEntryLinked, ErrEntryMismatch.
func (s *Store) MatchInbox(ctx context.Context, n int64, payloadSHA256, entryID, sub string) (InboxDecision, error) {
	var out InboxDecision
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := s.decidable(ctx, tx, n, payloadSHA256)
		if err != nil {
			return err
		}
		if err := s.checkReverseFirst(ctx, tx, it); err != nil {
			return err
		}
		if !uuidPattern.MatchString(entryID) {
			return ErrEntryMismatch
		}
		fit, args := entryFits(it)
		var retainUntil string
		var linked, fits bool
		err = tx.QueryRowContext(ctx, `SELECT e.retain_until, `+entryLinked+`, coalesce((`+fit+`), 0) FROM entries e WHERE e.id = ?`,
			append(args, entryID)...).Scan(&retainUntil, &linked, &fits)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrEntryMismatch
		case err != nil:
			return fmt.Errorf("store: match entry: %w", err)
		case linked:
			return ErrEntryLinked
		case !fits:
			return ErrEntryMismatch
		}
		out.Item, err = s.decideInbox(ctx, tx, it, InboxMatched, &entryID, nil, max(it.RetainUntil, retainUntil), sub, DetailMatched)
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}

// entryLinked is true for an entry e that belongs to a row already.
const entryLinked = `EXISTS (SELECT 1 FROM ledger_inbox ll WHERE ll.entry_id = e.id)`

// entryFits is the condition on an entry e that MatchInbox takes for the
// row it, and InboxCandidates lists: for a reversal of the source the
// reversal of the entry of a BOOKED or MATCHED revision of the id
// reversed; else neither reversed nor a reversal, no transfer and no
// carry correction, the amount of the row, a kind of its direction and
// no or the same line_key. Whether e is linked is entryLinked.
func entryFits(it InboxItem) (string, []any) {
	if it.Reverses != nil {
		return `e.reverses_id IN (SELECT lr.entry_id FROM ledger_inbox lr WHERE lr.source = ? AND lr.id = ? AND lr.state IN ('BOOKED', 'MATCHED'))`,
			[]any{it.Source, *it.Reverses}
	}
	kinds := []any{KindOut, KindOut}
	if it.Direction == DirIn {
		kinds = []any{KindIn, KindTakings}
	}
	return `e.reverses_id IS NULL AND NOT EXISTS (SELECT 1 FROM entries r WHERE r.reverses_id = e.id) AND e.transfer_pair_id IS NULL
		AND NOT EXISTS (SELECT 1 FROM carry_corrections cc WHERE cc.entry_id = e.id) AND e.kind IN (?, ?) AND e.amount_cents = ?
		AND (e.line_key IS NULL OR e.line_key = ?)`, []any{kinds[0], kinds[1], it.AmountCents, it.lineKey()}
}

// The bounds of GET /api/inbox/{n}/candidates.
const (
	// CandidatesDefault and CandidatesMax bound limit.
	CandidatesDefault = 20
	CandidatesMax     = 50
	// CandidateQueryMax is the longest q, in characters.
	CandidateQueryMax = 60
	// CandidateDaysBefore and CandidateDaysAfter are the range around the
	// day of the row without from and to.
	CandidateDaysBefore = 30
	CandidateDaysAfter  = 60
	// CandidateSpanMax is the longest range in days.
	CandidateSpanMax = 366
)

// CandidateQuery is what GET /api/inbox/{n}/candidates searches: the days
// From to To (empty: the default around the day of the row), a part of
// the text or the document number Q, at most Limit entries.
type CandidateQuery struct {
	From, To, Q string
	Limit       int
}

// Candidate is an entry a row can be matched with.
type Candidate struct {
	ID          string `json:"id"`
	DocNo       string `json:"doc_no"`
	AccountID   string `json:"account_id"`
	BookedOn    string `json:"booked_on"`
	Kind        string `json:"kind"`
	AmountCents int64  `json:"amount_cents"`
	Text        string `json:"text"`
}

// Candidates is the answer of GET /api/inbox/{n}/candidates; More tells
// whether further entries fit.
type Candidates struct {
	Entries []Candidate `json:"entries"`
	More    bool        `json:"more"`
}

// likePattern is q for LIKE … ESCAPE '\', matching any text that holds it.
func likePattern(q string) string {
	r := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return "%" + r.Replace(q) + "%"
}

// InboxCandidates lists the entries the row n can be matched with: those
// entryFits takes and not linked, booked between From and To (the day of
// the row −CandidateDaysBefore/+CandidateDaysAfter without them, at most
// CandidateSpanMax days), with Q in text or document number (ASCII
// letters in any case), the nearest to the day of the row first, then by
// document number. A row MatchInbox refuses whatever the entry (not NEW,
// an open conflict, a booked revision to reverse first) has none.
// Errors: ErrInvalid, ErrNotFound.
func (s *Store) InboxCandidates(ctx context.Context, n int64, q CandidateQuery) (Candidates, error) {
	if q.Limit < 1 || q.Limit > CandidatesMax {
		return Candidates{}, invalid("limit")
	}
	if !utf8.ValidString(q.Q) || utf8.RuneCountInString(q.Q) > CandidateQueryMax {
		return Candidates{}, invalid("q")
	}
	for field, d := range map[string]string{"from": q.From, "to": q.To} {
		if _, ok := parseDay(d); d != "" && !ok {
			return Candidates{}, invalid(field)
		}
	}
	out := Candidates{Entries: []Candidate{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := readInboxItem(ctx, tx, n)
		if err != nil {
			return err
		}
		day, _ := parseDay(it.Date)
		from, to := day.AddDate(0, 0, -CandidateDaysBefore), day.AddDate(0, 0, CandidateDaysAfter)
		if q.From != "" {
			from, _ = parseDay(q.From)
		}
		if q.To != "" {
			to, _ = parseDay(q.To)
		}
		if to.Before(from) || to.Sub(from) > CandidateSpanMax*24*time.Hour {
			return invalid("to")
		}
		if it.State != InboxNew || it.openConflict() {
			return nil
		}
		switch err := s.checkReverseFirst(ctx, tx, it); {
		case errors.Is(err, ErrReverseFirst):
			return nil
		case err != nil:
			return err
		}
		fit, args := entryFits(it)
		where := `e.year BETWEEN ? AND ? AND e.booked_on BETWEEN ? AND ? AND ` + fit + ` AND NOT ` + entryLinked
		args = append([]any{from.Year(), to.Year(), from.Format(time.DateOnly), to.Format(time.DateOnly)}, args...)
		if q.Q != "" {
			p := likePattern(q.Q)
			where += ` AND (e.text LIKE ? ESCAPE '\' OR e.doc_no LIKE ? ESCAPE '\')`
			args = append(args, p, p)
		}
		args = append(args, it.Date, q.Limit+1)
		return collect(ctx, tx, &out.Entries, `SELECT e.id, e.doc_no, e.account_id, e.booked_on, e.kind, e.amount_cents, e.text FROM entries e
			WHERE `+where+` ORDER BY abs(julianday(e.booked_on) - julianday(?)), e.doc_no LIMIT ?`,
			func(r *sql.Rows) (c Candidate, err error) {
				err = r.Scan(&c.ID, &c.DocNo, &c.AccountID, &c.BookedOn, &c.Kind, &c.AmountCents, &c.Text)
				return
			}, args...)
	})
	if err != nil {
		return Candidates{}, err
	}
	if len(out.Entries) > q.Limit {
		out.Entries, out.More = out.Entries[:q.Limit], true
	}
	return out, nil
}

// IgnoreInbox ignores the row n as sub with one of IgnoreReasons
// (ErrInvalid otherwise); it is kept retention.IgnoredYears from today.
// Errors: those of decidable.
func (s *Store) IgnoreInbox(ctx context.Context, n int64, payloadSHA256, reason, sub string) (InboxDecision, error) {
	known := false
	for _, r := range IgnoreReasons {
		known = known || r == reason
	}
	if !known {
		return InboxDecision{}, invalid("reason")
	}
	var out InboxDecision
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		it, err := s.decidable(ctx, tx, n, payloadSHA256)
		if err != nil {
			return err
		}
		until := retention.IgnoredRetainUntil(s.Today()).Format(time.DateOnly)
		out.Item, err = s.decideInbox(ctx, tx, it, InboxIgnored, nil, &reason, until, sub, DetailIgnored)
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}

// DecideInboxConflict decides the conflict of the row n with the
// differing version conflictSHA256 as sub: keep (ConflictKeep) lets the
// stored version stand on a row in any state, an entry stays; ignore
// (ConflictIgnore) sets a NEW row IGNORED with reason conflict. The
// differing version stays. Errors: ErrInvalid (decision),
// ErrRestoreUnconfirmed, ErrNotFound, ErrInboxDecided (conflict decided,
// or ignore on a row not NEW), ErrConflictMismatch.
func (s *Store) DecideInboxConflict(ctx context.Context, n int64, conflictSHA256, decision, sub string) (InboxDecision, error) {
	if decision != ConflictKeep && decision != ConflictIgnore {
		return InboxDecision{}, invalid("decision")
	}
	var out InboxDecision
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		it, err := readInboxItem(ctx, tx, n)
		switch {
		case err != nil:
			return err
		case it.ConflictSHA256 == nil || *it.ConflictSHA256 != conflictSHA256:
			return ErrConflictMismatch
		case it.ConflictDecidedAt != nil, decision == ConflictIgnore && it.State != InboxNew:
			return ErrInboxDecided
		}
		now := formatTime(s.now())
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET conflict_decided_at = ?, conflict_decided_by_sub = ? WHERE n = ?`,
			now, nullable(sub), it.N); err != nil {
			return fmt.Errorf("store: conflict decision: %w", err)
		}
		if decision == ConflictKeep {
			if err := s.audit(ctx, tx, sub, AuditInboxDecided, it.object(), DetailConflictKept); err != nil {
				return err
			}
			out.Item, err = readInboxItem(ctx, tx, it.N)
			return err
		}
		reason := ReasonConflict
		until := retention.IgnoredRetainUntil(s.Today()).Format(time.DateOnly)
		out.Item, err = s.decideInbox(ctx, tx, it, InboxIgnored, nil, &reason, until, sub, DetailConflictIgnored)
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}

// InboxDecisionRef is a decision of an account in /vos/export.
type InboxDecisionRef struct {
	Object    string  `json:"object"`
	State     string  `json:"state"`
	DecidedAt *string `json:"decided_at"`
}

// InboxConflictDecisionRef is a conflict an account decided, in
// /vos/export.
type InboxConflictDecisionRef struct {
	Object    string  `json:"object"`
	DecidedAt *string `json:"decided_at"`
}

// inboxDecisionsBy returns the decisions and conflict decisions of sub.
func inboxDecisionsBy(ctx context.Context, tx *sql.Tx, sub string) ([]InboxDecisionRef, []InboxConflictDecisionRef, error) {
	decisions, conflicts := []InboxDecisionRef{}, []InboxConflictDecisionRef{}
	err := collect(ctx, tx, &decisions, `SELECT source || '/' || id || '/' || rev, state, decided_at FROM ledger_inbox
		WHERE decided_by_sub = ? ORDER BY decided_at, n`,
		func(r *sql.Rows) (v InboxDecisionRef, err error) {
			err = r.Scan(&v.Object, &v.State, &v.DecidedAt)
			return
		}, sub)
	if err != nil {
		return nil, nil, err
	}
	err = collect(ctx, tx, &conflicts, `SELECT source || '/' || id || '/' || rev, conflict_decided_at FROM ledger_inbox
		WHERE conflict_decided_by_sub = ? ORDER BY conflict_decided_at, n`,
		func(r *sql.Rows) (v InboxConflictDecisionRef, err error) {
			err = r.Scan(&v.Object, &v.DecidedAt)
			return
		}, sub)
	if err != nil {
		return nil, nil, err
	}
	return decisions, conflicts, nil
}

// InboxDecisionsBy reports whether sub booked or matched a row still
// kept: /vos/erase names ledger_inbox_decided_by in retained then.
func (s *Store) InboxDecisionsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_inbox WHERE decided_by_sub = ?)`, sub).Scan(&found); err != nil {
		return false, fmt.Errorf("store: inbox decisions by: %w", err)
	}
	return found, nil
}
