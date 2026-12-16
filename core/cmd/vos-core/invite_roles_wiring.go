package main

import (
	"context"
	"database/sql"
	"errors"

	"github.com/vereinos/vereinos/core/internal/audit"
	"github.com/vereinos/vereinos/core/internal/auth"
	"github.com/vereinos/vereinos/core/internal/roles"
)

// inviteRoles lets auth check and assign the roles of an invitation
// (docs/rollen.md, "Einladung mit Funktionen") without importing roles.
type inviteRoles struct{ r *roles.Service }

var _ auth.InviteRoles = inviteRoles{}

func toGrants(rs []auth.InviteRole) []roles.InviteGrant {
	out := make([]roles.InviteGrant, 0, len(rs))
	for _, r := range rs {
		out = append(out, roles.InviteGrant{RoleID: r.RoleID, DepartmentID: r.DepartmentID})
	}
	return out
}

// CheckTx maps the errors of roles to those auth answers: an unknown role
// or department and a role that cannot have a department are a
// ValidationError of the field roles, access.ErrForbidden stays.
func (i inviteRoles) CheckTx(ctx context.Context, tx *sql.Tx, by audit.Actor, rs []auth.InviteRole) error {
	err := i.r.MayGrantInviteTx(ctx, tx, by, toGrants(rs))
	var verr *roles.ValidationError
	switch {
	case errors.Is(err, roles.ErrNotFound):
		return &auth.ValidationError{Fields: map[string]string{"roles": "unknown_role"}}
	case errors.As(err, &verr):
		return &auth.ValidationError{Fields: map[string]string{"roles": "unknown_department"}}
	case errors.Is(err, roles.ErrAdminNotAllowed), errors.Is(err, roles.ErrNotScopable):
		return &auth.ValidationError{Fields: map[string]string{"roles": "not_scopable"}}
	}
	return err
}

func (i inviteRoles) GrantTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, inviteID string, rs []auth.InviteRole) ([]auth.SkippedInviteRole, error) {
	skipped, err := i.r.GrantInviteTx(ctx, tx, by, accountID, inviteID, toGrants(rs))
	if err != nil {
		return nil, err
	}
	out := make([]auth.SkippedInviteRole, 0, len(skipped))
	for _, s := range skipped {
		out = append(out, auth.SkippedInviteRole{InviteRole: auth.InviteRole{RoleID: s.RoleID, DepartmentID: s.DepartmentID}, Reason: s.Reason})
	}
	return out, nil
}
