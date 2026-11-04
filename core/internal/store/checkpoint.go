package store

import (
	"context"
	"errors"
	"fmt"
)

// ErrCheckpointBusy means a checkpoint could not finish because readers
// still use the WAL; its frames, deleted rows included, stay until a later
// checkpoint.
var ErrCheckpointBusy = errors.New("store: WAL checkpoint incomplete, readers busy")

// Checkpoint runs PRAGMA wal_checkpoint(TRUNCATE), so deleted rows leave
// the WAL (see doc.go). It returns ErrCheckpointBusy if busy is not 0.
func (s *Store) Checkpoint(ctx context.Context) error {
	var busy, logFrames, checkpointed int
	if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointed); err != nil {
		return fmt.Errorf("store: checkpoint: %w", err)
	}
	if busy != 0 {
		return ErrCheckpointBusy
	}
	return nil
}
