package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
)

// MaxUnreadTotal caps the sum of unread messages of one subject, the
// largest number the counter of the core takes (sdk/counters.md).
const MaxUnreadTotal = 1_000_000

// TotalsBatch is how many subjects one query of UnreadTotals asks for.
const TotalsBatch = 500

// UnreadTotals returns the sum of unread messages of each subject over
// the conversations the subject has not muted, after the rule of the
// list (not deleted, not one's own), capped at MaxUnreadTotal. Every
// subject asked for is in the map; one without membership has 0.
func (s *Store) UnreadTotals(ctx context.Context, subjects []string) (map[string]int, error) {
	out := make(map[string]int, len(subjects))
	for _, sub := range subjects {
		out[sub] = 0
	}
	tx, err := s.r.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: unread totals: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for start := 0; start < len(subjects); start += TotalsBatch {
		batch := subjects[start:min(start+TotalsBatch, len(subjects))]
		list, err := json.Marshal(batch)
		if err != nil {
			return nil, fmt.Errorf("store: unread totals: %w", err)
		}
		rows, err := tx.QueryContext(ctx, `SELECT me.subject, MIN(?1, SUM(
				(SELECT COUNT(*) FROM messages u WHERE u.conversation_id = me.conversation_id AND u.id > me.last_read_message_id
					AND u.deleted_at IS NULL AND u.author_subject IS NOT me.subject)))
			FROM members me
			WHERE me.muted = 0 AND me.subject IN (SELECT value FROM json_each(?2))
			GROUP BY me.subject`, MaxUnreadTotal, string(list))
		if err != nil {
			return nil, fmt.Errorf("store: unread totals: %w", err)
		}
		for rows.Next() {
			var sub string
			var n int
			if err := rows.Scan(&sub, &n); err != nil {
				rows.Close()
				return nil, fmt.Errorf("store: unread totals: %w", err)
			}
			out[sub] = n
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, fmt.Errorf("store: unread totals: %w", err)
		}
	}
	return out, nil
}

// AccountSubjects returns the subjects of all accounts, sorted.
func (s *Store) AccountSubjects(ctx context.Context) ([]string, error) {
	rows, err := s.r.QueryContext(ctx, `SELECT subject FROM accounts ORDER BY subject`)
	if err != nil {
		return nil, fmt.Errorf("store: account subjects: %w", err)
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var sub string
		if err := rows.Scan(&sub); err != nil {
			return nil, fmt.Errorf("store: account subjects: %w", err)
		}
		out = append(out, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: account subjects: %w", err)
	}
	return out, nil
}
