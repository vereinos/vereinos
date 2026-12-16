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
	"strconv"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The keys of the checklist of a closing (Prüfpunkt R4-j), in the order
// of YearChecklist. They are keys of the UI (F4c), the module has no texts
// for them. There is no override: every one must be OK.
const (
	// CheckYearEnded: today (Europe/Berlin) lies after December 31st.
	CheckYearEnded = "year_ended"
	// CheckPreviousClosed: the year before is closed or no fiscal year.
	CheckPreviousClosed = "previous_closed"
	// CheckRestoreConfirmed: no restore waits for its confirmation.
	CheckRestoreConfirmed = "restore_confirmed"
	// CheckChainComplete: the hash chain is complete, gaps in the numbers
	// only after a restore.
	CheckChainComplete = "chain_complete"
	// CheckCountsIntact: every count matches its hash and its COUNT_SAVED.
	CheckCountsIntact = "counts_intact"
	// CheckCashCounted: every cash box with a closing balance other than
	// 0 was counted on December 31st, the last count of that day giving
	// the closing balance.
	CheckCashCounted = "cash_counted"
	// CheckNoDrafts: no open draft with a day in the year
	// (payload.booked_on) or saved up to December 31st.
	CheckNoDrafts = "no_drafts"
	// CheckInboxClear: no row of the ledger inbox with a day in the year
	// (its date in the source) is NEW or has an open conflict. IDs are
	// the numbers n of those rows.
	CheckInboxClear = "inbox_clear"
	// CheckCarryPossible: no opening balance of the next year is in
	// conflict with the closing balance (ClosingCarry.Conflict).
	CheckCarryPossible = "carry_possible"
)

// ClosingLocks are the keys of what a closing locks in its year (R4-k):
// booking, reversing, counting, drafts and opening balances.
var ClosingLocks = []string{"entries", "reversals", "counts", "drafts", "openings"}

var (
	// ErrChecklistFailed means a key of the checklist is not OK
	// (*ChecklistFailedError names them).
	ErrChecklistFailed = errors.New("store: checklist failed")
	// ErrChecklistChanged means the checklist is no longer the one
	// confirmed (checklist_sha256).
	ErrChecklistChanged = errors.New("store: checklist changed")
	// ErrBankMismatch means a bank balance was not confirmed as the book
	// has it (*BankMismatchError names the accounts).
	ErrBankMismatch = errors.New("store: bank mismatch")
)

// ChecklistFailedError is ErrChecklistFailed with the keys not OK.
type ChecklistFailedError struct{ Keys []string }

func (e *ChecklistFailedError) Error() string { return "store: checklist failed" }

// Is makes errors.Is(err, ErrChecklistFailed) true.
func (e *ChecklistFailedError) Is(target error) bool { return target == ErrChecklistFailed }

// BankMismatchError is ErrBankMismatch with the accounts: missing,
// another amount than the book, or no bank account to confirm.
type BankMismatchError struct{ Accounts []string }

func (e *BankMismatchError) Error() string { return "store: bank mismatch" }

// Is makes errors.Is(err, ErrBankMismatch) true.
func (e *BankMismatchError) Is(target error) bool { return target == ErrBankMismatch }

// CheckItem is a key of the checklist with the accounts and other IDs
// (counts, drafts) it concerns, both sorted.
type CheckItem struct {
	Key      string   `json:"key"`
	OK       bool     `json:"ok"`
	Accounts []string `json:"accounts"`
	IDs      []string `json:"ids"`
}

// BankBalance is a bank account whose closing balance must be confirmed
// with the statement of December 31st: one with a closing balance other
// than 0 or with entries in the year.
type BankBalance struct {
	AccountID    string `json:"account_id"`
	ClosingCents int64  `json:"closing_cents"`
}

// ClosingCarry is what the closing does to the opening balance of the
// next year of an account: CarriedCents is the closing balance of the
// year, CurrentCents and CurrentSource the opening balance now (nil
// without one, compared as 0). Conflict: the values differ and the
// account was counted in the next year already or, as a cash box, would
// end a day of it below 0 (R4-m). DifferenceCents is current minus
// carried; Correctable: the conflict can be resolved by a carry
// correction of the closing (F4a-iii).
type ClosingCarry struct {
	AccountID       string  `json:"account_id"`
	CurrentCents    *int64  `json:"current_cents"`
	CurrentSource   *string `json:"current_source"`
	CarriedCents    int64   `json:"carried_cents"`
	Conflict        bool    `json:"conflict"`
	DifferenceCents int64   `json:"difference_cents"`
	Correctable     bool    `json:"correctable"`
}

// ClosingCheck is the checklist and the preview of a closing, without a
// time: checklist_sha256 is SHA-256 of its JSON. NextYearCreated: the
// next year is no fiscal year yet, the closing opens it.
type ClosingCheck struct {
	Year            int            `json:"year"`
	Checks          []CheckItem    `json:"checks"`
	Bank            []BankBalance  `json:"bank"`
	Locks           []string       `json:"locks"`
	Carry           []ClosingCarry `json:"carry"`
	NextYearCreated bool           `json:"next_year_created"`
	ChainHead       string         `json:"chain_head"`
	EntryCount      int            `json:"entry_count"`
	CountCount      int            `json:"count_count"`
	CountsSHA256    string         `json:"counts_sha256"`
}

// failed returns the keys not OK.
func (c ClosingCheck) failed() []string {
	var out []string
	for _, it := range c.Checks {
		if !it.OK {
			out = append(out, it.Key)
		}
	}
	return out
}

// digest is checklist_sha256.
func (c ClosingCheck) digest() string {
	body, err := json.Marshal(c)
	if err != nil {
		panic("store: closing check: " + err.Error()) // strings, ints, bools only
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// ClosingBalance is the closing balance of an account in a YearClosing,
// with the confirmed statement for a bank account.
type ClosingBalance struct {
	AccountID      string `json:"account_id"`
	ClosingCents   int64  `json:"closing_cents"`
	StatementCents *int64 `json:"statement_cents,omitempty"`
}

// YearClosing is a closing of a fiscal year. closed_by_sub is not shown.
type YearClosing struct {
	ID              string           `json:"id"`
	Year            int              `json:"year"`
	ClosedAt        string           `json:"closed_at"`
	ChainHead       string           `json:"chain_head"`
	EntryCount      int              `json:"entry_count"`
	CountsSHA256    string           `json:"counts_sha256"`
	CountCount      int              `json:"count_count"`
	Balances        []ClosingBalance `json:"balances"`
	ChecklistSHA256 string           `json:"checklist_sha256"`
	// CarryCorrections are the corrections this closing booked in
	// year + 1; only in the answer of CloseYear.
	CarryCorrections []CarryCorrection `json:"carry_corrections,omitempty"`
}

// YearChecklist is GET /api/years/{year}/closing: the checklist with its
// preview, its hash, the closings of the year so far and the requests to
// reopen it, both oldest first, and why no request can be made now
// (ReopenBlocked, a Blocked* key; nil when one can).
type YearChecklist struct {
	ClosingCheck
	State           string        `json:"state"`
	ChecklistSHA256 string        `json:"checklist_sha256"`
	Closings        []YearClosing `json:"closings"`
	Reopenings      []Reopening   `json:"reopenings"`
	ReopenBlocked   *string       `json:"reopen_blocked"`
	// Inbox and DisturbedSources are not part of checklist_sha256: a
	// disturbed source neither refuses a closing nor voids an approval.
	Inbox            ClosingInbox `json:"inbox"`
	DisturbedSources []string     `json:"disturbed_sources"`
}

// ClosingInbox splits the numbers of inbox_clear by the list of the
// inbox that shows them: New the rows NEW, Conflicts those with an open
// conflict in any state. A NEW row with an open conflict is in both.
type ClosingInbox struct {
	New       []string `json:"new"`
	Conflicts []string `json:"conflicts"`
}

// BankStatement is the balance of a bank account on its statement of
// December 31st, as the closing person confirms it.
type BankStatement struct {
	AccountID      string
	StatementCents int64
}

// CloseInput is what CloseYear needs: the hash of the checklist the
// person saw, a statement for every account of its bank list and a carry
// correction for every account of a correctable conflict.
type CloseInput struct {
	ChecklistSHA256 string
	Bank            []BankStatement
	Corrections     []CarryCorrectionInput
}

// YearChecklist returns the checklist of year; a year that is no fiscal
// year is ErrYearNotFound. Due requests to reopen expire first, so the
// answer never shows one as PENDING that the next request would expire.
func (s *Store) YearChecklist(ctx context.Context, year int) (YearChecklist, error) {
	var out YearChecklist
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		state, err := yearState(ctx, tx, year)
		if err != nil {
			return err
		}
		if _, err := s.expireDue(ctx, tx, reopeningTable); err != nil {
			return err
		}
		c, _, err := s.closingCheck(ctx, tx, year)
		if err != nil {
			return err
		}
		closings, err := yearClosings(ctx, tx, year)
		if err != nil {
			return err
		}
		reopenings, err := yearReopenings(ctx, tx, year)
		if err != nil {
			return err
		}
		blocked, err := reopenBlocked(ctx, tx, year, reopenings)
		if err != nil {
			return err
		}
		_, inbox, err := openInbox(ctx, tx, year)
		if err != nil {
			return err
		}
		disturbed, err := disturbedSources(ctx, tx)
		if err != nil {
			return err
		}
		out = YearChecklist{ClosingCheck: c, State: state, ChecklistSHA256: c.digest(), Closings: closings, Reopenings: reopenings,
			ReopenBlocked: blocked, Inbox: inbox, DisturbedSources: disturbed}
		return nil
	})
	if err != nil {
		return YearChecklist{}, err
	}
	return out, nil
}

// closingCheck computes the checklist of the known year in tx with the
// balances of the accounts of the closing (closedAccounts).
func (s *Store) closingCheck(ctx context.Context, tx *sql.Tx, year int) (ClosingCheck, []AccountBalance, error) {
	today := s.Today()
	chain, err := verifyChain(ctx, tx, year, today)
	if err != nil {
		return ClosingCheck{}, nil, err
	}
	bals, err := balances(ctx, tx, year)
	if err != nil {
		return ClosingCheck{}, nil, err
	}
	if bals, err = closedAccounts(ctx, tx, year, bals); err != nil {
		return ClosingCheck{}, nil, err
	}
	out := ClosingCheck{Year: year, Bank: []BankBalance{}, Locks: ClosingLocks, ChainHead: chain.Head, EntryCount: chain.Count,
		CountCount: chain.CountCount, CountsSHA256: chain.CountsSHA256}
	item := func(key string, accounts, ids []string) CheckItem {
		accounts, ids = sortedSet(accounts), sortedSet(ids)
		return CheckItem{Key: key, OK: len(accounts) == 0 && len(ids) == 0, Accounts: accounts, IDs: ids}
	}
	flag := func(key string, ok bool) CheckItem {
		return CheckItem{Key: key, OK: ok, Accounts: []string{}, IDs: []string{}}
	}

	out.Checks = append(out.Checks, flag(CheckYearEnded, today.Year() > year))
	prev, err := yearState(ctx, tx, year-1)
	if err != nil && !errors.Is(err, ErrYearNotFound) {
		return ClosingCheck{}, nil, err
	}
	out.Checks = append(out.Checks, flag(CheckPreviousClosed, prev == "" || prev == YearClosed))
	pending, err := s.restorePending(ctx, tx)
	if err != nil {
		return ClosingCheck{}, nil, err
	}
	out.Checks = append(out.Checks, flag(CheckRestoreConfirmed, !pending))

	var gapAccounts []string
	for _, g := range chain.Gaps {
		if !g.AfterRestore {
			gapAccounts = append(gapAccounts, g.AccountID)
		}
	}
	chainItem := item(CheckChainComplete, gapAccounts, nil)
	chainItem.OK = chainItem.OK && chain.State == ChainComplete
	out.Checks = append(out.Checks, chainItem)
	countsItem := item(CheckCountsIntact, nil, chain.CountsBroken)
	countsItem.OK = countsItem.OK && chain.CountsState == ChainComplete
	out.Checks = append(out.Checks, countsItem)

	lastDay := fmt.Sprintf("%04d-12-31", year)
	var uncounted []string
	for _, b := range bals {
		if b.Kind != KindCash || b.ClosingCents == 0 {
			continue
		}
		var counted int64
		err := tx.QueryRowContext(ctx, `SELECT counted_cents FROM cash_counts WHERE account_id = ? AND counted_on = ?
			ORDER BY created_at DESC, rowid DESC LIMIT 1`, b.ID, lastDay).Scan(&counted)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			uncounted = append(uncounted, b.ID)
		case err != nil:
			return ClosingCheck{}, nil, fmt.Errorf("store: closing count: %w", err)
		case counted != b.ClosingCents:
			uncounted = append(uncounted, b.ID)
		}
	}
	out.Checks = append(out.Checks, item(CheckCashCounted, uncounted, nil))

	drafts, err := s.queryDrafts(ctx, tx, "")
	if err != nil {
		return ClosingCheck{}, nil, err
	}
	var draftAccounts, draftIDs []string
	for _, d := range drafts {
		day, dated := draftDay(string(d.Payload))
		at, err := time.Parse(timeLayout, d.CreatedAt)
		if err != nil {
			return ClosingCheck{}, nil, fmt.Errorf("store: draft created_at: %w", err)
		}
		if (dated && day.Year() == year) || retention.Today(at).Year() <= year {
			draftAccounts, draftIDs = append(draftAccounts, d.AccountID), append(draftIDs, d.ID)
		}
	}
	out.Checks = append(out.Checks, item(CheckNoDrafts, draftAccounts, draftIDs))

	waiting, _, err := openInbox(ctx, tx, year)
	if err != nil {
		return ClosingCheck{}, nil, err
	}
	out.Checks = append(out.Checks, item(CheckInboxClear, nil, waiting))

	if out.Carry, out.NextYearCreated, err = carries(ctx, tx, year, bals); err != nil {
		return ClosingCheck{}, nil, err
	}
	var conflicts []string
	for _, c := range out.Carry {
		if c.Conflict {
			conflicts = append(conflicts, c.AccountID)
		}
	}
	out.Checks = append(out.Checks, item(CheckCarryPossible, conflicts, nil))

	for _, b := range bals {
		if b.Kind == KindBank && (b.ClosingCents != 0 || b.InCents != 0 || b.OutCents != 0) {
			out.Bank = append(out.Bank, BankBalance{AccountID: b.ID, ClosingCents: b.ClosingCents})
		}
	}
	return out, bals, nil
}

// openInbox returns the numbers n of the rows of the ledger inbox with a
// day in year that wait for a decision: NEW or with an open conflict, as
// InboxSummary counts them; split by the list that shows them.
func openInbox(ctx context.Context, tx *sql.Tx, year int) ([]string, ClosingInbox, error) {
	rows, err := tx.QueryContext(ctx, `SELECT n, state = 'NEW', conflict_at IS NOT NULL AND conflict_decided_at IS NULL
		FROM ledger_inbox WHERE substr(date, 1, 4) = ?
		AND (state = 'NEW' OR (conflict_at IS NOT NULL AND conflict_decided_at IS NULL)) ORDER BY n`, fmt.Sprintf("%04d", year))
	if err != nil {
		return nil, ClosingInbox{}, fmt.Errorf("store: closing inbox: %w", err)
	}
	defer rows.Close()
	var all []string
	split := ClosingInbox{New: []string{}, Conflicts: []string{}}
	for rows.Next() {
		var n int64
		var isNew, conflict bool
		if err := rows.Scan(&n, &isNew, &conflict); err != nil {
			return nil, ClosingInbox{}, fmt.Errorf("store: closing inbox: %w", err)
		}
		id := strconv.FormatInt(n, 10)
		all = append(all, id)
		if isNew {
			split.New = append(split.New, id)
		}
		if conflict {
			split.Conflicts = append(split.Conflicts, id)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, ClosingInbox{}, fmt.Errorf("store: closing inbox: %w", err)
	}
	return all, split, nil
}

// disturbedSources returns the module IDs of the connected sources whose
// last fetch failed, from the own database only.
func disturbedSources(ctx context.Context, tx *sql.Tx) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT module FROM ledger_sources WHERE (failures > 0 OR last_error IS NOT NULL) AND disconnected_at IS NULL ORDER BY module`)
	if err != nil {
		return nil, fmt.Errorf("store: disturbed sources: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var m string
		if err := rows.Scan(&m); err != nil {
			return nil, fmt.Errorf("store: disturbed sources: %w", err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: disturbed sources: %w", err)
	}
	return out, nil
}

// closedAccounts keeps the balances of the accounts a closing of year
// carries (R4-l): those created up to December 31st (Europe/Berlin) and
// those with an opening balance or entries in year. Deactivated accounts
// are in bals only with an opening balance or entries, so they stay in
// as well, with a balance of 0 too: their opening balance of year + 1 is
// locked like any other. Only an account created after the year is left
// free for its opening balance.
func closedAccounts(ctx context.Context, tx *sql.Tx, year int, bals []AccountBalance) ([]AccountBalance, error) {
	rows, err := tx.QueryContext(ctx, `SELECT id, created_at FROM accounts`)
	if err != nil {
		return nil, fmt.Errorf("store: closed accounts: %w", err)
	}
	defer rows.Close()
	later := map[string]bool{}
	for rows.Next() {
		var id, created string
		if err := rows.Scan(&id, &created); err != nil {
			return nil, fmt.Errorf("store: closed accounts: %w", err)
		}
		at, err := time.Parse(timeLayout, created)
		if err != nil {
			return nil, fmt.Errorf("store: account created_at: %w", err)
		}
		later[id] = retention.Today(at).Year() > year
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: closed accounts: %w", err)
	}
	out := []AccountBalance{}
	for _, b := range bals {
		if !later[b.ID] || !b.OpeningMissing || b.InCents != 0 || b.OutCents != 0 {
			out = append(out, b)
		}
	}
	return out, nil
}

// carries is the carry of every account of bals (closedAccounts), by
// code, also with a closing balance of 0, so that no opening balance of
// year + 1 of an account in the closing stays changeable by hand; and
// whether year + 1 is no fiscal year yet. A missing opening balance
// counts as 0 when it is compared.
func carries(ctx context.Context, tx *sql.Tx, year int, bals []AccountBalance) ([]ClosingCarry, bool, error) {
	closing := map[string]int64{}
	for _, b := range bals {
		closing[b.ID] = b.ClosingCents
	}
	next := year + 1
	_, err := yearState(ctx, tx, next)
	missing := errors.Is(err, ErrYearNotFound)
	if err != nil && !missing {
		return nil, false, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.kind, o.amount_cents, o.source,
			EXISTS (SELECT 1 FROM cash_counts c WHERE c.account_id = a.id AND c.year = ?1)
		FROM accounts a LEFT JOIN opening_balances o ON o.account_id = a.id AND o.year = ?1 ORDER BY a.code`, next)
	if err != nil {
		return nil, false, fmt.Errorf("store: carry: %w", err)
	}
	type row struct {
		ClosingCarry
		kind    string
		counted bool
	}
	var list []row
	for rows.Next() {
		var r row
		if err := rows.Scan(&r.AccountID, &r.kind, &r.CurrentCents, &r.CurrentSource, &r.counted); err != nil {
			rows.Close()
			return nil, false, fmt.Errorf("store: carry: %w", err)
		}
		carried, ok := closing[r.AccountID]
		if ok {
			r.CarriedCents = carried
			list = append(list, r)
		}
	}
	if err := rows.Close(); err != nil {
		return nil, false, fmt.Errorf("store: carry: %w", err)
	}
	out := []ClosingCarry{}
	for _, r := range list {
		var current int64
		if r.CurrentCents != nil {
			current = *r.CurrentCents
		}
		differs := current != r.CarriedCents
		r.DifferenceCents = current - r.CarriedCents
		switch {
		case r.CarriedCents < -MaxOpeningCents || r.CarriedCents > MaxOpeningCents || (r.kind == KindCash && r.CarriedCents < 0):
			r.Conflict = true
		case differs && r.counted:
			r.Conflict = true
			r.Correctable = correctable(r.kind, current, r.CarriedCents)
		case differs && r.kind == KindCash:
			day, err := firstNegativeDay(ctx, tx, r.AccountID, strconv.Itoa(next), r.CarriedCents, "")
			if err != nil {
				return nil, false, err
			}
			r.Conflict = day != ""
			r.Correctable = r.Conflict && correctable(r.kind, current, r.CarriedCents)
		}
		out = append(out, r.ClosingCarry)
	}
	return out, missing, nil
}

// sortedSet returns the IDs sorted without doubles, never nil.
func sortedSet(ids []string) []string {
	out := slices.Clone(ids)
	slices.Sort(out)
	out = slices.Compact(out)
	if out == nil {
		out = []string{}
	}
	return out
}

// CloseYear closes year as sub in one immediate transaction: the checks
// of the checklist all OK and unchanged since the person saw it
// (in.ChecklistSHA256), every bank balance confirmed as the book has it.
// It closes the year, writes the row of year_closings, opens year + 1
// when it is missing (YEAR_OPENED), carries the closing balance of every
// account of the closing, 0 included, into the opening balances of
// year + 1 as CARRIED (OPENING_SET/CARRIED each; a balance carried
// already with that value, as after a reopening, stays as it is)
// and writes YEAR_CLOSED/CLOSED. A conflict of carry_possible does not
// stop it when every conflict is correctable and has one correction in
// in.Corrections: the closing then books each (bookCarryCorrection). It
// checks no right: the caller does. With four eyes on (read in the same
// transaction) it changes nothing and answers ErrFourEyes: RequestClose
// asks for the closing then.
//
// Errors: ErrFourEyes and those of checkClose, ErrCategoryMissing,
// *CashNegativeError.
func (s *Store) CloseYear(ctx context.Context, year int, in CloseInput, sub string) (YearClosing, error) {
	var out YearClosing
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		on, err := fourEyes(ctx, tx)
		if err != nil {
			return err
		}
		if on {
			return ErrFourEyes
		}
		out, err = s.closeYear(ctx, tx, year, in, sub)
		return err
	})
	if err != nil {
		return YearClosing{}, err
	}
	return out, nil
}

// closeCheck is what checkClose found: the checklist, the balances of the
// closing, its hash, the corrections and the statements by account.
type closeCheck struct {
	ClosingCheck
	bals        []AccountBalance
	digest      string
	corrections map[string]CarryCorrectionInput
	statements  map[string]int64
}

// checkClose checks in tx that year may be closed with in, without
// changing anything.
//
// Errors: ErrYearNotFound, ErrYearClosed, ErrRestoreUnconfirmed,
// *ChecklistFailedError, ErrChecklistChanged, *BankMismatchError,
// ErrInvalid for an account twice in in.Bank or a correction out of
// form, twice or without a correctable conflict.
func (s *Store) checkClose(ctx context.Context, tx *sql.Tx, year int, in CloseInput) (closeCheck, error) {
	corrections, err := checkCorrections(in.Corrections)
	if err != nil {
		return closeCheck{}, err
	}
	state, err := yearState(ctx, tx, year)
	if err != nil {
		return closeCheck{}, err
	}
	if state != YearOpen {
		return closeCheck{}, ErrYearClosed
	}
	if err := s.checkRestore(ctx, tx); err != nil {
		return closeCheck{}, err
	}
	c, bals, err := s.closingCheck(ctx, tx, year)
	if err != nil {
		return closeCheck{}, err
	}
	failed := c.failed()
	if carryCovered(c, corrections) {
		failed = slices.DeleteFunc(failed, func(k string) bool { return k == CheckCarryPossible })
	}
	if len(failed) > 0 {
		return closeCheck{}, &ChecklistFailedError{Keys: failed}
	}
	digest := c.digest()
	if in.ChecklistSHA256 != digest {
		return closeCheck{}, ErrChecklistChanged
	}
	for id := range corrections {
		if !slices.ContainsFunc(c.Carry, func(cr ClosingCarry) bool { return cr.AccountID == id && cr.Conflict && cr.Correctable }) {
			return closeCheck{}, invalid("corrections")
		}
	}
	statements, err := matchBank(c.Bank, in.Bank)
	if err != nil {
		return closeCheck{}, err
	}
	return closeCheck{ClosingCheck: c, bals: bals, digest: digest, corrections: corrections, statements: statements}, nil
}

// closeYear is the effect of CloseYear in tx, after checkClose, as sub;
// ConfirmApproval runs it for the requesting account of a CLOSE_YEAR.
func (s *Store) closeYear(ctx context.Context, tx *sql.Tx, year int, in CloseInput, sub string) (YearClosing, error) {
	chk, err := s.checkClose(ctx, tx, year, in)
	if err != nil {
		return YearClosing{}, err
	}
	c, bals, digest, corrections, statements := chk.ClosingCheck, chk.bals, chk.digest, chk.corrections, chk.statements
	out := YearClosing{ID: s.newID(), Year: year, ClosedAt: formatTime(s.now()), ChainHead: c.ChainHead, EntryCount: c.EntryCount,
		CountsSHA256: c.CountsSHA256, CountCount: c.CountCount, Balances: []ClosingBalance{}, ChecklistSHA256: digest}
	for _, b := range bals {
		cb := ClosingBalance{AccountID: b.ID, ClosingCents: b.ClosingCents}
		if st, ok := statements[b.ID]; ok {
			cb.StatementCents = &st
		}
		out.Balances = append(out.Balances, cb)
	}
	next := year + 1
	if c.NextYearCreated {
		if _, err := tx.ExecContext(ctx, `INSERT INTO fiscal_years (year, state, opened_at, opened_by_sub) VALUES (?, ?, ?, ?)`,
			next, YearOpen, out.ClosedAt, nullable(sub)); err != nil {
			return YearClosing{}, fmt.Errorf("store: close year: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditYearOpened, strconv.Itoa(next), DetailCreated); err != nil {
			return YearClosing{}, err
		}
	}
	for _, cr := range c.Carry {
		if cr.CurrentCents != nil && *cr.CurrentCents == cr.CarriedCents && cr.CurrentSource != nil && *cr.CurrentSource == OpeningCarried {
			continue
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO opening_balances (account_id, year, amount_cents, source, set_by_sub, set_at) VALUES (?, ?, ?, ?, ?, ?)
			ON CONFLICT (account_id, year) DO UPDATE SET amount_cents = excluded.amount_cents, source = excluded.source,
				set_by_sub = excluded.set_by_sub, set_at = excluded.set_at`,
			cr.AccountID, next, cr.CarriedCents, OpeningCarried, nullable(sub), out.ClosedAt)
		if err != nil {
			return YearClosing{}, fmt.Errorf("store: carry: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditOpeningSet, openingObject(cr.AccountID, next), DetailCarried); err != nil {
			return YearClosing{}, err
		}
	}
	for _, cr := range c.Carry {
		corr, ok := corrections[cr.AccountID]
		if !ok {
			continue
		}
		cc, err := s.bookCarryCorrection(ctx, tx, year, out.ID, cr, corr, sub)
		if err != nil {
			return YearClosing{}, err
		}
		out.CarryCorrections = append(out.CarryCorrections, cc)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE fiscal_years SET state = ? WHERE year = ?`, YearClosed, year); err != nil {
		return YearClosing{}, fmt.Errorf("store: close year: %w", err)
	}
	balancesJSON, err := json.Marshal(out.Balances)
	if err != nil {
		return YearClosing{}, fmt.Errorf("store: close year: %w", err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO year_closings (id, year, closed_by_sub, closed_at, chain_head, entry_count, counts_sha256,
			count_count, balances, checklist_sha256, retain_until, closing_no)
			VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, (SELECT coalesce(max(closing_no), 0) + 1 FROM year_closings WHERE year = ?2))`,
		out.ID, year, nullable(sub), out.ClosedAt, out.ChainHead, out.EntryCount, out.CountsSHA256, out.CountCount, string(balancesJSON),
		digest, retention.RecordRetainUntil(year).Format(time.DateOnly))
	if err != nil {
		return YearClosing{}, fmt.Errorf("store: close year: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditYearClosed, strconv.Itoa(year), DetailClosed); err != nil {
		return YearClosing{}, err
	}
	return out, nil
}

// closeYearPayload is the payload of CLOSE_YEAR: what CloseYear gets,
// bank and corrections sorted by account, the reasons trimmed. The order
// of the fields is fixed, so that encoding/json writes the same bytes for
// the same content.
type closeYearPayload struct {
	Action          string                   `json:"action"`
	Year            int                      `json:"year"`
	ChecklistSHA256 string                   `json:"checklist_sha256"`
	Bank            []closeBankPayload       `json:"bank"`
	Corrections     []closeCorrectionPayload `json:"corrections"`
}

type closeBankPayload struct {
	AccountID      string `json:"account_id"`
	StatementCents int64  `json:"statement_cents"`
}

type closeCorrectionPayload struct {
	AccountID string `json:"account_id"`
	Area      string `json:"area"`
	Reason    string `json:"reason"`
}

// input is the CloseInput of p.
func (p closeYearPayload) input() CloseInput {
	in := CloseInput{ChecklistSHA256: p.ChecklistSHA256}
	for _, b := range p.Bank {
		in.Bank = append(in.Bank, BankStatement{AccountID: b.AccountID, StatementCents: b.StatementCents})
	}
	for _, c := range p.Corrections {
		in.Corrections = append(in.Corrections, CarryCorrectionInput{AccountID: c.AccountID, Area: c.Area, Reason: c.Reason})
	}
	return in
}

// RequestClose asks for the closing of year with in, as sub, in one
// immediate transaction that first lets due approvals expire. It checks
// what CloseYear checks (checkClose, same errors), then that no
// CLOSE_YEAR of the year is open (ErrApprovalPending). Nothing is closed.
// The payload holds the year, the hash of the checklist, the statements
// and the corrections (closeYearPayload); ErrInvalid when it would be
// longer than MaxApprovalPayload. It writes APPROVAL/REQUESTED. It does
// not read settings.four_eyes: the caller asks only when four eyes is on.
func (s *Store) RequestClose(ctx context.Context, year int, in CloseInput, sub string) (Approval, error) {
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		cc, err := s.checkClose(ctx, tx, year, in)
		if err != nil {
			return err
		}
		p := closeYearPayload{Action: ActionCloseYear, Year: year, ChecklistSHA256: cc.digest, Bank: []closeBankPayload{},
			Corrections: []closeCorrectionPayload{}}
		for id, cents := range cc.statements {
			p.Bank = append(p.Bank, closeBankPayload{AccountID: id, StatementCents: cents})
		}
		for id, c := range cc.corrections {
			p.Corrections = append(p.Corrections, closeCorrectionPayload{AccountID: id, Area: c.Area, Reason: c.Reason})
		}
		slices.SortFunc(p.Bank, func(a, b closeBankPayload) int { return strings.Compare(a.AccountID, b.AccountID) })
		slices.SortFunc(p.Corrections, func(a, b closeCorrectionPayload) int { return strings.Compare(a.AccountID, b.AccountID) })
		out, err = s.insertApproval(ctx, tx, ActionCloseYear, strconv.Itoa(year), p, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// matchBank checks the statements in against the bank list of the
// checklist and returns them by account.
func matchBank(want []BankBalance, in []BankStatement) (map[string]int64, error) {
	got := map[string]int64{}
	for _, st := range in {
		if _, twice := got[st.AccountID]; twice {
			return nil, invalid("bank")
		}
		got[st.AccountID] = st.StatementCents
	}
	var mismatch []string
	required := map[string]bool{}
	for _, b := range want {
		required[b.AccountID] = true
		if st, ok := got[b.AccountID]; !ok || st != b.ClosingCents {
			mismatch = append(mismatch, b.AccountID)
		}
	}
	for id := range got {
		if !required[id] {
			mismatch = append(mismatch, id)
		}
	}
	if len(mismatch) > 0 {
		return nil, &BankMismatchError{Accounts: sortedSet(mismatch)}
	}
	return got, nil
}

// yearClosings returns the closings of year in the order they were made
// (closing_no), so the last one counts even if the clock went back.
func yearClosings(ctx context.Context, q querier, year int) ([]YearClosing, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, year, closed_at, chain_head, entry_count, counts_sha256, count_count, balances, checklist_sha256
		FROM year_closings WHERE year = ? ORDER BY closing_no`, year)
	if err != nil {
		return nil, fmt.Errorf("store: year closings: %w", err)
	}
	defer rows.Close()
	out := []YearClosing{}
	for rows.Next() {
		var c YearClosing
		var bals string
		if err := rows.Scan(&c.ID, &c.Year, &c.ClosedAt, &c.ChainHead, &c.EntryCount, &c.CountsSHA256, &c.CountCount, &bals, &c.ChecklistSHA256); err != nil {
			return nil, fmt.Errorf("store: year closings: %w", err)
		}
		if err := json.Unmarshal([]byte(bals), &c.Balances); err != nil {
			return nil, fmt.Errorf("store: year closings: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: year closings: %w", err)
	}
	return out, nil
}

// ClosingsBy reports whether sub closed a year whose closing is still
// kept: /vos/erase names year_closings in retained then.
func (s *Store) ClosingsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	if err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM year_closings WHERE closed_by_sub = ?)`, sub).Scan(&found); err != nil {
		return false, fmt.Errorf("store: closings by: %w", err)
	}
	return found, nil
}
