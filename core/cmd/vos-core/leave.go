package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"codeberg.org/oerm/vereinos/core/internal/audit"
	"codeberg.org/oerm/vereinos/core/internal/auth"
	"codeberg.org/oerm/vereinos/core/internal/members"
	"codeberg.org/oerm/vereinos/core/internal/rolereach"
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
// the system and the account itself pass these checks.
//
// Roles through groups end on the leaving day as well, and a later date or
// cancelling can bring roles the member reaches only then: reach (package
// rolereach) checks those for the new date leftOn ("" when cancelling).
//
// Then, for every actor, recording a leaving fails with
// members.ErrLastAdmin if the account is the last effective administrator
// (roles.Service.LastEffectiveAdmin). The rights come first, so only who
// may record the leaving learns that the account is an administrator.
func leaveGuard(a *auth.Service, r *roles.Service, reach *rolereach.Checker) func(ctx context.Context, by audit.Actor, memberID, leftOn string) error {
	return func(ctx context.Context, by audit.Actor, memberID, leftOn string) error {
		acc, err := a.AccountOfMember(ctx, memberID)
		if errors.Is(err, auth.ErrNotFound) {
			return nil
		}
		if err != nil {
			return err
		}
		self := by.Type == audit.ActorSystem || (by.Type == audit.ActorUser && by.ID == acc.ID)
		if !self {
			// MayRemove checks the escalation rules before it keeps the
			// last admin account, so ErrLastAdmin means by passed them.
			// The rule that counts for leaving follows below.
			if err := r.MayRemove(ctx, by, acc.ID); err != nil && !errors.Is(err, roles.ErrLastAdmin) {
				return err
			}
			if acc.DisabledReason == auth.DisabledAdmin {
				// Leaving makes this lock final and drops the remembered
				// roles (auth markLeft): only for someone who may manage them.
				if err := r.MayAssign(ctx, by, acc.LockedRoles); err != nil {
					return err
				}
			}
		}
		if err := reach.CheckLeave(ctx, by, memberID, leftOn); err != nil {
			return err
		}
		if leftOn == "" {
			// Cancelling can only add an effective administrator.
			return nil
		}
		last, err := r.LastEffectiveAdmin(ctx, acc.ID)
		if err != nil {
			return err
		}
		if last {
			return fmt.Errorf("leave guard: %w", members.ErrLastAdmin)
		}
		return nil
	}
}

// linkAccount returns the hook of members.Service.SetLinkAccount: it binds
// the account to its new member with auth.Service.LinkMemberTx and turns
// auth.ErrMemberLinked into members.ErrAccountHasMember (HTTP 409).
func linkAccount(a *auth.Service) members.LinkAccountFunc {
	return func(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, memberID string) error {
		err := a.LinkMemberTx(ctx, tx, by, accountID, memberID)
		if errors.Is(err, auth.ErrMemberLinked) {
			return fmt.Errorf("%w: %w", members.ErrAccountHasMember, err)
		}
		return err
	}
}
