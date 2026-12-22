package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"vereinos.org/vereinos/modules/finanzen/internal/store/storetest"
)

// contents is the schema of db and every row of every table.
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
		db, err := openDB(ctx, filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = db.Close() })
		return db
	}
	fresh, copied := db("fresh.db"), db(filepath.Base(storetest.Migrated(t, filepath.Join(dir, "copy.db"))))
	if err := migrate(ctx, fresh, migrationFiles); err != nil {
		t.Fatal(err)
	}
	if got, want := contents(t, copied), contents(t, fresh); got != want {
		t.Fatalf("the template differs from the migrations:\n%s\nwant\n%s", got, want)
	}
}

// TestTemplateCopies: what one test writes reaches neither another copy
// nor the template.
func TestTemplateCopies(t *testing.T) {
	dir := t.TempDir()
	a, b := open(t, filepath.Join(dir, "a.db"), Options{}), open(t, filepath.Join(dir, "b.db"), Options{})
	if _, err := a.db.Exec(`CREATE TABLE only_a (v TEXT) STRICT`); err != nil {
		t.Fatal(err)
	}
	for name, s := range map[string]*Store{"b": b, "later": open(t, filepath.Join(dir, "c.db"), Options{})} {
		var n int
		if err := s.db.QueryRow(`SELECT count(*) FROM sqlite_schema WHERE name = 'only_a'`).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d tables of a, %v", name, n, err)
		}
	}
}

// TestTemplateCreatedAt: settings.created_at comes from the clock of the
// test, not from the template.
func TestTemplateCreatedAt(t *testing.T) {
	for _, now := range []time.Time{time.Date(2026, 6, 13, 10, 0, 0, 0, time.UTC), time.Date(2031, 1, 2, 3, 4, 5, 0, time.UTC)} {
		s := open(t, filepath.Join(t.TempDir(), "finanzen.db"), Options{Now: func() time.Time { return now }})
		var got string
		if err := s.db.QueryRow(`SELECT created_at FROM settings WHERE id = 1`).Scan(&got); err != nil || got != formatTime(now) {
			t.Errorf("created_at %q %v, want %s", got, err, formatTime(now))
		}
	}
}
