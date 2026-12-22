package storetest_test

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"vereinos.org/vereinos/core/internal/store"
	"vereinos.org/vereinos/core/internal/store/storetest"
)

func TestNewIsMigratedAndClosedAfterTest(t *testing.T) {
	ctx := context.Background()
	var s *store.Store
	t.Run("inner", func(t *testing.T) {
		s = storetest.New(t)
		v, err := s.SchemaVersion(ctx)
		if err != nil {
			t.Fatal(err)
		}
		if v < 1 {
			t.Fatalf("SchemaVersion = %d, want migrated store", v)
		}
		if err := s.DB().PingContext(ctx); err != nil {
			t.Fatalf("Ping during test: %v", err)
		}
	})
	if err := s.DB().PingContext(ctx); err == nil {
		t.Fatal("store still open after the subtest ended")
	}
}

// contents is the schema of db and every row of every table but the times
// the migrations write.
func contents(t *testing.T, db *sql.DB) string {
	t.Helper()
	var b strings.Builder
	dump := func(query string) {
		rows, err := db.Query(query)
		if err != nil {
			t.Fatalf("%s: %v", query, err)
		}
		defer rows.Close()
		cols, err := rows.Columns()
		if err != nil {
			t.Fatal(err)
		}
		values, dest := make([]any, len(cols)), make([]any, len(cols))
		for i := range values {
			dest[i] = &values[i]
		}
		fmt.Fprintln(&b, query)
		for rows.Next() {
			if err := rows.Scan(dest...); err != nil {
				t.Fatal(err)
			}
			for i, v := range values {
				// Migrations write the time they run.
				if slices.Contains([]string{"applied_at", "created_at", "updated_at"}, cols[i]) {
					continue
				}
				fmt.Fprintf(&b, "%s=%#v ", cols[i], v)
			}
			b.WriteString("\n")
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
	}
	dump(`PRAGMA user_version`)
	dump(`SELECT * FROM sqlite_schema ORDER BY type, name`)
	rows, err := db.Query(`SELECT name FROM sqlite_schema WHERE type = 'table' ORDER BY name`)
	if err != nil {
		t.Fatal(err)
	}
	var tables []string
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, name)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	for _, name := range tables {
		dump(`SELECT * FROM "` + name + `"`)
	}
	return b.String()
}

// TestTemplate: a copy of the template is the same as a database that ran
// the migrations itself.
func TestTemplate(t *testing.T) {
	dir := t.TempDir()
	fresh, err := store.Open(context.Background(), filepath.Join(dir, "fresh.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer fresh.Close()
	copied, err := sql.Open("sqlite", storetest.Migrated(t, filepath.Join(dir, "copy.db")))
	if err != nil {
		t.Fatal(err)
	}
	defer copied.Close()
	if got, want := contents(t, copied), contents(t, fresh.DB()); got != want {
		t.Fatalf("the template differs from the migrations:\n%s\nwant\n%s", got, want)
	}
}

// TestTemplateCopies: what one test writes reaches neither another copy
// nor the template.
func TestTemplateCopies(t *testing.T) {
	a, b := storetest.New(t), storetest.New(t)
	if _, err := a.DB().Exec(`CREATE TABLE only_a (v TEXT) STRICT`); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*store.Store{"b": b, "later": storetest.New(t)} {
		var n int
		if err := s.DB().QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'only_a'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d tables of a, %v", name, n, err)
		}
	}
}
