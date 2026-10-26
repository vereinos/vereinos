package main

import (
	"context"
	"errors"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/roles"
)

// leaveGuard returns the leave guard of members (SetLeaveGuard), which
// runs when a leaving date is recorded, replaced or cancelled. Leaving
// locks the member's account and withdraws its roles as the system
// (auth.LockLeftMembers), which skips the escalation rules. So by must be
// allowed to withdraw those roles itself, under the rules of
// roles.Service.RemovePrincipal, as when locking the account through the
// account API; access.ErrForbidden otherwise. Cancelling keeps those roles
// from ending, so it needs the same right. A member without an account,
// the system and the account itself pass.
func leaveGuard(a *auth.Service, r *roles.Service) func(ctx context.Context, by audit.Actor, memberID string) error {
	return func(ctx context.Context, by audit.Actor, memberID string) error {
		acc, err := a.AccountOfMember(ctx, memberID)
		if errors.Is(err, auth.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		if by.Type == audit.ActorSystem || (by.Type == audit.ActorUser && by.ID == acc.ID) {
			return nil
		}
		// MayRemove checks the escalation rules before it keeps the last
		// admin account, so ErrLastAdmin means by passed them. Leaving is
		// then fine: the sweep leaves that account active
		// (account.lock_skipped).
		if err := r.MayRemove(ctx, by, acc.ID); err != nil && !errors.Is(err, roles.ErrLastAdmin) {
			return err
		}
		if acc.DisabledReason == auth.DisabledAdmin {
			// Leaving makes this lock final and drops the remembered
			// roles (auth markLeft): only for someone who may manage them.
			return r.MayAssign(ctx, by, acc.LockedRoles)
		}
		return nil
	}
}
