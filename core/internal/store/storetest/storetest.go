// Package storetest provides a migrated store for tests.
package storetest

import (
	"context"
	"path/filepath"
	"testing"

	"codeberg.org/oerm/vereinos/core/internal/store"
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
