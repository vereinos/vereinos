package store

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// TestMigrateF1a: a database of F1a with an account migrates to 0002
// with template null and its data unchanged; the triggers keep key,
// direction and id and refuse every DELETE (AK 1).
func TestMigrateF1a(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "finanzen.db")
	body, err := fs.ReadFile(migrationFiles, "migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	db, err := openDB(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	if err := migrate(ctx, db, fstest.MapFS{"migrations/0001_init.sql": {Data: body}}); err != nil {
		t.Fatal(err)
	}
	if err := ensureSettings(ctx, db, "2026-01-01T00:00:00.000000Z"); err != nil {
		t.Fatal(err)
	}
	const account = `INSERT INTO accounts (id, code, name, kind, default_area, iban_last4, created_by_sub, created_at)
		VALUES ('aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa', 'B', 'Girokonto', 'BANK', 'IDEELL', '4711', 'sub-old', '2026-01-02T00:00:00.000000Z')`
	if _, err := db.Exec(account); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE settings SET notify_role = 'kassenwart', small_business = 0`); err != nil {
		t.Fatal(err)
	}
	db.Close()

	s := open(t, path, Options{})
	st, err := s.Settings(ctx)
	if err != nil || st.Template != nil || st.NotifyRole != "kassenwart" || st.SmallBusiness || st.CreatedAt != "2026-01-01T00:00:00.000000Z" {
		t.Fatalf("settings %+v %v", st, err)
	}
	var row string
	if err := s.db.QueryRow(`SELECT id || code || name || kind || default_area || iban_last4 || created_by_sub || created_at FROM accounts`).Scan(&row); err != nil ||
		row != "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"+"B"+"Girokonto"+"BANK"+"IDEELL"+"4711"+"sub-old"+"2026-01-02T00:00:00.000000Z" {
		t.Fatalf("account %q %v", row, err)
	}

	c, err := s.CreateCategory(ctx, CategoryInput{Key: "bar_sales", NameDe: "Theke", Direction: DirIn, DefaultArea: "WGB"}, "sub-x")
	if err != nil {
		t.Fatal(err)
	}
	cc, err := s.CreateCostCenter(ctx, CostCenterInput{Name: "Sommerfest"}, "sub-x")
	if err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{
		`UPDATE categories SET key = 'bar' WHERE id = '` + c.ID + `'`,
		`UPDATE categories SET direction = 'BOTH' WHERE id = '` + c.ID + `'`,
		`UPDATE categories SET id = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' WHERE id = '` + c.ID + `'`,
		`DELETE FROM categories`,
		`UPDATE cost_centers SET id = 'bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb' WHERE id = '` + cc.ID + `'`,
		`DELETE FROM cost_centers`,
		`UPDATE settings SET template = 'MUSIC'`,
		`INSERT INTO categories (id, key, name_de, direction, default_area, taxable_turnover, created_at) VALUES ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'purchases', 'Einkauf', 'OUT', 'WGB', 1, 'x')`,
		`INSERT INTO categories (id, key, name_de, direction, default_area, sport_event, created_at) VALUES ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'diff', 'Differenz', 'BOTH', 'IDEELL', 1, 'x')`,
		`INSERT INTO categories (id, key, name_de, direction, default_area, created_at) VALUES ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'misc', 'Sonstiges', 'OUT', NULL, 'x')`,
		`INSERT INTO categories (id, key, name_de, direction, default_area, created_at) VALUES ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'Misc', 'Sonstiges', 'OUT', 'VV', 'x')`,
		`INSERT INTO cost_centers (id, name, created_at) VALUES ('cccccccc-cccc-4ccc-8ccc-cccccccccccc', 'SOMMERFEST', 'x')`,
	} {
		if _, err := s.db.Exec(q); err == nil {
			t.Errorf("%s: no error", q)
		}
	}
	if _, err := s.db.Exec(`UPDATE categories SET name_de = 'Getränke', active = 0, default_area = 'ZB'`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`UPDATE cost_centers SET name = 'Herbstfest', department_id = 'dep-1', active = 0`); err != nil {
		t.Fatal(err)
	}
}

// TestCatalog: the sizes of the templates, unique keys, sport_event only
// in Sport, marks only on income, and the catalog row by row as the
// table of Prüfpunkt R5 in docs/datenschutz/finanzen.md (AK 2).
func TestCatalog(t *testing.T) {
	for tmpl, want := range map[string]int{TemplateSport: 20, TemplateCulture: 20, TemplateSupport: 12, TemplateEmpty: 0} {
		keys := Templates[tmpl]
		if len(keys) != want || len(keys) > 20 {
			t.Errorf("%s: %d categories, want %d", tmpl, len(keys), want)
		}
		seen := map[string]bool{}
		for _, k := range keys {
			e, ok := catalogEntry(k)
			if !ok || seen[k] {
				t.Errorf("%s: key %q unknown or twice", tmpl, k)
			}
			seen[k] = true
			if e.SportEvent && tmpl != TemplateSport {
				t.Errorf("%s: %s is a sport event", tmpl, k)
			}
		}
	}
	if len(Templates) != 4 {
		t.Errorf("%d templates", len(Templates))
	}
	keys := map[string]bool{}
	for _, e := range Catalog {
		if keys[e.Key] || !categoryKeyPattern.MatchString(e.Key) {
			t.Errorf("key %q twice or invalid", e.Key)
		}
		keys[e.Key] = true
		c := Category{Key: e.Key, Direction: e.Direction, DefaultArea: e.Area, TaxableTurnover: e.TaxableTurnover, SportEvent: e.SportEvent}
		if err := checkMarks(c); err != nil || !validDirection(e.Direction) || !validArea(&e.Area) {
			t.Errorf("%s: %+v", e.Key, e)
		}
		for _, name := range []string{e.NameDe, e.NameEn} {
			if n, ok := text(name, 1, 60); !ok || n != name {
				t.Errorf("%s: name %q", e.Key, name)
			}
		}
		used := false
		for _, ks := range Templates {
			used = used || slices.Contains(ks, e.Key)
		}
		if !used {
			t.Errorf("%s is in no template", e.Key)
		}
	}

	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "..", "docs", "datenschutz", "finanzen.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, ok := strings.Cut(string(doc), "## Prüfpunkt R5")
	if !ok {
		t.Fatal("docs/datenschutz/finanzen.md has no section Prüfpunkt R5")
	}
	var rows [][]string
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") || strings.HasPrefix(line, "| key ") {
			continue
		}
		cells := strings.Split(strings.Trim(line, "|"), "|")
		for j := range cells {
			cells[j] = strings.TrimSpace(cells[j])
		}
		rows = append(rows, cells)
	}
	if len(rows) != len(Catalog) {
		t.Fatalf("R5 has %d rows, the catalog %d", len(rows), len(Catalog))
	}
	mark := func(b bool) string {
		if b {
			return "x"
		}
		return ""
	}
	for i, cells := range rows {
		e := Catalog[i]
		want := []string{e.Key, e.NameDe, e.Direction, e.Area, mark(e.TaxableTurnover), mark(e.SportEvent),
			mark(slices.Contains(Templates[TemplateSport], e.Key)), mark(slices.Contains(Templates[TemplateCulture], e.Key)),
			mark(slices.Contains(Templates[TemplateSupport], e.Key))}
		if !slices.Equal(cells, want) {
			t.Errorf("row %d: R5 %q, catalog %q", i+1, cells, want)
		}
	}
}

// TestCheckCategory: what a booking of F1b-i may use (AK 6).
func TestCheckCategory(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{})
	create := func(key, dir string, active bool) string {
		t.Helper()
		c, err := s.CreateCategory(ctx, CategoryInput{Key: key, NameDe: key, Direction: dir, DefaultArea: "IDEELL"}, "")
		if err != nil {
			t.Fatal(err)
		}
		if !active {
			if _, err := s.PatchCategory(ctx, c.ID, CategoryPatch{Active: Opt[bool]{Set: true, Value: new(false)}}, ""); err != nil {
				t.Fatal(err)
			}
		}
		return c.ID
	}
	in, out, both, off := create("fees", DirIn, true), create("costs", DirOut, true), create("diff", DirBoth, true), create("old", DirIn, false)
	for _, tc := range []struct {
		name, id, dir string
		want          error
	}{
		{"unknown", "dddddddd-dddd-4ddd-8ddd-dddddddddddd", DirIn, ErrUnknownCategory},
		{"inactive", off, DirIn, ErrCategoryInactive},
		{"income as expense", in, DirOut, ErrCategoryDirection},
		{"expense as income", out, DirIn, ErrCategoryDirection},
		{"income", in, DirIn, nil},
		{"expense", out, DirOut, nil},
		{"both as income", both, DirIn, nil},
		{"both as expense", both, DirOut, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := checkCategory(ctx, s.db, tc.id, tc.dir)
			if !errors.Is(err, tc.want) || (err == nil && c.ID != tc.id) {
				t.Fatalf("%+v %v", c, err)
			}
		})
	}
}

// TestCheckCostCenter: what a booking of F1b-i may use (AK 6).
func TestCheckCostCenter(t *testing.T) {
	ctx := context.Background()
	s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{})
	on, err := s.CreateCostCenter(ctx, CostCenterInput{Name: "Fußball", DepartmentID: new("dep-1")}, "")
	if err != nil {
		t.Fatal(err)
	}
	off, err := s.CreateCostCenter(ctx, CostCenterInput{Name: "Sommerfest 2025", Active: new(false)}, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, id string
		want     error
	}{
		{"unknown", "dddddddd-dddd-4ddd-8ddd-dddddddddddd", ErrUnknownCostCenter},
		{"inactive", off.ID, ErrCostCenterInactive},
		{"active", on.ID, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c, err := checkCostCenter(ctx, s.db, tc.id)
			if !errors.Is(err, tc.want) || (err == nil && c.ID != tc.id) {
				t.Fatalf("%+v %v", c, err)
			}
		})
	}
}
