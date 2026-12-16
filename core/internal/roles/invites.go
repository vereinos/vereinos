package roles

import (
	"context"
	"database/sql"
	"errors"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Roles with an invitation (docs/rollen.md, "Einladung mit Funktionen"):
// the wizard "Person einrichten" notes the roles of a new person with its
// invitation, because roles go to accounts only. Package auth stores them
// (table invite_roles) and calls these checks through an interface that
// vos-core wires, so it never imports roles.

// InviteGrant is a role an invitation gives the new account: club-wide,
// or with DepartmentID for that department and its sub-departments.
type InviteGrant struct {
	RoleID       string
	DepartmentID string
}

// Reasons a grant of an invitation is left out on redemption, in the audit
// entry of auth.
const (
	SkipRoleDeleted       = "role_deleted"
	SkipDepartmentDeleted = "department_deleted"
	SkipNotScopable       = "not_scopable"
	SkipMemberLeaving     = "member_leaving"
)

// SkippedGrant is a grant GrantInviteTx left out, with the reason.
type SkippedGrant struct {
	InviteGrant
	Reason string
}

// MayGrantInviteTx checks in tx, without changing anything, that by may
// give every grant now, under the rules of AssignAs and AssignScoped: by
// must be allowed to assign the role (escalation rules; admin only by an
// administrator); a grant with a department needs a role that is not
// built in and only scopable rights, and an existing department. It
// returns ErrNotFound for an unknown role, access.ErrForbidden, then
// ErrAdminNotAllowed, a NotScopableError or a ValidationError
// department=unknown, in that order per grant.
func (s *Service) MayGrantInviteTx(ctx context.Context, tx *sql.Tx, by audit.Actor, gs []InviteGrant) error {
	if err := checkActor(by); err != nil {
		return err
	}
	if len(gs) == 0 {
		return nil
	}
	g, err := s.grantsOf(ctx, tx, by)
	if err != nil {
		return err
	}
	for _, gr := range gs {
		role, err := getRole(ctx, tx, gr.RoleID)
		if err != nil {
			return err
		}
		if !g.mayManage(role) {
			return access.ErrForbidden
		}
		if gr.DepartmentID == "" {
			continue
		}
		if role.ID == AdminRole || role.Builtin {
			return ErrAdminNotAllowed
		}
		if !s.scopable(role) {
			return &NotScopableError{RoleID: role.ID, RoleName: role.Name}
		}
		if err := departmentExists(ctx, tx, gr.DepartmentID); err != nil {
			return err
		}
	}
	return nil
}

// GrantInviteTx gives the new account principalID the grants of the
// invitation inviteID on behalf of by, the inviting account, in tx, the
// transaction that creates the account. by must still be allowed to assign
// every role that still exists, or it fails with access.ErrForbidden and
// assigns nothing. A grant whose role or department has been deleted, whose
// role is no longer scopable, or every grant if the member has a leaving
// date, is left out and returned; the caller records it. Each assignment
// is recorded as role.assign or role.scope_assign with the detail
// "invite".
func (s *Service) GrantInviteTx(ctx context.Context, tx *sql.Tx, by audit.Actor, principalID, inviteID string, gs []InviteGrant) ([]SkippedGrant, error) {
	if len(gs) == 0 {
		return nil, nil
	}
	if err := checkActor(by); err != nil {
		// An inviting account that is gone may assign nothing.
		return nil, access.ErrForbidden
	}
	if !validPrincipal(principalID) {
		return nil, invalidPrincipal()
	}
	g, err := s.grantsOf(ctx, tx, by)
	if err != nil {
		return nil, err
	}
	var skipped []SkippedGrant
	var keep []InviteGrant
	for _, gr := range gs {
		role, err := getRole(ctx, tx, gr.RoleID)
		if errors.Is(err, ErrNotFound) {
			skipped = append(skipped, SkippedGrant{gr, SkipRoleDeleted})
			continue
		}
		if err != nil {
			return nil, err
		}
		if !g.mayManage(role) {
			return nil, access.ErrForbidden
		}
		if gr.DepartmentID != "" {
			if role.ID == AdminRole || role.Builtin || !s.scopable(role) {
				skipped = append(skipped, SkippedGrant{gr, SkipNotScopable})
				continue
			}
			var verr *ValidationError
			if err := departmentExists(ctx, tx, gr.DepartmentID); errors.As(err, &verr) {
				skipped = append(skipped, SkippedGrant{gr, SkipDepartmentDeleted})
				continue
			} else if err != nil {
				return nil, err
			}
		}
		keep = append(keep, gr)
	}
	if len(keep) == 0 {
		return skipped, nil
	}
	st, err := accountState(ctx, tx, principalID)
	if err != nil {
		return nil, err
	}
	switch {
	case !st.exists:
		return nil, &ValidationError{Fields: map[string]string{"principal": CodeUnknownAccount}}
	case st.guest:
		return nil, &ValidationError{Fields: map[string]string{"principal": CodeGuest}}
	case st.disabled:
		return nil, &ValidationError{Fields: map[string]string{"principal": CodeAccountDisabled}}
	case st.leaving:
		// The triggers refuse roles for a member with a leaving date; the
		// account itself is still created.
		for _, gr := range keep {
			skipped = append(skipped, SkippedGrant{gr, SkipMemberLeaving})
		}
		return skipped, nil
	}
	for _, gr := range keep {
		if gr.DepartmentID != "" {
			if err := s.insertScoped(ctx, tx, by, principalID, gr.RoleID, gr.DepartmentID, map[string]string{"invite": inviteID}); err != nil {
				return nil, err
			}
			continue
		}
		res, err := tx.ExecContext(ctx,
			`INSERT INTO role_assignments (principal_id, role_id, created_at) VALUES (?, ?, ?)
			 ON CONFLICT (principal_id, role_id) DO NOTHING`,
			principalID, gr.RoleID, s.timestamp())
		if err != nil {
			return nil, err
		}
		if n, err := res.RowsAffected(); err != nil {
			return nil, err
		} else if n == 0 {
			continue
		}
		if err := s.record(ctx, tx, by, ActionAssign, principalTarget(principalID), map[string]string{"role": gr.RoleID, "invite": inviteID}); err != nil {
			return nil, err
		}
	}
	return skipped, nil
}
