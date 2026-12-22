package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"vereinos.org/vereinos/modules/chat/internal/store/storetest"
)

// contents is the schema of db and every row of every table but the times of
// the migrations.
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
				// The time a migration ran.
				if cols[i] == "applied_at" {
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

// TestTemplate: the template of storetest is what the migrations leave,
// nothing else.
func TestTemplate(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	db := func(name string) *sql.DB {
		db, err := sql.Open("sqlite", dsn(filepath.Join(dir, name), false))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	fresh, copied := db("fresh.db"), db(filepath.Base(storetest.Migrated(t, filepath.Join(dir, "copy.db"))))
	if err := migrate(ctx, fresh, embeddedMigrations()); err != nil {
		t.Fatal(err)
	}
	if got, want := contents(t, copied), contents(t, fresh); got != want {
		t.Fatalf("the template differs from the migrations:\n%s\nwant\n%s", got, want)
	}
}

// TestTemplateCopies: what one test writes reaches neither another copy
// nor the template.
func TestTemplateCopies(t *testing.T) {
	a, _ := openTest(t)
	b, _ := openTest(t)
	if _, err := a.w.Exec(`CREATE TABLE only_a (v TEXT) STRICT`); err != nil {
		t.Fatal(err)
	}
	later, _ := openTest(t)
	for name, s := range map[string]*Store{"b": b, "later": later} {
		var n int
		if err := s.w.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'only_a'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d tables of a, %v", name, n, err)
		}
	}
}
