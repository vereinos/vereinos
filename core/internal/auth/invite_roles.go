package auth

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/vereinos/vereinos/core/internal/access"
	"github.com/vereinos/vereinos/core/internal/audit"
)

// Invitations with roles (docs/rollen.md, "Einladung mit Funktionen"):
// roles go to accounts only, so an invitation can note roles the new
// account gets on redemption (table invite_roles, migration 0056). Giving
// them counts as assigning roles: creating needs access.RolesWrite (the
// handler), a fresh session and the escalation rules against the inviting
// account (InviteRoles.CheckTx); redeeming checks those rules again against
// the inviting account and assigns in the transaction that creates the
// account (InviteRoles.GrantTx).

// MaxInviteRoles is the most roles one invitation gives.
const MaxInviteRoles = 10

// actionInviteRoleSkipped records a role of an invitation that was left
// out on redemption: details invite, role, department (ids) and reason.
const actionInviteRoleSkipped = "invite.role_skipped"

// InviteRole is a role an invitation gives: club-wide, or with
// DepartmentID for that department and its sub-departments.
type InviteRole struct {
	RoleID       string
	DepartmentID string
}

// SkippedInviteRole is a role of an invitation left out on redemption,
// with the reason (e.g. role_deleted, department_deleted).
type SkippedInviteRole struct {
	InviteRole
	Reason string
}

// InviteRoles checks and assigns the roles of invitations; vos-core wires
// it to package roles. Both run in tx, the writing transaction.
type InviteRoles interface {
	// CheckTx fails with access.ErrForbidden unless by may assign every
	// role now, and with a ValidationError (field roles) for an unknown
	// role or department or a role that cannot have a department.
	CheckTx(ctx context.Context, tx *sql.Tx, by audit.Actor, roles []InviteRole) error
	// GrantTx assigns the roles to the new account on behalf of by. It
	// fails with access.ErrForbidden if by may not assign one of them (any
	// more) and returns the roles it left out because they or their
	// department are gone.
	GrantTx(ctx context.Context, tx *sql.Tx, by audit.Actor, accountID, inviteID string, roles []InviteRole) ([]SkippedInviteRole, error)
}

// SetInviteRoles sets the checks of roles in invitations. Without it, an
// invitation with roles is refused and one with stored roles cannot be
// redeemed. Call it before the service is used.
func (s *Service) SetInviteRoles(r InviteRoles) { s.inviteRoles = r }

// normInviteRoles checks the shape of the roles of a new invitation and
// returns them sorted, without duplicates.
func normInviteRoles(in []InviteRole) ([]InviteRole, error) {
	if len(in) > MaxInviteRoles {
		return nil, &ValidationError{Fields: map[string]string{"roles": "too_many"}}
	}
	out := make([]InviteRole, 0, len(in))
	for _, r := range in {
		if !validRoleID(r.RoleID) || (r.DepartmentID != "" && !validUUID(r.DepartmentID)) {
			return nil, &ValidationError{Fields: map[string]string{"roles": "invalid"}}
		}
		if !slices.Contains(out, r) {
			out = append(out, r)
		}
	}
	slices.SortFunc(out, func(a, b InviteRole) int {
		if c := strings.Compare(a.RoleID, b.RoleID); c != 0 {
			return c
		}
		return strings.Compare(a.DepartmentID, b.DepartmentID)
	})
	return out, nil
}

// validRoleID checks the shape of a role id as package roles creates them
// (lower-case letter, then letters, digits and hyphens, 2 to 32).
func validRoleID(id string) bool {
	if len(id) < 2 || len(id) > 32 || id[0] < 'a' || id[0] > 'z' {
		return false
	}
	for _, c := range id {
		if !('a' <= c && c <= 'z' || '0' <= c && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// checkInviteRoles runs InviteRoles.CheckTx for a new invitation.
func (s *Service) checkInviteRoles(ctx context.Context, tx *sql.Tx, by audit.Actor, roles []InviteRole) error {
	if len(roles) == 0 {
		return nil
	}
	if s.inviteRoles == nil {
		return access.ErrForbidden
	}
	return s.inviteRoles.CheckTx(ctx, tx, by, roles)
}

// storeInviteRoles stores the roles of the invitation id.
func storeInviteRoles(ctx context.Context, tx *sql.Tx, id string, roles []InviteRole) error {
	for _, r := range roles {
		if _, err := tx.ExecContext(ctx, `INSERT INTO invite_roles (invite_id, role_id, department_id) VALUES (?, ?, ?)`,
			id, r.RoleID, r.DepartmentID); err != nil {
			return err
		}
	}
	return nil
}

// inviteRolesOf returns the roles of the invitation id, sorted.
func inviteRolesOf(ctx context.Context, q querier, id string) ([]InviteRole, error) {
	rows, err := q.QueryContext(ctx, `SELECT role_id, department_id FROM invite_roles WHERE invite_id = ? ORDER BY role_id, department_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InviteRole{}
	for rows.Next() {
		var r InviteRole
		if err := rows.Scan(&r.RoleID, &r.DepartmentID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// openInviteRoles returns the roles of every invitation still valid at
// now, by invitation id, each sorted like inviteRolesOf: one query for
// the whole list instead of one per invitation.
func openInviteRoles(ctx context.Context, q querier, now time.Time) (map[string][]InviteRole, error) {
	rows, err := q.QueryContext(ctx, `SELECT r.invite_id, r.role_id, r.department_id FROM invite_roles r
		JOIN invitations i ON i.id = r.invite_id WHERE i.expires_at > ? ORDER BY r.invite_id, r.role_id, r.department_id`, formatTime(now))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]InviteRole{}
	for rows.Next() {
		var id string
		var r InviteRole
		if err := rows.Scan(&id, &r.RoleID, &r.DepartmentID); err != nil {
			return nil, err
		}
		out[id] = append(out[id], r)
	}
	return out, rows.Err()
}

// grantInviteRoles assigns the roles of a redeemed invitation to the new
// account in tx, against the inviting account inviter, and records each
// role left out. A refusal is ErrInviteRightsChanged: nothing is created.
func (s *Service) grantInviteRoles(ctx context.Context, tx *sql.Tx, inviter audit.Actor, accountID, inviteID string, roles []InviteRole) error {
	if len(roles) == 0 {
		return nil
	}
	if s.inviteRoles == nil || inviter.ID == "" {
		return ErrInviteRightsChanged
	}
	skipped, err := s.inviteRoles.GrantTx(ctx, tx, inviter, accountID, inviteID, roles)
	if errors.Is(err, access.ErrForbidden) {
		return ErrInviteRightsChanged
	}
	if err != nil {
		return err
	}
	for _, sk := range skipped {
		details := map[string]string{"invite": inviteID, "role": sk.RoleID, "reason": sk.Reason}
		if sk.DepartmentID != "" {
			details["department"] = sk.DepartmentID
		}
		if _, err := s.log.AppendTx(ctx, tx, userEntry(accountID, actionInviteRoleSkipped, details)); err != nil {
			return err
		}
	}
	return nil
}

// inviteRolesDetail is the detail "roles" of invite.create: role ids, a
// role with a department as role@department; ids only.
func inviteRolesDetail(roles []InviteRole) string {
	parts := make([]string, 0, len(roles))
	for _, r := range roles {
		if r.DepartmentID != "" {
			parts = append(parts, r.RoleID+"@"+r.DepartmentID)
		} else {
			parts = append(parts, r.RoleID)
		}
	}
	return strings.Join(parts, ",")
}
