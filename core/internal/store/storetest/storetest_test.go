package storetest_test

import (
	"context"
	"testing"

	"github.com/vereinos/vereinos/core/internal/store"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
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
