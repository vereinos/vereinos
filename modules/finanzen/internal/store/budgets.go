package store

import (
	"cmp"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/modules/finanzen/internal/retention"
)

// The budget of a fiscal year (F5-i, docs/finanzen-verfahren.md section
// 14): versions with planned amounts per category, area and direction, a
// draft and adopted versions that never change.

// The states of a budget and the bodies that adopt one.
const (
	BudgetDraft   = "DRAFT"
	BudgetAdopted = "ADOPTED"

	BodyMembersMeeting = "MEMBERS_MEETING"
	BodyBoard          = "BOARD"
	BodyOther          = "OTHER"
)

const (
	// MaxBudgetVersions bounds the versions of a year.
	MaxBudgetVersions = 20
	// MaxBudgetLines bounds the lines of a version.
	MaxBudgetLines = 300
	// MaxBudgetLineCents bounds a planned amount.
	MaxBudgetLineCents = 100_000_000_000
	// MaxAdoptedRef bounds the reference of a decision in characters.
	MaxAdoptedRef = 200
)

var (
	// ErrBudgetDraftExists means the year has a draft already.
	ErrBudgetDraftExists = errors.New("store: budget draft exists")
	// ErrBudgetExists means the year has a version already, so it takes
	// no copy of the year before.
	ErrBudgetExists = errors.New("store: budget exists")
	// ErrTooManyVersions means the year has MaxBudgetVersions versions.
	ErrTooManyVersions = errors.New("store: too many budget versions")
	// ErrBudgetAdopted means the budget is adopted and stays as it is.
	ErrBudgetAdopted = errors.New("store: budget adopted")
	// ErrBudgetEmpty means the draft has no line to adopt.
	ErrBudgetEmpty = errors.New("store: budget empty")
	// ErrBudgetChanged means the lines are no longer those seen
	// (lines_sha256).
	ErrBudgetChanged = errors.New("store: budget changed")
	// ErrDirectionMismatch means the direction of a line does not fit
	// its category.
	ErrDirectionMismatch = errors.New("store: direction does not fit the category")
)

// BudgetLineInput is a line of PUT /api/budgets/{id}/lines.
type BudgetLineInput struct {
	CategoryID  string `json:"category_id"`
	Area        string `json:"area"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amount_cents"`
}

// BudgetLine is a line with the key and names of its category.
type BudgetLine struct {
	CategoryID  string  `json:"category_id"`
	Key         string  `json:"key"`
	NameDe      string  `json:"name_de"`
	NameEn      *string `json:"name_en"`
	Area        string  `json:"area"`
	Direction   string  `json:"direction"`
	AmountCents int64   `json:"amount_cents"`
}

// BudgetAreaSum is the planned income and expense of a tax area.
type BudgetAreaSum struct {
	Area     string `json:"area"`
	InCents  int64  `json:"in_cents"`
	OutCents int64  `json:"out_cents"`
}

// Budget is a version of the budget of a year without its lines; no sub.
type Budget struct {
	ID          string  `json:"id"`
	Year        int     `json:"year"`
	Version     int     `json:"version"`
	State       string  `json:"state"`
	AdoptedOn   *string `json:"adopted_on"`
	AdoptedBody *string `json:"adopted_body"`
	AdoptedRef  *string `json:"adopted_ref"`
	CreatedAt   string  `json:"created_at"`
	AdoptedAt   *string `json:"adopted_at"`
	InCents     int64   `json:"in_cents"`
	OutCents    int64   `json:"out_cents"`
	LinesSHA256 string  `json:"lines_sha256"`
}

// BudgetDetail is a version with its lines in the order of lines_sha256
// and the sums of every tax area.
type BudgetDetail struct {
	Budget
	Lines []BudgetLine    `json:"lines"`
	Areas []BudgetAreaSum `json:"areas"`
}

// Budgets is GET /api/years/{year}/budgets: every version, oldest first,
// Current, the highest adopted one (nil without), and whether the year is
// opened (false for the next year, see budgetYear).
type Budgets struct {
	Year    int      `json:"year"`
	Opened  bool     `json:"opened"`
	Budgets []Budget `json:"budgets"`
	Current *string  `json:"current"`
}

// AdoptInput is what AdoptBudget needs.
type AdoptInput struct {
	AdoptedOn   string
	AdoptedBody string
	AdoptedRef  *string
	LinesSHA256 string
}

// canonicalLine is a line as lines_sha256 hashes it.
type canonicalLine struct {
	CategoryID  string `json:"category_id"`
	Area        string `json:"area"`
	Direction   string `json:"direction"`
	AmountCents int64  `json:"amount_cents"`
}

func compareLines(a, b BudgetLine) int {
	return cmp.Or(strings.Compare(a.CategoryID, b.CategoryID), strings.Compare(a.Area, b.Area), strings.Compare(a.Direction, b.Direction))
}

// linesDigest is lines_sha256: SHA-256 of the JSON array of the lines
// sorted by category_id, area and direction, each with these four fields.
func linesDigest(lines []BudgetLine) string {
	sorted := slices.Clone(lines)
	slices.SortFunc(sorted, compareLines)
	out := make([]canonicalLine, 0, len(sorted))
	for _, l := range sorted {
		out = append(out, canonicalLine{CategoryID: l.CategoryID, Area: l.Area, Direction: l.Direction, AmountCents: l.AmountCents})
	}
	body, err := json.Marshal(out)
	if err != nil {
		panic("store: budget lines: " + err.Error()) // strings and ints only
	}
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

// budgetSums are the totals and the sums of every area of lines;
// ErrOverflow beyond int64.
func budgetSums(lines []BudgetLine) (in, out int64, areas []BudgetAreaSum, err error) {
	var c checked
	areas = make([]BudgetAreaSum, len(Areas))
	for i, a := range Areas {
		areas[i].Area = a
	}
	for _, l := range lines {
		i := slices.Index(Areas, l.Area)
		if i < 0 {
			return 0, 0, nil, fmt.Errorf("store: budget area %q", l.Area)
		}
		if l.Direction == DirIn {
			areas[i].InCents = c.add(areas[i].InCents, l.AmountCents)
			in = c.add(in, l.AmountCents)
		} else {
			areas[i].OutCents = c.add(areas[i].OutCents, l.AmountCents)
			out = c.add(out, l.AmountCents)
		}
	}
	if c.err != nil {
		return 0, 0, nil, c.err
	}
	return in, out, areas, nil
}

// validateLines checks the form of in, without the categories.
func validateLines(in []BudgetLineInput) error {
	if len(in) > MaxBudgetLines {
		return invalid("lines")
	}
	type lineKey struct{ category, area, direction string }
	seen := map[lineKey]bool{}
	for _, l := range in {
		if !slices.Contains(Areas, l.Area) {
			return invalid("area")
		}
		if l.Direction != DirIn && l.Direction != DirOut {
			return invalid("direction")
		}
		if l.AmountCents < 1 || l.AmountCents > MaxBudgetLineCents {
			return invalid("amount_cents")
		}
		k := lineKey{l.CategoryID, l.Area, l.Direction}
		if seen[k] {
			return invalid("lines")
		}
		seen[k] = true
	}
	return nil
}

const budgetColumns = `id, year, version, state, adopted_on, adopted_body, adopted_ref, created_at, adopted_at`

func scanBudget(r interface{ Scan(...any) error }) (Budget, error) {
	var b Budget
	err := r.Scan(&b.ID, &b.Year, &b.Version, &b.State, &b.AdoptedOn, &b.AdoptedBody, &b.AdoptedRef, &b.CreatedAt, &b.AdoptedAt)
	return b, err
}

// budgetLines are the lines of the budget id in the order of
// lines_sha256.
func budgetLines(ctx context.Context, q querier, id string) ([]BudgetLine, error) {
	out := []BudgetLine{}
	err := each(ctx, q, `SELECT l.category_id, c.key, c.name_de, c.name_en, l.area, l.direction, l.amount_cents
			FROM budget_lines l JOIN categories c ON c.id = l.category_id WHERE l.budget_id = ? ORDER BY l.category_id, l.area, l.direction`,
		func(r *sql.Rows) error {
			var l BudgetLine
			if err := r.Scan(&l.CategoryID, &l.Key, &l.NameDe, &l.NameEn, &l.Area, &l.Direction, &l.AmountCents); err != nil {
				return err
			}
			out = append(out, l)
			return nil
		}, id)
	if err != nil {
		return nil, fmt.Errorf("store: budget lines: %w", err)
	}
	return out, nil
}

// budgetDetail reads the budget id with its lines; ErrNotFound without.
func budgetDetail(ctx context.Context, q querier, id string) (BudgetDetail, error) {
	b, err := scanBudget(q.QueryRowContext(ctx, `SELECT `+budgetColumns+` FROM budgets WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return BudgetDetail{}, ErrNotFound
	}
	if err != nil {
		return BudgetDetail{}, fmt.Errorf("store: budget: %w", err)
	}
	return withLines(ctx, q, b)
}

func withLines(ctx context.Context, q querier, b Budget) (BudgetDetail, error) {
	lines, err := budgetLines(ctx, q, b.ID)
	if err != nil {
		return BudgetDetail{}, err
	}
	d := BudgetDetail{Budget: b, Lines: lines}
	if d.InCents, d.OutCents, d.Areas, err = budgetSums(lines); err != nil {
		return BudgetDetail{}, err
	}
	d.LinesSHA256 = linesDigest(lines)
	return d, nil
}

// budgetYear reports whether year takes a budget: a fiscal year is
// opened, the year right after the last fiscal year is not opened yet
// (decided 2026-11-30); every other year is ErrYearNotFound. The trigger
// budgets_year holds the same rule.
func budgetYear(ctx context.Context, q querier, year int) (opened bool, err error) {
	var fiscal bool
	var last sql.NullInt64
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM fiscal_years WHERE year = ?), (SELECT max(year) FROM fiscal_years)`, year).
		Scan(&fiscal, &last)
	switch {
	case err != nil:
		return false, fmt.Errorf("store: budget year: %w", err)
	case fiscal:
		return true, nil
	case last.Valid && int64(year) == last.Int64+1:
		return false, nil
	}
	return false, ErrYearNotFound
}

// Budgets returns every version of the budget of year, oldest first; a
// year that takes no budget (budgetYear) is ErrYearNotFound.
func (s *Store) Budgets(ctx context.Context, year int) (Budgets, error) {
	out := Budgets{Year: year, Budgets: []Budget{}}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		opened, err := budgetYear(ctx, tx, year)
		if err != nil {
			return err
		}
		out.Opened = opened
		var list []Budget
		err = each(ctx, tx, `SELECT `+budgetColumns+` FROM budgets WHERE year = ? ORDER BY version`, func(r *sql.Rows) error {
			b, err := scanBudget(r)
			if err != nil {
				return err
			}
			list = append(list, b)
			return nil
		}, year)
		if err != nil {
			return fmt.Errorf("store: budgets: %w", err)
		}
		for _, b := range list {
			d, err := withLines(ctx, tx, b)
			if err != nil {
				return err
			}
			out.Budgets = append(out.Budgets, d.Budget)
			if b.State == BudgetAdopted {
				out.Current = &d.ID
			}
		}
		return nil
	})
	if err != nil {
		return Budgets{}, err
	}
	return out, nil
}

// Budget returns the version id with its lines; ErrNotFound without it.
func (s *Store) Budget(ctx context.Context, id string) (BudgetDetail, error) {
	return budgetDetail(ctx, s.db, id)
}

// CreateBudget opens a draft of the budget of year as sub with version
// MAX + 1 and the lines of the highest adopted version (none without
// one), and writes BUDGET_CHANGED/CREATED. A closed year is allowed, and
// so is the next year before it is opened (budgetYear).
//
// With from, the id of the highest adopted version of year − 1, it opens
// version 1 instead, a copy of the lines of from (inactive categories
// too), and writes BUDGET_CHANGED/CREATED_FROM_PREVIOUS (F5-iv); the year
// must have no version yet.
//
// Errors: ErrYearNotFound, ErrBudgetDraftExists, ErrTooManyVersions; with
// from also ErrInvalid (no UUID), ErrBudgetExists and ErrBudgetChanged
// (from is not the current version of the year before).
func (s *Store) CreateBudget(ctx context.Context, year int, sub, from string) (BudgetDetail, error) {
	if from != "" && !uuidPattern.MatchString(from) {
		return BudgetDetail{}, invalid("copy_from")
	}
	var out BudgetDetail
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := budgetYear(ctx, tx, year); err != nil {
			return err
		}
		var drafts, last int
		var current sql.NullString
		err := tx.QueryRowContext(ctx, `SELECT count(*) FILTER (WHERE state = ?2), coalesce(max(version), 0),
				(SELECT id FROM budgets WHERE year = ?1 AND state = ?3 ORDER BY version DESC LIMIT 1)
			FROM budgets WHERE year = ?1`, year, BudgetDraft, BudgetAdopted).Scan(&drafts, &last, &current)
		if err != nil {
			return fmt.Errorf("store: create budget: %w", err)
		}
		source, detail := current, DetailCreated
		switch {
		case from != "" && last > 0:
			return ErrBudgetExists
		case drafts > 0:
			return ErrBudgetDraftExists
		case last >= MaxBudgetVersions:
			return ErrTooManyVersions
		case from != "":
			var prev sql.NullString
			err := tx.QueryRowContext(ctx, `SELECT id FROM budgets WHERE year = ? AND state = ? ORDER BY version DESC LIMIT 1`,
				year-1, BudgetAdopted).Scan(&prev)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return fmt.Errorf("store: create budget: %w", err)
			}
			if !prev.Valid || prev.String != from {
				return ErrBudgetChanged
			}
			source, detail = prev, DetailCreatedFromPrevious
		}
		id := s.newID()
		_, err = tx.ExecContext(ctx, `INSERT INTO budgets (id, year, version, state, created_by_sub, created_at, retain_until) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			id, year, last+1, BudgetDraft, nullable(sub), formatTime(s.now()), retention.RecordRetainUntil(year).Format(time.DateOnly))
		if err != nil {
			return fmt.Errorf("store: create budget: %w", err)
		}
		if source.Valid {
			_, err = tx.ExecContext(ctx, `INSERT INTO budget_lines (budget_id, category_id, area, direction, amount_cents)
				SELECT ?, category_id, area, direction, amount_cents FROM budget_lines WHERE budget_id = ?`, id, source.String)
			if err != nil {
				return fmt.Errorf("store: create budget: %w", err)
			}
		}
		if err := s.audit(ctx, tx, sub, AuditBudgetChanged, id, detail); err != nil {
			return err
		}
		out, err = budgetDetail(ctx, tx, id)
		return err
	})
	if err != nil {
		return BudgetDetail{}, err
	}
	return out, nil
}

// draftBudget reads the budget id for a change: ErrNotFound without it,
// ErrBudgetAdopted when it is adopted.
func draftBudget(ctx context.Context, q querier, id string) (BudgetDetail, error) {
	d, err := budgetDetail(ctx, q, id)
	if err != nil {
		return BudgetDetail{}, err
	}
	if d.State != BudgetDraft {
		return BudgetDetail{}, ErrBudgetAdopted
	}
	return d, nil
}

// categoryDirections maps the id of every category, inactive ones too,
// to its direction.
func categoryDirections(ctx context.Context, q querier) (map[string]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, direction FROM categories`)
	if err != nil {
		return nil, fmt.Errorf("store: categories: %w", err)
	}
	defer rows.Close()
	dirs := map[string]string{}
	for rows.Next() {
		var id, dir string
		if err := rows.Scan(&id, &dir); err != nil {
			return nil, fmt.Errorf("store: categories: %w", err)
		}
		dirs[id] = dir
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: categories: %w", err)
	}
	return dirs, nil
}

// SetBudgetLines replaces every line of the draft id as sub: at most
// MaxBudgetLines, each with a known category whose direction fits
// (inactive ones too, so that copies of old versions pass), an area, IN
// or OUT and 1 … MaxBudgetLineCents, no key twice. The stored lines must
// still be seen (their lines_sha256); otherwise nothing changes. It writes
// BUDGET_CHANGED/LINES_SET when the lines changed.
//
// Errors: ErrInvalid, ErrNotFound, ErrBudgetAdopted, ErrBudgetChanged,
// ErrUnknownCategory, ErrDirectionMismatch.
func (s *Store) SetBudgetLines(ctx context.Context, id string, in []BudgetLineInput, seen, sub string) (BudgetDetail, error) {
	if err := validateLines(in); err != nil {
		return BudgetDetail{}, err
	}
	var out BudgetDetail
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err := draftBudget(ctx, tx, id)
		if err != nil {
			return err
		}
		if seen != d.LinesSHA256 {
			return ErrBudgetChanged
		}
		dirs, err := categoryDirections(ctx, tx)
		if err != nil {
			return err
		}
		for _, l := range in {
			dir, ok := dirs[l.CategoryID]
			switch {
			case !ok:
				return ErrUnknownCategory
			case dir != DirBoth && dir != l.Direction:
				return ErrDirectionMismatch
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM budget_lines WHERE budget_id = ?`, id); err != nil {
			return fmt.Errorf("store: budget lines: %w", err)
		}
		for _, l := range in {
			if _, err := tx.ExecContext(ctx, `INSERT INTO budget_lines (budget_id, category_id, area, direction, amount_cents) VALUES (?, ?, ?, ?, ?)`,
				id, l.CategoryID, l.Area, l.Direction, l.AmountCents); err != nil {
				return fmt.Errorf("store: budget lines: %w", err)
			}
		}
		if out, err = budgetDetail(ctx, tx, id); err != nil {
			return err
		}
		if out.LinesSHA256 == d.LinesSHA256 {
			return nil
		}
		return s.audit(ctx, tx, sub, AuditBudgetChanged, id, DetailLinesSet)
	})
	if err != nil {
		return BudgetDetail{}, err
	}
	return out, nil
}

// validate checks in and returns the reference trimmed, nil when it is
// left out or blank.
func (in AdoptInput) validate() (*string, error) {
	if _, ok := parseDay(in.AdoptedOn); !ok {
		return nil, invalid("adopted_on")
	}
	if in.AdoptedBody != BodyMembersMeeting && in.AdoptedBody != BodyBoard && in.AdoptedBody != BodyOther {
		return nil, invalid("adopted_body")
	}
	if in.AdoptedRef == nil || strings.TrimSpace(*in.AdoptedRef) == "" {
		return nil, nil
	}
	ref, ok := text(*in.AdoptedRef, 1, MaxAdoptedRef)
	if !ok {
		return nil, invalid("adopted_ref")
	}
	return &ref, nil
}

// AdoptBudget records the decision on the draft id as sub: no restore
// pending, adopted_on between January 1st of the year before the budget
// year and today (Europe/Berlin), the lines still in.LinesSHA256 and not
// empty. It writes BUDGET_CHANGED/ADOPTED. A closed year is allowed: the
// budget changes nothing of its entries, closing or audit.
//
// Errors: ErrInvalid, ErrNotFound, ErrBudgetAdopted,
// ErrRestoreUnconfirmed, ErrBudgetChanged, ErrBudgetEmpty.
func (s *Store) AdoptBudget(ctx context.Context, id string, in AdoptInput, sub string) (BudgetDetail, error) {
	ref, err := in.validate()
	if err != nil {
		return BudgetDetail{}, err
	}
	var out BudgetDetail
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		d, err := draftBudget(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := s.checkRestore(ctx, tx); err != nil {
			return err
		}
		on, _ := parseDay(in.AdoptedOn)
		if on.Before(time.Date(d.Year-1, time.January, 1, 0, 0, 0, 0, time.UTC)) || on.After(s.Today()) {
			return invalid("adopted_on")
		}
		if in.LinesSHA256 != d.LinesSHA256 {
			return ErrBudgetChanged
		}
		if len(d.Lines) == 0 {
			return ErrBudgetEmpty
		}
		_, err = tx.ExecContext(ctx, `UPDATE budgets SET state = ?, adopted_on = ?, adopted_body = ?, adopted_ref = ?, adopted_by_sub = ?, adopted_at = ?
			WHERE id = ?`, BudgetAdopted, in.AdoptedOn, in.AdoptedBody, ref, nullable(sub), formatTime(s.now()), id)
		if err != nil {
			return fmt.Errorf("store: adopt budget: %w", err)
		}
		if err := s.audit(ctx, tx, sub, AuditBudgetChanged, id, DetailAdopted); err != nil {
			return err
		}
		out, err = budgetDetail(ctx, tx, id)
		return err
	})
	if err != nil {
		return BudgetDetail{}, err
	}
	return out, nil
}

// DiscardBudget deletes the draft id with its lines as sub and writes
// BUDGET_CHANGED/DISCARDED. Errors: ErrNotFound, ErrBudgetAdopted.
func (s *Store) DiscardBudget(ctx context.Context, id, sub string) error {
	return inTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := draftBudget(ctx, tx, id); err != nil {
			return err
		}
		for _, q := range []string{`DELETE FROM budget_lines WHERE budget_id = ?`, `DELETE FROM budgets WHERE id = ?`} {
			if _, err := tx.ExecContext(ctx, q, id); err != nil {
				return fmt.Errorf("store: discard budget: %w", err)
			}
		}
		return s.audit(ctx, tx, sub, AuditBudgetChanged, id, DetailDiscarded)
	})
}

// BudgetsBy reports whether sub created or adopted an adopted budget:
// /vos/erase names budgets in retained then.
func (s *Store) BudgetsBy(ctx context.Context, sub string) (bool, error) {
	var found bool
	err := s.db.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM budgets WHERE state = ?1 AND (created_by_sub = ?2 OR adopted_by_sub = ?2))`,
		BudgetAdopted, sub).Scan(&found)
	if err != nil {
		return false, fmt.Errorf("store: budgets by: %w", err)
	}
	return found, nil
}
