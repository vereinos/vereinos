package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"
)

// Paging of List.
const (
	DefaultLimit = 20
	MaxLimit     = 50
)

// Item is one notification of an account.
type Item struct {
	ID         string
	Source     string
	Kind       string
	Importance Importance
	Title      map[string]string
	// Text is nil without a text.
	Text      map[string]string
	URL       string
	CreatedAt time.Time
	Read      bool
}

const selectItem = `SELECT seq, id, source, kind, importance, title, text, url, created_at, read_at IS NOT NULL FROM notifications`

// List returns up to limit notifications of accountID, newest first,
// older than the one with ID before ("" for the newest), and whether more
// follow. An unknown or foreign before is ErrNotFound.
func (s *Service) List(ctx context.Context, accountID, before string, limit int) ([]Item, bool, error) {
	limit = min(max(limit, 1), MaxLimit)
	var rows *sql.Rows
	var err error
	if before == "" {
		rows, err = s.db.QueryContext(ctx, selectItem+` WHERE account_id = ? ORDER BY seq DESC LIMIT ?`, accountID, limit+1)
	} else {
		var seq int64
		err = s.db.QueryRowContext(ctx, `SELECT seq FROM notifications WHERE id = ? AND account_id = ?`, before, accountID).Scan(&seq)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, false, ErrNotFound
		}
		if err != nil {
			return nil, false, fmt.Errorf("notify: list: %w", err)
		}
		rows, err = s.db.QueryContext(ctx, selectItem+` WHERE account_id = ? AND seq < ? ORDER BY seq DESC LIMIT ?`, accountID, seq, limit+1)
	}
	if err != nil {
		return nil, false, fmt.Errorf("notify: list: %w", err)
	}
	items, err := scanItems(rows)
	if err != nil {
		return nil, false, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	return items, more, nil
}

// Unread returns the newest up to limit unread notifications of
// accountID, for the desk.
func (s *Service) Unread(ctx context.Context, accountID string, limit int) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx, selectItem+` WHERE account_id = ? AND read_at IS NULL ORDER BY seq DESC LIMIT ?`, accountID, limit)
	if err != nil {
		return nil, fmt.Errorf("notify: unread: %w", err)
	}
	return scanItems(rows)
}

// UnreadCount returns how many notifications of accountID are unread, for
// the bell.
func (s *Service) UnreadCount(ctx context.Context, accountID string) (int, error) {
	var n int
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM notifications WHERE account_id = ? AND read_at IS NULL`, accountID).Scan(&n); err != nil {
		return 0, fmt.Errorf("notify: unread count: %w", err)
	}
	return n, nil
}

// MarkRead marks the notification id of accountID as read; one of another
// account or none at all is ErrNotFound. Reading it again changes nothing.
func (s *Service) MarkRead(ctx context.Context, accountID, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at = coalesce(read_at, ?) WHERE id = ? AND account_id = ?`,
		formatTime(s.now()), id, accountID)
	if err != nil {
		return fmt.Errorf("notify: mark read: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil {
		return fmt.Errorf("notify: mark read: %w", err)
	} else if n == 0 {
		return ErrNotFound
	}
	return nil
}

// MarkAllRead marks every notification of accountID as read.
func (s *Service) MarkAllRead(ctx context.Context, accountID string) error {
	if _, err := s.db.ExecContext(ctx, `UPDATE notifications SET read_at = ? WHERE account_id = ? AND read_at IS NULL`,
		formatTime(s.now()), accountID); err != nil {
		return fmt.Errorf("notify: mark all read: %w", err)
	}
	return nil
}

func scanItems(rows *sql.Rows) ([]Item, error) {
	defer rows.Close()
	out := []Item{}
	for rows.Next() {
		var it Item
		var seq int64
		var title, created string
		var text sql.NullString
		if err := rows.Scan(&seq, &it.ID, &it.Source, &it.Kind, &it.Importance, &title, &text, &it.URL, &created, &it.Read); err != nil {
			return nil, fmt.Errorf("notify: read notifications: %w", err)
		}
		if err := json.Unmarshal([]byte(title), &it.Title); err != nil {
			return nil, fmt.Errorf("notify: notification %d: title: %w", seq, err)
		}
		if text.Valid {
			if err := json.Unmarshal([]byte(text.String), &it.Text); err != nil {
				return nil, fmt.Errorf("notify: notification %d: text: %w", seq, err)
			}
		}
		var err error
		if it.CreatedAt, err = parseTime(created); err != nil {
			return nil, fmt.Errorf("notify: notification %d: created_at: %w", seq, err)
		}
		out = append(out, it)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("notify: read notifications: %w", err)
	}
	return out, nil
}
