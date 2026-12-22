// Package storetest gives the tests of the module a migrated database
// without running the migrations for each of them. It does not import
// package store, so the tests inside that package can use it as well.
package storetest

import (
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"testing"

	_ "modernc.org/sqlite" // registers the cgo-free "sqlite" driver
)

// template is the database file as the migrations leave it, built once per
// test program.
var template = sync.OnceValues(build)

// Migrated puts a copy of the template at path and returns path, for
// store.Open(ctx, storetest.Migrated(t, path)...). A file that is already
// there stays as it is, so a helper can use Migrated for a restart and for
// a database of an older version, too.
func Migrated(t testing.TB, path string) string {
	t.Helper()
	data, err := template()
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, fs.ErrExist) {
		return path
	}
	if err != nil {
		t.Fatalf("storetest: %v", err)
	}
	_, err = f.Write(data)
	if err := errors.Join(err, f.Close()); err != nil {
		t.Fatalf("storetest: %v", err)
	}
	return path
}

func build() ([]byte, error) {
	dir, err := os.MkdirTemp("", "storetest-imkerei-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "template.db")
	if err := migrate(path); err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	return readClosed(path)
}

// readClosed reads the database file at path. A WAL with content means
// that the file alone is not the whole database.
func readClosed(path string) ([]byte, error) {
	switch fi, err := os.Stat(path + "-wal"); {
	case err == nil && fi.Size() > 0:
		return nil, fmt.Errorf("template: %d bytes left in the WAL after closing", fi.Size())
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return nil, err
	}
	return os.ReadFile(path)
}

// migrate runs the migration files in order on a new database, as migrate
// of package store does. TestTemplate there compares the two results.
func migrate(path string) (err error) {
	_, self, _, _ := runtime.Caller(0)
	dir := os.DirFS(filepath.Join(filepath.Dir(self), "..", "migrations"))
	files, err := fs.Glob(dir, "*.sql")
	if err != nil {
		return err
	}
	if len(files) == 0 {
		return errors.New("no migrations found")
	}
	slices.Sort(files)
	// The file is read back at once, so nothing needs to reach the disk.
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(OFF)")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, db.Close()) }()
	db.SetMaxOpenConns(1)
	// Foreign keys stay off, SQLite's default: some migrations rebuild a
	// table, and store.migrateOne turns them off as well.
	for i, file := range files {
		body, err := fs.ReadFile(dir, file)
		if err != nil {
			return err
		}
		if _, err := db.Exec(string(body)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
		if _, err := db.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, i+1)); err != nil {
			return err
		}
	}
	return nil
}
