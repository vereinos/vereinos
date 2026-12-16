package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// Changing the cutoff of a source and taking back an ignore (F8-ii-b,
// docs/finanzen-verfahren.md section 17).

var (
	// ErrSourceBooked means a row of the source is BOOKED or MATCHED (also
	// one whose entry was reversed since): its cutoff stays.
	ErrSourceBooked = errors.New("store: source has booked rows")
	// ErrNotIgnored means the row is not IGNORED, or IGNORED before the
	// cutoff or by disconnecting its source (*ReopenError with why
	// before_cutoff or disconnected then).
	ErrNotIgnored = errors.New("store: inbox row not ignored")
	// ErrNotReopenable means the fetch would not offer the row again
	// (*ReopenError names why).
	ErrNotReopenable = errors.New("store: inbox row not reopenable")
)

// Why a row cannot be taken back, and "ok" for one that can.
const (
	ReopenOK           = "ok"
	ReopenNewerRev     = "newer_rev"
	ReopenReversed     = "reversed"
	ReopenBeforeCutoff = "before_cutoff"
)

// The audit details of F8-ii-b: INBOX_SOURCE/CUTOFF (object the module)
// and INBOX_DECIDED/REOPENED (object <source>/<id>/<rev>), without day,
// count or text.
const (
	DetailCutoff   = "CUTOFF"
	DetailReopened = "REOPENED"
)

// ReopenError is ErrNotIgnored or ErrNotReopenable with why.
type ReopenError struct {
	Err error
	Why string
}

func (e *ReopenError) Error() string { return e.Err.Error() + ": " + e.Why }

// Unwrap makes errors.Is(err, e.Err) true.
func (e *ReopenError) Unwrap() error { return e.Err }

// CutoffChange is what a change of the cutoff did, or would do: rows that
// became IGNORED before the cutoff, rows offered again (NEW), rows the
// rules of the fetch superseded.
type CutoffChange struct {
	CutoffOn   string `json:"cutoff_on"`
	Ignored    int    `json:"ignored"`
	Reopened   int    `json:"reopened"`
	Superseded int    `json:"superseded"`
}

// errPreview rolls back the transaction of a preview.
var errPreview = errors.New("store: preview")

// sourceBooked reports whether a row of module is BOOKED or MATCHED, the
// condition of trigger ledger_sources_fixed.
func sourceBooked(ctx context.Context, q querier, module string) (bool, error) {
	var booked bool
	if err := q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ? AND state IN ('BOOKED', 'MATCHED'))`, module).Scan(&booked); err != nil {
		return false, fmt.Errorf("store: source booked: %w", err)
	}
	return booked, nil
}

// fixedMessage is the message of trigger ledger_sources_fixed.
const fixedMessage = "ledger_sources: module and cutoff are fixed"

// setCutoff writes cutoffOn of module with cursor 0 and reset_at now;
// ErrSourceBooked when the trigger refuses it.
func setCutoff(ctx context.Context, tx *sql.Tx, module, cutoffOn, now string) error {
	_, err := tx.ExecContext(ctx, `UPDATE ledger_sources SET cutoff_on = ?, cursor = 0, reset_at = ? WHERE module = ?`, cutoffOn, now, module)
	switch {
	case err != nil && strings.Contains(err.Error(), fixedMessage):
		return ErrSourceBooked
	case err != nil:
		return fmt.Errorf("store: cutoff: %w", err)
	}
	return nil
}

// ChangeCutoff sets the cutoff of module to cutoffOn as sub, in one
// immediate transaction, as long as no row of the source is BOOKED or
// MATCHED. The rows of the source the fetch decided (NEW and IGNORED
// before the cutoff) get the state the fetch would have given them under
// the new cutoff, entry by entry in the order they came (classify); the
// cursor goes to 0, so the next fetch reads the feed again. Rows a person
// ignored and SUPERSEDED rows stay. A cutoff as it is changes nothing.
// With preview the same counts come back and nothing is written.
// INBOX_SOURCE/CUTOFF. Errors: ErrNotFound, ErrInvalidCutoff,
// ErrRestoreUnconfirmed, ErrNoOpenYear, ErrSourceBooked,
// ErrSourceDisconnected (F8-ii-d: reconnecting sets the cutoff).
func (s *Store) ChangeCutoff(ctx context.Context, module, cutoffOn, sub string, preview bool) (CutoffChange, error) {
	if !ValidSourceID(module) {
		return CutoffChange{}, ErrNotFound
	}
	if d, err := time.Parse(time.DateOnly, cutoffOn); err != nil || d.Format(time.DateOnly) != cutoffOn {
		return CutoffChange{}, ErrInvalidCutoff
	}
	out := CutoffChange{CutoffOn: cutoffOn}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		var old string
		var disconnected bool
		err := tx.QueryRowContext(ctx, `SELECT cutoff_on, disconnected_at IS NOT NULL FROM ledger_sources WHERE module = ?`, module).Scan(&old, &disconnected)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotFound
		case err != nil:
			return fmt.Errorf("store: source: %w", err)
		case disconnected:
			return ErrSourceDisconnected
		}
		from, to, err := cutoffRange(ctx, tx)
		if err != nil {
			return err
		}
		if cutoffOn < from || cutoffOn > to {
			return ErrInvalidCutoff
		}
		booked, err := sourceBooked(ctx, tx, module)
		switch {
		case err != nil:
			return err
		case booked:
			return ErrSourceBooked
		case cutoffOn == old:
			return nil
		}
		now := formatTime(s.now())
		if err := s.reclassify(ctx, tx, module, cutoffOn, now, &out); err != nil {
			return err
		}
		if err := setCutoff(ctx, tx, module, cutoffOn, now); err != nil {
			return err
		}
		if err := s.audit(ctx, tx, sub, AuditInboxSource, module, DetailCutoff); err != nil {
			return err
		}
		if preview {
			return errPreview
		}
		return nil
	})
	if err != nil && !errors.Is(err, errPreview) {
		return CutoffChange{}, err
	}
	return out, nil
}

// reclassify gives the rows of module the fetch decided (mutable) the
// state the fetch would have given them under cutoff (classify) and counts
// the changes into out; in tx of ChangeCutoff and of reconnect.
func (s *Store) reclassify(ctx context.Context, tx *sql.Tx, module, cutoff, now string, out *CutoffChange) error {
	rows, err := sourceRows(ctx, tx, module)
	if err != nil {
		return err
	}
	ignoredUntil := retention.IgnoredRetainUntil(s.Today()).Format(time.DateOnly)
	for i, target := range classify(rows, cutoff) {
		r := rows[i]
		if !r.mutable() || (target.state == r.state && target.reason == r.reason) {
			continue
		}
		var reason, decidedAt *string
		until := retention.RecordRetainUntil(mustYear(r.date)).Format(time.DateOnly)
		switch target.state {
		case InboxNew:
			out.Reopened++
		case InboxIgnored:
			out.Ignored++
			reason, decidedAt, until = &target.reason, &now, ignoredUntil
		default:
			out.Superseded++
			reason, decidedAt = &target.reason, &now
		}
		if _, err := tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = ?, reason = ?, decided_at = ?, decided_by_sub = NULL, retain_until = ?
			WHERE n = ?`, target.state, reason, decidedAt, until, r.n); err != nil {
			return fmt.Errorf("store: cutoff row: %w", err)
		}
	}
	return nil
}

// sourceRow is what classify reads of a row of ledger_inbox.
type sourceRow struct {
	n             int64
	id            string
	rev           int
	date          string
	reverses      string
	state, reason string
}

// mutable reports whether a change of the cutoff or reconnecting may set
// the row anew: the states the fetch gives, NEW and IGNORED before the
// cutoff, and IGNORED by disconnecting (F8-ii-d), which was NEW before.
func (r sourceRow) mutable() bool {
	return r.state == InboxNew || (r.state == InboxIgnored && (r.reason == ReasonBeforeCutoff || r.reason == ReasonDisconnected))
}

// sourceRows are the rows of module in the order they came.
func sourceRows(ctx context.Context, tx *sql.Tx, module string) ([]sourceRow, error) {
	var out []sourceRow
	err := collect(ctx, tx, &out, `SELECT n, id, rev, date, coalesce(reverses, ''), state, coalesce(reason, '') FROM ledger_inbox WHERE source = ? ORDER BY n`,
		func(r *sql.Rows) (v sourceRow, err error) {
			err = r.Scan(&v.n, &v.id, &v.rev, &v.date, &v.reverses, &v.state, &v.reason)
			return
		}, module)
	return out, err
}

// rowState is a state with its reason ("" for NEW).
type rowState struct{ state, reason string }

// classify gives every row the state the rules of StoreInboxPage would
// give it had the rows come in this order under cutoff, for a source
// without a BOOKED or MATCHED row (ChangeCutoff refuses one with). A row
// a person ignored counts as ignored right after it came; a row it
// supersedes keeps its state with the caller (mutable). The rules are
// those of storeEntry in inbox.go; change both together,
// TestCutoffLikeFresh keeps them equal.
func classify(rows []sourceRow, cutoff string) []rowState {
	out := make([]rowState, len(rows))
	byID := map[string][]int{}
	supersede := func(id string, reason string, pick func(rowState, sourceRow) bool) {
		for _, j := range byID[id] {
			if pick(out[j], rows[j]) {
				out[j] = rowState{InboxSuperseded, reason}
			}
		}
	}
	for i, r := range rows {
		maxRev := 0
		for _, j := range byID[r.id] {
			maxRev = max(maxRev, rows[j].rev)
		}
		older := func(states ...string) func(rowState, sourceRow) bool {
			return func(st rowState, o sourceRow) bool {
				for _, s := range states {
					if o.rev < r.rev && st.state == s {
						return true
					}
				}
				return false
			}
		}
		st := rowState{InboxNew, ""}
		switch {
		case r.date < cutoff:
			st = rowState{InboxIgnored, ReasonBeforeCutoff}
			if maxRev < r.rev {
				supersede(r.id, ReasonNewRev, older(InboxNew))
			}
		case maxRev > r.rev:
			st = rowState{InboxSuperseded, ReasonOldRev}
		default:
			supersede(r.id, ReasonNewRev, older(InboxNew, InboxIgnored))
		}
		// Rule 5 without a booking: a reversal of a known id cancels out
		// with its open revisions.
		if st.state == InboxNew && r.reverses != "" && len(byID[r.reverses]) > 0 {
			supersede(r.reverses, ReasonReversed, func(st rowState, _ sourceRow) bool { return st.state == InboxNew })
			st = rowState{InboxSuperseded, ReasonReversed}
		}
		if st.state == InboxNew && r.state == InboxIgnored && !r.mutable() {
			st = rowState{InboxIgnored, r.reason}
		}
		out[i] = st
		byID[r.id] = append(byID[r.id], i)
	}
	return out
}

// reopenWhy is why the IGNORED row it cannot be offered again: a higher
// revision, a reversal of its id, or itself a reversal of a known id
// nothing of which is booked, or a day before the cutoff; ReopenOK if it
// can.
func reopenWhy(ctx context.Context, q querier, it InboxItem) (string, error) {
	var newer, reversed, before bool
	err := q.QueryRowContext(ctx, `SELECT
			EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND id = ?2 AND rev > ?3),
			EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND reverses = ?2)
				OR (?4 IS NOT NULL AND EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND id = ?4)
					AND NOT EXISTS (SELECT 1 FROM ledger_inbox WHERE source = ?1 AND id = ?4 AND state IN ('BOOKED', 'MATCHED'))),
			?5 < (SELECT cutoff_on FROM ledger_sources WHERE module = ?1)`,
		it.Source, it.ID, it.Rev, it.Reverses, it.Date).Scan(&newer, &reversed, &before)
	switch {
	case err != nil:
		return "", fmt.Errorf("store: reopen: %w", err)
	case newer:
		return ReopenNewerRev, nil
	case reversed:
		return ReopenReversed, nil
	case before:
		return ReopenBeforeCutoff, nil
	}
	return ReopenOK, nil
}

// proposalReopen is InboxProposal.Reopen of it: nil unless it is IGNORED
// by a person (not before the cutoff, not by disconnecting), else ReopenOK
// or why not.
func proposalReopen(ctx context.Context, q querier, it InboxItem) (*string, error) {
	if it.State != InboxIgnored || it.Reason == nil || *it.Reason == ReasonBeforeCutoff || *it.Reason == ReasonDisconnected {
		return nil, nil
	}
	why, err := reopenWhy(ctx, q, it)
	if err != nil {
		return nil, err
	}
	return &why, nil
}

// ReopenInbox takes back the ignore of the row n as sub: the row is NEW
// again, without reason, decision and the account that ignored it, kept
// as a NEW row; an ignored conflict is open again. INBOX_DECIDED/REOPENED.
// Errors: ErrRestoreUnconfirmed, ErrNotFound, *ReopenError (ErrNotIgnored
// for a row not IGNORED, IGNORED before the cutoff or by disconnecting its
// source (why disconnected), ErrNotReopenable).
func (s *Store) ReopenInbox(ctx context.Context, n int64, sub string) (InboxDecision, error) {
	var out InboxDecision
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		it, err := readInboxItem(ctx, tx, n)
		switch {
		case err != nil:
			return err
		case it.State != InboxIgnored:
			return &ReopenError{Err: ErrNotIgnored}
		case it.Reason != nil && *it.Reason == ReasonBeforeCutoff:
			return &ReopenError{Err: ErrNotIgnored, Why: ReopenBeforeCutoff}
		case it.Reason != nil && *it.Reason == ReasonDisconnected:
			return &ReopenError{Err: ErrNotIgnored, Why: ReopenDisconnected}
		}
		why, err := reopenWhy(ctx, tx, it)
		switch {
		case err != nil:
			return err
		case why != ReopenOK:
			return &ReopenError{Err: ErrNotReopenable, Why: why}
		}
		conflict := it.Reason != nil && *it.Reason == ReasonConflict
		_, err = tx.ExecContext(ctx, `UPDATE ledger_inbox SET state = 'NEW', reason = NULL, decided_at = NULL, decided_by_sub = NULL, retain_until = ?1,
			conflict_decided_at = CASE WHEN ?2 THEN NULL ELSE conflict_decided_at END,
			conflict_decided_by_sub = CASE WHEN ?2 THEN NULL ELSE conflict_decided_by_sub END WHERE n = ?3`,
			retention.RecordRetainUntil(mustYear(it.Date)).Format(time.DateOnly), conflict, it.N)
		if err != nil {
			return fmt.Errorf("store: reopen: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditInboxDecided, it.object(), DetailReopened); err != nil {
			return err
		}
		out.Item, err = readInboxItem(ctx, tx, it.N)
		return err
	})
	if err != nil {
		return InboxDecision{}, err
	}
	return out, nil
}
