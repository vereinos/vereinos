package guests

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/vereinos/vereinos/core/internal/store"
)

// Export is core/helpers.json of an access report (Art. 15 GDPR): the
// helpers of a member with the host's notes and the devices of its
// guests, and the hosts of an account.
type Export struct {
	Helpers []ExportHelper `json:"helpers"`
	Hosts   []ExportHost   `json:"hosts"`
	// OpenInvites are the open invitations of the member, without token.
	OpenInvites []ExportInvite `json:"open_invites"`
}

// ExportHelper is one helper of the person as host.
type ExportHelper struct {
	Name    string    `json:"name"`
	Note    string    `json:"note,omitempty"`
	Kind    string    `json:"kind"`
	Since   time.Time `json:"since"`
	Devices []string  `json:"devices,omitempty"`
}

// ExportHost is one host of the person as helper.
type ExportHost struct {
	Name  string    `json:"name"`
	Since time.Time `json:"since"`
}

// ExportInvite is an open invitation of the person as host.
type ExportInvite struct {
	Label     string    `json:"label,omitempty"`
	ExpiresAt time.Time `json:"expires_at"`
}

// Counts names the numbers for the report.
func (e Export) Counts() map[string]int {
	return map[string]int{"helpers": len(e.Helpers), "hosts": len(e.Hosts)}
}

// ExportOf returns what the core keeps about the member memberID as host
// and the account accountID as helper ("" for none); nil if there is
// nothing. It reads only and has no side effects.
func ExportOf(ctx context.Context, st *store.Store, memberID, accountID string) (*Export, error) {
	db := st.DB()
	out := Export{Helpers: []ExportHelper{}, Hosts: []ExportHost{}, OpenInvites: []ExportInvite{}}
	if memberID != "" {
		if err := exportHelpers(ctx, db, memberID, &out); err != nil {
			return nil, fmt.Errorf("guests: export: %w", err)
		}
	}
	if accountID != "" {
		if err := exportHosts(ctx, db, accountID, &out); err != nil {
			return nil, fmt.Errorf("guests: export: %w", err)
		}
	}
	if len(out.Helpers)+len(out.Hosts)+len(out.OpenInvites) == 0 {
		return nil, nil
	}
	return &out, nil
}

func exportHelpers(ctx context.Context, db *sql.DB, memberID string, out *Export) error {
	rows, err := db.QueryContext(ctx, `SELECT a.id, a.display_name, r.note, a.kind, r.created_at FROM helper_relations r
		JOIN accounts a ON a.id = r.helper_account_id WHERE r.host_member_id = ? ORDER BY r.created_at, r.id`, memberID)
	if err != nil {
		return err
	}
	var accounts []string
	for rows.Next() {
		var h ExportHelper
		var id, since string
		if err := rows.Scan(&id, &h.Name, &h.Note, &h.Kind, &since); err != nil {
			rows.Close()
			return err
		}
		if h.Since, err = parseTime(since); err != nil {
			rows.Close()
			return err
		}
		accounts = append(accounts, id)
		out.Helpers = append(out.Helpers, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for i, id := range accounts {
		if out.Helpers[i].Kind != KindGuest {
			continue
		}
		names, err := column(ctx, db, `SELECT device_name FROM sessions WHERE account_id = ? AND device_name <> '' ORDER BY created_at, id`, id)
		if err != nil {
			return err
		}
		out.Helpers[i].Devices = names
	}
	rows, err = db.QueryContext(ctx, `SELECT label, expires_at FROM guest_links WHERE host_member_id = ? AND account_id IS NULL ORDER BY created_at, id`, memberID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var in ExportInvite
		var expires string
		if err := rows.Scan(&in.Label, &expires); err != nil {
			return err
		}
		if in.ExpiresAt, err = parseTime(expires); err != nil {
			return err
		}
		out.OpenInvites = append(out.OpenInvites, in)
	}
	return rows.Err()
}

func exportHosts(ctx context.Context, db *sql.DB, accountID string, out *Export) error {
	rows, err := db.QueryContext(ctx, `SELECT coalesce(a.display_name, ''), r.created_at FROM helper_relations r
		LEFT JOIN accounts a ON a.member_id = r.host_member_id WHERE r.helper_account_id = ? ORDER BY r.created_at, r.id`, accountID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var h ExportHost
		var since string
		if err := rows.Scan(&h.Name, &since); err != nil {
			return err
		}
		if h.Since, err = parseTime(since); err != nil {
			return err
		}
		out.Hosts = append(out.Hosts, h)
	}
	return rows.Err()
}

func column(ctx context.Context, db *sql.DB, query string, args ...any) ([]string, error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}
