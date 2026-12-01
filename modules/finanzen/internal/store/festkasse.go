package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// The texts of the transfers that open and close a cash box. They are
// records of the club, not texts of the UI, so they are German only, as
// TakingsText.
const (
	ChangeMoneyText = "Wechselgeld"
	CloseReturnText = "Kassenbestand bei Schließung"
)

var (
	// ErrNotCounted means the last count of a cash box to close is not on
	// the day of closing (or there is none).
	ErrNotCounted = errors.New("store: not counted on the day")
	// ErrCountStale means the cash box to close has an entry after its
	// last count or after the day of closing, or its balance is no longer
	// the counted one.
	ErrCountStale = errors.New("store: count stale")
	// ErrCountNewYear means the cash box to close was counted in a year
	// before a later year that already has an opening balance for it:
	// the return into the year of the count would contradict it.
	ErrCountNewYear = errors.New("store: count before a new year")
)

// TargetCountedError means the account a closed cash box gives its
// balance to is a cash box counted on Day, a day after the count of the
// closing: the return would change the balance of that count.
type TargetCountedError struct{ Day string }

func (e *TargetCountedError) Error() string { return "store: target counted on " + e.Day }

// FestkasseInput is POST /api/festkassen: a cash box with open till and
// its change money from FromAccountID on BookedOn (F3a-ii).
type FestkasseInput struct {
	Code          string  `json:"code"`
	Name          string  `json:"name"`
	DefaultArea   *string `json:"default_area"`
	FromAccountID string  `json:"from_account_id"`
	AmountCents   int64   `json:"amount_cents"`
	BookedOn      string  `json:"booked_on"`
}

// CashBoxResult is the account a cash box was opened or closed on and
// the entries of its transfer: none without an amount.
type CashBoxResult struct {
	Account Account `json:"account"`
	Entries []Entry `json:"entries"`
}

// DefaultFestkasseArea is the default area of a cash box of a fest: the
// sale of food and drink is a wirtschaftlicher Geschäftsbetrieb.
const DefaultFestkasseArea = "WGB"

// ErrCashBoxChanged means the cash box of a CLOSE_CASH_BOX has another
// last count or another balance on the day than the request named.
var ErrCashBoxChanged = errors.New("store: cash box changed")

// openCashBoxPayload is the payload of OPEN_CASH_BOX and the checked
// input of an opening: default_area resolved. The order of the fields is
// fixed (reversePayload).
type openCashBoxPayload struct {
	Action        string `json:"action"`
	Code          string `json:"code"`
	Name          string `json:"name"`
	DefaultArea   string `json:"default_area"`
	FromAccountID string `json:"from_account_id"`
	AmountCents   int64  `json:"amount_cents"`
	BookedOn      string `json:"booked_on"`
}

// closeCashBoxPayload is the payload of CLOSE_CASH_BOX: count_id, the
// last count of the cash box, and amount_cents, the balance that goes
// back, are the state the confirmation is bound to.
type closeCashBoxPayload struct {
	Action      string `json:"action"`
	AccountID   string `json:"account_id"`
	ToAccountID string `json:"to_account_id"`
	Day         string `json:"day"`
	CountID     string `json:"count_id"`
	AmountCents int64  `json:"amount_cents"`
}

// festkasseOpening checks in as OpenFestkasse does before its
// transaction and returns it as the payload of OPEN_CASH_BOX.
func (s *Store) festkasseOpening(in FestkasseInput) (openCashBoxPayload, error) {
	area := DefaultFestkasseArea
	if in.DefaultArea != nil {
		area = *in.DefaultArea
	}
	acct, err := festkasseAccount(in.Code, in.Name, area)
	if err != nil {
		return openCashBoxPayload{}, err
	}
	day, ok := parseDay(in.BookedOn)
	if !ok || day.After(s.Today()) {
		return openCashBoxPayload{}, invalid("booked_on")
	}
	if in.AmountCents < 0 || in.AmountCents > MaxEntryCents {
		return openCashBoxPayload{}, invalid("amount_cents")
	}
	if in.AmountCents > 0 && in.FromAccountID == "" {
		return openCashBoxPayload{}, invalid("from_account_id")
	}
	return openCashBoxPayload{Action: ActionOpenCashBox, Code: acct.Code, Name: acct.Name, DefaultArea: area,
		FromAccountID: in.FromAccountID, AmountCents: in.AmountCents, BookedOn: in.BookedOn}, nil
}

// festkasseAccount is the account of a cash box with open till, checked.
func festkasseAccount(code, name, area string) (AccountInput, error) {
	mode := CashOpenTill
	return AccountInput{Code: code, Name: name, Kind: KindCash, CashMode: &mode, DefaultArea: &area}.validate()
}

// OpenFestkasse creates the cash box of in (CASH, OPEN_TILL, active,
// without opening balance) and books AmountCents from FromAccountID to
// it on BookedOn as sub, in one transaction: a transfer like any other
// (restore, year, active accounts, counted days, cash never below 0). An
// amount of 0 creates the account only. With four eyes on (read in the
// same transaction) it changes nothing and answers ErrFourEyes:
// RequestOpenFestkasse asks for the opening then.
func (s *Store) OpenFestkasse(ctx context.Context, in FestkasseInput, sub string) (CashBoxResult, error) {
	p, err := s.festkasseOpening(in)
	if err != nil {
		return CashBoxResult{}, err
	}
	var out CashBoxResult
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		on, err := fourEyes(ctx, tx)
		if err != nil {
			return err
		}
		if on {
			return ErrFourEyes
		}
		out, err = s.openFestkasse(ctx, tx, p, sub)
		return err
	})
	if err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
}

// openFestkasse is the effect of an opening in tx, as sub.
func (s *Store) openFestkasse(ctx context.Context, tx *sql.Tx, p openCashBoxPayload, sub string) (CashBoxResult, error) {
	acct, err := festkasseAccount(p.Code, p.Name, p.DefaultArea)
	if err != nil {
		return CashBoxResult{}, err
	}
	out := CashBoxResult{Entries: []Entry{}}
	if out.Account, err = s.createAccount(ctx, tx, acct, sub); err != nil {
		return CashBoxResult{}, err
	}
	if p.AmountCents == 0 {
		return out, nil
	}
	out.Entries, err = s.book(ctx, tx, []NewEntry{{Kind: BookTransfer, AccountID: p.FromAccountID, ToAccountID: &out.Account.ID,
		BookedOn: p.BookedOn, Text: ChangeMoneyText + " " + acct.Name, AmountCents: p.AmountCents}}, Source{Kind: SourceManual}, sub)
	if err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
}

// RequestOpenFestkasse asks for the opening of in as sub, in one
// immediate transaction that first lets due approvals expire. It runs
// the effect of OpenFestkasse in a savepoint it rolls back, so the
// errors are the same and no account, entry, number or row of the audit
// log stays; then no OPEN_CASH_BOX of the code may be open
// (ErrApprovalPending). The approval names the code. It writes
// APPROVAL/REQUESTED. It does not read settings.four_eyes: the caller
// asks only when four eyes is on.
func (s *Store) RequestOpenFestkasse(ctx context.Context, in FestkasseInput, sub string) (Approval, error) {
	p, err := s.festkasseOpening(in)
	if err != nil {
		return Approval{}, err
	}
	var out Approval
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		if err := dryRun(ctx, tx, func() error {
			_, err := s.openFestkasse(ctx, tx, p, sub)
			return err
		}); err != nil {
			return err
		}
		out, err = s.insertApproval(ctx, tx, ActionOpenCashBox, p.Code, p, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// dryRun runs fn in a savepoint of tx and rolls it back whatever fn
// returns: what fn wrote is gone, its error stays.
func dryRun(ctx context.Context, tx *sql.Tx, fn func() error) error {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT dry_run`); err != nil {
		return fmt.Errorf("store: dry run: %w", err)
	}
	result := fn()
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO dry_run`); err != nil {
		return fmt.Errorf("store: dry run: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `RELEASE dry_run`); err != nil {
		return fmt.Errorf("store: dry run: %w", err)
	}
	return result
}

// CloseCashBox closes the active cash box id on day as sub, in one
// transaction: its last count lies on day, no entry came after it or
// after day (ErrNotCounted, ErrCountStale), no later year has an opening
// balance for it (ErrCountNewYear), and a cash box toID was not counted
// after day (*TargetCountedError). Then the whole balance goes to toID
// as a transfer on day (none at 0), its TRANSFER_OUT half is marked in
// cash_box_closings for the audit page, and the account is deactivated
// (ACCOUNT_CHANGED/DEACTIVATED). toID is an existing other account
// (ErrInvalid otherwise). day may lie before today (R3-j, 2026-11-27):
// the return is booked on the day of the count, as any entry written
// later, so it may be late. With four eyes on (read in the same
// transaction) it changes nothing and answers ErrFourEyes:
// RequestCloseCashBox asks for the closing then.
func (s *Store) CloseCashBox(ctx context.Context, id, toID, day, sub string) (CashBoxResult, error) {
	var out CashBoxResult
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		on, err := fourEyes(ctx, tx)
		if err != nil {
			return err
		}
		if on {
			return ErrFourEyes
		}
		out, err = s.closeCashBox(ctx, tx, id, toID, day, sub)
		return err
	})
	if err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
}

// RequestCloseCashBox asks for the closing of the cash box id on day to
// toID as sub, in one immediate transaction that first lets due
// approvals expire. It checks what CloseCashBox checks (checkClosing,
// same errors), then that no CLOSE_CASH_BOX of the account is open
// (ErrApprovalPending). Nothing is booked or deactivated. The payload
// holds the last count and the balance that would go back. It writes
// APPROVAL/REQUESTED. It does not read settings.four_eyes: the caller
// asks only when four eyes is on.
func (s *Store) RequestCloseCashBox(ctx context.Context, id, toID, day, sub string) (Approval, error) {
	var out Approval
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := s.expireDue(ctx, tx, approvalTable); err != nil {
			return err
		}
		c, err := s.checkClosing(ctx, tx, id, toID, day)
		if err != nil {
			return err
		}
		out, err = s.insertApproval(ctx, tx, ActionCloseCashBox, id, closeCashBoxPayload{Action: ActionCloseCashBox, AccountID: id,
			ToAccountID: toID, Day: day, CountID: c.countID, AmountCents: c.cents}, sub)
		return err
	})
	if err != nil {
		return Approval{}, err
	}
	return out, nil
}

// closing is what checkClosing found: the cash box, its last count and
// the balance on the day of closing.
type closing struct {
	account Account
	countID string
	cents   int64
}

// checkClosing checks the closing of the cash box id on day to toID in
// tx as CloseCashBox describes it.
func (s *Store) checkClosing(ctx context.Context, tx *sql.Tx, id, toID, day string) (closing, error) {
	d, ok := parseDay(day)
	if !ok || d.After(s.Today()) {
		return closing{}, invalid("day")
	}
	if toID == "" || toID == id {
		return closing{}, invalid("to_account_id")
	}
	if err := s.checkRestore(ctx, tx); err != nil {
		return closing{}, err
	}
	a, err := cashAccount(ctx, tx, id)
	if err != nil {
		return closing{}, err
	}
	if !a.Active {
		return closing{}, ErrAccountInactive
	}
	switch _, err := checkAccount(ctx, tx, toID); {
	case errors.Is(err, ErrUnknownAccount):
		return closing{}, invalid("to_account_id")
	case err != nil:
		return closing{}, err
	}
	if err := checkYear(ctx, tx, d.Year()); err != nil {
		return closing{}, err
	}
	var countID, countedOn string
	var counted int64
	var countYear, afterSeq int
	var countEntry *string
	err = tx.QueryRowContext(ctx, `SELECT id, counted_on, counted_cents, year, after_seq, entry_id FROM cash_counts WHERE account_id = ?
		ORDER BY `+lastCountOrder+` LIMIT 1`, id).Scan(&countID, &countedOn, &counted, &countYear, &afterSeq, &countEntry)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return closing{}, ErrNotCounted
	case err != nil:
		return closing{}, fmt.Errorf("store: close cash box: %w", err)
	case countedOn != day:
		return closing{}, ErrNotCounted
	}
	// The entry of the count itself comes after after_seq.
	var later bool
	err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries WHERE account_id = ?1
		AND (booked_on > ?2 OR (year = ?3 AND chain_seq > ?4 AND id IS NOT ?5)))`, id, day, countYear, afterSeq, countEntry).Scan(&later)
	if err != nil {
		return closing{}, fmt.Errorf("store: close cash box: %w", err)
	}
	if later {
		return closing{}, ErrCountStale
	}
	// A later year knows the box by its opening balance only: a carry
	// or one set by hand would no longer match a return into the year
	// of the count.
	var opened bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM opening_balances WHERE account_id = ? AND year > ?)`, id, countYear).Scan(&opened); err != nil {
		return closing{}, fmt.Errorf("store: close cash box: %w", err)
	}
	if opened {
		return closing{}, ErrCountNewYear
	}
	var targetCounted *string
	if err := tx.QueryRowContext(ctx, `SELECT max(counted_on) FROM cash_counts WHERE account_id = ? AND counted_on > ?`, toID, day).Scan(&targetCounted); err != nil {
		return closing{}, fmt.Errorf("store: close cash box: %w", err)
	}
	if targetCounted != nil {
		return closing{}, &TargetCountedError{Day: *targetCounted}
	}
	p, err := s.preview(ctx, tx, id, day)
	if err != nil {
		return closing{}, err
	}
	if p.BookCents != counted {
		return closing{}, ErrCountStale
	}
	return closing{account: a, countID: countID, cents: p.BookCents}, nil
}

// lastCountOrder orders the counts of an account, the last one first.
const lastCountOrder = `counted_on DESC, created_at DESC, rowid DESC`

// closeCashBox is the effect of a closing in tx, as sub, with the checks
// of checkClosing.
func (s *Store) closeCashBox(ctx context.Context, tx *sql.Tx, id, toID, day, sub string) (CashBoxResult, error) {
	c, err := s.checkClosing(ctx, tx, id, toID, day)
	if err != nil {
		return CashBoxResult{}, err
	}
	out := CashBoxResult{Entries: []Entry{}}
	if c.cents > 0 {
		out.Entries, err = s.book(ctx, tx, []NewEntry{{Kind: BookTransfer, AccountID: id, ToAccountID: &toID, BookedOn: day,
			Text: CloseReturnText + " " + c.account.Name, AmountCents: c.cents}}, Source{Kind: SourceManual}, sub)
		if err != nil {
			return CashBoxResult{}, err
		}
		// book returns the TRANSFER_OUT half first; the trigger refuses
		// any other entry.
		ret := out.Entries[0]
		if _, err := tx.ExecContext(ctx, `INSERT INTO cash_box_closings (entry_id, account_id, closed_on, created_at, retain_until)
			VALUES (?, ?, ?, ?, ?)`, ret.ID, id, ret.BookedOn, ret.CreatedAt, ret.RetainUntil); err != nil {
			return CashBoxResult{}, fmt.Errorf("store: close cash box: %w", err)
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE accounts SET active = 0 WHERE id = ?`, id); err != nil {
		return CashBoxResult{}, fmt.Errorf("store: close cash box: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditAccountChanged, id, DetailDeactivated); err != nil {
		return CashBoxResult{}, err
	}
	if out.Account, err = readAccount(ctx, tx, id); err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
}

// cashBoxState is the check value of a CLOSE_CASH_BOX in tx: the last
// count of the cash box ("" without one) and its balance at the end of
// day.
func (s *Store) cashBoxState(ctx context.Context, tx *sql.Tx, id, day string) (string, int64, error) {
	var countID string
	err := tx.QueryRowContext(ctx, `SELECT id FROM cash_counts WHERE account_id = ? ORDER BY `+lastCountOrder+` LIMIT 1`, id).Scan(&countID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", 0, fmt.Errorf("store: cash box state: %w", err)
	}
	p, err := s.preview(ctx, tx, id, day)
	if err != nil {
		return "", 0, err
	}
	return countID, p.BookCents, nil
}

// The occasions of a reminder to count (R3-h).
const (
	// ReminderLedger: a cash box with single entries, ReminderEvery days
	// after its last count (or its first day without one).
	ReminderLedger = "LEDGER"
	// ReminderTill: an open till with entries on a day after its last
	// count, the day before today or earlier.
	ReminderTill = "TILL"
	// ReminderYearEnd: from December 27th, every cash box with a balance.
	ReminderYearEnd = "YEAR_END"
)

// ReminderEvery is the rhythm of ReminderLedger in days.
const ReminderEvery = 31

// CountReminder is a reminder to count that is due and was not taken by
// the core yet. Days is the number of days without a count (LEDGER), 0
// otherwise; RoleIDs are the roles of the sub cash box of the account.
type CountReminder struct {
	AccountID string
	Code      string
	Name      string
	Occasion  string
	DueOn     string
	Days      int
	RoleIDs   []string
}

// DueCountReminders returns the reminders to count that are due today
// for the active cash boxes, by code, without those MarkCountReminder
// remembered.
func (s *Store) DueCountReminders(ctx context.Context) ([]CountReminder, error) {
	today := s.Today()
	todayISO := today.Format(time.DateOnly)
	var out []CountReminder
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		rows, err := tx.QueryContext(ctx, `SELECT id, code, name, cash_mode FROM accounts WHERE kind = ? AND active = 1 AND cash_mode IS NOT NULL ORDER BY code`, KindCash)
		if err != nil {
			return fmt.Errorf("store: count reminders: %w", err)
		}
		var boxes []CountReminder
		var modes []string
		for rows.Next() {
			var r CountReminder
			var mode string
			if err := rows.Scan(&r.AccountID, &r.Code, &r.Name, &mode); err != nil {
				rows.Close()
				return fmt.Errorf("store: count reminders: %w", err)
			}
			boxes, modes = append(boxes, r), append(modes, mode)
		}
		if err := rows.Close(); err != nil {
			return fmt.Errorf("store: count reminders: %w", err)
		}
		for i, box := range boxes {
			due, err := s.dueFor(ctx, tx, box, modes[i], today, todayISO)
			if err != nil {
				return err
			}
			for _, r := range due {
				var sent bool
				if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM count_reminders WHERE account_id = ? AND occasion = ? AND due_on = ?)`,
					r.AccountID, r.Occasion, r.DueOn).Scan(&sent); err != nil {
					return fmt.Errorf("store: count reminders: %w", err)
				}
				if sent {
					continue
				}
				if r.RoleIDs, err = subCashRoles(ctx, tx, r.AccountID); err != nil {
					return err
				}
				out = append(out, r)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// dueFor is the reminders of the cash box box with mode that are due on
// today, sent or not.
func (s *Store) dueFor(ctx context.Context, tx *sql.Tx, box CountReminder, mode string, today time.Time, todayISO string) ([]CountReminder, error) {
	var out []CountReminder
	var last *string
	if err := tx.QueryRowContext(ctx, `SELECT max(counted_on) FROM cash_counts WHERE account_id = ?`, box.AccountID).Scan(&last); err != nil {
		return nil, fmt.Errorf("store: count reminders: %w", err)
	}
	switch mode {
	case CashLedger:
		base := last
		if base == nil {
			err := tx.QueryRowContext(ctx, `SELECT min(d) FROM (SELECT min(booked_on) AS d FROM entries WHERE account_id = ?1
				UNION ALL SELECT printf('%04d-01-01', year) FROM opening_balances WHERE account_id = ?1 AND amount_cents <> 0)`, box.AccountID).Scan(&base)
			if err != nil {
				return nil, fmt.Errorf("store: count reminders: %w", err)
			}
		}
		if base == nil {
			break
		}
		from, ok := parseDay(*base)
		if !ok {
			break
		}
		days := int(today.Sub(from).Hours() / 24)
		if k := days / ReminderEvery; k >= 1 {
			r := box
			r.Occasion, r.Days = ReminderLedger, k*ReminderEvery
			r.DueOn = from.AddDate(0, 0, r.Days).Format(time.DateOnly)
			out = append(out, r)
		}
	case CashOpenTill:
		after := ""
		if last != nil {
			after = *last
		}
		var day *string
		if err := tx.QueryRowContext(ctx, `SELECT min(booked_on) FROM entries WHERE account_id = ? AND booked_on > ? AND booked_on < ?`,
			box.AccountID, after, todayISO).Scan(&day); err != nil {
			return nil, fmt.Errorf("store: count reminders: %w", err)
		}
		if day != nil {
			r := box
			r.Occasion, r.DueOn = ReminderTill, *day
			out = append(out, r)
		}
	}
	if today.Month() == time.December && today.Day() >= 27 {
		yearEnd := fmt.Sprintf("%04d-12-31", today.Year())
		if last != nil && *last == yearEnd {
			return out, nil
		}
		opening, err := openingOf(ctx, tx, box.AccountID, today.Year())
		if err != nil {
			return nil, err
		}
		sum, err := sideSums(ctx, tx, box.AccountID, today.Year(), "")
		if err != nil {
			return nil, err
		}
		if sum.balance(opening) != 0 {
			r := box
			r.Occasion, r.DueOn = ReminderYearEnd, yearEnd
			out = append(out, r)
		}
	}
	return out, nil
}

// MarkCountReminder remembers that the core took the reminder of the
// account for occasion and dueOn; DueCountReminders leaves it out then.
func (s *Store) MarkCountReminder(ctx context.Context, accountID, occasion, dueOn string) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO count_reminders (account_id, occasion, due_on, sent_at) VALUES (?, ?, ?, ?)
		ON CONFLICT DO NOTHING`, accountID, occasion, dueOn, formatTime(s.now()))
	if err != nil {
		return fmt.Errorf("store: mark count reminder: %w", err)
	}
	return nil
}

// CountReminderYears is the period of a row of count_reminders.
const CountReminderYears = 1

// PurgeCountReminders deletes the rows of count_reminders sent more than
// CountReminderYears ago and returns their number.
func (s *Store) PurgeCountReminders(ctx context.Context) (int, error) {
	cut := formatTime(s.now().AddDate(-CountReminderYears, 0, 0))
	return rowsAffected(s.db.ExecContext(ctx, `DELETE FROM count_reminders WHERE sent_at < ?`, cut))
}
