package counters

import (
	"context"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// ExportCounter is a counter a module stored for the account, for the
// access report (Art. 15 GDPR, docs/datenschutz/auskunft.md); expired rows
// the purge has not deleted yet included.
type ExportCounter struct {
	Module    string    `json:"module"`
	Counter   string    `json:"counter"`
	Unread    int       `json:"unread"`
	UpdatedAt time.Time `json:"updated_at"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Export is what the counters store about an account.
type Export struct {
	Counters []ExportCounter `json:"counters"`
}

// Counts are the numbers the access report shows.
func (e Export) Counts() map[string]int { return map[string]int{"counters": len(e.Counters)} }

// ExportOf reads every counter of the account. It only reads.
func ExportOf(ctx context.Context, st *store.Store, accountID string) (Export, error) {
	rows, err := st.DB().QueryContext(ctx, `SELECT module_id, counter, unread, updated_at, expires_at FROM module_counters
		WHERE account_id = ? ORDER BY module_id, counter`, accountID)
	if err != nil {
		return Export{}, fmt.Errorf("counters: export: %w", err)
	}
	defer rows.Close()
	out := Export{Counters: []ExportCounter{}}
	for rows.Next() {
		var c ExportCounter
		var updated, expires string
		if err := rows.Scan(&c.Module, &c.Counter, &c.Unread, &updated, &expires); err != nil {
			return Export{}, fmt.Errorf("counters: export: %w", err)
		}
		if c.UpdatedAt, err = time.Parse(time.RFC3339, updated); err != nil {
			return Export{}, fmt.Errorf("counters: export: %w", err)
		}
		if c.ExpiresAt, err = time.Parse(time.RFC3339, expires); err != nil {
			return Export{}, fmt.Errorf("counters: export: %w", err)
		}
		out.Counters = append(out.Counters, c)
	}
	if err := rows.Err(); err != nil {
		return Export{}, fmt.Errorf("counters: export: %w", err)
	}
	return out, nil
}
