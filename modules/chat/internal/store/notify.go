package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// SetMuted mutes or unmutes conversation id for member subject;
// ErrNotFound if subject is no member.
func (s *Store) SetMuted(ctx context.Context, subject string, id int64, muted bool) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE members SET muted = ? WHERE conversation_id = ? AND subject = ?`, muted, id, subject)
		if err != nil {
			return fmt.Errorf("store: mute: %w", err)
		}
		n, err := res.RowsAffected()
		if err != nil {
			return fmt.Errorf("store: mute: %w", err)
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// Notice is who is to hear of a new message in a conversation.
type Notice struct {
	Kind     string // KindDirect or KindGroup
	Name     string // of a group; empty for direct conversations
	Subjects []string
}

// ClaimNotices picks the members among candidates of conversation id who
// have not muted it and were not told within interval, sets their
// notified_at to now and returns them. Check and set are one write
// transaction (UPDATE … RETURNING), so concurrent messages never tell
// anyone twice. Without candidates the transaction runs all the same: the
// time it takes should not depend on who is there.
func (s *Store) ClaimNotices(ctx context.Context, id int64, candidates []string, now time.Time, interval time.Duration) (Notice, error) {
	if candidates == nil {
		candidates = []string{}
	}
	list, err := json.Marshal(candidates)
	if err != nil {
		return Notice{}, fmt.Errorf("store: notices: %w", err)
	}
	var out Notice
	err = s.tx(ctx, func(tx *sql.Tx) error {
		err := tx.QueryRowContext(ctx, `SELECT kind, name FROM conversations WHERE id = ?`, id).Scan(&out.Kind, &out.Name)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return fmt.Errorf("store: notices: %w", err)
		}
		if out.Kind != KindGroup {
			out.Name = ""
		}
		rows, err := tx.QueryContext(ctx, `UPDATE members SET notified_at = ?1
			WHERE conversation_id = ?2 AND muted = 0 AND (notified_at IS NULL OR notified_at <= ?3)
				AND subject IN (SELECT value FROM json_each(?4))
			RETURNING subject`, FormatTime(now), id, FormatTime(now.Add(-interval)), string(list))
		if err != nil {
			return fmt.Errorf("store: notices: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var sub string
			if err := rows.Scan(&sub); err != nil {
				return fmt.Errorf("store: notices: %w", err)
			}
			out.Subjects = append(out.Subjects, sub)
		}
		if err := rows.Err(); err != nil {
			return fmt.Errorf("store: notices: %w", err)
		}
		return nil
	})
	if err != nil {
		return Notice{}, err
	}
	return out, nil
}
