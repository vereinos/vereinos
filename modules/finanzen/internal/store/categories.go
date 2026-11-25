package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"regexp"
)

// MaxCategories bounds the categories of a club, inactive ones included.
const MaxCategories = 200

var (
	categoryKeyPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{1,39}$`)
	chartAccountPattern = regexp.MustCompile(`^[0-9]{4,8}$`)
)

var (
	// ErrKeyExists means another category has the key.
	ErrKeyExists = errors.New("store: key exists")
	// ErrTooManyCategories means the club would have more than
	// MaxCategories categories.
	ErrTooManyCategories = errors.New("store: too many categories")

	// The errors of checkCategory; the API of F1b answers them with 422.
	ErrUnknownCategory   = errors.New("store: unknown category")
	ErrCategoryInactive  = errors.New("store: category inactive")
	ErrCategoryDirection = errors.New("store: category does not fit the direction")
)

// Category is a kind of income or expense of the club. It belongs to the
// club, not to a person.
type Category struct {
	ID              string  `json:"id"`
	Key             string  `json:"key"`
	NameDe          string  `json:"name_de"`
	NameEn          *string `json:"name_en"`
	Direction       string  `json:"direction"`
	DefaultArea     string  `json:"default_area"`
	TaxableTurnover bool    `json:"taxable_turnover"`
	SportEvent      bool    `json:"sport_event"`
	ChartAccount    *string `json:"chart_account"`
	Active          bool    `json:"active"`
	CreatedAt       string  `json:"created_at"`
}

// CategoryInput is a POST /api/categories.
type CategoryInput struct {
	Key             string  `json:"key"`
	NameDe          string  `json:"name_de"`
	NameEn          *string `json:"name_en"`
	Direction       string  `json:"direction"`
	DefaultArea     string  `json:"default_area"`
	TaxableTurnover bool    `json:"taxable_turnover"`
	SportEvent      bool    `json:"sport_event"`
	ChartAccount    *string `json:"chart_account"`
}

// CategoryPatch is a PATCH /api/categories/{id}: key and direction never
// change.
type CategoryPatch struct {
	NameDe          Opt[string] `json:"name_de"`
	NameEn          Opt[string] `json:"name_en"`
	DefaultArea     Opt[string] `json:"default_area"`
	TaxableTurnover Opt[bool]   `json:"taxable_turnover"`
	SportEvent      Opt[bool]   `json:"sport_event"`
	ChartAccount    Opt[string] `json:"chart_account"`
	Active          Opt[bool]   `json:"active"`
}

func validDirection(d string) bool { return d == DirIn || d == DirOut || d == DirBoth }

// optionalText checks a free text field: nil stays nil.
func optionalText(p *string, hi int) (*string, bool) {
	if p == nil {
		return nil, true
	}
	s, ok := text(*p, 1, hi)
	return &s, ok
}

func validChartAccount(p *string) bool { return p == nil || chartAccountPattern.MatchString(*p) }

// checkMarks: the marks count only income (R5-b, R5-c).
func checkMarks(c Category) error {
	if c.Direction != DirIn && (c.TaxableTurnover || c.SportEvent) {
		return invalid("marks")
	}
	return nil
}

// validate checks in and returns it as a category with trimmed names.
func (in CategoryInput) validate() (Category, error) {
	c := Category{Key: in.Key, Direction: in.Direction, DefaultArea: in.DefaultArea, TaxableTurnover: in.TaxableTurnover,
		SportEvent: in.SportEvent, ChartAccount: in.ChartAccount, Active: true}
	if !categoryKeyPattern.MatchString(in.Key) {
		return c, invalid("key")
	}
	var ok bool
	if c.NameDe, ok = text(in.NameDe, 1, 60); !ok {
		return c, invalid("name_de")
	}
	if c.NameEn, ok = optionalText(in.NameEn, 60); !ok {
		return c, invalid("name_en")
	}
	if !validDirection(in.Direction) {
		return c, invalid("direction")
	}
	if !validArea(&in.DefaultArea) {
		return c, invalid("default_area")
	}
	if !validChartAccount(in.ChartAccount) {
		return c, invalid("chart_account")
	}
	return c, checkMarks(c)
}

const categoryColumns = `id, key, name_de, name_en, direction, default_area, taxable_turnover, sport_event, chart_account, active, created_at`

func scanCategory(row interface{ Scan(...any) error }) (Category, error) {
	var c Category
	err := row.Scan(&c.ID, &c.Key, &c.NameDe, &c.NameEn, &c.Direction, &c.DefaultArea, &c.TaxableTurnover, &c.SportEvent,
		&c.ChartAccount, &c.Active, &c.CreatedAt)
	return c, err
}

func readCategory(ctx context.Context, q querier, id string) (Category, error) {
	c, err := scanCategory(q.QueryRowContext(ctx, `SELECT `+categoryColumns+` FROM categories WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Category{}, ErrNotFound
	}
	if err != nil {
		return Category{}, fmt.Errorf("store: category: %w", err)
	}
	return c, nil
}

// Categories returns the categories by direction (IN, OUT, BOTH), then by
// German name; only the active ones unless all.
func (s *Store) Categories(ctx context.Context, all bool) ([]Category, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+categoryColumns+` FROM categories WHERE active = 1 OR ?
		ORDER BY CASE direction WHEN 'IN' THEN 0 WHEN 'OUT' THEN 1 ELSE 2 END, name_de, key`, all)
	if err != nil {
		return nil, fmt.Errorf("store: categories: %w", err)
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		c, err := scanCategory(rows)
		if err != nil {
			return nil, fmt.Errorf("store: categories: %w", err)
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: categories: %w", err)
	}
	return out, nil
}

func insertCategory(ctx context.Context, tx *sql.Tx, c Category, sub string) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO categories (id, key, name_de, name_en, direction, default_area, taxable_turnover, sport_event,
		chart_account, active, created_by_sub, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, c.Key, c.NameDe, c.NameEn, c.Direction, c.DefaultArea, c.TaxableTurnover, c.SportEvent, c.ChartAccount, c.Active,
		nullable(sub), c.CreatedAt)
	if err != nil {
		return fmt.Errorf("store: create category: %w", err)
	}
	return nil
}

// CreateCategory creates an active category as sub and writes
// CATEGORY_CHANGED/CREATED.
func (s *Store) CreateCategory(ctx context.Context, in CategoryInput, sub string) (Category, error) {
	c, err := in.validate()
	if err != nil {
		return Category{}, err
	}
	c.ID, c.CreatedAt = s.newID(), formatTime(s.now())
	err = inTx(ctx, s.db, func(tx *sql.Tx) error {
		var n, taken int
		if err := tx.QueryRowContext(ctx, `SELECT count(*), count(*) FILTER (WHERE key = ?) FROM categories`, c.Key).Scan(&n, &taken); err != nil {
			return fmt.Errorf("store: create category: %w", err)
		}
		switch {
		case taken > 0:
			return ErrKeyExists
		case n >= MaxCategories:
			return ErrTooManyCategories
		}
		if err := insertCategory(ctx, tx, c, sub); err != nil {
			return err
		}
		return s.audit(ctx, tx, sub, AuditCategoryChanged, c.ID, DetailCreated)
	})
	if err != nil {
		return Category{}, err
	}
	return c, nil
}

// PatchCategory changes the fields set in p as sub. A change of name,
// area, marks or chart account writes CATEGORY_CHANGED/UPDATED, a change
// of active DEACTIVATED or REACTIVATED; a patch that changes nothing
// writes nothing. Bookings keep their area: it stands on each line.
func (s *Store) PatchCategory(ctx context.Context, id string, p CategoryPatch, sub string) (Category, error) {
	if !p.NameDe.Set && !p.NameEn.Set && !p.DefaultArea.Set && !p.TaxableTurnover.Set && !p.SportEvent.Set && !p.ChartAccount.Set && !p.Active.Set {
		return Category{}, invalid("patch")
	}
	var out Category
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		before, err := readCategory(ctx, tx, id)
		if err != nil {
			return err
		}
		after := before
		var ok bool
		if p.NameDe.Set {
			if p.NameDe.Value == nil {
				return invalid("name_de")
			}
			if after.NameDe, ok = text(*p.NameDe.Value, 1, 60); !ok {
				return invalid("name_de")
			}
		}
		if p.NameEn.Set {
			if after.NameEn, ok = optionalText(p.NameEn.Value, 60); !ok {
				return invalid("name_en")
			}
		}
		if p.DefaultArea.Set {
			if p.DefaultArea.Value == nil || !validArea(p.DefaultArea.Value) {
				return invalid("default_area")
			}
			after.DefaultArea = *p.DefaultArea.Value
		}
		for _, f := range []struct {
			opt  Opt[bool]
			dst  *bool
			name string
		}{{p.TaxableTurnover, &after.TaxableTurnover, "taxable_turnover"}, {p.SportEvent, &after.SportEvent, "sport_event"}, {p.Active, &after.Active, "active"}} {
			if f.opt.Set {
				if f.opt.Value == nil {
					return invalid(f.name)
				}
				*f.dst = *f.opt.Value
			}
		}
		if p.ChartAccount.Set {
			if !validChartAccount(p.ChartAccount.Value) {
				return invalid("chart_account")
			}
			after.ChartAccount = p.ChartAccount.Value
		}
		if err := checkMarks(after); err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE categories SET name_de = ?, name_en = ?, default_area = ?, taxable_turnover = ?, sport_event = ?,
			chart_account = ?, active = ? WHERE id = ?`,
			after.NameDe, after.NameEn, after.DefaultArea, after.TaxableTurnover, after.SportEvent, after.ChartAccount, after.Active, id)
		if err != nil {
			return fmt.Errorf("store: patch category: %w", err)
		}
		if after.NameDe != before.NameDe || !sameText(after.NameEn, before.NameEn) || after.DefaultArea != before.DefaultArea ||
			after.TaxableTurnover != before.TaxableTurnover || after.SportEvent != before.SportEvent || !sameText(after.ChartAccount, before.ChartAccount) {
			if err := s.audit(ctx, tx, sub, AuditCategoryChanged, id, DetailUpdated); err != nil {
				return err
			}
		}
		if err := s.auditActive(ctx, tx, sub, AuditCategoryChanged, id, before.Active, after.Active); err != nil {
			return err
		}
		out = after
		return nil
	})
	return out, err
}

// auditActive writes DEACTIVATED or REACTIVATED when active changed.
func (s *Store) auditActive(ctx context.Context, tx *sql.Tx, sub, action, id string, before, after bool) error {
	if before == after {
		return nil
	}
	detail := DetailReactivated
	if !after {
		detail = DetailDeactivated
	}
	return s.audit(ctx, tx, sub, action, id, detail)
}

// TemplateResult is the answer of POST /api/categories/template.
type TemplateResult struct {
	Template string `json:"template"`
	Created  int    `json:"created"`
}

// ApplyTemplate creates the categories of template whose keys are
// missing, as sub, and sets settings.template. Categories already there,
// renamed or inactive ones included, stay as they are. If it created a
// category or changed the template, it writes TEMPLATE_APPLIED/CREATED.
func (s *Store) ApplyTemplate(ctx context.Context, template, sub string) (TemplateResult, error) {
	keys, ok := Templates[template]
	if !ok {
		return TemplateResult{}, invalid("template")
	}
	out := TemplateResult{Template: template}
	err := inTx(ctx, s.db, func(tx *sql.Tx) error {
		var existing []string
		if err := collect(ctx, tx, &existing, `SELECT key FROM categories`, func(r *sql.Rows) (k string, err error) {
			err = r.Scan(&k)
			return
		}); err != nil {
			return err
		}
		have := map[string]bool{}
		for _, k := range existing {
			have[k] = true
		}
		var missing []CatalogEntry
		for _, k := range keys {
			if !have[k] {
				e, _ := catalogEntry(k)
				missing = append(missing, e)
			}
		}
		if len(have)+len(missing) > MaxCategories {
			return ErrTooManyCategories
		}
		now := formatTime(s.now())
		for _, e := range missing {
			nameEn := e.NameEn
			c := Category{ID: s.newID(), Key: e.Key, NameDe: e.NameDe, NameEn: &nameEn, Direction: e.Direction, DefaultArea: e.Area,
				TaxableTurnover: e.TaxableTurnover, SportEvent: e.SportEvent, Active: true, CreatedAt: now}
			if err := insertCategory(ctx, tx, c, sub); err != nil {
				return err
			}
		}
		out.Created = len(missing)
		res, err := tx.ExecContext(ctx, `UPDATE settings SET template = ? WHERE id = 1 AND template IS NOT ?`, template, template)
		if err != nil {
			return fmt.Errorf("store: apply template: %w", err)
		}
		changed, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: apply template: %w", err)
		}
		if changed == 0 && out.Created == 0 {
			return nil
		}
		return s.audit(ctx, tx, sub, AuditTemplateApplied, template, DetailCreated)
	})
	if err != nil {
		return TemplateResult{}, err
	}
	return out, nil
}

// checkCategory checks in the transaction of a booking that the category
// id exists, is active and fits entryDir (IN or OUT); BOTH fits either.
func checkCategory(ctx context.Context, q querier, id, entryDir string) (Category, error) {
	c, err := readCategory(ctx, q, id)
	switch {
	case errors.Is(err, ErrNotFound):
		return Category{}, ErrUnknownCategory
	case err != nil:
		return Category{}, err
	case !c.Active:
		return Category{}, ErrCategoryInactive
	case c.Direction != DirBoth && c.Direction != entryDir:
		return Category{}, ErrCategoryDirection
	}
	return c, nil
}
