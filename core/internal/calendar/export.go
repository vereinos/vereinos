package calendar

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Export is what the calendar stores about an account, for the access
// report (Art. 15 GDPR, docs/datenschutz/auskunft.md). Events for a role
// or for everybody are no data about the person and stay out.
type Export struct {
	Events []ExportEvent `json:"events"`
	// Feed is nil without a subscription link; the token hash stays out.
	Feed *ExportFeed `json:"feed"`
}

// ExportEvent is an event addressed to the account, every column but the
// random ID.
type ExportEvent struct {
	Source    string            `json:"source"`
	Key       string            `json:"key"`
	Title     map[string]string `json:"title"`
	Text      map[string]string `json:"text,omitempty"`
	Location  string            `json:"location"`
	URL       string            `json:"url"`
	AllDay    bool              `json:"all_day"`
	StartsAt  *time.Time        `json:"starts_at,omitempty"`
	EndsAt    *time.Time        `json:"ends_at,omitempty"`
	StartDate string            `json:"start_date,omitempty"`
	EndDate   string            `json:"end_date,omitempty"`
	Audience  string            `json:"audience"`
	AccountID string            `json:"account_id"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// ExportFeed says that a subscription link exists and since when.
type ExportFeed struct {
	CreatedAt time.Time `json:"created_at"`
}

// Counts are the numbers the access report shows.
func (e Export) Counts() map[string]int {
	feeds := 0
	if e.Feed != nil {
		feeds = 1
	}
	return map[string]int{"events": len(e.Events), "feeds": feeds}
}

// ExportOf reads the events addressed to the account alone and whether it
// has a subscription link. It only reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (Export, error) {
	out := Export{Events: []ExportEvent{}}
	rows, err := st.DB().QueryContext(ctx, `SELECT source, key, title, text, location, url, all_day, starts_at, ends_at, start_date, end_date,
		audience, account_id, updated_at FROM calendar_events WHERE audience = 'account' AND account_id = ?
		ORDER BY source, key`, accountID)
	if err != nil {
		return Export{}, fmt.Errorf("calendar: export: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e ExportEvent
		var title, updated string
		var text, starts, ends, startDate, endDate sql.NullString
		if err := rows.Scan(&e.Source, &e.Key, &title, &text, &e.Location, &e.URL, &e.AllDay, &starts, &ends, &startDate, &endDate,
			&e.Audience, &e.AccountID, &updated); err != nil {
			return Export{}, fmt.Errorf("calendar: export: %w", err)
		}
		if err := json.Unmarshal([]byte(title), &e.Title); err != nil {
			return Export{}, fmt.Errorf("calendar: export title: %w", err)
		}
		if text.Valid {
			if err := json.Unmarshal([]byte(text.String), &e.Text); err != nil {
				return Export{}, fmt.Errorf("calendar: export text: %w", err)
			}
		}
		for _, p := range []struct {
			src sql.NullString
			dst **time.Time
		}{{starts, &e.StartsAt}, {ends, &e.EndsAt}} {
			if p.src.Valid {
				t, err := parseTime(p.src.String)
				if err != nil {
					return Export{}, fmt.Errorf("calendar: export: %w", err)
				}
				*p.dst = &t
			}
		}
		e.StartDate, e.EndDate = startDate.String, endDate.String
		if e.UpdatedAt, err = parseTime(updated); err != nil {
			return Export{}, fmt.Errorf("calendar: export: %w", err)
		}
		out.Events = append(out.Events, e)
	}
	if err := rows.Err(); err != nil {
		return Export{}, fmt.Errorf("calendar: export: %w", err)
	}
	var created string
	err = st.DB().QueryRowContext(ctx, `SELECT created_at FROM calendar_feeds WHERE account_id = ?`, accountID).Scan(&created)
	switch {
	case err == nil:
		t, err := parseTime(created)
		if err != nil {
			return Export{}, fmt.Errorf("calendar: export feed: %w", err)
		}
		out.Feed = &ExportFeed{CreatedAt: t}
	case !errors.Is(err, sql.ErrNoRows):
		return Export{}, fmt.Errorf("calendar: export feed: %w", err)
	}
	return out, nil
}
