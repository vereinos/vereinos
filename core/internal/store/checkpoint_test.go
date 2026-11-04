package store

import (
	"context"
	"errors"
	"testing"
)

// holdReader starts a read that
// keeps its snapshot, writes after it, and returns the function that ends
// the read. While it runs, a TRUNCATE checkpoint cannot reset the WAL.
func holdReader(t *testing.T, s *Store) func() {
	t.Helper()
	ctx := context.Background()
	if _, err := s.DB().ExecContext(ctx, `CREATE TABLE IF NOT EXISTS hold (x INTEGER) STRICT; INSERT INTO hold VALUES (1), (2)`); err != nil {
		t.Fatal(err)
	}
	rows, err := s.DB().QueryContext(ctx, `SELECT x FROM hold`)
	if err != nil {
		t.Fatal(err)
	}
	if !rows.Next() {
		t.Fatal("no row to hold")
	}
	if _, err := s.DB().ExecContext(ctx, `INSERT INTO hold VALUES (3)`); err != nil {
		t.Fatal(err)
	}
	return func() { _ = rows.Close() }
}

func TestCheckpoint(t *testing.T) {
	for _, tc := range []struct {
		name   string
		reader bool
		want   error
	}{
		{"idle", false, nil},
		{"reader holds the WAL", true, ErrCheckpointBusy},
	} {
		t.Run(tc.name, func(t *testing.T) {
			s, _ := openTest(t)
			if _, err := s.DB().Exec(`CREATE TABLE t (x TEXT) STRICT; INSERT INTO t VALUES ('a'); DELETE FROM t`); err != nil {
				t.Fatal(err)
			}
			if tc.reader {
				release := holdReader(t, s)
				defer release()
			}
			err := s.Checkpoint(context.Background())
			if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) {
				t.Fatalf("Checkpoint = %v, want %v", err, tc.want)
			}
		})
	}
}
