package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"slices"
)

// The kinds of account and the modes of a cash box (R1-c).
const (
	KindBank = "BANK"
	KindCash = "CASH"
	// CashLedger: every movement is recorded (Einzelaufzeichnung).
	CashLedger = "LEDGER"
	// CashOpenTill: open till, takings from the daily count (F3a).
	CashOpenTill = "OPEN_TILL"
)

// Areas are the four tax areas of a non-profit club (R1-b): ideeller
// Bereich, Vermögensverwaltung, Zweckbetrieb, wirtschaftlicher
// Geschäftsbetrieb.
var Areas = []string{"IDEELL", "VV", "ZB", "WGB"}

const (
	// MaxAccounts bounds the accounts of a club (R1-c).
	MaxAccounts = 50
	// MaxOpeningCents bounds the absolute opening balance (R1-d).
	MaxOpeningCents = 100_000_000_000
	// OpeningManual is the source of an opening balance entered by hand,
	// OpeningCarried of one the closing of the year before carried (F4a);
	// IMPORT comes later.
	OpeningManual  = "MANUAL"
	OpeningCarried = "CARRIED"
)

// codePattern is the code of an account, the prefix of its document
// numbers.
var codePattern = regexp.MustCompile(`^[A-Z][A-Z0-9]{0,4}$`)

var ibanLast4Pattern = regexp.MustCompile(`^[0-9]{4}$`)

var (
	// ErrCodeExists means another account has the code.
	ErrCodeExists = errors.New("store: code exists")
	// ErrTooManyAccounts means the club has MaxAccounts accounts.
	ErrTooManyAccounts = errors.New("store: too many accounts")
	// ErrOpeningLocked means the account has entries or counts in the
	// year: the
	// check of the cash box (checkCash) counts from its opening balance.
	ErrOpeningLocked = errors.New("store: opening balance locked")
	// ErrOpeningCarried means the closing of the year before carried the
	// opening balance: it is no longer changed by hand (R4-l).
	ErrOpeningCarried = errors.New("store: opening balance carried")
)

// Account is an account of the club. Its name, the last four digits of
// the IBAN and the balances belong to the club, not to a person.
type Account struct {
	ID          string  `json:"id"`
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	CashMode    *string `json:"cash_mode"`
	DefaultArea *string `json:"default_area"`
	IBANLast4   *string `json:"iban_last4"`
	Active      bool    `json:"active"`
	CreatedAt   string  `json:"created_at"`
}

// AccountWithOpening is an account with its opening balance in a year,
// nil when none is set. OpeningLocked: the account has entries in the
// year or was counted there (ErrOpeningLocked), or its opening balance
// was carried by the closing of the year before (ErrOpeningCarried), so
// it can no longer change by hand. OpeningCarried tells the last case
// apart, so the UI can say why.
type AccountWithOpening struct {
	Account
	OpeningCents   *int64 `json:"opening_cents"`
	OpeningLocked  bool   `json:"opening_locked"`
	OpeningCarried bool   `json:"opening_carried"`
}

// AccountInput is a POST /api/accounts.
type AccountInput struct {
	Code        string  `json:"code"`
	Name        string  `json:"name"`
	Kind        string  `json:"kind"`
	CashMode    *string `json:"cash_mode"`
	DefaultArea *string `json:"default_area"`
	IBANLast4   *string `json:"iban_last4"`
}

// Opt is a field of a PATCH: Set when the field is in the body, Value
// nil when it is null.
type Opt[T any] struct {
	Set   bool
	Value *T
}

// UnmarshalJSON is only called for a field in the body, null included.
func (o *Opt[T]) UnmarshalJSON(b []byte) error {
	o.Set = true
	return json.Unmarshal(b, &o.Value)
}

// AccountPatch is a PATCH /api/accounts/{id}: only these fields may
// change, code and kind never (R1-c).
type AccountPatch struct {
	Name        Opt[string] `json:"name"`
	DefaultArea Opt[string] `json:"default_area"`
	CashMode    Opt[string] `json:"cash_mode"`
	IBANLast4   Opt[string] `json:"iban_last4"`
	Active      Opt[bool]   `json:"active"`
}

func validArea(p *string) bool { return p == nil || slices.Contains(Areas, *p) }

func validCashMode(kind string, p *string) bool {
	if kind == KindBank {
		return p == nil
	}
	return p != nil && (*p == CashLedger || *p == CashOpenTill)
}

func validIBANLast4(kind string, p *string) bool {
	return p == nil || (kind == KindBank && ibanLast4Pattern.MatchString(*p))
}

// validate checks in and returns it with the name trimmed.
func (in AccountInput) validate() (AccountInput, error) {
	if !codePattern.MatchString(in.Code) {
		return in, invalid("code")
	}
	name, ok := text(in.Name, 1, 60)
	if !ok {
		return in, invalid("name")
	}
	in.Name = name
	if in.Kind != KindBank && in.Kind != KindCash {
		return in, invalid("kind")
	}
	if !validCashMode(in.Kind, in.CashMode) {
		return in, invalid("cash_mode")
	}
	if !validArea(in.DefaultArea) {
		return in, invalid("default_area")
	}
	if !validIBANLast4(in.Kind, in.IBANLast4) {
		return in, invalid("iban_last4")
	}
	return in, nil
}

const accountColumns = `id, code, name, kind, cash_mode, default_area, iban_last4, active, created_at`

func scanAccount(row interface{ Scan(...any) error }, extra ...any) (Account, error) {
	var a Account
	err := row.Scan(append([]any{&a.ID, &a.Code, &a.Name, &a.Kind, &a.CashMode, &a.DefaultArea, &a.IBANLast4, &a.Active, &a.CreatedAt}, extra...)...)
	return a, err
}

func readAccount(ctx context.Context, q querier, id string) (Account, error) {
	a, err := scanAccount(q.QueryRowContext(ctx, `SELECT `+accountColumns+` FROM accounts WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Account{}, ErrNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("store: account: %w", err)
	}
	return a, nil
}

// Accounts returns every account by code with its opening balance in
// year, whether it is locked there (OpeningLocked) and whether it was
// carried (OpeningCarried); year 0 gives no balances and no lock. A year that is no fiscal year is
// ErrYearNotFound.
func (s *Store) Accounts(ctx context.Context, year int) ([]AccountWithOpening, error) {
	out := []AccountWithOpening{}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if year != 0 {
			if _, err := yearState(ctx, tx, year); err != nil {
				return err
			}
		}
		rows, err := tx.QueryContext(ctx, `SELECT a.id, a.code, a.name, a.kind, a.cash_mode, a.default_area, a.iban_last4, a.active, a.created_at, o.amount_cents,
				EXISTS (SELECT 1 FROM entries e WHERE e.account_id = a.id AND e.year = ?1)
				OR EXISTS (SELECT 1 FROM cash_counts c WHERE c.account_id = a.id AND c.year = ?1)
				OR coalesce(o.source = ?2, 0),
				coalesce(o.source = ?2, 0)
			FROM accounts a LEFT JOIN opening_balances o ON o.account_id = a.id AND o.year = ?1 ORDER BY a.code`, year, OpeningCarried)
		if err != nil {
			return fmt.Errorf("store: accounts: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var opening *int64
			var locked, carried bool
			a, err := scanAccount(rows, &opening, &locked, &carried)
			if err != nil {
				return fmt.Errorf("store: accounts: %w", err)
			}
			out = append(out, AccountWithOpening{Account: a, OpeningCents: opening, OpeningLocked: locked, OpeningCarried: carried})
		}
		return rows.Err()
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

// CreateAccount creates an active account as sub and writes
// ACCOUNT_CHANGED/CREATED. With four eyes on (read in the same
// transaction) it creates nothing and answers ErrFourEyes:
// RequestCreateAccount asks for the account then.
func (s *Store) CreateAccount(ctx context.Context, in AccountInput, sub string) (Account, error) {
	in, err := in.validate()
	if err != nil {
		return Account{}, err
	}
	var out Account
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := refuseFourEyes(ctx, tx); err != nil {
			return err
		}
		var err error
		out, err = s.createAccount(ctx, tx, in, sub)
		return err
	})
	return out, err
}

// createAccount is CreateAccount in tx for in already validated.
func (s *Store) createAccount(ctx context.Context, tx *sql.Tx, in AccountInput, sub string) (Account, error) {
	var n, taken int
	if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE code = ?) FROM accounts`, in.Code).Scan(&n, &taken); err != nil {
		return Account{}, fmt.Errorf("store: create account: %w", err)
	}
	switch {
	case taken > 0:
		return Account{}, ErrCodeExists
	case n >= MaxAccounts:
		return Account{}, ErrTooManyAccounts
	}
	id := s.newID()
	_, err := tx.ExecContext(ctx, `INSERT INTO accounts (id, code, name, kind, cash_mode, default_area, iban_last4, active, created_by_sub, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, 1, ?, ?)`,
		id, in.Code, in.Name, in.Kind, in.CashMode, in.DefaultArea, in.IBANLast4, nullable(sub), formatTime(s.now()))
	if err != nil {
		return Account{}, fmt.Errorf("store: create account: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditAccountChanged, id, DetailCreated); err != nil {
		return Account{}, err
	}
	return readAccount(ctx, tx, id)
}

// PatchAccount changes the fields set in p as sub. A change of name,
// area, mode or IBAN digits writes ACCOUNT_CHANGED/UPDATED, a change of
// active DEACTIVATED or REACTIVATED; a patch that changes nothing writes
// nothing. With four eyes on (read in the same transaction) a patch that
// deactivates or reactivates the account or changes its cash mode changes
// nothing and answers ErrFourEyes (RequestPatchAccount asks for it then),
// and it is ErrInvalid with field patch when it changes anything else as
// well.
func (s *Store) PatchAccount(ctx context.Context, id string, p AccountPatch, sub string) (Account, error) {
	if !p.Name.Set && !p.DefaultArea.Set && !p.CashMode.Set && !p.IBANLast4.Set && !p.Active.Set {
		return Account{}, invalid("patch")
	}
	var out Account
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.patchAccount(ctx, tx, id, p, sub, true)
		return err
	})
	return out, err
}

// patchAccount is PatchAccount in tx; gated false skips four eyes (the
// effect of a confirmed ACCOUNT_CHANGE).
func (s *Store) patchAccount(ctx context.Context, tx *sql.Tx, id string, p AccountPatch, sub string, gated bool) (Account, error) {
	before, err := readAccount(ctx, tx, id)
	if err != nil {
		return Account{}, err
	}
	after, err := patched(before, p)
	if err != nil {
		return Account{}, err
	}
	if gated {
		on, err := fourEyes(ctx, tx)
		if err != nil {
			return Account{}, err
		}
		if field, err := gatedPatch(before, after); on && field != "" {
			if err != nil {
				return Account{}, err
			}
			return Account{}, ErrFourEyes
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE accounts SET name = ?, default_area = ?, cash_mode = ?, iban_last4 = ?, active = ? WHERE id = ?`,
		after.Name, after.DefaultArea, after.CashMode, after.IBANLast4, after.Active, id)
	if err != nil {
		return Account{}, fmt.Errorf("store: patch account: %w", err)
	}
	if after.Name != before.Name || !sameText(after.DefaultArea, before.DefaultArea) ||
		!sameText(after.CashMode, before.CashMode) || !sameText(after.IBANLast4, before.IBANLast4) {
		if err := s.audit(ctx, tx, sub, AuditAccountChanged, id, DetailUpdated); err != nil {
			return Account{}, err
		}
	}
	if after.Active != before.Active {
		detail := DetailReactivated
		if !after.Active {
			detail = DetailDeactivated
		}
		if err := s.audit(ctx, tx, sub, AuditAccountChanged, id, detail); err != nil {
			return Account{}, err
		}
	}
	return after, nil
}

// patched is before with the fields of p, checked.
func patched(before Account, p AccountPatch) (Account, error) {
	after := before
	if p.Name.Set {
		if p.Name.Value == nil {
			return Account{}, invalid("name")
		}
		name, ok := text(*p.Name.Value, 1, 60)
		if !ok {
			return Account{}, invalid("name")
		}
		after.Name = name
	}
	if p.DefaultArea.Set {
		if !validArea(p.DefaultArea.Value) {
			return Account{}, invalid("default_area")
		}
		after.DefaultArea = p.DefaultArea.Value
	}
	if p.CashMode.Set {
		if !validCashMode(before.Kind, p.CashMode.Value) {
			return Account{}, invalid("cash_mode")
		}
		after.CashMode = p.CashMode.Value
	}
	if p.IBANLast4.Set {
		if !validIBANLast4(before.Kind, p.IBANLast4.Value) {
			return Account{}, invalid("iban_last4")
		}
		after.IBANLast4 = p.IBANLast4.Value
	}
	if p.Active.Set {
		if p.Active.Value == nil {
			return Account{}, invalid("active")
		}
		after.Active = *p.Active.Value
	}
	return after, nil
}

// gatedPatch is the field of ACCOUNT_CHANGE a patch from before to after
// changes under four eyes: FieldActive for a deactivation or a
// reactivation, FieldCashMode
// for another cash mode, "" for none. A patch that changes such a field
// and anything else (decision 6 of F4d-vi) is ErrInvalid with field patch.
func gatedPatch(before, after Account) (string, error) {
	var gated []string
	if before.Active != after.Active {
		gated = append(gated, FieldActive)
	}
	if !sameText(after.CashMode, before.CashMode) {
		gated = append(gated, FieldCashMode)
	}
	if len(gated) == 0 {
		return "", nil
	}
	free := after.Name != before.Name || !sameText(after.DefaultArea, before.DefaultArea) || !sameText(after.IBANLast4, before.IBANLast4)
	if len(gated) > 1 || free {
		return gated[0], invalid("patch")
	}
	return gated[0], nil
}

func sameText(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

// Opening is the opening balance of an account in a year.
type Opening struct {
	AccountID   string `json:"account_id"`
	Year        int    `json:"year"`
	AmountCents int64  `json:"amount_cents"`
	Source      string `json:"source"`
	SetAt       string `json:"set_at"`
}

// SetOpening sets the balance of the account id on January 1st of the
// open year as sub (R1-d): a cash box never below 0, |amount| at most
// MaxOpeningCents. A change writes OPENING_SET; the same amount again
// changes nothing. Once the account has entries or counts in the year (a
// count and its report rest on the balance), a change is
// ErrOpeningLocked; in a closed year it is ErrYearClosed, on a carried
// balance ErrOpeningCarried. With four eyes on (read in the same
// transaction) a change that passes these checks changes nothing and
// answers ErrFourEyes: RequestOpening asks for it then.
func (s *Store) SetOpening(ctx context.Context, id string, year int, amount int64, sub string) (Opening, error) {
	var out Opening
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		out, err = s.setOpening(ctx, tx, id, year, amount, sub, true)
		return err
	})
	if err != nil {
		return Opening{}, err
	}
	return out, nil
}

// setOpening is SetOpening in tx; gated false skips four eyes (the
// effect of a confirmed ACCOUNT_CHANGE).
func (s *Store) setOpening(ctx context.Context, tx *sql.Tx, id string, year int, amount int64, sub string, gated bool) (Opening, error) {
	if amount < -MaxOpeningCents || amount > MaxOpeningCents {
		return Opening{}, invalid("amount_cents")
	}
	out := Opening{AccountID: id, Year: year, AmountCents: amount, Source: OpeningManual}
	a, err := readAccount(ctx, tx, id)
	if err != nil {
		return Opening{}, err
	}
	if a.Kind == KindCash && amount < 0 {
		return Opening{}, invalid("amount_cents")
	}
	state, err := yearState(ctx, tx, year)
	if err != nil {
		return Opening{}, err
	}
	if state != YearOpen {
		return Opening{}, ErrYearClosed
	}
	var have int64
	var source, setAt string
	err = tx.QueryRowContext(ctx, `SELECT amount_cents, source, set_at FROM opening_balances WHERE account_id = ? AND year = ?`, id, year).
		Scan(&have, &source, &setAt)
	switch {
	case err == nil && source == OpeningCarried:
		return Opening{}, ErrOpeningCarried
	case err == nil && have == amount && source == OpeningManual:
		out.SetAt = setAt
		return out, nil
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		return Opening{}, fmt.Errorf("store: opening: %w", err)
	}
	detail := DetailUpdated
	if errors.Is(err, sql.ErrNoRows) {
		detail = DetailCreated
	}
	var booked int
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM entries WHERE account_id = ?1 AND year = ?2)
		OR EXISTS (SELECT 1 FROM cash_counts WHERE account_id = ?1 AND year = ?2)`, id, year).Scan(&booked); err != nil {
		return Opening{}, fmt.Errorf("store: opening: %w", err)
	}
	if booked > 0 {
		return Opening{}, ErrOpeningLocked
	}
	if gated {
		if err := refuseFourEyes(ctx, tx); err != nil {
			return Opening{}, err
		}
	}
	out.SetAt = formatTime(s.now())
	_, err = tx.ExecContext(ctx, `INSERT INTO opening_balances (account_id, year, amount_cents, source, set_by_sub, set_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (account_id, year) DO UPDATE SET amount_cents = excluded.amount_cents, source = excluded.source,
			set_by_sub = excluded.set_by_sub, set_at = excluded.set_at`,
		id, year, amount, OpeningManual, nullable(sub), out.SetAt)
	if err != nil {
		return Opening{}, fmt.Errorf("store: opening: %w", err)
	}
	if err := s.audit(ctx, tx, sub, AuditOpeningSet, openingObject(id, year), detail); err != nil {
		return Opening{}, err
	}
	return out, nil
}

// openingObject is the object_id of OPENING_SET: account and year.
func openingObject(id string, year int) string { return fmt.Sprintf("%s:%d", id, year) }
