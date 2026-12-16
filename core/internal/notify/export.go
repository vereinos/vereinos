package notify

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Export is what the notifications store about an account, for the access
// report (Art. 15 GDPR, docs/datenschutz/auskunft.md). The idempotency
// keys stay out: they belong to no account.
type Export struct {
	Notifications []ExportNotification `json:"notifications"`
	Mutes         []ExportMute         `json:"mutes"`
}

// ExportNotification is one notification without its internal IDs.
type ExportNotification struct {
	Source     string            `json:"source"`
	Kind       string            `json:"kind"`
	Importance string            `json:"importance"`
	Title      map[string]string `json:"title"`
	Text       map[string]string `json:"text,omitempty"`
	URL        string            `json:"url"`
	CreatedAt  time.Time         `json:"created_at"`
	ReadAt     *time.Time        `json:"read_at"`
}

// ExportMute is one muted source or kind ("*" for the whole source).
type ExportMute struct {
	Source string `json:"source"`
	Kind   string `json:"kind"`
}

// Counts are the numbers the access report shows.
func (e Export) Counts() map[string]int {
	return map[string]int{"notifications": len(e.Notifications), "mutes": len(e.Mutes)}
}

// ExportOf reads every notification and mute of the account, oldest
// first. It only reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (Export, error) {
	out := Export{Notifications: []ExportNotification{}, Mutes: []ExportMute{}}
	rows, err := st.DB().QueryContext(ctx, `SELECT source, kind, importance, title, text, url, created_at, read_at
		FROM notifications WHERE account_id = ? ORDER BY seq`, accountID)
	if err != nil {
		return Export{}, fmt.Errorf("notify: export: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var n ExportNotification
		var title, created string
		var text, read sql.NullString
		if err := rows.Scan(&n.Source, &n.Kind, &n.Importance, &title, &text, &n.URL, &created, &read); err != nil {
			return Export{}, fmt.Errorf("notify: export: %w", err)
		}
		if err := json.Unmarshal([]byte(title), &n.Title); err != nil {
			return Export{}, fmt.Errorf("notify: export title: %w", err)
		}
		if text.Valid {
			if err := json.Unmarshal([]byte(text.String), &n.Text); err != nil {
				return Export{}, fmt.Errorf("notify: export text: %w", err)
			}
		}
		if n.CreatedAt, err = parseTime(created); err != nil {
			return Export{}, fmt.Errorf("notify: export: %w", err)
		}
		if read.Valid {
			t, err := parseTime(read.String)
			if err != nil {
				return Export{}, fmt.Errorf("notify: export: %w", err)
			}
			n.ReadAt = &t
		}
		out.Notifications = append(out.Notifications, n)
	}
	if err := rows.Err(); err != nil {
		return Export{}, fmt.Errorf("notify: export: %w", err)
	}
	mutes, err := st.DB().QueryContext(ctx, `SELECT source, kind FROM notification_mutes WHERE account_id = ? ORDER BY source, kind`, accountID)
	if err != nil {
		return Export{}, fmt.Errorf("notify: export mutes: %w", err)
	}
	defer mutes.Close()
	for mutes.Next() {
		var m ExportMute
		if err := mutes.Scan(&m.Source, &m.Kind); err != nil {
			return Export{}, fmt.Errorf("notify: export mutes: %w", err)
		}
		out.Mutes = append(out.Mutes, m)
	}
	if err := mutes.Err(); err != nil {
		return Export{}, fmt.Errorf("notify: export mutes: %w", err)
	}
	return out, nil
}
