package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// The charts of accounts of the DATEV export.
const (
	ChartSKR03 = "SKR03"
	ChartSKR04 = "SKR04"
)

// Bounds of the numbers in the header of a DATEV file (DATEV-Format,
// header fields 11 and 12: Beraternummer 1001–9999999, Mandantennummer
// 1–99999).
const (
	MinAdvisorNumber = 1001
	MaxAdvisorNumber = 9999999
	MinClientNumber  = 1
	MaxClientNumber  = 99999
)

// DatevAccounts are the accounts of the bookings: the money accounts by
// payment and the revenue accounts by tax rate, each 4 digits.
type DatevAccounts struct {
	Cash      string
	Bank      string
	Revenue0  string
	Revenue7  string
	Revenue19 string
}

// The defaults of the accounts, please check with the tax office. The
// revenue accounts are automatic accounts (the tax comes with the
// account), so a booking needs no BU key.
//
// SKR03 1000 Kasse, 1200 Bank, 8400 Erlöse 19 % USt: taxfix.de/ratgeber/
// unternehmen/skr-03/; 8300 Erlöse 7 % USt (SKR04 4300): NWB-Datenbank
// (datenbank.nwb.de, Kontenrahmen SKR03/SKR04); SKR04 1600 Kasse, 1800
// Bank, 4400 Erlöse 19 % USt: selbststaendigkeit.de/buchhaltung-fuer-
// gruender/skr-04/. 0 %: since 2026 the DATEV charts have 8192 (SKR04
// 4184) "Steuerfreie Erlöse Kleinunternehmer nach § 19 Abs. 1 UStG"; the
// former 8195/4185 is kept as "a. F." for sales up to 2025 (Lexware help
// "Änderungen des Kontenrahmens 2026", help.lexware.de/de-form/articles/
// 590365; eurodata update info 2.53). Sales of the module start in 2026.
var datevDefaults = map[string]DatevAccounts{
	ChartSKR03: {Cash: "1000", Bank: "1200", Revenue0: "8192", Revenue7: "8300", Revenue19: "8400"},
	ChartSKR04: {Cash: "1600", Bank: "1800", Revenue0: "4184", Revenue7: "4300", Revenue19: "4400"},
}

// DatevDefaults are the default accounts of chart, those of SKR03 for an
// unknown one.
func DatevDefaults(chart string) DatevAccounts {
	if d, ok := datevDefaults[chart]; ok {
		return d
	}
	return datevDefaults[ChartSKR03]
}

// DatevSettings are the settings of the DATEV export of a keeper.
type DatevSettings struct {
	Chart    string
	Accounts DatevAccounts
	// AdvisorNumber and ClientNumber go into the header, nil leaves them
	// empty.
	AdvisorNumber *int
	ClientNumber  *int
	// Confirmed is whether the keeper checked the accounts.
	Confirmed bool
	// UpdatedAt is nil while the keeper has no settings of her own.
	UpdatedAt *time.Time
}

var (
	errDatevChart   = &SaleError{Msg: "chart must be SKR03 or SKR04"}
	errDatevAccount = &SaleError{Msg: "Accounts must be 4 digits"}
	errDatevSame    = &SaleError{Msg: "A revenue account must differ from the cash and bank accounts"}
	errDatevAdvisor = &SaleError{Msg: fmt.Sprintf("advisorNumber must be a whole number from %d to %d", MinAdvisorNumber, MaxAdvisorNumber)}
	errDatevClient  = &SaleError{Msg: fmt.Sprintf("clientNumber must be a whole number from %d to %d", MinClientNumber, MaxClientNumber)}
)

func validAccount(a string) bool {
	if len(a) != 4 {
		return false
	}
	for _, c := range []byte(a) {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

func (in DatevSettings) check() error {
	if _, ok := datevDefaults[in.Chart]; !ok {
		return errDatevChart
	}
	a := in.Accounts
	for _, v := range []string{a.Cash, a.Bank, a.Revenue0, a.Revenue7, a.Revenue19} {
		if !validAccount(v) {
			return errDatevAccount
		}
	}
	for _, r := range []string{a.Revenue0, a.Revenue7, a.Revenue19} {
		if r == a.Cash || r == a.Bank {
			return errDatevSame
		}
	}
	if n := in.AdvisorNumber; n != nil && (*n < MinAdvisorNumber || *n > MaxAdvisorNumber) {
		return errDatevAdvisor
	}
	if n := in.ClientNumber; n != nil && (*n < MinClientNumber || *n > MaxClientNumber) {
		return errDatevClient
	}
	return nil
}

func datevSettingsOf(ctx context.Context, q querier, sub string) (DatevSettings, error) {
	var x DatevSettings
	var advisor, client sql.NullInt64
	var updated string
	err := q.QueryRowContext(ctx, `SELECT chart, cash, bank, revenue_0, revenue_7, revenue_19, advisor_number, client_number, confirmed,
		updated_at FROM datev_settings WHERE owner_sub = ?`, sub).Scan(&x.Chart, &x.Accounts.Cash, &x.Accounts.Bank, &x.Accounts.Revenue0,
		&x.Accounts.Revenue7, &x.Accounts.Revenue19, &advisor, &client, &x.Confirmed, &updated)
	if errors.Is(err, sql.ErrNoRows) {
		return DatevSettings{Chart: ChartSKR03, Accounts: DatevDefaults(ChartSKR03)}, nil
	}
	if err != nil {
		return DatevSettings{}, fmt.Errorf("store: datev settings: %w", err)
	}
	if advisor.Valid {
		n := int(advisor.Int64)
		x.AdvisorNumber = &n
	}
	if client.Valid {
		n := int(client.Int64)
		x.ClientNumber = &n
	}
	t, err := parseTime(updated)
	if err != nil {
		return DatevSettings{}, err
	}
	x.UpdatedAt = &t
	return x, nil
}

// DatevSettings returns the DATEV settings of actor; without her own the
// defaults of SKR03, unconfirmed.
func (s *Store) DatevSettings(ctx context.Context, actor Actor) (DatevSettings, error) {
	return datevSettingsOf(ctx, s.db, actor.Sub)
}

// PutDatevSettings stores the DATEV settings of actor. A change of the
// chart puts all accounts back to the defaults of the new chart and takes
// back the confirmation: accounts of one chart mean something else in the
// other.
func (s *Store) PutDatevSettings(ctx context.Context, actor Actor, in DatevSettings) (DatevSettings, error) {
	var out DatevSettings
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		cur, err := datevSettingsOf(ctx, tx, actor.Sub)
		if err != nil {
			return err
		}
		if in.Chart != cur.Chart {
			if _, ok := datevDefaults[in.Chart]; ok {
				in.Accounts, in.Confirmed = DatevDefaults(in.Chart), false
			}
		}
		if err := in.check(); err != nil {
			return err
		}
		now := s.now()
		a := in.Accounts
		if _, err := tx.ExecContext(ctx, `INSERT INTO datev_settings (owner_sub, chart, cash, bank, revenue_0, revenue_7, revenue_19,
			advisor_number, client_number, confirmed, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT (owner_sub) DO UPDATE SET chart = excluded.chart, cash = excluded.cash, bank = excluded.bank,
			revenue_0 = excluded.revenue_0, revenue_7 = excluded.revenue_7, revenue_19 = excluded.revenue_19,
			advisor_number = excluded.advisor_number, client_number = excluded.client_number, confirmed = excluded.confirmed,
			updated_at = excluded.updated_at`,
			actor.Sub, in.Chart, a.Cash, a.Bank, a.Revenue0, a.Revenue7, a.Revenue19, in.AdvisorNumber, in.ClientNumber, in.Confirmed,
			FormatTime(now)); err != nil {
			return fmt.Errorf("store: put datev settings: %w", err)
		}
		out, err = datevSettingsOf(ctx, tx, actor.Sub)
		return err
	})
	return out, err
}

// datevExport returns the DATEV settings of sub, nil without her own.
func datevExport(ctx context.Context, q querier, sub string) (*DatevSettings, error) {
	x, err := datevSettingsOf(ctx, q, sub)
	if err != nil || x.UpdatedAt == nil {
		return nil, err
	}
	return &x, nil
}
