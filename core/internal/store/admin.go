package store

import "strings"

// lastEffectiveAdminMsg is the message of the triggers of migration 0036
// (role_assignments_keep_effective_admin, members_leave_keeps_admin).
const lastEffectiveAdminMsg = "the last effective administrator cannot be removed"

// IsLastEffectiveAdmin reports whether err comes from a trigger of
// migration 0036 that kept the last effective administrator (view
// effective_admins). The driver reports a RAISE only as text.
func IsLastEffectiveAdmin(err error) bool {
	return err != nil && strings.Contains(err.Error(), lastEffectiveAdminMsg)
}
