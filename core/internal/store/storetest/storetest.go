// Package storetest provides a migrated store for tests.
package storetest

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/vereinos/vereinos/core/internal/store"
)

// New opens a fully migrated store in a file under t.TempDir() and closes
// it when the test ends. A file (not :memory:) is used so that all pool
// connections share one database.
func New(t testing.TB) *store.Store {
	t.Helper()
	s, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "core.db"))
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
