package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/roles"
	"github.com/vereinos/vereinos/core/internal/store/storetest"
)

// With the real auth.Service: an admin whose confirmation is older than
// auth.ReauthWindow cannot assign a role until it confirms again.
func TestRoleAssignNeedsFreshSession(t *testing.T) {
	ctx := context.Background()
	c, h, code := newWiredCore(t, storetest.New(t))
	admin := newBrowser(t, h)
	adminID := admin.setup(code)
	_, kID, _ := invited(t, h, admin, "Klaus")
	assigns := func() int {
		t.Helper()
		es, err := c.audit.List(ctx, audit.Filter{Action: roles.ActionAssign})
		if err != nil {
			t.Fatal(err)
		}
		return len(es)
	}
	before := assigns()

	if _, err := c.st.DB().Exec(`UPDATE sessions SET verified_at = ? WHERE account_id = ?`,
		time.Now().Add(-auth.ReauthWindow-time.Minute).UTC().Format(time.RFC3339), adminID); err != nil {
		t.Fatal(err)
	}
	path := roles.Prefix + "/admin/principals/" + kID
	if r := admin.do("PUT", path, nil); r.status != http.StatusForbidden || r.str("error") != "reauth_required" {
		t.Fatalf("assign with a stale session = %d %v", r.status, r.body)
	}
	if held, _ := c.roles.RolesOf(ctx, kID); len(held) != 0 {
		t.Fatalf("roles after the refused assign = %v", held)
	}
	if n := assigns(); n != before {
		t.Fatalf("refused assign wrote %d role.assign entries", n-before)
	}
	// Reading needs no confirmation.
	admin.want(admin.do("GET", roles.Prefix+"/admin/principals", nil), http.StatusOK)

	admin.want(admin.ceremony("reauth", nil), http.StatusOK)
	admin.want(admin.do("PUT", path, nil), http.StatusNoContent)
	if held, _ := c.roles.RolesOf(ctx, kID); len(held) != 1 || held[0].ID != roles.AdminRole {
		t.Fatalf("roles after the confirmed assign = %v", held)
	}
	if n := assigns(); n != before+1 {
		t.Fatalf("role.assign entries = %d, want %d", n, before+1)
	}
}
