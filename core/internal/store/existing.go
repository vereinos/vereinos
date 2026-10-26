package store

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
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
