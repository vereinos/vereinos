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

// OpenFestkasse creates the cash box of in (CASH, OPEN_TILL, active,
// without opening balance) and books AmountCents from FromAccountID to
// it on BookedOn as sub, in one transaction: a transfer like any other
// (restore, year, active accounts, counted days, cash never below 0). An
// amount of 0 creates the account only.
func (s *Store) OpenFestkasse(ctx context.Context, in FestkasseInput, sub string) (CashBoxResult, error) {
	area := DefaultFestkasseArea
	if in.DefaultArea != nil {
		area = *in.DefaultArea
	}
	mode := CashOpenTill
	acct, err := AccountInput{Code: in.Code, Name: in.Name, Kind: KindCash, CashMode: &mode, DefaultArea: &area}.validate()
	if err != nil {
		return CashBoxResult{}, err
	}
	day, ok := parseDay(in.BookedOn)
	if !ok || day.After(s.Today()) {
		return CashBoxResult{}, invalid("booked_on")
	}
	if in.AmountCents < 0 || in.AmountCents > MaxEntryCents {
		return CashBoxResult{}, invalid("amount_cents")
	}
	if in.AmountCents > 0 && in.FromAccountID == "" {
		return CashBoxResult{}, invalid("from_account_id")
	}
	out := CashBoxResult{Entries: []Entry{}}
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if out.Account, err = s.createAccount(ctx, tx, acct, sub); err != nil {
			return err
		}
		if in.AmountCents == 0 {
			return nil
		}
		out.Entries, err = s.book(ctx, tx, []NewEntry{{Kind: BookTransfer, AccountID: in.FromAccountID, ToAccountID: &out.Account.ID,
			BookedOn: in.BookedOn, Text: ChangeMoneyText + " " + acct.Name, AmountCents: in.AmountCents}}, Source{Kind: SourceManual}, sub)
		return err
	})
	if err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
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
// later, so it may be late.
func (s *Store) CloseCashBox(ctx context.Context, id, toID, day, sub string) (CashBoxResult, error) {
	d, ok := parseDay(day)
	if !ok || d.After(s.Today()) {
		return CashBoxResult{}, invalid("day")
	}
	if toID == "" || toID == id {
		return CashBoxResult{}, invalid("to_account_id")
	}
	out := CashBoxResult{Entries: []Entry{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		a, err := cashAccount(ctx, tx, id)
		if err != nil {
			return err
		}
		if !a.Active {
			return ErrAccountInactive
		}
		switch _, err := checkAccount(ctx, tx, toID); {
		case errors.Is(err, ErrUnknownAccount):
			return invalid("to_account_id")
		case err != nil:
			return err
		}
		if err := checkYear(ctx, tx, d.Year()); err != nil {
			return err
		}
		var countedOn string
		var counted int64
		var countYear, afterSeq int
		var countEntry *string
		err = tx.QueryRowContext(ctx, `SELECT counted_on, counted_cents, year, after_seq, entry_id FROM cash_counts WHERE account_id = ?
			ORDER BY counted_on DESC, created_at DESC, rowid DESC LIMIT 1`, id).Scan(&countedOn, &counted, &countYear, &afterSeq, &countEntry)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			return ErrNotCounted
		case err != nil:
			return fmt.Errorf("store: close cash box: %w", err)
		case countedOn != day:
			return ErrNotCounted
		}
		// The entry of the count itself comes after after_seq.
		var later bool
		err = tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries WHERE account_id = ?1
			AND (booked_on > ?2 OR (year = ?3 AND chain_seq > ?4 AND id IS NOT ?5)))`, id, day, countYear, afterSeq, countEntry).Scan(&later)
		if err != nil {
			return fmt.Errorf("store: close cash box: %w", err)
		}
		if later {
			return ErrCountStale
		}
		// A later year knows the box by its opening balance only: a carry
		// or one set by hand would no longer match a return into the year
		// of the count.
		var opened bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM opening_balances WHERE account_id = ? AND year > ?)`, id, countYear).Scan(&opened); err != nil {
			return fmt.Errorf("store: close cash box: %w", err)
		}
		if opened {
			return ErrCountNewYear
		}
		var targetCounted *string
		if err := tx.QueryRowContext(ctx, `SELECT max(counted_on) FROM cash_counts WHERE account_id = ? AND counted_on > ?`, toID, day).Scan(&targetCounted); err != nil {
			return fmt.Errorf("store: close cash box: %w", err)
		}
		if targetCounted != nil {
			return &TargetCountedError{Day: *targetCounted}
		}
		p, err := s.preview(ctx, tx, id, day)
		if err != nil {
			return err
		}
		if p.BookCents != counted {
			return ErrCountStale
		}
		if p.BookCents > 0 {
			out.Entries, err = s.book(ctx, tx, []NewEntry{{Kind: BookTransfer, AccountID: id, ToAccountID: &toID, BookedOn: day,
				Text: CloseReturnText + " " + a.Name, AmountCents: p.BookCents}}, Source{Kind: SourceManual}, sub)
			if err != nil {
				return err
			}
			// book returns the TRANSFER_OUT half first; the trigger refuses
			// any other entry.
			ret := out.Entries[0]
			if _, err := tx.ExecContext(ctx, `INSERT INTO cash_box_closings (entry_id, account_id, closed_on, created_at, retain_until)
				VALUES (?, ?, ?, ?, ?)`, ret.ID, id, ret.BookedOn, ret.CreatedAt, ret.RetainUntil); err != nil {
				return fmt.Errorf("store: close cash box: %w", err)
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE accounts SET active = 0 WHERE id = ?`, id); err != nil {
			return fmt.Errorf("store: close cash box: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditAccountChanged, id, DetailDeactivated); err != nil {
			return err
		}
		out.Account, err = readAccount(ctx, tx, id)
		return err
	})
	if err != nil {
		return CashBoxResult{}, err
	}
	return out, nil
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
