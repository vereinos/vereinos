package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// ErrIntegrity means PRAGMA integrity_check found a damaged database.
var ErrIntegrity = errors.New("store: database is damaged")

// Latest returns the newest schema version this binary knows, the number
// of embedded migrations.
func Latest() int {
	migs, err := loadMigrations(embeddedMigrations())
	if err != nil {
		panic(err) // the embedded files are checked by the tests
	}
	return len(migs)
}

// OpenExisting opens the database at path without applying migrations,
// for commands that must not change the schema (vos-core backup). The file
// must exist; its error then wraps fs.ErrNotExist. A database migrated by
// a newer binary gives ErrSchemaTooNew, an edited migration
// ErrMigrationChanged.
func OpenExisting(ctx context.Context, path string) (*Store, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("store: open %s: not a regular file: %w", path, fs.ErrInvalid)
	}
	db, err := openDB(ctx, path)
	if err != nil {
		return nil, err
	}
	migs, err := loadMigrations(embeddedMigrations())
	if err == nil {
		err = checkApplied(ctx, db, migs)
	}
	if err != nil {
		_ = db.Close()
		return nil, err
	}
	return &Store{db: db}, nil
}

// OpenReadOnly opens the database at path for reading only: SQLite opens
// it with mode=ro and query_only, applies no migration and creates no
// file, whatever the schema version (vos-core backup restore reads the
// replaced database). The file must exist; its error then wraps
// fs.ErrNotExist.
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	info, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("store: open %s: not a regular file: %w", path, fs.ErrInvalid)
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p // C:/… on Windows
	}
	q := url.Values{}
	q.Set("mode", "ro")
	q.Add("_pragma", "busy_timeout(5000)")
	q.Set("_query_only", "1")
	if err := setTempDir(abs); err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	db, err := sql.Open("sqlite", (&url.URL{Scheme: "file", Path: p}).String()+"?"+q.Encode())
	if err != nil {
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	db.SetMaxOpenConns(1)
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: open %s: %w", path, err)
	}
	return &Store{db: db}, nil
}

// VacuumInto writes a consistent copy of the database to path, which must
// not exist yet (VACUUM INTO). The copy has no free pages, so no content
// deleted before is left in it.
func (s *Store) VacuumInto(ctx context.Context, path string) error {
	if _, err := s.db.ExecContext(ctx, `VACUUM INTO ?`, path); err != nil {
		return fmt.Errorf("store: vacuum into: %w", err)
	}
	return nil
}

// IntegrityCheck runs PRAGMA integrity_check. A damaged database gives an
// error wrapping ErrIntegrity with the first problems SQLite reports (page
// and table names, no content).
func (s *Store) IntegrityCheck(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, `PRAGMA integrity_check(10)`)
	if err != nil {
		if strings.Contains(err.Error(), "malformed") || strings.Contains(err.Error(), "not a database") {
			return fmt.Errorf("%w: %v", ErrIntegrity, err)
		}
		return fmt.Errorf("store: integrity check: %w", err)
	}
	defer rows.Close()
	var problems []string
	for rows.Next() {
		var line string
		if err := rows.Scan(&line); err != nil {
			return fmt.Errorf("store: integrity check: %w", err)
		}
		if line != "ok" {
			problems = append(problems, line)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("%w: %v", ErrIntegrity, err)
	}
	if len(problems) > 0 {
		return fmt.Errorf("%w: %s", ErrIntegrity, strings.Join(problems, "; "))
	}
	return nil
}
