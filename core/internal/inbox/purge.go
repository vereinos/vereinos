package inbox

import (
	"context"
	"database/sql"
	"fmt"
	"strconv"
	"time"
)

// Details of a purge event.
const (
	purgeDeleted   = "deleted"
	purgeCount     = "count"
	purgeDocuments = "documents"
)

// Purge deletes what passed its retain_until: documents with their
// deliveries, events, keys and outbox rows, and consent events. It first
// appends a purge event that names the deleted events (the anchor that
// lets Verify check the chain across the gap), checkpoints the WAL so the
// rows leave the files (secure_delete zeroes them), and then removes the
// PDFs no document names any more. It returns how many documents and
// events went.
//
// retain_until is compared with the UTC date, as the delete triggers do.
func (s *Service) Purge(ctx context.Context) (int, error) {
	cutoff := s.now().UTC().Format(time.DateOnly)
	docs, events := 0, 0
	err := s.st.Tx(ctx, func(tx *sql.Tx) error {
		if err := tx.QueryRowContext(ctx, `SELECT count(*) FROM inbox_documents WHERE retain_until < ?`, cutoff).Scan(&docs); err != nil {
			return err
		}
		rows, err := tx.QueryContext(ctx, `SELECT seq FROM inbox_events WHERE retain_until < ? ORDER BY seq`, cutoff)
		if err != nil {
			return err
		}
		var seqs []int64
		for rows.Next() {
			var seq int64
			if err := rows.Scan(&seq); err != nil {
				rows.Close()
				return err
			}
			seqs = append(seqs, seq)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		events = len(seqs)
		if docs == 0 && events == 0 {
			return nil
		}
		if err := s.appendEvent(ctx, tx, newEvent{event: EventPurge, retain: neverPurged, details: map[string]string{
			purgeCount: strconv.Itoa(events), purgeDocuments: strconv.Itoa(docs), purgeDeleted: formatRanges(seqs),
		}}); err != nil {
			return err
		}
		expired := `SELECT id FROM inbox_documents WHERE retain_until < ?`
		// Children first: the foreign keys and the delete triggers of the
		// deliveries look at the documents.
		for _, q := range []struct {
			sql  string
			args []any
		}{
			{`DELETE FROM inbox_outbox WHERE delivery_id IN (SELECT id FROM inbox_deliveries WHERE document_id IN (` + expired + `))`, []any{cutoff}},
			{`DELETE FROM inbox_deliveries WHERE document_id IN (` + expired + `)`, []any{cutoff}},
			{`DELETE FROM inbox_events WHERE retain_until < ?`, []any{cutoff}},
			{`DELETE FROM inbox_keys WHERE retain_until < ? OR document_id IN (` + expired + `)`, []any{cutoff, cutoff}},
			{`DELETE FROM inbox_documents WHERE retain_until < ?`, []any{cutoff}},
		} {
			if _, err := tx.ExecContext(ctx, q.sql, q.args...); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("inbox: purge: %w", err)
	}
	if docs+events > 0 {
		s.log.InfoContext(ctx, "inbox: purged", "documents", docs, "events", events)
		var busy, logFrames, checkpointed int
		if err := s.db.QueryRowContext(ctx, `PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&busy, &logFrames, &checkpointed); err != nil {
			return docs + events, fmt.Errorf("inbox: purge: checkpoint: %w", err)
		}
	}
	files, err := s.sweepFiles(ctx)
	if files > 0 {
		s.log.InfoContext(ctx, "inbox: removed files without document", "count", files)
	}
	return docs + events, err
}

// sweepFiles removes the files without document. Deliveries wait
// meanwhile, so no file goes whose document is about to be committed.
func (s *Service) sweepFiles(ctx context.Context) (int, error) {
	s.files.Lock()
	defer s.files.Unlock()
	referenced, err := s.storedHashes(ctx)
	if err != nil {
		return 0, err
	}
	return s.removeOrphans(referenced)
}

func (s *Service) storedHashes(ctx context.Context) (map[string]bool, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT sha256 FROM inbox_documents`)
	if err != nil {
		return nil, fmt.Errorf("inbox: purge: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var sha string
		if err := rows.Scan(&sha); err != nil {
			return nil, fmt.Errorf("inbox: purge: %w", err)
		}
		out[sha] = true
	}
	return out, rows.Err()
}
