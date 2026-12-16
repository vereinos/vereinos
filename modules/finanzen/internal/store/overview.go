package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/limits"
)

// ErrOverflow means a sum of the overview does not fit into int64 cents.
var ErrOverflow = errors.New("store: sum overflow")

// OverviewChain is the head of the hash chain of the year (VerifyChain).
type OverviewChain struct {
	Head     string `json:"head"`
	Count    int    `json:"count"`
	BrokenAt *int   `json:"broken_at"`
}

// AccountBalance is an account in the overview: the opening balance (0
// and OpeningMissing without one), plus IN, TAKINGS and TRANSFER_IN,
// minus OUT and TRANSFER_OUT, is the closing balance.
type AccountBalance struct {
	ID             string `json:"id"`
	Code           string `json:"code"`
	Name           string `json:"name"`
	Kind           string `json:"kind"`
	OpeningCents   int64  `json:"opening_cents"`
	OpeningMissing bool   `json:"opening_missing"`
	InCents        int64  `json:"in_cents"`
	OutCents       int64  `json:"out_cents"`
	ClosingCents   int64  `json:"closing_cents"`
}

// AreaSum is income and expense of a tax area.
type AreaSum struct {
	Area         string `json:"area"`
	InCents      int64  `json:"in_cents"`
	OutCents     int64  `json:"out_cents"`
	SurplusCents int64  `json:"surplus_cents"`
}

// CategorySum is income and expense of a category within an area.
type CategorySum struct {
	Area       string  `json:"area"`
	CategoryID string  `json:"category_id"`
	Key        string  `json:"key"`
	NameDe     string  `json:"name_de"`
	NameEn     *string `json:"name_en"`
	InCents    int64   `json:"in_cents"`
	OutCents   int64   `json:"out_cents"`
}

// CostCenterSum is income and expense of a cost centre; nil ID and Name
// are the lines without one.
type CostCenterSum struct {
	CostCenterID *string `json:"cost_center_id"`
	Name         *string `json:"name"`
	InCents      int64   `json:"in_cents"`
	OutCents     int64   `json:"out_cents"`
}

// Totals are income, expense and surplus of the year.
type Totals struct {
	InCents      int64 `json:"in_cents"`
	OutCents     int64 `json:"out_cents"`
	SurplusCents int64 `json:"surplus_cents"`
}

// YearSums is the Einnahmen-Überschuss-Rechnung of a year: only lines of
// IN, TAKINGS and OUT count, in the year of their booked_on. A reversal
// lowers the side of its original (income or expense), also of an
// original of another year. Transfers only make up TransfersCents.
type YearSums struct {
	// Areas has all four areas in the order of Areas.
	Areas []AreaSum `json:"areas"`
	// Categories by area, then key; only those with lines.
	Categories []CategorySum `json:"categories"`
	// CostCenters by name, the lines without one last.
	CostCenters []CostCenterSum `json:"cost_centers"`
	Totals      Totals          `json:"totals"`
	// TransfersCents is the sum of the transfers, less their reversals.
	TransfersCents int64 `json:"transfers_cents"`
	// Basis are the bases of the lights (package limits).
	Basis limits.Sums `json:"-"`
}

// Overview is the overview of a fiscal year as of today (Europe/Berlin).
type Overview struct {
	Year     int              `json:"year"`
	State    string           `json:"state"`
	AsOf     string           `json:"as_of"`
	Chain    OverviewChain    `json:"chain"`
	Accounts []AccountBalance `json:"accounts"`
	YearSums
	// Prior are the sums of the year before, nil when it is no fiscal
	// year.
	Prior *YearSums `json:"-"`
	// Settings are the settings of the module the lights need.
	Settings limits.Settings `json:"-"`
	// Audit is the audit note of the year, nil without one (F4b).
	Audit *OverviewAudit `json:"audit"`
	// CarryCorrections are the carry corrections on January 1st of the
	// year (F4a-iii); they count in their category like any entry.
	CarryCorrections []CarryCorrection `json:"carry_corrections"`
	// Budget compares the highest adopted budget of the year with the
	// sums, nil without one (F5-iii).
	Budget *BudgetComparison `json:"budget"`
	// Reserves is the list of reserves of the year for the cash report
	// (F6-i); the JSON leaves it out, GET /api/years/{year}/reserves has
	// it.
	Reserves ReserveYear `json:"-"`
}

// OverviewAudit is what the cash report says of the audit note.
type OverviewAudit struct {
	AuditedOn string `json:"audited_on"`
	Result    string `json:"result"`
	// CreatedAt is when the note was written (audits.created_at); the
	// cash report compares it with the decision of the budget, the JSON
	// leaves it out.
	CreatedAt string `json:"-"`
}

// Overview computes the overview of year in one transaction; a year that
// is no fiscal year is ErrYearNotFound, a sum beyond int64 ErrOverflow.
func (s *Store) Overview(ctx context.Context, year int) (Overview, error) {
	out := Overview{Year: year, AsOf: s.Today().Format(time.DateOnly)}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var err error
		if out.State, err = yearState(ctx, tx, year); err != nil {
			return err
		}
		chain, err := verifyChain(ctx, tx, year, s.Today())
		if err != nil {
			return err
		}
		out.Chain = OverviewChain{Head: chain.Head, Count: chain.Count, BrokenAt: chain.BrokenAt}
		note, err := auditNote(ctx, tx, year)
		if err != nil {
			return err
		}
		if note != nil {
			out.Audit = &OverviewAudit{AuditedOn: note.AuditedOn, Result: note.Result, CreatedAt: note.CreatedAt}
		}
		if out.Accounts, err = balances(ctx, tx, year); err != nil {
			return err
		}
		if out.CarryCorrections, err = carryCorrections(ctx, tx, year); err != nil {
			return err
		}
		if out.YearSums, err = yearSums(ctx, tx, year); err != nil {
			return err
		}
		if out.Budget, err = budgetComparison(ctx, tx, year, out.YearSums); err != nil {
			return err
		}
		if out.Reserves, err = reserveYear(ctx, tx, year, out.YearSums, out.Accounts); err != nil {
			return err
		}
		switch _, err := yearState(ctx, tx, year-1); {
		case errors.Is(err, ErrYearNotFound):
		case err != nil:
			return err
		default:
			prior, err := yearSums(ctx, tx, year-1)
			if err != nil {
				return err
			}
			out.Prior = &prior
		}
		st, err := readSettings(ctx, tx)
		if err != nil {
			return err
		}
		out.Settings = limits.Settings{SmallBusiness: st.SmallBusiness}
		if st.Template != nil {
			out.Settings.Template = *st.Template
		}
		return nil
	})
	if err != nil {
		return Overview{}, err
	}
	return out, nil
}

// sqlErr wraps err of a query; SQLite's "integer overflow" of sum() is
// ErrOverflow.
func sqlErr(what string, err error) error {
	if strings.Contains(err.Error(), "integer overflow") {
		return fmt.Errorf("store: %s: %w", what, ErrOverflow)
	}
	return fmt.Errorf("store: %s: %w", what, err)
}

// checked adds and subtracts int64 and remembers the first overflow.
type checked struct{ err error }

func (c *checked) add(a, b int64) int64 {
	r := a + b
	if (b > 0 && r < a) || (b < 0 && r > a) {
		c.err = ErrOverflow
	}
	return r
}

func (c *checked) sub(a, b int64) int64 {
	r := a - b
	if (b > 0 && r > a) || (b < 0 && r < a) {
		c.err = ErrOverflow
	}
	return r
}

// balances returns the accounts that are active or have an opening
// balance or entries in year, by code.
func balances(ctx context.Context, q querier, year int) ([]AccountBalance, error) {
	rows, err := q.QueryContext(ctx, `SELECT a.id, a.code, a.name, a.kind, o.amount_cents, coalesce(m.in_cents, 0), coalesce(m.out_cents, 0)
		FROM accounts a
		LEFT JOIN opening_balances o ON o.account_id = a.id AND o.year = ?1
		LEFT JOIN (SELECT account_id,
				sum(CASE WHEN kind IN ('IN', 'TAKINGS', 'TRANSFER_IN') THEN amount_cents ELSE 0 END) AS in_cents,
				sum(CASE WHEN kind IN ('OUT', 'TRANSFER_OUT') THEN amount_cents ELSE 0 END) AS out_cents
			FROM entries WHERE year = ?1 GROUP BY account_id) m ON m.account_id = a.id
		WHERE a.active = 1 OR o.amount_cents IS NOT NULL OR m.account_id IS NOT NULL
		ORDER BY a.code`, year)
	if err != nil {
		return nil, sqlErr("balances", err)
	}
	defer rows.Close()
	out := []AccountBalance{}
	for rows.Next() {
		var b AccountBalance
		var opening sql.NullInt64
		if err := rows.Scan(&b.ID, &b.Code, &b.Name, &b.Kind, &opening, &b.InCents, &b.OutCents); err != nil {
			return nil, sqlErr("balances", err)
		}
		b.OpeningCents, b.OpeningMissing = opening.Int64, !opening.Valid
		var c checked
		b.ClosingCents = c.sub(c.add(b.OpeningCents, b.InCents), b.OutCents)
		if c.err != nil {
			return nil, fmt.Errorf("store: balances: %w", c.err)
		}
		out = append(out, b)
	}
	if err := rows.Err(); err != nil {
		return nil, sqlErr("balances", err)
	}
	return out, nil
}

// lineSum is the sum of the lines of a year with the same area, category
// and cost centre.
type lineSum struct {
	Area, CategoryID, Key, NameDe string
	NameEn                        *string
	Sport, Taxable                bool
	CostCenterID, CostCenterName  *string
	In, Out                       int64
}

// yearSums computes the Einnahmen-Überschuss-Rechnung of year.
func yearSums(ctx context.Context, q querier, year int) (YearSums, error) {
	// A reversal has the counter kind of its original: OUT reverses an
	// income (IN or TAKINGS), IN reverses an expense.
	rows, err := q.QueryContext(ctx, `SELECT l.area, l.category_id, c.key, c.name_de, c.name_en, c.sport_event, c.taxable_turnover,
			l.cost_center_id, cc.name,
			sum(CASE WHEN e.reverses_id IS NULL AND e.kind IN ('IN', 'TAKINGS') THEN l.amount_cents
				WHEN e.reverses_id IS NOT NULL AND e.kind = 'OUT' THEN -l.amount_cents ELSE 0 END),
			sum(CASE WHEN e.reverses_id IS NULL AND e.kind = 'OUT' THEN l.amount_cents
				WHEN e.reverses_id IS NOT NULL AND e.kind IN ('IN', 'TAKINGS') THEN -l.amount_cents ELSE 0 END)
		FROM entry_lines l
		JOIN entries e ON e.id = l.entry_id
		JOIN categories c ON c.id = l.category_id
		LEFT JOIN cost_centers cc ON cc.id = l.cost_center_id
		WHERE e.year = ? AND e.kind IN ('IN', 'TAKINGS', 'OUT')
		GROUP BY l.area, l.category_id, l.cost_center_id`, year)
	if err != nil {
		return YearSums{}, sqlErr("year sums", err)
	}
	defer rows.Close()
	var lines []lineSum
	for rows.Next() {
		var l lineSum
		if err := rows.Scan(&l.Area, &l.CategoryID, &l.Key, &l.NameDe, &l.NameEn, &l.Sport, &l.Taxable, &l.CostCenterID, &l.CostCenterName,
			&l.In, &l.Out); err != nil {
			return YearSums{}, sqlErr("year sums", err)
		}
		lines = append(lines, l)
	}
	if err := rows.Err(); err != nil {
		return YearSums{}, sqlErr("year sums", err)
	}
	var transfers int64
	err = q.QueryRowContext(ctx, `SELECT coalesce(sum(CASE WHEN reverses_id IS NULL THEN amount_cents ELSE -amount_cents END), 0)
		FROM entries WHERE year = ? AND kind = 'TRANSFER_OUT'`, year).Scan(&transfers)
	if err != nil {
		return YearSums{}, sqlErr("transfers", err)
	}
	return aggregate(lines, transfers)
}

// aggregate sums lines up by area, category and cost centre and in
// total, with checked arithmetic.
func aggregate(lines []lineSum, transfers int64) (YearSums, error) {
	var c checked
	out := YearSums{Areas: make([]AreaSum, len(Areas)), Categories: []CategorySum{}, CostCenters: []CostCenterSum{}, TransfersCents: transfers}
	area := map[string]*AreaSum{}
	for i, a := range Areas {
		out.Areas[i].Area = a
		area[a] = &out.Areas[i]
	}
	type catKey struct{ area, id string }
	cats := map[catKey]*CategorySum{}
	centres := map[string]*CostCenterSum{}
	var none *CostCenterSum
	for _, l := range lines {
		a := area[l.Area]
		if a == nil {
			return YearSums{}, fmt.Errorf("store: year sums: unknown area %q", l.Area)
		}
		a.InCents, a.OutCents = c.add(a.InCents, l.In), c.add(a.OutCents, l.Out)

		k := catKey{l.Area, l.CategoryID}
		cs := cats[k]
		if cs == nil {
			cs = &CategorySum{Area: l.Area, CategoryID: l.CategoryID, Key: l.Key, NameDe: l.NameDe, NameEn: l.NameEn}
			cats[k] = cs
		}
		cs.InCents, cs.OutCents = c.add(cs.InCents, l.In), c.add(cs.OutCents, l.Out)

		var cc *CostCenterSum
		if l.CostCenterID == nil {
			if none == nil {
				none = &CostCenterSum{}
			}
			cc = none
		} else {
			if cc = centres[*l.CostCenterID]; cc == nil {
				cc = &CostCenterSum{CostCenterID: l.CostCenterID, Name: l.CostCenterName}
				centres[*l.CostCenterID] = cc
			}
		}
		cc.InCents, cc.OutCents = c.add(cc.InCents, l.In), c.add(cc.OutCents, l.Out)

		out.Totals.InCents, out.Totals.OutCents = c.add(out.Totals.InCents, l.In), c.add(out.Totals.OutCents, l.Out)
		if l.Area == "WGB" {
			out.Basis.WGBIn = c.add(out.Basis.WGBIn, l.In)
		}
		if l.Sport {
			out.Basis.SportIn = c.add(out.Basis.SportIn, l.In)
			out.Basis.HasSport = true
		}
		if l.Taxable {
			out.Basis.TaxableIn = c.add(out.Basis.TaxableIn, l.In)
		}
	}
	for i := range out.Areas {
		a := &out.Areas[i]
		a.SurplusCents = c.sub(a.InCents, a.OutCents)
	}
	out.Totals.SurplusCents = c.sub(out.Totals.InCents, out.Totals.OutCents)
	out.Basis.In = out.Totals.InCents
	if c.err != nil {
		return YearSums{}, fmt.Errorf("store: year sums: %w", c.err)
	}

	for _, cs := range cats {
		out.Categories = append(out.Categories, *cs)
	}
	order := func(a string) int { return slices.Index(Areas, a) }
	slices.SortFunc(out.Categories, func(a, b CategorySum) int {
		return cmp.Or(cmp.Compare(order(a.Area), order(b.Area)), strings.Compare(a.Key, b.Key))
	})
	for _, cc := range centres {
		out.CostCenters = append(out.CostCenters, *cc)
	}
	slices.SortFunc(out.CostCenters, func(a, b CostCenterSum) int {
		return cmp.Or(strings.Compare(deref(a.Name), deref(b.Name)), strings.Compare(*a.CostCenterID, *b.CostCenterID))
	})
	if none != nil {
		out.CostCenters = append(out.CostCenters, *none)
	}
	return out, nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}
