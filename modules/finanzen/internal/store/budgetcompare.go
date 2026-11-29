package store

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// The comparison of the adopted budget with the actual figures of a year
// (F5-iii, docs/finanzen-verfahren.md section 14): always the planned
// amount of the whole year, a category without a planned line counts
// with 0, a draft is never compared.

// BudgetFigures are planned, actual and difference (actual − planned) of
// income, expense and surplus.
type BudgetFigures struct {
	PlannedInCents      int64 `json:"planned_in_cents"`
	PlannedOutCents     int64 `json:"planned_out_cents"`
	PlannedSurplusCents int64 `json:"planned_surplus_cents"`
	InCents             int64 `json:"in_cents"`
	OutCents            int64 `json:"out_cents"`
	SurplusCents        int64 `json:"surplus_cents"`
	DiffInCents         int64 `json:"diff_in_cents"`
	DiffOutCents        int64 `json:"diff_out_cents"`
	DiffSurplusCents    int64 `json:"diff_surplus_cents"`
}

// BudgetAreaFigures are the figures of a tax area.
type BudgetAreaFigures struct {
	Area string `json:"area"`
	BudgetFigures
}

// BudgetCompareLine is a category within an area that has a planned
// line or actual figures; PlannedIn and PlannedOut tell whether the
// budget plans that direction (0 and false without).
type BudgetCompareLine struct {
	Area            string  `json:"area"`
	CategoryID      string  `json:"category_id"`
	Key             string  `json:"key"`
	NameDe          string  `json:"name_de"`
	NameEn          *string `json:"name_en"`
	PlannedInCents  int64   `json:"planned_in_cents"`
	PlannedOutCents int64   `json:"planned_out_cents"`
	InCents         int64   `json:"in_cents"`
	OutCents        int64   `json:"out_cents"`
	DiffInCents     int64   `json:"diff_in_cents"`
	DiffOutCents    int64   `json:"diff_out_cents"`
	PlannedIn       bool    `json:"planned_in"`
	PlannedOut      bool    `json:"planned_out"`
}

// BudgetComparison is the highest adopted version of the budget of a year
// against its actual figures; no sub, no reference of the decision.
type BudgetComparison struct {
	BudgetID    string `json:"budget_id"`
	Version     int    `json:"version"`
	AdoptedOn   string `json:"adopted_on"`
	AdoptedBody string `json:"adopted_body"`
	// AdoptedAt is when the decision was recorded (budgets.adopted_at);
	// the cash report compares it with the audit note, the JSON leaves it
	// out.
	AdoptedAt string `json:"-"`
	// Lines by area, then key.
	Lines []BudgetCompareLine `json:"lines"`
	// Areas has all four areas in the order of Areas.
	Areas  []BudgetAreaFigures `json:"areas"`
	Totals BudgetFigures       `json:"totals"`
}

// budgetComparison compares the highest adopted version of the budget of
// year with sums, the actual figures of the same transaction; nil without
// an adopted version. It reads exactly that one version and its lines.
func budgetComparison(ctx context.Context, q querier, year int, sums YearSums) (*BudgetComparison, error) {
	var b BudgetComparison
	err := q.QueryRowContext(ctx, `SELECT id, version, adopted_on, adopted_body, adopted_at FROM budgets
		WHERE year = ? AND state = ? ORDER BY version DESC LIMIT 1`, year, BudgetAdopted).Scan(&b.BudgetID, &b.Version, &b.AdoptedOn, &b.AdoptedBody, &b.AdoptedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("store: budget comparison: %w", err)
	}
	planned, err := budgetLines(ctx, q, b.BudgetID)
	if err != nil {
		return nil, err
	}
	if err := b.compare(planned, sums); err != nil {
		return nil, fmt.Errorf("store: budget comparison: %w", err)
	}
	return &b, nil
}

// compare fills the lines, areas and totals of b from the planned lines
// and the actual sums, with checked arithmetic.
func (b *BudgetComparison) compare(planned []BudgetLine, sums YearSums) error {
	type lineKey struct{ area, category string }
	lines := map[lineKey]*BudgetCompareLine{}
	get := func(area, id, key, nameDe string, nameEn *string) *BudgetCompareLine {
		k := lineKey{area, id}
		l := lines[k]
		if l == nil {
			l = &BudgetCompareLine{Area: area, CategoryID: id, Key: key, NameDe: nameDe, NameEn: nameEn}
			lines[k] = l
		}
		return l
	}
	for _, p := range planned {
		l := get(p.Area, p.CategoryID, p.Key, p.NameDe, p.NameEn)
		if p.Direction == DirIn {
			l.PlannedInCents, l.PlannedIn = p.AmountCents, true
		} else {
			l.PlannedOutCents, l.PlannedOut = p.AmountCents, true
		}
	}
	for _, s := range sums.Categories {
		l := get(s.Area, s.CategoryID, s.Key, s.NameDe, s.NameEn)
		l.InCents, l.OutCents = s.InCents, s.OutCents
	}

	var c checked
	b.Lines = make([]BudgetCompareLine, 0, len(lines))
	b.Areas = make([]BudgetAreaFigures, len(Areas))
	for i, a := range Areas {
		b.Areas[i].Area = a
	}
	for _, l := range lines {
		i := slices.Index(Areas, l.Area)
		if i < 0 {
			return fmt.Errorf("unknown area %q", l.Area)
		}
		l.DiffInCents, l.DiffOutCents = c.sub(l.InCents, l.PlannedInCents), c.sub(l.OutCents, l.PlannedOutCents)
		a := &b.Areas[i].BudgetFigures
		a.PlannedInCents, a.PlannedOutCents = c.add(a.PlannedInCents, l.PlannedInCents), c.add(a.PlannedOutCents, l.PlannedOutCents)
		b.Lines = append(b.Lines, *l)
	}
	for i := range b.Areas {
		a := &b.Areas[i].BudgetFigures
		a.InCents, a.OutCents = sums.Areas[i].InCents, sums.Areas[i].OutCents
		a.finish(&c)
		b.Totals.PlannedInCents, b.Totals.PlannedOutCents = c.add(b.Totals.PlannedInCents, a.PlannedInCents), c.add(b.Totals.PlannedOutCents, a.PlannedOutCents)
	}
	b.Totals.InCents, b.Totals.OutCents = sums.Totals.InCents, sums.Totals.OutCents
	b.Totals.finish(&c)
	if c.err != nil {
		return c.err
	}
	order := func(a string) int { return slices.Index(Areas, a) }
	slices.SortFunc(b.Lines, func(x, y BudgetCompareLine) int {
		return cmp.Or(cmp.Compare(order(x.Area), order(y.Area)), strings.Compare(x.Key, y.Key), strings.Compare(x.CategoryID, y.CategoryID))
	})
	return nil
}

// finish computes the surpluses and differences of f from its planned and
// actual income and expense.
func (f *BudgetFigures) finish(c *checked) {
	f.PlannedSurplusCents = c.sub(f.PlannedInCents, f.PlannedOutCents)
	f.SurplusCents = c.sub(f.InCents, f.OutCents)
	f.DiffInCents = c.sub(f.InCents, f.PlannedInCents)
	f.DiffOutCents = c.sub(f.OutCents, f.PlannedOutCents)
	f.DiffSurplusCents = c.sub(f.SurplusCents, f.PlannedSurplusCents)
}
