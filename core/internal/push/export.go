package push

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Export is what web push stores about an account, for the access report
// (Art. 15 GDPR, docs/datenschutz/auskunft.md).
type Export struct {
	Devices []ExportDevice `json:"devices"`
	// Queued counts the pushes waiting for the devices; the queue itself
	// lives at most 24 hours and stays out.
	Queued int `json:"queued"`
}

// ExportDevice is a device without the endpoint URL and the keys of the
// browser: with them anyone who has the ZIP could push to the device.
// Only the host of the endpoint names the push service.
type ExportDevice struct {
	Label         string     `json:"label"`
	Lang          string     `json:"lang"`
	PushService   string     `json:"push_service"`
	CreatedAt     time.Time  `json:"created_at"`
	LastSeenAt    time.Time  `json:"last_seen_at"`
	LastSuccessAt *time.Time `json:"last_success_at"`
	// ConsentVersion and ConsentAt prove the consent of the device: the
	// version of the dialog text and when the person agreed to it.
	ConsentVersion int       `json:"consent_version"`
	ConsentAt      time.Time `json:"consent_at"`
}

// Counts are the numbers the access report shows.
func (e Export) Counts() map[string]int {
	return map[string]int{"devices": len(e.Devices), "push_queued": e.Queued}
}

// ExportOf reads the devices of the account, oldest first, and the number
// of waiting pushes. It only reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (Export, error) {
	out := Export{Devices: []ExportDevice{}}
	rows, err := st.DB().QueryContext(ctx, `SELECT label, lang, endpoint, created_at, last_seen_at, last_success_at, consent_version, consent_at
		FROM push_subscriptions WHERE account_id = ? ORDER BY created_at, id`, accountID)
	if err != nil {
		return Export{}, fmt.Errorf("push: export: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var d ExportDevice
		var endpoint, created, seen, consent string
		var success sql.NullString
		if err := rows.Scan(&d.Label, &d.Lang, &endpoint, &created, &seen, &success, &d.ConsentVersion, &consent); err != nil {
			return Export{}, fmt.Errorf("push: export: %w", err)
		}
		if u, err := url.Parse(endpoint); err == nil {
			d.PushService = u.Hostname()
		}
		if d.CreatedAt, err = parseTime(created); err != nil {
			return Export{}, fmt.Errorf("push: export: %w", err)
		}
		if d.LastSeenAt, err = parseTime(seen); err != nil {
			return Export{}, fmt.Errorf("push: export: %w", err)
		}
		if d.ConsentAt, err = parseTime(consent); err != nil {
			return Export{}, fmt.Errorf("push: export: %w", err)
		}
		if success.Valid {
			t, err := parseTime(success.String)
			if err != nil {
				return Export{}, fmt.Errorf("push: export: %w", err)
			}
			d.LastSuccessAt = &t
		}
		out.Devices = append(out.Devices, d)
	}
	if err := rows.Err(); err != nil {
		return Export{}, fmt.Errorf("push: export: %w", err)
	}
	if err := st.DB().QueryRowContext(ctx, `SELECT count(*) FROM push_queue q JOIN push_subscriptions s ON s.id = q.subscription_id
		WHERE s.account_id = ?`, accountID).Scan(&out.Queued); err != nil {
		return Export{}, fmt.Errorf("push: export queue: %w", err)
	}
	return out, nil
}
