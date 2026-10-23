package auth

import (
	"context"
	"fmt"
	"slices"
)

// Notices are conditions the administration has to act on. They are shown
// until the condition no longer holds; nobody can dismiss them.
const (
	// NoticeLastAdminLeft: the only active account holding admin belongs
	// to a member who has left or was erased. It is locked once a second
	// account holds admin.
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
	// Reason is DisabledMemberLeft (the member has left) or
	// reasonMemberErased (the member was erased).
	Reason string
}

// Notices returns the current notices: NoticeLastAdminLeft if exactly one
// active account holds admin and its member has left by today (as in
// LockLeftMembers) or was erased. The roles come from RoleManager.RolesOf
// per active account; there are only a few accounts.
func (s *Service) Notices(ctx context.Context) ([]Notice, error) {
	if s.roles == nil {
		return nil, errNoRoles
	}
	accounts, err := s.Accounts(ctx)
	if err != nil {
		return nil, err
	}
	var admins []Account
	for _, a := range accounts {
		if a.Disabled() {
			continue
		}
		held, err := s.roles.RolesOf(ctx, a.ID)
		if err != nil {
			return nil, fmt.Errorf("auth: notices: roles: %w", err)
		}
		if slices.Contains(held, adminRole) {
			admins = append(admins, a)
		}
	}
	out := []Notice{}
	if len(admins) != 1 {
		return out, nil
	}
	a := admins[0]
	switch {
	case a.memberErased:
		out = append(out, Notice{ID: NoticeLastAdminLeft, AccountID: a.ID, Reason: reasonMemberErased})
	case a.MemberID != "":
		left, err := s.memberLeft(ctx, a.MemberID)
		if err != nil {
			return nil, fmt.Errorf("auth: notices: %w", err)
		}
		if left {
			out = append(out, Notice{ID: NoticeLastAdminLeft, AccountID: a.ID, Reason: DisabledMemberLeft})
		}
	}
	return out, nil
}
