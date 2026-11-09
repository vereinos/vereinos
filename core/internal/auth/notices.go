package auth

import (
	"context"
	"fmt"
	"slices"
)

// Notices are conditions the administration has to act on. They are shown
// until the condition no longer holds; nobody can dismiss them.
const (
	// NoticeLastAdminLeft: there is no effective administrator (view
	// effective_admins, migration 0036), but an active account holds
	// admin; its member has a leaving date or was erased. Databases from
	// before migration 0036 may be in this state. It ends once the leaving
	// is cancelled or another account holds admin.
	NoticeLastAdminLeft = "last_admin_left"

	// adminRole is the role id of roles.AdminRole (auth does not import
	// roles).
	adminRole = "admin"
)

// Notice is one condition for the administration. It names only the
// account, never its holder.
type Notice struct {
	ID        string
	AccountID string
	// Reason is DisabledMemberLeft (the member has a leaving date, past,
	// today or future) or reasonMemberErased (the member was erased).
	Reason string
}

// Notices returns the current notices: NoticeLastAdminLeft for the first
// active account holding admin if the view effective_admins is empty. The
// roles come from RoleManager.RolesOf per active account; there are only a
// few accounts.
func (s *Service) Notices(ctx context.Context) ([]Notice, error) {
	if s.roles == nil {
		return nil, errNoRoles
	}
	out := []Notice{}
	var effective int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM effective_admins`).Scan(&effective); err != nil {
		return nil, fmt.Errorf("auth: notices: %w", err)
	}
	if effective > 0 {
		return out, nil
	}
	accounts, err := s.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	for _, a := range accounts {
		if a.Disabled() {
			continue
		}
		held, err := s.roles.RolesOf(ctx, a.ID)
		if err != nil {
			return nil, fmt.Errorf("auth: notices: roles: %w", err)
		}
		if !slices.Contains(held, adminRole) {
			continue
		}
		reason := DisabledMemberLeft
		if a.memberErased {
			reason = reasonMemberErased
		}
		return append(out, Notice{ID: NoticeLastAdminLeft, AccountID: a.ID, Reason: reason}), nil
	}
	return out, nil
}
