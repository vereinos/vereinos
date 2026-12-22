// Package storetest provides a migrated store for tests.
package storetest

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"vereinos.org/vereinos/core/internal/store"
)

// template is the file of a new, migrated database, built once per test
// program. store.Open writes nothing but the migrations.
var template = sync.OnceValues(build)

// Migrated puts a copy of the template at path and returns path, for
// store.Open(ctx, storetest.Migrated(t, path)). A file that is already
// there stays as it is, so a helper can use Migrated for a restart, too.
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
	dir, err := os.MkdirTemp("", "storetest-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	path := filepath.Join(dir, "template.db")
	s, err := store.Open(context.Background(), path)
	if err != nil {
		return nil, fmt.Errorf("template: %w", err)
	}
	if err := s.Close(); err != nil {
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

// New opens a fully migrated store in a file under t.TempDir() and closes
// it when the test ends. A file (not :memory:) is used so that all pool
// connections share one database.
func New(t testing.TB) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), Migrated(t, filepath.Join(t.TempDir(), "core.db")))
	if err != nil {
		t.Fatalf("storetest: open store: %v", err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Errorf("storetest: close store: %v", err)
		}
	})
	return s
}

// ExecWithoutTrigger runs query without the trigger named trigger and
// creates the trigger again afterwards, with its original statement. Tests
// use it to build states older databases may hold, e.g. a last
// administrator with a leaving date from before migration 0036.
func ExecWithoutTrigger(t testing.TB, s *store.Store, trigger, query string, args ...any) {
	t.Helper()
	db := s.DB()
	var stmt string
	if err := db.QueryRow(`SELECT sql FROM sqlite_master WHERE type = 'trigger' AND name = ?`, trigger).Scan(&stmt); err != nil {
		t.Fatalf("storetest: trigger %s: %v", trigger, err)
	}
	if _, err := db.Exec(`DROP TRIGGER ` + trigger); err != nil {
		t.Fatalf("storetest: drop trigger %s: %v", trigger, err)
	}
	_, err := db.Exec(query, args...)
	if _, cerr := db.Exec(stmt); cerr != nil {
		t.Fatalf("storetest: create trigger %s again: %v", trigger, cerr)
	}
	if err != nil {
		t.Fatalf("storetest: %s: %v", query, err)
	}
}
