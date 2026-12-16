package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/importcsv"
	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// ImportTimeout bounds the one transaction of an import (F1c); past it
// everything is rolled back (ErrImportTimeout). It stays below the 15 s
// the proxy of the core waits for an answer, so that a slow machine sees
// import_timeout and not a proxy error; 5 000 transfer rows took 4.7 s
// on a machine under load.
const ImportTimeout = 12 * time.Second

// AuditImportDone is the action of an import taken over: object the
// import, detail IMPORT. The number of entries stands in imports.
const AuditImportDone = "IMPORT_DONE"

// The codes of the errors of a row the database finds, beside those of
// importcsv.
const (
	CodeAccountInactive    = "account_inactive"
	CodeUnknownCategory    = "unknown_category"
	CodeCategoryInactive   = "category_inactive"
	CodeCategoryDirection  = "category_direction"
	CodeUnknownCostCenter  = "unknown_cost_center"
	CodeCostCenterInactive = "cost_center_inactive"
	CodeDayCounted         = "day_counted"
	CodeCashNegative       = "cash_negative"
	CodeOpeningMissing     = "opening_missing"
	CodeEndBalanceMissing  = "end_balance_missing"
	// CodeRejected is any other refusal of the booking of a row.
	CodeRejected = "rejected"
)

var (
	// ErrImportTimeout means the transaction of an import ran out of
	// ImportTimeout or waited for the database too long; nothing was
	// written.
	ErrImportTimeout = errors.New("store: import timeout")
	// ErrImportBusy means another import (preview or commit) is running;
	// nothing was checked.
	ErrImportBusy = errors.New("store: import busy")
	// ErrAlreadyImported means the file was imported into the year
	// before (*AlreadyImportedError names that import).
	ErrAlreadyImported = errors.New("store: already imported")
	// ErrImportInvalid means rows or accounts have errors
	// (*ImportInvalidError lists them).
	ErrImportInvalid = errors.New("store: import invalid")
	// ErrEndBalanceMismatch means a balance after the import differs
	// from the one stated (*EndBalanceMismatchError lists the accounts).
	ErrEndBalanceMismatch = errors.New("store: end balance mismatch")
)

// ImportRef names an import.
type ImportRef struct {
	ImportID  string `json:"import_id"`
	CreatedAt string `json:"created_at"`
}

// AlreadyImportedError is ErrAlreadyImported with the import before.
type AlreadyImportedError struct{ ImportRef }

func (e *AlreadyImportedError) Error() string { return ErrAlreadyImported.Error() }

// Is makes errors.Is(err, ErrAlreadyImported) true.
func (e *AlreadyImportedError) Is(target error) bool { return target == ErrAlreadyImported }

// ImportInvalidError is ErrImportInvalid with the errors the database
// found (those of the file come from the caller).
type ImportInvalidError struct{ Errors []importcsv.RowError }

func (e *ImportInvalidError) Error() string { return ErrImportInvalid.Error() }

// Is makes errors.Is(err, ErrImportInvalid) true.
func (e *ImportInvalidError) Is(target error) bool { return target == ErrImportInvalid }

// EndBalanceMismatchError is ErrEndBalanceMismatch with every account.
type EndBalanceMismatchError struct{ Accounts []ImportAccount }

func (e *EndBalanceMismatchError) Error() string { return ErrEndBalanceMismatch.Error() }

// Is makes errors.Is(err, ErrEndBalanceMismatch) true.
func (e *EndBalanceMismatchError) Is(target error) bool { return target == ErrEndBalanceMismatch }

// ImportInput is a file mapped by importcsv for the year Year: the
// SHA-256 of the raw file, the items of the rows without errors, the
// rows with a mapped cell and those skipped. Blocked says the file has
// errors of rows: nothing is booked then. EndBalances is the balance
// after the import per account the caller states.
type ImportInput struct {
	Year        int
	FileSHA256  string
	Items       []importcsv.Item
	Rows        int
	Skipped     int
	Blocked     bool
	EndBalances map[string]int64
	Commit      bool
}

// ImportAccount is an account of an import: those of the rows (an end
// balance required), counter accounts of transfers and accounts with a
// stated balance. BalanceAfterCents is opening + existing + in − out;
// DifferenceCents is BalanceAfterCents − StatedCents, nil without a
// stated balance.
type ImportAccount struct {
	AccountID         string `json:"account_id"`
	Code              string `json:"code"`
	Required          bool   `json:"required"`
	OpeningCents      *int64 `json:"opening_cents"`
	ExistingCount     int    `json:"existing_count"`
	ExistingCents     int64  `json:"existing_cents"`
	ImportInCents     int64  `json:"import_in_cents"`
	ImportOutCents    int64  `json:"import_out_cents"`
	BalanceAfterCents int64  `json:"balance_after_cents"`
	StatedCents       *int64 `json:"stated_cents"`
	DifferenceCents   *int64 `json:"difference_cents"`
}

// ImportOutcome is what Import found and, on commit, did. Items are
// those without an error of the database, with the area of the category
// where the mapping set none. Already is the import of the same file
// into the year, nil when there is none.
type ImportOutcome struct {
	Items     []importcsv.Item
	Errors    []importcsv.RowError
	Accounts  []ImportAccount
	Already   *ImportRef
	ImportID  string
	Entries   int
	Transfers int
}

// ImportRow is a row of imports as GET /api/years/{year}/imports shows
// it: no sub.
type ImportRow struct {
	ID           string `json:"id"`
	Year         int    `json:"year"`
	FileSHA256   string `json:"file_sha256"`
	RowCount     int    `json:"row_count"`
	EntryCount   int    `json:"entry_count"`
	SkippedCount int    `json:"skipped_count"`
	CreatedAt    string `json:"created_at"`
}

var sha256Pattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// errImportPreview rolls the transaction of a preview back.
var errImportPreview = errors.New("store: preview")

// Import checks in against the database and books it in one immediate
// transaction bounded by ImportTimeout, through the same function as a
// booking by hand (book, source IMPORT): open year, active accounts,
// categories and their direction, counted days, cash boxes never below
// 0, the restore lock, the hash chain. Bookings go in order of day and
// line. A preview (Commit false) is rolled back always: it uses no
// number, writes no row of imports and no audit. A commit writes
// imports and IMPORT_DONE, but only without any error and with every
// stated balance met: else *ImportInvalidError or
// *EndBalanceMismatchError and nothing is written. The same file in
// the year again is *AlreadyImportedError; a year not open
// ErrYearNotOpen or ErrYearClosed. One import runs at a time: another
// one fails at once with ErrImportBusy, so that imports never hold both
// connections of the pool and the write lock in turn.
func (s *Store) Import(ctx context.Context, in ImportInput, sub string) (ImportOutcome, error) {
	if !sha256Pattern.MatchString(in.FileSHA256) || len(in.Items) > 2*importcsv.MaxRows {
		return ImportOutcome{}, invalid("import")
	}
	if !s.importMu.TryLock() {
		return ImportOutcome{}, ErrImportBusy
	}
	defer s.importMu.Unlock()
	timeout := s.importTimeout
	if timeout <= 0 {
		timeout = ImportTimeout
	}
	tctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	var out ImportOutcome
	err := inTx(tctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.importTx(tctx, tx, in, sub)
		if err != nil {
			return err
		}
		if s.importHook != nil {
			s.importHook()
		}
		if err := tctx.Err(); err != nil {
			return err
		}
		if !in.Commit {
			return errImportPreview
		}
		return nil
	})
	switch {
	case errors.Is(err, errImportPreview):
		// The trial booking is gone: no import, no entries.
		out.ImportID, out.Entries, out.Transfers = "", 0, 0
		return out, nil
	case err != nil && (errors.Is(tctx.Err(), context.DeadlineExceeded) || strings.Contains(err.Error(), "SQLITE_BUSY")):
		return ImportOutcome{}, ErrImportTimeout
	case err != nil:
		return ImportOutcome{}, err
	}
	return out, nil
}

// itemChecks caches the lookups of the rows of an import.
type itemChecks struct {
	ctx        context.Context
	tx         *sql.Tx
	accounts   map[string]error
	categories map[string]*Category
	catErrs    map[string]error
	centers    map[string]error
	counted    map[[2]string]error
}

func (c *itemChecks) account(id string) error {
	if err, ok := c.accounts[id]; ok {
		return err
	}
	_, err := checkAccount(c.ctx, c.tx, id)
	c.accounts[id] = err
	return err
}

func (c *itemChecks) category(id string) (*Category, error) {
	if err, ok := c.catErrs[id]; ok {
		return c.categories[id], err
	}
	// The direction is checked by the caller: read it as BOTH.
	cat, err := readCategory(c.ctx, c.tx, id)
	switch {
	case errors.Is(err, ErrNotFound):
		err = ErrUnknownCategory
	case err == nil && !cat.Active:
		err = ErrCategoryInactive
	}
	c.catErrs[id] = err
	if err == nil {
		c.categories[id] = &cat
	}
	return c.categories[id], err
}

func (c *itemChecks) costCenter(id string) error {
	if err, ok := c.centers[id]; ok {
		return err
	}
	_, err := checkCostCenter(c.ctx, c.tx, id)
	c.centers[id] = err
	return err
}

func (c *itemChecks) dayCounted(account, day string) error {
	k := [2]string{account, day}
	if err, ok := c.counted[k]; ok {
		return err
	}
	err := checkDayCounted(c.ctx, c.tx, account, day)
	c.counted[k] = err
	return err
}

// rowCode is the code of an error of the store on a row, "" for an
// error that is not about the row.
func rowCode(err error) string {
	for _, c := range []struct {
		err  error
		code string
	}{
		{ErrUnknownAccount, importcsv.CodeUnknownAccount}, {ErrAccountInactive, CodeAccountInactive},
		{ErrUnknownCategory, CodeUnknownCategory}, {ErrCategoryInactive, CodeCategoryInactive},
		{ErrCategoryDirection, CodeCategoryDirection}, {ErrUnknownCostCenter, CodeUnknownCostCenter},
		{ErrCostCenterInactive, CodeCostCenterInactive}, {ErrDayCounted, CodeDayCounted},
		{ErrCashNegative, CodeCashNegative}, {ErrInvalid, CodeRejected},
	} {
		if errors.Is(err, c.err) {
			return c.code
		}
	}
	return ""
}

func (s *Store) importTx(ctx context.Context, tx *sql.Tx, in ImportInput, sub string) (ImportOutcome, error) {
	out := ImportOutcome{Items: []importcsv.Item{}, Errors: []importcsv.RowError{}, Accounts: []ImportAccount{}}
	if err := checkYear(ctx, tx, in.Year); err != nil {
		return out, err
	}
	if err := s.checkRestore(ctx, tx); err != nil {
		return out, err
	}
	var ref ImportRef
	err := tx.QueryRowContext(ctx, `SELECT id, created_at FROM imports WHERE year = ? AND file_sha256 = ?`, in.Year, in.FileSHA256).
		Scan(&ref.ImportID, &ref.CreatedAt)
	switch {
	case err == nil:
		if in.Commit {
			return out, &AlreadyImportedError{ref}
		}
		out.Already = &ref
	case !errors.Is(err, sql.ErrNoRows):
		return out, fmt.Errorf("store: import: %w", err)
	}

	checks := &itemChecks{ctx: ctx, tx: tx, accounts: map[string]error{}, categories: map[string]*Category{}, catErrs: map[string]error{},
		centers: map[string]error{}, counted: map[[2]string]error{}}
	failed := map[int]bool{}
	fail := func(line int, field string, err error) error {
		code := rowCode(err)
		if code == "" {
			return err
		}
		out.Errors = append(out.Errors, importcsv.RowError{Line: line, Field: field, Code: code})
		failed[line] = true
		return nil
	}
	for _, it := range in.Items {
		checksOf := []struct {
			field string
			err   error
		}{{importcsv.FieldAccount, checks.account(it.AccountID)}}
		if it.CounterAccountID != "" {
			checksOf = append(checksOf, struct {
				field string
				err   error
			}{importcsv.FieldTarget, checks.account(it.CounterAccountID)})
		}
		for _, c := range checksOf {
			if c.err != nil {
				if err := fail(it.Line, c.field, c.err); err != nil {
					return out, err
				}
			}
		}
		if it.Kind == importcsv.KindIn || it.Kind == importcsv.KindOut {
			cat, err := checks.category(it.CategoryID)
			if err == nil && cat.Direction != DirBoth && cat.Direction != it.Kind {
				err = ErrCategoryDirection
			}
			if err == nil && it.CostCenterID != "" {
				err = checks.costCenter(it.CostCenterID)
			}
			if err != nil {
				if err := fail(it.Line, importcsv.FieldTarget, err); err != nil {
					return out, err
				}
			}
		}
		for _, account := range []string{it.AccountID, it.CounterAccountID} {
			if account == "" || checks.accounts[account] != nil {
				continue
			}
			if err := checks.dayCounted(account, it.BookedOn); err != nil {
				if err := fail(it.Line, importcsv.FieldDate, err); err != nil {
					return out, err
				}
				break
			}
		}
	}
	for _, it := range in.Items {
		// A pair goes whole or not at all.
		if failed[it.Line] || (it.PairLine > 0 && failed[it.PairLine]) {
			continue
		}
		if (it.Kind == importcsv.KindIn || it.Kind == importcsv.KindOut) && it.Area == "" {
			it.Area = checks.categories[it.CategoryID].DefaultArea
		}
		out.Items = append(out.Items, it)
	}
	if len(in.Items) == 0 && !in.Blocked {
		out.Errors = append(out.Errors, importcsv.RowError{Field: importcsv.FieldFile, Code: importcsv.CodeNoEntries})
	}

	accounts, err := s.importAccounts(ctx, tx, in, out.Items, &out.Errors)
	if err != nil {
		return out, err
	}
	out.Accounts = accounts

	if !in.Blocked && len(out.Errors) == 0 && out.Already == nil {
		booked, err := s.bookImport(ctx, tx, in, &out, sub)
		if err != nil {
			return out, err
		}
		if booked {
			if err := importBalances(ctx, tx, in.Year, out.Accounts); err != nil {
				return out, err
			}
		}
	}
	slices.SortStableFunc(out.Errors, func(a, b importcsv.RowError) int { return cmp.Compare(a.Line, b.Line) })
	if !in.Commit {
		return out, nil
	}
	if in.Blocked || len(out.Errors) > 0 {
		return out, &ImportInvalidError{Errors: out.Errors}
	}
	for _, a := range out.Accounts {
		if a.DifferenceCents != nil && *a.DifferenceCents != 0 {
			return out, &EndBalanceMismatchError{Accounts: out.Accounts}
		}
	}
	if err := s.audit(ctx, tx, sub, AuditImportDone, out.ImportID, DetailImport); err != nil {
		return out, err
	}
	return out, nil
}

// importAccounts reads every account of the import with its opening
// balance and its entries of the year so far, adds the items and
// compares with the stated balances. It adds opening_missing and
// end_balance_missing for the accounts of the rows and unknown_account
// for a stated balance of an account that does not exist.
func (s *Store) importAccounts(ctx context.Context, tx *sql.Tx, in ImportInput, items []importcsv.Item, errs *[]importcsv.RowError) ([]ImportAccount, error) {
	byID := map[string]*ImportAccount{}
	get := func(id string) *ImportAccount {
		a, ok := byID[id]
		if !ok {
			a = &ImportAccount{AccountID: id}
			byID[id] = a
		}
		return a
	}
	for _, it := range items {
		a := get(it.AccountID)
		a.Required = true
		switch it.Kind {
		case importcsv.KindIn, importcsv.KindTransferIn:
			a.ImportInCents += it.AmountCents
		default:
			a.ImportOutCents += it.AmountCents
		}
		if it.CounterAccountID == "" {
			continue
		}
		c := get(it.CounterAccountID)
		if it.PairLine > 0 {
			continue
		}
		if it.Kind == importcsv.KindTransferOut {
			c.ImportInCents += it.AmountCents
		} else {
			c.ImportOutCents += it.AmountCents
		}
	}
	for _, id := range slices.Sorted(maps.Keys(in.EndBalances)) {
		if _, ok := byID[id]; ok {
			continue
		}
		if _, err := readAccount(ctx, tx, id); errors.Is(err, ErrNotFound) {
			*errs = append(*errs, importcsv.RowError{Field: importcsv.FieldEndBalance, Code: importcsv.CodeUnknownAccount, AccountID: id})
			continue
		} else if err != nil {
			return nil, err
		}
		get(id)
	}
	out := make([]ImportAccount, 0, len(byID))
	for _, a := range byID {
		acc, err := readAccount(ctx, tx, a.AccountID)
		if err != nil {
			return nil, err
		}
		a.Code = acc.Code
		var opening sql.NullInt64
		err = tx.QueryRowContext(ctx, `SELECT amount_cents FROM opening_balances WHERE account_id = ? AND year = ?`, a.AccountID, in.Year).Scan(&opening)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("store: import accounts: %w", err)
		}
		if opening.Valid {
			v := opening.Int64
			a.OpeningCents = &v
		} else if a.Required {
			*errs = append(*errs, importcsv.RowError{Field: importcsv.FieldOpening, Code: CodeOpeningMissing, AccountID: a.AccountID})
		}
		if err := tx.QueryRowContext(ctx, `SELECT count(*), coalesce(sum(CASE WHEN kind IN ('IN', 'TRANSFER_IN', 'TAKINGS') THEN amount_cents ELSE -amount_cents END), 0)
			FROM entries WHERE account_id = ? AND year = ?`, a.AccountID, in.Year).Scan(&a.ExistingCount, &a.ExistingCents); err != nil {
			return nil, fmt.Errorf("store: import accounts: %w", err)
		}
		a.BalanceAfterCents = opening.Int64 + a.ExistingCents + a.ImportInCents - a.ImportOutCents
		if v, ok := in.EndBalances[a.AccountID]; ok {
			a.StatedCents = &v
		} else if a.Required {
			*errs = append(*errs, importcsv.RowError{Field: importcsv.FieldEndBalance, Code: CodeEndBalanceMissing, AccountID: a.AccountID})
		}
		a.setDifference()
		out = append(out, *a)
	}
	slices.SortFunc(out, func(a, b ImportAccount) int {
		return cmp.Or(cmp.Compare(a.Code, b.Code), cmp.Compare(a.AccountID, b.AccountID))
	})
	return out, nil
}

func (a *ImportAccount) setDifference() {
	a.DifferenceCents = nil
	if a.StatedCents != nil {
		d := a.BalanceAfterCents - *a.StatedCents
		a.DifferenceCents = &d
	}
}

// importBalances reads the balance after the import from the database:
// opening plus every entry of the year.
func importBalances(ctx context.Context, tx *sql.Tx, year int, accounts []ImportAccount) error {
	for i := range accounts {
		a := &accounts[i]
		err := tx.QueryRowContext(ctx, `SELECT coalesce((SELECT amount_cents FROM opening_balances WHERE account_id = ?1 AND year = ?2), 0)
			+ coalesce((SELECT sum(CASE WHEN kind IN ('IN', 'TRANSFER_IN', 'TAKINGS') THEN amount_cents ELSE -amount_cents END)
				FROM entries WHERE account_id = ?1 AND year = ?2), 0)`, a.AccountID, year).Scan(&a.BalanceAfterCents)
		if err != nil {
			return fmt.Errorf("store: import balances: %w", err)
		}
		a.setDifference()
	}
	return nil
}

// bookImport writes the row of imports and books the items through book.
// A row the booking refuses goes to out.Errors (false); any other error
// is returned.
func (s *Store) bookImport(ctx context.Context, tx *sql.Tx, in ImportInput, out *ImportOutcome, sub string) (bool, error) {
	type booking struct {
		entry NewEntry
		line  int
	}
	var list []booking
	for _, it := range out.Items {
		ne := NewEntry{AccountID: it.AccountID, BookedOn: it.BookedOn, Text: it.Text}
		line := it.Line
		switch it.Kind {
		case importcsv.KindIn, importcsv.KindOut:
			ne.Kind = it.Kind
			nl := NewLine{Area: it.Area, CategoryID: it.CategoryID, AmountCents: it.AmountCents}
			if it.CostCenterID != "" {
				cc := it.CostCenterID
				nl.CostCenterID = &cc
			}
			ne.Lines = []NewLine{nl}
		case importcsv.KindTransferOut:
			to := it.CounterAccountID
			ne.Kind, ne.ToAccountID, ne.AmountCents = BookTransfer, &to, it.AmountCents
			if it.PairLine > 0 {
				line = min(line, it.PairLine)
			}
		case importcsv.KindTransferIn:
			if it.PairLine > 0 {
				continue // booked with its expense
			}
			to := it.AccountID
			ne.Kind, ne.AccountID, ne.ToAccountID, ne.AmountCents = BookTransfer, it.CounterAccountID, &to, it.AmountCents
		default:
			return false, invalid("kind")
		}
		list = append(list, booking{ne, line})
	}
	slices.SortStableFunc(list, func(a, b booking) int {
		return cmp.Or(cmp.Compare(a.entry.BookedOn, b.entry.BookedOn), cmp.Compare(a.line, b.line))
	})
	entries := make([]NewEntry, len(list))
	transfers := 0
	for i, b := range list {
		entries[i] = b.entry
		if b.entry.Kind == BookTransfer {
			transfers++
		}
	}
	out.ImportID = s.newID()
	_, err := tx.ExecContext(ctx, `INSERT INTO imports (id, year, file_sha256, row_count, entry_count, skipped_count, created_by_sub, created_at, retain_until)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, out.ImportID, in.Year, in.FileSHA256, in.Rows, len(entries)+transfers, in.Skipped, nullable(sub),
		formatTime(s.now()), retention.RecordRetainUntil(in.Year).Format(time.DateOnly))
	if err != nil {
		return false, fmt.Errorf("store: import: %w", err)
	}
	booked, err := s.book(ctx, tx, entries, Source{Kind: SourceImport, ImportID: out.ImportID}, sub)
	var ee *EntryError
	if errors.As(err, &ee) && ee.Index >= 0 && ee.Index < len(list) {
		code := rowCode(ee.Err)
		if code == "" {
			return false, err
		}
		line, field := list[ee.Index].line, ""
		switch code {
		case CodeDayCounted:
			field = importcsv.FieldDate
		case CodeCashNegative:
			field = importcsv.FieldAmount
			var cn *CashNegativeError
			if errors.As(ee.Err, &cn) {
				line = cashLine(out.Items, cn)
			}
		case importcsv.CodeUnknownAccount, CodeAccountInactive:
			field = importcsv.FieldAccount
		default:
			field = importcsv.FieldTarget
		}
		out.Errors = append(out.Errors, importcsv.RowError{Line: line, Field: field, Code: code})
		return false, nil
	}
	if err != nil {
		return false, err
	}
	out.Entries, out.Transfers = len(booked), transfers
	return true, nil
}

// cashLine is the line of the first item that books on the cash box of
// cn on its day, else of the last one before it.
func cashLine(items []importcsv.Item, cn *CashNegativeError) int {
	line, last := 0, ""
	for _, it := range items {
		on := it.AccountID == cn.AccountID || (it.PairLine == 0 && it.CounterAccountID == cn.AccountID)
		if !on || it.BookedOn > cn.Day {
			continue
		}
		if it.BookedOn == cn.Day {
			return it.Line
		}
		if it.BookedOn >= last {
			line, last = it.Line, it.BookedOn
		}
	}
	return line
}

// Imports lists the imports of year by time, without sub.
func (s *Store) Imports(ctx context.Context, year int) ([]ImportRow, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, year, file_sha256, row_count, entry_count, skipped_count, created_at FROM imports
		WHERE year = ? ORDER BY created_at, id`, year)
	if err != nil {
		return nil, fmt.Errorf("store: imports: %w", err)
	}
	defer rows.Close()
	out := []ImportRow{}
	for rows.Next() {
		var r ImportRow
		if err := rows.Scan(&r.ID, &r.Year, &r.FileSHA256, &r.RowCount, &r.EntryCount, &r.SkippedCount, &r.CreatedAt); err != nil {
			return nil, fmt.Errorf("store: imports: %w", err)
		}
		out = append(out, r)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: imports: %w", err)
	}
	return out, nil
}

// ImportsBy reports whether sub imported a file whose row is still kept:
// /vos/erase names imports in retained then.
func (s *Store) ImportsBy(ctx context.Context, sub string) (bool, error) {
	var one int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM imports WHERE created_by_sub = ? LIMIT 1`, sub).Scan(&one)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("store: imports by: %w", err)
	}
	return true, nil
}
